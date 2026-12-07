package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// A Report's TL;DR per project, as the draft writes it: `reports.tldrs`, a
// list of {project slug, text}. The page groups the items by project under
// it. Written only by internal/report, like the rest of a Report's draft.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("reports")
		if err != nil {
			return err
		}
		c.Fields.Add(&core.JSONField{Name: "tldrs", MaxSize: 50_000})
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("reports")
		if err != nil {
			return err
		}
		c.Fields.RemoveByName("tldrs")
		return app.Save(c)
	})
}
