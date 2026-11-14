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
)

// Referencias con @: la persona señala un proyecto, un módulo, un hilo o un
// archivo, y lo que señala viaja con su mensaje como contexto. Se resuelve al
// MANDAR, y lo resuelto se guarda en el mensaje: el historial que se le vuelve
// a mandar al modelo no cambia porque alguien edite el hilo después.
//
// El menú se navega proyectos › módulos › hilos › archivos, o se busca por
// nombre. Todo pasa por las mismas preguntas de permisos de siempre
// (WorkspaceFor, ThreadFor): lo que no ves, no aparece.

// Ref es una entrada del menú, y lo que un mensaje guarda de cada referencia.
type Ref struct {
	Kind  string `json:"kind"` // project | bubble | thread | file
	ID    string `json:"id"`   // archivo: el id del proyecto
	Path  string `json:"path,omitempty"`
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"` // dónde está: «Comandas › Captura»
	More  bool   `json:"more,omitempty"`
	Done  bool   `json:"done,omitempty"`
}

const (
	refEach  = 12000 // caracteres de un documento citado
	refTotal = 40000 // de todas las referencias de un mensaje
)

// fold: minúsculas y sin acentos, para buscar «Diseño» escribiendo «diseno».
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
			return e.NotFoundError("no existe o no lo ves", nil)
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
			return e.NotFoundError("no existe o no lo ves", nil)
		}
		ws, _, err := bubble.WorkspaceFor(e.App, auth, b.GetString("workspace"))
		if err != nil {
			return e.NotFoundError("no existe o no lo ves", nil)
		}
		ts, _ := e.App.FindRecordsByFilter("threads", "bubble = {:b}", "-updated", 300, 0, dbx.Params{"b": b.Id})
		for _, t := range ts {
			out = append(out, threadRef(t, ws.GetString("name")+" › "+b.GetString("name")))
		}
	case "thread":
		th, ws, repo, err := bubble.ThreadFor(e.App, auth, q.Get("id"))
		if err != nil {
			return e.NotFoundError("no existe o no lo ves", nil)
		}
		doc := th.GetString("doc_path")
		sub := ws.GetString("name") + " › " + th.GetString("name")
		out = append(out, Ref{Kind: "file", ID: ws.Id, Path: doc, Label: "documento del hilo", Sub: sub})
		if entries, err := r.t.Tree(repo); err == nil {
			dir := strings.TrimSuffix(doc, ".md") + "/"
			for _, en := range entries {
				if !en.Dir && strings.HasPrefix(en.Path, dir) && textual(en.Path) {
					out = append(out, Ref{Kind: "file", ID: ws.Id, Path: en.Path, Label: en.Name, Sub: sub})
				}
			}
		}
	default:
		return e.BadRequestError("kind es project, bubble o thread", nil)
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

// search: proyectos, módulos e hilos cuyo nombre contiene lo escrito; primero
// los que empiezan así, y un nombre exacto antes que todo.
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

// resolve convierte las referencias de un mensaje en el contexto que le llega
// al modelo. Lo que la persona ya no ve se omite (y se dice).
func (r *runner) resolve(auth *core.Record, refs []Ref) (string, []Ref) {
	if len(refs) == 0 {
		return "", nil
	}
	var b strings.Builder
	var kept []Ref
	b.WriteString("La persona citó con @ (contexto que ya leíste por ella):\n")
	budget := refTotal
	add := func(title, body string) {
		body = strings.TrimSpace(body)
		if rs := []rune(body); len(rs) > refEach {
			body = string(rs[:refEach]) + "\n…(recortado: léelo con una tool si te hace falta)"
		}
		if budget <= 0 {
			b.WriteString("\n### " + title + "\n(sin espacio: léelo con una tool)\n")
			return
		}
		if rs := []rune(body); len(rs) > budget {
			body = string(rs[:budget]) + "\n…(recortado)"
		}
		budget -= len([]rune(body))
		b.WriteString("\n### " + title + "\n" + body + "\n")
	}
	for _, ref := range refs {
		switch ref.Kind {
		case "project":
			ws, _, err := bubble.WorkspaceFor(r.app, auth, ref.ID)
			if err != nil {
				add("Proyecto (ya no lo ves)", "")
				continue
			}
			var lines []string
			bubbles, _ := r.app.FindRecordsByFilter("bubbles", "workspace = {:w}", "name", 0, 0, dbx.Params{"w": ws.Id})
			for _, x := range bubbles {
				state := ""
				if !x.GetDateTime("closed_at").IsZero() {
					state = " (cerrado)"
				}
				lines = append(lines, fmt.Sprintf("- módulo «%s» (id %s)%s: %s", x.GetString("name"), x.Id, state, x.GetString("outcome")))
			}
			ts, _ := r.app.FindRecordsByFilter("threads", "workspace = {:w}", "-updated", 80, 0, dbx.Params{"w": ws.Id})
			for _, t := range ts {
				lines = append(lines, fmt.Sprintf("- hilo #%d «%s» (id %s)%s", t.GetInt("seq"), t.GetString("name"), t.Id, doneMark(t)))
			}
			add(fmt.Sprintf("Proyecto «%s» (id %s, slug %s)", ws.GetString("name"), ws.Id, ws.GetString("slug")), strings.Join(lines, "\n"))
		case "bubble":
			x, err := r.app.FindRecordById("bubbles", ref.ID)
			if err != nil {
				continue
			}
			ws, _, err := bubble.WorkspaceFor(r.app, auth, x.GetString("workspace"))
			if err != nil {
				add("Módulo (ya no lo ves)", "")
				continue
			}
			lines := []string{"Resultado: " + x.GetString("outcome"),
				fmt.Sprintf("Impacto %s, urgencia %s", x.GetString("impact"), x.GetString("urgency"))}
			ts, _ := r.app.FindRecordsByFilter("threads", "bubble = {:b}", "-updated", 100, 0, dbx.Params{"b": x.Id})
			for _, t := range ts {
				lines = append(lines, fmt.Sprintf("- hilo #%d «%s» (id %s)%s", t.GetInt("seq"), t.GetString("name"), t.Id, doneMark(t)))
			}
			add(fmt.Sprintf("Módulo «%s» (id %s) en «%s» (id %s)", x.GetString("name"), x.Id, ws.GetString("name"), ws.Id),
				strings.Join(lines, "\n"))
		case "thread":
			th, ws, repo, err := bubble.ThreadFor(r.app, auth, ref.ID)
			if err != nil {
				add("Hilo (ya no lo ves)", "")
				continue
			}
			doc, err := bubble.ReadDoc(r.app, r.t, ws, repo, th.GetString("doc_path"))
			body := doc.Content
			if err != nil {
				body = "(no se pudo leer su documento)"
			}
			add(fmt.Sprintf("Hilo #%d «%s» (id %s) en «%s»%s — su documento", th.GetInt("seq"), th.GetString("name"), th.Id,
				ws.GetString("name"), doneMark(th)), body)
		case "file":
			ws, repo, err := bubble.WorkspaceFor(r.app, auth, ref.ID)
			if err != nil || !textual(ref.Path) {
				add("Archivo (ya no lo ves)", "")
				continue
			}
			content, _, err := r.t.Read(repo, ref.Path)
			if err != nil {
				add("Archivo "+ref.Path+" (ya no existe)", "")
				continue
			}
			add(fmt.Sprintf("Archivo %s del proyecto «%s» (id %s)", ref.Path, ws.GetString("name"), ws.Id), content)
		default:
			continue
		}
		kept = append(kept, ref)
	}
	return b.String(), kept
}

// textual: lo que se puede citar como texto. Una imagen de `assets/` no.
func textual(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".txt", ".csv", ".json", ".yaml", ".yml", ".mmd":
		return true
	}
	return false
}

func doneMark(t *core.Record) string {
	if !t.GetDateTime("completed_at").IsZero() {
		return " (terminado)"
	}
	return ""
}
