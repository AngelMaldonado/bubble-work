package dumper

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
	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

type world struct {
	app  core.App
	lead *core.Record
	team string
}

func newWorld(t *testing.T) world {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		time.Sleep(2100 * time.Millisecond) // the fury hook's timer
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
	col, _ := app.FindCollectionByNameOrId("ai_config")
	ai := core.NewRecord(col)
	ai.Set("base_url", "http://proxy.test/v1")
	ai.Set("api_key", "k")
	ai.Set("model", "m")
	if err := app.Save(ai); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SetTeamFeature(app, u, team.Id, "dumper", "on"); err != nil {
		t.Fatal(err)
	}
	return world{app: app, lead: u, team: team.Id}
}

func (w world) capture(t *testing.T, note string) bubble.Idea {
	t.Helper()
	it, err := bubble.IdeaCapture(w.app, w.lead, w.team, note, "")
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// topic is what a text is about, for the fakes: its first keyword.
func topic(text string) string {
	for _, k := range []string{"export", "login", "invoice"} {
		if strings.Contains(strings.ToLower(text), k) {
			return k
		}
	}
	return "other"
}

// embedder gives each topic its own direction.
type embedder struct{ calls int }

func (e *embedder) Embed(_ context.Context, _ string, _ int, texts []string) ([][]float32, error) {
	e.calls++
	out := [][]float32{}
	for _, t := range texts {
		v := map[string][]float32{"export": {1, 0, 0}, "login": {0, 1, 0}, "invoice": {0, 0, 1}}[topic(t)]
		if v == nil {
			v = []float32{0.5, 0.5, 0.5}
		}
		out = append(out, llm.Normalize(v))
	}
	return out, nil
}

// model labels like a sensible one: a neighbour of the same topic is a
// repeat; otherwise the theme of that topic, or a new one.
func model() *llm.Fake {
	return &llm.Fake{Answer: func(_ string, msgs []llm.Message, tool llm.Tool) (any, error) {
		var in struct {
			Item       struct{ Text string }
			Neighbours []ref
			Themes     []themeRef
		}
		_ = json.Unmarshal([]byte(msgs[len(msgs)-1].Content), &in)
		if tool.Function.Name == "reorganize" {
			var th struct{ Themes []struct{ ID, Label string } }
			_ = json.Unmarshal([]byte(msgs[len(msgs)-1].Content), &th)
			if len(th.Themes) >= 2 {
				return map[string]any{"merges": []map[string]string{{"from": th.Themes[0].ID, "into": th.Themes[1].ID}}}, nil
			}
			return map[string]any{}, nil
		}
		k := topic(in.Item.Text)
		out := map[string]any{"title": "About " + k, "kind": "bug", "summary": "Something about " + k + "."}
		for _, n := range in.Neighbours {
			if topic(n.Title) == k {
				out["same_as"] = n.ID
				return out, nil
			}
		}
		for _, t := range in.Themes {
			if strings.EqualFold(t.Label, k) {
				out["theme"] = t.ID
				return out, nil
			}
		}
		out["new_theme"] = map[string]string{"label": k, "summary": "All about " + k}
		return out, nil
	}}
}

func runner(w world, embed bool) (*Runner, *embedder) {
	e := &embedder{}
	rn := &Runner{App: w.app, Chat: model()}
	if embed {
		rn.Embed = e
		if _, err := SaveConfig(w.app, Config{At: "06:00", EmbedModel: "emb", EmbedDims: 3}); err != nil {
			panic(err)
		}
	}
	return rn, e
}

func item(t *testing.T, app core.App, id string) *core.Record {
	t.Helper()
	r, err := app.FindRecordById("dump_items", id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Two captures saying the same thing are one signal in one theme; something
// else gets its own theme. The labels are suggestions on the item.
func TestLabelRepeatsAndThemes(t *testing.T) {
	w := newWorld(t)
	rn, emb := runner(w, true)
	ctx := context.Background()
	a := w.capture(t, "The export to PDF is slow")
	b := w.capture(t, "export takes forever again")
	c := w.capture(t, "Login fails on Safari")
	for _, it := range []bubble.Idea{a, b, c} {
		if err := rn.Label(ctx, it.ID); err != nil {
			t.Fatal(err)
		}
	}
	ra, rb, rc := item(t, w.app, a.ID), item(t, w.app, b.ID), item(t, w.app, c.ID)
	if ra.GetString("title") != "About export" || ra.GetString("kind") != "bug" || ra.GetString("theme") == "" {
		t.Fatalf("first item: title %q kind %q theme %q", ra.GetString("title"), ra.GetString("kind"), ra.GetString("theme"))
	}
	if rb.GetString("signal") != a.ID || rb.GetString("theme") != ra.GetString("theme") {
		t.Errorf("a repeat: signal %q theme %q, want %q in %q", rb.GetString("signal"), rb.GetString("theme"), a.ID, ra.GetString("theme"))
	}
	if rc.GetString("theme") == "" || rc.GetString("theme") == ra.GetString("theme") || rc.GetString("signal") != "" {
		t.Errorf("another topic: theme %q signal %q", rc.GetString("theme"), rc.GetString("signal"))
	}
	if emb.calls != 3 {
		t.Errorf("embedded %d times, want once per item", emb.calls)
	}
	themes, _ := Themes(w.app, w.team)
	byLabel := map[string]Theme{}
	for _, th := range themes {
		byLabel[th.Label] = th
	}
	if ex := byLabel["export"]; ex.Items != 2 || ex.Signals != 1 {
		t.Errorf("the export theme: %+v", ex)
	}
	if read, _ := bubble.IdeaRead(w.app, w.lead, a.ID); read.Repeats != 1 || read.ThemeLabel != "export" || read.Fade != bubble.FadeFresh {
		t.Errorf("the idea as read: repeats %d theme %q fade %q", read.Repeats, read.ThemeLabel, read.Fade)
	}
}

// Without an embedding model the language model still finds repeats among the
// latest items.
func TestLabelWithoutVectors(t *testing.T) {
	w := newWorld(t)
	rn, emb := runner(w, false)
	ctx := context.Background()
	a := w.capture(t, "invoice totals are wrong")
	b := w.capture(t, "the invoice adds VAT twice")
	_ = rn.Label(ctx, a.ID)
	_ = rn.Label(ctx, b.ID)
	if emb.calls != 0 || item(t, w.app, b.ID).GetString("signal") != a.ID {
		t.Errorf("without vectors: embeds %d, signal %q", emb.calls, item(t, w.app, b.ID).GetString("signal"))
	}
}

// What a person said stays: their kind and theme survive a relabel.
func TestPersonWins(t *testing.T) {
	w := newWorld(t)
	rn, _ := runner(w, true)
	ctx := context.Background()
	a := w.capture(t, "export is slow")
	_ = rn.Label(ctx, a.ID)
	r := item(t, w.app, a.ID)
	r.Set("kind", "request")
	r.Set("theme", "")
	r.Set("label_human", true)
	if err := w.app.Save(r); err != nil {
		t.Fatal(err)
	}
	r.Set("labeled_at", "")
	_ = w.app.Save(r)
	if err := rn.Label(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if r := item(t, w.app, a.ID); r.GetString("kind") != "request" || r.GetString("theme") != "" {
		t.Errorf("relabelled over a person: kind %q theme %q", r.GetString("kind"), r.GetString("theme"))
	}
}

// Tidying merges what the model proposes, but never a theme a person named.
func TestTidy(t *testing.T) {
	w := newWorld(t)
	rn, _ := runner(w, true)
	ctx := context.Background()
	for _, n := range []string{"export slow", "login fails", "invoice wrong"} {
		_ = rn.Label(ctx, w.capture(t, n).ID)
	}
	themes, _ := Themes(w.app, w.team)
	if len(themes) != 3 {
		t.Fatalf("themes: %d", len(themes))
	}
	// The oldest is offered first, and the fake merges the first into the
	// second: make the first a person's.
	rows, _ := w.app.FindRecordsByFilter("dump_themes", "team = {:t}", "created", 0, 0, dbx.Params{"t": w.team})
	rows[0].Set("human", true)
	_ = w.app.Save(rows[0])
	if err := rn.Tidy(ctx, w.team); err != nil {
		t.Fatal(err)
	}
	if after, _ := Themes(w.app, w.team); len(after) != 3 {
		t.Errorf("a person's theme was merged away: %d left", len(after))
	}
	rows[0].Set("human", false)
	_ = w.app.Save(rows[0])
	if err := rn.Tidy(ctx, w.team); err != nil {
		t.Fatal(err)
	}
	if after, _ := Themes(w.app, w.team); len(after) != 2 {
		t.Errorf("the merge did not happen: %d themes", len(after))
	}
	if lastRun(w.app, w.team).IsZero() {
		t.Error("the tidying left no trace")
	}
}

func TestDue(t *testing.T) {
	c := Config{At: "06:00"}
	day := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	if due(c, day.Add(6*time.Hour+time.Minute), day.Add(7*time.Hour)) {
		t.Error("due again the same day")
	}
	if !due(c, day.Add(-18*time.Hour), day.Add(7*time.Hour)) {
		t.Error("not due after yesterday's")
	}
	if due(c, day.Add(-18*time.Hour), day.Add(5*time.Hour)) {
		t.Error("due before today's time")
	}
}

// What nobody repeats fades: faint after a cycle, archived after two, unless
// its theme is pinned.
func TestFade(t *testing.T) {
	w := newWorld(t)
	rn, _ := runner(w, true)
	ctx := context.Background()
	a := w.capture(t, "export slow")
	_ = rn.Label(ctx, a.ID)
	age := func(weeks int) {
		at := time.Now().Add(-time.Duration(weeks) * 7 * 24 * time.Hour).UTC().Format("2006-01-02 15:04:05.000Z")
		if _, err := w.app.DB().NewQuery("UPDATE dump_items SET created = {:at} WHERE id = {:id}").
			Bind(dbx.Params{"at": at, "id": a.ID}).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	fade := func() string { i, _ := bubble.IdeaRead(w.app, w.lead, a.ID); return i.Fade }
	age(9) // the default cycle is 6 + 2 weeks
	if f := fade(); f != bubble.FadeFaint {
		t.Errorf("after one cycle: %s", f)
	}
	age(17)
	if f := fade(); f != bubble.FadeArchived {
		t.Errorf("after two cycles: %s", f)
	}
	th, _ := w.app.FindRecordById("dump_themes", item(t, w.app, a.ID).GetString("theme"))
	th.Set("pinned", true)
	_ = w.app.Save(th)
	if f := fade(); f != bubble.FadeFaint {
		t.Errorf("in a pinned theme: %s", f)
	}
}

// A pitch shaped from a theme lists each signal once, with its repeats, and
// is shaped from all the theme's ideas.
func TestPitchFromTheme(t *testing.T) {
	w := newWorld(t)
	rn, _ := runner(w, true)
	ctx := context.Background()
	a := w.capture(t, "export is slow")
	b := w.capture(t, "export slow again")
	_ = rn.Label(ctx, a.ID)
	_ = rn.Label(ctx, b.ID)
	th := item(t, w.app, a.ID).GetString("theme")
	p, err := bubble.PitchFromTheme(w.app, w.lead, th)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "export" || len(p.Ideas) != 2 || p.Status != "draft" {
		t.Errorf("pitch: %+v", p)
	}
	if strings.Count(p.Body, "> - About export") != 1 || !strings.Contains(p.Body, "1") {
		t.Errorf("each signal once, with its repeats:\n%s", p.Body)
	}
}

// The avatar's state: a failed label is the team's error until something
// works again; nothing is left "working" after.
func TestStateForTheAvatar(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	failing := &llm.Fake{Answer: func(string, []llm.Message, llm.Tool) (any, error) { return nil, errors.New("proxy down") }}
	rn := &Runner{App: w.app, Chat: failing}
	a := w.capture(t, "export is slow")
	if err := rn.Label(ctx, a.ID); err == nil {
		t.Fatal("the failing model labelled")
	}
	if working, f := rn.State(w.team); working != 0 || f == nil || !strings.Contains(f.Err.Error(), "proxy down") {
		t.Errorf("after a failure: working %d, failure %+v", working, f)
	}
	rn.Chat = model()
	b := w.capture(t, "login fails")
	if err := rn.Label(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, f := rn.State(w.team); f != nil {
		t.Errorf("a success did not clear the error: %+v", f)
	}
	done := rn.Work(w.team)
	if working, _ := rn.State(w.team); working != 1 {
		t.Errorf("a run in progress: working %d", working)
	}
	done()
}
