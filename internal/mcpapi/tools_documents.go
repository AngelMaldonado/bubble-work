package mcpapi

import (
	"context"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// addDocumentTools registers reading and writing documents.
func addDocumentTools(tb *toolbox) {
	add(tb, "Documents", reads, "List documents", &mcp.Tool{
		Name:        "document_list",
		Description: "A project's files: `README.md`, `threads/`, `docs/` (the wiki) and `assets/`.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		_, repo, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		entries, err := c.tree.Tree(repo)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(entries), nil, nil
	})

	type searchArg struct {
		Project string `json:"project" jsonschema:"the project's id or slug"`
		Query   string `json:"query" jsonschema:"the text to search for, case-insensitive"`
		Limit   int    `json:"limit,omitempty"`
		Around  int    `json:"around,omitempty" jsonschema:"lines of context on each side of a hit"`
	}
	add(tb, "Documents", reads, "Search documents", &mcp.Tool{
		Name: "document_search",
		Description: "Searches text in a project's documents; threads come first. Each hit " +
			"carries its line number, which `document_read` accepts as `from`. `around` adds a few lines " +
			"of context: they are usually enough to quote in a `document_edit` without reading the document.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		_, repo, err := bubble.WorkspaceFor(c.app, c.auth, in.Project)
		if err != nil {
			return nil, nil, err
		}
		hits, err := c.tree.Search(repo, in.Query, in.Limit, in.Around)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(hits), nil, nil
	})

	type readArg struct {
		Project string `json:"project,omitempty" jsonschema:"required with a path when there is no thread"`
		Path    string `json:"path,omitempty" jsonschema:"with thread, one of its files relative to its folder (notes.md); without, a project path like docs/onboarding.md"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id: alone, its document; with path, one of its other files"`
		From    int    `json:"from,omitempty" jsonschema:"first line to read, counting from 1"`
		Lines   int    `json:"lines,omitempty" jsonschema:"how many lines from there"`
	}
	add(tb, "Documents", reads, "Read document", &mcp.Tool{
		Name: "document_read",
		Description: "Reads a document: a thread's (`thread`), one of a thread's other files (`thread` and its " +
			"`path`, relative to the thread's folder: `thread_get` lists them as `pages`) or any project file " +
			"(`project` and `path`). It arrives as the markdown itself, " +
			"with a header line before it: KEEP THE HASH from that line, because every write sends it " +
			"back as `base`. `from` and `lines` read a slice; without them a long document arrives " +
			"cut and the header says so.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, repo, path, _, err := locate(c, in.Thread, in.Project, in.Path)
		if err != nil {
			return nil, nil, err
		}
		doc, err := bubble.ReadDoc(c.app, c.tree, ws, repo, path)
		if err != nil {
			return nil, nil, err
		}
		lang := bubble.InstanceLang(c.app)
		out := docText(lang, doc, in.From, in.Lines)
		// A thread's document says what else the thread has: an agent that does
		// not know a page exists writes what it meant there into the document.
		if in.Thread != "" && strings.TrimSpace(in.Path) == "" {
			if pages := threadPages(c, repo, path); len(pages) > 0 {
				out = withHeader(out, i18n.Sprintf(lang, " · this thread's other files: %s (read or write one with thread + path)", strings.Join(pages, ", ")))
			}
		}
		return text(out), nil, nil
	})

	// The three writes to a document are three tools: with a single one that
	// accepted «exactly one of content, edits or todo», sending two or none
	// was the most common mistake.
	write := func(ctx context.Context, thread, project, path string, p bubble.Patch, compact bool) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ws, repo, doc, subject, err := locate(c, thread, project, path)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.Apply(c.app, c.auth, c.tree, ws, repo, doc, subject, p)
		if err != nil {
			return nil, nil, err
		}
		if compact {
			return text(docRevision(out)), nil, nil
		}
		// The same shape as `document_read`, with the NEW hash: chaining two
		// changes is the norm, and re-reading in between would be one request
		// too many to recover something already here.
		return text(docText(bubble.InstanceLang(c.app), out, 0, 0)), nil, nil
	}

	type editArg struct {
		Project string        `json:"project,omitempty" jsonschema:"required with a path when there is no thread"`
		Path    string        `json:"path,omitempty" jsonschema:"with thread, one of its files relative to its folder (notes.md); without, a project path like docs/onboarding.md"`
		Thread  string        `json:"thread,omitempty" jsonschema:"a thread's id: alone, its document; with path, one of its other files"`
		Base    string        `json:"base" jsonschema:"the hash document_read gave you; required"`
		Edits   []bubble.Edit `json:"edits" jsonschema:"surgical changes: quote old and give new; all replaces every occurrence"`
		Compact bool          `json:"compact,omitempty" jsonschema:"return only the document path and new hash, without the Markdown"`
		Message string        `json:"message,omitempty" jsonschema:"the commit message"`
	}
	add(tb, "Documents", adds, "Edit document", &mcp.Tool{
		Name: "document_edit",
		Description: "Changes a document by quoting the text: `edits: [{old, new}]` plus the `base` you " +
			"read. It is the preferred way to write. On a conflict, re-read and apply again: never " +
			"retry with the same base.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in editArg) (*mcp.CallToolResult, any, error) {
		if len(in.Edits) == 0 {
			return nil, nil, i18n.Errorf("`edits` is empty: there is nothing to change")
		}
		return write(ctx, in.Thread, in.Project, in.Path, bubble.Patch{Base: in.Base, Message: in.Message, Edits: in.Edits}, in.Compact)
	})

	type replaceArg struct {
		Project string `json:"project,omitempty" jsonschema:"required with a path when there is no thread"`
		Path    string `json:"path,omitempty" jsonschema:"with thread, one of its files relative to its folder (notes.md); without, a project path like docs/onboarding.md; a new one creates the file"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id: alone, its document; with path, one of its other files"`
		Base    string `json:"base" jsonschema:"the hash document_read gave you (an empty document's, if it is new); required"`
		Content string `json:"content" jsonschema:"the whole file"`
		Message string `json:"message,omitempty" jsonschema:"the commit message"`
	}
	add(tb, "Documents", destroys, "Replace document", &mcp.Tool{
		Name: "document_replace",
		Description: "Replaces a whole document, or creates a new one. For writing a new one or a deliberate " +
			"rewrite; to change a part use `document_edit`, because replacing everything to touch one " +
			"line destroys paragraphs you did not read.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in replaceArg) (*mcp.CallToolResult, any, error) {
		return write(ctx, in.Thread, in.Project, in.Path, bubble.Patch{Base: in.Base, Message: in.Message, Content: &in.Content}, false)
	})

	type checkboxArg struct {
		Project string `json:"project,omitempty" jsonschema:"required with a path when there is no thread"`
		Path    string `json:"path,omitempty" jsonschema:"with thread, one of its files relative to its folder (notes.md); without, a project path like docs/onboarding.md"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id: alone, its document; with path, one of its other files"`
		Base    string `json:"base" jsonschema:"the hash document_read gave you; required"`
		Index   int    `json:"index" jsonschema:"which checkbox: 0 is the document's first"`
		Text    string `json:"text,omitempty" jsonschema:"the checkbox's text, as a guard in case the document changed"`
		Done    bool   `json:"done" jsonschema:"true ticks it, false unticks it"`
		Message string `json:"message,omitempty" jsonschema:"the commit message"`
	}
	add(tb, "Documents", sets, "Tick checkbox", &mcp.Tool{
		Name: "checkbox_toggle",
		Description: "Ticks or unticks a `- [ ]` checkbox in a document, by its index. It is the smallest " +
			"evidence a thread can give: tick it when the step was really done.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in checkboxArg) (*mcp.CallToolResult, any, error) {
		return write(ctx, in.Thread, in.Project, in.Path, bubble.Patch{Base: in.Base, Message: in.Message,
			Todo: &bubble.Todo{Index: in.Index, Text: in.Text, Done: in.Done}}, false)
	})

	type dropArg struct {
		Project string `json:"project,omitempty" jsonschema:"the project's id or slug; not needed with thread"`
		Thread  string `json:"thread,omitempty" jsonschema:"a thread's id: then path is one of its other files, relative to its folder"`
		Path    string `json:"path" jsonschema:"a page of docs/, or another file of a thread"`
	}
	add(tb, "Documents", destroys, "Delete document", &mcp.Tool{
		Name: "document_delete",
		Description: "Deletes a document: a wiki page or another file in a thread's folder. " +
			"A thread's OWN document is not deleted this way: it goes when the thread goes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dropArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(in.Path) == "" {
			return nil, nil, i18n.Errorf("say which file: `path`")
		}
		ws, repo, target, _, err := locate(c, in.Thread, in.Project, in.Path)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.RemovePath(c.app, c.auth, c.tree, ws, repo, target); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"path": target, "deleted": true}), nil, nil
	})
}

// locate resolves either addressing form to one document. Both are accepted
// because a thread id never goes stale and a path is what an agent already
// thinks in.
func locate(c *caller, threadID, project, path string) (ws *core.Record, repo, doc, subject string, err error) {
	if threadID != "" {
		th, w, r, e := bubble.ThreadFor(c.app, c.auth, threadID)
		if e != nil {
			return nil, "", "", "", e
		}
		// With a path, one of the thread's other files (thread_files.go);
		// never the document in its place.
		docPath := th.GetString("doc_path")
		file, e := threadFile(docPath, path)
		if e != nil {
			return nil, "", "", "", e
		}
		subject := th.GetString("name")
		if file != docPath {
			subject += " · " + strings.TrimPrefix(file, threadDir(docPath))
		}
		return w, r, file, subject, nil
	}
	if project == "" || path == "" {
		return nil, "", "", "", i18n.Errorf("give a `thread`, or a `project` and a `path`")
	}
	w, r, e := bubble.WorkspaceFor(c.app, c.auth, project)
	if e != nil {
		return nil, "", "", "", e
	}
	return w, r, path, path, nil
}

// docRevision is the shared header prefix for full and compact responses.
func docRevision(d bubble.Doc) string { return d.Path + " · hash " + d.Hash }

// docText returns a document as what it is: markdown, with a header line in
// a language.
//
// It used to go out as JSON, with the markdown inside ESCAPED —`\n` instead of
// line breaks— wrapped in an object with `html` beside it. Measured on a real
// small document: 427 bytes, of which 122 were the text. The rest was noise a
// model has to unescape mentally to recover the structure the headings and
// checkboxes already gave for free.
//
// The `html` does not travel: it exists for the web app, which asks for it
// through the API. Through this door it doubled the size with nobody reading it.
//
// The header goes in TEXT and not in a separate block —neither in
// `structuredContent` nor in an `EmbeddedResource`— because the hash cannot be
// lost: without it there is no write. And those channels get lost: OpenCode
// dropped `resource` content entirely (its issue 7878), Claude Desktop consumes
// it without showing it, and the specification itself asks to send a fallback
// text alongside `structuredContent` «for compatibility». A channel the
// standard distrusts is not where to put what cannot be missing.
func docText(lang string, d bubble.Doc, from, lines int) string {
	asked := from > 0 || lines > 0
	if lines < 1 {
		// Asked for nothing, the beginning is sent and how much is missing is
		// SAID. Cutting silently is worse than not cutting: the agent edits
		// believing it saw everything. The cap is generous —a normal document
		// fits whole— and exists for those that do not: a 38 KB one is ten
		// thousand tokens every time someone wants to fix one line.
		lines = wide
	}
	body, first, last, total := md.Window(d.Content, from, lines)

	head := docRevision(d)
	if d.Done > 0 {
		head += i18n.Sprintf(lang, " · %d done", d.Done)
	}
	// What it cites: without this, an agent reads «![](assets/x.png)» and does
	// not know it can look at it.
	if cited := citedAssets(d.Content); len(cited) > 0 {
		head += i18n.Sprintf(lang, " · attachments: %s (look at them with attachment_read)", strings.Join(cited, ", "))
	}
	if total == 0 {
		// An empty document EXISTS: it is written with the empty hash. Returning
		// the header alone would look like a read error.
		return head + "\n" + i18n.T(lang, "(send that hash as `base` when writing)") + "\n\n" +
			i18n.T(lang, "(empty — nothing has been written here yet)") + "\n"
	}
	if first > 1 || last < total {
		head += i18n.Sprintf(lang, " · lines %d–%d of %d", first, last, total)
	} else {
		head += i18n.Sprintf(lang, " · %d lines", total)
	}
	head += "\n" + i18n.T(lang, "(send that hash as `base` when writing")
	if last < total {
		// How to ask for what is missing, on the same line where it learns that
		// something is missing. Having to deduce the next call is one read too
		// many.
		head += i18n.Sprintf(lang, "; the rest, with from: %d", last+1)
		if !asked {
			head += i18n.T(lang, " — or ask for `lines` if you want another size")
		}
	}
	head += ")\n\n"
	return head + body + "\n"
}

// assetRef finds what a document cites from assets/.
var assetRef = regexp.MustCompile(`assets/[^\s)"'<>\]]+`)

// citedAssets: the attachments a document cites, without repeats, up to 12.
func citedAssets(content string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range assetRef.FindAllString(content, -1) {
		if !seen[m] && tree.IsAttachment(m) {
			seen[m] = true
			out = append(out, m)
			if len(out) == 12 {
				break
			}
		}
	}
	return out
}

// wide is how much of a document is sent when nobody bounded it.
//
// Fifteen hundred lines: what a harness reads from disk by default is of the
// same order, and for the same reason — almost everything fits, and what does
// not is precisely what nobody wants whole.
const wide = 1500
