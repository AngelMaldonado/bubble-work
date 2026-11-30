package bubble

import (
	"time"

	"github.com/pocketbase/pocketbase/core"
)

// Fade is how present a Dump item is, derived from `now` and never stored.
// The Dump is not a backlog: what nobody repeats fades.
//
//   - fresh: within one cycle (building + cooldown) of its last sign of life —
//     its capture, or the newest repeat of it.
//   - faint: within two cycles; or older, while its theme is pinned, its theme
//     got something new this cycle, or it is in a pitch.
//   - archived: the rest, and what already became work. Still searchable.
const (
	FadeFresh    = "fresh"
	FadeFaint    = "faint"
	FadeArchived = "archived"
)

// bucketCycle is the global bucket's cycle: Shape Up's six plus two.
const bucketCycle = 8 * 7 * 24 * time.Hour

// fader answers Fade for many items, reading what they share once.
type fader struct {
	app       core.App
	now       time.Time
	cycles    map[string]time.Duration
	themes    map[string]*core.Record
	themeLast map[string]time.Time
	repeats   map[string]time.Time
	counts    map[string]int
	pitched   map[string]bool
}

func newFader(app core.App, now time.Time) *fader {
	f := &fader{app: app, now: now, cycles: map[string]time.Duration{}, themes: map[string]*core.Record{},
		themeLast: map[string]time.Time{}, repeats: map[string]time.Time{}, counts: map[string]int{}, pitched: map[string]bool{}}
	type row struct {
		Signal  string `db:"signal"`
		Created string `db:"created"`
		Theme   string `db:"theme"`
	}
	rows := []row{}
	_ = app.DB().NewQuery("SELECT signal, created, theme FROM dump_items WHERE signal != '' OR theme != ''").All(&rows)
	for _, r := range rows {
		at, _ := time.Parse("2006-01-02 15:04:05.000Z", r.Created)
		if r.Signal != "" {
			f.counts[r.Signal]++
			if at.After(f.repeats[r.Signal]) {
				f.repeats[r.Signal] = at
			}
		}
		if r.Theme != "" && at.After(f.themeLast[r.Theme]) {
			f.themeLast[r.Theme] = at
		}
	}
	if ps, err := app.FindRecordsByFilter("pitches", "status != 'bet'", "", 0, 0); err == nil {
		for _, p := range ps {
			for _, id := range p.GetStringSlice("ideas") {
				f.pitched[id] = true
			}
		}
	}
	return f
}

func (f *fader) cycle(team string) time.Duration {
	if team == "" {
		return bucketCycle
	}
	if d, ok := f.cycles[team]; ok {
		return d
	}
	d := bucketCycle
	if t, err := f.app.FindRecordById("teams", team); err == nil && t.GetInt("cycle_weeks") > 0 {
		d = time.Duration(t.GetInt("cycle_weeks")+t.GetInt("cooldown_weeks")) * 7 * 24 * time.Hour
	}
	f.cycles[team] = d
	return d
}

func (f *fader) theme(id string) *core.Record {
	if id == "" {
		return nil
	}
	if t, ok := f.themes[id]; ok {
		return t
	}
	t, _ := f.app.FindRecordById("dump_themes", id)
	f.themes[id] = t
	return t
}

// fade is an item's.
func (f *fader) fade(r *core.Record) string {
	if r.GetString("thread") != "" || r.GetString("bubble") != "" {
		return FadeArchived
	}
	last := r.GetDateTime("created").Time()
	if at := f.repeats[r.Id]; at.After(last) {
		last = at
	}
	l := f.cycle(r.GetString("team"))
	age := f.now.Sub(last)
	switch {
	case age < l:
		return FadeFresh
	case age < 2*l:
		return FadeFaint
	}
	if f.pitched[r.Id] {
		return FadeFaint
	}
	if t := f.theme(r.GetString("theme")); t != nil {
		if t.GetBool("pinned") || f.now.Sub(f.themeLast[t.Id]) < l {
			return FadeFaint
		}
	}
	return FadeArchived
}
