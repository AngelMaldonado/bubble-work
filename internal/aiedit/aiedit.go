// Package aiedit is "Edit with AI": a person asks for a change to a Markdown
// document (or to a passage they selected) and the instance's model proposes
// it. It never writes: the screen shows the proposal against the text, and
// the person applies it (through the same save as typing it would) or
// reverts it. So nothing here touches heat, history or permissions: it only
// transforms text the person already has in front of them.
package aiedit

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// The limits of one request: a document a screen edits, and a request a
// person types.
const (
	maxDoc     = 120_000
	maxRequest = 4_000
)

// In is what is asked. From and To are a selection in Markdown, counted as
// the browser counts (UTF-16 units); equal (or both zero) is the whole text.
type In struct {
	Markdown    string `json:"markdown"`
	Instruction string `json:"instruction"`
	From        int    `json:"from,omitempty"`
	To          int    `json:"to,omitempty"`
	// What the document is ("a thread's document", "a pitch"…), for the model.
	What string `json:"what,omitempty"`
}

// Out is the proposal: the whole text after the edit, and one sentence
// saying what changed, in the language of the request.
type Out struct {
	Markdown string `json:"markdown"`
	Message  string `json:"message"`
}

var tool = llm.Tool{Type: "function", Function: llm.ToolFunction{
	Name:        "edit_text",
	Description: "The edited text, and what was done.",
	Parameters: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"text":    map[string]any{"type": "string", "description": "the text after the edit, complete"},
			"message": map[string]any{"type": "string", "description": "one short sentence saying what was done"},
		},
		"required": []string{"text", "message"},
	},
}}

// Markers around a selected passage: rare enough not to be in a document.
const markOpen, markClose = "⟦", "⟧"

// Edit asks the model for the edit. `system` is the prompt as the instance
// has it (ai_edit), in the instance's language `lang`.
func Edit(ctx context.Context, chat llm.Chatter, model, system, lang string, in In) (Out, error) {
	in.Instruction = strings.TrimSpace(in.Instruction)
	switch {
	case in.Instruction == "":
		return Out{}, bubble.Invalid(i18n.Errorf("say what to change"))
	case len([]rune(in.Instruction)) > maxRequest:
		return Out{}, bubble.Invalid(i18n.Errorf("the request is too long"))
	case len([]rune(in.Markdown)) > maxDoc:
		return Out{}, bubble.Invalid(i18n.Errorf("the document is too long to edit with AI"))
	}
	units := utf16.Encode([]rune(in.Markdown))
	from, to := in.From, in.To
	if from < 0 || to > len(units) || from > to {
		return Out{}, bubble.Invalid(i18n.Errorf("the selection is outside the text"))
	}
	part := from < to
	before, passage, after := "", in.Markdown, ""
	if part {
		before = string(utf16.Decode(units[:from]))
		passage = string(utf16.Decode(units[from:to]))
		after = string(utf16.Decode(units[to:]))
	}
	scope, target := i18n.T(lang, "Edit the whole document."), i18n.T(lang, "the whole document")
	doc := in.Markdown
	if part {
		scope = i18n.Sprintf(lang, "Edit only the passage between %s and %s; the rest of the document is there so you understand it, and stays as it is.", markOpen, markClose)
		target = i18n.T(lang, "the passage (without the markers)")
		doc = before + markOpen + passage + markClose + after
	}
	system = strings.NewReplacer("{{scope}}", scope, "{{target}}", target).Replace(system)
	what := strings.TrimSpace(in.What)
	if what == "" {
		what = "a document"
	}
	user := "Request: " + in.Instruction + "\nIt is " + what + ".\n\n<document>\n" + doc + "\n</document>"
	var got struct {
		Text    string `json:"text"`
		Message string `json:"message"`
	}
	if err := chat.Call(ctx, model, []llm.Message{{Role: "system", Content: system}, {Role: "user", Content: user}}, tool, &got); err != nil {
		return Out{}, err
	}
	if part {
		got.Text = before + strings.NewReplacer(markOpen, "", markClose, "").Replace(got.Text) + after
	}
	return Out{Markdown: got.Text, Message: strings.TrimSpace(got.Message)}, nil
}

// Register mounts POST /api/ai/edit, for anyone signed in, when the
// instance's AI is set up.
func Register(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/ai/edit", func(e *core.RequestEvent) error {
			var in In
			if err := e.BindBody(&in); err != nil {
				return bubble.Fail(e, bubble.Invalid(i18n.Errorf("could not read")))
			}
			cfg, _ := llm.LoadConfig(e.App)
			if !cfg.Ready() {
				return bubble.Fail(e, bubble.Invalid(i18n.Errorf("the instance's AI is not set up: a global lead sets it in Settings → AI")))
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 3*time.Minute)
			defer cancel()
			client := llm.Client{BaseURL: cfg.BaseURL, Key: cfg.Key}
			out, err := Edit(ctx, client, cfg.Model, bubble.SystemPrompt(e.App, "ai_edit"), bubble.InstanceLang(e.App), in)
			if err != nil {
				return bubble.Fail(e, err)
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}
