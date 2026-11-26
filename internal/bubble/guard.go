package bubble

import (
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A Guard is the question every operation starts with, asked in one place:
// who is acting, on which team, with which rights. Each step checks one thing;
// the first failure sticks and the rest are skipped, so an operation reads as
// its rules:
//
//	g := Act(app, auth).Team(in.Team).Lead(errLeadsShape).Feature("betting")
//	if g.Err() != nil { return g.Err() }
//	team := g.TeamID()
//
// The errors carry their kind (errs.go): not a person and not a lead are
// Forbidden, a team out of reach is Denied, a switch that is off is Forbidden.
type Guard struct {
	app  core.App
	auth *core.Record
	team string
	err  error
}

// Act starts a guard for whoever is calling: a person, or nothing goes.
func Act(app core.App, auth *core.Record) *Guard {
	g := &Guard{app: app, auth: auth}
	if !isPersonAuth(auth) {
		g.err = ErrNotAPerson
	}
	return g
}

// ActOrRoot is Act that also lets a superuser through, who leads every team
// (LeadsTeam): for the team administration the dashboard can do too
// (members, templates).
func ActOrRoot(app core.App, auth *core.Record) *Guard {
	if IsSuperuser(auth) {
		return &Guard{app: app, auth: auth}
	}
	return Act(app, auth)
}

// Team resolves the team an operation is about: an id or a name of one of the
// person's teams; empty is their default team.
func (g *Guard) Team(ref string) *Guard {
	if g.err == nil {
		g.team, g.err = ResolveTeam(g.app, g.auth, ref)
	}
	return g
}

// On is a team already known (read from a row): it is taken as it is.
func (g *Guard) On(team string) *Guard {
	if g.err == nil {
		g.team = team
	}
	return g
}

// Member asks that the person be in the team (a lead of it counts).
func (g *Guard) Member() *Guard {
	if g.err == nil && !InTeam(g.app, g.auth, g.team) {
		g.err = ErrDenied
	}
	return g
}

// Lead asks that the person lead the team. `why` says what only leads do, in
// the operation's own words; without it, a general sentence.
func (g *Guard) Lead(why ...error) *Guard {
	if g.err == nil && !LeadsTeam(g.app, g.auth, g.team) {
		if len(why) > 0 {
			g.err = Forbidden(why[0])
		} else {
			g.err = Forbidden(i18n.Errorf("only the team's leads do that"))
		}
	}
	return g
}

// LeadOrDenied asks that the person lead the team, and to anyone else what
// the operation touches is invisible (ErrDenied, a 404): for a team's own
// things (templates, objectives, members) whose existence is not news to share.
func (g *Guard) LeadOrDenied() *Guard {
	if g.err == nil && !LeadsTeam(g.app, g.auth, g.team) {
		g.err = ErrDenied
	}
	return g
}

// featureOff says, per switch, why an operation is refused while it is off.
var featureOff = map[string]func() error{
	"betting": func() error {
		return i18n.Errorf("that team works without the betting table: a lead turns it on in Settings → Teams")
	},
}

// Feature asks that the team have a switch on.
func (g *Guard) Feature(key string) *Guard {
	if g.err == nil && !FeatureOn(g.app, g.team, key) {
		if why, ok := featureOff[key]; ok {
			g.err = Forbidden(why())
		} else {
			g.err = Forbidden(i18n.Errorf("that is switched off for this team"))
		}
	}
	return g
}

// Err is the first failure, or nil.
func (g *Guard) Err() error { return g.err }

// TeamID is the team the guard settled on.
func (g *Guard) TeamID() string { return g.team }
