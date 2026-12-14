package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Per-team public board configuration (`team_public_boards`).
//
// A shared team's lead may expose a read-only snapshot of its active projects
// (and an optional standalone web view, enabled by default) through a scoped
// `pb_` token stored only as its SHA-256 hash. Server-only collection: all API
// rules are nil and access is enforced by `internal/bubble/public_board.go`.
func init() {
	m.Register(func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("team_public_boards")
		c.Fields.Add(&core.RelationField{
			Name:          "team",
			CollectionId:  teams.Id,
			Required:      true,
			MaxSelect:     1,
			CascadeDelete: true,
		})
		c.Fields.Add(&core.BoolField{Name: "enabled"})
		c.Fields.Add(&core.BoolField{Name: "public_view"})
		c.Fields.Add(&core.TextField{Name: "token_hash", Max: 64})
		c.Fields.Add(&core.TextField{Name: "token_prefix", Max: 24})
		c.Fields.Add(&core.JSONField{Name: "bands", MaxSize: 4096})
		c.Fields.Add(&core.JSONField{Name: "excluded_workspaces", MaxSize: 65536})
		c.Fields.Add(&core.BoolField{Name: "include_empty"})
		c.Fields.Add(&core.BoolField{Name: "show_owners"})
		c.Fields.Add(&core.BoolField{Name: "show_fury"})
		c.Fields.Add(&core.DateField{Name: "last_used_at"})
		c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		c.AddIndex("idx_team_public_boards_team", true, "team", "")
		c.AddIndex("idx_team_public_boards_hash", true, "token_hash", "token_hash != ''")
		c.ListRule, c.ViewRule, c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		if c, err := app.FindCollectionByNameOrId("team_public_boards"); err == nil {
			return app.Delete(c)
		}
		return nil
	})
}
