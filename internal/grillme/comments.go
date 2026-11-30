package grillme

import (
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Comments on what was proposed, as in Antigravity's artifacts: the person
// marks a piece of the spec (or of the plan's summary), writes what is missing
// or what they would change, and sends them together to the AI, which attends
// to them in its next turn.
//
// The server does not store a loose comment: pending ones are the person's
// draft, in their browser, and when sent they travel with their message. So a
// comment is part of the conversation — it shows in the history, with what it
// quoted — and the AI reads it on every following turn as it reads the rest.

// Comment is a note on a piece of what was proposed.
type Comment struct {
	// On is about what: "spec", "summary" (the plan's summary), "map" (the
	// plan's map: a thread, or the whole map) or "readme:<key>" (the README of a
	// new project of the proposal).
	On string `json:"on"`
	// Quote is the marked text, as it reads rendered.
	Quote string `json:"quote"`
	Note  string `json:"note"`
}

const (
	maxComments  = 30
	commentQuote = 4000 // a diagram's source quoted whole fits
	commentNote  = 2000
)

// cleanComments validates what arrives from the browser.
func cleanComments(in []Comment) ([]Comment, error) {
	if len(in) > maxComments {
		return nil, i18n.Errorf("too many comments at once: up to %d", maxComments)
	}
	out := make([]Comment, 0, len(in))
	for _, c := range in {
		if !commentTarget(c.On) {
			return nil, i18n.Errorf("a comment goes on the spec, the summary, the map, the README of a new project or a wiki page")
		}
		c.Note = strings.TrimSpace(c.Note)
		if c.Note == "" {
			return nil, i18n.Errorf("a comment cannot be empty")
		}
		if len([]rune(c.Note)) > commentNote {
			return nil, i18n.Errorf("a comment has up to %d characters", commentNote)
		}
		c.Quote = strings.TrimSpace(c.Quote)
		if r := []rune(c.Quote); len(r) > commentQuote {
			c.Quote = string(r[:commentQuote]) + "…"
		}
		out = append(out, c)
	}
	return out, nil
}

// withComments adds what the person commented to their message, for the
// model, in `lang`.
func withComments(text string, cs []Comment, lang string) string {
	if len(cs) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(text)
	what := func(on string) string {
		switch {
		case on == "spec":
			return i18n.T(lang, "the spec you proposed")
		case on == "summary":
			return i18n.T(lang, "the summary of your proposal")
		case on == "map":
			return i18n.T(lang, "the map of your proposal (its threads and their order)")
		case strings.HasPrefix(on, "doc:"):
			return i18n.Sprintf(lang, "the wiki page `%s` you proposed", strings.TrimPrefix(on, "doc:"))
		default:
			return i18n.Sprintf(lang, "the README of the new project `%s`", strings.TrimPrefix(on, "readme:"))
		}
	}
	on := cs[0].On
	b.WriteString(i18n.Sprintf(lang, "\n\n[The person's comments on %s. Each one quotes, as a blockquote, the text they marked "+
		"as it reads rendered (in the markdown it may carry marks). Attend to all of them.]", what(on)))
	for i, c := range cs {
		if c.On != on {
			on = c.On
			b.WriteString(i18n.Sprintf(lang, "\n\n[On %s:]", what(on)))
		}
		if c.Quote != "" {
			b.WriteString(i18n.Sprintf(lang, "\n\n%d. On this piece:\n%s\nComment: %s", i+1, blockquote(c.Quote), c.Note))
		} else {
			b.WriteString(i18n.Sprintf(lang, "\n\n%d. In general:\nComment: %s", i+1, c.Note))
		}
	}
	return strings.TrimSpace(b.String())
}

// blockquote quotes in markdown, line by line: a quote of several paragraphs
// (a title and its text) reads as what it is.
func blockquote(q string) string {
	lines := strings.Split(strings.ReplaceAll(q, "\r", ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight("> "+l, " ")
	}
	return strings.Join(lines, "\n")
}

// commentTarget: what a comment can be about.
func commentTarget(on string) bool {
	switch on {
	case "spec", "summary", "map":
		return true
	}
	for _, pre := range []string{"readme:", "doc:"} {
		if strings.HasPrefix(on, pre) && keyRe.MatchString(strings.TrimPrefix(on, pre)) {
			return true
		}
	}
	return false
}
