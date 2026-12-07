package bubble_test

import (
	"slices"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// The checkout's days, in the person's zone: today once its time has come,
// the last working day the next morning, never a weekend, a holiday or a
// day said "not today".
func TestCheckoutRules(t *testing.T) {
	mx, _ := time.LoadLocation("America/Mexico_City")
	r := bubble.CheckoutRules{Time: "18:30", Loc: mx,
		Days: map[time.Weekday]bool{time.Monday: true, time.Tuesday: true, time.Wednesday: true, time.Thursday: true, time.Friday: true},
		Off:  map[string]bool{"2026-12-25": true}}
	at := func(s string) time.Time { v, _ := time.ParseInLocation("2006-01-02 15:04", s, mx); return v }
	none := func(string) bool { return false }
	for _, c := range []struct {
		name, now string
		done      []string
		due       []string
		next      string
	}{
		{"before the checkout: only the day before", "2026-12-04 17:00", nil, []string{"2026-12-03"}, "2026-12-04 18:30"},
		{"after it: the day before and today", "2026-12-04 19:00", nil, []string{"2026-12-03", "2026-12-04"}, "2026-12-07 18:30"},
		{"what is collected is not due", "2026-12-04 19:00", []string{"2026-12-03"}, []string{"2026-12-04"}, "2026-12-07 18:30"},
		{"Monday morning catches up Friday", "2026-12-07 09:00", nil, []string{"2026-12-04"}, "2026-12-07 18:30"},
		{"a weekend owes nothing of its own", "2026-12-05 20:00", []string{"2026-12-04"}, []string{}, "2026-12-07 18:30"},
		{"a holiday is skipped, backwards and forwards", "2026-12-26 10:00", nil, []string{"2026-12-24"}, "2026-12-28 18:30"},
	} {
		done := func(d string) bool { return slices.Contains(c.done, d) }
		if c.done == nil {
			done = none
		}
		if got := r.Due(at(c.now), done); !slices.Equal(got, c.due) {
			t.Errorf("%s: due %v, want %v", c.name, got, c.due)
		}
		if got := r.Next(at(c.now)); !got.Equal(at(c.next)) {
			t.Errorf("%s: next %v, want %s", c.name, got, c.next)
		}
	}
	// "Not today": today is off, and not caught up tomorrow either.
	r.Off["2026-12-04"] = true
	if got := r.Due(at("2026-12-04 19:00"), none); !slices.Equal(got, []string{"2026-12-03"}) {
		t.Errorf("not today: due %v", got)
	}
	if got := r.Due(at("2026-12-07 09:00"), none); !slices.Equal(got, []string{"2026-12-03"}) {
		t.Errorf("not today, next working morning: the last working day is Thursday: due %v", got)
	}
	// No time: nothing, ever.
	r.Time = ""
	if got, next := r.Due(at("2026-12-04 19:00"), none), r.Next(at("2026-12-04 19:00")); len(got) != 0 || !next.IsZero() {
		t.Errorf("no time: due %v next %v", got, next)
	}
}

// A person's checkout: the team's time unless their own, their zone, their
// "not today"; a machine's part in a Report makes its day collected. Setting
// it warms nothing.
func TestCheckout(t *testing.T) {
	w := newWorld(t)
	tm, err := w.app.FindRecordById("teams", w.ws.GetString("team"))
	if err != nil {
		t.Fatal(err)
	}
	tm.Set("checkout_time", "18:30")
	tm.Set("holidays", []string{"2026-12-25"})
	if err := w.app.Save(tm); err != nil {
		t.Fatal(err)
	}
	// Only the teams one is a member of count (a global lead's implicit ones do not).
	members, _ := w.app.FindCollectionByNameOrId("team_members")
	row := core.NewRecord(members)
	row.Set("team", tm.Id)
	row.Set("user", w.person.Id)
	row.Set("role", "member")
	if err := w.app.Save(row); err != nil {
		t.Fatal(err)
	}
	events := eventCount(t, w.app)
	mx, _ := time.LoadLocation("America/Mexico_City")
	now := time.Date(2026, 12, 4, 19, 0, 0, 0, mx) // a Friday, after the checkout

	c, err := bubble.CheckoutFor(w.app, w.person, "laptop", "America/Mexico_City", now)
	if err != nil {
		t.Fatal(err)
	}
	if c.Time != "18:30" || c.From != "team" || c.TZ != "America/Mexico_City" || c.TZSet || c.Today != "2026-12-04" ||
		!slices.Equal(c.Due, []string{"2026-12-03", "2026-12-04"}) || c.NextAt != "2026-12-08T00:30:00Z" {
		t.Errorf("team's checkout: %+v", c)
	}

	// The laptop sent its part for yesterday: that day is done for it, not for the desktop.
	reports, _ := w.app.FindCollectionByNameOrId("reports")
	rep := core.NewRecord(reports)
	rep.Set("person", w.person.Id)
	rep.Set("day", "2026-12-03")
	rep.Set("status", "waiting")
	rep.Set("parts", []map[string]string{{"host": "laptop"}})
	if err := w.app.Save(rep); err != nil {
		t.Fatal(err)
	}
	if c, _ := bubble.CheckoutFor(w.app, w.person, "laptop", "America/Mexico_City", now); !slices.Equal(c.Due, []string{"2026-12-04"}) {
		t.Errorf("laptop after its part: %v", c.Due)
	}
	if c, _ := bubble.CheckoutFor(w.app, w.person, "desktop", "America/Mexico_City", now); !slices.Equal(c.Due, []string{"2026-12-03", "2026-12-04"}) {
		t.Errorf("desktop: %v", c.Due)
	}

	own, zone, skip := "20:00", "America/Mexico_City", true
	c, err = bubble.SetCheckout(w.app, w.person, bubble.CheckoutChange{Time: &own, TZ: &zone, NotToday: &skip}, now)
	if err != nil {
		t.Fatal(err)
	}
	if c.Time != "20:00" || c.From != "you" || !c.TZSet || !c.NotToday {
		t.Errorf("after setting: %+v", c)
	}
	if c, _ := bubble.CheckoutFor(w.app, w.person, "desktop", "", now); !slices.Equal(c.Due, []string{"2026-12-03"}) {
		t.Errorf("not today: %v", c.Due)
	}
	bad := "7pm"
	if _, err := bubble.SetCheckout(w.app, w.person, bubble.CheckoutChange{Time: &bad}, now); err == nil {
		t.Error("7pm was taken as a time")
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("the checkout logged %d events", n-events)
	}
}
