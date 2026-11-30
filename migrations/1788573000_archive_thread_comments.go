package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Retire the feature without deleting its records or changing historical pulse.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("comments")
		if err != nil {
			return err
		}
		c.ListRule, c.ViewRule, c.CreateRule = nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("comments")
		if err != nil {
			return err
		}
		rule := rewrite(types.Pointer(orLead(threadMember)), "thread.workspace.")
		c.ListRule, c.ViewRule, c.CreateRule = rule, rule, rule
		return app.Save(c)
	})
}
