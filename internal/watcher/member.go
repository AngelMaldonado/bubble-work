package watcher

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

// The member message: the last step, per person. It is written in the run
// (ready when they click the AI head), from the newest wrap-up of each of
// their teams, the Watcher's factor, the rules' light, and their soul. One
// message per person: the one this run's team triggered covers all their
// teams.

type memberTeam struct {
	Team    string     `json:"team"`
	Period  string     `json:"period"`
	From    string     `json:"from"`
	To      string     `json:"to"`
	Summary string     `json:"summary"`
	You     PersonWrap `json:"you"`
}

type memberInput struct {
	Teams   []memberTeam `json:"teams"`
	Watcher *struct {
		Factor int      `json:"factor"`
		Reason string   `json:"reason"`
		Refs   []string `json:"refs"`
	} `json:"watcher"`
	Rules RuleFury `json:"rules"`
}

// memberTeams is the newest wrap-up of each team the Watcher works for that
// speaks of the person, as long as it is recent (two windows): the team of
// this run first, with what it just wrote.
func memberTeams(app core.App, person, team string, b Bundle, sum TeamSummary, cfg Config, now time.Time) []memberTeam {
	out := []memberTeam{}
	for _, p := range sum.People {
		if p.Person == person {
			out = append(out, memberTeam{Team: b.Team, Period: b.Period, From: b.From, To: b.To, Summary: sum.Summary, You: p})
		}
	}
	since := now.Add(-2 * cfg.Every())
	rows, err := app.FindRecordsByFilter("watch_reports", "kind = 'team' && team != {:t} && window_end > {:s}",
		"-window_end", 0, 0, dbx.Params{"t": team, "s": stamp(since)})
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, r := range rows {
		t := r.GetString("team")
		if seen[t] || !Active(app, t) {
			continue
		}
		seen[t] = true
		var data struct {
			People []PersonWrap `json:"people"`
		}
		if r.UnmarshalJSONField("data", &data) != nil {
			continue
		}
		for _, p := range data.People {
			if p.Person != person {
				continue
			}
			run, _ := app.FindRecordById("watch_runs", r.GetString("run"))
			w := Window{Start: r.GetDateTime("window_start").Time(), End: r.GetDateTime("window_end").Time()}
			if run != nil {
				w.Kind, w.Number = run.GetString("period_kind"), run.GetInt("period_number")
			}
			out = append(out, memberTeam{
				Team: bubble.TeamRefOf(app, t).Name, Period: PeriodLabel(w),
				From: w.Start.UTC().Format("2006-01-02 15:04 UTC"), To: w.End.UTC().Format("2006-01-02 15:04 UTC"),
				Summary: r.GetString("body"), You: p,
			})
		}
	}
	return out
}

// memberPrompt is the prompt in the person's language: the one in force (a
// lead may have edited it) when they read the instance's language, the
// built-in one of theirs otherwise.
func memberPrompt(app core.App, lang string) string {
	if lang == bubble.InstanceLang(app) {
		return bubble.SystemPrompt(app, "watcher_member")
	}
	return prompts.Text(lang, "watcher-member.md")
}

// Member writes one person's message. Empty when there is nothing to say.
func Member(ctx context.Context, chat llm.Chatter, model string, app core.App, person string, teams []memberTeam,
	rules RuleFury, now time.Time) (string, error) {
	if len(teams) == 0 {
		return "", nil
	}
	prefs := prefsOf(app, person)
	lang := langOf(app, prefs)
	name := "you"
	if u, err := app.FindRecordById("users", person); err == nil {
		name = bubble.PersonName(u)
	}
	in := memberInput{Teams: teams, Rules: rules}
	if in.Rules.Reasons == nil {
		in.Rules.Reasons = []string{}
	}
	if n, ok := bubble.WatcherNoteOf(app, person, now); ok {
		refs := []string{}
		for _, t := range n.Threads {
			refs = append(refs, t.Ref)
		}
		in.Watcher = &struct {
			Factor int      `json:"factor"`
			Reason string   `json:"reason"`
			Refs   []string `json:"refs"`
		}{n.Factor, n.Reason, refs}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	from, to := teams[0].From, teams[0].To
	sys := strings.NewReplacer("{{person}}", name, "{{from}}", from, "{{to}}", to, "{{soul}}", soulOf(prefs, lang)).
		Replace(memberPrompt(app, lang))
	reply, err := chat.Chat(ctx, model, []llm.Message{{Role: "system", Content: sys}, {Role: "user", Content: string(raw)}}, nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply.Content), nil
}
