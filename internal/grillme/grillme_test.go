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
		t.Fatalf("una propuesta buena no pasa: %v", b.Validate())
	}
	for _, c := range []struct {
		name string
		edit func(*Board)
		want string
	}{
		{"vacía", func(b *Board) { b.Boxes = nil }, "al menos una caja"},
		{"sin proyecto", func(b *Board) { b.Boxes[0].Project = ProjectRef{} }, "`project`"},
		{"nivel raro", func(b *Board) { b.Boxes[0].Impact = "altísimo" }, "high, mid o low"},
		{"key repetida", func(b *Board) { b.Boxes[0].Items[0].Key = "infra" }, "se repite"},
		{"key con espacios", func(b *Board) { b.Boxes[0].Key = "in fra" }, "`key`"},
		{"prioridad rara", func(b *Board) { b.Boxes[0].Items[0].Priority = "P9" }, "P1, P2"},
		{"paso negativo", func(b *Board) { b.Boxes[0].Items[0].Step = -1 }, "step"},
		{"tarjeta sin nombre", func(b *Board) { b.Boxes[0].Items[0].Title = "  " }, "`title`"},
	} {
		b := board()
		c.edit(&b)
		err := b.Validate()
		// In Spanish, word for word what it said before the catalogue.
		if err == nil || !strings.Contains(i18n.Render(err, i18n.ES), c.want) {
			t.Errorf("%s: esperaba un error con %q, dio %v", c.name, c.want, err)
		}
	}
	// A card naming an existing thread needs no title: it has its own.
	b := board()
	b.Boxes[0].Items[0].Title, b.Boxes[0].Items[0].Thread = "", "abc"
	if err := b.Validate(); err != nil {
		t.Errorf("un hilo existente sin título: %v", err)
	}
}

func TestThreadDoc(t *testing.T) {
	doc := threadDoc(Item{Why: "para algo", Next: "pedir la clave", Steps: []string{"uno", " ", "dos"}},
		Box{Why: "de la caja"}, "Planear la IA", i18n.ES)
	for _, want := range []string{"## Para qué\n\npara algo", "## Siguiente acción\n\npedir la clave",
		"- [ ] uno\n- [ ] dos\n", "«Planear la IA»"} {
		if !strings.Contains(doc, want) {
			t.Errorf("falta %q en:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "<") {
		t.Errorf("sin HTML crudo: el render lo omite\n%s", doc)
	}
	if en := threadDoc(Item{Why: "x", Steps: []string{"a"}}, Box{}, "s", ""); !strings.Contains(en, "## Why\n\nx") || !strings.Contains(en, "## Steps") {
		t.Errorf("English headings: %s", en)
	}
	if !strings.Contains(threadDoc(Item{}, Box{Why: "de la caja"}, "", ""), "de la caja") {
		t.Error("sin `why` propio, la tarjeta toma el de su caja")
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
		t.Fatalf("modelos: %v %v", models, err)
	}
	m, err := c.Chat(ctx, "fake", []Message{{Role: "user", Content: "hola"}}, []Tool{askTool("")})
	if err != nil || len(m.ToolCalls) != 1 || m.ToolCalls[0].Function.Name != "project_list" {
		t.Fatalf("chat: %+v %v", m, err)
	}
	if got["model"] != "fake" || len(got["tools"].([]any)) != 1 {
		t.Errorf("lo que se mandó: %v", got)
	}
	if _, err := (Client{BaseURL: srv.URL + "/v1", Key: "mala"}).Models(ctx); err == nil ||
		!strings.Contains(err.Error(), "401: invalid api key") {
		t.Errorf("la frase del proxy: %v", err)
	}
}

func TestTitleOf(t *testing.T) {
	if got := titleOf("# Planear la IA\n\ncon detalle", ""); got != "Planear la IA" {
		t.Errorf("título: %q", got)
	}
	if got := titleOf(strings.Repeat("a", 200), ""); len([]rune(got)) != 80 {
		t.Errorf("largo: %d", len([]rune(got)))
	}
}

func TestCleanComments(t *testing.T) {
	if _, err := cleanComments([]Comment{{On: "otro", Note: "x"}}); err == nil {
		t.Fatal("un comentario sobre otra cosa debía rechazarse")
	}
	if _, err := cleanComments([]Comment{{On: "spec", Quote: "algo", Note: "  "}}); err == nil {
		t.Fatal("un comentario vacío debía rechazarse")
	}
	many := make([]Comment, maxComments+1)
	for i := range many {
		many[i] = Comment{On: "spec", Note: "x"}
	}
	if _, err := cleanComments(many); err == nil {
		t.Fatal("más del tope debía rechazarse")
	}
	got, err := cleanComments([]Comment{{On: "spec", Quote: " " + strings.Repeat("á", commentQuote+5) + " ", Note: " cámbialo "}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Note != "cámbialo" || len([]rune(got[0].Quote)) != commentQuote+1 {
		t.Fatalf("no se recortó: %q / %d", got[0].Note, len([]rune(got[0].Quote)))
	}
}

func TestWithComments(t *testing.T) {
	if withComments("hola", nil, i18n.ES) != "hola" {
		t.Fatal("sin comentarios el texto no cambia")
	}
	out := withComments("", []Comment{
		{On: "spec", Quote: "Flujo\nel cobro va al final", Note: "va antes de cocina"},
		{On: "spec", Note: "falta el caso sin red"},
		{On: "summary", Quote: "P1", Note: "es P2"},
	}, i18n.ES)
	for _, want := range []string{"el spec que propusiste", "1. Sobre este pedazo:\n> Flujo\n> el cobro va al final\nComentario: va antes de cocina",
		"2. En general:\nComentario: falta el caso sin red", "[Sobre el resumen de tu propuesta:]", "3. Sobre este pedazo:\n> P1\nComentario: es P2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("falta %q en:\n%s", want, out)
		}
	}
}

func TestValidateNewProjects(t *testing.T) {
	only := Board{Projects: []NewProject{{Key: "comandas", Name: "Comandas", Readme: "# Comandas"}}}
	if err := only.Validate(); err != nil {
		t.Fatalf("un proyecto nuevo sin cajas todavía es una propuesta: %v", err)
	}
	b := board()
	b.Projects = []NewProject{{Key: "comandas", Name: "Comandas"}}
	b.Boxes[0].Project = ProjectRef{Key: "comandas"}
	if err := b.Validate(); err != nil {
		t.Fatalf("una caja en un proyecto nuevo: %v", err)
	}
	b.Boxes[0].Project = ProjectRef{Key: "otro"}
	if err := b.Validate(); err == nil || !strings.Contains(i18n.Render(err, i18n.ES), "no está en `projects`") {
		t.Fatalf("una caja en un proyecto que no se propuso debía rechazarse: %v", err)
	}
	dup := Board{Projects: []NewProject{{Key: "a", Name: "A"}, {Key: "a", Name: "B"}}}
	if err := dup.Validate(); err == nil {
		t.Fatal("dos proyectos con la misma key debían rechazarse")
	}
	noName := Board{Projects: []NewProject{{Key: "a"}}}
	if err := noName.Validate(); err == nil {
		t.Fatal("un proyecto sin nombre debía rechazarse")
	}
	if _, err := cleanComments([]Comment{{On: "map", Quote: "«Pantalla de captura» (cap-1)", Note: "va antes"}}); err != nil {
		t.Fatalf("un comentario sobre el mapa: %v", err)
	}
	if !strings.Contains(withComments("", []Comment{{On: "map", Note: "falta cocina"}}, i18n.ES), "el mapa de tu propuesta") {
		t.Fatal("el modelo debía saber que habla del mapa")
	}
	if _, err := cleanComments([]Comment{{On: "readme:comandas", Quote: "x", Note: "y"}}); err != nil {
		t.Fatalf("un comentario sobre el README de un proyecto nuevo: %v", err)
	}
	if !strings.Contains(withComments("", []Comment{{On: "readme:comandas", Quote: "x", Note: "y"}}, i18n.ES), "README del proyecto nuevo `comandas`") {
		t.Fatal("el modelo debía saber de qué README habla")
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
			t.Fatalf("docPath(%q, %q) = %q, %v; quería %q", in[0], in[1], got, err, want)
		}
	}
	for _, bad := range []string{"threads/1-x.md", "docs/../README.md", "docs/a.txt", "README.md"} {
		if _, err := docPath(bad, "x"); err == nil {
			t.Fatalf("la ruta %q debía rechazarse: una página va en docs/ y es .md", bad)
		}
	}
	only := Board{Docs: []WikiDoc{{Key: "spec", Title: "Spec", Project: ProjectRef{ID: "alpha"}, Markdown: "# Spec"}}}
	if err := only.Validate(); err != nil || only.Docs[0].Path != "docs/spec.md" {
		t.Fatalf("una especificación sola es una propuesta, y su ruta sale del título: %v %q", err, only.Docs[0].Path)
	}
	orphan := Board{Docs: []WikiDoc{{Key: "spec", Title: "Spec", Project: ProjectRef{Key: "pos"}, Markdown: "x"}}}
	if err := orphan.Validate(); err == nil {
		t.Fatal("una página en un proyecto nuevo que no se propuso debía rechazarse")
	}
	empty := Board{Docs: []WikiDoc{{Key: "spec", Title: "Spec", Project: ProjectRef{ID: "alpha"}}}}
	if err := empty.Validate(); err == nil {
		t.Fatal("una página vacía debía rechazarse")
	}
	if !commentTarget("doc:spec") || commentTarget("doc:") || commentTarget("wiki") {
		t.Fatal("los comentarios van sobre doc:<key>, y no sobre cualquier cosa")
	}
}
