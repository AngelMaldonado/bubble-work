package bubble_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

const base = "https://bubble.example"

// Bea's agent grills Cleo: a grill with Q1, Q2 and Q3 (following from Q1),
// addressed to Cleo by `who`.
func (w world) grillFor(t *testing.T, from *core.Record, who string) *core.Record {
	t.Helper()
	art, err := bubble.ArtifactStart(w.app, from, "grill", "", "Billing per client", who)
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
	if _, err := bubble.ArtifactAppend(w.app, from, art.Id, qs, "harness"); err != nil {
		t.Fatal(err)
	}
	return art
}

func answer(q string) []bubble.Entry {
	return []bubble.Entry{{Type: "answer", Data: map[string]any{"question": q, "verdict": "accepted"}}}
}

func withAvatar(t *testing.T, app core.App, u *core.Record) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	f, err := filesystem.NewFileFromBytes(buf.Bytes(), "face.png")
	if err != nil {
		t.Fatal(err)
	}
	u.Set("avatar", f)
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
}

// Addressing a grill: by id, email or name, among the people the caller sees;
// only a grill, never oneself, never someone unknown, gone or ambiguous.
func TestGrillAddressing(t *testing.T) {
	w := newWorld(t)
	bea := w.user(t, "bea@example.com", "Bea")
	cleo := w.user(t, "cleo@example.com", "Cleo")
	for _, who := range []string{cleo.Id, "CLEO@example.com", "cleo", " Cleo "} {
		art, err := bubble.ArtifactStart(w.app, bea, "grill", "", "x", who)
		if err != nil {
			t.Fatalf("%q: %v", who, err)
		}
		if art.GetString("addressee") != cleo.Id {
			t.Errorf("%q addressed %q", who, art.GetString("addressee"))
		}
	}
	if art, err := bubble.ArtifactStart(w.app, bea, "grill", "", "x", ""); err != nil || art.GetString("addressee") != "" {
		t.Errorf("no `for` addresses nobody: %v %q", err, art.GetString("addressee"))
	}

	gone := w.user(t, "gone@example.com", "Gone")
	gone.Set("deleted_at", time.Now().UTC())
	if err := w.app.Save(gone); err != nil {
		t.Fatal(err)
	}
	w.user(t, "cleo2@example.com", "Cleo")
	refusals := []struct {
		name, kind, who string
		want            bubble.Kind
	}{
		{"not a grill", "markdown", cleo.Id, bubble.KindInvalid},
		{"yourself", "grill", bea.Id, bubble.KindInvalid},
		{"yourself by email", "grill", "bea@example.com", bubble.KindInvalid},
		{"nobody", "grill", "zoe", bubble.KindNotFound},
		{"someone you cannot see (deleted)", "grill", gone.Id, bubble.KindNotFound},
		{"a deleted one by email", "grill", "gone@example.com", bubble.KindNotFound},
		{"a name two people share", "grill", "Cleo", bubble.KindInvalid},
	}
	for _, r := range refusals {
		_, err := bubble.ArtifactStart(w.app, bea, r.kind, "", "x", r.who)
		if err == nil || bubble.KindOf(err) != r.want {
			t.Errorf("%s: want kind %d, got %v", r.name, r.want, err)
		}
	}
	if _, err := bubble.ArtifactStart(w.app, bea, "grill", "", "x", "cleo2@example.com"); err != nil {
		t.Errorf("the email still says which Cleo: %v", err)
	}
}

// The person a grill is for reads it, answers it and keeps drafts on it; only
// its creator asks, hands off, pins and deletes; nobody else sees it, a
// global lead included.
func TestAddressedGrillAccess(t *testing.T) {
	w := newWorld(t) // w.person: Ana, a global lead
	bea := w.user(t, "bea@example.com", "Bea")
	cleo := w.user(t, "cleo@example.com", "Cleo")
	dan := w.user(t, "dan@example.com", "Dan")
	withAvatar(t, w.app, bea)
	art := w.grillFor(t, bea, "cleo")

	v, err := bubble.ArtifactRead(w.app, cleo, art.Id, 0)
	if err != nil {
		t.Fatalf("cleo reads the grill addressed to her: %v", err)
	}
	if len(v.Questions) != 3 || v.For == nil || v.From == nil || v.For.ID != cleo.Id || v.From.ID != bea.Id || v.From.Name != "Bea" {
		t.Fatalf("cleo's view: %+v for=%+v from=%+v", v, v.For, v.From)
	}
	l := bubble.WithLinks(w.app, v, base)
	fresh, _ := w.app.FindRecordById("users", bea.Id)
	if av := fresh.GetString("avatar"); l.From.Avatar != av || av == "" ||
		l.From.AvatarURL != base+"/api/files/"+fresh.BaseFilesPath()+"/"+av {
		t.Errorf("bea's face: %+v (avatar %q)", l.From, av)
	}
	if l.For.Avatar != "" || l.For.AvatarURL != "" {
		t.Errorf("cleo has no avatar: %+v", l.For)
	}
	if l.WatchCommand != "" {
		t.Error("the addressee's door carries the creator's watch command")
	}
	if own, _ := bubble.ArtifactRead(w.app, bea, art.Id, 0); bubble.WithLinks(w.app, own, base).WatchCommand == "" {
		t.Error("the creator lost the watch command")
	}
	if pv, _ := bubble.ArtifactRead(w.app, w.person, w.grill(t).Id, 0); pv.For != nil || pv.From != nil {
		t.Errorf("a grill with no addressee carries for/from: %+v %+v", pv.For, pv.From)
	}

	// Answering: in the app, and from her own terminal.
	if _, err := bubble.ArtifactAppend(w.app, cleo, art.Id, answer("Q1"), "app"); err != nil {
		t.Errorf("cleo answers in the app: %v", err)
	}
	if _, err := bubble.ArtifactAppend(w.app, cleo, art.Id, answer("Q2"), "harness"); err != nil {
		t.Errorf("cleo's agent records her answer: %v", err)
	}
	// Drafts: hers, apart from the creator's.
	one := map[string]bubble.DraftAnswer{"Q3": {Verdict: "override", Text: "hers"}}
	if _, err := bubble.GrillDraftSave(w.app, cleo, bubble.GrillDraft{Artifact: art.Id, Drafts: one}); err != nil {
		t.Errorf("cleo keeps a draft: %v", err)
	}
	if d, _ := bubble.GrillDraftRead(w.app, cleo, art.Id, ""); d.Drafts["Q3"].Text != "hers" {
		t.Errorf("cleo's draft: %+v", d)
	}
	if d, _ := bubble.GrillDraftRead(w.app, bea, art.Id, ""); len(d.Drafts) != 0 {
		t.Errorf("bea reads cleo's draft: %+v", d)
	}

	// What only the creator does: 403 to the addressee.
	question := []bubble.Entry{{Type: "question", Data: map[string]any{"id": "Q9", "round": float64(2), "title": "t", "body": "b"}}}
	note := []bubble.Entry{{Type: "note", Data: map[string]any{"text": "x"}}}
	forbidden := map[string]error{
		"asks":  func() error { _, err := bubble.ArtifactAppend(w.app, cleo, art.Id, question, "harness"); return err }(),
		"notes": func() error { _, err := bubble.ArtifactAppend(w.app, cleo, art.Id, note, "harness"); return err }(),
		"answers and asks": func() error {
			_, err := bubble.ArtifactAppend(w.app, cleo, art.Id, append(answer("Q3"), question...), "app")
			return err
		}(),
		"hands off": func() error { _, err := bubble.ArtifactHandoff(w.app, cleo, art.Id, nil); return err }(),
		"pins":      bubble.ArtifactPin(w.app, cleo, art.Id, true),
		"deletes":   bubble.ArtifactDelete(w.app, cleo, art.Id),
		"waits as its agent": func() error {
			_, err := bubble.ArtifactWait(context.Background(), w.app, cleo, art.Id, 0, time.Second)
			return err
		}(),
	}
	for what, err := range forbidden {
		if bubble.KindOf(err) != bubble.KindForbidden {
			t.Errorf("cleo %s: want 403, got %v", what, err)
		}
	}
	if v, _ := bubble.ArtifactRead(w.app, bea, art.Id, 0); v.Answered != 2 || v.Pinned || len(v.Questions) != 3 || v.Status != "open" {
		t.Errorf("a refused write changed it: %+v", v)
	}

	// Anybody else: it does not exist. A global lead included.
	for name, who := range map[string]*core.Record{"dan": dan, "the global lead": w.person} {
		denied := map[string]error{
			"reads":   func() error { _, err := bubble.ArtifactRead(w.app, who, art.Id, 0); return err }(),
			"answers": func() error { _, err := bubble.ArtifactAppend(w.app, who, art.Id, answer("Q3"), "app"); return err }(),
			"drafts":  func() error { _, err := bubble.GrillDraftRead(w.app, who, art.Id, ""); return err }(),
			"pins":    bubble.ArtifactPin(w.app, who, art.Id, true),
			"deletes": bubble.ArtifactDelete(w.app, who, art.Id),
			"waits": func() error {
				_, err := bubble.ArtifactWait(context.Background(), w.app, who, art.Id, 0, time.Second)
				return err
			}(),
		}
		for what, err := range denied {
			if !errors.Is(err, bubble.ErrDenied) {
				t.Errorf("%s %s: want 404, got %v", name, what, err)
			}
		}
	}

	// Listings: hers and the creator's, nobody else's.
	has := func(who *core.Record) *bubble.ArtifactView {
		list, err := bubble.ArtifactsOf(w.app, who)
		if err != nil {
			t.Fatal(err)
		}
		for i := range list {
			if list[i].ID == art.Id {
				return &list[i]
			}
		}
		return nil
	}
	if got := has(cleo); got == nil || got.From == nil || got.From.ID != bea.Id {
		t.Errorf("cleo's Brain: %+v", got)
	}
	if has(bea) == nil {
		t.Error("bea's Brain lost it")
	}
	if has(dan) != nil || has(w.person) != nil {
		t.Error("someone else lists it")
	}

	// The creator still does all of it.
	if err := bubble.ArtifactPin(w.app, bea, art.Id, true); err != nil {
		t.Errorf("bea pins: %v", err)
	}
	if err := bubble.ArtifactDelete(w.app, bea, art.Id); err != nil {
		t.Errorf("bea deletes: %v", err)
	}
}

// The creator's agent waits as usual: what the addressee answers wakes it,
// in the app or recorded by her own agent; what the creator's agent recorded
// itself does not.
func TestAddressedGrillWakesTheCreatorsAgent(t *testing.T) {
	w := newWorld(t)
	bea := w.user(t, "bea@example.com", "Bea")
	cleo := w.user(t, "cleo@example.com", "Cleo")
	art := w.grillFor(t, bea, cleo.Id) // seq 1..3

	if _, err := bubble.ArtifactAppend(w.app, bea, art.Id, answer("Q1"), "harness"); err != nil { // seq 4
		t.Fatal(err)
	}
	got, err := bubble.ArtifactWait(context.Background(), w.app, bea, art.Id, 3, 1200*time.Millisecond)
	if err != nil || len(got.Questions) != 0 {
		t.Errorf("the creator's own terminal answer woke her agent: %+v %v", got, err)
	}
	if _, err := bubble.ArtifactAppend(w.app, cleo, art.Id, answer("Q2"), "app"); err != nil { // seq 5
		t.Fatal(err)
	}
	got, err = bubble.ArtifactWait(context.Background(), w.app, bea, art.Id, 4, time.Second)
	if err != nil || strings.Join(got.Questions, ",") != "Q2" || got.Seq != 5 {
		t.Errorf("cleo's answer in the app: %+v %v", got, err)
	}
	if _, err := bubble.ArtifactAppend(w.app, cleo, art.Id, answer("Q3"), "harness"); err != nil { // seq 6
		t.Fatal(err)
	}
	got, err = bubble.WaitAnswers(context.Background(), w.app, art.Id, 5, time.Second)
	if err != nil || strings.Join(got.Questions, ",") != "Q3" {
		t.Errorf("cleo's answer from her terminal: %+v %v", got, err)
	}
}

// An ask_user round in a chat, as Grill Me's runner saves it.
func (w world) say(t *testing.T, chat *core.Record, role string, data map[string]any) *core.Record {
	t.Helper()
	col, err := w.app.FindCollectionByNameOrId("grillme_messages")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := w.app.CountRecords("grillme_messages", dbx.HashExp{"session": chat.Id})
	m := core.NewRecord(col)
	m.Set("session", chat.Id)
	m.Set("role", role)
	m.Set("content", "…")
	m.Set("n", n+1)
	if data != nil {
		m.Set("data", data)
	}
	if err := w.app.Save(m); err != nil {
		t.Fatal(err)
	}
	return m
}

func askRound(id string, questions ...string) map[string]any {
	qs := []map[string]any{}
	for _, q := range questions {
		qs = append(qs, map[string]any{"id": q, "title": "t", "choices": []string{"A", "B"}})
	}
	args, _ := json.Marshal(map[string]any{"questions": qs})
	return map[string]any{"tool_calls": []map[string]any{{"id": id, "type": "function",
		"function": map[string]any{"name": "ask_user", "arguments": string(args)}}}}
}

func setTime(t *testing.T, app core.App, table, field, id string, at time.Time) {
	t.Helper()
	if _, err := app.DB().Update(table, dbx.Params{field: at.UTC().Format("2006-01-02 15:04:05.000Z")}, dbx.HashExp{"id": id}).Execute(); err != nil {
		t.Fatal(err)
	}
}

// for_you: what waits on the person now. The grills they answer (addressed to
// them, or their own with no addressee) with something unanswered, and their
// Grill Me chats with a round open, newest first.
func TestForYou(t *testing.T) {
	w := newWorld(t) // Ana
	bea := w.user(t, "bea@example.com", "Bea")
	withAvatar(t, w.app, w.person)
	now := time.Now().UTC()

	toBea := w.grillFor(t, w.person, "bea") // Ana's agent grills Bea
	own := w.grill(t)                       // Ana's own grill
	if _, err := bubble.ArtifactStart(w.app, w.person, "grill", "", "nothing asked yet", ""); err != nil {
		t.Fatal(err)
	}
	done := w.grill(t)
	if _, err := bubble.ArtifactAppend(w.app, w.person, done.Id, append(append(answer("Q1"), answer("Q2")...), answer("Q3")...), "app"); err != nil {
		t.Fatal(err)
	}
	gone := w.grill(t)
	th := w.thread(t, "Where it went")
	if _, err := bubble.ArtifactHandoff(w.app, w.person, gone.Id, []bubble.Target{{Kind: "thread", ID: th.Id}}); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.ArtifactAppend(w.app, bea, toBea.Id, answer("Q1"), "app"); err != nil {
		t.Fatal(err)
	}

	chat := w.chat(t) // Ana's, Grill Me on
	w.say(t, chat, "user", nil)
	ask := w.say(t, chat, "assistant", askRound("call_1", "Q1", "Q2"))
	w.say(t, chat, "tool", map[string]any{"tool_call_id": "call_1", "name": "ask_user"})
	answered := w.chat(t)
	w.say(t, answered, "assistant", askRound("call_2", "Q1"))
	w.say(t, answered, "user", nil)
	w.chat(t) // nothing asked

	setTime(t, w.app, "artifacts", "touched_at", own.Id, now.Add(-3*time.Hour))
	setTime(t, w.app, "artifacts", "touched_at", toBea.Id, now.Add(-1*time.Hour))
	setTime(t, w.app, "grillme_messages", "created", ask.Id, now.Add(-2*time.Hour))

	ana, err := bubble.ForYou(w.app, w.person, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ana) != 2 || ana[0].Kind != "grillme" || ana[1].Kind != "grill" {
		t.Fatalf("ana's: %+v", ana)
	}
	if g := ana[0]; g.ID != chat.Id || g.URL != base+"/chats/"+chat.Id || g.Title != "Plan the infra" ||
		g.Unanswered != 2 || g.Total != 2 || g.From != nil || g.Watched {
		t.Errorf("ana's chat: %+v", g)
	}
	if g := ana[1]; g.ID != own.Id || g.From != nil || g.Unanswered != 3 || g.Total != 3 ||
		g.At != now.Add(-3*time.Hour).Truncate(time.Second).Format(time.RFC3339) {
		t.Errorf("ana's own grill: %+v", g)
	}

	b, err := bubble.ForYou(w.app, bea, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 1 {
		t.Fatalf("bea's: %+v", b)
	}
	g := b[0]
	fresh, _ := w.app.FindRecordById("users", w.person.Id)
	if g.Kind != "grill" || g.ID != toBea.Id || g.URL != base+"/artifact/"+toBea.Id || g.Unanswered != 2 || g.Total != 3 ||
		g.From == nil || g.From.ID != w.person.Id || g.From.Name != "Ana" || g.From.Avatar == "" ||
		g.From.AvatarURL != base+"/api/files/"+fresh.BaseFilesPath()+"/"+g.From.Avatar {
		t.Errorf("bea's grill from ana: %+v from=%+v", g, g.From)
	}

	// An agent blocked on it: watched, for whoever answers.
	ctx, cancel := context.WithCancel(context.Background())
	waiting := make(chan struct{})
	go func() {
		defer close(waiting)
		_, _ = bubble.ArtifactWait(ctx, w.app, w.person, toBea.Id, 100, 5*time.Second)
	}()
	time.Sleep(200 * time.Millisecond)
	if b, _ := bubble.ForYou(w.app, bea, base); len(b) != 1 || !b[0].Watched {
		t.Errorf("ana's agent is waiting and bea does not see it: %+v", b)
	}
	cancel()
	<-waiting

	// Grill Me off for the team: its chats wait on nobody here.
	if _, err := bubble.SetTeamFeature(w.app, w.person, w.ws.GetString("team"), "grillme", "off"); err != nil {
		t.Fatal(err)
	}
	if ana, _ := bubble.ForYou(w.app, w.person, base); len(ana) != 1 || ana[0].Kind != "grill" {
		t.Errorf("with Grill Me off: %+v", ana)
	}

	if _, err := bubble.ForYou(w.app, nil, base); !errors.Is(err, bubble.ErrNotAPerson) {
		t.Errorf("nobody: %v", err)
	}
}

// Addressing a grill, answering it as its addressee, keeping drafts and
// asking what waits: none of it is evidence. No event, no pulse in
// thread_evidence, as grilling never was.
func TestAddressedGrillWarmsNothing(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Port the engine")
	bea := w.user(t, "bea@example.com", "Bea")
	time.Sleep(5 * time.Millisecond)
	before := evidenceOf(t, w.app, th.Id)
	events := eventCount(t, w.app)

	art := w.grillFor(t, w.person, "bea@example.com")
	if _, err := bubble.GrillDraftSave(w.app, bea, bubble.GrillDraft{Artifact: art.Id,
		Drafts: map[string]bubble.DraftAnswer{"Q2": {Verdict: "accepted"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.ArtifactAppend(w.app, bea, art.Id, answer("Q1"), "app"); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.ArtifactAppend(w.app, bea, art.Id, answer("Q2"), "harness"); err != nil {
		t.Fatal(err)
	}
	for _, who := range []*core.Record{w.person, bea} {
		if _, err := bubble.ForYou(w.app, who, base); err != nil {
			t.Fatal(err)
		}
		if _, err := bubble.ArtifactsOf(w.app, who); err != nil {
			t.Fatal(err)
		}
	}

	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("the heat inputs moved: before %v, after %v", before, after)
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("an addressed grill wrote %d events", n-events)
	}
}
