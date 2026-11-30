package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// `thread_seen`: when a person last opened a thread. What the Inbox of a team
// without the betting table is made of: the threads assigned to you that you
// have not opened yet. Assigning someone again forgets their row. Private:
// only its person reads it, only the server writes it. Not evidence: it
// warms nothing.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		threads, err := app.FindCollectionByNameOrId("threads")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("thread_seen")
		c.Fields.Add(&core.RelationField{Name: "user", CollectionId: users.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.RelationField{Name: "thread", CollectionId: threads.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.DateField{Name: "seen_at", Required: true})
		c.AddIndex("idx_thread_seen", true, "user, thread", "")
		mine := types.Pointer("user = @request.auth.id")
		c.ListRule, c.ViewRule = mine, mine
		c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("thread_seen")
		if err != nil {
			return err
		}
		return app.Delete(c)
	})
}
