package grillme

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

func board() Board {
	return Board{Boxes: []Box{{
		Key: "infra", Title: "Infra", Project: ProjectRef{ID: "alpha"}, Impact: "high", Urgency: "mid",
		Items: []Item{{Key: "infra-1", Title: "Montar el proxy", Step: 1}},
	}}}
}

func TestValidate(t *testing.T) {
	if b := board(); b.Validate() != nil {
		t.Fatalf("a good proposal does not pass: %v", b.Validate())
	}
	for _, c := range []struct {
		name string
		edit func(*Board)
		want string
	}{
		{"empty", func(b *Board) { b.Boxes = nil }, "al menos una caja"},
		{"no project", func(b *Board) { b.Boxes[0].Project = ProjectRef{} }, "`project`"},
		{"odd level", func(b *Board) { b.Boxes[0].Impact = "altísimo" }, "high, mid o low"},
		{"repeated key", func(b *Board) { b.Boxes[0].Items[0].Key = "infra" }, "se repite"},
		{"key with spaces", func(b *Board) { b.Boxes[0].Key = "in fra" }, "`key`"},
		{"odd priority", func(b *Board) { b.Boxes[0].Items[0].Priority = "P9" }, "P1, P2"},
		{"negative step", func(b *Board) { b.Boxes[0].Items[0].Step = -1 }, "step"},
		{"card without a name", func(b *Board) { b.Boxes[0].Items[0].Title = "  " }, "`title`"},
	} {
		b := board()
		c.edit(&b)
		err := b.Validate()
		// In Spanish, word for word what it said before the catalogue.
		if err == nil || !strings.Contains(i18n.Render(err, i18n.ES), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", c.name, c.want, err)
		}
	}
	// A card naming an existing thread needs no title: it has its own.
	b := board()
	b.Boxes[0].Items[0].Title, b.Boxes[0].Items[0].Thread = "", "abc"
	if err := b.Validate(); err != nil {
		t.Errorf("an existing thread without a title: %v", err)
	}
}

func TestThreadDoc(t *testing.T) {
	doc := threadDoc(Item{Why: "para algo", Next: "pedir la clave", Steps: []string{"uno", " ", "dos"}},
		Box{Why: "de la caja"}, "Planear la IA", i18n.ES)
	for _, want := range []string{"## Para qué\n\npara algo", "## Siguiente acción\n\npedir la clave",
		"- [ ] uno\n- [ ] dos\n", "«Planear la IA»"} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %q in:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "<") {
		t.Errorf("no raw HTML: the renderer drops it\n%s", doc)
	}
	if en := threadDoc(Item{Why: "x", Steps: []string{"a"}}, Box{}, "s", ""); !strings.Contains(en, "## Why\n\nx") || !strings.Contains(en, "## Steps") {
		t.Errorf("English headings: %s", en)
	}
	if !strings.Contains(threadDoc(Item{}, Box{Why: "de la caja"}, "", ""), "de la caja") {
		t.Error("without its own `why`, the card takes its box's")
	}
}

func TestClient(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"b"},{"id":"a"}]}`))
		case "/v1/chat/completions":
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"project_list","arguments":"{}"}}]}}]}`))
		}
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL + "/v1/", Key: "k"}
	ctx := context.Background()

	models, err := c.Models(ctx)
	if err != nil || strings.Join(models, ",") != "a,b" {
		t.Fatalf("models: %v %v", models, err)
	}
	m, err := c.Chat(ctx, "fake", []Message{{Role: "user", Content: "hola"}}, []Tool{askTool("")})
	if err != nil || len(m.ToolCalls) != 1 || m.ToolCalls[0].Function.Name != "project_list" {
		t.Fatalf("chat: %+v %v", m, err)
	}
	if got["model"] != "fake" || len(got["tools"].([]any)) != 1 {
		t.Errorf("what was sent: %v", got)
	}
	if _, err := (Client{BaseURL: srv.URL + "/v1", Key: "mala"}).Models(ctx); err == nil ||
		!strings.Contains(err.Error(), "401: invalid api key") {
		t.Errorf("the proxy's message: %v", err)
	}
}

func TestTitleOf(t *testing.T) {
	if got := titleOf("# Planear la IA\n\ncon detalle", ""); got != "Planear la IA" {
		t.Errorf("title: %q", got)
	}
	if got := titleOf(strings.Repeat("a", 200), ""); len([]rune(got)) != 80 {
		t.Errorf("length: %d", len([]rune(got)))
	}
}

func TestCleanComments(t *testing.T) {
	if _, err := cleanComments([]Comment{{On: "otro", Note: "x"}}); err == nil {
		t.Fatal("a comment on something else should be refused")
	}
	if _, err := cleanComments([]Comment{{On: "spec", Quote: "algo", Note: "  "}}); err == nil {
		t.Fatal("an empty comment should be refused")
	}
	many := make([]Comment, maxComments+1)
	for i := range many {
		many[i] = Comment{On: "spec", Note: "x"}
	}
	if _, err := cleanComments(many); err == nil {
		t.Fatal("more than the cap should be refused")
	}
	got, err := cleanComments([]Comment{{On: "spec", Quote: " " + strings.Repeat("á", commentQuote+5) + " ", Note: " cámbialo "}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Note != "cámbialo" || len([]rune(got[0].Quote)) != commentQuote+1 {
		t.Fatalf("not trimmed: %q / %d", got[0].Note, len([]rune(got[0].Quote)))
	}
}

func TestWithComments(t *testing.T) {
	if withComments("hola", nil, i18n.ES) != "hola" {
		t.Fatal("without comments the text does not change")
	}
	out := withComments("", []Comment{
		{On: "spec", Quote: "Flujo\nel cobro va al final", Note: "va antes de cocina"},
		{On: "spec", Note: "falta el caso sin red"},
		{On: "summary", Quote: "P1", Note: "es P2"},
	}, i18n.ES)
	for _, want := range []string{"el spec que propusiste", "1. Sobre este pedazo:\n> Flujo\n> el cobro va al final\nComentario: va antes de cocina",
		"2. En general:\nComentario: falta el caso sin red", "[Sobre el resumen de tu propuesta:]", "3. Sobre este pedazo:\n> P1\nComentario: es P2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestValidateNewProjects(t *testing.T) {
	only := Board{Projects: []NewProject{{Key: "comandas", Name: "Comandas", Readme: "# Comandas"}}}
	if err := only.Validate(); err != nil {
		t.Fatalf("a new project with no boxes yet is still a proposal: %v", err)
	}
	b := board()
	b.Projects = []NewProject{{Key: "comandas", Name: "Comandas"}}
	b.Boxes[0].Project = ProjectRef{Key: "comandas"}
	if err := b.Validate(); err != nil {
		t.Fatalf("a box in a new project: %v", err)
	}
	b.Boxes[0].Project = ProjectRef{Key: "otro"}
	if err := b.Validate(); err == nil || !strings.Contains(i18n.Render(err, i18n.ES), "no está en `projects`") {
		t.Fatalf("a box in a project that was not proposed should be refused: %v", err)
	}
	dup := Board{Projects: []NewProject{{Key: "a", Name: "A"}, {Key: "a", Name: "B"}}}
	if err := dup.Validate(); err == nil {
		t.Fatal("two projects with the same key should be refused")
	}
	noName := Board{Projects: []NewProject{{Key: "a"}}}
	if err := noName.Validate(); err == nil {
		t.Fatal("a project without a name should be refused")
	}
	if _, err := cleanComments([]Comment{{On: "map", Quote: "«Pantalla de captura» (cap-1)", Note: "va antes"}}); err != nil {
		t.Fatalf("a comment on the map: %v", err)
	}
	if !strings.Contains(withComments("", []Comment{{On: "map", Note: "falta cocina"}}, i18n.ES), "el mapa de tu propuesta") {
		t.Fatal("the model should know it is about the map")
	}
	if _, err := cleanComments([]Comment{{On: "readme:comandas", Quote: "x", Note: "y"}}); err != nil {
		t.Fatalf("a comment on a new project's README: %v", err)
	}
	if !strings.Contains(withComments("", []Comment{{On: "readme:comandas", Quote: "x", Note: "y"}}, i18n.ES), "README del proyecto nuevo `comandas`") {
		t.Fatal("the model should know which README it is about")
	}
}

func TestWikiDocs(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"", "Especificación del Punto de Venta"}: "docs/especificacion-del-punto-de-venta.md",
		{"docs/pos/spec.md", "x"}:                 "docs/pos/spec.md",
		{"/docs/a.md", "x"}:                       "docs/a.md",
	} {
		got, err := docPath(in[0], in[1])
		if err != nil || got != want {
			t.Fatalf("docPath(%q, %q) = %q, %v; want %q", in[0], in[1], got, err, want)
		}
	}
	for _, bad := range []string{"threads/1-x.md", "docs/../README.md", "docs/a.txt", "README.md"} {
		if _, err := docPath(bad, "x"); err == nil {
			t.Fatalf("path %q should be refused: a page goes in docs/ and is .md", bad)
		}
	}
	only := Board{Docs: []WikiDoc{{Key: "spec", Title: "Spec", Project: ProjectRef{ID: "alpha"}, Markdown: "# Spec"}}}
	if err := only.Validate(); err != nil || only.Docs[0].Path != "docs/spec.md" {
		t.Fatalf("a lone spec is a proposal, and its path comes from the title: %v %q", err, only.Docs[0].Path)
	}
	orphan := Board{Docs: []WikiDoc{{Key: "spec", Title: "Spec", Project: ProjectRef{Key: "pos"}, Markdown: "x"}}}
	if err := orphan.Validate(); err == nil {
		t.Fatal("a page in a new project that was not proposed should be refused")
	}
	empty := Board{Docs: []WikiDoc{{Key: "spec", Title: "Spec", Project: ProjectRef{ID: "alpha"}}}}
	if err := empty.Validate(); err == nil {
		t.Fatal("an empty page should be refused")
	}
	if !commentTarget("doc:spec") || commentTarget("doc:") || commentTarget("wiki") {
		t.Fatal("comments go on doc:<key>, not on anything")
	}
}
