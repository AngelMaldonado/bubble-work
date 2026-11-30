package bubble

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

// Prompts: the read-only catalog of what the AI is told.
//
// Three groups, one screen:
//   - Agentes: the two AGENTS.md, which already lived in `agents_md`;
//   - Sistema: the embedded documents (agents_guide, markdown, grill,
//     ephemeral_markdown, connect);
//   - Tools: the description of every MCP tool, which is what an agent reads
//     to decide whether and how to call it.
//
// The embedded text stays as the ORIGINAL. An edit is a row in
// `prompt_versions`; the newest row for a key wins, and a `reset` row means
// "back to the original". Nobody edits or deletes a row.

// PromptDef is one entry of the registry. Title and Hint are English source,
// rendered in the reader's language by `in`.
type PromptDef struct {
	Key           string `json:"key"`
	Title         string `json:"title"`
	Group         string `json:"group"`
	Category      string `json:"category,omitempty"`
	CategoryLabel string `json:"category_label,omitempty"`
	Hint          string `json:"hint"`
	def           func() string
	tool          func(lang string) *ToolReference
}

// toolHint is a tool prompt's hint; the tool name is its argument.
const toolHint = "The description of the tool `%s`: what an agent reads to decide whether to call it and how."

// in is the entry with its title and hint in a language.
func (d PromptDef) in(lang string) PromptDef {
	if d.Category != "" {
		d.CategoryLabel = i18n.T(lang, d.Category)
	}
	if d.tool != nil {
		d.Hint = i18n.Sprintf(lang, toolHint, d.Title)
		return d
	}
	d.Title, d.Hint = i18n.T(lang, d.Title), i18n.T(lang, d.Hint)
	return d
}

var (
	promptMu   sync.RWMutex
	promptDefs = map[string]PromptDef{}
	// bumped on every saved version: the MCP server rebuilds its tool
	// descriptions when it sees a new number.
	promptGen atomic.Int64
)

func init() {
	for _, d := range []PromptDef{
		{Key: "agents/planner", Title: "AGENTS.md (planner)", Group: "agentes",
			Hint: "The way of working the lead's agent reads (`agents_md`)."},
		{Key: "agents/operators", Title: "AGENTS.md (operators)", Group: "agentes",
			Hint: "The way of working the agent of whoever operates reads (`agents_md`)."},
		{Key: "agents_orientation", Title: "Agent orientation", Group: "sistema", def: func() string { return prompts.Text(prompts.Lang(), "agent-orientation.md") },
			Hint: "The common opening of every `agents_md` answer."},
		// Keep the existing profile keys so published edits still apply.
		{Key: "agents_guide", Title: "Agent guide (Full)", Group: "sistema", def: func() string { return prompts.Text(prompts.Lang(), "bubble-work-full.md") },
			Hint: "Profile-specific guidance in `agents_md` for Full, Work or Lean."},
		{Key: "agents_guide_work", Title: "Agent guide (Work)", Group: "sistema", def: func() string { return prompts.Text(prompts.Lang(), "bubble-work-work.md") },
			Hint: "Profile-specific guidance in `agents_md` for Full, Work or Lean."},
		{Key: "agents_guide_lean", Title: "Agent guide (Lean)", Group: "sistema", def: func() string { return prompts.Text(prompts.Lang(), "bubble-work-lean.md") },
			Hint: "Profile-specific guidance in `agents_md` for Full, Work or Lean."},
		{Key: "agents_reference", Title: "Agent reference", Group: "sistema", def: func() string { return prompts.Guide() },
			Hint: "The detailed Bubble Work reference, read on demand rather than included in `agents_md`."},
		{Key: "collect", Title: "Checkout collect", Group: "sistema", def: func() string { return prompts.Collect() },
			Hint: "What the AI on a person's machine reads to draft their Report from git, their AI sessions and their thread copies. The shape of the answer is fixed by the server."},
		{Key: "instructions", Title: "MCP server instructions", Group: "sistema", def: func() string { return prompts.Instructions() },
			Hint: "What the client puts in the agent's context in EVERY session, without the model having to remember (the `instructions` field of `initialize`). At most 2 048 characters once filled in: Claude Code cuts the rest. Carries `{{release}}`, `{{role}}` and `{{connect}}`."},
		{Key: "markdown", Title: "Writing markdown", Group: "sistema", def: func() string { return prompts.Markdown() },
			Hint: "On-demand reference for language, document shape and what is rendered."},
		{Key: "grill", Title: "Grilling protocol", Group: "sistema", def: func() string { return prompts.Grill() },
			Hint: "Comes in the answer of `artifact_create(kind: grill)`: how an agent grills through Bubble."},
		{Key: "ephemeral_markdown", Title: "Ephemeral Markdown documents", Group: "sistema", def: func() string { return prompts.EphemeralMarkdown() },
			Hint: "Comes in the answer of `artifact_create(kind: markdown)`: published by the agent, read for a while in Bubble."},
		{Key: "grill_me", Title: "Grill Me · planning", Group: "in_app", Category: "Grill Me", def: func() string { return prompts.GrillMe() },
			Hint: "What the server's AI reads in a planning Grill Me session (the map by area). Carries `{{person}}`, `{{team}}`, `{{date}}`, `{{sequence}}`, `{{sequence_hint}}` and `{{lead_hint}}`. `{{grill_guidelines}}` inserts the shared Grill Me skill guidelines."},
		{Key: "grill_me_spec", Title: "Grill Me · task spec", Group: "in_app", Category: "Grill Me", def: func() string { return prompts.GrillMeSpec() },
			Hint: "Grill Me's spec mode: grills about a task and writes its thread's document (or edits, if it exists). Same placeholders as planning."},
		{Key: "grill_me_chat", Title: "Grill Me · just chat", Group: "in_app", Category: "Grill Me", def: func() string { return prompts.GrillMeChat() },
			Hint: "Grill Me's read-only conversation mode. It uses the shared skill guidelines when asked to grill, without creating a proposal. Same placeholders as planning."},
		{Key: "watcher_wrap", Title: "Watcher · wrap-up", Group: "in_app", Category: "Watcher", def: func() string { return prompts.WatcherWrap() },
			Hint: "What the Watcher reads to wrap up a team's window of work, before the personalization. Carries `{{team}}`, `{{from}}`, `{{to}}` and `{{period}}`; the gathered work comes as JSON after it."},
		{Key: "watcher_assess", Title: "Watcher · assessment", Group: "in_app", Category: "Watcher", def: func() string { return prompts.WatcherAssess() },
			Hint: "What the Watcher reads to decide each person's factor (−1, 0 or +1 over their fury) and, if it is on, the lead summary. Carries `{{team}}`, `{{from}}`, `{{to}}`, `{{period}}`, `{{strictness}}` and `{{lead_summary}}`; the wrap-up comes as JSON after it."},
		{Key: "watcher_member", Title: "Watcher · member message", Group: "in_app", Category: "Watcher", def: func() string { return prompts.WatcherMember() },
			Hint: "What the Watcher reads to write each member their wrap-up, in their tone (their SOUL.md). Carries `{{person}}`, `{{from}}`, `{{to}}` and `{{soul}}`; their part of each team's wrap-up comes as JSON after it. A person who reads the app in another language gets that language's built-in text."},
		{Key: "dumper_label", Title: "Dumper · label an item", Group: "in_app", Category: "Dumper", def: func() string { return prompts.DumperLabel() },
			Hint: "What the Dumper reads to describe a new Dump item: its title, kind, summary, team, whether it repeats a neighbour and its theme. Carries `{{team}}`; the item, its neighbours, the themes and the teams come as JSON after it."},
		{Key: "dumper_reorg", Title: "Dumper · tidy the themes", Group: "in_app", Category: "Dumper", def: func() string { return prompts.DumperReorg() },
			Hint: "What the Dumper reads once a day to merge and rename a team's themes. Carries `{{team}}`; the themes and their items' titles come as JSON after it. Themes a person named or pinned are never touched."},
		{Key: "ai_edit", Title: "Edit with AI", Group: "in_app", Category: "Editing", def: func() string { return prompts.AiEdit() },
			Hint: "What the model reads when a person edits a document with AI (the bar under every Markdown editor). Carries `{{scope}}` (the whole document, or only a marked passage) and `{{target}}` (what `text` holds); the request and the document come after it."},
		{Key: "connect", Title: "Connect prompt", Group: "sistema", def: func() string { return prompts.Connect() },
			Hint: "What a person copies to connect their AI. Carries `{{url}}`, `{{token}}` and `{{version}}`, and the section the agent installs in its CLAUDE.md / AGENTS.md (the ```markdown block). Changing that section ages the installations; changing the rest does not."},
	} {
		promptDefs[d.Key] = d
	}
}

// ToolReference combines the callable schema and a fictional request/result example.
// Examples show relevant fields only. They are never executed by Prompts.
type ToolReference struct {
	InputSchema any  `json:"input_schema"`
	ReadOnly    bool `json:"read_only"`
	Destructive bool `json:"destructive"`
	ToolExample
}

type ToolExample struct {
	Arguments json.RawMessage `json:"arguments"`
	Result    json.RawMessage `json:"result"`
	Format    string          `json:"format,omitempty"` // default: JSON encoded in a text block
}

// RegisterToolPrompt records an MCP tool's built-in description and reference.
func RegisterToolPrompt(name, category, description string, reference func(lang string) *ToolReference) {
	promptMu.Lock()
	defer promptMu.Unlock()
	promptDefs["tool/"+name] = PromptDef{
		Key: "tool/" + name, Title: name, Group: "tools", Category: category,
		tool: reference,
		def:  func() string { return description },
	}
}

// RegisterSkillPrompt shows the exact installed skill.
func RegisterSkillPrompt(name, title string, markdown func() string) {
	promptMu.Lock()
	defer promptMu.Unlock()
	promptDefs["skill/"+name] = PromptDef{
		Key: "skill/" + name, Title: title, Group: "skills",
		Hint: "The exact skill shipped by this instance. Install it from Settings → Tokens.",
		def:  markdown,
	}
}

// PromptsGen changes when a version is added to either prompt collection.
func PromptsGen() int64 { return promptGen.Load() }

func promptDef(key string) (PromptDef, bool) {
	promptMu.RLock()
	defer promptMu.RUnlock()
	d, ok := promptDefs[key]
	return d, ok
}

func fingerprint(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func latestVersion(app core.App, key string) *core.Record {
	rows, err := app.FindRecordsByFilter("prompt_versions", "key = {:k}", "-created", 1, 0, dbx.Params{"k": key})
	if err != nil || len(rows) == 0 {
		return nil
	}
	return rows[0]
}

// Prompt is the text in force for a system or tool key: the newest edit, or
// the original when there is none or the newest says "reset".
func Prompt(app core.App, key, original string) string {
	if app == nil {
		return original
	}
	if r := latestVersion(app, key); r != nil && !r.GetBool("reset") {
		return r.GetString("content")
	}
	return original
}

// PromptView is a prompt as the screen shows it.
type PromptView struct {
	PromptDef
	Content  string `json:"content"`
	Original string `json:"original"`
	// edited: an edit is in force. stale: the original changed in the binary
	// after that edit was written.
	Edited  bool   `json:"edited"`
	Stale   bool   `json:"stale"`
	Updated string `json:"updated,omitempty"`
	Author  string `json:"author,omitempty"`
	// Kept for older clients. The catalog is read-only.
	Editable      bool           `json:"editable"`
	ToolReference *ToolReference `json:"tool_spec,omitempty"`
}

func authorName(app core.App, id string) string {
	u, err := app.FindRecordById("users", id)
	if err != nil {
		return ""
	}
	if n := u.GetString("display_name"); n != "" {
		return n
	}
	return u.GetString("email")
}

func promptView(app core.App, auth *core.Record, d PromptDef, lang string, withText bool) PromptView {
	v := PromptView{PromptDef: d}
	if d.Group == "skills" {
		if withText {
			v.Original = d.def()
			v.Content = v.Original
		}
		return v
	}
	if strings.HasPrefix(d.Key, "agents/") {
		doc, _ := ReadAgents(app, auth, strings.TrimPrefix(d.Key, "agents/"))
		v.Edited = doc.Version != ""
		v.Updated, v.Author = doc.Created, doc.Author
		if withText {
			v.Content = doc.Content
		}
		return v
	}
	orig := d.def()
	if d.tool != nil {
		orig = i18n.T(InstanceLang(app), orig)
		if withText {
			v.ToolReference = d.tool(lang)
		}
	}
	if withText {
		v.Original = orig
		v.Content = orig
	}
	if r := latestVersion(app, d.Key); r != nil {
		v.Updated = r.GetDateTime("created").String()
		v.Author = authorName(app, r.GetString("author"))
		if !r.GetBool("reset") {
			v.Edited = true
			v.Stale = r.GetString("base") != fingerprint(orig)
			if withText {
				v.Content = r.GetString("content")
			}
		}
	}
	return v
}

func registerPrompts(app core.App) {
	app.OnRecordAfterCreateSuccess("prompt_versions", "agents_md").BindFunc(func(e *core.RecordEvent) error {
		promptGen.Add(1)
		return e.Next()
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/prompts", func(e *core.RequestEvent) error {
			if !isPersonAuth(e.Auth) {
				return e.UnauthorizedError("sign in first", nil)
			}
			promptMu.RLock()
			defs := make([]PromptDef, 0, len(promptDefs))
			for _, d := range promptDefs {
				defs = append(defs, d)
			}
			promptMu.RUnlock()
			// Agent guidelines, then system documents in a fixed order, then tools by name.
			rank := map[string]int{"agents/planner": 0, "agents/operators": 1, "instructions": 2, "agents_orientation": 3,
				"agents_guide_work": 4, "agents_guide": 5, "agents_guide_lean": 6, "agents_reference": 7,
				"markdown": 8, "grill": 9, "ephemeral_markdown": 10, "connect": 11}
			sort.Slice(defs, func(i, j int) bool {
				ri, iok := rank[defs[i].Key]
				rj, jok := rank[defs[j].Key]
				switch {
				case iok && jok:
					return ri < rj
				case iok != jok:
					return iok
				}
				return defs[i].Key < defs[j].Key
			})
			lang := RequestLang(e)
			out := make([]PromptView, 0, len(defs))
			for _, d := range defs {
				if !mayRead(e.Auth, d.Key) {
					continue
				}
				out = append(out, promptView(e.App, e.Auth, d.in(lang), lang, false))
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth())

		se.Router.GET("/api/prompt", func(e *core.RequestEvent) error {
			if !isPersonAuth(e.Auth) {
				return e.UnauthorizedError("sign in first", nil)
			}
			d, ok := promptDef(e.Request.URL.Query().Get("key"))
			if !ok || !mayRead(e.Auth, d.Key) {
				return e.NotFoundError("no such prompt", nil)
			}
			lang := RequestLang(e)
			return e.JSON(http.StatusOK, promptView(e.App, e.Auth, d.in(lang), lang, true))
		}).Bind(apis.RequireAuth())

		se.Router.POST("/api/prompt", func(e *core.RequestEvent) error {
			return Fail(e, Forbidden(i18n.Errorf("Prompts is read-only")))
		}).Bind(apis.RequireAuth())
		return se.Next()
	})
}

// mayRead: the planner's AGENTS.md is the lead's, as it was before Prompts.
// Everything else is readable by anybody who works here — it is what their
// own agent is told.
func mayRead(auth *core.Record, key string) bool {
	return key != "agents/planner" || isGlobalLead(auth)
}

// guard against a key typo at a call site: the defaults are known.
func mustPrompt(key string) string {
	d, ok := promptDef(key)
	if !ok || d.def == nil {
		panic(fmt.Sprintf("no built-in prompt %q", key))
	}
	return d.def()
}

// SystemPrompt is the text in force for one of the embedded documents.
func SystemPrompt(app core.App, key string) string { return Prompt(app, key, mustPrompt(key)) }

// guideMark is a line that opens (`<!-- if:code,inventory -->`) or closes
// (`<!-- end -->`) a block of the guide that only applies when one of those
// features is on.
var guideMark = regexp.MustCompile(`^\s*<!--\s*(?:if:([a-z,]+)|end)\s*-->\s*$`)

// CutGuide fits the agent guide to what a caller can use: a block marked for
// features keeps its lines only when one of them is on. `on` nil keeps every
// block. A mark naming something that is not a switch (any more: a guide a
// lead edited may still mark the sequence or My space, which are always on
// now) counts as on. The marks themselves never reach the agent.
func CutGuide(text string, on map[string]bool) string {
	var out []string
	var stack []bool
	keep := func() bool {
		for _, k := range stack {
			if !k {
				return false
			}
		}
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		if m := guideMark.FindStringSubmatch(line); m != nil {
			if m[1] == "" {
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				continue
			}
			any := on == nil
			for _, f := range strings.Split(m[1], ",") {
				any = any || on[f] || !isTeamFeature(f)
			}
			stack = append(stack, any)
			continue
		}
		if keep() {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
