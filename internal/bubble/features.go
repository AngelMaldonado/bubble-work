package bubble

import (
	"net/http"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Feature tiers. Core features are always on and have no switch: that includes
// every view (planner, sequence, roadmap, flow, inventory, My space), which
// each person opts into in their own sidebar, and thinking artifacts. Only
// Code and the experimental ones are switched, per team (`team_features`) over
// the department default (`features`): the team's value if it says one,
// otherwise the default. An MCP session lists a switch's tools only when it is
// on (mcpapi).

// TeamFeatureKeys are the features a team decides for itself.
var TeamFeatureKeys = []string{"code", "fury", "grillme", "watcher", "dumper", "betting"}

// ExperimentalFeatures are switched per team like the others, and labelled.
var ExperimentalFeatures = []string{"fury", "grillme", "watcher", "dumper"}

func isTeamFeature(key string) bool {
	for _, k := range TeamFeatureKeys {
		if k == key {
			return true
		}
	}
	return false
}

func globalFeature(app core.App, key string) bool {
	f, err := app.FindFirstRecordByFilter("features", "id != ''")
	return err == nil && f.GetBool(key)
}

func teamFeatureRow(app core.App, team string) *core.Record {
	if team == "" {
		return nil
	}
	r, err := app.FindFirstRecordByData("team_features", "team", team)
	if err != nil {
		return nil
	}
	return r
}

// TeamFeatures is what a team says of each feature: "on", "off" or "" (inherits).
func TeamFeatures(app core.App, team string) map[string]string {
	out := make(map[string]string, len(TeamFeatureKeys))
	r := teamFeatureRow(app, team)
	for _, k := range TeamFeatureKeys {
		if r != nil {
			out[k] = r.GetString(k)
		} else {
			out[k] = ""
		}
	}
	return out
}

// FeatureOn says whether a feature is on for a team. With no team, or if the
// team does not decide it, the department's rules.
func FeatureOn(app core.App, team, key string) bool {
	if isTeamFeature(key) {
		if r := teamFeatureRow(app, team); r != nil {
			switch r.GetString(key) {
			case "on":
				return true
			case "off":
				return false
			}
		}
	}
	return globalFeature(app, key)
}

// SetTeamFeature sets what a team says of a feature. Only whoever leads the
// team; `value` is "on", "off" or "" to inherit again.
func SetTeamFeature(app core.App, auth *core.Record, team, key, value string) (map[string]string, error) {
	if !isPersonAuth(auth) && !IsSuperuser(auth) {
		return nil, ErrNotAPerson
	}
	if !LeadsTeam(app, auth, team) {
		return nil, errNotTeamLead
	}
	if !isTeamFeature(key) {
		return nil, errUnknownFeature
	}
	if value != "" && value != "on" && value != "off" {
		return nil, errFeatureValue
	}
	// The Watcher adds to the fury and talks to the instance's model: it needs
	// both. Inheriting is allowed; the Watcher then waits for them.
	if key == "watcher" && value == "on" {
		if !FeatureOn(app, team, "fury") {
			return nil, errWatcherNeedsFury
		}
		if c, _ := llm.LoadConfig(app); !c.Ready() {
			return nil, errWatcherNeedsAI
		}
	}
	// The Dumper talks to the instance's model too.
	if key == "dumper" && value == "on" {
		if c, _ := llm.LoadConfig(app); !c.Ready() {
			return nil, errDumperNeedsAI
		}
	}
	r := teamFeatureRow(app, team)
	if r == nil {
		col, err := app.FindCollectionByNameOrId("team_features")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		r.Set("team", team)
	}
	r.Set(key, value)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return TeamFeatures(app, team), nil
}

// featureError is a translatable message with the HTTP status it answers with.
type featureError struct {
	msg    error
	status int
}

func (e *featureError) Error() string { return e.msg.Error() }
func (e *featureError) Unwrap() error { return e.msg }

var (
	errNotTeamLead      = &featureError{i18n.Errorf("only a lead of the team decides its features"), http.StatusForbidden}
	errUnknownFeature   = &featureError{i18n.Errorf("a team decides Code, AI fury, Grill Me and the Watcher; everything else is always on"), http.StatusBadRequest}
	errWatcherNeedsFury = &featureError{i18n.Errorf("the Watcher adds to the AI fury: turn AI fury on for the team first"), http.StatusBadRequest}
	errWatcherNeedsAI   = &featureError{i18n.Errorf("the Watcher needs the instance's AI proxy: a global lead sets it in Settings → AI"), http.StatusBadRequest}
	errDumperNeedsAI    = &featureError{i18n.Errorf("the Dumper needs the instance's AI proxy: a global lead sets it in Settings → AI"), http.StatusBadRequest}
	errFeatureValue     = &featureError{i18n.Errorf("the value is on, off or empty (inherits the department's)"), http.StatusBadRequest}
)
