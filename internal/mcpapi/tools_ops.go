package mcpapi

import (
	"context"
	"encoding/json"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addOps mounts the operations declared in internal/bubble (opdecl.go) as
// tools: the same Run the REST route calls, with the same input. The SDK
// checks the arguments against the operation's schema; they reach Run as
// they came.
func addOps(tb *toolbox) {
	kinds := map[bubble.OpKind]toolKind{bubble.OpReads: reads, bubble.OpAdds: adds, bubble.OpSets: sets, bubble.OpDestroys: destroys}
	for _, op := range bubble.Operations() {
		m := op.Meta()
		if m.Name == "" {
			continue // a route only, on purpose
		}
		schema, err := op.Schema()
		if err != nil {
			continue
		}
		localize(schema, tb.lang)
		add(tb, m.Group, kinds[m.Kind], m.Title, &mcp.Tool{Name: m.Name, Description: m.Description, InputSchema: schema},
			func(ctx context.Context, _ *mcp.CallToolRequest, in map[string]any) (*mcp.CallToolResult, any, error) {
				c, err := from(ctx)
				if err != nil {
					return nil, nil, err
				}
				args, err := json.Marshal(in)
				if err != nil {
					return nil, nil, err
				}
				out, err := op.Call(bubble.Ctx{App: c.app, Tree: c.tree, Auth: c.auth, Now: time.Now(), Base: c.base}, args)
				if err != nil {
					return nil, nil, err
				}
				return jsonOut(out), nil, nil
			})
	}
}
