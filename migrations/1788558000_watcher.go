package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The Watcher: an AI that wraps up each window of a team's work and adds a
// factor to the fury (WATCHER-PLAN.md).
//
//   - `features.watcher` and `team_features.watcher`: its switch, experimental,
//     per team over the department default. It is born off.
//   - `watcher_config`: one row with the schedule (every 1, 2 or 7 days, at
//     HH:MM UTC), the strictness (1–5), whether leads get a summary, and an
//     optional model per step. Without a row, the defaults.
//   - `watch_runs`: one row per team and window, so a pass is idempotent and a
//     crash resumes on the next tick. Unique per team and window start.
//   - `watch_reports`: what a run wrote: the team summary (for the next step),
//     the assessment (factors), the lead summary and each member's message.
//
// No API rules on any of them: they are read and written through /api/watcher,
// which decides who sees what (a member's message only by its person).
func init() {
	m.Register(func(app core.App) error {
		for _, name := range []string{"features", "team_features"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if name == "features" {
				c.Fields.Add(&core.BoolField{Name: "watcher"})
			} else {
				c.Fields.Add(&core.SelectField{Name: "watcher", MaxSelect: 1, Values: []string{"on", "off"}})
			}
			if err := app.Save(c); err != nil {
				return err
			}
		}

		cfg := core.NewBaseCollection("watcher_config")
		cfg.Fields.Add(&core.NumberField{Name: "every_days", OnlyInt: true, Min: ptr(1.0), Max: ptr(7.0)})
		cfg.Fields.Add(&core.TextField{Name: "at", Max: 5, Pattern: `^([01][0-9]|2[0-3]):[0-5][0-9]$`})
		cfg.Fields.Add(&core.NumberField{Name: "strictness", OnlyInt: true, Min: ptr(1.0), Max: ptr(5.0)})
		cfg.Fields.Add(&core.BoolField{Name: "lead_summary"})
		for _, f := range []string{"model_wrap", "model_assess", "model_member"} {
			cfg.Fields.Add(&core.TextField{Name: f, Max: 200})
		}
		cfg.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		if err := app.Save(cfg); err != nil {
			return err
		}

		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		runs := core.NewBaseCollection("watch_runs")
		runs.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		runs.Fields.Add(&core.DateField{Name: "window_start", Required: true})
		runs.Fields.Add(&core.DateField{Name: "window_end", Required: true})
		runs.Fields.Add(&core.SelectField{Name: "period_kind", MaxSelect: 1, Values: []string{"cycle", "cooldown"}})
		runs.Fields.Add(&core.NumberField{Name: "period_number", OnlyInt: true})
		runs.Fields.Add(&core.SelectField{Name: "status", Required: true, MaxSelect: 1, Values: []string{"running", "done", "skipped", "failed"}})
		runs.Fields.Add(&core.BoolField{Name: "manual"})
		runs.Fields.Add(&core.NumberField{Name: "attempts", OnlyInt: true})
		runs.Fields.Add(&core.NumberField{Name: "calls", OnlyInt: true})
		runs.Fields.Add(&core.TextField{Name: "error", Max: 2000})
		runs.Fields.Add(&core.DateField{Name: "started_at"})
		runs.Fields.Add(&core.DateField{Name: "finished_at"})
		runs.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		runs.AddIndex("idx_watch_runs_window", true, "team, window_start", "")
		if err := app.Save(runs); err != nil {
			return err
		}

		reports := core.NewBaseCollection("watch_reports")
		reports.Fields.Add(&core.RelationField{Name: "run", CollectionId: runs.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		reports.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		reports.Fields.Add(&core.RelationField{Name: "person", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true})
		reports.Fields.Add(&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"team", "assessment", "lead", "member"}})
		reports.Fields.Add(&core.DateField{Name: "window_start"})
		reports.Fields.Add(&core.DateField{Name: "window_end"})
		reports.Fields.Add(&core.TextField{Name: "body", Max: 60000})
		reports.Fields.Add(&core.JSONField{Name: "data", MaxSize: 200000})
		reports.Fields.Add(&core.DateField{Name: "valid_until"})
		reports.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		reports.AddIndex("idx_watch_reports_team", false, "team, kind, window_end", "")
		reports.AddIndex("idx_watch_reports_person", false, "person, kind, window_end", "")
		return app.Save(reports)
	}, func(app core.App) error {
		for _, name := range []string{"watch_reports", "watch_runs", "watcher_config"} {
			if c, err := app.FindCollectionByNameOrId(name); err == nil {
				if err := app.Delete(c); err != nil {
					return err
				}
			}
		}
		for _, name := range []string{"features", "team_features"} {
			if c, err := app.FindCollectionByNameOrId(name); err == nil {
				c.Fields.RemoveByName("watcher")
				if err := app.Save(c); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
