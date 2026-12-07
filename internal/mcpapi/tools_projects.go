package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// projArg addresses a project.
type projArg struct {
	Project string `json:"project" jsonschema:"the project's id or slug"`
}

// addProjectTools registers the project tools and `repo_list`.
func addProjectTools(tb *toolbox) {
	add(tb, "Projects", reads, "List projects", &mcp.Tool{
		Name: "project_list",
		Description: "Lists the projects you can see, with their id, slug, name and team (the " +
			"context: id, name and whether it is personal), and its mascot when it has one (an image " +
			"path per band: hot, dormant, rip, closed).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		rows, err := c.app.FindAllRecords("workspaces")
		if err != nil {
			return nil, nil, err
		}
		var out []map[string]any
		for _, w := range rows {
			if _, _, err := bubble.WorkspaceFor(c.app, c.auth, w.Id); err != nil {
				continue
			}
			row := map[string]any{
				"id": w.Id, "slug": w.GetString("slug"), "name": w.GetString("name"),
				"team": bubble.TeamRefOf(c.app, w.GetString("team")),
			}
			if m := bubble.MascotURLs(c.app, w); m != nil {
				row["mascot"] = m
			}
			out = append(out, row)
		}
		return jsonOut(out), nil, nil
	})

	type newProjectArg struct {
		Team string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
		Name string `json:"name"`
		Slug string `json:"slug,omitempty" jsonschema:"its address: letters, digits and hyphens. If you omit it, it comes from the name"`
	}
	add(tb, "Projects", adds, "Create project", &mcp.Tool{
		Name: "project_create",
		Description: "Founds a project: the boundary of a body of work, with its own git " +
			"repository. You become its lead, and it starts with a workflow of states so a thread has somewhere " +
			"to be. It is born in a TEAM (`team`): ask the person which one if they have more than one. The slug " +
			"is its address on disk and in every link, and never changes. Before creating one about something " +
			"that has not been talked through, offer a grilling.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in newProjectArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, err := bubble.CreateWorkspace(c.app, c.auth, in.Name, in.Slug, in.Team)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{
			"id": ws.Id, "name": ws.GetString("name"), "slug": ws.GetString("slug"),
			"team": bubble.TeamRefOf(c.app, ws.GetString("team")),
		}), nil, nil
	})

	add(tb, "Projects", reads, "Project board", &mcp.Tool{
		Name: "project_board",
		Description: "What floats in a project and why: its modules (`bubbles`) with their band, and their " +
			"threads with heat, buoyancy and priority. None of this is stored: it is computed now. With AI fury " +
			"switched on, whatever is in trouble carries `fury`: its level and the reasons.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		b, err := bubble.BoardFor(c.app, ws)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(b), nil, nil
	})

	add(tb, "Projects", reads, "Project repositories", &mcp.Tool{
		Name: "repo_list",
		Description: "Where the project's CODE lives: the GitHub repositories linked to it. It is not " +
			"the project's markdown tree (that is `document_list`). Each one carries its `id`; linking or " +
			"removing one is `repo_link` / `repo_unlink`, for a lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Repos(c.app, ws)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})
}
