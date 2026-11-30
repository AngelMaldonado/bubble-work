package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func report() Tool {
	return Tool{Type: "function", Function: ToolFunction{Name: "report", Parameters: map[string]any{"type": "object"}}}
}

func TestCallForcesTheTool(t *testing.T) {
	var got map[string]any
	reply := `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"report","arguments":"{\"factor\":1}"}}]}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, Key: "k"}

	var out struct{ Factor int }
	if err := c.Call(context.Background(), "m", []Message{{Role: "user", Content: "hi"}}, report(), &out); err != nil || out.Factor != 1 {
		t.Fatalf("call: %+v %v", out, err)
	}
	choice, _ := got["tool_choice"].(map[string]any)
	fn, _ := choice["function"].(map[string]any)
	if choice["type"] != "function" || fn["name"] != "report" {
		t.Errorf("the tool is not forced: %v", got["tool_choice"])
	}

	// A model that answers in prose instead of calling the tool is an error.
	reply = `{"choices":[{"message":{"role":"assistant","content":"sure"}}]}`
	if err := c.Call(context.Background(), "m", nil, report(), &out); err == nil || !strings.Contains(err.Error(), "did not answer with report") {
		t.Errorf("prose instead of the tool: %v", err)
	}
	reply = `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"report","arguments":"{nope"}}]}}]}`
	if err := c.Call(context.Background(), "m", nil, report(), &out); err == nil || !strings.Contains(err.Error(), "not valid JSON") {
		t.Errorf("broken arguments: %v", err)
	}
}

func TestFake(t *testing.T) {
	f := &Fake{Answer: func(_ string, msgs []Message, _ Tool) (any, error) {
		return map[string]any{"factor": len(msgs)}, nil
	}}
	var c Chatter = f
	var out struct{ Factor int }
	if err := c.Call(context.Background(), "m", []Message{{}, {}}, report(), &out); err != nil || out.Factor != 2 {
		t.Fatalf("fake call: %+v %v", out, err)
	}
	if f.Requests() != 1 || f.Calls[0].Tool != "report" {
		t.Errorf("recorded: %+v", f.Calls)
	}
}

func TestHint(t *testing.T) {
	if Hint("") != "" || Hint("abc") != "••••" || Hint("sk-12345678") != "••••5678" {
		t.Error("a key shows only its last four characters")
	}
}

// Transcribe posts the audio as multipart to /audio/transcriptions with the
// model and language, and returns the text.
func TestTranscribe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, "wrong route", http.StatusNotFound)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f, h, err := r.FormFile("file")
		if err != nil || h.Filename != "voice.ogg" || r.FormValue("model") != "whisper-1" || r.FormValue("language") != "es" {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		f.Close()
		_, _ = w.Write([]byte(`{"text":" hola, esto es una nota "}`))
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL + "/v1", Key: "k"}
	got, err := c.Transcribe(context.Background(), "whisper-1", "voice.ogg", []byte("OggS"), "es")
	if err != nil || got != "hola, esto es una nota" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := (Client{BaseURL: srv.URL + "/nope", Key: "k"}).Transcribe(context.Background(), "whisper-1", "voice.ogg", nil, ""); err == nil {
		t.Error("a 404 was not an error")
	}
}
