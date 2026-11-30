package devdemo

import (
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The story Dump hangs together (every repeat follows its original, in its
// theme and kind), feeds a deck that fills a hand, and resetting the game
// takes the demo's cards, what was thrown and its captures away: never a
// person's own pitch.
func TestDemoStory(t *testing.T) {
	themes := map[string]bool{}
	for _, th := range storyThemes {
		if themes[th.key] {
			t.Errorf("theme %q twice", th.key)
		}
		themes[th.key] = true
	}
	seen := map[string]demoItem{}
	for _, it := range storyItems {
		if _, dup := seen[it.key]; dup {
			t.Errorf("item %q twice", it.key)
		}
		if it.theme != "" && !themes[it.theme] {
			t.Errorf("%s: no theme %q", it.key, it.theme)
		}
		if it.repeatOf != "" {
			o, ok := seen[it.repeatOf]
			if !ok || o.theme != it.theme || o.kind != it.kind {
				t.Errorf("%s repeats %q, which is not an earlier item of its theme and kind", it.key, it.repeatOf)
			}
		}
		seen[it.key] = it
	}

	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { time.Sleep(2100 * time.Millisecond); _ = testapp.Close(app) })
	if _, err := core.NewMigrationsRunner(app, core.AppMigrations).Up(); err != nil {
		t.Fatal(err)
	}
	tr, _ := tree.New(t.TempDir())
	bubble.Register(app, tr)
	users, _ := app.FindCollectionByNameOrId("users")
	u := core.NewRecord(users)
	u.Set("email", "lead@example.com")
	u.Set("name", "Lead")
	u.Set("role", "lead")
	u.Set("verified", true)
	u.SetPassword("longpassword1")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	team, err := bubble.CreateTeam(app, u, "Equipo", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.CreateWorkspace(app, u, "Ruta", "ruta", team.Id); err != nil {
		t.Fatal(err)
	}
	title := "a pitch of my own"
	mine, err := bubble.PitchWrite(app, u, "", bubble.PitchEdit{Team: team.Id, Title: &title})
	if err != nil {
		t.Fatal(err)
	}

	k := &kit{app: app}
	if err := k.resetGame(team.Id); err != nil {
		t.Fatal(err)
	}
	if err := k.seedSet(u, team.Id, true, storyThemes, storyItems); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	deck, err := bubble.Deck(app, team.Id, now)
	if err != nil || len(deck) < bubble.HandSize {
		t.Fatalf("the story's deck has %d cards (%v)", len(deck), err)
	}
	got, err := bubble.CraftHand(app, u, team.Id, nil, now)
	if err != nil || len(got.Dealt) != bubble.HandSize-1 {
		t.Fatalf("crafting from the story dealt %d (%v)", len(got.Dealt), err)
	}
	if _, err := bubble.CraftHand(app, u, team.Id, nil, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, _ := app.CountRecords("hand_discards", dbx.HashExp{"team": team.Id}); n == 0 {
		t.Fatal("nothing thrown to the bottom of the deck")
	}

	if err := k.resetGame(team.Id); err != nil {
		t.Fatal(err)
	}
	if list, _ := bubble.Pitches(app, u, team.Id, ""); len(list) != 1 || list[0].ID != mine.ID {
		t.Errorf("reset left %d pitches", len(list))
	}
	if n, _ := app.CountRecords("hand_discards", dbx.HashExp{"team": team.Id}); n != 0 {
		t.Errorf("reset left %d thrown cards", n)
	}
	if n, _ := app.CountRecords("dump_items", dbx.NewExp("source_ref LIKE 'demo-dump-%'")); n != 0 {
		t.Errorf("reset left %d demo captures", n)
	}
}
