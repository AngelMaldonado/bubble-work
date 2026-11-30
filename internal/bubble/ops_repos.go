package bubble

import (
	"net/url"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Repo is where a workspace's code lives, as an agent needs to hear it.
type Repo struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Name string `json:"name,omitempty"`
}

// Repos lists the repositories linked to a workspace.
//
// Linking or removing one is a lead's job (`RepoLink`, `RepoUnlink`): a wrong
// URL sends people to the wrong code without anything failing.
//
// The boundary is already settled by the caller: `WorkspaceFor` refused if the
// caller cannot see this workspace, and everybody who can see it can see these.
func Repos(app core.App, ws *core.Record) ([]Repo, error) {
	rows, err := app.FindAllRecords("workspace_repos", dbx.HashExp{"workspace": ws.Id})
	if err != nil {
		return nil, err
	}
	out := []Repo{}
	for _, r := range rows {
		out = append(out, Repo{ID: r.Id, URL: r.GetString("url"), Name: r.GetString("name")})
	}
	return out, nil
}

// leadsWorkspace mirrors the write rule of `workspace_repos`: a lead of the
// project's team, or a lead of that project.
func leadsWorkspace(app core.App, auth *core.Record, wsID string) bool {
	if LeadsWorkspaceTeam(app, auth, wsID) {
		return true
	}
	if !isPersonAuth(auth) {
		return false
	}
	var n int
	err := app.DB().NewQuery(
		`SELECT COUNT(*) FROM memberships WHERE workspace = {:ws} AND user = {:u} AND role = 'lead'`).
		Bind(dbx.Params{"ws": wsID, "u": auth.Id}).Row(&n)
	return err == nil && n > 0
}

// RepoLink links a repository to a project.
func RepoLink(app core.App, auth *core.Record, ws *core.Record, raw, name string) (Repo, error) {
	if !leadsWorkspace(app, auth, ws.Id) {
		return Repo{}, i18n.Errorf("only a lead of the project (or the global lead) links repositories")
	}
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || strings.Trim(u.Path, "/") == "" {
		return Repo{}, i18n.Errorf("%q is not a repository URL", raw)
	}
	col, err := app.FindCollectionByNameOrId("workspace_repos")
	if err != nil {
		return Repo{}, err
	}
	r := core.NewRecord(col)
	r.Set("workspace", ws.Id)
	r.Set("url", raw)
	r.Set("name", strings.TrimSpace(name))
	if err := app.Save(r); err != nil {
		return Repo{}, err
	}
	return Repo{ID: r.Id, URL: raw, Name: r.GetString("name")}, nil
}

// RepoUnlink removes a linked repository.
func RepoUnlink(app core.App, auth *core.Record, id string) error {
	r, err := app.FindRecordById("workspace_repos", id)
	if err != nil {
		return ErrDenied
	}
	if _, _, err := WorkspaceFor(app, auth, r.GetString("workspace")); err != nil {
		return err
	}
	if !leadsWorkspace(app, auth, r.GetString("workspace")) {
		return i18n.Errorf("only a lead of the project (or the global lead) removes repositories")
	}
	return app.Delete(r)
}
