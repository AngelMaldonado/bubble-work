// Package report is a person's Report: their account of a day of work,
// drafted at their checkout by an AI on their own machine (`bw collect` reads
// git, the AI sessions and their thread copies; the raw sources never leave
// it), and confirmed by them; or directly published by their /collect run.
//
// A Report is an INPUT, like a document: what the person says they did. The
// AI's draft is kept apart from what the person chose, and what publishing
// applied because nobody answered in time is marked `by_expiry`. Nothing in a
// Report is heat: publishing applies the chosen changes through the normal
// operations (a thread's document, its state, a new thread, the Dump), and
// those warm as they always do. This package is the only writer of `reports`.
//
// Readers: the person and their team leads. A scoped /collect Report is read
// only by leads of its project's team. The Watcher reads published ones.
package report

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Draft is what an AI drafts from one machine's sources.
type Draft struct {
	Summary   string     `json:"summary"`
	Items     []Item     `json:"items"`
	Questions []Question `json:"questions"`
	// A TL;DR per project the items touch.
	Projects []TLDR `json:"projects,omitempty"`
}

// TLDR is the gist of a day's work in one project, as the draft writes it.
type TLDR struct {
	Project string `json:"project"`
	Text    string `json:"tldr"`
}

// Project is one project of a Report as its page groups it: its TL;DR, if
// the draft wrote one.
type Project struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	TLDR string `json:"tldr,omitempty"`
}

// Item is one thing that changed.
type Item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// work, decision or blocker
	Kind string `json:"kind"`
	What string `json:"what"`
	// thread (by id), new-thread, dump or unmatched (Report only)
	Destination string `json:"destination"`
	Thread      string `json:"thread,omitempty"`
	// for a new thread: its name, and the bubble (id) or project (slug) it goes in
	NewThreadName   string   `json:"new_thread_name,omitempty"`
	NewThreadBubble string   `json:"new_thread_bubble,omitempty"`
	Project         string   `json:"project,omitempty"`
	Proposed        Proposed `json:"proposed"`
	Sources         []string `json:"sources,omitempty"`
	Confidence      string   `json:"confidence,omitempty"`
	// Why it cannot be published as drafted (a thread the person does not see).
	Problem string `json:"problem,omitempty"`
}

// Proposed is what publishing the item writes.
type Proposed struct {
	Logbook string   `json:"logbook"`
	Ticks   []string `json:"ticks,omitempty"`
	// a state group or name: started, review, completed
	State    string   `json:"state,omitempty"`
	Evidence []string `json:"evidence,omitempty"`
}

// Question is asked where the AI is unsure and the answer changes what is
// published. Each choice says, in `patch`, exactly what it changes: publishing
// is deterministic and needs no AI.
type Question struct {
	ID             string   `json:"id"`
	Text           string   `json:"text"`
	Why            string   `json:"why,omitempty"`
	Choices        []Choice `json:"choices"`
	Recommendation string   `json:"recommendation"`
	Required       bool     `json:"required"`
	DependsOn      []string `json:"depends_on,omitempty"`
}

// Choice is one answer and what it does to the items.
type Choice struct {
	ID     string      `json:"id"`
	Label  string      `json:"label"`
	Effect string      `json:"effect,omitempty"`
	Patch  []ItemPatch `json:"patch,omitempty"`
}

// ItemPatch overrides an item's fields when its choice is taken.
type ItemPatch struct {
	Item    string    `json:"item"`
	Include *bool     `json:"include,omitempty"`
	Thread  *string   `json:"thread,omitempty"`
	Logbook *string   `json:"logbook,omitempty"`
	Ticks   *[]string `json:"ticks,omitempty"`
	State   *string   `json:"state,omitempty"`
}

// Part is one machine's collect.
type Part struct {
	Host      string   `json:"host"`
	At        string   `json:"at"`
	Project   string   `json:"project,omitempty"` // project id for a scoped /collect Report
	DraftedBy string   `json:"drafted_by,omitempty"`
	Sources   []string `json:"sources,omitempty"`
}

// Outcome is what publishing did with one item.
type Outcome struct {
	Item    string   `json:"item"`
	OK      bool     `json:"ok"`
	Skipped bool     `json:"skipped,omitempty"`
	Thread  string   `json:"thread,omitempty"` // project#seq
	Ticked  []string `json:"ticked,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// View is a Report as its readers get it.
type View struct {
	ID          string            `json:"id"`
	Person      string            `json:"person"`
	PersonName  string            `json:"person_name"`
	Day         string            `json:"day"`
	Status      string            `json:"status"`
	CheckoutAt  string            `json:"checkout_at,omitempty"`
	ExpiresAt   string            `json:"expires_at,omitempty"`
	PublishedAt string            `json:"published_at,omitempty"`
	ByExpiry    bool              `json:"by_expiry,omitempty"`
	Summary     string            `json:"summary"`
	Items       []Item            `json:"items"`
	Questions   []Question        `json:"questions"`
	Answers     map[string]string `json:"answers"`
	// Questions answered in the person's own words instead of a choice.
	Own     map[string]string `json:"own_answers"`
	Parts   []Part            `json:"parts"`
	Outcome []Outcome         `json:"outcome,omitempty"`
	// required questions still unanswered
	Missing []string `json:"missing_required"`
	Mine    bool     `json:"mine"`
	// The projects the reader sees that the Report touches, and the project
	// (slug) of each thread and bubble its items and choices name; for a
	// scoped /collect Report, its project. The page groups items by these.
	Projects []Project         `json:"projects"`
	Homes    map[string]string `json:"homes"`
	Scope    string            `json:"scope,omitempty"`
}

var repoTree *tree.Tree

// Register keeps the repository tree (publishing writes documents) and starts
// the expiry job. The operations are declared in init (ops.go).
func Register(app core.App, t *tree.Tree) {
	repoTree = t
	app.Cron().MustAdd("bubbleReportsExpire", "* * * * *", func() {
		if n := ExpireDue(app, time.Now()); n > 0 {
			app.Logger().Info("reports published by expiry", "count", n)
		}
	})
}

// ---- storage ------------------------------------------------------------------

type stored struct {
	rec       *core.Record
	items     []Item
	questions []Question
	answers   map[string]string
	own       map[string]string
	parts     []Part
	outcome   []Outcome
	tldrs     []TLDR
}

func decode(rec *core.Record) *stored {
	s := &stored{rec: rec, answers: map[string]string{}, own: map[string]string{}}
	_ = json.Unmarshal([]byte(rec.GetString("items")), &s.items)
	_ = json.Unmarshal([]byte(rec.GetString("questions")), &s.questions)
	_ = json.Unmarshal([]byte(rec.GetString("answers")), &s.answers)
	_ = json.Unmarshal([]byte(rec.GetString("own_answers")), &s.own)
	if s.own == nil {
		s.own = map[string]string{}
	}
	_ = json.Unmarshal([]byte(rec.GetString("parts")), &s.parts)
	_ = json.Unmarshal([]byte(rec.GetString("outcome")), &s.outcome)
	_ = json.Unmarshal([]byte(rec.GetString("tldrs")), &s.tldrs)
	if s.answers == nil {
		s.answers = map[string]string{}
	}
	return s
}

func (s *stored) save(app core.App) error {
	s.rec.Set("items", s.items)
	s.rec.Set("questions", s.questions)
	s.rec.Set("answers", s.answers)
	s.rec.Set("own_answers", s.own)
	s.rec.Set("parts", s.parts)
	s.rec.Set("outcome", s.outcome)
	s.rec.Set("tldrs", s.tldrs)
	if s.rec.GetString("status") != "published" {
		status := "ready"
		if len(s.missing()) > 0 {
			status = "waiting"
		}
		s.rec.Set("status", status)
	}
	return app.Save(s.rec)
}

// missing is the required questions with no answer yet.
func (s *stored) missing() []string {
	out := []string{}
	for _, q := range s.questions {
		if q.Required && s.answers[q.ID] == "" && s.own[q.ID] == "" {
			out = append(out, q.ID)
		}
	}
	return out
}

func (s *stored) view(app core.App, auth *core.Record) View {
	r := s.rec
	v := View{ID: r.Id, Person: r.GetString("person"), Day: r.GetString("day"), Status: r.GetString("status"),
		CheckoutAt: r.GetString("checkout_at"), ExpiresAt: r.GetString("expires_at"), PublishedAt: r.GetString("published_at"),
		ByExpiry: r.GetBool("by_expiry"), Summary: r.GetString("summary"), Items: s.items, Questions: s.questions,
		Answers: s.answers, Own: s.own, Parts: s.parts, Outcome: s.outcome, Missing: s.missing(), Mine: auth != nil && auth.Id == r.GetString("person")}
	if v.Items == nil {
		v.Items = []Item{}
	}
	if v.Questions == nil {
		v.Questions = []Question{}
	}
	if v.Parts == nil {
		v.Parts = []Part{}
	}
	if u, err := app.FindRecordById("users", v.Person); err == nil {
		v.PersonName = bubble.PersonName(u)
	}
	s.place(app, auth, &v)
	return v
}

// place says where the Report's work sits: the project of each thread and
// bubble its items and choices name, and each project's TL;DR, as far as the
// reader sees them. Derived on every read, never stored.
func (s *stored) place(app core.App, auth *core.Record, v *View) {
	v.Homes, v.Projects = map[string]string{}, []Project{}
	names := map[string]string{}
	var order []string
	project := func(ref string) string {
		if ref == "" {
			return ""
		}
		ws, _, err := bubble.WorkspaceFor(app, auth, ref)
		if err != nil {
			return ""
		}
		slug := ws.GetString("slug")
		if _, ok := names[slug]; !ok {
			names[slug] = ws.GetString("name")
			order = append(order, slug)
		}
		return slug
	}
	thread := func(id string) {
		if id == "" || v.Homes[id] != "" {
			return
		}
		if th, err := app.FindRecordById("threads", id); err == nil {
			if slug := project(th.GetString("workspace")); slug != "" {
				v.Homes[id] = slug
			}
		}
	}
	if len(s.parts) == 1 {
		v.Scope = project(s.parts[0].Project)
	}
	for _, it := range s.items {
		thread(it.Thread)
		if b := it.NewThreadBubble; b != "" && v.Homes[b] == "" {
			if rec, err := app.FindRecordById("bubbles", b); err == nil {
				if slug := project(rec.GetString("workspace")); slug != "" {
					v.Homes[b] = slug
				}
			}
		}
		project(it.Project)
	}
	for _, q := range s.questions {
		for _, c := range q.Choices {
			for _, p := range c.Patch {
				if p.Thread != nil {
					thread(*p.Thread)
				}
			}
		}
	}
	tldr := map[string]string{}
	for _, t := range s.tldrs {
		if slug := project(t.Project); slug != "" {
			tldr[slug] = t.Text
		}
	}
	for _, slug := range order {
		v.Projects = append(v.Projects, Project{Slug: slug, Name: names[slug], TLDR: tldr[slug]})
	}
}

func findDay(app core.App, person, day string) (*core.Record, error) {
	return app.FindFirstRecordByFilter("reports", "person = {:p} && day = {:d}", dbx.Params{"p": person, "d": day})
}

// mayRead: the person, or a lead of a team the person is in.
func mayRead(app core.App, auth, rec *core.Record) bool {
	if auth == nil {
		return false
	}
	person := rec.GetString("person")
	if auth.Id == person || bubble.IsSuperuser(auth) {
		return true
	}
	if !bubble.IsPerson(auth) {
		return false
	}
	if team, scoped := ScopedTeam(app, rec); scoped {
		return bubble.LeadsTeam(app, auth, team)
	}
	rows, _ := app.FindRecordsByFilter("team_members", "user = {:u}", "", 0, 0, dbx.Params{"u": person})
	for _, m := range rows {
		if bubble.LeadsTeam(app, auth, m.GetString("team")) {
			return true
		}
	}
	return false
}

func load(app core.App, auth *core.Record, id string) (*stored, error) {
	rec, err := app.FindRecordById("reports", id)
	if err != nil || !mayRead(app, auth, rec) {
		return nil, bubble.NotFound(i18n.Errorf("there is no such Report"))
	}
	return decode(rec), nil
}

// own loads a Report its person is about to change.
func own(app core.App, auth *core.Record, id string) (*stored, error) {
	s, err := load(app, auth, id)
	if err != nil {
		return nil, err
	}
	if s.rec.GetString("person") != auth.Id {
		return nil, bubble.Forbidden(i18n.Errorf("only its person answers and publishes a Report"))
	}
	if s.rec.GetString("status") == "published" {
		return nil, bubble.Invalid(i18n.Errorf("this Report is already published"))
	}
	return s, nil
}

// ---- merging a part -----------------------------------------------------------

// merge adds one machine's draft: its ids are prefixed with the part's number
// so two machines never collide, and the summaries are joined.
func (s *stored) merge(d Draft, p Part, summary string) {
	n := len(s.parts) + 1
	pre := fmt.Sprintf("p%d-", n)
	ids := func(xs []string) []string {
		out := make([]string, len(xs))
		for i, x := range xs {
			out[i] = pre + x
		}
		return out
	}
	for _, it := range d.Items {
		it.ID = pre + it.ID
		s.items = append(s.items, it)
	}
	for _, q := range d.Questions {
		q.ID = pre + q.ID
		q.DependsOn = ids(q.DependsOn)
		for ci := range q.Choices {
			for pi := range q.Choices[ci].Patch {
				q.Choices[ci].Patch[pi].Item = pre + q.Choices[ci].Patch[pi].Item
			}
		}
		s.questions = append(s.questions, q)
	}
	// A project two machines both wrote about keeps both TL;DRs, joined.
	for _, t := range d.Projects {
		t.Project, t.Text = strings.TrimSpace(t.Project), strings.TrimSpace(t.Text)
		if t.Project == "" || t.Text == "" {
			continue
		}
		found := false
		for i := range s.tldrs {
			if s.tldrs[i].Project == t.Project {
				s.tldrs[i].Text += " " + t.Text
				found = true
			}
		}
		if !found {
			s.tldrs = append(s.tldrs, t)
		}
	}
	s.parts = append(s.parts, p)
	joined := strings.TrimSpace(s.rec.GetString("summary"))
	if summary = strings.TrimSpace(summary); summary != "" {
		if joined != "" {
			joined += "\n\n"
		}
		joined += summary
	}
	s.rec.Set("summary", joined)
}

// choose picks each question's choice: the person's answer, or the
// recommendation (and then it is one of `unanswered`).
func (s *stored) choose() (chosen map[string]Choice, unanswered []string) {
	chosen = map[string]Choice{}
	for _, q := range s.questions {
		if s.own[q.ID] != "" {
			continue // answered in their own words: no choice, nothing to recommend
		}
		id := s.answers[q.ID]
		if id == "" {
			id = q.Recommendation
			unanswered = append(unanswered, q.ID)
		}
		for _, c := range q.Choices {
			if c.ID == id {
				chosen[q.ID] = c
			}
		}
	}
	return chosen, unanswered
}

// effective is the items as the chosen answers leave them, and which ones
// are left out.
func (s *stored) effective() (items []Item, excluded map[string]bool, unanswered []string) {
	chosen, unanswered := s.choose()
	byID := map[string]int{}
	items = make([]Item, len(s.items))
	copy(items, s.items)
	for i, it := range items {
		byID[it.ID] = i
	}
	excluded = map[string]bool{}
	for _, q := range s.questions {
		c, ok := chosen[q.ID]
		if !ok {
			continue
		}
		for _, p := range c.Patch {
			i, ok := byID[p.Item]
			if !ok {
				continue
			}
			if p.Include != nil {
				excluded[p.Item] = !*p.Include
			}
			if p.Thread != nil {
				items[i].Thread, items[i].Destination, items[i].Problem = *p.Thread, "thread", ""
			}
			if p.Logbook != nil {
				items[i].Proposed.Logbook = *p.Logbook
			}
			if p.Ticks != nil {
				items[i].Proposed.Ticks = *p.Ticks
			}
			if p.State != nil {
				items[i].Proposed.State = *p.State
			}
		}
	}
	// Answered in their own words: the question's items (those its choices
	// would change) stay as drafted, with the words on their Logbook line.
	for _, q := range s.questions {
		words := s.own[q.ID]
		if words == "" {
			continue
		}
		seen := map[string]bool{}
		for _, c := range q.Choices {
			for _, p := range c.Patch {
				i, ok := byID[p.Item]
				if !ok || seen[p.Item] {
					continue
				}
				seen[p.Item] = true
				if l := strings.TrimSpace(items[i].Proposed.Logbook); l != "" {
					items[i].Proposed.Logbook = l + " (note: " + words + ")"
				} else {
					items[i].Proposed.Logbook = words
				}
			}
		}
	}
	return items, excluded, unanswered
}
