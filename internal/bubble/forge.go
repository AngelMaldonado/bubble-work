package bubble

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Forges: where the code lives tells Bubble Work what happened, so nobody has
// to report it.
//
// Every provider speaks one small set of FACTS. An adapter (GitHub first)
// turns its webhooks into facts; ApplyFact turns facts into evidence and state
// moves. Another forge only needs an adapter.
//
// A commit, branch or pull request names a thread as `BW-3`: the thread with
// that number in the workspace the repository is linked to.
//
//	fact                  what Bubble Work does
//	commit pushed         evidence on the thread (a backlog thread starts)
//	change opened         evidence on the thread (a backlog thread starts)
//	review asked          the thread moves to review
//	review answered       changes requested: back to started (rework)
//	change merged         evidence; never completes the thread
//	deploy failed         a failed deployment on the workspace
//	deploy succeeded      nothing yet
//
// Nothing is written back to the forge's code. With a project's GitHub token
// (wiki_github.go) Bubble Work registers and deletes its own webhook, and a
// push to the default branch also syncs the repository's docs/ into the wiki.
const (
	FactCommitPushed    = "commit-pushed"
	FactChangeOpened    = "change-opened"
	FactReviewAsked     = "review-asked"
	FactReviewAnswered  = "review-answered"
	FactChangeMerged    = "change-merged"
	FactDeploySucceeded = "deploy-succeeded"
	FactDeployFailed    = "deploy-failed"
)

// EvDeployFailed is a failed deployment or a rollback, on a workspace. It never
// warms; flow metrics count it.
const EvDeployFailed = "deploy-failed"

// Fact is one thing a forge reports about a linked repository.
type Fact struct {
	Kind string
	// Where to look for `BW-n`: a commit message, a PR's title, body and branch.
	Text  string
	URL   string
	Title string
	// For FactReviewAnswered: whether the review asked for changes.
	ChangesRequested bool
}

var threadRef = regexp.MustCompile(`(?i)\bBW-(\d+)\b`)

// refs are the thread numbers a text names, each once, in order.
func refs(text string) []int {
	out := []int{}
	seen := map[int]bool{}
	for _, m := range threadRef.FindAllStringSubmatch(text, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// ApplyFact applies one fact from the repository `repo` (a workspace_repos
// row). It returns how many threads it touched. Idempotent: a webhook that is
// delivered twice adds no second link.
func ApplyFact(app core.App, repo *core.Record, f Fact) int {
	ws := repo.GetString("workspace")
	if f.Kind == FactDeployFailed {
		record(app, ws, "workspace", ws, EvDeployFailed, "", map[string]any{"url": f.URL, "title": f.Title})
		return 0
	}
	touched := 0
	for _, n := range refs(f.Text) {
		th, err := app.FindFirstRecordByFilter("threads", "workspace = {:ws} && seq = {:n}",
			dbx.Params{"ws": ws, "n": n})
		if err != nil {
			continue
		}
		switch f.Kind {
		case FactCommitPushed, FactChangeOpened, FactChangeMerged:
			if forgeEvidence(app, th, f.URL, f.Title) {
				touched++
			}
		case FactReviewAsked:
			switch groupOf(app, th.GetString("state")) {
			case "completed", "cancelled", "review":
			default:
				if forgeMove(app, th, "review") {
					touched++
				}
			}
		case FactReviewAnswered:
			if f.ChangesRequested && groupOf(app, th.GetString("state")) == "review" && forgeMove(app, th, "started") {
				touched++
			}
		}
	}
	return touched
}

// forgeEvidence links a URL to a thread once. The thread_links hook records
// the evidence (and starts a backlog thread: a link is how it starts).
func forgeEvidence(app core.App, th *core.Record, url, title string) bool {
	if url == "" {
		return false
	}
	if n, _ := app.CountRecords("thread_links", dbx.HashExp{"thread": th.Id, "url": url}); n > 0 {
		return false
	}
	col, err := app.FindCollectionByNameOrId("thread_links")
	if err != nil {
		return false
	}
	r := core.NewRecord(col)
	r.Set("thread", th.Id)
	r.Set("url", url)
	r.Set("title", truncateText(title, 200))
	if err := app.Save(r); err != nil {
		app.Logger().Error("forge: could not link evidence", "thread", th.Id, "err", err)
		return false
	}
	return true
}

// forgeMove moves a thread to the first state of a group, logged with
// `reason: forge`.
func forgeMove(app core.App, th *core.Record, group string) bool {
	rows, err := app.FindRecordsByFilter("states", "workspace = {:ws} && group = {:g}", "position", 1, 0,
		dbx.Params{"ws": th.GetString("workspace"), "g": group})
	if err != nil || len(rows) == 0 {
		return false
	}
	th.Set("state", rows[0].Id)
	th.Set(reasonKey, "forge")
	if err := app.Save(th); err != nil {
		app.Logger().Error("forge: could not move the thread", "thread", th.Id, "err", err)
		return false
	}
	return true
}

// ---- GitHub ----

// githubFacts turns one GitHub webhook into facts.
func githubFacts(event string, body []byte) ([]Fact, error) {
	type user struct {
		Login string `json:"login"`
	}
	type pr struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Merged  bool   `json:"merged"`
		Merge   string `json:"merge_commit_sha"`
		Head    struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	var p struct {
		Action  string `json:"action"`
		Ref     string `json:"ref"`
		Commits []struct {
			ID      string `json:"id"`
			Message string `json:"message"`
			URL     string `json:"url"`
		} `json:"commits"`
		PullRequest pr `json:"pull_request"`
		Review      struct {
			State   string `json:"state"`
			HTMLURL string `json:"html_url"`
		} `json:"review"`
		Repository struct {
			HTMLURL string `json:"html_url"`
		} `json:"repository"`
		DeploymentStatus struct {
			State       string `json:"state"`
			TargetURL   string `json:"target_url"`
			LogURL      string `json:"log_url"`
			Environment string `json:"environment"`
		} `json:"deployment_status"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	prText := func(x pr) string { return x.Title + "\n" + x.Body + "\n" + x.Head.Ref }

	out := []Fact{}
	switch event {
	case "push":
		branch := strings.TrimPrefix(p.Ref, "refs/heads/")
		for _, c := range p.Commits {
			first, _, _ := strings.Cut(c.Message, "\n")
			short := c.ID
			if len(short) > 7 {
				short = short[:7]
			}
			out = append(out, Fact{Kind: FactCommitPushed, Text: c.Message + "\n" + branch,
				URL: c.URL, Title: short + " " + first})
		}
	case "pull_request":
		x := p.PullRequest
		switch {
		case p.Action == "opened" || p.Action == "reopened":
			out = append(out, Fact{Kind: FactChangeOpened, Text: prText(x), URL: x.HTMLURL,
				Title: fmt.Sprintf("PR #%d %s", x.Number, x.Title)})
		case p.Action == "review_requested":
			out = append(out, Fact{Kind: FactReviewAsked, Text: prText(x)})
		case p.Action == "closed" && x.Merged:
			url := x.HTMLURL
			if x.Merge != "" && p.Repository.HTMLURL != "" {
				url = p.Repository.HTMLURL + "/commit/" + x.Merge
			}
			out = append(out, Fact{Kind: FactChangeMerged, Text: prText(x), URL: url,
				Title: fmt.Sprintf("merged PR #%d %s", x.Number, x.Title)})
		}
	case "pull_request_review":
		if p.Action == "submitted" {
			out = append(out, Fact{Kind: FactReviewAnswered, Text: prText(p.PullRequest),
				ChangesRequested: p.Review.State == "changes_requested", URL: p.Review.HTMLURL})
		}
	case "deployment_status":
		d := p.DeploymentStatus
		url := d.LogURL
		if url == "" {
			url = d.TargetURL
		}
		switch d.State {
		case "failure", "error":
			out = append(out, Fact{Kind: FactDeployFailed, URL: url, Title: "deploy " + d.Environment + " " + d.State})
		case "success":
			out = append(out, Fact{Kind: FactDeploySucceeded, URL: url})
		}
	}
	return out, nil
}

func validSignature(secret string, body []byte, header string) bool {
	if secret == "" || !strings.HasPrefix(header, "sha256=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := mac.Sum(nil)
	got, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	return err == nil && hmac.Equal(got, want)
}

// newHookSecret is a webhook's signing secret.
func newHookSecret() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return "bwh_" + hex.EncodeToString(b)
}

func registerForge(app core.App, t *tree.Tree) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		person := apis.RequireAuth("users")

		// The webhook. Unauthenticated by design: the signature is the proof.
		se.Router.POST("/api/hooks/github/{repo}", func(e *core.RequestEvent) error {
			repo, err := e.App.FindRecordById("workspace_repos", e.Request.PathValue("repo"))
			if err != nil || repo.GetString("hook_secret") == "" {
				return e.NotFoundError("", nil)
			}
			body, err := io.ReadAll(io.LimitReader(e.Request.Body, 5<<20))
			if err != nil {
				return e.BadRequestError("", err)
			}
			if !validSignature(repo.GetString("hook_secret"), body, e.Request.Header.Get("X-Hub-Signature-256")) {
				return e.UnauthorizedError("bad signature", nil)
			}
			event := e.Request.Header.Get("X-GitHub-Event")
			if event == "ping" {
				return e.JSON(http.StatusOK, map[string]any{"ok": true})
			}
			facts, err := githubFacts(event, body)
			if err != nil {
				return e.BadRequestError("", err)
			}
			touched := 0
			for _, f := range facts {
				touched += ApplyFact(e.App, repo, f)
			}
			// The wiki's sync runs in the background: GitHub wants its answer fast.
			wiki := event == "push" && queueWikiOnPush(e.App, t, repo, body)
			return e.JSON(http.StatusOK, map[string]any{"facts": len(facts), "threads": touched, "wiki": wiki})
		})

		// Connect (or reconnect) a repository: a new secret, shown once.
		se.Router.POST("/api/repos/{id}/hook", func(e *core.RequestEvent) error {
			repo, err := e.App.FindRecordById("workspace_repos", e.Request.PathValue("id"))
			if err != nil || !leadsWorkspace(e.App, e.Auth, repo.GetString("workspace")) {
				return e.NotFoundError("", nil)
			}
			secret := newHookSecret()
			repo.Set("hook_secret", secret)
			repo.Set("hooked", true)
			if err := e.App.Save(repo); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			// A path: the browser knows the public origin better than the server.
			return e.JSON(http.StatusOK, map[string]any{"path": "/api/hooks/github/" + repo.Id, "secret": secret})
		}).Bind(person)

		se.Router.DELETE("/api/repos/{id}/hook", func(e *core.RequestEvent) error {
			repo, err := e.App.FindRecordById("workspace_repos", e.Request.PathValue("id"))
			if err != nil || !leadsWorkspace(e.App, e.Auth, repo.GetString("workspace")) {
				return e.NotFoundError("", nil)
			}
			// Registered with the token: off GitHub too (best effort), and the
			// wiki stops syncing. Its pages stay, editable again; a new
			// connection pulls them all over again.
			if id := int64(repo.GetInt("gh_hook")); id > 0 {
				dropGitHubHook(e.App, repo.GetString("workspace"), repo.GetString("url"), id)
			}
			repo.Set("hook_secret", "")
			repo.Set("hooked", false)
			repo.Set("gh_hook", 0)
			repo.Set("wiki_sha", "")
			repo.Set("wiki_pending", false)
			if err := e.App.Save(repo); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(person)
		return se.Next()
	})
}
