package dumper

import (
	"context"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Runner labels items and tidies themes. Chat and Embed are the models; nil
// talks to the instance's proxy (Settings → AI). Now is the clock (tests).
type Runner struct {
	App   core.App
	Chat  llm.Chatter
	Embed llm.Embedder
	Now   func() time.Time

	// What it is doing now, per team, for its avatar: how many labels or
	// tidyings are under way, and the last error (cleared by a success).
	// In memory: a restart finds it asleep.
	mu   sync.Mutex
	busy map[string]int
	errs map[string]Failure
}

// Failure is the last thing that went wrong for a team.
type Failure struct {
	Err error // translatable (i18n.Errorf) or raw
	At  time.Time
}

// Work marks the Dumper busy on a team until the returned func is called.
func (rn *Runner) Work(team string) func() {
	rn.mu.Lock()
	if rn.busy == nil {
		rn.busy = map[string]int{}
	}
	rn.busy[team]++
	rn.mu.Unlock()
	return func() {
		rn.mu.Lock()
		rn.busy[team]--
		rn.mu.Unlock()
	}
}

// done records how a step for a team ended.
func (rn *Runner) done(team string, err error) {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	if rn.errs == nil {
		rn.errs = map[string]Failure{}
	}
	if err != nil {
		rn.errs[team] = Failure{Err: err, At: rn.now().UTC()}
	} else {
		delete(rn.errs, team)
	}
}

// State is what the avatar shows for a team: how much is under way, and the
// last error if nothing has worked since.
func (rn *Runner) State(team string) (working int, failure *Failure) {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	if f, ok := rn.errs[team]; ok {
		failure = &f
	}
	return rn.busy[team], failure
}

func (rn *Runner) chat(ai llm.Config) llm.Chatter {
	if rn.Chat != nil {
		return rn.Chat
	}
	return llm.Client{BaseURL: ai.BaseURL, Key: ai.Key}
}

func (rn *Runner) embedder(ai llm.Config) llm.Embedder {
	if rn.Embed != nil {
		return rn.Embed
	}
	return llm.Client{BaseURL: ai.BaseURL, Key: ai.Key}
}

// CatchUp labels what is waiting in a team's Dump ("" is the bucket): never
// labelled, under three tries, not waiting for its transcription.
func (rn *Runner) CatchUp(ctx context.Context, team string, max int) int {
	if !on(rn.App, team) {
		return 0
	}
	rows, err := rn.App.FindRecordsByFilter("dump_items",
		"team = {:t} && labeled_at = '' && label_tries < {:n} && transcript_state != 'pending'",
		"created", max, 0, dbx.Params{"t": team, "n": labelTries})
	if err != nil {
		return 0
	}
	n := 0
	for _, r := range rows {
		if ctx.Err() != nil {
			break
		}
		if rn.Label(ctx, r.Id) == nil {
			n++
		}
	}
	return n
}

// due says whether a team's daily tidying is owed at `now`: today's time has
// passed and it has not run since.
func due(cfg Config, last, now time.Time) bool {
	day := now.UTC().Truncate(24 * time.Hour)
	at := day.Add(cfg.AtTime())
	if now.Before(at) {
		at = at.Add(-24 * time.Hour)
	}
	return last.Before(at)
}

// Pass is the cron's turn: catch up every Dump the Dumper works on, and tidy
// the teams whose time came.
func (rn *Runner) Pass(ctx context.Context) {
	cfg := LoadConfig(rn.App)
	rn.CatchUp(ctx, "", 30)
	teams, _ := rn.App.FindRecordsByFilter("teams", "id != ''", "", 0, 0)
	for _, t := range teams {
		if ctx.Err() != nil {
			return
		}
		if !on(rn.App, t.Id) {
			continue
		}
		rn.CatchUp(ctx, t.Id, 30)
		if due(cfg, lastRun(rn.App, t.Id), rn.now()) {
			if err := rn.Tidy(ctx, t.Id); err != nil {
				rn.App.Logger().Warn("dumper: could not tidy", "team", t.Id, "error", err)
			}
		}
	}
}

// hooks label a new item in the background, label a voice note once it has
// words, follow an item to its new team, and forget a deleted one's vector.
func (rn *Runner) hooks(app core.App) {
	later := func(id string) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			_ = rn.Label(ctx, id)
		}()
	}
	app.OnRecordAfterCreateSuccess("dump_items").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("transcript_state") != "pending" {
			later(e.Record.Id)
		}
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("dump_items").BindFunc(func(e *core.RecordEvent) error {
		r, was := e.Record, e.Record.Original()
		switch {
		case r.GetString("team") != was.GetString("team"):
			// Another team's Dump: its themes and repeats were the old team's.
			// (Saving here fires this hook again; by then there is nothing
			// left to reset.)
			vectors.move(r.Id, r.GetString("team"))
			stale := r.GetString("labeled_at") != "" || r.GetInt("label_tries") != 0 ||
				(!r.GetBool("label_human") && (r.GetString("theme") != "" || r.GetString("signal") != ""))
			if !stale {
				break
			}
			if !r.GetBool("label_human") {
				r.Set("theme", "")
				r.Set("signal", "")
			}
			r.Set("labeled_at", "")
			r.Set("label_tries", 0)
			if err := e.App.Save(r); err == nil {
				later(r.Id)
			}
		case r.GetString("transcript_state") == "done" && was.GetString("transcript_state") != "done":
			later(r.Id)
		}
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("dump_items").BindFunc(func(e *core.RecordEvent) error {
		vectors.remove(e.Record.Id)
		return e.Next()
	})
}
