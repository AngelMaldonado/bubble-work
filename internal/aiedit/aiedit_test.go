package aiedit

import (
	"context"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// The whole document comes back as the model wrote it; a selected passage is
// replaced in place, with the selection counted as the browser counts it
// (UTF-16: an emoji is two), and the rest untouched. The model sees the
// passage between markers, and never returns them.
func TestEdit(t *testing.T) {
	var asked string
	fake := &llm.Fake{Answer: func(_ string, msgs []llm.Message, tool llm.Tool) (any, error) {
		asked = msgs[len(msgs)-1].Content
		if tool.Function.Name != "edit_text" {
			t.Errorf("tool %q", tool.Function.Name)
		}
		if strings.Contains(asked, markOpen) {
			return map[string]string{"text": markOpen + "¡Qué gusto tenerte aquí!" + markClose, "message": "Lo hice más cálido."}, nil
		}
		return map[string]string{"text": "# Nuevo\n\nTodo distinto.", "message": "Lo reescribí."}, nil
	}}
	ctx := context.Background()
	sys := "Edit. {{scope}} Return {{target}}."

	out, err := Edit(ctx, fake, "m", sys, "es", In{Markdown: "# Viejo\n\nAlgo.", Instruction: "reescríbelo"})
	if err != nil || out.Markdown != "# Nuevo\n\nTodo distinto." || out.Message != "Lo reescribí." {
		t.Fatalf("whole: %+v %v", out, err)
	}
	if !strings.Contains(asked, "reescríbelo") || !strings.Contains(asked, "# Viejo") {
		t.Errorf("the model was not told the request and the document: %q", asked)
	}

	doc := "😀 Hola.\n\nTe damos la bienvenida.\n\nFin."
	sel := "Te damos la bienvenida."
	from := len(utf16.Encode([]rune(doc[:strings.Index(doc, sel)])))
	to := from + len(utf16.Encode([]rune(sel)))
	out, err = Edit(ctx, fake, "m", sys, "es", In{Markdown: doc, Instruction: "más cálido", From: from, To: to})
	if err != nil {
		t.Fatal(err)
	}
	if want := "😀 Hola.\n\n¡Qué gusto tenerte aquí!\n\nFin."; out.Markdown != want {
		t.Errorf("passage: %q, want %q", out.Markdown, want)
	}
	if !strings.Contains(asked, markOpen+sel+markClose) {
		t.Errorf("the passage was not marked for the model: %q", asked)
	}

	for name, in := range map[string]In{
		"no request":        {Markdown: "x"},
		"selection outside": {Markdown: "abc", Instruction: "x", From: 1, To: 9},
		"too long":          {Markdown: strings.Repeat("a", maxDoc+1), Instruction: "x"},
	} {
		if _, err := Edit(ctx, fake, "m", sys, "es", in); bubble.KindOf(err) != bubble.KindInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}
