package bubble

import (
	"strings"
	"time"
	"unicode/utf16"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Releases of what an agent reads, and what the server sees each one has.
//
// Three versions, all fingerprints of the text in force, so they do not change
// on restart and change when the corresponding text changes:
//
//   - the RELEASE of `agents_md`, computed by `mcpapi` from the orientation,
//     profile guidance and department guidelines for the connection;
//   - that of the SECTION the connect prompt installs in the agent's
//     `CLAUDE.md` / `AGENTS.md` (`ConnectVersion`). It is marked in the section
//     and in the `X-Bubble-Connect` header of its configuration;
//   - `instructions`, which has no version of its own: it says the other two.
//
// Rejected: a number that goes up on save. `promptGen` already exists, but it
// lives in memory and goes back to zero on every start, and a sequential
// number would have to be stored apart so as not to repeat. A fingerprint is
// not stored: it is recomputed.

// AgentTokenKey is where `agentTokenAuth` leaves the id of the agent token that
// opened this request; empty if it came in with a browser session.
const AgentTokenKey = "bubbleAgentToken"

// ConnectHeader is the header an agent uses to say which version of the
// connect prompt it installed.
const ConnectHeader = "X-Bubble-Connect"

// InstructionsLimit: Claude Code cuts an MCP server's `instructions` to 2 048
// characters (UTF-16, as JavaScript counts), without warning.
const InstructionsLimit = 2048

// Fingerprint is a text's short fingerprint.
func Fingerprint(s string) string { return fingerprint(s) }

// sectionOf is the section the agent installs: the first ```markdown block
// of the connect prompt. Empty if the lead removed it.
func sectionOf(tpl string) string {
	const open, close = "```markdown\n", "\n```"
	i := strings.Index(tpl, open)
	if i < 0 {
		return ""
	}
	rest := tpl[i+len(open):]
	j := strings.Index(rest, close)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

// ConnectVersion is the version of the section the connect prompt installs:
// the fingerprint of the section NOT filled in. Editing the prose around it
// ages no installation; editing the section does. With no section, the
// fingerprint of the whole prompt.
func ConnectVersion(app core.App) string {
	tpl := SystemPrompt(app, "connect")
	if sec := sectionOf(tpl); sec != "" {
		return fingerprint(sec)
	}
	return fingerprint(tpl)
}

// ConnectText is the connect prompt with its version filled in. `{{url}}` and
// `{{token}}` stay: the browser fills them.
func ConnectText(app core.App) string {
	return strings.ReplaceAll(SystemPrompt(app, "connect"), "{{version}}", ConnectVersion(app))
}

// ConnectSection is the section in force, with its version, as the agent
// writes it in its instructions (with `<SLUG>` to fill).
func ConnectSection(app core.App) string { return sectionOf(ConnectText(app)) }

func fillInstructions(tpl, role, release, connect string) string {
	return strings.NewReplacer("{{release}}", release, "{{role}}", role, "{{connect}}", connect).Replace(tpl)
}

// utf16Len counts as the client counts.
func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// Instructions fills the release metadata. Cap legacy overrides here rather
// than letting the client truncate the text blindly.
func Instructions(app core.App, role, release string) string {
	s := fillInstructions(SystemPrompt(app, "instructions"), role, release, ConnectVersion(app))
	if utf16Len(s) <= InstructionsLimit {
		return s
	}
	r := []rune(s)
	for utf16Len(string(r)) > InstructionsLimit-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// ---- what is seen of each agent ----
//
// Direct writes, like `last_used_at`: saving the record would fire hooks and
// realtime to say the same thing again. And only when something changes.

// NoteAgentClient stores the `clientInfo` of an `initialize`.
func NoteAgentClient(app core.App, tokenID, client string) {
	client = strings.TrimSpace(client)
	if tokenID == "" || client == "" {
		return
	}
	if r := []rune(client); len(r) > 120 {
		client = string(r[:120])
	}
	_, _ = app.DB().NewQuery("UPDATE agent_tokens SET client = {:c} WHERE id = {:id} AND client IS NOT {:c}").
		Bind(dbx.Params{"c": client, "id": tokenID}).Execute()
}

// NoteAgentRelease stores the `agents_md` release it was handed.
func NoteAgentRelease(app core.App, tokenID, role, release string) {
	if tokenID == "" || release == "" {
		return
	}
	stamp, _ := types.ParseDateTime(time.Now())
	_, _ = app.DB().NewQuery("UPDATE agent_tokens SET release_read = {:r}, release_role = {:role}, release_read_at = {:t} WHERE id = {:id}").
		Bind(dbx.Params{"r": release, "role": role, "t": stamp.String(), "id": tokenID}).Execute()
}

// cleanVersion: a version is short and made of letters, digits, `.`, `-` or
// `_`. Anything else is discarded: it is a header a model writes.
func cleanVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 32 {
		return ""
	}
	for _, c := range v {
		ok := c == '.' || c == '-' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !ok {
			return ""
		}
	}
	return v
}

// noteConnectHeader stores the install version the agent sends.
func noteConnectHeader(app core.App, tok *core.Record, raw string) {
	v := cleanVersion(raw)
	if v == "" || v == tok.GetString("connect_version") {
		return
	}
	_, _ = app.DB().NewQuery("UPDATE agent_tokens SET connect_version = {:v} WHERE id = {:id}").
		Bind(dbx.Params{"v": v, "id": tok.Id}).Execute()
}
