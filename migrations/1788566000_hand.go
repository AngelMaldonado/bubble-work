package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The leads' hand at the betting table (internal/bubble/craft.go).
//
//   - `pitches.crafted`: the Dump candidate a draft was crafted from
//     ("theme:<id>" or "idea:<id>"); empty for a pitch a person wrote, and
//     cleared the moment a person edits it (their edit wins: it is theirs
//     now, and crafting never throws it away).
//   - `hand_discards`: a candidate thrown back to the bottom of the deck, and
//     when. A fact of a person's decision, not a verdict: the deck's order is
//     derived from the Dump and these. Only the server reads and writes it.
func init() {
	m.Register(func(app core.App) error {
		pitches, err := app.FindCollectionByNameOrId("pitches")
		if err != nil {
			return err
		}
		pitches.Fields.Add(&core.TextField{Name: "crafted", Max: 80})
		if err := app.Save(pitches); err != nil {
			return err
		}
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("hand_discards")
		c.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.TextField{Name: "key", Required: true, Max: 80})
		c.Fields.Add(&core.DateField{Name: "thrown_at", Required: true})
		c.AddIndex("idx_hand_discards", true, "team, key", "")
		c.ListRule, c.ViewRule, c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		if c, err := app.FindCollectionByNameOrId("hand_discards"); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
		pitches, err := app.FindCollectionByNameOrId("pitches")
		if err != nil {
			return err
		}
		pitches.Fields.RemoveByName("crafted")
		return app.Save(pitches)
	})
}
