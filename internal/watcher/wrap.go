package watcher

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// Finding is a concern about a person's work, with the threads that show it.
type Finding struct {
	Text string   `json:"text"`
	Refs []string `json:"refs"`
}

// PersonWrap is what the wrapper says of one person.
type PersonWrap struct {
	Person   string    `json:"person"`
	Did      string    `json:"did"`
	Refs     []string  `json:"refs"`
	Findings []Finding `json:"findings"`
}

// TeamSummary is the wrapper's answer: prose for leads and the next step, and
// what each person did, with citations.
type TeamSummary struct {
	Summary string       `json:"summary"`
	People  []PersonWrap `json:"people"`
}

var refsSchema = map[string]any{"type": "array", "items": map[string]any{"type": "string"},
	"description": "thread refs from the input (project#number)"}

// summaryTool is how the wrapper answers.
func summaryTool() llm.Tool {
	return llm.Tool{Type: "function", Function: llm.ToolFunction{
		Name:        "team_summary",
		Description: "The wrap-up of the team's window.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []string{"summary", "people"},
			"properties": map[string]any{
				"summary": map[string]any{"type": "string", "description": "Markdown, at most about 250 words"},
				"people": map[string]any{"type": "array", "items": map[string]any{
					"type":     "object",
					"required": []string{"person", "did"},
					"properties": map[string]any{
						"person": map[string]any{"type": "string", "description": "the person's id from the input"},
						"did":    map[string]any{"type": "string"},
						"refs":   refsSchema,
						"findings": map[string]any{"type": "array", "items": map[string]any{
							"type":     "object",
							"required": []string{"text", "refs"},
							"properties": map[string]any{
								"text": map[string]any{"type": "string"},
								"refs": refsSchema,
							},
						}},
					},
				}},
			},
		},
	}}
}

// fill puts a bundle's values in a prompt's placeholders.
func fill(prompt string, b Bundle) string {
	return strings.NewReplacer("{{team}}", b.Team, "{{from}}", b.From, "{{to}}", b.To, "{{period}}", b.Period).Replace(prompt)
}

// Wrap asks the model for the team's wrap-up and keeps only what the bundle
// backs: people of the bundle, refs of its threads, findings with at least one
// of them. What the model makes up does not reach the next step.
func Wrap(ctx context.Context, chat llm.Chatter, model, prompt string, b Bundle) (TeamSummary, error) {
	input, err := json.Marshal(b)
	if err != nil {
		return TeamSummary{}, err
	}
	msgs := []llm.Message{
		{Role: "system", Content: fill(prompt, b)},
		{Role: "user", Content: string(input)},
	}
	var out TeamSummary
	if err := chat.Call(ctx, model, msgs, summaryTool(), &out); err != nil {
		return TeamSummary{}, err
	}
	return clean(out, b), nil
}

// clean drops what the bundle does not back.
func clean(s TeamSummary, b Bundle) TeamSummary {
	keep := func(refs []string) []string {
		out := []string{}
		for _, r := range refs {
			if _, ok := b.Refs[strings.TrimSpace(r)]; ok {
				out = append(out, strings.TrimSpace(r))
			}
		}
		return out
	}
	out := TeamSummary{Summary: strings.TrimSpace(s.Summary), People: []PersonWrap{}}
	seen := map[string]bool{}
	for _, p := range s.People {
		if !b.Person(p.Person) || seen[p.Person] {
			continue
		}
		seen[p.Person] = true
		pw := PersonWrap{Person: p.Person, Did: strings.TrimSpace(p.Did), Refs: keep(p.Refs), Findings: []Finding{}}
		for _, f := range p.Findings {
			if refs := keep(f.Refs); len(refs) > 0 && strings.TrimSpace(f.Text) != "" {
				pw.Findings = append(pw.Findings, Finding{Text: strings.TrimSpace(f.Text), Refs: refs})
			}
		}
		out.People = append(out.People, pw)
	}
	return out
}
