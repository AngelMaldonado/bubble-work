package mcpapi

import (
	"net/http"
	"os"
	"strings"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/router"
)

// CORSOriginsEnv lists the exact origins (comma-separated) whose pages may call
// /mcp from a browser, such as a hosted agent's page relaying to a local
// instance with the person's Bearer token. Empty leaves /mcp as it always was.
const CORSOriginsEnv = "BUBBLE_MCP_CORS_ORIGINS"

const corsMiddlewareID = "bubbleMcpCors"

type mcpRoute = router.Route[*core.RequestEvent]

// corsOrigins parses the variable: exact origins, no wildcard, no patterns.
func corsOrigins(raw string) map[string]bool {
	out := map[string]bool{}
	for _, o := range strings.Split(raw, ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" && o != "*" {
			out[o] = true
		}
	}
	return out
}

// mcpCORS answers CORS for /mcp in place of PocketBase's, which allows every
// origin unless the instance runs with --origins. Only the listed origins get
// headers; any other one gets none and the browser blocks it. No credentials:
// the relay authenticates with a Bearer token, never a cookie. A preflight is
// answered here, before auth, and grants Private Network Access when the
// browser asks (a public page reaching 127.0.0.1).
func mcpCORS(allowed map[string]bool) *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{
		Id:       corsMiddlewareID,
		Priority: apis.DefaultCorsMiddlewarePriority,
		Func: func(e *core.RequestEvent) error {
			h := e.Response.Header()
			h.Add("Vary", "Origin")
			origin := e.Request.Header.Get("Origin")
			ok := origin != "" && allowed[origin]
			if ok {
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Expose-Headers", "mcp-session-id, mcp-protocol-version")
			}
			if e.Request.Method != http.MethodOptions {
				return e.Next()
			}
			if ok {
				h.Set("Access-Control-Allow-Methods", "POST, GET, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "content-type, accept, authorization, mcp-protocol-version, mcp-session-id, last-event-id")
				if e.Request.Header.Get("Access-Control-Request-Private-Network") == "true" {
					h.Set("Access-Control-Allow-Private-Network", "true")
				}
				h.Set("Access-Control-Max-Age", "600")
			}
			return e.NoContent(http.StatusNoContent)
		},
	}
}

// mountMCPCORS replaces PocketBase's CORS on the /mcp routes when the variable
// lists origins, and adds the unauthenticated preflight route. It returns
// false, touching nothing, when the variable is empty.
func mountMCPCORS(se *core.ServeEvent, routes []*mcpRoute) bool {
	allowed := corsOrigins(os.Getenv(CORSOriginsEnv))
	if len(allowed) == 0 {
		return false
	}
	mw := mcpCORS(allowed)
	for _, r := range routes {
		r.Unbind(apis.DefaultCorsMiddlewareId).Bind(mw)
	}
	se.Router.Route(http.MethodOptions, "/mcp", func(e *core.RequestEvent) error {
		return e.NoContent(http.StatusNoContent)
	}).Unbind(apis.DefaultCorsMiddlewareId).Bind(mw)
	return true
}
