package grillme

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// El modo spec: la IA interroga y entrega el SPEC de una tarea, que va al
// documento de un hilo.
//
//   - Un hilo NUEVO lleva el documento entero (`markdown`), en un proyecto y,
//     si se dice, un módulo.
//   - Un hilo que YA EXISTE nunca se reemplaza entero: la IA propone ediciones
//     (`edits`, las mismas {old, new} de `document_edit`) sobre el documento
//     que leyó, y la pantalla las enseña como cambios. Se validan al proponer
//     contra el documento de ese momento, y «Bubblear» las aplica con ese
//     hash: si alguien lo cambió entretanto, no se pisa nada y se pide otra
//     propuesta. Rechazado: reemplazar el documento, que borraba lo que la
//     IA no leyó o no quiso repetir.
//   - Lo propuesto es un DOCUMENTO entero (`After`) que la persona también
//     edita a mano (PUT …/spec). Las ediciones siguientes de la IA se aplican
//     sobre ese documento propuesto, no sobre el del hilo: así no se pierde lo
//     que la persona corrigió. «Bubblear» escribe ese documento con el hash
//     que tenía el hilo al empezar la propuesta.

// Spec es la propuesta vigente del modo spec.
type Spec struct {
	Summary string `json:"summary,omitempty"`
	// hilo existente
	Thread string    `json:"thread,omitempty"`
	Edits  []md.Edit `json:"edits,omitempty"`
	// hilo nuevo
	Project  string `json:"project,omitempty"`
	Bubble   string `json:"bubble,omitempty"`
	Title    string `json:"title,omitempty"`
	Markdown string `json:"markdown,omitempty"`
	// lo pone el servidor: para enseñar los cambios y aplicarlos sin pisar
	Base    string `json:"base,omitempty"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	Applied bool   `json:"applied,omitempty"`
	// la persona lo editó a mano
	Manual bool `json:"manual,omitempty"`
}

// specArgs es lo que manda el modelo. Las ediciones en minúsculas, como las
// de `document_edit`.
type specArgs struct {
	Summary  string `json:"summary"`
	Thread   string `json:"thread"`
	Project  string `json:"project"`
	Bubble   string `json:"bubble"`
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
	Edits    []struct {
		Old string `json:"old"`
		New string `json:"new"`
		All bool   `json:"all"`
	} `json:"edits"`
}

// proposeSpec valida y guarda la propuesta. El error está escrito para que el
// modelo se corrija.
func (r *runner) proposeSpec(auth *core.Record, s *core.Record, raw json.RawMessage) (string, error) {
	var a specArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("no es JSON válido: %w", err)
	}
	var prev Spec
	_ = s.UnmarshalJSONField("spec", &prev)
	var done Bubbled
	_ = s.UnmarshalJSONField("bubbled", &done)
	sp := Spec{Summary: strings.TrimSpace(a.Summary)}

	// El hilo que ya nació de esta sesión se edita, no se vuelve a crear.
	if a.Thread == "" && done.Threads["spec"] != "" {
		return "", fmt.Errorf("el spec ya está en el hilo %s: propón `edits` sobre él (thread: %q)",
			done.Threads["spec"], done.Threads["spec"])
	}

	if a.Thread != "" {
		if strings.TrimSpace(a.Markdown) != "" && len(a.Edits) == 0 {
			return "", errors.New("un hilo que ya existe no se reemplaza entero: manda `edits` ({old, new}) sobre su documento; old vacío agrega al final")
		}
		if len(a.Edits) == 0 {
			return "", errors.New("faltan `edits`")
		}
		th, ws, repo, err := bubble.ThreadFor(r.app, auth, a.Thread)
		if err != nil {
			return "", errors.New("el hilo no existe o la persona no lo ve")
		}
		doc, err := bubble.ReadDoc(r.app, r.t, ws, repo, th.GetString("doc_path"))
		if err != nil {
			return "", fmt.Errorf("no se pudo leer su documento: %w", err)
		}
		// Sobre la propuesta que sigue abierta para este hilo (con lo que la
		// persona haya corregido a mano), o sobre el documento del hilo.
		cur, base, before := doc.Content, doc.Hash, doc.Content
		var edits []md.Edit
		if prev.Thread == th.Id && !prev.Applied && prev.After != "" {
			cur, base, before, edits, sp.Manual = prev.After, prev.Base, prev.Before, prev.Edits, prev.Manual
		}
		var now []md.Edit
		for _, e := range a.Edits {
			now = append(now, md.Edit{Old: e.Old, New: e.New, All: e.All})
		}
		after, err := md.ApplyEdits(cur, now)
		if err != nil {
			return "", fmt.Errorf("%w — `old` tiene que estar en el documento propuesto (el de «Propuesta vigente», o el del hilo si no hay): cita más texto", err)
		}
		sp.Edits = append(edits, now...)
		sp.Thread, sp.Title, sp.Base, sp.Before, sp.After = th.Id, th.GetString("name"), base, before, after
	} else {
		if strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Markdown) == "" {
			return "", errors.New("un hilo nuevo necesita `title` y `markdown` (el documento entero)")
		}
		ws, _, err := bubble.WorkspaceFor(r.app, auth, a.Project)
		if err != nil {
			return "", errors.New("`project`: un id o slug de un proyecto que la persona ve")
		}
		if ws.GetString("team") != s.GetString("team") {
			return "", errors.New("ese proyecto es de otro equipo")
		}
		if a.Bubble != "" {
			b, err := r.app.FindRecordById("bubbles", a.Bubble)
			if err != nil || b.GetString("workspace") != ws.Id {
				return "", errors.New("`bubble` no es un módulo de ese proyecto")
			}
		}
		if prev.Thread == "" && !prev.Applied && prev.Manual {
			// Un spec nuevo que la persona corrigió a mano: la IA lo reescribe
			// entero, y el prompt le pide conservar esas correcciones.
			sp.Manual = true
		}
		sp.Project, sp.Bubble, sp.Title, sp.Markdown = ws.Id, a.Bubble, strings.TrimSpace(a.Title), a.Markdown
		sp.After = a.Markdown
	}
	s.Set("spec", sp)
	if err := r.app.Save(s); err != nil {
		return "", err
	}
	if sp.Thread != "" {
		return fmt.Sprintf("Cambios guardados: %d edición(es) sobre «%s». La persona los ve como cambios y los aplica con «Bubblear».",
			len(sp.Edits), sp.Title), nil
	}
	return fmt.Sprintf("Spec guardado: hilo nuevo «%s». La persona lo ve a la derecha y lo crea con «Bubblear».", sp.Title), nil
}

// bubbleSpec escribe el spec en Bubble, como la persona.
func bubbleSpec(app core.App, auth *core.Record, t *tree.Tree, base string, sp *Spec, prev Bubbled) (Bubbled, error) {
	out := prev
	out.init()
	out.Log = nil
	base = strings.TrimRight(base, "/")
	if sp.Applied {
		return out, errors.New("este spec ya está en Bubble: pídele a la IA el siguiente cambio")
	}
	if sp.Thread != "" {
		th, ws, repo, err := bubble.ThreadFor(app, auth, sp.Thread)
		if err != nil {
			return out, errors.New("el hilo ya no existe o no lo ves")
		}
		// El documento propuesto, con el hash que el hilo tenía al empezar la
		// propuesta: si cambió entretanto, no se pisa.
		body := sp.After
		if _, err := bubble.Apply(app, auth, t, ws, repo, th.GetString("doc_path"), th.GetString("name"),
			bubble.Patch{Base: sp.Base, Content: &body, Message: "spec desde Grill Me"}); err != nil {
			if errors.Is(err, bubble.ErrConflict) {
				return out, errors.New("el documento cambió desde que se propusieron los cambios: pídele a la IA que los rehaga sobre lo que hay ahora")
			}
			return out, err
		}
		out.Threads["spec"] = th.Id
		note := fmt.Sprintf("%d edición(es)", len(sp.Edits))
		if sp.Manual {
			note += ", con correcciones a mano"
		}
		out.Log = append(out.Log, LogLine{Key: "spec", Kind: "thread", Did: "set", Name: th.GetString("name"), ID: th.Id,
			URL: threadURL(app, base, th), Note: note})
		sp.Applied = true
		return out, nil
	}
	ws, repo, err := bubble.WorkspaceFor(app, auth, sp.Project)
	if err != nil {
		return out, errors.New("el proyecto ya no existe o no lo ves")
	}
	th, err := bubble.CreateThread(app, auth, ws, sp.Title, sp.Bubble)
	if err != nil {
		return out, err
	}
	body := sp.Markdown
	if _, err := bubble.Apply(app, auth, t, ws, repo, th.GetString("doc_path"), th.GetString("name"),
		bubble.Patch{Base: tree.Hash(""), Content: &body, Message: "spec desde Grill Me"}); err != nil {
		out.Log = append(out.Log, LogLine{Key: "spec", Kind: "thread", Did: "failed", Name: sp.Title, Note: "se creó sin documento: " + err.Error()})
	}
	out.Threads["spec"] = th.Id
	out.Log = append(out.Log, LogLine{Key: "spec", Kind: "thread", Did: "created", Name: sp.Title, ID: th.Id, URL: threadURL(app, base, th)})
	sp.Applied = true
	// Lo que siga son cambios sobre ese hilo.
	sp.Thread = th.Id
	return out, nil
}

// editSpec guarda lo que la persona escribió a mano en el spec. Si el spec ya
// estaba en Bubble, abre una propuesta nueva sobre ese hilo: sus cambios se
// enseñan y se aplican igual que los de la IA.
func (r *runner) editSpec(auth *core.Record, s *core.Record, text string) (Spec, error) {
	var sp Spec
	if err := s.UnmarshalJSONField("spec", &sp); err != nil || sp.After == "" {
		return sp, errors.New("todavía no hay spec")
	}
	if strings.TrimSpace(text) == "" {
		return sp, errors.New("el spec no puede quedar vacío")
	}
	if sp.Applied {
		th, ws, repo, err := bubble.ThreadFor(r.app, auth, sp.Thread)
		if err != nil {
			return sp, errors.New("el hilo ya no existe o no lo ves")
		}
		doc, err := bubble.ReadDoc(r.app, r.t, ws, repo, th.GetString("doc_path"))
		if err != nil {
			return sp, err
		}
		sp = Spec{Summary: sp.Summary, Thread: th.Id, Title: th.GetString("name"),
			Base: doc.Hash, Before: doc.Content}
	}
	sp.After, sp.Manual = text, true
	if sp.Thread == "" {
		sp.Markdown = text
	}
	s.Set("spec", sp)
	return sp, r.app.Save(s)
}

func specTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name: "spec_propose",
		Description: "Deja (o reemplaza) la propuesta de spec que la persona ve junto a la conversación. " +
			"Hilo NUEVO: `project`, `title` y `markdown` (el documento entero; `bubble` opcional). Hilo que YA " +
			"EXISTE: `thread` y `edits` ({old, new}: old es texto citado tal cual del documento PROPUESTO si hay " +
			"una propuesta abierta, o del documento del hilo si no; old vacío agrega al final). Nunca reemplaza " +
			"un documento existente. No escribe en Bubble: lo hace la " +
			"persona con «Bubblear».",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"summary":  map[string]any{"type": "string", "description": "markdown: lo acordado, lo descartado y lo que sigue abierto"},
				"thread":   map[string]any{"type": "string", "description": "id de un hilo que YA existe (leído con una tool)"},
				"project":  map[string]any{"type": "string", "description": "hilo nuevo: id o slug del proyecto"},
				"bubble":   map[string]any{"type": "string", "description": "hilo nuevo: id de un módulo de ese proyecto (opcional)"},
				"title":    map[string]any{"type": "string", "description": "hilo nuevo: su nombre, accionable"},
				"markdown": map[string]any{"type": "string", "description": "hilo nuevo: el documento entero"},
				"edits": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"old": map[string]any{"type": "string"},
						"new": map[string]any{"type": "string"},
						"all": map[string]any{"type": "boolean"},
					},
					"required": []string{"old", "new"},
				}},
			},
		},
	}}
}
