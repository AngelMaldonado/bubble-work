package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// A person pins their own chats (Grill Me) to the top of the sidebar's list:
// `grillme_sessions.pinned`. Only the owner reads a session; the server writes it.
func init() {
	m.Register(func(app core.App) error {
		s, err := app.FindCollectionByNameOrId("grillme_sessions")
		if err != nil {
			return err
		}
		s.Fields.Add(&core.BoolField{Name: "pinned"})
		return app.Save(s)
	}, func(app core.App) error {
		s, err := app.FindCollectionByNameOrId("grillme_sessions")
		if err != nil {
			return err
		}
		s.Fields.RemoveByName("pinned")
		return app.Save(s)
	})
}
