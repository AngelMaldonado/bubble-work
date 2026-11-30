package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addDumpTools registers the Dump (ideas) tools, each also under its old
// `inbox_*` name for one release so agents set up before the rename keep
// working. "Inbox" now names the bets a person owns.
func addDumpTools(tb *toolbox) {
	type ideaArg struct {
		Idea string `json:"idea" jsonschema:"the idea's id"`
	}
	type ideasArg struct {
		Team    string `json:"team,omitempty" jsonschema:"only this team's (id or name, or global for the bucket); empty = every one you see"`
		Source  string `json:"source,omitempty" jsonschema:"whatsapp, app or empty for all"`
		Decided bool   `json:"decided,omitempty" jsonschema:"true includes those that already became work"`
		Faded   bool   `json:"faded,omitempty" jsonschema:"true includes the archived ones: nobody repeated them for two cycles"`
	}
	add(tb, "Dump (ideas)", reads, "List ideas", &mcp.Tool{
		Name: "dump_list",
		Description: "The Dump ideas you can see: those you captured, the whole Dump of the teams you lead and, for the " +
			"global lead, the global bucket (`team: global`), each one with its TEAM (its context), including what arrives through each team's " +
			"WhatsApp (`source: whatsapp`; `from` says who sent it, to the team's leads). They are IDEAS, not work: neither threads nor " +
			"modules, nor anybody's to-dos. Do not execute them nor count them as progress; turn them into work " +
			"only if the person decides so, and in a project of THEIR team. By default, only those nobody has decided.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ideasArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Ideas(c.app, c.auth, in.Team, in.Source, in.Decided)
		if err != nil {
			return nil, nil, err
		}
		if !in.Faded && !in.Decided {
			kept := out[:0]
			for _, i := range out {
				if i.Fade != bubble.FadeArchived {
					kept = append(kept, i)
				}
			}
			out = kept
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Dump (ideas)", reads, "Read idea", &mcp.Tool{
		Name: "dump_read",
		Description: "A whole idea: its text, its body (the entire message, if it came through WhatsApp) and its " +
			"files (look at them with attachment_read, idea+file). It is still an idea: reading it does not make it work.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ideaArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.IdeaRead(c.app, c.auth, in.Idea)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type captureArg struct {
		Team string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team; global = the global bucket (global lead only)"`
		Note string `json:"note" jsonschema:"the idea, in one line"`
		Body string `json:"body,omitempty" jsonschema:"the detail, in markdown"`
	}
	add(tb, "Dump (ideas)", adds, "Capture idea", &mcp.Tool{
		Name: "dump_capture",
		Description: "Notes down an idea, in your name, in the Dump of a TEAM you are part of: the context " +
			"it belongs to (`team`; if it is not obvious, ask). It is something that came up, belongs to no " +
			"thread and nobody has decided to do: what is NOT work yet. Do not open a thread or a module to " +
			"keep an idea. Whatever does belong to the thread at hand goes in its document. Something only " +
			"for the person (a scratch, a thought to grill later) goes to their Brain instead: brain_capture.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in captureArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.IdeaCapture(c.app, c.auth, in.Team, in.Note, in.Body)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type ideaEditArg struct {
		Idea string  `json:"idea" jsonschema:"the idea's id"`
		Note *string `json:"note,omitempty" jsonschema:"the idea, in one line"`
		Body *string `json:"body,omitempty" jsonschema:"the detail, in markdown"`
		Team *string `json:"team,omitempty" jsonschema:"move it to this team (id or name; global = the bucket)"`
	}
	add(tb, "Dump (ideas)", sets, "Correct idea", &mcp.Tool{
		Name:        "dump_update",
		Description: "Corrects an idea's text or detail, or moves it to another team. It is still an idea.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ideaEditArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.IdeaUpdate(c.app, c.auth, in.Idea, in.Note, in.Body, in.Team)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type triageArg struct {
		Idea   string `json:"idea" jsonschema:"the idea's id"`
		Thread string `json:"thread,omitempty" jsonschema:"the thread it went to"`
		Bubble string `json:"bubble,omitempty" jsonschema:"the module it went to"`
	}
	add(tb, "Dump (ideas)", sets, "Record where an idea went", &mcp.Tool{
		Name: "dump_triage",
		Description: "Records that an idea became work: the thread or module it went to. Only after " +
			"the PERSON decided so and that work exists (search for it first; if needed, create it with " +
			"their confirmation). The note is not deleted: it stays pointing at the work. Without thread or bubble it becomes " +
			"an undecided idea again.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in triageArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.IdeaDecide(c.app, c.auth, in.Idea, in.Thread, in.Bubble)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Dump (ideas)", destroys, "Discard idea", &mcp.Tool{
		Name:        "dump_delete",
		Description: "Discards a Dump idea. Only if the person asks: an old idea bothers nobody.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ideaArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.IdeaDelete(c.app, c.auth, in.Idea); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"idea": in.Idea, "deleted": true}), nil, nil
	})
}
