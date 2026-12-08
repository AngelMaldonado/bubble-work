// Package flow derives a team's cycles and flow metrics from the flow log.
//
// Like heat, everything here is a PURE function of the logged moves and `now`.
// Nothing is stored: the plan at a boundary, the interruptions and the six
// metrics are read back from what happened, never typed in.
//
// A Move is one `state-changed` event, reduced to the groups it left and
// entered. Groups, never state names: a team may call its states anything.
package flow

import (
	"slices"
	"sort"
	"time"
)

// Groups, as stored in `states.group`.
const (
	Backlog   = "backlog"
	Committed = "unstarted"
	Started   = "started"
	Review    = "review"
	Completed = "completed"
	Cancelled = "cancelled"
)

// Move is a thread leaving one state group for another.
type Move struct {
	Thread string
	At     time.Time
	From   string
	To     string
	// Baseline marks the move the flow log was seeded with when it started:
	// it says where a thread WAS, not when it got there.
	Baseline bool
}

// Period kinds: a team works in cycles (Shape Up's build period), each
// followed by a cooldown before the next one starts.
const (
	KindCycle    = "cycle"
	KindCooldown = "cooldown"
)

// Period is a half-open window [Start, End): one cycle or one cooldown. Number
// counts cycles from 1; a cooldown carries the number of the cycle it follows.
type Period struct {
	Kind   string    `json:"kind"`
	Number int       `json:"number"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
}

// The defaults a team's cycle starts with (Shape Up's): six weeks of building,
// two of cooldown. The bounds a lead may choose within.
const (
	DefaultCycleWeeks    = 6
	DefaultCooldownWeeks = 2
	MinCycleWeeks        = 1
	MaxCycleWeeks        = 8
	MinCooldownWeeks     = 1
	MaxCooldownWeeks     = 2
)

// MondayOf is the Monday (00:00 UTC) of the week holding t: where a team's
// first cycle starts unless a lead says otherwise.
func MondayOf(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// Cycles returns the periods of the last n cycles up to `now`, newest first:
// each cycle and, after it, its cooldown, as far as they have started. Cycles
// are `weeks` long, cooldowns `cooldown` weeks, and the first cycle ever starts
// at `anchor`. Nothing before the anchor is a period.
func Cycles(anchor time.Time, weeks, cooldown int, now time.Time, n int) []Period {
	if weeks <= 0 || cooldown < 0 || n <= 0 || now.Before(anchor) {
		return nil
	}
	week := 7 * 24 * time.Hour
	build := time.Duration(weeks) * week
	period := build + time.Duration(cooldown)*week
	k := int(now.Sub(anchor) / period)
	out := []Period{}
	for i := k; i >= 0 && n > 0; i, n = i-1, n-1 {
		start := anchor.Add(time.Duration(i) * period)
		end := start.Add(build)
		if cooldown > 0 && !now.Before(end) {
			out = append(out, Period{Kind: KindCooldown, Number: i + 1, Start: end, End: start.Add(period)})
		}
		out = append(out, Period{Kind: KindCycle, Number: i + 1, Start: start, End: end})
	}
	return out
}

// active says whether a group counts as "committed or started" for the plan.
func active(group string) bool {
	return group == Committed || group == Started || group == Review
}

// inProgress says whether a group is work in progress, for age and cycle time.
func inProgress(group string) bool {
	return group == Started || group == Review
}

// Summary is a set of durations, in hours.
type Summary struct {
	N      int     `json:"n"`
	Median float64 `json:"median_hours"`
	P85    float64 `json:"p85_hours"`
	Max    float64 `json:"max_hours"`
}

func summarise(ds []time.Duration) Summary {
	if len(ds) == 0 {
		return Summary{}
	}
	hs := make([]float64, len(ds))
	for i, d := range ds {
		hs[i] = d.Hours()
	}
	sort.Float64s(hs)
	at := func(q float64) float64 {
		i := int(q*float64(len(hs)-1) + 0.5)
		return hs[i]
	}
	return Summary{N: len(hs), Median: at(0.5), P85: at(0.85), Max: hs[len(hs)-1]}
}

// Metrics are the flow of one period (a cycle or a cooldown).
type Metrics struct {
	Period
	// Plan: threads committed or in progress at the start.
	Plan []string `json:"plan"`
	// Interruptions: threads that became committed or started during the
	// iteration and were not in the plan.
	Interruptions []string `json:"interruptions"`
	// Completed: threads that reached a completed state during the iteration.
	Completed []string `json:"completed"`
	// CycleTime: from first entering started to completing, for what
	// completed in the iteration and has a known start.
	CycleTime Summary `json:"cycle_time"`
	// ActiveAge: how long what is in progress at the end (or now) has been.
	ActiveAge Summary `json:"active_age"`
	// ReviewWait: review episodes that ended in the iteration.
	ReviewWait Summary `json:"review_wait"`
	// Rework: moves from review back to started (changes requested).
	Rework int `json:"rework"`
	// Reopened: completed threads moved back out of completed: escaped
	// defects, as far as the flow log can see them.
	Reopened int `json:"reopened"`
	// FailedDeployments: deploy failures and rollbacks reported in the window.
	FailedDeployments int `json:"failed_deployments"`
}

// Measure computes one period's metrics. `moves` may be in any order and
// cover any span; `failures` are the instants of failed deployments.
func Measure(moves []Move, it Period, now time.Time, failures []time.Time) Metrics {
	end := it.End
	if now.Before(end) {
		end = now
	}
	by := map[string][]Move{}
	for _, m := range moves {
		// A baseline says where a thread already was when the flow log began,
		// whenever the log was seeded: it counts as before every boundary.
		if m.Baseline {
			m.At = time.Time{}
		}
		by[m.Thread] = append(by[m.Thread], m)
	}
	ids := make([]string, 0, len(by))
	for id, ms := range by {
		sort.SliceStable(ms, func(i, j int) bool { return ms[i].At.Before(ms[j].At) })
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := Metrics{Period: it, Plan: []string{}, Interruptions: []string{}, Completed: []string{}}
	var cycle, age, wait []time.Duration
	for _, id := range ids {
		ms := by[id]
		groupAt := func(t time.Time) string {
			g := ""
			for _, m := range ms {
				if m.At.After(t) {
					break
				}
				g = m.To
			}
			return g
		}
		// The first real (not baseline) entry into work in progress.
		var started time.Time
		for _, m := range ms {
			if !m.Baseline && inProgress(m.To) && !inProgress(m.From) {
				started = m.At
				break
			}
		}

		inPlan := active(groupAt(it.Start))
		if inPlan {
			out.Plan = append(out.Plan, id)
		}
		interrupted := false
		var reviewIn time.Time
		for _, m := range ms {
			if m.To == Review {
				reviewIn = m.At
			}
			within := !m.At.Before(it.Start) && m.At.Before(end)
			if m.From == Review && m.To != Review && !reviewIn.IsZero() {
				if within && !m.Baseline {
					wait = append(wait, m.At.Sub(reviewIn))
				}
				reviewIn = time.Time{}
			}
			if !within || m.Baseline {
				continue
			}
			if !inPlan && !interrupted && active(m.To) && !active(m.From) {
				interrupted = true
				out.Interruptions = append(out.Interruptions, id)
			}
			if m.From == Review && m.To == Started {
				out.Rework++
			}
			if m.From == Completed && m.To != Completed {
				out.Reopened++
			}
			if m.To == Completed && m.From != Completed {
				if !slices.Contains(out.Completed, id) {
					out.Completed = append(out.Completed, id)
				}
				if !started.IsZero() && started.Before(m.At) {
					cycle = append(cycle, m.At.Sub(started))
				}
			}
		}
		if inProgress(groupAt(end)) && !started.IsZero() {
			age = append(age, end.Sub(started))
		}
	}
	out.CycleTime = summarise(cycle)
	out.ActiveAge = summarise(age)
	out.ReviewWait = summarise(wait)
	for _, f := range failures {
		if !f.Before(it.Start) && f.Before(end) {
			out.FailedDeployments++
		}
	}
	return out
}

// Cycle returns cycle number n (counted from 1 at `anchor`), past or future.
func Cycle(anchor time.Time, weeks, cooldown, n int) Period {
	week := 7 * 24 * time.Hour
	period := time.Duration(weeks+cooldown) * week
	start := anchor.Add(time.Duration(n-1) * period)
	return Period{Kind: KindCycle, Number: n, Start: start, End: start.Add(time.Duration(weeks) * week)}
}

// Betting says which cycles a bet can be placed on at `now`: the cycle under
// way, if one is (zero Period otherwise), and the next one to start.
func Betting(anchor time.Time, weeks, cooldown int, now time.Time) (current, next Period) {
	if weeks <= 0 {
		return Period{}, Period{}
	}
	if now.Before(anchor) {
		return Period{}, Cycle(anchor, weeks, cooldown, 1)
	}
	ps := Cycles(anchor, weeks, cooldown, now, 1)
	last := ps[len(ps)-1] // the cycle, or the one a cooldown follows
	if ps[0].Kind == KindCycle {
		current = last
	}
	return current, Cycle(anchor, weeks, cooldown, last.Number+1)
}

// ActiveAt are the threads committed, started or in review at `t`, as the
// flow log has them: what a period left open when it ended.
func ActiveAt(moves []Move, t time.Time) []string {
	group := map[string]string{}
	at := map[string]time.Time{}
	for _, m := range moves {
		when := m.At
		if m.Baseline {
			when = time.Time{}
		}
		if when.After(t) {
			continue
		}
		if prev, ok := at[m.Thread]; ok && when.Before(prev) {
			continue
		}
		group[m.Thread], at[m.Thread] = m.To, when
	}
	out := []string{}
	for id, g := range group {
		if active(g) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
