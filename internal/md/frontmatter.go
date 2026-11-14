package md

import (
	"reflect"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Frontmatter: the YAML block between `---` at the start of a document.
//
// What Bubble reads from it are the TAGS (`tags: [pagos, cliente/acme]` or
// `tags: pagos, móvil`): the source of a document's classification, written by
// the person and their AI (design of thread #3, §6). The rest of the block is
// kept as is and has no authority: it changes no permissions, assignment or
// dates, and nothing in it is executed.
//
// The YAML is read by a maintained parser, not a homemade one. A block that is
// not valid YAML does not break the write: it simply yields no tags.

const (
	maxTags   = 20
	maxTagLen = 60
)

// SplitFrontmatter separates the block from the body. `ok` is false if the
// document does not start with `---`; then `body` is the whole document.
func SplitFrontmatter(content string) (front, body string, ok bool) {
	s := strings.TrimPrefix(content, "\ufeff")
	first, rest, found := strings.Cut(s, "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return "", content, false
	}
	pos := 0
	for pos <= len(rest) {
		line, after, more := strings.Cut(rest[pos:], "\n")
		if t := strings.TrimRight(line, " \t\r"); t == "---" || t == "..." {
			if !more {
				return rest[:pos], "", true
			}
			return rest[:pos], after, true
		}
		if !more {
			break
		}
		pos += len(line) + 1
	}
	return "", content, false // unclosed: not frontmatter
}

// StripFrontmatter returns the body, to render it without the YAML block.
func StripFrontmatter(content string) string {
	_, body, _ := SplitFrontmatter(content)
	return body
}

func frontMap(content string) (map[string]any, bool) {
	front, _, ok := SplitFrontmatter(content)
	if !ok {
		return map[string]any{}, true
	}
	m := map[string]any{}
	if err := yaml.Unmarshal([]byte(front), &m); err != nil {
		return nil, false
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, true
}

// Tags are the frontmatter's tags, normalized: no `#`, case-insensitive,
// Unicode NFC, collapsed spaces, hierarchies with `/` (`cliente/acme`). No
// repeats, in written order: the first is the one the person put first, and
// the blobs view uses it to place the dot.
func Tags(content string) []string {
	m, ok := frontMap(content)
	if !ok {
		return nil
	}
	var raw []string
	switch v := m["tags"].(type) {
	case string:
		raw = strings.Split(v, ",")
	case []any:
		for _, x := range v {
			switch y := x.(type) {
			case string:
				raw = append(raw, y)
			case int, int64, float64, bool:
				raw = append(raw, yamlScalar(y))
			}
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, t := range raw {
		n := NormalizeTag(t)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
		if len(out) == maxTags {
			break
		}
	}
	return out
}

func yamlScalar(v any) string {
	b, err := yaml.Marshal(v)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

var fold = cases.Fold()

// NormalizeTag: the canonical form of a tag. Empty if nothing is left.
func NormalizeTag(t string) string {
	t = norm.NFC.String(strings.TrimSpace(t))
	t = strings.TrimLeft(t, "#")
	t = fold.String(strings.Join(strings.Fields(t), " "))
	parts := []string{}
	for _, p := range strings.Split(t, "/") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	t = strings.Join(parts, "/")
	if utf8.RuneCountInString(t) > maxTagLen {
		r := []rune(t)
		t = strings.TrimRight(string(r[:maxTagLen]), "/ ")
	}
	return t
}

// OnlyTagsChanged: is the difference between two versions ONLY the
// frontmatter's `tags` key? Then it is classifying, not producing: it does not
// warm. The body must be identical and the rest of the frontmatter the same
// data. Unreadable frontmatter counts as a content change, to be safe.
func OnlyTagsChanged(prev, next string) bool {
	if prev == next {
		return false
	}
	_, bodyA, _ := SplitFrontmatter(prev)
	_, bodyB, _ := SplitFrontmatter(next)
	if bodyA != bodyB {
		return false
	}
	a, okA := frontMap(prev)
	b, okB := frontMap(next)
	if !okA || !okB {
		return false
	}
	delete(a, "tags")
	delete(b, "tags")
	return reflect.DeepEqual(a, b)
}
