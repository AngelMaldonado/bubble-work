package bubble

import (
	"strings"
	"testing"
)

// The stock instructions fit in what Claude Code delivers, even filled in with
// the longest values.
func TestInstructionsFit(t *testing.T) {
	release := strings.Repeat("a", 16)
	builtIn := fillInstructions(mustPrompt("instructions"), "operators", release, ConnectVersion(nil))
	if n := utf16Len(builtIn); n > InstructionsLimit {
		t.Fatalf("shipped instructions measure %d", n)
	}
	got := Instructions(nil, "operators", release)
	for _, want := range []string{"release " + strings.Repeat("a", 16), "(operators)", ConnectVersion(nil), "`agents_md`"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "{{") || strings.Contains(got, "CLAUDE.md") {
		t.Fatalf("startup included an unresolved placeholder or setup instructions:\n%s", got)
	}
}

// The installed section carries its version, and the version is that of the
// unfilled section: stable and not dependent on itself.
func TestConnectSection(t *testing.T) {
	v := ConnectVersion(nil)
	if len(v) != 16 {
		t.Fatalf("version %q", v)
	}
	sec := ConnectSection(nil)
	// Visible text, not an HTML comment: Claude Code strips comments from
	// CLAUDE.md before giving it to the model, and a marker the model cannot see
	// makes it believe its section is stale.
	if !strings.HasPrefix(sec, "## Bubble Work") || !strings.Contains(sec, "`bubble-work connect "+v+"`") || strings.Contains(sec, "<!--") {
		t.Fatalf("section without a marker:\n%s", sec)
	}
	if strings.Contains(ConnectText(nil), "{{version}}") {
		t.Fatal("the prompt came out without a version")
	}
	if !strings.Contains(ConnectText(nil), "{{token}}") {
		t.Fatal("the token placeholder belongs to the browser")
	}
	if ConnectVersion(nil) != v {
		t.Fatal("the version is not stable")
	}
}

func TestSectionOf(t *testing.T) {
	if sectionOf("sin bloque") != "" {
		t.Fatal("invented a section")
	}
	if got := sectionOf("a\n```markdown\nX\nY\n```\nb"); got != "X\nY" {
		t.Fatalf("%q", got)
	}
}

func TestCleanVersion(t *testing.T) {
	for in, want := range map[string]string{
		"a3f1c2":                "a3f1c2",
		" v1.2-x_y ":            "v1.2-x_y",
		"<script>":              "",
		strings.Repeat("a", 33): "",
		"":                      "",
	} {
		if got := cleanVersion(in); got != want {
			t.Fatalf("cleanVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
