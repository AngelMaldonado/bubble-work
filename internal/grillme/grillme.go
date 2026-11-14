// Package grillme es Grill Me: una sesión de planeación con una IA que corre en
// el servidor, en el planeador.
//
// La persona escribe; el servidor le pasa la conversación al modelo (por un
// proxy compatible con OpenAI que configura el lead global: CLI Proxy API, el
// primero) junto con las tools de LECTURA de MCP, abiertas en proceso como esa
// persona (mcpapi.OpenLocal). El modelo lee lo que necesita, pregunta por rondas
// y deja una propuesta en cajas. Nada de eso escribe en Bubble: lo escribe la
// persona al pulsar «Bubblear» (Bubble, en board.go), con sus reglas y su
// nombre. Una conversación no calienta nada.
//
// La clave no sale del servidor. Rechazado: llamar al proxy desde el navegador,
// que la exponía, pedía abrir CORS y corría las tools en el cliente.
package grillme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/mcpapi"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

const (
	// pasos (llamadas al modelo) por turno: suficiente para leer media docena
	// de cosas y proponer; más es un modelo dando vueltas
	maxSteps = 20
	// lo que una tool devuelve entra entero en su turno; en turnos viejos se
	// recorta, porque ya se usó y sólo ocupa contexto
	toolKeep  = 16000
	toolOld   = 1500
	turnLimit = 8 * time.Minute
)

// Config es la fila de `ai_config`.
type Config struct {
	BaseURL string
	Key     string
	Model   string
	Updated string
}

func (c Config) ready() bool { return c.BaseURL != "" && c.Key != "" && c.Model != "" }

func loadConfig(app core.App) (Config, *core.Record) {
	r, err := app.FindFirstRecordByFilter("ai_config", "id != ''")
	if err != nil {
		return Config{}, nil
	}
	return Config{
		BaseURL: r.GetString("base_url"), Key: r.GetString("api_key"),
		Model: r.GetString("model"), Updated: r.GetString("updated"),
	}, r
}

func hint(key string) string {
	if key == "" {
		return ""
	}
	r := []rune(key)
	if len(r) <= 4 {
		return "••••"
	}
	return "••••" + string(r[len(r)-4:])
}

// runner lleva los turnos en curso: uno por sesión a la vez.
type runner struct {
	app  core.App
	t    *tree.Tree
	mu   sync.Mutex
	busy map[string]bool
	// para las pruebas: el cliente HTTP del proxy
	http *http.Client
}

func (r *runner) take(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.busy[id] {
		return false
	}
	r.busy[id] = true
	return true
}

func (r *runner) running(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy[id]
}

func (r *runner) free(id string) {
	r.mu.Lock()
	delete(r.busy, id)
	r.mu.Unlock()
}

// Register monta las rutas.
func Register(app core.App, t *tree.Tree) {
	r := &runner{app: app, t: t, busy: map[string]bool{}}

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Un turno que corría cuando se apagó el servidor no va a terminar.
		_, _ = se.App.DB().NewQuery(`UPDATE grillme_sessions SET status = 'failed',
			error = 'El servidor se reinició a mitad del turno. Vuelve a enviar tu mensaje.' WHERE status = 'thinking'`).Execute()

		person := apis.RequireAuth("users")

		// ---- configuración (lead global) ---------------------------------------

		se.Router.GET("/api/ai/config", func(e *core.RequestEvent) error {
			c, _ := loadConfig(e.App)
			out := map[string]any{"configured": c.ready(), "model": c.Model}
			if bubble.IsGlobalLead(e.Auth) {
				out["base_url"], out["key_hint"], out["updated"] = c.BaseURL, hint(c.Key), c.Updated
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		se.Router.POST("/api/ai/config", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return e.ForbiddenError("la IA de la instancia la configura el lead global", nil)
			}
			var body struct {
				BaseURL *string `json:"base_url"`
				Key     *string `json:"api_key"`
				Model   *string `json:"model"`
				Clear   bool    `json:"clear"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			_, row := loadConfig(e.App)
			if row == nil {
				col, err := e.App.FindCollectionByNameOrId("ai_config")
				if err != nil {
					return e.InternalServerError(err.Error(), err)
				}
				row = core.NewRecord(col)
			}
			if body.Clear {
				row.Set("base_url", "")
				row.Set("api_key", "")
				row.Set("model", "")
			}
			if body.BaseURL != nil {
				u := strings.TrimSpace(*body.BaseURL)
				if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
					return e.BadRequestError("la URL empieza con http:// o https://", nil)
				}
				row.Set("base_url", strings.TrimRight(u, "/"))
			}
			// Una clave vacía es «no la cambies»: el formulario nunca la tiene.
			if body.Key != nil && strings.TrimSpace(*body.Key) != "" {
				row.Set("api_key", strings.TrimSpace(*body.Key))
			}
			if body.Model != nil {
				row.Set("model", strings.TrimSpace(*body.Model))
			}
			if err := e.App.Save(row); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			c, _ := loadConfig(e.App)
			return e.JSON(http.StatusOK, map[string]any{"configured": c.ready(), "model": c.Model,
				"base_url": c.BaseURL, "key_hint": hint(c.Key), "updated": c.Updated})
		}).Bind(person)

		// Probar: lista los modelos. Con `base_url` / `api_key` en el cuerpo prueba
		// ésos (antes de guardarlos); sin ellos, los guardados.
		se.Router.POST("/api/ai/test", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return e.ForbiddenError("la IA de la instancia la configura el lead global", nil)
			}
			var body struct {
				BaseURL string `json:"base_url"`
				Key     string `json:"api_key"`
			}
			_ = e.BindBody(&body)
			c, _ := loadConfig(e.App)
			if s := strings.TrimSpace(body.BaseURL); s != "" {
				c.BaseURL = s
			}
			if s := strings.TrimSpace(body.Key); s != "" {
				c.Key = s
			}
			if c.BaseURL == "" || c.Key == "" {
				return e.BadRequestError("faltan la URL y la clave", nil)
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 20*time.Second)
			defer cancel()
			start := time.Now()
			models, err := (Client{BaseURL: c.BaseURL, Key: c.Key, HTTP: r.http}).Models(ctx)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"models": models, "ms": time.Since(start).Milliseconds()})
		}).Bind(person)

		// ---- sesiones ------------------------------------------------------------

		se.Router.GET("/api/grillme/sessions", func(e *core.RequestEvent) error {
			filter := "owner = {:o}"
			params := dbx.Params{"o": e.Auth.Id}
			if team := e.Request.URL.Query().Get("team"); team != "" {
				filter += " && team = {:t}"
				params["t"] = team
			}
			rows, err := e.App.FindRecordsByFilter("grillme_sessions", filter, "-updated", 200, 0, params)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			out := make([]map[string]any, 0, len(rows))
			for _, s := range rows {
				out = append(out, sessionView(s))
			}
			c, _ := loadConfig(e.App)
			return e.JSON(http.StatusOK, map[string]any{"sessions": out, "configured": c.ready()})
		}).Bind(person)

		// Crear con el primer mensaje: una sesión vacía es una fila de historial
		// que no dice nada.
		se.Router.POST("/api/grillme/sessions", func(e *core.RequestEvent) error {
			var body struct {
				Team  string   `json:"team"`
				Mode  string   `json:"mode"`
				Text  string   `json:"text"`
				Files []string `json:"files"`
				Refs  []Ref    `json:"refs"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			text := strings.TrimSpace(body.Text)
			if text == "" && len(body.Files) == 0 {
				return e.BadRequestError("escribe qué quieres, o adjunta algo", nil)
			}
			mode := body.Mode
			if mode == "" {
				mode = "chat"
			}
			if mode != "chat" && mode != "plan" && mode != "spec" {
				return e.BadRequestError("el modo es chat, plan o spec", nil)
			}
			team, err := bubble.ResolveTeam(e.App, e.Auth, body.Team)
			if err != nil || !bubble.InTeam(e.App, e.Auth, team) {
				return e.BadRequestError("no eres parte de ese equipo", err)
			}
			if c, _ := loadConfig(e.App); !c.ready() {
				return e.BadRequestError("la IA no está configurada: el lead global la pone en Ajustes → IA", nil)
			}
			col, err := e.App.FindCollectionByNameOrId("grillme_sessions")
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			s := core.NewRecord(col)
			s.Set("owner", e.Auth.Id)
			s.Set("team", team)
			title := text
			if title == "" {
				title = "Sobre lo adjunto"
			}
			s.Set("title", titleOf(title))
			s.Set("mode", mode)
			s.Set("status", "idle")
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			if err := r.start(s, e.Auth, bubble.BaseURL(e.App, e.Request), text, body.Files, body.Refs, nil); err != nil {
				// Una sesión sin su primer mensaje no dice nada: se va.
				_ = e.App.Delete(s)
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusCreated, sessionView(s))
		}).Bind(person)

		se.Router.GET("/api/grillme/sessions/{id}", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			return e.JSON(http.StatusOK, r.detail(e.Auth, s))
		}).Bind(person)

		se.Router.POST("/api/grillme/sessions/{id}/messages", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			var body struct {
				Text     string    `json:"text"`
				Files    []string  `json:"files"`
				Refs     []Ref     `json:"refs"`
				Comments []Comment `json:"comments"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			text := strings.TrimSpace(body.Text)
			comments, err := cleanComments(body.Comments)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			if text == "" && len(body.Files) == 0 && len(comments) == 0 {
				return e.BadRequestError("el mensaje está vacío", nil)
			}
			if c, _ := loadConfig(e.App); !c.ready() {
				return e.BadRequestError("la IA no está configurada: el lead global la pone en Ajustes → IA", nil)
			}
			if err := r.start(s, e.Auth, bubble.BaseURL(e.App, e.Request), text, body.Files, body.Refs, comments); err != nil {
				return e.JSON(http.StatusConflict, map[string]any{"message": err.Error()})
			}
			return e.JSON(http.StatusAccepted, sessionView(s))
		}).Bind(person)

		se.Router.PATCH("/api/grillme/sessions/{id}", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			var body struct {
				Title string `json:"title"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			if t := strings.TrimSpace(body.Title); t != "" {
				s.Set("title", titleOf(t))
				if err := e.App.Save(s); err != nil {
					return e.BadRequestError(err.Error(), err)
				}
			}
			return e.JSON(http.StatusOK, sessionView(s))
		}).Bind(person)

		se.Router.DELETE("/api/grillme/sessions/{id}", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if r.running(s.Id) {
				return e.JSON(http.StatusConflict, map[string]any{"message": "espera a que termine el turno"})
			}
			if err := e.App.Delete(s); err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(person)

		// Bubblear: crear la estructura de la propuesta, como la persona.
		se.Router.POST("/api/grillme/sessions/{id}/bubble", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return e.JSON(http.StatusConflict, map[string]any{"message": "espera a que termine el turno"})
			}
			defer r.free(s.Id)
			var prev Bubbled
			_ = s.UnmarshalJSONField("bubbled", &prev)
			if s.GetString("mode") == "spec" {
				var sp Spec
				if err := s.UnmarshalJSONField("spec", &sp); err != nil || sp.After == "" {
					return e.BadRequestError("todavía no hay spec", nil)
				}
				out, err := bubbleSpec(e.App, e.Auth, r.t, bubble.BaseURL(e.App, e.Request), &sp, prev)
				if err != nil {
					return e.BadRequestError(err.Error(), err)
				}
				s.Set("spec", sp)
				s.Set("bubbled", out)
				if err := e.App.Save(s); err != nil {
					return e.InternalServerError(err.Error(), err)
				}
				return e.JSON(http.StatusOK, out)
			}
			var b Board
			if err := s.UnmarshalJSONField("board", &b); err != nil || b.empty() {
				return e.BadRequestError("todavía no hay propuesta", nil)
			}
			out := Bubble(e.App, e.Auth, r.t, bubble.BaseURL(e.App, e.Request), s.GetString("team"),
				s.GetString("title"), b, prev)
			s.Set("bubbled", out)
			if err := e.App.Save(s); err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		// Editar a mano el resumen de la propuesta de planeación.
		se.Router.PUT("/api/grillme/sessions/{id}/summary", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return e.JSON(http.StatusConflict, map[string]any{"message": "espera a que la IA termine el turno"})
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			var b Board
			if err := s.UnmarshalJSONField("board", &b); err != nil || b.empty() {
				return e.BadRequestError("todavía no hay propuesta", nil)
			}
			b.Summary, b.Edited = body.Markdown, true
			s.Set("board", b)
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"summary": b.Summary, "summary_html": md.RenderHTML(b.Summary)})
		}).Bind(person)

		// Editar a mano el README de un proyecto nuevo de la propuesta, antes de
		// bubblearlo. Después es un documento del proyecto, y se edita allá.
		se.Router.PUT("/api/grillme/sessions/{id}/projects/{key}/readme", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return e.JSON(http.StatusConflict, map[string]any{"message": "espera a que la IA termine el turno"})
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			if len([]rune(body.Markdown)) > maxReadme {
				return e.BadRequestError(fmt.Sprintf("el README tiene hasta %d caracteres", maxReadme), nil)
			}
			key := e.Request.PathValue("key")
			var b Board
			_ = s.UnmarshalJSONField("board", &b)
			var done Bubbled
			_ = s.UnmarshalJSONField("bubbled", &done)
			if done.Readmes[key] {
				return e.JSON(http.StatusConflict, map[string]any{"message": "ese README ya está en Bubble: edítalo en el proyecto"})
			}
			i := slices.IndexFunc(b.Projects, func(p NewProject) bool { return p.Key == key })
			if i < 0 {
				return e.NotFoundError("ese proyecto no está en la propuesta", nil)
			}
			b.Projects[i].Readme, b.Projects[i].Edited = body.Markdown, true
			s.Set("board", b)
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"readme": body.Markdown, "readme_html": md.RenderHTML(body.Markdown)})
		}).Bind(person)

		// Editar a mano una página de la wiki propuesta, antes de escribirla.
		se.Router.PUT("/api/grillme/sessions/{id}/docs/{key}", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return e.JSON(http.StatusConflict, map[string]any{"message": "espera a que la IA termine el turno"})
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			if strings.TrimSpace(body.Markdown) == "" || len([]rune(body.Markdown)) > maxWikiDoc {
				return e.BadRequestError(fmt.Sprintf("la página no va vacía y tiene hasta %d caracteres", maxWikiDoc), nil)
			}
			key := e.Request.PathValue("key")
			var b Board
			_ = s.UnmarshalJSONField("board", &b)
			var done Bubbled
			_ = s.UnmarshalJSONField("bubbled", &done)
			if _, written := done.Docs[key]; written {
				return e.JSON(http.StatusConflict, map[string]any{"message": "esa página ya está en la wiki: edítala allá"})
			}
			i := slices.IndexFunc(b.Docs, func(d WikiDoc) bool { return d.Key == key })
			if i < 0 {
				return e.NotFoundError("esa página no está en la propuesta", nil)
			}
			b.Docs[i].Markdown, b.Docs[i].Edited = body.Markdown, true
			s.Set("board", b)
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"markdown": body.Markdown, "html": md.RenderHTML(body.Markdown)})
		}).Bind(person)

		// Editar el spec a mano.
		se.Router.PUT("/api/grillme/sessions/{id}/spec", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return e.JSON(http.StatusConflict, map[string]any{"message": "espera a que la IA termine el turno"})
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("no se pudo leer", err)
			}
			if _, err := r.editSpec(e.Auth, s, body.Markdown); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, r.specView(e.Auth, s))
		}).Bind(person)

		// ---- archivos y referencias -------------------------------------------------

		se.Router.POST("/api/grillme/files", upload).Bind(person)
		se.Router.PATCH("/api/grillme/files/{id}", transcribe).Bind(person)
		se.Router.DELETE("/api/grillme/files/{id}", dropFile).Bind(person)
		se.Router.GET("/api/grillme/refs", r.refs).Bind(person)

		return se.Next()
	})
}

// own es la sesión de la URL, si es de quien pregunta. Una ajena es un 404:
// no se dice que existe.
func own(e *core.RequestEvent) (*core.Record, error) {
	s, err := e.App.FindRecordById("grillme_sessions", e.Request.PathValue("id"))
	if err != nil || s.GetString("owner") != e.Auth.Id {
		return nil, e.NotFoundError("no existe", nil)
	}
	return s, nil
}

func titleOf(text string) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	line = strings.TrimLeft(line, "# ")
	if r := []rune(line); len(r) > 80 {
		line = string(r[:79]) + "…"
	}
	if line == "" {
		line = "Sesión sin título"
	}
	return line
}

func sessionView(s *core.Record) map[string]any {
	var b Board
	_ = s.UnmarshalJSONField("board", &b)
	var sp Spec
	_ = s.UnmarshalJSONField("spec", &sp)
	mode := s.GetString("mode")
	if mode == "" {
		mode = "plan"
	}
	return map[string]any{
		"id": s.Id, "title": s.GetString("title"), "team": s.GetString("team"), "mode": mode,
		"status": s.GetString("status"), "error": s.GetString("error"),
		"boxes": len(b.Boxes), "spec": sp.After != "", "created": s.GetString("created"), "updated": s.GetString("updated"),
	}
}

// MessageView es un turno como lo dibuja la pantalla.
type MessageView struct {
	ID      string         `json:"id"`
	Role    string         `json:"role"`
	Content string         `json:"content"`
	HTML    string         `json:"html,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
	Created string         `json:"created"`
}

func (r *runner) detail(auth *core.Record, s *core.Record) map[string]any {
	rows, _ := r.app.FindRecordsByFilter("grillme_messages", "session = {:s}", "n", 0, 0, dbx.Params{"s": s.Id})
	msgs := make([]MessageView, 0, len(rows))
	for _, m := range rows {
		v := MessageView{ID: m.Id, Role: m.GetString("role"), Content: m.GetString("content"), Created: m.GetString("created")}
		_ = m.UnmarshalJSONField("data", &v.Data)
		if v.Role == "tool" {
			// Lo que leyó una tool es para el modelo; la pantalla sólo dice qué.
			v.Content = ""
		} else if strings.TrimSpace(v.Content) != "" {
			v.HTML = md.RenderHTML(v.Content)
		}
		if qh := questionHTML(v.Data); len(qh) > 0 {
			v.Data["q_html"] = qh
		}
		msgs = append(msgs, v)
	}
	var b Board
	_ = s.UnmarshalJSONField("board", &b)
	var done Bubbled
	_ = s.UnmarshalJSONField("bubbled", &done)
	team := s.GetString("team")
	busy := r.running(s.Id)
	// A dónde lleva cada tarjeta ya bubbleada, si la persona todavía la ve.
	links := map[string]string{}
	for key, id := range done.Threads {
		if th, _, _, err := bubble.ThreadFor(r.app, auth, id); err == nil {
			links[key] = threadURL(r.app, "", th)
		}
	}
	return map[string]any{
		"spec":    r.specView(auth, s),
		"session": sessionView(s), "messages": msgs, "board": b, "bubbled": done,
		"summary_html":  md.RenderHTML(b.Summary),
		"readme_html":   readmeHTML(b),
		"doc_html":      docHTML(b),
		"doc_links":     docLinks(r.app, auth, done),
		"project_links": projectLinks(r.app, auth, done),
		"names":         r.names(auth, b),
		"links":         links,
		"sequence":      bubble.SequenceOn(r.app, team),
		"lead":          bubble.LeadsTeam(r.app, auth, team),
		"running":       busy,
	}
}

// specView es la propuesta del modo spec como la dibuja el panel: a dónde va,
// el documento renderizado y, si es un hilo que ya existe, el antes y el
// después para enseñar los cambios.
func (r *runner) specView(auth *core.Record, s *core.Record) map[string]any {
	var sp Spec
	if s.UnmarshalJSONField("spec", &sp) != nil || sp.After == "" {
		return nil
	}
	out := map[string]any{
		"summary_html": md.RenderHTML(sp.Summary), "title": sp.Title, "html": md.RenderHTML(sp.After),
		"applied": sp.Applied, "edits": len(sp.Edits), "markdown": sp.After, "manual": sp.Manual,
	}
	if sp.Thread != "" && len(sp.Edits) > 0 {
		out["thread"], out["before"], out["after"] = sp.Thread, sp.Before, sp.After
	}
	if sp.Thread != "" {
		if th, ws, _, err := bubble.ThreadFor(r.app, auth, sp.Thread); err == nil {
			out["where"] = fmt.Sprintf("%s · #%d", ws.GetString("name"), th.GetInt("seq"))
			out["url"] = threadURL(r.app, "", th)
		}
	} else if ws, _, err := bubble.WorkspaceFor(r.app, auth, sp.Project); err == nil {
		where := ws.GetString("name")
		if b, err := r.app.FindRecordById("bubbles", sp.Bubble); err == nil && b.GetString("workspace") == ws.Id {
			where += " › " + b.GetString("name")
		}
		out["where"] = where
	}
	return out
}

// names: cómo se llama lo que la propuesta nombra por id, si la persona lo ve.
func (r *runner) names(auth *core.Record, b Board) map[string]string {
	out := map[string]string{}
	for _, d := range b.Docs {
		if id := d.Project.ID; id != "" {
			if ws, _, err := bubble.WorkspaceFor(r.app, auth, id); err == nil {
				out[id] = ws.GetString("name")
			}
		}
	}
	for _, box := range b.Boxes {
		if id := box.Project.ID; id != "" {
			if ws, _, err := bubble.WorkspaceFor(r.app, auth, id); err == nil {
				out[id] = ws.GetString("name")
			}
		}
		if id := box.Bubble; id != "" {
			if x, err := r.app.FindRecordById("bubbles", id); err == nil {
				if _, _, err := bubble.WorkspaceFor(r.app, auth, x.GetString("workspace")); err == nil {
					out[id] = x.GetString("name")
				}
			}
		}
		for _, it := range box.Items {
			if it.Thread != "" {
				if th, _, _, err := bubble.ThreadFor(r.app, auth, it.Thread); err == nil {
					out[it.Thread] = th.GetString("name")
				}
			}
		}
	}
	return out
}

// ---- el turno --------------------------------------------------------------------

// start guarda el mensaje de la persona y corre el turno en segundo plano: la
// pantalla se entera de cada paso en vivo (las filas tienen regla de lectura).
func (r *runner) start(s *core.Record, auth *core.Record, base, text string, fileIDs []string, refs []Ref, comments []Comment) error {
	if !r.take(s.Id) {
		return errors.New("la IA todavía está contestando el mensaje anterior")
	}
	files, err := claim(r.app, auth, s.Id, fileIDs)
	if err != nil {
		r.free(s.Id)
		return err
	}
	extra := map[string]any{}
	if len(files) > 0 {
		extra["files"] = files
	}
	if ctx, kept := r.resolve(auth, refs); len(kept) > 0 {
		extra["refs"], extra["ref_ctx"] = kept, ctx
	}
	if len(comments) > 0 {
		extra["comments"] = comments
	}
	if err := r.save(s.Id, Message{Role: "user", Content: text}, extra); err != nil {
		r.free(s.Id)
		return err
	}
	s.Set("status", "thinking")
	s.Set("error", "")
	if err := r.app.Save(s); err != nil {
		r.free(s.Id)
		return err
	}
	go func() {
		defer r.free(s.Id)
		err := r.turn(s.Id, auth, base)
		fresh, ferr := r.app.FindRecordById("grillme_sessions", s.Id)
		if ferr != nil {
			return // la borraron mientras pensaba
		}
		fresh.Set("status", "idle")
		if err != nil {
			slog.Warn("grill me: turno fallido", "session", s.Id, "err", err)
			fresh.Set("status", "failed")
			msg := err.Error()
			if r := []rune(msg); len(r) > 1900 {
				msg = string(r[:1900])
			}
			fresh.Set("error", msg)
		}
		_ = r.app.Save(fresh)
	}()
	return nil
}

func (r *runner) save(session string, m Message, extra map[string]any) error {
	col, err := r.app.FindCollectionByNameOrId("grillme_messages")
	if err != nil {
		return err
	}
	var row struct {
		N int `db:"n"`
	}
	_ = r.app.DB().NewQuery("SELECT COALESCE(MAX(n), 0) AS n FROM grillme_messages WHERE session = {:s}").
		Bind(dbx.Params{"s": session}).One(&row)
	rec := core.NewRecord(col)
	rec.Set("session", session)
	rec.Set("role", m.Role)
	rec.Set("content", m.Content)
	rec.Set("n", row.N+1)
	data := map[string]any{}
	if len(m.ToolCalls) > 0 {
		data["tool_calls"] = m.ToolCalls
	}
	if m.ToolCallID != "" {
		data["tool_call_id"] = m.ToolCallID
		data["name"] = m.Name
	}
	for k, v := range extra {
		data[k] = v
	}
	if len(data) > 0 {
		rec.Set("data", data)
	}
	return r.app.Save(rec)
}

// history es la conversación en el formato del modelo. Lo que devolvió una
// tool en un turno viejo se recorta: ya se usó.
func (r *runner) history(session string) ([]Message, error) {
	rows, err := r.app.FindRecordsByFilter("grillme_messages", "session = {:s}", "n", 0, 0, dbx.Params{"s": session})
	if err != nil {
		return nil, err
	}
	lastUser := 0
	for i, m := range rows {
		if m.GetString("role") == "user" {
			lastUser = i
		}
	}
	out := make([]Message, 0, len(rows))
	for i, m := range rows {
		msg := Message{Role: m.GetString("role"), Content: m.GetString("content")}
		var data struct {
			ToolCalls  []ToolCall `json:"tool_calls"`
			ToolCallID string     `json:"tool_call_id"`
			Name       string     `json:"name"`
			Files      []FileRef  `json:"files"`
			RefCtx     string     `json:"ref_ctx"`
			Comments   []Comment  `json:"comments"`
		}
		_ = m.UnmarshalJSONField("data", &data)
		msg.ToolCalls, msg.ToolCallID, msg.Name = data.ToolCalls, data.ToolCallID, data.Name
		if msg.Role == "user" && (len(data.Files) > 0 || data.RefCtx != "" || len(data.Comments) > 0) {
			msg = r.userParts(withComments(msg.Content, data.Comments), data.Files, data.RefCtx)
		}
		if msg.Role == "tool" && i < lastUser {
			msg.Content = clip(msg.Content, toolOld)
		}
		out = append(out, msg)
	}
	return out, nil
}

// userParts arma un mensaje de la persona con lo que trajo: lo que citó con @,
// las transcripciones de sus audios y sus imágenes.
func (r *runner) userParts(text string, files []FileRef, refCtx string) Message {
	var b strings.Builder
	b.WriteString(text)
	if refCtx != "" {
		b.WriteString("\n\n" + refCtx)
	}
	var images []Part
	for _, f := range files {
		switch f.Kind {
		case "audio":
			b.WriteString(fmt.Sprintf("\n\n[Nota de voz «%s», transcrita en el navegador — puede tener errores de transcripción]\n%s",
				f.Name, strings.TrimSpace(f.Transcript)))
		case "image":
			if p, ok := imagePart(r.app, f.ID); ok {
				images = append(images, p)
				b.WriteString(fmt.Sprintf("\n\n[Imagen adjunta: «%s»]", f.Name))
			} else {
				b.WriteString(fmt.Sprintf("\n\n[Imagen «%s»: ya no se pudo leer]", f.Name))
			}
		}
	}
	all := strings.TrimSpace(b.String())
	if len(images) == 0 {
		return Message{Role: "user", Content: all}
	}
	return Message{Role: "user", Content: all, Parts: append([]Part{{Type: "text", Text: all}}, images...)}
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n…(recortado)"
}

func (r *runner) system(auth *core.Record, s *core.Record) string {
	team := s.GetString("team")
	tname := bubble.TeamRefOf(r.app, team).Name
	seqOn := bubble.SequenceOn(r.app, team)
	lead := bubble.LeadsTeam(r.app, auth, team)
	seq, seqHint := "Este equipo NO tiene la secuencia encendida.", "Como no hay secuencia, `step` se ignora: no lo pongas."
	if seqOn {
		seq = "Este equipo la tiene encendida."
		seqHint = "Al bubblear se agrega DESPUÉS de la secuencia actual del equipo."
		if !lead {
			seqHint += " Pero la persona no lidera el equipo, así que no se aplicará: dilo si propones un orden."
		}
	}
	leadHint := "La persona lidera el equipo: la prioridad propia se aplicará."
	if !lead {
		leadHint = "La persona no lidera el equipo: la prioridad propia no se aplicará, mejor no la pongas."
	}
	name := auth.GetString("display_name")
	if name == "" {
		name = auth.GetString("email")
	}
	var text string
	switch s.GetString("mode") {
	case "chat":
		text = bubble.Prompt(r.app, "grill_me_chat", prompts.GrillMeChat())
	case "spec":
		text = bubble.Prompt(r.app, "grill_me_spec", prompts.GrillMeSpec())
	default:
		text = bubble.Prompt(r.app, "grill_me", prompts.GrillMe())
	}
	for k, v := range map[string]string{
		"{{person}}": name, "{{team}}": tname + " (id " + team + ")",
		"{{date}}": time.Now().Format("2006-01-02"), "{{sequence}}": seq,
		"{{sequence_hint}}": seqHint, "{{lead_hint}}": leadHint,
	} {
		text = strings.ReplaceAll(text, k, v)
	}
	var b Board
	if s.GetString("mode") != "spec" && s.UnmarshalJSONField("board", &b) == nil && !b.empty() {
		raw, _ := json.Marshal(b)
		text += "\n\n## Propuesta vigente\n\nLa última que dejaste con `plan_propose` (la persona la ve a la derecha):\n\n```json\n" + string(raw) + "\n```\n"
		if b.Edited {
			text += "\nLa persona EDITÓ el `summary` a mano: si vuelves a proponer, parte de ese texto y conserva sus correcciones.\n"
		}
		for _, d := range b.Docs {
			if d.Edited {
				text += "\nLa persona EDITÓ a mano la página `" + d.Key + "` (" + d.Path + "): si vuelves a proponer, parte de ese texto y conserva sus correcciones.\n"
			}
		}
		for _, pr := range b.Projects {
			if pr.Edited {
				text += "\nLa persona EDITÓ a mano el `readme` del proyecto nuevo `" + pr.Key + "`: si vuelves a proponer, parte de ese texto y conserva sus correcciones.\n"
			}
		}
	}
	var sp Spec
	if s.GetString("mode") == "spec" && s.UnmarshalJSONField("spec", &sp) == nil && sp.After != "" {
		switch {
		case sp.Applied:
			text += fmt.Sprintf("\n\n## El spec ya está en Bubble\n\nLa persona lo bubbleó en el hilo con id %s. Cualquier cambio son `edits` sobre ese hilo (léelo antes con `document_read`).\n", sp.Thread)
		case sp.Thread != "":
			text += fmt.Sprintf("\n\n## Propuesta vigente\n\nCambios sin aplicar sobre el hilo %s «%s». Tus próximas `edits` se aplican sobre ESTE documento propuesto (no sobre el del hilo), así que cita `old` de aquí:\n\n", sp.Thread, sp.Title) + sp.After + "\n"
		default:
			text += "\n\n## Propuesta vigente\n\nEl spec del hilo nuevo «" + sp.Title + "», sin aplicar todavía:\n\n" + sp.Markdown + "\n"
		}
		if sp.Manual && !sp.Applied {
			text += "\nLa persona EDITÓ este spec a mano: conserva sus correcciones en lo que propongas.\n"
		}
	}
	return text
}

func (r *runner) turn(session string, auth *core.Record, base string) error {
	ctx, cancel := context.WithTimeout(context.Background(), turnLimit)
	defer cancel()
	cfg, _ := loadConfig(r.app)
	if !cfg.ready() {
		return errors.New("la IA no está configurada: el lead global la pone en Ajustes → IA")
	}
	client := Client{BaseURL: cfg.BaseURL, Key: cfg.Key, HTTP: r.http}

	local, err := mcpapi.OpenLocal(ctx, r.app, auth, base, mcpapi.PlanningReads)
	if err != nil {
		return err
	}
	defer local.Close()
	s0, err := r.app.FindRecordById("grillme_sessions", session)
	if err != nil {
		return nil
	}
	var tools []Tool
	switch s0.GetString("mode") {
	case "chat":
	case "spec":
		tools = []Tool{specTool(), askTool()}
	default:
		tools = []Tool{proposeTool(), askTool()}
	}
	for _, t := range local.Tools {
		tools = append(tools, Tool{Type: "function", Function: ToolFunction{
			Name: t.Name, Description: t.Description, Parameters: t.InputSchema}})
	}

	for step := 0; step < maxSteps; step++ {
		s, err := r.app.FindRecordById("grillme_sessions", session)
		if err != nil {
			return nil // la borraron
		}
		hist, err := r.history(session)
		if err != nil {
			return err
		}
		msgs := append([]Message{{Role: "system", Content: r.system(auth, s)}}, hist...)
		reply, err := client.Chat(ctx, cfg.Model, msgs, tools)
		if err != nil {
			return err
		}
		if err := r.save(session, reply, nil); err != nil {
			return err
		}
		if len(reply.ToolCalls) == 0 {
			return nil
		}
		wait := false
		for _, call := range reply.ToolCalls {
			out, failed, stop := r.call(ctx, local, auth, s, call)
			wait = wait || stop
			extra := map[string]any{}
			if failed {
				extra["failed"] = true
			}
			if err := r.save(session, Message{Role: "tool", ToolCallID: call.ID, Name: call.Function.Name,
				Content: clip(out, toolKeep)}, extra); err != nil {
				return err
			}
		}
		if wait {
			return nil
		}
	}
	return r.save(session, Message{Role: "assistant",
		Content: "Llegué al límite de pasos de este turno. Dime si sigo, o qué ajusto."}, nil)
}

// call ejecuta una llamada del modelo. `stop` = terminar el turno: le toca a
// la persona.
func (r *runner) call(ctx context.Context, local *mcpapi.Local, auth *core.Record, s *core.Record, call ToolCall) (out string, failed, stop bool) {
	args := json.RawMessage(call.Function.Arguments)
	mode := s.GetString("mode")
	// Una tool propia de otro modo no se ejecuta: el modelo la vio en un turno
	// viejo o la inventó.
	if (call.Function.Name == "plan_propose" && mode != "plan" && mode != "") ||
		(call.Function.Name == "spec_propose" && mode != "spec") ||
		(call.Function.Name == "ask_user" && mode == "chat") {
		return "esa tool no es de este modo", true, false
	}
	switch call.Function.Name {
	case "spec_propose":
		msg, err := r.proposeSpec(auth, s, args)
		if err != nil {
			return "no se guardó: " + err.Error(), true, false
		}
		return msg, false, false
	case "plan_propose":
		var b Board
		if err := json.Unmarshal(args, &b); err != nil {
			return "la propuesta no es JSON válido: " + err.Error(), true, false
		}
		if err := b.Validate(); err != nil {
			return "no se guardó: " + err.Error(), true, false
		}
		var prev Board
		_ = s.UnmarshalJSONField("board", &prev)
		b.Edited = prev.Edited  // que la persona corrigió el resumen sigue siendo cierto
		for i := range b.Docs { // y una página de la wiki
			for _, old := range prev.Docs {
				if old.Key == b.Docs[i].Key && old.Edited {
					b.Docs[i].Edited = true
				}
			}
		}
		for i := range b.Projects { // y que corrigió un README, también
			for _, old := range prev.Projects {
				if old.Key == b.Projects[i].Key && old.Edited {
					b.Projects[i].Edited = true
				}
			}
		}
		s.Set("board", b)
		if err := r.app.Save(s); err != nil {
			return "no se pudo guardar: " + err.Error(), true, false
		}
		n := 0
		for _, x := range b.Boxes {
			n += len(x.Items)
		}
		return fmt.Sprintf("Propuesta guardada: %d proyectos nuevos, %d páginas de la wiki, %d cajas, %d tarjetas. La persona la ve a la derecha y la crea con «Bubblear».",
			len(b.Projects), len(b.Docs), len(b.Boxes), n), false, false
	case "ask_user":
		var q struct {
			Questions []struct {
				ID      string   `json:"id"`
				Title   string   `json:"title"`
				Choices []string `json:"choices"`
			} `json:"questions"`
		}
		if err := json.Unmarshal(args, &q); err != nil || len(q.Questions) == 0 {
			return "ask_user necesita `questions`, cada una con id, title y choices", true, false
		}
		return "Preguntas mostradas. Termina tu turno: la persona contesta en su siguiente mensaje.", false, true
	}
	out, failed, err := local.Call(ctx, call.Function.Name, args)
	if err != nil {
		return err.Error(), true, false
	}
	return out, failed, false
}

func proposeTool() Tool {
	str := map[string]any{"type": "string"}
	level := map[string]any{"type": "string", "enum": []string{"high", "mid", "low"}}
	item := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":      map[string]any{"type": "string", "description": "corta y estable: infra-1"},
			"title":    map[string]any{"type": "string", "description": "el nombre del hilo, accionable"},
			"why":      map[string]any{"type": "string", "description": "para qué existe"},
			"next":     map[string]any{"type": "string", "description": "la siguiente acción concreta"},
			"thread":   map[string]any{"type": "string", "description": "id de un hilo que YA existe (leído con una tool); sin él es uno nuevo"},
			"steps":    map[string]any{"type": "array", "items": str, "description": "3 a 7 pasos verificables"},
			"priority": map[string]any{"type": "string", "enum": []string{"P1", "P2", "P3", "P4"}},
			"step":     map[string]any{"type": "integer", "description": "lugar en la secuencia: 1, 2, 3…; mismo número = en paralelo"},
		},
		"required": []string{"key", "title"},
	}
	box := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":   map[string]any{"type": "string", "description": "corta y estable: infra"},
			"title": map[string]any{"type": "string", "description": "el área; es el nombre del módulo si se crea"},
			"why":   str,
			"project": map[string]any{"type": "object", "properties": map[string]any{
				"id":  map[string]any{"type": "string", "description": "id o slug de un proyecto que existe"},
				"key": map[string]any{"type": "string", "description": "la key de un proyecto NUEVO de `projects`"},
			}},
			"bubble":  map[string]any{"type": "string", "description": "id de un módulo que YA existe en ese proyecto; sin él se crea uno"},
			"outcome": map[string]any{"type": "string", "description": "el resultado del módulo nuevo"},
			"impact":  level,
			"urgency": level,
			"items":   map[string]any{"type": "array", "items": item},
		},
		"required": []string{"key", "title", "project", "impact", "urgency", "items"},
	}
	return Tool{Type: "function", Function: ToolFunction{
		Name: "plan_propose",
		Description: "Deja (o reemplaza entera) la propuesta en cajas que la persona ve junto a la conversación. " +
			"No crea nada en Bubble: lo crea la persona con «Bubblear».",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"summary": map[string]any{"type": "string", "description": "markdown: qué se acordó y qué se descartó"},
				"projects": map[string]any{"type": "array", "description": "los proyectos NUEVOS que propones (sólo si ninguno existente sirve)", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"key":    map[string]any{"type": "string", "description": "corta y estable: comandas"},
						"name":   map[string]any{"type": "string", "description": "el nombre del proyecto"},
						"why":    map[string]any{"type": "string", "description": "una línea: para qué existe"},
						"readme": map[string]any{"type": "string", "description": "markdown: el README entero del proyecto"},
					},
					"required": []string{"key", "name", "readme"},
				}},
				"docs": map[string]any{"type": "array", "description": "páginas de la wiki que escribe: la especificación del proyecto, si la persona eligió escribirla", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"key":   map[string]any{"type": "string", "description": "corta y estable: spec"},
						"title": map[string]any{"type": "string", "description": "el título de la página"},
						"project": map[string]any{"type": "object", "properties": map[string]any{
							"id":  map[string]any{"type": "string", "description": "id o slug de un proyecto que existe"},
							"key": map[string]any{"type": "string", "description": "la key de un proyecto NUEVO de `projects`"},
						}},
						"path":     map[string]any{"type": "string", "description": "docs/<nombre>.md; sin ella sale del título"},
						"markdown": map[string]any{"type": "string", "description": "la página entera, en markdown"},
					},
					"required": []string{"key", "title", "project", "markdown"},
				}},
				"boxes": map[string]any{"type": "array", "items": box},
			},
			"required": []string{},
		},
	}}
}

// questionHTML dibuja el cuerpo de cada pregunta de ask_user: es markdown, y
// puede traer un diagrama. Por id de pregunta, que no se repite en la sesión.
func questionHTML(data map[string]any) map[string]string {
	calls, _ := data["tool_calls"].([]any)
	out := map[string]string{}
	for _, c := range calls {
		call, _ := c.(map[string]any)
		fn, _ := call["function"].(map[string]any)
		if fn == nil || fn["name"] != "ask_user" {
			continue
		}
		raw, _ := fn["arguments"].(string)
		var a struct {
			Questions []struct {
				ID   string `json:"id"`
				Body string `json:"body"`
			} `json:"questions"`
		}
		if json.Unmarshal([]byte(raw), &a) != nil {
			continue
		}
		for _, q := range a.Questions {
			if q.ID != "" && strings.TrimSpace(q.Body) != "" {
				out[q.ID] = md.RenderHTML(q.Body)
			}
		}
	}
	return out
}

func askTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name: "ask_user",
		Description: "Hace una ronda del interrogatorio: la frontera entera (las decisiones cuyos prerrequisitos ya " +
			"están resueltos), con opciones como botones, tu recomendación y la sugerida marcada. Después termina tu turno.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"questions": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":             map[string]any{"type": "string", "description": "Q1, Q2… sin repetir en la sesión"},
						"title":          map[string]any{"type": "string"},
						"body":           map[string]any{"type": "string", "description": "markdown: contexto, costos de cada opción"},
						"choices":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "etiquetas cortas"},
						"recommendation": map[string]any{"type": "string", "description": "cuál recomiendas y por qué"},
						"suggested":      map[string]any{"type": "string", "description": "la opción que recomiendas, copiada TAL CUAL de choices: va marcada"},
						"round":          map[string]any{"type": "integer", "description": "la ronda del interrogatorio: 1, 2, 3…"},
						"depends_on":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "los ids de las preguntas ya contestadas que la desbloquearon"},
					},
					"required": []string{"id", "title", "choices"},
				}},
			},
			"required": []string{"questions"},
		},
	}}
}

func (b Board) empty() bool { return len(b.Boxes) == 0 && len(b.Projects) == 0 && len(b.Docs) == 0 }

// readmeHTML dibuja el README de cada proyecto nuevo, por key.
func readmeHTML(b Board) map[string]string {
	out := map[string]string{}
	for _, p := range b.Projects {
		out[p.Key] = md.RenderHTML(p.Readme)
	}
	return out
}

// docHTML dibuja cada página de la wiki propuesta, por key.
func docHTML(b Board) map[string]string {
	out := map[string]string{}
	for _, d := range b.Docs {
		out[d.Key] = md.RenderHTML(d.Markdown)
	}
	return out
}

// docLinks: a dónde lleva cada página ya escrita en la wiki, si la persona la ve.
func docLinks(app core.App, auth *core.Record, done Bubbled) map[string]string {
	out := map[string]string{}
	for key, at := range done.Docs {
		if ws, _, err := bubble.WorkspaceFor(app, auth, at.Workspace); err == nil {
			out[key] = "/w/" + ws.GetString("slug") + "/wiki/" + at.Path
		}
	}
	return out
}

// projectLinks: a dónde lleva cada proyecto nuevo ya creado, si la persona lo ve.
func projectLinks(app core.App, auth *core.Record, done Bubbled) map[string]string {
	out := map[string]string{}
	for key, id := range done.NewProjects {
		if ws, _, err := bubble.WorkspaceFor(app, auth, id); err == nil {
			out[key] = "/w/" + ws.GetString("slug")
		}
	}
	return out
}
