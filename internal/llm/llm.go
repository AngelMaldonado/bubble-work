// Package llm is the one client Bubble uses to talk to a language model: the
// instance's OpenAI-compatible proxy, set by the global lead in Settings → AI
// (the `ai_config` row). Grill Me and the Watcher both use it.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Config is the `ai_config` row.
type Config struct {
	BaseURL string
	Key     string
	Model   string
	// TranscribeModel turns voice notes into text (`/audio/transcriptions`);
	// empty, they are kept untranscribed.
	TranscribeModel string
	// ImageModel draws project mascots (`/images/generations` and
	// `/images/edits`); empty, there are none.
	ImageModel string
	Updated    string
}

// CanTranscribe says whether voice notes can be turned into text.
func (c Config) CanTranscribe() bool {
	return c.BaseURL != "" && c.Key != "" && c.TranscribeModel != ""
}

// CanImage says whether project mascots can be drawn.
func (c Config) CanImage() bool {
	return c.BaseURL != "" && c.Key != "" && c.ImageModel != ""
}

// Ready says whether there is a proxy to call: an address, a key and a model.
func (c Config) Ready() bool { return c.BaseURL != "" && c.Key != "" && c.Model != "" }

// LoadConfig reads the instance's proxy, and its row (nil if there is none).
func LoadConfig(app core.App) (Config, *core.Record) {
	r, err := app.FindFirstRecordByFilter("ai_config", "id != ''")
	if err != nil {
		return Config{}, nil
	}
	return Config{
		BaseURL: r.GetString("base_url"), Key: r.GetString("api_key"),
		Model: r.GetString("model"), TranscribeModel: r.GetString("transcribe_model"), ImageModel: r.GetString("image_model"),
		Updated: r.GetString("updated"),
	}, r
}

// Hint is a key as it may be shown: only its last four characters.
func Hint(key string) string {
	if key == "" {
		return ""
	}
	r := []rune(key)
	if len(r) <= 4 {
		return "••••"
	}
	return "••••" + string(r[len(r)-4:])
}

// The Chat Completions client, the format CLI Proxy API speaks (and almost
// every proxy: OpenRouter, LiteLLM, Ollama…). No SDK: it is two routes, and a
// dependency for two routes is a dependency to keep up with.
//
// Chat Completions and not Responses or Messages: it is the one every provider
// behind the proxy translates, tools included. No streaming in this version:
// the screen shows each step when it is saved (a tool read, the whole answer).
// Its errors reach the person, so they are translatable.

// Message is a Chat Completions turn. `Parts`, if any, go instead of
// `Content`: a message with images is a list of parts, not a text.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Parts      []Part     `json:"-"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// Part is a part of a message: text, or an image as a data URL.
type Part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

// ImageURL is a part's image.
type ImageURL struct {
	URL string `json:"url"`
}

// MarshalJSON sends `content` as a list when the message has parts.
func (m Message) MarshalJSON() ([]byte, error) {
	type plain Message
	if len(m.Parts) == 0 {
		return json.Marshal(plain(m))
	}
	return json.Marshal(struct {
		plain
		Content []Part `json:"content"`
	}{plain(m), m.Parts})
}

// ToolCall is a call the model asks for.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool is a function offered to it.
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction: its name, what it is for and its arguments' schema.
type ToolFunction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters"`
}

// Client talks to a proxy.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	// A model thinking with several tools can take a while; beyond this it is a
	// hung proxy.
	return &http.Client{Timeout: 4 * time.Minute}
}

func (c Client) url(path string) string {
	return strings.TrimRight(strings.TrimSpace(c.BaseURL), "/") + path
}

func (c Client) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url(path), rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http().Do(req)
	if err != nil {
		return i18n.Errorf("could not reach the proxy: %v", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		// The proxy's sentence is the useful one ("invalid api key", "model not found").
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		msg := strings.TrimSpace(string(raw))
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		if r := []rune(msg); len(r) > 300 {
			msg = string(r[:300]) + "…"
		}
		return i18n.Errorf("the proxy answered %d: %s", res.StatusCode, msg)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return i18n.Errorf("the proxy answered something that is not JSON: %v", err)
	}
	return nil
}

// Models is what the proxy offers, sorted.
func (c Client) Models(ctx context.Context) ([]string, error) {
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/models", nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		ids = append(ids, m.ID)
	}
	sort.Strings(ids)
	return ids, nil
}

// Chatter is what talks to a model: the proxy's Client, or a Fake in tests.
type Chatter interface {
	Chat(ctx context.Context, model string, msgs []Message, tools []Tool) (Message, error)
	Call(ctx context.Context, model string, msgs []Message, tool Tool, out any) error
}

// Chat asks for a turn: the answer, with the tools it wants to call.
func (c Client) Chat(ctx context.Context, model string, msgs []Message, tools []Tool) (Message, error) {
	return c.chat(ctx, model, msgs, tools, nil)
}

// Call asks for a structured answer: the model must call `tool`, and its
// arguments are decoded into `out`. A forced tool call is the structured
// output every provider behind a proxy translates; a JSON response format is
// not.
func (c Client) Call(ctx context.Context, model string, msgs []Message, tool Tool, out any) error {
	choice := map[string]any{"type": "function", "function": map[string]string{"name": tool.Function.Name}}
	m, err := c.chat(ctx, model, msgs, []Tool{tool}, choice)
	if err != nil {
		return err
	}
	return decodeCall(m, tool.Function.Name, out)
}

// decodeCall takes the arguments of the call to `name` out of a reply.
func decodeCall(m Message, name string, out any) error {
	for _, call := range m.ToolCalls {
		if call.Function.Name != name {
			continue
		}
		if err := json.Unmarshal([]byte(call.Function.Arguments), out); err != nil {
			return i18n.Errorf("the model answered %s with arguments that are not valid JSON: %v", name, err)
		}
		return nil
	}
	return i18n.Errorf("the model did not answer with %s", name)
}

func (c Client) chat(ctx context.Context, model string, msgs []Message, tools []Tool, choice any) (Message, error) {
	body := map[string]any{"model": model, "messages": msgs}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	if choice != nil {
		body["tool_choice"] = choice
	}
	var out struct {
		Choices []struct {
			Message Message `json:"message"`
		} `json:"choices"`
	}
	if err := c.do(ctx, http.MethodPost, "/chat/completions", body, &out); err != nil {
		return Message{}, err
	}
	if len(out.Choices) == 0 {
		return Message{}, i18n.Errorf("the proxy returned no answer")
	}
	m := out.Choices[0].Message
	m.Role = "assistant"
	return m, nil
}
