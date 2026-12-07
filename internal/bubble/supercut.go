package bubble

import (
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/flow"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Super Cut: when a team's cycle ends, the bets still open are closed, Shape
// Up's circuit breaker. A bet is an appetite, not an estimate: what did not
// ship in its cycle stops there, and continuing is betting again.
//
// The server does it by itself (a cron), through the same close a person
// makes: a closure sentence and `closed_at`, dated at the cycle's end so the
// bet files into the cycle it was bet for. `cut_cycle` records that the cut
// closed it, for the end-of-cycle screen. Reopening a cut bet is a person's
// decision and holds: `cut_cycle` stays, and Super Cut never closes the same
// bet twice. Only the bubble closes: its threads keep their states. Closing a
// bubble warms nothing, and neither does this.
//
// How many days before the end a cycle is "about to end" is the team's
// (`teams.ending_days`): the app frames the screen then.

const (
	MinEndingDays     = 1
	MaxEndingDays     = 14
	DefaultEndingDays = 3
)

// TeamEndingDays is how many days before its cycle's end a team is "about to
// end".
func TeamEndingDays(t *core.Record) int {
	if d := t.GetInt("ending_days"); d >= MinEndingDays && d <= MaxEndingDays {
		return d
	}
	return DefaultEndingDays
}

// SuperCut closes every bet whose cycle has ended by `now` and is still open.
// It says how many it closed.
func SuperCut(app core.App, now time.Time) (int, error) {
	rows, err := app.FindRecordsByFilter("bubbles", "pitch != '' && bet_cycle > 0 && closed_at = '' && cut_cycle != bet_cycle", "", 0, 0)
	if err != nil {
		return 0, err
	}
	lang := InstanceLang(app)
	n := 0
	for _, b := range rows {
		ws, err := app.FindRecordById("workspaces", b.GetString("workspace"))
		if err != nil {
			continue
		}
		cyc, over := overAppetite(app, b, ws.GetString("team"), now)
		if !over {
			continue
		}
		b.Set("closed_at", cyc.End)
		b.Set("closure", i18n.Sprintf(lang, "Super Cut: cycle %d ended with it still open.", cyc.Number))
		b.Set("cut_cycle", cyc.Number)
		if err := app.Save(b); err != nil {
			app.Logger().Error("super cut: could not close a bet", "bubble", b.Id, "err", err)
			continue
		}
		n++
	}
	return n, nil
}

// CutBubble is a bet Super Cut closed.
type CutBubble struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Workspace     string `json:"workspace"`
	WorkspaceName string `json:"workspace_name"`
}

// CutView is what Super Cut closed at the end of one of a team's cycles, and
// how the cycle ended.
type CutView struct {
	Team    string      `json:"team"`
	Cycle   int         `json:"cycle"`
	Bubbles []CutBubble `json:"bubbles"`
	Stats   CutStats    `json:"stats"`
}

// CutStats is how a cycle ended, each as what got done against what was left
// open. Derived from rows, as the Cycles screen is; nothing is stored.
type CutStats struct {
	// The cycle's bets: closed by a person by its end, against still open at
	// the end (what Super Cut closed).
	Bets Tally `json:"bets"`
	// The team's bubbles: closed during the cycle, against open at its end.
	Bubbles Tally `json:"bubbles"`
	// The team's threads: completed during the cycle (Cycles' "completed"),
	// against committed, started or in review at its end.
	Threads Tally `json:"threads"`
	// The viewer's own grills made during the cycle (grills are private):
	// every question answered or handed off, against some still open. Grills
	// that expired since are gone and not counted.
	Grills Tally `json:"grills"`
}

// Tally is done against open.
type Tally struct {
	Done int `json:"done"`
	Open int `json:"open"`
}

// Cut is what Super Cut closed at the end of a team's cycle `cycle`, for
// anyone in the team; a bet reopened since is still listed: it was cut.
func Cut(app core.App, auth *core.Record, teamID string, cycle int) (CutView, error) {
	if !isPersonAuth(auth) {
		return CutView{}, ErrNotAPerson
	}
	teamID, err := ResolveTeam(app, auth, teamID)
	if err != nil {
		return CutView{}, err
	}
	if !InTeam(app, auth, teamID) {
		return CutView{}, ErrDenied
	}
	if cycle <= 0 {
		return CutView{}, Invalid(i18n.Errorf("which cycle: a number from 1"))
	}
	out := CutView{Team: teamID, Cycle: cycle, Bubbles: []CutBubble{}}
	rows, err := app.FindRecordsByFilter("bubbles", "cut_cycle = {:c} && workspace.team = {:t}", "name", 0, 0,
		dbx.Params{"c": cycle, "t": teamID})
	if err != nil {
		return out, err
	}
	for _, b := range rows {
		c := CutBubble{ID: b.Id, Name: b.GetString("name"), Workspace: b.GetString("workspace")}
		if ws, err := app.FindRecordById("workspaces", c.Workspace); err == nil {
			c.WorkspaceName = ws.GetString("name")
		}
		out.Bubbles = append(out.Bubbles, c)
	}
	if tc, ok := cycleOf(app, teamID); ok {
		stats, err := cutStats(app, auth, teamID, cycle, flow.Cycle(tc.anchor, tc.weeks, tc.cooldown, cycle))
		if err != nil {
			return out, err
		}
		out.Stats = stats
	}
	return out, nil
}

func cutStats(app core.App, auth *core.Record, teamID string, n int, cyc flow.Period) (CutStats, error) {
	var st CutStats
	in := func(t time.Time) bool { return !t.Before(cyc.Start) && t.Before(cyc.End) }

	bubbles, err := app.FindRecordsByFilter("bubbles", "workspace.team = {:t}", "", 0, 0, dbx.Params{"t": teamID})
	if err != nil {
		return st, err
	}
	for _, b := range bubbles {
		closed := b.GetDateTime("closed_at").Time()
		if b.GetInt("bet_cycle") == n && b.GetString("pitch") != "" {
			if !closed.IsZero() && closed.Before(cyc.End) && b.GetInt("cut_cycle") != n {
				st.Bets.Done++
			} else {
				st.Bets.Open++
			}
		}
		switch {
		case !closed.IsZero() && in(closed):
			st.Bubbles.Done++
		case b.GetDateTime("created").Time().Before(cyc.End) && (closed.IsZero() || !closed.Before(cyc.End)):
			st.Bubbles.Open++
		}
	}

	workspaces, err := app.FindRecordsByFilter("workspaces", "team = {:t}", "", 0, 0, dbx.Params{"t": teamID})
	if err != nil {
		return st, err
	}
	if len(workspaces) > 0 {
		ids := make([]any, 0, len(workspaces))
		for _, w := range workspaces {
			ids = append(ids, w.Id)
		}
		moves, err := flowMoves(app, ids)
		if err != nil {
			return st, err
		}
		st.Threads.Done = len(flow.Measure(moves, cyc, cyc.End, nil).Completed)
		st.Threads.Open = len(flow.ActiveAt(moves, cyc.End))
	}

	grills, err := app.FindRecordsByFilter("artifacts",
		"kind = 'grill' && (addressee = {:u} || creator = {:u}) && created >= {:s} && created < {:e}", "", 0, 0,
		dbx.Params{"u": auth.Id, "s": cyc.Start.UTC().Format(types.DefaultDateLayout), "e": cyc.End.UTC().Format(types.DefaultDateLayout)})
	if err != nil {
		return st, err
	}
	for _, g := range grills {
		done, err := grillDone(app, g)
		if err != nil {
			return st, err
		}
		if done {
			st.Grills.Done++
		} else {
			st.Grills.Open++
		}
	}
	return st, nil
}

type cutIn struct {
	Team  string `json:"team" jsonschema:"the team (id or name)"`
	Cycle int    `json:"cycle" jsonschema:"the cycle's number, from 1"`
}

func init() {
	// The end-of-cycle screen and BubbleBar's end-of-cycle notice read it.
	Declare(Op[cutIn, CutView]{
		Name: "cycle_cut", Group: "Teams", Title: "How a cycle ended", Kind: OpReads,
		Description: "How one of a team's cycles ended: the bets Super Cut closed because they were still open at " +
			"its end, and done against open for its bets, the team's bubbles and threads, and your own grills. " +
			"A cut bet is a closed bubble with its closure; continuing it is betting again.",
		Routes: []string{"GET /api/teams/{team}/cut"},
		Run:    func(c Ctx, in cutIn) (CutView, error) { return Cut(c.App, c.Auth, in.Team, in.Cycle) },
	})
}

// registerSuperCut runs Super Cut every five minutes: a cycle's bets close
// within minutes of its end, dated at the end itself.
func registerSuperCut(app core.App) {
	app.Cron().MustAdd("bubbleSuperCut", "*/5 * * * *", func() {
		if n, err := SuperCut(app, time.Now().UTC()); err != nil {
			app.Logger().Error("super cut", "err", err)
		} else if n > 0 {
			app.Logger().Info("super cut", "closed", n)
		}
	})
}
