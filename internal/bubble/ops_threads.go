package bubble

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/fury"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// CreateThread makes a thread and stamps everything the server owns: its number,
// its document path, its creator as assignee (a caller that knows better sets
// the assignees after), and the evidence that defining a piece of work is
// production.
func CreateThread(app core.App, auth *core.Record, ws *core.Record,
	name, bubbleRef string) (*core.Record, error) {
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
	bubbleID, err := resolveBubble(app, ws.Id, bubbleRef)
	if err != nil {
		return nil, err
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
	ownedByCreator(r, auth)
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
	creatorSaw(app, auth, r)
	return r, nil
}

// resolveBubble turns what a caller said about a thread's bubble into its id:
// a bubble id in the workspace, or the name of an open bubble there (trimmed,
// any case). Empty is no bubble. An id wins over a name; a closed bubble is
// reached only by its id.
func resolveBubble(app core.App, wsID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", nil
	}
	if b, err := app.FindRecordById("bubbles", ref); err == nil {
		if b.GetString("workspace") != wsID {
			return "", Invalid(i18n.Errorf("bubble %q is not in this workspace", ref))
		}
		return b.Id, nil
	}
	open, err := app.FindRecordsByFilter("bubbles", "workspace = {:ws} && closed_at = ''", "", 0, 0,
		dbx.Params{"ws": wsID})
	if err != nil {
		return "", err
	}
	found := ""
	for _, b := range open {
		if !strings.EqualFold(strings.TrimSpace(b.GetString("name")), ref) {
			continue
		}
		if found != "" {
			return "", Invalid(i18n.Errorf("more than one open bubble is called %q in this project: use its id", ref))
		}
		found = b.Id
	}
	if found == "" {
		return "", NotFound(i18n.Errorf("no open bubble %q in this project", ref))
	}
	return found, nil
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

// ThreadEdit is what may be said about a thread that is not its document.
//
// No objective, no priority, no date: all three moved up to the bubble. An
// objective says what a body of work is for, and the body of work is the
// bubble; priority and deadline are decided by whoever orchestrates, not by
// whoever executes. What remains here is execution: what it is called and
// which bubble it belongs to.
type ThreadEdit struct {
	Name     *string `json:"name,omitempty" jsonschema:"renaming moves its file, and git follows"`
	Bubble   *string `json:"bubble,omitempty" jsonschema:"a bubble id in the same workspace, or the name of an open one; empty takes it out"`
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
		bubbleID, err := resolveBubble(app, ws.Id, *in.Bubble)
		if err != nil {
			return nil, err
		}
		th.Set("bubble", bubbleID)
	}
	if in.Priority != nil {
		if err := Act(app, auth).On(ws.GetString("team")).Lead(i18n.Errorf("only a lead of the project's team sets a thread's priority")).Err(); err != nil {
			return nil, err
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

// ThreadInfo is a thread's record card: everything that is not its document.
type ThreadInfo struct {
	ID        string      `json:"id"`
	Seq       int         `json:"seq"`
	Name      string      `json:"name"`
	Project   string      `json:"project"`
	Team      TeamRef     `json:"team"`
	Bubble    string      `json:"bubble,omitempty"`
	BubbleNm  string      `json:"bubble_name,omitempty"`
	State     string      `json:"state"`
	Group     string      `json:"state_group"`
	States    []StateView `json:"states"`
	Assignees []Person    `json:"assignees"`
	Labels    []string    `json:"labels"`
	// The tags from its document's frontmatter: changed by editing it.
	Tags      []string       `json:"tags"`
	Due       string         `json:"due_date,omitempty"`
	Priority  string         `json:"priority,omitempty"`
	Sequence  int            `json:"sequence,omitempty"`
	Relations []RelationView `json:"relations"`
	Evidence  []Evidence     `json:"evidence"`
	DocPath   string         `json:"doc_path"`
	Pinned    bool           `json:"pinned"`
	// The AI fury, if it is on and some rule fired (fury.go).
	Fury *fury.Verdict `json:"fury,omitempty"`
}

// StateView is a possible state of the project; `group` says what it means
// (backlog, unstarted, started, completed, cancelled).
type StateView struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}

type RelationView struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Thread string `json:"thread"`
	Name   string `json:"name"`
}

type Evidence struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// ThreadGet builds the record card of a thread the person reaches.
func ThreadGet(app core.App, auth *core.Record, id string) (ThreadInfo, error) {
	th, ws, _, err := ThreadFor(app, auth, id)
	if err != nil {
		return ThreadInfo{}, err
	}
	v := ThreadInfo{
		ID: th.Id, Seq: th.GetInt("seq"), Name: th.GetString("name"), Project: ws.GetString("slug"),
		Team:   TeamRefOf(app, ws.GetString("team")),
		Bubble: th.GetString("bubble"), Priority: th.GetString("priority"), Sequence: th.GetInt("sequence"),
		DocPath: th.GetString("doc_path"), Assignees: peopleNamed(app, th.GetStringSlice("assignees")),
		Labels: []string{}, Tags: append([]string{}, threadTags(th)...), Relations: []RelationView{}, Evidence: []Evidence{}, States: []StateView{},
	}
	if b, err := app.FindRecordById("bubbles", v.Bubble); err == nil {
		v.BubbleNm = b.GetString("name")
	}
	if st, err := app.FindRecordById("states", th.GetString("state")); err == nil {
		v.State, v.Group = st.GetString("name"), st.GetString("group")
	}
	if states, err := app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0, dbx.Params{"ws": ws.Id}); err == nil {
		for _, s := range states {
			v.States = append(v.States, StateView{Name: s.GetString("name"), Group: s.GetString("group")})
		}
	}
	for _, l := range th.GetStringSlice("labels") {
		if r, err := app.FindRecordById("labels", l); err == nil {
			v.Labels = append(v.Labels, r.GetString("name"))
		}
	}
	if d := th.GetDateTime("due_date"); !d.IsZero() {
		v.Due = d.String()[:10]
	}
	if rels, err := app.FindRecordsByFilter("thread_relations", "thread = {:t} || related = {:t}", "created", 0, 0, dbx.Params{"t": th.Id}); err == nil {
		for _, r := range rels {
			other, kind := r.GetString("related"), r.GetString("type")
			if other == th.Id {
				// The same row read from the other side.
				other = r.GetString("thread")
				switch kind {
				case "blocking":
					kind = "blocked_by"
				case "blocked_by":
					kind = "blocking"
				}
			}
			name := ""
			if o, err := app.FindRecordById("threads", other); err == nil {
				name = o.GetString("name")
			}
			v.Relations = append(v.Relations, RelationView{ID: r.Id, Type: kind, Thread: other, Name: name})
		}
	}
	if links, err := app.FindRecordsByFilter("thread_links", "thread = {:t}", "created", 0, 0, dbx.Params{"t": th.Id}); err == nil {
		for _, l := range links {
			v.Evidence = append(v.Evidence, Evidence{URL: l.GetString("url"), Title: l.GetString("title")})
		}
	}
	if _, value, err := prefsOf(app, auth); err == nil {
		for _, p := range pinIDs(value) {
			if p == th.Id {
				v.Pinned = true
			}
		}
	}
	v.Fury = ThreadFury(app, ws, th.Id)
	return v, nil
}

// setThreadMore applies what ThreadEdit brings besides name, module and
// priority. Mirrors `threads.UpdateRule`: any member.
func setThreadMore(app core.App, auth *core.Record, th, ws *core.Record, in ThreadEdit) (completed bool, err error) {
	if in.Assignees != nil {
		ids, err := activePeople(app, *in.Assignees)
		if err != nil {
			return false, err
		}
		if _, err := joinAssigned(app, auth, ids, ws.Id); err != nil {
			return false, err
		}
		th.Set("assignees", ids)
	}
	if in.Due != nil {
		d := strings.TrimSpace(*in.Due)
		if d == "" {
			th.Set("due_date", "")
		} else {
			if !dayOnly.MatchString(d) {
				return false, i18n.Errorf("a date is a day: 2026-09-15, not %q", d)
			}
			th.Set("due_date", d+" 00:00:00.000Z")
		}
	}
	if in.State != nil {
		want := strings.TrimSpace(*in.State)
		states, err := app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0, dbx.Params{"ws": ws.Id})
		if err != nil {
			return false, err
		}
		var hit *core.Record
		names := []string{}
		for _, s := range states {
			names = append(names, s.GetString("name"))
			if s.Id == want || strings.EqualFold(s.GetString("name"), want) {
				hit = s
			}
		}
		// A group works too (`review`, `started`, `committed`…): an agent should
		// not need to know what each workspace calls its states. The first
		// state of that group, by position.
		if hit == nil {
			group := strings.ToLower(want)
			if group == "committed" {
				group = "unstarted"
			}
			for _, s := range states {
				if s.GetString("group") == group {
					hit = s
					break
				}
			}
		}
		if hit == nil {
			return false, i18n.Errorf("the project has no state %q; it has: %s", want, strings.Join(names, ", "))
		}
		was := completedState(app, th.GetString("state"))
		th.Set("state", hit.Id)
		setActor(th, auth)
		completed = !was && hit.GetString("group") == "completed"
	}
	if in.Labels != nil {
		ids := []string{}
		for _, name := range *in.Labels {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			l, err := app.FindFirstRecordByFilter("labels", "workspace = {:ws} && name = {:n}", dbx.Params{"ws": ws.Id, "n": name})
			if err != nil {
				// Mirrors `labels.CreateRule`: any member creates a label.
				col, err := app.FindCollectionByNameOrId("labels")
				if err != nil {
					return false, err
				}
				l = core.NewRecord(col)
				l.Set("workspace", ws.Id)
				l.Set("name", name)
				if err := app.Save(l); err != nil {
					return false, err
				}
			}
			ids = append(ids, l.Id)
		}
		th.Set("labels", ids)
	}
	return completed, nil
}

// ThreadRelate records a relation between two threads the person reaches.
// Mirrors `thread_relations.CreateRule`.
func ThreadRelate(app core.App, auth *core.Record, thread, related, kind string) (RelationView, error) {
	switch kind {
	case "relates_to", "duplicate", "blocking", "blocked_by":
	default:
		return RelationView{}, i18n.Errorf("a relation is relates_to, duplicate, blocking or blocked_by, not %q", kind)
	}
	if thread == related {
		return RelationView{}, i18n.Errorf("a thread is not related to itself")
	}
	if _, _, _, err := ThreadFor(app, auth, thread); err != nil {
		return RelationView{}, err
	}
	other, _, _, err := ThreadFor(app, auth, related)
	if err != nil {
		return RelationView{}, err
	}
	if dup, err := app.FindFirstRecordByFilter("thread_relations",
		"(thread = {:a} && related = {:b}) || (thread = {:b} && related = {:a})", dbx.Params{"a": thread, "b": related}); err == nil {
		return RelationView{}, i18n.Errorf("those two threads are already related (%s, id %s); remove it first to change it", dup.GetString("type"), dup.Id)
	}
	col, err := app.FindCollectionByNameOrId("thread_relations")
	if err != nil {
		return RelationView{}, err
	}
	r := core.NewRecord(col)
	r.Set("thread", thread)
	r.Set("related", related)
	r.Set("type", kind)
	if err := app.Save(r); err != nil {
		return RelationView{}, err
	}
	return RelationView{ID: r.Id, Type: kind, Thread: related, Name: other.GetString("name")}, nil
}

// ThreadUnrelate removes a relation. Mirrors `thread_relations.DeleteRule`.
func ThreadUnrelate(app core.App, auth *core.Record, id string) error {
	r, err := app.FindRecordById("thread_relations", id)
	if err != nil {
		return ErrDenied
	}
	if _, _, _, err := ThreadFor(app, auth, r.GetString("thread")); err != nil {
		return err
	}
	return app.Delete(r)
}
