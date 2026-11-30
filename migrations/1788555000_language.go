package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The instance's language, set by a global lead: the default for people who
// have not chosen their own, and the language agents are addressed in
// (prompts, tool descriptions, server messages over MCP).
//
// An instance that already has work keeps reading Spanish, as it does today;
// a fresh one starts in English. A person's own choice lives in their prefs.
func init() {
	m.Register(func(app core.App) error {
		features, err := app.FindCollectionByNameOrId("features")
		if err != nil {
			return err
		}
		if features.Fields.GetByName("language") == nil {
			features.Fields.Add(&core.SelectField{Name: "language", MaxSelect: 1, Values: []string{"en", "es"}})
		}
		if err := app.Save(features); err != nil {
			return err
		}
		lang := "en"
		if n, err := app.CountRecords("workspaces"); err == nil && n > 0 {
			lang = "es"
		}
		rows, err := app.FindAllRecords("features")
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.GetString("language") == "" {
				r.Set("language", lang)
				if err := app.Save(r); err != nil {
					return err
				}
			}
		}
		return nil
	}, func(app core.App) error {
		features, err := app.FindCollectionByNameOrId("features")
		if err != nil {
			return err
		}
		features.Fields.RemoveByName("language")
		return app.Save(features)
	})
}
