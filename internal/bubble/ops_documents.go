package bubble

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Doc is a document as anyone reads it.
//
// `content` is the record — the markdown, which is what a write diffs against
// and what an agent quotes from. `html` is the SAME text rendered, and it is
// rendered HERE rather than in the browser so that every surface showing a
// document shows the identical thing. Two renderers agree until they do not.
type Doc struct {
	Workspace string `json:"workspace"`
	Path      string `json:"path"`
	Thread    string `json:"thread,omitempty"`
	Hash      string `json:"hash"`
	Content   string `json:"content"`
	HTML      string `json:"html"`
	Done      int    `json:"done"`
	// A wiki page synced from GitHub: `owner/repo` and the file there. It is
	// read-only here (refuseSynced).
	Source    string `json:"source,omitempty"`
	SourceURL string `json:"source_url,omitempty"`
	// The repositories the project's wiki is synced from. While there is one,
	// every page under docs/ is read-only here (refuseSynced).
	WikiFrom []string `json:"wiki_from,omitempty"`
}

// ReadDoc returns a document by path within a workspace.
func ReadDoc(app core.App, t *tree.Tree, ws *core.Record, repo, path string) (Doc, error) {
	content, hash, err := t.Read(repo, path)
	if err != nil {
		return Doc{}, err
	}
	threadID, _ := ownerOf(app, ws, path)
	src, link := sourceOf(app, ws.Id, path)
	// The wiki's reader asks it of any page it opens, README included, so it
	// knows whether to offer a new page at all. A thread's document is not the
	// wiki.
	var from []string
	if threadID == "" {
		from = wikiRepos(app, ws.Id)
	}
	return Doc{
		Workspace: ws.Id, Path: path, Thread: threadID,
		Hash: hash, Content: content, HTML: withAssets(syncedImages(t, repo, path, renderDoc(content, threadID)), ws.Id),
		Done: md.CountDone(content), Source: src, SourceURL: link, WikiFrom: from,
	}, nil
}

// renderDoc renders a document the way its owner needs it: a thread's writing
// grows until nobody finds anything in it, so it gets a derived table of contents
// on top; a wiki page has its own navigation and does not.
func renderDoc(content, threadID string) string {
	if threadID != "" {
		return md.RenderThreadHTML(content)
	}
	return md.RenderPageHTML(content)
}

// Edit is one surgical change: quote what is there, give what replaces it.
type Edit struct {
	Old string `json:"old"`
	New string `json:"new"`
	All bool   `json:"all,omitempty"`
}

// Todo addresses a checkbox by position, with the text as a guard.
type Todo struct {
	Index int    `json:"index"`
	Text  string `json:"text,omitempty"`
	Done  bool   `json:"done"`
}

// Patch is a change to a document: exactly one of Content, Edits or Todo.
type Patch struct {
	Base    string
	Message string
	Content *string
	Edits   []Edit
	Todo    *Todo
}

// Apply performs a patch: check the base, compute the new text, write it, commit
// it, and record the evidence.
func Apply(app core.App, auth *core.Record, t *tree.Tree,
	ws *core.Record, repo, path, subject string, p Patch) (Doc, error) {

	if path == "" {
		return Doc{}, fmt.Errorf("no document path")
	}
	if !isPersonAuth(auth) {
		return Doc{}, ErrNotAPerson
	}
	if err := refuseSynced(app, ws.Id, path); err != nil {
		return Doc{}, err
	}
	shapes := 0
	for _, present := range []bool{p.Content != nil, len(p.Edits) > 0, p.Todo != nil} {
		if present {
			shapes++
		}
	}
	if shapes != 1 {
		return Doc{}, fmt.Errorf("say exactly one of content, edits or todo")
	}

	cur, curHash, err := t.Read(repo, path)
	if err != nil {
		return Doc{}, err
	}
	// Checked here as well as inside the write, so a patch is applied to the
	// version the caller actually saw rather than to whatever is there now.
	if p.Base != curHash {
		return Doc{}, fmt.Errorf("%w (on disk %s, you had %s)", ErrConflict, curHash, p.Base)
	}

	threadID, _ := ownerOf(app, ws, path)
	if subject == "" {
		subject = path
	}
	next := cur
	msg := strings.TrimSpace(p.Message)

	switch {
	case p.Content != nil:
		next = *p.Content
		if msg == "" {
			msg = "write: " + subject
		}
	case len(p.Edits) > 0:
		edits := make([]md.Edit, 0, len(p.Edits))
		for _, x := range p.Edits {
			edits = append(edits, md.Edit{Old: x.Old, New: x.New, All: x.All})
		}
		if next, err = md.ApplyEdits(cur, edits); err != nil {
			return Doc{}, err // "quote more of it" is the useful half
		}
		if msg == "" {
			msg = "edit: " + subject
		}
	default:
		if next, err = md.ToggleTodo(cur, p.Todo.Index, p.Todo.Text, p.Todo.Done); err != nil {
			return Doc{}, err
		}
		if msg == "" {
			verb := "untick"
			if p.Todo.Done {
				verb = "tick"
			}
			msg = verb + ": " + subject
		}
	}

	hash, err := t.Write(repo, path, p.Base, next, actorLabel(auth), msg)
	if err != nil {
		return Doc{}, err
	}

	// Evidence, and only when something actually moved. A write that leaves the
	// file byte-identical is not production — it is somebody pressing save.
	if next != cur {
		actor := ""
		if isPersonAuth(auth) {
			actor = auth.Id
		}
		if threadID != "" {
			// Only the frontmatter tags changed: classifying, not producing.
			kind := EvDocumentChanged
			if md.OnlyTagsChanged(cur, next) {
				kind = EvDocumentClassified
			}
			record(app, ws.Id, "thread", threadID, kind, actor,
				map[string]any{"path": path, "done": md.CountDone(next)})
			indexThread(app, t, repo, threadID, path, next)
		} else {
			record(app, ws.Id, "workspace", ws.Id, EvDocChanged, actor,
				map[string]any{"path": path})
		}
	}

	return Doc{
		Workspace: ws.Id, Path: path, Thread: threadID,
		Hash: hash, Content: next, HTML: withAssets(renderDoc(next, threadID), ws.Id),
		Done: md.CountDone(next),
	}, nil
}

// assetRef matches an image or a link pointing INTO `assets/`, which is how the
// on-disk layout says a picture is referenced from anywhere.
var assetRef = regexp.MustCompile(`(src|href)="assets/([^"]+)"`)

// withAssets turns `assets/x.png` into the route that actually serves it.
//
// The markdown keeps the short form on purpose: a document that spells out
// `/api/workspaces/<id>/file?path=…` is a document that cannot be moved, read
// from a git clone, or written by hand — and the on-disk layout is explicit that
// a picture is `assets/<name>` from anywhere. But a relative path in a
// single-page app resolves against the ADDRESS, so the same string in a thread
// at `/w/alpha/t/14` asks for `/w/alpha/t/14/assets/x.png` and gets the
// application shell back.
//
// So the short form is what is stored and the route is what is rendered. Done
// here rather than in `internal/md` because the workspace is what makes it
// resolvable, and the renderer does not know about workspaces.
func withAssets(html, workspace string) string {
	return assetRef.ReplaceAllString(
		html, `$1="/api/workspaces/`+workspace+`/file?path=assets/$2"`,
	)
}

// RemovePath deletes a document, with the one distinction the web route makes:
// a thread's OWN document goes when the thread does — letting it go from here
// would leave a row pointing at nothing — while everything else, a wiki page or
// a file a thread wrote beside its document, goes like any other file.
func RemovePath(app core.App, auth *core.Record, t *tree.Tree, ws *core.Record, repo, doc string) error {
	if !isPersonAuth(auth) {
		return ErrNotAPerson
	}
	area, err := tree.Classify(doc)
	if err != nil || (area == tree.AreaThread && path.Dir(doc) == tree.DirThreads) {
		return fmt.Errorf("a thread's own document goes when the thread does")
	}
	if err := refuseSynced(app, ws.Id, doc); err != nil {
		return err
	}
	if err := t.Remove(repo, doc, actorLabel(auth), "delete: "+doc); err != nil {
		return err
	}
	indexOwner(app, t, ws, repo, doc)
	return nil
}
