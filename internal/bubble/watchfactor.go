package bubble

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/fury"
)

// The Watcher's factor (internal/watcher writes it; this reads it): what its
// latest assessment of each team says of a person, −1, 0 or +1 over the
// rules' fury. Fury stays a function of rows and `now`: an assessment is a
// row, and it stops counting at its `valid_until` or when the team switches
// the Watcher off. Across a person's teams the most worrying factor wins.
//
// It moves the light and the head; never a thread's or a bubble's fury, the
// heat or the priority.

// WatcherNote is the Watcher's say on a person, as they read it.
type WatcherNote struct {
	Factor    int          `json:"factor"`
	Reason    string       `json:"reason"`
	Team      string       `json:"team"`
	TeamName  string       `json:"team_name"`
	WindowEnd string       `json:"window_end"`
	Threads   []WatcherRef `json:"threads"`
}

// WatcherRef is a thread the Watcher cited, resolved so it can be opened.
type WatcherRef struct {
	Ref       string `json:"ref"`
	Workspace string `json:"workspace"`
	Seq       int    `json:"seq"`
	Name      string `json:"name"`
}

// withFactor is a rules level moved by a factor, kept within Zen…Unleashed.
func withFactor(level, factor int) int {
	return min(fury.Desatada, max(fury.Zen, level+factor))
}

// watcherNotes is, per person, the note with the highest factor among the
// latest valid assessment of each team the Watcher works for. Zero factors
// say nothing and are left out.
func watcherNotes(app core.App, now time.Time) map[string]WatcherNote {
	out := map[string]WatcherNote{}
	rows, err := app.FindRecordsByFilter("watch_reports", "kind = 'assessment' && valid_until > {:now}",
		"-window_end", 0, 0, dbx.Params{"now": now.UTC().Format("2006-01-02 15:04:05.000Z")})
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, r := range rows {
		team := r.GetString("team")
		if seen[team] {
			continue // only the newest assessment of each team
		}
		seen[team] = true
		if !FeatureOn(app, team, "watcher") || !FeatureOn(app, team, "fury") {
			continue
		}
		var data struct {
			Factors []struct {
				Person string   `json:"person"`
				Factor int      `json:"factor"`
				Reason string   `json:"reason"`
				Refs   []string `json:"refs"`
			} `json:"factors"`
		}
		if err := r.UnmarshalJSONField("data", &data); err != nil {
			continue
		}
		name := TeamRefOf(app, team).Name
		for _, f := range data.Factors {
			if f.Factor == 0 || f.Factor < -1 || f.Factor > 1 {
				continue
			}
			if cur, ok := out[f.Person]; ok && cur.Factor >= f.Factor {
				continue
			}
			out[f.Person] = WatcherNote{
				Factor: f.Factor, Reason: f.Reason, Team: team, TeamName: name,
				WindowEnd: r.GetDateTime("window_end").String(), Threads: resolveRefs(app, team, f.Refs),
			}
		}
	}
	return out
}

// WatcherNoteOf is the Watcher's say on one person, if it has one.
func WatcherNoteOf(app core.App, person string, now time.Time) (WatcherNote, bool) {
	n, ok := watcherNotes(app, now)[person]
	return n, ok
}

// resolveRefs turns `project#number` into threads of the team's projects.
func resolveRefs(app core.App, team string, refs []string) []WatcherRef {
	out := []WatcherRef{}
	for _, ref := range refs {
		slug, num, ok := strings.Cut(ref, "#")
		seq, err := strconv.Atoi(num)
		if !ok || err != nil {
			continue
		}
		ws, err := app.FindFirstRecordByFilter("workspaces", "slug = {:s} && team = {:t}", dbx.Params{"s": slug, "t": team})
		if err != nil {
			continue
		}
		th, err := app.FindFirstRecordByFilter("threads", "workspace = {:w} && seq = {:n}", dbx.Params{"w": ws.Id, "n": seq})
		if err != nil {
			continue
		}
		out = append(out, WatcherRef{Ref: fmt.Sprintf("%s#%d", slug, seq), Workspace: slug, Seq: seq, Name: th.GetString("name")})
	}
	return out
}
