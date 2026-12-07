package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The wiki from GitHub (internal/bubble/wiki_github.go).
//
//   - `workspace_github`: one row per project, the GitHub token a project lead
//     pasted and the login it belongs to. Its own collection and not a field on
//     `workspaces`: the workspace row is read by every member and broadcast on
//     realtime, and a secret, even hidden, has no business travelling with it.
//     No API rules: only the server's own routes read or write it, and the
//     token is Hidden on top.
//   - `workspace_repos` gains what syncing `docs/` needs: `wiki_dir` (the
//     folder under docs/ the repository's docs/ lands in, kept so it stays
//     stable), `gh_hook` (the webhook's id on GitHub when Bubble Work
//     registered it with the token; 0 otherwise), `wiki_sha` (the commit last
//     synced) and the retry state of a sync that failed (`wiki_pending`,
//     `wiki_attempts`, `wiki_next`, `wiki_error`), plus `wiki_synced`. None of
//     them is a verdict over other rows: they are the state of a job.
func init() {
	m.Register(func(app core.App) error {
		ws, err := app.FindCollectionByNameOrId("workspaces")
		if err != nil {
			return err
		}
		if _, err := app.FindCollectionByNameOrId("workspace_github"); err != nil {
			c := core.NewBaseCollection("workspace_github")
			c.Fields.Add(&core.RelationField{
				Name: "workspace", CollectionId: ws.Id,
				Required: true, MaxSelect: 1, CascadeDelete: true,
			})
			c.Fields.Add(&core.TextField{Name: "token", Hidden: true, Max: 400})
			c.Fields.Add(&core.TextField{Name: "login", Max: 100})
			c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
			c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
			c.AddIndex("idx_workspace_github_ws", true, "workspace", "")
			if err := app.Save(c); err != nil {
				return err
			}
		}

		repos, err := app.FindCollectionByNameOrId("workspace_repos")
		if err != nil {
			return err
		}
		add := func(f core.Field) {
			if repos.Fields.GetByName(f.GetName()) == nil {
				repos.Fields.Add(f)
			}
		}
		add(&core.TextField{Name: "wiki_dir", Max: 200})
		add(&core.NumberField{Name: "gh_hook", OnlyInt: true})
		add(&core.TextField{Name: "wiki_sha", Max: 64})
		add(&core.BoolField{Name: "wiki_pending"})
		add(&core.NumberField{Name: "wiki_attempts", OnlyInt: true})
		add(&core.DateField{Name: "wiki_next"})
		add(&core.TextField{Name: "wiki_error", Max: 500})
		add(&core.DateField{Name: "wiki_synced"})
		return app.Save(repos)
	}, func(app core.App) error {
		repos, err := app.FindCollectionByNameOrId("workspace_repos")
		if err == nil {
			for _, n := range []string{"wiki_dir", "gh_hook", "wiki_sha", "wiki_pending", "wiki_attempts", "wiki_next", "wiki_error", "wiki_synced"} {
				repos.Fields.RemoveByName(n)
			}
			if err := app.Save(repos); err != nil {
				return err
			}
		}
		if c, err := app.FindCollectionByNameOrId("workspace_github"); err == nil {
			return app.Delete(c)
		}
		return nil
	})
}
