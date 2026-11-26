package apitest_test

import (
	"slices"
	"strings"
	"testing"
)

// A token opens the lean surface (a few reads and a capture, the short guide)
// or the full one. New tokens are lean unless they ask; `bw login` issues a
// full one.
func TestTokenProfiles(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	issue := func(profile string) (id, plain string) {
		body := map[string]any{"name": "agent " + profile}
		if profile != "" {
			body["profile"] = profile
		}
		out := s.obj(200, "POST", "/api/tokens", alice, body)
		return out["id"].(string), "Bearer " + out["token"].(string)
	}
	leanID, lean := issue("")
	_, full := issue("full")
	lean2ID, lean2 := issue("lean")
	sorted := func(tok string) []string { n := s.tools(tok); slices.Sort(n); return n }
	want := []string{"agents_md", "document_read", "document_search", "dump_capture", "project_board",
		"project_list", "sequence_next", "thread_get"}

	t.Run("a new token is lean and lists only the lean set", func(t *testing.T) {
		if got := sorted(lean); !slices.Equal(got, want) {
			t.Errorf("lean tools/list is %v,\nwant %v", got, want)
		}
		if got := sorted(lean2); !slices.Equal(got, want) {
			t.Errorf("explicit lean lists %v", got)
		}
	})
	t.Run("a full token lists every tool, as a browser session does", func(t *testing.T) {
		if got := sorted(full); !slices.Equal(got, sorted(alice)) {
			t.Errorf("full lists %d tools, the session %d", len(got), len(sorted(alice)))
		}
	})
	t.Run("a lean token cannot call a tool it does not list", func(t *testing.T) {
		m := s.mcp(lean, "tools/call", map[string]any{"name": "thread_create", "arguments": map[string]any{"project": "x", "name": "y"}})
		res, _ := m["result"].(map[string]any)
		if m["error"] == nil && (res == nil || res["isError"] != true) {
			t.Errorf("thread_create answered a lean token: %v", m)
		}
	})
	t.Run("a lean token reads the short guide", func(t *testing.T) {
		g := s.toolText(lean, "agents_md", map[string]any{})
		if !strings.Contains(g, "the short guide") || strings.Contains(g, "How to start a session") {
			t.Errorf("lean agents_md is not the short guide:\n%.300s", g)
		}
		if f := s.toolText(full, "agents_md", map[string]any{}); !strings.Contains(f, "How to start a session") {
			t.Error("full agents_md lost the long guide")
		}
	})
	t.Run("the token list says each profile", func(t *testing.T) {
		list := s.obj(200, "GET", "/api/collections/agent_tokens/records?filter=id%3D%27"+leanID+"%27", alice, nil)
		items := list["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["profile"] != "lean" {
			t.Errorf("profile on the record: %v", items)
		}
	})
	t.Run("changing the profile changes what it lists", func(t *testing.T) {
		out := s.obj(200, "POST", "/api/tokens/"+lean2ID+"/profile", alice, map[string]any{"profile": "full"})
		if out["profile"] != "full" {
			t.Errorf("answer: %v", out)
		}
		if got := sorted(lean2); slices.Equal(got, want) {
			t.Error("still lean after switching to full")
		}
		if c := s.code("POST", "/api/tokens/"+lean2ID+"/profile", alice, map[string]any{"profile": "huge"}); c != 400 {
			t.Errorf("an unknown profile answered %d", c)
		}
		if c := s.code("POST", "/api/tokens", alice, map[string]any{"name": "x", "profile": "huge"}); c != 400 {
			t.Errorf("creating with an unknown profile answered %d", c)
		}
	})
	t.Run("the releases include the lean guide's", func(t *testing.T) {
		r := s.obj(200, "GET", "/api/agents/release", alice, nil)
		if r["operators_lean"] == nil || r["operators_lean"] == r["operators"] {
			t.Errorf("releases: %v", r)
		}
	})
}
