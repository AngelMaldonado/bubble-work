package mcpapi

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// addPlanTools registers `sequence_next` and the objective tools.
func addPlanTools(tb *toolbox) {
	type nextArg struct {
		Team string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
	}
	add(tb, "Plan and sequence", reads, "What's next", &mcp.Tool{
		Name: "sequence_next",
		Description: "What is up now in a team's sequence, and which is your first thread. Each team has ONE execution sequence, set by the team's " +
			"lead: `now` is the first step with open threads (several = they run in parallel), `then` the next " +
			"step, and `mine` the first open thread in the sequence that is yours: assigned to you, or " +
			"unassigned in a module you are accountable for. Finishing a thread moves the sequence forward by itself. A thread in " +
			"trouble carries `fury` (AI fury): its level and the reasons. `period` gives the current build cycle or cooldown, when known.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nextArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Next(c.app, c.auth, in.Team, time.Now().UTC())
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Plan and sequence", reads, "List objectives", &mcp.Tool{
		Name: "objective_list",
		Description: "The objectives of the teams you lead: what the work is for, each one with its " +
			"team. An objective is served by MODULES of that team's projects.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		p, err := bubble.ReadPlan(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		// The Dump has its own tools (`dump_*`), which present it as what it
		// is —ideas, not work—. It does not travel here: the plan is what the
		// work is for, and mixing it with undecided ideas would muddle it.
		return jsonOut(map[string]any{"objectives": p.Objectives}), nil, nil
	})

	type newObjectiveArg struct {
		Team    string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
		Name    string `json:"name"`
		Outcome string `json:"outcome,omitempty" jsonschema:"what is TRUE when it is met"`
		Due     string `json:"due_date,omitempty" jsonschema:"a day: 2026-12-31"`
	}
	add(tb, "Plan and sequence", adds, "Create objective", &mcp.Tool{
		Name: "objective_create",
		Description: "Creates a team's objective: what the work is for. It belongs to the TEAM, not to a project: " +
			"modules of any of its projects hang from the same one. Only a team lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in newObjectiveArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		o, err := bubble.SetObjective(c.app, c.auth, "", in.Team, in.Name, in.Outcome, in.Due)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": o.Id, "name": o.GetString("name"), "outcome": o.GetString("outcome")}), nil, nil
	})

	type setObjectiveArg struct {
		Objective string `json:"objective" jsonschema:"the objective's id"`
		Name      string `json:"name,omitempty"`
		Outcome   string `json:"outcome,omitempty" jsonschema:"what is TRUE when it is met"`
		Due       string `json:"due_date,omitempty" jsonschema:"a day: 2026-12-31"`
	}
	add(tb, "Plan and sequence", sets, "Update objective", &mcp.Tool{
		Name: "objective_update",
		Description: "Changes an objective's name, expected outcome or date; whatever you omit " +
			"stays the same. Only a lead of its team.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setObjectiveArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Objective == "" {
			return nil, nil, i18n.Errorf("`objective` is missing; to create one, `objective_create`")
		}
		o, err := bubble.SetObjective(c.app, c.auth, in.Objective, "", in.Name, in.Outcome, in.Due)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": o.Id, "name": o.GetString("name"), "outcome": o.GetString("outcome")}), nil, nil
	})
}

// addSequenceTools registers `sequence_set`.
func addSequenceTools(tb *toolbox) {
	type seqArg struct {
		Thread   string `json:"thread,omitempty" jsonschema:"the thread's id (or bubble)"`
		Bubble   string `json:"bubble,omitempty" jsonschema:"the module's id (or thread)"`
		Sequence int    `json:"sequence" jsonschema:"its step: 10, 20, 30…; the same number = in parallel; 0 takes it out"`
		Order    *int   `json:"order,omitempty" jsonschema:"its place inside a parallel step: 1 first; 0 unranked (after the ranked). Omit to leave it"`
	}
	add(tb, "Plan and sequence", sets, "Order the sequence", &mcp.Tool{
		Name: "sequence_set",
		Description: "Puts a thread (or a module) on a step of its team's sequence. Only a team " +
			"lead. Each team has its own line. Steps of 10; the same number runs in parallel; 0 takes it out. Inside a parallel step, " +
			"`order` says which goes first (1 first). The sequence is the ORDER, not a dependency: dependencies are relations (`thread_relate`).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in seqArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		kind, id := "thread", in.Thread
		if in.Bubble != "" {
			kind, id = "bubble", in.Bubble
		}
		r, err := bubble.SetSequence(c.app, c.auth, kind, id, in.Sequence)
		if err != nil {
			return nil, nil, err
		}
		if in.Order != nil {
			if r, err = bubble.SetSequenceOrder(c.app, c.auth, kind, id, *in.Order); err != nil {
				return nil, nil, err
			}
		}
		return jsonOut(map[string]any{kind: r.Id, "name": r.GetString("name"), "sequence": r.GetInt("sequence"), "order": r.GetInt("sequence_rank")}), nil, nil
	})
}
