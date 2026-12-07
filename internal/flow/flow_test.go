package flow

import (
	"slices"
	"testing"
	"time"
)

var monday = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

func day(n int) time.Time { return monday.Add(time.Duration(n) * 24 * time.Hour) }

// Two-week cycles with a one-week cooldown: a period is three weeks, so cycle
// 1 runs days 0→14, its cooldown 14→21, and cycle 2 starts on day 21.
func TestCycles(t *testing.T) {
	ps := Cycles(monday, 2, 1, day(30), 2)
	// On day 30, newest first: cycle 2 (under way), cooldown 1, cycle 1.
	want := []Period{
		{Kind: KindCycle, Number: 2, Start: day(21), End: day(35)},
		{Kind: KindCooldown, Number: 1, Start: day(14), End: day(21)},
		{Kind: KindCycle, Number: 1, Start: day(0), End: day(14)},
	}
	if len(ps) != len(want) {
		t.Fatalf("got %d periods, want %d: %+v", len(ps), len(want), ps)
	}
	for i := range want {
		if ps[i].Kind != want[i].Kind || ps[i].Number != want[i].Number || !ps[i].Start.Equal(want[i].Start) || !ps[i].End.Equal(want[i].End) {
			t.Errorf("period %d = %+v, want %+v", i, ps[i], want[i])
		}
	}
	// In the cooldown: it shows, after its cycle.
	ps = Cycles(monday, 2, 1, day(16), 1)
	if len(ps) != 2 || ps[0].Kind != KindCooldown || ps[1].Kind != KindCycle {
		t.Errorf("during a cooldown, got %+v", ps)
	}
	if Cycles(monday, 0, 1, day(30), 3) != nil || Cycles(monday, 1, 1, day(-1), 3) != nil {
		t.Error("no length, or before the anchor, means no periods")
	}
}

// One week, day 0 to 7, measured on day 10.
func TestMeasure(t *testing.T) {
	it := Period{Kind: KindCycle, Number: 1, Start: day(0), End: day(7)}
	moves := []Move{
		// a: committed before the iteration, started, reviewed, changes, completed.
		{"a", day(-2), "", Backlog, false},
		{"a", day(-1), Backlog, Committed, false},
		{"a", day(1), Committed, Started, false},
		{"a", day(3), Started, Review, false},
		{"a", day(4), Review, Started, false},
		{"a", day(4).Add(time.Hour), Started, Review, false},
		{"a", day(5), Review, Completed, false},
		// b: pulled in mid-iteration: an interruption, still in progress.
		{"b", day(2), "", Committed, false},
		{"b", day(2).Add(2 * time.Hour), Committed, Started, false},
		// c: was in progress before the flow log existed (baseline): in the
		// plan, but no known start, so no age and no cycle time.
		// The baseline is stamped mid-iteration (when the log was seeded), and
		// still counts as before the start.
		{"c", day(3), "", Started, true},
		// d: completed last iteration, reopened in this one.
		{"d", day(-5), Started, Completed, false},
		{"d", day(6), Completed, Started, false},
		// e: backlog only: never in the plan, never an interruption.
		{"e", day(1), "", Backlog, false},
	}
	m := Measure(moves, it, day(10), []time.Time{day(3), day(9)})

	if !slices.Equal(m.Plan, []string{"a", "c"}) {
		t.Errorf("plan %v, want [a c]", m.Plan)
	}
	// b was pulled in; d was reopened. Both became active during the iteration
	// without being in the plan.
	if !slices.Equal(m.Interruptions, []string{"b", "d"}) {
		t.Errorf("interruptions %v, want [b d]", m.Interruptions)
	}
	if !slices.Equal(m.Completed, []string{"a"}) {
		t.Errorf("completed %v, want [a]", m.Completed)
	}
	if m.CycleTime.N != 1 || m.CycleTime.Median != 96 {
		t.Errorf("cycle time %+v, want one of 96 h (day 1 → day 5)", m.CycleTime)
	}
	if m.ReviewWait.N != 2 || m.ReviewWait.Max != 24 {
		t.Errorf("review wait %+v, want two episodes, the longest 24 h", m.ReviewWait)
	}
	if m.Rework != 1 || m.Reopened != 1 {
		t.Errorf("rework %d, reopened %d; want 1 and 1", m.Rework, m.Reopened)
	}
	// In progress at the end (day 7): b since day 2 + 2 h; d since day 6. c has
	// no known start.
	if m.ActiveAge.N != 2 || m.ActiveAge.Max != 118 {
		t.Errorf("active age %+v, want two, the oldest 118 h", m.ActiveAge)
	}
	if m.FailedDeployments != 1 {
		t.Errorf("failed deployments %d, want 1 (day 9 is after the iteration)", m.FailedDeployments)
	}
}

// The current iteration is measured up to now, not to its end.
func TestMeasureCurrentIterationStopsAtNow(t *testing.T) {
	it := Period{Kind: KindCycle, Number: 1, Start: day(0), End: day(14)}
	moves := []Move{{"a", day(1), Committed, Started, false}, {"a", day(9), Started, Completed, false}}
	m := Measure(moves, it, day(5), nil)
	if len(m.Completed) != 0 || m.ActiveAge.Max != 96 {
		t.Errorf("measured past now: completed %v, age %+v", m.Completed, m.ActiveAge)
	}
}

func TestBetting(t *testing.T) {
	anchor := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC) // a Monday
	day := 24 * time.Hour
	// Week 2 of cycle 1 (6 + 2): bets go on cycle 1 (under way) or cycle 2.
	cur, next := Betting(anchor, 6, 2, anchor.Add(10*day))
	if cur.Number != 1 || next.Number != 2 || !next.Start.Equal(anchor.Add(56*day)) {
		t.Errorf("in a cycle: current %+v, next %+v", cur, next)
	}
	// In the cooldown after cycle 1: nothing under way, next is cycle 2.
	cur, next = Betting(anchor, 6, 2, anchor.Add(45*day))
	if cur.Number != 0 || next.Number != 2 {
		t.Errorf("in a cooldown: current %+v, next %+v", cur, next)
	}
	// Before the first cycle: next is cycle 1.
	if cur, next = Betting(anchor, 6, 2, anchor.Add(-day)); cur.Number != 0 || next.Number != 1 {
		t.Errorf("before the anchor: current %+v, next %+v", cur, next)
	}
	if c := Cycle(anchor, 6, 2, 3); !c.Start.Equal(anchor.Add(112*day)) || !c.End.Equal(anchor.Add(154*day)) {
		t.Errorf("cycle 3: %+v", c)
	}
}

// What was open when a period ended: committed, started or in review then,
// whatever happened after; a baseline counts from before everything.
func TestActiveAt(t *testing.T) {
	moves := []Move{
		{"a", day(1), "", Started, false},
		{"a", day(5), Started, Completed, false}, // done before the end
		{"b", day(2), "", Committed, false},
		{"b", day(9), Committed, Completed, false}, // done only after the end
		{"c", day(6), "", Started, true},           // baseline: before the end
		{"d", day(3), "", Backlog, false},          // never active
	}
	if got := ActiveAt(moves, day(7)); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("active at the end: %v", got)
	}
}
