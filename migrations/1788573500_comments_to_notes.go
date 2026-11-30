package migrations

import (
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Comments become their authors' notes before the purge deletes them.
//
// Agents used comments as a progress log, so the comments hold decisions and
// findings that may be nowhere else. Each author gets one note per thread in My
// space, linked to the thread's project, with those comments in order and
// their dates, placed to the right of the notes they already have. A note is
// private to its owner, so a teammate who read the comment in the thread no
// longer sees it.
//
// If the author is gone, the note goes to the thread's first assignee; with
// nobody, the comment is left out and logged. Nothing here warms: notes are not
// thread evidence, and the comments' events stay (see the purge).
//
// It runs between locking the comments and purging them. Where the purge
// already ran there is nothing left to convert. Rolling it back keeps the
// notes: by then they are their owners'.

// A note's body holds 128 KiB; a longer history is split across notes.
const commentNoteMax = 120 * 1024

func init() {
	m.Register(commentsToNotes, nil)
}

type noteComment struct {
	Thread    string `db:"thread"`
	Author    string `db:"author"`
	Body      string `db:"body"`
	Created   string `db:"created"`
	Name      string `db:"name"`
	Seq       int    `db:"seq"`
	Workspace string `db:"workspace"`
	Slug      string `db:"slug"`
	Assignees string `db:"assignees"`
}

func commentsToNotes(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("comments"); err != nil {
		return nil
	}
	notes, err := app.FindCollectionByNameOrId("personal_notes")
	if err != nil {
		return err
	}
	var rows []noteComment
	if err := app.DB().NewQuery(
		"SELECT c.thread AS thread, c.author AS author, c.body AS body, c.created AS created, " +
			"t.name AS name, t.seq AS seq, t.workspace AS workspace, COALESCE(w.slug, '') AS slug, " +
			"COALESCE(t.assignees, '[]') AS assignees " +
			"FROM comments c JOIN threads t ON t.id = c.thread LEFT JOIN workspaces w ON w.id = t.workspace " +
			"ORDER BY c.created, c.id",
	).All(&rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	lang := commentNotesLang(app)

	// Who keeps each comment: its author while they are here, else the
	// thread's first assignee who is.
	alive := map[string]bool{}
	present := func(id string) bool {
		if id == "" {
			return false
		}
		if v, ok := alive[id]; ok {
			return v
		}
		u, err := app.FindRecordById("users", id)
		v := err == nil && u.GetString("deleted_at") == ""
		alive[id] = v
		return v
	}
	type key struct{ owner, thread string }
	groups := map[key][]noteComment{}
	var order []key
	lost := 0
	for _, r := range rows {
		owner := r.Author
		if !present(owner) {
			owner = ""
			for _, a := range strings.Split(strings.Trim(r.Assignees, `[]`), ",") {
				if a = strings.Trim(strings.TrimSpace(a), `"`); present(a) {
					owner = a
					break
				}
			}
		}
		if owner == "" {
			lost++
			continue
		}
		k := key{owner, r.Thread}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	if lost > 0 {
		app.Logger().Warn("comments with no author or assignee left to keep them were not kept as notes", "comments", lost)
	}

	// Where each owner's row of new notes starts: right of what they have.
	next := map[string][2]int{}
	start := func(owner string) [2]int {
		if p, ok := next[owner]; ok {
			return p
		}
		x, y := -120, -110
		mine, _ := app.FindRecordsByFilter("personal_notes", "owner = {:o} && kind != 'dump'", "", 0, 0, dbx.Params{"o": owner})
		for i, n := range mine {
			w := n.GetInt("w")
			if w == 0 {
				w = 240
			}
			if i == 0 {
				x, y = n.GetInt("x"), n.GetInt("y")
			}
			if n.GetInt("x")+w+40 > x {
				x = n.GetInt("x") + w + 40
			}
			if n.GetInt("y") < y {
				y = n.GetInt("y")
			}
		}
		return [2]int{x, y}
	}

	const w = 320
	for _, k := range order {
		cs := groups[k]
		first := cs[0]
		ref := first.Name
		if first.Slug != "" && first.Seq > 0 {
			ref = fmt.Sprintf("%s (%s#%d)", first.Name, first.Slug, first.Seq)
		}
		head := i18n.Sprintf(lang, "Comments on %s, kept as a note when comments were retired.", ref) + "\n\n"
		var parts []string
		body := head
		for _, c := range cs {
			entry := fmt.Sprintf("**%s**\n\n%s\n\n---\n\n", commentWhen(c.Created), strings.TrimSpace(c.Body))
			if len(body)+len(entry) > commentNoteMax && body != head {
				parts = append(parts, body)
				body = head
			}
			body += entry
		}
		parts = append(parts, body)
		last := cs[len(cs)-1].Created
		for i, b := range parts {
			title := first.Name
			if len(parts) > 1 {
				title = fmt.Sprintf("%s (%d)", title, i+1)
			}
			if r := []rune(title); len(r) > 150 {
				title = string(r[:149]) + "…"
			}
			p := start(k.owner)
			n := core.NewRecord(notes)
			n.Set("owner", k.owner)
			n.Set("workspace", first.Workspace)
			n.Set("kind", "note")
			n.Set("title", title)
			n.Set("body", strings.TrimSuffix(b, "---\n\n"))
			n.Set("x", p[0])
			n.Set("y", p[1])
			n.Set("w", w)
			if err := app.Save(n); err != nil {
				return err
			}
			next[k.owner] = [2]int{p[0] + w + 40, p[1]}
			// Dated by the last comment, not by the upgrade, so they do not all
			// come first among the owner's newest.
			if _, err := app.DB().NewQuery("UPDATE personal_notes SET created = {:at}, updated = {:at} WHERE id = {:id}").
				Bind(dbx.Params{"at": last, "id": n.Id}).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}

func commentNotesLang(app core.App) string {
	if f, err := app.FindFirstRecordByFilter("features", "id != ''"); err == nil {
		if l := f.GetString("language"); i18n.Supported(l) {
			return l
		}
	}
	return i18n.EN
}

func commentWhen(at string) string {
	if t, err := time.Parse("2006-01-02 15:04:05.000Z", at); err == nil {
		return t.UTC().Format("2006-01-02 15:04 UTC")
	}
	return at
}
