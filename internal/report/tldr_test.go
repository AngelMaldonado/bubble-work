package report

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

// Two machines writing about the same project keep both TL;DRs, joined; an
// empty one is dropped.
func TestMergeTLDRs(t *testing.T) {
	s := &stored{rec: core.NewRecord(core.NewBaseCollection("reports"))}
	s.merge(Draft{Projects: []TLDR{{Project: "core", Text: "You built the sheet."}, {Project: "web", Text: " "}}}, Part{Host: "a"}, "")
	s.merge(Draft{Projects: []TLDR{{Project: "core", Text: "You reviewed it."}, {Project: "web", Text: "You fixed a link."}}}, Part{Host: "b"}, "")
	want := []TLDR{{Project: "core", Text: "You built the sheet. You reviewed it."}, {Project: "web", Text: "You fixed a link."}}
	if len(s.tldrs) != len(want) || s.tldrs[0] != want[0] || s.tldrs[1] != want[1] {
		t.Errorf("tldrs %v, want %v", s.tldrs, want)
	}
}
