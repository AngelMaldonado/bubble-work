package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// An agent token says which MCP surface it opens: `lean` (a few reads and a
// capture, the short guide) or `full` (every tool, the whole guide).
// `agent_tokens.profile`; empty reads as lean. Tokens that existed before keep
// what they had: full.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("agent_tokens")
		if err != nil {
			return err
		}
		c.Fields.Add(&core.SelectField{Name: "profile", Values: []string{"lean", "full"}, MaxSelect: 1})
		if err := app.Save(c); err != nil {
			return err
		}
		_, err = app.DB().NewQuery("UPDATE agent_tokens SET profile = 'full'").Execute()
		return err
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("agent_tokens")
		if err != nil {
			return err
		}
		c.Fields.RemoveByName("profile")
		return app.Save(c)
	})
}
