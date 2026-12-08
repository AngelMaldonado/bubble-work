package md

import "testing"

// Checkboxes addresses each one as ToggleTodo does, says its nesting and the
// heading it sits under, and reads only real checkboxes.
func TestCheckboxes(t *testing.T) {
	doc := "# Plan\n\n- [ ] first\n  - [x] nested done\n- a bullet\n\n## M2 · Later\n\n\t- [ ] tabbed\n* [X] star\n"
	got := Checkboxes(doc)
	want := []Checkbox{
		{Index: 0, Text: "first", Level: 0, Heading: "Plan"},
		{Index: 1, Text: "nested done", Done: true, Level: 1, Heading: "Plan"},
		{Index: 2, Text: "tabbed", Level: 1, Heading: "M2 · Later"},
		{Index: 3, Text: "star", Done: true, Level: 0, Heading: "M2 · Later"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	// The same index ticks the same line.
	next, err := ToggleTodo(doc, got[2].Index, got[2].Text, true)
	if err != nil || !Checkboxes(next)[2].Done {
		t.Errorf("toggling index 2: %v", err)
	}
}
