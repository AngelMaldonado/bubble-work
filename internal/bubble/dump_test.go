package bubble_test

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

func (w world) user(t *testing.T, email, name string) *core.Record {
	t.Helper()
	users, err := w.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	u := core.NewRecord(users)
	u.Set("email", email)
	u.Set("name", name)
	u.Set("role", "member")
	u.Set("verified", true)
	u.SetPassword("longpassword1")
	if err := w.app.Save(u); err != nil {
		t.Fatal(err)
	}
	return u
}

func eventCount(t *testing.T, app core.App) int {
	t.Helper()
	n, err := app.CountRecords("events")
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// Capturing into the Dump, moving an idea between the bucket and a team,
// keeping something in the Brain and grilling about an idea: none of it warms
// a thread or counts as pulse, and none of it is an event.
func TestDumpAndBrainWarmNothing(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}
	th := w.thread(t, "Port the engine")
	before, events := evidenceOf(t, w.app, th.Id), eventCount(t, w.app)

	idea, err := bubble.IdeaCapture(w.app, bea, team, "Saved cards", "three buyers asked")
	if err != nil {
		t.Fatal(err)
	}
	global, err := bubble.IdeaCapture(w.app, w.person, bubble.Bucket, "A supplier portal", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.IdeaUpdate(w.app, w.person, global.ID, nil, nil, &team); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.BrainCapture(w.app, bea, "only mine\nnot the team's"); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.ArtifactStart(w.app, bea, "grill", idea.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.IdeaDecide(w.app, w.person, idea.ID, th.Id, ""); err != nil {
		t.Fatal(err)
	}

	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("the Dump and the Brain moved the heat inputs: before %v, after %v", before, after)
	}
	if n := eventCount(t, w.app); n != events {
		t.Errorf("the Dump and the Brain wrote %d events", n-events)
	}
}

// A member reads what they captured; the team's leads read the whole Dump; the
// bucket is the global lead's until an idea moves to a team; the Brain is its
// owner's alone, global lead included.
func TestDumpAndBrainVisibility(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	bea := w.user(t, "bea@example.com", "Bea")
	cal := w.user(t, "cal@example.com", "Cal")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}

	mine, err := bubble.IdeaCapture(w.app, w.person, team, "Dark mode", "")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := w.app.FindRecordById("dump_items", mine.ID)
	r.Set("source", "whatsapp")
	r.Set("source_from", "Ana Sales")
	if err := w.app.Save(r); err != nil {
		t.Fatal(err)
	}

	if _, err := bubble.IdeaRead(w.app, bea, mine.ID); err == nil {
		t.Error("a member read someone else's capture")
	}
	hers, err := bubble.IdeaCapture(w.app, bea, team, "Saved cards", "")
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := bubble.Ideas(w.app, bea, "", "", false); len(list) != 1 || list[0].ID != hers.ID {
		t.Errorf("a member's Dump is their own captures: %d items", len(list))
	}
	if list, _ := bubble.Ideas(w.app, w.person, "", "", false); len(list) != 2 {
		t.Errorf("the lead reads the whole Dump: %d items", len(list))
	}
	if lead, _ := bubble.IdeaRead(w.app, w.person, mine.ID); lead.From != "Ana Sales" {
		t.Errorf("the lead lost who sent it: %q", lead.From)
	}
	if _, err := bubble.IdeaUpdate(w.app, bea, mine.ID, ptr("hijacked"), nil, nil); err == nil {
		t.Error("a member changed someone else's idea")
	}
	if _, err := bubble.IdeaRead(w.app, cal, mine.ID); err == nil {
		t.Error("someone outside the team read its Dump")
	}

	global, err := bubble.IdeaCapture(w.app, w.person, bubble.Bucket, "A supplier portal", "")
	if err != nil {
		t.Fatal(err)
	}
	if global.Team != "" {
		t.Fatalf("the bucket has a team: %q", global.Team)
	}
	if _, err := bubble.IdeaCapture(w.app, bea, bubble.Bucket, "x", ""); err == nil {
		t.Error("a member dumped into the global bucket")
	}
	if _, err := bubble.IdeaRead(w.app, bea, global.ID); err == nil {
		t.Error("a member read the global bucket")
	}
	if _, err := bubble.IdeaDecide(w.app, w.person, global.ID, "", ""); err != nil {
		t.Errorf("undeciding a bucket idea: %v", err)
	}
	if _, err := bubble.IdeaUpdate(w.app, w.person, global.ID, nil, nil, &team); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.IdeaRead(w.app, bea, global.ID); err == nil {
		t.Error("moved to the team, a member reads a capture that is not theirs")
	}
	// A bucket idea that becomes work finds its team there.
	other, _ := bubble.IdeaCapture(w.app, w.person, bubble.Bucket, "A second portal", "")
	th := w.thread(t, "Port the engine")
	if got, err := bubble.IdeaDecide(w.app, w.person, other.ID, th.Id, ""); err != nil || got.Team != team {
		t.Errorf("a bucket idea triaged into a thread: team %q, err %v; want %q", got.Team, err, team)
	}

	note, err := bubble.BrainCapture(w.app, bea, "only mine")
	if err != nil {
		t.Fatal(err)
	}
	if space, _ := bubble.Space(w.app, bea); len(space) != 0 {
		t.Errorf("a quick dump landed on the My space canvas: %v", space)
	}
	if _, err := bubble.SpaceUpdate(w.app, w.person, note.ID, bubble.SpaceEdit{Title: ptr("x")}); err == nil {
		t.Error("the global lead wrote in someone else's Brain")
	}
	art, err := bubble.ArtifactStart(w.app, bea, "grill", "", "Pricing", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.ArtifactRead(w.app, w.person, art.Id, 0); err == nil {
		t.Error("the global lead read someone else's grill")
	}
	if list, _ := bubble.ArtifactsOf(w.app, w.person); len(list) != 0 {
		t.Errorf("the global lead lists someone else's artifacts: %d", len(list))
	}
}

func ptr[T any](v T) *T { return &v }
