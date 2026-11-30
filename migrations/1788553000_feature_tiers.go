package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Feature tiers.
//
//   - Per-team switches, beside sequence and roadmap: `code` (linked repos,
//     GitHub, BW-n), `artifacts` (grills and ephemeral markdown), `inventory`.
//   - Experimental per-team switches: `fury` (was global only) and `grillme`.
//   - Each has a department default in `features` and an on/off per team in
//     `team_features`. An MCP session lists a switch's tools only when it is on.
//
// An instance that already has work keeps everything it has today: the new
// switches start on, and fury keeps its value. A fresh instance starts with
// them off, so a default agent session sees the core tools only.
var tierKeys = []string{"code", "artifacts", "inventory", "fury", "grillme"}

func init() {
	m.Register(func(app core.App) error {
		features, err := app.FindCollectionByNameOrId("features")
		if err != nil {
			return err
		}
		for _, k := range []string{"code", "artifacts", "inventory", "grillme"} {
			if features.Fields.GetByName(k) == nil {
				features.Fields.Add(&core.BoolField{Name: k})
			}
		}
		if err := app.Save(features); err != nil {
			return err
		}
		tf, err := app.FindCollectionByNameOrId("team_features")
		if err != nil {
			return err
		}
		for _, k := range tierKeys {
			if tf.Fields.GetByName(k) == nil {
				tf.Fields.Add(&core.SelectField{Name: k, MaxSelect: 1, Values: []string{"on", "off"}})
			}
		}
		if err := app.Save(tf); err != nil {
			return err
		}

		existing, err := app.CountRecords("workspaces")
		if err != nil || existing == 0 {
			return err
		}
		rows, err := app.FindAllRecords("features")
		if err != nil {
			return err
		}
		for _, r := range rows {
			for _, k := range []string{"code", "artifacts", "inventory", "grillme"} {
				r.Set(k, true)
			}
			if err := app.Save(r); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		tf, err := app.FindCollectionByNameOrId("team_features")
		if err != nil {
			return err
		}
		for _, k := range tierKeys {
			tf.Fields.RemoveByName(k)
		}
		if err := app.Save(tf); err != nil {
			return err
		}
		features, err := app.FindCollectionByNameOrId("features")
		if err != nil {
			return err
		}
		for _, k := range []string{"code", "artifacts", "inventory", "grillme"} {
			features.Fields.RemoveByName(k)
		}
		return app.Save(features)
	})
}
