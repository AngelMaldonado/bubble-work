package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkflowCommands(t *testing.T) {
	t.Setenv("BW_HOME", t.TempDir())
	const thread = "0123456789abcde"
	var got []struct {
		Tool string         `json:"name"`
		Args map[string]any `json:"arguments"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			Params struct {
				Tool string         `json:"name"`
				Args map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		got = append(got, call.Params)
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"content": []map[string]string{
			{"text": `{"id":"a","url":"https://bubble.test/planner?pitch=a","status":"draft"}`},
		}}})
	}))
	defer server.Close()
	c := &Client{login: Login{Endpoint: server.URL + "/mcp"}, http: server.Client()}
	for _, tc := range []struct {
		verb string
		args []string
		body string
		tool string
		key  string
		want any
	}{
		{"guide", nil, "", "agents_md", "compact", true},
		{"open", []string{"https://bubble.test/w/project/t/3"}, "", "work_open", "thread", "https://bubble.test/w/project/t/3"},
		{"review", []string{thread}, `{"base":"abc","checks":[{"index":0,"text":"done"}]}`, "submit_review", "thread", thread},
		{"context", []string{"--team", "Support"}, "", "team_context", "team", "Support"},
		{"bets", []string{"Support", "bet-id"}, "", "bet_lookup", "bet", "bet-id"},
		{"pitch", []string{"draft", "Support"}, `{"title":"Rehearsal","body":"## Problem","appetite":"small"}`, "pitch_write", "team", "Support"},
	} {
		if _, err := runWorkflow(c, tc.verb, tc.args, strings.NewReader(tc.body)); err != nil {
			t.Fatalf("bw %s: %v", tc.verb, err)
		}
		if last := got[len(got)-1]; last.Tool != tc.tool || last.Args[tc.key] != tc.want {
			t.Errorf("bw %s: %v", tc.verb, last)
		}
	}
	before := len(got)
	if _, err := runWorkflow(c, "pitch", []string{"draft", "Support"}, strings.NewReader(`{"status":"ready"}`)); err == nil {
		t.Error("accepted an attempt to move a pitch to ready")
	}
	if _, err := runWorkflow(c, "review", []string{thread}, strings.NewReader(`{"base":"abc","thread":"someoneelse"}`)); err == nil {
		t.Error("accepted a thread in the review payload")
	}
	if len(got) != before {
		t.Error("the CLI sent a rejected write")
	}
}
