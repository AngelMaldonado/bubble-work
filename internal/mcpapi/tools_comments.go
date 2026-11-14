package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addCommentTools registers the comment tools.
func addCommentTools(tb *toolbox) {
	add(tb, "Comments", reads, "Read comments", &mcp.Tool{
		Name: "comment_list",
		Description: "What has been said about a thread, oldest to newest. Read it before " +
			"answering something that was already answered.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Comments(c.app, c.auth, in.Thread)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type commentArg struct {
		Thread string `json:"thread" jsonschema:"the thread's id"`
		Body   string `json:"body" jsonschema:"markdown"`
	}
	add(tb, "Comments", adds, "Comment on a thread", &mcp.Tool{
		Name: "comment_create",
		Description: "Comments on a thread: it is pulse, not evidence. A comment is PULSE, never heat: it keeps the thread out " +
			"of the grave and does NOT wake it. That is why it serves to say what you found, or that you found " +
			"nothing, without pretending you produced evidence.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in commentArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := bubble.Comment(c.app, c.auth, in.Thread, in.Body)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": r.Id}), nil, nil
	})
}
