package bubble

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/fury"
	"github.com/AngelMaldonado/bubble-work/internal/heat"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The board: what floats, and why.
//
// Both axes are computed here and stored nowhere. Heat says how ALIVE something
// is (evidence × time); priority says how much it MATTERS (impact × urgency).
// They are independent on purpose — folded together, an untouched P1 keeps
// floating and stops looking like a problem, which is the most useful signal the
// system can produce.
func registerBoard(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/workspaces/{id}/board", func(e *core.RequestEvent) error {
			ws, _, err := reachWorkspace(e, e.Request.PathValue("id"))
			if err != nil {
				return err
			}
			b, err := BoardFor(e.App, ws)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, b)
		}).Bind(apis.RequireAuth())

		// All: the bubbles of every workspace this person reaches, in a single
		// board.
		//
		// Aggregated HERE and not in the browser. Asking for one board per
		// workspace and concatenating them would be N answers computed at N
		// different instants —heat is a function of time, so two rows would be
		// compared against two "nows"— and a second implementation of "what
		// floats". Here there is one clock and one calibration, which is what
		// makes two bubbles from different projects comparable.
		//
		// The server applies the boundary, as everywhere: whoever is not the
		// global lead sees exactly the workspaces they are a member of, and an
		// empty board is the right answer for someone who belongs to none.
		//
		// `?scope=shared` is «All teams»: the view that gathers the SHARED
		// teams, for anyone (a member gets their own projects, as on any
		// board). It leaves out every project of a personal team —
		// theirs too, and another's they were invited to—, because that view is
		// shown on a shared screen and personal things don't mix there. The
		// client already filters; this is so that filtering wrongly in the
		// browser is not enough to sneak it in.
		se.Router.GET("/api/board", func(e *core.RequestEvent) error {
			var b Board
			var err error
			switch scope := e.Request.URL.Query().Get("scope"); scope {
			case "":
				b, err = AllBoards(e)
			case "shared":
				b, err = SharedBoards(e)
			default:
				err := i18n.Errorf("scope is empty or shared")
				return e.BadRequestError(err.Error(), err)
			}
			if err != nil {
				return err
			}
			return e.JSON(http.StatusOK, b)
		}).Bind(apis.RequireAuth())
		return se.Next()
	})
}

// ThreadHeat is one thread as the board reports it: both axes, side by side and
// never mixed.
type ThreadHeat struct {
	ID  string `json:"id"`
	Seq int    `json:"seq"`
	// Which workspace this row came from. Redundant on a board that is ONE
	// workspace, and the whole point on the board that is all of them: a row
	// that cannot say where it lives cannot be opened, because the address is
	// built from a slug and a seq.
	Workspace string      `json:"workspace"`
	Name      string      `json:"name"`
	Bubble    string      `json:"bubble,omitempty"`
	Heat      heat.Result `json:"heat"`
	Pulse     bool        `json:"pulse"`
	// Who has it, and when anything last happened to it. Both are for the row a
	// bubble's drawer draws — "🔥 producing · ana · 2 d ago" — which is the
	// half of "should I open this?" the title cannot answer. The timestamp is
	// sent raw: how long ago that reads in words is a question about a language,
	// and the server does not have one.
	Assignees []string `json:"assignees,omitempty"`
	At        string   `json:"at,omitempty"`
	// The tags from its document's frontmatter, in written order: the blobs
	// view groups by them. Classification, not evidence.
	Tags []string `json:"tags,omitempty"`
	// How much it has written: words of its Markdown (document and pages) and
	// files (pages and cited images). For measuring in Blobs; it is not heat.
	Words int `json:"words,omitempty"`
	Files int `json:"files,omitempty"`
	// The priority of THIS piece (P1…P4), separate from its bubble's: the
	// lead writes it, it is not derived.
	Priority string `json:"priority,omitempty"`
	// Its step in the department's sequence; 0 is «not in it». Two threads
	// with the same step run in parallel.
	Sequence int `json:"sequence,omitempty"`
	// Its order inside that step, 1 first, as the lead set it; 0 is «not
	// ranked», after the ranked ones.
	Rank int `json:"sequence_rank,omitempty"`
	// Its place on the department's LIVE line: 1 is «now», 2 the next… Zero
	// if it is not in the sequence or already finished. Computed against all
	// projects at once —a line is one—, so a drawer that only sees one bubble
	// can still say which step each thread is on.
	Step int `json:"step,omitempty"`
	// When THIS piece is due. Independent of its bubble's deadline: that one
	// is the commitment, this one is how it is split among the pieces.
	Due string `json:"due_date,omitempty"`
	// The AI fury (fury.go): only with the feature on and if some rule
	// fired. It does not change the order: the order is heat's.
	Fury *fury.Verdict `json:"fury,omitempty"`
	// The group of its state (backlog, unstarted, started, review, completed,
	// cancelled; empty without one): which verbs the thread offers next.
	StateGroup string `json:"state_group,omitempty"`
	// Its state's id: which one a thread's state menu marks as current.
	State string `json:"state,omitempty"`
}

// day is a stored date as the ten characters a calendar reads. Empty stays
// empty: a zero time printed in full would read as a deadline in year one.
func day(t types.DateTime) string {
	if t.IsZero() {
		return ""
	}
	return t.String()[:10]
}

// BubbleHeat is one bubble, banded by its hottest OPEN thread.
type BubbleHeat struct {
	DueDate   string `json:"due_date,omitempty"`
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	// Its step on the MODULES line, which is a different one from the
	// threads': that one orders pieces and this one bodies of work. Zero is
	// «not in it».
	Sequence int `json:"sequence,omitempty"`
	// Its order inside that step, 1 first; 0 is «not ranked».
	Rank int `json:"sequence_rank,omitempty"`
	// Accountability is a list. The 🪦 band asks whether ANYBODY is accountable,
	// and an empty list answers that exactly as a missing name did.
	Owners  []string `json:"owners,omitempty"`
	Outcome string   `json:"outcome,omitempty"`
	// What it is for, and how much it matters. Both moved up from the thread
	// to the bubble: an objective describes a body of work, and priority is
	// decided by whoever orchestrates. `Priority` is derived —impact ×
	// urgency— and that is why it arrives next to the band and never mixed
	// with it: one says whether reality is changing, the other how much it
	// matters that it does.
	Objective string `json:"objective,omitempty"`
	Priority  string `json:"priority,omitempty"`
	Closed    bool   `json:"closed"`
	// How it ended, in the words of whoever closed it. Carried on the board so
	// a closed bubble can say why without a second fetch — and so reopening one
	// knows what sentence it is clearing.
	Closure string `json:"closure,omitempty"`
	// When this bubble last produced anything, across its threads. What the
	// cycle bar in the drawer is measured against: the window is the tuning's,
	// and how much of it is spent is this.
	WarmAt string `json:"warm_at,omitempty"`
	// The freshest thing that happened to it, warm or not: its creation or its
	// threads' latest (each thread's `at`). What "recently touched" reads.
	At   string      `json:"at,omitempty"`
	Heat heat.Result `json:"heat"`
	// The AI fury: its own and its open threads', the most severe.
	Fury *fury.Verdict `json:"fury,omitempty"`
	// A bet: the pitch it carries, the cycle it was bet for and its appetite.
	// Over its appetite once that cycle ended with it open (derived).
	Pitch        string `json:"pitch,omitempty"`
	BetCycle     int    `json:"bet_cycle,omitempty"`
	Appetite     string `json:"appetite,omitempty"`
	OverAppetite bool   `json:"over_appetite,omitempty"`
}

// Board is the whole answer, including the calibration it was computed against —
// so a reader can tell a cold thread from a short cycle.
type Board struct {
	Workspace string      `json:"workspace"`
	At        string      `json:"at"`
	Tuning    heat.Tuning `json:"tuning"`
	// Which workspaces this board was composed of — ALWAYS, including the board
	// that is one workspace and lists just itself.
	//
	// Not omitted when empty, and not left out of the single-workspace board:
	// a row carries an id, an id is not a name anybody can read, and a client
	// that has to tell "field absent" from "empty list" is a client with two
	// shapes to handle. Somebody who belongs to no workspace gets `[]`, which
	// is an answer.
	Workspaces []BoardWorkspace `json:"workspaces"`
	Bubbles    []BubbleHeat     `json:"bubbles"`
	Threads    []ThreadHeat     `json:"threads"`
	// The declared relations between threads of THIS board and of the same
	// team: the graph's edges. Only with both ends here, so they never name a
	// thread the viewer does not see.
	Links []BoardLink `json:"links"`
}

// BoardLink is a relation between two threads, as the graph draws it:
// `dependency` goes from what is done first to what waits; `related` has no
// direction, and its ends go in id order.
type BoardLink struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// linksAmong is the relations among the given threads, within one team.
// `teamOf` gives each project's team.
func linksAmong(app core.App, threads []ThreadHeat, teamOf map[string]string) []BoardLink {
	out := []BoardLink{}
	if len(threads) == 0 {
		return out
	}
	wsOf := make(map[string]string, len(threads))
	ids := make([]any, 0, len(threads))
	for _, t := range threads {
		wsOf[t.ID] = t.Workspace
		ids = append(ids, t.ID)
	}
	rows, err := app.FindAllRecords("thread_relations", dbx.In("thread", ids...))
	if err != nil {
		return out
	}
	seen := map[BoardLink]bool{}
	for _, r := range rows {
		a, b := r.GetString("thread"), r.GetString("related")
		wa, okA := wsOf[a]
		wb, okB := wsOf[b]
		if !okA || !okB || a == b || teamOf[wa] != teamOf[wb] {
			continue
		}
		l := BoardLink{Kind: "related"}
		switch r.GetString("type") {
		case "blocking":
			l = BoardLink{From: a, To: b, Kind: "dependency"}
		case "blocked_by":
			l = BoardLink{From: b, To: a, Kind: "dependency"}
		default:
			l.From, l.To = a, b
			if l.From > l.To {
				l.From, l.To = l.To, l.From
			}
		}
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		if out[i].To != out[j].To {
			return out[i].To < out[j].To
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// BoardWorkspace is enough of a workspace to label a row and to build the
// address that opens it: the slug is what `/w/<slug>/t/<seq>` is made of.
type BoardWorkspace struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	Team string `json:"team,omitempty"`
	// the team's name, so whoever reads the board knows the context
	TeamName string `json:"team_name,omitempty"`
}

// liveSteps: the sequence steps that have something open, in order, on the
// line of ONE team (each team has its own). Only numbers: it does not say
// which threads, so it shows nothing of a project the viewer cannot reach.
func liveSteps(app core.App, team string) map[int]int {
	var seqs []int
	_ = app.DB().NewQuery(
		"SELECT DISTINCT t.sequence FROM threads t LEFT JOIN states s ON s.id = t.state " +
			"JOIN workspaces w ON w.id = t.workspace " +
			"WHERE t.sequence > 0 AND w.team = {:team} AND (s.[[group]] IS NULL OR s.[[group]] != 'completed') ORDER BY t.sequence",
	).Bind(dbx.Params{"team": team}).Column(&seqs)
	out := make(map[int]int, len(seqs))
	for i, v := range seqs {
		out[v] = i + 1
	}
	return out
}

func stepOf(steps map[int]int, sequence int, done bool) int {
	if sequence <= 0 || done {
		return 0
	}
	return steps[sequence]
}

// BoardFor computes both axes for a workspace, storing nothing. With the AI
// fury on, the fury too (with the saved rules).
func BoardFor(app core.App, ws *core.Record) (Board, error) {
	return boardFor(app, ws, teamFury(app, ws, activeFuryRules(app)))
}

// boardFor: `rules` nil is no fury. The preview in Settings → Fury passes the
// rules being edited, even when the feature is off.
func boardFor(app core.App, ws *core.Record, rules *fury.Rules) (Board, error) {
	return boardForAt(app, ws, rules, time.Now().UTC())
}

// boardForAt computes one workspace's board against a fixed clock `now`, so
// callers composing several workspaces compare them on the same instant.
func boardForAt(app core.App, ws *core.Record, rules *fury.Rules, now time.Time) (Board, error) {
	tun, err := tuningOf(app)
	if err != nil {
		return Board{}, fmt.Errorf("no calibration: %w", err)
	}
	now = now.UTC()

	rows, err := app.FindAllRecords("thread_evidence", dbx.HashExp{"workspace": ws.Id})
	if err != nil {
		return Board{}, err
	}

	prio := priorityOf(app, ws.Id)
	// What the lead decided about each thread —its priority and its sequence
	// step— lives in the threads table, not in the evidence view: the view
	// counts what happened, and this is not something that happened. Nor does
	// it include the deadline: that is read from the same row as the other
	// decisions about the piece.
	type plan struct {
		priority string
		sequence int
		rank     int
		due      string
		tags     []string
		words    int
		files    int
	}
	planned := map[string]plan{}
	steps := liveSteps(app, ws.GetString("team"))
	groups := map[string]string{}
	if sts, err := app.FindAllRecords("states", dbx.HashExp{"workspace": ws.Id}); err == nil {
		for _, s := range sts {
			groups[s.Id] = s.GetString("group")
		}
	}
	if recs, err := app.FindAllRecords("threads", dbx.HashExp{"workspace": ws.Id}); err == nil {
		for _, t := range recs {
			planned[t.Id] = plan{t.GetString("priority"), t.GetInt("sequence"), t.GetInt("sequence_rank"), day(t.GetDateTime("due_date")), threadTags(t), t.GetInt("doc_words"), t.GetInt("doc_files")}
		}
	}
	byBubble := map[string][]heat.Result{}
	// The most recent warm evidence per bubble, which is not derivable from the
	// roll-up: the roll-up keeps a BAND, and the bar needs an instant.
	warmest := map[string]time.Time{}
	freshest := map[string]time.Time{}
	threads := make([]ThreadHeat, 0, len(rows))

	for _, r := range rows {
		ev := heat.Evidence{
			LastWarmAt: parseTS(r.GetString("last_warm_at")),
			LastAnyAt:  parseTS(r.GetString("last_any_at")),
			WarmCount:  r.GetInt("warm_count"),
			CreatedAt:  r.GetDateTime("created").Time(),
			Completed:  completedState(app, r.GetString("state")),
		}
		res := heat.Classify(ev, tun, now)
		b := r.GetString("bubble")
		byBubble[b] = append(byBubble[b], res)
		if w := ev.LastWarmAt; !w.IsZero() && w.After(warmest[b]) {
			warmest[b] = w
		}
		// The freshest thing that happened to it, warm or not: a comment is not
		// evidence and never warms anything, but "2 d ago" is still true.
		at := ev.LastAnyAt
		if at.IsZero() {
			at = ev.CreatedAt
		}
		if at.After(freshest[b]) {
			freshest[b] = at
		}
		threads = append(threads, ThreadHeat{
			ID: r.Id, Seq: r.GetInt("seq"), Workspace: ws.Id,
			Name:   r.GetString("name"),
			Bubble: b, Heat: res,
			Pulse:      heat.HasPulse(ev, tun, now),
			Assignees:  r.GetStringSlice("assignees"),
			At:         at.UTC().Format(time.RFC3339),
			Priority:   planned[r.Id].priority,
			Sequence:   planned[r.Id].sequence,
			Rank:       planned[r.Id].rank,
			Due:        planned[r.Id].due,
			Tags:       planned[r.Id].tags,
			Words:      planned[r.Id].words,
			Files:      planned[r.Id].files,
			Step:       stepOf(steps, planned[r.Id].sequence, completedState(app, r.GetString("state"))),
			StateGroup: groups[r.GetString("state")],
			State:      r.GetString("state"),
		})
	}
	// Hottest first, and within a band the buoyancy score orders it — the model's
	// whole claim, made spatial.
	sort.SliceStable(threads, func(i, j int) bool {
		return floats(threads[i].Heat) > floats(threads[j].Heat)
	})

	bubbles, _ := app.FindAllRecords("bubbles", dbx.HashExp{"workspace": ws.Id})
	out := make([]BubbleHeat, 0, len(bubbles))
	for _, b := range bubbles {
		closed := !b.GetDateTime("closed_at").IsZero()
		owners := b.GetStringSlice("owners")
		res := heat.RollUp(byBubble[b.Id], len(owners) > 0, tun)
		if closed {
			res = heat.Result{Lifecycle: heat.Closed, Code: heat.ReasonClosed,
				Reason: "outcome reached or explicitly abandoned"}
		}
		out = append(out, BubbleHeat{
			ID: b.Id, Workspace: ws.Id, Name: b.GetString("name"), Owners: owners,
			DueDate: b.GetString("due_date"),
			Outcome: b.GetString("outcome"), Closed: closed,
			Objective: b.GetString("objective"),
			Sequence:  b.GetInt("sequence"),
			Rank:      b.GetInt("sequence_rank"),
			Priority:  prio[b.Id],
			Closure:   b.GetString("closure"), WarmAt: stamp(warmest[b.Id]), At: stamp(latest(freshest[b.Id], b.GetDateTime("created").Time())), Heat: res,
			Pitch: b.GetString("pitch"), BetCycle: b.GetInt("bet_cycle"), Appetite: b.GetString("appetite"),
		})
		if b.GetString("pitch") != "" {
			_, out[len(out)-1].OverAppetite = overAppetite(app, b, ws.GetString("team"), now)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return floats(out[i].Heat) > floats(out[j].Heat) })

	if rules != nil {
		applyFury(app, ws, *rules, now, threads, out)
	}

	return Board{
		Workspace: ws.Id, At: now.Format(time.RFC3339), Tuning: tun,
		Workspaces: []BoardWorkspace{{
			ID: ws.Id, Slug: ws.GetString("slug"), Name: ws.GetString("name"), Team: ws.GetString("team"),
			TeamName: TeamRefOf(app, ws.GetString("team")).Name,
		}},
		Bubbles: out, Threads: threads,
		Links: linksAmong(app, threads, map[string]string{ws.Id: ws.GetString("team")}),
	}, nil
}

// floats turns a verdict into one number to sort by: the band first, the score
// inside it. A cold thing never outranks a warm one on score alone.
func floats(r heat.Result) float64 {
	band := map[heat.Lifecycle]float64{
		heat.Hot: 3, heat.Dormant: 2, heat.Rip: 1, heat.Closed: 0,
	}
	return band[r.Lifecycle] + r.Score
}

func tuningOf(app core.App) (heat.Tuning, error) {
	rows, err := app.FindAllRecords("tuning")
	if err != nil || len(rows) == 0 {
		return heat.Tuning{}, err
	}
	r := rows[0]
	return heat.Tuning{
		CycleHours:     r.GetFloat("cycle_hours"),
		DormantCycles:  r.GetFloat("dormant_cycles"),
		DecayCycles:    r.GetFloat("decay_cycles"),
		GraceCycles:    r.GetFloat("grace_cycles"),
		OwnerlessIsRip: r.GetBool("ownerless_is_rip"),
	}, nil
}

func priorityOf(app core.App, workspace string) map[string]string {
	out := map[string]string{}
	rows, err := app.FindAllRecords("bubble_priority", dbx.HashExp{"workspace": workspace})
	if err != nil {
		return out
	}
	for _, r := range rows {
		if p := r.GetString("priority"); p != "" {
			out[r.Id] = p
		}
	}
	return out
}

// parseTS reads the timestamp shape PocketBase stores dates in. A view hands them
// back as text, so there is nothing typed to lean on.
func parseTS(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05Z", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// stamp formats an instant for the wire, and an instant that never happened as
// the empty string rather than as year one — the difference between "nothing has
// happened here" and a date from before the calendar.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// AllBoards is the board of every workspace this person reaches, as one board.
//
// One clock and one calibration for all of them: heat is a function of evidence
// and TIME, so two rows compared against two different "now" are not comparable,
// and comparison is the entire point of putting them on one board.
func AllBoards(e *core.RequestEvent) (Board, error) {
	return allBoards(e, activeFuryRules(e.App), true)
}

// allBoards: with `gated`, fury only for teams that have it on; the preview in
// Settings → Fury passes false to calibrate rules while fury is off.
func allBoards(e *core.RequestEvent, rules *fury.Rules, gated bool) (Board, error) {
	list, err := reachableWorkspaces(e)
	if err != nil {
		return Board{}, err
	}
	now := time.Now().UTC()
	tun, err := tuningOf(e.App)
	if err != nil {
		return Board{}, e.InternalServerError("no calibration", err)
	}
	out := Board{At: now.Format(time.RFC3339), Tuning: tun,
		Workspaces: []BoardWorkspace{}, Bubbles: []BubbleHeat{}, Threads: []ThreadHeat{}, Links: []BoardLink{}}
	teamOf := map[string]string{}

	for _, ws := range list {
		r := rules
		if gated {
			r = teamFury(e.App, ws, rules)
		}
		b, err := boardFor(e.App, ws, r)
		if err != nil {
			// One workspace that cannot be computed must not blank the other
			// nine: it is missing from the board, and the rest still answers.
			continue
		}
		out.Workspaces = append(out.Workspaces, BoardWorkspace{
			ID: ws.Id, Slug: ws.GetString("slug"), Name: ws.GetString("name"), Team: ws.GetString("team"),
			TeamName: TeamRefOf(e.App, ws.GetString("team")).Name,
		})
		out.Bubbles = append(out.Bubbles, b.Bubbles...)
		out.Threads = append(out.Threads, b.Threads...)
		teamOf[ws.Id] = ws.GetString("team")
	}
	// Across projects of the same team too: a dependency crosses projects.
	out.Links = linksAmong(e.App, out.Threads, teamOf)

	// Re-sorted across workspaces, by the same rule each board sorts by: the
	// band first and the buoyancy inside it. Keeping them grouped by project
	// would make this a list of boards, and the reason to look at all of them at
	// once is to see what is hottest ANYWHERE.
	sort.SliceStable(out.Bubbles, func(i, j int) bool {
		return floats(out.Bubbles[i].Heat) > floats(out.Bubbles[j].Heat)
	})
	sort.SliceStable(out.Threads, func(i, j int) bool {
		return floats(out.Threads[i].Heat) > floats(out.Threads[j].Heat)
	})
	return out, nil
}

// SharedBoards is «All teams»: everyone's board, without a single project of a
// personal team. Only for a global lead (or superuser): they are the only
// person who leads all the shared ones, so for nobody else is it a view that
// exists.
func SharedBoards(e *core.RequestEvent) (Board, error) {
	b, err := AllBoards(e)
	if err != nil {
		return Board{}, err
	}
	keep := map[string]bool{}
	ws := b.Workspaces[:0]
	for _, w := range b.Workspaces {
		if w.Team != "" && TeamRefOf(e.App, w.Team).Personal {
			continue
		}
		keep[w.ID] = true
		ws = append(ws, w)
	}
	b.Workspaces = ws
	bs := b.Bubbles[:0]
	for _, x := range b.Bubbles {
		if keep[x.Workspace] {
			bs = append(bs, x)
		}
	}
	b.Bubbles = bs
	ts := b.Threads[:0]
	for _, x := range b.Threads {
		if keep[x.Workspace] {
			ts = append(ts, x)
		}
	}
	b.Threads = ts
	b.Links = linksWithin(b.Links, ts)
	return b, nil
}

// linksWithin: the relations with both ends among these threads. Every cut of
// a board goes through here, so an edge never names a thread that is no
// longer there.
func linksWithin(links []BoardLink, threads []ThreadHeat) []BoardLink {
	keep := make(map[string]bool, len(threads))
	for _, t := range threads {
		keep[t.ID] = true
	}
	out := []BoardLink{}
	for _, l := range links {
		if keep[l.From] && keep[l.To] {
			out = append(out, l)
		}
	}
	return out
}

// reachableWorkspaces lists what this person can see, by the same rule
// `reachWorkspace` enforces one at a time.
//
// The rule lives in two places now, which is one more than it should — but the
// alternative is calling the single-workspace check once per row and eating a
// query each time. Both answer the same question: a superuser and the global
// lead see every workspace, and everybody else sees the ones they are a member
// of. Nothing here widens that.
func reachableWorkspaces(e *core.RequestEvent) ([]*core.Record, error) {
	if e.Auth == nil || (!isPersonAuth(e.Auth) && !IsSuperuser(e.Auth)) {
		return nil, e.NotFoundError("", nil)
	}
	// The projects of the teams you lead, plus those you are a member of
	// (also those of another team you were invited to). Someone else's
	// personal team does not get in, not even for the global lead.
	all, err := e.App.FindAllRecords("workspaces")
	if err != nil {
		return nil, e.InternalServerError(err.Error(), err)
	}
	if IsSuperuser(e.Auth) {
		return all, nil
	}
	led := map[string]bool{}
	for _, t := range LedTeams(e.App, e.Auth) {
		led[t] = true
	}
	mine := map[string]bool{}
	if rows, err := e.App.FindAllRecords("memberships", dbx.HashExp{"user": e.Auth.Id}); err == nil {
		for _, m := range rows {
			mine[m.GetString("workspace")] = true
		}
	}
	out := make([]*core.Record, 0, len(all))
	for _, ws := range all {
		if led[ws.GetString("team")] || mine[ws.Id] {
			out = append(out, ws)
		}
	}
	return out, nil
}

// latest is the later of two instants.
func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
