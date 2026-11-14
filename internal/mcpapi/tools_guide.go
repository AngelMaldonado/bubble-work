package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addGuideTools registers the guide: `agents_md`.
func addGuideTools(tb *toolbox) {
	type agentsArg struct {
		Role string `json:"role,omitempty" jsonschema:"planner or operators; empty is your role's"`
	}
	add(tb, "Guide", reads, "Guide and way of working", &mcp.Tool{
		Name: "agents_md",
		Description: "Read it at the start of every session: the Bubble Work guide and the department's way of working. " +
			"It brings the entities, the work cycle, how to write, every tool by category and, at the " +
			"end, what the global lead maintains, which prevails. The lead gets the planner's; everyone else, " +
			"the operator's; `role` reads the other one. It is read live: it prevails over what you remember.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in agentsArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		// One document: the guide (editable in Prompts), the tool table
		// (generated from the registry), how to write markdown, the current
		// section of the connection prompt, and at the end the department's way
		// of working, which prevails if it contradicts the rest. The header says
		// its release (release.go).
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
