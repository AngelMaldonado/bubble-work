package bubble

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Webhooks: Bubble tells another system that something happened here.
//
// The first is cuby.work, which wants to know when the thread of one of its
// tasks finished so it can propose closing it. Unlike the traffic-light webhook,
// a lost notice here does not fix itself: there is no heartbeat. So every
// notice is a row in `webhook_deliveries` (one per event and destination),
// retried with growing waits until the receiver answers 2xx, or given up dead.
//
// The source is the `events` table, which already records everything that
// warms: a webhook does not invent another account of what happened, it reads
// it. Every notice is signed like the traffic-light one
// (`X-Bubble-Signature: sha256=<hex>`, HMAC-SHA256 of the body) and carries the
// event id, which is the receiver's idempotency key.

// webhookTypes: which event here is announced, under which outside name.
var webhookTypes = map[string]string{
	EvThreadCompleted: "thread.completed",
}

// WebhookEventNames are the ones a webhook can listen to.
func WebhookEventNames() []string {
	out := []string{}
	for _, v := range webhookTypes {
		out = append(out, v)
	}
	return out
}

const (
	webhookMaxAttempts = 12
	webhookBatch       = 50
)

// webhookBackoff: 1, 2, 4… minutes, up to 6 hours between attempts. Twelve
// attempts cover a little over a day: how long a receiver being down takes to
// be noticed.
func webhookBackoff(attempts int) time.Duration {
	d := time.Minute << uint(attempts)
	if d <= 0 || d > 6*time.Hour {
		return 6 * time.Hour
	}
	return d
}

type webhookSender struct {
	mu     sync.Mutex
	timer  *time.Timer
	run    sync.Mutex
	client *http.Client
}

var hooksOut = &webhookSender{client: &http.Client{Timeout: 10 * time.Second}}

func (w *webhookSender) soon(app core.App, t *tree.Tree) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
	}
	w.timer = time.AfterFunc(2*time.Second, func() { deliverDue(app, t) })
}

// enqueueWebhooks: a new event some webhook listens to becomes one pending
// notice per destination.
func enqueueWebhooks(app core.App, ev *core.Record) bool {
	typ, ok := webhookTypes[ev.GetString("kind")]
	if !ok {
		return false
	}
	hooks, err := app.FindRecordsByFilter("webhooks", "active = true", "", 0, 0)
	if err != nil || len(hooks) == 0 {
		return false
	}
	col, err := app.FindCollectionByNameOrId("webhook_deliveries")
	if err != nil {
		return false
	}
	queued := false
	for _, h := range hooks {
		if !listens(h, typ) {
			continue
		}
		if skip := h.GetString("skip_actor"); skip != "" && skip == ev.GetString("actor") {
			continue
		}
		d := core.NewRecord(col)
		d.Set("webhook", h.Id)
		d.Set("event", ev.Id)
		d.Set("type", typ)
		d.Set("status", "pending")
		d.Set("next_at", time.Now().UTC())
		if err := app.Save(d); err != nil {
			app.Logger().Error("webhook: no se pudo encolar", "webhook", h.Id, "event", ev.Id, "err", err)
			continue
		}
		queued = true
	}
	return queued
}

func listens(h *core.Record, typ string) bool {
	var evs []string
	_ = h.UnmarshalJSONField("events", &evs)
	for _, e := range evs {
		if e == typ {
			return true
		}
	}
	return false
}

// deliverDue sends the notices that are due. One at a time in the whole
// process: the cron and the "soon" of a new event can coincide.
func deliverDue(app core.App, t *tree.Tree) (sent, failed int) {
	if !hooksOut.run.TryLock() {
		return 0, 0
	}
	defer hooksOut.run.Unlock()
	due, err := app.FindRecordsByFilter("webhook_deliveries",
		"status = 'pending' && next_at <= {:now}", "next_at", webhookBatch, 0,
		dbx.Params{"now": time.Now().UTC().Format("2006-01-02 15:04:05.000Z")})
	if err != nil {
		return 0, 0
	}
	for _, d := range due {
		if deliverOne(app, t, d) {
			sent++
		} else {
			failed++
		}
	}
	return sent, failed
}

// deliverOne tries a notice and writes down how it went. Status lines are
// stored for display, in the instance's language.
func deliverOne(app core.App, t *tree.Tree, d *core.Record) bool {
	h, err := app.FindRecordById("webhooks", d.GetString("webhook"))
	if err != nil {
		return false
	}
	ev, err := app.FindRecordById("events", d.GetString("event"))
	if err != nil {
		d.Set("status", "dead")
		d.Set("last_error", i18n.Sprintf(InstanceLang(app), "the event no longer exists"))
		_ = app.Save(d)
		return false
	}
	payload := webhookPayload(app, t, d.GetString("type"), ev)
	status, err := postSigned(InstanceLang(app), h, d.GetString("type"), d.Id, payload)
	attempts := d.GetInt("attempts") + 1
	d.Set("attempts", attempts)
	ok := err == nil
	if ok {
		d.Set("status", "sent")
		d.Set("last_error", "")
	} else {
		d.Set("last_error", truncateText(i18n.Render(err, InstanceLang(app)), 300))
		if attempts >= webhookMaxAttempts {
			d.Set("status", "dead")
		} else {
			d.Set("next_at", time.Now().UTC().Add(webhookBackoff(attempts-1)))
		}
	}
	if err := app.Save(d); err != nil {
		app.Logger().Error("webhook: no se pudo anotar el intento", "delivery", d.Id, "err", err)
	}
	h.Set("last_status", truncateText(status, 300))
	h.Set("last_at", time.Now().UTC())
	_ = app.Save(h)
	return ok
}

// postSigned sends a signed body. Returns the status line shown in Settings,
// in `lang`, and an error if it was not 2xx.
func postSigned(lang string, h *core.Record, typ, delivery string, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return i18n.Sprintf(lang, "could not build the notice"), err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.GetString("url"), bytes.NewReader(body))
	if err != nil {
		return i18n.Sprintf(lang, "invalid URL"), err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "bubble-work-webhook")
	req.Header.Set("X-Bubble-Event", typ)
	req.Header.Set("X-Bubble-Delivery", delivery)
	req.Header.Set("X-Bubble-Signature", Sign(h.GetString("secret"), body))
	res, err := hooksOut.client.Do(req)
	if err != nil {
		return i18n.Sprintf(lang, "no answer: %s", err.Error()), err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		err := i18n.Errorf("the receiver answered %d", res.StatusCode)
		return i18n.Render(err, lang), err
	}
	return i18n.Sprintf(lang, "%s delivered (%d)", typ, res.StatusCode), nil
}

// WebhookThread is the thread, as the receiver reads it.
type WebhookThread struct {
	ID      string            `json:"id"`
	Seq     int               `json:"seq"`
	Name    string            `json:"name"`
	URL     string            `json:"url"`
	Project map[string]string `json:"project"`
	Bubble  map[string]string `json:"bubble,omitempty"`
	// Refs: what this thread is in other systems (what /api/integrations left).
	Refs []map[string]string `json:"refs"`
	// Checks: ticked and total checkboxes of the document.
	Checks map[string]int `json:"checks"`
	// Summary: the start of the document, without its frontmatter.
	Summary string `json:"summary"`
}

var (
	checkedBox = regexp.MustCompile(`(?m)^\s*[-*] \[[xX]\]`)
	anyBox     = regexp.MustCompile(`(?m)^\s*[-*] \[[ xX]\]`)
)

// webhookPayload builds the notice of an event. The event id is the
// idempotency key: a retry sends the same one.
func webhookPayload(app core.App, t *tree.Tree, typ string, ev *core.Record) map[string]any {
	out := map[string]any{"id": ev.Id, "type": typ, "at": ev.GetString("at")}
	if actor, err := app.FindRecordById("users", ev.GetString("actor")); err == nil {
		out["actor"] = map[string]string{"id": actor.Id, "name": actor.GetString("name"), "email": actor.Email()}
	}
	if ev.GetString("target_type") != "thread" {
		return out
	}
	th, err := app.FindRecordById("threads", ev.GetString("target"))
	if err != nil {
		return out
	}
	ws, err := app.FindRecordById("workspaces", th.GetString("workspace"))
	if err != nil {
		return out
	}
	wt := WebhookThread{
		ID: th.Id, Seq: th.GetInt("seq"), Name: th.GetString("name"),
		URL:     strings.TrimRight(app.Settings().Meta.AppURL, "/") + fmt.Sprintf("/w/%s/t/%d", ws.GetString("slug"), th.GetInt("seq")),
		Project: map[string]string{"id": ws.Id, "slug": ws.GetString("slug"), "name": ws.GetString("name")},
		Refs:    []map[string]string{},
		Checks:  map[string]int{"done": 0, "total": 0},
	}
	if b, err := app.FindRecordById("bubbles", th.GetString("bubble")); err == nil {
		wt.Bubble = map[string]string{"id": b.Id, "name": b.GetString("name")}
	}
	if refs, err := app.FindRecordsByFilter("external_refs", "kind = 'thread' && target = {:t}", "", 0, 0,
		dbx.Params{"t": th.Id}); err == nil {
		for _, r := range refs {
			wt.Refs = append(wt.Refs, map[string]string{"source": r.GetString("source"), "ref": r.GetString("ref")})
		}
	}
	if t != nil {
		if doc, _, err := t.Read(ws.GetString("repo_path"), th.GetString("doc_path")); err == nil {
			wt.Checks["done"] = len(checkedBox.FindAllString(doc, -1))
			wt.Checks["total"] = len(anyBox.FindAllString(doc, -1))
			wt.Summary = truncateText(strings.TrimSpace(stripFrontmatter(doc)), 1500)
		}
	}
	out["thread"] = wt
	return out
}

func stripFrontmatter(doc string) string {
	if !strings.HasPrefix(doc, "---\n") {
		return doc
	}
	if end := strings.Index(doc[4:], "\n---"); end >= 0 {
		rest := doc[4+end+4:]
		return strings.TrimPrefix(rest, "\n")
	}
	return doc
}

func webhookJSON(app core.App, h *core.Record) map[string]any {
	var evs []string
	_ = h.UnmarshalJSONField("events", &evs)
	if evs == nil {
		evs = []string{}
	}
	pending, _ := app.CountRecords("webhook_deliveries",
		dbx.HashExp{"webhook": h.Id, "status": "pending"})
	dead, _ := app.CountRecords("webhook_deliveries",
		dbx.HashExp{"webhook": h.Id, "status": "dead"})
	skip := ""
	if u, err := app.FindRecordById("users", h.GetString("skip_actor")); err == nil {
		skip = u.Email()
	}
	return map[string]any{
		"id": h.Id, "name": h.GetString("name"), "url": h.GetString("url"), "events": evs,
		"active": h.GetBool("active"), "skip_actor": skip, "has_secret": h.GetString("secret") != "",
		"last_status": h.GetString("last_status"), "last_at": h.GetString("last_at"),
		"pending": pending, "dead": dead,
	}
}

// webhookIn: what can be said of a webhook. Pointers: "I did not mention it"
// and "leave it empty" are different requests.
type webhookIn struct {
	Name   *string   `json:"name"`
	URL    *string   `json:"url"`
	Events *[]string `json:"events"`
	Active *bool     `json:"active"`
	// SkipActor: the email of the account the integration writes here with.
	SkipActor *string `json:"skip_actor"`
	Rotate    bool    `json:"rotate"`
}

func applyWebhook(app core.App, h *core.Record, in webhookIn) error {
	if in.Name != nil {
		h.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.URL != nil {
		h.Set("url", strings.TrimSpace(*in.URL))
	}
	if in.Events != nil {
		known := map[string]bool{}
		for _, v := range webhookTypes {
			known[v] = true
		}
		for _, e := range *in.Events {
			if !known[e] {
				return i18n.Errorf("there is no event %q; the ones there are: %s", e, strings.Join(WebhookEventNames(), ", "))
			}
		}
		h.Set("events", *in.Events)
	}
	if in.Active != nil {
		h.Set("active", *in.Active)
	}
	if in.SkipActor != nil {
		h.Set("skip_actor", "")
		if email := strings.TrimSpace(*in.SkipActor); email != "" {
			u, err := app.FindAuthRecordByEmail("users", email)
			if err != nil {
				return i18n.Errorf("there is nobody with the email %q", email)
			}
			h.Set("skip_actor", u.Id)
		}
	}
	return nil
}

func registerWebhooks(app core.App, t *tree.Tree) {
	app.OnRecordAfterCreateSuccess("events").BindFunc(func(e *core.RecordEvent) error {
		if enqueueWebhooks(e.App, e.Record) {
			hooksOut.soon(e.App, t)
		}
		return e.Next()
	})
	// What failed waits its turn: the cron tries it again.
	app.Cron().MustAdd("bubbleWebhooks", "* * * * *", func() { deliverDue(app, t) })

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		lead := func(e *core.RequestEvent) error {
			if !isGlobalLead(e.Auth) {
				err := i18n.Errorf("webhooks belong to the global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			return nil
		}
		se.Router.GET("/api/webhooks", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			rows, err := e.App.FindRecordsByFilter("webhooks", "", "created", 0, 0)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			out := []map[string]any{}
			for _, r := range rows {
				out = append(out, webhookJSON(e.App, r))
			}
			return e.JSON(http.StatusOK, map[string]any{"webhooks": out, "events": WebhookEventNames()})
		}).Bind(apis.RequireAuth("users"))

		// Create: the secret is born here and this is the ONLY time it leaves the
		// server.
		se.Router.POST("/api/webhooks", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			var in webhookIn
			if err := e.BindBody(&in); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			col, err := e.App.FindCollectionByNameOrId("webhooks")
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			h := core.NewRecord(col)
			h.Set("active", true)
			if err := applyWebhook(e.App, h, in); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			secret := newSecret()
			h.Set("secret", secret)
			if err := e.App.Save(h); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			out := webhookJSON(e.App, h)
			out["secret"] = secret
			return e.JSON(http.StatusCreated, out)
		}).Bind(apis.RequireAuth("users"))

		se.Router.POST("/api/webhooks/{id}", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			h, err := e.App.FindRecordById("webhooks", e.Request.PathValue("id"))
			if err != nil {
				err := i18n.Errorf("it does not exist")
				return e.NotFoundError(err.Error(), err)
			}
			var in webhookIn
			if err := e.BindBody(&in); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			if err := applyWebhook(e.App, h, in); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			fresh := ""
			if in.Rotate {
				fresh = newSecret()
				h.Set("secret", fresh)
			}
			if err := e.App.Save(h); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			out := webhookJSON(e.App, h)
			if fresh != "" {
				out["secret"] = fresh
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth("users"))

		se.Router.DELETE("/api/webhooks/{id}", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			h, err := e.App.FindRecordById("webhooks", e.Request.PathValue("id"))
			if err != nil {
				err := i18n.Errorf("it does not exist")
				return e.NotFoundError(err.Error(), err)
			}
			if err := e.App.Delete(h); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(apis.RequireAuth("users"))

		// A signed `ping` now, to test the receiver; it skips the queue.
		se.Router.POST("/api/webhooks/{id}/test", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			h, err := e.App.FindRecordById("webhooks", e.Request.PathValue("id"))
			if err != nil {
				err := i18n.Errorf("it does not exist")
				return e.NotFoundError(err.Error(), err)
			}
			status, perr := postSigned(RequestLang(e), h, "ping", "ping", map[string]any{
				"id": "ping", "type": "ping", "at": time.Now().UTC().Format(time.RFC3339),
			})
			h.Set("last_status", truncateText(status, 300))
			h.Set("last_at", time.Now().UTC())
			_ = e.App.Save(h)
			out := webhookJSON(e.App, h)
			out["ok"] = perr == nil
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}
