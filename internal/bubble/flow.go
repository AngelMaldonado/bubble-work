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

// A team's cycles and flow metrics, read back from the flow log
// (`state-changed` events) of its workspaces. Nothing here is stored: change
// the cycle's length, cooldown or start and every past period is measured
// again. Every team has a cycle (Shape Up): 1–8 weeks of building, then a 1–2
// week cooldown, from the day the first one started.

// FlowThread is a thread as the metrics view names it.
type FlowThread struct {
	Name      string `json:"name"`
	Seq       int    `json:"seq"`
	Workspace string `json:"workspace"` // slug, for the link
}

// FlowView is what /api/teams/{id}/flow answers: the team's cadence and its
// periods, newest first (each cycle, and its cooldown once it has begun).
type FlowView struct {
	Team     string                `json:"team"`
	Weeks    int                   `json:"cycle_weeks"`
	Cooldown int                   `json:"cooldown_weeks"`
	Start    string                `json:"cycle_start,omitempty"`
	Periods  []flow.Metrics        `json:"periods"`
	Threads  map[string]FlowThread `json:"threads"`
}

// CycleSettings is what a lead may set on a team: any of the three.
type CycleSettings struct {
	Weeks    *int    `json:"cycle_weeks"`
	Cooldown *int    `json:"cooldown_weeks"`
	Start    *string `json:"cycle_start"`
	// How long its people's Reports wait for answers (report_expiry.go).
	ReportExpiry *int `json:"report_expiry_minutes"`
	// How many days before the end the cycle is about to end (supercut.go).
	EndingDays *int `json:"ending_days"`
	// Its people's checkout: the time, the working days (ISO weekdays) and
	// the holidays (checkout.go).
	CheckoutTime *string   `json:"checkout_time"`
	CheckoutDays *[]int    `json:"checkout_days"`
	Holidays     *[]string `json:"holidays"`
}

func applyCycleSettings(t *core.Record, in CycleSettings) error {
	if in.Weeks != nil {
		if *in.Weeks < flow.MinCycleWeeks || *in.Weeks > flow.MaxCycleWeeks {
			return i18n.Errorf("a cycle lasts %d to %d weeks", flow.MinCycleWeeks, flow.MaxCycleWeeks)
		}
		t.Set("cycle_weeks", *in.Weeks)
	}
	if in.Cooldown != nil {
		if *in.Cooldown < flow.MinCooldownWeeks || *in.Cooldown > flow.MaxCooldownWeeks {
			return i18n.Errorf("a cooldown lasts %d to %d weeks", flow.MinCooldownWeeks, flow.MaxCooldownWeeks)
		}
		t.Set("cooldown_weeks", *in.Cooldown)
	}
	if in.ReportExpiry != nil {
		if *in.ReportExpiry < MinReportExpiry || *in.ReportExpiry > MaxReportExpiry {
			return i18n.Errorf("a Report waits %d to %d minutes", MinReportExpiry, MaxReportExpiry)
		}
		t.Set("report_expiry_minutes", *in.ReportExpiry)
	}
	if in.EndingDays != nil {
		if *in.EndingDays < MinEndingDays || *in.EndingDays > MaxEndingDays {
			return i18n.Errorf("a cycle is about to end %d to %d days before its end", MinEndingDays, MaxEndingDays)
		}
		t.Set("ending_days", *in.EndingDays)
	}
	if err := validTeamCheckout(t, in); err != nil {
		return err
	}
	if in.Start != nil {
		d := strings.TrimSpace(*in.Start)
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return i18n.Errorf("the start is a day: 2026-11-02, not %q", d)
		}
		t.Set("cycle_start", d+" 00:00:00.000Z")
	}
	return nil
}

// cycleDefaults gives a new team its cycle: six weeks, two of cooldown, from
// the Monday of this week. Whatever created the team (the app, a migration, a
// test), it is born with one.
func cycleDefaults(t *core.Record, now time.Time) {
	if t.GetInt("cycle_weeks") <= 0 {
		t.Set("cycle_weeks", flow.DefaultCycleWeeks)
	}
	if t.GetInt("cooldown_weeks") <= 0 {
		t.Set("cooldown_weeks", flow.DefaultCooldownWeeks)
	}
	if t.GetDateTime("cycle_start").IsZero() {
		t.Set("cycle_start", flow.MondayOf(now).Format("2006-01-02")+" 00:00:00.000Z")
	}
}

// flowMoves are the logged state changes of the threads in these workspaces,
// oldest first, as internal/flow reads them.
func flowMoves(app core.App, workspaces []any) ([]flow.Move, error) {
	var rows []struct {
		Target string         `db:"target"`
		At     types.DateTime `db:"at"`
		Meta   string         `db:"meta"`
	}
	if err := app.DB().Select("target", "at", "meta").From("events").
		Where(dbx.HashExp{"kind": EvStateChanged, "target_type": "thread", "workspace": workspaces}).
		OrderBy("at").All(&rows); err != nil {
		return nil, err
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
	return moves, nil
}

// TeamFlow measures the periods of a team's last n cycles, up to now.
func TeamFlow(app core.App, auth *core.Record, teamID string, n int, now time.Time) (FlowView, error) {
	if !InTeam(app, auth, teamID) {
		return FlowView{}, ErrDenied
	}
	team, err := app.FindRecordById("teams", teamID)
	if err != nil {
		return FlowView{}, ErrDenied
	}
	out := FlowView{
		Team: teamID, Weeks: team.GetInt("cycle_weeks"), Cooldown: team.GetInt("cooldown_weeks"),
		Periods: []flow.Metrics{}, Threads: map[string]FlowThread{},
	}
	anchor := team.GetDateTime("cycle_start")
	if out.Weeks == 0 || anchor.IsZero() {
		return out, nil
	}
	out.Start = anchor.Time().Format("2006-01-02")

	workspaces, err := app.FindRecordsByFilter("workspaces", "team = {:t}", "", 0, 0, dbx.Params{"t": teamID})
	if err != nil {
		return out, err
	}
	// A team without projects still has its cycle: its periods come out empty.
	if len(workspaces) == 0 {
		for _, p := range flow.Cycles(anchor.Time(), out.Weeks, out.Cooldown, now, n) {
			out.Periods = append(out.Periods, flow.Measure(nil, p, now, nil))
		}
		return out, nil
	}
	slug := map[string]string{}
	ids := make([]any, 0, len(workspaces))
	for _, w := range workspaces {
		slug[w.Id] = w.GetString("slug")
		ids = append(ids, w.Id)
	}

	moves, err := flowMoves(app, ids)
	if err != nil {
		return out, err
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
	for _, p := range flow.Cycles(anchor.Time(), out.Weeks, out.Cooldown, now, n) {
		m := flow.Measure(moves, p, now, failures)
		out.Periods = append(out.Periods, m)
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
	app.OnRecordCreate("teams").BindFunc(func(e *core.RecordEvent) error {
		cycleDefaults(e.Record, time.Now().UTC())
		return e.Next()
	})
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

// FlowMoves are the logged state changes of the threads in these workspaces,
// oldest first (for the Watcher, which measures a window's plan).
func FlowMoves(app core.App, workspaces []string) ([]flow.Move, error) {
	ids := make([]any, len(workspaces))
	for i, w := range workspaces {
		ids[i] = w
	}
	return flowMoves(app, ids)
}
