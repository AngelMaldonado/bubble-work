package dumper

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Tidying is what the model proposes for a team's themes.
type Tidying struct {
	Merges []struct {
		From string `json:"from"`
		Into string `json:"into"`
	} `json:"merges"`
	Renames []struct {
		Theme   string `json:"theme"`
		Label   string `json:"label"`
		Summary string `json:"summary"`
	} `json:"renames"`
}

var tidyTool = llm.Tool{Type: "function", Function: llm.ToolFunction{
	Name:        "reorganize",
	Description: "Merge themes that are one topic and rename those that drifted.",
	Parameters: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"merges": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
				"from": map[string]any{"type": "string"}, "into": map[string]any{"type": "string"},
			}, "required": []string{"from", "into"}}},
			"renames": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
				"theme": map[string]any{"type": "string"}, "label": map[string]any{"type": "string"}, "summary": map[string]any{"type": "string"},
			}, "required": []string{"theme", "label"}}},
		},
	},
}}

// locked says whether a person has a hand in a theme: they named or pinned it,
// or put an item in it. The Dumper never renames it nor merges it away.
func locked(app core.App, t *core.Record) bool {
	if t.GetBool("human") || t.GetBool("pinned") {
		return true
	}
	var n int
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM dump_items WHERE theme = {:t} AND label_human = TRUE").
		Bind(dbx.Params{"t": t.Id}).Row(&n)
	return n > 0
}

// Tidy merges and renames a team's themes, and drops the empty ones nobody
// touched. One model call; nothing changes when there is little to tidy.
func (rn *Runner) Tidy(ctx context.Context, team string) error {
	if !on(rn.App, team) || team == "" {
		return nil
	}
	ai, _ := llm.LoadConfig(rn.App)
	if !ai.Ready() {
		return nil
	}
	defer rn.Work(team)()
	rows, err := rn.App.FindRecordsByFilter("dump_themes", "team = {:t}", "created", 0, 0, dbx.Params{"t": team})
	if err != nil {
		return err
	}
	byID := map[string]*core.Record{}
	type entry struct {
		ID      string   `json:"id"`
		Label   string   `json:"label"`
		Summary string   `json:"summary,omitempty"`
		Locked  bool     `json:"locked,omitempty"`
		Items   []string `json:"items"`
	}
	list := []entry{}
	for _, t := range rows {
		items, _ := rn.App.FindRecordsByFilter("dump_items", "theme = {:t}", "-created", 25, 0, dbx.Params{"t": t.Id})
		lk := locked(rn.App, t)
		if len(items) == 0 && !lk {
			_ = rn.App.Delete(t)
			continue
		}
		byID[t.Id] = t
		e := entry{ID: t.Id, Label: t.GetString("label"), Summary: t.GetString("summary"), Locked: lk, Items: []string{}}
		for _, it := range items {
			title := it.GetString("title")
			if title == "" {
				title = it.GetString("note")
			}
			e.Items = append(e.Items, title)
		}
		list = append(list, e)
	}
	setLastRun(rn.App, team, rn.now())
	if len(list) < 2 {
		return nil
	}
	name := team
	if t, err := rn.App.FindRecordById("teams", team); err == nil {
		name = t.GetString("name")
	}
	input, _ := json.Marshal(map[string]any{"themes": list})
	var out Tidying
	cfg := LoadConfig(rn.App)
	if err := rn.chat(ai).Call(ctx, cfg.model(ai), []llm.Message{
		{Role: "system", Content: strings.ReplaceAll(bubble.SystemPrompt(rn.App, "dumper_reorg"), "{{team}}", name)},
		{Role: "user", Content: string(input)},
	}, tidyTool, &out); err != nil {
		rn.done(team, err)
		return err
	}
	rn.done(team, nil)
	gone := map[string]bool{}
	for _, m := range out.Merges {
		from, into := byID[m.From], byID[m.Into]
		if from == nil || into == nil || from.Id == into.Id || gone[from.Id] || gone[into.Id] || locked(rn.App, from) {
			continue
		}
		if _, err := rn.App.DB().NewQuery("UPDATE {{dump_items}} SET [[theme]] = {:into} WHERE [[theme]] = {:from}").
			Bind(dbx.Params{"into": into.Id, "from": from.Id}).Execute(); err != nil {
			return err
		}
		if err := rn.App.Delete(from); err != nil {
			return err
		}
		gone[from.Id] = true
	}
	for _, rn2 := range out.Renames {
		t := byID[rn2.Theme]
		if t == nil || gone[t.Id] || locked(rn.App, t) || strings.TrimSpace(rn2.Label) == "" {
			continue
		}
		t.Set("label", firstRunes(strings.TrimSpace(rn2.Label), 80))
		if s := strings.TrimSpace(rn2.Summary); s != "" {
			t.Set("summary", firstRunes(s, 1000))
		}
		if err := rn.App.Save(t); err != nil {
			return err
		}
	}
	return nil
}
