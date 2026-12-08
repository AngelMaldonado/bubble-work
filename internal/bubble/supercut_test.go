package bubble_test

import (
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// bet makes a ready pitch and bets on it for the team's next cycle; it gives
// the bet's bubble id and that cycle.
func (w world) bet(t *testing.T, title string, now time.Time) (string, int) {
	t.Helper()
	ready := "ready"
	p, err := bubble.PitchWrite(w.app, w.person, "", bubble.PitchEdit{Team: w.ws.GetString("team"), Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.PitchWrite(w.app, w.person, p.ID, bubble.PitchEdit{Status: &ready}); err != nil {
		t.Fatal(err)
	}
	got, err := bubble.Bet(w.app, w.person, p.ID, bubble.BetIn{Workspace: w.ws.Id, Owners: []string{w.person.Id}}, now)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := bubble.PitchRead(w.app, w.person, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got.Bubble, pr.BetCycle
}

// When a cycle ends, Super Cut closes its bets still open, dated at the end
// and marked with the cycle; a bet already closed, a bet of a later cycle and
// a bubble that is not a bet stay as they were. The threads keep their
// states and nothing warms. Reopening a cut bet holds: Super Cut does not
// close it again. What was cut is read by the team, and only by it.
func TestSuperCut(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	now := time.Now().UTC()

	open, cycle := w.bet(t, "Saved cards", now)
	done, _ := w.bet(t, "Refunds", now)
	yes, closure := true, "Shipped."
	if _, err := bubble.SetBubble(w.app, w.person, done, bubble.BubbleEdit{Closed: &yes, Closure: &closure}); err != nil {
		t.Fatal(err)
	}
	plain, err := bubble.CreateBubble(w.app, w.person, w.ws, "Not a bet", "")
	if err != nil {
		t.Fatal(err)
	}
	th, err := bubble.CreateThread(w.app, w.person, w.ws, "Card form", open)
	if err != nil {
		t.Fatal(err)
	}
	w.move(t, th, "started")

	cycles, _ := bubble.TeamBetCycles(w.app, team, now)
	end := cycles.Next.End

	// Before the end, nothing is cut.
	if n, err := bubble.SuperCut(w.app, end.Add(-time.Minute)); err != nil || n != 0 {
		t.Fatalf("before the end: %d cut, %v", n, err)
	}

	events := eventCount(t, w.app)
	if n, err := bubble.SuperCut(w.app, end.Add(3*time.Minute)); err != nil || n != 1 {
		t.Fatalf("at the end: %d cut, %v", n, err)
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("Super Cut wrote %d events", n-events)
	}
	b, _ := w.app.FindRecordById("bubbles", open)
	if !b.GetDateTime("closed_at").Time().Equal(end) || b.GetInt("cut_cycle") != cycle || b.GetString("closure") == "" {
		t.Errorf("the cut bet: closed %v (want %v), cut_cycle %d, closure %q",
			b.GetDateTime("closed_at").Time(), end, b.GetInt("cut_cycle"), b.GetString("closure"))
	}
	if d, _ := w.app.FindRecordById("bubbles", done); d.GetInt("cut_cycle") != 0 || d.GetString("closure") != "Shipped." {
		t.Error("a bet closed by a person was cut again")
	}
	if p, _ := w.app.FindRecordById("bubbles", plain.Id); !p.GetDateTime("closed_at").IsZero() {
		t.Error("a bubble that is not a bet was cut")
	}
	if g := w.group(t, th.Id); g != "started" {
		t.Errorf("a thread of the cut bet is %q, not started", g)
	}
	// Again: nothing left to cut.
	if n, _ := bubble.SuperCut(w.app, end.Add(10*time.Minute)); n != 0 {
		t.Errorf("cut twice: %d", n)
	}

	got, err := bubble.Cut(w.app, w.person, team, cycle)
	if err != nil || len(got.Bubbles) != 1 || got.Bubbles[0].ID != open || got.Bubbles[0].WorkspaceName != "Alpha" {
		t.Errorf("what was cut: %+v, %v", got, err)
	}
	// How it ended: one bet finished by a person, one cut; the cut one and the
	// plain bubble open at the end (the other closed before the cycle began);
	// the started thread still active at the end.
	if s := got.Stats; s.Bets != (bubble.Tally{Done: 1, Open: 1}) || s.Bubbles != (bubble.Tally{Done: 0, Open: 2}) ||
		s.Threads != (bubble.Tally{Done: 0, Open: 1}) || s.Grills != (bubble.Tally{}) {
		t.Errorf("stats: %+v", s)
	}
	stranger := w.user(t, "cal@example.com", "Cal")
	if _, err := bubble.Cut(w.app, stranger, team, cycle); err == nil {
		t.Error("someone outside the team read the cut")
	}

	no := false
	if _, err := bubble.SetBubble(w.app, w.person, open, bubble.BubbleEdit{Closed: &no}); err != nil {
		t.Fatal(err)
	}
	if n, _ := bubble.SuperCut(w.app, end.Add(20*time.Minute)); n != 0 {
		t.Error("Super Cut closed a reopened bet again")
	}
	if b, _ := w.app.FindRecordById("bubbles", open); !b.GetDateTime("closed_at").IsZero() || b.GetInt("cut_cycle") != cycle {
		t.Errorf("after reopening: closed %v, cut_cycle %d", b.GetDateTime("closed_at"), b.GetInt("cut_cycle"))
	}
}

// A team's "about to end" is 1–14 days, 3 unless it says otherwise.
func TestEndingDays(t *testing.T) {
	w := newWorld(t)
	tm, err := w.app.FindRecordById("teams", w.ws.GetString("team"))
	if err != nil {
		t.Fatal(err)
	}
	if d := bubble.TeamEndingDays(tm); d != bubble.DefaultEndingDays {
		t.Errorf("default %d", d)
	}
	tm.Set("ending_days", 30)
	if d := bubble.TeamEndingDays(tm); d != bubble.DefaultEndingDays {
		t.Errorf("out of range read as %d", d)
	}
	tm.Set("ending_days", 5)
	if d := bubble.TeamEndingDays(tm); d != 5 {
		t.Errorf("set to 5, read %d", d)
	}
}

// A person's own work in the cycle under way: their bubbles open in it, their
// threads that moved in it (and those completed), their grills; someone
// else's work is not theirs, and nothing is written by reading it.
func TestMyCycle(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	tm, err := w.app.FindRecordById("teams", team)
	if err != nil {
		t.Fatal(err)
	}
	tm.Set("cycle_start", time.Now().UTC().AddDate(0, 0, -8))
	tm.Set("cycle_weeks", 6)
	tm.Set("cooldown_weeks", 2)
	if err := w.app.Save(tm); err != nil {
		t.Fatal(err)
	}

	b, err := bubble.CreateBubble(w.app, w.person, w.ws, "Checkout", "")
	if err != nil {
		t.Fatal(err)
	}
	moving, _ := bubble.CreateThread(w.app, w.person, w.ws, "Card form", b.Id)
	finished, _ := bubble.CreateThread(w.app, w.person, w.ws, "Receipt", b.Id)
	w.move(t, moving, "started")
	w.move(t, finished, "completed")

	ana := w.user(t, "ana.cycle@example.com", "Ana")
	members, _ := w.app.FindCollectionByNameOrId("team_members")
	row := core.NewRecord(members)
	row.Set("team", team)
	row.Set("user", ana.Id)
	row.Set("role", "member")
	if err := w.app.Save(row); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.CreateBubble(w.app, ana, w.ws, "Ana's", ""); err != nil {
		t.Fatal(err)
	}

	events := eventCount(t, w.app)
	got, err := bubble.MyCycle(w.app, w.person, team, 0, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got.Cycle != 1 || got.Bubbles != (bubble.Worked{Worked: 1}) || got.Threads != (bubble.Worked{Worked: 2, Done: 1}) ||
		got.Bets != (bubble.Worked{}) || got.Grills != (bubble.Worked{}) {
		t.Errorf("my cycle: %+v", got)
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("reading it wrote %d events", n-events)
	}
	if _, err := bubble.MyCycle(w.app, w.user(t, "cal.cycle@example.com", "Cal"), team, 0, time.Now()); err == nil {
		t.Error("someone outside the team read it")
	}
}
