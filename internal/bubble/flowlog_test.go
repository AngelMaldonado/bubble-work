package bubble_test

import (
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

type world struct {
	app    core.App
	tree   *tree.Tree
	person *core.Record
	ws     *core.Record
	repo   string
}

// A real app on a temporary data directory, with every migration and every hook.
func newWorld(t *testing.T) world {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	// The fury hook recomputes 2 s after the last write (furyhook.go, soon). Let
	// that timer fire while the app is still up, or it queries a closed database.
	t.Cleanup(func() {
		time.Sleep(2100 * time.Millisecond)
		_ = testapp.Close(app)
	})
	if _, err := core.NewMigrationsRunner(app, core.AppMigrations).Up(); err != nil {
		t.Fatal(err)
	}
	tr, err := tree.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bubble.Register(app, tr)

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	u := core.NewRecord(users)
	u.Set("email", "ana@example.com")
	u.Set("name", "Ana")
	u.Set("role", "lead")
	u.Set("verified", true)
	u.SetPassword("longpassword1")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	team, err := bubble.CreateTeam(app, u, "Equipo", false)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := bubble.CreateWorkspace(app, u, "Alpha", "alpha", team.Id)
	if err != nil {
		t.Fatal(err)
	}
	_, repo, err := bubble.WorkspaceFor(app, u, ws.Id)
	if err != nil {
		t.Fatal(err)
	}
	return world{app: app, tree: tr, person: u, ws: ws, repo: repo}
}

func (w world) thread(t *testing.T, name string) *core.Record {
	t.Helper()
	th, err := bubble.CreateThread(w.app, w.person, w.ws, name, "")
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func (w world) move(t *testing.T, th *core.Record, state string) {
	t.Helper()
	time.Sleep(5 * time.Millisecond) // events are stamped to the millisecond
	if _, err := bubble.SetThread(w.app, w.person, th.Id, bubble.ThreadEdit{State: &state}); err != nil {
		t.Fatalf("move to %s: %v", state, err)
	}
}

func (w world) group(t *testing.T, threadID string) string {
	t.Helper()
	th, err := w.app.FindRecordById("threads", threadID)
	if err != nil {
		t.Fatal(err)
	}
	if th.GetString("state") == "" {
		return ""
	}
	st, err := w.app.FindRecordById("states", th.GetString("state"))
	if err != nil {
		t.Fatal(err)
	}
	return st.GetString("group")
}

func (w world) moves(t *testing.T, threadID string) []*core.Record {
	t.Helper()
	rows, err := w.app.FindRecordsByFilter("events", "target = {:t} && kind = 'state-changed'", "at", 0, 0,
		dbx.Params{"t": threadID})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (w world) write(t *testing.T, th *core.Record, content string) {
	t.Helper()
	time.Sleep(5 * time.Millisecond)
	fresh, err := w.app.FindRecordById("threads", th.Id)
	if err != nil {
		t.Fatal(err)
	}
	path := fresh.GetString("doc_path")
	base := ""
	if doc, err := bubble.ReadDoc(w.app, w.tree, w.ws, w.repo, path); err == nil {
		base = doc.Hash
	}
	if _, err := bubble.Apply(w.app, w.person, w.tree, w.ws, w.repo, path, "test",
		bubble.Patch{Base: base, Content: &content}); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// The heat inputs of a thread, as the evidence view gives them.
func evidenceOf(t *testing.T, app core.App, threadID string) [3]string {
	t.Helper()
	r, err := app.FindRecordById("thread_evidence", threadID)
	if err != nil {
		t.Fatal(err)
	}
	return [3]string{r.GetString("last_warm_at"), r.GetString("last_any_at"), r.GetString("warm_count")}
}

// Every state change is logged, with the groups it left and entered and who
// made it, and none of it reaches heat: not the warm time, not the pulse, not
// the count. This is what keeps buoyancy exactly as it was.
func TestStateChangesAreLoggedAndNeverWarm(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Port the engine")
	before := evidenceOf(t, w.app, th.Id)

	w.move(t, th, "committed")
	w.move(t, th, "started")
	w.move(t, th, "review")
	w.move(t, th, "started") // changes requested

	got := w.moves(t, th.Id)
	want := [][2]string{{"", "unstarted"}, {"unstarted", "started"}, {"started", "review"}, {"review", "started"}}
	if len(got) != len(want) {
		t.Fatalf("logged %d state changes, want %d", len(got), len(want))
	}
	for i, e := range got {
		meta := map[string]any{}
		_ = e.UnmarshalJSONField("meta", &meta)
		if meta["from_group"] != want[i][0] || meta["to_group"] != want[i][1] {
			t.Errorf("move %d: %v → %v, want %s → %s", i, meta["from_group"], meta["to_group"], want[i][0], want[i][1])
		}
		if e.GetString("actor") != w.person.Id {
			t.Errorf("move %d: actor %q, want the person", i, e.GetString("actor"))
		}
	}

	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("state changes moved the heat inputs: before %v, after %v", before, after)
	}
}

// Completing still warms exactly as before (one thread-completed), and the
// move into `completed` is logged on top without warming again.
func TestCompletingWarmsOnceAndIsLogged(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Ship it")
	w.move(t, th, "started")
	time.Sleep(5 * time.Millisecond)
	if _, err := bubble.CompleteThread(w.app, w.person, th.Id); err != nil {
		t.Fatal(err)
	}
	n, err := w.app.CountRecords("events", dbx.HashExp{"target": th.Id, "kind": "thread-completed"})
	if err != nil || n != 1 {
		t.Fatalf("thread-completed recorded %d times, want 1 (%v)", n, err)
	}
	last := w.moves(t, th.Id)
	meta := map[string]any{}
	_ = last[len(last)-1].UnmarshalJSONField("meta", &meta)
	if meta["to_group"] != "completed" {
		t.Errorf("last move went to %v, want completed", meta["to_group"])
	}
}

// A committed thread starts on its first evidence of any kind; a backlog thread
// starts only on a link, because writing its document is planning.
func TestAutoStartOnFirstEvidence(t *testing.T) {
	w := newWorld(t)

	backlog := w.thread(t, "Someday")
	w.write(t, backlog, "# Someday\n\nWhy this exists.\n")
	if g := w.group(t, backlog.Id); g != "" {
		t.Errorf("writing a backlog thread's document started it (group %q)", g)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := bubble.AddLink(w.app, w.person, backlog.Id, "https://example.com/pr/1", "PR"); err != nil {
		t.Fatal(err)
	}
	if g := w.group(t, backlog.Id); g != "started" {
		t.Errorf("a link on a backlog thread left it in %q, want started", g)
	}

	committed := w.thread(t, "This week")
	w.move(t, committed, "committed")
	w.write(t, committed, "# This week\n\n- [ ] first step\n")
	if g := w.group(t, committed.Id); g != "started" {
		t.Errorf("a document edit on a committed thread left it in %q, want started", g)
	}
	moves := w.moves(t, committed.Id)
	meta := map[string]any{}
	_ = moves[len(moves)-1].UnmarshalJSONField("meta", &meta)
	if meta["reason"] != "evidence" {
		t.Errorf("the automatic start should say why, got %v", meta["reason"])
	}

	done := w.thread(t, "Already done")
	if _, err := bubble.CompleteThread(w.app, w.person, done.Id); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := bubble.AddLink(w.app, w.person, done.Id, "https://example.com/pr/2", "PR"); err != nil {
		t.Fatal(err)
	}
	if g := w.group(t, done.Id); g != "completed" {
		t.Errorf("evidence on a completed thread moved it to %q", g)
	}
}

// A new workspace gets the five founding states, in group order.
func TestFoundingStates(t *testing.T) {
	w := newWorld(t)
	rows, err := w.app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0,
		dbx.Params{"ws": w.ws.Id})
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, r := range rows {
		got = append(got, r.GetString("group"))
	}
	want := []string{"backlog", "unstarted", "started", "review", "completed"}
	if len(got) != len(want) {
		t.Fatalf("groups %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("groups %v, want %v", got, want)
		}
	}
}

// A team with one-week cycles that started yesterday: a thread committed,
// started and completed today is an interruption, is completed, and has a
// cycle time.
func TestTeamFlow(t *testing.T) {
	w := newWorld(t)
	teamID := w.ws.GetString("team")
	team, err := w.app.FindRecordById("teams", teamID)
	if err != nil {
		t.Fatal(err)
	}
	team.Set("cycle_weeks", 1)
	team.Set("cycle_start", time.Now().UTC().Add(-24*time.Hour).Format("2006-01-02")+" 00:00:00.000Z")
	if err := w.app.Save(team); err != nil {
		t.Fatal(err)
	}

	th := w.thread(t, "Pulled in")
	w.move(t, th, "committed")
	w.move(t, th, "started")
	time.Sleep(5 * time.Millisecond)
	if _, err := bubble.CompleteThread(w.app, w.person, th.Id); err != nil {
		t.Fatal(err)
	}

	v, err := bubble.TeamFlow(w.app, w.person, teamID, 3, time.Now().UTC().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Periods) == 0 {
		t.Fatal("no periods")
	}
	cur := v.Periods[0]
	if cur.Kind != "cycle" || cur.Number != 1 {
		t.Errorf("the current period is %s %d, want cycle 1", cur.Kind, cur.Number)
	}
	if len(cur.Interruptions) != 1 || cur.Interruptions[0] != th.Id {
		t.Errorf("interruptions %v, want the thread", cur.Interruptions)
	}
	if len(cur.Completed) != 1 || cur.CycleTime.N != 1 {
		t.Errorf("completed %v, cycle time %+v; want the thread, measured", cur.Completed, cur.CycleTime)
	}
	if v.Threads[th.Id].Name != "Pulled in" || v.Threads[th.Id].Workspace != "alpha" {
		t.Errorf("thread named %+v", v.Threads[th.Id])
	}
}

// Facts from a forge: a commit naming BW-n links evidence once and starts a
// backlog thread; a review request moves it to review; changes requested send
// it back; a merge adds evidence and does NOT complete it; a failed deploy is
// recorded on the workspace.
func TestForgeFacts(t *testing.T) {
	w := newWorld(t)
	col, _ := w.app.FindCollectionByNameOrId("workspace_repos")
	repo := core.NewRecord(col)
	repo.Set("workspace", w.ws.Id)
	repo.Set("url", "https://github.com/acme/engine")
	if err := w.app.Save(repo); err != nil {
		t.Fatal(err)
	}
	th := w.thread(t, "Port the engine")
	seq := th.GetInt("seq")
	ref := "BW-" + strconv.Itoa(seq)

	commit := bubble.Fact{Kind: bubble.FactCommitPushed, Text: "fix: " + ref, URL: "https://github.com/acme/engine/commit/1", Title: "1 fix"}
	if n := bubble.ApplyFact(w.app, repo, commit); n != 1 {
		t.Fatalf("commit touched %d threads, want 1", n)
	}
	if n := bubble.ApplyFact(w.app, repo, commit); n != 0 {
		t.Errorf("the same commit delivered twice touched %d threads", n)
	}
	links, _ := w.app.CountRecords("thread_links", dbx.HashExp{"thread": th.Id})
	if links != 1 {
		t.Errorf("%d links, want 1", links)
	}
	if g := w.group(t, th.Id); g != "started" {
		t.Errorf("a commit left the backlog thread in %q, want started", g)
	}

	time.Sleep(5 * time.Millisecond)
	bubble.ApplyFact(w.app, repo, bubble.Fact{Kind: bubble.FactReviewAsked, Text: ref})
	if g := w.group(t, th.Id); g != "review" {
		t.Errorf("review requested left it in %q", g)
	}
	time.Sleep(5 * time.Millisecond)
	bubble.ApplyFact(w.app, repo, bubble.Fact{Kind: bubble.FactReviewAnswered, Text: ref, ChangesRequested: true})
	if g := w.group(t, th.Id); g != "started" {
		t.Errorf("changes requested left it in %q, want started", g)
	}
	time.Sleep(5 * time.Millisecond)
	bubble.ApplyFact(w.app, repo, bubble.Fact{Kind: bubble.FactChangeMerged, Text: ref, URL: "https://github.com/acme/engine/commit/2"})
	if g := w.group(t, th.Id); g != "started" {
		t.Errorf("a merge moved it to %q; it must never complete a thread", g)
	}

	bubble.ApplyFact(w.app, repo, bubble.Fact{Kind: bubble.FactDeployFailed, URL: "https://ci/1"})
	n, _ := w.app.CountRecords("events", dbx.HashExp{"workspace": w.ws.Id, "kind": "deploy-failed"})
	if n != 1 {
		t.Errorf("%d failed deployments recorded, want 1", n)
	}

	// Another workspace's BW-n is not this repository's business.
	if got := bubble.ApplyFact(w.app, repo, bubble.Fact{Kind: bubble.FactCommitPushed, Text: "BW-999", URL: "https://x/3"}); got != 0 {
		t.Errorf("an unknown thread number touched %d threads", got)
	}
}

// A link is one piece of evidence, whichever door it came through.
func TestLinkRecordedOnce(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Linked")
	if _, err := bubble.AddLink(w.app, w.person, th.Id, "https://example.com/1", "one"); err != nil {
		t.Fatal(err)
	}
	evs, _ := w.app.FindRecordsByFilter("events", "target = {:t} && kind = 'link-added'", "", 0, 0, dbx.Params{"t": th.Id})
	if len(evs) != 1 {
		t.Fatalf("one link recorded %d times", len(evs))
	}
	if evs[0].GetString("actor") != w.person.Id {
		t.Errorf("link credited to %q, want the person", evs[0].GetString("actor"))
	}
}

// A team's default template starts a new thread's document; `none` starts it
// blank; an unknown name is refused with the names there are.
func TestThreadTemplates(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	if _, err := bubble.SaveTemplate(w.app, w.person, team, "", bubble.TemplateIn{
		Name: "Spike", Body: "# {{name}}\n\n## Question\n\n- [ ] answer it\n", Default: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SaveTemplate(w.app, w.person, team, "", bubble.TemplateIn{Name: "Bug", Body: "# Bug\n"}); err != nil {
		t.Fatal(err)
	}

	th := w.thread(t, "Why is it slow")
	if got, err := bubble.StartFromTemplate(w.app, w.person, w.tree, th, ""); err != nil || got != "Spike" {
		t.Fatalf("default template: %q, %v", got, err)
	}
	doc, err := bubble.ReadDoc(w.app, w.tree, w.ws, w.repo, th.GetString("doc_path"))
	if err != nil || !strings.HasPrefix(doc.Content, "# Why is it slow\n") {
		t.Errorf("document %q (%v), want the template with the thread's name", doc.Content, err)
	}

	blank := w.thread(t, "Blank")
	if got, err := bubble.StartFromTemplate(w.app, w.person, w.tree, blank, "none"); err != nil || got != "" {
		t.Errorf("none: %q, %v", got, err)
	}
	other := w.thread(t, "Other")
	if _, err := bubble.StartFromTemplate(w.app, w.person, w.tree, other, "Nope"); err == nil || !strings.Contains(err.Error(), "Spike") {
		t.Errorf("an unknown template should be refused with the names there are, got %v", err)
	}
}
