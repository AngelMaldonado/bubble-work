package report

import (
	"slices"
	"testing"
)

func TestApplyToDoc(t *testing.T) {
	doc := "# T\n\n- [ ] Step one\n- [x] Step two\n- [ ] Step  Three\n\n```\n- [ ] Step one\n## Logbook\n```\n\n## Logbook\n\n- earlier\n\n## After\n\ntext\n"
	out, ticked, missing := applyToDoc(doc, "- 2026-11-26 · Report: did it.", []string{"step one", "Step Three", "Step four"})
	want := "# T\n\n- [x] Step one\n- [x] Step two\n- [x] Step  Three\n\n```\n- [ ] Step one\n## Logbook\n```\n\n## Logbook\n\n- earlier\n- 2026-11-26 · Report: did it.\n\n## After\n\ntext\n"
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	if !slices.Equal(ticked, []string{"step one", "Step Three"}) || !slices.Equal(missing, []string{"Step four"}) {
		t.Errorf("ticked %v missing %v", ticked, missing)
	}
}

func TestApplyToDocNewLogbook(t *testing.T) {
	out, _, _ := applyToDoc("# T\n\nbody\n\n", "- a line", nil)
	if out != "# T\n\nbody\n\n## Logbook\n\n- a line\n" {
		t.Errorf("got %q", out)
	}
	out, _, _ = applyToDoc("", "- a line", nil)
	if out != "## Logbook\n\n- a line\n" {
		t.Errorf("empty doc: %q", out)
	}
	out, _, _ = applyToDoc("# T\n\n## Logbook\n", "- first", nil)
	if out != "# T\n\n## Logbook\n\n- first\n" {
		t.Errorf("empty section: %q", out)
	}
	out, _, _ = applyToDoc("# T\n## Bitácora\n- x\n", "- y", nil)
	if out != "# T\n## Bitácora\n- x\n- y\n" {
		t.Errorf("spanish heading: %q", out)
	}
}

func TestApplyToDocNothing(t *testing.T) {
	doc := "# T\n- [ ] a\n"
	if out, _, _ := applyToDoc(doc, "", nil); out != doc {
		t.Errorf("no line, no ticks changed it: %q", out)
	}
}
