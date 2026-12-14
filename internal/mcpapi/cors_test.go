package mcpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

func preflight(t *testing.T, origin string) http.Header {
	t.Helper()
	req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	rec := httptest.NewRecorder()
	e := &core.RequestEvent{}
	e.Request, e.Response = req, rec
	if err := mcpCORS(corsOrigins(" https://asap.example/ , http://other.example")).Func(e); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}
	return rec.Header()
}

func TestMCPCORSPreflight(t *testing.T) {
	h := preflight(t, "https://asap.example")
	for k, want := range map[string]string{
		"Access-Control-Allow-Origin":          "https://asap.example",
		"Access-Control-Allow-Private-Network": "true",
		"Access-Control-Max-Age":               "600",
		"Access-Control-Allow-Methods":         "POST, GET, DELETE, OPTIONS",
	} {
		if got := h.Get(k); got != want {
			t.Errorf("allowed origin: %s = %q, want %q", k, got, want)
		}
	}
	if h.Get("Access-Control-Allow-Credentials") != "" {
		t.Error("allowed origin: credentials must never be allowed")
	}

	h = preflight(t, "https://evil.example")
	for k := range h {
		if len(k) > 14 && k[:14] == "Access-Control" {
			t.Errorf("unlisted origin got %s: %q", k, h.Get(k))
		}
	}
}
