package watcher

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/flow"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// A window that failed is tried again on the next passes, up to this many
// times; then the Watcher moves on, and the failure stays in its run.
const maxAttempts = 3

// Run statuses (`watch_runs.status`).
const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusSkipped = "skipped" // nothing moved in the window: no call was made
	StatusFailed  = "failed"
)

// Runner does the Watcher's passes. One at a time: a tick that finds a pass
// still running lets it be.
type Runner struct {
	App  core.App
	Tree *tree.Tree
	// Chat is the model. Nil talks to the instance's proxy (Settings → AI).
	Chat llm.Chatter
	// Now is the clock; nil is time.Now.
	Now func() time.Time

	mu sync.Mutex
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *Runner) chatter(ai llm.Config) llm.Chatter {
	if r.Chat != nil {
		return r.Chat
	}
	return llm.Client{BaseURL: ai.BaseURL, Key: ai.Key}
}

// Active says whether the Watcher works for a team: its switch and the fury's
// are on.
func Active(app core.App, team string) bool {
	return bubble.FeatureOn(app, team, "watcher") && bubble.FeatureOn(app, team, "fury")
}

// teamPeriods are the team's periods of its last two cycles, newest first;
// nil without a cycle.
func teamPeriods(team *core.Record, now time.Time) []flow.Period {
	anchor := team.GetDateTime("cycle_start")
	if anchor.IsZero() {
		return nil
	}
	return flow.Cycles(anchor.Time(), team.GetInt("cycle_weeks"), team.GetInt("cooldown_weeks"), now, 2)
}

// lastDone is where the team's last wrap-up ended: done, skipped, or given up.
func lastDone(app core.App, team string) time.Time {
	var row struct {
		End string `db:"end"`
	}
	err := app.DB().NewQuery(
		"SELECT MAX(window_end) AS end FROM watch_runs WHERE team = {:t} AND " +
			"(status IN ('done', 'skipped') OR (status = 'failed' AND attempts >= {:max}))",
	).Bind(dbx.Params{"t": team, "max": maxAttempts}).One(&row)
	if err != nil || row.End == "" {
		return time.Time{}
	}
	t, err := types.ParseDateTime(row.End)
	if err != nil {
		return time.Time{}
	}
	return t.Time()
}

// Pass wraps up every window due, for every team the Watcher works for.
// A team whose window fails stops there; the next pass tries it again.
func (r *Runner) Pass(ctx context.Context) {
	if !r.mu.TryLock() {
		return
	}
	defer r.mu.Unlock()
	ai, _ := llm.LoadConfig(r.App)
	if !ai.Ready() {
		return
	}
	cfg := LoadConfig(r.App)
	r.recover()
	teams, err := r.App.FindAllRecords("teams")
	if err != nil {
		return
	}
	now := r.now()
	for _, team := range teams {
		if !Active(r.App, team.Id) {
			continue
		}
		periods := teamPeriods(team, now)
		for _, w := range Due(periods, cfg.Every(), cfg.AtTime(), lastDone(r.App, team.Id), now) {
			if err := r.run(ctx, team, w, periods, cfg, ai, false); err != nil {
				break
			}
		}
	}
}

// WrapNow wraps up a team's work up to now, outside the schedule: first any
// window due, then from there to now. The next scheduled window starts where
// this one ends.
func (r *Runner) WrapNow(ctx context.Context, teamID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	ai, _ := llm.LoadConfig(r.App)
	if !ai.Ready() {
		return i18n.Errorf("the Watcher needs the instance's AI proxy: a global lead sets it in Settings → AI")
	}
	if !Active(r.App, teamID) {
		return i18n.Errorf("the Watcher is off for this team")
	}
	team, err := r.App.FindRecordById("teams", teamID)
	if err != nil {
		return err
	}
	cfg := LoadConfig(r.App)
	r.recover()
	now := r.now()
	periods := teamPeriods(team, now)
	for _, w := range Due(periods, cfg.Every(), cfg.AtTime(), lastDone(r.App, teamID), now) {
		if err := r.run(ctx, team, w, periods, cfg, ai, false); err != nil {
			return err
		}
	}
	if w := Upto(periods, lastDone(r.App, teamID), now); w != nil {
		return r.run(ctx, team, *w, periods, cfg, ai, true)
	}
	return nil
}

// WrapLast wraps up the last `days` days of a team by hand, as one window that
// ignores the schedule (and, unlike every other window, may cross a period's
// edge). For the dev demo, which needs a stretch with work in it; nothing
// else calls it.
func (r *Runner) WrapLast(ctx context.Context, teamID string, days int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	ai, _ := llm.LoadConfig(r.App)
	if !ai.Ready() {
		return i18n.Errorf("the Watcher needs the instance's AI proxy: a global lead sets it in Settings → AI")
	}
	if !Active(r.App, teamID) {
		return i18n.Errorf("the Watcher is off for this team")
	}
	team, err := r.App.FindRecordById("teams", teamID)
	if err != nil {
		return err
	}
	now := r.now()
	periods := teamPeriods(team, now)
	w := Window{Start: now.AddDate(0, 0, -days), End: now, Kind: flow.KindCycle, Number: 1}
	if len(periods) > 0 {
		w.Kind, w.Number = periods[0].Kind, periods[0].Number
	}
	return r.run(ctx, team, w, periods, LoadConfig(r.App), ai, true)
}

// recover: a run still "running" when a pass starts was cut by a restart.
func (r *Runner) recover() {
	_, _ = r.App.DB().NewQuery("UPDATE watch_runs SET status = 'failed', error = {:msg} WHERE status = 'running'").
		Bind(dbx.Params{"msg": i18n.T(bubble.InstanceLang(r.App), "the server stopped in the middle of the run")}).Execute()
}

// run wraps up one window of one team, recording it in `watch_runs`.
func (r *Runner) run(ctx context.Context, team *core.Record, w Window, periods []flow.Period, cfg Config, ai llm.Config, manual bool) error {
	row, err := r.App.FindFirstRecordByFilter("watch_runs", "team = {:t} && window_start = {:s}",
		dbx.Params{"t": team.Id, "s": stamp(w.Start)})
	if err != nil {
		col, err := r.App.FindCollectionByNameOrId("watch_runs")
		if err != nil {
			return err
		}
		row = core.NewRecord(col)
		row.Set("team", team.Id)
		row.Set("window_start", stamp(w.Start))
	}
	row.Set("window_end", stamp(w.End))
	row.Set("period_kind", w.Kind)
	row.Set("period_number", w.Number)
	row.Set("manual", manual)
	row.Set("status", StatusRunning)
	row.Set("attempts", row.GetInt("attempts")+1)
	row.Set("error", "")
	row.Set("started_at", stamp(r.now()))
	if err := r.App.Save(row); err != nil {
		return err
	}
	finish := func(status string, calls int, failure error) error {
		row.Set("status", status)
		row.Set("calls", calls)
		if failure != nil {
			row.Set("error", i18n.Render(failure, bubble.InstanceLang(r.App)))
		}
		row.Set("finished_at", stamp(r.now()))
		if err := r.App.Save(row); err != nil {
			return err
		}
		return failure
	}

	b, err := Gather(r.App, r.Tree, team.Id, w, periods)
	if err != nil {
		return finish(StatusFailed, 0, err)
	}
	if b.Empty() {
		return finish(StatusSkipped, 0, nil)
	}
	sum, err := Wrap(ctx, r.chatter(ai), model(cfg.ModelWrap, ai), bubble.SystemPrompt(r.App, "watcher_wrap"), b)
	if err != nil {
		slog.Warn("watcher: wrap-up failed", "team", team.Id, "err", err)
		return finish(StatusFailed, 1, err)
	}
	if err := r.report(row, team.Id, "", "team", w, sum.Summary, map[string]any{"people": sum.People}, time.Time{}); err != nil {
		return finish(StatusFailed, 1, err)
	}

	// The personalization, per team: each person's factor and the lead
	// summary. Even an empty assessment is saved: it replaces the last one, so
	// an old factor does not outlive the window that justified it.
	calls := 1
	rules := ruleFury(bubble.RuleLights(r.App, r.now()))
	as, called, err := Assess(ctx, r.chatter(ai), model(cfg.ModelAssess, ai), bubble.SystemPrompt(r.App, "watcher_assess"),
		b, sum, rules, cfg, bubble.InstanceLang(r.App))
	if called {
		calls++
	}
	if err != nil {
		slog.Warn("watcher: assessment failed", "team", team.Id, "err", err)
		return finish(StatusFailed, calls, err)
	}
	if err := r.report(row, team.Id, "", "assessment", w, "", map[string]any{"factors": as.Factors}, validUntil(w, cfg)); err != nil {
		return finish(StatusFailed, calls, err)
	}
	if as.LeadSummary != "" {
		if err := r.report(row, team.Id, "", "lead", w, as.LeadSummary, map[string]any{}, time.Time{}); err != nil {
			return finish(StatusFailed, calls, err)
		}
	}

	// Each member's message. One that fails does not undo the run: the light
	// is already right, and the run says who was left without one.
	failed, last := 0, error(nil)
	for _, p := range sum.People {
		teams := memberTeams(r.App, p.Person, team.Id, b, sum, cfg, r.now())
		if len(teams) == 0 {
			continue
		}
		calls++
		msg, err := Member(ctx, r.chatter(ai), model(cfg.ModelMember, ai), r.App, p.Person, teams, rules[p.Person], r.now())
		if err == nil && msg != "" {
			names := make([]string, 0, len(teams))
			for _, t := range teams {
				names = append(names, t.Team)
			}
			err = r.report(row, team.Id, p.Person, "member", w, msg, map[string]any{"teams": names}, time.Time{})
		}
		if err != nil {
			failed++
			last = err
			slog.Warn("watcher: member message failed", "person", p.Person, "err", err)
		}
	}
	if failed > 0 {
		row.Set("error", i18n.Sprintf(bubble.InstanceLang(r.App), "member messages failed for %d of %d people: %s",
			failed, len(sum.People), i18n.Render(last, bubble.InstanceLang(r.App))))
	}
	return finish(StatusDone, calls, nil)
}

// validUntil: a factor holds until the next wrap-up replaces it, with a
// margin for a slow pass. If none comes (the Watcher was switched off, the
// proxy broke), it lapses on its own.
func validUntil(w Window, cfg Config) time.Time {
	return w.End.Add(cfg.Every() + 2*time.Hour)
}

// report saves one of a run's outputs.
func (r *Runner) report(run *core.Record, team, person, kind string, w Window, body string, data any, validUntil time.Time) error {
	col, err := r.App.FindCollectionByNameOrId("watch_reports")
	if err != nil {
		return err
	}
	// A retried run replaces what it wrote before.
	if old, err := r.App.FindAllRecords("watch_reports", dbx.HashExp{"run": run.Id, "kind": kind, "person": person}); err == nil {
		for _, o := range old {
			_ = r.App.Delete(o)
		}
	}
	rep := core.NewRecord(col)
	rep.Set("run", run.Id)
	rep.Set("team", team)
	rep.Set("person", person)
	rep.Set("kind", kind)
	rep.Set("window_start", stamp(w.Start))
	rep.Set("window_end", stamp(w.End))
	rep.Set("body", body)
	rep.Set("data", data)
	if !validUntil.IsZero() {
		rep.Set("valid_until", stamp(validUntil))
	}
	return r.App.Save(rep)
}
