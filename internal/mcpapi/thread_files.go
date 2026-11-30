package mcpapi

import (
	"path"
	"sort"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A thread's files: its document (`threads/14-checkout.md`) and, in the
// folder of the same name, whatever else it has (`threads/14-checkout/notes.md`).
// With `thread`, a document tool reaches the document; with `thread` and
// `path`, one of the others. It used to ignore `path` when a thread came with
// it, and an agent that meant a page wrote the document without being told.

// threadDir is the folder a thread's other files live in.
func threadDir(docPath string) string { return strings.TrimSuffix(docPath, ".md") + "/" }

// threadFile resolves `p` as one of the thread's files: relative to its
// folder (`notes.md`), or already a path inside it. Its own document's path
// is the document. Anything that leaves the folder is refused, never
// redirected.
func threadFile(docPath, p string) (string, error) {
	p = strings.TrimPrefix(strings.TrimSpace(strings.ReplaceAll(p, "\\", "/")), "/")
	if p == "" || p == docPath {
		return docPath, nil
	}
	dir := threadDir(docPath)
	full := p
	if !strings.HasPrefix(p, dir) {
		// A path from the project's root that is not this thread's (another
		// thread's file, a wiki page) is a different file, not one to create
		// inside this folder.
		for _, area := range []string{"threads/", "docs/", "assets/"} {
			if strings.HasPrefix(p, area) {
				return "", bubble.Invalid(i18n.Errorf("%q is not a file of this thread: its files live under %s (give a path relative to it, such as notes.md)", p, dir))
			}
		}
		full = dir + p
	}
	clean := path.Clean(full)
	if !strings.HasPrefix(clean, dir) {
		return "", bubble.Invalid(i18n.Errorf("%q is not a file of this thread: its files live under %s (give a path relative to it, such as notes.md)", p, dir))
	}
	return clean, nil
}

// threadPages lists a thread's other files, relative to its folder, in order.
func threadPages(c *caller, repo, docPath string) []string {
	out := []string{}
	entries, err := c.tree.Tree(repo)
	if err != nil {
		return out
	}
	dir := threadDir(docPath)
	for _, e := range entries {
		if !e.Dir && strings.HasPrefix(e.Path, dir) {
			out = append(out, strings.TrimPrefix(e.Path, dir))
		}
	}
	sort.Strings(out)
	return out
}

// withHeader adds to the header line of a document as docText wrote it.
func withHeader(text, extra string) string {
	head, rest, found := strings.Cut(text, "\n")
	if !found {
		return text + extra
	}
	return head + extra + "\n" + rest
}
