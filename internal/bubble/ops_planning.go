package bubble

import (
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Plan is the department's strategic layer, as one answer: what the work is for,
// and what has been captured and not yet decided about.
type Plan struct {
	Objectives []PlanObjective `json:"objectives"`
	Inbox      []PlanNote      `json:"inbox"`
}

type PlanObjective struct {
	ID      string `json:"id"`
	Team    string `json:"team"`
	TeamNm  string `json:"team_name"`
	Name    string `json:"name"`
	Outcome string `json:"outcome,omitempty"`
	Due     string `json:"due_date,omitempty"`
	Bubbles int    `json:"bubbles"`
}

type PlanNote struct {
	ID     string `json:"id"`
	Note   string `json:"note"`
	Thread string `json:"thread,omitempty"`
	When   string `json:"captured_at"`
}

// ReadPlan mirrors the rules the collections carry: the objectives are the
// global lead's to read, and a note is read by whoever captured it or by the
// person whose job triaging is.
func ReadPlan(app core.App, auth *core.Record) (Plan, error) {
	if auth == nil {
		return Plan{}, ErrDenied
	}
	out := Plan{Objectives: []PlanObjective{}, Inbox: []PlanNote{}}
	// Each team's objectives are read by its leads.
	led := map[string]string{}
	if IsSuperuser(auth) {
		ts, _ := app.FindAllRecords("teams")
		for _, t := range ts {
			led[t.Id] = t.GetString("name")
		}
	} else if ts, err := TeamsOf(app, auth); err == nil {
		for _, t := range ts {
			if t.Role == "lead" {
				led[t.ID] = t.Name
			}
		}
	}
	rows, err := app.FindRecordsByFilter("objectives", "", "position,created", 0, 0)
	if err != nil {
		return Plan{}, err
	}
	for _, o := range rows {
		name, ok := led[o.GetString("team")]
		if !ok {
			continue
		}
		var n int
		// Bubbles, not threads: an objective is served by bodies of work.
		_ = app.DB().NewQuery("SELECT COUNT(*) FROM bubbles WHERE objective = {:o}").
			Bind(dbx.Params{"o": o.Id}).Row(&n)
		out.Objectives = append(out.Objectives, PlanObjective{
			ID: o.Id, Team: o.GetString("team"), TeamNm: name, Name: o.GetString("name"), Outcome: o.GetString("outcome"),
			Due: o.GetDateTime("due_date").String(), Bubbles: n,
		})
	}
	notes, err := app.FindAllRecords("dump_items")
	if err != nil {
		return Plan{}, err
	}
	for _, n := range notes {
		if _, ok := led[n.GetString("team")]; !ok && n.GetString("captured_by") != auth.Id {
			continue
		}
		out.Inbox = append(out.Inbox, PlanNote{
			ID: n.Id, Note: n.GetString("note"), Thread: n.GetString("thread"),
			When: n.GetDateTime("created").String(),
		})
	}
	return out, nil
}

// SetObjective creates or edits one. Mirrors `objectives`: a lead of the
// objective's team shapes it.
func SetObjective(app core.App, auth *core.Record, id, team, name, outcome, due string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	var r *core.Record
	if id != "" {
		found, err := app.FindRecordById("objectives", id)
		if err != nil {
			return nil, ErrDenied
		}
		if err := Act(app, auth).On(found.GetString("team")).LeadOrDenied().Err(); err != nil {
			return nil, err
		}
		r = found
	} else {
		col, err := app.FindCollectionByNameOrId("objectives")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		// Objectives belong to a team, and a lead of the team shapes them.
		g := Act(app, auth).Team(team).LeadOrDenied()
		if err := g.Err(); err != nil {
			return nil, err
		}
		r.Set("team", g.TeamID())
	}
	if name != "" {
		r.Set("name", strings.TrimSpace(name))
	}
	if r.GetString("name") == "" {
		return nil, fmt.Errorf("an objective needs a name")
	}
	if outcome != "" {
		r.Set("outcome", outcome)
	}
	if due != "" {
		if !dayOnly.MatchString(due) {
			return nil, fmt.Errorf("a date is a day: 2026-09-15, not %q", due)
		}
		r.Set("due_date", due+" 00:00:00.000Z")
	}
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return r, nil
}

// SetSequence puts a thread or a module in its team's sequence.
// Mirrors `threads.UpdateRule`: `sequence` is written by a lead of the team.
func SetSequence(app core.App, auth *core.Record, kind, id string, n int) (*core.Record, error) {
	if n < 0 {
		return nil, i18n.Errorf("the sequence is 0 (out) or a positive step")
	}
	r, err := sequenceTarget(app, auth, kind, id)
	if err != nil {
		return nil, err
	}
	r.Set("sequence", n)
	return r, app.Save(r)
}

// SetSequenceOrder sets where a thread (or module) goes inside its step: 1
// first, 0 unranked (after the ranked ones). The same guard as the step.
func SetSequenceOrder(app core.App, auth *core.Record, kind, id string, order int) (*core.Record, error) {
	if order < 0 {
		return nil, i18n.Errorf("the order is 0 (unranked) or a positive place in the step")
	}
	r, err := sequenceTarget(app, auth, kind, id)
	if err != nil {
		return nil, err
	}
	r.Set("sequence_rank", order)
	return r, app.Save(r)
}

// sequenceTarget is the thread or module whose place in the line a lead of
// its team may set.
func sequenceTarget(app core.App, auth *core.Record, kind, id string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	var r *core.Record
	switch kind {
	case "thread":
		th, _, _, err := ThreadFor(app, auth, id)
		if err != nil {
			return nil, err
		}
		r = th
	case "bubble":
		b, err := app.FindRecordById("bubbles", id)
		if err != nil {
			return nil, ErrDenied
		}
		if _, _, err := WorkspaceFor(app, auth, b.GetString("workspace")); err != nil {
			return nil, err
		}
		r = b
	default:
		return nil, i18n.Errorf("give a `thread` or a `bubble`")
	}
	if !LeadsWorkspaceTeam(app, auth, r.GetString("workspace")) {
		return nil, i18n.Errorf("only a lead of the team orders its sequence")
	}
	return r, nil
}
