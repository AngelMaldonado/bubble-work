package mcpapi

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// threadArg addresses a thread.
type threadArg struct {
	Thread string `json:"thread" jsonschema:"the thread's id"`
}

func resolveCardThread(c *caller, ref string) (string, error) {
	return bubble.ResolveThreadRef(c.app, c.auth, c.base, ref)
}

func threadLink(base, project string, seq int) string { return bubble.ThreadURL(base, project, seq) }

// addThreadTools registers creating, changing and completing threads, their history and evidence.
func addThreadTools(tb *toolbox) {
	type newThreadArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Name    string `json:"name"`
		Bubble  string `json:"bubble,omitempty" jsonschema:"the bubble it belongs to, by id or name; omit it only for a thread the person wants loose"`
		// A team template for its first document.
		Template string `json:"template,omitempty" jsonschema:"a team template by its name; empty uses the team's default (if it has one) and none leaves it blank"`
		// Who carries it. Without them, the person this token acts for.
		Assignees []string `json:"assignees,omitempty" jsonschema:"people ids (people_list) who carry it; without them it is the person you act for. Whoever cannot see the project JOINS it if you can invite"`
		// Its first document and deadline, so one call leaves it complete.
		Document string `json:"document,omitempty" jsonschema:"its first markdown: the brief and its TODOs (## TODOs, or ## M1 · … milestone sections for long work); with it no template is used"`
		Due      string `json:"due,omitempty" jsonschema:"a day, 2026-09-15: its own deadline"`
	}
	add(tb, "Threads", adds, "Create thread", &mcp.Tool{
		Name: "thread_create",
		Description: "Creates a thread: one deliverable with its document. Search first (`document_search`, " +
			"`project_board`) and continue an existing thread rather than open a twin. Put it in the bubble whose " +
			"outcome it serves (`bubble`); if none fits, `bubble_create` first. Leave it loose only when the person asks. " +
			"It is carried by the `assignees` you name, or else by the person you act for. Write its brief and TODOs in " +
			"`document`; without it, the document starts from the team's default template unless `template` names another or `none`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in newThreadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		th, err := bubble.CreateThread(c.app, c.auth, ws, in.Name, in.Bubble)
		if err != nil {
			return nil, nil, err
		}
		if len(in.Assignees) > 0 || strings.TrimSpace(in.Due) != "" {
			edit := bubble.ThreadEdit{}
			if len(in.Assignees) > 0 {
				who := in.Assignees
				edit.Assignees = &who
			}
			if due := strings.TrimSpace(in.Due); due != "" {
				edit.Due = &due
			}
			if th, err = bubble.SetThread(c.app, c.auth, th.Id, edit); err != nil {
				return nil, nil, err
			}
		}
		var applied string
		var terr error
		if strings.TrimSpace(in.Document) != "" {
			terr = bubble.StartWithDocument(c.app, c.auth, c.tree, th, in.Document)
		} else {
			applied, terr = bubble.StartFromTemplate(c.app, c.auth, c.tree, th, in.Template)
		}
		names := []string{}
		if ts, err := bubble.TeamTemplates(c.app, c.auth, ws.GetString("team")); err == nil {
			for _, x := range ts {
				names = append(names, x.Name)
			}
		}
		out := map[string]any{
			"id": th.Id, "seq": th.GetInt("seq"), "name": th.GetString("name"),
			"doc_path": th.GetString("doc_path"), "project": ws.GetString("slug"), "assignees": th.GetStringSlice("assignees"),
			"url":      threadLink(c.base, ws.GetString("slug"), th.GetInt("seq")),
			"team":     bubble.TeamRefOf(c.app, ws.GetString("team")),
			"template": applied, "templates": names,
		}
		if terr != nil {
			out["template_error"] = i18n.Render(terr, bubble.InstanceLang(c.app))
		}
		return jsonOut(out), nil, nil
	})

	type setThreadArg struct {
		Thread    string    `json:"thread" jsonschema:"thread id, project#number, or local thread URL"`
		Name      *string   `json:"name,omitempty" jsonschema:"renaming moves its file, and git follows"`
		Bubble    *string   `json:"bubble,omitempty" jsonschema:"a bubble of the same project, by id or name; empty leaves it loose"`
		Priority  *string   `json:"priority,omitempty" jsonschema:"P1, P2, P3 or P4: this piece's own priority, separate from its module's; empty clears it. Only a team lead"`
		Assignees *[]string `json:"assignees,omitempty" jsonschema:"people ids (people_list); whoever cannot see the project JOINS it if you can invite (project or team lead); empty leaves it unassigned"`
		Due       *string   `json:"due,omitempty" jsonschema:"a day, 2026-09-15: this piece's own deadline; empty clears it"`
		State     *string   `json:"state,omitempty" jsonschema:"a state name or group: committed, started, review (request review), completed (finish)"`
		Labels    *[]string `json:"labels,omitempty" jsonschema:"label names; those that do not exist in the project are created; empty clears them"`
	}
	add(tb, "Threads", sets, "Update thread", &mcp.Tool{
		Name: "thread_update",
		Description: "Changes what about a thread is not its document: name, bubble, assignees, deadline, state, labels and priority. " +
			"Its own priority (P1…P4) is separate from its bubble's and only a lead of the project's team " +
			"sets it. What it is for and when it is due belong to the BUBBLE " +
			"(`bubble_update`). Its place in the sequence is set by a team lead (`sequence_set`).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setThreadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		id, err := resolveCardThread(c, in.Thread)
		if err != nil {
			return nil, nil, err
		}
		th, err := bubble.SetThread(c.app, c.auth, id, bubble.ThreadEdit{
			Name: in.Name, Bubble: in.Bubble, Priority: in.Priority,
			Assignees: in.Assignees, Due: in.Due, State: in.State, Labels: in.Labels,
		})
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, th.GetString("workspace"))
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{
			"id": th.Id, "seq": th.GetInt("seq"), "name": th.GetString("name"),
			"url":      threadLink(c.base, ws.GetString("slug"), th.GetInt("seq")),
			"doc_path": th.GetString("doc_path"), "bubble": th.GetString("bubble"),
			"priority": th.GetString("priority"),
			"team":     bubble.WorkspaceTeam(c.app, th.GetString("workspace")),
		}), nil, nil
	})

	add(tb, "Threads", sets, "Complete thread", &mcp.Tool{
		Name: "thread_complete",
		Description: "Moves a thread to its project's completed state. Finishing is a stance somebody " +
			"takes, not a checklist the server grades: first, write down the outcome and add the " +
			"evidence. If it was left half-done, say so in the document and leave it open.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		th, err := bubble.CompleteThread(c.app, c.auth, in.Thread)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": th.Id, "state": th.GetString("state")}), nil, nil
	})

	type historyArg struct {
		Thread string `json:"thread" jsonschema:"the thread's id"`
		Limit  int    `json:"limit,omitempty" jsonschema:"how many, newest to oldest (50 if you omit it)"`
	}
	add(tb, "Threads", reads, "Thread history", &mcp.Tool{
		Name: "thread_history",
		Description: "What has already happened to a thread, newest to oldest. Heat says it is " +
			"hot; this says WHAT warmed it and when. Read it before starting, or you will do something that was " +
			"finished on Tuesday.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in historyArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Timeline(c.app, c.auth, in.Thread, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type evidenceArg struct {
		Thread string `json:"thread" jsonschema:"the thread's id"`
		URL    string `json:"url"`
		Title  string `json:"title,omitempty"`
	}
	add(tb, "Threads", adds, "Add evidence", &mcp.Tool{
		Name: "evidence_add",
		Description: "Attaches external evidence to a thread: a commit, a PR, something published. It is the proof " +
			"that reality changed outside this tool, and it warms the thread.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in evidenceArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		rec, err := bubble.AddLink(c.app, c.auth, in.Thread, in.URL, in.Title)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": rec.Id, "url": rec.GetString("url")}), nil, nil
	})
}

// addThreadCardTools registers the thread card and its relations.
func addThreadCardTools(tb *toolbox) {
	type cardArg struct {
		Thread string `json:"thread" jsonschema:"thread id, project#number, or a thread URL from this Bubble instance"`
	}
	add(tb, "Threads", reads, "Thread card", &mcp.Tool{
		Name: "thread_get",
		Description: "A thread's card, everything that is not its document: project, module, state (and the " +
			"possible states), assignees, labels, date, priority, place in the sequence, relations, " +
			"evidence and whether you have it pinned; and `fury` if AI fury says it is in trouble. Its document " +
			"is read with `document_read`; its other files are listed in `pages`, relative to its folder " +
			"(`document_read` with `thread` and that `path`).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in cardArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		id, err := resolveCardThread(c, in.Thread)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.ThreadGet(c.app, c.auth, id)
		if err != nil {
			return nil, nil, err
		}
		// Its other files, so an agent knows a page exists before writing.
		pages := []string{}
		if th, _, repo, err := bubble.ThreadFor(c.app, c.auth, id); err == nil {
			pages = threadPages(c, repo, th.GetString("doc_path"))
		}
		return jsonOut(struct {
			bubble.ThreadInfo
			Pages []string `json:"pages"`
			URL   string   `json:"url"`
		}{out, pages, threadLink(c.base, out.Project, out.Seq)}), nil, nil
	})

	type relateArg struct {
		Thread  string `json:"thread" jsonschema:"the thread's id"`
		Related string `json:"related" jsonschema:"the other thread's id"`
		Type    string `json:"type" jsonschema:"relates_to, duplicate, blocking (thread blocks related) or blocked_by (thread waits for related)"`
	}
	add(tb, "Threads", adds, "Relate threads", &mcp.Tool{
		Name: "thread_relate",
		Description: "Relates two threads: `relates_to`, `duplicate`, `blocking` or `blocked_by`. A " +
			"dependency is stated this way, not with the sequence (the sequence is the order, not the dependency). " +
			"Changing a relation is removing it (`thread_unrelate`) and adding it again.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in relateArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.ThreadRelate(c.app, c.auth, in.Thread, in.Related, in.Type)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type unrelateArg struct {
		Relation string `json:"relation" jsonschema:"the relation's id (thread_get says it)"`
	}
	add(tb, "Threads", destroys, "Remove relation", &mcp.Tool{
		Name:        "thread_unrelate",
		Description: "Removes a relation between two threads. The id comes from `thread_get`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in unrelateArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.ThreadUnrelate(c.app, c.auth, in.Relation); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"relation": in.Relation, "deleted": true}), nil, nil
	})
}
