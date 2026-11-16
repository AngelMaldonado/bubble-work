package bubble_test

import (
	"testing"
	"time"

	"github.com/pocketbase/dbx"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// cycleFrom sets the team's cycle to 1 week + 1 week of cooldown, starting
// `ago` days before today, and turns fury on for it.
func (w world) cycleFrom(t *testing.T, ago int) time.Time {
	t.Helper()
	teamID := w.ws.GetString("team")
	team, err := w.app.FindRecordById("teams", teamID)
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	start := today.AddDate(0, 0, -ago)
	team.Set("cycle_weeks", 1)
	team.Set("cooldown_weeks", 1)
	team.Set("cycle_start", start.Format("2006-01-02")+" 00:00:00.000Z")
	if err := w.app.Save(team); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.SetTeamFeature(w.app, w.person, teamID, "fury", "on"); err != nil {
		t.Fatal(err)
	}
	return start
}

// planned makes a P1 thread in `state` whose moves all happened before the
// cycle started: it is in the cycle's plan.
func (w world) planned(t *testing.T, name string, start time.Time, states ...string) string {
	t.Helper()
	th := w.thread(t, name)
	p1 := "P1"
	if _, err := bubble.SetThread(w.app, w.person, th.Id, bubble.ThreadEdit{Priority: &p1}); err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		w.move(t, th, s)
	}
	before := start.Add(-24 * time.Hour).Format("2006-01-02 15:04:05.000Z")
	if _, err := w.app.DB().NewQuery("UPDATE events SET at = {:at} WHERE target = {:t}").
		Bind(dbx.Params{"at": before, "t": th.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
	return th.Id
}

func rulesOf(w world, thread string) map[string]bool {
	out := map[string]bool{}
	if v := bubble.ThreadFury(w.app, w.ws, thread); v != nil {
		for _, r := range v.Reasons {
			out[r.Rule] = true
		}
	}
	return out
}

// Two days left in the cycle: planned, important work nobody started is late;
// work someone started, or that was never planned, is not.
func TestLateInCycleOnTheBoard(t *testing.T) {
	w := newWorld(t)
	start := w.cycleFrom(t, 5)
	waiting := w.planned(t, "Waiting", start, "committed")
	going := w.planned(t, "Going", start, "committed", "started")
	unplanned := w.thread(t, "Unplanned")
	p1 := "P1"
	if _, err := bubble.SetThread(w.app, w.person, unplanned.Id, bubble.ThreadEdit{Priority: &p1}); err != nil {
		t.Fatal(err)
	}

	if !rulesOf(w, waiting)["late_in_cycle"] {
		t.Errorf("planned and not started, 2 days left: want late_in_cycle, got %v", rulesOf(w, waiting))
	}
	if rulesOf(w, going)["late_in_cycle"] || rulesOf(w, unplanned.Id)["late_in_cycle"] {
		t.Error("started or unplanned work is not late")
	}
}

// In the cooldown, cycle work still in progress spills; work started in the
// cooldown itself does not.
func TestCooldownSpillOnTheBoard(t *testing.T) {
	w := newWorld(t)
	start := w.cycleFrom(t, 8)
	spilt := w.planned(t, "Spilt", start, "committed", "started")
	fresh := w.thread(t, "Cooldown work")
	w.move(t, fresh, "started")

	if !rulesOf(w, spilt)["cooldown_spill"] {
		t.Errorf("cycle work in progress in the cooldown: want cooldown_spill, got %v", rulesOf(w, spilt))
	}
	if rulesOf(w, fresh.Id)["cooldown_spill"] {
		t.Error("work started in the cooldown is not a spill")
	}
}
