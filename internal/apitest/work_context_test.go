package apitest_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

func TestSequenceNextIncludesCooldown(t *testing.T) {
	s := boot(t)
	_, lead := s.person("lead@bubble.test", "Lead", "lead")
	teams := s.obj(200, "GET", "/api/teams", lead, nil)["teams"].([]any)
	team := teams[0].(map[string]any)["id"].(string)
	anchor := time.Now().UTC().AddDate(0, 0, -8).Truncate(24 * time.Hour)
	s.obj(200, "PATCH", "/api/teams/"+team, lead, map[string]any{
		"cycle_weeks": 1, "cooldown_weeks": 1, "cycle_start": anchor.Format("2006-01-02"),
	})
	out := s.toolText(lead, "sequence_next", map[string]any{"team": team})
	var got struct{ Period flow.Period }
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode sequence_next: %v: %s", err, out)
	}
	p := got.Period
	if p.Kind != flow.KindCooldown || p.Number != 1 || !p.Start.Equal(anchor.AddDate(0, 0, 7)) || !p.End.Equal(anchor.AddDate(0, 0, 14)) {
		t.Fatalf("sequence_next gave period %+v, want the cooldown after the first cycle starting at %s", p, anchor)
	}
	var ctx struct {
		Period    flow.Period
		NextBuild flow.Period `json:"next_build"`
		Items     []any
	}
	if err := json.Unmarshal([]byte(s.toolText(lead, "team_context", map[string]any{"team": team, "items": true})), &ctx); err != nil || ctx.Period.Kind != flow.KindCooldown || ctx.NextBuild.Number != 2 || len(ctx.Items) != 0 {
		t.Fatalf("cooldown should have no plan: %+v (%v)", ctx, err)
	}
}

func TestWorkContextAndBetVisibility(t *testing.T) {
	s := boot(t)
	leadID, lead := s.person("shaper@bubble.test", "Shaper", "member")
	ownerID, owner := s.person("operator@bubble.test", "Operator", "member")
	guestID, guest := s.person("guest@bubble.test", "Guest", "member")
	makeTeam := func(name string, members map[string]string) string {
		id := s.obj(200, "POST", "/api/collections/teams/records", s.su, map[string]any{"name": name})["id"].(string)
		for user, role := range members {
			s.obj(200, "POST", "/api/collections/team_members/records", s.su, map[string]any{"team": id, "user": user, "role": role})
		}
		return id
	}
	bets := makeTeam("Bets", map[string]string{leadID: "lead", ownerID: "member"})
	manual := makeTeam("Manual", map[string]string{leadID: "member", ownerID: "lead"})
	s.obj(200, "POST", "/api/teams/"+manual+"/features", owner, map[string]any{"key": "betting", "value": "off"})
	ws := s.obj(200, "POST", "/api/collections/workspaces/records", lead,
		map[string]any{"team": bets, "name": "Delivery", "slug": "delivery"})["id"].(string)
	for _, user := range []string{ownerID, guestID} {
		s.obj(200, "POST", "/api/collections/memberships/records", s.su, map[string]any{"workspace": ws, "user": user, "role": "member"})
	}
	var context func(string, map[string]any) map[string]any = func(tok string, args map[string]any) map[string]any {
		var out map[string]any
		if err := json.Unmarshal([]byte(s.toolText(tok, "team_context", args)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before, _ := s.app.CountRecords("events")
	active := context(lead, map[string]any{"project": "delivery", "items": true})
	if active["role"] != "lead" || active["features"].(map[string]any)["betting"] != true {
		t.Fatalf("betting team: %v", active)
	}
	other := context(lead, map[string]any{"team": manual})
	if other["role"] != "member" || other["features"].(map[string]any)["betting"] != false {
		t.Fatalf("manual team: %v", other)
	}
	if c := s.code("GET", "/api/work/context?project=delivery", guest, nil); c != 404 {
		t.Fatalf("project invitation exposed team context: %d", c)
	}
	if after, _ := s.app.CountRecords("events"); before != after {
		t.Fatalf("context read wrote %d events", after-before)
	}
	pitch := s.obj(200, "POST", "/api/pitches", lead, map[string]any{"team": bets, "title": "Rehearse", "body": "Do not touch the live event.", "status": "ready"})["id"].(string)
	cycle := active["period"].(map[string]any)["number"]
	bet := s.obj(200, "POST", "/api/pitches/"+pitch+"/bet", lead, map[string]any{"workspace": ws, "cycle": cycle, "owners": []string{ownerID}})
	work := "Bearer " + s.obj(200, "POST", "/api/tokens", owner, map[string]any{"name": "operator"})["token"].(string)
	if text := s.toolText(work, "bet_lookup", map[string]any{"team": bets}); strings.Contains(text, "live event") || !strings.Contains(text, pitch) {
		t.Fatalf("summary: %s", text)
	}
	if text := s.toolText(work, "bet_lookup", map[string]any{"team": bets, "bet": bet["bubble"]}); !strings.Contains(text, "Do not touch the live event") || !strings.Contains(text, "/inbox?bet=") {
		t.Fatalf("detail: %s", text)
	}
	if c := s.code("GET", "/api/work/bets?team="+bets+"&bet="+pitch, guest, nil); c == 200 {
		t.Fatal("project guest could read the bet")
	}
	var thread struct{ ID, URL string }
	if err := json.Unmarshal([]byte(s.toolText(work, "thread_create", map[string]any{
		"project": "delivery", "name": "Write rehearsal brief", "bubble": bet["bubble"],
	})), &thread); err != nil || thread.ID == "" || thread.URL == "" {
		t.Fatalf("create receipt: %+v (%v)", thread, err)
	}
	for _, ref := range []string{thread.URL, "delivery#1"} {
		var resolved struct{ ID, URL string }
		if err := json.Unmarshal([]byte(s.toolText(work, "work_open", map[string]any{"thread": ref})), &resolved); err != nil || resolved != thread {
			t.Errorf("work_open(%q) returned %+v (%v)", ref, resolved, err)
		}
	}
}

func TestThreadCommentsPurged(t *testing.T) {
	s := boot(t)
	runner := core.NewMigrationsRunner(s.app, core.AppMigrations)
	const purge = "1788574000_purge_thread_comments.go"
	const keep = "1788573500_comments_to_notes.go"
	// Back to just before `name`, however many migrations came after it.
	rollBack := func(name string) {
		t.Helper()
		down := []string{}
		for i := 0; i < 50 && !slices.Contains(down, name); i++ {
			r, err := runner.Down(1)
			if err != nil || len(r) == 0 {
				t.Fatalf("roll back to before %s: %v (%v)", name, down, err)
			}
			down = append(down, r...)
		}
		if !slices.Contains(down, name) {
			t.Fatalf("roll back to before %s: %v", name, down)
		}
	}
	beforePurge := func() { t.Helper(); rollBack(purge) }
	rollBack(keep)
	actor, alice := s.person("alice@bubble.test", "Alice", "member")
	ws := s.obj(200, "POST", "/api/collections/workspaces/records", alice,
		map[string]any{"name": "Alpha", "slug": "alpha"})["id"].(string)
	thread := s.obj(200, "POST", "/api/collections/threads/records", alice,
		map[string]any{"workspace": ws, "name": "Existing thread"})["id"].(string)
	getEvidence := func() *core.Record {
		t.Helper()
		r, err := s.app.FindRecordById("thread_evidence", thread)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// Seed a pre-purge comment and its separate pulse event.
	s.obj(200, "POST", "/api/collections/comments/records", s.su, map[string]any{
		"thread": thread, "author": actor, "body": "Archived text",
	})
	// And one by somebody who has since left: the thread's owner keeps it.
	goneID, _ := s.person("gone@bubble.test", "Gone", "member")
	last := s.obj(200, "POST", "/api/collections/comments/records", s.su, map[string]any{
		"thread": thread, "author": goneID, "body": "Left behind",
	})
	gone, err := s.app.FindRecordById("users", goneID)
	if err != nil {
		t.Fatal(err)
	}
	gone.Set("deleted_at", time.Now().UTC())
	if err := s.app.Save(gone); err != nil {
		t.Fatal(err)
	}
	event := s.obj(200, "POST", "/api/collections/events/records", s.su, map[string]any{
		"workspace": ws, "target_type": "thread", "target": thread, "actor": actor,
		"kind": "comment", "at": time.Now().UTC().Add(time.Minute),
	})
	before := getEvidence()
	if before.GetString("last_any_at") != event["at"] || before.GetString("last_warm_at") == event["at"] {
		t.Fatal("fixture comment must count as pulse, not heat")
	}
	if up, err := runner.Up(); err != nil || !slices.Contains(up, keep) || !slices.Contains(up, purge) {
		t.Fatalf("apply the purge: %v (%v)", up, err)
	}
	// Both comments became one note of Alice's, dated by the last one.
	notes, err := s.app.FindRecordsByFilter("personal_notes", "owner = {:o}", "", 0, 0, dbx.Params{"o": actor})
	if err != nil || len(notes) != 1 {
		t.Fatalf("Alice's notes: %d (%v)", len(notes), err)
	}
	n := notes[0]
	if n.GetString("title") != "Existing thread" || n.GetString("workspace") != ws || n.GetString("kind") != "note" ||
		!strings.Contains(n.GetString("body"), "Archived text") || !strings.Contains(n.GetString("body"), "Left behind") ||
		strings.Index(n.GetString("body"), "Archived text") > strings.Index(n.GetString("body"), "Left behind") {
		t.Errorf("the note: %q in %q: %q", n.GetString("title"), n.GetString("workspace"), n.GetString("body"))
	}
	if n.GetString("created") != last["created"] || n.GetString("updated") != last["created"] {
		t.Errorf("the note is dated %s, not by its last comment", n.GetString("created"))
	}
	if c, _ := s.app.CountRecords("personal_notes", dbx.HashExp{"owner": goneID}); c != 0 {
		t.Error("somebody who left got a note")
	}
	if _, err := s.app.FindCollectionByNameOrId("comments"); err == nil || s.app.HasTable("comments") {
		t.Error("the comments collection and its table must be gone")
	}
	if code := s.code("GET", "/api/collections/comments/records", s.su, nil); code != 404 {
		t.Errorf("comment list status %d, want 404 even for an admin", code)
	}
	after := getEvidence()
	for _, field := range []string{"last_any_at", "last_warm_at", "warm_count"} {
		if after.GetString(field) != before.GetString(field) {
			t.Errorf("purge changed %s from %q to %q", field, before.GetString(field), after.GetString(field))
		}
	}
	beforePurge()
	if n, err := s.app.CountRecords("comments"); n != 0 || err != nil {
		t.Errorf("rollback should restore only the empty collection, got %d rows (%v)", n, err)
	}
}
