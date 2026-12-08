package bubble_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// A grill artifact of the world's person with three questions, Q3 following
// from Q1.
func (w world) grill(t *testing.T) *core.Record {
	t.Helper()
	art, err := bubble.ArtifactStart(w.app, w.person, "grill", "", "Billing per client", "")
	if err != nil {
		t.Fatal(err)
	}
	qs := []bubble.Entry{}
	for _, q := range []struct{ id, dep string }{{"Q1", ""}, {"Q2", ""}, {"Q3", "Q1"}} {
		data := map[string]any{"id": q.id, "round": float64(1), "title": "t " + q.id, "body": "b", "recommendation": "yes"}
		if q.dep != "" {
			data["depends_on"] = []any{q.dep}
		}
		qs = append(qs, bubble.Entry{Type: "question", Data: data})
	}
	if _, err := bubble.ArtifactAppend(w.app, w.person, art.Id, qs, "harness"); err != nil {
		t.Fatal(err)
	}
	return art
}

// A Grill Me chat of the world's person, in a team with Grill Me on.
func (w world) chat(t *testing.T) *core.Record {
	t.Helper()
	team := w.ws.GetString("team")
	if _, err := bubble.SetTeamFeature(w.app, w.person, team, "grillme", "on"); err != nil {
		t.Fatal(err)
	}
	col, err := w.app.FindCollectionByNameOrId("grillme_sessions")
	if err != nil {
		t.Fatal(err)
	}
	s := core.NewRecord(col)
	s.Set("owner", w.person.Id)
	s.Set("team", team)
	s.Set("title", "Plan the infra")
	s.Set("mode", "plan")
	s.Set("status", "idle")
	if err := w.app.Save(s); err != nil {
		t.Fatal(err)
	}
	return s
}

func drafts(t *testing.T, app core.App) int {
	t.Helper()
	n, err := app.CountRecords("grill_drafts")
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// Keeping unsent picks is not evidence, nor movement: no event, no warmth, no
// pulse in thread_evidence, and the grill it belongs to does not move either
// (an artifact's expiry, a chat's place in the list).
func TestGrillDraftsWarmNothing(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Port the engine")
	art := w.grill(t)
	chat := w.chat(t)
	time.Sleep(5 * time.Millisecond)

	before := evidenceOf(t, w.app, th.Id)
	events := eventCount(t, w.app)
	artBefore, _ := w.app.FindRecordById("artifacts", art.Id)
	chatBefore, _ := w.app.FindRecordById("grillme_sessions", chat.Id)

	for i := 0; i < 3; i++ {
		time.Sleep(5 * time.Millisecond)
		if _, err := bubble.GrillDraftSave(w.app, w.person, bubble.GrillDraft{
			Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q1": {Verdict: "override", Text: strings.Repeat("x", i+1)}},
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := bubble.GrillDraftSave(w.app, w.person, bubble.GrillDraft{
			Session: chat.Id, Round: "call_1", Picks: map[string]string{"Q1": "A", "Q2": ""},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := bubble.GrillDraftRead(w.app, w.person, art.Id, ""); err != nil {
		t.Fatal(err)
	}
	if err := bubble.GrillDraftClear(w.app, w.person, "", chat.Id); err != nil {
		t.Fatal(err)
	}

	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("drafts moved the heat inputs: before %v, after %v", before, after)
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("drafts wrote %d events", n-events)
	}
	artAfter, _ := w.app.FindRecordById("artifacts", art.Id)
	for _, f := range []string{"touched_at", "agent_at", "updated"} {
		if artAfter.GetString(f) != artBefore.GetString(f) {
			t.Errorf("the artifact's %s moved: %q → %q", f, artBefore.GetString(f), artAfter.GetString(f))
		}
	}
	chatAfter, _ := w.app.FindRecordById("grillme_sessions", chat.Id)
	if chatAfter.GetString("updated") != chatBefore.GetString("updated") {
		t.Errorf("the chat moved up the list: %q → %q", chatBefore.GetString("updated"), chatAfter.GetString("updated"))
	}
}

// Only the person keeps a draft, only on a grill they can see, and only in the
// shape its grill takes.
func TestGrillDraftGuard(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	art := w.grill(t)
	chat := w.chat(t)
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}
	one := map[string]bubble.DraftAnswer{"Q1": {Verdict: "accepted"}}
	if _, err := bubble.GrillDraftSave(w.app, w.person, bubble.GrillDraft{Artifact: art.Id, Drafts: one}); err != nil {
		t.Fatal(err)
	}

	// Somebody else's grill does not exist for them, to read or to write.
	if _, err := bubble.GrillDraftRead(w.app, bea, art.Id, ""); !errors.Is(err, bubble.ErrDenied) {
		t.Errorf("bea reads ana's artifact draft: %v", err)
	}
	if _, err := bubble.GrillDraftSave(w.app, bea, bubble.GrillDraft{Artifact: art.Id, Drafts: one}); !errors.Is(err, bubble.ErrDenied) {
		t.Errorf("bea writes on ana's artifact: %v", err)
	}
	if err := bubble.GrillDraftClear(w.app, bea, art.Id, ""); !errors.Is(err, bubble.ErrDenied) {
		t.Errorf("bea clears ana's draft: %v", err)
	}
	if _, err := bubble.GrillDraftRead(w.app, bea, "", chat.Id); !errors.Is(err, bubble.ErrDenied) {
		t.Errorf("bea reads ana's chat draft: %v", err)
	}
	if _, err := bubble.GrillDraftRead(w.app, nil, art.Id, ""); !errors.Is(err, bubble.ErrNotAPerson) {
		t.Errorf("nobody: %v", err)
	}
	if d, _ := bubble.GrillDraftRead(w.app, w.person, art.Id, ""); d.Drafts["Q1"].Verdict != "accepted" {
		t.Errorf("ana lost her draft: %+v", d)
	}

	invalid := map[string]bubble.GrillDraft{
		"neither":                {Drafts: one},
		"both":                   {Artifact: art.Id, Session: chat.Id, Drafts: one},
		"a made-up verdict":      {Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q1": {Verdict: "maybe"}}},
		"picks on an artifact":   {Artifact: art.Id, Round: "r", Picks: map[string]string{"Q1": "A"}},
		"answers in a chat":      {Session: chat.Id, Drafts: one},
		"picks without a round":  {Session: chat.Id, Picks: map[string]string{"Q1": "A"}},
		"an empty question id":   {Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"": {Verdict: "accepted"}}},
		"an answer too long":     {Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q1": {Verdict: "override", Text: strings.Repeat("x", 20001)}}},
		"a question id too long": {Session: chat.Id, Round: "r", Picks: map[string]string{strings.Repeat("Q", 101): "A"}},
	}
	for name, in := range invalid {
		if _, err := bubble.GrillDraftSave(w.app, w.person, in); err == nil || bubble.KindOf(err) != bubble.KindInvalid {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}

	md, err := bubble.ArtifactStart(w.app, w.person, "markdown", "", "Notes", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.GrillDraftSave(w.app, w.person, bubble.GrillDraft{Artifact: md.Id, Drafts: one}); bubble.KindOf(err) != bubble.KindInvalid {
		t.Errorf("a markdown artifact has no questions: %v", err)
	}

	// Grill Me switched off for the team: its chats keep nothing either.
	if _, err := bubble.SetTeamFeature(w.app, w.person, team, "grillme", "off"); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.GrillDraftSave(w.app, w.person, bubble.GrillDraft{Session: chat.Id, Round: "r", Picks: map[string]string{"Q1": "A"}}); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("grill me off: %v", err)
	}
}

// A draft goes once what it drafts is settled: each answer given, here or in
// the terminal, takes its question out; a hand-off, a delete or a round
// answered takes all of it.
func TestGrillDraftsGoWhenSettled(t *testing.T) {
	w := newWorld(t)
	art := w.grill(t)
	save := func(d bubble.GrillDraft) {
		t.Helper()
		if _, err := bubble.GrillDraftSave(w.app, w.person, d); err != nil {
			t.Fatal(err)
		}
	}
	read := func() bubble.GrillDraft {
		t.Helper()
		d, err := bubble.GrillDraftRead(w.app, w.person, art.Id, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	save(bubble.GrillDraft{Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{
		"Q1": {Verdict: "accepted", Text: "ignored"}, "Q2": {Verdict: "override", Text: "mine"},
	}, Reopened: map[string]bool{"Q9": true, "Q8": false}})
	got := read()
	want := map[string]bubble.DraftAnswer{"Q1": {Verdict: "accepted"}, "Q2": {Verdict: "override", Text: "mine"}}
	if !reflect.DeepEqual(got.Drafts, want) || !reflect.DeepEqual(got.Reopened, map[string]bool{"Q9": true}) {
		t.Fatalf("kept %+v / %+v", got.Drafts, got.Reopened)
	}

	// Answered in the terminal: that question's draft goes, the rest stays.
	if _, err := bubble.ArtifactAppend(w.app, w.person, art.Id, []bubble.Entry{
		{Type: "answer", Data: map[string]any{"question": "Q1", "verdict": "accepted"}},
	}, "harness"); err != nil {
		t.Fatal(err)
	}
	if got := read(); !reflect.DeepEqual(got.Drafts, map[string]bubble.DraftAnswer{"Q2": {Verdict: "override", Text: "mine"}}) {
		t.Errorf("after the terminal answered Q1: %+v", got.Drafts)
	}
	// Sent from the app: nothing left, no row left.
	save(bubble.GrillDraft{Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q2": {Verdict: "override", Text: "mine"}}})
	if _, err := bubble.ArtifactAppend(w.app, w.person, art.Id, []bubble.Entry{
		{Type: "answer", Data: map[string]any{"question": "Q2", "verdict": "override", "text": "mine"}},
	}, "app"); err != nil {
		t.Fatal(err)
	}
	if got := read(); len(got.Drafts)+len(got.Reopened) != 0 || drafts(t, w.app) != 0 {
		t.Errorf("after sending everything: %+v, %d rows", got, drafts(t, w.app))
	}
	// An empty draft is no draft.
	save(bubble.GrillDraft{Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q3": {Verdict: "accepted"}}})
	save(bubble.GrillDraft{Artifact: art.Id})
	if n := drafts(t, w.app); n != 0 {
		t.Errorf("an empty save kept %d rows", n)
	}

	// Handed off: it goes, and no new one is kept; clearing still works.
	save(bubble.GrillDraft{Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q3": {Verdict: "accepted"}}})
	th := w.thread(t, "Where it went")
	if _, err := bubble.ArtifactHandoff(w.app, w.person, art.Id, []bubble.Target{{Kind: "thread", ID: th.Id}}); err != nil {
		t.Fatal(err)
	}
	if n := drafts(t, w.app); n != 0 {
		t.Errorf("the hand-off kept %d drafts", n)
	}
	if _, err := bubble.GrillDraftSave(w.app, w.person, bubble.GrillDraft{Artifact: art.Id, Drafts: map[string]bubble.DraftAnswer{"Q3": {Verdict: "accepted"}}}); err == nil || !strings.Contains(err.Error(), "handed off") {
		t.Errorf("a draft on a handed-off grill: %v", err)
	}
	if err := bubble.GrillDraftClear(w.app, w.person, art.Id, ""); err != nil {
		t.Errorf("clearing a handed-off grill's draft: %v", err)
	}

	// Deleted: its draft goes with it.
	other := w.grill(t)
	save(bubble.GrillDraft{Artifact: other.Id, Drafts: map[string]bubble.DraftAnswer{"Q1": {Verdict: "accepted"}}})
	if err := bubble.ArtifactDelete(w.app, w.person, other.Id); err != nil {
		t.Fatal(err)
	}
	if n := drafts(t, w.app); n != 0 {
		t.Errorf("the delete kept %d drafts", n)
	}

	// A chat: the round answered (the person wrote) takes its picks.
	chat := w.chat(t)
	save(bubble.GrillDraft{Session: chat.Id, Round: "call_1", Picks: map[string]string{"Q1": "B", "Q2": ""}})
	if d, _ := bubble.GrillDraftRead(w.app, w.person, "", chat.Id); d.Round != "call_1" || !reflect.DeepEqual(d.Picks, map[string]string{"Q1": "B", "Q2": ""}) {
		t.Errorf("the chat's picks: %+v", d)
	}
	if err := bubble.ForgetSessionDrafts(w.app, chat.Id); err != nil {
		t.Fatal(err)
	}
	if d, _ := bubble.GrillDraftRead(w.app, w.person, "", chat.Id); d.Round != "" || len(d.Picks) != 0 {
		t.Errorf("after the round was answered: %+v", d)
	}
	save(bubble.GrillDraft{Session: chat.Id, Round: "call_2", Picks: map[string]string{"Q1": "B"}})
	if err := w.app.Delete(chat); err != nil {
		t.Fatal(err)
	}
	if n := drafts(t, w.app); n != 0 {
		t.Errorf("the chat's delete kept %d drafts", n)
	}
}
