package bubble_test

import (
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// The checkboxes of the threads asked for, with the hash and index a tick
// needs; a thread someone may not read is left out, and so is one with no
// checkboxes. Reading warms nothing.
func TestTodos(t *testing.T) {
	w := newWorld(t)
	th := w.thread(t, "Catalogue the charts")
	w.write(t, th, "# Plan\n\n- [x] east cabinet\n- [ ] torn ones\n  - [ ] the 1890 atlas\n")
	bare := w.thread(t, "No boxes")
	w.write(t, bare, "Just prose.\n")

	before := evidenceOf(t, w.app, th.Id)
	got, err := bubble.Todos(w.app, w.person, w.tree, []string{th.Id, bare.Id, "missing", th.Id})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Threads) != 1 || got.Threads[0].ID != th.Id || len(got.Threads[0].Items) != 3 || got.Threads[0].Hash == "" {
		t.Fatalf("todos: %+v", got)
	}
	it := got.Threads[0].Items[2]
	if it.Index != 2 || it.Text != "the 1890 atlas" || it.Done || it.Level != 1 || it.Heading != "Plan" {
		t.Errorf("the nested one: %+v", it)
	}
	if evidenceOf(t, w.app, th.Id) != before {
		t.Error("reading the checkboxes warmed the thread")
	}

	// Ticking it with what was read works.
	if _, err := bubble.Apply(w.app, w.person, w.tree, w.ws, w.repo, th.GetString("doc_path"), "test",
		bubble.Patch{Base: got.Threads[0].Hash, Todo: &bubble.Todo{Index: it.Index, Text: it.Text, Done: true}}); err != nil {
		t.Fatalf("tick: %v", err)
	}
	again, _ := bubble.Todos(w.app, w.person, w.tree, []string{th.Id})
	if !again.Threads[0].Items[2].Done {
		t.Error("the tick did not land on the same checkbox")
	}

	stranger := w.user(t, "nobody.todo@example.com", "Nobody")
	if out, err := bubble.Todos(w.app, stranger, w.tree, []string{th.Id}); err != nil || len(out.Threads) != 0 {
		t.Errorf("someone outside read them: %+v %v", out, err)
	}
}
