package migrations

import (
	"time"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
)

// Cycles: every team works in them, as in Shape Up.
//
//   - `iteration_weeks` and `iteration_start` become `cycle_weeks` and
//     `cycle_start`: the team cadence is now called a cycle (the heat window,
//     which used to be "the cycle", is a different thing and keeps its own
//     setting in the tuning).
//   - A cycle is mandatory: 1 to 8 weeks, never 0.
//   - `cooldown_weeks` (1 or 2): the gap after each cycle, before the next.
//   - Every team without a cadence gets the defaults: 6-week cycles, a 2-week
//     cooldown, starting on the Monday of this week. A team that had one keeps
//     its length and start, and gets the 2-week cooldown.
//
// The down migration keeps the values under the old names and drops the
// cooldown.
func init() {
	m.Register(func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		if f := teams.Fields.GetByName("iteration_weeks"); f != nil {
			f.SetName("cycle_weeks")
		}
		if f := teams.Fields.GetByName("iteration_start"); f != nil {
			f.SetName("cycle_start")
		}
		if f, ok := teams.Fields.GetByName("cycle_weeks").(*core.NumberField); ok {
			f.Min = ptr(1.0)
			f.Max = ptr(8.0)
		}
		if teams.Fields.GetByName("cooldown_weeks") == nil {
			teams.Fields.Add(&core.NumberField{Name: "cooldown_weeks", OnlyInt: true, Min: ptr(1.0), Max: ptr(2.0)})
		}
		// Saved without the floors first: existing rows still hold 0.
		weeks := teams.Fields.GetByName("cycle_weeks").(*core.NumberField)
		cool := teams.Fields.GetByName("cooldown_weeks").(*core.NumberField)
		weeks.Min, cool.Min = nil, nil
		if err := app.Save(teams); err != nil {
			return err
		}

		monday := flow.MondayOf(time.Now().UTC()).Format("2006-01-02") + " 00:00:00.000Z"
		rows, err := app.FindAllRecords("teams")
		if err != nil {
			return err
		}
		for _, t := range rows {
			if t.GetInt("cycle_weeks") <= 0 {
				t.Set("cycle_weeks", flow.DefaultCycleWeeks)
				t.Set("cycle_start", monday)
			} else if t.GetDateTime("cycle_start").IsZero() {
				t.Set("cycle_start", monday)
			}
			if t.GetInt("cooldown_weeks") <= 0 {
				t.Set("cooldown_weeks", flow.DefaultCooldownWeeks)
			}
			if err := app.SaveNoValidate(t); err != nil {
				return err
			}
		}

		weeks.Min, cool.Min = ptr(1.0), ptr(1.0)
		return app.Save(teams)
	}, func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		teams.Fields.RemoveByName("cooldown_weeks")
		if f := teams.Fields.GetByName("cycle_weeks"); f != nil {
			f.SetName("iteration_weeks")
			if n, ok := f.(*core.NumberField); ok {
				n.Min = ptr(0.0)
			}
		}
		if f := teams.Fields.GetByName("cycle_start"); f != nil {
			f.SetName("iteration_start")
		}
		return app.Save(teams)
	})
}
