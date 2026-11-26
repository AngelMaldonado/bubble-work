package watcher

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// How long a wrap-up started by hand may take before it is cut.
const manualTimeout = 15 * time.Minute

// Register mounts the Watcher: its schedule (a tick every 10 minutes; the
// configured time decides what is due) and its routes.
func Register(app core.App, t *tree.Tree) *Runner {
	r := &Runner{App: app, Tree: t}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.App.Cron().MustAdd("bubbleWatcher", "*/10 * * * *", func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
			defer cancel()
			r.Pass(ctx)
		})

		person := apis.RequireAuth("users")
		forbidden := func(e *core.RequestEvent) error {
			err := i18n.Errorf("the Watcher is configured by the global lead")
			return e.ForbiddenError(err.Error(), err)
		}

		// The configuration: anybody may read how the Watcher runs.
		se.Router.GET("/api/watcher/config", func(e *core.RequestEvent) error {
			ai, _ := llm.LoadConfig(e.App)
			return e.JSON(http.StatusOK, map[string]any{
				"config": LoadConfig(e.App), "defaults": Defaults(), "ai_ready": ai.Ready(),
			})
		}).Bind(person)

		se.Router.POST("/api/watcher/config", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return forbidden(e)
			}
			var body struct {
				Config *Config `json:"config"`
				Reset  bool    `json:"reset"`
			}
			if err := e.BindBody(&body); err != nil || (!body.Reset && body.Config == nil) {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			c := Defaults()
			if !body.Reset {
				c = *body.Config
			}
			saved, err := SaveConfig(e.App, c)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"config": saved})
		}).Bind(person)

		// Wrap up now, outside the schedule: in the background, since a model
		// may take minutes. The runs say how it went.
		se.Router.POST("/api/watcher/run", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return forbidden(e)
			}
			var body struct {
				Team string `json:"team"`
			}
			if err := e.BindBody(&body); err != nil || body.Team == "" {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			if !bubble.LeadsTeam(e.App, e.Auth, body.Team) {
				return forbidden(e)
			}
			if ai, _ := llm.LoadConfig(e.App); !ai.Ready() {
				err := i18n.Errorf("the Watcher needs the instance's AI proxy: a global lead sets it in Settings → AI")
				return e.BadRequestError(err.Error(), err)
			}
			if !Active(e.App, body.Team) {
				err := i18n.Errorf("the Watcher is off for this team")
				return e.BadRequestError(err.Error(), err)
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), manualTimeout)
				defer cancel()
				if err := r.WrapNow(ctx, body.Team); err != nil {
					slog.Warn("watcher: wrap-up by hand failed", "team", body.Team, "err", err)
				}
			}()
			return e.JSON(http.StatusAccepted, map[string]any{"started": true})
		}).Bind(person)

		// The personality catalogue, in the reader's language: what a person
		// picks their soul from (Settings → My user).
		se.Router.GET("/api/watcher/souls", func(e *core.RequestEvent) error {
			return e.JSON(http.StatusOK, map[string]any{
				"souls": SoulsIn(bubble.RequestLang(e)), "default": DefaultSoul, "max_chars": SoulChars,
			})
		}).Bind(person)

		// My wrap-up: the newest message the Watcher wrote me. Only mine:
		// nobody else reads it, not even a lead.
		se.Router.GET("/api/watcher/me", func(e *core.RequestEvent) error {
			rows, err := e.App.FindRecordsByFilter("watch_reports", "kind = 'member' && person = {:p}", "-window_end", 1, 0,
				dbx.Params{"p": e.Auth.Id})
			if err != nil || len(rows) == 0 {
				return e.JSON(http.StatusOK, map[string]any{"message": nil})
			}
			r := rows[0]
			var data struct {
				Teams []string `json:"teams"`
			}
			_ = r.UnmarshalJSONField("data", &data)
			return e.JSON(http.StatusOK, map[string]any{"message": map[string]any{
				"body": r.GetString("body"), "teams": data.Teams,
				"window_start": r.GetDateTime("window_start").String(), "window_end": r.GetDateTime("window_end").String(),
				"created": r.GetDateTime("created").String(),
			}})
		}).Bind(person)

		// The lead summaries: what each stretch of a team looked like, for its
		// leads and the global leads (the same text for all). With `team`, that
		// team's, newest first; without, the newest of each team you lead where
		// the Watcher works.
		se.Router.GET("/api/watcher/leads", func(e *core.RequestEvent) error {
			limit, _ := strconv.Atoi(e.Request.URL.Query().Get("limit"))
			if limit <= 0 || limit > 100 {
				limit = 20
			}
			if team := e.Request.URL.Query().Get("team"); team != "" {
				if !bubble.LeadsTeam(e.App, e.Auth, team) {
					err := i18n.Errorf("only the team's leads read its summaries")
					return e.ForbiddenError(err.Error(), err)
				}
				rows, err := e.App.FindRecordsByFilter("watch_reports", "team = {:t} && kind = 'lead'", "-window_end", limit, 0, dbx.Params{"t": team})
				if err != nil {
					return e.InternalServerError(err.Error(), err)
				}
				return e.JSON(http.StatusOK, map[string]any{"summaries": leadViews(e.App, rows)})
			}
			teams, err := bubble.TeamsOf(e.App, e.Auth)
			if err != nil {
				return e.ForbiddenError(err.Error(), err)
			}
			rows := []*core.Record{}
			for _, t := range teams {
				if !bubble.LeadsTeam(e.App, e.Auth, t.ID) || !Active(e.App, t.ID) {
					continue
				}
				newest, err := e.App.FindRecordsByFilter("watch_reports", "team = {:t} && kind = 'lead'", "-window_end", 1, 0, dbx.Params{"t": t.ID})
				if err == nil {
					rows = append(rows, newest...)
				}
			}
			return e.JSON(http.StatusOK, map[string]any{"summaries": leadViews(e.App, rows)})
		}).Bind(person)

		// The runs, newest first, with each one's team summary: for the global
		// lead, to see that it works and what it read.
		// What the Watcher is doing for a team, for its avatar: anyone in the
		// team. Working while a run is under way; failed if its last run did
		// (the error itself, only to the team's leads).
		se.Router.GET("/api/watcher/status", func(e *core.RequestEvent) error {
			team := e.Request.URL.Query().Get("team")
			if !bubble.InTeam(e.App, e.Auth, team) {
				return e.NotFoundError("not found", nil)
			}
			ai, _ := llm.LoadConfig(e.App)
			cfg := LoadConfig(e.App)
			out := map[string]any{"on": Active(e.App, team) && ai.Ready(), "every_days": cfg.EveryDays, "at": cfg.At, "working": false, "failed": false}
			if _, err := e.App.FindFirstRecordByFilter("watch_runs", "team = {:t} && status = 'running'", dbx.Params{"t": team}); err == nil {
				out["working"] = true
			}
			last, err := e.App.FindRecordsByFilter("watch_runs", "team = {:t} && status != 'running'", "-finished_at", 1, 0, dbx.Params{"t": team})
			if err == nil && len(last) == 1 {
				out["last_status"] = last[0].GetString("status")
				out["last_at"] = last[0].GetString("finished_at")
				if last[0].GetString("status") == StatusFailed {
					out["failed"] = true
					if bubble.LeadsTeam(e.App, e.Auth, team) {
						out["error"] = last[0].GetString("error")
					}
				}
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		se.Router.GET("/api/watcher/runs", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return forbidden(e)
			}
			limit, _ := strconv.Atoi(e.Request.URL.Query().Get("limit"))
			if limit <= 0 || limit > 100 {
				limit = 20
			}
			filter, params := "id != ''", dbx.Params{}
			if t := e.Request.URL.Query().Get("team"); t != "" {
				filter, params = "team = {:t}", dbx.Params{"t": t}
			}
			rows, err := e.App.FindRecordsByFilter("watch_runs", filter, "-window_end", limit, 0, params)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"runs": runViews(e.App, rows)})
		}).Bind(person)
		return se.Next()
	})
	return r
}

// LeadView is a lead summary as a lead reads it.
type LeadView struct {
	Team        string `json:"team"`
	TeamName    string `json:"team_name"`
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
	Body        string `json:"body"`
}

func leadViews(app core.App, rows []*core.Record) []LeadView {
	out := make([]LeadView, 0, len(rows))
	for _, r := range rows {
		out = append(out, LeadView{
			Team: r.GetString("team"), TeamName: bubble.TeamRefOf(app, r.GetString("team")).Name,
			WindowStart: r.GetDateTime("window_start").String(), WindowEnd: r.GetDateTime("window_end").String(),
			Body: r.GetString("body"),
		})
	}
	return out
}

// RunView is a run as the global lead reads it.
type RunView struct {
	ID          string `json:"id"`
	Team        string `json:"team"`
	TeamName    string `json:"team_name"`
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
	PeriodKind  string `json:"period_kind"`
	Period      int    `json:"period_number"`
	Status      string `json:"status"`
	Manual      bool   `json:"manual"`
	Attempts    int    `json:"attempts"`
	Calls       int    `json:"calls"`
	Error       string `json:"error,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
	Summary     string `json:"summary,omitempty"`
	People      any    `json:"people,omitempty"`
}

func runViews(app core.App, rows []*core.Record) []RunView {
	out := make([]RunView, 0, len(rows))
	names := map[string]string{}
	for _, r := range rows {
		team := r.GetString("team")
		if _, ok := names[team]; !ok {
			names[team] = bubble.TeamRefOf(app, team).Name
		}
		v := RunView{
			ID: r.Id, Team: team, TeamName: names[team],
			WindowStart: r.GetDateTime("window_start").String(), WindowEnd: r.GetDateTime("window_end").String(),
			PeriodKind: r.GetString("period_kind"), Period: r.GetInt("period_number"),
			Status: r.GetString("status"), Manual: r.GetBool("manual"), Attempts: r.GetInt("attempts"),
			Calls: r.GetInt("calls"), Error: r.GetString("error"), FinishedAt: r.GetDateTime("finished_at").String(),
		}
		if rep, err := app.FindFirstRecordByFilter("watch_reports", "run = {:r} && kind = 'team'", dbx.Params{"r": r.Id}); err == nil {
			v.Summary = rep.GetString("body")
			var data struct {
				People any `json:"people"`
			}
			_ = rep.UnmarshalJSONField("data", &data)
			v.People = data.People
		}
		out = append(out, v)
	}
	return out
}
