package watcher

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Factor is the assessment of one person: −1, 0 or +1 over the rules' fury,
// why (said to them) and the threads that show it.
type Factor struct {
	Person string   `json:"person"`
	Factor int      `json:"factor"`
	Reason string   `json:"reason"`
	Refs   []string `json:"refs"`
}

// Assessment is the second step's answer for one team.
type Assessment struct {
	Factors     []Factor `json:"factors"`
	LeadSummary string   `json:"lead_summary"`
}

// RuleFury is what the rules already say of a person: their light's level
// and its reasons.
type RuleFury struct {
	Level   int      `json:"level"`
	Reasons []string `json:"reasons"`
}

type assessPerson struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Did      string    `json:"did"`
	Refs     []string  `json:"refs"`
	Findings []Finding `json:"findings"`
	Rules    RuleFury  `json:"rules"`
}

type assessInput struct {
	Team    string         `json:"team"`
	Period  string         `json:"period"`
	Summary string         `json:"summary"`
	People  []assessPerson `json:"people"`
}

func assessTool() llm.Tool {
	return llm.Tool{Type: "function", Function: llm.ToolFunction{
		Name:        "team_assessment",
		Description: "Each person's factor over their fury, and the lead summary if it was asked for.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"factors"},
			"properties": map[string]any{
				"factors": map[string]any{"type": "array", "items": map[string]any{
					"type":     "object",
					"required": []string{"person", "factor", "reason", "refs"},
					"properties": map[string]any{
						"person": map[string]any{"type": "string", "description": "the person's id from the input"},
						"factor": map[string]any{"type": "integer", "enum": []int{-1, 0, 1}},
						"reason": map[string]any{"type": "string", "description": "one sentence, addressed to the person"},
						"refs":   refsSchema,
					},
				}},
				"lead_summary": map[string]any{"type": "string", "description": "Markdown, only if asked for"},
			},
		},
	}}
}

// strictnessNames are the scale's words, in English source.
var strictnessNames = []string{"lenient", "relaxed", "balanced", "demanding", "strict"}

// assessPrompt fills the assessment prompt for a bundle, in a language.
func assessPrompt(prompt string, b Bundle, cfg Config, lang string) string {
	lead := i18n.T(lang, "Leave `lead_summary` empty: nobody asked for it.")
	if cfg.LeadSummary {
		lead = i18n.T(lang, "Also write `lead_summary`: Markdown for the team's leads and the global leads, the same for all of them. What shipped, what is at risk in the cycle and who may need help, in at most about 200 words, naming threads by their `ref`. It is about the work, not a ranking of people.")
	}
	strict := i18n.Sprintf(lang, "%d of 5 (%s)", cfg.Strictness, i18n.T(lang, strictnessNames[cfg.Strictness-1]))
	return strings.NewReplacer("{{strictness}}", strict, "{{lead_summary}}", lead).Replace(fill(prompt, b))
}

// Assess asks the model for each person's factor (and the lead summary when
// it is on), and keeps only what holds: people of the bundle, factors of −1,
// 0 or +1, and a non-zero factor only with a reason and at least one ref the
// bundle backs. In a cooldown there is no plan to drift from: every factor is
// 0, and the call is made only for the lead summary.
func Assess(ctx context.Context, chat llm.Chatter, model, prompt string, b Bundle, sum TeamSummary,
	rules map[string]RuleFury, cfg Config, lang string) (Assessment, bool, error) {
	cooldown := b.Window.Kind == "cooldown"
	if cooldown && !cfg.LeadSummary {
		return Assessment{Factors: []Factor{}}, false, nil
	}
	in := assessInput{Team: b.Team, Period: b.Period, Summary: sum.Summary, People: []assessPerson{}}
	names := map[string]string{}
	for _, p := range b.People {
		names[p.ID] = p.Name
	}
	for _, p := range sum.People {
		r := rules[p.Person]
		if r.Reasons == nil {
			r.Reasons = []string{}
		}
		in.People = append(in.People, assessPerson{ID: p.Person, Name: names[p.Person], Did: p.Did, Refs: p.Refs, Findings: p.Findings, Rules: r})
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return Assessment{}, false, err
	}
	msgs := []llm.Message{
		{Role: "system", Content: assessPrompt(prompt, b, cfg, lang)},
		{Role: "user", Content: string(raw)},
	}
	var out Assessment
	if err := chat.Call(ctx, model, msgs, assessTool(), &out); err != nil {
		return Assessment{}, true, err
	}
	return checkAssessment(out, b, cfg, cooldown), true, nil
}

// checkAssessment drops what the bundle does not back.
func checkAssessment(a Assessment, b Bundle, cfg Config, cooldown bool) Assessment {
	out := Assessment{Factors: []Factor{}}
	if cfg.LeadSummary {
		out.LeadSummary = strings.TrimSpace(a.LeadSummary)
	}
	if cooldown {
		return out
	}
	seen := map[string]bool{}
	for _, f := range a.Factors {
		if !b.Person(f.Person) || seen[f.Person] || f.Factor == 0 || f.Factor < -1 || f.Factor > 1 {
			continue
		}
		refs := []string{}
		for _, r := range f.Refs {
			if _, ok := b.Refs[strings.TrimSpace(r)]; ok {
				refs = append(refs, strings.TrimSpace(r))
			}
		}
		reason := strings.TrimSpace(f.Reason)
		if len(refs) == 0 || reason == "" {
			continue
		}
		seen[f.Person] = true
		out.Factors = append(out.Factors, Factor{Person: f.Person, Factor: f.Factor, Reason: reason, Refs: refs})
	}
	return out
}

// ruleFury is what the rules say of each person now (bubble.RuleLights).
func ruleFury(lights []bubble.FuryLight) map[string]RuleFury {
	out := make(map[string]RuleFury, len(lights))
	for _, l := range lights {
		out[l.Person] = RuleFury{Level: l.Level, Reasons: l.Reasons}
	}
	return out
}
