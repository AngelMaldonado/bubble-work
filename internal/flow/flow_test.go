package flow

import (
	"slices"
	"testing"
	"time"
)

var monday = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

func day(n int) time.Time { return monday.Add(time.Duration(n) * 24 * time.Hour) }

func TestIterations(t *testing.T) {
	its := Iterations(monday, 2, day(30), 3)
	if len(its) != 3 {
		t.Fatalf("got %d iterations, want 3", len(its))
	}
	if !its[0].Start.Equal(day(28)) || !its[0].End.Equal(day(42)) {
		t.Errorf("current iteration %v → %v, want day 28 → 42", its[0].Start, its[0].End)
	}
	if !its[2].Start.Equal(day(0)) {
		t.Errorf("oldest iteration starts %v, want the anchor", its[2].Start)
	}
	if Iterations(monday, 0, day(30), 3) != nil || Iterations(monday, 1, day(-1), 3) != nil {
		t.Error("no length, or before the anchor, means no iterations")
	}
}

// One week, day 0 to 7, measured on day 10.
func TestMeasure(t *testing.T) {
	it := Iteration{Start: day(0), End: day(7)}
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
	it := Iteration{Start: day(0), End: day(14)}
	moves := []Move{{"a", day(1), Committed, Started, false}, {"a", day(9), Started, Completed, false}}
	m := Measure(moves, it, day(5), nil)
	if len(m.Completed) != 0 || m.ActiveAge.Max != 96 {
		t.Errorf("measured past now: completed %v, age %+v", m.Completed, m.ActiveAge)
	}
}
