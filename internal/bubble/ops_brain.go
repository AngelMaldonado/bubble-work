package bubble

import (
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The Brain is each person's private scratchpad: quick dumps, their grills and
// their My space notes. Nobody else sees it, not even a global lead; the
// Watcher and the Dumper never read it; it warms nothing. Something leaves it
// only when its owner sends it to the Dump or makes it a thread.
//
// A quick dump is a `personal_notes` row with `kind = dump`: it stays off the
// My space canvas until its owner makes it a note.

// BrainCapture writes a quick dump in the person's Brain: the first line is
// its title, the whole text its body.
func BrainCapture(app core.App, auth *core.Record, text string) (SpaceNote, error) {
	if !isPersonAuth(auth) {
		return SpaceNote{}, ErrNotAPerson
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return SpaceNote{}, i18n.Errorf("a dump needs something in it")
	}
	title, _, _ := strings.Cut(text, "\n")
	if r := []rune(strings.TrimSpace(title)); len(r) > 150 {
		title = string(r[:149]) + "…"
	}
	col, err := app.FindCollectionByNameOrId("personal_notes")
	if err != nil {
		return SpaceNote{}, err
	}
	r := core.NewRecord(col)
	r.Set("owner", auth.Id)
	r.Set("kind", "dump")
	r.Set("title", strings.TrimSpace(title))
	if text != strings.TrimSpace(title) {
		r.Set("body", text)
	}
	if err := app.Save(r); err != nil {
		return SpaceNote{}, err
	}
	return spaceOf(r), nil
}
