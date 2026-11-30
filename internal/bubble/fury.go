package bubble

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/fury"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// AI fury: what knows how to read the database for the pure engine
// (`internal/fury`).
//
// It is computed inside the board (`boardFor`), so `project_board`, the app's
// board, "All teams", `thread_get` and `sequence_next` say the same thing:
// there is one computation. With `features.fury` off nothing is computed.
// Thread #6 of Bubbles. Its reasons and level names are written in the
// instance's language: the board is computed with no request at hand.

// FuryOn says whether fury is on anywhere: the department default, or any team
// that switched it on. Each board then applies it only for its own team
// (boardFor).
func FuryOn(app core.App) bool {
	if globalFeature(app, "fury") {
		return true
	}
	n, err := app.CountRecords("team_features", dbx.HashExp{"fury": "on"})
	return err == nil && n > 0
}

// teamFury: the rules if fury is on for the workspace's team, nil otherwise.
// Fury is a per-team switch.
func teamFury(app core.App, ws *core.Record, rules *fury.Rules) *fury.Rules {
	if rules == nil || !FeatureOn(app, ws.GetString("team"), "fury") {
		return nil
	}
	return rules
}

// FuryRules are the stored rules, or the defaults if there are none or they
// cannot be read.
func FuryRules(app core.App) fury.Rules {
	r := fury.Defaults()
	row, err := app.FindFirstRecordByFilter("fury_rules", "id != ''")
	if err != nil {
		return r
	}
	raw := row.GetString("rules")
	if raw == "" || raw == "null" {
		return r
	}
	// Over the defaults: a rule added later has values even if the stored row
	// predates it.
	if err := json.Unmarshal([]byte(raw), &r); err != nil || r.Validate() != nil {
		return fury.Defaults()
	}
	return r
}

// activeFuryRules: the rules if the feature is on; nil otherwise.
func activeFuryRules(app core.App) *fury.Rules {
	if !FuryOn(app) {
		return nil
	}
	r := FuryRules(app)
	return &r
}

// activeDays: per bubble, on how many distinct days there was evidence (what
// warms) in any of its threads.
func activeDays(app core.App, ws string) map[string]int {
	var rows []struct {
		Bubble string `db:"bubble"`
		Days   int    `db:"days"`
	}
	_ = app.DB().NewQuery(
		"SELECT t.bubble AS bubble, COUNT(DISTINCT substr(e.at, 1, 10)) AS days " +
			"FROM events e JOIN threads t ON t.id = e.target " +
			"WHERE e.workspace = {:ws} AND e.target_type = 'thread' AND t.bubble != '' " +
			"AND e.kind IN ('document-changed', 'thread-created', 'thread-completed', 'link-added') " +
			"GROUP BY t.bubble",
	).Bind(dbx.Params{"ws": ws}).All(&rows)
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		out[r.Bubble] = r.Days
	}
	return out
}

// cycleNow is where `now` falls in a team's cycle, for the cycle rules: the
// kind of period, the whole days left in a cycle, and the plan the work is
// measured against (the current cycle's or, in a cooldown, that of the cycle
// it follows). Zero when the team has no cycle.
type cycleNow struct {
	period   string
	daysLeft int
	plan     map[string]bool
}

// teamCycleNow reads the cycle of the workspace's team and this workspace's
// flow log: the plan is per thread, so the project's moves are enough.
func teamCycleNow(app core.App, ws *core.Record, now time.Time) cycleNow {
	team, err := app.FindRecordById("teams", ws.GetString("team"))
	if err != nil {
		return cycleNow{}
	}
	anchor := team.GetDateTime("cycle_start")
	if anchor.IsZero() {
		return cycleNow{}
	}
	// With n = 1: [cycle], or [cooldown, the cycle it follows].
	ps := flow.Cycles(anchor.Time(), team.GetInt("cycle_weeks"), team.GetInt("cooldown_weeks"), now, 1)
	if len(ps) == 0 {
		return cycleNow{}
	}
	cycle := ps[len(ps)-1]
	out := cycleNow{period: ps[0].Kind, plan: map[string]bool{}}
	if ps[0].Kind == flow.KindCycle {
		out.daysLeft = int(math.Ceil(cycle.End.Sub(now).Hours() / 24))
	}
	moves, err := flowMoves(app, []any{ws.Id})
	if err != nil {
		return out
	}
	for _, id := range flow.Measure(moves, cycle, now, nil).Plan {
		out.plan[id] = true
	}
	return out
}

// applyFury puts the fury on the threads and bubbles of a project's board.
func applyFury(app core.App, ws *core.Record, rules fury.Rules, now time.Time, threads []ThreadHeat, bubbles []BubbleHeat) {
	type acc struct {
		threads, words int
		open           []fury.Verdict
		ids, names     []string
	}
	per := map[string]*acc{}
	lang := InstanceLang(app)
	var cyc cycleNow
	if rules.Late.On || rules.Spill.On {
		cyc = teamCycleNow(app, ws, now)
	}
	for i := range threads {
		t := &threads[i]
		done := t.Heat.Lifecycle == "closed"
		v := fury.Evaluate(fury.Facts{
			Kind: fury.Thread, Priority: t.Priority, Due: t.Due, Done: done,
			People: len(t.Assignees), Lifecycle: string(t.Heat.Lifecycle), Lang: lang,
			Group: t.StateGroup, Period: cyc.period, InPlan: cyc.plan[t.ID], DaysLeft: cyc.daysLeft,
		}, rules, now)
		if v.Level.Level > fury.Zen {
			vv := v.In(lang)
			t.Fury = &vv
		}
		if t.Bubble == "" {
			continue
		}
		a := per[t.Bubble]
		if a == nil {
			a = &acc{}
			per[t.Bubble] = a
		}
		a.threads++
		a.words += t.Words
		if !done && v.Level.Level > fury.Zen {
			a.open = append(a.open, v)
			a.ids = append(a.ids, t.ID)
			a.names = append(a.names, t.Name)
		}
	}
	days := activeDays(app, ws.Id)
	created := map[string]time.Time{}
	if recs, err := app.FindAllRecords("bubbles", dbx.HashExp{"workspace": ws.Id}); err == nil {
		for _, b := range recs {
			created[b.Id] = b.GetDateTime("created").Time()
		}
	}
	for i := range bubbles {
		b := &bubbles[i]
		a := per[b.ID]
		if a == nil {
			a = &acc{}
		}
		own := fury.Evaluate(fury.Facts{
			Kind: fury.Bubble, Priority: b.Priority, Due: b.DueDate, Done: b.Closed,
			People: len(b.Owners), Lifecycle: string(b.Heat.Lifecycle),
			Threads: a.threads, Words: a.words, ActiveDays: days[b.ID], Created: created[b.ID], Lang: lang,
		}, rules, now)
		if b.Closed {
			continue
		}
		if v := fury.Merge(own, a.open, a.ids, a.names); v.Level.Level > fury.Zen {
			v = v.In(lang)
			b.Fury = &v
		}
	}
}

// ThreadFury is a thread's fury, from the same computation as its project's
// board. nil: off, or calm.
func ThreadFury(app core.App, ws *core.Record, thread string) *fury.Verdict {
	if !FuryOn(app) {
		return nil
	}
	b, err := BoardFor(app, ws)
	if err != nil {
		return nil
	}
	for _, t := range b.Threads {
		if t.ID == thread {
			return t.Fury
		}
	}
	return nil
}

// furyCache: the threads' fury per project, computed once per question
// (`sequence_next` reads threads from several projects).
type furyCache struct {
	app core.App
	on  bool
	ws  map[string]map[string]*fury.Verdict
}

func newFuryCache(app core.App) *furyCache {
	return &furyCache{app: app, on: FuryOn(app), ws: map[string]map[string]*fury.Verdict{}}
}

func (c *furyCache) thread(wsID, thread string) *fury.Verdict {
	if !c.on {
		return nil
	}
	m, ok := c.ws[wsID]
	if !ok {
		m = map[string]*fury.Verdict{}
		if ws, err := c.app.FindRecordById("workspaces", wsID); err == nil {
			if b, err := BoardFor(c.app, ws); err == nil {
				for _, t := range b.Threads {
					if t.Fury != nil {
						m[t.ID] = t.Fury
					}
				}
			}
		}
		c.ws[wsID] = m
	}
	return m[thread]
}

// FuryPreviewItem is something that would fire with the given rules.
type FuryPreviewItem struct {
	Kind      string        `json:"kind"`
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Workspace string        `json:"workspace"`
	Seq       int           `json:"seq,omitempty"`
	Fury      *fury.Verdict `json:"fury"`
}

// MyFury is a person's fury: that of the threads assigned to them and the
// bubbles they are accountable for. What their head shows in the dock and the
// light of their traffic light (thread #6, story 3).
type MyFury struct {
	On    bool              `json:"on"`
	Level fury.Level        `json:"level"`
	Items []FuryPreviewItem `json:"items"`
	// The Watcher's factor on top of the items, and why: always shown to the
	// person it moves.
	Watcher *WatcherNote `json:"watcher,omitempty"`
}

func myFury(e *core.RequestEvent) (MyFury, error) {
	out := MyFury{On: FuryOn(e.App), Level: fury.Levels[fury.Zen].In(RequestLang(e)), Items: []FuryPreviewItem{}}
	if !out.On {
		return out, nil
	}
	r := FuryRules(e.App)
	b, err := allBoards(e, &r, true)
	if err != nil {
		return out, err
	}
	me := e.Auth.Id
	has := func(ids []string) bool {
		for _, id := range ids {
			if id == me {
				return true
			}
		}
		return false
	}
	slug := map[string]string{}
	for _, w := range b.Workspaces {
		slug[w.ID] = w.Slug
	}
	for _, x := range b.Bubbles {
		if x.Fury != nil && has(x.Owners) {
			out.Items = append(out.Items, FuryPreviewItem{Kind: "bubble", ID: x.ID, Name: x.Name, Workspace: slug[x.Workspace], Fury: x.Fury})
		}
	}
	for _, x := range b.Threads {
		if x.Fury != nil && has(x.Assignees) {
			out.Items = append(out.Items, FuryPreviewItem{Kind: "thread", ID: x.ID, Name: x.Name, Workspace: slug[x.Workspace], Seq: x.Seq, Fury: x.Fury})
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Fury.Level.Level > out.Items[j].Fury.Level.Level })
	if len(out.Items) > 0 {
		out.Level = out.Items[0].Fury.Level
	}
	if n, ok := WatcherNoteOf(e.App, me, time.Now()); ok {
		out.Watcher = &n
		out.Level = fury.Levels[withFactor(out.Level.Level, n.Factor)].In(RequestLang(e))
	}
	return out, nil
}

func registerFury(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		person := apis.RequireAuth("users")

		// My fury: the AI's mood about what is mine.
		se.Router.GET("/api/fury/me", func(e *core.RequestEvent) error {
			out, err := myFury(e)
			if err != nil {
				return err
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		// The rules, for whoever wants to understand why something is furious.
		se.Router.GET("/api/fury/rules", func(e *core.RequestEvent) error {
			return e.JSON(http.StatusOK, map[string]any{
				"on": FuryOn(e.App), "rules": FuryRules(e.App), "defaults": fury.Defaults(), "levels": fury.LevelsIn(RequestLang(e)),
			})
		}).Bind(person)

		// Only the global lead writes the rules, the same for every team.
		se.Router.POST("/api/fury/rules", func(e *core.RequestEvent) error {
			if !isGlobalLead(e.Auth) {
				err := i18n.Errorf("the fury rules are defined by the global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			var body struct {
				Rules *fury.Rules `json:"rules"`
				Reset bool        `json:"reset"`
			}
			if err := e.BindBody(&body); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			r := fury.Defaults()
			if !body.Reset {
				if body.Rules == nil {
					err := i18n.Errorf("the rules are missing")
					return e.BadRequestError(err.Error(), err)
				}
				r = *body.Rules
			}
			if err := r.Validate(); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			row, err := e.App.FindFirstRecordByFilter("fury_rules", "id != ''")
			if err != nil {
				col, err := e.App.FindCollectionByNameOrId("fury_rules")
				if err != nil {
					return e.InternalServerError(err.Error(), err)
				}
				row = core.NewRecord(col)
			}
			row.Set("rules", r)
			if err := e.App.Save(row); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"on": FuryOn(e.App), "rules": FuryRules(e.App)})
		}).Bind(person)

		// Preview: what would fire now with these rules (or the stored ones),
		// even with the feature off. To calibrate with real data before anything
		// glows. The global lead's: sees what all the teams they lead have.
		se.Router.POST("/api/fury/preview", func(e *core.RequestEvent) error {
			if !isGlobalLead(e.Auth) {
				err := i18n.Errorf("the preview belongs to the global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			var body struct {
				Rules *fury.Rules `json:"rules"`
			}
			_ = e.BindBody(&body)
			r := FuryRules(e.App)
			if body.Rules != nil {
				r = *body.Rules
			}
			if err := r.Validate(); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			b, err := allBoards(e, &r, false)
			if err != nil {
				return err
			}
			slug := map[string]string{}
			for _, w := range b.Workspaces {
				slug[w.ID] = w.Slug
			}
			items := []FuryPreviewItem{}
			counts := map[string]int{"thread": 0, "bubble": 0}
			levels := [4]int{}
			for _, x := range b.Bubbles {
				if x.Fury != nil {
					items = append(items, FuryPreviewItem{Kind: "bubble", ID: x.ID, Name: x.Name, Workspace: slug[x.Workspace], Fury: x.Fury})
					counts["bubble"]++
					levels[x.Fury.Level.Level]++
				}
			}
			for _, x := range b.Threads {
				if x.Fury != nil {
					items = append(items, FuryPreviewItem{Kind: "thread", ID: x.ID, Name: x.Name, Workspace: slug[x.Workspace], Seq: x.Seq, Fury: x.Fury})
					counts["thread"]++
					levels[x.Fury.Level.Level]++
				}
			}
			sort.SliceStable(items, func(i, j int) bool { return items[i].Fury.Level.Level > items[j].Fury.Level.Level })
			return e.JSON(http.StatusOK, map[string]any{"counts": counts, "levels": levels, "items": items})
		}).Bind(person)
		return se.Next()
	})
}
