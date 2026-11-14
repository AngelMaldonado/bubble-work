package migrations

import (
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Iterations, and the flow log's starting point.
//
//   - `teams.iteration_weeks`: how long a team's iteration is; 0 is none.
//   - `teams.iteration_start`: the day the first iteration started. Its weekday
//     is the day every iteration starts; with two-week iterations it also says
//     which week.
//   - A baseline: every thread that has a state gets one `state-changed` from
//     nothing to where it is now, marked `reason: baseline`. Without it, work in
//     progress before the flow log existed would be invisible to an iteration's
//     plan until it next moved. A baseline says where a thread WAS, never when it
//     got there, so it gives no age and no cycle time.
func init() {
	m.Register(func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		if teams.Fields.GetByName("iteration_weeks") == nil {
			teams.Fields.Add(&core.NumberField{Name: "iteration_weeks", OnlyInt: true, Min: ptr(0.0), Max: ptr(8.0)})
		}
		if teams.Fields.GetByName("iteration_start") == nil {
			teams.Fields.Add(&core.DateField{Name: "iteration_start"})
		}
		if err := app.Save(teams); err != nil {
			return err
		}

		events, err := app.FindCollectionByNameOrId("events")
		if err != nil {
			return err
		}
		var rows []struct {
			ID        string `db:"id"`
			Workspace string `db:"workspace"`
			State     string `db:"state"`
			Group     string `db:"grp"`
		}
		if err := app.DB().NewQuery(
			"SELECT t.id AS id, t.workspace AS workspace, t.state AS state, s.[[group]] AS grp " +
				"FROM threads t JOIN states s ON s.id = t.state " +
				"WHERE t.id NOT IN (SELECT target FROM events WHERE kind = 'state-changed')",
		).All(&rows); err != nil {
			return err
		}
		at := time.Now().UTC().Format("2006-01-02 15:04:05.000Z")
		for _, r := range rows {
			e := core.NewRecord(events)
			e.Set("workspace", r.Workspace)
			e.Set("target_type", "thread")
			e.Set("target", r.ID)
			e.Set("kind", "state-changed")
			e.Set("at", at)
			e.Set("meta", map[string]any{
				"from": "", "to": r.State, "from_group": "", "to_group": r.Group, "reason": "baseline",
			})
			if err := app.Save(e); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		if _, err := app.DB().NewQuery(
			"DELETE FROM events WHERE kind = 'state-changed' AND json_extract(meta, '$.reason') = {:r}",
		).Bind(dbx.Params{"r": "baseline"}).Execute(); err != nil {
			return err
		}
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		teams.Fields.RemoveByName("iteration_weeks")
		teams.Fields.RemoveByName("iteration_start")
		return app.Save(teams)
	})
}
