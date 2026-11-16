package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addPitchTools registers reading pitches and, for leads, shaping them. There
// is no tool to bet: betting is a decision people make at the table.
func addPitchTools(tb *toolbox) {
	type listArg struct {
		Team   string `json:"team,omitempty" jsonschema:"only this team's (id or name); empty = every team you are in"`
		Status string `json:"status,omitempty" jsonschema:"draft, ready or bet; empty = all you can read"`
	}
	add(tb, "Pitches", reads, "List pitches", &mcp.Tool{
		Name: "pitch_list",
		Description: "The pitches you can read: shaped ideas (problem, appetite, solution, rabbit holes, no-gos) " +
			"that a team's leads bet on for a cycle. A draft is read by the team's leads; a ready or bet one by " +
			"the whole team. A bet one carries its bubble: that is the work, broken down into threads by its owners.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Pitches(c.app, c.auth, in.Team, in.Status)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type readArg struct {
		Pitch string `json:"pitch" jsonschema:"the pitch's id"`
	}
	add(tb, "Pitches", reads, "Read pitch", &mcp.Tool{
		Name:        "pitch_read",
		Description: "A whole pitch: its document (the five ingredients), its appetite, its status and the Dump ideas it was shaped from.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.PitchRead(c.app, c.auth, in.Pitch)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type writeArg struct {
		Pitch    string    `json:"pitch,omitempty" jsonschema:"the pitch to change; empty creates one"`
		Idea     string    `json:"idea,omitempty" jsonschema:"create it from this Dump idea (its text becomes the title and opens the problem)"`
		Team     string    `json:"team,omitempty" jsonschema:"when creating: the team (id or name); empty = your default team"`
		Title    *string   `json:"title,omitempty"`
		Body     *string   `json:"body,omitempty" jsonschema:"the whole document, in markdown: Problem, Appetite, Solution, Rabbit holes, No-gos"`
		Appetite *string   `json:"appetite,omitempty" jsonschema:"small (up to two weeks) or big (the whole cycle)"`
		Status   *string   `json:"status,omitempty" jsonschema:"draft or ready (ready takes it to the betting table)"`
		Ideas    *[]string `json:"ideas,omitempty" jsonschema:"the Dump ideas (ids) it is shaped from, of its own team"`
	}
	add(tb, "Pitches", sets, "Shape a pitch", &mcp.Tool{
		Name: "pitch_write",
		Description: "Creates or changes a pitch, for a lead of its team. Shaping is the person's work: write what they " +
			"decided, and ask before marking it ready. A new one starts as a draft with the five ingredients. Bets " +
			"are placed by people at the betting table, never by a tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in writeArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Pitch == "" && in.Idea != "" {
			p, err := bubble.PitchFromIdea(c.app, c.auth, in.Idea)
			if err != nil {
				return nil, nil, err
			}
			in.Pitch = p.ID
		}
		out, err := bubble.PitchWrite(c.app, c.auth, in.Pitch, bubble.PitchEdit{
			Team: in.Team, Title: in.Title, Body: in.Body, Appetite: in.Appetite, Status: in.Status, Ideas: in.Ideas,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})
}
