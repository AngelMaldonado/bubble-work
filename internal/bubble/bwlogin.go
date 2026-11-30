package bubble

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// `bw login` is a device flow, so a token is never typed, pasted or put on a
// command line:
//
//  1. `bw` asks for a login (POST /api/bw/login) and gets a device code (its
//     secret) and a short user code, with the page to approve it at.
//  2. The person opens that page, signed in, and approves it: the server
//     issues a FULL token in their name (`bw` writes for them).
//  3. `bw` polls with its device code and receives the token once.
//
// Pending logins live in memory for ten minutes: a restart only means running
// `bw login` again. They are capped, so nobody can fill the memory.

const (
	bwLoginTTL     = 10 * time.Minute
	bwLoginMax     = 256
	bwTokenDays    = 90
	bwPollInterval = 2 // seconds
	// No 0/O, 1/I/L: the code is read off a screen and typed.
	bwCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

type bwLogin struct {
	device, user, host string
	expires            time.Time
	state              string // pending, approved, denied
	token              string // the plain token, until bw collects it
	who                string // who approved it
}

var bwLogins = struct {
	sync.Mutex
	byDevice, byUser map[string]*bwLogin
}{byDevice: map[string]*bwLogin{}, byUser: map[string]*bwLogin{}}

func registerBwLogin(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/bw/login", bwLoginStart)
		se.Router.POST("/api/bw/login/poll", bwLoginPoll)
		se.Router.GET("/api/bw/login/{code}", bwLoginShow).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/bw/login/{code}/approve", bwLoginDecide(true)).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/bw/login/{code}/deny", bwLoginDecide(false)).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}

// sweepBwLogins drops the expired ones. Called with the lock held.
func sweepBwLogins(now time.Time) {
	for k, l := range bwLogins.byDevice {
		if now.After(l.expires) {
			delete(bwLogins.byDevice, k)
			delete(bwLogins.byUser, l.user)
		}
	}
}

func randomCode(n int, alphabet string) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i, x := range b {
		out[i] = alphabet[int(x)%len(alphabet)]
	}
	return string(out), nil
}

// normalCode is how a typed user code is compared: no dash, no case.
func normalCode(s string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(s)))
}

func bwLoginStart(e *core.RequestEvent) error {
	var body struct {
		Host string `json:"host"`
	}
	_ = e.BindBody(&body)
	host := strings.TrimSpace(body.Host)
	if r := []rune(host); len(r) > 64 {
		host = string(r[:64])
	}
	if host == "" {
		host = "?"
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	user, err := randomCode(8, bwCodeAlphabet)
	if err != nil {
		return err
	}
	now := time.Now()
	bwLogins.Lock()
	sweepBwLogins(now)
	if len(bwLogins.byDevice) >= bwLoginMax {
		bwLogins.Unlock()
		err := i18n.Errorf("too many logins waiting: try again in a few minutes")
		return e.TooManyRequestsError(err.Error(), err)
	}
	l := &bwLogin{device: hex.EncodeToString(raw), user: user, host: host, expires: now.Add(bwLoginTTL), state: "pending"}
	bwLogins.byDevice[l.device] = l
	bwLogins.byUser[l.user] = l
	bwLogins.Unlock()
	shown := user[:4] + "-" + user[4:]
	return e.JSON(http.StatusOK, map[string]any{
		"device_code": l.device,
		"user_code":   shown,
		"verify_url":  BaseURL(e.App, e.Request) + "/bw/" + shown,
		"expires_in":  int(bwLoginTTL.Seconds()),
		"interval":    bwPollInterval,
	})
}

// bwLoginPoll answers `bw` while it waits: pending, denied, or the token
// (once; the login is gone after that).
func bwLoginPoll(e *core.RequestEvent) error {
	var body struct {
		Device string `json:"device_code"`
	}
	_ = e.BindBody(&body)
	bwLogins.Lock()
	defer bwLogins.Unlock()
	sweepBwLogins(time.Now())
	l := bwLogins.byDevice[body.Device]
	if l == nil {
		err := i18n.Errorf("this login expired or does not exist: run `bw login` again")
		return e.NotFoundError(err.Error(), err)
	}
	switch l.state {
	case "approved":
		delete(bwLogins.byDevice, l.device)
		delete(bwLogins.byUser, l.user)
		return e.JSON(http.StatusOK, map[string]any{"state": "approved", "token": l.token, "who": l.who})
	case "denied":
		delete(bwLogins.byDevice, l.device)
		delete(bwLogins.byUser, l.user)
		return e.JSON(http.StatusOK, map[string]any{"state": "denied"})
	}
	return e.JSON(http.StatusOK, map[string]any{"state": "pending"})
}

// pendingBwLogin is a login still waiting for its person, by its user code.
func pendingBwLogin(code string) *bwLogin {
	sweepBwLogins(time.Now())
	l := bwLogins.byUser[normalCode(code)]
	if l == nil || l.state != "pending" {
		return nil
	}
	return l
}

// bwLoginShow is what the approval page shows: which machine asks.
func bwLoginShow(e *core.RequestEvent) error {
	bwLogins.Lock()
	l := pendingBwLogin(e.Request.PathValue("code"))
	var out map[string]any
	if l != nil {
		out = map[string]any{"host": l.host, "expires_at": l.expires.UTC().Format(time.RFC3339)}
	}
	bwLogins.Unlock()
	if out == nil {
		err := i18n.Errorf("this login expired or does not exist: run `bw login` again")
		return e.NotFoundError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, out)
}

// bwLoginDecide approves (a full token in the signed-in person's name, for
// `bw` on that machine) or denies a waiting login.
func bwLoginDecide(approve bool) func(e *core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if !isPersonAuth(e.Auth) {
			return Fail(e, ErrNotAPerson)
		}
		bwLogins.Lock()
		defer bwLogins.Unlock()
		l := pendingBwLogin(e.Request.PathValue("code"))
		if l == nil {
			err := i18n.Errorf("this login expired or does not exist: run `bw login` again")
			return e.NotFoundError(err.Error(), err)
		}
		if !approve {
			l.state = "denied"
			return e.NoContent(http.StatusNoContent)
		}
		_, plain, err := issueToken(e.App, e.Auth.Id, "bw · "+l.host, bwTokenDays, ProfileFull)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		l.state, l.token = "approved", plain
		l.who = e.Auth.GetString("display_name")
		if l.who == "" {
			l.who = e.Auth.GetString("email")
		}
		return e.NoContent(http.StatusNoContent)
	}
}
