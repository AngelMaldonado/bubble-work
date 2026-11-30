// Package prompts holds what an agent is told, as MARKDOWN FILES embedded into
// the binary at build time, one set per language: `en/` and `es/`.
//
// Files rather than string constants: prose that has to be re-escaped into Go
// source stops getting edited. Embedded rather than read from disk: the guide
// makes promises about the API, and a guide deployed separately from the binary
// drifts from it. There is no runtime reload: what an agent was told must be
// reproducible from the commit that was deployed. Previously published overrides
// remain in force as written, in their own language.
//
//	agent-orientation.md   the common opening of `agents_md`
//	bubble-work.md         the on-demand agent reference
//	markdown.md            how to write markdown here
//	instructions.md        the MCP server instructions sent on every session
//	grill.md               the grill protocol, sent when one is created
//	ephemeral-markdown.md  the ephemeral markdown protocol
//	connect.md             what a person copies to connect their assistant
//	grill-me*.md           what the server-side AI reads in Grill Me
//	grill-skill.md         the shared skill, including the guidelines Grill Me reads
//	watcher-*.md           what the Watcher reads in each of its steps
//	dumper-*.md            what the Dumper reads to label an item and to tidy themes
package prompts

import (
	"embed"
	"strings"
)

//go:embed es/*.md all:en
var files embed.FS

// Lang is the language prompts are served in: the instance's. The server sets
// it at start (bubble.registerLanguage); Spanish until then, as before.
var Lang = func() string { return "es" }

// Text is a prompt file in a language, falling back to the other language when
// a translation is missing.
func Text(lang, name string) string {
	for _, l := range []string{lang, "en", "es"} {
		if b, err := files.ReadFile(l + "/" + name); err == nil {
			return string(b)
		}
	}
	return ""
}

// The prompts, in the instance's language.
func Guide() string             { return Text(Lang(), "bubble-work.md") }
func Collect() string           { return Text(Lang(), "collect.md") }
func Connect() string           { return Text(Lang(), "connect.md") }
func Grill() string             { return Text(Lang(), "grill.md") }
func Markdown() string          { return Text(Lang(), "markdown.md") }
func Instructions() string      { return Text(Lang(), "instructions.md") }
func EphemeralMarkdown() string { return Text(Lang(), "ephemeral-markdown.md") }
func GrillMe() string           { return Text(Lang(), "grill-me.md") }
func GrillMeSpec() string       { return Text(Lang(), "grill-me-spec.md") }
func GrillMeChat() string       { return Text(Lang(), "grill-me-chat.md") }
func GrillSkill() string        { return Text(Lang(), "grill-skill.md") }
func CollectSkill() string      { return Text(Lang(), "collect-skill.md") }

// WithGrillGuidelines supplies the shared method and optional rendering guide,
// without the skill's front matter or MCP transport instructions.
func WithGrillGuidelines(lang, template string) string {
	_, body, _ := strings.Cut(Text(lang, "grill-skill.md"), "\n---\n")
	shared, _, _ := strings.Cut(body, "<!-- external-grill -->")
	guidelines := strings.TrimSpace(shared)
	const slot = "{{grill_guidelines}}"
	template = strings.ReplaceAll(template, "{{grill_diagrams}}", strings.TrimSpace(Text(lang, "grill-diagrams.md")))
	if strings.Contains(template, slot) {
		return strings.ReplaceAll(template, slot, guidelines)
	}
	// Existing overrides predate the method slot and keep their own diagram advice.
	return strings.TrimSpace(template) + "\n\n" + guidelines
}

func WatcherWrap() string   { return Text(Lang(), "watcher-wrap.md") }
func WatcherAssess() string { return Text(Lang(), "watcher-assess.md") }
func WatcherMember() string { return Text(Lang(), "watcher-member.md") }
func DumperLabel() string   { return Text(Lang(), "dumper-label.md") }
func DumperReorg() string   { return Text(Lang(), "dumper-reorg.md") }
func AiEdit() string        { return Text(Lang(), "ai-edit.md") }
