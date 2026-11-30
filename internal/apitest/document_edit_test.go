package apitest_test

import (
	"strings"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

func TestCompactDocumentEdit(t *testing.T) {
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	s.obj(200, "POST", "/api/collections/workspaces/records", alice,
		map[string]any{"name": "Alpha", "slug": "alpha"})

	const path = "docs/qa.md"
	original := "# QA\n\n- [ ] Smoke test\n" + strings.Repeat("Background notes.\n", 50)
	s.toolText(alice, "document_replace", map[string]any{
		"project": "alpha", "path": path, "base": tree.Hash(""), "content": original,
	})
	compact := s.toolText(alice, "document_edit", map[string]any{
		"project": "alpha", "path": path, "base": tree.Hash(original), "compact": true,
		"edits": []map[string]string{{"old": "- [ ] Smoke test", "new": "- [x] Smoke test"}},
	})
	updated := strings.Replace(original, "- [ ]", "- [x]", 1)
	prefix := path + " · hash "
	if want := prefix + tree.Hash(updated); compact != want {
		t.Fatalf("compact edit: got %q, want %q", compact, want)
	}

	full := s.toolText(alice, "document_edit", map[string]any{
		"project": "alpha", "path": path, "base": strings.TrimPrefix(compact, prefix),
		"edits": []map[string]string{{"old": "# QA", "new": "# QA passed"}},
	})
	if wantBody := strings.Replace(updated, "# QA", "# QA passed", 1); !strings.Contains(full, wantBody) {
		t.Fatalf("edit chained from compact hash did not return the updated Markdown: %q", full)
	}
}
