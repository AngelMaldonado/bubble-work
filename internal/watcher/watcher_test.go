package watcher_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	"github.com/AngelMaldonado/bubble-work/internal/watcher"
	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

type world struct {
	app    core.App
	tree   *tree.Tree
	person *core.Record
	ws     *core.Record
	repo   string
	team   string
}

// A real app with every migration and hook, one team with a cycle that began
// three days ago, AI fury and the Watcher on, and a proxy configured.
func newWorld(t *testing.T) world {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		time.Sleep(2100 * time.Millisecond) // the fury hook's timer (furyhook.go)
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

	users, _ := app.FindCollectionByNameOrId("users")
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
	team.Set("cycle_weeks", 2)
	team.Set("cooldown_weeks", 1)
	team.Set("cycle_start", time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3).Format("2006-01-02")+" 00:00:00.000Z")
	if err := app.Save(team); err != nil {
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

	aiCol, _ := app.FindCollectionByNameOrId("ai_config")
	ai := core.NewRecord(aiCol)
	ai.Set("base_url", "http://proxy.invalid/v1")
	ai.Set("api_key", "k")
	ai.Set("model", "base-model")
	if err := app.Save(ai); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SetTeamFeature(app, u, team.Id, "watcher", "on"); err == nil {
		t.Fatal("the Watcher went on without AI fury")
	}
	if _, err := bubble.SetTeamFeature(app, u, team.Id, "fury", "on"); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SetTeamFeature(app, u, team.Id, "watcher", "on"); err != nil {
		t.Fatal(err)
	}
	return world{app: app, tree: tr, person: u, ws: ws, repo: repo, team: team.Id}
}

func (w world) thread(t *testing.T, name string) *core.Record {
	t.Helper()
	th, err := bubble.CreateThread(w.app, w.person, w.ws, name, "")
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func (w world) write(t *testing.T, th *core.Record, content string) {
	t.Helper()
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

func (w world) runs(t *testing.T) []*core.Record {
	t.Helper()
	rows, err := w.app.FindRecordsByFilter("watch_runs", "team = {:t}", "window_start", 0, 0, dbx.Params{"t": w.team})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// The model as the test wants it. The wrap-up names Ana, a person who is not
// in the team, a real thread and a made-up one. The assessment gives Ana
// `factor` on the real thread, and raises the made-up person and Ana again
// without refs: only the first holds.
func fake(w world, factor int) *llm.Fake {
	return &llm.Fake{Reply: func(_ string, msgs []llm.Message, _ []llm.Tool) (llm.Message, error) {
		return llm.Message{Role: "assistant", Content: "Your wrap-up: Payments moved."}, nil
	}, Answer: func(_ string, _ []llm.Message, tool llm.Tool) (any, error) {
		if tool.Function.Name == "team_assessment" {
			return map[string]any{
				"factors": []any{
					map[string]any{"person": w.person.Id, "factor": factor, "reason": "Payments keeps growing", "refs": []string{"alpha#1", "beta#3"}},
					map[string]any{"person": "nobody123456789", "factor": 1, "reason": "made up", "refs": []string{"alpha#1"}},
				},
				"lead_summary": "Payments is at risk.",
			}, nil
		}
		return map[string]any{
			"summary": "Ana wrote the payments plan.",
			"people": []any{
				map[string]any{"person": w.person.Id, "did": "Wrote the plan", "refs": []string{"alpha#1", "alpha#99"},
					"findings": []any{
						map[string]any{"text": "scope grows", "refs": []string{"alpha#1"}},
						map[string]any{"text": "made up", "refs": []string{"beta#3"}},
					}},
				map[string]any{"person": "nobody123456789", "did": "Invented"},
			},
		}, nil
	}}
}

func (w world) light(t *testing.T) bubble.FuryLight {
	t.Helper()
	for _, l := range bubble.FuryLights(w.app, time.Now()) {
		if l.Person == w.person.Id {
			return l
		}
	}
	t.Fatal("no light for Ana")
	return bubble.FuryLight{}
}

func TestWrapUp(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Payments")
	w.write(t, th, "# Payments\n\n- [ ] charge the card\n")
	if _, err := bubble.Comment(w.app, w.person, th.Id, "Blocked on the bank's sandbox"); err != nil {
		t.Fatal(err)
	}

	// Ana's Report of today is published; another, unpublished, is not read.
	reports, err := w.app.FindCollectionByNameOrId("reports")
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range []string{"published", "waiting"} {
		rec := core.NewRecord(reports)
		day := time.Now().Format("2006-01-02")
		if st == "waiting" {
			day = time.Now().AddDate(0, 0, -400).Format("2006-01-02")
		}
		rec.Load(map[string]any{"person": w.person.Id, "day": day, "status": st, "summary": "You charged the card.",
			"items": `[{"title":"Card","proposed":{"logbook":"Charged the card (abc123)."}}]`, "by_expiry": true})
		if err := w.app.Save(rec); err != nil {
			t.Fatal(err)
		}
	}

	f := fake(w, 1)
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: f, Now: func() time.Time { return time.Now().Add(time.Second) }}
	// Heat is evidence: a run adds no event, so it warms nothing and is no
	// pulse. It writes only its own rows.
	events, _ := w.app.CountRecords("events")
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	if after, _ := w.app.CountRecords("events"); after != events {
		t.Errorf("a run logged %d events", after-events)
	}

	runs := w.runs(t)
	last := runs[len(runs)-1]
	if last.GetString("status") != watcher.StatusDone || !last.GetBool("manual") || last.GetInt("calls") != 3 {
		t.Fatalf("run: status %s manual %v calls %d (%s)", last.GetString("status"), last.GetBool("manual"), last.GetInt("calls"), last.GetString("error"))
	}

	// What the model was given: the thread with its write, its comment and its
	// diff; Ana among the people. The base model, since no step overrides it.
	if f.Requests() != 3 || f.Calls[1].Tool != "team_assessment" || f.Calls[2].Tool != "" {
		t.Fatalf("%d requests, want the wrap-up, the assessment and Ana's message", f.Requests())
	}
	call := f.Calls[0]
	if call.Model != "base-model" || call.Tool != "team_summary" {
		t.Errorf("model %q tool %q", call.Model, call.Tool)
	}
	if !strings.Contains(call.Messages[0].Content, `"Equipo"`) {
		t.Errorf("the prompt does not name the team: %.200s", call.Messages[0].Content)
	}
	var in watcher.Bundle
	if err := json.Unmarshal([]byte(call.Messages[1].Content), &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Threads) != 1 || in.Threads[0].Ref != "alpha#1" || !strings.Contains(in.Threads[0].Diff, "+- [ ] charge the card") ||
		len(in.Threads[0].Comments) != 1 || !strings.Contains(in.Threads[0].Comments[0], "Blocked on the bank's sandbox") {
		t.Fatalf("the bundle: %+v", in.Threads)
	}
	if len(in.People) != 1 || in.People[0].Name != "Ana" {
		t.Errorf("people: %+v", in.People)
	}
	if len(in.Reports) != 1 || in.Reports[0].Person != w.person.Id || !in.Reports[0].ByExpiry ||
		len(in.Reports[0].Items) != 1 || !strings.Contains(in.Reports[0].Items[0], "abc123") {
		t.Errorf("reports: %+v", in.Reports)
	}

	// What was kept: Ana with the real ref and the backed finding; nothing
	// made up.
	rep, err := w.app.FindFirstRecordByFilter("watch_reports", "run = {:r} && kind = 'team'", dbx.Params{"r": last.Id})
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		People []watcher.PersonWrap `json:"people"`
	}
	if err := rep.UnmarshalJSONField("data", &data); err != nil {
		t.Fatal(err)
	}
	if rep.GetString("body") != "Ana wrote the payments plan." || len(data.People) != 1 ||
		strings.Join(data.People[0].Refs, ",") != "alpha#1" || len(data.People[0].Findings) != 1 {
		t.Fatalf("kept: %q %+v", rep.GetString("body"), data.People)
	}

	// Nothing new since: the next wrap-up is skipped, with no call.
	r.Now = func() time.Time { return time.Now().Add(2 * time.Second) }
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	runs = w.runs(t)
	if s := runs[len(runs)-1].GetString("status"); s != watcher.StatusSkipped || f.Requests() != 3 {
		t.Errorf("nothing moved: status %s, %d requests", s, f.Requests())
	}
}

// A model that fails leaves the run failed with its error, and the next try
// takes the same window again.
func TestWrapUpFailureIsRetried(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Payments")
	w.write(t, th, "# Payments\n")

	broken := &llm.Fake{Answer: func(string, []llm.Message, llm.Tool) (any, error) { return nil, errors.New("proxy down") }}
	at := time.Now().Add(time.Second)
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: broken, Now: func() time.Time { return at }}
	if err := r.WrapNow(context.Background(), w.team); err == nil {
		t.Fatal("a failing model is an error")
	}
	manual := func() []*core.Record {
		out := []*core.Record{}
		for _, r := range w.runs(t) {
			if r.GetBool("manual") {
				out = append(out, r)
			}
		}
		return out
	}
	runs := manual()
	if len(runs) != 1 || runs[0].GetString("status") != watcher.StatusFailed || runs[0].GetString("error") != "proxy down" {
		t.Fatalf("runs: %d, %s %q", len(runs), runs[0].GetString("status"), runs[0].GetString("error"))
	}

	r.Chat = fake(w, 1)
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	runs = manual()
	if len(runs) != 1 || runs[0].GetString("status") != watcher.StatusDone || runs[0].GetInt("attempts") != 2 {
		t.Fatalf("the retry: %d runs, %s, attempts %d", len(runs), runs[0].GetString("status"), runs[0].GetInt("attempts"))
	}
}

// The schedule: a pass wraps up the window that ended, once.
func TestPassWrapsUpWhatIsDue(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Payments")
	w.write(t, th, "# Payments\n")
	if _, err := watcher.SaveConfig(w.app, watcher.Config{EveryDays: 1, At: "00:00", Strictness: 3}); err != nil {
		t.Fatal(err)
	}
	f := fake(w, 1)
	// Tomorrow at 00:30: today's window (it ends at midnight) is due.
	tomorrow := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1).Add(30 * time.Minute)
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: f, Now: func() time.Time { return tomorrow }}
	r.Pass(context.Background())
	r.Pass(context.Background())
	runs := w.runs(t)
	if len(runs) != 1 || runs[0].GetString("status") != watcher.StatusDone || runs[0].GetBool("manual") || f.Requests() != 3 {
		t.Fatalf("%d runs, %d requests", len(runs), f.Requests())
	}
	if end := runs[0].GetDateTime("window_end").Time(); !end.Equal(tomorrow.Truncate(24 * time.Hour)) {
		t.Errorf("the window ends %v, want midnight", end)
	}

	// Off for the team: the pass leaves it alone.
	if _, err := bubble.SetTeamFeature(w.app, w.person, w.team, "watcher", "off"); err != nil {
		t.Fatal(err)
	}
	r.Now = func() time.Time { return tomorrow.AddDate(0, 0, 1) }
	r.Pass(context.Background())
	if len(w.runs(t)) != 1 {
		t.Error("a team with the Watcher off got a run")
	}
}

// The factor reaches the light: Zen by the rules, Irritated with the
// Watcher's +1, its reason first. Only Ana's backed factor holds, and the
// lead summary is saved only when it is on.
func TestFactorRaisesTheLight(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Payments")
	w.write(t, th, "# Payments\n")
	if l := w.light(t); l.Level != 0 {
		t.Fatalf("before: level %d", l.Level)
	}
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: fake(w, 1), Now: func() time.Time { return time.Now().Add(time.Second) }}
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	l := w.light(t)
	if l.Level != 1 || len(l.Reasons) == 0 || !strings.Contains(l.Reasons[0], "Payments keeps growing") {
		t.Fatalf("after: level %d, reasons %v", l.Level, l.Reasons)
	}
	n, ok := bubble.WatcherNoteOf(w.app, w.person.Id, time.Now())
	if !ok || n.Factor != 1 || len(n.Threads) != 1 || n.Threads[0].Name != "Payments" || n.Threads[0].Seq != 1 {
		t.Fatalf("note: %+v", n)
	}
	rep, err := w.app.FindFirstRecordByFilter("watch_reports", "team = {:t} && kind = 'assessment'", dbx.Params{"t": w.team})
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Factors []watcher.Factor `json:"factors"`
	}
	_ = rep.UnmarshalJSONField("data", &data)
	if len(data.Factors) != 1 || strings.Join(data.Factors[0].Refs, ",") != "alpha#1" {
		t.Errorf("kept factors: %+v", data.Factors)
	}
	if n, _ := w.app.CountRecords("watch_reports", dbx.HashExp{"kind": "lead"}); n != 0 {
		t.Error("a lead summary was saved with the summary off")
	}

	// The Watcher switched off: its factor stops counting at once.
	if _, err := bubble.SetTeamFeature(w.app, w.person, w.team, "watcher", "off"); err != nil {
		t.Fatal(err)
	}
	if l := w.light(t); l.Level != 0 {
		t.Errorf("with the Watcher off: level %d", l.Level)
	}
}

// −1 calms what the rules raised: an overdue P1 of Ana's is Furious; the
// Watcher says it is under control and the light shows Irritated.
func TestFactorLowersTheLight(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Payments")
	p1, due, who := "P1", "2026-01-01", []string{w.person.Id}
	if _, err := bubble.SetThread(w.app, w.person, th.Id, bubble.ThreadEdit{Priority: &p1, Due: &due, Assignees: &who}); err != nil {
		t.Fatal(err)
	}
	w.write(t, th, "# Payments\n\nWe agreed to move the date.\n")
	before := w.light(t).Level
	if before < 2 {
		t.Fatalf("overdue P1: level %d", before)
	}
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: fake(w, -1), Now: func() time.Time { return time.Now().Add(time.Second) }}
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	if l := w.light(t); l.Level != before-1 {
		t.Errorf("after −1: level %d, want %d", l.Level, before-1)
	}
}

// With the lead summary on, it is saved; in a cooldown nobody gets a factor.
func TestLeadSummaryAndCooldown(t *testing.T) {
	w := newWorld(t)
	if _, err := watcher.SaveConfig(w.app, watcher.Config{EveryDays: 1, At: "18:00", Strictness: 3, LeadSummary: true}); err != nil {
		t.Fatal(err)
	}
	th := w.thread(t, "Payments")
	w.write(t, th, "# Payments\n")
	// The team's 2-week cycle started 3 days ago: 15 days from now is its cooldown.
	team, _ := w.app.FindRecordById("teams", w.team)
	team.Set("cycle_start", time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -15).Format("2006-01-02")+" 00:00:00.000Z")
	if err := w.app.Save(team); err != nil {
		t.Fatal(err)
	}
	f := fake(w, 1)
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: f, Now: func() time.Time { return time.Now().Add(time.Second) }}
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	lead, err := w.app.FindFirstRecordByFilter("watch_reports", "team = {:t} && kind = 'lead'", dbx.Params{"t": w.team})
	if err != nil || lead.GetString("body") != "Payments is at risk." {
		t.Fatalf("lead summary: %v", err)
	}
	if _, ok := bubble.WatcherNoteOf(w.app, w.person.Id, time.Now()); ok {
		t.Error("a factor in the cooldown")
	}
	if l := w.light(t); l.Level != 0 {
		t.Errorf("cooldown light: %d", l.Level)
	}
}

func (w world) prefs(t *testing.T, value map[string]any) {
	t.Helper()
	col, _ := w.app.FindCollectionByNameOrId("prefs")
	r, err := w.app.FindFirstRecordByData("prefs", "user", w.person.Id)
	if err != nil {
		r = core.NewRecord(col)
		r.Set("user", w.person.Id)
	}
	r.Set("value", value)
	if err := w.app.Save(r); err != nil {
		t.Fatal(err)
	}
}

// Ana's message: in her language, in her style, saved for her alone. Her own
// soul replaces the style's.
func TestMemberMessage(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Payments")
	w.write(t, th, "# Payments\n")
	w.prefs(t, map[string]any{"language": "es", "watcher": map[string]any{"style": "pirate"}})

	f := fake(w, 1)
	// The real clock: the second write must fall after the first run's window.
	r := &watcher.Runner{App: w.app, Tree: w.tree, Chat: f, Now: time.Now}
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	sys := f.Calls[2].Messages[0].Content
	if !strings.Contains(sys, "Eres el Vigilante") || !strings.Contains(sys, "Hablas como un capitán pirata") || !strings.Contains(sys, "Ana") {
		t.Fatalf("the member prompt: %.400s", sys)
	}
	var in struct {
		Teams []struct {
			Team string             `json:"team"`
			You  watcher.PersonWrap `json:"you"`
		} `json:"teams"`
		Watcher *struct{ Factor int } `json:"watcher"`
	}
	if err := json.Unmarshal([]byte(f.Calls[2].Messages[1].Content), &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Teams) != 1 || in.Teams[0].Team != "Equipo" || in.Teams[0].You.Did != "Wrote the plan" || in.Watcher == nil || in.Watcher.Factor != 1 {
		t.Fatalf("the member input: %+v", in)
	}
	msg, err := w.app.FindFirstRecordByFilter("watch_reports", "kind = 'member' && person = {:p}", dbx.Params{"p": w.person.Id})
	if err != nil || msg.GetString("body") != "Your wrap-up: Payments moved." {
		t.Fatalf("saved message: %v", err)
	}

	// Her own soul, in place of the style.
	w.prefs(t, map[string]any{"watcher": map[string]any{"style": "pirate", "soul": "Talk to me like my grandmother."}})
	w.write(t, th, "# Payments\n\nMore.\n")
	if err := r.WrapNow(context.Background(), w.team); err != nil {
		t.Fatal(err)
	}
	last := f.Calls[len(f.Calls)-1].Messages[0].Content
	if !strings.Contains(last, "Talk to me like my grandmother.") || strings.Contains(last, "pirate") || !strings.Contains(last, "You are the Watcher") {
		t.Fatalf("her own soul, in the instance's language: %.400s", last)
	}
}
