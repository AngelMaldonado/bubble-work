// Package fury is the "AI fury": a third, derived signal that something is
// wrong with a thread or a bubble.
//
// Separate from heat and priority, and without touching them: heat says
// whether reality changes, priority how much it matters, and fury that
// something important is breaking (overdue, inflated, forgotten, ownerless). It
// does not move the buoyancy order; it is a warning on top.
//
// It is computed, never stored or set by hand: it goes out by itself when the
// problem is fixed. A subject takes the level of its gravest rule and says
// which rules fired. `now` is a parameter, as in `internal/heat`: tests fix the
// clock.
//
// The rules are a fixed catalogue with knobs (thresholds and level), edited by
// the global lead. Two of them read the team's cycle, as in Shape Up: work
// planned for the cycle and not started in its last days, and cycle work still
// in progress once the cooldown begins (the circuit breaker). Rejected: free
// formulas (easy to write wrong) and rules evaluated by an LLM (expensive and
// not repeatable). The rules stay deterministic; the Watcher
// (internal/watcher) adds its judgement on top, per person and outside this
// package: a stored factor of −1 or +1 on their light, with its reason and the
// threads that show it (internal/bubble/watchfactor.go). Thread #6 of Bubbles.
package fury

import (
	"fmt"
	"strings"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Levels. The office traffic light paints them green, yellow, red and blinking
// red.
const (
	Zen      = 0
	Irritada = 1
	Furiosa  = 2
	Desatada = 3
)

// Level describes a level as the UI draws it and a traffic light shows it.
type Level struct {
	Level int    `json:"level"`
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
	Color string `json:"color"`
	Blink bool   `json:"blink"`
}

// Levels, from 0 to 3. Names are English source; In renders them.
var Levels = []Level{
	{Zen, "Zen", "😌", "green", false},
	{Irritada, "Irritated", "😤", "yellow", false},
	{Furiosa, "Furious", "😡", "red", false},
	{Desatada, "Unleashed", "🔥", "red", true},
}

// In is the level with its name in a language.
func (l Level) In(lang string) Level {
	l.Name = i18n.T(lang, l.Name)
	return l
}

// LevelsIn are the levels with their names in a language.
func LevelsIn(lang string) []Level {
	out := make([]Level, len(Levels))
	for i, l := range Levels {
		out[i] = l.In(lang)
	}
	return out
}

// In is the verdict with its level named in a language. Its reasons are
// written in the language of the Facts they came from.
func (v Verdict) In(lang string) Verdict {
	v.Level = v.Level.In(lang)
	return v
}

// Reason is a rule that fired. In a bubble, those of its threads carry which
// thread they come from.
type Reason struct {
	Rule       string `json:"rule"`
	Level      int    `json:"level"`
	Text       string `json:"text"`
	Thread     string `json:"thread,omitempty"`
	ThreadName string `json:"thread_name,omitempty"`
}

// Verdict is a subject's fury: the level of its gravest rule, and all those
// that fired, from gravest to least.
type Verdict struct {
	Level
	Reasons []Reason `json:"reasons"`
}

// Kind of a subject.
const (
	Thread = "thread"
	Bubble = "bubble"
)

// Facts is what the rules look at in a subject. Whoever knows how to read the
// database builds it; this package does not touch it.
type Facts struct {
	Kind     string
	Priority string // P1…P4; in a bubble, the one derived from impact × urgency
	Due      string // YYYY-MM-DD, or empty
	Done     bool   // completed thread or closed bubble: no fury
	// Accountable people: a thread's assignees, a bubble's owners.
	People int
	// The heat band: hot, dormant, rip or closed.
	Lifecycle string
	// Bubbles only: all their threads (closed ones too, because it measures
	// what has been worked), the words of all of them, the distinct days with
	// evidence in them, and when it was born.
	Threads    int
	Words      int
	ActiveDays int
	Created    time.Time
	// Threads only: the state group (backlog, unstarted, started, review…),
	// and the team's cycle. `Period` is the kind of period `now` falls in
	// (cycle or cooldown; empty when unknown). `InPlan`: the thread was in the
	// plan of the current cycle or, in a cooldown, of the cycle it follows.
	// `DaysLeft`: whole days until the current cycle ends, in a cycle.
	Group    string
	Period   string
	InPlan   bool
	DaysLeft int
	// Lang is the language the reasons are written in; empty is English.
	Lang string
}

// Period kinds, as internal/flow names them.
const (
	InCycle    = "cycle"
	InCooldown = "cooldown"
)

// Rules is the catalogue. Each rule is switched on or off, and says which
// level it produces.
type Rules struct {
	Inflated  InflatedRule  `json:"inflated"`
	Overdue   OverdueRule   `json:"overdue"`
	Forgotten ForgottenRule `json:"forgotten"`
	Ownerless OwnerlessRule `json:"ownerless"`
	Late      LateRule      `json:"late_in_cycle"`
	Spill     SpillRule     `json:"cooldown_spill"`
}

// LateRule (R6): high priority, in the cycle's plan, and not started with
// `LastDays` days or fewer left in the cycle.
type LateRule struct {
	On       bool `json:"on"`
	LastDays int  `json:"last_days"`
	Level    int  `json:"level"`
}

// SpillRule (R7): the circuit breaker. In a cooldown, work from the cycle's
// plan still in progress: the cycle ended and the work did not. Any priority:
// what counts is that it was planned.
type SpillRule struct {
	On    bool `json:"on"`
	Level int  `json:"level"`
}

// InflatedRule (R1): an open bubble with a lot of work and unfinished. It has
// to pass ALL thresholds; with double each, it rises to `DoubleLevel`.
type InflatedRule struct {
	On          bool `json:"on"`
	Threads     int  `json:"threads"`
	Words       int  `json:"words"`
	ActiveDays  int  `json:"active_days"`
	AgeDays     int  `json:"age_days"`
	Level       int  `json:"level"`
	DoubleLevel int  `json:"double_level"`
}

// OverdueRule (R2): high priority past its due date. More than `LateDays`
// days late, it rises to `LateLevel`.
type OverdueRule struct {
	On        bool `json:"on"`
	Level     int  `json:"level"`
	LateDays  int  `json:"late_days"`
	LateLevel int  `json:"late_level"`
}

// ForgottenRule (R4): high priority and heat says nobody touches it.
type ForgottenRule struct {
	On           bool `json:"on"`
	DormantLevel int  `json:"dormant_level"`
	RipLevel     int  `json:"rip_level"`
}

// OwnerlessRule (R5): high priority with nobody accountable.
type OwnerlessRule struct {
	On    bool `json:"on"`
	Level int  `json:"level"`
}

// Defaults are the values agreed with Angel on Oct 22.
func Defaults() Rules {
	return Rules{
		Inflated:  InflatedRule{On: true, Threads: 8, Words: 6000, ActiveDays: 10, AgeDays: 21, Level: Irritada, DoubleLevel: Furiosa},
		Overdue:   OverdueRule{On: true, Level: Furiosa, LateDays: 7, LateLevel: Desatada},
		Forgotten: ForgottenRule{On: true, DormantLevel: Irritada, RipLevel: Furiosa},
		Ownerless: OwnerlessRule{On: true, Level: Irritada},
		Late:      LateRule{On: true, LastDays: 7, Level: Irritada},
		Spill:     SpillRule{On: true, Level: Irritada},
	}
}

// Validate refuses what makes no sense: levels outside 0–3, negative or zero
// thresholds (a rule that fires on everything warns of nothing). Each message
// is whole, so it translates whole.
func (r Rules) Validate() error {
	lv := func(v int, msg string) error {
		if v < Zen || v > Desatada {
			return i18n.Errorf(msg, v)
		}
		return nil
	}
	pos := func(v int, msg string) error {
		if v < 1 {
			return i18n.Errorf(msg)
		}
		return nil
	}
	for _, err := range []error{
		lv(r.Inflated.Level, "inflated bubble: the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		lv(r.Inflated.DoubleLevel, "inflated bubble (double): the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		pos(r.Inflated.Threads, "threads of the inflated bubble: the threshold has to be at least 1"),
		pos(r.Inflated.Words, "words of the inflated bubble: the threshold has to be at least 1"),
		pos(r.Inflated.ActiveDays, "active days of the inflated bubble: the threshold has to be at least 1"),
		pos(r.Inflated.AgeDays, "age of the inflated bubble: the threshold has to be at least 1"),
		lv(r.Overdue.Level, "overdue: the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		lv(r.Overdue.LateLevel, "long overdue: the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		pos(r.Overdue.LateDays, "days late: the threshold has to be at least 1"),
		lv(r.Forgotten.DormantLevel, "forgotten (dormant): the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		lv(r.Forgotten.RipLevel, "forgotten (rip): the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		lv(r.Ownerless.Level, "ownerless: the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		lv(r.Late.Level, "late in the cycle: the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
		pos(r.Late.LastDays, "last days of the cycle: the threshold has to be at least 1"),
		lv(r.Spill.Level, "cooldown spill: the level goes from 0 (Zen) to 3 (Unleashed), not %d"),
	} {
		if err != nil {
			return err
		}
	}
	return nil
}

// notStarted: planned or waiting, nobody on it yet.
func notStarted(group string) bool { return group == "backlog" || group == "unstarted" }

// inProgress: being worked or in review.
func inProgress(group string) bool { return group == "started" || group == "review" }

// High: P1 or P2. The same in threads and bubbles.
func High(priority string) bool { return priority == "P1" || priority == "P2" }

// Evaluate is a subject's fury at `now`, its reasons written in `f.Lang`.
func Evaluate(f Facts, r Rules, now time.Time) Verdict {
	v := Verdict{Level: Levels[Zen], Reasons: []Reason{}}
	if f.Done {
		return v
	}
	add := func(rule string, level int, text string) {
		if level > Zen {
			v.Reasons = append(v.Reasons, Reason{Rule: rule, Level: level, Text: text})
		}
	}
	high := High(f.Priority)
	lang := f.Lang

	if r.Overdue.On && high && f.Due != "" {
		if late := daysLate(f.Due, now); late > 0 {
			lvl := r.Overdue.Level
			if late > r.Overdue.LateDays {
				lvl = max(lvl, r.Overdue.LateLevel)
			}
			add("overdue", lvl, i18n.Sprintf(lang, "overdue by %s · %s", days(lang, late), f.Priority))
		}
	}
	if r.Forgotten.On && high {
		switch f.Lifecycle {
		case "dormant":
			add("forgotten", r.Forgotten.DormantLevel, i18n.Sprintf(lang, "forgotten: nobody touches it · %s", f.Priority))
		case "rip":
			add("forgotten", r.Forgotten.RipLevel, i18n.Sprintf(lang, "forgotten and nobody accountable · %s", f.Priority))
		}
	}
	if r.Ownerless.On && high && f.People == 0 {
		who := i18n.Sprintf(lang, "no assignees · %s", f.Priority)
		if f.Kind == Bubble {
			who = i18n.Sprintf(lang, "no owners · %s", f.Priority)
		}
		add("ownerless", r.Ownerless.Level, who)
	}
	if r.Late.On && high && f.Kind == Thread && f.Period == InCycle && f.InPlan &&
		notStarted(f.Group) && f.DaysLeft > 0 && f.DaysLeft <= r.Late.LastDays {
		add("late_in_cycle", r.Late.Level, i18n.Sprintf(lang, "planned for the cycle and not started · %s left · %s",
			days(lang, f.DaysLeft), f.Priority))
	}
	if r.Spill.On && f.Kind == Thread && f.Period == InCooldown && f.InPlan && inProgress(f.Group) {
		add("cooldown_spill", r.Spill.Level, i18n.T(lang, "the cycle ended and this is still in progress: cooldown is not for cycle work"))
	}
	if r.Inflated.On && f.Kind == Bubble {
		i := r.Inflated
		age := 0
		if !f.Created.IsZero() {
			age = int(now.Sub(f.Created).Hours() / 24)
		}
		over := func(k int) bool {
			return f.Threads >= k*i.Threads && f.Words >= k*i.Words && f.ActiveDays >= k*i.ActiveDays && age >= k*i.AgeDays
		}
		if over(1) {
			lvl := i.Level
			if over(2) {
				lvl = max(lvl, i.DoubleLevel)
			}
			add("inflated", lvl, i18n.Sprintf(lang, "inflated: %s · %s · %s active · %s open",
				plural(lang, f.Threads, "1 thread", "%s threads"), plural(lang, f.Words, "1 word", "%s words"),
				days(lang, f.ActiveDays), days(lang, age)))
		}
	}
	return v.settle()
}

// Merge joins a bubble's own fury with that of its open threads: the maximum,
// with all the reasons. A thread's say which one they come from.
func Merge(own Verdict, threads []Verdict, ids, names []string) Verdict {
	out := Verdict{Reasons: append([]Reason{}, own.Reasons...)}
	for i, t := range threads {
		for _, r := range t.Reasons {
			r.Thread, r.ThreadName = ids[i], names[i]
			out.Reasons = append(out.Reasons, r)
		}
	}
	return out.settle()
}

// settle sorts the reasons from gravest to least and takes the level of the
// first.
func (v Verdict) settle() Verdict {
	rs := v.Reasons
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j].Level > rs[j-1].Level; j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
	v.Level = Levels[Zen]
	if len(rs) > 0 {
		v.Level = Levels[rs[0].Level]
	}
	v.Reasons = rs
	return v
}

// daysLate: whole days since it fell due. A due date falls due at the end of
// its day; counted in UTC (per-team zones belong to the long design, thread #3).
func daysLate(due string, now time.Time) int {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(due)[:min(10, len(strings.TrimSpace(due)))])
	if err != nil {
		return 0
	}
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	return int(today.Sub(d).Hours() / 24)
}

// plural is `one` for 1 and `many` (with the number as %s) otherwise, in a
// language.
func plural(lang string, n int, one, many string) string {
	if n == 1 {
		return i18n.T(lang, one)
	}
	return i18n.Sprintf(lang, many, thousands(n))
}

func days(lang string, n int) string { return plural(lang, n, "1 day", "%s days") }

// thousands: 6000 → "6 000", as it is written here.
func thousands(n int) string {
	s := fmt.Sprint(n)
	if n < 10000 && n > -10000 {
		return s
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}
