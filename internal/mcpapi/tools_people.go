package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addTeamTools registers `team_list`.
func addTeamTools(tb *toolbox) {
	add(tb, "Teams", reads, "My teams", &mcp.Tool{
		Name: "team_list",
		Description: "The teams you see and your role in each (lead or member), with who is in them. A " +
			"team is a CONTEXT: its projects, objectives, sequence, calendar, Dump and WhatsApp channel " +
			"are its own and do not mix with another's. A personal team is seen only by whoever is in it. " +
			"`default` is where whatever names no team goes. Each carries its cycle: the first one's start, " +
			"its length and its cooldown in weeks, and how many days before its end it is about to end. Creating teams and changing who is in them is " +
			"done by hand in the app.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ts, err := bubble.TeamsOf(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		out := []map[string]any{}
		for _, t := range ts {
			members := []map[string]string{}
			for _, m := range bubble.TeamMembersOf(c.app, t.ID) {
				members = append(members, map[string]string{"id": m.User, "name": m.Name, "role": m.Role})
			}
			out = append(out, map[string]any{"id": t.ID, "name": t.Name, "personal": t.Personal,
				"role": t.Role, "implicit": t.Implicit, "members": members, "cycle_start": t.CycleStart, "cycle_weeks": t.CycleWeeks,
				"cooldown_weeks": t.CooldownWeeks, "ending_days": t.EndingDays})
		}
		return jsonOut(map[string]any{"teams": out, "default": bubble.DefaultTeam(c.app, c.auth)}), nil, nil
	})
}

// addPeopleTools registers the people and changes tools.
func addPeopleTools(tb *toolbox) {
	type peopleArg struct {
		Project string `json:"project,omitempty" jsonschema:"only those who see this project (id or slug)"`
		Team    string `json:"team,omitempty" jsonschema:"only those in this team (id or name)"`
	}
	add(tb, "People and changes", reads, "People", &mcp.Tool{
		Name: "people_list",
		Description: "The active people, read only: id, name, role (`lead` is a global lead, otherwise " +
			"`member`), `leads` (the teams you see that they lead: a team lead there) and which one is you " +
			"(`me`). With `project`, only those who already SEE that project; with `team`, those in that " +
			"team. Assigning someone who does not see the project ADDS them to it (only if you can invite): " +
			"do it only if the person asks. No tool changes people, roles, teams or tokens: that is done " +
			"by hand in the app.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in peopleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.People(c.app, c.auth, in.Project, in.Team)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type changesArg struct {
		Since   string `json:"since,omitempty" jsonschema:"since when: a day (2026-10-12), an RFC 3339 date or window (the heat window); empty = last 24 h"`
		Project string `json:"project,omitempty" jsonschema:"only this project (id or slug); empty = every one you see"`
		Limit   int    `json:"limit,omitempty" jsonschema:"how many, newest to oldest (200 if you omit it, at most 500)"`
	}
	add(tb, "People and changes", reads, "What changed", &mcp.Tool{
		Name: "change_list",
		Description: "What happened in the projects you see since a date: threads created and completed, " +
			"documents written, evidence and comments, with who and when. `warms` says whether it warmed. " +
			"It serves for summaries and reviews: whatever is not here did not happen in Bubble.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in changesArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Changes(c.app, c.auth, in.Since, in.Project, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})
}

// addPinTools registers the pin tools.
func addPinTools(tb *toolbox) {
	add(tb, "Pins", reads, "Pinned threads", &mcp.Tool{
		Name: "pin_list",
		Description: "The threads your person pinned: their personal shortcuts in the sidebar, in order. They are " +
			"private; they are neither priority nor heat.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Pins(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Pins", sets, "Pin thread", &mcp.Tool{
		Name:        "pin_add",
		Description: "Pins a thread in your person's sidebar (at the end). Pinning it twice does not duplicate it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SetPin(c.app, c.auth, in.Thread, true)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Pins", sets, "Unpin thread", &mcp.Tool{
		Name:        "pin_remove",
		Description: "Removes a thread from your person's pinned ones. The thread does not change.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SetPin(c.app, c.auth, in.Thread, false)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})
}
