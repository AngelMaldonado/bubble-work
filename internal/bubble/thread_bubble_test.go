package bubble_test

import (
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// A new thread goes into a bubble by its id or by the name of an open bubble
// of the project, in any case; a closed bubble is reached only by its id.
func TestThreadBubbleByName(t *testing.T) {
	w := newWorld(t)
	mk := func(name string) string {
		b, err := bubble.CreateBubble(w.app, w.person, w.ws, name, "")
		if err != nil {
			t.Fatal(err)
		}
		return b.Id
	}
	checkout := mk("Checkout")
	mk("Twins")
	mk("twins")
	old := mk("Archive")
	closed := true
	if _, err := bubble.SetBubble(w.app, w.person, old, bubble.BubbleEdit{Closed: &closed}); err != nil {
		t.Fatal(err)
	}

	for _, ref := range []string{checkout, "Checkout", "  cHeCkOuT "} {
		th, err := bubble.CreateThread(w.app, w.person, w.ws, "Pay", ref)
		if err != nil {
			t.Errorf("ref %q: %v", ref, err)
		} else if th.GetString("bubble") != checkout {
			t.Errorf("ref %q: bubble %q", ref, th.GetString("bubble"))
		}
	}
	// By id, a closed bubble still takes threads, as before.
	if th, err := bubble.CreateThread(w.app, w.person, w.ws, "Late", old); err != nil || th.GetString("bubble") != old {
		t.Errorf("closed bubble by id: %v", err)
	}
	if th, err := bubble.CreateThread(w.app, w.person, w.ws, "Loose", ""); err != nil || th.GetString("bubble") != "" {
		t.Errorf("loose thread: %v", err)
	}

	for ref, want := range map[string]bubble.Kind{
		"Nowhere": bubble.KindNotFound,
		"Archive": bubble.KindNotFound, // closed: not reachable by name
		"TWINS":   bubble.KindInvalid,  // two open bubbles share it
	} {
		if _, err := bubble.CreateThread(w.app, w.person, w.ws, "X", ref); err == nil || bubble.KindOf(err) != want {
			t.Errorf("ref %q: err %v (kind %v), want kind %v", ref, err, bubble.KindOf(err), want)
		}
	}

	// Moving a thread by name goes through the same door.
	th := w.thread(t, "Receipt")
	name := "checkout"
	if th, err := bubble.SetThread(w.app, w.person, th.Id, bubble.ThreadEdit{Bubble: &name}); err != nil || th.GetString("bubble") != checkout {
		t.Errorf("set by name: %v", err)
	}
}
