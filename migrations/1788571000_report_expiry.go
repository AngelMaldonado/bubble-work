package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// How long a Report waits for its person's answers before it publishes itself
// with the recommendations, per team (`teams.report_expiry_minutes`, 15–180;
// 0 is the default, 60). A person in several teams gets the shortest.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		c.Fields.Add(&core.NumberField{Name: "report_expiry_minutes", OnlyInt: true})
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		c.Fields.RemoveByName("report_expiry_minutes")
		return app.Save(c)
	})
}
