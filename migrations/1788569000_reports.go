package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Reports: one per person per day, drafted at their checkout by `bw collect`
// (an AI on their machine reads git and the session) and confirmed by them.
// An input row, like a document: what the person says they did. Written only
// by internal/report; read through its operations (the person, and the leads
// of their teams), so no API rule opens it.
//
// What the AI drafted (`items`, `questions`) is kept apart from what the
// person chose (`answers`); `by_expiry` says the recommendations were applied
// because nobody answered in time. Nothing here is heat: publishing applies
// the chosen changes through the normal operations, and those warm.
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("reports")
		c.Fields.Add(&core.RelationField{Name: "person", CollectionId: users.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		// The person's own day, as their machine counts it: 2026-11-26.
		c.Fields.Add(&core.TextField{Name: "day", Required: true, Max: 10, Pattern: `^\d{4}-\d{2}-\d{2}$`})
		c.Fields.Add(&core.SelectField{Name: "status", Required: true, MaxSelect: 1, Values: []string{"waiting", "ready", "published"}})
		c.Fields.Add(&core.DateField{Name: "checkout_at"})
		c.Fields.Add(&core.DateField{Name: "expires_at"})
		c.Fields.Add(&core.DateField{Name: "published_at"})
		c.Fields.Add(&core.BoolField{Name: "by_expiry"})
		c.Fields.Add(&core.TextField{Name: "summary", Max: 4000})
		c.Fields.Add(&core.JSONField{Name: "items", MaxSize: 200_000})
		c.Fields.Add(&core.JSONField{Name: "questions", MaxSize: 100_000})
		c.Fields.Add(&core.JSONField{Name: "answers", MaxSize: 20_000})
		// One per machine that collected: host, when, what drafted it, sources.
		c.Fields.Add(&core.JSONField{Name: "parts", MaxSize: 20_000})
		// What publishing did, item by item.
		c.Fields.Add(&core.JSONField{Name: "outcome", MaxSize: 50_000})
		c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		c.AddIndex("idx_reports_person_day", true, "person, day", "")
		c.AddIndex("idx_reports_due", false, "status, expires_at", "")
		c.ListRule, c.ViewRule, c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("reports")
		if err != nil {
			return nil
		}
		return app.Delete(c)
	})
}
