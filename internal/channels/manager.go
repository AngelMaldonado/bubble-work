package channels

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// ErrDuplicate: that message already entered the Dump.
var ErrDuplicate = errors.New("already captured")

// Manager switches on, switches off and exposes the channels compiled into the
// binary.
//
// A channel belongs to a TEAM: each team connects its own (its own linked
// WhatsApp account, its own group), and what comes in goes to that team's
// Dump. So ideas stay in their context, and a personal team does not go
// through anybody else's phone. The key of what runs is team + type.
type Manager struct {
	app     core.App
	mu      sync.Mutex
	running map[string]Channel
}

func key(team, kind string) string { return team + "/" + kind }

// Mount mounts the channels on the app: switches them on when the server
// starts if they were on, switches them off on shutdown, and publishes their
// routes.
func Mount(app core.App) *Manager {
	m := &Manager{app: app, running: map[string]Channel{}}

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if rows, err := app.FindRecordsByFilter("channels", "enabled = true", "created", 0, 0); err == nil {
			for _, row := range rows {
				team, kind := row.GetString("team"), row.GetString("kind")
				if err := m.start(team, kind); err != nil {
					app.Logger().Error("channel did not start", "team", team, "kind", kind, "error", err)
				}
			}
		}

		lead := apis.RequireAuth("users")
		se.Router.GET("/api/channels", m.list).Bind(lead)
		se.Router.POST("/api/channels/{kind}/enable", m.enable).Bind(lead)
		se.Router.POST("/api/channels/{kind}/disable", m.disable).Bind(lead)
		se.Router.GET("/api/channels/{kind}/qr.png", m.qr).Bind(lead)
		se.Router.POST("/api/channels/{kind}/{action}", m.action).Bind(lead)
		return se.Next()
	})
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		m.mu.Lock()
		for _, ch := range m.running {
			ch.Stop()
		}
		m.running = map[string]Channel{}
		m.mu.Unlock()
		return e.Next()
	})
	return m
}

// Channels belong to a team: a lead of that team connects them. A channel
// decides what enters the team's Dump, and carries an account's credentials.
// `?team=` says which team; without it, the requester's default team.
func teamLead(e *core.RequestEvent) (string, error) {
	denied := i18n.Errorf("only a lead of the team connects its channel")
	if e.Auth == nil || e.Auth.Collection().Name != "users" {
		return "", e.ForbiddenError(denied.Error(), denied)
	}
	team := e.Request.URL.Query().Get("team")
	if team == "" {
		team = bubble.DefaultTeam(e.App, e.Auth)
	}
	if team == "" || !bubble.LeadsTeam(e.App, e.Auth, team) {
		return "", e.ForbiddenError(denied.Error(), denied)
	}
	return team, nil
}

// row fetches (or creates, switched off) the row of a team's channel type.
func (m *Manager) row(team, kind string) (*core.Record, error) {
	if r, err := m.app.FindFirstRecordByFilter("channels", "team = {:t} && kind = {:k}",
		map[string]any{"t": team, "k": kind}); err == nil {
		return r, nil
	}
	col, err := m.app.FindCollectionByNameOrId("channels")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("team", team)
	r.Set("kind", kind)
	r.Set("enabled", false)
	r.Set("config", map[string]any{})
	return r, m.app.Save(r)
}

type rowStore struct {
	m    *Manager
	team string
	kind string
}

func (s rowStore) Config() map[string]any {
	r, err := s.m.row(s.team, s.kind)
	out := map[string]any{}
	if err != nil {
		return out
	}
	_ = r.UnmarshalJSONField("config", &out)
	return out
}

func (s rowStore) Logger() *slog.Logger {
	return s.m.app.Logger().With("channel", s.kind, "team", s.team)
}

func (s rowStore) Lang() string { return bubble.InstanceLang(s.m.app) }

func (s rowStore) SaveConfig(cfg map[string]any) error {
	r, err := s.m.row(s.team, s.kind)
	if err != nil {
		return err
	}
	r.Set("config", cfg)
	return s.m.app.Save(r)
}

// sessionDir is where a channel keeps its session: one directory per team.
// The session that existed before teams (`channels/<file>`) moves to the first
// team that starts that type, so as not to ask for another QR on update.
func (m *Manager) sessionDir(team, kind string) (string, error) {
	base := filepath.Join(m.app.DataDir(), "channels")
	dir := filepath.Join(base, team)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	legacy := filepath.Join(base, kind+".db")
	if _, err := os.Stat(legacy); err == nil {
		if _, err := os.Stat(filepath.Join(dir, kind+".db")); os.IsNotExist(err) {
			for _, suffix := range []string{"", "-wal", "-shm"} {
				if _, err := os.Stat(legacy + suffix); err == nil {
					if err := os.Rename(legacy+suffix, filepath.Join(dir, kind+".db"+suffix)); err != nil {
						return "", err
					}
				}
			}
		}
	}
	return dir, nil
}

func (m *Manager) start(team, kind string) error {
	f, ok := factory(kind)
	if !ok {
		return i18n.Errorf("this binary does not bring the channel %q", kind)
	}
	m.mu.Lock()
	if _, on := m.running[key(team, kind)]; on {
		m.mu.Unlock()
		return nil
	}
	dir, err := m.sessionDir(team, kind)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	ch := f(dir, rowStore{m, team, kind})
	m.running[key(team, kind)] = ch
	m.mu.Unlock()
	return ch.Start(context.Background(), &sink{m.app, team, kind})
}

func (m *Manager) stop(team, kind string) {
	m.mu.Lock()
	ch := m.running[key(team, kind)]
	delete(m.running, key(team, kind))
	m.mu.Unlock()
	if ch != nil {
		ch.Stop()
	}
}

// status is how a channel is, its detail in `lang`.
func (m *Manager) status(team, kind, lang string) Status {
	m.mu.Lock()
	ch := m.running[key(team, kind)]
	m.mu.Unlock()
	if ch != nil {
		st := ch.Status()
		st.Kind, st.Enabled = kind, true
		if st.Note != nil {
			st.Detail = i18n.Render(st.Note, lang)
		}
		return st
	}
	// Off, there is no plugin to ask; what is known from before (the linked
	// number, the group) is in its configuration, and is said.
	st := Status{Kind: kind, State: "disabled"}
	if r, err := m.app.FindFirstRecordByFilter("channels", "team = {:t} && kind = {:k}",
		map[string]any{"t": team, "k": kind}); err == nil {
		cfg := map[string]any{}
		_ = r.UnmarshalJSONField("config", &cfg)
		extra := map[string]any{}
		for _, k := range publicConfig {
			if v, ok := cfg[k]; ok && v != nil && v != "" {
				extra[k] = v
			}
		}
		if len(extra) > 0 {
			st.Extra = extra
		}
	}
	return st
}

// publicConfig: what of a channel's configuration can be shown to whoever
// manages it even when off. Never credentials.
var publicConfig = []string{"account", "push_name", "group_id", "group_name"}

func (m *Manager) list(e *core.RequestEvent) error {
	team, err := teamLead(e)
	if err != nil {
		return err
	}
	out := []Status{}
	for _, kind := range Kinds() {
		out = append(out, m.status(team, kind, bubble.RequestLang(e)))
	}
	return e.JSON(http.StatusOK, out)
}

func (m *Manager) enable(e *core.RequestEvent) error {
	team, err := teamLead(e)
	if err != nil {
		return err
	}
	kind := e.Request.PathValue("kind")
	if _, ok := factory(kind); !ok {
		return e.NotFoundError("", nil)
	}
	r, err := m.row(team, kind)
	if err != nil {
		return err
	}
	r.Set("enabled", true)
	// What comes in is captured in the name of whoever connects the channel.
	r.Set("owner", e.Auth.Id)
	if err := m.app.Save(r); err != nil {
		return err
	}
	if err := m.start(team, kind); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, m.status(team, kind, bubble.RequestLang(e)))
}

func (m *Manager) disable(e *core.RequestEvent) error {
	team, err := teamLead(e)
	if err != nil {
		return err
	}
	kind := e.Request.PathValue("kind")
	r, err := m.row(team, kind)
	if err != nil {
		return e.NotFoundError("", err)
	}
	r.Set("enabled", false)
	if err := m.app.Save(r); err != nil {
		return err
	}
	m.stop(team, kind)
	return e.JSON(http.StatusOK, m.status(team, kind, bubble.RequestLang(e)))
}

// qr serves the linking code as a PNG. It is generated on the server so the
// client does not load a QR library just for this screen.
func (m *Manager) qr(e *core.RequestEvent) error {
	team, err := teamLead(e)
	if err != nil {
		return err
	}
	st := m.status(team, e.Request.PathValue("kind"), bubble.RequestLang(e))
	if st.QR == "" {
		err := i18n.Errorf("there is no code to scan right now")
		return e.NotFoundError(err.Error(), err)
	}
	png, err := qrcode.Encode(st.QR, qrcode.Medium, 320)
	if err != nil {
		return err
	}
	h := e.Response.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", "no-store")
	_, err = e.Response.Write(png)
	return err
}

func (m *Manager) action(e *core.RequestEvent) error {
	team, err := teamLead(e)
	if err != nil {
		return err
	}
	kind := e.Request.PathValue("kind")
	m.mu.Lock()
	ch := m.running[key(team, kind)]
	m.mu.Unlock()
	if ch == nil {
		err := i18n.Errorf("the channel is off: switch it on first")
		return e.BadRequestError(err.Error(), err)
	}
	var buf bytes.Buffer
	if e.Request.Body != nil {
		_, _ = buf.ReadFrom(http.MaxBytesReader(e.Response, e.Request.Body, 64<<10))
	}
	out, err := ch.Action(e.Request.Context(), e.Request.PathValue("action"), json.RawMessage(buf.Bytes()))
	if err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	if out == nil {
		out = m.status(team, kind, bubble.RequestLang(e))
	}
	return e.JSON(http.StatusOK, out)
}

// sink turns a message into a note in ITS team's Dump.
type sink struct {
	app  core.App
	team string
	kind string
}

// noteMax is the cap of `dump_items.note`: the first line goes there, whole in
// the body.
const noteMax = 200

func (s *sink) Capture(_ context.Context, kind string, in Inbound) error {
	if in.Ref != "" {
		if _, err := s.app.FindFirstRecordByFilter("dump_items",
			"team = {:t} && source = {:k} && source_ref = {:r}", map[string]any{"t": s.team, "k": kind, "r": in.Ref}); err == nil {
			return ErrDuplicate
		}
	}
	ch, err := s.app.FindFirstRecordByFilter("channels", "team = {:t} && kind = {:k}",
		map[string]any{"t": s.team, "k": kind})
	if err != nil {
		return err
	}
	owner := ch.GetString("owner")
	if owner == "" {
		return i18n.Errorf("the channel has nobody to capture in the name of: switch it on again")
	}
	col, err := s.app.FindCollectionByNameOrId("dump_items")
	if err != nil {
		return err
	}

	text := strings.TrimSpace(in.Text)
	note := firstLine(text)
	lang := bubble.InstanceLang(s.app)
	if note == "" && in.Audio != nil {
		note = truncate(bubble.VoicePlaceholder(lang, truncate(in.From, 200)), noteMax)
	}
	if note == "" {
		note = i18n.Sprintf(lang, "Image from %s", in.From)
	}
	r := core.NewRecord(col)
	r.Set("note", note)
	r.Set("body", text)
	// Signed by whoever linked the sender's number, if they are in this team;
	// otherwise by whoever linked the channel, with the sender unknown.
	signer, unknown := bubble.CaptureSender(s.app, s.team, owner, in.Number)
	r.Set("captured_by", signer)
	r.Set("sender_unknown", unknown)
	r.Set("team", s.team)
	r.Set("source", kind)
	r.Set("source_ref", in.Ref)
	r.Set("source_from", truncate(in.From, 200))
	var files []*filesystem.File
	for _, img := range in.Images {
		f, err := filesystem.NewFileFromBytes(img.Data, img.Name)
		if err == nil {
			files = append(files, f)
		}
	}
	if len(files) > 0 {
		r.Set("files", files)
	}
	if in.Audio != nil {
		if f, err := filesystem.NewFileFromBytes(in.Audio.Data, in.Audio.Name); err == nil {
			r.Set("audio", f)
			r.Set("transcript_state", "pending")
		}
	}
	if err := s.app.Save(r); err != nil {
		return err
	}
	// Transcribing takes seconds and may fail: never in the way of the capture.
	if in.Audio != nil {
		id := r.Id
		go func() { _ = bubble.TranscribeIdea(s.app, id) }()
	}
	// Which message brought each file: PocketBase stores the files in the order
	// they were given, so the i-th final name is the i-th image.
	names := r.GetStringSlice("files")
	var parts []map[string]string
	for i, name := range names {
		if i < len(in.Images) && in.Images[i].Ref != "" {
			parts = append(parts, map[string]string{"ref": in.Images[i].Ref, "file": name, "text": in.Images[i].Text})
		}
	}
	if len(parts) > 0 {
		r.Set("source_parts", parts)
	}
	// The images are CITED in the body, as when pasting them in a note: the note
	// shows its markdown, and an attached file nobody cites is not seen. Its
	// final name is only known after saving — PocketBase adds a suffix — so it
	// goes in a second write. The alt text stays `imagen`: Retract and Revise
	// find the citation by its exact text, in notes already stored.
	if len(names) > 0 {
		var b strings.Builder
		b.WriteString(text)
		for _, name := range names {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			fmt.Fprintf(&b, "![imagen](/api/files/dump_items/%s/%s)", r.Id, name)
		}
		r.Set("body", b.String())
		return s.app.Save(r)
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return truncate(strings.TrimSpace(s), noteMax)
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// Retract undoes what was captured from a message deleted in the channel.
//
// If the message is the whole note's, the note is deleted. If it is a piece — a
// photo of an album — that image, its citation in the body and its piece are
// removed; if the note is left with no images or text, it is deleted. A note
// already triaged (turned into a thread or bubble) is not touched: there is work
// on it already, and deleting a message in a chat is not deciding that work is
// surplus.
func (s *sink) Retract(_ context.Context, kind, ref string) (Outcome, error) {
	if ref == "" {
		return OutcomeNone, nil
	}
	r, err := s.app.FindFirstRecordByFilter("dump_items",
		"team = {:t} && source = {:k} && (source_ref = {:r} || source_parts ~ {:r})",
		map[string]any{"t": s.team, "k": kind, "r": ref})
	if err != nil {
		return OutcomeNone, nil
	}
	if r.GetString("thread") != "" || r.GetString("bubble") != "" {
		return OutcomeKept, nil
	}
	if r.GetString("source_ref") == ref {
		return OutcomeDeleted, s.app.Delete(r)
	}

	var parts []map[string]string
	_ = r.UnmarshalJSONField("source_parts", &parts)
	file := ""
	kept := parts[:0]
	for _, p := range parts {
		if p["ref"] == ref {
			file = p["file"]
			continue
		}
		kept = append(kept, p)
	}
	if file == "" {
		return OutcomeNone, nil
	}
	files := []string{}
	for _, f := range r.GetStringSlice("files") {
		if f != file {
			files = append(files, f)
		}
	}
	cite := fmt.Sprintf("![imagen](/api/files/dump_items/%s/%s)", r.Id, file)
	body := strings.TrimSpace(strings.ReplaceAll(r.GetString("body"), cite, ""))
	for strings.Contains(body, "\n\n\n") {
		body = strings.ReplaceAll(body, "\n\n\n", "\n\n")
	}
	if len(files) == 0 && body == "" {
		return OutcomeDeleted, s.app.Delete(r)
	}
	// `files-` removes that file from the record and from storage.
	r.Set("files-", []string{file})
	r.Set("body", body)
	r.Set("source_parts", kept)
	return OutcomeTrimmed, s.app.Save(r)
}

// Revise rewrites the text of a message edited in the channel.
//
// If the message is the note's, its text becomes the new one. If it is a piece
// (the caption of an album photo), that caption is rewritten and the note's text
// is recomposed from all the pieces. The images stay cited below, as when
// captured.
func (s *sink) Revise(_ context.Context, kind, ref, text string) (Outcome, error) {
	if ref == "" {
		return OutcomeNone, nil
	}
	r, err := s.app.FindFirstRecordByFilter("dump_items",
		"team = {:t} && source = {:k} && (source_ref = {:r} || source_parts ~ {:r})",
		map[string]any{"t": s.team, "k": kind, "r": ref})
	if err != nil {
		return OutcomeNone, nil
	}
	if r.GetString("thread") != "" || r.GetString("bubble") != "" {
		return OutcomeKept, nil
	}
	text = strings.TrimSpace(text)

	var parts []map[string]string
	_ = r.UnmarshalJSONField("source_parts", &parts)
	matched := false
	for _, p := range parts {
		if p["ref"] == ref {
			p["text"] = text
			matched = true
		}
	}
	if matched {
		var texts []string
		for _, p := range parts {
			if t := strings.TrimSpace(p["text"]); t != "" {
				texts = append(texts, t)
			}
		}
		text = strings.Join(texts, "\n\n")
		r.Set("source_parts", parts)
	} else if r.GetString("source_ref") != ref {
		return OutcomeNone, nil
	}

	var b strings.Builder
	b.WriteString(text)
	for _, name := range r.GetStringSlice("files") {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "![imagen](/api/files/dump_items/%s/%s)", r.Id, name)
	}
	note := firstLine(text)
	if note == "" {
		note = r.GetString("note")
	}
	r.Set("note", note)
	r.Set("body", b.String())
	return OutcomeUpdated, s.app.Save(r)
}
