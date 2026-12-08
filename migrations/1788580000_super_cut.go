package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Super Cut and the end of a cycle (internal/bubble/supercut.go):
//
//   - `bubbles.cut_cycle`: the cycle whose end closed this bet, still open,
//     through Super Cut; 0 if it never did. It stays when the bet is reopened,
//     so Super Cut does not close it again. A record of what happened, not a
//     verdict.
//   - `teams.ending_days`: how many days before a cycle's end it is "about to
//     end" (1–14; 0 is the default, 3).
func init() {
	m.Register(func(app core.App) error {
		bubbles, err := app.FindCollectionByNameOrId("bubbles")
		if err != nil {
			return err
		}
		if bubbles.Fields.GetByName("cut_cycle") == nil {
			bubbles.Fields.Add(&core.NumberField{Name: "cut_cycle", OnlyInt: true})
			if err := app.Save(bubbles); err != nil {
				return err
			}
		}
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		if teams.Fields.GetByName("ending_days") == nil {
			teams.Fields.Add(&core.NumberField{Name: "ending_days", OnlyInt: true})
			return app.Save(teams)
		}
		return nil
	}, func(app core.App) error {
		for name, field := range map[string]string{"bubbles": "cut_cycle", "teams": "ending_days"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			c.Fields.RemoveByName(field)
			if err := app.Save(c); err != nil {
				return err
			}
		}
		return nil
	})
}
