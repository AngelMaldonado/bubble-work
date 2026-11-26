package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Devices: a person's own hardware that talks to the instance over MQTT (the
// embedded broker, internal/devices). The first kind is the collector, which
// beeps when a Report waits for its person. A device is claimed from the
// person's signed-in browser, which hands it its id and secret over USB; only
// the secret's hash is kept. Read and written through internal/devices only.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("devices")
		c.Fields.Add(&core.RelationField{Name: "owner", CollectionId: users.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"collector"}})
		c.Fields.Add(&core.TextField{Name: "name", Required: true, Max: 80})
		c.Fields.Add(&core.TextField{Name: "secret_hash", Required: true, Max: 64, Hidden: true})
		c.Fields.Add(&core.BoolField{Name: "online"})
		c.Fields.Add(&core.DateField{Name: "last_seen_at"})
		c.Fields.Add(&core.TextField{Name: "firmware", Max: 40})
		c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		c.ListRule, c.ViewRule, c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("devices")
		if err != nil {
			return nil
		}
		return app.Delete(c)
	})
}
