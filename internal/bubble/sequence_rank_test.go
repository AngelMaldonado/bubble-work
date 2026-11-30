package bubble_test

import (
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// The order inside a parallel step: the lead says which goes first, `next`
// hands the step over in that order (the unranked after), and none of it
// reaches heat — reordering is planning, not evidence.
func TestSequenceOrderInsideAStep(t *testing.T) {
	w := newWorld(t)
	a := w.thread(t, "Install at the branches")
	b := w.thread(t, "Payment module")
	c := w.thread(t, "Switchboard")
	d := w.thread(t, "Logs")
	for _, th := range []string{a.Id, b.Id, c.Id, d.Id} {
		if _, err := bubble.SetSequence(w.app, w.person, "thread", th, 10); err != nil {
			t.Fatal(err)
		}
	}
	before := evidenceOf(t, w.app, c.Id)

	// c first, a second; b and d unranked.
	time.Sleep(5 * time.Millisecond)
	if _, err := bubble.SetSequenceOrder(w.app, w.person, "thread", c.Id, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SetSequenceOrder(w.app, w.person, "thread", a.Id, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SetSequenceOrder(w.app, w.person, "thread", d.Id, -1); err == nil {
		t.Error("a negative order is refused")
	}

	// Each team has its own line: ask for this world's team.
	out, err := bubble.Next(w.app, w.person, w.ws.GetString("team"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	now, _ := out["now"].(*bubble.NextStep)
	if now == nil {
		t.Fatal("no current step")
	}
	var got []string
	for _, r := range now.Threads {
		got = append(got, r["id"].(string))
	}
	// Ranked by their order; then the unranked by their number (b before d).
	want := []string{c.Id, a.Id, b.Id, d.Id}
	if len(got) != len(want) {
		t.Fatalf("step has %d threads, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
	if now.Threads[0]["order"] != 1 {
		t.Errorf("the first carries its order: %v", now.Threads[0]["order"])
	}
	if _, ok := now.Threads[2]["order"]; ok {
		t.Error("an unranked thread carries no order")
	}

	if after := evidenceOf(t, w.app, c.Id); after != before {
		t.Errorf("reordering moved the heat inputs: before %v, after %v", before, after)
	}
}
