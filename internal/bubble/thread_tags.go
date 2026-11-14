package bubble

import (
	"encoding/json"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// A thread's tags come from the frontmatter of ITS document (md.Tags), not from
// what a client says. `threads.tags` is an index: recomputed when the server
// writes the thread's main document and at startup, in case a file changed
// while the server was down (a restore, a hand-run git). Pages in the thread's
// folder don't count: its document classifies it.

// EvDocumentClassified: a write that only changed the tags. Recorded, and does
// not warm, not even as pulse (see migration 1788540000).
const EvDocumentClassified = "document-classified"

func threadTags(r *core.Record) []string {
	var out []string
	_ = r.UnmarshalJSONField("tags", &out)
	return out
}

// How much a thread has written (migration 1788541000): the words of its
// document and of the `.md` pages in its folder, without frontmatter, and its
// files: the pages plus the `assets/` images they cite, without repeats.
var mdAssetRef = regexp.MustCompile(`assets/[^\s)"'\]>|]+`)

type docStats struct{ words, files int }

func countWords(content string) int { return len(strings.Fields(md.StripFrontmatter(content))) }

func threadDocStats(t *tree.Tree, repo, docPath, main string, entries []tree.Entry) docStats {
	words := countWords(main)
	refs := map[string]bool{}
	for _, r := range mdAssetRef.FindAllString(main, -1) {
		refs[r] = true
	}
	pages := pagesFrom(entries, docPath)
	for _, p := range pages {
		if !strings.HasSuffix(p, ".md") {
			continue
		}
		c, _, err := t.Read(repo, p)
		if err != nil {
			continue
		}
		words += countWords(c)
		for _, r := range mdAssetRef.FindAllString(c, -1) {
			refs[r] = true
		}
	}
	return docStats{words: words, files: len(pages) + len(refs)}
}

// indexThread updates a thread's index (tags and what is written) after
// writing or deleting `path`, which is its own. `content` is what was left at
// `path` (empty if it was deleted).
func indexThread(app core.App, t *tree.Tree, repo, threadID, path, content string) {
	th, err := app.FindRecordById("threads", threadID)
	if err != nil {
		return
	}
	docPath := th.GetString("doc_path")
	main := content
	if path != docPath {
		if main, _, err = t.Read(repo, docPath); err != nil {
			main = ""
		}
	}
	entries, _ := t.Tree(repo)
	tags := md.Tags(main)
	st := threadDocStats(t, repo, docPath, main, entries)
	if slices.Equal(tags, threadTags(th)) && st.words == th.GetInt("doc_words") && st.files == th.GetInt("doc_files") {
		return
	}
	th.Set("tags", tags)
	th.Set("doc_words", st.words)
	th.Set("doc_files", st.files)
	// app.Save, not SQL: that way it reaches whoever watches the board via realtime.
	if err := app.Save(th); err != nil {
		slog.Error("índice del hilo: no se pudo guardar", "thread", threadID, "err", err)
	}
}

// indexOwner: after deleting `doc`, reindexes the owning thread, if any.
func indexOwner(app core.App, t *tree.Tree, ws *core.Record, repo, doc string) {
	if id, _ := ownerOf(app, ws, doc); id != "" {
		indexThread(app, t, repo, id, doc, "")
	}
}

// reindexTags walks the threads and fixes the index against the files.
func reindexTags(app core.App, t *tree.Tree) {
	rows, err := app.FindAllRecords("threads", dbx.NewExp("doc_path != ''"))
	if err != nil {
		slog.Error("tags: no se pudieron leer los hilos", "err", err)
		return
	}
	repos := map[string]string{}
	trees := map[string][]tree.Entry{}
	fixed := 0
	for _, th := range rows {
		ws := th.GetString("workspace")
		repo, ok := repos[ws]
		if !ok {
			if w, err := app.FindRecordById("workspaces", ws); err == nil {
				repo = w.GetString("repo_path")
			}
			repos[ws] = repo
		}
		if repo == "" {
			continue
		}
		content, _, err := t.Read(repo, th.GetString("doc_path"))
		if err != nil {
			continue
		}
		entries, ok := trees[repo]
		if !ok {
			entries, _ = t.Tree(repo)
			trees[repo] = entries
		}
		tags := md.Tags(content)
		st := threadDocStats(t, repo, th.GetString("doc_path"), content, entries)
		if slices.Equal(tags, threadTags(th)) && st.words == th.GetInt("doc_words") && st.files == th.GetInt("doc_files") {
			continue
		}
		b, _ := json.Marshal(tags)
		// Direct SQL: at startup nobody is watching, and it is not an edit.
		if _, err := app.DB().NewQuery("UPDATE threads SET tags = {:t}, doc_words = {:w}, doc_files = {:f} WHERE id = {:id}").
			Bind(dbx.Params{"t": string(b), "w": st.words, "f": st.files, "id": th.Id}).Execute(); err == nil {
			fixed++
		}
	}
	if fixed > 0 {
		slog.Info("índice de hilos (tags y lo escrito) corregido contra los documentos", "hilos", fixed)
	}
}

func registerThreadTags(app core.App, t *tree.Tree) {
	// A client does not write the index: neither when creating nor editing the thread.
	app.OnRecordCreateRequest("threads").BindFunc(func(e *core.RecordRequestEvent) error {
		e.Record.Set("tags", nil)
		e.Record.Set("doc_words", 0)
		e.Record.Set("doc_files", 0)
		return e.Next()
	})
	app.OnRecordUpdateRequest("threads").BindFunc(func(e *core.RecordRequestEvent) error {
		for _, f := range []string{"tags", "doc_words", "doc_files"} {
			e.Record.Set(f, e.Record.Original().Get(f))
		}
		return e.Next()
	})
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		reindexTags(se.App, t)
		return se.Next()
	})
}
