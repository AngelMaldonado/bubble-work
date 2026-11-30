package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addGuideTools registers the guide: `agents_md`.
func addGuideTools(tb *toolbox) {
	type agentsArg struct {
		Role    string `json:"role,omitempty" jsonschema:"planner or operators; empty is your role's"`
		Compact bool   `json:"compact,omitempty" jsonschema:"accepted for older clients; all guides are now compact"`
	}
	add(tb, "Guide", reads, "Guide and way of working", &mcp.Tool{
		Name:        "agents_md",
		Description: "Read the short live guide for this connection and the department's current guidelines. The default role is planner for the global lead and operators for everyone else.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in agentsArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := releaseFor(c.app, c.auth, in.Role, tb)
		if err != nil {
			return nil, nil, err
		}
		// What was delivered to this agent, only if it is THEIR role's: a lead
		// who reads the operators' one does not hold it because of that.
		if in.Role == "" || in.Role == bubble.AgentsRole(c.auth) {
			bubble.NoteAgentRelease(c.app, c.token, r.doc.Role, r.id)
		}
		if req != nil {
			bubble.NoteAgentClient(c.app, c.token, clientOf(req.Session))
		}
		return text(agentsHead(r) + "\n\n" + r.body), nil, nil
	})
}
