package bubble

import (
	"net/http"
	"sort"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
)

// The department's execution sequence.
//
// `threads.sequence` is a thread's step on a single line for the whole
// department; two threads with the same step run in parallel. The global lead
// writes it from the planner. What is NOT stored is where the line is: «now»
// is the first step with something open, so finishing a thread —from the
// sequence, from its screen or via MCP— moves it along by itself.

func registerSequence(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Finish a thread over REST, with the same function as the MCP tool:
		// the sequence needs it, and changing the state by hand forces the
		// caller to know which is each project's «completed» state.
		se.Router.POST("/api/threads/{id}/complete", func(e *core.RequestEvent) error {
			th, err := CompleteThread(e.App, e.Auth, e.Request.PathValue("id"))
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"id": th.Id, "state": th.GetString("state")})
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}

// NextStep is a step of the sequence: the threads that share it.
type NextStep struct {
	Sequence int              `json:"sequence"`
	Threads  []map[string]any `json:"threads"`
}

// Next answers «what's next?» in the sequence of ONE team (empty: the asker's
// default team): the current step (its open threads, in parallel), the next
// one, and the first open thread of the sequence that is theirs (assigned, or
// unassigned in a bubble they own). Only with threads they can see. Each team
// has its own line and calendar, which may be in a build cycle or cooldown.
func Next(app core.App, auth *core.Record, team string, now time.Time) (map[string]any, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	teamID := ""
	teamName := ""
	if ts, err := TeamsOf(app, auth); err == nil && (team != "" || len(ts) > 0) {
		id, err := ResolveTeam(app, auth, team)
		if err != nil {
			return nil, err
		}
		teamID = id
		for _, t := range ts {
			if t.ID == id {
				teamName = t.Name
			}
		}
	}
	rows, err := app.FindRecordsByFilter("threads", "sequence > 0", "sequence,seq", 0, 0, dbx.Params{})
	if err != nil {
		return nil, err
	}
	reach := map[string]bool{}
	byStep := map[int][]*core.Record{}
	for _, r := range rows {
		wsID := r.GetString("workspace")
		ok, seen := reach[wsID]
		if !seen {
			ws, _, err := WorkspaceFor(app, auth, wsID)
			ok = err == nil && (teamID == "" || ws.GetString("team") == teamID)
			reach[wsID] = ok
		}
		if !ok || completedState(app, r.GetString("state")) {
			continue
		}
		s := r.GetInt("sequence")
		byStep[s] = append(byStep[s], r)
	}
	// Inside a step, the order the lead set (1 first), then the unranked in
	// their number's order: what to do first when they run with one person.
	for _, rs := range byStep {
		sort.SliceStable(rs, func(i, j int) bool { return rankKey(rs[i]) < rankKey(rs[j]) })
	}
	steps := make([]int, 0, len(byStep))
	for s := range byStep {
		steps = append(steps, s)
	}
	sort.Ints(steps)

	furies := newFuryCache(app)
	row := func(r *core.Record) map[string]any {
		slug := ""
		if ws, err := app.FindRecordById("workspaces", r.GetString("workspace")); err == nil {
			slug = ws.GetString("slug")
		}
		out := map[string]any{
			"id": r.Id, "seq": r.GetInt("seq"), "name": r.GetString("name"),
			"workspace": slug, "bubble": r.GetString("bubble"),
			"priority": r.GetString("priority"), "assignees": r.GetStringSlice("assignees"),
		}
		if n := r.GetInt("sequence_rank"); n > 0 {
			out["order"] = n
		}
		// The AI fury, if it is on and some rule fired.
		if f := furies.thread(r.GetString("workspace"), r.Id); f != nil {
			out["fury"] = f
		}
		return out
	}
	step := func(i int) *NextStep {
		if i >= len(steps) {
			return nil
		}
		out := &NextStep{Sequence: steps[i]}
		for _, r := range byStep[steps[i]] {
			out.Threads = append(out.Threads, row(r))
		}
		return out
	}

	// «Mine»: assigned to the asker or, if the thread has nobody, in a bubble
	// they own — a piece with no owner of its own belongs to whoever answers for
	// the body of work. The same rule as the «Sequence» screen.
	owns := map[string]bool{}
	isMine := func(r *core.Record) bool {
		if a := r.GetStringSlice("assignees"); len(a) > 0 {
			for _, x := range a {
				if x == auth.Id {
					return true
				}
			}
			return false
		}
		b := r.GetString("bubble")
		if b == "" {
			return false
		}
		if v, ok := owns[b]; ok {
			return v
		}
		v := false
		if rec, err := app.FindRecordById("bubbles", b); err == nil {
			for _, o := range rec.GetStringSlice("owners") {
				if o == auth.Id {
					v = true
				}
			}
		}
		owns[b] = v
		return v
	}
	var mine map[string]any
	for _, s := range steps {
		for _, r := range byStep[s] {
			if mine == nil && isMine(r) {
				mine = row(r)
			}
		}
	}
	out := map[string]any{"enabled": true, "now": step(0), "then": step(1), "mine": mine}
	if teamID != "" {
		out["team"] = map[string]any{"id": teamID, "name": teamName}
		if c, ok := cycleOf(app, teamID); ok {
			if periods := flow.Cycles(c.anchor, c.weeks, c.cooldown, now, 1); len(periods) > 0 {
				out["period"] = periods[0]
			}
		}
	}
	return out, nil
}

// rankKey sorts a step: ranked first, by rank; the unranked after, in the
// order they came (sort.SliceStable keeps it).
func rankKey(r *core.Record) int {
	if n := r.GetInt("sequence_rank"); n > 0 {
		return n
	}
	return 1 << 30
}
