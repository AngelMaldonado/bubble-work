package bubble

import (
	"errors"
	"fmt"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// The operations, as plain functions.
//
// Every capability lands on more than one surface — the REST routes and the MCP
// tools — and the logic lives HERE so they cannot drift. A surface's job is to
// parse its own kind of request and render its own kind of answer; what actually
// happens is one function, called from both doors.
//
// They take `app` and the authenticated person rather than a request, so nothing
// in here depends on how the caller arrived.
//
// Each one lives in the ops_*.go file of its domain; this file keeps what they
// share: the errors and who sees what.
//
// Most of them exist because the MCP grew a hole: an agent could write a
// thread's document and nothing else. It could not say what the work is FOR,
// when it is due, who is accountable for the bubble around it, or read what has
// already happened to it — so it worked blind and asked a person for everything
// that was not text.
//
// Same rules as the app: `app.Save` does not know the collections' rules, so
// each function says which rule it mirrors and checks it here.
// ADMINISTRATION (people, roles, tokens, memberships, channels, inventory
// access, prompts) stays in the app, by hand, on purpose.

// ErrDenied means invisible rather than forbidden — the same answer the collection
// rules give, and for the same reason: a 404 tells you nothing about what exists.
var ErrDenied = errors.New("not found")

// ErrConflict is a write against a version somebody has already replaced.
var ErrConflict = errors.New("the document changed since you read it")

// IsSuperuser reports whether the caller is operating the box rather than working
// in it.
//
// A superuser bypasses every PocketBase collection rule, so refusing them on OUR
// routes made the two halves disagree: everything visible in the dashboard, and a
// 404 from the board. They READ everything here for the same reason.
//
// They do not write. Every write in this system is attributed to a person —
// events.actor, a git commit's author, who signed a comment — and a superuser has
// no row in `users` to attribute it to. The same human can hold both accounts,
// with the same email; working is what the person account is for.
func IsSuperuser(auth *core.Record) bool {
	return auth != nil && auth.Collection().Name == core.CollectionNameSuperusers
}

// ErrNotAPerson is a write attempted by something the model cannot attribute.
var ErrNotAPerson = errors.New(
	"a write is attributed to a person — sign in as one rather than as a superuser")

// canSee answers the one question every operation starts with.
func canSee(app core.App, auth *core.Record, workspace string) bool {
	if IsSuperuser(auth) {
		return true // reads only; Apply refuses the write itself
	}
	if auth == nil || auth.Collection().Name != "users" {
		return false
	}
	// The lead of the project's team sees all of it (the global lead is lead of
	// every team that is not personal); everyone else, by their membership.
	if LeadsWorkspaceTeam(app, auth, workspace) {
		return true
	}
	var n int
	err := app.DB().NewQuery(
		`SELECT COUNT(*) FROM memberships WHERE workspace = {:ws} AND user = {:u}`).
		Bind(dbx.Params{"ws": workspace, "u": auth.Id}).Row(&n)
	return err == nil && n > 0
}

// WorkspaceFor loads a workspace the caller may see, with its repository.
func WorkspaceFor(app core.App, auth *core.Record, id string) (*core.Record, string, error) {
	ws, err := app.FindRecordById("workspaces", id)
	if err != nil {
		// Also accept the slug: an agent reads slugs, not ids.
		ws, err = app.FindFirstRecordByData("workspaces", "slug", id)
		if err != nil {
			return nil, "", ErrDenied
		}
	}
	if !canSee(app, auth, ws.Id) {
		return nil, "", ErrDenied
	}
	repo := ws.GetString("repo_path")
	if repo == "" {
		return nil, "", fmt.Errorf("workspace %s has no repository", ws.Id)
	}
	return ws, repo, nil
}

// ThreadIDBySeq resolves a human-facing thread number in a visible project.
func ThreadIDBySeq(app core.App, auth *core.Record, project string, seq int) (string, error) {
	ws, _, err := WorkspaceFor(app, auth, project)
	if err != nil {
		return "", err
	}
	th, err := app.FindFirstRecordByFilter("threads", "workspace = {:w} && seq = {:n}", dbx.Params{"w": ws.Id, "n": seq})
	if err != nil {
		return "", ErrDenied
	}
	return th.Id, nil
}

// ThreadFor loads a thread the caller may see, with its workspace and repository.
func ThreadFor(app core.App, auth *core.Record, id string) (*core.Record, *core.Record, string, error) {
	th, err := app.FindRecordById("threads", id)
	if err != nil {
		return nil, nil, "", ErrDenied
	}
	ws, repo, err := WorkspaceFor(app, auth, th.GetString("workspace"))
	if err != nil {
		return nil, nil, "", err
	}
	return th, ws, repo, nil
}

// IsGlobalLead is isGlobalLead for other packages (Grill Me: the AI key is set
// by the global lead).
func IsGlobalLead(auth *core.Record) bool { return isGlobalLead(auth) }

// isGlobalLead is the department head — the role that sees every workspace and
// owns the strategic layer.
func isGlobalLead(auth *core.Record) bool {
	return isPersonAuth(auth) && auth.GetString("role") == "lead"
}
