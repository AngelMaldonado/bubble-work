package mcpapi

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The `agents_md` release and what the server sees each agent holds.
//
// It lives here and not in `bubble` because the tool table is part of what the
// agent reads, and the table comes from this package's registry.

// agentsRelease is what `agents_md` returns to a role, without the header, and
// its fingerprint. The department's way of working goes AT THE END: the last
// thing the agent reads is what prevails.
type agentsRelease struct {
	doc  bubble.AgentsDoc
	body string
	id   string
	// the language it was written in: the toolbox's
	lang string
}

func releaseFor(app core.App, auth *core.Record, role string, tb *toolbox) (agentsRelease, error) {
	doc, err := bubble.ReadAgents(app, auth, role)
	if err != nil {
		return agentsRelease{}, err
	}
	lang := tb.lang
	dept := i18n.T(lang, "The lead has not written this role's way of working yet. Follow the guide and each project's `README.md`.")
	if doc.Version != "" {
		dept = doc.Content
	}
	var body string
	if tb.lean {
		// The short guide: what is here and how to find it. Writing goes
		// through `bw`, so neither the long guide nor how to write markdown.
		body = bubble.CutGuide(bubble.SystemPrompt(app, "agents_guide_lean"), tb.on) + "\n\n" +
			catalog(lang, tb.entries) + "\n---\n\n"
	} else {
		body = bubble.CutGuide(bubble.SystemPrompt(app, "agents_guide"), tb.on) + "\n\n" +
			catalog(lang, tb.entries) + "\n---\n\n" +
			bubble.SystemPrompt(app, "markdown") + "\n\n---\n\n"
	}
	body += sectionNote(app, lang) +
		i18n.Sprintf(lang, "# The department's way of working (%s)", doc.Role) + "\n\n" + dept + "\n"
	return agentsRelease{doc: doc, body: body, id: bubble.Fingerprint(body), lang: lang}, nil
}

// sectionNote brings the current section the connection prompt installs, so an
// agent with an old one replaces it without anybody pasting anything again.
// It only REPLACES: an agent without that section (pi injects it another way)
// has no reason to write it.
func sectionNote(app core.App, lang string) string {
	sec := bubble.ConnectSection(app)
	if sec == "" {
		return ""
	}
	v := bubble.ConnectVersion(app)
	return i18n.Sprintf(lang, "## Your «Bubble Work» section (current: `%s`)\n\n"+
		"If your project instructions (`CLAUDE.md`, `AGENTS.md`, `.cursorrules`…) have a «Bubble Work» section "+
		"that does not mark `bubble-work connect %s`, replace it WHOLE with this one, keeping the project it already "+
		"had in place of `<SLUG>`. If they have none, do not add it on your own. If your MCP configuration "+
		"carries the header `%s`, set it to `%s` (it takes effect on reconnecting).\n\n", v, v, bubble.ConnectHeader, v) +
		"```markdown\n" + sec + "\n```\n\n---\n\n"
}

// agentsHead is the first line of `agents_md`.
func agentsHead(r agentsRelease) string {
	if r.doc.Version == "" {
		return i18n.Sprintf(r.lang, "AGENTS.md (%s) · release %s · the department has not written any version yet", r.doc.Role, r.id)
	}
	return i18n.Sprintf(r.lang, "AGENTS.md (%s) · release %s · version %s · %s · by %s",
		r.doc.Role, r.id, r.doc.Version, r.doc.Created, r.doc.Author)
}

// clientOf is the «name version» of the `clientInfo` the client sent when
// connecting, if this session has it.
func clientOf(s mcp.Session) string {
	ss, ok := s.(*mcp.ServerSession)
	if !ok || ss == nil {
		return ""
	}
	p := ss.InitializeParams()
	if p == nil || p.ClientInfo == nil {
		return ""
	}
	return strings.TrimSpace(p.ClientInfo.Name + " " + p.ClientInfo.Version)
}

// instructionsMiddleware puts the caller's `instructions` in the answer to
// `initialize` (and to `discover`, the new protocol), and records their client.
//
// Per person and not fixed on the server: the release depends on the role, and
// the server is one for everybody. Rejected: one server per role, which
// doubled the rebuild on every save to change one line.
func instructionsMiddleware(tb *toolbox) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if err != nil || (method != "initialize" && method != "discover") {
				return res, err
			}
			c, cerr := from(ctx)
			if cerr != nil {
				return res, err
			}
			bubble.NoteAgentClient(c.app, c.token, clientOf(req.GetSession()))
			r, rerr := releaseFor(c.app, c.auth, "", tb)
			if rerr != nil {
				return res, err
			}
			text := bubble.Instructions(c.app, r.doc.Role, r.id)
			switch v := res.(type) {
			case *mcp.InitializeResult:
				v.Instructions = text
			case *mcp.DiscoverResult:
				v.Instructions = text
			}
			return res, err
		}
	}
}

// releases are the current releases, so Settings → Tokens can compare what
// each agent read with what there is.
func releases(app core.App, auth *core.Record, tb *toolbox) map[string]string {
	out := map[string]string{"connect": bubble.ConnectVersion(app)}
	for _, role := range []string{"operators", "planner"} {
		if r, err := releaseFor(app, auth, role, tb); err == nil {
			out[role] = r.id
		}
	}
	return out
}
