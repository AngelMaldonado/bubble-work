package grillme

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The proposal: boxes by AREA, each with its cards. It is a PROPOSAL, not the
// record: none of this exists in Bubble until the person "bubbles" it, and then
// it is created under their same rules and signed with their name.
//
// A box is a module (bubble) in a project: an existing one or a new one. A card
// is a thread: an existing one (only placed) or a new one with its initial
// document. A box's priority is not stored: it is impact × urgency, like any
// module's. `step` is its place in the sequence (same number = in parallel),
// and it only applies if the team has it on and whoever bubbles leads it.

// Board is a session's current proposal.
type Board struct {
	Summary string `json:"summary,omitempty"`
	// The NEW projects it proposes, with their README. Boxes point at them by
	// `project.key`.
	Projects []NewProject `json:"projects,omitempty"`
	// The wiki pages it writes: a project's specification, later broken down
	// into the map.
	Docs  []WikiDoc `json:"docs,omitempty"`
	Boxes []Box     `json:"boxes"`
	// the person corrected the summary by hand: the AI keeps it when proposing again
	Edited bool `json:"edited,omitempty"`
}

// Box is an area: a module of a project.
type Box struct {
	Key     string     `json:"key"`
	Title   string     `json:"title"`
	Why     string     `json:"why,omitempty"`
	Project ProjectRef `json:"project"`
	// empty = a new module named `title`
	Bubble  string `json:"bubble,omitempty"`
	Outcome string `json:"outcome,omitempty"`
	Impact  string `json:"impact,omitempty"`
	Urgency string `json:"urgency,omitempty"`
	Items   []Item `json:"items"`
}

// ProjectRef: an existing one (`id`, which accepts the slug), a new one from the
// proposal's `projects` (`key`), or a new one with just a name (`name`, the old
// form, with no README).
type ProjectRef struct {
	ID   string `json:"id,omitempty"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
}

// NewProject is a project the proposal creates: a separate body of work, with
// its README (what it exists for, what done is, what is left out).
type NewProject struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Why    string `json:"why,omitempty"`
	Readme string `json:"readme,omitempty"`
	// the person corrected the README by hand: the AI keeps it when proposing again
	Edited bool `json:"edited,omitempty"`
}

const maxReadme = 60000

// WikiDoc is a wiki page the proposal writes (in `docs/`): a project's
// specification, to break down later into the map.
type WikiDoc struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	// an existing project (`id`) or a new one from `projects` (`key`)
	Project  ProjectRef `json:"project"`
	Path     string     `json:"path"` // docs/….md
	Markdown string     `json:"markdown"`
	// the person corrected it by hand: the AI keeps it when proposing again
	Edited bool `json:"edited,omitempty"`
}

// DocAt is where a page was written: its workspace and its path.
type DocAt struct {
	Workspace string `json:"workspace"`
	Path      string `json:"path"`
}

const maxWikiDoc = 100000

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// docPath: a page's path, the given one or from the title. Without accents,
// inside docs/ and in .md.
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
		return "", i18n.Errorf("the path %q goes in docs/ and ends in .md", path)
	}
	if _, err := tree.Classify(path); err != nil {
		return "", err
	}
	return path, nil
}

// Item is a card: a thread.
type Item struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Why   string `json:"why,omitempty"`
	Next  string `json:"next,omitempty"`
	// the id of an existing thread: no other is created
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

// Validate says what is wrong in words the model can correct. Its errors are
// translatable: the caller renders them.
func (b *Board) Validate() error {
	if len(b.Boxes) == 0 && len(b.Projects) == 0 && len(b.Docs) == 0 {
		return i18n.Errorf("the proposal needs at least one box, a new project or a wiki page")
	}
	if len(b.Projects) > 5 {
		return i18n.Errorf("too many new projects (%d): at most 5", len(b.Projects))
	}
	projects := map[string]bool{}
	for i := range b.Projects {
		pr := &b.Projects[i]
		pr.Name = strings.TrimSpace(pr.Name)
		if !keyRe.MatchString(pr.Key) {
			return i18n.Errorf("project %d: `key` is letters, digits, - or _, up to 40", i+1)
		}
		if projects[pr.Key] {
			return i18n.Errorf("the project %q is repeated", pr.Key)
		}
		projects[pr.Key] = true
		if pr.Name == "" {
			return i18n.Errorf("project %s: `name` is missing", pr.Key)
		}
		if len([]rune(pr.Readme)) > maxReadme {
			return i18n.Errorf("project %s: the README has up to %d characters", pr.Key, maxReadme)
		}
	}
	if len(b.Boxes) > 30 {
		return i18n.Errorf("too many boxes (%d): group by area, at most 30", len(b.Boxes))
	}
	seen := map[string]bool{}
	items := 0
	if len(b.Docs) > 5 {
		return i18n.Errorf("too many wiki pages (%d): at most 5", len(b.Docs))
	}
	docs := map[string]bool{}
	for i := range b.Docs {
		d := &b.Docs[i]
		d.Title = strings.TrimSpace(d.Title)
		if !keyRe.MatchString(d.Key) {
			return i18n.Errorf("page %d: `key` is letters, digits, - or _, up to 40", i+1)
		}
		if docs[d.Key] {
			return i18n.Errorf("the page %q is repeated", d.Key)
		}
		docs[d.Key] = true
		if d.Title == "" {
			return i18n.Errorf("page %s: `title` is missing", d.Key)
		}
		if k := strings.TrimSpace(d.Project.Key); k != "" && !projects[k] {
			return i18n.Errorf("page %s: the project %q is not in `projects`", d.Key, k)
		}
		if strings.TrimSpace(d.Project.ID) == "" && strings.TrimSpace(d.Project.Key) == "" {
			return i18n.Errorf("page %s: `project` needs `id` (an existing one) or `key` (one from `projects`)", d.Key)
		}
		if strings.TrimSpace(d.Markdown) == "" {
			return i18n.Errorf("page %s: `markdown` is missing", d.Key)
		}
		if len([]rune(d.Markdown)) > maxWikiDoc {
			return i18n.Errorf("page %s: up to %d characters", d.Key, maxWikiDoc)
		}
		path, err := docPath(d.Path, d.Title)
		if err != nil {
			return i18n.Errorf("page %s: %v", d.Key, err)
		}
		d.Path = path
	}
	for i := range b.Boxes {
		x := &b.Boxes[i]
		x.Title = strings.TrimSpace(x.Title)
		if !keyRe.MatchString(x.Key) {
			return i18n.Errorf("box %d: `key` is letters, digits, - or _, up to 40", i+1)
		}
		if seen[x.Key] {
			return i18n.Errorf("the key %q is repeated: every box and every card carries its own", x.Key)
		}
		seen[x.Key] = true
		if x.Title == "" {
			return i18n.Errorf("box %s: `title` is missing", x.Key)
		}
		if k := strings.TrimSpace(x.Project.Key); k != "" && !projects[k] {
			return i18n.Errorf("box %s: the project %q is not in `projects`", x.Key, k)
		}
		if strings.TrimSpace(x.Project.ID) == "" && strings.TrimSpace(x.Project.Key) == "" && strings.TrimSpace(x.Project.Name) == "" {
			return i18n.Errorf("box %s: `project` needs `id` (an existing one) or `key` (one from `projects`)", x.Key)
		}
		if !levels[x.Impact] || !levels[x.Urgency] {
			return i18n.Errorf("box %s: impact and urgency are high, mid or low", x.Key)
		}
		for j := range x.Items {
			it := &x.Items[j]
			it.Title = strings.TrimSpace(it.Title)
			if !keyRe.MatchString(it.Key) {
				return i18n.Errorf("box %s, card %d: `key` is letters, digits, - or _", x.Key, j+1)
			}
			if seen[it.Key] {
				return i18n.Errorf("the key %q is repeated: every box and every card carries its own", it.Key)
			}
			seen[it.Key] = true
			if it.Title == "" && it.Thread == "" {
				return i18n.Errorf("card %s: `title` is missing", it.Key)
			}
			if !priosOK[it.Priority] {
				return i18n.Errorf("card %s: priority is P1, P2, P3 or P4", it.Key)
			}
			if it.Step < 0 || it.Step > 99 {
				return i18n.Errorf("card %s: step goes from 1 to 99 (0 = outside the sequence)", it.Key)
			}
			items++
		}
	}
	if items > 200 {
		return i18n.Errorf("too many cards (%d): at most 200", items)
	}
	return nil
}

// Bubbled is what was already created from a session, by key. Bubbling again
// (after changing the proposal) only creates what is missing.
type Bubbled struct {
	Projects map[string]string `json:"projects"`
	// the new projects, by their key in `projects` → workspace id
	NewProjects map[string]string `json:"new_projects,omitempty"`
	// the READMEs already written, by key: they are written once
	Readmes map[string]bool `json:"readmes,omitempty"`
	// the wiki pages already written, by key: they are written once
	Docs    map[string]DocAt  `json:"docs,omitempty"`
	Bubbles map[string]string `json:"bubbles"`
	Threads map[string]string `json:"threads"`
	Log     []LogLine         `json:"log"`
}

// LogLine is a line of the report. Its Note is in the language it was written in.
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

// Bubble creates the proposal's structure, as the person. It does not stop at
// the first error: what could be created stays created and noted, and what
// could not says why. `prev` is what was created in an earlier round. The
// report's notes are written in `lang`; the new threads' documents in the
// instance's language, since they are shared.
func Bubble(app core.App, auth *core.Record, t *tree.Tree, base, team, title string, b Board, prev Bubbled, lang string) Bubbled {
	out := prev
	out.init()
	out.Log = nil
	log := func(l LogLine) { out.Log = append(out.Log, l) }
	tr := func(format string, args ...any) string { return i18n.Sprintf(lang, format, args...) }
	why := func(err error) string { return i18n.Render(err, lang) }
	docLang := bubble.InstanceLang(app)
	base = strings.TrimRight(base, "/")

	seqOn := bubble.SequenceOn(app, team) && bubble.LeadsTeam(app, auth, team)
	seqBase := 0
	if seqOn {
		seqBase = maxSequence(app, team)
	}
	newProjects := map[string]string{} // lowercase name → id, in this round

	// The new projects first, with their README: the boxes pointing at them
	// need their workspace, and a project may come with no boxes yet.
	for _, pr := range b.Projects {
		var ws *core.Record
		var repo string
		if id := out.NewProjects[pr.Key]; id != "" {
			ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
		}
		if ws == nil {
			created, err := bubble.CreateWorkspace(app, auth, pr.Name, "", team)
			if err != nil {
				log(LogLine{Key: pr.Key, Kind: "project", Did: "failed", Name: pr.Name, Note: why(err)})
				continue
			}
			ws, repo, _ = bubble.WorkspaceFor(app, auth, created.Id)
			if ws == nil {
				log(LogLine{Key: pr.Key, Kind: "project", Did: "failed", Name: pr.Name, Note: tr("it was created but could not be opened")})
				continue
			}
			out.NewProjects[pr.Key] = ws.Id
			delete(out.Readmes, pr.Key)
			log(LogLine{Key: pr.Key, Kind: "project", Did: "created", Name: pr.Name, ID: ws.Id, URL: base + "/w/" + ws.GetString("slug")})
		}
		newProjects[strings.ToLower(pr.Name)] = ws.Id
		if body := strings.TrimSpace(pr.Readme); body != "" && !out.Readmes[pr.Key] {
			// Writing a README warms nothing (it is a doc, not a thread).
			cur, err := bubble.ReadDoc(app, t, ws, repo, "README.md")
			if err != nil {
				cur = bubble.Doc{Hash: tree.Hash("")}
			}
			body += "\n"
			if _, err := bubble.Apply(app, auth, t, ws, repo, "README.md", "README.md",
				bubble.Patch{Base: cur.Hash, Content: &body, Message: "README desde Grill Me"}); err != nil {
				log(LogLine{Key: pr.Key, Kind: "readme", Did: "failed", Name: pr.Name, Note: why(err)})
			} else {
				out.Readmes[pr.Key] = true
				log(LogLine{Key: pr.Key, Kind: "readme", Did: "written", Name: pr.Name, URL: base + "/w/" + ws.GetString("slug")})
			}
		}
	}

	// The wiki pages, after their projects. A page that already exists at that
	// path is not overwritten: it is somebody's.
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
			log(LogLine{Key: d.Key, Kind: "doc", Did: "failed", Name: d.Title, Note: tr("its project does not exist or you do not see it")})
			continue
		}
		hash := tree.Hash("")
		if cur, err := bubble.ReadDoc(app, t, ws, repo, d.Path); err == nil {
			if strings.TrimSpace(cur.Content) != "" {
				log(LogLine{Key: d.Key, Kind: "doc", Did: "failed", Name: d.Title,
					Note: tr("there is already a page at %s: change the path or edit that one", d.Path)})
				continue
			}
			hash = cur.Hash
		}
		body := strings.TrimSpace(d.Markdown) + "\n"
		if _, err := bubble.Apply(app, auth, t, ws, repo, d.Path, d.Title,
			bubble.Patch{Base: hash, Content: &body, Message: "especificación desde Grill Me"}); err != nil {
			log(LogLine{Key: d.Key, Kind: "doc", Did: "failed", Name: d.Title, Note: why(err)})
			continue
		}
		out.Docs[d.Key] = DocAt{Workspace: ws.Id, Path: d.Path}
		log(LogLine{Key: d.Key, Kind: "doc", Did: "written", Name: d.Title, URL: base + "/w/" + ws.GetString("slug") + "/wiki/" + d.Path})
	}

	for _, box := range b.Boxes {
		// The project.
		var ws *core.Record
		var repo string
		if id := out.Projects[box.Key]; id != "" {
			ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
		}
		if ws == nil && strings.TrimSpace(box.Project.Key) != "" {
			id := out.NewProjects[strings.TrimSpace(box.Project.Key)]
			if id == "" {
				log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: box.Project.Key, Note: tr("its new project could not be created")})
				continue
			}
			ws, repo, _ = bubble.WorkspaceFor(app, auth, id)
		}
		if ws == nil && strings.TrimSpace(box.Project.ID) != "" {
			w, r, err := bubble.WorkspaceFor(app, auth, box.Project.ID)
			if err != nil {
				log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: box.Project.ID, Note: tr("it does not exist or you do not see it")})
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
					log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: name, Note: why(err)})
					continue
				}
				ws, repo, _ = bubble.WorkspaceFor(app, auth, created.Id)
				if ws == nil {
					log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: name, Note: tr("it was created but could not be opened")})
					continue
				}
				newProjects[strings.ToLower(name)] = ws.Id
				log(LogLine{Key: box.Key, Kind: "project", Did: "created", Name: name, ID: ws.Id,
					URL: base + "/w/" + ws.GetString("slug")})
			}
		}
		if ws.GetString("team") != team {
			log(LogLine{Key: box.Key, Kind: "project", Did: "failed", Name: ws.GetString("name"), Note: tr("it belongs to another team")})
			continue
		}
		out.Projects[box.Key] = ws.Id
		slug := ws.GetString("slug")

		// The module: the one already created, the one named, or a new one.
		bubbleID := out.Bubbles[box.Key]
		if bubbleID == "" && box.Bubble != "" {
			if r, err := app.FindRecordById("bubbles", box.Bubble); err == nil && r.GetString("workspace") == ws.Id {
				bubbleID = r.Id
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "linked", Name: r.GetString("name"), ID: r.Id})
			} else {
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "failed", Name: box.Bubble, Note: tr("it is not a module of %s", slug)})
			}
		}
		if bubbleID == "" {
			r, err := bubble.CreateBubble(app, auth, ws, box.Title, box.Outcome)
			if err != nil {
				log(LogLine{Key: box.Key, Kind: "bubble", Did: "failed", Name: box.Title, Note: why(err)})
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
						log(LogLine{Key: box.Key, Kind: "priority", Did: "failed", Name: box.Title, Note: why(err)})
					}
				}
			}
		}
		if bubbleID != "" {
			out.Bubbles[box.Key] = bubbleID
		}

		// The cards.
		for _, it := range box.Items {
			var th *core.Record
			// Already placed in an earlier round: its place in the sequence is not
			// touched again (it would go behind itself).
			was := out.Threads[it.Key] != ""
			if id := out.Threads[it.Key]; id != "" {
				th, _, _, _ = bubble.ThreadFor(app, auth, id)
			}
			if th == nil && it.Thread != "" {
				r, _, _, err := bubble.ThreadFor(app, auth, it.Thread)
				if err != nil {
					log(LogLine{Key: it.Key, Kind: "thread", Did: "failed", Name: it.Title, Note: tr("the thread does not exist or you do not see it")})
					continue
				}
				th = r
				log(LogLine{Key: it.Key, Kind: "thread", Did: "linked", Name: r.GetString("name"), ID: r.Id,
					URL: threadURL(app, base, r)})
			}
			if th == nil {
				r, err := bubble.CreateThread(app, auth, ws, it.Title, bubbleID)
				if err != nil {
					log(LogLine{Key: it.Key, Kind: "thread", Did: "failed", Name: it.Title, Note: why(err)})
					continue
				}
				th = r
				body := threadDoc(it, box, title, docLang)
				if _, err := bubble.Apply(app, auth, t, ws, repo, r.GetString("doc_path"), r.GetString("name"),
					bubble.Patch{Base: tree.Hash(""), Content: &body, Message: "desde Grill Me"}); err != nil {
					log(LogLine{Key: it.Key, Kind: "thread", Did: "failed", Name: it.Title, Note: tr("it was created without a document: %s", why(err))})
				}
				log(LogLine{Key: it.Key, Kind: "thread", Did: "created", Name: it.Title, ID: r.Id, URL: threadURL(app, base, r)})
				if it.Priority != "" {
					p := it.Priority
					if _, err := bubble.SetThread(app, auth, r.Id, bubble.ThreadEdit{Priority: &p}); err != nil {
						log(LogLine{Key: it.Key, Kind: "priority", Did: "skipped", Name: it.Title, Note: why(err)})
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
					log(LogLine{Key: it.Key, Kind: "sequence", Did: "failed", Name: th.GetString("name"), Note: why(err)})
				} else {
					log(LogLine{Key: it.Key, Kind: "sequence", Did: "set", Name: th.GetString("name"),
						Note: tr("step %d", it.Step)})
				}
			}
		}
	}
	if !seqOn && hasSteps(b) {
		note := tr("the team does not have the sequence switched on")
		if bubble.SequenceOn(app, team) {
			note = tr("only a lead of the team orders its sequence")
		}
		log(LogLine{Kind: "sequence", Did: "skipped", Note: note})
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

// maxSequence is the last step the team already has: what is new goes after,
// and does not mix with the order somebody already built.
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

// threadDoc is the document a thread of the proposal is born with: what it
// exists for, the next action and the steps as checkboxes, its headings in
// `lang`. It stands on its own, because the session is not linked from the
// thread.
func threadDoc(it Item, box Box, session, lang string) string {
	var b strings.Builder
	if why := strings.TrimSpace(it.Why); why != "" {
		b.WriteString(i18n.T(lang, "## Why") + "\n\n" + why + "\n\n")
	} else if why := strings.TrimSpace(box.Why); why != "" {
		b.WriteString(i18n.T(lang, "## Why") + "\n\n" + why + "\n\n")
	}
	if next := strings.TrimSpace(it.Next); next != "" {
		b.WriteString(i18n.T(lang, "## Next action") + "\n\n" + next + "\n\n")
	}
	if len(it.Steps) > 0 {
		b.WriteString(i18n.T(lang, "## Steps") + "\n\n")
		for _, s := range it.Steps {
			if s = strings.TrimSpace(s); s != "" {
				b.WriteString("- [ ] " + s + "\n")
			}
		}
		b.WriteString("\n")
	}
	if strings.TrimSpace(session) != "" {
		b.WriteString(i18n.Sprintf(lang, "_Planned in Grill Me: “%s”._", strings.TrimSpace(session)) + "\n")
	}
	return b.String()
}
