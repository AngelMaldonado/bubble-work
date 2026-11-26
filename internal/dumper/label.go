package dumper

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// one label at a time per item: a capture, a transcription and the cron may
// all ask for it.
var labeling sync.Map

// Kinds are what an item can be.
var Kinds = []string{"bug", "request", "idea", "question", "chore"}

// labelTries: an item that failed this many times waits for a person.
const labelTries = 3

// How close a neighbour has to be to be shown to the model as a possible
// repeat (cosine, with normalized vectors).
const nearEnough = 0.55

// Label is what the model says of an item.
type Label struct {
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Summary  string `json:"summary"`
	Team     string `json:"team"`
	SameAs   string `json:"same_as"`
	Theme    string `json:"theme"`
	NewTheme *struct {
		Label   string `json:"label"`
		Summary string `json:"summary"`
	} `json:"new_theme"`
}

var labelTool = llm.Tool{Type: "function", Function: llm.ToolFunction{
	Name:        "label_item",
	Description: "Describe the new Dump item.",
	Parameters: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"title":   map[string]any{"type": "string", "description": "one short line"},
			"kind":    map[string]any{"type": "string", "enum": Kinds},
			"summary": map[string]any{"type": "string", "description": "one or two sentences"},
			"team":    map[string]any{"type": "string", "description": "id of the team it belongs to, or empty"},
			"same_as": map[string]any{"type": "string", "description": "id of a neighbour saying the same thing, or empty"},
			"theme":   map[string]any{"type": "string", "description": "id of the existing theme it fits, or empty"},
			"new_theme": map[string]any{"type": "object", "properties": map[string]any{
				"label":   map[string]any{"type": "string"},
				"summary": map[string]any{"type": "string"},
			}},
		},
		"required": []string{"title", "kind", "summary"},
	},
}}

type ref struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Theme string `json:"theme,omitempty"`
}

type themeRef struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Summary string `json:"summary,omitempty"`
	Items   int    `json:"items"`
}

var images = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)

// itemText is what is read of an item: its note and its body, without image
// links, capped.
func itemText(r *core.Record, max int) string {
	text := strings.TrimSpace(r.GetString("note") + "\n\n" + images.ReplaceAllString(r.GetString("body"), ""))
	if rs := []rune(text); len(rs) > max {
		text = string(rs[:max]) + "…"
	}
	return text
}

// on says whether the Dumper works on a team's Dump ("" is the bucket: the
// department's switch).
func on(app core.App, team string) bool { return bubble.FeatureOn(app, team, "dumper") }

// Label describes one item: title, kind, summary, the team it seems to belong
// to, whether it repeats a neighbour, and its theme. What a person set (the
// kind, the theme, a repeat) is not touched.
func (rn *Runner) Label(ctx context.Context, id string) error {
	if _, busy := labeling.LoadOrStore(id, true); busy {
		return nil
	}
	defer labeling.Delete(id)
	r, err := rn.App.FindRecordById("dump_items", id)
	if err != nil {
		return err
	}
	// Labelled already: the capture hook, a transcription and the cron may
	// all ask; a relabel clears `labeled_at` first.
	if r.GetString("labeled_at") != "" {
		return nil
	}
	team := r.GetString("team")
	if !on(rn.App, team) {
		return nil
	}
	// A voice note is described once it has words.
	if r.GetString("transcript_state") == "pending" {
		return nil
	}
	ai, _ := llm.LoadConfig(rn.App)
	if !ai.Ready() {
		return nil
	}
	defer rn.Work(team)()
	cfg := LoadConfig(rn.App)
	lang := bubble.InstanceLang(rn.App)

	// Neighbours: by meaning when there are vectors, else the latest items.
	var vec []float32
	neighbours := []ref{}
	seen := map[string]*core.Record{}
	if cfg.EmbedModel != "" {
		short := strings.TrimSpace(r.GetString("note") + "\n" + firstRunes(images.ReplaceAllString(r.GetString("body"), ""), 400))
		vs, err := rn.embedder(ai).Embed(ctx, cfg.EmbedModel, cfg.EmbedDims, []string{short})
		if err == nil && len(vs) == 1 && len(vs[0]) > 0 {
			vec = vs[0]
			for _, h := range vectors.near(rn.App, team, vec, 8, nearEnough, r.Id) {
				if n, err := rn.App.FindRecordById("dump_items", h.ID); err == nil && n.GetString("team") == team {
					seen[n.Id] = n
				}
			}
		} else if err != nil {
			rn.App.Logger().Warn("dumper: could not embed", "idea", r.Id, "error", err)
		}
	}
	if vec == nil {
		rows, _ := rn.App.FindRecordsByFilter("dump_items", "team = {:t} && id != {:id} && labeled_at != ''",
			"-created", 15, 0, dbx.Params{"t": team, "id": r.Id})
		for _, n := range rows {
			seen[n.Id] = n
		}
	}
	themes := map[string]*core.Record{}
	themeList := []themeRef{}
	if team != "" {
		rows, _ := rn.App.FindRecordsByFilter("dump_themes", "team = {:t}", "-updated", 60, 0, dbx.Params{"t": team})
		for _, t := range rows {
			themes[t.Id] = t
			var n int
			_ = rn.App.DB().NewQuery("SELECT COUNT(*) FROM dump_items WHERE theme = {:t}").Bind(dbx.Params{"t": t.Id}).Row(&n)
			themeList = append(themeList, themeRef{ID: t.Id, Label: t.GetString("label"), Summary: t.GetString("summary"), Items: n})
		}
	}
	for _, n := range seen {
		title := n.GetString("title")
		if title == "" {
			title = n.GetString("note")
		}
		th := ""
		if t, ok := themes[n.GetString("theme")]; ok {
			th = t.GetString("label")
		}
		neighbours = append(neighbours, ref{ID: n.Id, Title: title, Theme: th})
	}
	teamList := []map[string]string{}
	ts, _ := rn.App.FindRecordsByFilter("teams", "personal = false", "name", 0, 0)
	for _, t := range ts {
		teamList = append(teamList, map[string]string{"id": t.Id, "name": t.GetString("name")})
	}
	teamName := i18n.Sprintf(lang, "the global bucket")
	if t, err := rn.App.FindRecordById("teams", team); err == nil {
		teamName = t.GetString("name")
	}

	input, _ := json.Marshal(map[string]any{
		"item":       map[string]any{"id": r.Id, "text": itemText(r, 3000), "from": r.GetString("source_from"), "source": r.GetString("source")},
		"neighbours": neighbours, "themes": themeList, "teams": teamList,
	})
	system := strings.ReplaceAll(bubble.SystemPrompt(rn.App, "dumper_label"), "{{team}}", teamName)
	var out Label
	err = rn.chat(ai).Call(ctx, cfg.model(ai), []llm.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: string(input)},
	}, labelTool, &out)
	r.Set("label_tries", r.GetInt("label_tries")+1)
	rn.done(team, err)
	if err != nil {
		_ = rn.App.Save(r)
		rn.App.Logger().Warn("dumper: could not label", "idea", r.Id, "tries", r.GetInt("label_tries"), "error", err)
		return err
	}

	r.Set("title", firstRunes(strings.TrimSpace(out.Title), 160))
	r.Set("summary", firstRunes(strings.TrimSpace(out.Summary), 600))
	r.Set("suggested_team", "")
	for _, t := range teamList {
		if t["id"] == out.Team && out.Team != team {
			r.Set("suggested_team", out.Team)
		}
	}
	if !r.GetBool("label_human") {
		if contains(Kinds, out.Kind) {
			r.Set("kind", out.Kind)
		}
		theme := ""
		if _, ok := themes[out.Theme]; ok {
			theme = out.Theme
		}
		// A repeat joins the signal of what it repeats, and its theme.
		if head, ok := seen[out.SameAs]; ok {
			if h := head.GetString("signal"); h != "" {
				r.Set("signal", h)
			} else {
				r.Set("signal", head.Id)
			}
			if t := head.GetString("theme"); t != "" {
				theme = t
			}
		}
		if theme == "" && team != "" && out.NewTheme != nil && strings.TrimSpace(out.NewTheme.Label) != "" {
			t, err := newTheme(rn.App, team, out.NewTheme.Label, out.NewTheme.Summary)
			if err == nil {
				theme = t.Id
			}
		}
		if theme != "" || r.GetString("theme") == "" {
			r.Set("theme", theme)
		}
	}
	r.Set("labeled_at", rn.now().UTC())
	if err := rn.App.Save(r); err != nil {
		return err
	}
	if vec != nil {
		_ = vectors.put(rn.App, team, r.Id, cfg.EmbedModel, vec)
	}
	if t, ok := themes[r.GetString("theme")]; ok {
		_ = rn.App.Save(t) // its `updated` says it moved
	}
	return nil
}

func newTheme(app core.App, team, label, summary string) (*core.Record, error) {
	col, err := app.FindCollectionByNameOrId("dump_themes")
	if err != nil {
		return nil, err
	}
	t := core.NewRecord(col)
	t.Set("team", team)
	t.Set("label", firstRunes(strings.TrimSpace(label), 80))
	t.Set("summary", firstRunes(strings.TrimSpace(summary), 1000))
	return t, app.Save(t)
}

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (rn *Runner) now() time.Time {
	if rn.Now != nil {
		return rn.Now()
	}
	return time.Now()
}
