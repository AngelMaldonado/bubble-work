package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// A member reads their own captures in the Dump; the team's leads read the
// whole of it, and the global lead the global bucket too. What a person
// captured is theirs to see and change; the team's Dump is the leads' to plan
// from. (1788559000 had opened it to the whole team.)
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		read := types.Pointer("captured_by = @request.auth.id || (team = '' && " + leadRole + ") || (team != '' && " + teamLead("") + ")")
		c.ListRule, c.ViewRule = read, read
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		view := types.Pointer("captured_by = @request.auth.id || (team = '' && " + leadRole + ") || (team != '' && " + teamMember("") + ")")
		c.ListRule, c.ViewRule = view, view
		return app.Save(c)
	})
}
