package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		comments, err := app.FindCollectionByNameOrId("comments")
		if err != nil {
			return err
		}
		// The events are separate: their timestamps still feed historical pulse.
		return app.Delete(comments)
	}, func(app core.App) error {
		// Rollback restores the locked collection, not its deleted contents.
		threads, err := app.FindCollectionByNameOrId("threads")
		if err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		comments := core.NewBaseCollection("comments")
		comments.Fields.Add(
			&core.RelationField{Name: "thread", CollectionId: threads.Id, Required: true, MaxSelect: 1, CascadeDelete: true},
			&core.RelationField{Name: "author", CollectionId: users.Id, Required: true, MaxSelect: 1},
			&core.EditorField{Name: "body", Required: true},
			&core.AutodateField{Name: "created", OnCreate: true},
			&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
		)
		comments.AddIndex("idx_comments_thread", false, "thread", "")
		return app.Save(comments)
	})
}
