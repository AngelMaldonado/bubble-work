package apitest_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReportCollect(t *testing.T) {
	s := boot(t)
	aliceID, alice := s.person("collector@bubble.test", "Alice", "member")
	leadID, lead := s.person("targetlead@bubble.test", "Li", "member")
	otherLeadID, otherLead := s.person("otherlead@bubble.test", "Jo", "member")
	team := func(name, leadID string) string {
		id := s.obj(200, "POST", "/api/collections/teams/records", s.su, map[string]any{"name": name})["id"].(string)
		for user, role := range map[string]string{aliceID: "member", leadID: "lead"} {
			s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": id, "user": user, "role": role})
		}
		return id
	}
	core, other := team("Scanner team", leadID), team("Elsewhere", otherLeadID)
	thread := func(team, slug string) string {
		ws := s.obj(200, "POST", "/api/collections/workspaces/records", alice, map[string]any{"name": slug, "slug": slug, "team": team})["id"].(string)
		return s.obj(200, "POST", "/api/collections/threads/records", alice, map[string]any{"workspace": ws, "name": "Calibrate scanner"})["id"].(string)
	}
	matched, elsewhere := thread(core, "scanner"), thread(other, "elsewhere")
	day := time.Now().Format("2006-01-02")
	items := []map[string]any{
		{"title": "Glove test", "what": "Verified checkout in gloves (2c4f8a1).", "kind": "work", "thread": "scanner#1"},
		{"title": "Helmet warning", "what": "Verified the helmet warning (19b2cd3).", "kind": "work", "thread": elsewhere},
	}
	in := map[string]any{"project": "scanner", "day": day, "summary": "Verified the scanner and its warning.", "items": items}
	doc := func() string {
		return s.toolText(fullToken(s, alice), "document_read", map[string]any{"thread": matched})
	}
	before := doc()
	threads, dumps, reports, events := s.count("threads", ""), s.count("dump_items", ""), s.count("reports", ""), s.count("events", "")
	written := "target = '" + matched + "' && kind = 'document-changed'"
	docWrites := s.count("events", written)
	if got := s.code("POST", "/api/reports/collect", alice, in); got != 404 || doc() != before || s.count("reports", "") != reports {
		t.Fatalf("cross-project destination was not rejected before writes: HTTP %d", got)
	}
	delete(items[1], "thread")
	token := s.obj(200, "POST", "/api/tokens", alice, map[string]any{"name": "collector", "profile": "work"})["token"].(string)
	var out struct {
		ID, URL, Status string
		Outcome         []struct {
			OK     bool
			Thread string
		}
	}
	text := s.toolText("Bearer "+token, "report_collect", in)
	if err := json.Unmarshal([]byte(text), &out); err != nil || out.Status != "published" || !strings.HasSuffix(out.URL, "/report/"+out.ID) ||
		len(out.Outcome) != 2 || !out.Outcome[0].OK || out.Outcome[0].Thread != "scanner#1" || !out.Outcome[1].OK || out.Outcome[1].Thread != "" {
		t.Fatalf("collect response: %s (%v)", text, err)
	}
	url := "/api/reports/" + out.ID
	v := s.obj(200, "GET", url, lead, nil)
	unmatched := v["items"].([]any)[1].(map[string]any)
	if v["expires_at"] != nil || v["by_expiry"] == true || unmatched["destination"] != "unmatched" || unmatched["what"] != items[1]["what"] {
		t.Fatalf("wrong stored Report: %v", v)
	}
	if got := s.code("GET", url, otherLead, nil); got != 404 {
		t.Errorf("other team's lead read the scoped Report: HTTP %d", got)
	}
	if code, list := s.do("GET", "/api/reports?team="+other, otherLead, nil); code != 200 || strings.Contains(string(list), out.ID) {
		t.Errorf("other team's list includes the Report: %d %s", code, list)
	}
	if got := s.code("POST", "/api/reports/collect", alice, in); got != 400 {
		t.Errorf("duplicate collection: HTTP %d", got)
	}
	if text := doc(); strings.Count(text, "Verified checkout in gloves") != 1 || strings.Contains(text, "helmet warning") {
		t.Errorf("expected the matched item once and no unmatched text: %s", text)
	}
	if s.count("reports", "") != reports+1 || s.count("threads", "") != threads || s.count("dump_items", "") != dumps {
		t.Error("collection created something besides a single Report")
	}
	if s.count("events", "") != events+1 || s.count("events", written) != docWrites+1 {
		t.Error("only the matched Logbook write should add evidence")
	}
}
