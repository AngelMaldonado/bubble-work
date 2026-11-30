package bubble

import (
	"net/url"
	"sort"
	"strings"

	"github.com/pocketbase/dbx"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

type workContextIn struct {
	Project string `json:"project,omitempty" jsonschema:"a project id or slug, instead of team"`
	Team    string `json:"team,omitempty" jsonschema:"a team id or name, instead of project"`
	Items   bool   `json:"items,omitempty" jsonschema:"include up to 30 visible thread references"`
}

type workPlanItem struct {
	ID string `json:"id"`
	FlowThread
	State string `json:"state"`
	Kind  string `json:"kind"`
}

type workContext struct {
	Team          TeamRef         `json:"team"`
	Role          string          `json:"role"`
	Features      map[string]bool `json:"features"`
	Period        *flow.Period    `json:"period,omitempty"`
	NextBuild     *flow.Period    `json:"next_build,omitempty"`
	Open          int             `json:"planned_open"`
	Finished      int             `json:"planned_finished"`
	Interruptions int             `json:"interruptions"`
	Items         []workPlanItem  `json:"items,omitempty"`
	Partial       bool            `json:"items_partial,omitempty"`
	URL           string          `json:"url"`
}

func workTeamID(teams []TeamView, name string) (string, error) {
	name = strings.TrimSpace(name)
	for _, t := range teams {
		if t.ID == name {
			return t.ID, nil
		}
	}
	id := ""
	for _, t := range teams {
		if strings.EqualFold(t.Name, name) {
			if id != "" {
				return "", Invalid(i18n.Errorf("more than one team has that name; use its id"))
			}
			id = t.ID
		}
	}
	if id == "" {
		return "", ErrDenied
	}
	return id, nil
}

func readWorkContext(c Ctx, in workContextIn) (workContext, error) {
	var out workContext
	if (in.Team == "") == (in.Project == "") {
		return out, Invalid(i18n.Errorf("name one team or project"))
	}
	teamID := ""
	if in.Project != "" {
		ws, _, err := WorkspaceFor(c.App, c.Auth, in.Project)
		if err != nil {
			return out, err
		}
		teamID = ws.GetString("team")
	} else {
		teams, err := TeamsOf(c.App, c.Auth)
		if err != nil {
			return out, err
		}
		teamID, err = workTeamID(teams, in.Team)
		if err != nil {
			return out, err
		}
	}
	if !InTeam(c.App, c.Auth, teamID) {
		return out, ErrDenied
	}
	team, err := c.App.FindRecordById("teams", teamID)
	if err != nil {
		return out, ErrDenied
	}
	out.Team, out.Role = TeamRefOf(c.App, teamID), "member"
	if LeadsTeam(c.App, c.Auth, teamID) {
		out.Role = "lead"
	}
	out.Features = map[string]bool{}
	for _, key := range []string{"betting", "code", "grillme"} {
		out.Features[key] = FeatureOn(c.App, teamID, key)
	}
	out.URL = c.Base + "/flow?team=" + url.QueryEscape(teamID)
	if cycles, err := TeamBetCycles(c.App, teamID, c.Now); err == nil {
		out.NextBuild = &cycles.Next
	}
	periods := flow.Cycles(team.GetDateTime("cycle_start").Time(), team.GetInt("cycle_weeks"), team.GetInt("cooldown_weeks"), c.Now, 1)
	if len(periods) == 0 {
		return out, nil
	}
	out.Period = &periods[0]
	if out.Period.Kind != flow.KindCycle {
		return out, nil
	}
	workspaces, err := c.App.FindRecordsByFilter("workspaces", "team = {:t}", "slug", 0, 0, dbx.Params{"t": teamID})
	if err != nil {
		return out, err
	}
	slugs := map[string]string{}
	var ids []any
	for _, ws := range workspaces {
		if canSee(c.App, c.Auth, ws.Id) {
			ids = append(ids, ws.Id)
			slugs[ws.Id] = ws.GetString("slug")
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	moves, err := flowMoves(c.App, ids)
	if err != nil {
		return out, err
	}
	m := flow.Measure(moves, *out.Period, c.Now, nil)
	done := map[string]bool{}
	states := map[string]string{}
	for _, mv := range moves {
		if !mv.At.After(c.Now) {
			states[mv.Thread] = mv.To
		}
	}
	for _, id := range m.Completed {
		done[id] = states[id] == flow.Completed
	}
	for _, set := range []struct {
		ids  []string
		kind string
	}{{m.Plan, "plan"}, {m.Interruptions, "interruption"}} {
		for _, id := range set.ids {
			th, err := c.App.FindRecordById("threads", id)
			if err != nil {
				continue
			}
			slug, ok := slugs[th.GetString("workspace")]
			if !ok {
				continue
			}
			switch {
			case set.kind == "interruption":
				out.Interruptions++
			case done[id]:
				out.Finished++
			case states[id] != flow.Cancelled:
				out.Open++
			}
			if in.Items {
				out.Items = append(out.Items, workPlanItem{id, FlowThread{th.GetString("name"), th.GetInt("seq"), slug}, states[id], set.kind})
			}
		}
	}
	sort.Slice(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.Workspace != b.Workspace {
			return a.Workspace < b.Workspace
		}
		return a.Seq < b.Seq
	})
	if len(out.Items) > 30 {
		out.Items, out.Partial = out.Items[:30], true
	}
	return out, nil
}

type betLookupIn struct {
	Team string `json:"team" jsonschema:"the intended team id or name"`
	Bet  string `json:"bet,omitempty" jsonschema:"a module or pitch id from a previous lookup; empty lists summaries"`
}

type workBet struct {
	Bubble   string      `json:"bubble"`
	PitchID  string      `json:"pitch_id"`
	Name     string      `json:"name"`
	Project  string      `json:"project"`
	Cycle    flow.Period `json:"cycle"`
	Appetite string      `json:"appetite"`
	Owners   []PersonRef `json:"owners"`
	Pitch    string      `json:"pitch,omitempty"`
	URL      string      `json:"url"`
}

type betLookup struct {
	Bets    []workBet `json:"bets"`
	Partial bool      `json:"partial,omitempty"`
}

func readWorkBets(c Ctx, in betLookupIn) (betLookup, error) {
	out := betLookup{Bets: []workBet{}}
	if strings.TrimSpace(in.Team) == "" {
		return out, Invalid(i18n.Errorf("name one team or project"))
	}
	teams, err := TeamsOf(c.App, c.Auth)
	if err != nil {
		return out, err
	}
	team, err := workTeamID(teams, in.Team)
	if err != nil {
		return out, err
	}
	cards, err := Inbox(c.App, c.Auth, c.Now)
	if err != nil {
		return out, err
	}
	for _, card := range cards {
		if card.Team != team || (in.Bet != "" && card.Bubble != in.Bet && card.Pitch.ID != in.Bet) {
			continue
		}
		if _, _, err := WorkspaceFor(c.App, c.Auth, card.Workspace); err != nil {
			continue
		}
		pitch, err := PitchRead(c.App, c.Auth, card.Pitch.ID)
		if err != nil {
			continue
		}
		if len(out.Bets) == 20 {
			out.Partial = true
			break
		}
		b := workBet{Bubble: card.Bubble, PitchID: pitch.ID, Name: card.Name, Project: card.Workspace, Cycle: card.Cycle,
			Appetite: pitch.Appetite, Owners: card.Owners, URL: c.Base + "/inbox?bet=" + url.QueryEscape(card.Bubble)}
		if in.Bet != "" {
			b.Pitch = pitch.Body
		}
		out.Bets = append(out.Bets, b)
	}
	if in.Bet != "" && len(out.Bets) == 0 {
		return out, ErrDenied
	}
	return out, nil
}

func init() {
	Declare(Op[workContextIn, workContext]{Name: "team_context", Group: "Plan and sequence", Title: "Read team context", Kind: OpReads,
		Description: "Read one team's effective planning features, your role, current cycle or cooldown, and visible cycle-plan counts. Include items only for planning that needs them.",
		Routes:      []string{"GET /api/work/context"}, Run: readWorkContext})
	Declare(Op[betLookupIn, betLookup]{Name: "bet_lookup", Group: "Plan and sequence", Title: "Find bets in your Inbox", Kind: OpReads,
		Description: "List visible Inbox bets for one team, or open one by module or pitch id to read its pitch, appetite, cycle and owners. Never places or changes a bet.",
		Routes:      []string{"GET /api/work/bets"}, Run: readWorkBets})
}
