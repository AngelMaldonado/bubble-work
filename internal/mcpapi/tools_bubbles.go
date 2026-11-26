package mcpapi

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// addBubbleTools registers the module (bubble) tools.
func addBubbleTools(tb *toolbox) {
	type newBubbleArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Name    string `json:"name"`
		Outcome string `json:"outcome,omitempty" jsonschema:"what is TRUE when this is done"`
		// Who answers for it. Without them, the person this token acts for.
		Owners []string `json:"owners,omitempty" jsonschema:"people ids (people_list) accountable for it; without them it is the person you act for"`
	}
	add(tb, "Modules (bubbles)", adds, "Create module", &mcp.Tool{
		Name: "bubble_create",
		Description: "Creates a module (a bubble): it groups related work and is the unit of attention. " +
			"Give it an expected outcome (`outcome`): a module without one is a folder with a pretty name. " +
			"Someone always answers for it: the `owners` you name, or else the person you act for. " +
			"Before creating one about something that has not been talked through, offer a grilling.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in newBubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		b, err := bubble.CreateBubble(c.app, c.auth, ws, in.Name, in.Outcome)
		if err != nil {
			return nil, nil, err
		}
		if len(in.Owners) > 0 {
			who := in.Owners
			if b, err = bubble.SetBubble(c.app, c.auth, b.Id, bubble.BubbleEdit{Owners: &who}); err != nil {
				return nil, nil, err
			}
		}
		return jsonOut(map[string]any{"id": b.Id, "name": b.GetString("name"), "project": ws.GetString("slug"), "owners": b.GetStringSlice("owners"),
			"team": bubble.TeamRefOf(c.app, ws.GetString("team"))}), nil, nil
	})

	bubbleOut := func(app core.App, b *core.Record) *mcp.CallToolResult {
		return jsonOut(map[string]any{
			"id": b.Id, "name": b.GetString("name"), "outcome": b.GetString("outcome"),
			"owners":    b.GetStringSlice("owners"),
			"objective": b.GetString("objective"),
			"impact":    b.GetString("impact"), "urgency": b.GetString("urgency"),
			"due_date": b.GetDateTime("due_date").String(),
			"closed":   !b.GetDateTime("closed_at").IsZero(),
			"closure":  b.GetString("closure"),
			"team":     bubble.WorkspaceTeam(app, b.GetString("workspace")),
		})
	}

	// Flat, not embedded: the schema this SDK infers does not flatten an
	// anonymous struct, and half the fields never reached the tool — they were
	// accepted, ignored, and answered with the unchanged record.
	type setBubbleArg struct {
		Bubble    string    `json:"bubble" jsonschema:"the module's id"`
		Name      *string   `json:"name,omitempty"`
		Outcome   *string   `json:"outcome,omitempty" jsonschema:"what is TRUE when this is done"`
		Owners    *[]string `json:"owners,omitempty" jsonschema:"people ids (people_list); whoever cannot see the project JOINS it if you can invite (project or team lead); empty means nobody is accountable"`
		Objective *string   `json:"objective,omitempty" jsonschema:"the id of the objective it serves; empty unfiles it"`
		Impact    *string   `json:"impact,omitempty" jsonschema:"high, mid or low"`
		Urgency   *string   `json:"urgency,omitempty" jsonschema:"high, mid or low"`
		Due       *string   `json:"due,omitempty" jsonschema:"a day, 2026-09-15: when this body of work has to be done; empty clears it"`
	}
	add(tb, "Modules (bubbles)", sets, "Update module", &mcp.Tool{
		Name: "bubble_update",
		Description: "Changes what is said about a module: name, expected outcome, who is accountable, " +
			"which objective it serves, when it is due, impact and urgency. Nobody being accountable is a " +
			"valid answer and has a cost: a silent module with nobody accountable is a grave, not a " +
			"nap. Priority does NOT go here: the server derives it from impact × urgency. To " +
			"close it, `bubble_close`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setBubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		b, err := bubble.SetBubble(c.app, c.auth, in.Bubble, bubble.BubbleEdit{
			Name: in.Name, Outcome: in.Outcome, Owners: in.Owners,
			Objective: in.Objective, Impact: in.Impact, Urgency: in.Urgency, Due: in.Due,
		})
		if err != nil {
			return nil, nil, err
		}
		return bubbleOut(c.app, b), nil, nil
	})

	type closeBubbleArg struct {
		Bubble  string `json:"bubble" jsonschema:"the module's id"`
		Closure string `json:"closure" jsonschema:"how it ended, in one sentence"`
	}
	add(tb, "Modules (bubbles)", sets, "Close module", &mcp.Tool{
		Name: "bubble_close",
		Description: "Closes a module with a sentence saying how it ended. Closing is a dated " +
			"decision, not a deletion: it says this work no longer competes for attention, and `bubble_reopen` " +
			"undoes it. Recommend it when its outcome no longer justifies the work.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in closeBubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(in.Closure) == "" {
			return nil, nil, i18n.Errorf("say how it ended in `closure`: closing is a decision, and it is written down")
		}
		yes := true
		b, err := bubble.SetBubble(c.app, c.auth, in.Bubble, bubble.BubbleEdit{Closure: &in.Closure, Closed: &yes})
		if err != nil {
			return nil, nil, err
		}
		return bubbleOut(c.app, b), nil, nil
	})

	type bubbleArg struct {
		Bubble string `json:"bubble" jsonschema:"the module's id"`
	}
	add(tb, "Modules (bubbles)", sets, "Reopen module", &mcp.Tool{
		Name:        "bubble_reopen",
		Description: "Reopens a closed module. Its closure stays in the history.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in bubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		no := false
		b, err := bubble.SetBubble(c.app, c.auth, in.Bubble, bubble.BubbleEdit{Closed: &no})
		if err != nil {
			return nil, nil, err
		}
		return bubbleOut(c.app, b), nil, nil
	})
}
