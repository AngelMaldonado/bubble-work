package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The betting table is a way of working, switched per team: pitches, bets
// and the Inbox (Shape Up's planning). Off, a team plans by hand in Sequence.
// It starts on, as it was until now.
func init() {
	m.Register(func(app core.App) error {
		for _, name := range []string{"features", "team_features"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if name == "features" {
				c.Fields.Add(&core.BoolField{Name: "betting"})
			} else {
				c.Fields.Add(&core.SelectField{Name: "betting", MaxSelect: 1, Values: []string{"on", "off"}})
			}
			if err := app.Save(c); err != nil {
				return err
			}
		}
		_, err := app.DB().NewQuery("UPDATE {{features}} SET [[betting]] = TRUE").Execute()
		return err
	}, func(app core.App) error {
		for _, name := range []string{"features", "team_features"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			c.Fields.RemoveByName("betting")
			if err := app.Save(c); err != nil {
				return err
			}
		}
		return nil
	})
}
