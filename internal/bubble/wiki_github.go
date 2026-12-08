package bubble

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The wiki from GitHub.
//
// A project lead pastes a GitHub token for the project (`workspace_github`,
// never sent back). With it, a repository is picked from the ones the token
// sees: Bubble Work links it, registers its webhook on GitHub through the API
// and pulls the repository's `docs/` into the project's wiki as
// `docs/<wiki_dir>/`. Every push to the default branch syncs it again.
//
//	push to the default branch ──► webhook (forge.go) ──► wiki_pending ──► SyncWiki
//	                                                         ▲   (background; the cron retries)
//	link with the token ────────────────────────────────────┘
//
// A sync is one git commit in the project's tree and one `doc-changed` event
// on the workspace: wiki writes never warm, and a workspace event is never a
// thread's pulse. The synced folder is read-only in the app (refuseSynced, on
// every document write) for as long as the repository is connected with the
// token; disconnecting or unlinking leaves its pages as ordinary ones.
//
// Markdown and Excalidraw files come over into docs/<wiki_dir>/. Images under
// the repository's docs/ come over too, but into assets/ (the one place an
// image lives): assets/github/<wiki_dir>/, mirroring their place under docs/.
// The pages are not rewritten, so they stay byte for byte what the repository
// has; their relative image links are resolved to the mirror when a page is
// rendered (syncedImages).

// WikiRunner runs a sync in the background. Tests swap it for a direct call.
var WikiRunner = func(f func()) { go f() }

const (
	wikiMaxAttempts = 12
	wikiMaxFile     = 5 << 20
	// wikiAssets is where a synced repository's images land, one folder per
	// repository as its pages: assets/github/<wiki_dir>/.
	wikiAssets = tree.DirAssets + "/github"
)

// wikiImage is an image under the repository's docs/ that the sync mirrors.
func wikiImage(p string) bool {
	return strings.HasPrefix(p, tree.DirDocs+"/") && tree.IsImage(p)
}

// wikiBackoff: as the outgoing webhooks, 1, 2, 4… minutes, up to 6 hours.
func wikiBackoff(attempts int) time.Duration { return webhookBackoff(attempts) }

// GitHubConn is a project's GitHub connection, as a lead sees it. The token
// itself never leaves the server: only its last four characters.
type GitHubConn struct {
	Connected bool   `json:"connected"`
	Login     string `json:"login,omitempty"`
	KeyHint   string `json:"key_hint,omitempty"`
}

func githubRow(app core.App, wsID string) *core.Record {
	r, err := app.FindFirstRecordByFilter("workspace_github", "workspace = {:ws}", dbx.Params{"ws": wsID})
	if err != nil {
		return nil
	}
	return r
}

func githubToken(app core.App, wsID string) string {
	if r := githubRow(app, wsID); r != nil {
		return r.GetString("token")
	}
	return ""
}

func errOnlyLeadsGitHub() error {
	return Forbidden(i18n.Errorf("only a lead of the project (or the global lead) connects GitHub"))
}

func errNoGitHubToken() error {
	return Invalid(i18n.Errorf("this project has no GitHub token: a lead pastes one first"))
}

// projectForGitHub is the project, seen by the caller; with `lead`, only one
// of its leads goes on.
func projectForGitHub(c Ctx, ref string, lead bool) (*core.Record, string, error) {
	if err := Act(c.App, c.Auth).Err(); err != nil {
		return nil, "", err
	}
	ws, repo, err := WorkspaceFor(c.App, c.Auth, ref)
	if err != nil {
		return nil, "", err
	}
	if lead && !leadsWorkspace(c.App, c.Auth, ws.Id) {
		return nil, "", errOnlyLeadsGitHub()
	}
	return ws, repo, nil
}

func githubConn(app core.App, wsID string, lead bool) GitHubConn {
	r := githubRow(app, wsID)
	if r == nil || r.GetString("token") == "" {
		return GitHubConn{}
	}
	out := GitHubConn{Connected: true, Login: r.GetString("login")}
	if lead {
		out.KeyHint = llm.Hint(r.GetString("token"))
	}
	return out
}

type ghProjectIn struct {
	ID string `json:"id"`
}

type ghTokenIn struct {
	ID    string `json:"id"`
	Token string `json:"token,omitempty"`
	Clear bool   `json:"clear,omitempty"`
}

type ghLinkIn struct {
	ID   string `json:"id"`
	Repo string `json:"repo"`
}

type ghConnectIn struct {
	Repo string `json:"repo"`
}

// SetGitHubToken stores, keeps or clears a project's token. An empty token
// keeps the one there is (the form never has it); a new one is checked with
// GitHub first, which also says whose it is.
func SetGitHubToken(app core.App, auth *core.Record, wsID, token string, clear bool) (GitHubConn, error) {
	row := githubRow(app, wsID)
	if clear {
		if row != nil {
			if err := app.Delete(row); err != nil {
				return GitHubConn{}, err
			}
		}
		return GitHubConn{}, nil
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return githubConn(app, wsID, true), nil
	}
	login, err := ghUser(token)
	if err != nil {
		if s := ghStatus(err); s == http.StatusUnauthorized || s == http.StatusForbidden {
			return GitHubConn{}, Invalid(i18n.Errorf("GitHub refused that token"))
		}
		return GitHubConn{}, Invalid(i18n.Errorf("could not reach GitHub: %v", err))
	}
	if row == nil {
		col, err := app.FindCollectionByNameOrId("workspace_github")
		if err != nil {
			return GitHubConn{}, err
		}
		row = core.NewRecord(col)
		row.Set("workspace", wsID)
	}
	row.Set("token", token)
	row.Set("login", login)
	if err := app.Save(row); err != nil {
		return GitHubConn{}, err
	}
	return githubConn(app, wsID, true), nil
}

func init() {
	Declare(Op[ghProjectIn, GitHubConn]{
		Routes: []string{"GET /api/workspaces/{id}/github"},
		Run: func(c Ctx, in ghProjectIn) (GitHubConn, error) {
			ws, _, err := projectForGitHub(c, in.ID, false)
			if err != nil {
				return GitHubConn{}, err
			}
			return githubConn(c.App, ws.Id, leadsWorkspace(c.App, c.Auth, ws.Id)), nil
		},
	})
	// REST only, on purpose: a token never passes through an agent.
	Declare(Op[ghTokenIn, GitHubConn]{
		Routes: []string{"POST /api/workspaces/{id}/github"},
		Run: func(c Ctx, in ghTokenIn) (GitHubConn, error) {
			ws, _, err := projectForGitHub(c, in.ID, true)
			if err != nil {
				return GitHubConn{}, err
			}
			return SetGitHubToken(c.App, c.Auth, ws.Id, in.Token, in.Clear)
		},
	})
	Declare(Op[ghProjectIn, []GitHubRepo]{
		Routes: []string{"GET /api/workspaces/{id}/github/repos"},
		Run: func(c Ctx, in ghProjectIn) ([]GitHubRepo, error) {
			ws, _, err := projectForGitHub(c, in.ID, true)
			if err != nil {
				return nil, err
			}
			token := githubToken(c.App, ws.Id)
			if token == "" {
				return nil, errNoGitHubToken()
			}
			list, err := ghRepos(token)
			if err != nil {
				return nil, Invalid(i18n.Errorf("could not reach GitHub: %v", err))
			}
			linked := map[string]bool{}
			rows, _ := c.App.FindAllRecords("workspace_repos", dbx.HashExp{"workspace": ws.Id})
			for _, r := range rows {
				linked[strings.ToLower(ghFullName(r.GetString("url")))] = true
			}
			for i := range list {
				list[i].Linked = linked[strings.ToLower(list[i].FullName)]
			}
			return list, nil
		},
	})
	Declare(Op[ghLinkIn, Repo]{
		Routes: []string{"POST /api/workspaces/{id}/github/repos"},
		Run: func(c Ctx, in ghLinkIn) (Repo, error) {
			ws, _, err := projectForGitHub(c, in.ID, true)
			if err != nil {
				return Repo{}, err
			}
			return LinkGitHubRepo(c, ws, in.Repo)
		},
	})
	Declare(Op[ghConnectIn, Repo]{
		Routes: []string{"POST /api/repos/{repo}/github"},
		Run: func(c Ctx, in ghConnectIn) (Repo, error) {
			if err := Act(c.App, c.Auth).Err(); err != nil {
				return Repo{}, err
			}
			row, err := c.App.FindRecordById("workspace_repos", in.Repo)
			if err != nil {
				return Repo{}, ErrDenied
			}
			ws, _, err := projectForGitHub(c, row.GetString("workspace"), true)
			if err != nil {
				return Repo{}, err
			}
			token := githubToken(c.App, ws.Id)
			if token == "" {
				return Repo{}, errNoGitHubToken()
			}
			full := ghFullName(row.GetString("url"))
			if full == "" {
				return Repo{}, Invalid(i18n.Errorf("only a repository on github.com connects with the token"))
			}
			if err := connectGitHub(c, ws, row, full, token); err != nil {
				return Repo{}, err
			}
			return repoView(row), nil
		},
	})
}

// LinkGitHubRepo links `owner/repo` (or its URL) to a project with the
// project's token, registers its webhook and starts the first sync. A
// repository already linked by hand is connected rather than linked twice.
func LinkGitHubRepo(c Ctx, ws *core.Record, ref string) (Repo, error) {
	token := githubToken(c.App, ws.Id)
	if token == "" {
		return Repo{}, errNoGitHubToken()
	}
	full := strings.Trim(strings.TrimSpace(ref), "/")
	if strings.Contains(full, "github.com") {
		u := full
		if !strings.Contains(u, "://") {
			u = "https://" + u
		}
		full = ghFullName(u)
	}
	if strings.Count(full, "/") != 1 {
		return Repo{}, Invalid(i18n.Errorf("say the repository as owner/name"))
	}
	info, err := ghRepo(token, full)
	if err != nil {
		return Repo{}, Invalid(i18n.Errorf("GitHub does not show %s to this token", full))
	}
	full = info.FullName
	var row *core.Record
	created := false
	rows, _ := c.App.FindAllRecords("workspace_repos", dbx.HashExp{"workspace": ws.Id})
	for _, r := range rows {
		if strings.EqualFold(ghFullName(r.GetString("url")), full) {
			row = r
		}
	}
	if row == nil {
		link := info.HTMLURL
		if link == "" {
			link = "https://github.com/" + full
		}
		out, err := RepoLink(c.App, c.Auth, ws, link, "")
		if err != nil {
			return Repo{}, err
		}
		if row, err = c.App.FindRecordById("workspace_repos", out.ID); err != nil {
			return Repo{}, err
		}
		created = true
	}
	if err := connectGitHub(c, ws, row, full, token); err != nil {
		if created {
			_ = c.App.Delete(row)
		}
		return Repo{}, err
	}
	return repoView(row), nil
}

// connectGitHub registers the repository's webhook on GitHub, with a new
// secret, and queues the sync of its docs/.
func connectGitHub(c Ctx, ws, row *core.Record, full, token string) error {
	if old := int64(row.GetInt("gh_hook")); old > 0 {
		_ = ghDeleteHook(token, full, old)
	}
	secret := newHookSecret()
	target := strings.TrimRight(c.Base, "/") + "/api/hooks/github/" + row.Id
	id, err := ghCreateHook(token, full, target, secret)
	if err != nil {
		return Invalid(i18n.Errorf("GitHub did not accept the webhook on %s: %v", full, err))
	}
	row.Set("hook_secret", secret)
	row.Set("hooked", true)
	row.Set("gh_hook", id)
	if row.GetString("wiki_dir") == "" {
		row.Set("wiki_dir", chooseWikiDir(c.App, c.Tree, ws, row.Id, full))
	}
	row.Set("wiki_sha", "")
	if err := c.App.Save(row); err != nil {
		_ = ghDeleteHook(token, full, id)
		return err
	}
	queueWiki(c.App, c.Tree, row)
	return nil
}

// chooseWikiDir is the folder under docs/ a repository's docs/ lands in: its
// name, or `owner-name` when another linked repository already has that
// folder or a folder of that name was written by hand (a sync owns its folder
// and would replace what is in it).
func chooseWikiDir(app core.App, t *tree.Tree, ws *core.Record, rowID, full string) string {
	owner, name, _ := strings.Cut(full, "/")
	taken := func(dir string) bool {
		if dir == "" || dir == "." || dir == ".." {
			return true
		}
		n, _ := app.CountRecords("workspace_repos", dbx.NewExp(
			"workspace = {:ws} AND id != {:id} AND LOWER(wiki_dir) = LOWER({:d})",
			dbx.Params{"ws": ws.Id, "id": rowID, "d": dir}))
		if n > 0 {
			return true
		}
		if t != nil {
			// Its pages' folder, or its images' (a repository unlinked without
			// purging leaves both behind).
			for _, where := range []string{filepath.Join(tree.DirDocs, dir), filepath.Join(wikiAssets, dir)} {
				if _, err := os.Stat(filepath.Join(t.Root(), ws.GetString("repo_path"), where)); err == nil {
					return true
				}
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	base := owner + "-" + name
	dir := base
	for i := 2; taken(dir); i++ {
		dir = fmt.Sprintf("%s-%d", base, i)
	}
	return dir
}

// queueWiki marks a repository's docs/ as due now and starts the sync.
func queueWiki(app core.App, t *tree.Tree, row *core.Record) {
	row.Set("wiki_pending", true)
	row.Set("wiki_attempts", 0)
	row.Set("wiki_next", time.Now().UTC())
	if err := app.Save(row); err != nil {
		app.Logger().Error("wiki: could not queue the sync", "repo", row.Id, "err", err)
		return
	}
	if t == nil {
		return
	}
	id := row.Id
	WikiRunner(func() { _ = SyncWiki(app, t, id) })
}

// wikiSyncs: one sync per repository at a time; a push during a sync waits for
// it and then finds the newer commit.
var wikiSyncs sync.Map

// SyncWiki brings a repository's docs/ into its folder, and records how it
// went: a failure is retried by the cron with a backoff, up to a dozen times,
// and the next push starts over.
func SyncWiki(app core.App, t *tree.Tree, repoID string) error {
	mu, _ := wikiSyncs.LoadOrStore(repoID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	row, err := app.FindRecordById("workspace_repos", repoID)
	if err != nil {
		return nil // unlinked meanwhile
	}
	if row.GetString("wiki_dir") == "" || row.GetInt("gh_hook") <= 0 {
		row.Set("wiki_pending", false)
		return app.Save(row)
	}
	sha, err := syncWikiOnce(app, t, row)
	// Fresh: a push may have queued it again while this ran.
	if fresh, ferr := app.FindRecordById("workspace_repos", repoID); ferr == nil {
		row = fresh
	}
	if err != nil {
		n := row.GetInt("wiki_attempts") + 1
		row.Set("wiki_attempts", n)
		row.Set("wiki_pending", n < wikiMaxAttempts)
		row.Set("wiki_next", time.Now().UTC().Add(wikiBackoff(n)))
		row.Set("wiki_error", truncateText(err.Error(), 480))
		app.Logger().Warn("wiki: sync failed", "repo", repoID, "attempt", n, "err", err)
	} else {
		row.Set("wiki_pending", false)
		row.Set("wiki_attempts", 0)
		row.Set("wiki_error", "")
		row.Set("wiki_sha", sha)
		row.Set("wiki_synced", time.Now().UTC())
	}
	if serr := app.Save(row); serr != nil {
		app.Logger().Error("wiki: could not save the sync state", "repo", repoID, "err", serr)
	}
	return err
}

// gitBlobSHA is the id git gives a file's content: what GitHub's tree lists,
// so a page whose bytes are already here is not fetched again.
func gitBlobSHA(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// wikiFile says whether a path of the repository is a page that comes over.
func wikiFile(p string) bool {
	if !strings.HasPrefix(p, tree.DirDocs+"/") {
		return false
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".excalidraw":
		return true
	}
	return false
}

// syncWikiOnce does the work and answers the commit it synced.
func syncWikiOnce(app core.App, t *tree.Tree, row *core.Record) (string, error) {
	full := ghFullName(row.GetString("url"))
	if full == "" {
		return "", fmt.Errorf("%s is not a repository on github.com", row.GetString("url"))
	}
	ws, err := app.FindRecordById("workspaces", row.GetString("workspace"))
	if err != nil {
		return "", err
	}
	repoDir := ws.GetString("repo_path")
	token := githubToken(app, ws.Id)
	if token == "" {
		return "", fmt.Errorf("the project has no GitHub token")
	}
	info, err := ghRepo(token, full)
	if err != nil {
		return "", err
	}
	sha, treeSHA, err := ghHead(token, full, info.DefaultBranch)
	if err != nil {
		return "", err
	}
	dir := tree.DirDocs + "/" + row.GetString("wiki_dir")
	if sha == row.GetString("wiki_sha") {
		return sha, nil
	}
	entries, truncated, err := ghTree(token, full, treeSHA)
	if err != nil {
		return "", err
	}

	mirror := wikiAssets + "/" + row.GetString("wiki_dir")
	want := map[string]ghTreeEntry{}
	for _, e := range entries {
		if e.Type != "blob" || e.Size > wikiMaxFile {
			continue
		}
		var local string
		switch {
		case wikiFile(e.Path):
			local = dir + "/" + strings.TrimPrefix(e.Path, tree.DirDocs+"/")
		case wikiImage(e.Path):
			local = mirror + "/" + strings.TrimPrefix(e.Path, tree.DirDocs+"/")
		default:
			continue
		}
		if _, err := tree.Classify(local); err != nil {
			continue
		}
		want[local] = e
	}
	writes := map[string][]byte{}
	for local, e := range want {
		if cur, err := t.ReadBytes(repoDir, local); err == nil && gitBlobSHA(cur) == e.SHA {
			continue
		}
		b, err := ghBlob(token, full, e.SHA)
		if err != nil {
			return "", err
		}
		writes[local] = b
	}
	// What is there and no longer in the repository goes, unless GitHub cut
	// the listing short: then nothing is removed on a guess.
	removes := []string{}
	if !truncated {
		have, err := t.Tree(repoDir)
		if err != nil {
			return "", err
		}
		for _, e := range have {
			if e.Dir || !(strings.HasPrefix(e.Path, dir+"/") || strings.HasPrefix(e.Path, mirror+"/")) {
				continue
			}
			if _, ok := want[e.Path]; !ok {
				removes = append(removes, e.Path)
			}
		}
	}
	if len(writes) == 0 && len(removes) == 0 {
		return sha, nil
	}
	short := sha
	if len(short) > 7 {
		short = short[:7]
	}
	if err := t.Batch(repoDir, writes, removes, "GitHub "+full+" <noreply@github.com>",
		fmt.Sprintf("Sync docs/ from %s@%s", full, short)); err != nil {
		return "", err
	}
	// One event for the whole sync, on the workspace: it never warms.
	record(app, ws.Id, "workspace", ws.Id, EvDocChanged, "", map[string]any{
		"path": dir + "/", "source": "github", "repo": full, "sha": sha,
		"written": len(writes), "removed": len(removes),
	})
	return sha, nil
}

// RetryWikiSyncs runs the syncs that are due: the ones that failed, once their
// backoff is over, and any a restart left queued.
func RetryWikiSyncs(app core.App, t *tree.Tree, now time.Time) int {
	rows, err := app.FindRecordsByFilter("workspace_repos",
		"wiki_pending = true && wiki_next <= {:now}", "wiki_next", 20, 0,
		dbx.Params{"now": now.UTC().Format("2006-01-02 15:04:05.000Z")})
	if err != nil {
		return 0
	}
	for _, r := range rows {
		_ = SyncWiki(app, t, r.Id)
	}
	return len(rows)
}

// queueWikiOnPush: a push to the repository's default branch queues the sync
// of a repository connected with the token. Any other push is only facts.
func queueWikiOnPush(app core.App, t *tree.Tree, row *core.Record, body []byte) bool {
	if row.GetString("wiki_dir") == "" || row.GetInt("gh_hook") <= 0 {
		return false
	}
	var p struct {
		Ref        string `json:"ref"`
		Repository struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repository"`
	}
	if json.Unmarshal(body, &p) != nil || p.Repository.DefaultBranch == "" ||
		p.Ref != "refs/heads/"+p.Repository.DefaultBranch {
		return false
	}
	queueWiki(app, t, row)
	return true
}

// ---- read-only folders ----

// wikiSource is the repository a document path is synced from (`owner/repo`)
// and the folder it lands in, or "" when nothing syncs it.
func wikiSource(app core.App, wsID, doc string) (full, dir string) {
	doc = strings.ToLower(path.Clean(strings.TrimPrefix(strings.TrimSpace(doc), "/")))
	if !strings.HasPrefix(doc, tree.DirDocs+"/") {
		return "", ""
	}
	rows, err := app.FindAllRecords("workspace_repos", dbx.NewExp(
		"workspace = {:ws} AND wiki_dir != '' AND gh_hook > 0", dbx.Params{"ws": wsID}))
	if err != nil {
		return "", ""
	}
	for _, r := range rows {
		d := tree.DirDocs + "/" + r.GetString("wiki_dir")
		if l := strings.ToLower(d); doc == l || strings.HasPrefix(doc, l+"/") {
			full = ghFullName(r.GetString("url"))
			if full == "" {
				full = r.GetString("url")
			}
			return full, d
		}
	}
	return "", ""
}

// wikiRepos are the repositories whose docs/ this workspace's wiki syncs
// (`owner/repo`), or none. While there is one, the whole wiki is read-only:
// it is changed with commits to those repositories.
func wikiRepos(app core.App, wsID string) []string {
	rows, err := app.FindAllRecords("workspace_repos", dbx.NewExp(
		"workspace = {:ws} AND wiki_dir != '' AND gh_hook > 0", dbx.Params{"ws": wsID}))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		full := ghFullName(r.GetString("url"))
		if full == "" {
			full = r.GetString("url")
		}
		out = append(out, full)
	}
	sort.Strings(out)
	return out
}

// refuseSynced is the rule every document write goes through: while a
// repository syncs the wiki, no page under docs/ is written here, neither one
// that came from GitHub nor any other. The wiki is changed with commits there.
// The sync itself writes through the tree, not through here. A thread's
// document and the project's README are not the wiki.
func refuseSynced(app core.App, wsID, doc string) error {
	if full, _ := wikiSource(app, wsID, doc); full != "" {
		return Invalid(i18n.Errorf("This page comes from GitHub (%s); change it there.", full))
	}
	clean := strings.ToLower(path.Clean(strings.TrimPrefix(strings.TrimSpace(doc), "/")))
	if !strings.HasPrefix(clean, tree.DirDocs+"/") {
		return nil
	}
	if repos := wikiRepos(app, wsID); len(repos) > 0 {
		return Invalid(i18n.Errorf("This project's wiki comes from GitHub (%s); change it with a commit there.", strings.Join(repos, ", ")))
	}
	return nil
}

// imageRef is a link or an image in rendered HTML.
var imageRef = regexp.MustCompile(`(src|href)="([^"]+)"`)

// syncedImages points a wiki page's relative image links at the images its
// repository's sync mirrored (assets/github/<wiki_dir>/). In the repository
// the page at docs/guide/setup.md says `../img/arch.png`; here it sits at
// docs/<wiki_dir>/guide/setup.md and the image at
// assets/github/<wiki_dir>/img/arch.png. `/docs/img/arch.png`, from the
// repository's root, works too. Only a link whose image is there is changed,
// so a page of the project's own is left alone, and it keeps working after
// the repository is unlinked without purging. The result is `assets/…`, which
// withAssets turns into the route that serves it.
func syncedImages(t *tree.Tree, repo, page, rendered string) string {
	if t == nil || !strings.HasPrefix(page, tree.DirDocs+"/") || !strings.Contains(rendered, "=\"") {
		return rendered
	}
	folder, _, _ := strings.Cut(strings.TrimPrefix(page, tree.DirDocs+"/"), "/")
	return imageRef.ReplaceAllStringFunc(rendered, func(m string) string {
		sub := imageRef.FindStringSubmatch(m)
		attr, ref := sub[1], html.UnescapeString(sub[2])
		ref, _, _ = strings.Cut(ref, "#")
		ref, _, _ = strings.Cut(ref, "?")
		if ref == "" || strings.Contains(ref, ":") || strings.HasPrefix(ref, "//") || !tree.IsImage(ref) {
			return m
		}
		if raw, err := url.PathUnescape(ref); err == nil {
			ref = raw
		}
		var p string
		if rest, ok := strings.CutPrefix(ref, "/"+tree.DirDocs+"/"); ok {
			p = tree.DirDocs + "/" + folder + "/" + rest
		} else if strings.HasPrefix(ref, "/") {
			return m
		} else {
			p = path.Join(path.Dir(page), ref)
		}
		rest, ok := strings.CutPrefix(p, tree.DirDocs+"/"+folder+"/")
		if !ok {
			return m
		}
		mirror := wikiAssets + "/" + folder + "/" + rest
		if !t.Has(repo, mirror) {
			return m
		}
		return attr + `="` + (&url.URL{Path: mirror}).EscapedPath() + `"`
	})
}

// sourceOf is where a page comes from, for the reader: `owner/repo` and the
// file on GitHub.
func sourceOf(app core.App, wsID, doc string) (full, link string) {
	full, dir := wikiSource(app, wsID, doc)
	if full == "" {
		return "", ""
	}
	rest := doc[min(len(doc), len(dir)+1):]
	return full, "https://github.com/" + full + "/blob/HEAD/" + tree.DirDocs + "/" + rest
}

// ---- hooks ----

// wikiFields are the sync's own state on `workspace_repos`: the server writes
// them, never a request to the records API.
var wikiFields = []string{"wiki_dir", "gh_hook", "wiki_sha", "wiki_pending", "wiki_attempts", "wiki_next", "wiki_error", "wiki_synced"}

func registerWikiGitHub(app core.App, t *tree.Tree) {
	app.OnRecordCreateRequest("workspace_repos").BindFunc(func(e *core.RecordRequestEvent) error {
		for _, f := range wikiFields {
			e.Record.Set(f, nil)
		}
		return e.Next()
	})
	app.OnRecordUpdateRequest("workspace_repos").BindFunc(func(e *core.RecordRequestEvent) error {
		if orig := e.Record.Original(); orig != nil {
			for _, f := range wikiFields {
				e.Record.Set(f, orig.Get(f))
			}
		}
		return e.Next()
	})

	// Unlinking a repository connected with the token takes its webhook off
	// GitHub, best effort; its pages stay as ordinary ones (the row that made
	// them read-only is gone).
	app.OnRecordAfterDeleteSuccess("workspace_repos").BindFunc(func(e *core.RecordEvent) error {
		if id := int64(e.Record.GetInt("gh_hook")); id > 0 {
			dropGitHubHook(e.App, e.Record.GetString("workspace"), e.Record.GetString("url"), id)
		}
		return e.Next()
	})

	app.Cron().MustAdd("bubbleWikiSync", "*/5 * * * *", func() { RetryWikiSyncs(app, t, time.Now()) })
}

// dropGitHubHook deletes a webhook Bubble Work registered, best effort.
func dropGitHubHook(app core.App, wsID, repoURL string, id int64) {
	full, token := ghFullName(repoURL), githubToken(app, wsID)
	if full == "" || token == "" {
		return
	}
	if err := ghDeleteHook(token, full, id); err != nil {
		app.Logger().Warn("github: could not delete the webhook", "repo", full, "hook", id, "err", err)
	}
}
