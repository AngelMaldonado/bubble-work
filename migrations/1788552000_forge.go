package migrations

import (
	"slices"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Forges: facts from where the code lives (GitHub first).
//
//   - `workspace_repos.hook_secret`: the secret a forge signs its webhook with.
//     Hidden: the API never returns it, not even to a lead; a lead gets it once,
//     when connecting (forge.go), like a token. `hooked` says whether one is
//     connected, for everyone who sees the repository.
//   - `events.kind` gains `deploy-failed`: a failed deployment or a rollback,
//     recorded on the WORKSPACE. It never warms.
func init() {
	m.Register(func(app core.App) error {
		repos, err := app.FindCollectionByNameOrId("workspace_repos")
		if err != nil {
			return err
		}
		if repos.Fields.GetByName("hook_secret") == nil {
			repos.Fields.Add(&core.TextField{Name: "hook_secret", Hidden: true, Max: 200})
		}
		// Whether a forge is connected, readable by members; the secret is not.
		if repos.Fields.GetByName("hooked") == nil {
			repos.Fields.Add(&core.BoolField{Name: "hooked"})
		}
		if err := app.Save(repos); err != nil {
			return err
		}
		events, err := app.FindCollectionByNameOrId("events")
		if err != nil {
			return err
		}
		kind := events.Fields.GetByName("kind").(*core.SelectField)
		if !slices.Contains(kind.Values, "deploy-failed") {
			kind.Values = append(kind.Values, "deploy-failed")
		}
		return app.Save(events)
	}, func(app core.App) error {
		if _, err := app.DB().NewQuery(`DELETE FROM events WHERE kind = 'deploy-failed'`).Execute(); err != nil {
			return err
		}
		events, err := app.FindCollectionByNameOrId("events")
		if err != nil {
			return err
		}
		kind := events.Fields.GetByName("kind").(*core.SelectField)
		kind.Values = slices.DeleteFunc(kind.Values, func(v string) bool { return v == "deploy-failed" })
		if err := app.Save(events); err != nil {
			return err
		}
		repos, err := app.FindCollectionByNameOrId("workspace_repos")
		if err != nil {
			return err
		}
		repos.Fields.RemoveByName("hook_secret")
		repos.Fields.RemoveByName("hooked")
		return app.Save(repos)
	})
}
