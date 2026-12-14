package bubble_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/heat"
)

func boolPtr(v bool) *bool         { return &v }
func strsPtr(v []string) *[]string { return &v }

func serveMux(t *testing.T, app core.App) http.Handler {
	t.Helper()
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	se := &core.ServeEvent{App: app, Router: r}
	var handler http.Handler
	if err := app.OnServe().Trigger(se, func(e *core.ServeEvent) error {
		var buildErr error
		handler, buildErr = e.Router.BuildMux()
		return buildErr
	}); err != nil {
		t.Fatal(err)
	}
	return handler
}

func makeMember(t *testing.T, app core.App, teamID, email, name string) *core.Record {
	t.Helper()
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	u := core.NewRecord(users)
	u.Set("email", email)
	u.Set("name", name)
	u.Set("display_name", name)
	u.Set("role", "member")
	u.Set("verified", true)
	u.SetPassword("longpassword1")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	tm, err := app.FindCollectionByNameOrId("team_members")
	if err != nil {
		t.Fatal(err)
	}
	m := core.NewRecord(tm)
	m.Set("team", teamID)
	m.Set("user", u.Id)
	m.Set("role", "member")
	if err := app.Save(m); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPublicBoardLifecycleAndZeroHeat(t *testing.T) {
	w := newWorld(t)
	teamID := w.ws.GetString("team")
	now := time.Now().UTC()

	// Create a second project (Beta, empty) and give Alpha a hot bubble + thread.
	beta, err := bubble.CreateWorkspace(w.app, w.person, "Beta", "beta", teamID)
	if err != nil {
		t.Fatal(err)
	}
	bub, err := bubble.CreateBubble(w.app, w.person, w.ws, "Public Board", "Ships cleanly")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.CreateThread(w.app, w.person, w.ws, "API work", bub.Id); err != nil {
		t.Fatal(err)
	}

	eventsBefore, err := w.app.CountRecords("events")
	if err != nil {
		t.Fatal(err)
	}

	// Default config before saving: disabled, standalone public view enabled by default.
	cfg, err := bubble.GetPublicBoardConfig(w.app, w.person, teamID, "https://bubble.test", now)
	if err != nil {
		t.Fatalf("get default config: %v", err)
	}
	if cfg.Enabled || !cfg.PublicView || cfg.HasToken {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.MatchingCount != 1 {
		t.Fatalf("expected 1 matching active project (Alpha), got %d", cfg.MatchingCount)
	}

	// Non-lead member is refused with Forbidden.
	member := makeMember(t, w.app, teamID, "member@example.com", "Mina")
	if _, err := bubble.GetPublicBoardConfig(w.app, member, teamID, "https://bubble.test", now); bubble.KindOf(err) != bubble.KindForbidden {
		t.Fatalf("expected Forbidden for member, got %v", err)
	}

	// Personal team is refused.
	personal, err := w.app.FindFirstRecordByFilter("teams", "personal = true && owner = {:u}", map[string]any{"u": w.person.Id})
	if err != nil {
		personal, err = bubble.CreateTeam(w.app, w.person, "Private", true)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := bubble.SavePublicBoardConfig(w.app, w.person, bubble.PublicBoardSaveIn{
		Team:    personal.Id,
		Enabled: boolPtr(true),
	}, "https://bubble.test", now); bubble.KindOf(err) != bubble.KindInvalid {
		t.Fatalf("expected Invalid for personal team, got %v", err)
	}

	// Enable public board: issues pb_ token once and includes standalone URL.
	enabledCfg, err := bubble.SavePublicBoardConfig(w.app, w.person, bubble.PublicBoardSaveIn{
		Team:    teamID,
		Enabled: boolPtr(true),
	}, "https://bubble.test", now)
	if err != nil {
		t.Fatalf("enable public board: %v", err)
	}
	if !enabledCfg.Enabled || !enabledCfg.PublicView || !enabledCfg.HasToken {
		t.Fatalf("expected enabled with standalone public view and token: %+v", enabledCfg)
	}
	if !strings.HasPrefix(enabledCfg.Token, "pb_") {
		t.Fatalf("expected pb_ token, got %q", enabledCfg.Token)
	}
	if enabledCfg.PublicViewURL != "https://bubble.test/public/"+enabledCfg.Token {
		t.Fatalf("unexpected standalone URL: %q", enabledCfg.PublicViewURL)
	}

	// Subsequent GET never returns the plain token again.
	again, err := bubble.GetPublicBoardConfig(w.app, w.person, teamID, "https://bubble.test", now)
	if err != nil {
		t.Fatal(err)
	}
	if again.Token != "" || !again.HasToken || again.TokenPrefix == "" {
		t.Fatalf("plain token leaked or prefix missing: %+v", again)
	}

	mux := serveMux(t, w.app)
	getBoard := func(path, authHeader string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if authHeader != "" {
			req.Header.Set("Authorization", authHeader)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Missing / wrong / bw_ token rejected with 401.
	for _, hdr := range []string{"", "Bearer invalid", "Bearer bw_not_a_public_board_token"} {
		if rec := getBoard("/api/public/board", hdr); rec.Code != http.StatusUnauthorized {
			t.Fatalf("header %q: expected 401, got %d (%s)", hdr, rec.Code, rec.Body.String())
		}
	}

	// Valid pb_ token returns snapshot with Alpha (hot) and omits empty Beta.
	rec := getBoard("/api/public/board?view=1", "Bearer "+enabledCfg.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
	}
	var snap bubble.PublicBoardSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if !snap.PublicView || len(snap.Projects) != 1 || snap.Projects[0].Slug != "alpha" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if snap.Projects[0].Band != heat.Hot || snap.Projects[0].Counts.HotBubbles != 1 || snap.Projects[0].Counts.OpenThreads != 1 {
		t.Fatalf("unexpected project metrics: %+v", snap.Projects[0])
	}
	if len(snap.Projects[0].Owners) != 1 || snap.Projects[0].Owners[0].Name != "Ana" {
		t.Fatalf("unexpected owners: %+v", snap.Projects[0].Owners)
	}

	// Turning off standalone public view blocks ?view=1 (403) while API still answers 200.
	if _, err := bubble.SavePublicBoardConfig(w.app, w.person, bubble.PublicBoardSaveIn{
		Team:         teamID,
		PublicView:   boolPtr(false),
		IncludeEmpty: boolPtr(true),
	}, "https://bubble.test", now); err != nil {
		t.Fatal(err)
	}
	if rec := getBoard("/api/public/board?view=1", "Bearer "+enabledCfg.Token); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when standalone view disabled, got %d", rec.Code)
	}
	rec = getBoard("/api/public/board", "Bearer "+enabledCfg.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for API without view=1, got %d", rec.Code)
	}
	snap = bubble.PublicBoardSnapshot{}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Projects) != 2 || snap.Projects[0].Slug != "alpha" || snap.Projects[1].Slug != "beta" {
		t.Fatalf("expected Alpha (hot) then Beta (dormant/empty), got %+v", snap.Projects)
	}

	// Excluding Beta hides it again.
	if _, err := bubble.SavePublicBoardConfig(w.app, w.person, bubble.PublicBoardSaveIn{
		Team:               teamID,
		ExcludedWorkspaces: strsPtr([]string{beta.Id}),
	}, "https://bubble.test", now); err != nil {
		t.Fatal(err)
	}
	rec = getBoard("/api/public/board", "Bearer "+enabledCfg.Token)
	snap = bubble.PublicBoardSnapshot{}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Projects) != 1 || snap.Projects[0].Slug != "alpha" {
		t.Fatalf("expected Beta excluded, got %+v", snap.Projects)
	}

	// Rotating invalidates the old token immediately and accepts the new one.
	rotated, err := bubble.RotatePublicBoardToken(w.app, w.person, teamID, "https://bubble.test", now)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.Token == "" || rotated.Token == enabledCfg.Token {
		t.Fatalf("expected a new token on rotate")
	}
	if rec := getBoard("/api/public/board", "Bearer "+enabledCfg.Token); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old token 401 after rotate, got %d", rec.Code)
	}
	if rec := getBoard("/api/public/board", "Bearer "+rotated.Token); rec.Code != http.StatusOK {
		t.Fatalf("expected new token 200 after rotate, got %d", rec.Code)
	}

	// Disabling cuts access immediately.
	if _, err := bubble.SavePublicBoardConfig(w.app, w.person, bubble.PublicBoardSaveIn{
		Team:    teamID,
		Enabled: boolPtr(false),
	}, "https://bubble.test", now); err != nil {
		t.Fatal(err)
	}
	if rec := getBoard("/api/public/board", "Bearer "+rotated.Token); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after disabling, got %d", rec.Code)
	}

	// Zero-heat invariant: none of the public board ops or polls wrote an event.
	eventsAfter, err := w.app.CountRecords("events")
	if err != nil {
		t.Fatal(err)
	}
	if eventsAfter != eventsBefore {
		t.Fatalf("public board must never warm or write events: before=%d after=%d", eventsBefore, eventsAfter)
	}
}
