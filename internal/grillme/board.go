package grillme

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// La propuesta: cajas por ÁREA, cada una con sus tarjetas. Es una PROPUESTA, no
// el registro: nada de esto existe en Bubble hasta que la persona «bubblea», y
// entonces se crea con sus mismas reglas y firmado con su nombre.
//
// Una caja es un módulo (burbuja) en un proyecto: el que ya existe o uno nuevo.
// Una tarjeta es un hilo: uno que ya existe (sólo se acomoda) o uno nuevo con su
// documento inicial. La prioridad de una caja no se guarda: es impacto ×
// urgencia, como la de cualquier módulo. `step` es su lugar en la secuencia
// (mismo número = en paralelo), y sólo se aplica si el equipo la tiene encendida
// y quien bubblea la lidera.

// Board es la propuesta vigente de una sesión.
type Board struct {
	Summary string `json:"summary,omitempty"`
	// Los proyectos NUEVOS que propone, con su README. Las cajas los apuntan
	// por `project.key`.
	Projects []NewProject `json:"projects,omitempty"`
	// Las páginas de la wiki que escribe: la especificación de un proyecto, que
	// después se descompone en el mapa.
	Docs  []WikiDoc `json:"docs,omitempty"`
	Boxes []Box     `json:"boxes"`
	// la persona corrigió el resumen a mano: la IA lo conserva al reproponer
	Edited bool `json:"edited,omitempty"`
}

// Box es un área: un módulo de un proyecto.
type Box struct {
	Key     string     `json:"key"`
	Title   string     `json:"title"`
	Why     string     `json:"why,omitempty"`
	Project ProjectRef `json:"project"`
	// vacío = un módulo nuevo con `title` como nombre
	Bubble  string `json:"bubble,omitempty"`
	Outcome string `json:"outcome,omitempty"`
	Impact  string `json:"impact,omitempty"`
	Urgency string `json:"urgency,omitempty"`
	Items   []Item `json:"items"`
}

// ProjectRef: uno que existe (`id`, que acepta el slug), uno nuevo de los
// `projects` de la propuesta (`key`), o uno nuevo sólo con nombre (`name`, la
// forma de antes, sin README).
type ProjectRef struct {
	ID   string `json:"id,omitempty"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
}

// NewProject es un proyecto que la propuesta crea: un cuerpo de trabajo aparte,
// con su README (para qué existe, qué es terminado, qué queda fuera).
type NewProject struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Why    string `json:"why,omitempty"`
	Readme string `json:"readme,omitempty"`
	// la persona corrigió el README a mano: la IA lo conserva al reproponer
	Edited bool `json:"edited,omitempty"`
}

const maxReadme = 60000

// WikiDoc es una página de la wiki que la propuesta escribe (en `docs/`): la
// especificación de un proyecto, para descomponerla después en el mapa.
type WikiDoc struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	// un proyecto que existe (`id`) o uno nuevo de `projects` (`key`)
	Project  ProjectRef `json:"project"`
	Path     string     `json:"path"` // docs/….md
	Markdown string     `json:"markdown"`
	// la persona la corrigió a mano: la IA la conserva al reproponer
	Edited bool `json:"edited,omitempty"`
}

// DocAt es dónde quedó escrita una página: su workspace y su ruta.
type DocAt struct {
	Workspace string `json:"workspace"`
	Path      string `json:"path"`
}

const maxWikiDoc = 100000

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// docPath: la ruta de una página, de la que se dio o del título. Sin acentos,
// dentro de docs/ y en .md.
func docPath(path, title string) (string, error) {
	path = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(path), "/"))
	if path == "" {
		slug := strings.Trim(notSlug.ReplaceAllString(fold(title), "-"), "-")
		if len(slug) > 60 {
			slug = strings.Trim(slug[:60], "-")
		}
		if slug == "" {
			slug = "especificacion"
		}
		path = "docs/" + slug + ".md"
	}
	if !strings.HasPrefix(path, "docs/") || !strings.HasSuffix(path, ".md") || strings.Contains(path, "..") {
		return "", fmt.Errorf("la ruta %q va en docs/ y termina en .md", path)
	}
	if _, err := tree.Classify(path); err != nil {
		return "", err
	}
	return path, nil
}

// Item es una tarjeta: un hilo.
type Item struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Why   string `json:"why,omitempty"`
	Next  string `json:"next,omitempty"`
	// el id de un hilo que ya existe: no se crea otro
	Thread   string   `json:"thread,omitempty"`
	Steps    []string `json:"steps,omitempty"`
	Priority string   `json:"priority,omitempty"`
	Step     int      `json:"step,omitempty"`
}

var (
	keyRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	levels  = map[string]bool{"": true, "high": true, "mid": true, "low": true}
	priosOK = map[string]bool{"": true, "P1": true, "P2": true, "P3": true, "P4": true}
)

// Validate dice qué está mal en palabras que el modelo puede corregir.
func (b *Board) Validate() error {
	if len(b.Boxes) == 0 && len(b.Projects) == 0 && len(b.Docs) == 0 {
		return fmt.Errorf("la propuesta necesita al menos una caja, un proyecto nuevo o una página de la wiki")
	}
	if len(b.Projects) > 5 {
		return fmt.Errorf("demasiados proyectos nuevos (%d): máximo 5", len(b.Projects))
	}
	projects := map[string]bool{}
	for i := range b.Projects {
		pr := &b.Projects[i]
		pr.Name = strings.TrimSpace(pr.Name)
		if !keyRe.MatchString(pr.Key) {
			return fmt.Errorf("proyecto %d: `key` es letras, dígitos, - o _, hasta 40", i+1)
		}
		if projects[pr.Key] {
			return fmt.Errorf("el proyecto %q se repite", pr.Key)
		}
		projects[pr.Key] = true
		if pr.Name == "" {
			return fmt.Errorf("proyecto %s: falta `name`", pr.Key)
		}
		if len([]rune(pr.Readme)) > maxReadme {
			return fmt.Errorf("proyecto %s: el README tiene hasta %d caracteres", pr.Key, maxReadme)
		}
	}
	if len(b.Boxes) > 30 {
		return fmt.Errorf("demasiadas cajas (%d): agrupa por área, máximo 30", len(b.Boxes))
	}
	seen := map[string]bool{}
	items := 0
	if len(b.Docs) > 5 {
		return fmt.Errorf("demasiadas páginas de la wiki (%d): máximo 5", len(b.Docs))
	}
	docs := map[string]bool{}
	for i := range b.Docs {
		d := &b.Docs[i]
		d.Title = strings.TrimSpace(d.Title)
		if !keyRe.MatchString(d.Key) {
			return fmt.Errorf("página %d: `key` es letras, dígitos, - o _, hasta 40", i+1)
		}
		if docs[d.Key] {
			return fmt.Errorf("la página %q se repite", d.Key)
		}
		docs[d.Key] = true
		if d.Title == "" {
			return fmt.Errorf("página %s: falta `title`", d.Key)
		}
		if k := strings.TrimSpace(d.Project.Key); k != "" && !projects[k] {
			return fmt.Errorf("página %s: el proyecto %q no está en `projects`", d.Key, k)
		}
		if strings.TrimSpace(d.Project.ID) == "" && strings.TrimSpace(d.Project.Key) == "" {
			return fmt.Errorf("página %s: `project` necesita `id` (uno que existe) o `key` (uno de `projects`)", d.Key)
		}
		if strings.TrimSpace(d.Markdown) == "" {
			return fmt.Errorf("página %s: falta `markdown`", d.Key)
		}
		if len([]rune(d.Markdown)) > maxWikiDoc {
			return fmt.Errorf("página %s: hasta %d caracteres", d.Key, maxWikiDoc)
		}
		path, err := docPath(d.Path, d.Title)
		if err != nil {
			return fmt.Errorf("página %s: %v", d.Key, err)
		}
		d.Path = path
	}
	for i := range b.Boxes {
		x := &b.Boxes[i]
		x.Title = strings.TrimSpace(x.Title)
		if !keyRe.MatchString(x.Key) {
			return fmt.Errorf("caja %d: `key` es letras, dígitos, - o _, hasta 40", i+1)
		}
		if seen[x.Key] {
			return fmt.Errorf("la key %q se repite: cada caja y cada tarjeta lleva la suya", x.Key)
		}
		seen[x.Key] = true
		if x.Title == "" {
			return fmt.Errorf("caja %s: falta `title`", x.Key)
		}
		if k := strings.TrimSpace(x.Project.Key); k != "" && !projects[k] {
			return fmt.Errorf("caja %s: el proyecto %q no está en `projects`", x.Key, k)
		}
		if strings.TrimSpace(x.Project.ID) == "" && strings.TrimSpace(x.Project.Key) == "" && strings.TrimSpace(x.Project.Name) == "" {
			return fmt.Errorf("caja %s: `project` necesita `id` (uno que existe) o `key` (uno de `projects`)", x.Key)
		}
		if !levels[x.Impact] || !levels[x.Urgency] {
			return fmt.Errorf("caja %s: impact y urgency son high, mid o low", x.Key)
		}
		for j := range x.Items {
			it := &x.Items[j]
			it.Title = strings.TrimSpace(it.Title)
			if !keyRe.MatchString(it.Key) {
				return fmt.Errorf("caja %s, tarjeta %d: `key` es letras, dígitos, - o _", x.Key, j+1)
			}
			if seen[it.Key] {
				return fmt.Errorf("la key %q se repite: cada caja y cada tarjeta lleva la suya", it.Key)
			}
			seen[it.Key] = true
			if it.Title == "" && it.Thread == "" {
				return fmt.Errorf("tarjeta %s: falta `title`", it.Key)
			}
			if !priosOK[it.Priority] {
				return fmt.Errorf("tarjeta %s: priority es P1, P2, P3 o P4", it.Key)
			}
			if it.Step < 0 || it.Step > 99 {
				return fmt.Errorf("tarjeta %s: step va de 1 a 99 (0 = fuera de la secuencia)", it.Key)
			}
			items++
		}
	}
	if items > 200 {
		return fmt.Errorf("demasiadas tarjetas (%d): máximo 200", items)
	}
	return nil
}

// Bubbled es lo que ya se creó desde una sesión, por key. Bubblear otra vez
// (después de cambiar la propuesta) sólo crea lo que falta.
type Bubbled struct {
	Projects map[string]string `json:"projects"`
	// los proyectos nuevos, por su key en `projects` → id del workspace
	NewProjects map[string]string `json:"new_projects,omitempty"`
	// los README ya escritos, por key: se escriben una vez
	Readmes map[string]bool `json:"readmes,omitempty"`
	// las páginas de la wiki ya escritas, por key: se escriben una vez
	Docs    map[string]DocAt  `json:"docs,omitempty"`
	Bubbles map[string]string `json:"bubbles"`
	Threads map[string]string `json:"threads"`
	Log     []LogLine         `json:"log"`
}

// LogLine es una línea del informe.
type LogLine struct {
	Key  string `json:"key"`
	Kind string `json:"kind"` // project | readme | doc | bubble | thread | sequence | priority
	Did  string `json:"did"`  // created | linked | set | written | skipped | failed
	Name string `json:"name,omitempty"`
	ID   string `json:"id,omitempty"`
	URL  string `json:"url,omitempty"`
	Note string `json:"note,omitempty"`
}

func (r *Bubbled) init() {
	if r.Projects == nil {
		r.Projects = map[string]string{}
	}
	if r.Bubbles == nil {
		r.Bubbles = map[string]string{}
	}
	if r.Threads == nil {
		r.Threads = map[string]string{}
	}
	if r.NewProjects == nil {
		r.NewProjects = map[string]string{}
	}
	if r.Readmes == nil {
		r.Readmes = map[string]bool{}
	}
	if r.Docs == nil {
		r.Docs = map[string]DocAt{}
	}
}

// Bubble crea la estructura de la propuesta, como la persona. No se detiene en
// el primer error: lo que se pudo crear queda creado y anotado, y lo que no,
// dice por qué. `prev` es lo que ya se creó en una vuelta anterior.
func Bubble(app core.App, auth *core.Record, t *tree.Tree, base, team, title string, b Board, prev Bubbled) Bubbled {
	out := prev
	out.init()
	out.Log = nil
	log := func(l LogLine) { out.Log = append(out.Log, l) }
	base = strings.TrimRight(base, "/")

	seqOn := bubble.SequenceOn(app, team) && bubble.LeadsTeam(app, auth, team)
	seqBase := 0
	if seqOn {
		seqBase = maxSequence(app, team)
	}
	newProjects := map[string]string{} // nombre en minúsculas → id, en esta vuelta

	// Los proyectos nuevos primero, con su README: las cajas que los apuntan
	// necesitan su workspace, y un proyecto puede venir sin cajas todavía.
	for _, pr := range b.Projects {
		var ws *core.Record
		var repo string
		if id := out.NewProjects[pr.Key]; id != "" {
			ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
		}
		if ws == nil {
			created, err := bubble.CreateWorkspace(app, auth, pr.Name, "", team)
			if err != nil {
				log(LogLine{Key: pr.Key, Kind: "project", Did: "failed", Name: pr.Name, Note: err.Error()})
				continue
			}
			ws, repo, _ = bubble.WorkspaceFor(app, auth, created.Id)
			if ws == nil {
				log(LogLine{Key: pr.Key, Kind: "project", Did: "failed", Name: pr.Name, Note: "se creó pero no se pudo abrir"})
				continue
			}
			out.NewProjects[pr.Key] = ws.Id
			delete(out.Readmes, pr.Key)
			log(LogLine{Key: pr.Key, Kind: "project", Did: "created", Name: pr.Name, ID: ws.Id, URL: base + "/w/" + ws.GetString("slug")})
		}
		newProjects[strings.ToLower(pr.Name)] = ws.Id
		if body := strings.TrimSpace(pr.Readme); body != "" && !out.Readmes[pr.Key] {
			// Escribir un README no calienta nada (es doc, no un hilo).
			cur, err := bubble.ReadDoc(app, t, ws, repo, "README.md")
			if err != nil {
				cur = bubble.Doc{Hash: tree.Hash("")}
			}
			body += "\n"
			if _, err := bubble.Apply(app, auth, t, ws, repo, "README.md", "README.md",
				bubble.Patch{Base: cur.Hash, Content: &body, Message: "README desde Grill Me"}); err != nil {
				log(LogLine{Key: pr.Key, Kind: "readme", Did: "failed", Name: pr.Name, Note: err.Error()})
			} else {
				out.Readmes[pr.Key] = true
				log(LogLine{Key: pr.Key, Kind: "readme", Did: "written", Name: pr.Name, URL: base + "/w/" + ws.GetString("slug")})
			}
		}
	}

	// Las páginas de la wiki, después de sus proyectos. Una página que ya existe
	// en esa ruta no se pisa: es de alguien.
	for _, d := range b.Docs {
		if _, done := out.Docs[d.Key]; done {
			continue
		}
		id := strings.TrimSpace(d.Project.ID)
		if k := strings.TrimSpace(d.Project.Key); k != "" {
			id = out.NewProjects[k]
		}
		ws, repo, err := bubble.WorkspaceFor(app, auth, id)
		if id == "" || err != nil {
			log(LogLine{Key: d.Key, Kind: "doc", Did: "failed", Name: d.Title, Note: "su proyecto no existe o no lo ves"})
			continue
		}
		hash := tree.Hash("")
		if cur, err := bubble.ReadDoc(app, t, ws, repo, d.Path); err == nil {
			if strings.TrimSpace(cur.Content) != "" {
				log(LogLine{Key: d.Key, Kind: "doc", Did: "failed", Name: d.Title,
					Note: "ya hay una página en " + d.Path + ": cambia la ruta o edita esa"})
				continue
			}
			hash = cur.Hash
		}
		body := strings.TrimSpace(d.Markdown) + "\n"
		if _, err := bubble.Apply(app, auth, t, ws, repo, d.Path, d.Title,
			bubble.Patch{Base: hash, Content: &body, Message: "especificación desde Grill Me"}); err != nil {
			log(LogLine{Key: d.Key, Kind: "doc", Did: "failed", Name: d.Title, Note: err.Error()})
			continue
		}
		out.Docs[d.Key] = DocAt{Workspace: ws.Id, Path: d.Path}
		log(LogLine{Key: d.Key, Kind: "doc", Did: "written", Name: d.Title, URL: base + "/w/" + ws.GetString("slug") + "/wiki/" + d.Path})
	}

	for _, box := range b.Boxes {
		// El proyecto.
		var ws *core.Record
		var repo string
		if id := out.Projects[box.Key]; id != "" {
			ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
		}
		if ws == nil && strings.TrimSpace(box.Project.Key) != "" {
			id := out.NewProjects[strings.TrimSpace(box.Project.Key)]
			if id == "" {
				log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: box.Project.Key, Note: "su proyecto nuevo no se pudo crear"})
				continue
			}
			ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
		}
		if ws == nil && strings.TrimSpace(box.Project.ID) != "" {
			w, r, err := bubble.WorkspaceFor(app, auth, box.Project.ID)
			if err != nil {
				log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: box.Project.ID, Note: "no existe o no lo ves"})
				continue
			}
			ws, repo = w, r
		}
		if ws == nil {
			name := strings.TrimSpace(box.Project.Name)
			if id := newProjects[strings.ToLower(name)]; id != "" {
				ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
			}
			if ws == nil {
				created, err := bubble.CreateWorkspace(app, auth, name, "", team)
				if err != nil {
					log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: name, Note: err.Error()})
					continue
				}
				ws, repo, _ = bubble.WorkspaceFor(app, auth, created.Id)
				if ws == nil {
					log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: name, Note: "se creó pero no se pudo abrir"})
					continue
				}
				newProjects[strings.ToLower(name)] = ws.Id
				log(LogLine{Key: box.Key, Kind: "project", Did: "created", Name: name, ID: ws.Id,
					URL: base + "/w/" + ws.GetString("slug")})
			}
		}
		if ws.GetString("team") != team {
			log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: ws.GetString("name"), Note: "es de otro equipo"})
			continue
		}
		out.Projects[box.Key] = ws.Id
		slug := ws.GetString("slug")

		// El módulo: el que ya se creó, el que se nombró, o uno nuevo.
		bubbleID := out.Bubbles[box.Key]
		if bubbleID == "" && box.Bubble != "" {
			if r, err := app.FindRecordById("bubbles", box.Bubble); err == nil && r.GetString("workspace") == ws.Id {
				bubbleID = r.Id
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "linked", Name: r.GetString("name"), ID: r.Id})
			} else {
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "failed", Name: box.Bubble, Note: "no es un módulo de " + slug})
			}
		}
		if bubbleID == "" {
			r, err := bubble.CreateBubble(app, auth, ws, box.Title, box.Outcome)
			if err != nil {
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "failed", Name: box.Title, Note: err.Error()})
			} else {
				bubbleID = r.Id
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "created", Name: box.Title, ID: r.Id})
				if box.Impact != "" || box.Urgency != "" {
					edit := bubble.BubbleEdit{}
					if box.Impact != "" {
						edit.Impact = &box.Impact
					}
					if box.Urgency != "" {
						edit.Urgency = &box.Urgency
					}
					if _, err := bubble.SetBubble(app, auth, r.Id, edit); err != nil {
						log(LogLine{Key: box.Key, Kind: "priority", Did: "failed", Name: box.Title, Note: err.Error()})
					}
				}
			}
		}
		if bubbleID != "" {
			out.Bubbles[box.Key] = bubbleID
		}

		// Las tarjetas.
		for _, it := range box.Items {
			var th *core.Record
			// Ya acomodado en una vuelta anterior: su lugar en la secuencia no se
			// vuelve a tocar (iría detrás de sí mismo).
			was := out.Threads[it.Key] != ""
			if id := out.Threads[it.Key]; id != "" {
				th, _, _, _ = bubble.ThreadFor(app, auth, id)
			}
			if th == nil && it.Thread != "" {
				r, _, _, err := bubble.ThreadFor(app, auth, it.Thread)
				if err != nil {
					log(LogLine{Key: it.Key, Kind: "thread", Did: "failed", Name: it.Title, Note: "el hilo no existe o no lo ves"})
					continue
				}
				th = r
				log(LogLine{Key: it.Key, Kind: "thread", Did: "linked", Name: r.GetString("name"), ID: r.Id,
					URL: threadURL(app, base, r)})
			}
			if th == nil {
				r, err := bubble.CreateThread(app, auth, ws, it.Title, bubbleID)
				if err != nil {
					log(LogLine{Key: it.Key, Kind: "thread", Did: "failed", Name: it.Title, Note: err.Error()})
					continue
				}
				th = r
				body := threadDoc(it, box, title)
				if _, err := bubble.Apply(app, auth, t, ws, repo, r.GetString("doc_path"), r.GetString("name"),
					bubble.Patch{Base: tree.Hash(""), Content: &body, Message: "desde Grill Me"}); err != nil {
					log(LogLine{Key: it.Key, Kind: "thread", Did: "failed", Name: it.Title, Note: "se creó sin documento: " + err.Error()})
				}
				log(LogLine{Key: it.Key, Kind: "thread", Did: "created", Name: it.Title, ID: r.Id, URL: threadURL(app, base, r)})
				if it.Priority != "" {
					p := it.Priority
					if _, err := bubble.SetThread(app, auth, r.Id, bubble.ThreadEdit{Priority: &p}); err != nil {
						log(LogLine{Key: it.Key, Kind: "priority", Did: "skipped", Name: it.Title, Note: err.Error()})
					}
				}
			}
			out.Threads[it.Key] = th.Id

			if it.Step > 0 && !was {
				if !seqOn {
					continue
				}
				n := seqBase + it.Step*10
				if _, err := bubble.SetSequence(app, auth, "thread", th.Id, n); err != nil {
					log(LogLine{Key: it.Key, Kind: "sequence", Did: "failed", Name: th.GetString("name"), Note: err.Error()})
				} else {
					log(LogLine{Key: it.Key, Kind: "sequence", Did: "set", Name: th.GetString("name"),
						Note: fmt.Sprintf("paso %d", it.Step)})
				}
			}
		}
	}
	if !seqOn && hasSteps(b) {
		why := "el equipo no tiene la secuencia encendida"
		if bubble.SequenceOn(app, team) {
			why = "sólo un lead del equipo ordena su secuencia"
		}
		log(LogLine{Kind: "sequence", Did: "skipped", Note: why})
	}
	return out
}

func hasSteps(b Board) bool {
	for _, x := range b.Boxes {
		for _, it := range x.Items {
			if it.Step > 0 {
				return true
			}
		}
	}
	return false
}

// maxSequence es el último paso que ya tiene el equipo: lo nuevo va después,
// y no se mezcla con el orden que alguien ya armó.
func maxSequence(app core.App, team string) int {
	var row struct {
		N int `db:"n"`
	}
	_ = app.DB().NewQuery(`SELECT COALESCE(MAX(s), 0) AS n FROM (
		SELECT sequence AS s FROM threads WHERE workspace IN (SELECT id FROM workspaces WHERE team = {:t})
		UNION ALL
		SELECT sequence AS s FROM bubbles WHERE workspace IN (SELECT id FROM workspaces WHERE team = {:t}))`).
		Bind(dbx.Params{"t": team}).One(&row)
	return row.N
}

func threadURL(app core.App, base string, th *core.Record) string {
	ws, err := app.FindRecordById("workspaces", th.GetString("workspace"))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s/w/%s/t/%d", base, ws.GetString("slug"), th.GetInt("seq"))
}

// threadDoc es el documento con el que nace un hilo de la propuesta: para qué
// existe, la siguiente acción y los pasos como casillas. Se sostiene solo,
// porque la sesión no se enlaza desde el hilo.
func threadDoc(it Item, box Box, session string) string {
	var b strings.Builder
	if why := strings.TrimSpace(it.Why); why != "" {
		b.WriteString("## Para qué\n\n" + why + "\n\n")
	} else if why := strings.TrimSpace(box.Why); why != "" {
		b.WriteString("## Para qué\n\n" + why + "\n\n")
	}
	if next := strings.TrimSpace(it.Next); next != "" {
		b.WriteString("## Siguiente acción\n\n" + next + "\n\n")
	}
	if len(it.Steps) > 0 {
		b.WriteString("## Pasos\n\n")
		for _, s := range it.Steps {
			if s = strings.TrimSpace(s); s != "" {
				b.WriteString("- [ ] " + s + "\n")
			}
		}
		b.WriteString("\n")
	}
	if strings.TrimSpace(session) != "" {
		b.WriteString("_Planeado en Grill Me: «" + strings.TrimSpace(session) + "»._\n")
	}
	return b.String()
}
