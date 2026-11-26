package devdemo

import (
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

// The busy Dump has what the map is meant to show: signals with repeats,
// every fade, a pinned theme, unread items and one in the global bucket. And
// clearing takes only the demo's rows away.
func TestDemoDump(t *testing.T) {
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
	mine, _ := bubble.IdeaCapture(app, u, team.Id, "a real idea, not the demo's", "")

	k := &kit{app: app}
	if err := k.seedDump(u, team.Id, true); err != nil {
		t.Fatal(err)
	}
	ideas, err := bubble.Ideas(app, u, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	fades, repeats, unread, bucket := map[string]int{}, 0, 0, 0
	for _, i := range ideas {
		fades[i.Fade]++
		repeats += i.Repeats
		if i.ID != mine.ID && i.Kind == "" {
			unread++
		}
		if i.Team == "" {
			bucket++
		}
	}
	if fades[bubble.FadeFresh] == 0 || fades[bubble.FadeFaint] == 0 || fades[bubble.FadeArchived] == 0 {
		t.Errorf("every fade should be there: %v", fades)
	}
	if repeats != 6 || unread != 2 || bucket != 1 {
		t.Errorf("repeats %d (want 6), unread %d (want 2), bucket %d (want 1)", repeats, unread, bucket)
	}

	if err := k.clearDump(team.Id); err != nil {
		t.Fatal(err)
	}
	left, _ := bubble.Ideas(app, u, "", "", false)
	if len(left) != 1 || left[0].ID != mine.ID {
		t.Errorf("clearing left %d items, want only the real one", len(left))
	}
	if n, _ := app.CountRecords("dump_themes"); n != 0 {
		t.Errorf("clearing left %d demo themes", n)
	}
}

// The dealt betting table has a card in every place: the hand, the felt and
// the pot; clearing takes only the demo's pitches (and their bubbles) away.
func TestDemoBetting(t *testing.T) {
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
	if _, err := bubble.CreateWorkspace(app, u, "Web", "web", team.Id); err != nil {
		t.Fatal(err)
	}
	title := "a real pitch, not the demo's"
	mine, err := bubble.PitchWrite(app, u, "", bubble.PitchEdit{Team: team.Id, Title: &title})
	if err != nil {
		t.Fatal(err)
	}

	k := &kit{app: app}
	if err := k.deal(u, team.Id); err != nil {
		t.Fatal(err)
	}
	list, err := bubble.Pitches(app, u, team.Id, "")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]int{}
	for _, p := range list {
		by[p.Status]++
		if p.Status == "bet" && (p.BetCycle == 0 || len(p.Owners) == 0) {
			t.Errorf("a bet without its cycle or owners: %+v", p)
		}
	}
	if n, _ := app.CountRecords("threads"); n < 2 {
		t.Errorf("the bets were not broken down: %d threads", n)
	}
	if by["draft"] < 3 || by["ready"] != 3 || by["bet"] < 2 {
		t.Errorf("the table as dealt: %v", by)
	}
	if err := k.clearBetting(team.Id); err != nil {
		t.Fatal(err)
	}
	if list, _ := bubble.Pitches(app, u, team.Id, ""); len(list) != 1 || list[0].ID != mine.ID {
		t.Errorf("clearing left %d pitches", len(list))
	}
	if n, _ := app.CountRecords("threads"); n != 0 {
		t.Errorf("clearing left %d threads of the bets", n)
	}
	if n, _ := app.CountRecords("bubbles", dbx.NewExp("pitch != ''")); n != 0 {
		t.Errorf("clearing left %d bet bubbles", n)
	}
}
