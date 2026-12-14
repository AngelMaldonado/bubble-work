package apitest_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// A new token opens Work; explicitly selected Lean and Full keep their surfaces.
func TestTokenProfiles(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	leadID, _ := s.person("lead@bubble.test", "Lead", "lead")
	issue := func(profile string) (id, plain string) {
		body := map[string]any{"name": "agent " + profile}
		if profile != "" {
			body["profile"] = profile
		}
		out := s.obj(200, "POST", "/api/tokens", alice, body)
		return out["id"].(string), "Bearer " + out["token"].(string)
	}
	workID, work := issue("")
	leanID, lean := issue("lean")
	_, full := issue("full")
	lean2ID, lean2 := issue("lean")
	sorted := func(tok string) []string { n := s.tools(tok); slices.Sort(n); return n }
	want := []string{"agents_md", "checkout_get", "checkout_set", "cycle_cut", "cycle_summary", "document_read", "document_search", "dump_capture", "for_you", "project_board",
		"project_list", "sequence_next", "team_list", "thread_get", "todo_list"}

	t.Run("an explicit Lean token lists only the lean set", func(t *testing.T) {
		if got := sorted(lean); !slices.Equal(got, want) {
			t.Errorf("lean tools/list is %v,\nwant %v", got, want)
		}
		if got := sorted(lean2); !slices.Equal(got, want) {
			t.Errorf("explicit lean lists %v", got)
		}
	})
	t.Run("the default Work profile supports a full delivery loop", func(t *testing.T) {
		all := append(slices.DeleteFunc(slices.Clone(want), func(name string) bool { return name == "thread_get" }),
			"artifact_append", "artifact_create", "artifact_handoff", "artifact_read", "artifact_wait", "bet_lookup", "bubble_create",
			"document_edit", "evidence_add", "inventory_list", "report_collect", "submit_review", "team_context", "thread_create", "thread_update", "work_open")
		slices.Sort(all)
		if got := sorted(work); !slices.Equal(got, all) {
			t.Errorf("Work tools/list is %v, want %v", got, all)
		}
		list := s.obj(200, "GET", "/api/collections/agent_tokens/records/"+workID, alice, nil)
		if list["profile"] != "work" {
			t.Errorf("stored profile: %v", list["profile"])
		}
	})
	t.Run("a full token lists every tool, as a browser session does", func(t *testing.T) {
		if got := sorted(full); !slices.Equal(got, sorted(alice)) {
			t.Errorf("full lists %d tools, the session %d", len(got), len(sorted(alice)))
		}
	})
	t.Run("a lean token reads its teams' cycles and how one ended (BubbleBar)", func(t *testing.T) {
		var out struct {
			Teams []map[string]any `json:"teams"`
		}
		if err := json.Unmarshal([]byte(s.toolText(lean, "team_list", nil)), &out); err != nil || len(out.Teams) == 0 {
			t.Fatalf("team_list: %v %v", err, out)
		}
		tm := out.Teams[0]
		for _, k := range []string{"cycle_start", "cycle_weeks", "cooldown_weeks", "ending_days", "implicit"} {
			if _, ok := tm[k]; !ok {
				t.Errorf("team_list has no %s: %v", k, tm)
			}
		}
		var cut struct {
			Cycle int `json:"cycle"`
			Stats struct {
				Bets struct{ Done, Open int } `json:"bets"`
			} `json:"stats"`
		}
		text := s.toolText(lean, "cycle_cut", map[string]any{"team": tm["name"], "cycle": 1})
		if err := json.Unmarshal([]byte(text), &cut); err != nil || cut.Cycle != 1 {
			t.Errorf("cycle_cut by the team's name: %v %s", err, text)
		}
	})
	t.Run("a lean token cannot call a tool it does not list", func(t *testing.T) {
		m := s.mcp(lean, "tools/call", map[string]any{"name": "thread_create", "arguments": map[string]any{"project": "x", "name": "y"}})
		res, _ := m["result"].(map[string]any)
		if m["error"] == nil && (res == nil || res["isError"] != true) {
			t.Errorf("thread_create answered a lean token: %v", m)
		}
	})
	t.Run("each connection reads only the live orientation, its profile and role", func(t *testing.T) {
		for _, p := range []struct{ token, note, key string }{
			{lean, "It cannot edit threads over MCP", "agents_guide_lean"},
			{work, "Work supports routine delivery", "agents_guide_work"},
			{full, "Full includes pitch drafting", "agents_guide"},
		} {
			g := s.toolText(p.token, "agents_md", nil)
			if len(g) > 2500 || !strings.Contains(g, "Load team context when planning") || !strings.Contains(g, p.note) ||
				strings.Count(g, "Batch routine progress") != 1 || strings.Contains(g, "Tools by category") || strings.Contains(g, "bubble-work connect") {
				t.Errorf("%s unexpectedly returned:\n%s", p.key, g)
			}
			if got := s.toolText(p.token, "agents_md", map[string]any{"compact": true}); got != g {
				t.Errorf("legacy compact flag changed the guide for %s", p.key)
			}

			custom := "# Published profile guide for " + p.key
			s.obj(200, "POST", "/api/collections/prompt_versions/records", s.su,
				map[string]any{"key": p.key, "content": custom, "author": leadID})
			got := s.toolText(p.token, "agents_md", nil)
			if !strings.Contains(got, custom) || strings.Contains(got, p.note) {
				t.Errorf("%s did not honor its published override:\n%s", p.key, got)
			}
			s.obj(200, "POST", "/api/collections/prompt_versions/records", s.su,
				map[string]any{"key": p.key, "reset": true, "author": leadID})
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
		if r["operators_lean"] == nil || r["operators_lean"] == r["operators"] || r["operators_work"] == nil || r["operators_work"] == r["operators_lean"] {
			t.Errorf("releases: %v", r)
		}
	})
}
