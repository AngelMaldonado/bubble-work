package grillme

import (
	"errors"
	"fmt"
	"strings"
)

// Comentarios sobre lo propuesto, como en los artefactos de Antigravity: la
// persona marca un pedazo del spec (o del resumen del plan), escribe qué le
// falta o qué cambiaría, y los manda juntos a la IA, que los atiende en su
// siguiente turno.
//
// El servidor no guarda un comentario suelto: los pendientes son un borrador
// de la persona, en su navegador, y al mandarse viajan con su mensaje. Así un
// comentario es parte de la conversación —se ve en el historial, con lo que
// citaba— y la IA lo lee en cada turno siguiente como lee el resto.

// Comment es una nota sobre un pedazo de lo propuesto.
type Comment struct {
	// On es sobre qué: "spec", "summary" (el resumen del plan), "map" (el mapa
	// del plan: un hilo, o el mapa entero) o "readme:<key>" (el README de un
	// proyecto nuevo de la propuesta).
	On string `json:"on"`
	// Quote es el texto marcado, tal como se lee renderizado.
	Quote string `json:"quote"`
	Note  string `json:"note"`
}

const (
	maxComments  = 30
	commentQuote = 4000 // la fuente de un diagrama citado entero cabe
	commentNote  = 2000
)

// cleanComments valida lo que llega del navegador.
func cleanComments(in []Comment) ([]Comment, error) {
	if len(in) > maxComments {
		return nil, fmt.Errorf("son muchos comentarios a la vez: hasta %d", maxComments)
	}
	out := make([]Comment, 0, len(in))
	for _, c := range in {
		if !commentTarget(c.On) {
			return nil, errors.New("un comentario va sobre el spec, el resumen, el mapa, el README de un proyecto nuevo o una página de la wiki")
		}
		c.Note = strings.TrimSpace(c.Note)
		if c.Note == "" {
			return nil, errors.New("un comentario no puede ir vacío")
		}
		if len([]rune(c.Note)) > commentNote {
			return nil, fmt.Errorf("un comentario tiene hasta %d caracteres", commentNote)
		}
		c.Quote = strings.TrimSpace(c.Quote)
		if r := []rune(c.Quote); len(r) > commentQuote {
			c.Quote = string(r[:commentQuote]) + "…"
		}
		out = append(out, c)
	}
	return out, nil
}

// withComments agrega al mensaje de la persona lo que comentó, para el modelo.
func withComments(text string, cs []Comment) string {
	if len(cs) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(text)
	what := func(on string) string {
		switch {
		case on == "spec":
			return "el spec que propusiste"
		case on == "summary":
			return "el resumen de tu propuesta"
		case on == "map":
			return "el mapa de tu propuesta (sus hilos y su orden)"
		case strings.HasPrefix(on, "doc:"):
			return "la página de la wiki `" + strings.TrimPrefix(on, "doc:") + "` que propusiste"
		default:
			return "el README del proyecto nuevo `" + strings.TrimPrefix(on, "readme:") + "`"
		}
	}
	on := cs[0].On
	b.WriteString(fmt.Sprintf("\n\n[Comentarios de la persona sobre %s. Cada uno cita, como blockquote, el texto que marcó "+
		"tal como se lee renderizado (en el markdown puede llevar marcas). Atiéndelos todos.]", what(on)))
	for i, c := range cs {
		if c.On != on {
			on = c.On
			b.WriteString(fmt.Sprintf("\n\n[Sobre %s:]", what(on)))
		}
		if c.Quote != "" {
			b.WriteString(fmt.Sprintf("\n\n%d. Sobre este pedazo:\n%s\nComentario: %s", i+1, blockquote(c.Quote), c.Note))
		} else {
			b.WriteString(fmt.Sprintf("\n\n%d. En general:\nComentario: %s", i+1, c.Note))
		}
	}
	return strings.TrimSpace(b.String())
}

// blockquote cita en markdown, línea por línea: una cita de varios párrafos
// (un título y su texto) se lee como lo que es.
func blockquote(q string) string {
	lines := strings.Split(strings.ReplaceAll(q, "\r", ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight("> "+l, " ")
	}
	return strings.Join(lines, "\n")
}

// commentTarget: sobre qué puede ir un comentario.
func commentTarget(on string) bool {
	switch on {
	case "spec", "summary", "map":
		return true
	}
	for _, pre := range []string{"readme:", "doc:"} {
		if strings.HasPrefix(on, pre) && keyRe.MatchString(strings.TrimPrefix(on, pre)) {
			return true
		}
	}
	return false
}
