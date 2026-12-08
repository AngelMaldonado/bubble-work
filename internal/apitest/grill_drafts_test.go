package apitest_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// Unsent grill picks over REST: kept per person on their own artifact or chat,
// invisible to anybody else, not reachable through the records API, and gone
// once the answers are sent or the round is answered.
func TestGrillDraftRoutes(t *testing.T) {
	s := boot(t)
	aid, ana := s.person("ana@bubble.test", "Ana", "lead")
	_, bob := s.person("bob@bubble.test", "Bob", "member")
	person, err := s.app.FindRecordById("users", aid)
	if err != nil {
		t.Fatal(err)
	}

	art, err := bubble.ArtifactStart(s.app, person, "grill", "", "Billing", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.ArtifactAppend(s.app, person, art.Id, []bubble.Entry{
		{Type: "question", Data: map[string]any{"id": "Q1", "round": float64(1), "title": "t", "body": "b", "recommendation": "yes"}},
		{Type: "question", Data: map[string]any{"id": "Q2", "round": float64(1), "title": "t", "body": "b", "recommendation": "yes"}},
	}, "harness"); err != nil {
		t.Fatal(err)
	}
	path := "/api/artifacts/" + art.Id + "/draft"
	draft := map[string]any{"drafts": map[string]any{"Q1": map[string]any{"verdict": "override", "text": "mine"}}, "reopened": map[string]any{}}
	s.obj(http.StatusOK, "PUT", path, ana, draft)
	got := s.obj(http.StatusOK, "GET", path, ana, nil)
	if d, _ := got["drafts"].(map[string]any)["Q1"].(map[string]any); d["text"] != "mine" {
		t.Fatalf("ana's draft: %v", got)
	}
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if c := s.code(m, path, bob, draft); c != http.StatusNotFound {
			t.Errorf("bob %s ana's draft: %d", m, c)
		}
	}
	if c := s.code("GET", "/api/collections/grill_drafts/records", ana, nil); c != http.StatusForbidden {
		t.Errorf("the records API lists drafts: %d", c)
	}
	if c := s.code("PUT", path, ana, map[string]any{"drafts": map[string]any{"Q1": map[string]any{"verdict": "maybe"}}}); c != http.StatusBadRequest {
		t.Errorf("a made-up verdict: %d", c)
	}

	// Sending answers the question: its draft goes.
	s.obj(http.StatusOK, "POST", "/api/artifacts/"+art.Id+"/answers", ana,
		map[string]any{"answers": []map[string]any{{"question": "Q1", "verdict": "override", "text": "mine"}}})
	if got := s.obj(http.StatusOK, "GET", path, ana, nil); got["drafts"] != nil {
		t.Errorf("after sending: %v", got)
	}
	s.obj(http.StatusOK, "PUT", path, ana, map[string]any{"drafts": map[string]any{"Q2": map[string]any{"verdict": "accepted"}}})
	if c := s.code("DELETE", path, ana, nil); c != http.StatusNoContent {
		t.Errorf("clearing: %d", c)
	}
	if got := s.obj(http.StatusOK, "GET", path, ana, nil); got["drafts"] != nil {
		t.Errorf("after clearing: %v", got)
	}

	// A Grill Me chat: the picks of its open round, until the person writes.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Which one?"}}]}`)
	}))
	defer proxy.Close()
	s.switchOn(map[string]any{"grillme": true})
	s.obj(http.StatusOK, "POST", "/api/ai/config", ana, map[string]any{"base_url": proxy.URL, "api_key": "test-only", "model": "test"})
	chat := s.obj(http.StatusCreated, "POST", "/api/grillme/sessions", ana, map[string]any{"mode": "plan", "text": "Plan the release"})["id"].(string)
	idle := func() {
		t.Helper()
		for i := 0; i < 100; i++ {
			d := s.obj(http.StatusOK, "GET", "/api/grillme/sessions/"+chat, ana, nil)
			if d["session"].(map[string]any)["status"] != "thinking" && d["running"] != true {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the turn never ended")
	}
	idle()
	cpath := "/api/grillme/sessions/" + chat + "/draft"
	s.obj(http.StatusOK, "PUT", cpath, ana, map[string]any{"round": "call_1", "picks": map[string]any{"Q1": "B", "Q2": ""}})
	if got := s.obj(http.StatusOK, "GET", cpath, ana, nil); got["round"] != "call_1" || got["picks"].(map[string]any)["Q2"] != "" {
		t.Errorf("ana's picks: %v", got)
	}
	if c := s.code("GET", cpath, bob, nil); c != http.StatusNotFound {
		t.Errorf("bob reads ana's picks: %d", c)
	}
	s.obj(http.StatusAccepted, "POST", "/api/grillme/sessions/"+chat+"/messages", ana, map[string]any{"text": "- Q1 · t → B"})
	if got := s.obj(http.StatusOK, "GET", cpath, ana, nil); got["round"] != nil || got["picks"] != nil {
		t.Errorf("after answering the round: %v", got)
	}
	idle()
}
