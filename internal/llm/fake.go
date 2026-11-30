package llm

import (
	"context"
	"encoding/json"
	"sync"
)

// Fake is a Chatter for tests: it answers from a function and records every
// request, so a test can check what was sent and pin what comes back.
type Fake struct {
	// Reply answers a Chat. Nil answers an empty assistant turn.
	Reply func(model string, msgs []Message, tools []Tool) (Message, error)
	// Answer fills a Call: the arguments the model would pass to `tool`.
	// Nil answers an empty object.
	Answer func(model string, msgs []Message, tool Tool) (any, error)

	mu    sync.Mutex
	Calls []FakeCall
}

// FakeCall is one request the Fake received.
type FakeCall struct {
	Model    string
	Messages []Message
	Tool     string // the forced tool of a Call; empty for a Chat
}

func (f *Fake) record(model string, msgs []Message, tool string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, FakeCall{Model: model, Messages: msgs, Tool: tool})
}

// Chat records the request and answers from Reply.
func (f *Fake) Chat(_ context.Context, model string, msgs []Message, tools []Tool) (Message, error) {
	f.record(model, msgs, "")
	if f.Reply == nil {
		return Message{Role: "assistant"}, nil
	}
	return f.Reply(model, msgs, tools)
}

// Call records the request and decodes Answer into out, through JSON, as the
// real client does.
func (f *Fake) Call(_ context.Context, model string, msgs []Message, tool Tool, out any) error {
	f.record(model, msgs, tool.Function.Name)
	var v any = map[string]any{}
	if f.Answer != nil {
		a, err := f.Answer(model, msgs, tool)
		if err != nil {
			return err
		}
		v = a
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// Requests is how many requests the Fake received.
func (f *Fake) Requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.Calls)
}
