package migrations

import (
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"slices"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

// Every team comes out of the cycles migration with a cycle: one without a
// cadence gets six weeks and two of cooldown from this week's Monday; one that
// had a cadence keeps its length and start, and gets the cooldown.
func TestCyclesMigration(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer testapp.Close(app)
	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	if _, err := runner.Up(); err != nil {
		t.Fatal(err)
	}
	for reverted := []string{}; !slices.Contains(reverted, "1788557000_cycles.go"); {
		r, err := runner.Down(1)
		if err != nil || len(r) == 0 {
			t.Fatalf("never reached the cycles migration (%v)", err)
		}
		reverted = append(reverted, r...)
	}

	teams, _ := app.FindCollectionByNameOrId("teams")
	bare := core.NewRecord(teams)
	bare.Set("name", "Without")
	timed := core.NewRecord(teams)
	timed.Set("name", "With")
	timed.Set("iteration_weeks", 2)
	timed.Set("iteration_start", "2026-10-07 00:00:00.000Z")
	for _, r := range []*core.Record{bare, timed} {
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := runner.Up(); err != nil {
		t.Fatal(err)
	}
	bare, _ = app.FindRecordById("teams", bare.Id)
	timed, _ = app.FindRecordById("teams", timed.Id)

	start := bare.GetDateTime("cycle_start").Time()
	if bare.GetInt("cycle_weeks") != 6 || bare.GetInt("cooldown_weeks") != 2 || start.Weekday() != time.Monday {
		t.Errorf("without a cadence: %d weeks, %d cooldown, from %v (%s)",
			bare.GetInt("cycle_weeks"), bare.GetInt("cooldown_weeks"), start, start.Weekday())
	}
	if time.Since(start) > 7*24*time.Hour || time.Since(start) < 0 {
		t.Errorf("without a cadence it starts %v, want this week's Monday", start)
	}
	if timed.GetInt("cycle_weeks") != 2 || timed.GetDateTime("cycle_start").Time().Format("2006-01-02") != "2026-10-07" ||
		timed.GetInt("cooldown_weeks") != 2 {
		t.Errorf("with a cadence: %d weeks from %v, %d cooldown; want 2 from 2026-10-07, 2",
			timed.GetInt("cycle_weeks"), timed.GetDateTime("cycle_start"), timed.GetInt("cooldown_weeks"))
	}
}
