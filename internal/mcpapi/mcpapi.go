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
	"os"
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
	token   string
	profile string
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
	// Register the full documentation catalog once, using the English source
	// schemas before feature or profile filtering. Later builds read published
	// overrides and expose only tools available to their caller.
	promptApp = nil
	build(nil, "en", bubble.ProfileFull)
	promptApp = app
	// What a session lists follows its teams and profile (toolFeature, switchesFor).
	type built struct {
		s  *mcp.Server
		tb *toolbox
	}
	var (
		mu      sync.Mutex
		servers = map[string]built{}
		gen     = int64(-1)
	)
	current := func(on map[string]bool, lang, profile string) (*mcp.Server, *toolbox) {
		mu.Lock()
		defer mu.Unlock()
		if g := bubble.PromptsGen(); g != gen {
			servers = map[string]built{}
			gen = g
		}
		k := lang + "|" + profile + "|" + switchKey(on)
		if b, ok := servers[k]; ok {
			return b.s, b.tb
		}
		s, tb := build(on, lang, profile)
		servers[k] = built{s, tb}
		return s, tb
	}
	// Grill Me's in-process client reads with every read tool.
	localCurrent = func() (*mcp.Server, *toolbox) { return current(nil, bubble.InstanceLang(app), bubble.ProfileFull) }
	localTree = t

	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server {
			c, err := from(r.Context())
			if err != nil {
				s, _ := current(nil, bubble.InstanceLang(app), bubble.ProfileFull)
				return s
			}
			s, _ := current(switchesFor(c.app, c.auth), bubble.InstanceLang(c.app), c.profile)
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
			if tok == "" {
				profile = bubble.ProfileFull
			}
			ctx := context.WithValue(e.Request.Context(), ctxKey{},
				&caller{app: e.App, auth: e.Auth, tree: t, base: bubble.BaseURL(e.App, e.Request), token: tok, profile: profile})
			handler.ServeHTTP(e.Response, e.Request.WithContext(ctx))
			return nil
		}
		var routes []*mcpRoute
		for _, m := range []string{"GET", "POST", "DELETE"} {
			routes = append(routes, se.Router.Route(m, "/mcp", mount).Bind(apis.RequireAuth()))
		}
		if mountMCPCORS(se, routes) {
			se.App.Logger().Info("MCP CORS enabled", "origins", os.Getenv(CORSOriginsEnv))
		}
		// The current releases, to compare in Settings → Tokens with what each
		// agent read. They are fingerprints: they say nothing about the content.
		se.Router.GET("/api/agents/release", func(e *core.RequestEvent) error {
			on, lang := switchesFor(e.App, e.Auth), bubble.InstanceLang(e.App)
			_, tb := current(on, lang, bubble.ProfileFull)
			out := releases(e.App, e.Auth, tb)
			for _, p := range []string{bubble.ProfileLean, bubble.ProfileWork} {
				_, scoped := current(on, lang, p)
				for k, v := range releases(e.App, e.Auth, scoped) {
					if k != "connect" {
						out[k+"_"+p] = v
					}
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
// (a client may approve only reads, or ask before what deletes).
type toolKind int

const (
	reads    toolKind = iota // only reads
	adds                     // writes something new; overwrites nothing
	sets                     // changes a value; repeating it changes nothing
	destroys                 // deletes or replaces
)

// toolEntry lets the in-app agent bridge distinguish reads from writes.
type toolEntry struct {
	name string
	kind toolKind
}

// toolbox gathers what is registered on a server.
type toolbox struct {
	s       *mcp.Server
	entries []toolEntry
	// the switched-on features; nil means every tool
	on map[string]bool
	// the language descriptions and errors are rendered in: the instance's
	lang    string
	profile string
}

// leanTools is what a lean token lists: enough to find and read the work and
// to capture an idea. Writing a thread requires independently granted access.
// for_you, team_list, cycle_cut, cycle_summary, todo_list and the checkout
// are what BubbleBar reads, whatever its token; checkout_set only changes the
// person's own checkout.
var leanTools = map[string]bool{
	"agents_md": true, "project_list": true, "project_board": true, "document_search": true, "for_you": true,
	"document_read": true, "thread_get": true, "sequence_next": true, "dump_capture": true,
	"team_list": true, "cycle_cut": true, "cycle_summary": true, "todo_list": true,
	"checkout_get": true, "checkout_set": true,
}

var workExtra = map[string]bool{
	"team_context": true, "bet_lookup": true, "inventory_list": true,
	"artifact_create": true, "artifact_append": true, "artifact_read": true, "artifact_wait": true, "artifact_handoff": true,
	"bubble_create": true, "thread_create": true, "document_edit": true, "thread_update": true, "evidence_add": true,
	"work_open": true, "submit_review": true, "report_collect": true,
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

// add applies the current description, schema, and annotations to mcp.AddTool.
func add[In, Out any](tb *toolbox, group string, kind toolKind, title string, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	// Descriptions are written in English and rendered in the instance's
	// language (i18n catalogue); published overrides still take precedence.
	desc := i18n.T(tb.lang, t.Description)
	if f := toolFeature(t.Name); f != "" && tb.on != nil && !tb.on[f] {
		return // its feature is off for this caller: not listed, not callable
	}
	allowed := leanTools[t.Name]
	if tb.profile == bubble.ProfileWork {
		allowed = (allowed && t.Name != "thread_get") || workExtra[t.Name]
	}
	if tb.profile != bubble.ProfileFull && !allowed {
		return // outside the token's surface: not listed, not callable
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
	if promptApp == nil {
		// The warm build uses English and registers every canonical tool. The
		// reference is separate from what MCP sends, so it costs no agent context.
		schema, _ := t.InputSchema.(*jsonschema.Schema)
		example := toolExamples[t.Name]
		bubble.RegisterToolPrompt(t.Name, group, desc, func(lang string) *bubble.ToolReference {
			var input *jsonschema.Schema
			if schema != nil {
				input = schema.CloneSchemas()
				localize(input, lang)
			}
			return &bubble.ToolReference{InputSchema: input, ReadOnly: kind == reads, Destructive: kind == destroys, ToolExample: example}
		})
	}
	t.Title = title
	t.Annotations = a
	mcp.AddTool(tb.s, t, h)
	tb.entries = append(tb.entries, toolEntry{name: t.Name, kind: kind})
	// The Dump was the inbox: its tools answer to their old names for one
	// release, unlisted in the catalogue, so agents set up before keep working.
	// A lean token is newer than the rename: no old names.
	if rest, ok := strings.CutPrefix(t.Name, "dump_"); ok && tb.profile == bubble.ProfileFull {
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

// none is the input of a tool that takes no arguments.
type none struct{}

func build(on map[string]bool, lang, profile string) (*mcp.Server, *toolbox) {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "bubble-work",
		Version: "3",
	}, nil)
	tb := &toolbox{s: s, on: on, lang: lang, profile: profile}
	// `instructions` per caller (release.go): the loader that arrives with every
	// session without relying on the model remembering `agents_md`.
	s.AddReceivingMiddleware(instructionsMiddleware(tb))

	// Clients that list MCP prompts can open the same live guide there.
	s.AddPrompt(&mcp.Prompt{
		Name:        "bubble-work",
		Description: i18n.T(lang, "The short live Bubble Work guide and department guidelines."),
	}, func(ctx context.Context, _ *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, err
		}
		r, err := releaseFor(c.app, c.auth, "", tb)
		if err != nil {
			return nil, err
		}
		return &mcp.GetPromptResult{
			Description: "Bubble Work",
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: r.body},
			}},
		}, nil
	})

	addGuideTools(tb)
	addProjectTools(tb)
	addBubbleTools(tb)
	addThreadTools(tb)
	addAttachmentTools(tb)
	addDocumentTools(tb)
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
