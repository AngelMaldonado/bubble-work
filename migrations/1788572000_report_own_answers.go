package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// A Report question answered in the person's own words instead of a choice:
// `reports.own_answers`, question id → their text. It counts as answered;
// publishing keeps the question's items as drafted and adds the words to
// their Logbook line.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("reports")
		if err != nil {
			return err
		}
		c.Fields.Add(&core.JSONField{Name: "own_answers", MaxSize: 50_000})
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("reports")
		if err != nil {
			return err
		}
		c.Fields.RemoveByName("own_answers")
		return app.Save(c)
	})
}
