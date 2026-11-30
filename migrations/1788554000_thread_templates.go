package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Thread templates: a team lead writes named starting documents for the team.
// One may be the default. They are offered when a thread is created, to people
// and agents, and nothing about them is enforced afterwards: the document is
// free, only its start is not blank.
//
// No record rules: reading is for the team, writing for its leads, and both go
// through templates.go, which knows who leads a team (global leads included).
func init() {
	m.Register(func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("thread_templates")
		c.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 80})
		c.Fields.Add(&core.TextField{Name: "body", Max: 20000})
		c.Fields.Add(&core.BoolField{Name: "is_default"})
		c.Fields.Add(&core.NumberField{Name: "position", OnlyInt: true})
		c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		c.AddIndex("idx_thread_templates_team_name", true, "team, name", "")
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("thread_templates")
		if err != nil {
			return nil
		}
		return app.Delete(c)
	})
}
