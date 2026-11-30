package bubble_test

import (
	"slices"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// A bubble and a thread always start with an owner: their creator, unless
// people are named (a caller that knows sets them after, as a bet does).
func TestCreatorOwnsByDefault(t *testing.T) {
	w := newWorld(t)
	b, err := bubble.CreateBubble(w.app, w.person, w.ws, "Checkout", "pays in one step")
	if err != nil {
		t.Fatal(err)
	}
	if got := b.GetStringSlice("owners"); !slices.Equal(got, []string{w.person.Id}) {
		t.Errorf("a new bubble's owners: %v", got)
	}
	th := w.thread(t, "Order summary")
	if got := th.GetStringSlice("assignees"); !slices.Equal(got, []string{w.person.Id}) {
		t.Errorf("a new thread's assignees: %v", got)
	}
	// Unassigning later is still allowed: the rule is about creating.
	none := []string{}
	if th, err = bubble.SetThread(w.app, w.person, th.Id, bubble.ThreadEdit{Assignees: &none}); err != nil || len(th.GetStringSlice("assignees")) != 0 {
		t.Errorf("unassigning: %v %v", th.GetStringSlice("assignees"), err)
	}
}
