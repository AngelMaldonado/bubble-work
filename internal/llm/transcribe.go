package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Transcriber turns speech into text: the OpenAI-compatible
// `/audio/transcriptions` route (Whisper and the like), or a fake in tests.
type Transcriber interface {
	Transcribe(ctx context.Context, model, filename string, audio []byte, lang string) (string, error)
}

// Transcribe sends an audio file and returns what was said. `lang` (ISO 639-1,
// optional) helps the model with short notes.
func (c Client) Transcribe(ctx context.Context, model, filename string, audio []byte, lang string) (string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("model", model)
	if lang != "" {
		_ = w.WriteField("language", lang)
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(audio); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url("/audio/transcriptions"), &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := c.http().Do(req)
	if err != nil {
		return "", i18n.Errorf("could not reach the proxy: %v", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(raw))
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		if r := []rune(msg); len(r) > 300 {
			msg = string(r[:300]) + "…"
		}
		return "", i18n.Errorf("the proxy answered %d: %s", res.StatusCode, msg)
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", i18n.Errorf("the proxy answered something that is not JSON: %v", err)
	}
	return strings.TrimSpace(out.Text), nil
}

// FakeTranscriber answers every audio with Text (or Err), and counts calls.
type FakeTranscriber struct {
	Text  string
	Err   error
	Calls int
}

func (f *FakeTranscriber) Transcribe(_ context.Context, _, _ string, _ []byte, _ string) (string, error) {
	f.Calls++
	return f.Text, f.Err
}
