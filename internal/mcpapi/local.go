package mcpapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The tools IN PROCESS, as a person: what the AI running inside the server
// uses (Grill Me). They are the same tools and the same rules an outside agent
// sees —an in-memory MCP session, with the person in the context—, so what the
// inside AI reaches is exactly what that person reaches. Rejected: a second
// list of functions for the inside AI, which would drift from MCP's the first
// time one changes.

var (
	// the server's current builder (Register); rebuilt when a description is
	// edited in Prompts
	localCurrent func() (*mcp.Server, *toolbox)
	localTree    *tree.Tree
)

// PlanningReads is what the inside AI may call: a CLOSED list of reads. Closed
// and not «every read tool» so a new tool does not get in without somebody
// deciding it. Left out: those that block (`artifact_wait`), binary ones
// (attachments), the whole guide (`agents_md`: its summary goes in the prompt)
// and what is not planning (inventory, My space, pins, artifacts).
var PlanningReads = []string{
	"team_list", "project_list", "project_board", "thread_get", "thread_history",
	"document_list", "document_search", "document_read", "comment_list",
	"sequence_next", "objective_list", "people_list", "change_list",
	"dump_list", "dump_read", "pitch_list", "pitch_read",
}

// Local is an in-memory MCP session opened as a person.
type Local struct {
	cs    *mcp.ClientSession
	ss    *mcp.ServerSession
	Tools []*mcp.Tool
	// the language its own messages to the model are in: the instance's
	lang string
}

// OpenLocal opens the session and lists the tools in `names` that exist. It
// only admits read tools: a write in the list is a mistake by whoever builds
// it, not something to let through.
func OpenLocal(ctx context.Context, app core.App, auth *core.Record, base string, names []string) (*Local, error) {
	if localCurrent == nil {
		return nil, i18n.Errorf("the MCP server is not mounted")
	}
	if auth == nil {
		return nil, i18n.Errorf("no person")
	}
	srv, tb := localCurrent()
	for _, n := range names {
		i := slices.IndexFunc(tb.entries, func(e toolEntry) bool { return e.name == n })
		if i >= 0 && tb.entries[i].kind != reads {
			return nil, i18n.Errorf("the inside AI only reads: %s writes", n)
		}
	}
	// The CONNECTION's context is each call's (jsonrpc2 derives each request's
	// from it), so the person goes here and not in each CallTool.
	ctx = context.WithValue(ctx, ctxKey{}, &caller{app: app, auth: auth, tree: localTree, base: base})
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "grill-me", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		_ = ss.Close()
		return nil, err
	}
	l := &Local{cs: cs, ss: ss, lang: bubble.InstanceLang(app)}
	for t, err := range cs.Tools(ctx, nil) {
		if err != nil {
			l.Close()
			return nil, err
		}
		if slices.Contains(names, t.Name) {
			l.Tools = append(l.Tools, t)
		}
	}
	return l, nil
}

// Call calls a tool from the list with its arguments in JSON. What it returns
// is the tool's text; a tool error (not found, no permission) comes back as
// text with `failed`, because the model reads it and corrects itself.
func (l *Local) Call(ctx context.Context, name string, args json.RawMessage) (out string, failed bool, err error) {
	if !slices.ContainsFunc(l.Tools, func(t *mcp.Tool) bool { return t.Name == name }) {
		return i18n.Sprintf(l.lang, "there is no tool %s", name), true, nil
	}
	var a any = map[string]any{}
	if len(strings.TrimSpace(string(args))) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return i18n.Sprintf(l.lang, "the arguments are not JSON: %s", err.Error()), true, nil
		}
	}
	res, err := l.cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: a})
	if err != nil {
		// A protocol error from a tool (arguments that do not fit the schema)
		// is something the model can correct: it is told.
		return err.Error(), true, nil
	}
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(t.Text)
		}
	}
	return b.String(), res.IsError, nil
}

// Close closes both ends.
func (l *Local) Close() {
	_ = l.cs.Close()
	_ = l.ss.Close()
}
