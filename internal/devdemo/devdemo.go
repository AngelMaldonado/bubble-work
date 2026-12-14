// Package devdemo is the dev server's demo kit: what the floating demo bubble
// in `vite dev` drives to show the app in different use cases. People to look
// as (a team lead, a member, a member of two teams, a newcomer), the team
// switches without going through Settings, a demo AI inside the server so the
// Watcher runs end to end, and data with long names.
//
// It exists only when `just dev` sets BUBBLE_DEV_DEMO=1: without it, none of
// its routes are mounted. Every route but the demo AI's answers only to a
// global lead (the person in .env); the bubble always calls them as that
// person, even while the app is signed in as someone else.
package devdemo

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/dumper"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	"github.com/AngelMaldonado/bubble-work/internal/watcher"
)

// Enabled says whether the demo kit is on: only `just dev` turns it on.
func Enabled() bool { return os.Getenv("BUBBLE_DEV_DEMO") == "1" }

// persona is someone to look at the app as.
type persona struct {
	Key, Email, Name string
	Lead             bool // lead of the demo team (not a global lead)
	TwoTeams         bool // a member of the demo team and of another
	Newcomer         bool // never onboarded; joins the first shared team like anyone new
}

var personas = []persona{
	{Key: "lead", Email: "lead@demo.test", Name: "Demo Team Lead", Lead: true},
	{Key: "member", Email: "member@demo.test", Name: "Demo Member"},
	{Key: "multi", Email: "multi@demo.test", Name: "Demo Two Teams", TwoTeams: true},
	{Key: "newcomer", Email: "new@demo.test", Name: "Demo Newcomer", Newcomer: true},
}

// The team with long names, for truncation and overflow.
const longTeam = "Demo · A team whose name is long enough to test every place that truncates it"

type kit struct {
	app    core.App
	tree   *tree.Tree
	runner *watcher.Runner
	dumper *dumper.Runner
	mu     sync.Mutex
	// The AI configuration the demo AI replaced, to put it back.
	prevAI map[string]string
}

// Register mounts the demo kit when it is enabled; otherwise it does nothing.
func Register(app core.App, t *tree.Tree, runner *watcher.Runner, sorter *dumper.Runner) {
	if !Enabled() {
		return
	}
	k := &kit{app: app, tree: t, runner: runner, dumper: sorter}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		slog.Warn("demo kit on (BUBBLE_DEV_DEMO=1): /api/dev/* is mounted. Never in production.")
		if tok := os.Getenv("BUBBLE_DEV_PUBLIC_BOARD_TOKEN"); tok != "" {
			if team, created, err := bubble.EnsureDevPublicBoard(app, tok); err != nil {
				slog.Warn("dev public board setup failed", "err", err)
			} else if created {
				slog.Info("dev public board enabled", "team", team)
			}
		}
		se.Router.GET("/api/dev/fakeai/v1/models", fakeModels)
		se.Router.POST("/api/dev/fakeai/v1/chat/completions", fakeChat)
		se.Router.POST("/api/dev/fakeai/v1/audio/transcriptions", fakeTranscribe)
		se.Router.POST("/api/dev/fakeai/v1/embeddings", fakeEmbed)

		person := apis.RequireAuth("users")
		lead := func(h func(*core.RequestEvent) error) func(*core.RequestEvent) error {
			return func(e *core.RequestEvent) error {
				if !bubble.IsGlobalLead(e.Auth) {
					err := i18n.Errorf("the demo kit is the global lead's")
					return e.ForbiddenError(err.Error(), err)
				}
				return h(e)
			}
		}
		se.Router.GET("/api/dev/demo", lead(k.state)).Bind(person)
		se.Router.POST("/api/dev/demo/persona", lead(k.persona)).Bind(person)
		se.Router.POST("/api/dev/demo/feature", lead(k.feature)).Bind(person)
		se.Router.POST("/api/dev/demo/ai", lead(k.ai)).Bind(person)
		se.Router.POST("/api/dev/demo/wrap", lead(k.wrap)).Bind(person)
		se.Router.POST("/api/dev/demo/long", lead(k.long)).Bind(person)
		se.Router.POST("/api/dev/demo/dump", lead(k.dump)).Bind(person)
		se.Router.POST("/api/dev/demo/betting", lead(k.betting)).Bind(person)
		return se.Next()
	})
}

func bad(e *core.RequestEvent, err error) error { return e.BadRequestError(err.Error(), err) }

// fakeURL is where the demo AI answers, as the server reaches itself.
func fakeURL() string {
	host := os.Getenv("BUBBLE_HTTP")
	if host == "" {
		host = "127.0.0.1:8090"
	}
	if strings.HasPrefix(host, ":") {
		host = "127.0.0.1" + host
	}
	return "http://" + host + "/api/dev/fakeai/v1"
}

func aiIsDemo(app core.App) bool {
	c, _ := llm.LoadConfig(app)
	return c.Key == fakeKey && strings.HasSuffix(c.BaseURL, "/api/dev/fakeai/v1")
}

// state is what the bubble shows: who it can look as, the teams, whether the
// demo AI is on.
func (k *kit) state(e *core.RequestEvent) error {
	out := []map[string]any{}
	for _, p := range personas {
		_, err := e.App.FindAuthRecordByEmail("users", p.Email)
		out = append(out, map[string]any{"key": p.Key, "name": p.Name, "email": p.Email, "exists": err == nil})
	}
	_, long := e.App.FindFirstRecordByData("teams", "name", longTeam)
	var dump int
	_ = e.App.DB().NewQuery("SELECT COUNT(*) FROM dump_items WHERE source_ref LIKE {:p}").Bind(dbx.Params{"p": dumpRef + "%"}).Row(&dump)
	return e.JSON(http.StatusOK, map[string]any{"personas": out, "ai": aiIsDemo(e.App), "long": long == nil, "dump": dump})
}

// teamFor is the team the demo works on: the one asked for if it is shared,
// else the first shared team with a project.
func (k *kit) teamFor(id string) (*core.Record, error) {
	if id != "" {
		if t, err := k.app.FindRecordById("teams", id); err == nil && !t.GetBool("personal") {
			return t, nil
		}
	}
	teams, err := k.app.FindRecordsByFilter("teams", "personal = false", "created", 0, 0)
	if err != nil {
		return nil, err
	}
	for _, t := range teams {
		if n, _ := k.app.CountRecords("workspaces", dbx.HashExp{"team": t.Id}); n > 0 {
			return t, nil
		}
	}
	return nil, i18n.Errorf("there is no shared team with a project: run `just reset dummy` first")
}

// otherTeam is a second shared team, made if there is none.
func (k *kit) otherTeam(home *core.Record, not string) (*core.Record, error) {
	teams, _ := k.app.FindRecordsByFilter("teams", "personal = false && id != {:t}", "created", 0, 0, dbx.Params{"t": not})
	if len(teams) > 0 {
		return teams[0], nil
	}
	return bubble.CreateTeam(k.app, home, "Demo Second Team", false)
}

// Demo accounts exist only in local development and support password sign-in
// as well as the demo bubble's token-based switcher.
const demoPassword = "demo1234"

// persona makes sure the person exists, with their teams, and gives a token
// to look at the app as them. Made once; asking again only signs in.
func (k *kit) persona(e *core.RequestEvent) error {
	var body struct {
		Key  string `json:"key"`
		Team string `json:"team"`
	}
	if err := e.BindBody(&body); err != nil {
		return bad(e, i18n.Errorf("could not read"))
	}
	var p *persona
	for i := range personas {
		if personas[i].Key == body.Key {
			p = &personas[i]
		}
	}
	if p == nil {
		return bad(e, i18n.Errorf("no demo person %q", body.Key))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	u, err := e.App.FindAuthRecordByEmail("users", p.Email)
	if err != nil {
		if u, err = k.create(e.Auth, *p, body.Team); err != nil {
			return bad(e, err)
		}
	}
	token, err := u.NewAuthToken()
	if err != nil {
		return e.InternalServerError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, map[string]any{"token": token, "name": p.Name})
}

func (k *kit) create(home *core.Record, p persona, teamID string) (*core.Record, error) {
	users, err := k.app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}
	u := core.NewRecord(users)
	u.Set("email", p.Email)
	u.Set("name", p.Name)
	u.Set("role", "member")
	u.Set("verified", true)
	u.SetPassword(demoPassword)
	if err := k.app.Save(u); err != nil {
		return nil, err
	}
	if p.Newcomer {
		return u, nil
	}
	// Everyone else has seen the welcome: they are not new.
	if col, err := k.app.FindCollectionByNameOrId("prefs"); err == nil {
		pr := core.NewRecord(col)
		pr.Set("user", u.Id)
		pr.Set("value", map[string]any{"onboarded_at": time.Now().UTC().Format(time.RFC3339)})
		_ = k.app.Save(pr)
	}
	team, err := k.teamFor(teamID)
	if err != nil {
		return nil, err
	}
	role := "member"
	if p.Lead {
		role = "lead"
	}
	if err := bubble.SetTeamMember(k.app, home, team.Id, u.Id, role); err != nil {
		return nil, err
	}
	if p.TwoTeams {
		other, err := k.otherTeam(home, team.Id)
		if err != nil {
			return nil, err
		}
		if err := bubble.SetTeamMember(k.app, home, other.Id, u.Id, "member"); err != nil {
			return nil, err
		}
	}
	// Some work of their own, so the head, the planner and the Watcher have
	// something to say: two open threads of the team, important ones first.
	k.assign(home, team.Id, u.Id, 2)
	return u, nil
}

func (k *kit) assign(home *core.Record, team, user string, n int) {
	wss, _ := k.app.FindRecordsByFilter("workspaces", "team = {:t}", "created", 0, 0, dbx.Params{"t": team})
	for _, ws := range wss {
		ths, _ := k.app.FindRecordsByFilter("threads", "workspace = {:w}", "priority", 20, 0, dbx.Params{"w": ws.Id})
		for _, th := range ths {
			if n == 0 {
				return
			}
			if g := groupOf(k.app, th.GetString("state")); g == "completed" || g == "cancelled" {
				continue
			}
			who := append(th.GetStringSlice("assignees"), user)
			if _, err := bubble.SetThread(k.app, home, th.Id, bubble.ThreadEdit{Assignees: &who}); err == nil {
				n--
			}
		}
	}
}

func groupOf(app core.App, state string) string {
	if st, err := app.FindRecordById("states", state); err == nil {
		return st.GetString("group")
	}
	return ""
}

// feature sets a team's switch as the global lead, so the bubble can change
// it while looking as a member.
func (k *kit) feature(e *core.RequestEvent) error {
	var body struct {
		Team  string `json:"team"`
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := e.BindBody(&body); err != nil {
		return bad(e, i18n.Errorf("could not read"))
	}
	if body.Key == "watcher" && body.Value == "on" {
		if err := k.aiOn(); err != nil {
			return bad(e, err)
		}
		if _, err := bubble.SetTeamFeature(e.App, e.Auth, body.Team, "fury", "on"); err != nil {
			return bad(e, err)
		}
	}
	out, err := bubble.SetTeamFeature(e.App, e.Auth, body.Team, body.Key, body.Value)
	if err != nil {
		return bad(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"features": out})
}

// aiOn points the instance's AI at the demo AI, keeping what was there.
func (k *kit) aiOn() error {
	if aiIsDemo(k.app) {
		return nil
	}
	c, row := llm.LoadConfig(k.app)
	k.prevAI = map[string]string{"base_url": c.BaseURL, "api_key": c.Key, "model": c.Model, "transcribe_model": c.TranscribeModel, "image_model": c.ImageModel}
	if row == nil {
		col, err := k.app.FindCollectionByNameOrId("ai_config")
		if err != nil {
			return err
		}
		row = core.NewRecord(col)
	}
	row.Set("base_url", fakeURL())
	row.Set("api_key", fakeKey)
	row.Set("model", "demo-model")
	row.Set("transcribe_model", "demo-whisper")
	// The demo AI draws nothing: no mascots while it is on.
	row.Set("image_model", "")
	return k.app.Save(row)
}

// ai turns the demo AI on or off. Off puts back what was there before, if
// this server set it.
func (k *kit) ai(e *core.RequestEvent) error {
	var body struct {
		On bool `json:"on"`
	}
	if err := e.BindBody(&body); err != nil {
		return bad(e, i18n.Errorf("could not read"))
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if body.On {
		if err := k.aiOn(); err != nil {
			return bad(e, err)
		}
	} else if aiIsDemo(e.App) {
		_, row := llm.LoadConfig(e.App)
		prev := k.prevAI
		if prev == nil {
			prev = map[string]string{"base_url": "", "api_key": "", "model": "", "transcribe_model": "", "image_model": ""}
		}
		for f, v := range prev {
			row.Set(f, v)
		}
		if err := e.App.Save(row); err != nil {
			return bad(e, err)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"ai": aiIsDemo(e.App)})
}

// wrap turns the demo AI, AI fury, the Watcher and its lead summary on for the
// team and wraps up its last days at once: a real run, three steps, real
// reports.
func (k *kit) wrap(e *core.RequestEvent) error {
	var body struct {
		Team string `json:"team"`
		Days int    `json:"days"`
	}
	if err := e.BindBody(&body); err != nil {
		return bad(e, i18n.Errorf("could not read"))
	}
	if body.Days <= 0 || body.Days > 60 {
		body.Days = 14
	}
	team, err := k.teamFor(body.Team)
	if err != nil {
		return bad(e, err)
	}
	if !watcher.Active(e.App, team.Id) {
		if err := k.aiOn(); err != nil {
			return bad(e, err)
		}
		for _, f := range []string{"fury", "watcher"} {
			if _, err := bubble.SetTeamFeature(e.App, e.Auth, team.Id, f, "on"); err != nil {
				return bad(e, err)
			}
		}
	}
	// The demo shows every output: the lead summary too.
	if cfg := watcher.LoadConfig(e.App); !cfg.LeadSummary {
		cfg.LeadSummary = true
		if _, err := watcher.SaveConfig(e.App, cfg); err != nil {
			return bad(e, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := k.runner.WrapLast(ctx, team.Id, body.Days); err != nil {
		return bad(e, err)
	}
	runs, _ := e.App.FindRecordsByFilter("watch_runs", "team = {:t}", "-created", 1, 0, dbx.Params{"t": team.Id})
	out := map[string]any{"team": team.Id, "team_name": team.GetString("name")}
	if len(runs) == 1 {
		out["status"], out["calls"], out["error"] = runs[0].GetString("status"), runs[0].GetInt("calls"), runs[0].GetString("error")
	}
	return e.JSON(http.StatusOK, out)
}

// long makes a team, a project and threads with long names, once.
func (k *kit) long(e *core.RequestEvent) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if t, err := e.App.FindFirstRecordByData("teams", "name", longTeam); err == nil {
		return e.JSON(http.StatusOK, map[string]any{"team": t.Id, "made": false})
	}
	team, err := bubble.CreateTeam(e.App, e.Auth, longTeam, false)
	if err != nil {
		return bad(e, err)
	}
	ws, err := bubble.CreateWorkspace(e.App, e.Auth, "A project with a name that does not fit in the sidebar, the board or anywhere at all", "demo-long", team.Id)
	if err != nil {
		return bad(e, err)
	}
	b, _ := bubble.CreateBubble(e.App, e.Auth, ws, "A bubble whose name wraps over several lines before it says what it is about",
		"An outcome written as a whole paragraph, because some people write outcomes that way and the drawer has to cope with it gracefully.")
	p1, overdue := "P1", time.Now().AddDate(0, 0, -9).Format("2006-01-02")
	for i := 1; i <= 40; i++ {
		th, err := bubble.CreateThread(e.App, e.Auth, ws, fmt.Sprintf(
			"Thread %d with a name that keeps going: migrate the payments reconciliation job to the new ledger without downtime", i), "")
		if err != nil {
			return bad(e, err)
		}
		edit := bubble.ThreadEdit{}
		if b != nil && i%2 == 0 {
			id := b.Id
			edit.Bubble = &id
		}
		if i%5 == 0 {
			edit.Priority, edit.Due = &p1, &overdue
		}
		_, _ = bubble.SetThread(e.App, e.Auth, th.Id, edit)
	}
	return e.JSON(http.StatusOK, map[string]any{"team": team.Id, "made": true})
}
