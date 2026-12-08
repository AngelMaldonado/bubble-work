package bubble

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The checkout: when a person's machine collects their Report by itself.
// The instance holds the time (a team's default, the person's own), the
// working days, the team's holidays and the days the person said "not today";
// `bw collect due`, on a machine whose person opted in there, asks
// `checkout_get` which days are due and collects them. The instance never
// starts anything. Everything here is derived from rows and `now`, and
// nothing warms.

var clockRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

const dayLayout = "2006-01-02"

// CheckoutRules is what decides a person's checkouts, in their time zone.
type CheckoutRules struct {
	// "18:30"; empty: no checkout, nothing is ever due.
	Time string
	Loc  *time.Location
	// Working weekdays.
	Days map[time.Weekday]bool
	// Days off: the teams' holidays and the person's "not today".
	Off map[string]bool
}

// working: a working day that is not a holiday nor skipped.
func (r CheckoutRules) working(day time.Time) bool {
	return r.Days[day.Weekday()] && !r.Off[day.Format(dayLayout)]
}

// at is the checkout on a day (any instant of it, in r.Loc).
func (r CheckoutRules) at(day time.Time) time.Time {
	t, _ := time.ParseInLocation("15:04", r.Time, r.Loc)
	y, m, d := day.Date()
	return time.Date(y, m, d, t.Hour(), t.Minute(), 0, 0, r.Loc)
}

// Next is the next checkout after now; zero when there is none.
func (r CheckoutRules) Next(now time.Time) time.Time {
	if r.Time == "" {
		return time.Time{}
	}
	day := now.In(r.Loc)
	for i := 0; i < 400; i++ {
		if r.working(day) && r.at(day).After(now) {
			return r.at(day)
		}
		day = day.AddDate(0, 0, 1)
	}
	return time.Time{}
}

// Due is the days whose collect is owed now, oldest first: the last working
// day before today (a machine asleep at its checkout collects it the next
// morning) and today once its checkout has come. `done` says a day is
// already collected.
func (r CheckoutRules) Due(now time.Time, done func(day string) bool) []string {
	out := []string{}
	if r.Time == "" {
		return out
	}
	today := now.In(r.Loc)
	prev := today.AddDate(0, 0, -1)
	for i := 0; i < 14 && !r.working(prev); i++ {
		prev = prev.AddDate(0, 0, -1)
	}
	if r.working(prev) && !done(prev.Format(dayLayout)) {
		out = append(out, prev.Format(dayLayout))
	}
	if r.working(today) && !now.Before(r.at(today)) && !done(today.Format(dayLayout)) {
		out = append(out, today.Format(dayLayout))
	}
	return out
}

// Checkout is what `checkout_get` answers.
type Checkout struct {
	// The checkout time in force; empty: none, nothing is collected by itself.
	Time string `json:"time"`
	// Where it comes from: "you" or "team".
	From string `json:"from,omitempty"`
	// The teams' default, the earliest of them.
	TeamTime string `json:"team_time,omitempty"`
	// The person's own, if set.
	Own string `json:"own_time,omitempty"`
	// The time zone it is read in, and whether the person set it.
	TZ    string `json:"tz"`
	TZSet bool   `json:"tz_set"`
	// Working weekdays, ISO: 1 Monday … 7 Sunday.
	Days []int `json:"days"`
	// Today in that zone, and whether the person said "not today".
	Today    string `json:"today"`
	NotToday bool   `json:"not_today"`
	// Today is one of the teams' holidays.
	Holiday bool `json:"holiday,omitempty"`
	// The next checkout (RFC 3339); empty with no time.
	NextAt string `json:"next_at,omitempty"`
	// With a host: the days whose Report still needs that machine's part.
	Due []string `json:"due"`
}

// DefaultCheckoutDays: Monday to Friday.
var DefaultCheckoutDays = []int{1, 2, 3, 4, 5}

func isoDays(raw string) []int {
	var days []int
	_ = json.Unmarshal([]byte(raw), &days)
	out := []int{}
	for _, d := range days {
		if d >= 1 && d <= 7 && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	sort.Ints(out)
	return out
}

func weekdays(iso []int) map[time.Weekday]bool {
	m := map[time.Weekday]bool{}
	for _, d := range iso {
		m[time.Weekday(d%7)] = true
	}
	return m
}

// checkoutRules gathers a person's rules: their teams' (those they are a
// member of: the earliest time, any team's working day, every team's
// holidays), their own time and their "not today"s, in their time zone, or
// else `tz`, or else UTC.
func checkoutRules(app core.App, person *core.Record, tz string) (CheckoutRules, Checkout, map[string]bool) {
	var c Checkout
	rows, _ := app.FindRecordsByFilter("team_members", "user = {:u}", "", 0, 0, dbx.Params{"u": person.Id})
	days := []int{}
	off := map[string]bool{}
	for _, m := range rows {
		t, err := app.FindRecordById("teams", m.GetString("team"))
		if err != nil {
			continue
		}
		if tt := t.GetString("checkout_time"); clockRe.MatchString(tt) && (c.TeamTime == "" || tt < c.TeamTime) {
			c.TeamTime = tt
		}
		td := isoDays(t.GetString("checkout_days"))
		if len(td) == 0 {
			td = DefaultCheckoutDays
		}
		for _, d := range td {
			if !slices.Contains(days, d) {
				days = append(days, d)
			}
		}
		var hs []string
		_ = json.Unmarshal([]byte(t.GetString("holidays")), &hs)
		for _, h := range hs {
			off[h] = true
		}
	}
	if len(rows) == 0 {
		days = slices.Clone(DefaultCheckoutDays)
	}
	sort.Ints(days)
	c.Days = days
	if own := person.GetString("checkout_time"); clockRe.MatchString(own) {
		c.Own, c.Time, c.From = own, own, "you"
	} else if c.TeamTime != "" {
		c.Time, c.From = c.TeamTime, "team"
	}
	c.TZ = "UTC"
	if z := person.GetString("tz"); z != "" {
		if _, err := time.LoadLocation(z); err == nil {
			c.TZ, c.TZSet = z, true
		}
	}
	if !c.TZSet && tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			c.TZ = tz
		}
	}
	loc, _ := time.LoadLocation(c.TZ)
	holidays := map[string]bool{}
	for d := range off {
		holidays[d] = true
	}
	for _, d := range skipsOf(person) {
		off[d] = true
	}
	c.Due = []string{}
	return CheckoutRules{Time: c.Time, Loc: loc, Days: weekdays(days), Off: off}, c, holidays
}

func skipsOf(person *core.Record) []string {
	var s []string
	_ = json.Unmarshal([]byte(person.GetString("checkout_skips")), &s)
	return s
}

// CheckoutFor is a person's checkout now; with a host, the days that machine
// still owes (its part is not in that day's Report, and it is not published).
func CheckoutFor(app core.App, auth *core.Record, host, tz string, now time.Time) (Checkout, error) {
	if !isPersonAuth(auth) {
		return Checkout{}, ErrNotAPerson
	}
	r, c, holidays := checkoutRules(app, auth, tz)
	today := now.In(r.Loc)
	c.Today = today.Format(dayLayout)
	c.NotToday = slices.Contains(skipsOf(auth), c.Today)
	c.Holiday = holidays[c.Today]
	if n := r.Next(now); !n.IsZero() {
		c.NextAt = n.UTC().Format(time.RFC3339)
	}
	if host = strings.TrimSpace(host); host != "" {
		c.Due = r.Due(now, func(day string) bool { return collected(app, auth.Id, day, host) })
	}
	return c, nil
}

// collected: that day's Report is published, or already has this host's part.
func collected(app core.App, person, day, host string) bool {
	rec, err := app.FindFirstRecordByFilter("reports", "person = {:p} && day = {:d}", dbx.Params{"p": person, "d": day})
	if err != nil {
		return false
	}
	if rec.GetString("status") == "published" {
		return true
	}
	var parts []struct {
		Host string `json:"host"`
	}
	_ = json.Unmarshal([]byte(rec.GetString("parts")), &parts)
	for _, p := range parts {
		if strings.EqualFold(p.Host, host) {
			return true
		}
	}
	return false
}

// CheckoutChange is what a person sets about their own checkout; nil leaves
// it as it is.
type CheckoutChange struct {
	// "19:00", or "" to follow the team's.
	Time *string `json:"time,omitempty" jsonschema:"your own checkout time, HH:MM; empty follows your team's"`
	// An IANA zone: America/Mexico_City.
	TZ *string `json:"tz,omitempty" jsonschema:"your time zone, as America/Mexico_City"`
	// true: today is skipped; false: it is not.
	NotToday *bool `json:"not_today,omitempty" jsonschema:"true skips today's collect; false undoes it"`
}

// SetCheckout changes the person's own checkout.
func SetCheckout(app core.App, auth *core.Record, in CheckoutChange, now time.Time) (Checkout, error) {
	if !isPersonAuth(auth) {
		return Checkout{}, ErrNotAPerson
	}
	if in.Time != nil {
		t := strings.TrimSpace(*in.Time)
		if t != "" && !clockRe.MatchString(t) {
			return Checkout{}, Invalid(i18n.Errorf("a checkout time is HH:MM, as 18:30"))
		}
		auth.Set("checkout_time", t)
	}
	if in.TZ != nil {
		z := strings.TrimSpace(*in.TZ)
		if _, err := time.LoadLocation(z); z != "" && err != nil {
			return Checkout{}, Invalid(i18n.Errorf("%q is not a time zone", z))
		}
		auth.Set("tz", z)
	}
	if in.NotToday != nil {
		r, _, _ := checkoutRules(app, auth, "")
		today := now.In(r.Loc).Format(dayLayout)
		cutoff := now.In(r.Loc).AddDate(0, 0, -30).Format(dayLayout)
		skips := []string{}
		for _, d := range skipsOf(auth) {
			if d != today && d >= cutoff {
				skips = append(skips, d)
			}
		}
		if *in.NotToday {
			skips = append(skips, today)
		}
		auth.Set("checkout_skips", skips)
	}
	if err := app.Save(auth); err != nil {
		return Checkout{}, err
	}
	return CheckoutFor(app, auth, "", "", now)
}

// validTeamCheckout checks a team's checkout settings before they are set.
func validTeamCheckout(t *core.Record, in CycleSettings) error {
	if in.CheckoutTime != nil {
		v := strings.TrimSpace(*in.CheckoutTime)
		if v != "" && !clockRe.MatchString(v) {
			return i18n.Errorf("a checkout time is HH:MM, as 18:30")
		}
		t.Set("checkout_time", v)
	}
	if in.CheckoutDays != nil {
		days := isoDays(mustJSON(*in.CheckoutDays))
		if len(days) != len(*in.CheckoutDays) || len(days) == 0 {
			return i18n.Errorf("working days are 1 (Monday) to 7 (Sunday), at least one")
		}
		t.Set("checkout_days", days)
	}
	if in.Holidays != nil {
		out := []string{}
		for _, h := range *in.Holidays {
			h = strings.TrimSpace(h)
			if _, err := time.Parse(dayLayout, h); err != nil {
				return i18n.Errorf("a holiday is a day: 2026-12-25, not %q", h)
			}
			if !slices.Contains(out, h) {
				out = append(out, h)
			}
		}
		if len(out) > 366 {
			return i18n.Errorf("at most %d holidays", 366)
		}
		sort.Strings(out)
		t.Set("holidays", out)
	}
	return nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

type checkoutIn struct {
	Host string `json:"host,omitempty" jsonschema:"this machine's name: with it, the days it still has to collect"`
	TZ   string `json:"tz,omitempty" jsonschema:"this machine's time zone, used while you have not set yours"`
}

func init() {
	Declare(Op[checkoutIn, Checkout]{
		Name: "checkout_get", Group: "People", Title: "My checkout", Kind: OpReads,
		Description: "When your Report is collected by itself: your checkout time (yours, or your team's), time zone, " +
			"working days, whether today is skipped or a holiday, the next checkout and, given this machine's host, the " +
			"days it still has to collect (the last working day, if missed, and today once its time has come). " +
			"`bw collect due` reads it; nothing is collected unless the machine opted in.",
		Routes: []string{"GET /api/me/checkout"},
		Run: func(c Ctx, in checkoutIn) (Checkout, error) {
			return CheckoutFor(c.App, c.Auth, in.Host, in.TZ, c.Now)
		},
	})
	Declare(Op[CheckoutChange, Checkout]{
		Name: "checkout_set", Group: "People", Title: "Set my checkout", Kind: OpSets,
		Description: "Sets your own checkout: your time (empty follows your team's), your time zone, or skips today's " +
			"collect (`not_today`). Warms nothing.",
		Routes: []string{"PATCH /api/me/checkout"},
		Run: func(c Ctx, in CheckoutChange) (Checkout, error) {
			return SetCheckout(c.App, c.Auth, in, c.Now)
		},
	})
}
