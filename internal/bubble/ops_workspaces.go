package bubble

import (
	"fmt"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// CreateWorkspace founds one, with everything founding means.
//
// This is the operation that most obviously cannot be "save a record": the web
// door does three more things in hooks — stamp `repo_path` from the slug, write
// the founding membership so the creator is its lead, and seed the workflow so
// a thread has somewhere to be. Those hooks are on the REQUEST, and this door
// does not go through one, so it would have produced a workspace with no
// repository, no members and no states: visible to nobody, and unable to hold
// work. All of it in one transaction, because a half-founded workspace is worse
// than a refused one.
func CreateWorkspace(app core.App, auth *core.Record, name, slug, team string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	team, err := ResolveTeam(app, auth, team)
	if err != nil {
		return nil, err
	}
	if !InTeam(app, auth, team) {
		return nil, i18n.Errorf("a project is born in a team you are part of")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a workspace needs a name")
	}
	// The slug is its address on disk and in every URL, so it is derived from
	// the name when one is not given — and never derived again afterwards.
	slug = slugify(strings.TrimSpace(slug))
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		return nil, fmt.Errorf("that name leaves no slug — give one: letters, digits and dashes")
	}

	col, err := app.FindCollectionByNameOrId("workspaces")
	if err != nil {
		return nil, err
	}
	ws := core.NewRecord(col)
	ws.Set("name", name)
	ws.Set("slug", slug)
	ws.Set("repo_path", slug)
	ws.Set("team", team)

	err = app.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(ws); err != nil {
			return err
		}
		memberships, err := tx.FindCollectionByNameOrId("memberships")
		if err != nil {
			return err
		}
		m := core.NewRecord(memberships)
		m.Set("workspace", ws.Id)
		m.Set("user", auth.Id)
		m.Set("role", "lead")
		if err := tx.Save(m); err != nil {
			return err
		}
		return foundingStates(tx, ws.Id)
	})
	if err != nil {
		return nil, err
	}
	return ws, nil
}
