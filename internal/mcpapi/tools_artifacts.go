package mcpapi

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// addArtifactTools registers creating and using temporary artifacts.
func addArtifactTools(tb *toolbox) {
	type createArtArg struct {
		Kind      string `json:"kind" jsonschema:"grill (a grilling) or markdown (an ephemeral document)"`
		Topic     string `json:"topic,omitempty" jsonschema:"what it is about; creates the inbox note it hangs from"`
		InboxItem string `json:"inbox_item,omitempty" jsonschema:"an inbox note of yours to hang it from, instead of topic"`
		Team      string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
	}
	add(tb, "Temporary artifacts", adds, "Create artifact", &mcp.Tool{
		Name: "artifact_create",
		Description: "Opens a temporary artifact: `grill` to grill with structured questions, " +
			"`markdown` to publish a `.md` the person reads in Bubble. It hangs from an inbox note " +
			"(created from `topic`, or an existing one of yours). It warms nothing. It returns its id, the url you " +
			"give the person and the full protocol for that kind: follow it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createArtArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		art, err := bubble.ArtifactStart(c.app, c.auth, in.Kind, in.InboxItem, in.Topic, in.Team)
		if err != nil {
			return nil, nil, err
		}
		v, err := bubble.ArtifactRead(c.app, c.auth, art.Id, 0)
		if err != nil {
			return nil, nil, err
		}
		out := jsonOut(bubble.WithLinks(c.app, v, c.base))
		// The protocol arrives just when it is used, in a second block: the
		// first stays the usual JSON, and a session that never opens an
		// artifact does not carry a thousand words it will not read.
		key := "grill"
		if art.GetString("kind") == "markdown" {
			key = "ephemeral_markdown"
		}
		out.Content = append(out.Content, &mcp.TextContent{Text: bubble.SystemPrompt(c.app, key)})
		return out, nil, nil
	})

	type entryIn struct {
		Type string         `json:"type" jsonschema:"grill: question | answer | note; markdown: document"`
		Data map[string]any `json:"data"`
	}
	type appendArg struct {
		ID      string    `json:"id"`
		Entries []entryIn `json:"entries" jsonschema:"in order"`
	}
	add(tb, "Temporary artifacts", adds, "Append to artifact", &mcp.Tool{
		Name: "artifact_append",
		Description: "Appends entries to an open artifact, in order. A grilling accepts `question` " +
			"(a whole round at once), `answer` (one the person gave in the terminal: record it " +
			"so there are no gaps) and `note`. Nothing is edited: a question is not rewritten, and a " +
			"later answer replaces the earlier verdict. A markdown accepts `document` with " +
			"{filename, markdown, base}; each one is an immutable revision. It returns `watch_command` " +
			"to wait for answers.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in appendArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		entries := make([]bubble.Entry, 0, len(in.Entries))
		for _, e := range in.Entries {
			entries = append(entries, bubble.Entry{Type: e.Type, Data: e.Data})
		}
		written, err := bubble.ArtifactAppend(c.app, c.auth, in.ID, entries, "harness")
		if err != nil {
			return nil, nil, err
		}
		out := map[string]any{"appended": len(written), "last_seq": written[len(written)-1].Seq}
		if v, err := bubble.ArtifactRead(c.app, c.auth, in.ID, 0); err == nil {
			l := bubble.WithLinks(c.app, v, c.base)
			out["url"] = l.URL
			if l.WatchCommand != "" {
				out["watch_command"] = l.WatchCommand
			}
		}
		return jsonOut(out), nil, nil
	})

	type readArtArg struct {
		ID    string `json:"id"`
		Since int    `json:"since,omitempty" jsonschema:"only the entries after this seq; questions always arrive whole"`
	}
	add(tb, "Temporary artifacts", reads, "Read artifact", &mcp.Tool{
		Name: "artifact_read",
		Description: "Reads an artifact: its questions with their answers, or its current document. From a grilling: each question with its latest answer " +
			"(`accepted` = the recommendation stands, `override` = the person's text) and its state " +
			"(`answered`, `frontier` = it can be asked now, `blocked`). From a markdown: the current " +
			"document {filename, markdown, seq}, even if `since` excludes its entry.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readArtArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		v, err := bubble.ArtifactRead(c.app, c.auth, in.ID, in.Since)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(bubble.WithLinks(c.app, v, c.base)), nil, nil
	})

	type waitArg struct {
		ID      string `json:"id"`
		Since   int    `json:"since,omitempty" jsonschema:"the last seq you saw (last_seq from your append)"`
		Timeout int    `json:"timeout,omitempty" jsonschema:"seconds to wait, at most 45 (45 if you omit it)"`
	}
	add(tb, "Temporary artifacts", reads, "Wait for answers", &mcp.Tool{
		Name: "artifact_wait",
		Description: "Waits for the person to answer in Bubble (press «Send»), up to 45 s. For " +
			"clients WITHOUT a shell (desktop apps): call it again while it says `waiting`. With a " +
			"shell, better run `watch_command` (in Claude Code, with the Monitor tool) and end your turn.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in waitArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if _, err := bubble.ArtifactRead(c.app, c.auth, in.ID, 0); err != nil {
			return nil, nil, err
		}
		secs := in.Timeout
		if secs < 1 || secs > 45 {
			secs = 45
		}
		got, err := bubble.WaitAnswers(ctx, c.app, in.ID, in.Since, time.Duration(secs)*time.Second)
		if err != nil {
			return nil, nil, err
		}
		if got.Closed {
			return jsonOut(map[string]any{"closed": true, "seq": got.Seq}), nil, nil
		}
		if len(got.Questions) == 0 {
			return jsonOut(map[string]any{"waiting": true, "seq": got.Seq,
				"next": i18n.T(bubble.InstanceLang(c.app), "call artifact_wait again with the same since")}), nil, nil
		}
		return jsonOut(map[string]any{"answered": got.Questions, "seq": got.Seq,
			"next": i18n.T(bubble.InstanceLang(c.app), "artifact_read to read the answers; then, the next round")}), nil, nil
	})

	type handoffArg struct {
		ID      string          `json:"id"`
		Targets []bubble.Target `json:"targets" jsonschema:"where the work went: [{kind: thread|bubble, id}]"`
	}
	add(tb, "Temporary artifacts", sets, "Hand off artifact", &mcp.Tool{
		Name: "artifact_handoff",
		Description: "Closes an artifact when its work already lives in threads or modules you wrote. " +
			"Write them FIRST so they stand on their own (decisions with what they ruled out, open " +
			"questions, first steps), because nothing points back and the artifact will expire. It triages its inbox " +
			"note to the first thread/module. Afterwards it is read-only.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in handoffArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		v, err := bubble.ArtifactHandoff(c.app, c.auth, in.ID, in.Targets)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(v), nil, nil
	})
}

// addArtifactManageTools registers listing, pinning and deleting your artifacts.
func addArtifactManageTools(tb *toolbox) {
	type artListArg struct {
		All bool `json:"all,omitempty" jsonschema:"the department's; only the global lead"`
	}
	add(tb, "Temporary artifacts", reads, "My artifacts", &mcp.Tool{
		Name: "artifact_list",
		Description: "Your artifacts (grillings and ephemeral markdown), open ones first, with their " +
			"status and when they expire. To pick up in another session one you left open.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in artListArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		list, err := bubble.ArtifactsOf(c.app, c.auth, in.All)
		if err != nil {
			return nil, nil, err
		}
		out := make([]map[string]any, 0, len(list))
		for _, v := range list {
			l := bubble.WithLinks(c.app, v, c.base)
			out = append(out, map[string]any{"id": l.ID, "kind": l.Kind, "title": l.Title, "status": l.Status,
				"pinned": l.Pinned, "expires_at": l.ExpiresAt, "url": l.URL})
		}
		return jsonOut(out), nil, nil
	})

	type artPinArg struct {
		ID     string `json:"id"`
		Pinned bool   `json:"pinned" jsonschema:"true pins it (it does not expire), false releases it (its term runs again)"`
	}
	add(tb, "Temporary artifacts", sets, "Pin artifact", &mcp.Tool{
		Name:        "artifact_pin",
		Description: "Pins an artifact so it does not expire, or releases it. Only if the person asks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in artPinArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.ArtifactPin(c.app, c.auth, in.ID, in.Pinned); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": in.ID, "pinned": in.Pinned}), nil, nil
	})

	type artIDArg struct {
		ID string `json:"id"`
	}
	add(tb, "Temporary artifacts", destroys, "Delete artifact", &mcp.Tool{
		Name: "artifact_delete",
		Description: "Deletes an artifact now, without waiting for it to expire. Its inbox note stays. Only " +
			"whoever created it or the global lead, and only if the person asks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in artIDArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.ArtifactDelete(c.app, c.auth, in.ID); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": in.ID, "deleted": true}), nil, nil
	})
}
