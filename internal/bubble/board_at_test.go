package bubble_test

import (
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// A bubble's `at` is the freshest thing that happened to it: its creation,
// then its threads' latest, warm or not. Reading it warms nothing.
func TestBubbleAt(t *testing.T) {
	w := newWorld(t)
	b, err := bubble.CreateBubble(w.app, w.person, w.ws, "Checkout", "")
	if err != nil {
		t.Fatal(err)
	}
	at := func() string {
		t.Helper()
		board, err := bubble.BoardFor(w.app, w.ws)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range board.Bubbles {
			if x.ID == b.Id {
				return x.At
			}
		}
		t.Fatal("the bubble is not on the board")
		return ""
	}
	if got, want := at(), b.GetDateTime("created").Time().UTC().Format(time.RFC3339); got != want {
		t.Errorf("a bubble with no threads: at %q, want its creation %q", got, want)
	}
	time.Sleep(1100 * time.Millisecond) // RFC3339 is to the second
	th, err := bubble.CreateThread(w.app, w.person, w.ws, "Card form", b.Id)
	if err != nil {
		t.Fatal(err)
	}
	w.move(t, th, "started")
	board, _ := bubble.BoardFor(w.app, w.ws)
	var threadAt string
	for _, x := range board.Threads {
		if x.ID == th.Id {
			threadAt = x.At
		}
	}
	if got := at(); got != threadAt || got == "" {
		t.Errorf("after a thread moved: at %q, want the thread's %q", got, threadAt)
	}
}
