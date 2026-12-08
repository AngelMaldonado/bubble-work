package apitest_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// A grill addressed to another person, over both doors: an agent addresses
// it with `for`, the person reads and answers it in the app, it is closed to
// everyone else and to the records API, and `for_you` (REST and MCP, a lean
// token included) says what waits on them.
func TestAddressedGrillAndForYou(t *testing.T) {
	s := boot(t)
	anaID, ana := s.person("ana@bubble.test", "Ana", "lead")
	beaID, bea := s.person("bea@bubble.test", "Bea", "member")
	_, dan := s.person("dan@bubble.test", "Dan", "member")

	created := s.toolText(ana, "artifact_create", map[string]any{"kind": "grill", "topic": "Billing", "for": "bea@bubble.test"})
	var art map[string]any
	if err := json.Unmarshal([]byte(created), &art); err != nil {
		t.Fatalf("artifact_create: %s", created)
	}
	id := art["id"].(string)
	if f, _ := art["for"].(map[string]any); f["id"] != beaID || f["name"] != "Bea" || f["avatar"] != "" || f["avatar_url"] != "" {
		t.Errorf("for: %v", art["for"])
	}
	if f, _ := art["from"].(map[string]any); f["id"] != anaID {
		t.Errorf("from: %v", art["from"])
	}
	if !strings.Contains(s.toolText(ana, "artifact_create", map[string]any{"kind": "grill", "topic": "x", "for": "nobody"}), "nobody") {
		t.Error("an unknown person is not refused by name")
	}
	s.toolText(ana, "artifact_append", map[string]any{"id": id, "entries": []map[string]any{
		{"type": "question", "data": map[string]any{"id": "Q1", "round": 1, "title": "t", "body": "b", "recommendation": "yes"}},
		{"type": "question", "data": map[string]any{"id": "Q2", "round": 1, "title": "t", "body": "b", "recommendation": "yes"}},
	}})

	path := "/api/artifacts/" + id
	if v := s.obj(http.StatusOK, "GET", path, bea, nil); v["from"].(map[string]any)["name"] != "Ana" {
		t.Errorf("bea reads it: %v", v)
	}
	for name, tok := range map[string]string{"dan": dan, "the records API": bea} {
		p := path
		if name == "the records API" {
			p = "/api/collections/artifacts/records/" + id
		}
		if c := s.code("GET", p, tok, nil); c != http.StatusNotFound {
			t.Errorf("%s: %d", name, c)
		}
	}
	if c := s.code("POST", path+"/pin", bea, map[string]any{"pinned": true}); c != http.StatusForbidden {
		t.Errorf("bea pins: %d", c)
	}
	if c := s.code("DELETE", path, bea, nil); c != http.StatusForbidden {
		t.Errorf("bea deletes: %d", c)
	}
	list := s.obj(http.StatusOK, "GET", "/api/artifacts", bea, nil)["artifacts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["id"] != id {
		t.Errorf("bea's Brain: %v", list)
	}

	forYou := func(tok string) []any {
		t.Helper()
		c, raw := s.do("GET", "/api/for-you", tok, nil)
		var out []any
		if c != http.StatusOK || json.Unmarshal(raw, &out) != nil {
			t.Fatalf("GET /api/for-you: %d %s", c, raw)
		}
		return out
	}
	got := forYou(bea)
	if len(got) != 1 {
		t.Fatalf("bea's for_you: %v", got)
	}
	g := got[0].(map[string]any)
	if g["kind"] != "grill" || g["id"] != id || g["unanswered"] != float64(2) || g["total"] != float64(2) ||
		g["watched"] != false || !strings.HasSuffix(g["url"].(string), "/artifact/"+id) || g["from"].(map[string]any)["id"] != anaID {
		t.Errorf("bea's grill: %v", g)
	}
	if got := forYou(ana); len(got) != 0 {
		t.Errorf("ana answers nothing: %v", got)
	}
	if c := s.code("GET", "/api/for-you", "", nil); c != http.StatusUnauthorized {
		t.Errorf("nobody signed in: %d", c)
	}

	// The token BubbleBar may hold: a lean one lists and calls it.
	tok := s.obj(http.StatusOK, "POST", "/api/tokens", bea, map[string]any{"name": "bar", "profile": "lean"})
	lean := "Bearer " + tok["token"].(string)
	var viaMCP []map[string]any
	if txt := s.toolText(lean, "for_you", map[string]any{}); json.Unmarshal([]byte(txt), &viaMCP) != nil || len(viaMCP) != 1 || viaMCP[0]["id"] != id {
		t.Errorf("for_you over MCP: %s", txt)
	}

	// She answers in the app: nothing waits any more.
	s.obj(http.StatusOK, "POST", path+"/answers", bea, map[string]any{"answers": []map[string]any{
		{"question": "Q1", "verdict": "accepted"}, {"question": "Q2", "verdict": "override", "text": "no"}}})
	if got := forYou(bea); len(got) != 0 {
		t.Errorf("after answering: %v", got)
	}
}
