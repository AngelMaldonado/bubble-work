package bubble

import (
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A person's own work in a team's cycle so far: what they had in hand, and
// how much of it got done. BubbleBar shows it under the cycle's tile. Derived
// from rows and the flow log, as everything about a cycle; nothing is stored.

// Worked is what a person had in hand in a cycle, and how much of it got done.
type Worked struct {
	Worked int `json:"worked"`
	Done   int `json:"done"`
}

// CycleSummary is a person's own work in one of a team's cycles, from its
// start up to its end or now, whichever is first.
type CycleSummary struct {
	Team  string `json:"team"`
	Cycle int    `json:"cycle"`
	Start string `json:"start"`
	Until string `json:"until"`
	// The cycle's bets whose bubble they own; done: closed by a person by
	// then (not by Super Cut).
	Bets Worked `json:"bets"`
	// The bubbles they own that were open at some point in it; done: closed
	// in it.
	Bubbles Worked `json:"bubbles"`
	// The threads assigned to them that moved in it (created, written,
	// changed state or completed); done: completed in it (the flow log's
	// thread-completed).
	Threads Worked `json:"threads"`
	// Their grills (made or addressed to them) made in it; done: every
	// question answered or handed off.
	Grills Worked `json:"grills"`
}

// MyCycle is the person's own work in a team's cycle `cycle`; 0 is the one
// under way (in a cooldown, the cycle it follows).
func MyCycle(app core.App, auth *core.Record, teamRef string, cycle int, now time.Time) (CycleSummary, error) {
	if !isPersonAuth(auth) {
		return CycleSummary{}, ErrNotAPerson
	}
	teamID, err := ResolveTeam(app, auth, teamRef)
	if err != nil {
		return CycleSummary{}, err
	}
	if !InTeam(app, auth, teamID) {
		return CycleSummary{}, ErrDenied
	}
	tc, ok := cycleOf(app, teamID)
	if !ok {
		return CycleSummary{}, Invalid(i18n.Errorf("this team has no cycle"))
	}
	if cycle <= 0 {
		ps := flow.Cycles(tc.anchor, tc.weeks, tc.cooldown, now, 1)
		if len(ps) == 0 {
			return CycleSummary{}, Invalid(i18n.Errorf("this team's first cycle has not started"))
		}
		cycle = ps[0].Number
	}
	cyc := flow.Cycle(tc.anchor, tc.weeks, tc.cooldown, cycle)
	until := cyc.End
	if now.Before(until) {
		until = now
	}
	out := CycleSummary{Team: teamID, Cycle: cycle, Start: cyc.Start.UTC().Format(time.RFC3339), Until: until.UTC().Format(time.RFC3339)}
	if !until.After(cyc.Start) {
		return out, nil
	}
	in := func(t time.Time) bool { return !t.IsZero() && !t.Before(cyc.Start) && t.Before(until) }
	day := func(t time.Time) string { return t.UTC().Format(types.DefaultDateLayout) }

	bubbles, err := app.FindRecordsByFilter("bubbles", "workspace.team = {:t} && owners.id ?= {:u}", "", 0, 0,
		dbx.Params{"t": teamID, "u": auth.Id})
	if err != nil {
		return out, err
	}
	for _, b := range bubbles {
		closed := b.GetDateTime("closed_at").Time()
		if b.GetString("pitch") != "" && b.GetInt("bet_cycle") == cycle {
			out.Bets.Worked++
			if !closed.IsZero() && closed.Before(until) && b.GetInt("cut_cycle") != cycle {
				out.Bets.Done++
			}
		}
		if b.GetDateTime("created").Time().Before(until) && (closed.IsZero() || !closed.Before(cyc.Start)) {
			out.Bubbles.Worked++
			if in(closed) {
				out.Bubbles.Done++
			}
		}
	}

	threads, err := app.FindRecordsByFilter("threads", "workspace.team = {:t} && assignees.id ?= {:u}", "", 0, 0,
		dbx.Params{"t": teamID, "u": auth.Id})
	if err != nil {
		return out, err
	}
	if len(threads) > 0 {
		ids := make([]any, 0, len(threads))
		for _, th := range threads {
			ids = append(ids, th.Id)
		}
		var moved []struct {
			Target string `db:"target"`
			Kind   string `db:"kind"`
		}
		if err := app.DB().Select("target", "kind").Distinct(true).From("events").
			Where(dbx.HashExp{"target_type": "thread", "target": ids,
				"kind": []any{EvThreadCreated, EvDocumentChanged, EvStateChanged, EvThreadCompleted}}).
			AndWhere(dbx.NewExp("at >= {:s} AND at < {:e}", dbx.Params{"s": day(cyc.Start), "e": day(until)})).
			All(&moved); err != nil {
			return out, err
		}
		worked, done := map[string]bool{}, map[string]bool{}
		for _, m := range moved {
			worked[m.Target] = true
			if m.Kind == EvThreadCompleted {
				done[m.Target] = true
			}
		}
		out.Threads = Worked{Worked: len(worked), Done: len(done)}
	}

	grills, err := app.FindRecordsByFilter("artifacts",
		"kind = 'grill' && (addressee = {:u} || creator = {:u}) && created >= {:s} && created < {:e}", "", 0, 0,
		dbx.Params{"u": auth.Id, "s": day(cyc.Start), "e": day(until)})
	if err != nil {
		return out, err
	}
	for _, g := range grills {
		out.Grills.Worked++
		done, err := grillDone(app, g)
		if err != nil {
			return out, err
		}
		if done {
			out.Grills.Done++
		}
	}
	return out, nil
}

// grillDone: every question answered or handed off, or the grill no longer
// open. One with no questions yet still waits for them.
func grillDone(app core.App, g *core.Record) (bool, error) {
	entries, err := loadEntries(app, g.Id)
	if err != nil {
		return false, err
	}
	qs := DeriveQuestions(entries)
	open := 0
	for _, q := range qs {
		if q.Answer == nil {
			open++
		}
	}
	return g.GetString("status") != "open" || (len(qs) > 0 && open == 0), nil
}

type myCycleIn struct {
	Team  string `json:"team" jsonschema:"the team (id or name)"`
	Cycle int    `json:"cycle,omitempty" jsonschema:"the cycle's number; empty = the one under way"`
}

func init() {
	Declare(Op[myCycleIn, CycleSummary]{
		Name: "cycle_summary", Group: "Teams", Title: "My work in a cycle", Kind: OpReads,
		Description: "Your own work in one of a team's cycles, so far: the cycle's bets whose bubble you own, the " +
			"bubbles you own that were open in it, the threads assigned to you that moved in it, and your grills " +
			"made in it; each as worked on and done.",
		Routes: []string{"GET /api/teams/{team}/summary"},
		Run: func(c Ctx, in myCycleIn) (CycleSummary, error) {
			return MyCycle(c.App, c.Auth, in.Team, in.Cycle, c.Now)
		},
	})
}
