package bubble

import (
	"strings"
	"testing"
)

// The stock instructions fit in what Claude Code delivers, even filled in with
// the longest values.
func TestInstructionsFit(t *testing.T) {
	if err := validateInstructions(mustPrompt("instructions")); err != nil {
		t.Fatal(err)
	}
	got := Instructions(nil, "operators", strings.Repeat("a", 16))
	if n := utf16Len(got); n > InstructionsLimit {
		t.Fatalf("instructions measure %d", n)
	}
	for _, want := range []string{"release " + strings.Repeat("a", 16), "(operators)", "bubble-work connect " + ConnectVersion(nil)} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "{{") {
		t.Fatalf("a placeholder was left unfilled:\n%s", got)
	}
}

func TestValidateInstructionsRejectsLong(t *testing.T) {
	if validateInstructions(strings.Repeat("ñ", InstructionsLimit+1)) == nil {
		t.Fatal("an edit over 2 048 characters was accepted")
	}
	// Counts like the client: an emoji is two UTF-16 units.
	if validateInstructions(strings.Repeat("🫧", InstructionsLimit/2+1)) == nil {
		t.Fatal("counted runes instead of UTF-16 units")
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
