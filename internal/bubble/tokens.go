package bubble

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Agent tokens.
//
// An agent enters MCP with a token of its own, not its person's session: one is
// revoked without touching the others, expires when decided (or never), and
// says when it was last used. It acts AS its owner — same rules, same
// signature — so there is no agent identity to manage.
//
// The token is `bw_` and 32 random bytes. Only its sha256 is stored: whoever
// reads the database has no tokens, only fingerprints.

const tokenPrefix = "bw_"

// newToken returns the plain token and its fingerprint.
func newToken() (plain, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	plain = tokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return plain, hashToken(plain), nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// expiryIn: `days` days from `from`, or no expiry with 0.
func expiryIn(from time.Time, days int) types.DateTime {
	if days <= 0 {
		return types.DateTime{}
	}
	dt, _ := types.ParseDateTime(from.Add(time.Duration(days) * 24 * time.Hour))
	return dt
}

// tokenAuthPriority: right AFTER PocketBase reads its own session token
// (handlers run from lower to higher priority), so a valid session keeps
// winning and this only looks at what was not one.
const tokenAuthPriority = apis.DefaultLoadAuthTokenMiddlewarePriority + 1

// revokedTokenKeep: how long a revoked token stays in sight. A week tells
// "it was revoked, and when" to whoever looks for it; after that it opens
// nothing and says nothing new, and the list is of the ones that work.
const revokedTokenKeep = 7 * 24 * time.Hour

// sweepRevokedTokens deletes tokens revoked more than `revokedTokenKeep` ago.
// Only revoked ones: an expired one can be extended, so it stays.
func sweepRevokedTokens(app core.App, now time.Time) int {
	cutoff := now.Add(-revokedTokenKeep).UTC()
	rows, err := app.FindRecordsByFilter("agent_tokens", "revoked_at != '' && revoked_at < {:c}", "", 0, 0,
		dbx.Params{"c": cutoff.Format("2006-01-02 15:04:05.000Z")})
	if err != nil {
		return 0
	}
	n := 0
	for _, r := range rows {
		if err := app.Delete(r); err == nil {
			n++
		}
	}
	return n
}

func registerTokens(app core.App) {
	app.Cron().MustAdd("bubbleTokensPurge", "23 * * * *", func() {
		if n := sweepRevokedTokens(app, time.Now()); n > 0 {
			app.Logger().Info("revoked tokens purged", "count", n)
		}
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.Bind(&hook.Handler[*core.RequestEvent]{
			Id:       "bubbleAgentToken",
			Priority: tokenAuthPriority,
			Func:     agentTokenAuth,
		})

		se.Router.POST("/api/tokens", createToken).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/tokens/{id}/extend", extendToken).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/tokens/{id}/rename", renameToken).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/tokens/{id}/revoke", revokeToken).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/tokens/{id}/profile", profileToken).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}

// agentTokenAuth makes the owner of an agent token the requester.
//
// Only on /mcp and /api/integrations: the token is an agent's door, and the
// agent speaks MCP; an integration (cuby.work) is a machine that leaves work
// and has no browser session, and enters with the same token. Opening the whole
// REST API would give it more than was asked for when it was generated.
func agentTokenAuth(e *core.RequestEvent) error {
	path := e.Request.URL.Path
	if e.Auth != nil || !(strings.HasPrefix(path, "/mcp") || strings.HasPrefix(path, "/api/integrations/")) {
		return e.Next()
	}
	raw := strings.TrimSpace(e.Request.Header.Get("Authorization"))
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "Bearer"))
	if !strings.HasPrefix(raw, tokenPrefix) {
		return e.Next()
	}
	owner, tok, err := resolveAgentToken(e.App, raw)
	if err != nil {
		// No requester: `RequireAuth` answers the 401, as with an expired
		// session. It does not say why — a revoked token and an invented one
		// look the same from outside.
		return e.Next()
	}
	e.Auth = owner
	// Which token it is, so MCP notes what it sees of this agent (client,
	// release read), and which version of the connect prompt it installed.
	e.Set(AgentTokenKey, tok.Id)
	e.Set(AgentProfileKey, TokenProfile(tok))
	noteConnectHeader(e.App, tok, e.Request.Header.Get(ConnectHeader))
	return e.Next()
}

// resolveAgentToken returns the person of a valid token, and the token.
func resolveAgentToken(app core.App, plain string) (*core.Record, *core.Record, error) {
	tok, err := app.FindFirstRecordByData("agent_tokens", "hash", hashToken(plain))
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	if !tok.GetDateTime("revoked_at").IsZero() {
		return nil, nil, errTokenUnusable
	}
	if exp := tok.GetDateTime("expires_at"); !exp.IsZero() && exp.Time().Before(now) {
		return nil, nil, errTokenUnusable
	}
	owner, err := app.FindRecordById("users", tok.GetString("owner"))
	if err != nil {
		return nil, nil, err
	}
	if !owner.GetDateTime("deleted_at").IsZero() {
		return nil, nil, errTokenUnusable
	}
	// At most one write per minute, and direct: an agent makes dozens of calls in
	// a row, and saving the record on each would fire hooks and realtime to say
	// "a moment ago" again.
	if last := tok.GetDateTime("last_used_at"); last.IsZero() || now.Sub(last.Time()) > time.Minute {
		stamp, _ := types.ParseDateTime(now)
		_, _ = app.DB().NewQuery("UPDATE agent_tokens SET last_used_at = {:t} WHERE id = {:id}").
			Bind(dbx.Params{"t": stamp.String(), "id": tok.Id}).Execute()
	}
	return owner, tok, nil
}

var errTokenUnusable = i18n.Errorf("token revoked, expired or of a deleted person")

// tokenJSON: what is shown of a token. Never the fingerprint.
func tokenJSON(r *core.Record) map[string]any {
	return map[string]any{
		"id":           r.Id,
		"owner":        r.GetString("owner"),
		"name":         r.GetString("name"),
		"prefix":       r.GetString("prefix"),
		"expires_at":   r.GetString("expires_at"),
		"last_used_at": r.GetString("last_used_at"),
		"revoked_at":   r.GetString("revoked_at"),
		"created":      r.GetString("created"),
		"profile":      TokenProfile(r),
		// what the server sees this agent has (release.go)
		"client":          r.GetString("client"),
		"connect_version": r.GetString("connect_version"),
		"release_read":    r.GetString("release_read"),
		"release_role":    r.GetString("release_role"),
		"release_read_at": r.GetString("release_read_at"),
	}
}

func createToken(e *core.RequestEvent) error {
	var body struct {
		Name    string `json:"name"`
		Days    int    `json:"days"`
		Profile string `json:"profile"`
	}
	if err := e.BindBody(&body); err != nil {
		err := i18n.Errorf("unreadable body")
		return e.BadRequestError(err.Error(), err)
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		err := i18n.Errorf("a token needs a name: that of the agent that will use it")
		return e.BadRequestError(err.Error(), err)
	}
	if body.Days < 0 {
		err := i18n.Errorf("days cannot be negative; 0 is no expiry")
		return e.BadRequestError(err.Error(), err)
	}
	if strings.TrimSpace(body.Profile) == "" {
		body.Profile = ProfileWork
	}
	profile, err := profileOf(body.Profile)
	if err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	r, plain, err := issueToken(e.App, e.Auth.Id, name, body.Days, profile)
	if err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	out := tokenJSON(r)
	// The only time the token leaves the server.
	out["token"] = plain
	return e.JSON(http.StatusOK, out)
}

// issueToken saves a new agent token for a person and returns it with its
// plain value, which is never stored. `bw login` issues one too (bwlogin.go).
func issueToken(app core.App, owner, name string, days int, profile string) (*core.Record, string, error) {
	col, err := app.FindCollectionByNameOrId("agent_tokens")
	if err != nil {
		return nil, "", err
	}
	plain, hash, err := newToken()
	if err != nil {
		return nil, "", err
	}
	r := core.NewRecord(col)
	r.Set("owner", owner)
	r.Set("name", name)
	r.Set("hash", hash)
	r.Set("prefix", plain[:len(tokenPrefix)+6])
	r.Set("expires_at", expiryIn(time.Now(), days))
	r.Set("profile", profile)
	if err := app.Save(r); err != nil {
		return nil, "", err
	}
	return r, plain, nil
}

// The MCP surface a token opens. Lean: a few reads and a capture, and the
// short guide; the rest of the work goes through `bw`, which logs in with a
// full one. Full: every tool, for agents that cannot run `bw` (Claude
// Desktop, ChatGPT).
const (
	ProfileLean = "lean"
	ProfileWork = "work"
	ProfileFull = "full"
)

// AgentProfileKey is where `agentTokenAuth` leaves the token's profile.
const AgentProfileKey = "bubbleAgentProfile"

// TokenProfile is a token's profile; empty reads as lean.
func TokenProfile(r *core.Record) string {
	switch p := r.GetString("profile"); p {
	case ProfileWork, ProfileFull:
		return p
	}
	return ProfileLean
}

func profileOf(s string) (string, error) {
	switch strings.TrimSpace(s) {
	case "", ProfileLean:
		return ProfileLean, nil
	case ProfileWork:
		return ProfileWork, nil
	case ProfileFull:
		return ProfileFull, nil
	}
	return "", i18n.Errorf("a token's profile is %q, %q or %q", ProfileLean, ProfileWork, ProfileFull)
}

// profileToken changes which surface a token opens: its owner's, or any for
// the global lead. It takes effect on the agent's next request.
func profileToken(e *core.RequestEvent) error {
	r, err := ownToken(e, true)
	if err != nil {
		return err
	}
	var body struct {
		Profile string `json:"profile"`
	}
	if err := e.BindBody(&body); err != nil {
		err := i18n.Errorf("unreadable body")
		return e.BadRequestError(err.Error(), err)
	}
	profile, err := profileOf(body.Profile)
	if err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	r.Set("profile", profile)
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, tokenJSON(r))
}

// ownToken loads a token the requester may touch: their own, or any if they
// are the global lead. Others get 404: someone else's token does not exist for
// them.
func ownToken(e *core.RequestEvent, leadToo bool) (*core.Record, error) {
	r, err := e.App.FindRecordById("agent_tokens", e.Request.PathValue("id"))
	if err != nil {
		return nil, e.NotFoundError("", err)
	}
	if r.GetString("owner") != e.Auth.Id && !(leadToo && isGlobalLead(e.Auth)) {
		return nil, e.NotFoundError("", nil)
	}
	return r, nil
}

// extendToken extends the expiry `days` days from today or from the current
// expiry, whichever is later; 0 removes it. Only the owner: deciding how long
// an agent's key lives is for whoever uses it.
func extendToken(e *core.RequestEvent) error {
	r, err := ownToken(e, false)
	if err != nil {
		return err
	}
	var body struct {
		Days int `json:"days"`
	}
	if err := e.BindBody(&body); err != nil {
		err := i18n.Errorf("unreadable body")
		return e.BadRequestError(err.Error(), err)
	}
	if body.Days < 0 {
		err := i18n.Errorf("days cannot be negative; 0 is no expiry")
		return e.BadRequestError(err.Error(), err)
	}
	if !r.GetDateTime("revoked_at").IsZero() {
		err := i18n.Errorf("a revoked token is not extended: generate another")
		return e.BadRequestError(err.Error(), err)
	}
	from := time.Now()
	if exp := r.GetDateTime("expires_at"); !exp.IsZero() && exp.Time().After(from) {
		from = exp.Time()
	}
	r.Set("expires_at", expiryIn(from, body.Days))
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, tokenJSON(r))
}

func renameToken(e *core.RequestEvent) error {
	r, err := ownToken(e, false)
	if err != nil {
		return err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := e.BindBody(&body); err != nil {
		err := i18n.Errorf("unreadable body")
		return e.BadRequestError(err.Error(), err)
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		err := i18n.Errorf("a token needs a name")
		return e.BadRequestError(err.Error(), err)
	}
	r.Set("name", name)
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, tokenJSON(r))
}

// revokeToken: the owner, or the global lead — who cuts the key of someone who
// should no longer have it. It is not undone: another is generated.
func revokeToken(e *core.RequestEvent) error {
	r, err := ownToken(e, true)
	if err != nil {
		return err
	}
	if r.GetDateTime("revoked_at").IsZero() {
		stamp, _ := types.ParseDateTime(time.Now())
		r.Set("revoked_at", stamp)
		if err := e.App.Save(r); err != nil {
			return e.BadRequestError(err.Error(), err)
		}
	}
	return e.JSON(http.StatusOK, tokenJSON(r))
}
