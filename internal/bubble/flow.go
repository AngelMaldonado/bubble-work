package bubble

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A team's iterations and flow metrics, read back from the flow log
// (`state-changed` events) of its workspaces. Nothing here is stored: change
// the iteration length and every past iteration is measured again.

// FlowThread is a thread as the metrics view names it.
type FlowThread struct {
	Name      string `json:"name"`
	Seq       int    `json:"seq"`
	Workspace string `json:"workspace"` // slug, for the link
}

// FlowView is what /api/teams/{id}/flow answers.
type FlowView struct {
	Team       string                `json:"team"`
	Weeks      int                   `json:"iteration_weeks"`
	Start      string                `json:"iteration_start,omitempty"`
	Iterations []flow.Metrics        `json:"iterations"`
	Threads    map[string]FlowThread `json:"threads"`
}

// IterationSettings is what a lead may set on a team.
type IterationSettings struct {
	Weeks *int    `json:"iteration_weeks"`
	Start *string `json:"iteration_start"`
}

func applyIterationSettings(t *core.Record, in IterationSettings) error {
	if in.Weeks != nil {
		if *in.Weeks < 0 || *in.Weeks > 8 {
			return i18n.Errorf("an iteration lasts 1 to 8 weeks (0 is none)")
		}
		t.Set("iteration_weeks", *in.Weeks)
	}
	if in.Start != nil {
		d := strings.TrimSpace(*in.Start)
		if d == "" {
			t.Set("iteration_start", "")
		} else {
			if _, err := time.Parse("2006-01-02", d); err != nil {
				return i18n.Errorf("the start is a day: 2026-11-02, not %q", d)
			}
			t.Set("iteration_start", d+" 00:00:00.000Z")
		}
	}
	if t.GetInt("iteration_weeks") > 0 && t.GetDateTime("iteration_start").IsZero() {
		return i18n.Errorf("an iteration needs the day the first one started")
	}
	return nil
}

// TeamFlow measures the last n iterations of a team, up to now.
func TeamFlow(app core.App, auth *core.Record, teamID string, n int, now time.Time) (FlowView, error) {
	if !InTeam(app, auth, teamID) {
		return FlowView{}, ErrDenied
	}
	team, err := app.FindRecordById("teams", teamID)
	if err != nil {
		return FlowView{}, ErrDenied
	}
	out := FlowView{
		Team: teamID, Weeks: team.GetInt("iteration_weeks"),
		Iterations: []flow.Metrics{}, Threads: map[string]FlowThread{},
	}
	anchor := team.GetDateTime("iteration_start")
	if out.Weeks == 0 || anchor.IsZero() {
		return out, nil
	}
	out.Start = anchor.Time().Format("2006-01-02")

	workspaces, err := app.FindRecordsByFilter("workspaces", "team = {:t}", "", 0, 0, dbx.Params{"t": teamID})
	if err != nil || len(workspaces) == 0 {
		return out, err
	}
	slug := map[string]string{}
	ids := make([]any, 0, len(workspaces))
	for _, w := range workspaces {
		slug[w.Id] = w.GetString("slug")
		ids = append(ids, w.Id)
	}

	var rows []struct {
		Target string         `db:"target"`
		At     types.DateTime `db:"at"`
		Meta   string         `db:"meta"`
	}
	if err := app.DB().Select("target", "at", "meta").From("events").
		Where(dbx.HashExp{"kind": EvStateChanged, "target_type": "thread", "workspace": ids}).
		OrderBy("at").All(&rows); err != nil {
		return out, err
	}
	moves := make([]flow.Move, 0, len(rows))
	for _, r := range rows {
		var meta struct {
			From   string `json:"from_group"`
			To     string `json:"to_group"`
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal([]byte(r.Meta), &meta)
		moves = append(moves, flow.Move{
			Thread: r.Target, At: r.At.Time(), From: meta.From, To: meta.To, Baseline: meta.Reason == "baseline",
		})
	}

	var failed []struct {
		At types.DateTime `db:"at"`
	}
	if err := app.DB().Select("at").From("events").
		Where(dbx.HashExp{"kind": EvDeployFailed, "workspace": ids}).All(&failed); err != nil {
		return out, err
	}
	failures := make([]time.Time, 0, len(failed))
	for _, f := range failed {
		failures = append(failures, f.At.Time())
	}

	named := map[string]bool{}
	for _, it := range flow.Iterations(anchor.Time(), out.Weeks, now, n) {
		m := flow.Measure(moves, it, now, failures)
		out.Iterations = append(out.Iterations, m)
		for _, list := range [][]string{m.Plan, m.Interruptions, m.Completed} {
			for _, id := range list {
				named[id] = true
			}
		}
	}
	for id := range named {
		th, err := app.FindRecordById("threads", id)
		if err != nil {
			continue
		}
		out.Threads[id] = FlowThread{
			Name: th.GetString("name"), Seq: th.GetInt("seq"), Workspace: slug[th.GetString("workspace")],
		}
	}
	return out, nil
}

func registerFlow(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		person := apis.RequireAuth("users")

		se.Router.GET("/api/teams/{id}/flow", func(e *core.RequestEvent) error {
			n, _ := strconv.Atoi(e.Request.URL.Query().Get("n"))
			if n <= 0 || n > 26 {
				n = 6
			}
			v, err := TeamFlow(e.App, e.Auth, e.Request.PathValue("id"), n, time.Now().UTC())
			if err == ErrDenied {
				return e.NotFoundError("", nil)
			}
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, v)
		}).Bind(person)
		return se.Next()
	})
}
