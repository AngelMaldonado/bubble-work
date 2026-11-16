package watcher

import (
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
)

var monday = time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

func cycle1() flow.Period {
	return flow.Period{Kind: flow.KindCycle, Number: 1, Start: monday, End: monday.AddDate(0, 0, 14)}
}

func TestWindowsDaily(t *testing.T) {
	ws := Windows(cycle1(), day, 18*time.Hour)
	// Mon 00:00–18:00, then 18:00 to 18:00 each day, then Sun 18:00 to the end.
	if len(ws) != 15 {
		t.Fatalf("%d windows, want 15", len(ws))
	}
	if !ws[0].End.Equal(monday.Add(18*time.Hour)) || !ws[1].End.Equal(monday.Add(42*time.Hour)) {
		t.Errorf("first windows end %v, %v", ws[0].End, ws[1].End)
	}
	if last := ws[len(ws)-1]; !last.End.Equal(cycle1().End) || last.Kind != flow.KindCycle || last.Number != 1 {
		t.Errorf("last window %+v: it ends with the period", last)
	}
	for i := 1; i < len(ws); i++ {
		if !ws[i].Start.Equal(ws[i-1].End) {
			t.Fatalf("a gap or an overlap at %d", i)
		}
	}
}

func TestWindowsWeekly(t *testing.T) {
	ws := Windows(cycle1(), 7*day, 18*time.Hour)
	// Mon → Sun 18:00, Sun 18:00 → next Sun 18:00, then the last hours.
	if len(ws) != 3 || !ws[0].End.Equal(monday.AddDate(0, 0, 6).Add(18*time.Hour)) {
		t.Fatalf("%+v", ws)
	}
	// At midnight the week ends exactly with the period.
	if ws := Windows(cycle1(), 7*day, 0); len(ws) != 2 || !ws[1].End.Equal(cycle1().End) {
		t.Fatalf("midnight: %+v", ws)
	}
}

// Two-day stretches over a 7-day cooldown: the last is cut, never spilling
// into the next cycle.
func TestWindowsCutAtThePeriod(t *testing.T) {
	cool := flow.Period{Kind: flow.KindCooldown, Number: 1, Start: monday, End: monday.AddDate(0, 0, 7)}
	ws := Windows(cool, 2*day, 0)
	if len(ws) != 4 || !ws[3].End.Equal(cool.End) || ws[3].End.Sub(ws[3].Start) != day {
		t.Fatalf("%+v", ws)
	}
}

func TestDue(t *testing.T) {
	periods := flow.Cycles(monday, 1, 1, monday.AddDate(0, 0, 9).Add(20*time.Hour), 2)
	now := monday.AddDate(0, 0, 9).Add(20 * time.Hour) // Wed of the cooldown, 20:00
	at := 18 * time.Hour

	// Nothing done: only the newest ended window (Wed's).
	got := Due(periods, day, at, time.Time{}, now)
	if len(got) != 1 || got[0].Kind != flow.KindCooldown || !got[0].End.Equal(monday.AddDate(0, 0, 9).Add(at)) {
		t.Fatalf("first run: %+v", got)
	}

	// Done up to Friday 18:00 of the cycle: Sat, Sun and the cycle's tail, then
	// Mon, Tue and Wed of the cooldown. The server was down; nothing is lost.
	fri := monday.AddDate(0, 0, 4).Add(at)
	got = Due(periods, day, at, fri, now)
	if len(got) != 6 || got[2].Kind != flow.KindCycle || !got[2].End.Equal(monday.AddDate(0, 0, 7)) || got[3].Kind != flow.KindCooldown {
		t.Fatalf("after downtime: %+v", got)
	}

	// A manual wrap-up ended mid-window: the next window starts there.
	mid := monday.AddDate(0, 0, 9).Add(12 * time.Hour)
	got = Due(periods, day, at, mid, now)
	if len(got) != 1 || !got[0].Start.Equal(mid) {
		t.Fatalf("after a manual wrap-up: %+v", got)
	}

	// Everything done.
	if got := Due(periods, day, at, now, now); len(got) != 0 {
		t.Fatalf("all done: %+v", got)
	}
}

func TestUpto(t *testing.T) {
	now := monday.AddDate(0, 0, 9).Add(20 * time.Hour)
	periods := flow.Cycles(monday, 1, 1, now, 2)
	w := Upto(periods, time.Time{}, now)
	if w == nil || w.Kind != flow.KindCooldown || !w.Start.Equal(monday.AddDate(0, 0, 7)) || !w.End.Equal(now) {
		t.Fatalf("%+v", w)
	}
	if Upto(periods, now, now) != nil {
		t.Fatal("nothing left to cover")
	}
}
