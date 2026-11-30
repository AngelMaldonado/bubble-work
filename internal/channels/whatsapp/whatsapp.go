// Package whatsapp is the WhatsApp channel: the messages of ONE group enter the
// Dump, and each gets a 📥 reaction once captured.
//
// It uses whatsmeow (go.mau.fi/whatsmeow), which speaks the multi-device
// WhatsApp Web protocol — the same as Baileys, in Go. It is not an official
// API: the linked account can be banned if it is used to send messages. So
// this channel only LISTENS to a group and answers with a reaction, never
// writes first. Linking a dedicated number is advisable, not a person's.
//
// The session (the linked account's keys) lives in its own SQLite,
// `pb_data/channels/whatsapp.db`, with the same CGO-free driver as PocketBase.
//
// What a person reads on the channel screen (the detail) is a translatable
// message the manager renders; what goes into the Dump or back to the group is
// in the instance's language.
package whatsapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"

	_ "modernc.org/sqlite"

	"github.com/AngelMaldonado/bubble-work/internal/channels"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

const kind = "whatsapp"

// The reaction that acknowledges receipt. If reacting fails, this text is sent
// instead.
const (
	receivedEmoji = "📥"
	receivedText  = "📥 Received in the Dump"
)

func init() {
	channels.Register(kind, func(dataDir string, st channels.Store) channels.Channel {
		return &WhatsApp{dir: dataDir, store: st, state: "connecting"}
	})
}

// WhatsApp is the channel.
type WhatsApp struct {
	dir   string
	store channels.Store

	mu        sync.Mutex
	db        *sql.DB
	container *sqlstore.Container
	client    *whatsmeow.Client
	sink      channels.Sink
	state     string
	detail    error // translatable (i18n.Errorf), or a raw error; nil is none
	qr        string
	cancelQR  context.CancelFunc
	// The albums arriving, by the id of the album message.
	albums map[string]*album
	// What arrived lately, in any chat: a 💡 reaction can only capture a
	// message the channel saw (WhatsApp does not send old ones again).
	recent      map[string]seen
	recentOrder []string
}

// seen is a message kept for a while, in case its owner reacts to it.
type seen struct {
	ev *events.Message
	at time.Time
}

// How much is kept for 💡: two days, five thousand messages at most. In
// memory only: a restart forgets them.
const (
	recentAge = 48 * time.Hour
	recentMax = 5000
)

// defaultReactEmoji captures, when the account's owner reacts with it.
const defaultReactEmoji = "💡"

// album gathers the photos of a multiple send. WhatsApp does not send one
// message with several images: it sends an "album" message (with how many are
// coming) and then each photo as its own message pointing at it. Without
// gathering them, five photos of one task would be five notes in the Dump.
type album struct {
	in       channels.Inbound
	expected int
	got      int
	first    *events.Message
	timer    *time.Timer
}

// How long to wait for the next photo of an album before capturing it with
// what arrived. Photos arrive almost together; this covers a slow connection.
const albumWait = 6 * time.Second

func (w *WhatsApp) Kind() string { return kind }

func (w *WhatsApp) set(state string, detail error) {
	w.mu.Lock()
	w.state, w.detail = state, detail
	if state != "pairing" {
		w.qr = ""
	}
	w.mu.Unlock()
}

// Start opens the stored session and connects if an account is linked.
func (w *WhatsApp) Start(ctx context.Context, sink channels.Sink) error {
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(w.dir, "whatsapp.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	container := sqlstore.NewWithDB(db, "sqlite", waLog.Noop)
	if err := container.Upgrade(ctx); err != nil {
		_ = db.Close()
		return i18n.Errorf("WhatsApp session: %v", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = db.Close()
		return err
	}

	w.mu.Lock()
	w.db, w.container, w.sink = db, container, sink
	w.mu.Unlock()
	w.newClient(device)

	if device.ID == nil {
		w.set("unlinked", i18n.Errorf("Link a WhatsApp account to start."))
		return nil
	}
	w.set("connecting", nil)
	if err := w.client.Connect(); err != nil {
		w.set("error", err)
	}
	return nil
}

func (w *WhatsApp) newClient(device *store.Device) {
	cli := whatsmeow.NewClient(device, waLog.Noop)
	cli.AddEventHandler(w.handle)
	w.mu.Lock()
	w.client = cli
	w.mu.Unlock()
}

// Stop disconnects and closes the session.
func (w *WhatsApp) Stop() {
	w.mu.Lock()
	cli, db, cancel := w.client, w.db, w.cancelQR
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cli != nil {
		cli.Disconnect()
	}
	if db != nil {
		_ = db.Close()
	}
}

// Status says how it is, with the account and the group it listens to.
func (w *WhatsApp) Status() channels.Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	cfg := w.store.Config()
	emoji, on := reactConfig(cfg)
	extra := map[string]any{
		"group_name":    cfg["group_name"],
		"group_id":      cfg["group_id"],
		"react_emoji":   emoji,
		"react_capture": on,
	}
	if w.client != nil && w.client.Store != nil && w.client.Store.ID != nil {
		extra["account"] = "+" + w.client.Store.ID.User
		extra["push_name"] = w.client.Store.PushName
	}
	detail := ""
	if w.detail != nil {
		detail = w.detail.Error()
	}
	return channels.Status{State: w.state, Detail: detail, Note: w.detail, QR: w.qr, Extra: extra}
}

// Action: pair (QR) · pair-phone {phone} · groups · group {id|name} ·
// react {emoji, on} · unlink.
func (w *WhatsApp) Action(ctx context.Context, action string, body json.RawMessage) (any, error) {
	switch action {
	case "pair":
		return nil, w.pairQR()
	case "pair-phone":
		var in struct {
			Phone string `json:"phone"`
		}
		_ = json.Unmarshal(body, &in)
		code, err := w.pairPhone(ctx, in.Phone)
		if err != nil {
			return nil, err
		}
		return map[string]string{"code": code}, nil
	case "groups":
		return w.groups(ctx)
	case "group":
		var in struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		_ = json.Unmarshal(body, &in)
		return nil, w.chooseGroup(ctx, in.ID, in.Name)
	case "react":
		var in struct {
			Emoji string `json:"emoji"`
			On    bool   `json:"on"`
		}
		_ = json.Unmarshal(body, &in)
		cfg := w.store.Config()
		if e := strings.TrimSpace(in.Emoji); e != "" {
			if len([]rune(e)) > 4 {
				return nil, i18n.Errorf("the capture reaction is one emoji")
			}
			cfg["react_emoji"] = e
		}
		cfg["react_capture"] = in.On
		return nil, w.store.SaveConfig(cfg)
	case "unlink":
		return nil, w.unlink(ctx)
	}
	return nil, i18n.Errorf("unknown action: %q", action)
}

// pairQR starts linking by QR. The codes rotate every ~20 s; the state carries
// the current one, and the manager serves it as an image.
func (w *WhatsApp) pairQR() error {
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli.Store.ID != nil {
		return i18n.Errorf("an account is already linked: unlink it first")
	}
	cli.Disconnect()
	qctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	ch, err := cli.GetQRChannel(qctx)
	if err != nil {
		cancel()
		return err
	}
	if err := cli.Connect(); err != nil {
		cancel()
		return err
	}
	w.mu.Lock()
	if w.cancelQR != nil {
		w.cancelQR()
	}
	w.cancelQR = cancel
	w.state, w.detail = "pairing", i18n.Errorf("Scan the code from WhatsApp → Linked devices.")
	w.mu.Unlock()

	go func() {
		defer cancel()
		for item := range ch {
			switch {
			case item.Event == whatsmeow.QRChannelEventCode:
				w.mu.Lock()
				w.qr, w.state = item.Code, "pairing"
				w.mu.Unlock()
			case item == whatsmeow.QRChannelSuccess:
				w.set("connecting", i18n.Errorf("Linked. Connecting…"))
			case item == whatsmeow.QRChannelTimeout:
				w.set("unlinked", i18n.Errorf("The code expired without being scanned. Try again."))
				cli.Disconnect()
			case item.Event == whatsmeow.QRChannelEventError:
				w.set("unlinked", i18n.Errorf("Could not link: %v", item.Error))
				cli.Disconnect()
			}
		}
	}()
	return nil
}

// pairPhone links with an 8-character code instead of a QR: useful when the
// phone to link is the same one the screen is being looked at on.
func (w *WhatsApp) pairPhone(ctx context.Context, phone string) (string, error) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	if len(digits) < 8 {
		return "", i18n.Errorf("write the full number, with the country code (e.g. 52 55 1234 5678)")
	}
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli.Store.ID != nil {
		return "", i18n.Errorf("an account is already linked: unlink it first")
	}
	if !cli.IsConnected() {
		if err := cli.Connect(); err != nil {
			return "", err
		}
		// The socket has to be ready before asking for the code.
		time.Sleep(2 * time.Second)
	}
	code, err := cli.PairPhone(ctx, digits, true, whatsmeow.PairClientChrome, "Chrome (Bubble Work)")
	if err != nil {
		return "", err
	}
	w.set("pairing", i18n.Errorf("Type the code in WhatsApp → Linked devices → Link with phone number."))
	return code, nil
}

type group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (w *WhatsApp) groups(ctx context.Context) ([]group, error) {
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli.Store.ID == nil || !cli.IsLoggedIn() {
		return nil, i18n.Errorf("link and connect the account first")
	}
	list, err := cli.GetJoinedGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]group, 0, len(list))
	for _, g := range list {
		out = append(out, group{ID: g.JID.String(), Name: g.Name})
	}
	return out, nil
}

// chooseGroup sets the group listened to, by id or by name. By name it has to
// be just one: two groups with the same name are not guessed.
func (w *WhatsApp) chooseGroup(ctx context.Context, id, name string) error {
	list, err := w.groups(ctx)
	if err != nil {
		return err
	}
	var hit []group
	for _, g := range list {
		if (id != "" && g.ID == id) || (id == "" && strings.EqualFold(strings.TrimSpace(g.Name), strings.TrimSpace(name))) {
			hit = append(hit, g)
		}
	}
	switch len(hit) {
	case 0:
		return i18n.Errorf("the linked account is in no group called %q: add it to the group first", name)
	case 1:
	default:
		return i18n.Errorf("there are %d groups called %q: pick it from the list", len(hit), name)
	}
	cfg := w.store.Config()
	cfg["group_id"], cfg["group_name"] = hit[0].ID, hit[0].Name
	return w.store.SaveConfig(cfg)
}

// unlink closes the session in WhatsApp and leaves the channel ready to link
// another.
func (w *WhatsApp) unlink(ctx context.Context) error {
	w.mu.Lock()
	cli, container := w.client, w.container
	w.mu.Unlock()
	if cli.Store.ID != nil {
		if err := cli.Logout(ctx); err != nil {
			// If WhatsApp had already closed it, the local one is deleted anyway.
			_ = cli.Store.Delete(ctx)
		}
	}
	cli.Disconnect()
	w.newClient(container.NewDevice())
	w.forgetAccount()
	w.set("unlinked", i18n.Errorf("Account unlinked."))
	return nil
}

// rememberAccount stores in the channel's configuration which number is
// linked: so it shows with the channel off too, when there is no client to ask.
func (w *WhatsApp) rememberAccount() {
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()
	if cli == nil || cli.Store == nil || cli.Store.ID == nil {
		return
	}
	cfg := w.store.Config()
	account, name := "+"+cli.Store.ID.User, cli.Store.PushName
	if cfg["account"] == account && cfg["push_name"] == name {
		return
	}
	cfg["account"], cfg["push_name"] = account, name
	_ = w.store.SaveConfig(cfg)
}

// forgetAccount: there is no linked number any more.
func (w *WhatsApp) forgetAccount() {
	cfg := w.store.Config()
	if cfg["account"] == nil && cfg["push_name"] == nil {
		return
	}
	delete(cfg, "account")
	delete(cfg, "push_name")
	_ = w.store.SaveConfig(cfg)
}

// handle receives whatsmeow's events.
func (w *WhatsApp) handle(evt any) {
	switch v := evt.(type) {
	case *events.Connected:
		w.set("connected", nil)
		w.rememberAccount()
	case *events.Disconnected:
		w.mu.Lock()
		if w.state == "connected" {
			w.state, w.detail = "connecting", i18n.Errorf("Reconnecting…")
		}
		w.mu.Unlock()
	case *events.LoggedOut:
		w.forgetAccount()
		w.set("unlinked", i18n.Errorf("WhatsApp closed this device's session. Link again."))
	case *events.StreamReplaced:
		w.set("error", i18n.Errorf("Another instance opened this same session."))
	case *events.Message:
		w.message(v)
	}
}

// message captures a message of the group listened to and marks it 📥. In any
// chat, a reaction of the account's owner with the capture emoji (💡) captures
// the message reacted to, and every message is kept a while for that.
func (w *WhatsApp) message(v *events.Message) {
	if v.Message == nil {
		return
	}
	if r := v.Message.GetReactionMessage(); r != nil {
		w.reaction(v, r)
		return
	}
	w.remember(v)
	cfg := w.store.Config()
	groupID, _ := cfg["group_id"].(string)
	if groupID == "" || !v.Info.IsGroup || v.Info.Chat.String() != groupID {
		return
	}
	// Everything that arrives from the group, with what is needed to know why it
	// was captured or not: without this, "it did not show up" cannot be
	// diagnosed.
	w.store.Logger().Debug("group message", "id", v.Info.ID, "from_me", v.Info.IsFromMe,
		"device", v.Info.Sender.Device, "edit", string(v.Info.Edit), "is_edit", v.IsEdit,
		"protocol", v.Message.GetProtocolMessage() != nil)
	w.mu.Lock()
	self := w.client.Store.ID
	w.mu.Unlock()
	// Our own messages do come in: the linked account may be that of whoever
	// writes tasks from their phone, and those messages arrive marked as
	// "mine". The only thing ignored is what THIS device sends — the
	// acknowledgement — which would otherwise capture itself.
	if v.Info.IsFromMe && self != nil && v.Info.Sender.Device == self.Device {
		return
	}
	msg := v.Message
	if msg == nil || msg.GetReactionMessage() != nil {
		return
	}
	// "Delete for everyone": arrives as a protocol message naming the deleted
	// message. What was captured from it is undone (see `Retract`).
	if p := msg.GetProtocolMessage(); p != nil {
		w.store.Logger().Info("mensaje de protocolo", "type", p.GetType().String(), "ref", p.GetKey().GetID(),
			"edited_text", textOf(p.GetEditedMessage()))
		switch p.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			w.retract(p.GetKey().GetID())
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			// Edit: the same message with another text. Only the text is
			// rewritten; an edit does not change the images.
			w.revise(p.GetKey().GetID(), textOf(p.GetEditedMessage()))
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	w.mu.Lock()
	cli := w.client
	w.mu.Unlock()

	// An edit, as WhatsApp sends it today: encrypted apart with the original
	// message's key (`SecretEncryptedMessage`, type MESSAGE_EDIT), not as a
	// plain protocol message. It is decrypted and taken to the Dump.
	if enc := msg.GetSecretEncryptedMessage(); enc != nil {
		if enc.GetSecretEncType() != waE2E.SecretEncryptedMessage_MESSAGE_EDIT {
			return
		}
		target := enc.GetTargetMessageKey().GetID()
		dec, err := cli.DecryptSecretEncryptedMessage(ctx, v)
		if err != nil {
			w.store.Logger().Error("could not decrypt an edit", "ref", target, "error", err)
			return
		}
		w.revise(target, editedText(dec))
		return
	}

	// The album message brings nothing to capture: it says how many photos are
	// coming.
	if a := msg.GetAlbumMessage(); a != nil {
		w.albumStart(v.Info.ID, int(a.GetExpectedImageCount()+a.GetExpectedVideoCount()))
		return
	}

	in, ok := w.inbound(ctx, cli, v)
	if !ok {
		return
	}

	// A photo of an album joins it instead of being its own note.
	if assoc := msg.GetMessageContextInfo().GetMessageAssociation(); assoc != nil &&
		assoc.GetAssociationType() == waE2E.MessageAssociation_MEDIA_ALBUM &&
		assoc.GetParentMessageKey().GetID() != "" {
		w.albumAdd(assoc.GetParentMessageKey().GetID(), in, v)
		return
	}

	w.capture(ctx, in, v)
}

// inbound normalizes a message: its text, and the image or voice note it
// brings. False: nothing to capture (a sticker, a poll…).
func (w *WhatsApp) inbound(ctx context.Context, cli *whatsmeow.Client, v *events.Message) (channels.Inbound, bool) {
	lang := w.store.Lang()
	msg := v.Message
	from, number := sender(ctx, cli, v, lang)
	in := channels.Inbound{
		Ref:    v.Info.ID,
		From:   from,
		Number: number,
		At:     v.Info.Timestamp,
	}
	switch {
	case msg.GetConversation() != "":
		in.Text = msg.GetConversation()
	case msg.GetExtendedTextMessage() != nil:
		in.Text = msg.GetExtendedTextMessage().GetText()
	case msg.GetImageMessage() != nil:
		in.Text = msg.GetImageMessage().GetCaption()
		if data, err := cli.Download(ctx, msg.GetImageMessage()); err == nil {
			in.Images = append(in.Images, channels.Image{
				Name: "whatsapp" + ext(msg.GetImageMessage().GetMimetype()),
				Data: data,
				Ref:  v.Info.ID,
				Text: msg.GetImageMessage().GetCaption(),
			})
		}
	case msg.GetVideoMessage() != nil:
		in.Text = strings.TrimSpace(msg.GetVideoMessage().GetCaption() + "\n\n" + i18n.Sprintf(lang, "[video on WhatsApp: not attached]"))
	case msg.GetDocumentMessage() != nil:
		d := msg.GetDocumentMessage()
		in.Text = strings.TrimSpace(d.GetCaption() + "\n\n" + i18n.Sprintf(lang, "[document on WhatsApp: %s — not attached]", d.GetFileName()))
	case msg.GetAudioMessage() != nil:
		a := msg.GetAudioMessage()
		if data, err := cli.Download(ctx, a); err == nil {
			in.Audio = &channels.Audio{Name: "voice" + audioExt(a.GetMimetype()), Data: data}
		} else {
			w.store.Logger().Warn("could not download a voice note", "ref", v.Info.ID, "error", err)
			in.Text = i18n.Sprintf(lang, "[voice note on WhatsApp: not attached]")
		}
	default:
		return in, false
	}
	return in, true

}

// capture creates the note and acknowledges receipt on `v`.
func (w *WhatsApp) capture(ctx context.Context, in channels.Inbound, v *events.Message) {
	w.mu.Lock()
	cli, sink := w.client, w.sink
	w.mu.Unlock()
	err := sink.Capture(ctx, kind, in)
	if errors.Is(err, channels.ErrDuplicate) {
		w.store.Logger().Debug("ya capturado", "ref", in.Ref)
		return
	}
	if err != nil {
		w.store.Logger().Error("could not capture", "ref", in.Ref, "from", in.From, "error", err)
		// No 📥: whoever wrote in the group must not believe it got in. And it is
		// said on the channel screen, which is where the lead will look for it.
		why := i18n.Render(err, w.store.Lang())
		w.mu.Lock()
		w.detail = i18n.Errorf("A message from %s could not be captured: %s", in.From, why)
		w.mu.Unlock()
		return
	}
	w.store.Logger().Info("capturado al Dump", "ref", in.Ref, "from", in.From, "images", len(in.Images), "voice", in.Audio != nil)
	if !in.Quiet {
		w.ack(ctx, cli, v)
	}
}

// retract undoes what was captured from a message deleted in the group. If it
// was a photo of an album not captured yet, it is only taken out of the album.
func (w *WhatsApp) retract(id string) {
	if id == "" {
		return
	}
	w.mu.Lock()
	for _, a := range w.albums {
		for i, img := range a.in.Images {
			if img.Ref == id {
				a.in.Images = append(a.in.Images[:i], a.in.Images[i+1:]...)
				w.mu.Unlock()
				return
			}
		}
	}
	sink := w.sink
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := sink.Retract(ctx, kind, id)
	w.store.Logger().Info("mensaje borrado en el grupo", "ref", id, "outcome", string(res), "error", err)
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case err != nil:
		w.detail = i18n.Errorf("A message was deleted in the group and could not be removed from the Dump: %v", err)
	case res == channels.OutcomeKept:
		w.detail = i18n.Errorf("A message whose note was already triaged was deleted in the group: the note is kept.")
	}
}

// revise takes a message's edit to the Dump. If it was a photo of an album not
// captured yet, its caption is changed inside the album.
func (w *WhatsApp) revise(id, text string) {
	if id == "" {
		return
	}
	w.mu.Lock()
	for _, a := range w.albums {
		for i, img := range a.in.Images {
			if img.Ref == id {
				a.in.Images[i].Text = text
				var texts []string
				for _, x := range a.in.Images {
					if t := strings.TrimSpace(x.Text); t != "" {
						texts = append(texts, t)
					}
				}
				a.in.Text = strings.Join(texts, "\n\n")
				w.mu.Unlock()
				return
			}
		}
	}
	sink := w.sink
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := sink.Revise(ctx, kind, id, text)
	w.store.Logger().Info("mensaje editado en el grupo", "ref", id, "outcome", string(res), "error", err)
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case err != nil:
		w.detail = i18n.Errorf("A message was edited in the group and could not be updated in the Dump: %v", err)
	case res == channels.OutcomeKept:
		w.detail = i18n.Errorf("A message whose note was already triaged was edited in the group: the note is kept as it was.")
	}
}

// editedText is the new text of an already decrypted edit. It may come as the
// new message as is, or wrapped as in the old format (a protocol message with
// the edited message inside, sometimes inside `EditedMessage`).
func editedText(m *waE2E.Message) string {
	if inner := m.GetEditedMessage().GetMessage(); inner != nil {
		m = inner
	}
	if p := m.GetProtocolMessage(); p != nil {
		return textOf(p.GetEditedMessage())
	}
	return textOf(m)
}

// textOf is a message's text, whatever its shape: plain text, formatted text
// or the caption of an image, a video or a document.
func textOf(m *waE2E.Message) string {
	switch {
	case m == nil:
		return ""
	case m.GetConversation() != "":
		return m.GetConversation()
	case m.GetExtendedTextMessage() != nil:
		return m.GetExtendedTextMessage().GetText()
	case m.GetImageMessage() != nil:
		return m.GetImageMessage().GetCaption()
	case m.GetVideoMessage() != nil:
		return m.GetVideoMessage().GetCaption()
	case m.GetDocumentMessage() != nil:
		return m.GetDocumentMessage().GetCaption()
	}
	return ""
}

func (w *WhatsApp) albumStart(id string, expected int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.albums == nil {
		w.albums = map[string]*album{}
	}
	a := w.albums[id]
	if a == nil {
		a = &album{}
		w.albums[id] = a
	}
	a.expected = expected
	w.armAlbum(id, a)
}

func (w *WhatsApp) albumAdd(id string, part channels.Inbound, v *events.Message) {
	w.mu.Lock()
	if w.albums == nil {
		w.albums = map[string]*album{}
	}
	a := w.albums[id]
	if a == nil {
		// The photo arrived before the album message: it is opened anyway.
		a = &album{}
		w.albums[id] = a
	}
	if a.first == nil {
		a.first = v
		a.in = channels.Inbound{Ref: id, From: part.From, Number: part.Number, At: part.At}
	}
	if t := strings.TrimSpace(part.Text); t != "" {
		if a.in.Text != "" {
			a.in.Text += "\n\n"
		}
		a.in.Text += t
	}
	a.in.Images = append(a.in.Images, part.Images...)
	a.got++
	done := a.expected > 0 && a.got >= a.expected
	if !done {
		w.armAlbum(id, a)
	}
	w.mu.Unlock()
	if done {
		w.flushAlbum(id)
	}
}

// armAlbum (re)schedules the album's capture in case not all photos arrive.
// Called with `w.mu` held.
func (w *WhatsApp) armAlbum(id string, a *album) {
	if a.timer != nil {
		a.timer.Stop()
	}
	a.timer = time.AfterFunc(albumWait, func() { w.flushAlbum(id) })
}

func (w *WhatsApp) flushAlbum(id string) {
	w.mu.Lock()
	a := w.albums[id]
	delete(w.albums, id)
	w.mu.Unlock()
	if a == nil || a.first == nil {
		return
	}
	if a.timer != nil {
		a.timer.Stop()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	w.capture(ctx, a.in, a.first)
}

// ack acknowledges receipt with a reaction; if WhatsApp does not accept it,
// with a text in the instance's language.
func (w *WhatsApp) ack(ctx context.Context, cli *whatsmeow.Client, v *events.Message) {
	reaction := cli.BuildReaction(v.Info.Chat, v.Info.Sender, v.Info.ID, receivedEmoji)
	if _, err := cli.SendMessage(ctx, v.Info.Chat, reaction); err == nil {
		return
	}
	_, _ = cli.SendMessage(ctx, v.Info.Chat, &waE2E.Message{Conversation: proto.String(i18n.T(w.store.Lang(), receivedText))})
}

// sender is who sent it, as it reads (their WhatsApp name and number), and
// the number alone, digits only ("" when WhatsApp does not give it).
//
// In groups WhatsApp identifies the sender by a LID — an internal id that is not
// their phone — and sometimes brings the number apart (`SenderAlt`). If not, it
// is looked up in the LID → number map whatsmeow keeps; with neither, the name
// without a number is said rather than a number that is nobody's.
func sender(ctx context.Context, cli *whatsmeow.Client, v *events.Message, lang string) (string, string) {
	num := ""
	switch {
	case v.Info.Sender.Server == types.DefaultUserServer:
		num = v.Info.Sender.User
	case v.Info.SenderAlt.Server == types.DefaultUserServer:
		num = v.Info.SenderAlt.User
	case v.Info.Sender.Server == types.HiddenUserServer:
		if pn, err := cli.Store.LIDs.GetPNForLID(ctx, v.Info.Sender.ToNonAD()); err == nil && !pn.IsEmpty() {
			num = pn.User
		} else if v.Info.IsFromMe && cli.Store.ID != nil {
			num = cli.Store.ID.User
		}
	}
	if num == "" {
		if v.Info.PushName != "" {
			return v.Info.PushName + " · WhatsApp", ""
		}
		return i18n.Sprintf(lang, "someone · WhatsApp"), ""
	}
	if v.Info.PushName != "" {
		return fmt.Sprintf("%s (+%s) · WhatsApp", v.Info.PushName, num), num
	}
	return fmt.Sprintf("+%s · WhatsApp", num), num
}

func ext(mime string) string {
	switch mime {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	}
	return ".jpg"
}

// reactConfig is the capture reaction and whether it is on (by default, 💡 on).
func reactConfig(cfg map[string]any) (string, bool) {
	emoji, _ := cfg["react_emoji"].(string)
	if strings.TrimSpace(emoji) == "" {
		emoji = defaultReactEmoji
	}
	on, set := cfg["react_capture"].(bool)
	return emoji, on || !set
}

// sameEmoji compares reactions without the variation selector some clients add.
func sameEmoji(a, b string) bool {
	clean := func(x string) string { return strings.ReplaceAll(strings.TrimSpace(x), "\ufe0f", "") }
	return clean(a) != "" && clean(a) == clean(b)
}

// remember keeps a message a while, in case its owner reacts to it with 💡.
func (w *WhatsApp) remember(v *events.Message) {
	m := v.Message
	if m.GetProtocolMessage() != nil || m.GetSecretEncryptedMessage() != nil || m.GetAlbumMessage() != nil {
		return
	}
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.recent == nil {
		w.recent = map[string]seen{}
	}
	if _, ok := w.recent[v.Info.ID]; !ok {
		w.recentOrder = append(w.recentOrder, v.Info.ID)
	}
	w.recent[v.Info.ID] = seen{ev: v, at: now}
	for len(w.recentOrder) > 0 {
		first := w.recentOrder[0]
		if len(w.recentOrder) <= recentMax && now.Sub(w.recent[first].at) < recentAge {
			break
		}
		delete(w.recent, first)
		w.recentOrder = w.recentOrder[1:]
	}
}

// reaction: the account's owner (from any of their devices) reacting with the
// capture emoji takes the message to the Dump, quietly — answering would
// replace their own reaction. Taking it back undoes it, unless it was already
// turned into work. Somebody else's reactions are nobody's business here.
func (w *WhatsApp) reaction(v *events.Message, r *waE2E.ReactionMessage) {
	if !v.Info.IsFromMe {
		return
	}
	emoji, on := reactConfig(w.store.Config())
	if !on {
		return
	}
	target := r.GetKey().GetID()
	w.mu.Lock()
	got, ok := w.recent[target]
	cli := w.client
	w.mu.Unlock()
	groupID, _ := w.store.Config()["group_id"].(string)
	switch {
	case sameEmoji(r.GetText(), emoji):
		if !ok {
			w.store.Logger().Info("capture reaction on a message not seen", "ref", target)
			w.mu.Lock()
			w.detail = i18n.Errorf("A message marked with %s was not captured: Bubble only sees what arrived while it was connected, for two days.", emoji)
			w.mu.Unlock()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		in, ok := w.inbound(ctx, cli, got.ev)
		if !ok {
			return
		}
		in.Quiet = true
		w.capture(ctx, in, got.ev)
	case strings.TrimSpace(r.GetText()) == "" && ok && got.ev.Info.Chat.String() != groupID:
		w.retract(target)
	}
}

func audioExt(mime string) string {
	switch {
	case strings.Contains(mime, "mp4"), strings.Contains(mime, "m4a"):
		return ".m4a"
	case strings.Contains(mime, "mpeg"):
		return ".mp3"
	case strings.Contains(mime, "wav"):
		return ".wav"
	}
	return ".ogg"
}
