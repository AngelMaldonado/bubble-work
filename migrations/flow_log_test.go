package migrations

import (
	"slices"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

func groupsOf(t *testing.T, app core.App, ws string) []string {
	t.Helper()
	rows, err := app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0, dbx.Params{"ws": ws})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range rows {
		out = append(out, r.GetString("group"))
	}
	return out
}

// An existing workspace with the old three states gets Committed and Review in
// group order; seeding twice adds nothing; going down removes them again and
// takes `review` and `state-changed` out of the schema.
func TestFlowLogSeedsExistingWorkspaces(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ResetBootstrapState()
	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	if _, err := runner.Up(); err != nil {
		t.Fatal(err)
	}

	teams, _ := app.FindCollectionByNameOrId("teams")
	team := core.NewRecord(teams)
	team.Set("name", "Equipo")
	if err := app.Save(team); err != nil {
		t.Fatal(err)
	}
	wsCol, _ := app.FindCollectionByNameOrId("workspaces")
	ws := core.NewRecord(wsCol)
	ws.Set("name", "Alpha")
	ws.Set("slug", "alpha")
	ws.Set("repo_path", "alpha")
	ws.Set("team", team.Id)
	if err := app.Save(ws); err != nil {
		t.Fatal(err)
	}
	statesCol, _ := app.FindCollectionByNameOrId("states")
	for i, s := range [][2]string{{"Por hacer", "backlog"}, {"En curso", "started"}, {"Hecho", "completed"}} {
		r := core.NewRecord(statesCol)
		r.Set("workspace", ws.Id)
		r.Set("name", s[0])
		r.Set("group", s[1])
		r.Set("position", i+1)
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if err := seedFlowStates(app, ws.Id); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"backlog", "unstarted", "started", "review", "completed"}
	if got := groupsOf(t, app, ws.Id); !slices.Equal(got, want) {
		t.Fatalf("after seeding: %v, want %v", got, want)
	}

	if _, err := runner.Down(1); err != nil {
		t.Fatal(err)
	}
	if got := groupsOf(t, app, ws.Id); !slices.Equal(got, []string{"backlog", "started", "completed"}) {
		t.Errorf("after down: %v, want the three original states", got)
	}
	states, _ := app.FindCollectionByNameOrId("states")
	if slices.Contains(states.Fields.GetByName("group").(*core.SelectField).Values, "review") {
		t.Error("down left `review` in states.group")
	}
	events, _ := app.FindCollectionByNameOrId("events")
	if slices.Contains(events.Fields.GetByName("kind").(*core.SelectField).Values, "state-changed") {
		t.Error("down left `state-changed` in events.kind")
	}
}
