package bubble

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/fury"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// The traffic-light webhook (thread #6, story 3).
//
// Bubble PUSHES to a single URL, configured by the global lead; on the other
// side, the hardware receiver hands out to each desk. One notice per person
// whose level changed, and a HEARTBEAT every 5 minutes with the level of every
// active person: a traffic light that restarts catches up on the next
// heartbeat, and the firmware turns the light off if it stops hearing
// heartbeats (green never lies). No retries: the heartbeat corrects.
//
// A person's light is the fury of what is theirs: assigned threads and bubbles
// they are accountable for (like their head in the dock). With fury off in the
// department, all Zen (green). Outside office hours the light still says the
// level: office hours belong to the firmware.
//
// Every notice is signed: `X-Bubble-Signature: sha256=<hex>`, the HMAC-SHA256
// of the body with the secret, shown only once. Rejected: MQTT and the light
// asking (Angel's decision, push by webhook) and one URL per light (Bubble
// would have to reach office IPs).
//
// Reasons and statuses are written in the instance's language.

// FuryLight is what the receiver gets per person.
type FuryLight struct {
	Type    string   `json:"type"` // fury.changed | fury.heartbeat
	Person  string   `json:"person"`
	Email   string   `json:"email"`
	Name    string   `json:"name"`
	Level   int      `json:"level"`
	Mood    string   `json:"mood"` // Zen, Irritated… (in the instance's language)
	Color   string   `json:"color"`
	Blink   bool     `json:"blink"`
	Reasons []string `json:"reasons"`
	At      string   `json:"at"`
}

// FuryLights is every active person's light: the rules' fury of what is
// theirs, with the Watcher's factor on top (watchfactor.go).
func FuryLights(app core.App, now time.Time) []FuryLight { return furyLights(app, now) }

// RuleLights is every active person's light from the rules alone, without the
// Watcher: what the Watcher itself is told, so it does not count twice.
func RuleLights(app core.App, now time.Time) []FuryLight { return ruleLights(app, now) }

func furyLights(app core.App, now time.Time) []FuryLight {
	lights := ruleLights(app, now)
	notes := watcherNotes(app, now)
	lang := InstanceLang(app)
	for i := range lights {
		l := &lights[i]
		n, ok := notes[l.Person]
		if !ok {
			continue
		}
		lv := fury.Levels[withFactor(l.Level, n.Factor)].In(lang)
		l.Level, l.Mood, l.Color, l.Blink = lv.Level, lv.Name, lv.Color, lv.Blink
		l.Reasons = append([]string{i18n.Sprintf(lang, "the Watcher (%+d): %s", n.Factor, n.Reason)}, l.Reasons...)
		if len(l.Reasons) > 5 {
			l.Reasons = l.Reasons[:5]
		}
	}
	return lights
}

// ruleLights computes the light of every active person, with one computation
// of all the boards. With fury off, all Zen.
func ruleLights(app core.App, now time.Time) []FuryLight {
	people, err := app.FindRecordsByFilter("users", "deleted_at = ''", "email", 0, 0)
	if err != nil {
		return nil
	}
	best := map[string]*fury.Verdict{}
	type cause struct {
		level int
		text  string
	}
	why := map[string][]cause{}
	lang := InstanceLang(app)
	if rules := activeFuryRules(app); rules != nil {
		wss, _ := app.FindAllRecords("workspaces")
		take := func(ids []string, v *fury.Verdict, label string) {
			if v == nil {
				return
			}
			for _, id := range ids {
				if b := best[id]; b == nil || v.Level.Level > b.Level.Level {
					best[id] = v
				}
				if len(v.Reasons) > 0 {
					why[id] = append(why[id], cause{v.Level.Level, i18n.Sprintf(lang, "“%s” %s", label, v.Reasons[0].Text)})
				}
			}
		}
		for _, ws := range wss {
			b, err := boardFor(app, ws, teamFury(app, ws, rules))
			if err != nil {
				continue
			}
			for _, x := range b.Bubbles {
				take(x.Owners, x.Fury, x.Name)
			}
			for _, x := range b.Threads {
				take(x.Assignees, x.Fury, x.Name)
			}
		}
	}
	at := now.UTC().Format(time.RFC3339)
	out := make([]FuryLight, 0, len(people))
	for _, u := range people {
		lv := fury.Levels[fury.Zen].In(lang)
		if v := best[u.Id]; v != nil {
			lv = v.Level
		}
		name := u.GetString("display_name")
		if name == "" {
			name = u.Email()
		}
		// The gravest first: it is the one the light shows if only one fits.
		cs := why[u.Id]
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].level > cs[j].level })
		reasons := []string{}
		for _, c := range cs {
			if len(reasons) == 5 {
				break
			}
			reasons = append(reasons, c.text)
		}
		out = append(out, FuryLight{Person: u.Id, Email: u.Email(), Name: name, Level: lv.Level, Mood: lv.Name,
			Color: lv.Color, Blink: lv.Blink, Reasons: reasons, At: at})
	}
	return out
}

// furyHook carries what the process remembers between sends: the last level
// announced for each person. In memory: on start, the first computation counts
// as a change for everybody, which is the same as a heartbeat.
type furyHook struct {
	mu     sync.Mutex
	sent   map[string]int
	timer  *time.Timer
	client *http.Client
}

var furySent = &furyHook{sent: map[string]int{}, client: &http.Client{Timeout: 5 * time.Second}}

func hookRow(app core.App) *core.Record {
	r, err := app.FindFirstRecordByFilter("fury_hook", "id != ''")
	if err != nil {
		return nil
	}
	return r
}

// Sign is a body's signature: what the receiver recomputes to trust it.
func Sign(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

// pushFury notifies: with `heartbeat`, everybody; otherwise only whoever
// changed. Returns how many notices went out and how many failed, and a status
// line in the instance's language.
func pushFury(app core.App, heartbeat bool) (sent, failed int, status string) {
	lang := InstanceLang(app)
	row := hookRow(app)
	if row == nil || row.GetString("url") == "" || row.GetString("secret") == "" {
		return 0, 0, i18n.Sprintf(lang, "no URL configured")
	}
	url, secret := row.GetString("url"), row.GetString("secret")
	lights := furyLights(app, time.Now())

	furySent.mu.Lock()
	var due []FuryLight
	for _, l := range lights {
		prev, seen := furySent.sent[l.Person]
		if heartbeat || !seen || prev != l.Level {
			l.Type = "fury.changed"
			if heartbeat && seen && prev == l.Level {
				l.Type = "fury.heartbeat"
			}
			due = append(due, l)
		}
	}
	furySent.mu.Unlock()

	last := ""
	for _, l := range due {
		body, _ := json.Marshal(l)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "bubble-work-fury")
		req.Header.Set("X-Bubble-Event", l.Type)
		req.Header.Set("X-Bubble-Signature", Sign(secret, body))
		res, err := furySent.client.Do(req)
		cancel()
		switch {
		case err != nil:
			failed++
			last = err.Error()
		case res.StatusCode >= 300:
			failed++
			last = i18n.Sprintf(lang, "the receiver answered %d", res.StatusCode)
			res.Body.Close()
		default:
			res.Body.Close()
			sent++
			furySent.mu.Lock()
			furySent.sent[l.Person] = l.Level
			furySent.mu.Unlock()
		}
	}
	status = i18n.Sprintf(lang, "%d sent", sent)
	if failed > 0 {
		status = i18n.Sprintf(lang, "%d sent, %d failed: %s", sent, failed, last)
	}
	if len(due) > 0 || heartbeat {
		row.Set("last_status", status)
		row.Set("last_sent", sent)
		row.Set("last_at", time.Now().UTC())
		_ = app.Save(row)
	}
	return sent, failed, status
}

// soon groups a burst of writes into one computation, 2 s after the last:
// creating a thread and its document are several writes in a row.
func (h *furyHook) soon(app core.App) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timer != nil {
		h.timer.Stop()
	}
	// The timer outlives a request, and in tests the app itself: an app torn
	// down meanwhile has no database to read.
	h.timer = time.AfterFunc(2*time.Second, func() {
		// A push is best effort: one that finds the app gone (shutdown, a test
		// that ended) is dropped, never a crash.
		defer func() { _ = recover() }()
		if app.IsBootstrapped() {
			pushFury(app, false)
		}
	})
}

// stop drops a push still waiting.
func (h *furyHook) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
}

func newSecret() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return "bfs_" + hex.EncodeToString(b)
}

func hookJSON(r *core.Record) map[string]any {
	if r == nil {
		return map[string]any{"url": "", "has_secret": false, "last_status": "", "last_at": "", "last_sent": 0}
	}
	return map[string]any{"url": r.GetString("url"), "has_secret": r.GetString("secret") != "",
		"last_status": r.GetString("last_status"), "last_at": r.GetString("last_at"), "last_sent": r.GetInt("last_sent")}
}

func registerFuryHook(app core.App) {
	// What changes someone's fury: whoever changed is notified.
	for _, col := range []string{"threads", "bubbles", "features", "fury_rules", "events", "users", "watch_reports"} {
		changed := func(e *core.RecordEvent) error { furySent.soon(e.App); return e.Next() }
		app.OnRecordAfterCreateSuccess(col).BindFunc(changed)
		app.OnRecordAfterUpdateSuccess(col).BindFunc(changed)
		app.OnRecordAfterDeleteSuccess(col).BindFunc(changed)
	}
	// The heartbeat, and what changes with time alone (falling due, going dormant).
	app.Cron().MustAdd("bubbleFuryHeartbeat", "*/5 * * * *", func() { pushFury(app, true) })
	// A push still waiting when the app ends would read a closed database.
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		furySent.stop()
		return e.Next()
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		lead := func(e *core.RequestEvent) error {
			if !isGlobalLead(e.Auth) {
				err := i18n.Errorf("the traffic-light webhook belongs to the global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			return nil
		}
		se.Router.GET("/api/fury/hook", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			return e.JSON(http.StatusOK, hookJSON(hookRow(e.App)))
		}).Bind(apis.RequireAuth("users"))

		// Save the URL; the first time, or with `rotate`, a new secret is born
		// and this is the ONLY time it leaves the server.
		se.Router.POST("/api/fury/hook", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			var body struct {
				URL    *string `json:"url"`
				Rotate bool    `json:"rotate"`
			}
			if err := e.BindBody(&body); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			row := hookRow(e.App)
			if row == nil {
				col, err := e.App.FindCollectionByNameOrId("fury_hook")
				if err != nil {
					return e.InternalServerError(err.Error(), err)
				}
				row = core.NewRecord(col)
			}
			if body.URL != nil {
				row.Set("url", *body.URL)
			}
			fresh := ""
			if body.Rotate || row.GetString("secret") == "" {
				fresh = newSecret()
				row.Set("secret", fresh)
			}
			if err := e.App.Save(row); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			out := hookJSON(row)
			if fresh != "" {
				out["secret"] = fresh
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth("users"))

		// A heartbeat now: to test the receiver without waiting 5 minutes.
		se.Router.POST("/api/fury/hook/test", func(e *core.RequestEvent) error {
			if err := lead(e); err != nil {
				return err
			}
			sent, failed, status := pushFury(e.App, true)
			out := hookJSON(hookRow(e.App))
			out["sent"], out["failed"], out["status"] = sent, failed, status
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}
