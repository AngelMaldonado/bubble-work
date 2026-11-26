// Package prompts holds what an agent is told, as MARKDOWN FILES embedded into
// the binary at build time, one set per language: `en/` and `es/`.
//
// Files rather than string constants: prose that has to be re-escaped into Go
// source stops getting edited. Embedded rather than read from disk: the guide
// makes promises about the API, and a guide deployed separately from the binary
// drifts from it. There is no runtime reload: what an agent was told must be
// reproducible from the commit that was deployed. A lead may still edit any of
// them in the app (Prompts); an edit stays as written, in its own language.
//
//	bubble-work.md         the guide, part 1 of `agents_md`
//	markdown.md            how to write markdown here
//	instructions.md        the MCP server instructions sent on every session
//	grill.md               the grill protocol, sent when one is created
//	ephemeral-markdown.md  the ephemeral markdown protocol
//	connect.md             what a person copies to connect their assistant
//	grill-me*.md           what the server-side AI reads in Grill Me
//	watcher-*.md           what the Watcher reads in each of its steps
//	dumper-*.md            what the Dumper reads to label an item and to tidy themes
package prompts

import (
	"embed"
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
func GuideLean() string         { return Text(Lang(), "bubble-work-lean.md") }
func Collect() string           { return Text(Lang(), "collect.md") }
func Connect() string           { return Text(Lang(), "connect.md") }
func Grill() string             { return Text(Lang(), "grill.md") }
func Markdown() string          { return Text(Lang(), "markdown.md") }
func Instructions() string      { return Text(Lang(), "instructions.md") }
func EphemeralMarkdown() string { return Text(Lang(), "ephemeral-markdown.md") }
func GrillMe() string           { return Text(Lang(), "grill-me.md") }
func GrillMeSpec() string       { return Text(Lang(), "grill-me-spec.md") }
func GrillMeChat() string       { return Text(Lang(), "grill-me-chat.md") }
func WatcherWrap() string       { return Text(Lang(), "watcher-wrap.md") }
func WatcherAssess() string     { return Text(Lang(), "watcher-assess.md") }
func WatcherMember() string     { return Text(Lang(), "watcher-member.md") }
func DumperLabel() string       { return Text(Lang(), "dumper-label.md") }
func DumperReorg() string       { return Text(Lang(), "dumper-reorg.md") }
func AiEdit() string            { return Text(Lang(), "ai-edit.md") }
