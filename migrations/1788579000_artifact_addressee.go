package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// `artifacts.addressee`: the person a grill is for, when its creator's agent
// grills someone else. Optional: without it a grill is answered by its
// creator, as before.
//
// The rules stay as they were: the records API shows an artifact to its
// creator only. The addressee reads and answers it through bubble's
// operations (internal/bubble/artifacts.go), never through the records API.
// If the addressee's account goes, the grill stays its creator's.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		art, err := app.FindCollectionByNameOrId("artifacts")
		if err != nil {
			return err
		}
		if art.Fields.GetByName("addressee") != nil {
			return nil
		}
		art.Fields.Add(&core.RelationField{Name: "addressee", CollectionId: users.Id, MaxSelect: 1})
		art.AddIndex("idx_artifacts_addressee", false, "addressee", "")
		return app.Save(art)
	}, func(app core.App) error {
		art, err := app.FindCollectionByNameOrId("artifacts")
		if err != nil {
			return err
		}
		art.RemoveIndex("idx_artifacts_addressee")
		art.Fields.RemoveByName("addressee")
		return app.Save(art)
	})
}
