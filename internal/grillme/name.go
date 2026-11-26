package grillme

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/pocketbase/dbx"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// A chat is named once, after its first answer: what it is about, in a few
// words, instead of its first line cut at 80 characters. A person's rename
// wins: the name is only asked while the title is still the first line.

const nameLimit = 40 * time.Second

func nameTool(lang string) Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "name_chat",
		Description: i18n.T(lang, "The conversation's name."),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"title": map[string]any{"type": "string", "description": i18n.T(lang, "two to six words saying what the conversation is about; no quotes, no final period")},
			},
			"required": []string{"title"},
		},
	}}
}

// Name asks the model for a conversation's name from its first exchange.
func Name(ctx context.Context, chat llm.Chatter, model, lang, asked, answered string) (string, error) {
	msgs := []Message{
		{Role: "system", Content: i18n.T(lang, "Name this conversation by what it is about, in the language it is written in. Answer with the name_chat tool.")},
		{Role: "user", Content: clipRunes(asked, 4000) + "\n\n---\n\n" + clipRunes(answered, 2000)},
	}
	var out struct {
		Title string `json:"title"`
	}
	if err := chat.Call(ctx, model, msgs, nameTool(lang), &out); err != nil {
		return "", err
	}
	title := strings.Trim(strings.TrimSpace(out.Title), `"'«»“”.`)
	if title == "" {
		return "", i18n.Errorf("the model gave no name")
	}
	return title, nil
}

func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// name gives a session its name after its first turn, if it still has the
// one taken from its first line. Failing is quiet: the first line stays.
func (r *runner) name(session string) {
	s, err := r.app.FindRecordById("grillme_sessions", session)
	if err != nil {
		return
	}
	rows, err := r.app.FindRecordsByFilter("grillme_messages", "session = {:s} && (role = 'user' || role = 'assistant')", "n", 0, 0, dbx.Params{"s": session})
	if err != nil {
		return
	}
	var asked, answered string
	users := 0
	for _, m := range rows {
		switch m.GetString("role") {
		case "user":
			users++
			if users == 1 {
				asked = m.GetString("content")
			}
		case "assistant":
			if answered == "" {
				answered = strings.TrimSpace(m.GetString("content"))
			}
		}
	}
	lang := bubble.InstanceLang(r.app)
	first := asked
	if strings.TrimSpace(first) == "" {
		first = i18n.T(lang, "About the attachments")
	}
	if users != 1 || s.GetString("title") != titleOf(first, lang) {
		return
	}
	cfg, _ := loadConfig(r.app)
	if !cfg.Ready() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), nameLimit)
	defer cancel()
	title, err := Name(ctx, Client{BaseURL: cfg.BaseURL, Key: cfg.Key, HTTP: r.http}, cfg.Model, lang, first, answered)
	if err != nil {
		slog.Warn("grill me: could not name the chat", "session", session, "err", err)
		return
	}
	fresh, err := r.app.FindRecordById("grillme_sessions", session)
	if err != nil || fresh.GetString("title") != titleOf(first, lang) {
		return // deleted, or renamed meanwhile
	}
	fresh.Set("title", titleOf(title, lang))
	_ = r.app.Save(fresh)
}
