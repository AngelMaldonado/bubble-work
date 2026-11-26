package devdemo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/watcher"
)

// The demo AI: an OpenAI-compatible "model" inside the dev server, so the
// Watcher (and Grill Me) run end to end without a proxy or a key. It is not
// clever: it reads what it was given and writes it back plausibly, citing the
// real threads, in the prompt's language and, for a member, in their style.
//
// What it writes is model output, data in the prompt's language: like a
// model, it carries its own phrases per language instead of the UI catalogue.

const fakeKey = "demo-key"

type chatReq struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	} `json:"messages"`
	ToolChoice *struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tool_choice"`
}

func text(c any) string {
	if s, ok := c.(string); ok {
		return s
	}
	return ""
}

func fakeModels(e *core.RequestEvent) error {
	if e.Request.Header.Get("Authorization") != "Bearer "+fakeKey {
		return e.JSON(http.StatusUnauthorized, map[string]any{"error": map[string]string{"message": "invalid api key"}})
	}
	return e.JSON(http.StatusOK, map[string]any{"data": []map[string]string{{"id": "demo-model"}}})
}

// fakeTranscribe stands in for Whisper: it says how long the voice note was.
func fakeTranscribe(e *core.RequestEvent) error {
	if e.Request.Header.Get("Authorization") != "Bearer "+fakeKey {
		return e.JSON(http.StatusUnauthorized, map[string]any{"error": map[string]string{"message": "invalid api key"}})
	}
	_, h, err := e.Request.FormFile("file")
	if err != nil {
		return e.JSON(http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "no file"}})
	}
	return e.JSON(http.StatusOK, map[string]any{"text": fmt.Sprintf(
		"Demo transcript of a voice note (%d KB): the export to PDF is slow again, three customers mentioned it this week.", h.Size/1024+1)})
}

func fakeChat(e *core.RequestEvent) error {
	if e.Request.Header.Get("Authorization") != "Bearer "+fakeKey {
		return e.JSON(http.StatusUnauthorized, map[string]any{"error": map[string]string{"message": "invalid api key"}})
	}
	var req chatReq
	if err := json.NewDecoder(e.Request.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
		return e.JSON(http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "bad request"}})
	}
	system := text(req.Messages[0].Content)
	last := text(req.Messages[len(req.Messages)-1].Content)
	es := strings.HasPrefix(system, "Eres") || strings.Contains(system, "Escribe en español")
	msg := map[string]any{"role": "assistant", "content": ""}
	call := func(name string, args any) {
		raw, _ := json.Marshal(args)
		msg["tool_calls"] = []any{map[string]any{"id": name + "-1", "type": "function",
			"function": map[string]any{"name": name, "arguments": string(raw)}}}
	}
	switch {
	case req.ToolChoice != nil && req.ToolChoice.Function.Name == "team_summary":
		call("team_summary", summarize(last, es))
	case req.ToolChoice != nil && req.ToolChoice.Function.Name == "team_assessment":
		call("team_assessment", assess(last, es))
	case req.ToolChoice != nil && req.ToolChoice.Function.Name == "label_item":
		call("label_item", labelItem(last))
	case req.ToolChoice != nil && req.ToolChoice.Function.Name == "edit_text":
		call("edit_text", editText(last, es))
	case req.ToolChoice != nil && req.ToolChoice.Function.Name == "name_chat":
		call("name_chat", map[string]any{"title": chatName(last)})
	case req.ToolChoice != nil && req.ToolChoice.Function.Name == "reorganize":
		call("reorganize", map[string]any{}) // the demo leaves the themes as they are
	case strings.Contains(system, "{{soul}}") || strings.Contains(system, "SOUL") || strings.Contains(system, "Cómo le hablas") || strings.Contains(system, "How you talk to them"):
		msg["content"] = memberMessage(system, last, es)
	default:
		if es {
			msg["content"] = "Soy la IA de demostración del servidor de desarrollo: no pienso, sólo contesto para que la pantalla tenga algo."
		} else {
			msg["content"] = "I am the dev server's demo AI: I do not think, I only answer so the screen has something."
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"id": "demo", "object": "chat.completion", "model": req.Model,
		"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": "stop"}}})
}

func say(es bool, en, sp string) string {
	if es {
		return sp
	}
	return en
}

// summarize answers `team_summary` from the gathered bundle: the busiest
// threads, and per person what they touched and what stayed quiet.
func summarize(input string, es bool) map[string]any {
	var b watcher.Bundle
	_ = json.Unmarshal([]byte(input), &b)
	var sb strings.Builder
	fmt.Fprintf(&sb, say(es, "**%d threads moved** in %s.\n\n", "**%d hilos se movieron** en %s.\n\n"), len(b.Threads), b.Team)
	for i, t := range b.Threads {
		if i == 5 {
			break
		}
		fmt.Fprintf(&sb, "- `%s` %s: %s\n", t.Ref, t.Name, t.Group)
	}
	if len(b.Quiet) > 0 {
		fmt.Fprintf(&sb, say(es, "\n%d planned threads did not move.\n", "\n%d hilos planeados no se movieron.\n"), len(b.Quiet))
	}
	people := []any{}
	for _, p := range b.People {
		refs, names := []string{}, []string{}
		for _, t := range b.Threads {
			if involved(t.Assignees, t.Events, t.Comments, p.Name) {
				refs, names = append(refs, t.Ref), append(names, t.Name)
			}
		}
		findings := []any{}
		for _, q := range b.Quiet {
			if contains(q.Assignees, p.Name) {
				findings = append(findings, map[string]any{"text": say(es, q.Name+" is planned for the cycle and did not move.",
					q.Name+" está planeado para el ciclo y no se movió."), "refs": []string{q.Ref}})
			}
		}
		for _, t := range b.Threads {
			for _, c := range t.Comments {
				if strings.Contains(c, p.Name) && (strings.Contains(strings.ToLower(c), "block") || strings.Contains(strings.ToLower(c), "bloque")) {
					findings = append(findings, map[string]any{"text": say(es, "A blocker shows only in the comments of "+t.Name+".",
						"Un bloqueo aparece sólo en los comentarios de "+t.Name+"."), "refs": []string{t.Ref}})
				}
			}
		}
		if len(refs) == 0 && len(findings) == 0 {
			continue
		}
		did := say(es, "Worked on "+strings.Join(names, ", ")+".", "Trabajó en "+strings.Join(names, ", ")+".")
		if len(names) == 0 {
			did = say(es, "Nothing of theirs moved.", "Nada suyo se movió.")
		}
		people = append(people, map[string]any{"person": p.ID, "did": did, "refs": refs, "findings": findings})
	}
	return map[string]any{"summary": sb.String(), "people": people}
}

// assess answers `team_assessment`: +1 for whoever has a finding, −1 for
// whoever the rules flag hard while their work moves; the lead summary when
// asked.
func assess(input string, es bool) map[string]any {
	var in struct {
		Summary string `json:"summary"`
		People  []struct {
			ID       string            `json:"id"`
			Name     string            `json:"name"`
			Refs     []string          `json:"refs"`
			Findings []watcher.Finding `json:"findings"`
			Rules    watcher.RuleFury  `json:"rules"`
		} `json:"people"`
	}
	_ = json.Unmarshal([]byte(input), &in)
	factors := []any{}
	risk := []string{}
	for _, p := range in.People {
		switch {
		case len(p.Findings) > 0:
			factors = append(factors, map[string]any{"person": p.ID, "factor": 1, "reason": p.Findings[0].Text, "refs": p.Findings[0].Refs})
			risk = append(risk, fmt.Sprintf("- %s: %s", p.Name, p.Findings[0].Text))
		case p.Rules.Level >= 2 && len(p.Refs) > 0:
			factors = append(factors, map[string]any{"person": p.ID, "factor": -1,
				"reason": say(es, "The rules flag it, but your work on it is moving.", "Las reglas lo marcan, pero tu trabajo en eso avanza."), "refs": p.Refs[:1]})
		}
	}
	lead := in.Summary
	if len(risk) > 0 {
		lead += say(es, "\n\n**At risk**\n\n", "\n\n**En riesgo**\n\n") + strings.Join(risk, "\n")
	}
	return map[string]any{"factors": factors, "lead_summary": lead}
}

// decorations: how each catalogue style dresses the same facts.
var decorations = map[string][2]string{
	"creative": {"💡 ", ""},
	"kawaii":   {"", " (◕‿◕)★ ♪"},
	"catgirl":  {"", " nya~ ฅ^•ﻌ•^ฅ"},
	"pirate":   {"Arrr! ", " Yo-ho-ho!"},
	"surfer":   {"", " 🤙"},
}

// memberMessage answers a member's wrap-up: their facts, dressed in the style
// the prompt carries.
func memberMessage(system, input string, es bool) string {
	var in struct {
		Teams []struct {
			Team string             `json:"team"`
			You  watcher.PersonWrap `json:"you"`
		} `json:"teams"`
		Watcher *struct {
			Factor int    `json:"factor"`
			Reason string `json:"reason"`
		} `json:"watcher"`
	}
	_ = json.Unmarshal([]byte(input), &in)
	style := "own"
	for _, s := range watcher.Souls {
		if strings.Contains(system, s.In("en").Text) || strings.Contains(system, s.In("es").Text) {
			style = s.Key
		}
	}
	lines := []string{}
	for _, t := range in.Teams {
		lines = append(lines, fmt.Sprintf("**%s**: %s", t.Team, t.You.Did))
		for _, f := range t.You.Findings {
			lines = append(lines, "- "+f.Text)
		}
	}
	if in.Watcher != nil {
		if in.Watcher.Factor > 0 {
			lines = append(lines, say(es, "I raised your light one level: ", "Subí tu semáforo un nivel: ")+in.Watcher.Reason)
		} else {
			lines = append(lines, say(es, "I lowered your light one level: ", "Bajé tu semáforo un nivel: ")+in.Watcher.Reason)
		}
	}
	lines = append(lines, say(es, "Next: pick up what is planned and still quiet.", "Lo siguiente: retoma lo planeado que sigue quieto."))
	body := strings.Join(lines, "\n\n")
	switch style {
	case "hype":
		return strings.ToUpper(body) + " ¡¡VAMOOOS!!"
	case "uwu":
		return strings.NewReplacer("r", "w", "l", "w", "R", "W", "L", "W").Replace(body) + " uwu~"
	case "technical":
		return "```text\n" + body + "\n```"
	case "teacher":
		return say(es, "Here is why it matters:\n\n", "Te explico por qué importa:\n\n") + body
	case "shakespeare":
		return say(es, "Lo, good friend:\n\n", "Hete aquí, buen amigo:\n\n") + body
	case "noir":
		return say(es, "The rain hit the window. ", "La lluvia golpeaba la ventana. ") + body
	case "philosopher":
		return body + say(es, "\n\nBut what is a plan, if not a promise?", "\n\n¿Pero qué es un plan, sino una promesa?")
	case "helpful":
		return say(es, "Nice work! ", "¡Buen trabajo! ") + body
	case "own":
		return say(es, "_(your own style)_\n\n", "_(tu propio estilo)_\n\n") + body
	}
	if d, ok := decorations[style]; ok {
		return d[0] + body + d[1]
	}
	return body
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func involved(assignees, events, comments []string, name string) bool {
	if contains(assignees, name) {
		return true
	}
	for _, l := range append(append([]string{}, events...), comments...) {
		if strings.Contains(l, " "+name+" ") || strings.Contains(l, " "+name+":") {
			return true
		}
	}
	return false
}

// editText answers "Edit with AI": it does not understand the request, so
// it keeps the text and adds a visible line, enough to see the proposal, the
// diff and the apply/revert buttons work. A marked passage (⟦…⟧) is what
// gets the line; otherwise the whole document.
func editText(input string, es bool) map[string]any {
	doc := input
	if _, rest, ok := strings.Cut(input, "<document>\n"); ok {
		doc, _, _ = strings.Cut(rest, "\n</document>")
	}
	note := say(es, "Edited by the demo AI: it does not really understand, it only shows how a proposal looks.",
		"Editado por la IA demo: no entiende de verdad, sólo muestra cómo se ve una propuesta.")
	text := strings.TrimRight(doc, "\n") + "\n\n" + note
	if _, rest, ok := strings.Cut(doc, "⟦"); ok {
		passage, _, _ := strings.Cut(rest, "⟧")
		text = strings.TrimRight(passage, " ") + " ✨ " + say(es, "(the demo AI was here)", "(la IA demo pasó por aquí)")
	}
	return map[string]any{"text": text, "message": say(es, "Done! The demo AI marked the text so you can see the change.", "¡Listo! La IA demo marcó el texto para que veas el cambio.")}
}

// chatName names a chat the way the demo can: the first words of what was
// asked, without the answer that follows the separator.
func chatName(asked string) string {
	asked, _, _ = strings.Cut(asked, "\n\n---\n\n")
	ws := strings.Fields(asked)
	if len(ws) > 5 {
		ws = ws[:5]
	}
	name := strings.TrimRight(strings.Join(ws, " "), ".,;:!?")
	if name == "" {
		return "Chat"
	}
	return name
}
