package grillme

import (
	"context"
	"strings"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

func TestName(t *testing.T) {
	f := &llm.Fake{Answer: func(_ string, _ []llm.Message, _ llm.Tool) (any, error) {
		return map[string]any{"title": ` "Checkout export timeouts." `}, nil
	}}
	got, err := Name(context.Background(), f, "m", "en", "the PDF export takes forever on big boards", "Let us look at it")
	if err != nil || got != "Checkout export timeouts" {
		t.Fatalf("name: %q %v", got, err)
	}
	if len(f.Calls) != 1 || f.Calls[0].Tool != "name_chat" {
		t.Fatalf("calls: %+v", f.Calls)
	}
	if u := f.Calls[0].Messages[1].Content; !strings.Contains(u, "PDF export") || !strings.Contains(u, "Let us look") {
		t.Fatalf("the exchange was not sent: %q", u)
	}

	empty := &llm.Fake{Answer: func(string, []llm.Message, llm.Tool) (any, error) { return map[string]any{"title": " . "}, nil }}
	if _, err := Name(context.Background(), empty, "m", "en", "x", ""); err == nil {
		t.Fatal("an empty name is not a name")
	}
}
