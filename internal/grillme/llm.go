package grillme

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// El cliente de Chat Completions, el formato que habla CLI Proxy API (y casi
// todo proxy: OpenRouter, LiteLLM, Ollama…). Sin SDK: son dos rutas, y una
// dependencia por dos rutas es una dependencia que hay que seguir.
//
// Chat Completions y no Responses ni Messages: es el que cada proveedor detrás
// del proxy traduce, tools incluidas. Sin streaming en esta versión: la pantalla
// muestra cada paso cuando se guarda (una tool leída, la respuesta entera).

// Message es un turno de Chat Completions. `Parts`, si las hay, van en lugar
// de `Content`: un mensaje con imágenes es una lista de partes, no un texto.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Parts      []Part     `json:"-"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// Part es una parte de un mensaje: texto, o una imagen como data URL.
type Part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

// ImageURL es la imagen de una parte.
type ImageURL struct {
	URL string `json:"url"`
}

// MarshalJSON manda `content` como lista cuando el mensaje tiene partes.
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

// ToolCall es una llamada que pide el modelo.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool es una función que se le ofrece.
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction: su nombre, para qué sirve y el esquema de sus argumentos.
type ToolFunction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters"`
}

// Client habla con un proxy.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	// Un modelo que piensa con varias tools puede tardar; más allá de esto es
	// un proxy colgado.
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
		return fmt.Errorf("no se pudo llegar al proxy: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		// La frase del proxy es la útil («invalid api key», «model not found»).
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
		return fmt.Errorf("el proxy contestó %d: %s", res.StatusCode, msg)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("el proxy contestó algo que no es JSON: %w", err)
	}
	return nil
}

// Models es lo que el proxy ofrece, ordenado.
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

// Chat pide un turno: la respuesta, con las tools que quiera llamar.
func (c Client) Chat(ctx context.Context, model string, msgs []Message, tools []Tool) (Message, error) {
	body := map[string]any{"model": model, "messages": msgs}
	if len(tools) > 0 {
		body["tools"] = tools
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
		return Message{}, errors.New("el proxy no devolvió ninguna respuesta")
	}
	m := out.Choices[0].Message
	m.Role = "assistant"
	return m, nil
}
