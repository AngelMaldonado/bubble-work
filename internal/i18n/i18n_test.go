package i18n

import (
	"regexp"
	"slices"
	"testing"
)

var verb = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)

// Every translation keeps the English format's verbs, in the same order: a
// lost or swapped %q prints garbage or the wrong value.
func TestCatalogueVerbs(t *testing.T) {
	for _, lang := range []string{ES} {
		for en, tr := range Entries(lang) {
			if a, b := verb.FindAllString(en, -1), verb.FindAllString(tr, -1); !slices.Equal(a, b) {
				t.Errorf("%s %q → %q: verbs %v, want %v", lang, en, tr, b, a)
			}
		}
	}
}

func TestRender(t *testing.T) {
	Add(ES, map[string]string{"a thread needs a name: %q": "un hilo necesita un nombre: %q"})
	err := Errorf("a thread needs a name: %q", "x")
	if err.Error() != `a thread needs a name: "x"` {
		t.Errorf("English: %q", err.Error())
	}
	if got := Render(err, ES); got != `un hilo necesita un nombre: "x"` {
		t.Errorf("Spanish: %q", got)
	}
	if got := Render(err, "fr"); got != `a thread needs a name: "x"` {
		t.Errorf("unknown language falls back to English: %q", got)
	}
}

// The same English text must not get two different translations in two
// catalogue files: one would silently lose. Make the English keys distinct.
func TestNoConflicts(t *testing.T) {
	for _, c := range conflicts {
		t.Error(c)
	}
}
