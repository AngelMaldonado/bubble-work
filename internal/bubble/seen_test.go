package bubble_test

import (
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// Without the betting table, the Inbox is what was assigned to you and you
// have not opened: opening it takes it out; being assigned again brings it
// back. With the betting table on, those threads are not in it. Nothing warms.
func TestUnseenTasks(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	if _, err := bubble.SetTeamFeature(w.app, w.person, team, "betting", "off"); err != nil {
		t.Fatal(err)
	}
	th := w.thread(t, "Fix the invoice totals")
	before, events := evidenceOf(t, w.app, th.Id), eventCount(t, w.app)
	assign := func(ids ...string) {
		t.Helper()
		if _, err := bubble.SetThread(w.app, w.person, th.Id, bubble.ThreadEdit{Assignees: &ids}); err != nil {
			t.Fatal(err)
		}
	}
	inbox := func() int {
		t.Helper()
		tasks, err := bubble.UnseenTasks(w.app, w.person)
		if err != nil {
			t.Fatal(err)
		}
		return len(tasks)
	}

	// Its creator carries it and has seen it: not in their Inbox.
	if n := inbox(); n != 0 {
		t.Fatalf("a thread I created waits in my Inbox: %d", n)
	}
	assign()
	assign(w.person.Id)
	if n := inbox(); n != 1 {
		t.Fatalf("assigned and not seen: %d in the Inbox", n)
	}
	if err := bubble.MarkSeen(w.app, w.person, th.Id, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := inbox(); n != 0 {
		t.Errorf("opened, still in the Inbox: %d", n)
	}
	assign()
	assign(w.person.Id)
	if n := inbox(); n != 1 {
		t.Errorf("assigned again, not back in the Inbox: %d", n)
	}
	if _, err := bubble.SetTeamFeature(w.app, w.person, team, "betting", "on"); err != nil {
		t.Fatal(err)
	}
	if n := inbox(); n != 0 {
		t.Errorf("with the betting table, the Inbox is its bets: %d tasks", n)
	}
	if after := evidenceOf(t, w.app, th.Id); after[0] != before[0] || after[2] != before[2] {
		t.Errorf("seeing warmed the thread: %v → %v", before, after)
	}
	_ = events
}
