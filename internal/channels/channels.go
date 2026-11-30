// Package channels is where what is not written in the app enters the Dump.
//
// A channel is a COMPILED plugin: a package that registers itself with
// `Register` from its `init`, and that the binary includes with an import. It
// is not Go's `plugin` package — it only works on Linux and breaks between
// versions — nor a separate service: a channel living in another process is
// another process to deploy and watch. If it is ever needed, a generic
// "webhook" channel fits this same interface.
//
// The channel does not know what the Dump is, and the Dump does not know what
// WhatsApp is: a channel hands normalized messages (`Inbound`) to a `Sink`, and
// the core turns them into notes.
package channels

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"sync"
	"time"
)

// Inbound is a message that arrived through a channel, already normalized.
type Inbound struct {
	// Ref is the message's id in its channel: what prevents capturing it twice.
	Ref string
	// From is who sent it, said as the channel says it ("Ana (+52 55…)").
	From string
	// Number is the sender's phone, digits only, when the channel knows it:
	// how the capture is signed by the person who linked that number.
	Number string
	Text   string
	Images []Image
	// Audio is a voice note: kept on the item and transcribed by the core.
	Audio *Audio
	// Quiet: captured without acknowledging it back in the chat (a 💡
	// reaction: answering would replace the person's own reaction).
	Quiet bool
	At    time.Time
}

// Audio is a voice note attached to a message.
type Audio struct {
	Name string
	Data []byte
}

// Image is an image attached to a message.
type Image struct {
	Name string
	Data []byte
	// Ref is the message that brought it, when it is not the whole note's (a
	// photo of an album): deleting that message removes only this image.
	Ref string
	// Text is that image's caption, so it can be rewritten if edited.
	Text string
}

// Sink receives what arrives. Returns `ErrDuplicate` if that message already
// came in.
type Sink interface {
	Capture(ctx context.Context, kind string, in Inbound) error
	// Retract undoes what was captured from a message deleted in its channel.
	// A note already triaged is not touched: there is work on it already.
	Retract(ctx context.Context, kind string, ref string) (Outcome, error)
	// Revise rewrites the text of a message edited in its channel, with the
	// same rule: a note already triaged is not touched.
	Revise(ctx context.Context, kind string, ref string, text string) (Outcome, error)
}

// Outcome says what was done with a deleted or edited message.
type Outcome string

const (
	OutcomeNone    Outcome = "none"    // there was nothing of that message
	OutcomeDeleted Outcome = "deleted" // the note was deleted
	OutcomeTrimmed Outcome = "trimmed" // an image was removed from the note
	OutcomeUpdated Outcome = "updated" // the note's text was rewritten
	OutcomeKept    Outcome = "kept"    // the note was already triaged and is kept
)

// Status is how a channel is now, to show it.
type Status struct {
	Kind    string `json:"kind"`
	Enabled bool   `json:"enabled"`
	// disabled · unlinked · pairing · connecting · connected · error
	State  string         `json:"state"`
	Detail string         `json:"detail,omitempty"`
	Extra  map[string]any `json:"extra,omitempty"`
	// Note is Detail as a translatable message (i18n.Errorf); the manager
	// renders it into Detail in the reader's language.
	Note error `json:"-"`
	// QR is the code to scan while linking. It is not in the JSON: it is
	// served as an image, so the client needs no QR library.
	QR string `json:"-"`
}

// Store is what a channel may read and write of its row in `channels`.
type Store interface {
	Config() map[string]any
	SaveConfig(cfg map[string]any) error
	// Logger writes to the app's logs (Dashboard → Logs), with the channel
	// already said. What happens to a message has to be visible later.
	Logger() *slog.Logger
	// Lang is the instance's language: what the channel writes into the Dump
	// or sends back is in it.
	Lang() string
}

// Channel is a channel. `Start` is called when it is switched on and when the
// server starts with it on; `Stop`, when it is switched off and on shutdown.
type Channel interface {
	Kind() string
	Start(ctx context.Context, sink Sink) error
	Stop()
	Status() Status
	// Action is what is specific to each channel — linking, picking a group —,
	// with its body in JSON. The routes are generic: `POST /api/channels/{kind}/{action}`.
	Action(ctx context.Context, action string, body json.RawMessage) (any, error)
}

// Factory builds a channel with the directory where it can keep its own things
// (credentials, session) and its configuration.
type Factory func(dataDir string, store Store) Channel

var (
	mu       sync.Mutex
	registry = map[string]Factory{}
)

// Register adds a channel type. Called from the plugin's `init`.
func Register(kind string, f Factory) {
	mu.Lock()
	defer mu.Unlock()
	registry[kind] = f
}

// Kinds are the types compiled into this binary, in order.
func Kinds() []string {
	mu.Lock()
	defer mu.Unlock()
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func factory(kind string) (Factory, bool) {
	mu.Lock()
	defer mu.Unlock()
	f, ok := registry[kind]
	return f, ok
}
