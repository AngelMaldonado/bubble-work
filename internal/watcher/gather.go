package watcher

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// What the model is given is capped, so a busy team still fits in one call:
// the busiest threads first, each with its newest events and comments and the
// start of its diff.
const (
	maxThreads  = 40
	maxQuiet    = 30
	maxEvents   = 20
	maxComments = 8
	maxComment  = 500
	maxDiff     = 3000
)

// Person is someone the wrap-up may speak of.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"` // lead or member; empty if not in the team's rows
}

// Activity is a thread that moved in the window.
type Activity struct {
	Ref       string   `json:"ref"`
	Name      string   `json:"name"`
	Bubble    string   `json:"bubble,omitempty"`
	Group     string   `json:"state_group"`
	Priority  string   `json:"priority,omitempty"`
	Assignees []string `json:"assignees"`
	InPlan    bool     `json:"plan"`
	Events    []string `json:"events"`
	Comments  []string `json:"comments,omitempty"`
	Diff      string   `json:"diff,omitempty"`
	Fury      []string `json:"fury,omitempty"`

	id    string
	score int
}

// Quiet is a thread in the cycle's plan that did not move in the window.
type Quiet struct {
	Ref       string   `json:"ref"`
	Name      string   `json:"name"`
	Group     string   `json:"state_group"`
	Priority  string   `json:"priority,omitempty"`
	Assignees []string `json:"assignees"`
	Fury      []string `json:"fury,omitempty"`
}

// Bundle is a team's window as the wrapper reads it.
type Bundle struct {
	Team    string     `json:"team"`
	From    string     `json:"from"`
	To      string     `json:"to"`
	Period  string     `json:"period"`
	People  []Person   `json:"people"`
	Threads []Activity `json:"threads"`
	Quiet   []Quiet    `json:"quiet"`
	// What each person said they did: their published Reports of the window.
	Reports []PersonReport `json:"reports,omitempty"`

	TeamID string `json:"-"`
	Window Window `json:"-"`
	// Refs maps each thread's ref to its id: what a citation may name.
	Refs map[string]string `json:"-"`
}

// Empty: nothing moved in the window. No call is made for it.
func (b Bundle) Empty() bool { return len(b.Threads) == 0 }

// Person says whether an id is one of the bundle's people.
func (b Bundle) Person(id string) bool {
	for _, p := range b.People {
		if p.ID == id {
			return true
		}
	}
	return false
}

// PeriodLabel names a window's period in English, for the prompt.
func PeriodLabel(w Window) string {
	if w.Kind == flow.KindCooldown {
		return fmt.Sprintf("the cooldown after cycle %d", w.Number)
	}
	return fmt.Sprintf("cycle %d", w.Number)
}

// stamp is a time as the database stores it, for range filters.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05.000Z") }

// Gather reads a team's window: who is in the team, every thread that moved
// (events, comments, the diff of its document, its fury), and the planned
// threads that stayed quiet. `periods` are flow.Cycles' for the team, so the
// window's cycle plan can be measured.
func Gather(app core.App, tr *tree.Tree, teamID string, w Window, periods []flow.Period) (Bundle, error) {
	team, err := app.FindRecordById("teams", teamID)
	if err != nil {
		return Bundle{}, err
	}
	b := Bundle{
		Team: team.GetString("name"), TeamID: teamID, Window: w,
		From: w.Start.UTC().Format("2006-01-02 15:04 UTC"), To: w.End.UTC().Format("2006-01-02 15:04 UTC"),
		Period: PeriodLabel(w), People: []Person{}, Threads: []Activity{}, Quiet: []Quiet{}, Refs: map[string]string{},
	}

	names := map[string]string{}
	name := func(id string) string {
		if id == "" {
			return "someone"
		}
		if n, ok := names[id]; ok {
			return n
		}
		n := "someone"
		if u, err := app.FindRecordById("users", id); err == nil {
			n = bubble.PersonName(u)
		}
		names[id] = n
		return n
	}
	people := map[string]*Person{}
	addPerson := func(id, role string) {
		if id == "" {
			return
		}
		if p, ok := people[id]; ok {
			if p.Role == "" {
				p.Role = role
			}
			return
		}
		people[id] = &Person{ID: id, Name: name(id), Role: role}
	}
	for _, m := range bubble.TeamMembersOf(app, teamID) {
		addPerson(m.User, m.Role)
	}

	wss, err := app.FindRecordsByFilter("workspaces", "team = {:t}", "", 0, 0, dbx.Params{"t": teamID})
	if err != nil {
		return b, err
	}
	wsIDs := make([]string, 0, len(wss))
	for _, ws := range wss {
		wsIDs = append(wsIDs, ws.Id)
	}

	// The window's cycle plan: the cycle itself, or the one a cooldown follows.
	plan := map[string]bool{}
	if moves, err := bubble.FlowMoves(app, wsIDs); err == nil {
		for _, p := range periods {
			if p.Kind == flow.KindCycle && p.Number == w.Number {
				for _, id := range flow.Measure(moves, p, w.End, nil).Plan {
					plan[id] = true
				}
			}
		}
	}

	acts := map[string]*Activity{}
	var quiet []Quiet
	for _, ws := range wss {
		board, err := bubble.BoardFor(app, ws)
		if err != nil {
			continue
		}
		bubbles := map[string]string{}
		for _, x := range board.Bubbles {
			bubbles[x.ID] = x.Name
		}
		repo, slug := ws.GetString("repo_path"), ws.GetString("slug")
		events := windowEvents(app, ws.Id, w)
		comments := windowComments(app, ws.Id, w)
		for _, th := range board.Threads {
			ref := fmt.Sprintf("%s#%d", slug, th.Seq)
			b.Refs[ref] = th.ID
			who := make([]string, 0, len(th.Assignees))
			for _, a := range th.Assignees {
				who = append(who, name(a))
			}
			var fury []string
			if th.Fury != nil {
				for _, r := range th.Fury.Reasons {
					fury = append(fury, r.Text)
				}
			}
			evs, cs := events[th.ID], comments[th.ID]
			if len(evs) == 0 && len(cs) == 0 {
				if plan[th.ID] && th.StateGroup != flow.Completed && th.StateGroup != flow.Cancelled {
					for _, a := range th.Assignees {
						addPerson(a, "")
					}
					quiet = append(quiet, Quiet{Ref: ref, Name: th.Name, Group: th.StateGroup, Priority: th.Priority, Assignees: who, Fury: fury})
				}
				continue
			}
			a := &Activity{
				Ref: ref, Name: th.Name, Bubble: bubbles[th.Bubble], Group: th.StateGroup, Priority: th.Priority,
				Assignees: who, InPlan: plan[th.ID], Fury: fury, id: th.ID, score: len(evs) + len(cs),
			}
			for _, as := range th.Assignees {
				addPerson(as, "")
			}
			wrote := false
			for _, e := range evs {
				addPerson(e.actor, "")
				a.Events = append(a.Events, e.line(name))
				wrote = wrote || e.kind == bubble.EvDocumentChanged
			}
			a.Events = merge(a.Events)
			if len(a.Events) > maxEvents {
				a.Events = a.Events[len(a.Events)-maxEvents:]
			}
			for _, c := range cs {
				addPerson(c.author, "")
				a.Comments = append(a.Comments, fmt.Sprintf("%s · %s: %s", c.at.UTC().Format("01-02 15:04"), name(c.author), cut(c.body, maxComment)))
			}
			if len(a.Comments) > maxComments {
				a.Comments = a.Comments[len(a.Comments)-maxComments:]
			}
			if wrote && tr != nil && repo != "" {
				if fresh, err := app.FindRecordById("threads", th.ID); err == nil {
					if d, _ := tr.DiffBetween(repo, fresh.GetString("doc_path"), w.Start, w.End); d != "" {
						a.Diff = cut(d, maxDiff)
					}
				}
			}
			acts[th.ID] = a
		}
	}

	for _, a := range acts {
		b.Threads = append(b.Threads, *a)
	}
	sort.SliceStable(b.Threads, func(i, j int) bool {
		if b.Threads[i].score != b.Threads[j].score {
			return b.Threads[i].score > b.Threads[j].score
		}
		return b.Threads[i].Ref < b.Threads[j].Ref
	})
	if len(b.Threads) > maxThreads {
		b.Threads = b.Threads[:maxThreads]
	}
	sort.Slice(quiet, func(i, j int) bool { return quiet[i].Ref < quiet[j].Ref })
	if len(quiet) > maxQuiet {
		quiet = quiet[:maxQuiet]
	}
	b.Quiet = append(b.Quiet, quiet...)

	for _, p := range people {
		b.People = append(b.People, *p)
	}
	sort.Slice(b.People, func(i, j int) bool { return b.People[i].Name < b.People[j].Name })
	b.Reports = windowReports(app, b.People, w)
	return b, nil
}

// PersonReport is a published Report as the Watcher reads it: what the person
// confirmed, and whether its recommendations were applied by expiry.
type PersonReport struct {
	Person   string   `json:"person"`
	Day      string   `json:"day"`
	Summary  string   `json:"summary"`
	Items    []string `json:"items"`
	ByExpiry bool     `json:"by_expiry,omitempty"`
}

const maxReportItems = 12

// windowReports reads (never writes: internal/report does) the published
// Reports of the bundle's people whose day falls in the window.
func windowReports(app core.App, people []Person, w Window) []PersonReport {
	from, to := w.Start.Format("2006-01-02"), w.End.Format("2006-01-02")
	out := []PersonReport{}
	for _, p := range people {
		rows, err := app.FindRecordsByFilter("reports", "person = {:p} && status = 'published' && day >= {:f} && day <= {:t}",
			"day", 0, 0, dbx.Params{"p": p.ID, "f": from, "t": to})
		if err != nil {
			continue
		}
		for _, r := range rows {
			pr := PersonReport{Person: p.ID, Day: r.GetString("day"), Summary: cut(r.GetString("summary"), 600),
				ByExpiry: r.GetBool("by_expiry"), Items: []string{}}
			var items []struct {
				Title    string `json:"title"`
				Proposed struct {
					Logbook string `json:"logbook"`
				} `json:"proposed"`
			}
			_ = jsonUnmarshal(r.GetString("items"), &items)
			for i, it := range items {
				if i == maxReportItems {
					break
				}
				pr.Items = append(pr.Items, cut(it.Title+": "+it.Proposed.Logbook, 200))
			}
			out = append(out, pr)
		}
	}
	return out
}

// event is a logged fact about a thread in the window.
type event struct {
	kind, actor string
	at          time.Time
	meta        map[string]any
}

func (e event) line(name func(string) string) string {
	when := e.at.UTC().Format("01-02 15:04")
	who := name(e.actor)
	switch e.kind {
	case bubble.EvStateChanged:
		return fmt.Sprintf("%s · %s · moved %v → %v", when, who, e.meta["from_group"], e.meta["to_group"])
	case bubble.EvDocumentChanged:
		return fmt.Sprintf("%s · %s · wrote the document", when, who)
	case bubble.EvThreadCreated:
		return fmt.Sprintf("%s · %s · created it", when, who)
	case bubble.EvThreadCompleted:
		return fmt.Sprintf("%s · %s · completed it", when, who)
	case bubble.EvLinkAdded:
		return fmt.Sprintf("%s · %s · linked evidence %v", when, who, e.meta["url"])
	}
	return fmt.Sprintf("%s · %s · %s", when, who, e.kind)
}

// The events worth telling: evidence and moves. Comments come from their own
// collection; classifications and wiki writes say nothing about the work.
var told = []any{bubble.EvStateChanged, bubble.EvDocumentChanged, bubble.EvThreadCreated, bubble.EvThreadCompleted, bubble.EvLinkAdded}

func windowEvents(app core.App, ws string, w Window) map[string][]event {
	var rows []struct {
		Target string `db:"target"`
		Kind   string `db:"kind"`
		Actor  string `db:"actor"`
		At     string `db:"at"`
		Meta   string `db:"meta"`
	}
	_ = app.DB().Select("target", "kind", "actor", "at", "meta").From("events").
		Where(dbx.HashExp{"workspace": ws, "target_type": "thread", "kind": told}).
		AndWhere(dbx.NewExp("at >= {:s} AND at < {:e}", dbx.Params{"s": stamp(w.Start), "e": stamp(w.End)})).
		OrderBy("at").All(&rows)
	out := map[string][]event{}
	for _, r := range rows {
		e := event{kind: r.Kind, actor: r.Actor, meta: map[string]any{}}
		e.at, _ = time.Parse("2006-01-02 15:04:05.000Z", r.At)
		_ = jsonUnmarshal(r.Meta, &e.meta)
		out[r.Target] = append(out[r.Target], e)
	}
	return out
}

type comment struct {
	author, body string
	at           time.Time
}

func windowComments(app core.App, ws string, w Window) map[string][]comment {
	var rows []struct {
		Thread  string `db:"thread"`
		Author  string `db:"author"`
		Body    string `db:"body"`
		Created string `db:"created"`
	}
	_ = app.DB().NewQuery(
		"SELECT c.thread AS thread, c.author AS author, c.body AS body, c.created AS created " +
			"FROM comments c JOIN threads t ON t.id = c.thread " +
			"WHERE t.workspace = {:ws} AND c.created >= {:s} AND c.created < {:e} ORDER BY c.created",
	).Bind(dbx.Params{"ws": ws, "s": stamp(w.Start), "e": stamp(w.End)}).All(&rows)
	out := map[string][]comment{}
	for _, r := range rows {
		c := comment{author: r.Author, body: r.Body}
		c.at, _ = time.Parse("2006-01-02 15:04:05.000Z", r.Created)
		out[r.Thread] = append(out[r.Thread], c)
	}
	return out
}

// merge folds repeated lines that differ only in time ("wrote the document"
// ten times in an afternoon) into the first, with a count.
func merge(lines []string) []string {
	out := []string{}
	last, n := "", 0
	flush := func() {
		if n > 1 {
			out[len(out)-1] += fmt.Sprintf(" (×%d)", n)
		}
	}
	for _, l := range lines {
		key := l
		if i := strings.Index(l, " · "); i >= 0 {
			key = l[i:]
		}
		if key == last {
			n++
			continue
		}
		flush()
		out = append(out, l)
		last, n = key, 1
	}
	flush()
	return out
}

// cut keeps the start of a text, marking what was left out.
func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + " …(cut)"
}

func jsonUnmarshal(raw string, v any) error {
	if raw == "" || raw == "null" {
		return nil
	}
	return json.Unmarshal([]byte(raw), v)
}
