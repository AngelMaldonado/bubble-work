package mcpapi

import "testing"

// A thread's other files are named relative to its folder (or by their full
// path inside it); leaving the folder is refused, not redirected.
func TestThreadFile(t *testing.T) {
	const doc = "threads/14-checkout.md"
	ok := map[string]string{
		"":                             doc,
		doc:                            doc,
		"notes.md":                     "threads/14-checkout/notes.md",
		"/notes.md":                    "threads/14-checkout/notes.md",
		"design/api.md":                "threads/14-checkout/design/api.md",
		"threads/14-checkout/notes.md": "threads/14-checkout/notes.md",
		"design/../notes.md":           "threads/14-checkout/notes.md",
		`design\api.md`:                "threads/14-checkout/design/api.md",
	}
	for in, want := range ok {
		if got, err := threadFile(doc, in); err != nil || got != want {
			t.Errorf("%q → %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"../15-other.md", "../../README.md", "..", "design/../../x.md", "threads/15-other/notes.md", "docs/onboarding.md"} {
		if got, err := threadFile(doc, bad); err == nil {
			t.Errorf("%q left the thread's folder: %q", bad, got)
		}
	}
}
