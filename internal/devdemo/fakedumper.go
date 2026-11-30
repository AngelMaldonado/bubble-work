package devdemo

import (
	"encoding/json"
	"hash/fnv"
	"net/http"
	"strings"
	"unicode"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// The demo AI as the Dumper's model: crude but stable, so the Dump's labels,
// repeats and themes can be seen working in `just dev`. Words decide: the
// vectors are bags of words, a repeat shares two of them with a neighbour, a
// theme is named after the item's first meaningful word.

var stop = map[string]bool{"the": true, "and": true, "for": true, "with": true, "that": true, "this": true, "is": true, "are": true,
	"el": true, "la": true, "los": true, "las": true, "que": true, "con": true, "para": true, "por": true, "una": true, "uno": true, "del": true, "again": true, "otra": true, "vez": true}

func words(s string) []string {
	out := []string{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if len([]rune(w)) > 3 && !stop[w] {
			out = append(out, w)
		}
	}
	return out
}

// fakeEmbed: each word lands in one of 64 buckets.
func fakeEmbed(e *core.RequestEvent) error {
	if e.Request.Header.Get("Authorization") != "Bearer "+fakeKey {
		return e.JSON(http.StatusUnauthorized, map[string]any{"error": map[string]string{"message": "invalid api key"}})
	}
	var req struct {
		Input []string `json:"input"`
	}
	if err := json.NewDecoder(e.Request.Body).Decode(&req); err != nil {
		return e.JSON(http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "bad request"}})
	}
	data := []any{}
	for i, text := range req.Input {
		v := make([]float32, 64)
		for _, w := range words(text) {
			h := fnv.New32a()
			_, _ = h.Write([]byte(w))
			v[h.Sum32()%64]++
		}
		data = append(data, map[string]any{"index": i, "embedding": llm.Normalize(v)})
	}
	return e.JSON(http.StatusOK, map[string]any{"data": data})
}

func shared(a, b []string) int {
	set := map[string]bool{}
	for _, w := range a {
		set[w] = true
	}
	n := 0
	for _, w := range b {
		if set[w] {
			n++
			delete(set, w)
		}
	}
	return n
}

// labelItem answers `label_item`.
func labelItem(input string) map[string]any {
	var in struct {
		Item struct {
			Text string `json:"text"`
		} `json:"item"`
		Neighbours []struct{ ID, Title string } `json:"neighbours"`
		Themes     []struct{ ID, Label string } `json:"themes"`
	}
	_ = json.Unmarshal([]byte(input), &in)
	text := in.Item.Text
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	ws := words(text)
	kind := "idea"
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "?"):
		kind = "question"
	case containsAny(low, "slow", "lent", "fail", "falla", "broken", "error", "roto", "bug"):
		kind = "bug"
	case containsAny(low, "please", "could", "need", "want", "porfa", "necesit", "quier"):
		kind = "request"
	}
	out := map[string]any{"title": line, "kind": kind, "summary": firstSentence(text)}
	for _, n := range in.Neighbours {
		if shared(ws, words(n.Title)) >= 2 {
			out["same_as"] = n.ID
			return out
		}
	}
	for _, th := range in.Themes {
		if shared(ws, words(th.Label)) >= 1 {
			out["theme"] = th.ID
			return out
		}
	}
	label := "General"
	if len(ws) > 0 {
		label = strings.ToUpper(ws[0][:1]) + ws[0][1:]
	}
	out["new_theme"] = map[string]string{"label": label, "summary": "Everything about " + strings.ToLower(label)}
	return out
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

func firstSentence(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if i := strings.IndexAny(s, ".!?"); i > 0 {
		return s[:i+1]
	}
	if r := []rune(s); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return s
}
