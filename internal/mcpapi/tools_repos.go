package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// addRepoTools registers linking and unlinking repositories.
func addRepoTools(tb *toolbox) {
	type repoLinkArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		URL     string `json:"url" jsonschema:"the repository's URL, for example https://github.com/org/repo"`
		Name    string `json:"name,omitempty"`
	}
	add(tb, "Projects", adds, "Link repository", &mcp.Tool{
		Name: "repo_link",
		Description: "Links a code repository to a project. Only a project lead or the global " +
			"lead. A wrong URL sends people to the wrong code without anything failing: confirm it " +
			"with the person.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in repoLinkArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.RepoLink(c.app, c.auth, ws, in.URL, in.Name)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type repoArg struct {
		Repo string `json:"repo" jsonschema:"the link's id (repo_list says it)"`
	}
	add(tb, "Projects", destroys, "Unlink repository", &mcp.Tool{
		Name:        "repo_unlink",
		Description: "Removes a repository linked to a project (the repository itself is not touched). Only a project lead or the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in repoArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.RepoUnlink(c.app, c.auth, in.Repo); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"repo": in.Repo, "deleted": true}), nil, nil
	})
}
