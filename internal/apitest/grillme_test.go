package apitest_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

func TestGrillMeChatUsesShippedSkill(t *testing.T) {
	s := boot(t)
	_, lead := s.person("grill-lead@bubble.test", "Lead", "lead")
	s.switchOn(map[string]any{"grillme": true})
	type request struct {
		Messages []llm.Message
		Tools    []llm.Tool
	}
	requests := make(chan request, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got request
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case requests <- got:
		default:
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"What would make this plan fail?"}}]}`)
	}))
	defer proxy.Close()
	s.obj(200, "POST", "/api/ai/config", lead, map[string]any{"base_url": proxy.URL, "api_key": "test-only", "model": "test"})
	p := s.obj(200, "GET", "/api/prompt?key=skill/bubble-work-grill", lead, nil)["content"].(string)
	_, body, _ := strings.Cut(p, "\n---\n")
	method, transport, _ := strings.Cut(body, "<!-- external-grill -->")
	if strings.TrimSpace(method) == "" || !strings.Contains(transport, "artifact_create") {
		t.Fatal("expected shared method and external instructions in the shipped skill")
	}
	s.obj(201, "POST", "/api/grillme/sessions", lead, map[string]any{"mode": "chat", "text": "Grill me about the release"})
	select {
	case got := <-requests:
		if len(got.Messages) == 0 || got.Messages[0].Role != "system" {
			t.Fatal("hosted chat did not send a system prompt")
		}
		text := got.Messages[0].Content
		if strings.Count(text, strings.TrimSpace(method)) != 1 || strings.Count(text, "## Show it when a diagram helps") != 1 ||
			strings.Contains(text, "artifact_create") || strings.Contains(text, "{{grill_") {
			t.Fatal("hosted chat did not load one copy of the method and diagrams, without the private protocol")
		}
		for _, tool := range got.Tools {
			switch tool.Function.Name {
			case "ask_user", "spec_propose", "plan_propose", "artifact_create":
				t.Errorf("read-only chat received %s", tool.Function.Name)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hosted chat did not reach the model proxy")
	}
}

func TestGrillMeFeature(t *testing.T) {
	s := boot(t)
	id, token := s.person("chat@bubble.test", "Chat", "member")
	person, err := s.app.FindRecordById("users", id)
	if err != nil {
		t.Fatal(err)
	}
	team := bubble.DefaultTeam(s.app, person)
	col, err := s.app.FindCollectionByNameOrId("grillme_sessions")
	if err != nil {
		t.Fatal(err)
	}
	chat := core.NewRecord(col)
	chat.Set("owner", id)
	chat.Set("team", team)
	chat.Set("status", "idle")
	if err := s.app.Save(chat); err != nil {
		t.Fatal(err)
	}

	const sessions = "/api/grillme/sessions"
	body := map[string]any{"team": team, "text": "Plan the release"}
	events := s.count("events", "")
	for _, req := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, sessions, body},
		{http.MethodGet, sessions + "?team=" + team, nil},
		{http.MethodGet, sessions + "/" + chat.Id, nil},
		{http.MethodPost, sessions + "/" + chat.Id + "/messages", body},
		{http.MethodPost, "/api/grillme/files", nil},
	} {
		s.obj(http.StatusForbidden, req.method, req.path, token, req.body)
	}
	if rows := s.obj(http.StatusOK, http.MethodGet, sessions, token, nil)["sessions"].([]any); len(rows) != 0 {
		t.Fatalf("disabled team has chat history: %v", rows)
	}

	s.switchOn(map[string]any{"grillme": true})
	s.obj(http.StatusOK, http.MethodGet, sessions+"/"+chat.Id, token, nil)
	// The create request reaches the AI configuration check once opted in.
	s.obj(http.StatusBadRequest, http.MethodPost, sessions, token, body)
	if got := s.count("events", ""); got != events {
		t.Fatalf("chat feature or rejected requests recorded events: %d before, %d after", events, got)
	}
}
