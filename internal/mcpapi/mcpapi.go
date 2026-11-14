// Package mcpapi is the agent surface.
//
// MCP is the primary protocol for the operative layer: the people doing the work
// drive it through agents, so this is the door that matters most. It is deliberately
// THIN — every tool calls the same function the REST route calls, so the two
// surfaces cannot drift and neither can bypass a rule the other enforces.
package mcpapi

import (
	"errors"

	"github.com/google/jsonschema-go/jsonschema"

	"context"
	"encoding/json"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// caller is who is asking, carried through the SDK's context because a tool
// handler never sees the HTTP request.
type caller struct {
	app  core.App
	auth *core.Record
	tree *tree.Tree
	// where this agent reached the server; what its links and scripts use
	base string
	// the agent token it came in with; empty for a browser session
	token string
}

type ctxKey struct{}

func from(ctx context.Context) (*caller, error) {
	c, ok := ctx.Value(ctxKey{}).(*caller)
	if !ok || c.auth == nil {
		return nil, i18n.Errorf("no session: send your token in Authorization")
	}
	return c, nil
}

// Register mounts the MCP endpoint.
//
// Authentication is PocketBase's own: an agent presents a person's token and
// therefore IS that person for every rule in the system. There is no agent
// identity to manage, and nothing an agent can reach that its person cannot.
func Register(app core.App, t *tree.Tree) {
	// The server carries the tool descriptions, and those are editable in the
	// app (Prompts). So it is rebuilt — once — whenever a prompt is saved, and
	// the next request already sees the new text. Stateless transport: nothing
	// lives in the old server worth keeping.
	//
	// The first build runs before the database is open: it only registers the
	// built-in descriptions as the originals (with no app, Prompt returns them).
	// The first request builds again, now reading the edits.
	build(nil, "es")
	promptApp = app
	// One server per set of switched-on features, built on first use and
	// rebuilt when a prompt is edited: what a session lists follows the
	// caller's teams (toolFeature, switchesFor).
	type built struct {
		s  *mcp.Server
		tb *toolbox
	}
	var (
		mu      sync.Mutex
		servers = map[string]built{}
		gen     = int64(-1)
	)
	current := func(on map[string]bool, lang string) (*mcp.Server, *toolbox) {
		mu.Lock()
		defer mu.Unlock()
		if g := bubble.PromptsGen(); g != gen {
			servers = map[string]built{}
			gen = g
		}
		k := lang + "|" + switchKey(on)
		if b, ok := servers[k]; ok {
			return b.s, b.tb
		}
		s, tb := build(on, lang)
		servers[k] = built{s, tb}
		return s, tb
	}
	// Grill Me's in-process client reads with every read tool.
	localCurrent = func() (*mcp.Server, *toolbox) { return current(nil, bubble.InstanceLang(app)) }
	localTree = t

	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server {
			c, err := from(r.Context())
			if err != nil {
				s, _ := current(nil, bubble.InstanceLang(app))
				return s
			}
			s, _ := current(switchesFor(c.app, c.auth), bubble.InstanceLang(c.app))
			return s
		},
		&mcp.StreamableHTTPOptions{
			// Stateless: PocketBase may run behind anything, and a session held in
			// one process is a session the next request may not find.
			Stateless: true,
			// The SDK refuses a loopback request whose Host header is not loopback —
			// correct DNS-rebinding protection, and wrong behind a reverse proxy,
			// where every legitimate request looks exactly like that. v0 met this as
			// "Forbidden: invalid Host header" with the web UI working fine and only
			// agents locked out. Deployment decides the boundary here, not the SDK.
			DisableLocalhostProtection: true,
		})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		mount := func(e *core.RequestEvent) error {
			tok, _ := e.Get(bubble.AgentTokenKey).(string)
			ctx := context.WithValue(e.Request.Context(), ctxKey{},
				&caller{app: e.App, auth: e.Auth, tree: t, base: bubble.BaseURL(e.App, e.Request), token: tok})
			handler.ServeHTTP(e.Response, e.Request.WithContext(ctx))
			return nil
		}
		for _, m := range []string{"GET", "POST", "DELETE"} {
			se.Router.Route(m, "/mcp", mount).Bind(apis.RequireAuth())
		}
		// The current releases, to compare in Settings → Tokens with what each
		// agent read. They are fingerprints: they say nothing about the content.
		se.Router.GET("/api/agents/release", func(e *core.RequestEvent) error {
			_, tb := current(switchesFor(e.App, e.Auth), bubble.InstanceLang(e.App))
			return e.JSON(http.StatusOK, releases(e.App, e.Auth, tb))
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}

// promptApp is where edited prompts are read from while building the server.
var promptApp core.App

// Tools are named `entity_operation`, in English like their parameters; what
// an agent READS —descriptions, guide, protocols, outputs— is in the
// instance's language. Rejected: Spanish names (`hilo_crear`), which left tools
// and parameters in a different language from the JSON they return, and one
// tool per entity with an `operation` parameter, which turns the schema into a
// union and dilutes every description.

// toolKind says what a tool does to the world. It drives the MCP annotations
// (a client may approve only reads, or ask before what deletes) and the column
// of the `agents_md` table.
type toolKind int

const (
	reads    toolKind = iota // only reads
	adds                     // writes something new; overwrites nothing
	sets                     // changes a value; repeating it changes nothing
	destroys                 // deletes or replaces
)

// toolEntry is a row of the tool table an agent reads.
type toolEntry struct {
	group, name, summary string
	kind                 toolKind
}

// toolGroups is the order of the categories in the table (English; rendered
// with i18n.T).
var toolGroups = []string{"Guide", "Teams", "People and changes", "Projects", "Modules (bubbles)", "Threads",
	"Documents", "Attachments", "Comments", "Inbox (ideas)", "Temporary artifacts", "Plan and sequence",
	"My space", "Pins", "Infrastructure"}

// toolbox gathers what is registered on a server.
type toolbox struct {
	s       *mcp.Server
	entries []toolEntry
	// the switched-on features; nil means every tool
	on map[string]bool
	// the language descriptions and errors are rendered in: the instance's
	lang string
}

// toolFeature is the switch a tool belongs to; empty is core, always listed.
func toolFeature(name string) string {
	switch {
	case name == "sequence_next" || name == "sequence_set":
		return "sequence"
	case strings.HasPrefix(name, "repo_"):
		return "code"
	case strings.HasPrefix(name, "artifact_"):
		return "artifacts"
	case strings.HasPrefix(name, "inventory_"):
		return "inventory"
	case strings.HasPrefix(name, "space_note_"):
		return "space"
	}
	return ""
}

// switchesFor is what a person's sessions list: a team switch counts when it
// is on in any of their teams (or, with no team, in the department); My space
// is a department switch.
func switchesFor(app core.App, auth *core.Record) map[string]bool {
	teams, err := bubble.TeamsOf(app, auth)
	if err != nil {
		return nil // not a person: a superuser sees every tool
	}
	on := map[string]bool{"space": bubble.FeatureOn(app, "", "space")}
	// fury and grillme list no tools; they only fit the guide (CutGuide).
	for _, k := range []string{"sequence", "code", "artifacts", "inventory", "fury", "grillme"} {
		if len(teams) == 0 {
			on[k] = bubble.FeatureOn(app, "", k)
		}
		for _, t := range teams {
			if bubble.FeatureOn(app, t.ID, k) {
				on[k] = true
				break
			}
		}
	}
	return on
}

func switchKey(on map[string]bool) string {
	if on == nil {
		return "*"
	}
	keys := []string{}
	for k, v := range on {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

// add is mcp.AddTool with the current description (the binary's is registered
// as the original; an edit made in Prompts replaces it), the annotations its
// kind calls for, and a row in the catalogue.
func add[In, Out any](tb *toolbox, group string, kind toolKind, title string, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	// Descriptions are written in English and rendered in the instance's
	// language (i18n catalogue); a lead's edit in Prompts wins over both.
	desc := i18n.T(tb.lang, t.Description)
	bubble.RegisterToolPrompt(t.Name, desc)
	if f := toolFeature(t.Name); f != "" && tb.on != nil && !tb.on[f] {
		return // its feature is off for this caller: not listed, not callable
	}
	t.Description = bubble.Prompt(promptApp, "tool/"+t.Name, desc)
	if t.InputSchema == nil {
		if s, err := jsonschema.For[In](nil); err == nil {
			localize(s, tb.lang)
			t.InputSchema = s
		}
	}
	title = i18n.T(tb.lang, title)
	inner := h
	h = func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		res, out, err := inner(ctx, req, in)
		if err != nil {
			err = errors.New(i18n.Render(err, tb.lang))
		}
		return res, out, err
	}
	closed := false
	a := &mcp.ToolAnnotations{Title: title, ReadOnlyHint: kind == reads, OpenWorldHint: &closed}
	if kind != reads {
		d := kind == destroys
		a.DestructiveHint = &d
		a.IdempotentHint = kind == sets
	}
	t.Title = title
	t.Annotations = a
	mcp.AddTool(tb.s, t, h)
	tb.entries = append(tb.entries, toolEntry{group: group, name: t.Name, summary: firstSentence(t.Description), kind: kind})
}

// localize renders a schema's descriptions in a language, all the way down.
func localize(s *jsonschema.Schema, lang string) {
	if s == nil {
		return
	}
	s.Description = i18n.T(lang, s.Description)
	for _, p := range s.Properties {
		localize(p, lang)
	}
	localize(s.Items, lang)
}

// firstSentence is what fits in a table row: the first sentence of the current
// description, so an edit in Prompts changes the table too.
func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		if s[i] == '.' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\n') {
			s = s[:i+1]
			break
		}
	}
	if r := []rune(s); len(r) > 220 {
		s = string(r[:219]) + "…"
	}
	return s
}

// catalog is the table of tools by category, in a language. It is generated
// from the registry, so it cannot name a tool that does not exist nor forget a
// new one.
func catalog(lang string, entries []toolEntry) string {
	var b strings.Builder
	b.WriteString(i18n.T(lang, "## Tools by category") + "\n\n")
	b.WriteString(i18n.T(lang, "Names and parameters in English; what they return, in English or JSON.") + " ")
	b.WriteString(i18n.T(lang, "**R** only reads · **A** adds without overwriting anything · **S** sets a value (repeating it changes nothing) · **D** deletes or replaces.") + "\n")
	// The mark letter follows the language: one format per kind.
	row := map[toolKind]string{
		reads:    "| `%s` | %s | R |\n",
		adds:     "| `%s` | %s | A |\n",
		sets:     "| `%s` | %s | S |\n",
		destroys: "| `%s` | %s | D |\n",
	}
	for _, g := range toolGroups {
		first := true
		for _, e := range entries {
			if e.group != g {
				continue
			}
			if first {
				b.WriteString("\n### " + i18n.T(lang, g) + "\n\n| tool | " + i18n.T(lang, "what for") + " | |\n|---|---|---|\n")
				first = false
			}
			b.WriteString(i18n.Sprintf(lang, row[e.kind], e.name, strings.ReplaceAll(e.summary, "|", "\\|")))
		}
	}
	return b.String()
}

func build(on map[string]bool, lang string) (*mcp.Server, *toolbox) {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "bubble-work",
		Version: "3",
	}, nil)
	tb := &toolbox{s: s, on: on, lang: lang}
	// `instructions` per caller (release.go): the loader that arrives with every
	// session without relying on the model remembering `agents_md`.
	s.AddReceivingMiddleware(instructionsMiddleware(tb))

	// The guide is also an MCP PROMPT, from the same bytes: not every client
	// lists prompts, but those that do find it there.
	s.AddPrompt(&mcp.Prompt{
		Name:        "bubble-work",
		Description: i18n.T(lang, "How Bubble Work works: entities, what warms, how to write."),
	}, func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: "Bubble Work",
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: bubble.CutGuide(bubble.SystemPrompt(promptApp, "agents_guide"), nil)},
			}},
		}, nil
	})

	type none struct{}

	// ---- Guide ---------------------------------------------------------------

	type agentsArg struct {
		Role string `json:"role,omitempty" jsonschema:"planner or operators; empty is your role's"`
	}
	add(tb, "Guide", reads, "Guide and way of working", &mcp.Tool{
		Name: "agents_md",
		Description: "Read it at the start of every session: the Bubble Work guide and the department's way of working. " +
			"It brings the entities, the work cycle, how to write, every tool by category and, at the " +
			"end, what the global lead maintains, which prevails. The lead gets the planner's; everyone else, " +
			"the operator's; `role` reads the other one. It is read live: it prevails over what you remember.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in agentsArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		// One document: the guide (editable in Prompts), the tool table
		// (generated from the registry), how to write markdown, the current
		// section of the connection prompt, and at the end the department's way
		// of working, which prevails if it contradicts the rest. The header says
		// its release (release.go).
		r, err := releaseFor(c.app, c.auth, in.Role, tb)
		if err != nil {
			return nil, nil, err
		}
		// What was delivered to this agent, only if it is THEIR role's: a lead
		// who reads the operators' one does not hold it because of that.
		if in.Role == "" || in.Role == bubble.AgentsRole(c.auth) {
			bubble.NoteAgentRelease(c.app, c.token, r.doc.Role, r.id)
		}
		if req != nil {
			bubble.NoteAgentClient(c.app, c.token, clientOf(req.Session))
		}
		return text(agentsHead(r) + "\n\n" + r.body), nil, nil
	})

	// ---- Projects --------------------------------------------------------------

	type projArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
	}

	add(tb, "Projects", reads, "List projects", &mcp.Tool{
		Name: "project_list",
		Description: "Lists the projects you can see, with their id, slug, name and team (the " +
			"context: id, name and whether it is personal).",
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
			out = append(out, map[string]any{
				"id": w.Id, "slug": w.GetString("slug"), "name": w.GetString("name"),
				"team": bubble.TeamRefOf(c.app, w.GetString("team")),
			})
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

	// ---- Modules ---------------------------------------------------------------

	type newBubbleArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Name    string `json:"name"`
		Outcome string `json:"outcome,omitempty" jsonschema:"what is TRUE when this is done"`
	}
	add(tb, "Modules (bubbles)", adds, "Create module", &mcp.Tool{
		Name: "bubble_create",
		Description: "Creates a module (a bubble): it groups related work and is the unit of attention. " +
			"Give it an expected outcome (`outcome`): a module without one is a folder with a pretty name. " +
			"Before creating one about something that has not been talked through, offer a grilling.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in newBubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, _, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		b, err := bubble.CreateBubble(c.app, c.auth, ws, in.Name, in.Outcome)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": b.Id, "name": b.GetString("name"), "project": ws.GetString("slug"),
			"team": bubble.TeamRefOf(c.app, ws.GetString("team"))}), nil, nil
	})

	bubbleOut := func(app core.App, b *core.Record) *mcp.CallToolResult {
		return jsonOut(map[string]any{
			"id": b.Id, "name": b.GetString("name"), "outcome": b.GetString("outcome"),
			"owners":    b.GetStringSlice("owners"),
			"objective": b.GetString("objective"),
			"impact":    b.GetString("impact"), "urgency": b.GetString("urgency"),
			"due_date": b.GetDateTime("due_date").String(),
			"closed":   !b.GetDateTime("closed_at").IsZero(),
			"closure":  b.GetString("closure"),
			"team":     bubble.WorkspaceTeam(app, b.GetString("workspace")),
		})
	}

	// Flat, not embedded: the schema this SDK infers does not flatten an
	// anonymous struct, and half the fields never reached the tool — they were
	// accepted, ignored, and answered with the unchanged record.
	type setBubbleArg struct {
		Bubble    string    `json:"bubble" jsonschema:"the module's id"`
		Name      *string   `json:"name,omitempty"`
		Outcome   *string   `json:"outcome,omitempty" jsonschema:"what is TRUE when this is done"`
		Owners    *[]string `json:"owners,omitempty" jsonschema:"people ids (people_list); whoever cannot see the project JOINS it if you can invite (project or team lead); empty means nobody is accountable"`
		Objective *string   `json:"objective,omitempty" jsonschema:"the id of the objective it serves; empty unfiles it"`
		Impact    *string   `json:"impact,omitempty" jsonschema:"high, mid or low"`
		Urgency   *string   `json:"urgency,omitempty" jsonschema:"high, mid or low"`
		Due       *string   `json:"due,omitempty" jsonschema:"a day, 2026-09-15: when this body of work has to be done; empty clears it"`
	}
	add(tb, "Modules (bubbles)", sets, "Update module", &mcp.Tool{
		Name: "bubble_update",
		Description: "Changes what is said about a module: name, expected outcome, who is accountable, " +
			"which objective it serves, when it is due, impact and urgency. Nobody being accountable is a " +
			"valid answer and has a cost: a silent module with nobody accountable is a grave, not a " +
			"nap. Priority does NOT go here: the server derives it from impact × urgency. To " +
			"close it, `bubble_close`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setBubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		b, err := bubble.SetBubble(c.app, c.auth, in.Bubble, bubble.BubbleEdit{
			Name: in.Name, Outcome: in.Outcome, Owners: in.Owners,
			Objective: in.Objective, Impact: in.Impact, Urgency: in.Urgency, Due: in.Due,
		})
		if err != nil {
			return nil, nil, err
		}
		return bubbleOut(c.app, b), nil, nil
	})

	type closeBubbleArg struct {
		Bubble  string `json:"bubble" jsonschema:"the module's id"`
		Closure string `json:"closure" jsonschema:"how it ended, in one sentence"`
	}
	add(tb, "Modules (bubbles)", sets, "Close module", &mcp.Tool{
		Name: "bubble_close",
		Description: "Closes a module with a sentence saying how it ended. Closing is a dated " +
			"decision, not a deletion: it says this work no longer competes for attention, and `bubble_reopen` " +
			"undoes it. Recommend it when its outcome no longer justifies the work.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in closeBubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(in.Closure) == "" {
			return nil, nil, i18n.Errorf("say how it ended in `closure`: closing is a decision, and it is written down")
		}
		yes := true
		b, err := bubble.SetBubble(c.app, c.auth, in.Bubble, bubble.BubbleEdit{Closure: &in.Closure, Closed: &yes})
		if err != nil {
			return nil, nil, err
		}
		return bubbleOut(c.app, b), nil, nil
	})

	type bubbleArg struct {
		Bubble string `json:"bubble" jsonschema:"the module's id"`
	}
	add(tb, "Modules (bubbles)", sets, "Reopen module", &mcp.Tool{
		Name:        "bubble_reopen",
		Description: "Reopens a closed module. Its closure stays in the history.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in bubbleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		no := false
		b, err := bubble.SetBubble(c.app, c.auth, in.Bubble, bubble.BubbleEdit{Closed: &no})
		if err != nil {
			return nil, nil, err
		}
		return bubbleOut(c.app, b), nil, nil
	})

	// ---- Threads ---------------------------------------------------------------

	type threadArg struct {
		Thread string `json:"thread" jsonschema:"the thread's id"`
	}

	type newThreadArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Name    string `json:"name"`
		Bubble  string `json:"bubble,omitempty" jsonschema:"the id of the module that carries it; without one it stays loose"`
		// A team template for its first document.
		Template string `json:"template,omitempty" jsonschema:"a team template by its name; empty uses the team's default (if it has one) and none leaves it blank"`
	}
	add(tb, "Threads", adds, "Create thread", &mcp.Tool{
		Name: "thread_create",
		Description: "Creates a thread: an executable unit of work. First, search (`document_search`, " +
			"`project_board`): an existing thread beats a new one, and opening another next to the one left " +
			"half-done is how context gets lost. It needs a name. Its document starts with the team's default " +
			"template if there is one (`template` picks another or `none`); the answer says which was used and " +
			"which there are. Nothing forces you to follow it: write the document in whatever shape the work has.",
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
		applied, terr := bubble.StartFromTemplate(c.app, c.auth, c.tree, th, in.Template)
		names := []string{}
		if ts, err := bubble.TeamTemplates(c.app, c.auth, ws.GetString("team")); err == nil {
			for _, x := range ts {
				names = append(names, x.Name)
			}
		}
		out := map[string]any{
			"id": th.Id, "seq": th.GetInt("seq"), "name": th.GetString("name"),
			"doc_path": th.GetString("doc_path"), "project": ws.GetString("slug"),
			"team":     bubble.TeamRefOf(c.app, ws.GetString("team")),
			"template": applied, "templates": names,
		}
		if terr != nil {
			out["template_error"] = i18n.Render(terr, bubble.InstanceLang(c.app))
		}
		return jsonOut(out), nil, nil
	})

	type setThreadArg struct {
		Thread    string    `json:"thread" jsonschema:"the thread's id"`
		Name      *string   `json:"name,omitempty" jsonschema:"renaming moves its file, and git follows"`
		Bubble    *string   `json:"bubble,omitempty" jsonschema:"the id of a module in the same project; empty leaves it loose"`
		Priority  *string   `json:"priority,omitempty" jsonschema:"P1, P2, P3 or P4: this piece's own priority, separate from its module's; empty clears it. Only a team lead"`
		Assignees *[]string `json:"assignees,omitempty" jsonschema:"people ids (people_list); whoever cannot see the project JOINS it if you can invite (project or team lead); empty leaves it unassigned"`
		Due       *string   `json:"due,omitempty" jsonschema:"a day, 2026-09-15: this piece's own deadline; empty clears it"`
		State     *string   `json:"state,omitempty" jsonschema:"the name of a project state (thread_get lists them) or a group: committed, started, review (ask for review), completed (finish it)"`
		Labels    *[]string `json:"labels,omitempty" jsonschema:"label names; those that do not exist in the project are created; empty clears them"`
	}
	add(tb, "Threads", sets, "Update thread", &mcp.Tool{
		Name: "thread_update",
		Description: "Changes what about a thread is not its document: name, module, assignees, deadline, state, labels and priority. " +
			"Its own priority (P1…P4) is separate from its module's and only a lead of the project's team " +
			"sets it; if you are not one, propose it in a comment. What it is for and when it is due belong to the MODULE " +
			"(`bubble_update`). Its place in the sequence is set by a team lead (`sequence_set`).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setThreadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		th, err := bubble.SetThread(c.app, c.auth, in.Thread, bubble.ThreadEdit{
			Name: in.Name, Bubble: in.Bubble, Priority: in.Priority,
			Assignees: in.Assignees, Due: in.Due, State: in.State, Labels: in.Labels,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{
			"id": th.Id, "seq": th.GetInt("seq"), "name": th.GetString("name"),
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

	// ---- Attachments -----------------------------------------------------------

	type attachListArg struct {
		Where string `json:"where" jsonschema:"project, idea, space (your My space) or inventory"`
		ID    string `json:"id,omitempty" jsonschema:"the project (id or slug) or the idea; space and inventory do not need it"`
	}
	add(tb, "Attachments", reads, "List attachments", &mcp.Tool{
		Name: "attachment_list",
		Description: "The attachments of a place: a project's `assets/`, the files of an inbox idea, " +
			"those of your My space or the inventory's images. Each one carries its `ref`, which is what " +
			"`attachment_read` takes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachListArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.ListAttachments(c.app, c.auth, c.tree, in.Where, in.ID)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type attachReadArg struct {
		Project   string `json:"project,omitempty" jsonschema:"with path: the project (id or slug)"`
		Path      string `json:"path,omitempty" jsonschema:"with project: assets/…, as the document cites it"`
		Idea      string `json:"idea,omitempty" jsonschema:"with file: the inbox idea"`
		File      string `json:"file,omitempty" jsonschema:"with idea: the name inbox_read gives"`
		Space     string `json:"space,omitempty" jsonschema:"a file of your My space (attachment_list where=space)"`
		Inventory string `json:"inventory,omitempty" jsonschema:"an inventory item or group with an image"`
	}
	add(tb, "Attachments", reads, "View attachment", &mcp.Tool{
		Name: "attachment_read",
		Description: "Lets you SEE an attachment: an image arrives as an image (reduced to 2000 px per side if it is " +
			"larger), a text (txt, csv, json, svg) as text. It always also brings a single-use download " +
			"command (10 minutes): if your harness does not show you the image, or it is a PDF, " +
			"download it and open it with your file tool. Say which: project+path, idea+file, space or inventory.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachReadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ref := bubble.AttachRef{Project: in.Project, Path: in.Path, Idea: in.Idea, File: in.File, Space: in.Space, Inv: in.Inventory}
		url, a, err := bubble.DownloadLink(c.app, c.auth, c.tree, c.base, ref)
		if err != nil {
			return nil, nil, err
		}
		lang := bubble.InstanceLang(c.app)
		local := "/tmp/" + a.Name
		head := i18n.Sprintf(lang, "%s · %s · %s · %d bytes\nDownload (single use, 10 min): curl -fsSL -o %q %q\n",
			a.Where, a.Name, a.MIME, len(a.Bytes), local, url)
		res := &mcp.CallToolResult{}
		switch {
		case bubble.IsText(a):
			body := string(a.Bytes)
			const capText = 100 << 10
			if len(body) > capText {
				body = body[:capText] + "\n" + i18n.T(lang, "…(cut: download it to read it whole)")
			}
			res.Content = []mcp.Content{&mcp.TextContent{Text: head + "\n" + body}}
		default:
			if img, mt, ok := bubble.ForModel(a); ok {
				note := i18n.T(lang, "The image is below. If you cannot see it, download it and open it.")
				if len(img) != len(a.Bytes) {
					note = i18n.T(lang, "The image is below (reduced for the model; the download is the original). If you cannot see it, download it and open it.")
				}
				res.Content = []mcp.Content{
					&mcp.TextContent{Text: head + note},
					&mcp.ImageContent{Data: img, MIMEType: mt},
				}
			} else {
				res.Content = []mcp.Content{&mcp.TextContent{Text: head +
					i18n.Sprintf(lang, "Not sent inline (%s): download it and open it with your file tool.", a.MIME)}}
			}
		}
		return res, nil, nil
	})

	type attachUploadArg struct {
		Project string `json:"project,omitempty" jsonschema:"upload to this project's assets/ (id or slug), to cite it in a thread or in the wiki"`
		Idea    string `json:"idea,omitempty" jsonschema:"upload to the files of this inbox idea (images only)"`
		Space   bool   `json:"space,omitempty" jsonschema:"upload to your My space"`
		Note    string `json:"note,omitempty" jsonschema:"with space: attach it to this My space note"`
		Name    string `json:"name,omitempty" jsonschema:"the name it is saved under; empty = the file's"`
	}
	add(tb, "Attachments", adds, "Upload attachment", &mcp.Tool{
		Name: "attachment_upload",
		Description: "Gives a command to UPLOAD a file of yours with curl, without passing it through the conversation: " +
			"to a project's assets/, to an inbox idea or to your My space. The link works once and for 10 " +
			"minutes. Uploading to a project warms nothing: cite it afterwards in the thread's document with " +
			"document_edit (the curl response brings the markdown to cite it).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachUploadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		url, err := bubble.UploadLink(c.app, c.auth, c.base, bubble.UploadTarget{
			Project: in.Project, Idea: in.Idea, Space: in.Space, Note: in.Note, Name: in.Name})
		if err != nil {
			return nil, nil, err
		}
		return text(i18n.Sprintf(bubble.InstanceLang(c.app), "Upload the file with (single use, 10 min; replace PATH with the local path):\n"+
			"curl -fsS -F \"file=@PATH\" %q\n\nIt answers with a JSON: where it landed and, in a project, the markdown "+
			"to cite it (`markdown`).", url)), nil, nil
	})

	// ---- Documents -------------------------------------------------------------

	add(tb, "Documents", reads, "List documents", &mcp.Tool{
		Name:        "document_list",
		Description: "A project's files: `README.md`, `threads/`, `docs/` (the wiki) and `assets/`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		_, repo, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		entries, err := c.tree.Tree(repo)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(entries), nil, nil
	})

	type searchArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Query   string `json:"query" jsonschema:"the text to search for, case-insensitive"`
		Limit   int    `json:"limit,omitempty"`
		Around  int    `json:"around,omitempty" jsonschema:"lines of context on each side of a hit"`
	}
	add(tb, "Documents", reads, "Search documents", &mcp.Tool{
		Name: "document_search",
		Description: "Searches text in a project's documents; threads come first. Each hit " +
			"carries its line number, which `document_read` accepts as `from`. `around` adds a few lines " +
			"of context: they are usually enough to quote in a `document_edit` without reading the document.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		_, repo, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		hits, err := c.tree.Search(repo, in.Query, in.Limit, in.Around)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(hits), nil, nil
	})

	type readArg struct {
		Project string `json:"project,omitempty" jsonschema:"required with path"`
		Path    string `json:"path,omitempty" jsonschema:"a path like docs/onboarding.md"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id, instead of project+path"`
		From    int    `json:"from,omitempty" jsonschema:"first line to read, counting from 1"`
		Lines   int    `json:"lines,omitempty" jsonschema:"how many lines from there"`
	}
	add(tb, "Documents", reads, "Read document", &mcp.Tool{
		Name: "document_read",
		Description: "Reads a document, by thread id or by project and path. It arrives as the markdown itself, " +
			"with a header line before it: KEEP THE HASH from that line, because every write sends it " +
			"back as `base`. `from` and `lines` read a slice; without them a long document arrives " +
			"cut and the header says so.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, repo, path, _, err := locate(c, in.Thread, in.Project, in.Path)
		if err != nil {
			return nil, nil, err
		}
		doc, err := bubble.ReadDoc(c.app, c.tree, ws, repo, path)
		if err != nil {
			return nil, nil, err
		}
		return text(docText(bubble.InstanceLang(c.app), doc, in.From, in.Lines)), nil, nil
	})

	// The three writes to a document are three tools: with a single one that
	// accepted «exactly one of content, edits or todo», sending two or none
	// was the most common mistake.
	write := func(ctx context.Context, thread, project, path string, p bubble.Patch) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, repo, doc, subject, err := locate(c, thread, project, path)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Apply(c.app, c.auth, c.tree, ws, repo, doc, subject, p)
		if err != nil {
			return nil, nil, err
		}
		// The same shape as `document_read`, with the NEW hash: chaining two
		// changes is the norm, and re-reading in between would be one request
		// too many to recover something already here.
		return text(docText(bubble.InstanceLang(c.app), out, 0, 0)), nil, nil
	}

	type editArg struct {
		Project string        `json:"project,omitempty" jsonschema:"required with path"`
		Path    string        `json:"path,omitempty"`
		Thread  string        `json:"thread,omitempty" jsonschema:"a thread's id, instead of project+path"`
		Base    string        `json:"base" jsonschema:"the hash document_read gave you; required"`
		Edits   []bubble.Edit `json:"edits" jsonschema:"surgical changes: quote old and give new; all replaces every occurrence"`
		Message string        `json:"message,omitempty" jsonschema:"the commit message"`
	}
	add(tb, "Documents", adds, "Edit document", &mcp.Tool{
		Name: "document_edit",
		Description: "Changes a document by quoting the text: `edits: [{old, new}]` plus the `base` you " +
			"read. It is the preferred way to write. On a conflict, re-read and apply again: never " +
			"retry with the same base.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in editArg) (*mcp.CallToolResult, any, error) {
		if len(in.Edits) == 0 {
			return nil, nil, i18n.Errorf("`edits` is empty: there is nothing to change")
		}
		return write(ctx, in.Thread, in.Project, in.Path, bubble.Patch{Base: in.Base, Message: in.Message, Edits: in.Edits})
	})

	type replaceArg struct {
		Project string `json:"project,omitempty" jsonschema:"required with path"`
		Path    string `json:"path,omitempty" jsonschema:"a new path creates the file"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id, instead of project+path"`
		Base    string `json:"base" jsonschema:"the hash document_read gave you (an empty document's, if it is new); required"`
		Content string `json:"content" jsonschema:"the whole file"`
		Message string `json:"message,omitempty" jsonschema:"the commit message"`
	}
	add(tb, "Documents", destroys, "Replace document", &mcp.Tool{
		Name: "document_replace",
		Description: "Replaces a whole document, or creates a new one. For writing a new one or a deliberate " +
			"rewrite; to change a part use `document_edit`, because replacing everything to touch one " +
			"line destroys paragraphs you did not read.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in replaceArg) (*mcp.CallToolResult, any, error) {
		return write(ctx, in.Thread, in.Project, in.Path, bubble.Patch{Base: in.Base, Message: in.Message, Content: &in.Content})
	})

	type checkboxArg struct {
		Project string `json:"project,omitempty" jsonschema:"required with path"`
		Path    string `json:"path,omitempty"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id, instead of project+path"`
		Base    string `json:"base" jsonschema:"the hash document_read gave you; required"`
		Index   int    `json:"index" jsonschema:"which checkbox: 0 is the document's first"`
		Text    string `json:"text,omitempty" jsonschema:"the checkbox's text, as a guard in case the document changed"`
		Done    bool   `json:"done" jsonschema:"true ticks it, false unticks it"`
		Message string `json:"message,omitempty" jsonschema:"the commit message"`
	}
	add(tb, "Documents", sets, "Tick checkbox", &mcp.Tool{
		Name: "checkbox_toggle",
		Description: "Ticks or unticks a `- [ ]` checkbox in a document, by its index. It is the smallest " +
			"evidence a thread can give: tick it when the step was really done.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in checkboxArg) (*mcp.CallToolResult, any, error) {
		return write(ctx, in.Thread, in.Project, in.Path, bubble.Patch{Base: in.Base, Message: in.Message,
			Todo: &bubble.Todo{Index: in.Index, Text: in.Text, Done: in.Done}})
	})

	type dropArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Path    string `json:"path" jsonschema:"a page of docs/, or another file of a thread"`
	}
	add(tb, "Documents", destroys, "Delete document", &mcp.Tool{
		Name: "document_delete",
		Description: "Deletes a document: a wiki page or another file in a thread's folder. " +
			"A thread's OWN document is not deleted this way: it goes when the thread goes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dropArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, repo, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.RemovePath(c.app, c.auth, c.tree, ws, repo, in.Path); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"path": in.Path, "deleted": true}), nil, nil
	})

	// ---- Comments --------------------------------------------------------------

	add(tb, "Comments", reads, "Read comments", &mcp.Tool{
		Name: "comment_list",
		Description: "What has been said about a thread, oldest to newest. Read it before " +
			"answering something that was already answered.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Comments(c.app, c.auth, in.Thread)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type commentArg struct {
		Thread string `json:"thread" jsonschema:"the thread's id"`
		Body   string `json:"body" jsonschema:"markdown"`
	}
	add(tb, "Comments", adds, "Comment on a thread", &mcp.Tool{
		Name: "comment_create",
		Description: "Comments on a thread: it is pulse, not evidence. A comment is PULSE, never heat: it keeps the thread out " +
			"of the grave and does NOT wake it. That is why it serves to say what you found, or that you found " +
			"nothing, without pretending you produced evidence.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in commentArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := bubble.Comment(c.app, c.auth, in.Thread, in.Body)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": r.Id}), nil, nil
	})

	// ---- Temporary artifacts ----------------------------------------------------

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

	// ---- Plan and sequence -----------------------------------------------------

	type nextArg struct {
		Team string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
	}
	add(tb, "Plan and sequence", reads, "What's next", &mcp.Tool{
		Name: "sequence_next",
		Description: "What is up now in a team's sequence, and which is your first thread. Each team has ONE execution sequence, set by the team's " +
			"lead: `now` is the first step with open threads (several = they run in parallel), `then` the next " +
			"step, and `mine` the first open thread in the sequence that is yours: assigned to you, or " +
			"unassigned in a module you are accountable for. Finishing a thread moves the sequence forward by itself. A thread in " +
			"trouble carries `fury` (AI fury): its level and the reasons.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nextArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Next(c.app, c.auth, in.Team)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Plan and sequence", reads, "List objectives", &mcp.Tool{
		Name: "objective_list",
		Description: "The objectives of the teams you lead: what the work is for, each one with its " +
			"team. An objective is served by MODULES of that team's projects.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		p, err := bubble.ReadPlan(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		// The inbox has its own tools (`inbox_*`), which present it as what it
		// is —ideas, not work—. It does not travel here: the plan is what the
		// work is for, and mixing it with undecided ideas would muddle it.
		return jsonOut(map[string]any{"objectives": p.Objectives}), nil, nil
	})

	type newObjectiveArg struct {
		Team    string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
		Name    string `json:"name"`
		Outcome string `json:"outcome,omitempty" jsonschema:"what is TRUE when it is met"`
		Due     string `json:"due_date,omitempty" jsonschema:"a day: 2026-12-31"`
	}
	add(tb, "Plan and sequence", adds, "Create objective", &mcp.Tool{
		Name: "objective_create",
		Description: "Creates a team's objective: what the work is for. It belongs to the TEAM, not to a project: " +
			"modules of any of its projects hang from the same one. Only a team lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in newObjectiveArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		o, err := bubble.SetObjective(c.app, c.auth, "", in.Team, in.Name, in.Outcome, in.Due)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": o.Id, "name": o.GetString("name"), "outcome": o.GetString("outcome")}), nil, nil
	})

	type setObjectiveArg struct {
		Objective string `json:"objective" jsonschema:"the objective's id"`
		Name      string `json:"name,omitempty"`
		Outcome   string `json:"outcome,omitempty" jsonschema:"what is TRUE when it is met"`
		Due       string `json:"due_date,omitempty" jsonschema:"a day: 2026-12-31"`
	}
	add(tb, "Plan and sequence", sets, "Update objective", &mcp.Tool{
		Name: "objective_update",
		Description: "Changes an objective's name, expected outcome or date; whatever you omit " +
			"stays the same. Only a lead of its team.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setObjectiveArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Objective == "" {
			return nil, nil, i18n.Errorf("`objective` is missing; to create one, `objective_create`")
		}
		o, err := bubble.SetObjective(c.app, c.auth, in.Objective, "", in.Name, in.Outcome, in.Due)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"id": o.Id, "name": o.GetString("name"), "outcome": o.GetString("outcome")}), nil, nil
	})

	// ---- Infrastructure --------------------------------------------------------

	add(tb, "Infrastructure", reads, "Inventory", &mcp.Tool{
		Name: "inventory_list",
		Description: "Where what keeps all this running lives: servers, domains, contracted " +
			"services and licences, with their provider, cost and renewal date. Only if you were given " +
			"access. `vault` is a LINK to where a credential is kept, never the credential: this " +
			"server keeps no secrets and cannot give you one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		items, err := bubble.Inventory(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		groups, err := bubble.InventoryGroups(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"groups": groups, "items": items}), nil, nil
	})

	// ---- Teams ---------------------------------------------------------------------

	add(tb, "Teams", reads, "My teams", &mcp.Tool{
		Name: "team_list",
		Description: "The teams you see and your role in each (lead or member), with who is in them. A " +
			"team is a CONTEXT: its projects, objectives, sequence, calendar, inbox and WhatsApp channel " +
			"are its own and do not mix with another's. A personal team is seen only by whoever is in it. " +
			"`default` is where whatever names no team goes. Creating teams and changing who is in them is " +
			"done by hand in the app.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ts, err := bubble.TeamsOf(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		out := []map[string]any{}
		for _, t := range ts {
			members := []map[string]string{}
			for _, m := range bubble.TeamMembersOf(c.app, t.ID) {
				members = append(members, map[string]string{"id": m.User, "name": m.Name, "role": m.Role})
			}
			out = append(out, map[string]any{"id": t.ID, "name": t.Name, "personal": t.Personal,
				"role": t.Role, "members": members})
		}
		return jsonOut(map[string]any{"teams": out, "default": bubble.DefaultTeam(c.app, c.auth)}), nil, nil
	})

	// ---- People and changes ----------------------------------------------------

	type peopleArg struct {
		Project string `json:"project,omitempty" jsonschema:"only those who see this project (id or slug)"`
		Team    string `json:"team,omitempty" jsonschema:"only those in this team (id or name)"`
	}
	add(tb, "People and changes", reads, "People", &mcp.Tool{
		Name: "people_list",
		Description: "The active people: id, name and role, and which one is you (`me`). With `project`, only " +
			"those who already SEE that project; with `team`, those in that team. Assigning someone who " +
			"does not see the project ADDS them to it (only if you can invite): do it only if the person asks. " +
			"Managing people, roles and tokens is done by hand in the app.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in peopleArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.People(c.app, c.auth, in.Project, in.Team)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type changesArg struct {
		Since   string `json:"since,omitempty" jsonschema:"since when: a day (2026-10-12), an RFC 3339 date or cycle; empty = last 24 h"`
		Project string `json:"project,omitempty" jsonschema:"only this project (id or slug); empty = every one you see"`
		Limit   int    `json:"limit,omitempty" jsonschema:"how many, newest to oldest (200 if you omit it, at most 500)"`
	}
	add(tb, "People and changes", reads, "What changed", &mcp.Tool{
		Name: "change_list",
		Description: "What happened in the projects you see since a date: threads created and completed, " +
			"documents written, evidence and comments, with who and when. `warms` says whether it warmed. " +
			"It serves for summaries and reviews: whatever is not here did not happen in Bubble.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in changesArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Changes(c.app, c.auth, in.Since, in.Project, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	// ---- Threads: the card and the relations -------------------------------------

	add(tb, "Threads", reads, "Thread card", &mcp.Tool{
		Name: "thread_get",
		Description: "A thread's card, everything that is not its document: project, module, state (and the " +
			"possible states), assignees, labels, date, priority, place in the sequence, relations, " +
			"evidence and whether you have it pinned; and `fury` if AI fury says it is in trouble. Its document " +
			"is read with `document_read`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.ThreadGet(c.app, c.auth, in.Thread)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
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

	// ---- Inbox: ideas -------------------------------------------------------------

	type ideaArg struct {
		Idea string `json:"idea" jsonschema:"the idea's id"`
	}
	type ideasArg struct {
		Team    string `json:"team,omitempty" jsonschema:"only this team's (id or name); empty = every one you see"`
		Source  string `json:"source,omitempty" jsonschema:"whatsapp, app or empty for all"`
		Decided bool   `json:"decided,omitempty" jsonschema:"true includes those that already became work"`
	}
	add(tb, "Inbox (ideas)", reads, "List ideas", &mcp.Tool{
		Name: "inbox_list",
		Description: "The inbox ideas you can see: those you captured and those of the teams you " +
			"lead, each one with its TEAM (its context), including what arrives through each team's " +
			"WhatsApp (`source: whatsapp`, `from` says who sent it). They are IDEAS, not work: neither threads nor " +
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
		return jsonOut(out), nil, nil
	})

	add(tb, "Inbox (ideas)", reads, "Read idea", &mcp.Tool{
		Name: "inbox_read",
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
		Team string `json:"team,omitempty" jsonschema:"the team (id or name, team_list says them); empty = your default team"`
		Note string `json:"note" jsonschema:"the idea, in one line"`
		Body string `json:"body,omitempty" jsonschema:"the detail, in markdown"`
	}
	add(tb, "Inbox (ideas)", adds, "Capture idea", &mcp.Tool{
		Name: "inbox_capture",
		Description: "Notes down an idea, in your name, in the inbox of a TEAM you are part of: the context " +
			"it belongs to (`team`; if it is not obvious, ask). It is something that came up, belongs to no " +
			"thread and nobody has decided to do: what is NOT work yet. Do not open a thread or a module to " +
			"keep an idea. Whatever does belong to the thread at hand goes in its document.",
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
	}
	add(tb, "Inbox (ideas)", sets, "Correct idea", &mcp.Tool{
		Name:        "inbox_update",
		Description: "Corrects an idea's text or detail. It is still an idea.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ideaEditArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.IdeaUpdate(c.app, c.auth, in.Idea, in.Note, in.Body)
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
	add(tb, "Inbox (ideas)", sets, "Record where an idea went", &mcp.Tool{
		Name: "inbox_triage",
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

	add(tb, "Inbox (ideas)", destroys, "Discard idea", &mcp.Tool{
		Name:        "inbox_delete",
		Description: "Discards an inbox idea. Only if the person asks: an old idea bothers nobody.",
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

	// ---- My space ------------------------------------------------------------------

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

	// ---- Pins ----------------------------------------------------------------------

	add(tb, "Pins", reads, "Pinned threads", &mcp.Tool{
		Name: "pin_list",
		Description: "The threads your person pinned: their personal shortcuts in the sidebar, in order. They are " +
			"private; they are neither priority nor heat.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Pins(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Pins", sets, "Pin thread", &mcp.Tool{
		Name:        "pin_add",
		Description: "Pins a thread in your person's sidebar (at the end). Pinning it twice does not duplicate it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SetPin(c.app, c.auth, in.Thread, true)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	add(tb, "Pins", sets, "Unpin thread", &mcp.Tool{
		Name:        "pin_remove",
		Description: "Removes a thread from your person's pinned ones. The thread does not change.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in threadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.SetPin(c.app, c.auth, in.Thread, false)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	// ---- Repositories ----------------------------------------------------------------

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

	// ---- Artifacts: mine, pin, delete ------------------------------------------------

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

	// ---- Sequence ---------------------------------------------------------------------

	type seqArg struct {
		Thread   string `json:"thread,omitempty" jsonschema:"the thread's id (or bubble)"`
		Bubble   string `json:"bubble,omitempty" jsonschema:"the module's id (or thread)"`
		Sequence int    `json:"sequence" jsonschema:"its step: 10, 20, 30…; the same number = in parallel; 0 takes it out"`
	}
	add(tb, "Plan and sequence", sets, "Order the sequence", &mcp.Tool{
		Name: "sequence_set",
		Description: "Puts a thread (or a module) on a step of its team's sequence. Only a team " +
			"lead. Each team has its own line. Steps of 10; the same number runs in parallel; 0 takes it out. The sequence is the ORDER, " +
			"not a dependency: dependencies are relations (`thread_relate`).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in seqArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		kind, id := "thread", in.Thread
		if in.Bubble != "" {
			kind, id = "bubble", in.Bubble
		}
		r, err := bubble.SetSequence(c.app, c.auth, kind, id, in.Sequence)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{kind: r.Id, "name": r.GetString("name"), "sequence": r.GetInt("sequence")}), nil, nil
	})

	// ---- Inventory: writing -------------------------------------------------------------

	invOut := func(r *core.Record) *mcp.CallToolResult {
		return jsonOut(map[string]any{"id": r.Id, "name": r.GetString("name")})
	}
	type invGroupArg struct {
		Group string  `json:"group,omitempty" jsonschema:"the group's id (to change it)"`
		Name  *string `json:"name,omitempty"`
		Note  *string `json:"note,omitempty"`
	}
	add(tb, "Infrastructure", adds, "Create inventory group", &mcp.Tool{
		Name:        "inventory_group_create",
		Description: "Creates an inventory group (VPS, domains, services…). Only the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invGroupArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := bubble.InvGroupSave(c.app, c.auth, "", bubble.InvEdit{Name: in.Name, Notes: in.Note})
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	add(tb, "Infrastructure", sets, "Change inventory group", &mcp.Tool{
		Name:        "inventory_group_update",
		Description: "Changes an inventory group's name or note. Only the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invGroupArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Group == "" {
			return nil, nil, i18n.Errorf("`group` is missing")
		}
		r, err := bubble.InvGroupSave(c.app, c.auth, in.Group, bubble.InvEdit{Name: in.Name, Notes: in.Note})
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	type invGroupIDArg struct {
		Group string `json:"group" jsonschema:"the group's id"`
	}
	add(tb, "Infrastructure", destroys, "Delete inventory group", &mcp.Tool{
		Name:        "inventory_group_delete",
		Description: "Deletes an EMPTY inventory group; with items inside it is refused. Only the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invGroupIDArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.InvGroupDelete(c.app, c.auth, in.Group); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"group": in.Group, "deleted": true}), nil, nil
	})

	type invItemArg struct {
		Item     string  `json:"item,omitempty" jsonschema:"the item's id (to change it)"`
		Group    *string `json:"group,omitempty" jsonschema:"its group's id"`
		Name     *string `json:"name,omitempty"`
		Provider *string `json:"provider,omitempty"`
		URL      *string `json:"url,omitempty" jsonschema:"its dashboard or its site, http(s)"`
		Vault    *string `json:"vault,omitempty" jsonschema:"LINK to where its credential is kept; NEVER the credential"`
		Notes    *string `json:"notes,omitempty" jsonschema:"no secrets"`
		Renews   *string `json:"renews_at,omitempty" jsonschema:"a day: 2026-12-31; empty clears it"`
		Cost     *string `json:"cost,omitempty" jsonschema:"as it is said: 12 USD/month"`
	}
	itemEdit := func(in invItemArg) bubble.InvEdit {
		return bubble.InvEdit{Group: in.Group, Name: in.Name, Provider: in.Provider, URL: in.URL,
			Vault: in.Vault, Notes: in.Notes, Renews: in.Renews, Cost: in.Cost}
	}
	add(tb, "Infrastructure", adds, "Create inventory item", &mcp.Tool{
		Name: "inventory_item_create",
		Description: "Registers something in the inventory: a server, a domain, a service or a licence, " +
			"with provider, cost and renewal. Only the global lead. NEVER write a credential: `vault` " +
			"is a link to where it is kept. Who sees the inventory is assigned by hand in the app.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invItemArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := bubble.InvItemSave(c.app, c.auth, "", itemEdit(in))
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	add(tb, "Infrastructure", sets, "Change inventory item", &mcp.Tool{
		Name:        "inventory_item_update",
		Description: "Changes something in the inventory; whatever you omit stays the same. Only the global lead. NEVER write a credential.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invItemArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Item == "" {
			return nil, nil, i18n.Errorf("`item` is missing")
		}
		r, err := bubble.InvItemSave(c.app, c.auth, in.Item, itemEdit(in))
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	type invItemIDArg struct {
		Item string `json:"item" jsonschema:"the item's id"`
	}
	add(tb, "Infrastructure", destroys, "Delete inventory item", &mcp.Tool{
		Name:        "inventory_item_delete",
		Description: "Removes something from the inventory. Only the global lead, and only if the person asks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invItemIDArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.InvItemDelete(c.app, c.auth, in.Item); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"item": in.Item, "deleted": true}), nil, nil
	})
	return s, tb
}

// locate resolves either addressing form to one document. Both are accepted
// because a thread id never goes stale and a path is what an agent already
// thinks in.
func locate(c *caller, threadID, project, path string) (ws *core.Record, repo, doc, subject string, err error) {
	if threadID != "" {
		th, w, r, e := bubble.ThreadFor(c.app, c.auth, threadID)
		if e != nil {
			return nil, "", "", "", e
		}
		return w, r, th.GetString("doc_path"), th.GetString("name"), nil
	}
	if project == "" || path == "" {
		return nil, "", "", "", i18n.Errorf("give a `thread`, or a `project` and a `path`")
	}
	w, r, e := bubble.WorkspaceFor(c.app, c.auth, project)
	if e != nil {
		return nil, "", "", "", e
	}
	return w, r, path, path, nil
}

// docText returns a document as what it is: markdown, with a header line in
// a language.
//
// It used to go out as JSON, with the markdown inside ESCAPED —`\n` instead of
// line breaks— wrapped in an object with `html` beside it. Measured on a real
// small document: 427 bytes, of which 122 were the text. The rest was noise a
// model has to unescape mentally to recover the structure the headings and
// checkboxes already gave for free.
//
// The `html` does not travel: it exists for the web app, which asks for it
// through the API. Through this door it doubled the size with nobody reading it.
//
// The header goes in TEXT and not in a separate block —neither in
// `structuredContent` nor in an `EmbeddedResource`— because the hash cannot be
// lost: without it there is no write. And those channels get lost: OpenCode
// dropped `resource` content entirely (its issue 7878), Claude Desktop consumes
// it without showing it, and the specification itself asks to send a fallback
// text alongside `structuredContent` «for compatibility». A channel the
// standard distrusts is not where to put what cannot be missing.
func docText(lang string, d bubble.Doc, from, lines int) string {
	asked := from > 0 || lines > 0
	if lines < 1 {
		// Asked for nothing, the beginning is sent and how much is missing is
		// SAID. Cutting silently is worse than not cutting: the agent edits
		// believing it saw everything. The cap is generous —a normal document
		// fits whole— and exists for those that do not: a 38 KB one is ten
		// thousand tokens every time someone wants to fix one line.
		lines = wide
	}
	body, first, last, total := md.Window(d.Content, from, lines)

	head := d.Path + " · hash " + d.Hash
	if d.Done > 0 {
		head += i18n.Sprintf(lang, " · %d done", d.Done)
	}
	// What it cites: without this, an agent reads «![](assets/x.png)» and does
	// not know it can look at it.
	if cited := citedAssets(d.Content); len(cited) > 0 {
		head += i18n.Sprintf(lang, " · attachments: %s (look at them with attachment_read)", strings.Join(cited, ", "))
	}
	if total == 0 {
		// An empty document EXISTS: it is written with the empty hash. Returning
		// the header alone would look like a read error.
		return head + "\n" + i18n.T(lang, "(send that hash as `base` when writing)") + "\n\n" +
			i18n.T(lang, "(empty — nothing has been written here yet)") + "\n"
	}
	if first > 1 || last < total {
		head += i18n.Sprintf(lang, " · lines %d–%d of %d", first, last, total)
	} else {
		head += i18n.Sprintf(lang, " · %d lines", total)
	}
	head += "\n" + i18n.T(lang, "(send that hash as `base` when writing")
	if last < total {
		// How to ask for what is missing, on the same line where it learns that
		// something is missing. Having to deduce the next call is one read too
		// many.
		head += i18n.Sprintf(lang, "; the rest, with from: %d", last+1)
		if !asked {
			head += i18n.T(lang, " — or ask for `lines` if you want another size")
		}
	}
	head += ")\n\n"
	return head + body + "\n"
}

// assetRef finds what a document cites from assets/.
var assetRef = regexp.MustCompile(`assets/[^\s)"'<>\]]+`)

// citedAssets: the attachments a document cites, without repeats, up to 12.
func citedAssets(content string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range assetRef.FindAllString(content, -1) {
		if !seen[m] && tree.IsAttachment(m) {
			seen[m] = true
			out = append(out, m)
			if len(out) == 12 {
				break
			}
		}
	}
	return out
}

// wide is how much of a document is sent when nobody bounded it.
//
// Fifteen hundred lines: what a harness reads from disk by default is of the
// same order, and for the same reason — almost everything fits, and what does
// not is precisely what nobody wants whole.
const wide = 1500

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// jsonOut renders a result as pretty JSON text.
//
// Text rather than a typed output schema: an agent reads these, and a shape that
// changes with a field addition is a shape that breaks a client. The description
// on each tool is where the meaning lives.
func jsonOut(v any) *mcp.CallToolResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		// No caller at hand: the instance's language, read where the server
		// reads its prompts (English before the database is open).
		return text(i18n.Sprintf(bubble.InstanceLang(promptApp), "could not build the answer: %v", err))
	}
	return text(string(b))
}
