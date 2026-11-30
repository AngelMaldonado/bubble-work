package mcpapi

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The `agents_md` release for this connection's profile and role.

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
	key := "agents_guide"
	switch tb.profile {
	case bubble.ProfileWork:
		key = "agents_guide_work"
	case bubble.ProfileLean:
		key = "agents_guide_lean"
	}
	body := strings.TrimSpace(bubble.SystemPrompt(app, "agents_orientation")) + "\n\n" +
		strings.TrimSpace(bubble.CutGuide(bubble.SystemPrompt(app, key), tb.on)) + "\n\n---\n\n" +
		i18n.Sprintf(lang, "# The department's way of working (%s)", doc.Role) + "\n\n" + doc.Content + "\n"
	return agentsRelease{doc: doc, body: body, id: bubble.Fingerprint(body), lang: lang}, nil
}

// agentsHead is the first line of `agents_md`.
func agentsHead(r agentsRelease) string {
	if r.doc.Version == "" {
		return i18n.Sprintf(r.lang, "AGENTS.md (%s) · release %s · shared default guidelines", r.doc.Role, r.id)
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
