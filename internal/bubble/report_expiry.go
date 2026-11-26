package bubble

import (
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// How long a Report waits for its person's answers, after the checkout,
// before it publishes itself with the recommendations. Each team sets it
// (Settings → Teams); a person in several teams gets the shortest, so no team
// waits longer than it allows.
const (
	MinReportExpiry     = 15
	MaxReportExpiry     = 180
	DefaultReportExpiry = 60
)

// TeamReportExpiry is a team's wait, in minutes.
func TeamReportExpiry(t *core.Record) int {
	if m := t.GetInt("report_expiry_minutes"); m >= MinReportExpiry && m <= MaxReportExpiry {
		return m
	}
	return DefaultReportExpiry
}

// PersonReportExpiry is the shortest wait among a person's teams (the default
// when they are in none).
func PersonReportExpiry(app core.App, person string) int {
	rows, _ := app.FindRecordsByFilter("team_members", "user = {:u}", "", 0, 0, dbx.Params{"u": person})
	best := 0
	for _, m := range rows {
		t, err := app.FindRecordById("teams", m.GetString("team"))
		if err != nil {
			continue
		}
		if e := TeamReportExpiry(t); best == 0 || e < best {
			best = e
		}
	}
	if best == 0 {
		return DefaultReportExpiry
	}
	return best
}
