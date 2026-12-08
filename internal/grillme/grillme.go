// Package grillme is Grill Me: a planning session with an AI that runs on the
// server, in the planner.
//
// The person writes; the server hands the conversation to the model (through
// an OpenAI-compatible proxy the global lead configures: CLI Proxy API, the
// first) together with MCP's READ tools, opened in process as that person
// (mcpapi.OpenLocal). The model reads what it needs, asks in rounds and leaves
// a proposal in boxes. None of that writes in Bubble: the person writes it by
// pressing "Bubble it" (Bubble, in board.go), with their rules and their name.
// A conversation warms nothing.
//
// What the model reads (glue around the prompts, tool descriptions, tool
// results) is in the instance's language, like the prompts; what the person
// reads in answer to a request is in the request's.
//
// The key does not leave the server. Rejected: calling the proxy from the
// browser, which exposed it, required opening CORS and ran the tools on the
// client.
package grillme

import (
	"context"
	"encoding/json"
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
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/mcpapi"
	"github.com/AngelMaldonado/bubble-work/internal/md"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

const (
	// steps (calls to the model) per turn: enough to read half a dozen things
	// and propose; more is a model going in circles
	maxSteps = 20
	// what a tool returns goes in whole in its turn; in old turns it is clipped,
	// because it was already used and only takes up context
	toolKeep  = 16000
	toolOld   = 1500
	turnLimit = 8 * time.Minute
)

// runner carries the turns in progress: one per session at a time.
type runner struct {
	app  core.App
	t    *tree.Tree
	mu   sync.Mutex
	busy map[string]bool
	// for the tests: the proxy's HTTP client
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

// answer replies with a translatable error (i18n.Errorf) and its status: the
// language middleware renders it in the reader's language.
func answer(e *core.RequestEvent, status int, err error) error {
	return e.Error(status, err.Error(), err)
}

// busy is the 409 a session answers while a turn runs.
func busy(e *core.RequestEvent, format string) error {
	return e.JSON(http.StatusConflict, map[string]any{"message": i18n.T(bubble.RequestLang(e), format)})
}

// Register mounts the routes.
func Register(app core.App, t *tree.Tree) {
	r := &runner{app: app, t: t, busy: map[string]bool{}}

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// A turn that was running when the server stopped is not going to end.
		_, _ = se.App.DB().NewQuery(`UPDATE grillme_sessions SET status = 'failed',
			error = {:msg} WHERE status = 'thinking'`).
			Bind(dbx.Params{"msg": i18n.Sprintf(bubble.InstanceLang(se.App),
				"The server restarted in the middle of the turn. Send your message again.")}).Execute()

		person := apis.RequireAuth("users")

		// ---- configuration (global lead) ---------------------------------------

		se.Router.GET("/api/ai/config", func(e *core.RequestEvent) error {
			c, _ := loadConfig(e.App)
			out := map[string]any{"configured": c.Ready(), "model": c.Model, "transcribes": c.CanTranscribe(), "images": c.CanImage()}
			if bubble.IsGlobalLead(e.Auth) {
				out["transcribe_model"], out["image_model"] = c.TranscribeModel, c.ImageModel
				out["base_url"], out["key_hint"], out["updated"] = c.BaseURL, hint(c.Key), c.Updated
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		se.Router.POST("/api/ai/config", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return answer(e, http.StatusForbidden, i18n.Errorf("the instance's AI is configured by the global lead"))
			}
			var body struct {
				BaseURL *string `json:"base_url"`
				Key     *string `json:"api_key"`
				Model   *string `json:"model"`
				// The model behind /audio/transcriptions, for voice notes.
				TranscribeModel *string `json:"transcribe_model"`
				// The model behind /images/*, for project mascots.
				ImageModel *string `json:"image_model"`
				Clear      bool    `json:"clear"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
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
				row.Set("transcribe_model", "")
				row.Set("image_model", "")
			}
			if body.BaseURL != nil {
				u := strings.TrimSpace(*body.BaseURL)
				if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
					return answer(e, http.StatusBadRequest, i18n.Errorf("the URL starts with http:// or https://"))
				}
				row.Set("base_url", strings.TrimRight(u, "/"))
			}
			// An empty key is "do not change it": the form never has it.
			if body.Key != nil && strings.TrimSpace(*body.Key) != "" {
				row.Set("api_key", strings.TrimSpace(*body.Key))
			}
			if body.Model != nil {
				row.Set("model", strings.TrimSpace(*body.Model))
			}
			if body.TranscribeModel != nil {
				row.Set("transcribe_model", strings.TrimSpace(*body.TranscribeModel))
			}
			if body.ImageModel != nil {
				row.Set("image_model", strings.TrimSpace(*body.ImageModel))
			}
			if err := e.App.Save(row); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			c, _ := loadConfig(e.App)
			return e.JSON(http.StatusOK, map[string]any{"configured": c.Ready(), "model": c.Model,
				"base_url": c.BaseURL, "key_hint": hint(c.Key), "updated": c.Updated,
				"transcribe_model": c.TranscribeModel, "transcribes": c.CanTranscribe(),
				"image_model": c.ImageModel, "images": c.CanImage()})
		}).Bind(person)

		// Test: lists the models. With `base_url` / `api_key` in the body it tests
		// those (before saving them); without them, the saved ones.
		se.Router.POST("/api/ai/test", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return answer(e, http.StatusForbidden, i18n.Errorf("the instance's AI is configured by the global lead"))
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
				return answer(e, http.StatusBadRequest, i18n.Errorf("the URL and the key are missing"))
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 20*time.Second)
			defer cancel()
			start := time.Now()
			models, base, err := listModels(ctx, c.BaseURL, c.Key, r.http)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"models": models, "ms": time.Since(start).Milliseconds(), "base_url": base})
		}).Bind(person)

		// Check the image model: draws one small, low-quality image with the
		// saved proxy and `model` (or the saved image model). It costs one image.
		se.Router.POST("/api/ai/test-image", func(e *core.RequestEvent) error {
			if !bubble.IsGlobalLead(e.Auth) {
				return answer(e, http.StatusForbidden, i18n.Errorf("the instance's AI is configured by the global lead"))
			}
			var body struct {
				Model string `json:"model"`
			}
			_ = e.BindBody(&body)
			c, _ := loadConfig(e.App)
			if s := strings.TrimSpace(body.Model); s != "" {
				c.ImageModel = s
			}
			if !c.CanImage() {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the URL, the key or the image model is missing"))
			}
			ctx, cancel := context.WithTimeout(e.Request.Context(), 3*time.Minute)
			defer cancel()
			start := time.Now()
			if err := (Client{BaseURL: c.BaseURL, Key: c.Key, HTTP: r.http}).Probe(ctx, c.ImageModel); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"ok": true, "model": c.ImageModel, "ms": time.Since(start).Milliseconds()})
		}).Bind(person)

		// ---- sessions ------------------------------------------------------------

		se.Router.GET("/api/grillme/sessions", func(e *core.RequestEvent) error {
			filter := "owner = {:o}"
			params := dbx.Params{"o": e.Auth.Id}
			if team := e.Request.URL.Query().Get("team"); team != "" {
				if err := chatTeam(e, team); err != nil {
					return bubble.Fail(e, err)
				}
				filter += " && team = {:t}"
				params["t"] = team
			}
			// Pinned first, then the newest.
			rows, err := e.App.FindRecordsByFilter("grillme_sessions", filter, "-pinned,-updated", 200, 0, params)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			out := make([]map[string]any, 0, len(rows))
			for _, s := range rows {
				if chatTeam(e, s.GetString("team")) == nil {
					out = append(out, sessionView(s))
				}
			}
			c, _ := loadConfig(e.App)
			return e.JSON(http.StatusOK, map[string]any{"sessions": out, "configured": c.Ready()})
		}).Bind(person)

		// Create with the first message: an empty session is a history row that
		// says nothing.
		se.Router.POST("/api/grillme/sessions", func(e *core.RequestEvent) error {
			var body struct {
				Team  string   `json:"team"`
				Mode  string   `json:"mode"`
				Text  string   `json:"text"`
				Files []string `json:"files"`
				Refs  []Ref    `json:"refs"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			text := strings.TrimSpace(body.Text)
			if text == "" && len(body.Files) == 0 {
				return answer(e, http.StatusBadRequest, i18n.Errorf("write what you want, or attach something"))
			}
			mode := body.Mode
			if mode == "" {
				mode = "chat"
			}
			if mode != "chat" && mode != "plan" && mode != "spec" {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the mode is chat, plan or spec"))
			}
			team, err := bubble.ResolveTeam(e.App, e.Auth, body.Team)
			if err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("you are not part of that team"))
			}
			if err := chatTeam(e, team); err != nil {
				return bubble.Fail(e, err)
			}
			if c, _ := loadConfig(e.App); !c.Ready() {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the AI is not configured: the global lead sets it in Settings → AI"))
			}
			col, err := e.App.FindCollectionByNameOrId("grillme_sessions")
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			s := core.NewRecord(col)
			s.Set("owner", e.Auth.Id)
			s.Set("team", team)
			lang := bubble.RequestLang(e)
			title := text
			if title == "" {
				title = i18n.T(lang, "About the attachments")
			}
			s.Set("title", titleOf(title, lang))
			s.Set("mode", mode)
			s.Set("status", "idle")
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			if err := r.start(s, e.Auth, bubble.BaseURL(e.App, e.Request), text, body.Files, body.Refs, nil); err != nil {
				// A session without its first message says nothing: it goes.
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
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			text := strings.TrimSpace(body.Text)
			comments, err := cleanComments(body.Comments)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			if text == "" && len(body.Files) == 0 && len(comments) == 0 {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the message is empty"))
			}
			if c, _ := loadConfig(e.App); !c.Ready() {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the AI is not configured: the global lead sets it in Settings → AI"))
			}
			if err := r.start(s, e.Auth, bubble.BaseURL(e.App, e.Request), text, body.Files, body.Refs, comments); err != nil {
				return e.JSON(http.StatusConflict, map[string]any{"message": i18n.Render(err, bubble.RequestLang(e))})
			}
			return e.JSON(http.StatusAccepted, sessionView(s))
		}).Bind(person)

		se.Router.PATCH("/api/grillme/sessions/{id}", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			// A new title, and/or pinned to the top of the person's list.
			var body struct {
				Title  string `json:"title"`
				Pinned *bool  `json:"pinned"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			changed := false
			if t := strings.TrimSpace(body.Title); t != "" {
				s.Set("title", titleOf(t, bubble.RequestLang(e)))
				changed = true
			}
			if body.Pinned != nil && *body.Pinned != s.GetBool("pinned") {
				s.Set("pinned", *body.Pinned)
				changed = true
			}
			if changed {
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
				return busy(e, "wait for the turn to end")
			}
			if err := e.App.Delete(s); err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(person)

		// Bubble it: create the proposal's structure, as the person.
		se.Router.POST("/api/grillme/sessions/{id}/bubble", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return busy(e, "wait for the turn to end")
			}
			defer r.free(s.Id)
			var prev Bubbled
			_ = s.UnmarshalJSONField("bubbled", &prev)
			if s.GetString("mode") == "spec" {
				var sp Spec
				if err := s.UnmarshalJSONField("spec", &sp); err != nil || sp.After == "" {
					return answer(e, http.StatusBadRequest, i18n.Errorf("there is no spec yet"))
				}
				out, err := bubbleSpec(e.App, e.Auth, r.t, bubble.BaseURL(e.App, e.Request), &sp, prev, bubble.RequestLang(e))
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
				return answer(e, http.StatusBadRequest, i18n.Errorf("there is no proposal yet"))
			}
			out := Bubble(e.App, e.Auth, r.t, bubble.BaseURL(e.App, e.Request), s.GetString("team"),
				s.GetString("title"), b, prev, bubble.RequestLang(e))
			s.Set("bubbled", out)
			if err := e.App.Save(s); err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(person)

		// Edit the planning proposal's summary by hand.
		se.Router.PUT("/api/grillme/sessions/{id}/summary", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return busy(e, "wait for the AI to end its turn")
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			var b Board
			if err := s.UnmarshalJSONField("board", &b); err != nil || b.empty() {
				return answer(e, http.StatusBadRequest, i18n.Errorf("there is no proposal yet"))
			}
			b.Summary, b.Edited = body.Markdown, true
			s.Set("board", b)
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"summary": b.Summary, "summary_html": md.RenderHTML(b.Summary)})
		}).Bind(person)

		// Edit by hand the README of a new project of the proposal, before
		// bubbling it. After that it is a document of the project, edited there.
		se.Router.PUT("/api/grillme/sessions/{id}/projects/{key}/readme", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return busy(e, "wait for the AI to end its turn")
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			if len([]rune(body.Markdown)) > maxReadme {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the README has up to %d characters", maxReadme))
			}
			key := e.Request.PathValue("key")
			var b Board
			_ = s.UnmarshalJSONField("board", &b)
			var done Bubbled
			_ = s.UnmarshalJSONField("bubbled", &done)
			if done.Readmes[key] {
				return busy(e, "that README is already in Bubble: edit it in the project")
			}
			i := slices.IndexFunc(b.Projects, func(p NewProject) bool { return p.Key == key })
			if i < 0 {
				return answer(e, http.StatusNotFound, i18n.Errorf("that project is not in the proposal"))
			}
			b.Projects[i].Readme, b.Projects[i].Edited = body.Markdown, true
			s.Set("board", b)
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"readme": body.Markdown, "readme_html": md.RenderHTML(body.Markdown)})
		}).Bind(person)

		// Edit by hand a proposed wiki page, before writing it.
		se.Router.PUT("/api/grillme/sessions/{id}/docs/{key}", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return busy(e, "wait for the AI to end its turn")
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			if strings.TrimSpace(body.Markdown) == "" || len([]rune(body.Markdown)) > maxWikiDoc {
				return answer(e, http.StatusBadRequest, i18n.Errorf("the page cannot be empty and has up to %d characters", maxWikiDoc))
			}
			key := e.Request.PathValue("key")
			var b Board
			_ = s.UnmarshalJSONField("board", &b)
			var done Bubbled
			_ = s.UnmarshalJSONField("bubbled", &done)
			if _, written := done.Docs[key]; written {
				return busy(e, "that page is already in the wiki: edit it there")
			}
			i := slices.IndexFunc(b.Docs, func(d WikiDoc) bool { return d.Key == key })
			if i < 0 {
				return answer(e, http.StatusNotFound, i18n.Errorf("that page is not in the proposal"))
			}
			b.Docs[i].Markdown, b.Docs[i].Edited = body.Markdown, true
			s.Set("board", b)
			if err := e.App.Save(s); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"markdown": body.Markdown, "html": md.RenderHTML(body.Markdown)})
		}).Bind(person)

		// Edit the spec by hand.
		se.Router.PUT("/api/grillme/sessions/{id}/spec", func(e *core.RequestEvent) error {
			s, err := own(e)
			if err != nil {
				return err
			}
			if !r.take(s.Id) {
				return busy(e, "wait for the AI to end its turn")
			}
			defer r.free(s.Id)
			var body struct {
				Markdown string `json:"markdown"`
			}
			if err := e.BindBody(&body); err != nil {
				return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
			}
			if _, err := r.editSpec(e.Auth, s, body.Markdown); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, r.specView(e.Auth, s))
		}).Bind(person)

		// ---- files and references ---------------------------------------------------

		se.Router.POST("/api/grillme/files", chatOnly(upload)).Bind(person)
		se.Router.PATCH("/api/grillme/files/{id}", chatOnly(transcribe)).Bind(person)
		se.Router.DELETE("/api/grillme/files/{id}", chatOnly(dropFile)).Bind(person)
		se.Router.GET("/api/grillme/refs", chatOnly(r.refs)).Bind(person)

		return se.Next()
	})
}

func chatTeam(e *core.RequestEvent, team string) error {
	return bubble.Act(e.App, e.Auth).On(team).Member().Feature("grillme").Err()
}

// chatOnly covers routes that do not yet have a session, such as uploading
// the first message's attachments. They require an enabled team, and honor
// an explicit scope when present.
func chatOnly(next func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if team := e.Request.URL.Query().Get("team"); team != "" {
			if err := chatTeam(e, team); err != nil {
				return bubble.Fail(e, err)
			}
			return next(e)
		}
		teams, err := bubble.TeamsOf(e.App, e.Auth)
		if err != nil {
			return bubble.Fail(e, err)
		}
		for _, team := range teams {
			if bubble.FeatureOn(e.App, team.ID, "grillme") {
				return next(e)
			}
		}
		return bubble.Fail(e, bubble.Forbidden(i18n.Errorf("that is switched off for this team")))
	}
}

// own is the URL's session, if it is the asker's. Somebody else's is a 404:
// it is not said that it exists.
func own(e *core.RequestEvent) (*core.Record, error) {
	s, err := e.App.FindRecordById("grillme_sessions", e.Request.PathValue("id"))
	if err != nil || s.GetString("owner") != e.Auth.Id {
		return nil, answer(e, http.StatusNotFound, i18n.Errorf("it does not exist"))
	}
	if err := chatTeam(e, s.GetString("team")); err != nil {
		return nil, bubble.Fail(e, err)
	}
	return s, nil
}

// titleOf is a session's title from its first line; untitled in `lang`.
func titleOf(text, lang string) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	line = strings.TrimLeft(line, "# ")
	if r := []rune(line); len(r) > 80 {
		line = string(r[:79]) + "…"
	}
	if line == "" {
		line = i18n.T(lang, "Untitled session")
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
		"id": s.Id, "title": s.GetString("title"), "team": s.GetString("team"), "mode": mode, "pinned": s.GetBool("pinned"),
		"status": s.GetString("status"), "error": s.GetString("error"),
		"boxes": len(b.Boxes), "spec": sp.After != "", "created": s.GetString("created"), "updated": s.GetString("updated"),
	}
}

// MessageView is a turn as the screen draws it.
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
			// What a tool read is for the model; the screen only says what.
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
	// Where each card already bubbled leads, if the person still sees it.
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
		"lead":          bubble.LeadsTeam(r.app, auth, team),
		"running":       busy,
	}
}

// specView is the spec mode's proposal as the panel draws it: where it goes,
// the rendered document and, if it is an existing thread, the before and the
// after to show the changes.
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

// names: what the things the proposal names by id are called, if the person
// sees them.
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

// ---- the turn ----------------------------------------------------------------------

// start stores the person's message and runs the turn in the background: the
// screen learns of each step live (the rows have a read rule).
func (r *runner) start(s *core.Record, auth *core.Record, base, text string, fileIDs []string, refs []Ref, comments []Comment) error {
	if !r.take(s.Id) {
		return i18n.Errorf("the AI is still answering the previous message")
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
	// Writing answers the open round: its unsent picks go.
	if err := bubble.ForgetSessionDrafts(r.app, s.Id); err != nil {
		slog.Warn("grill me: could not forget the round's picks", "session", s.Id, "err", err)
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
			return // it was deleted while thinking
		}
		fresh.Set("status", "idle")
		if err != nil {
			slog.Warn("grill me: turno fallido", "session", s.Id, "err", err)
			fresh.Set("status", "failed")
			msg := i18n.Render(err, bubble.InstanceLang(r.app))
			if r := []rune(msg); len(r) > 1900 {
				msg = string(r[:1900])
			}
			fresh.Set("error", msg)
		}
		_ = r.app.Save(fresh)
		if err == nil {
			go r.name(s.Id)
		}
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

// history is the conversation in the model's format. What a tool returned in
// an old turn is clipped: it was already used.
func (r *runner) history(session string) ([]Message, error) {
	rows, err := r.app.FindRecordsByFilter("grillme_messages", "session = {:s}", "n", 0, 0, dbx.Params{"s": session})
	if err != nil {
		return nil, err
	}
	lang := bubble.InstanceLang(r.app)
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
			msg = r.userParts(withComments(msg.Content, data.Comments, lang), data.Files, data.RefCtx, lang)
		}
		if msg.Role == "tool" && i < lastUser {
			msg.Content = clip(msg.Content, toolOld, lang)
		}
		out = append(out, msg)
	}
	return out, nil
}

// userParts builds a message of the person with what they brought: what they
// quoted with @, their audio transcripts and their images.
func (r *runner) userParts(text string, files []FileRef, refCtx, lang string) Message {
	var b strings.Builder
	b.WriteString(text)
	if refCtx != "" {
		b.WriteString("\n\n" + refCtx)
	}
	var images []Part
	for _, f := range files {
		switch f.Kind {
		case "audio":
			b.WriteString(i18n.Sprintf(lang, "\n\n[Voice note “%s”, transcribed in the browser — it may have transcription errors]\n%s",
				f.Name, strings.TrimSpace(f.Transcript)))
		case "image":
			if p, ok := imagePart(r.app, f.ID); ok {
				images = append(images, p)
				b.WriteString(i18n.Sprintf(lang, "\n\n[Attached image: “%s”]", f.Name))
			} else {
				b.WriteString(i18n.Sprintf(lang, "\n\n[Image “%s”: could no longer be read]", f.Name))
			}
		}
	}
	all := strings.TrimSpace(b.String())
	if len(images) == 0 {
		return Message{Role: "user", Content: all}
	}
	return Message{Role: "user", Content: all, Parts: append([]Part{{Type: "text", Text: all}}, images...)}
}

func clip(s string, n int, lang string) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n" + i18n.T(lang, "…(clipped)")
}

func (r *runner) system(auth *core.Record, s *core.Record) string {
	lang := bubble.InstanceLang(r.app)
	tr := func(format string, args ...any) string { return i18n.Sprintf(lang, format, args...) }
	team := s.GetString("team")
	tname := bubble.TeamRefOf(r.app, team).Name
	lead := bubble.LeadsTeam(r.app, auth, team)
	// Every team has a sequence: it is a view, always there.
	seq := tr("This team has it switched on.")
	seqHint := tr("When bubbled, it is added AFTER the team's current sequence.")
	if !lead {
		seqHint += tr(" But the person does not lead the team, so it will not be applied: say so if you propose an order.")
	}
	leadHint := tr("The person leads the team: their own priority will be applied.")
	if !lead {
		leadHint = tr("The person does not lead the team: their own priority will not be applied, better not set it.")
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
	text = prompts.WithGrillGuidelines(lang, text)
	var b Board
	if s.GetString("mode") != "spec" && s.UnmarshalJSONField("board", &b) == nil && !b.empty() {
		raw, _ := json.Marshal(b)
		text += tr("\n\n## Current proposal\n\nThe last one you left with `plan_propose` (the person sees it on the right):\n\n") +
			"```json\n" + string(raw) + "\n```\n"
		if b.Edited {
			text += tr("\nThe person EDITED the `summary` by hand: if you propose again, start from that text and keep their corrections.\n")
		}
		for _, d := range b.Docs {
			if d.Edited {
				text += tr("\nThe person EDITED the page `%s` (%s) by hand: if you propose again, start from that text and keep their corrections.\n", d.Key, d.Path)
			}
		}
		for _, pr := range b.Projects {
			if pr.Edited {
				text += tr("\nThe person EDITED the `readme` of the new project `%s` by hand: if you propose again, start from that text and keep their corrections.\n", pr.Key)
			}
		}
	}
	var sp Spec
	if s.GetString("mode") == "spec" && s.UnmarshalJSONField("spec", &sp) == nil && sp.After != "" {
		switch {
		case sp.Applied:
			text += tr("\n\n## The spec is already in Bubble\n\nThe person bubbled it into the thread with id %s. Any change is `edits` on that thread (read it first with `document_read`).\n", sp.Thread)
		case sp.Thread != "":
			text += tr("\n\n## Current proposal\n\nUnapplied changes on the thread %s “%s”. Your next `edits` apply to THIS proposed document (not the thread's), so quote `old` from here:\n\n", sp.Thread, sp.Title) + sp.After + "\n"
		default:
			text += tr("\n\n## Current proposal\n\nThe spec of the new thread “%s”, not applied yet:\n\n", sp.Title) + sp.Markdown + "\n"
		}
		if sp.Manual && !sp.Applied {
			text += tr("\nThe person EDITED this spec by hand: keep their corrections in what you propose.\n")
		}
	}
	return text
}

func (r *runner) turn(session string, auth *core.Record, base string) error {
	ctx, cancel := context.WithTimeout(context.Background(), turnLimit)
	defer cancel()
	lang := bubble.InstanceLang(r.app)
	cfg, _ := loadConfig(r.app)
	if !cfg.Ready() {
		return i18n.Errorf("the AI is not configured: the global lead sets it in Settings → AI")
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
		tools = []Tool{specTool(lang), askTool(lang)}
	default:
		tools = []Tool{proposeTool(lang), askTool(lang)}
	}
	for _, t := range local.Tools {
		tools = append(tools, Tool{Type: "function", Function: ToolFunction{
			Name: t.Name, Description: t.Description, Parameters: t.InputSchema}})
	}

	for step := 0; step < maxSteps; step++ {
		s, err := r.app.FindRecordById("grillme_sessions", session)
		if err != nil {
			return nil // it was deleted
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
				Content: clip(out, toolKeep, lang)}, extra); err != nil {
				return err
			}
		}
		if wait {
			return nil
		}
	}
	return r.save(session, Message{Role: "assistant",
		Content: i18n.T(lang, "I reached this turn's step limit. Tell me whether to go on, or what to adjust.")}, nil)
}

// call runs one of the model's calls. `stop` = end the turn: it is the
// person's move. What it returns is for the model, in the instance's language.
func (r *runner) call(ctx context.Context, local *mcpapi.Local, auth *core.Record, s *core.Record, call ToolCall) (out string, failed, stop bool) {
	lang := bubble.InstanceLang(r.app)
	tr := func(format string, args ...any) string { return i18n.Sprintf(lang, format, args...) }
	args := json.RawMessage(call.Function.Arguments)
	mode := s.GetString("mode")
	// A tool of another mode is not run: the model saw it in an old turn or
	// made it up.
	if (call.Function.Name == "plan_propose" && mode != "plan" && mode != "") ||
		(call.Function.Name == "spec_propose" && mode != "spec") ||
		(call.Function.Name == "ask_user" && mode == "chat") {
		return tr("that tool does not belong to this mode"), true, false
	}
	switch call.Function.Name {
	case "spec_propose":
		msg, err := r.proposeSpec(auth, s, args)
		if err != nil {
			return tr("not saved: %s", i18n.Render(err, lang)), true, false
		}
		return msg, false, false
	case "plan_propose":
		var b Board
		if err := json.Unmarshal(args, &b); err != nil {
			return tr("the proposal is not valid JSON: %s", err.Error()), true, false
		}
		if err := b.Validate(); err != nil {
			return tr("not saved: %s", i18n.Render(err, lang)), true, false
		}
		var prev Board
		_ = s.UnmarshalJSONField("board", &prev)
		b.Edited = prev.Edited  // that the person corrected the summary is still true
		for i := range b.Docs { // and a wiki page
			for _, old := range prev.Docs {
				if old.Key == b.Docs[i].Key && old.Edited {
					b.Docs[i].Edited = true
				}
			}
		}
		for i := range b.Projects { // and that they corrected a README, too
			for _, old := range prev.Projects {
				if old.Key == b.Projects[i].Key && old.Edited {
					b.Projects[i].Edited = true
				}
			}
		}
		s.Set("board", b)
		if err := r.app.Save(s); err != nil {
			return tr("could not save: %s", i18n.Render(err, lang)), true, false
		}
		n := 0
		for _, x := range b.Boxes {
			n += len(x.Items)
		}
		return tr("Proposal saved: %d new projects, %d wiki pages, %d boxes, %d cards. The person sees it on the right and creates it with “Bubble it”.",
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
			return tr("ask_user needs `questions`, each with id, title and choices"), true, false
		}
		return tr("Questions shown. End your turn: the person answers in their next message."), false, true
	}
	out, failed, err := local.Call(ctx, call.Function.Name, args)
	if err != nil {
		return i18n.Render(err, lang), true, false
	}
	return out, failed, false
}

// proposeTool is plan_propose, described in `lang`.
func proposeTool(lang string) Tool {
	t := func(s string) string { return i18n.T(lang, s) }
	str := map[string]any{"type": "string"}
	level := map[string]any{"type": "string", "enum": []string{"high", "mid", "low"}}
	item := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":      map[string]any{"type": "string", "description": t("short and stable: infra-1")},
			"title":    map[string]any{"type": "string", "description": t("the thread's name, actionable")},
			"why":      map[string]any{"type": "string", "description": t("what it exists for")},
			"next":     map[string]any{"type": "string", "description": t("the next concrete action")},
			"thread":   map[string]any{"type": "string", "description": t("id of a thread that ALREADY exists (read with a tool); without it, it is a new one")},
			"steps":    map[string]any{"type": "array", "items": str, "description": t("3 to 7 verifiable steps")},
			"priority": map[string]any{"type": "string", "enum": []string{"P1", "P2", "P3", "P4"}},
			"step":     map[string]any{"type": "integer", "description": t("place in the sequence: 1, 2, 3…; same number = in parallel")},
		},
		"required": []string{"key", "title"},
	}
	box := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":   map[string]any{"type": "string", "description": t("short and stable: infra")},
			"title": map[string]any{"type": "string", "description": t("the area; it is the module's name if one is created")},
			"why":   str,
			"project": map[string]any{"type": "object", "properties": map[string]any{
				"id":  map[string]any{"type": "string", "description": t("id or slug of an existing project")},
				"key": map[string]any{"type": "string", "description": t("the key of a NEW project from `projects`")},
			}},
			"bubble":  map[string]any{"type": "string", "description": t("id of a module that ALREADY exists in that project; without it one is created")},
			"outcome": map[string]any{"type": "string", "description": t("the new module's outcome")},
			"impact":  level,
			"urgency": level,
			"items":   map[string]any{"type": "array", "items": item},
		},
		"required": []string{"key", "title", "project", "impact", "urgency", "items"},
	}
	return Tool{Type: "function", Function: ToolFunction{
		Name: "plan_propose",
		Description: t("Leaves (or replaces whole) the proposal in boxes the person sees next to the conversation. " +
			"It creates nothing in Bubble: the person creates it with “Bubble it”."),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"summary": map[string]any{"type": "string", "description": t("markdown: what was agreed and what was discarded")},
				"projects": map[string]any{"type": "array", "description": t("the NEW projects you propose (only if no existing one fits)"), "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"key":    map[string]any{"type": "string", "description": t("short and stable: orders")},
						"name":   map[string]any{"type": "string", "description": t("the project's name")},
						"why":    map[string]any{"type": "string", "description": t("one line: what it exists for")},
						"readme": map[string]any{"type": "string", "description": t("markdown: the project's whole README")},
					},
					"required": []string{"key", "name", "readme"},
				}},
				"docs": map[string]any{"type": "array", "description": t("wiki pages it writes: the project's specification, if the person chose to write it"), "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"key":   map[string]any{"type": "string", "description": t("short and stable: spec")},
						"title": map[string]any{"type": "string", "description": t("the page's title")},
						"project": map[string]any{"type": "object", "properties": map[string]any{
							"id":  map[string]any{"type": "string", "description": t("id or slug of an existing project")},
							"key": map[string]any{"type": "string", "description": t("the key of a NEW project from `projects`")},
						}},
						"path":     map[string]any{"type": "string", "description": t("docs/<name>.md; without it, it comes from the title")},
						"markdown": map[string]any{"type": "string", "description": t("the whole page, in markdown")},
					},
					"required": []string{"key", "title", "project", "markdown"},
				}},
				"boxes": map[string]any{"type": "array", "items": box},
			},
			"required": []string{},
		},
	}}
}

// questionHTML draws the body of each ask_user question: it is markdown, and
// may carry a diagram. By question id, which does not repeat in the session.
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

// askTool is ask_user, described in `lang`.
func askTool(lang string) Tool {
	t := func(s string) string { return i18n.T(lang, s) }
	return Tool{Type: "function", Function: ToolFunction{
		Name: "ask_user",
		Description: t("Runs one round of the grilling: the whole frontier (the decisions whose prerequisites are " +
			"already settled), with options as buttons, your recommendation and the suggested one marked. Then end your turn."),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"questions": map[string]any{"type": "array", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":             map[string]any{"type": "string", "description": t("Q1, Q2… never repeated in the session")},
						"title":          map[string]any{"type": "string"},
						"body":           map[string]any{"type": "string", "description": t("markdown: context, costs of each option")},
						"choices":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": t("short labels")},
						"recommendation": map[string]any{"type": "string", "description": t("which you recommend and why")},
						"suggested":      map[string]any{"type": "string", "description": t("the option you recommend, copied EXACTLY from choices: it is marked")},
						"round":          map[string]any{"type": "integer", "description": t("the grilling round: 1, 2, 3…")},
						"depends_on":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": t("the ids of the already answered questions that unlocked it")},
					},
					"required": []string{"id", "title", "choices"},
				}},
			},
			"required": []string{"questions"},
		},
	}}
}

func (b Board) empty() bool { return len(b.Boxes) == 0 && len(b.Projects) == 0 && len(b.Docs) == 0 }

// readmeHTML draws the README of each new project, by key.
func readmeHTML(b Board) map[string]string {
	out := map[string]string{}
	for _, p := range b.Projects {
		out[p.Key] = md.RenderHTML(p.Readme)
	}
	return out
}

// docHTML draws each proposed wiki page, by key.
func docHTML(b Board) map[string]string {
	out := map[string]string{}
	for _, d := range b.Docs {
		out[d.Key] = md.RenderHTML(d.Markdown)
	}
	return out
}

// docLinks: where each page already written in the wiki leads, if the person sees it.
func docLinks(app core.App, auth *core.Record, done Bubbled) map[string]string {
	out := map[string]string{}
	for key, at := range done.Docs {
		if ws, _, err := bubble.WorkspaceFor(app, auth, at.Workspace); err == nil {
			out[key] = "/w/" + ws.GetString("slug") + "/wiki/" + at.Path
		}
	}
	return out
}

// projectLinks: where each new project already created leads, if the person sees it.
func projectLinks(app core.App, auth *core.Record, done Bubbled) map[string]string {
	out := map[string]string{}
	for key, id := range done.NewProjects {
		if ws, _, err := bubble.WorkspaceFor(app, auth, id); err == nil {
			out[key] = "/w/" + ws.GetString("slug")
		}
	}
	return out
}

// listModels asks a proxy for its models. A proxy's root is often not its
// API: CLI Proxy API (and most OpenAI-compatible ones) answer under /v1. Asked
// without it, it tries it too, and says which base URL worked so the settings
// can keep that one.
func listModels(ctx context.Context, baseURL, key string, h *http.Client) ([]string, string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	models, err := (Client{BaseURL: base, Key: key, HTTP: h}).Models(ctx)
	if (err != nil || len(models) == 0) && !strings.HasSuffix(base, "/v1") {
		if alt, altErr := (Client{BaseURL: base + "/v1", Key: key, HTTP: h}).Models(ctx); altErr == nil && len(alt) > 0 {
			return alt, base + "/v1", nil
		}
	}
	return models, base, err
}
