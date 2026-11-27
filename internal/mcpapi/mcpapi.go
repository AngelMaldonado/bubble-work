// Package mcpapi is the agent surface.
//
// MCP is the primary protocol for the operative layer: the people doing the work
// drive it through agents, so this is the door that matters most. It is deliberately
// THIN — every tool calls the same function the REST route calls, so the two
// surfaces cannot drift and neither can bypass a rule the other enforces.
package mcpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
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
	// its token opens the lean surface (bubble.ProfileLean)
	lean bool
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
	// The first request builds again, now reading the edits. Cleared first: a
	// process that registers a second app (the Go API tests boot one per test)
	// must not read through the first one's closed database.
	promptApp = nil
	build(nil, "es", false)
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
	current := func(on map[string]bool, lang string, lean bool) (*mcp.Server, *toolbox) {
		mu.Lock()
		defer mu.Unlock()
		if g := bubble.PromptsGen(); g != gen {
			servers = map[string]built{}
			gen = g
		}
		k := lang + "|" + switchKey(on)
		if lean {
			k += "|lean"
		}
		if b, ok := servers[k]; ok {
			return b.s, b.tb
		}
		s, tb := build(on, lang, lean)
		servers[k] = built{s, tb}
		return s, tb
	}
	// Grill Me's in-process client reads with every read tool.
	localCurrent = func() (*mcp.Server, *toolbox) { return current(nil, bubble.InstanceLang(app), false) }
	localTree = t

	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server {
			c, err := from(r.Context())
			if err != nil {
				s, _ := current(nil, bubble.InstanceLang(app), false)
				return s
			}
			s, _ := current(switchesFor(c.app, c.auth), bubble.InstanceLang(c.app), c.lean)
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
			// A browser session (no token) is a person at the app: every tool.
			profile, _ := e.Get(bubble.AgentProfileKey).(string)
			ctx := context.WithValue(e.Request.Context(), ctxKey{},
				&caller{app: e.App, auth: e.Auth, tree: t, base: bubble.BaseURL(e.App, e.Request), token: tok,
					lean: tok != "" && profile != bubble.ProfileFull})
			handler.ServeHTTP(e.Response, e.Request.WithContext(ctx))
			return nil
		}
		for _, m := range []string{"GET", "POST", "DELETE"} {
			se.Router.Route(m, "/mcp", mount).Bind(apis.RequireAuth())
		}
		// The current releases, to compare in Settings → Tokens with what each
		// agent read. They are fingerprints: they say nothing about the content.
		se.Router.GET("/api/agents/release", func(e *core.RequestEvent) error {
			on, lang := switchesFor(e.App, e.Auth), bubble.InstanceLang(e.App)
			_, tb := current(on, lang, false)
			out := releases(e.App, e.Auth, tb)
			// A lean token reads the short guide: its release is another one.
			_, lt := current(on, lang, true)
			for k, v := range releases(e.App, e.Auth, lt) {
				if k != "connect" {
					out[k+"_lean"] = v
				}
			}
			return e.JSON(http.StatusOK, out)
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
	"Documents", "Attachments", "Comments", "Dump (ideas)", "Pitches", "Reports", "Devices", "Temporary artifacts", "Plan and sequence",
	"My space", "Pins", "Infrastructure"}

// toolbox gathers what is registered on a server.
type toolbox struct {
	s       *mcp.Server
	entries []toolEntry
	// the switched-on features; nil means every tool
	on map[string]bool
	// the language descriptions and errors are rendered in: the instance's
	lang string
	// only the lean set is listed (leanTools), with the short guide
	lean bool
}

// leanTools is what a lean token lists: enough to find and read the work and
// to capture an idea. Writing a thread goes through `bw` (its own full token),
// and progress is reported by the checkout collect, not step by step.
var leanTools = map[string]bool{
	"agents_md": true, "project_list": true, "project_board": true, "document_search": true,
	"document_read": true, "thread_get": true, "sequence_next": true, "dump_capture": true,
}

// toolFeature is the switch a tool belongs to; empty is core, always listed.
// A declared operation says its own (the pitches: the betting table); of the
// others only Code's are behind one. The views (sequence, inventory, My
// space) and thinking artifacts are core.
func toolFeature(name string) string {
	// A declared operation says its own switch.
	if f, ok := bubble.OperationFeature(name); ok {
		return f
	}
	if strings.HasPrefix(name, "repo_") {
		return "code"
	}
	return ""
}

// switchesFor is what a person's sessions list: a team switch counts when it
// is on in any of their teams (or, with no team, in the department).
func switchesFor(app core.App, auth *core.Record) map[string]bool {
	teams, err := bubble.TeamsOf(app, auth)
	if err != nil {
		return nil // not a person: a superuser sees every tool
	}
	on := map[string]bool{}
	// fury and grillme list no tools; they only fit the guide (CutGuide).
	for _, k := range bubble.TeamFeatureKeys {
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
	if tb.lean && !leanTools[t.Name] {
		return // a lean token: not listed, not callable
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
	// The Dump was the inbox: its tools answer to their old names for one
	// release, unlisted in the catalogue, so agents set up before keep working.
	// A lean token is newer than the rename: no old names.
	if rest, ok := strings.CutPrefix(t.Name, "dump_"); ok && !tb.lean {
		old := *t
		old.Name = "inbox_" + rest
		old.Description = fmt.Sprintf(i18n.T(tb.lang, "Old name of %s, kept for one release: call %s."), t.Name, t.Name)
		mcp.AddTool(tb.s, &old, h)
	}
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

// none is the input of a tool that takes no arguments.
type none struct{}

func build(on map[string]bool, lang string, lean bool) (*mcp.Server, *toolbox) {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "bubble-work",
		Version: "3",
	}, nil)
	tb := &toolbox{s: s, on: on, lang: lang, lean: lean}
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

	addGuideTools(tb)
	addProjectTools(tb)
	addBubbleTools(tb)
	addThreadTools(tb)
	addAttachmentTools(tb)
	addDocumentTools(tb)
	addCommentTools(tb)
	addArtifactTools(tb)
	addPlanTools(tb)
	addInventoryReadTools(tb)
	addTeamTools(tb)
	addPeopleTools(tb)
	addThreadCardTools(tb)
	addDumpTools(tb)
	addOps(tb)
	addSpaceTools(tb)
	addPinTools(tb)
	addRepoTools(tb)
	addArtifactManageTools(tb)
	addSequenceTools(tb)
	addInventoryWriteTools(tb)
	return s, tb
}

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
