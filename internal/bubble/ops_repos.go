package bubble

import (
	"net/url"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Repo is where a workspace's code lives, as an agent needs to hear it.
type Repo struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Name string `json:"name,omitempty"`
	// A webhook is connected.
	Hooked bool `json:"hooked,omitempty"`
	// Connected with the project's GitHub token: the webhook's id on GitHub,
	// and the wiki folder (`docs/<wiki_dir>/`) its docs/ is synced into,
	// read-only here.
	GHHook  int64  `json:"gh_hook,omitempty"`
	WikiDir string `json:"wiki_dir,omitempty"`
}

func repoView(r *core.Record) Repo {
	out := Repo{ID: r.Id, URL: r.GetString("url"), Name: r.GetString("name"), Hooked: r.GetBool("hooked")}
	if id := int64(r.GetInt("gh_hook")); id > 0 {
		out.GHHook, out.WikiDir = id, r.GetString("wiki_dir")
	}
	return out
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
		out = append(out, repoView(r))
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

type repoUnlinkIn struct {
	Repo  string `json:"repo" jsonschema:"the link's id (repo_list says it)"`
	Purge bool   `json:"purge,omitempty" jsonschema:"also delete the wiki folder its docs/ was synced into (docs/<folder>/). Off by default: the pages stay, as ordinary ones. Ask the person first."`
}

// RepoUnlinked is what unlinking did.
type RepoUnlinked struct {
	Repo    string `json:"repo"`
	Deleted bool   `json:"deleted"`
	// With purge: the wiki folder deleted with it, and how many files it held.
	Purged  string `json:"purged,omitempty"`
	Removed int    `json:"removed,omitempty"`
}

func init() {
	Declare(Op[repoUnlinkIn, RepoUnlinked]{
		Name: "repo_unlink", Group: "Projects", Title: "Unlink repository", Kind: OpDestroys, Feature: "code",
		Description: "Removes a repository linked to a project (the repository itself is not touched). One synced " +
			"with the project's GitHub token loses its webhook on GitHub, and its wiki pages stay as ordinary ones " +
			"unless `purge` deletes them too. Only a project lead or the global lead.",
		Routes: []string{"DELETE /api/repos/{repo}"},
		Run: func(c Ctx, in repoUnlinkIn) (RepoUnlinked, error) {
			return RepoUnlink(c.App, c.Auth, c.Tree, in.Repo, in.Purge)
		},
	})
}

// RepoUnlink removes a linked repository. One connected with the project's
// GitHub token loses its webhook on GitHub too (registerWikiGitHub). Its wiki
// pages stay as ordinary, editable ones, unless purge deletes its folder
// (`docs/<wiki_dir>/`) as well: one commit, one wiki event, nothing warms.
func RepoUnlink(app core.App, auth *core.Record, t *tree.Tree, id string, purge bool) (RepoUnlinked, error) {
	r, err := app.FindRecordById("workspace_repos", id)
	if err != nil {
		return RepoUnlinked{}, ErrDenied
	}
	ws, repo, err := WorkspaceFor(app, auth, r.GetString("workspace"))
	if err != nil {
		return RepoUnlinked{}, err
	}
	if !leadsWorkspace(app, auth, ws.Id) {
		return RepoUnlinked{}, Forbidden(i18n.Errorf("only a lead of the project (or the global lead) removes repositories"))
	}
	dir, full := r.GetString("wiki_dir"), ghFullName(r.GetString("url"))
	if err := app.Delete(r); err != nil {
		return RepoUnlinked{}, err
	}
	out := RepoUnlinked{Repo: id, Deleted: true}
	if !purge || dir == "" || t == nil {
		return out, nil
	}
	// Its pages, and the images its sync mirrored into assets/.
	folder, mirror := tree.DirDocs+"/"+dir, wikiAssets+"/"+dir
	have, err := t.Tree(repo)
	if err != nil {
		return out, i18n.Errorf("unlinked, but %s/ could not be deleted: %v", folder, err)
	}
	removes := []string{}
	for _, e := range have {
		if !e.Dir && (strings.HasPrefix(e.Path, folder+"/") || strings.HasPrefix(e.Path, mirror+"/")) {
			removes = append(removes, e.Path)
		}
	}
	if len(removes) > 0 {
		if err := t.Batch(repo, nil, removes, actorLabel(auth), "unlink "+full+": delete "+folder+"/ and "+mirror+"/"); err != nil {
			return out, i18n.Errorf("unlinked, but %s/ could not be deleted: %v", folder, err)
		}
		// One event for the whole folder, on the workspace, as the sync's: it never warms.
		record(app, ws.Id, "workspace", ws.Id, EvDocChanged, auth.Id, map[string]any{
			"path": folder + "/", "source": "unlink", "repo": full, "removed": len(removes),
		})
	}
	out.Purged, out.Removed = folder+"/", len(removes)
	return out, nil
}
