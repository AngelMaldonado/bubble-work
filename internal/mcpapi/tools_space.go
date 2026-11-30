package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// addSpaceTools registers the My space tools.
func addSpaceTools(tb *toolbox) {
	type brainArg struct {
		Text string `json:"text" jsonschema:"what to keep; the first line becomes its title"`
	}
	add(tb, "My space", adds, "Dump into my Brain", &mcp.Tool{
		Name: "brain_capture",
		Description: "Keeps something in the person's Brain: their private scratchpad, which nobody else " +
			"sees and no planning reads. For a thought to grill later, a scratch, a half idea that is only " +
			"theirs. What the team should see goes to the Dump instead (dump_capture).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in brainArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.BrainCapture(c.app, c.auth, in.Text)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type spaceArg struct {
		Note string `json:"note" jsonschema:"the note's id"`
	}
	// Built already in the server's language: the palette names are data, so
	// they go in as an argument and the description reaches add translated.
	colorHint := i18n.Sprintf(tb.lang, "color: a palette name (%s) or #rrggbb", bubble.NoteColorNames())
	type spaceEditArg struct {
		Note    string  `json:"note,omitempty"`
		Title   *string `json:"title,omitempty" jsonschema:"up to 150 characters"`
		Body    *string `json:"body,omitempty" jsonschema:"markdown"`
		Color   *string `json:"color,omitempty"`
		Project *string `json:"project,omitempty" jsonschema:"a project you see (id or slug) for the colour stripe; empty clears it"`
		X       *int    `json:"x,omitempty" jsonschema:"position on the canvas, in px; the origin is at 0,0"`
		Y       *int    `json:"y,omitempty"`
		W       *int    `json:"w,omitempty" jsonschema:"width, 180 to 1200 (240 by default)"`
		H       *int    `json:"h,omitempty" jsonschema:"height, 140 to 1600; 0 = automatic"`
	}
	edit := func(in spaceEditArg) bubble.SpaceEdit {
		return bubble.SpaceEdit{Title: in.Title, Body: in.Body, Color: in.Color, Project: in.Project, X: in.X, Y: in.Y, W: in.W, H: in.H}
	}

	add(tb, "My space", reads, "List My space notes", &mcp.Tool{
		Name: "space_note_list",
		Description: "Your person's My space notes: their PRIVATE canvas of sticky notes (title, text, " +
			"color, project, position and size). Nobody else sees them, not even the global lead. It is not work: it does not " +
			"warm, has no threads and does not enter the board.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Space(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "My space", adds, "Create My space note", &mcp.Tool{
		Name: "space_note_create",
		Description: i18n.Sprintf(tb.lang, "Pins a new note on My space. It needs `title`; without a position it lands to the right "+
			"of the ones already there. %s.", colorHint),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in spaceEditArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SpaceCreate(c.app, c.auth, edit(in))
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "My space", sets, "Change My space note", &mcp.Tool{
		Name: "space_note_update",
		Description: i18n.Sprintf(tb.lang, "Changes a My space note: title, text, color, project, position or size; whatever "+
			"you omit stays the same. %s.", colorHint),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in spaceEditArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SpaceUpdate(c.app, c.auth, in.Note, edit(in))
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type arrangeArg struct {
		Notes []bubble.SpaceMove `json:"notes" jsonschema:"[{note, x, y, w?, h?}]: where each one goes"`
	}
	add(tb, "My space", sets, "Arrange My space", &mcp.Tool{
		Name: "space_note_arrange",
		Description: "Arranges several My space notes at once (all or none): in columns by " +
			"project, in a grid, aligned… You compute the positions; a note is 240 px wide by " +
			"default and about 220 tall, and 40 px of spacing reads well.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in arrangeArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SpaceArrange(c.app, c.auth, in.Notes)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "My space", destroys, "Delete My space note", &mcp.Tool{
		Name:        "space_note_delete",
		Description: "Deletes a My space note, with whatever is attached to it. Only if the person asks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in spaceArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.SpaceDelete(c.app, c.auth, in.Note); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"note": in.Note, "deleted": true}), nil, nil
	})
}
