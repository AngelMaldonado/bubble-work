package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Views are not switched any more.
//
// The planner, sequence, roadmap, flow, inventory and My space are views each
// person opts into in their own sidebar (`prefs.sidebar`), and thinking
// artifacts are core. Only Code and the experimental features (AI fury, Grill
// Me) keep a department default and a per-team switch. Their columns go, so
// nothing is left that looks like it switches something.
//
// The down migration brings the columns back empty: what they held is not
// restored (a backup is the way back).
var (
	unswitchedGlobal = []string{"sequence", "roadmap", "space", "artifacts", "inventory"}
	unswitchedTeam   = []string{"sequence", "roadmap", "artifacts", "inventory"}
)

func init() {
	m.Register(func(app core.App) error {
		features, err := app.FindCollectionByNameOrId("features")
		if err != nil {
			return err
		}
		for _, k := range unswitchedGlobal {
			features.Fields.RemoveByName(k)
		}
		if err := app.Save(features); err != nil {
			return err
		}
		tf, err := app.FindCollectionByNameOrId("team_features")
		if err != nil {
			return err
		}
		for _, k := range unswitchedTeam {
			tf.Fields.RemoveByName(k)
		}
		return app.Save(tf)
	}, func(app core.App) error {
		features, err := app.FindCollectionByNameOrId("features")
		if err != nil {
			return err
		}
		for _, k := range unswitchedGlobal {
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
		for _, k := range unswitchedTeam {
			if tf.Fields.GetByName(k) == nil {
				tf.Fields.Add(&core.SelectField{Name: k, MaxSelect: 1, Values: []string{"on", "off"}})
			}
		}
		return app.Save(tf)
	})
}
