package grillme

import (
	"fmt"
	"net/http"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// @ references: the person points at a project, a module, a thread or a file,
// and what they point at travels with their message as context. It is resolved
// when SENDING, and what was resolved is stored in the message: the history
// sent to the model again does not change because somebody edits the thread
// later.
//
// The menu is browsed projects › modules › threads › files, or searched by
// name. Everything goes through the usual permission questions (WorkspaceFor,
// ThreadFor): what you do not see does not appear.

// Ref is a menu entry, and what a message stores of each reference.
type Ref struct {
	Kind  string `json:"kind"` // project | bubble | thread | file | pitch
	ID    string `json:"id"`   // file: the project's id
	Path  string `json:"path,omitempty"`
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"` // where it is: "Orders › Capture"
	More  bool   `json:"more,omitempty"`
	Done  bool   `json:"done,omitempty"`
}

const (
	refEach  = 12000 // characters of a quoted document
	refTotal = 40000 // of all of a message's references
)

// fold: lowercase and without accents, to find "Diseño" by typing "diseno".
func fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		return strings.ToLower(s)
	}
	return out
}

func (r *runner) refs(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	team := q.Get("team")
	auth := e.Auth
	visible := func() []*core.Record {
		rows, _ := e.App.FindAllRecords("workspaces")
		var out []*core.Record
		for _, w := range rows {
			if team != "" && w.GetString("team") != team {
				continue
			}
			if _, _, err := bubble.WorkspaceFor(e.App, auth, w.Id); err == nil {
				out = append(out, w)
			}
		}
		sort.Slice(out, func(i, j int) bool { return fold(out[i].GetString("name")) < fold(out[j].GetString("name")) })
		return out
	}
	var out []Ref
	switch q.Get("kind") {
	case "":
		if s := strings.TrimSpace(q.Get("q")); s != "" {
			out = r.search(visible(), fold(s))
			break
		}
		for _, w := range visible() {
			out = append(out, Ref{Kind: "project", ID: w.Id, Label: w.GetString("name"), More: true})
		}
	case "project":
		ws, _, err := bubble.WorkspaceFor(e.App, auth, q.Get("id"))
		if err != nil {
			return answer(e, http.StatusNotFound, i18n.Errorf("it does not exist or you do not see it"))
		}
		pname := ws.GetString("name")
		bubbles, _ := e.App.FindRecordsByFilter("bubbles", "workspace = {:w}", "name", 0, 0, dbx.Params{"w": ws.Id})
		for _, b := range bubbles {
			out = append(out, Ref{Kind: "bubble", ID: b.Id, Label: b.GetString("name"), Sub: pname, More: true,
				Done: !b.GetDateTime("closed_at").IsZero()})
		}
		loose, _ := e.App.FindRecordsByFilter("threads", "workspace = {:w} && bubble = ''", "-updated", 200, 0, dbx.Params{"w": ws.Id})
		for _, t := range loose {
			out = append(out, threadRef(t, pname))
		}
	case "bubble":
		b, err := e.App.FindRecordById("bubbles", q.Get("id"))
		if err != nil {
			return answer(e, http.StatusNotFound, i18n.Errorf("it does not exist or you do not see it"))
		}
		ws, _, err := bubble.WorkspaceFor(e.App, auth, b.GetString("workspace"))
		if err != nil {
			return answer(e, http.StatusNotFound, i18n.Errorf("it does not exist or you do not see it"))
		}
		ts, _ := e.App.FindRecordsByFilter("threads", "bubble = {:b}", "-updated", 300, 0, dbx.Params{"b": b.Id})
		for _, t := range ts {
			out = append(out, threadRef(t, ws.GetString("name")+" › "+b.GetString("name")))
		}
	case "thread":
		th, ws, repo, err := bubble.ThreadFor(e.App, auth, q.Get("id"))
		if err != nil {
			return answer(e, http.StatusNotFound, i18n.Errorf("it does not exist or you do not see it"))
		}
		doc := th.GetString("doc_path")
		sub := ws.GetString("name") + " › " + th.GetString("name")
		out = append(out, Ref{Kind: "file", ID: ws.Id, Path: doc, Label: i18n.Sprintf(bubble.RequestLang(e), "the thread's document"), Sub: sub})
		if entries, err := r.t.Tree(repo); err == nil {
			dir := strings.TrimSuffix(doc, ".md") + "/"
			for _, en := range entries {
				if !en.Dir && strings.HasPrefix(en.Path, dir) && textual(en.Path) {
					out = append(out, Ref{Kind: "file", ID: ws.Id, Path: en.Path, Label: en.Name, Sub: sub})
				}
			}
		}
	default:
		return answer(e, http.StatusBadRequest, i18n.Errorf("kind is project, bubble or thread"))
	}
	if out == nil {
		out = []Ref{}
	}
	return e.JSON(http.StatusOK, out)
}

func threadRef(t *core.Record, sub string) Ref {
	return Ref{Kind: "thread", ID: t.Id, Label: fmt.Sprintf("#%d %s", t.GetInt("seq"), t.GetString("name")), Sub: sub,
		More: true, Done: !t.GetDateTime("completed_at").IsZero()}
}

// search: projects, modules and threads whose name contains what was typed;
// first those that start that way, and an exact name before everything.
func (r *runner) search(wss []*core.Record, q string) []Ref {
	type hit struct {
		ref   Ref
		score int
	}
	var hits []hit
	score := func(name string) int {
		n := fold(name)
		switch {
		case n == q:
			return 0
		case strings.HasPrefix(n, q):
			return 1
		case strings.Contains(n, q):
			return 2
		}
		return -1
	}
	for _, w := range wss {
		pname := w.GetString("name")
		if s := score(pname); s >= 0 {
			hits = append(hits, hit{Ref{Kind: "project", ID: w.Id, Label: pname, More: true}, s})
		}
		bnames := map[string]string{}
		bubbles, _ := r.app.FindRecordsByFilter("bubbles", "workspace = {:w}", "", 0, 0, dbx.Params{"w": w.Id})
		for _, b := range bubbles {
			bnames[b.Id] = b.GetString("name")
			if s := score(b.GetString("name")); s >= 0 {
				hits = append(hits, hit{Ref{Kind: "bubble", ID: b.Id, Label: b.GetString("name"), Sub: pname, More: true,
					Done: !b.GetDateTime("closed_at").IsZero()}, s})
			}
		}
		ts, _ := r.app.FindRecordsByFilter("threads", "workspace = {:w}", "", 0, 0, dbx.Params{"w": w.Id})
		for _, t := range ts {
			s := score(t.GetString("name"))
			if s < 0 && fmt.Sprintf("#%d", t.GetInt("seq")) == q {
				s = 0
			}
			if s >= 0 {
				sub := pname
				if b := bnames[t.GetString("bubble")]; b != "" {
					sub += " › " + b
				}
				hits = append(hits, hit{threadRef(t, sub), s})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score < hits[j].score })
	out := make([]Ref, 0, 30)
	for i, h := range hits {
		if i == 30 {
			break
		}
		out = append(out, h.ref)
	}
	return out
}

// resolve turns a message's references into the context the model gets, in
// the instance's language (the prompts' language). What the person no longer
// sees is left out (and said).
func (r *runner) resolve(auth *core.Record, refs []Ref) (string, []Ref) {
	if len(refs) == 0 {
		return "", nil
	}
	lang := bubble.InstanceLang(r.app)
	tr := func(format string, args ...any) string { return i18n.Sprintf(lang, format, args...) }
	var b strings.Builder
	var kept []Ref
	b.WriteString(tr("The person quoted with @ (context you already read for them):") + "\n")
	budget := refTotal
	add := func(title, body string) {
		body = strings.TrimSpace(body)
		if rs := []rune(body); len(rs) > refEach {
			body = string(rs[:refEach]) + "\n" + tr("…(clipped: read it with a tool if you need it)")
		}
		if budget <= 0 {
			b.WriteString("\n### " + title + "\n" + tr("(no room: read it with a tool)") + "\n")
			return
		}
		if rs := []rune(body); len(rs) > budget {
			body = string(rs[:budget]) + "\n" + tr("…(clipped)")
		}
		budget -= len([]rune(body))
		b.WriteString("\n### " + title + "\n" + body + "\n")
	}
	for _, ref := range refs {
		switch ref.Kind {
		case "project":
			ws, _, err := bubble.WorkspaceFor(r.app, auth, ref.ID)
			if err != nil {
				add(tr("Project (you no longer see it)"), "")
				continue
			}
			var lines []string
			bubbles, _ := r.app.FindRecordsByFilter("bubbles", "workspace = {:w}", "name", 0, 0, dbx.Params{"w": ws.Id})
			for _, x := range bubbles {
				state := ""
				if !x.GetDateTime("closed_at").IsZero() {
					state = tr(" (closed)")
				}
				lines = append(lines, tr("- module “%s” (id %s)%s: %s", x.GetString("name"), x.Id, state, x.GetString("outcome")))
			}
			ts, _ := r.app.FindRecordsByFilter("threads", "workspace = {:w}", "-updated", 80, 0, dbx.Params{"w": ws.Id})
			for _, t := range ts {
				lines = append(lines, tr("- thread #%d “%s” (id %s)%s", t.GetInt("seq"), t.GetString("name"), t.Id, doneMark(t, lang)))
			}
			add(tr("Project “%s” (id %s, slug %s)", ws.GetString("name"), ws.Id, ws.GetString("slug")), strings.Join(lines, "\n"))
		case "bubble":
			x, err := r.app.FindRecordById("bubbles", ref.ID)
			if err != nil {
				continue
			}
			ws, _, err := bubble.WorkspaceFor(r.app, auth, x.GetString("workspace"))
			if err != nil {
				add(tr("Module (you no longer see it)"), "")
				continue
			}
			lines := []string{tr("Outcome: %s", x.GetString("outcome")),
				tr("Impact %s, urgency %s", x.GetString("impact"), x.GetString("urgency"))}
			ts, _ := r.app.FindRecordsByFilter("threads", "bubble = {:b}", "-updated", 100, 0, dbx.Params{"b": x.Id})
			for _, t := range ts {
				lines = append(lines, tr("- thread #%d “%s” (id %s)%s", t.GetInt("seq"), t.GetString("name"), t.Id, doneMark(t, lang)))
			}
			add(tr("Module “%s” (id %s) in “%s” (id %s)", x.GetString("name"), x.Id, ws.GetString("name"), ws.Id),
				strings.Join(lines, "\n"))
		case "thread":
			th, ws, repo, err := bubble.ThreadFor(r.app, auth, ref.ID)
			if err != nil {
				add(tr("Thread (you no longer see it)"), "")
				continue
			}
			doc, err := bubble.ReadDoc(r.app, r.t, ws, repo, th.GetString("doc_path"))
			body := doc.Content
			if err != nil {
				body = tr("(its document could not be read)")
			}
			add(tr("Thread #%d “%s” (id %s) in “%s”%s — its document", th.GetInt("seq"), th.GetString("name"), th.Id,
				ws.GetString("name"), doneMark(th, lang)), body)
		case "pitch":
			// A pitch brought to plan (the betting table's, or the Inbox's
			// "Plan"): as its team reads it.
			p, err := bubble.PitchRead(r.app, auth, ref.ID)
			if err != nil {
				add(tr("Pitch (you no longer see it)"), "")
				continue
			}
			head := tr("Pitch “%s” (id %s), appetite %s, %s", p.Title, p.ID, p.Appetite, p.Status)
			if p.Bubble != "" {
				head += tr(", bet on: its module is id %s", p.Bubble)
			}
			add(head, p.Body)
		case "file":
			ws, repo, err := bubble.WorkspaceFor(r.app, auth, ref.ID)
			if err != nil || !textual(ref.Path) {
				add(tr("File (you no longer see it)"), "")
				continue
			}
			content, _, err := r.t.Read(repo, ref.Path)
			if err != nil {
				add(tr("File %s (it no longer exists)", ref.Path), "")
				continue
			}
			add(tr("File %s of the project “%s” (id %s)", ref.Path, ws.GetString("name"), ws.Id), content)
		default:
			continue
		}
		kept = append(kept, ref)
	}
	return b.String(), kept
}

// textual: what can be quoted as text. An image from `assets/` cannot.
func textual(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".txt", ".csv", ".json", ".yaml", ".yml", ".mmd":
		return true
	}
	return false
}

func doneMark(t *core.Record, lang string) string {
	if !t.GetDateTime("completed_at").IsZero() {
		return i18n.T(lang, " (done)")
	}
	return ""
}
