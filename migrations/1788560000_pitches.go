package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Pitches and bets, Shape Up style.
//
//   - `pitches`: a shaped idea a team's leads write (problem, appetite,
//     solution, rabbit holes, no-gos) and bet on, or pass. Only the server
//     writes (internal/bubble/pitches.go). A draft is read by the team's
//     leads; a ready or bet pitch by its whole team.
//   - A bet is a bubble carrying its pitch: `bubbles.pitch`, the cycle it was
//     bet for (`bet_cycle`, numbered from the team's first cycle) and the
//     `appetite`. Only the betting operation sets them. Whether it went over
//     its appetite is derived from the cycle and `now`, never stored.
func init() {
	m.Register(func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		dump, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		bubbles, err := app.FindCollectionByNameOrId("bubbles")
		if err != nil {
			return err
		}

		p := core.NewBaseCollection("pitches")
		p.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		p.Fields.Add(&core.TextField{Name: "title", Required: true, Max: 200})
		p.Fields.Add(&core.TextField{Name: "body", Max: 128 * 1024})
		p.Fields.Add(&core.SelectField{Name: "appetite", Required: true, MaxSelect: 1, Values: []string{"small", "big"}})
		p.Fields.Add(&core.SelectField{Name: "status", Required: true, MaxSelect: 1, Values: []string{"draft", "ready", "bet"}})
		p.Fields.Add(&core.RelationField{Name: "author", CollectionId: users.Id, MaxSelect: 1})
		// The Dump ideas it was shaped from.
		p.Fields.Add(&core.RelationField{Name: "ideas", CollectionId: dump.Id, MaxSelect: 50})
		p.Fields.Add(&core.DateField{Name: "passed_at"})
		p.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		p.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		p.AddIndex("idx_pitches_team", false, "team, status", "")
		read := types.Pointer(teamLead("") + " || (status != 'draft' && " + teamMember("") + ")")
		p.ListRule, p.ViewRule = read, read
		p.CreateRule, p.UpdateRule, p.DeleteRule = nil, nil, nil
		if err := app.Save(p); err != nil {
			return err
		}

		bubbles.Fields.Add(&core.RelationField{Name: "pitch", CollectionId: p.Id, MaxSelect: 1})
		bubbles.Fields.Add(&core.NumberField{Name: "bet_cycle", OnlyInt: true})
		bubbles.Fields.Add(&core.SelectField{Name: "appetite", MaxSelect: 1, Values: []string{"small", "big"}})
		bubbles.AddIndex("idx_bubbles_pitch", false, "pitch", "pitch != ''")
		if err := app.Save(bubbles); err != nil {
			return err
		}

		p, _ = app.FindCollectionByNameOrId("pitches")
		p.Fields.Add(&core.RelationField{Name: "bubble", CollectionId: bubbles.Id, MaxSelect: 1})
		return app.Save(p)
	}, func(app core.App) error {
		bubbles, err := app.FindCollectionByNameOrId("bubbles")
		if err != nil {
			return err
		}
		bubbles.RemoveIndex("idx_bubbles_pitch")
		for _, f := range []string{"pitch", "bet_cycle", "appetite"} {
			bubbles.Fields.RemoveByName(f)
		}
		if err := app.Save(bubbles); err != nil {
			return err
		}
		p, err := app.FindCollectionByNameOrId("pitches")
		if err != nil {
			return err
		}
		return app.Delete(p)
	})
}
