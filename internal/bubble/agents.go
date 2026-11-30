package bubble

import (
	"fmt"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/prompts"
)

// The department's AGENTS.md: the way of working the lead writes and every
// agent reads when its session starts. One row per version in `agents_md`; the
// one in force is the newest of its role.

// AgentsDoc is the version in force of a role, as an agent reads it.
type AgentsDoc struct {
	Role    string `json:"role"`
	Version string `json:"version"`
	Created string `json:"created"`
	Author  string `json:"author"`
	Content string `json:"content"`
}

// AgentsRole says which document the caller gets: the global lead plans;
// everybody else operates. A superuser operates the box and does not work in
// it, but reading costs nobody anything, so it gets the operators' one.
func AgentsRole(auth *core.Record) string {
	if isGlobalLead(auth) {
		return "planner"
	}
	return "operators"
}

// ReadAgents fetches the version in force of a role. An empty `role` is the
// caller's. Teams share the built-in guidelines until a lead publishes that
// role's own text. The default has no version or author.
func ReadAgents(app core.App, auth *core.Record, role string) (AgentsDoc, error) {
	if auth == nil {
		return AgentsDoc{}, ErrDenied
	}
	if role == "" {
		role = AgentsRole(auth)
	}
	if role != "planner" && role != "operators" {
		return AgentsDoc{}, fmt.Errorf("role is planner or operators, not %q", role)
	}
	out := AgentsDoc{Role: role}
	rows, err := app.FindRecordsByFilter("agents_md", "role = {:r}", "-created", 1, 0, dbx.Params{"r": role})
	if err != nil {
		return out, err
	}
	if len(rows) == 0 {
		out.Content = prompts.Text(InstanceLang(app), "agents-default.md")
		return out, nil
	}
	r := rows[0]
	out.Version = r.Id
	out.Created = r.GetDateTime("created").String()
	out.Content = r.GetString("content")
	if u, err := app.FindRecordById("users", r.GetString("author")); err == nil {
		out.Author = u.GetString("display_name")
		if out.Author == "" {
			out.Author = u.GetString("email")
		}
	}
	return out, nil
}
