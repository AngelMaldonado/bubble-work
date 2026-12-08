// Package apitest_test runs checks through the real router: PocketBase's own
// routes and API rules, every hook and route Bubble Work registers, and the MCP
// endpoint. What scripts/test.sh does with curl against a running server, here
// without a server, a port or a binary.
package apitest_test

import (
	"bytes"
	"encoding/json"
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/devices"
	"github.com/AngelMaldonado/bubble-work/internal/grillme"
	"github.com/AngelMaldonado/bubble-work/internal/mcpapi"
	"github.com/AngelMaldonado/bubble-work/internal/report"
	"github.com/AngelMaldonado/bubble-work/internal/skilldist"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

// server is a fresh instance: a temporary data directory, every migration,
// every hook and route, and the router built exactly as `serve` builds it.
type server struct {
	t   *testing.T
	app core.App
	h   http.Handler
	// a superuser's token
	su string
	// the document tree, for what a cron would run (wiki_github_test.go)
	tree *tree.Tree
}

func boot(t *testing.T) *server {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	// Writes arm debounced timers (furyhook.go `soon`, webhooks.go): 2 s after
	// the last one they query the database. Let them fire while it is still open.
	// Then terminate as `serve` does: that stops the logger's flush loop, which
	// otherwise races the reset (go test -race).
	t.Cleanup(func() {
		time.Sleep(2100 * time.Millisecond)
		_ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error {
			return testapp.Close(app)
		})
	})
	if _, err := core.NewMigrationsRunner(app, core.AppMigrations).Up(); err != nil {
		t.Fatal(err)
	}
	tr, err := tree.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bubble.Register(app, tr)
	mcpapi.Register(app, tr)
	report.Register(app, tr)
	grillme.Register(app, tr)
	skilldist.Register(app)
	// The broker starts only where a test sets BUBBLE_MQTT_ADDR (devices_test.go).
	devices.Register(app, false)

	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	var h http.Handler
	se := &core.ServeEvent{App: app, Router: router}
	if err := app.OnServe().Trigger(se, func(e *core.ServeEvent) error {
		mux, err := e.Router.BuildMux()
		h = mux
		return err
	}); err != nil {
		t.Fatal(err)
	}

	sus, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	root := core.NewRecord(sus)
	root.SetEmail("root@bubble.test")
	root.SetPassword("rootrootroot")
	if err := app.Save(root); err != nil {
		t.Fatal(err)
	}
	tok, err := root.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return &server{t: t, app: app, h: h, su: tok, tree: tr}
}

// do sends one request. body is marshalled to JSON unless it is already bytes.
// headers come in pairs.
func (s *server) do(method, path, token string, body any, headers ...string) (int, []byte) {
	s.t.Helper()
	var raw []byte
	switch b := body.(type) {
	case nil:
	case []byte:
		raw = b
	case string:
		raw = []byte(b)
	default:
		var err error
		if raw, err = json.Marshal(b); err != nil {
			s.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// code is the status of one request.
func (s *server) code(method, path, token string, body any, headers ...string) int {
	s.t.Helper()
	c, _ := s.do(method, path, token, body, headers...)
	return c
}

// obj sends one request and decodes a JSON object, failing on any other status
// than want.
func (s *server) obj(want int, method, path, token string, body any) map[string]any {
	s.t.Helper()
	c, raw := s.do(method, path, token, body)
	if c != want {
		s.t.Fatalf("%s %s: status %d, want %d: %s", method, path, c, want, raw)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		s.t.Fatalf("%s %s: not a JSON object: %s", method, path, raw)
	}
	return out
}

// person creates a person through the records API, as a superuser does, and
// signs them in. role is "member" or "lead" (a global lead).
func (s *server) person(email, name, role string) (id, token string) {
	s.t.Helper()
	u := s.obj(200, "POST", "/api/collections/users/records", s.su, map[string]any{
		"email": email, "password": "passwordpass", "passwordConfirm": "passwordpass",
		"display_name": name, "role": role, "verified": true,
	})
	auth := s.obj(200, "POST", "/api/collections/users/auth-with-password", "", map[string]any{
		"identity": email, "password": "passwordpass",
	})
	return u["id"].(string), auth["token"].(string)
}

// features is the department's switches row.
func (s *server) features() map[string]any {
	s.t.Helper()
	list := s.obj(200, "GET", "/api/collections/features/records", s.su, nil)
	items := list["items"].([]any)
	if len(items) == 0 {
		s.t.Fatal("no features row")
	}
	return items[0].(map[string]any)
}

// switchOn patches the department's switches as a superuser.
func (s *server) switchOn(fields map[string]any) {
	s.t.Helper()
	s.obj(200, "PATCH", "/api/collections/features/records/"+s.features()["id"].(string), s.su, fields)
}

var sseData = regexp.MustCompile(`(?m)^data: (.*)$`)

// mcp sends one JSON-RPC call to /mcp and returns the last message it answers.
func (s *server) mcp(token, method string, params any) map[string]any {
	s.t.Helper()
	c, raw := s.do("POST", "/mcp", token,
		map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params},
		"Accept", "application/json, text/event-stream")
	if c != 200 {
		s.t.Fatalf("mcp %s: status %d: %s", method, c, raw)
	}
	if m := sseData.FindAllSubmatch(raw, -1); len(m) > 0 {
		raw = m[len(m)-1][1]
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		s.t.Fatalf("mcp %s: %v: %s", method, err, raw)
	}
	return out
}

// tools is the names tools/list offers this person, in the order listed.
func (s *server) tools(token string) []string {
	s.t.Helper()
	res, _ := s.mcp(token, "tools/list", map[string]any{})["result"].(map[string]any)
	list, _ := res["tools"].([]any)
	names := []string{}
	for _, x := range list {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	return names
}

// toolText calls a tool and returns the text it answers.
func (s *server) toolText(token, name string, args any) string {
	s.t.Helper()
	res, _ := s.mcp(token, "tools/call", map[string]any{"name": name, "arguments": args})["result"].(map[string]any)
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		s.t.Fatalf("%s: no content in %v", name, res)
	}
	return content[0].(map[string]any)["text"].(string)
}

// count is how many records of a collection match a filter, read through the
// records API as a superuser.
func (s *server) count(collection, filter string) int {
	s.t.Helper()
	list := s.obj(200, "GET", "/api/collections/"+collection+"/records?perPage=1&filter="+url.QueryEscape(filter), s.su, nil)
	return int(list["totalItems"].(float64))
}
