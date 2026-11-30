package apitest_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

func TestDeliveryWorkflow(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	_, guest := s.person("guest@bubble.test", "Guest", "member")
	s.obj(200, "POST", "/api/collections/workspaces/records", alice,
		map[string]any{"name": "Museum", "slug": "museum"})
	work := "Bearer " + s.obj(200, "POST", "/api/tokens", alice, map[string]any{"name": "worker"})["token"].(string)
	const original = "# Rehearsal\n\nDeliver a shift handoff.\n\n- [ ] Write the handoff\n- [ ] Shift lead signs off\n\nHandoff pending.\n"
	const old, replacement = "Handoff pending.", "Keep lost items in the labelled holding area."
	const evidence = "https://example.com/handoff"
	want := strings.ReplaceAll(strings.ReplaceAll(original, "[ ] Write", "[x] Write"), old, replacement)

	decode := func(raw string) map[string]any {
		t.Helper()
		var result map[string]any
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatalf("expected JSON, got %q (%v)", raw, err)
		}
		return result
	}
	setup := func() map[string]any {
		created := decode(s.toolText(alice, "thread_create", map[string]any{"project": "museum", "name": "Rehearsal", "template": "none"}))
		s.toolText(alice, "document_replace", map[string]any{"thread": created["id"], "base": tree.Hash(""), "content": original})
		// Adding the test fixture's brief is evidence and can start a committed
		// thread. Reset into the ordinary pre-delivery state in both replays.
		s.toolText(alice, "thread_update", map[string]any{"thread": created["id"], "state": "committed"})
		return created
	}
	eventCount := func(thread, extra string) int {
		return s.count("events", "target = '"+thread+"'"+extra)
	}

	legacy := setup()
	legacyBytes, legacyCalls := 0, 0
	legacyCall := func(name string, args map[string]any) string {
		legacyCalls++
		args["thread"] = legacy["id"]
		raw := s.toolText(alice, name, args)
		legacyBytes += len(raw)
		return raw
	}
	legacyCall("thread_get", map[string]any{})
	if raw := legacyCall("document_read", map[string]any{"lines": 60}); !strings.Contains(raw, original) {
		t.Fatalf("legacy thread brief was different: %s", raw)
	}
	legacyCall("thread_update", map[string]any{"state": "started"})
	legacyCall("document_edit", map[string]any{"base": tree.Hash(original), "compact": true,
		"edits": []map[string]string{{"old": "[ ] Write", "new": "[x] Write"}, {"old": old, "new": replacement}}})
	legacyCall("evidence_add", map[string]any{"url": evidence, "title": "Handoff card"})
	legacyCall("thread_update", map[string]any{"state": "review"})

	thread := setup()
	id, link := thread["id"].(string), thread["url"].(string)
	if got := s.code("GET", "/api/work/open?thread="+id, guest, nil); got != 404 {
		t.Fatalf("outsider opening the thread got %d, want 404", got)
	}
	initialEvents := eventCount(id, "")
	workflowBytes, workflowCalls := 0, 0
	call := func(name string, args map[string]any) map[string]any {
		workflowCalls++
		args["thread"] = link
		raw := s.toolText(work, name, args)
		workflowBytes += len(raw)
		return decode(raw)
	}
	open := call("work_open", map[string]any{})
	if open["id"] != id || open["url"] != link || open["base"] != tree.Hash(original) || open["state_group"] != "unstarted" ||
		len(open["checks"].([]any)) != 2 || eventCount(id, "") != initialEvents {
		t.Fatalf("unexpected assignment or read side effect: %+v", open)
	}
	args := func(base, check, link string) map[string]any {
		return map[string]any{"thread": id, "base": base,
			"checks":   []map[string]any{{"index": 0, "text": check}},
			"edits":    []map[string]string{{"old": old, "new": replacement}},
			"evidence": []map[string]string{{"url": link, "title": "Handoff card"}},
		}
	}
	if got := s.code("POST", "/api/work/review", alice, args(tree.Hash(original), "Write the handoff", evidence)); got != 400 {
		t.Fatalf("review before starting should fail, got %d", got)
	}
	call("thread_update", map[string]any{"state": "started"})
	before := eventCount(id, "")
	for _, invalid := range []struct {
		base, check, url string
		status           int
	}{
		{"stale", "Write the handoff", evidence, 409},
		{tree.Hash(original), "Wrong checkbox", evidence, 400},
		{tree.Hash(original), "Write the handoff", link, 400},
	} {
		if got := s.code("POST", "/api/work/review", alice, args(invalid.base, invalid.check, invalid.url)); got != invalid.status {
			t.Fatalf("invalid review got %d, want %d: %+v", got, invalid.status, invalid)
		}
	}
	if got := s.obj(200, "GET", "/api/work/open?thread="+id, alice, nil); got["base"] != open["base"] || got["state_group"] != "started" || eventCount(id, "") != before {
		t.Fatalf("rejected submission changed the thread: %+v", got)
	}
	result := call("submit_review", args(open["base"].(string), "Write the handoff", evidence))
	if result["state_group"] != "review" || result["base"] != tree.Hash(want) || result["url"] != link || result["evidence_added"] != float64(1) {
		t.Fatalf("bad receipt: %+v", result)
	}
	for _, tid := range []string{id, legacy["id"].(string)} {
		got := s.obj(200, "GET", "/api/work/open?thread="+tid, alice, nil)
		if got["state_group"] != "review" || got["base"] != tree.Hash(want) || eventCount(tid, " && kind = 'link-added'") != 1 {
			t.Fatalf("replay outcome differs for %s: %+v", tid, got)
		}
	}
	if got := eventCount(id, ""); got != before+3 {
		t.Fatalf("wanted just a document change, an evidence link and a state change; got %d new events", got-before)
	}
	if workflowCalls >= legacyCalls || workflowBytes >= legacyBytes {
		t.Errorf("workflow didn't reduce work: %d calls / %d bytes vs %d / %d", workflowCalls, workflowBytes, legacyCalls, legacyBytes)
	}
	t.Logf("same delivery: legacy %d calls / %d result-text bytes; workflow %d calls / %d result-text bytes", legacyCalls, legacyBytes, workflowCalls, workflowBytes)
}
