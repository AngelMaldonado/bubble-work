package apitest_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// `bw login`: a device flow. The person approves in the browser; bw receives
// a full token once, by polling with its device code.
func TestBwLogin(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	start := func() (device, user string) {
		out := s.obj(200, "POST", "/api/bw/login", "", map[string]any{"host": "angel-mbp"})
		device, user = out["device_code"].(string), out["user_code"].(string)
		if !strings.HasSuffix(out["verify_url"].(string), "/bw/"+user) || len(device) != 64 {
			t.Fatalf("start answered %v", out)
		}
		return
	}
	poll := func(device string) (int, map[string]any) {
		c, raw := s.do("POST", "/api/bw/login/poll", "", map[string]any{"device_code": device})
		out := map[string]any{}
		if c == 200 {
			_ = json.Unmarshal(raw, &out)
		}
		return c, out
	}

	t.Run("approved: bw gets a full token, once", func(t *testing.T) {
		device, user := start()
		if _, st := poll(device); st["state"] != "pending" {
			t.Fatalf("before approval: %v", st)
		}
		show := s.obj(200, "GET", "/api/bw/login/"+strings.ToLower(user), alice, nil)
		if show["host"] != "angel-mbp" {
			t.Errorf("the page shows %v", show)
		}
		if c := s.code("POST", "/api/bw/login/"+user+"/approve", "", nil); c != 401 {
			t.Errorf("approving signed out answered %d", c)
		}
		if c := s.code("POST", "/api/bw/login/"+user+"/approve", alice, nil); c != 204 {
			t.Fatalf("approve answered %d", c)
		}
		c, st := poll(device)
		tok, _ := st["token"].(string)
		if c != 200 || st["state"] != "approved" || !strings.HasPrefix(tok, "bw_") || st["who"] != "Alice" {
			t.Fatalf("after approval: %d %v", c, st)
		}
		if c, _ := poll(device); c != 404 {
			t.Errorf("a second poll answered %d: the token leaves once", c)
		}
		if !slices.Contains(s.tools("Bearer "+tok), "thread_create") {
			t.Error("bw's token is not full")
		}
		if n := s.count("agent_tokens", "name = 'bw · angel-mbp' && profile = 'full'"); n != 1 {
			t.Errorf("%d bw tokens", n)
		}
	})
	t.Run("denied: no token", func(t *testing.T) {
		device, user := start()
		if c := s.code("POST", "/api/bw/login/"+user+"/deny", alice, nil); c != 204 {
			t.Fatalf("deny answered %d", c)
		}
		if _, st := poll(device); st["state"] != "denied" || st["token"] != nil {
			t.Errorf("after denial: %v", st)
		}
		if c := s.code("POST", "/api/bw/login/"+user+"/approve", alice, nil); c != 404 {
			t.Errorf("approving a denied login answered %d", c)
		}
	})
	t.Run("an unknown code is not found", func(t *testing.T) {
		if c := s.code("GET", "/api/bw/login/ZZZZ-ZZZZ", alice, nil); c != 404 {
			t.Errorf("unknown code answered %d", c)
		}
		if c, _ := poll("nope"); c != 404 {
			t.Errorf("unknown device answered %d", c)
		}
	})
}
