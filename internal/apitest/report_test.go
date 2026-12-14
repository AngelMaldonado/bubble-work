package apitest_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/report"
)

// A Report: drafted by the collector, read by the person and their team's
// leads, answered and published by the person, or by its expiry. Submitting it
// warms nothing; publishing it writes through the normal operations.
func TestReports(t *testing.T) {
	s := boot(t)
	aliceID, alice := s.person("alice@bubble.test", "Alice", "member")
	bobID, bob := s.person("bob@bubble.test", "Bob", "member")
	lenaID, lena := s.person("lena@bubble.test", "Lena", "member")
	team := s.obj(200, "POST", "/api/collections/teams/records", s.su, map[string]any{"name": "Core"})["id"].(string)
	for id, role := range map[string]string{aliceID: "member", bobID: "member", lenaID: "lead"} {
		s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": team, "user": id, "role": role})
	}
	ws := s.obj(200, "POST", "/api/collections/workspaces/records", alice,
		map[string]any{"name": "Core", "slug": "core", "team": team})["id"].(string)
	thread := func(name, doc string) string {
		id := s.obj(200, "POST", "/api/collections/threads/records", alice, map[string]any{"workspace": ws, "name": name})["id"].(string)
		head := s.toolText(fullToken(s, alice), "document_read", map[string]any{"thread": id})
		base := strings.Fields(strings.SplitN(head, "· hash ", 2)[1])[0]
		s.toolText(fullToken(s, alice), "document_replace", map[string]any{"thread": id, "base": base, "content": doc})
		return id
	}
	t1 := thread("Wrap-ups on paper", "# Wrap-ups on paper\n\n- [ ] Paper sheet\n- [ ] Variants\n\n## Logbook\n\n- earlier\n")
	events := func() int { return s.count("events", fmt.Sprintf("target='%s'", t1)) }

	t.Run("the context lists the person's open threads and their open checkboxes", func(t *testing.T) {
		c := s.obj(200, "GET", "/api/reports/context", alice, nil)
		threads := c["threads"].([]any)
		if len(threads) != 1 || threads[0].(map[string]any)["id"] != t1 || len(threads[0].(map[string]any)["open_checkboxes"].([]any)) != 2 {
			t.Errorf("threads %v", threads)
		}
		if c["prompt"] == "" || c["schema"] == nil {
			t.Error("no prompt or schema")
		}
	})

	before := events()
	no := false
	draft := map[string]any{
		"summary":  "You built the paper sheet.",
		"projects": []map[string]any{{"project": "core", "tldr": "You built the paper sheet and moved the filters."}},
		"items": []map[string]any{
			{"id": "i1", "title": "Paper sheet", "kind": "work", "what": "Built it.", "destination": "thread", "thread": t1,
				"proposed": map[string]any{"logbook": "Built the paper sheet (abc123).", "ticks": []string{"Paper sheet"}}},
			{"id": "i2", "title": "Filter popovers", "kind": "work", "what": "Moved the filters.", "destination": "new-thread",
				"new_thread_name": "Filter popovers", "project": "core", "proposed": map[string]any{"logbook": "Moved the filters (def456).", "state": "completed"}},
			{"id": "i3", "title": "Share sheets", "kind": "decision", "what": "An idea to share sheets.", "destination": "dump",
				"proposed": map[string]any{"logbook": ""}},
			{"id": "i4", "title": "Ghost", "kind": "work", "what": "?", "destination": "thread", "thread": "nope00000000000",
				"proposed": map[string]any{"logbook": "x"}},
		},
		"questions": []map[string]any{
			{"id": "q1", "text": "Were the variants done too?", "required": true, "recommendation": "b", "choices": []map[string]any{
				{"id": "a", "label": "Yes", "patch": []map[string]any{{"item": "i1", "ticks": []string{"Paper sheet", "Variants"}}}},
				{"id": "b", "label": "Not yet", "patch": []map[string]any{}}}},
			{"id": "q2", "text": "Keep the idea?", "required": false, "recommendation": "a", "choices": []map[string]any{
				{"id": "a", "label": "Keep", "patch": []map[string]any{}},
				{"id": "b", "label": "Drop", "patch": []map[string]any{{"item": "i3", "include": no}}}}},
		},
	}
	today := time.Now().UTC().Format("2006-01-02")
	rep := s.obj(200, "POST", "/api/reports", alice, map[string]any{"day": today, "host": "laptop", "draft": draft})
	id := rep["id"].(string)

	t.Run("submitting waits for the required answer and warms nothing", func(t *testing.T) {
		if rep["status"] != "waiting" || fmt.Sprint(rep["missing_required"]) != "[p1-q1]" {
			t.Errorf("status %v missing %v", rep["status"], rep["missing_required"])
		}
		items := rep["items"].([]any)
		if items[0].(map[string]any)["id"] != "p1-i1" || items[3].(map[string]any)["problem"] == nil {
			t.Errorf("items %v", items)
		}
		if events() != before {
			t.Errorf("submitting logged %d events on the thread", events()-before)
		}
	})
	t.Run("it says each project with its TL;DR, and where each thread is", func(t *testing.T) {
		ps, _ := rep["projects"].([]any)
		if len(ps) != 1 || fmt.Sprint(ps[0]) != "map[name:Core slug:core tldr:You built the paper sheet and moved the filters.]" {
			t.Errorf("projects %v", rep["projects"])
		}
		homes, _ := rep["homes"].(map[string]any)
		if homes[t1] != "core" || homes["nope00000000000"] != nil {
			t.Errorf("homes %v", homes)
		}
	})
	t.Run("the records API does not open it, not even to its person", func(t *testing.T) {
		if c, raw := s.do("GET", "/api/collections/reports/records", alice, nil); c == 200 && strings.Contains(string(raw), id) {
			t.Errorf("the records API lists it: %d", c)
		}
		if c := s.code("GET", "/api/collections/reports/records/"+id, alice, nil); c == 200 {
			t.Errorf("the records API reads it: %d", c)
		}
	})
	t.Run("the person and the team's leads read it; another member does not", func(t *testing.T) {
		if c := s.code("GET", "/api/reports/"+id, bob, nil); c != 404 {
			t.Errorf("bob reads it: %d", c)
		}
		if c := s.code("GET", "/api/reports/"+id, lena, nil); c != 200 {
			t.Errorf("the lead does not read it: %d", c)
		}
		if c := s.code("POST", "/api/reports/"+id+"/answer", lena, map[string]any{"question": "p1-q1", "choice": "a"}); c != 403 {
			t.Errorf("the lead answers it: %d", c)
		}
		if c, raw := s.do("GET", "/api/reports?team="+url.QueryEscape(team), lena, nil); c != 200 || !strings.Contains(string(raw), id) {
			t.Errorf("the lead's list: %d %.200s", c, raw)
		}
		if c := s.code("GET", "/api/reports?team="+url.QueryEscape(team), bob, nil); c != 403 {
			t.Errorf("a member lists the team's Reports: %d", c)
		}
	})
	t.Run("publishing needs the required answers", func(t *testing.T) {
		if c := s.code("POST", "/api/reports/"+id+"/publish", alice, nil); c != 400 {
			t.Errorf("published unanswered: %d", c)
		}
		if c := s.code("POST", "/api/reports/"+id+"/answer", alice, map[string]any{"question": "p1-q1", "choice": "z"}); c != 400 {
			t.Errorf("an unknown choice answered %d", c)
		}
		a := s.obj(200, "POST", "/api/reports/"+id+"/answer", alice, map[string]any{"question": "p1-q1", "choice": "a"})
		if a["status"] != "ready" {
			t.Errorf("after answering: %v", a["status"])
		}
	})
	t.Run("publishing writes through the threads, a new thread and the Dump", func(t *testing.T) {
		dumps := s.count("dump_items", "")
		p := s.obj(200, "POST", "/api/reports/"+id+"/publish", alice, nil)
		if p["status"] != "published" || p["by_expiry"] == true {
			t.Fatalf("after publishing: %v", p)
		}
		doc := s.toolText(fullToken(s, alice), "document_read", map[string]any{"thread": t1})
		for _, want := range []string{"- [x] Paper sheet", "- [x] Variants", "- earlier\n- " + today + " · Report: Built the paper sheet (abc123)."} {
			if !strings.Contains(doc, want) {
				t.Errorf("the document lacks %q:\n%s", want, doc)
			}
		}
		if n := s.count("threads", "name = 'Filter popovers'"); n != 1 {
			t.Errorf("%d new threads", n)
		}
		if s.count("dump_items", "") != dumps+1 {
			t.Error("the idea did not reach the Dump")
		}
		out := fmt.Sprint(p["outcome"])
		if !strings.Contains(out, "p1-i4") || !strings.Contains(out, "error") {
			t.Errorf("outcome %s", out)
		}
		if events() == before {
			t.Error("publishing logged nothing on the thread")
		}
		if c := s.code("POST", "/api/reports/"+id+"/publish", alice, nil); c != 400 {
			t.Errorf("published twice: %d", c)
		}
		if c := s.code("POST", "/api/reports", alice, map[string]any{"day": today, "host": "desktop", "draft": draft}); c != 400 {
			t.Errorf("a part after publishing: %d", c)
		}
	})
	t.Run("unanswered, it expires with the recommendations, and says so", func(t *testing.T) {
		t2 := thread("Second", "# Second\n\n- [ ] One\n- [ ] Two\n")
		d := map[string]any{"summary": "x", "items": []map[string]any{
			{"id": "i1", "title": "One", "kind": "work", "what": "y", "destination": "thread", "thread": t2,
				"proposed": map[string]any{"logbook": "Did one.", "ticks": []string{"One"}}}},
			"questions": []map[string]any{{"id": "q1", "text": "Two too?", "required": true, "recommendation": "b", "choices": []map[string]any{
				{"id": "a", "label": "Yes", "patch": []map[string]any{{"item": "i1", "ticks": []string{"One", "Two"}}}},
				{"id": "b", "label": "No", "patch": []map[string]any{}}}}}}
		at := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
		r := s.obj(200, "POST", "/api/reports", alice, map[string]any{"day": "2026-11-25", "host": "laptop", "checkout_at": at, "draft": d})
		if n := report.ExpireDue(s.app, time.Now()); n != 1 {
			t.Fatalf("%d expired", n)
		}
		got := s.obj(200, "GET", "/api/reports/"+r["id"].(string), alice, nil)
		if got["status"] != "published" || got["by_expiry"] != true {
			t.Errorf("after expiry: %v %v", got["status"], got["by_expiry"])
		}
		doc := s.toolText(fullToken(s, alice), "document_read", map[string]any{"thread": t2})
		if !strings.Contains(doc, "- [x] One") || !strings.Contains(doc, "- [ ] Two") || !strings.Contains(doc, "Report, by expiry: Did one.") {
			t.Errorf("after expiry the document is:\n%s", doc)
		}
	})
}

// fullToken is a full agent token of the person, made once per session token.
var fullTokens = map[string]string{}

func fullToken(s *server, session string) string {
	if t, ok := fullTokens[session]; ok {
		return t
	}
	out := s.obj(200, "POST", "/api/tokens", session, map[string]any{"name": "test", "profile": "full"})
	fullTokens[session] = "Bearer " + out["token"].(string)
	return fullTokens[session]
}

// A team sets how long its people's Reports wait (15–180 min, default 60); a
// person in two teams gets the shorter wait.
func TestReportExpiryPerTeam(t *testing.T) {
	s := boot(t)
	aliceID, alice := s.person("alice@bubble.test", "Alice", "member")
	leadID, lead := s.person("lena@bubble.test", "Lena", "member")
	teams := []string{}
	for _, name := range []string{"Core", "Ops"} {
		id := s.obj(200, "POST", "/api/collections/teams/records", s.su, map[string]any{"name": name})["id"].(string)
		s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": id, "user": aliceID, "role": "member"})
		s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": id, "user": leadID, "role": "lead"})
		teams = append(teams, id)
	}
	if c := s.code("PATCH", "/api/teams/"+teams[0], lead, map[string]any{"report_expiry_minutes": 10}); c != 400 {
		t.Errorf("10 minutes accepted: %d", c)
	}
	if c := s.code("PATCH", "/api/teams/"+teams[0], alice, map[string]any{"report_expiry_minutes": 30}); c == 200 {
		t.Error("a member set it")
	}
	s.obj(200, "PATCH", "/api/teams/"+teams[0], lead, map[string]any{"report_expiry_minutes": 90})
	s.obj(200, "PATCH", "/api/teams/"+teams[1], lead, map[string]any{"report_expiry_minutes": 20})
	at := time.Now().UTC().Truncate(time.Second)
	r := s.obj(200, "POST", "/api/reports", alice, map[string]any{"day": "2026-11-20", "host": "x", "checkout_at": at.Format(time.RFC3339),
		"draft": map[string]any{"summary": "x", "items": []any{}, "questions": []any{}}})
	exp, err := time.Parse("2006-01-02 15:04:05.000Z", r["expires_at"].(string))
	if err != nil || !exp.Equal(at.Add(20*time.Minute)) {
		t.Errorf("expires at %v, want %v (the shorter wait)", r["expires_at"], at.Add(20*time.Minute))
	}
}

// A question answered in the person's own words: it counts as answered, and
// publishing keeps the question's items as drafted with the words noted.
func TestReportOwnAnswer(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	ws := s.obj(200, "POST", "/api/collections/workspaces/records", alice, map[string]any{"name": "Core", "slug": "core"})["id"].(string)
	th := s.obj(200, "POST", "/api/collections/threads/records", alice, map[string]any{"workspace": ws, "name": "Checkout"})["id"].(string)
	draft := map[string]any{"summary": "x", "items": []map[string]any{
		{"id": "i1", "title": "Checkout", "kind": "work", "what": "y", "destination": "thread", "thread": th,
			"proposed": map[string]any{"logbook": "Reworked the checkout."}}},
		"questions": []map[string]any{{"id": "q1", "text": "Done?", "required": true, "recommendation": "b", "choices": []map[string]any{
			{"id": "a", "label": "Yes", "patch": []map[string]any{{"item": "i1", "state": "completed"}}},
			{"id": "b", "label": "No", "patch": []map[string]any{{"item": "i1", "include": false}}}}}}}
	r := s.obj(200, "POST", "/api/reports", alice, map[string]any{"day": "2026-11-26", "host": "x", "draft": draft})
	id := r["id"].(string)
	answer := func(body map[string]any) (int, map[string]any) {
		body["question"] = "p1-q1"
		c, raw := s.do("POST", "/api/reports/"+id+"/answer", alice, body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return c, out
	}
	if c, _ := answer(map[string]any{"text": strings.Repeat("x", 501)}); c != 400 {
		t.Errorf("a 501-character answer: %d", c)
	}
	if c := s.code("POST", "/api/reports/"+id+"/answer", alice, map[string]any{"question": "nope", "text": "hi"}); c != 400 {
		t.Errorf("an unknown question: %d", c)
	}
	// A choice, then their own words: the words replace it, and count.
	answer(map[string]any{"choice": "a"})
	c, v := answer(map[string]any{"text": "  Half done:   payments still missing "})
	if c != 200 || v["status"] != "ready" || fmt.Sprint(v["answers"]) != "map[]" ||
		v["own_answers"].(map[string]any)["p1-q1"] != "Half done: payments still missing" {
		t.Fatalf("after answering in their words: %d %v", c, v)
	}
	p := s.obj(200, "POST", "/api/reports/"+id+"/publish", alice, nil)
	if p["status"] != "published" || p["by_expiry"] == true {
		t.Fatalf("publish: %v", p)
	}
	doc := s.toolText(fullToken(s, alice), "document_read", map[string]any{"thread": th})
	if !strings.Contains(doc, "Report: Reworked the checkout. (note: Half done: payments still missing)") {
		t.Errorf("the document:\n%s", doc)
	}
	// Neither choice's patch was applied: still open, not left out.
	if g := s.toolText(fullToken(s, alice), "thread_get", map[string]any{"thread": th}); strings.Contains(g, `"state_group": "completed"`) {
		t.Error("a choice's patch was applied")
	}
}

// A team's lead sets its checkout (time, working days, holidays); a member
// reads it in checkout_get and sets their own time and "not today", which the
// records API neither shows nor lets anyone else set.
func TestCheckoutSettings(t *testing.T) {
	s := boot(t)
	aliceID, alice := s.person("alice@bubble.test", "Alice", "member")
	leadID, lead := s.person("lena@bubble.test", "Lena", "member")
	team := s.obj(200, "POST", "/api/collections/teams/records", s.su, map[string]any{"name": "Core"})["id"].(string)
	s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": team, "user": aliceID, "role": "member"})
	s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": team, "user": leadID, "role": "lead"})

	for _, bad := range []map[string]any{{"checkout_time": "7pm"}, {"checkout_days": []int{0}}, {"checkout_days": []int{}},
		{"holidays": []string{"25/12"}}} {
		if c := s.code("PATCH", "/api/teams/"+team, lead, bad); c != 400 {
			t.Errorf("%v accepted: %d", bad, c)
		}
	}
	if c := s.code("PATCH", "/api/teams/"+team, alice, map[string]any{"checkout_time": "18:00"}); c == 200 {
		t.Error("a member set the team's checkout")
	}
	s.obj(200, "PATCH", "/api/teams/"+team, lead, map[string]any{"checkout_time": "18:30", "checkout_days": []int{1, 2, 3, 4}, "holidays": []string{"2026-12-25", "2026-12-24"}})
	teams := s.obj(200, "GET", "/api/teams", alice, nil)
	if raw, _ := json.Marshal(teams); !strings.Contains(string(raw), `"checkout_days":[1,2,3,4]`) || !strings.Contains(string(raw), `"holidays":["2026-12-24","2026-12-25"]`) {
		t.Errorf("teams: %s", raw)
	}
	c := s.obj(200, "GET", "/api/me/checkout?host=laptop&tz=America/Mexico_City", alice, nil)
	// Days: any of her teams' (the instance's first team keeps Monday to Friday).
	if c["time"] != "18:30" || c["from"] != "team" || c["tz"] != "America/Mexico_City" || fmt.Sprint(c["days"]) != "[1 2 3 4 5]" {
		t.Errorf("checkout: %v", c)
	}
	c = s.obj(200, "PATCH", "/api/me/checkout", alice, map[string]any{"time": "19:15", "tz": "Europe/Madrid", "not_today": true})
	if c["time"] != "19:15" || c["from"] != "you" || c["tz"] != "Europe/Madrid" || c["not_today"] != true {
		t.Errorf("after setting: %v", c)
	}
	if code := s.code("PATCH", "/api/me/checkout", alice, map[string]any{"tz": "Mars/Olympus"}); code != 400 {
		t.Errorf("a made-up zone answered %d", code)
	}
	me := s.obj(200, "GET", "/api/collections/users/records/"+aliceID, alice, nil)
	if _, shown := me["checkout_time"]; shown {
		t.Errorf("the records API shows the checkout: %v", me)
	}
}
