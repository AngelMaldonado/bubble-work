package bubble_test

import (
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// Crafting the hand: the deck is ordered by the Dump's signal, a hold keeps
// a card, a person's edit keeps it too, what is thrown goes to the bottom of
// the deck and comes up again once the rest was drawn, and the hand holds 10.
func TestCraftHand(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	themes, _ := w.app.FindCollectionByNameOrId("dump_themes")
	theme := func(label string) string {
		r := core.NewRecord(themes)
		r.Set("team", team)
		r.Set("label", label)
		if err := w.app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r.Id
	}
	note := func(text, kind, theme, signal string) string {
		it, err := bubble.IdeaCapture(w.app, w.person, team, text, "")
		if err != nil {
			t.Fatal(err)
		}
		r, _ := w.app.FindRecordById("dump_items", it.ID)
		r.Set("kind", kind)
		r.Set("theme", theme)
		r.Set("signal", signal)
		r.Set("labeled_at", time.Now())
		if err := w.app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r.Id
	}
	export, reports := theme("Export"), theme("Reports")
	slow := note("export is slow", "bug", export, "")
	note("export is slow again", "bug", export, slow)
	note("export never ends", "bug", export, slow)
	note("export cuts the last page", "bug", export, "")
	note("rebuild the report query", "chore", reports, "")
	excel := note("export to excel", "request", "", "")
	note("excel please", "request", "", excel)
	note("excel, again", "request", "", excel)
	note("a lone thought", "idea", "", "") // said once, no theme: not a card

	now := time.Now()
	deck, err := bubble.Deck(w.app, team, now)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, c := range deck {
		keys = append(keys, c.Key)
	}
	want := []string{"theme:" + export, "idea:" + excel, "theme:" + reports}
	if len(keys) != 3 || keys[0] != want[0] || keys[1] != want[1] || keys[2] != want[2] {
		t.Fatalf("the deck: %v, want %v", keys, want)
	}

	title := "Mine, by hand"
	mine, err := bubble.PitchWrite(w.app, w.person, "", bubble.PitchEdit{Team: team, Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	got, err := bubble.CraftHand(w.app, w.person, team, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dealt) != 3 || len(got.Thrown) != 0 || len(got.Hand) != 4 {
		t.Fatalf("first craft: dealt %d thrown %d hand %d", len(got.Dealt), len(got.Thrown), len(got.Hand))
	}
	first, _ := bubble.PitchRead(w.app, w.person, got.Dealt[0])
	if !first.Crafted || first.Title != "Export" || first.Kind != "bug" || first.Rank != "J" || first.Appetite != "small" {
		t.Errorf("the strongest card: %+v", first)
	}
	if again, _ := bubble.CraftHand(w.app, w.person, team, got.Dealt, now); len(again.Dealt) != 0 || len(again.Thrown) != 0 {
		t.Errorf("holding everything changed the hand: %+v", again)
	}

	// A person's edit makes the card theirs.
	excelPitch, _ := bubble.PitchRead(w.app, w.person, got.Dealt[1])
	edited := "Excel export, shaped"
	if p, err := bubble.PitchWrite(w.app, w.person, excelPitch.ID, bubble.PitchEdit{Title: &edited}); err != nil || p.Crafted {
		t.Fatalf("an edit kept it crafted: %+v, %v", p, err)
	}
	// Hold Export; Reports is thrown, and with nothing else in the deck it
	// comes back from the bottom.
	later := now.Add(time.Minute)
	got, err = bubble.CraftHand(w.app, w.person, team, []string{first.ID}, later)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Thrown) != 1 || got.Thrown[0] != "Reports" || len(got.Dealt) != 1 {
		t.Fatalf("hold and draw: %+v", got)
	}
	if n, _ := w.app.CountRecords("hand_discards", dbx.HashExp{"team": team}); n != 1 {
		t.Errorf("the thrown card is not remembered: %d", n)
	}
	ids := map[string]bool{}
	for _, p := range got.Hand {
		ids[p.ID] = true
	}
	if !ids[mine.ID] || !ids[excelPitch.ID] || !ids[first.ID] {
		t.Error("crafting threw away a held, written or edited card")
	}

	// A new theme is drawn before what was thrown.
	fresh := theme("Onboarding")
	note("new customers get lost", "request", fresh, "")
	got, err = bubble.CraftHand(w.app, w.person, team, nil, later.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dealt) == 0 {
		t.Fatal("nothing dealt")
	}
	if p, _ := bubble.PitchRead(w.app, w.person, got.Dealt[0]); p.Title != "Onboarding" {
		t.Errorf("a card never thrown comes before the thrown ones; first dealt %q", p.Title)
	}

	// The hand holds 10.
	for i := 0; ; i++ {
		name := "filler"
		if _, err := bubble.PitchWrite(w.app, w.person, "", bubble.PitchEdit{Team: team, Title: &name}); err != nil {
			n, _ := w.app.CountRecords("pitches", dbx.HashExp{"team": team, "status": "draft"})
			if n != bubble.HandSize {
				t.Errorf("refused at %d drafts: %v", n, err)
			}
			break
		}
		if i > 20 {
			t.Fatal("the hand has no limit")
		}
	}
}
