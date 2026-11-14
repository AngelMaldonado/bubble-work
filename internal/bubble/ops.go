package bubble

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// The operations, as plain functions.
//
// Every capability lands on more than one surface — the REST routes and the MCP
// tools — and the logic lives HERE so they cannot drift. A surface's job is to
// parse its own kind of request and render its own kind of answer; what actually
// happens is one function, called from both doors.
//
// They take `app` and the authenticated person rather than a request, so nothing
// in here depends on how the caller arrived.

// ErrDenied means invisible rather than forbidden — the same answer the collection
// rules give, and for the same reason: a 404 tells you nothing about what exists.
var ErrDenied = errors.New("not found")

// ErrConflict is a write against a version somebody has already replaced.
var ErrConflict = errors.New("the document changed since you read it")

// IsSuperuser reports whether the caller is operating the box rather than working
// in it.
//
// A superuser bypasses every PocketBase collection rule, so refusing them on OUR
// routes made the two halves disagree: everything visible in the dashboard, and a
// 404 from the board. They READ everything here for the same reason.
//
// They do not write. Every write in this system is attributed to a person —
// events.actor, a git commit's author, who signed a comment — and a superuser has
// no row in `users` to attribute it to. The same human can hold both accounts,
// with the same email; working is what the person account is for.
func IsSuperuser(auth *core.Record) bool {
	return auth != nil && auth.Collection().Name == core.CollectionNameSuperusers
}

// ErrNotAPerson is a write attempted by something the model cannot attribute.
var ErrNotAPerson = errors.New(
	"a write is attributed to a person — sign in as one rather than as a superuser")

// canSee answers the one question every operation starts with.
func canSee(app core.App, auth *core.Record, workspace string) bool {
	if IsSuperuser(auth) {
		return true // reads only; Apply refuses the write itself
	}
	if auth == nil || auth.Collection().Name != "users" {
		return false
	}
	// The lead of the project's team sees all of it (the global lead is lead of
	// every team that is not personal); everyone else, by their membership.
	if LeadsWorkspaceTeam(app, auth, workspace) {
		return true
	}
	var n int
	err := app.DB().NewQuery(
		`SELECT COUNT(*) FROM memberships WHERE workspace = {:ws} AND user = {:u}`).
		Bind(dbx.Params{"ws": workspace, "u": auth.Id}).Row(&n)
	return err == nil && n > 0
}

// WorkspaceFor loads a workspace the caller may see, with its repository.
func WorkspaceFor(app core.App, auth *core.Record, id string) (*core.Record, string, error) {
	ws, err := app.FindRecordById("workspaces", id)
	if err != nil {
		// Also accept the slug: an agent reads slugs, not ids.
		ws, err = app.FindFirstRecordByData("workspaces", "slug", id)
		if err != nil {
			return nil, "", ErrDenied
		}
	}
	if !canSee(app, auth, ws.Id) {
		return nil, "", ErrDenied
	}
	repo := ws.GetString("repo_path")
	if repo == "" {
		return nil, "", fmt.Errorf("workspace %s has no repository", ws.Id)
	}
	return ws, repo, nil
}

// ThreadFor loads a thread the caller may see, with its workspace and repository.
func ThreadFor(app core.App, auth *core.Record, id string) (*core.Record, *core.Record, string, error) {
	th, err := app.FindRecordById("threads", id)
	if err != nil {
		return nil, nil, "", ErrDenied
	}
	ws, repo, err := WorkspaceFor(app, auth, th.GetString("workspace"))
	if err != nil {
		return nil, nil, "", err
	}
	return th, ws, repo, nil
}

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
}

// ReadDoc returns a document by path within a workspace.
func ReadDoc(app core.App, t *tree.Tree, ws *core.Record, repo, path string) (Doc, error) {
	content, hash, err := t.Read(repo, path)
	if err != nil {
		return Doc{}, err
	}
	threadID, _ := ownerOf(app, ws, path)
	return Doc{
		Workspace: ws.Id, Path: path, Thread: threadID,
		Hash: hash, Content: content, HTML: withAssets(renderDoc(content, threadID), ws.Id),
		Done: md.CountDone(content),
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

// CreateThread makes a thread and stamps everything the server owns: its number,
// its document path, and the evidence that defining a piece of work is production.
func CreateThread(app core.App, auth *core.Record, ws *core.Record,
	name, bubbleID string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a thread needs a name")
	}
	col, err := app.FindCollectionByNameOrId("threads")
	if err != nil {
		return nil, err
	}
	if bubbleID != "" {
		b, err := app.FindRecordById("bubbles", bubbleID)
		if err != nil || b.GetString("workspace") != ws.Id {
			return nil, fmt.Errorf("bubble %q is not in this workspace", bubbleID)
		}
	}

	r := core.NewRecord(col)
	r.Set("workspace", ws.Id)
	r.Set("name", name)
	if bubbleID != "" {
		r.Set("bubble", bubbleID)
	}
	next, err := nextThreadNumber(app, ws.Id)
	if err != nil {
		return nil, err
	}
	r.Set("seq", next)
	setActor(r, auth)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	r.Set("doc_path", docPathFor(r))
	if err := app.Save(r); err != nil {
		return nil, err
	}

	actor := ""
	if isPersonAuth(auth) {
		actor = auth.Id
	}
	record(app, ws.Id, "thread", r.Id, EvThreadCreated, actor, map[string]any{"name": name})
	return r, nil
}

// AddLink hangs external evidence off a thread. Landing one is production: it is
// proof that reality changed somewhere this tool cannot see.
func AddLink(app core.App, auth *core.Record, threadID, url, title string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	th, _, _, err := ThreadFor(app, auth, threadID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(url) == "" {
		return nil, fmt.Errorf("a link needs a url")
	}
	col, err := app.FindCollectionByNameOrId("thread_links")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("thread", th.Id)
	r.Set("url", url)
	r.Set("title", title)
	if isPersonAuth(auth) {
		r.Set("added_by", auth.Id)
	}
	// The evidence is recorded by the thread_links hook (registerEvidence), as
	// for a link added in the app: recording it here too counted it twice.
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return r, nil
}

// CompleteThread moves a thread into the workspace's completed state.
//
// Finishing is a position somebody takes. Nothing is graded on the way out: v0
// refused to complete a thread with an unticked Definition of Done, and a
// checklist written days ago is evidence, not a warden.
func CompleteThread(app core.App, auth *core.Record, threadID string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	th, ws, _, err := ThreadFor(app, auth, threadID)
	if err != nil {
		return nil, err
	}
	done, err := app.FindFirstRecordByFilter("states",
		"workspace = {:ws} && group = 'completed'", dbx.Params{"ws": ws.Id})
	if err != nil {
		return nil, fmt.Errorf("this workspace has no completed state — a lead defines one first")
	}
	was := completedState(app, th.GetString("state"))
	th.Set("state", done.Id)
	setActor(th, auth)
	if err := app.Save(th); err != nil {
		return nil, err
	}
	if !was {
		actor := ""
		if isPersonAuth(auth) {
			actor = auth.Id
		}
		record(app, ws.Id, "thread", th.Id, EvThreadCompleted, actor,
			map[string]any{"name": th.GetString("name")})
	}
	return th, nil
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

// ---- the rest of the surface, for the other door -------------------------
//
// Everything below exists because the MCP grew a hole: an agent could write a
// thread's document and nothing else. It could not say what the work is FOR,
// when it is due, who is accountable for the bubble around it, or read what has
// already happened to it — so it worked blind and asked a person for everything
// that was not text.
//
// These are plain functions like the ones above, and the rule is the same one:
// the caller's own permissions, checked here, because `app.Save` does not know
// about collection rules. Each one states which rule it is mirroring.

// IsGlobalLead is isGlobalLead for other packages (Grill Me: the AI key is set
// by the global lead).
func IsGlobalLead(auth *core.Record) bool { return isGlobalLead(auth) }

// isGlobalLead is the department head — the role that sees every workspace and
// owns the strategic layer.
func isGlobalLead(auth *core.Record) bool {
	return isPersonAuth(auth) && auth.GetString("role") == "lead"
}

// CreateBubble makes one. Mirrors `bubbles.CreateRule` — any member.
func CreateBubble(app core.App, auth *core.Record, ws *core.Record, name, outcome string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a bubble needs a name")
	}
	col, err := app.FindCollectionByNameOrId("bubbles")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("workspace", ws.Id)
	r.Set("name", name)
	r.Set("outcome", strings.TrimSpace(outcome))
	if err := app.Save(r); err != nil {
		return nil, err
	}
	// Creating a bubble is not evidence: an empty grouping has produced
	// nothing. The threads inside it are what warm it.
	return r, nil
}

// BubbleEdit is what may be said about a bubble from outside.
//
// Pointers, so "not mentioned" and "set to empty" are different requests:
// clearing an outcome and leaving it alone are not the same statement.
type BubbleEdit struct {
	Name      *string   `json:"name,omitempty"`
	Outcome   *string   `json:"outcome,omitempty"`
	Owners    *[]string `json:"owners,omitempty" jsonschema:"user ids; empty means nobody is accountable"`
	Closure   *string   `json:"closure,omitempty" jsonschema:"how it ended, in your words"`
	Closed    *bool     `json:"closed,omitempty" jsonschema:"true closes it, false reopens it"`
	Objective *string   `json:"objective,omitempty" jsonschema:"what this work is FOR; empty unfiles it"`
	Impact    *string   `json:"impact,omitempty" jsonschema:"high, mid or low"`
	Urgency   *string   `json:"urgency,omitempty" jsonschema:"high, mid or low"`
	Due       *string   `json:"due,omitempty" jsonschema:"a day, 2026-09-15 — when this body of work has to be done; empty clears it"`
}

// SetBubble edits one. Mirrors `bubbles.UpdateRule` — any member.
func SetBubble(app core.App, auth *core.Record, id string, in BubbleEdit) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	b, err := app.FindRecordById("bubbles", id)
	if err != nil {
		return nil, ErrDenied
	}
	if _, _, err := WorkspaceFor(app, auth, b.GetString("workspace")); err != nil {
		return nil, err
	}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return nil, fmt.Errorf("a bubble needs a name")
		}
		b.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.Outcome != nil {
		b.Set("outcome", *in.Outcome)
	}
	if in.Owners != nil {
		owners, err := activePeople(app, *in.Owners)
		if err != nil {
			return nil, err
		}
		if _, err := joinAssigned(app, auth, owners, b.GetString("workspace")); err != nil {
			return nil, err
		}
		*in.Owners = owners
		b.Set("owners", *in.Owners)
	}
	if in.Closure != nil {
		b.Set("closure", *in.Closure)
	}
	if in.Objective != nil {
		if *in.Objective != "" {
			obj, err := app.FindRecordById("objectives", *in.Objective)
			if err != nil {
				return nil, fmt.Errorf("no objective %q", *in.Objective)
			}
			if obj.GetString("team") != teamOfWorkspace(app, b.GetString("workspace")) {
				return nil, i18n.Errorf("a module hangs from an objective of its project's team")
			}
		}
		// An objective belongs to the DEPARTMENT, so a bubble of any project
		// can hang from any of them. That is the strategic layer, not a leak:
		// what makes it worthwhile is that it crosses projects.
		b.Set("objective", *in.Objective)
	}
	for field, v := range map[string]*string{"impact": in.Impact, "urgency": in.Urgency} {
		if v == nil {
			continue
		}
		if *v != "" && *v != "high" && *v != "mid" && *v != "low" {
			return nil, fmt.Errorf("%s is high, mid or low — not %q", field, *v)
		}
		b.Set(field, *v)
	}
	if in.Due != nil {
		day, err := dueDay(*in.Due)
		if err != nil {
			return nil, err
		}
		b.Set("due_date", day)
	}
	if in.Closed != nil {
		if *in.Closed {
			b.Set("closed_at", time.Now().UTC())
		} else {
			// Reopening clears the sentence too: it described an ending that no
			// longer holds.
			b.Set("closed_at", "")
			b.Set("closure", "")
		}
	}
	if err := app.Save(b); err != nil {
		return nil, err
	}
	return b, nil
}

// ThreadEdit is what may be said about a thread that is not its document.
//
// No objective, no priority, no date: all three moved up to the bubble. An
// objective says what a body of work is for, and the body of work is the
// bubble; priority and deadline are decided by whoever orchestrates, not by
// whoever executes. What remains here is execution: what it is called and
// which bubble it belongs to.
type ThreadEdit struct {
	Name     *string `json:"name,omitempty" jsonschema:"renaming moves its file, and git follows"`
	Bubble   *string `json:"bubble,omitempty" jsonschema:"a bubble id in the same workspace; empty takes it out"`
	Priority *string `json:"priority,omitempty" jsonschema:"P1, P2, P3 or P4 — this piece's own priority, separate from its bubble's; empty clears it. Only the global lead sets it"`
	// The rest that is not the document: who carries it, by when, in which
	// state and with which labels (by name; missing ones are created).
	Assignees *[]string
	Due       *string
	State     *string
	Labels    *[]string
}

var dayOnly = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// dueDay: a day as a date field stores it, or empty to clear it. A day and not
// an instant: «by the 30th» has no time, and with a time it would change day
// depending on the viewer's zone.
func dueDay(in string) (string, error) {
	day := strings.TrimSpace(in)
	if day == "" {
		return "", nil
	}
	if !dayOnly.MatchString(day) {
		return "", fmt.Errorf("a due date is a day: 2026-09-15, not %q", day)
	}
	return day + " 00:00:00.000Z", nil
}

// SetThread edits the record around the document. Mirrors `threads.UpdateRule`
// — any member of its workspace.
//
// The thread's priority is here, and only the global lead sets it: it is this
// piece's own, stored and separate from its bubble's (that one is derived from
// the map).
func SetThread(app core.App, auth *core.Record, id string, in ThreadEdit) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	th, ws, _, err := ThreadFor(app, auth, id)
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return nil, fmt.Errorf("a thread needs a name")
		}
		th.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.Bubble != nil {
		if *in.Bubble != "" {
			b, err := app.FindRecordById("bubbles", *in.Bubble)
			if err != nil || b.GetString("workspace") != ws.Id {
				return nil, fmt.Errorf("bubble %q is not in this workspace", *in.Bubble)
			}
		}
		th.Set("bubble", *in.Bubble)
	}
	if in.Priority != nil {
		if !LeadsTeam(app, auth, ws.GetString("team")) {
			return nil, fmt.Errorf("only a lead of the project's team sets a thread's priority")
		}
		p := strings.ToUpper(strings.TrimSpace(*in.Priority))
		switch p {
		case "", "P1", "P2", "P3", "P4":
		default:
			return nil, fmt.Errorf("a priority is P1, P2, P3 or P4, not %q", *in.Priority)
		}
		th.Set("priority", p)
	}
	completed, err := setThreadMore(app, auth, th, ws, in)
	if err != nil {
		return nil, err
	}
	// Renaming moves the file: the hook on the record request does it for the
	// web, and this door goes through the same app, so it happens here too.
	if err := app.Save(th); err != nil {
		return nil, err
	}
	// Reaching a completed state IS finishing, through whichever door: the
	// hook that records it hangs off the web request, so here it is recorded
	// by hand, as in CompleteThread.
	if completed {
		record(app, ws.Id, "thread", th.Id, EvThreadCompleted, auth.Id, map[string]any{"name": th.GetString("name")})
	}
	return th, nil
}

// Plan is the department's strategic layer, as one answer: what the work is for,
// and what has been captured and not yet decided about.
type Plan struct {
	Objectives []PlanObjective `json:"objectives"`
	Inbox      []PlanNote      `json:"inbox"`
}

type PlanObjective struct {
	ID      string `json:"id"`
	Team    string `json:"team"`
	TeamNm  string `json:"team_name"`
	Name    string `json:"name"`
	Outcome string `json:"outcome,omitempty"`
	Due     string `json:"due_date,omitempty"`
	Bubbles int    `json:"bubbles"`
}

type PlanNote struct {
	ID     string `json:"id"`
	Note   string `json:"note"`
	Thread string `json:"thread,omitempty"`
	When   string `json:"captured_at"`
}

// ReadPlan mirrors the rules the collections carry: the objectives are the
// global lead's to read, and a note is read by whoever captured it or by the
// person whose job triaging is.
func ReadPlan(app core.App, auth *core.Record) (Plan, error) {
	if auth == nil {
		return Plan{}, ErrDenied
	}
	out := Plan{Objectives: []PlanObjective{}, Inbox: []PlanNote{}}
	// Each team's objectives are read by its leads.
	led := map[string]string{}
	if IsSuperuser(auth) {
		ts, _ := app.FindAllRecords("teams")
		for _, t := range ts {
			led[t.Id] = t.GetString("name")
		}
	} else if ts, err := TeamsOf(app, auth); err == nil {
		for _, t := range ts {
			if t.Role == "lead" {
				led[t.ID] = t.Name
			}
		}
	}
	rows, err := app.FindRecordsByFilter("objectives", "", "position,created", 0, 0)
	if err != nil {
		return Plan{}, err
	}
	for _, o := range rows {
		name, ok := led[o.GetString("team")]
		if !ok {
			continue
		}
		var n int
		// Bubbles, not threads: an objective is served by bodies of work.
		_ = app.DB().NewQuery("SELECT COUNT(*) FROM bubbles WHERE objective = {:o}").
			Bind(dbx.Params{"o": o.Id}).Row(&n)
		out.Objectives = append(out.Objectives, PlanObjective{
			ID: o.Id, Team: o.GetString("team"), TeamNm: name, Name: o.GetString("name"), Outcome: o.GetString("outcome"),
			Due: o.GetDateTime("due_date").String(), Bubbles: n,
		})
	}
	notes, err := app.FindAllRecords("inbox_items")
	if err != nil {
		return Plan{}, err
	}
	for _, n := range notes {
		if _, ok := led[n.GetString("team")]; !ok && n.GetString("captured_by") != auth.Id {
			continue
		}
		out.Inbox = append(out.Inbox, PlanNote{
			ID: n.Id, Note: n.GetString("note"), Thread: n.GetString("thread"),
			When: n.GetDateTime("created").String(),
		})
	}
	return out, nil
}

// Capture puts a note in the department's inbox. Mirrors
// `inbox_items.CreateRule` — anybody signed in — and stamps the author like a
// comment: nobody captures as somebody else.
//
// Capturing is NOT evidence. A note has no outcome and no output; the thread it
// becomes is what warms anything.
func Capture(app core.App, auth *core.Record, team, note string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, fmt.Errorf("a note needs something in it")
	}
	teamID, err := ResolveTeam(app, auth, team)
	if err != nil {
		return nil, err
	}
	if !InTeam(app, auth, teamID) {
		return nil, i18n.Errorf("an idea goes to the inbox of a team you are part of")
	}
	col, err := app.FindCollectionByNameOrId("inbox_items")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("note", note)
	r.Set("captured_by", auth.Id)
	r.Set("team", teamID)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return r, nil
}

// SetObjective creates or edits one. Mirrors `objectives`: a lead of the
// objective's team shapes it.
func SetObjective(app core.App, auth *core.Record, id, team, name, outcome, due string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	var r *core.Record
	if id != "" {
		found, err := app.FindRecordById("objectives", id)
		if err != nil || !LeadsTeam(app, auth, found.GetString("team")) {
			return nil, ErrDenied
		}
		r = found
	} else {
		col, err := app.FindCollectionByNameOrId("objectives")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		t, err := ResolveTeam(app, auth, team)
		if err != nil {
			return nil, err
		}
		// Objectives belong to a team, and a lead of the team shapes them.
		if !LeadsTeam(app, auth, t) {
			return nil, ErrDenied
		}
		r.Set("team", t)
	}
	if name != "" {
		r.Set("name", strings.TrimSpace(name))
	}
	if r.GetString("name") == "" {
		return nil, fmt.Errorf("an objective needs a name")
	}
	if outcome != "" {
		r.Set("outcome", outcome)
	}
	if due != "" {
		if !dayOnly.MatchString(due) {
			return nil, fmt.Errorf("a date is a day: 2026-09-15, not %q", due)
		}
		r.Set("due_date", due+" 00:00:00.000Z")
	}
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return r, nil
}

// Moment is one thing that happened to a thread.
type Moment struct {
	Kind  string `json:"kind"`
	At    string `json:"at"`
	Actor string `json:"actor,omitempty"`
	Meta  string `json:"meta,omitempty"`
}

// Timeline is what a thread's log adds up to, newest first.
//
// This is the read that keeps an agent from repeating work: heat says a thread
// is warm, and the timeline says WHAT made it warm and when.
func Timeline(app core.App, auth *core.Record, threadID string, limit int) ([]Moment, error) {
	th, _, _, err := ThreadFor(app, auth, threadID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := app.FindRecordsByFilter("events", "target = {:t}", "-at", limit, 0,
		dbx.Params{"t": th.Id})
	if err != nil {
		return nil, err
	}
	out := make([]Moment, 0, len(rows))
	for _, e := range rows {
		out = append(out, Moment{
			Kind: e.GetString("kind"), At: e.GetDateTime("at").String(),
			Actor: e.GetString("actor"), Meta: e.GetString("meta"),
		})
	}
	return out, nil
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
	if err := t.Remove(repo, doc, actorLabel(auth), "delete: "+doc); err != nil {
		return err
	}
	indexOwner(app, t, ws, repo, doc)
	return nil
}

// CreateWorkspace founds one, with everything founding means.
//
// This is the operation that most obviously cannot be "save a record": the web
// door does three more things in hooks — stamp `repo_path` from the slug, write
// the founding membership so the creator is its lead, and seed the workflow so
// a thread has somewhere to be. Those hooks are on the REQUEST, and this door
// does not go through one, so it would have produced a workspace with no
// repository, no members and no states: visible to nobody, and unable to hold
// work. All of it in one transaction, because a half-founded workspace is worse
// than a refused one.
func CreateWorkspace(app core.App, auth *core.Record, name, slug, team string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	team, err := ResolveTeam(app, auth, team)
	if err != nil {
		return nil, err
	}
	if !InTeam(app, auth, team) {
		return nil, i18n.Errorf("a project is born in a team you are part of")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a workspace needs a name")
	}
	// The slug is its address on disk and in every URL, so it is derived from
	// the name when one is not given — and never derived again afterwards.
	slug = slugify(strings.TrimSpace(slug))
	if slug == "" {
		slug = slugify(name)
	}
	if slug == "" {
		return nil, fmt.Errorf("that name leaves no slug — give one: letters, digits and dashes")
	}

	col, err := app.FindCollectionByNameOrId("workspaces")
	if err != nil {
		return nil, err
	}
	ws := core.NewRecord(col)
	ws.Set("name", name)
	ws.Set("slug", slug)
	ws.Set("repo_path", slug)
	ws.Set("team", team)

	err = app.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(ws); err != nil {
			return err
		}
		memberships, err := tx.FindCollectionByNameOrId("memberships")
		if err != nil {
			return err
		}
		m := core.NewRecord(memberships)
		m.Set("workspace", ws.Id)
		m.Set("user", auth.Id)
		m.Set("role", "lead")
		if err := tx.Save(m); err != nil {
			return err
		}
		return foundingStates(tx, ws.Id)
	})
	if err != nil {
		return nil, err
	}
	return ws, nil
}

// Said is one comment, as anybody reads it.
type Said struct {
	ID     string `json:"id"`
	Author string `json:"author,omitempty"`
	Body   string `json:"body"`
	At     string `json:"at"`
}

// Comments returns what has been said on a thread, oldest first: a conversation
// is read downwards, and the last line is the one you were waiting for.
func Comments(app core.App, auth *core.Record, threadID string) ([]Said, error) {
	th, _, _, err := ThreadFor(app, auth, threadID)
	if err != nil {
		return nil, err
	}
	rows, err := app.FindRecordsByFilter("comments", "thread = {:t}", "created", 500, 0,
		dbx.Params{"t": th.Id})
	if err != nil {
		return nil, err
	}
	out := make([]Said, 0, len(rows))
	for _, c := range rows {
		out = append(out, Said{
			ID: c.Id, Author: c.GetString("author"), Body: c.GetString("body"),
			At: c.GetDateTime("created").String(),
		})
	}
	return out, nil
}

// Comment says something on a thread. Mirrors `comments.CreateRule` — any
// member of its workspace — and stamps the author, so nobody signs as somebody
// else.
//
// A comment is PULSE, never heat: the event it records keeps a thread out of the
// grave and never wakes it. That distinction is the whole reason an agent may
// comment freely: saying "I looked and found nothing" costs the model nothing,
// while pretending it produced evidence would corrupt the one number this system
// has.
func Comment(app core.App, auth *core.Record, threadID, body string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	th, _, _, err := ThreadFor(app, auth, threadID)
	if err != nil {
		return nil, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, fmt.Errorf("a comment needs something in it")
	}
	col, err := app.FindCollectionByNameOrId("comments")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("thread", th.Id)
	r.Set("author", auth.Id)
	r.Set("body", body)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	// The web door records this from a hook on the create; this door does not go
	// through one, and a comment nobody recorded is a pulse the board cannot see.
	record(app, th.GetString("workspace"), "thread", th.Id, EvComment, auth.Id, nil)
	return r, nil
}

// ---- what is only read through this door -----------------------------------

// Repo is where a workspace's code lives, as an agent needs to hear it.
type Repo struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Name string `json:"name,omitempty"`
}

// Repos lists the repositories linked to a workspace.
//
// Linking or removing one is a lead's job (`RepoLink`, `RepoUnlink`): a wrong
// URL sends people to the wrong code without anything failing.
//
// The boundary is already settled by the caller: `WorkspaceFor` refused if the
// caller cannot see this workspace, and everybody who can see it can see these.
func Repos(app core.App, ws *core.Record) ([]Repo, error) {
	rows, err := app.FindAllRecords("workspace_repos", dbx.HashExp{"workspace": ws.Id})
	if err != nil {
		return nil, err
	}
	out := []Repo{}
	for _, r := range rows {
		out = append(out, Repo{ID: r.Id, URL: r.GetString("url"), Name: r.GetString("name")})
	}
	return out, nil
}

// InvThing is one thing in the inventory: a VPS, a domain, a contracted service.
//
// `Vault` is a LINK and never a secret — that is the rule the whole inventory is
// built on, and it is repeated here because this door is the one where somebody
// would be tempted to answer "what's the password?".
type InvThing struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	GroupID  string `json:"group_id"`
	Provider string `json:"provider,omitempty"`
	URL      string `json:"url,omitempty"`
	Vault    string `json:"vault,omitempty"`
	Cost     string `json:"cost,omitempty"`
	Renews   string `json:"renews_at,omitempty"`
	Note     string `json:"note,omitempty"`
}

// Inventory reads the department's inventory, mirroring the rule the collections
// carry: the global lead, or whoever was ASSIGNED a row of `inventory_access`.
//
// Writing it is the global lead's (`InvItemSave`, `InvGroupSave`); who sees it
// (`inventory_access`) is administration and assigned by hand in the app.
func Inventory(app core.App, auth *core.Record) ([]InvThing, error) {
	if !SeesInventory(app, auth) {
		return nil, ErrDenied
	}
	groups, err := app.FindAllRecords("inventory_groups")
	if err != nil {
		return nil, err
	}
	named := map[string]string{}
	for _, g := range groups {
		named[g.Id] = g.GetString("name")
	}
	rows, err := app.FindAllRecords("inventory_items")
	if err != nil {
		return nil, err
	}
	out := []InvThing{}
	for _, i := range rows {
		renews := ""
		if at := i.GetDateTime("renews_at"); !at.IsZero() {
			renews = at.String()[:10]
		}
		out = append(out, InvThing{
			ID: i.Id, Name: i.GetString("name"), Group: named[i.GetString("group")], GroupID: i.GetString("group"),
			Provider: i.GetString("provider"), URL: i.GetString("url"),
			Vault: i.GetString("vault"), Cost: i.GetString("cost"),
			Renews: renews, Note: i.GetString("notes"),
		})
	}
	return out, nil
}

// SeesInventory answers the same question `inventory_groups.ListRule` answers:
// the global lead, or one row of `inventory_access` with your name on it.
func SeesInventory(app core.App, auth *core.Record) bool {
	if !isPersonAuth(auth) {
		return false
	}
	if isGlobalLead(auth) {
		return true
	}
	rows, err := app.FindAllRecords("inventory_access", dbx.HashExp{"user": auth.Id})
	return err == nil && len(rows) > 0
}
