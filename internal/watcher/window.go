// Package watcher is the Watcher: an AI that wakes on a schedule, wraps up
// what each team did in a window of time, and from that writes a factor for
// each person's fury, a summary for leads and a message for each member.
//
// Two steps, as WATCHER-PLAN.md lays out: the wrapper (one call per team) and
// the personalization (per team, then per person). Everything it reads is
// gathered by code first; a team with nothing new in its window costs no
// call. It never warms heat, never changes priority and never writes to a
// thread: it only writes its own reports.
package watcher

import (
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
)

// Window is one stretch of a team's work, wrapped up once: [Start, End),
// always inside one period (a cycle or a cooldown), so a wrap-up never mixes
// building with cooling down.
type Window struct {
	Start  time.Time
	End    time.Time
	Kind   string // flow.KindCycle or flow.KindCooldown
	Number int    // the cycle's number; a cooldown carries its cycle's
}

const day = 24 * time.Hour

// Windows tiles a period in stretches of `every`, each wrapped up at `at`
// (time of day, UTC) on its last day: every day at 18:00, or every week on
// its seventh day at 18:00, counted from the period's start. The last one is
// cut at the period's end. `at` of 0 means the end of the day.
func Windows(p flow.Period, every, at time.Duration) []Window {
	if every < day {
		every = day
	}
	if at <= 0 || at > day {
		at = day
	}
	out := []Window{}
	start := p.Start
	for k := 1; ; k++ {
		end := p.Start.Add(time.Duration(k)*every - day + at)
		if !end.Before(p.End) {
			end = p.End
		}
		if end.After(start) {
			out = append(out, Window{Start: start, End: end, Kind: p.Kind, Number: p.Number})
		}
		if !end.Before(p.End) {
			return out
		}
		start = end
	}
}

// Due are the windows to wrap up at `now`, oldest first: those that have
// ended and that the last wrap-up (`done`, where it ended) has not covered.
// Downtime does not lose work: every window since `done` comes back. A
// window a manual wrap-up started into begins where that one ended.
//
// With nothing done yet, only the newest ended window: the Watcher starts
// from today, not from history. `periods` are flow.Cycles' (newest first);
// nothing older than them comes back.
func Due(periods []flow.Period, every, at time.Duration, done, now time.Time) []Window {
	ended := []Window{}
	for i := len(periods) - 1; i >= 0; i-- {
		for _, w := range Windows(periods[i], every, at) {
			if !w.End.After(now) {
				ended = append(ended, w)
			}
		}
	}
	if len(ended) == 0 {
		return nil
	}
	if done.IsZero() {
		return ended[len(ended)-1:]
	}
	out := []Window{}
	for _, w := range ended {
		if !w.End.After(done) {
			continue
		}
		if w.Start.Before(done) {
			w.Start = done
		}
		out = append(out, w)
	}
	return out
}

// Upto is the window a manual wrap-up covers at `now`: from where the last
// one ended (or the period's start, if that is later) up to now. Nil when
// there is nothing to cover.
func Upto(periods []flow.Period, done, now time.Time) *Window {
	for _, p := range periods {
		if now.Before(p.Start) || !now.Before(p.End) {
			continue
		}
		start := p.Start
		if done.After(start) {
			start = done
		}
		if !now.After(start) {
			return nil
		}
		return &Window{Start: start, End: now, Kind: p.Kind, Number: p.Number}
	}
	return nil
}
