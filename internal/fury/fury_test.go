package fury

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 10, 22, 15, 0, 0, 0, time.UTC)

func rules(t *testing.T, f Facts, want int, wantRules ...string) Verdict {
	t.Helper()
	v := Evaluate(f, Defaults(), now)
	if v.Level.Level != want {
		t.Fatalf("level %d, want %d (%+v)", v.Level.Level, want, v.Reasons)
	}
	if len(v.Reasons) != len(wantRules) {
		t.Fatalf("reasons %+v, want %v", v.Reasons, wantRules)
	}
	for i, r := range wantRules {
		if v.Reasons[i].Rule != r {
			t.Fatalf("reason %d = %s, want %s", i, v.Reasons[i].Rule, r)
		}
	}
	return v
}

func thread(o func(*Facts)) Facts {
	f := Facts{Kind: Thread, Priority: "P1", People: 1, Lifecycle: "hot"}
	o(&f)
	return f
}

func TestZenByDefault(t *testing.T) {
	v := rules(t, thread(func(*Facts) {}), Zen)
	if v.Name != "Zen" || v.Color != "green" || v.Blink {
		t.Fatalf("%+v", v.Level)
	}
}

// R2: falls due at the end of its day. The same day it is not overdue; the
// next day it is, and at 8 days (more than 7) it is unleashed.
func TestOverdue(t *testing.T) {
	rules(t, thread(func(f *Facts) { f.Due = "2026-10-22" }), Zen)
	v := rules(t, thread(func(f *Facts) { f.Due = "2026-10-21" }), Furiosa, "overdue")
	if v.Reasons[0].Text != "overdue by 1 day · P1" {
		t.Fatalf("%q", v.Reasons[0].Text)
	}
	// In Spanish, word for word what it said before the catalogue.
	v = rules(t, thread(func(f *Facts) { f.Due = "2026-10-21"; f.Lang = "es" }), Furiosa, "overdue")
	if v.Reasons[0].Text != "vencida hace 1 día · P1" {
		t.Fatalf("%q", v.Reasons[0].Text)
	}
	if n := v.In("es").Name; n != "Furiosa" {
		t.Fatalf("%q", n)
	}
	rules(t, thread(func(f *Facts) { f.Due = "2026-10-15" }), Furiosa, "overdue") // 7 days: not yet
	v = rules(t, thread(func(f *Facts) { f.Due = "2026-10-14" }), Desatada, "overdue")
	if !v.Blink || v.Color != "red" {
		t.Fatalf("unleashed blinks red: %+v", v.Level)
	}
	// A date with a time, as the database stores it, reads the same.
	rules(t, thread(func(f *Facts) { f.Due = "2026-10-21 00:00:00.000Z" }), Furiosa, "overdue")
}

func TestOnlyHighPriority(t *testing.T) {
	for _, p := range []string{"P3", "P4", ""} {
		rules(t, thread(func(f *Facts) { f.Priority = p; f.Due = "2026-01-01"; f.People = 0; f.Lifecycle = "dormant" }), Zen)
	}
	rules(t, thread(func(f *Facts) { f.Priority = "P2"; f.Due = "2026-10-20" }), Furiosa, "overdue")
}

func TestDoneHasNoFury(t *testing.T) {
	rules(t, thread(func(f *Facts) { f.Done = true; f.Due = "2026-01-01"; f.People = 0 }), Zen)
}

func TestForgottenAndOwnerless(t *testing.T) {
	rules(t, thread(func(f *Facts) { f.Lifecycle = "dormant" }), Irritada, "forgotten")
	v := rules(t, Facts{Kind: Bubble, Priority: "P2", Lifecycle: "rip"}, Furiosa, "forgotten", "ownerless")
	if v.Reasons[1].Text != "no owners · P2" {
		t.Fatalf("%q", v.Reasons[1].Text)
	}
	v = rules(t, thread(func(f *Facts) { f.People = 0 }), Irritada, "ownerless")
	if v.Reasons[0].Text != "no assignees · P1" {
		t.Fatalf("%q", v.Reasons[0].Text)
	}
}

func inflated(k int) Facts {
	return Facts{Kind: Bubble, Priority: "P4", People: 1, Lifecycle: "hot",
		Threads: 8 * k, Words: 6000 * k, ActiveDays: 10 * k, Created: now.Add(-time.Duration(21*k) * 24 * time.Hour)}
}

// R1 asks for ALL thresholds; with double all of them, it rises. Without high
// priority too: inflated is inflated.
func TestInflated(t *testing.T) {
	v := rules(t, inflated(1), Irritada, "inflated")
	if !strings.HasPrefix(v.Reasons[0].Text, "inflated: 8 threads · 6000 words · 10 days active · 21 days open") {
		t.Fatalf("%q", v.Reasons[0].Text)
	}
	f0 := inflated(1)
	f0.Lang = "es"
	if v := Evaluate(f0, Defaults(), now); !strings.HasPrefix(v.Reasons[0].Text, "inflada: 8 hilos · 6000 palabras · 10 días activos · 21 días abierta") {
		t.Fatalf("%q", v.Reasons[0].Text)
	}
	rules(t, inflated(2), Furiosa, "inflated")
	f := inflated(2)
	f.Words = 11999 // short of double the words
	rules(t, f, Irritada, "inflated")
	f = inflated(1)
	f.ActiveDays = 9
	rules(t, f, Zen)
	f = inflated(1)
	f.Kind = Thread // a thread does not inflate
	rules(t, f, Zen)
}

func TestRulesCanBeOff(t *testing.T) {
	r := Defaults()
	r.Overdue.On = false
	if v := Evaluate(thread(func(f *Facts) { f.Due = "2026-01-01" }), r, now); v.Level.Level != Zen {
		t.Fatalf("a disabled rule does not fire: %+v", v)
	}
}

// The maximum of the causes, with all of them: the gravest first.
func TestMaxOfCauses(t *testing.T) {
	rules(t, thread(func(f *Facts) { f.Due = "2026-10-01"; f.People = 0; f.Lifecycle = "dormant" }),
		Desatada, "overdue", "forgotten", "ownerless")
}

func TestMergeBubbleWithThreads(t *testing.T) {
	own := Evaluate(Facts{Kind: Bubble, Priority: "P1", Lifecycle: "hot"}, Defaults(), now) // no owners: 1
	hot := Evaluate(thread(func(f *Facts) { f.Due = "2026-10-01" }), Defaults(), now)       // overdue: 3
	v := Merge(own, []Verdict{hot}, []string{"t1"}, []string{"Pagos"})
	if v.Level.Level != Desatada || v.Reasons[0].ThreadName != "Pagos" || v.Reasons[1].Rule != "ownerless" || v.Reasons[1].Thread != "" {
		t.Fatalf("%+v", v)
	}
}

func TestValidate(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Fatal(err)
	}
	r := Defaults()
	r.Overdue.LateLevel = 4
	if r.Validate() == nil {
		t.Fatal("nivel 4 aceptado")
	}
	r = Defaults()
	r.Inflated.Words = 0
	if r.Validate() == nil {
		t.Fatal("umbral 0 aceptado")
	}
}

// Late in the cycle: planned, high priority, not started, in the last days.
func TestLateInCycle(t *testing.T) {
	late := func(o func(*Facts)) Facts {
		return thread(func(f *Facts) {
			f.Period, f.InPlan, f.Group, f.DaysLeft = InCycle, true, "unstarted", 3
			o(f)
		})
	}
	v := rules(t, late(func(*Facts) {}), Irritada, "late_in_cycle")
	if !strings.Contains(v.Reasons[0].Text, "3 days left") {
		t.Errorf("reason: %q", v.Reasons[0].Text)
	}
	rules(t, late(func(f *Facts) { f.Group = "backlog" }), Irritada, "late_in_cycle")
	rules(t, late(func(f *Facts) { f.DaysLeft = 8 }), Zen)        // not the last week yet
	rules(t, late(func(f *Facts) { f.Group = "started" }), Zen)   // somebody is on it
	rules(t, late(func(f *Facts) { f.InPlan = false }), Zen)      // not planned: not late
	rules(t, late(func(f *Facts) { f.Priority = "P3" }), Zen)     // only what matters
	rules(t, late(func(f *Facts) { f.Period = InCooldown }), Zen) // a cooldown has no clock
	rules(t, late(func(f *Facts) { f.Kind = Bubble; f.People = 1 }), Zen)
}

// The circuit breaker: cycle work still in progress in the cooldown, any
// priority.
func TestCooldownSpill(t *testing.T) {
	spill := func(o func(*Facts)) Facts {
		return thread(func(f *Facts) {
			f.Period, f.InPlan, f.Group, f.Priority = InCooldown, true, "started", "P4"
			o(f)
		})
	}
	rules(t, spill(func(*Facts) {}), Irritada, "cooldown_spill")
	rules(t, spill(func(f *Facts) { f.Group = "review" }), Irritada, "cooldown_spill")
	rules(t, spill(func(f *Facts) { f.Group = "unstarted" }), Zen) // not touched: it just waits
	rules(t, spill(func(f *Facts) { f.InPlan = false }), Zen)      // cooldown work is free
	rules(t, spill(func(f *Facts) { f.Period = InCycle }), Zen)
	rules(t, spill(func(f *Facts) { f.Done = true }), Zen)

	r := Defaults()
	r.Spill.On = false
	if v := Evaluate(spill(func(*Facts) {}), r, now); v.Level.Level != Zen {
		t.Fatalf("a disabled rule does not fire: %+v", v)
	}
}

func TestValidateCycleRules(t *testing.T) {
	r := Defaults()
	r.Late.LastDays = 0
	if r.Validate() == nil {
		t.Fatal("0 last days accepted")
	}
	r = Defaults()
	r.Spill.Level = -1
	if r.Validate() == nil {
		t.Fatal("level -1 accepted")
	}
}
