package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("agent_tokens")
		if err != nil {
			return err
		}
		c.Fields.GetByName("profile").(*core.SelectField).Values = []string{"lean", "work", "full"}
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("agent_tokens")
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery("UPDATE agent_tokens SET profile = 'lean' WHERE profile = 'work'").Execute(); err != nil {
			return err
		}
		c.Fields.GetByName("profile").(*core.SelectField).Values = []string{"lean", "full"}
		return app.Save(c)
	})
}
