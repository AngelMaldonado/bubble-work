package dumper

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Theme is a theme as a team reads it, with how much is in it.
type Theme struct {
	ID      string `json:"id"`
	Team    string `json:"team"`
	Label   string `json:"label"`
	Summary string `json:"summary,omitempty"`
	Pinned  bool   `json:"pinned"`
	Human   bool   `json:"human"`
	Items   int    `json:"items"`
	// Signals: distinct things said (an item and its repeats count once).
	Signals int    `json:"signals"`
	Last    string `json:"last,omitempty"`
}

// Themes are a team's, biggest first.
func Themes(app core.App, team string) ([]Theme, error) {
	rows, err := app.FindRecordsByFilter("dump_themes", "team = {:t}", "-updated", 0, 0, dbx.Params{"t": team})
	if err != nil {
		return nil, err
	}
	out := make([]Theme, 0, len(rows))
	for _, t := range rows {
		th := Theme{ID: t.Id, Team: team, Label: t.GetString("label"), Summary: t.GetString("summary"),
			Pinned: t.GetBool("pinned"), Human: t.GetBool("human")}
		_ = app.DB().NewQuery("SELECT COUNT(*), COUNT(CASE WHEN signal = '' THEN 1 END), COALESCE(MAX(created), '') FROM dump_items WHERE theme = {:t}").
			Bind(dbx.Params{"t": t.Id}).Row(&th.Items, &th.Signals, &th.Last)
		out = append(out, th)
	}
	return out, nil
}

// Register wires the Dumper: hooks on the Dump, the cron, and its routes.
func Register(app core.App) *Runner {
	rn := &Runner{App: app}
	rn.hooks(app)
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.App.Cron().MustAdd("bubbleDumper", "*/10 * * * *", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			rn.Pass(ctx)
		})

		person := apis.RequireAuth("users")
		se.Router.GET("/api/dumper/config", func(e *core.RequestEvent) error {
			ai, _ := llm.LoadConfig(e.App)
			return e.JSON(http.StatusOK, map[string]any{"config": LoadConfig(e.App), "defaults": Defaults(), "ai_ready": ai.Ready()})
		}).Bind(person)

		se.Router.POST("/api/dumper/config", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				err := i18n.Errorf("the Dumper is configured by the global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			var body struct {
				Config *Config `json:"config"`
				Reset  bool    `json:"reset"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("bad body", err)
			}
			c := Defaults()
			if !body.Reset && body.Config != nil {
				c = *body.Config
			}
			out, err := SaveConfig(e.App, c)
			if err != nil {
				return bubble.Fail(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"config": out})
		}).Bind(person)

		// Tidy a team now and catch up what waits: its leads (the global lead
		// among them). In the background: it is several model calls.
		se.Router.POST("/api/dumper/run", func(e *core.RequestEvent) error {
			var body struct {
				Team string `json:"team"`
			}
			_ = e.BindBody(&body)
			if !bubble.LeadsTeam(e.App, e.Auth, body.Team) {
				err := i18n.Errorf("only the team's leads run the Dumper")
				return e.ForbiddenError(err.Error(), err)
			}
			if !on(e.App, body.Team) {
				return bubble.Fail(e, i18n.Errorf("the Dumper is off for that team"))
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
				defer cancel()
				rn.CatchUp(ctx, body.Team, 200)
				if err := rn.Tidy(ctx, body.Team); err != nil {
					app.Logger().Warn("dumper: could not tidy", "team", body.Team, "error", err)
				}
			}()
			return e.JSON(http.StatusAccepted, map[string]any{"started": true})
		}).Bind(person)

		se.Router.GET("/api/dumper/status", func(e *core.RequestEvent) error {
			team := e.Request.URL.Query().Get("team")
			if !bubble.InTeam(e.App, e.Auth, team) {
				return e.NotFoundError("not found", nil)
			}
			var labeled, waiting, failed int
			_ = e.App.DB().NewQuery("SELECT COUNT(CASE WHEN labeled_at != '' THEN 1 END), "+
				"COUNT(CASE WHEN labeled_at = '' AND label_tries < 3 THEN 1 END), "+
				"COUNT(CASE WHEN labeled_at = '' AND label_tries >= 3 THEN 1 END) FROM dump_items WHERE team = {:t}").
				Bind(dbx.Params{"t": team}).Row(&labeled, &waiting, &failed)
			last := lastRun(e.App, team)
			working, failure := rn.State(team)
			out := map[string]any{"on": on(e.App, team), "labeled": labeled, "waiting": waiting, "failed": failed,
				"working": working, "at": LoadConfig(e.App).At}
			if failure != nil {
				out["error"] = i18n.Render(failure.Err, bubble.RequestLang(e))
				out["error_at"] = failure.At.Format(time.RFC3339)
			}
			if !last.IsZero() {
				out["last_tidy"] = last.Format(time.RFC3339)
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		// ---- themes: the team reads them (to put its own items in one); its
		// leads rename, pin and merge them ----
		se.Router.GET("/api/dump/themes", func(e *core.RequestEvent) error {
			team := e.Request.URL.Query().Get("team")
			if !bubble.InTeam(e.App, e.Auth, team) {
				return e.NotFoundError("not found", nil)
			}
			list, err := Themes(e.App, team)
			if err != nil {
				return bubble.Fail(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"themes": list})
		}).Bind(person)

		themeFor := func(e *core.RequestEvent) (*core.Record, error) {
			t, err := e.App.FindRecordById("dump_themes", e.Request.PathValue("id"))
			if err != nil || !bubble.InTeam(e.App, e.Auth, t.GetString("team")) {
				return nil, bubble.ErrDenied
			}
			return t, nil
		}

		se.Router.PATCH("/api/dump/themes/{id}", func(e *core.RequestEvent) error {
			t, err := themeFor(e)
			if err != nil {
				return bubble.Fail(e, err)
			}
			if !bubble.LeadsTeam(e.App, e.Auth, t.GetString("team")) {
				err := i18n.Errorf("a theme is named and pinned by the team's leads")
				return e.ForbiddenError(err.Error(), err)
			}
			var body struct {
				Label   *string `json:"label"`
				Summary *string `json:"summary"`
				Pinned  *bool   `json:"pinned"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("bad body", err)
			}
			if body.Label != nil {
				l := strings.TrimSpace(*body.Label)
				if l == "" {
					return bubble.Fail(e, i18n.Errorf("a theme needs a label"))
				}
				t.Set("label", firstRunes(l, 80))
				t.Set("human", true)
			}
			if body.Summary != nil {
				t.Set("summary", firstRunes(strings.TrimSpace(*body.Summary), 1000))
				t.Set("human", true)
			}
			if body.Pinned != nil {
				t.Set("pinned", *body.Pinned)
			}
			if err := e.App.Save(t); err != nil {
				return bubble.Fail(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"id": t.Id, "label": t.GetString("label"), "pinned": t.GetBool("pinned")})
		}).Bind(person)

		// Merging is a person's decision for the whole team: its leads.
		se.Router.POST("/api/dump/themes/{id}/merge", func(e *core.RequestEvent) error {
			from, err := themeFor(e)
			if err != nil {
				return bubble.Fail(e, err)
			}
			var body struct {
				Into string `json:"into"`
			}
			_ = e.BindBody(&body)
			into, err := e.App.FindRecordById("dump_themes", body.Into)
			if err != nil || into.GetString("team") != from.GetString("team") || into.Id == from.Id {
				return bubble.Fail(e, i18n.Errorf("a theme merges into another theme of the same team"))
			}
			if !bubble.LeadsTeam(e.App, e.Auth, from.GetString("team")) {
				err := i18n.Errorf("merging themes is for the team's leads")
				return e.ForbiddenError(err.Error(), err)
			}
			if _, err := e.App.DB().NewQuery("UPDATE {{dump_items}} SET [[theme]] = {:into} WHERE [[theme]] = {:from}").
				Bind(dbx.Params{"into": into.Id, "from": from.Id}).Execute(); err != nil {
				return bubble.Fail(e, err)
			}
			if err := e.App.Delete(from); err != nil {
				return bubble.Fail(e, err)
			}
			into.Set("human", true)
			if err := e.App.Save(into); err != nil {
				return bubble.Fail(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"into": into.Id})
		}).Bind(person)

		// A person says what an item is: its kind, its theme (an existing one,
		// a new one by label, or none), or that it is not a repeat. From then
		// on the Dumper leaves those alone. Its author, or a lead of its team.
		se.Router.POST("/api/dump/items/{id}/label", func(e *core.RequestEvent) error {
			r, err := e.App.FindRecordById("dump_items", e.Request.PathValue("id"))
			team := ""
			if err == nil {
				team = r.GetString("team")
			}
			if err != nil || team == "" || !bubble.MayEditIdea(e.App, e.Auth, r) {
				return e.NotFoundError("not found", nil)
			}
			var body struct {
				Kind     *string `json:"kind"`
				Theme    *string `json:"theme"`
				NewTheme string  `json:"new_theme"`
				Unrepeat bool    `json:"unrepeat"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("bad body", err)
			}
			if body.Kind != nil {
				if *body.Kind != "" && !contains(Kinds, *body.Kind) {
					return bubble.Fail(e, i18n.Errorf("a kind is bug, request, idea, question or chore"))
				}
				r.Set("kind", *body.Kind)
			}
			switch {
			case strings.TrimSpace(body.NewTheme) != "" && !bubble.LeadsTeam(e.App, e.Auth, team):
				err := i18n.Errorf("a theme is named and pinned by the team's leads")
				return e.ForbiddenError(err.Error(), err)
			case strings.TrimSpace(body.NewTheme) != "":
				t, err := newTheme(e.App, team, body.NewTheme, "")
				if err != nil {
					return bubble.Fail(e, err)
				}
				t.Set("human", true)
				_ = e.App.Save(t)
				r.Set("theme", t.Id)
			case body.Theme != nil:
				if *body.Theme != "" {
					t, err := e.App.FindRecordById("dump_themes", *body.Theme)
					if err != nil || t.GetString("team") != team {
						return bubble.Fail(e, i18n.Errorf("that theme is not in this item's team"))
					}
				}
				r.Set("theme", *body.Theme)
			}
			if body.Unrepeat {
				r.Set("signal", "")
			}
			r.Set("label_human", true)
			if err := e.App.Save(r); err != nil {
				return bubble.Fail(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"id": r.Id, "kind": r.GetString("kind"), "theme": r.GetString("theme")})
		}).Bind(person)
		return se.Next()
	})
	return rn
}
