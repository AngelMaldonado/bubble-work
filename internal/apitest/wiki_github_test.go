package apitest_test

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

const ghToken = "ghp_test1234"

// fakeGitHub is as much of GitHub's REST API as the wiki sync speaks, over
// repositories held in memory. Nothing here reaches the real GitHub.
type fakeGitHub struct {
	mu      sync.Mutex
	files   map[string]map[string]string // owner/repo -> path -> content
	hooks   map[int64]map[string]any     // id -> what was registered
	deleted []int64
	nextID  int64
	blobs   int  // blob fetches
	failing bool // the tree listing answers 500
}

func blobSHA(content string) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(content))
	h.Write([]byte(content))
	return hex.EncodeToString(h.Sum(nil))
}

// head is a commit id that changes whenever a repository's files do.
func (g *fakeGitHub) head(full string) string {
	keys := []string{}
	for p := range g.files[full] {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	h := sha1.New()
	for _, p := range keys {
		fmt.Fprintf(h, "%s=%s;", p, blobSHA(g.files[full][p]))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	g := &fakeGitHub{
		files: map[string]map[string]string{
			"acme/engine": {
				"README.md":                 "# engine\n",
				"src/main.go":               "package main\n",
				"docs/intro.md":             "# Intro\n\nHello.\n",
				"docs/guide/setup.md":       "# Setup\n",
				"docs/board.excalidraw":     `{"type":"excalidraw"}`,
				"docs/logo.png":             "PNG",
				"docs/img/arch.png":         "PNG-ARCH",
				"docs/guide/diagram.md":     "# Diagram\n\n![arch](../img/arch.png) ![root](/docs/img/arch.png) ![web](https://x.test/a.png) ![none](missing.png)\n",
				"docsy/not-the-wiki.md":     "# no\n",
				"docs/guide/notes.markdown": "# not .md\n",
			},
			"other/engine": {"docs/a.md": "# A\n", "docs/b.png": "PNG-B"},
			"acme/site":    {},
		},
		hooks:  map[int64]map[string]any{},
		nextID: 77,
	}
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+ghToken {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
				return
			}
			g.mu.Lock()
			defer g.mu.Unlock()
			h(w, r)
		}
	}
	out := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	repo := func(full string) map[string]any {
		_, name, _ := strings.Cut(full, "/")
		return map[string]any{"full_name": full, "name": name, "html_url": "https://github.com/" + full,
			"default_branch": "main", "private": false, "permissions": map[string]any{"admin": true}}
	}
	mux.HandleFunc("GET /user", auth(func(w http.ResponseWriter, r *http.Request) {
		out(w, map[string]any{"login": "octo"})
	}))
	mux.HandleFunc("GET /user/repos", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("sort") != "pushed" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		out(w, []any{repo("acme/engine"), repo("other/engine"), repo("acme/site")})
	}))
	mux.HandleFunc("GET /repos/{o}/{r}", auth(func(w http.ResponseWriter, r *http.Request) {
		full := r.PathValue("o") + "/" + r.PathValue("r")
		if _, ok := g.files[full]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out(w, repo(full))
	}))
	mux.HandleFunc("POST /repos/{o}/{r}/hooks", auth(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		id := g.nextID
		g.nextID++
		body["repo"] = r.PathValue("o") + "/" + r.PathValue("r")
		g.hooks[id] = body
		w.WriteHeader(http.StatusCreated)
		out(w, map[string]any{"id": id})
	}))
	mux.HandleFunc("DELETE /repos/{o}/{r}/hooks/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		g.deleted = append(g.deleted, id)
		delete(g.hooks, id)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /repos/{o}/{r}/commits/{ref}", auth(func(w http.ResponseWriter, r *http.Request) {
		full := r.PathValue("o") + "/" + r.PathValue("r")
		if r.PathValue("ref") != "main" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h := g.head(full)
		out(w, map[string]any{"sha": h, "commit": map[string]any{"tree": map[string]any{"sha": "tree-" + h}}})
	}))
	mux.HandleFunc("GET /repos/{o}/{r}/git/trees/{sha}", auth(func(w http.ResponseWriter, r *http.Request) {
		if g.failing {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		full := r.PathValue("o") + "/" + r.PathValue("r")
		if r.URL.Query().Get("recursive") != "1" || r.PathValue("sha") != "tree-"+g.head(full) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		entries := []any{}
		for p, c := range g.files[full] {
			entries = append(entries, map[string]any{"path": p, "type": "blob", "sha": blobSHA(c), "size": len(c)})
		}
		entries = append(entries, map[string]any{"path": "docs", "type": "tree", "sha": "x"})
		out(w, map[string]any{"tree": entries, "truncated": false})
	}))
	mux.HandleFunc("GET /repos/{o}/{r}/git/blobs/{sha}", auth(func(w http.ResponseWriter, r *http.Request) {
		full := r.PathValue("o") + "/" + r.PathValue("r")
		for _, c := range g.files[full] {
			if blobSHA(c) == r.PathValue("sha") {
				g.blobs++
				enc := base64.StdEncoding.EncodeToString([]byte(c))
				out(w, map[string]any{"content": enc[:len(enc)/2] + "\n" + enc[len(enc)/2:], "encoding": "base64"})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	srv := httptest.NewServer(mux)
	was, wasRunner := bubble.GitHubAPI, bubble.WikiRunner
	bubble.GitHubAPI = srv.URL
	// In the request: a test reads what the sync wrote right after it.
	bubble.WikiRunner = func(f func()) { f() }
	t.Cleanup(func() {
		srv.Close()
		bubble.GitHubAPI, bubble.WikiRunner = was, wasRunner
	})
	return g
}

func (g *fakeGitHub) set(full, path, content string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if content == "" {
		delete(g.files[full], path)
		return
	}
	g.files[full][path] = content
}

func (g *fakeGitHub) snapshot() (hooks map[int64]map[string]any, deleted []int64, blobs int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	hooks = map[int64]map[string]any{}
	for k, v := range g.hooks {
		hooks[k] = v
	}
	return hooks, append([]int64{}, g.deleted...), g.blobs
}

func TestWikiFromGitHub(t *testing.T) {
	gh := newFakeGitHub(t)
	s := boot(t)
	_, alice := s.person("alice@bubble.test", "Alice", "member")
	bobID, bob := s.person("bob@bubble.test", "Bob", "member")
	ws := s.obj(200, "POST", "/api/collections/workspaces/records", alice,
		map[string]any{"name": "Alpha", "slug": "alpha"})["id"].(string)
	s.obj(200, "POST", "/api/collections/memberships/records", s.su,
		map[string]any{"workspace": ws, "user": bobID, "role": "member"})
	th := s.obj(200, "POST", "/api/collections/threads/records", alice,
		map[string]any{"workspace": ws, "name": "Port the engine"})
	thread, seq := th["id"].(string), int(th["seq"].(float64))
	base := "/api/workspaces/" + ws + "/github"

	read := func(path string) map[string]any {
		t.Helper()
		return s.obj(200, "GET", "/api/workspaces/"+ws+"/document?path="+path, alice, nil)
	}
	heat := func() string {
		t.Helper()
		r := s.obj(200, "GET", "/api/collections/thread_evidence/records/"+thread, s.su, nil)
		return fmt.Sprint(r["last_warm_at"], "|", r["last_any_at"], "|", r["warm_count"])
	}
	warmBefore := heat()

	t.Run("a member neither sets the token nor links", func(t *testing.T) {
		if c := s.code("POST", base, bob, map[string]any{"token": ghToken}); c != 403 {
			t.Errorf("a member set the token: %d", c)
		}
		if c := s.code("GET", base+"/repos", bob, nil); c != 403 {
			t.Errorf("a member listed the token's repositories: %d", c)
		}
		if c := s.code("POST", base+"/repos", bob, map[string]any{"repo": "acme/engine"}); c != 403 {
			t.Errorf("a member linked with the token: %d", c)
		}
		if got := s.obj(200, "GET", base, bob, nil); got["connected"] != false {
			t.Errorf("not connected yet, got %v", got)
		}
	})

	t.Run("the token is checked, kept and never sent back", func(t *testing.T) {
		if c := s.code("POST", base, alice, map[string]any{"token": "nope"}); c != 400 {
			t.Errorf("a token GitHub refuses was stored: %d", c)
		}
		got := s.obj(200, "POST", base, alice, map[string]any{"token": ghToken})
		if got["connected"] != true || got["login"] != "octo" || got["key_hint"] != "••••1234" {
			t.Errorf("connect answered %v", got)
		}
		// Empty keeps it.
		if got := s.obj(200, "POST", base, alice, map[string]any{"token": ""}); got["connected"] != true {
			t.Errorf("an empty token cleared it: %v", got)
		}
		_, raw := s.do("GET", base, alice, nil)
		if strings.Contains(string(raw), ghToken) {
			t.Error("the token came back to the lead")
		}
		got = s.obj(200, "GET", base, bob, nil)
		if got["connected"] != true || got["key_hint"] != nil {
			t.Errorf("a member sees %v", got)
		}
		_, raw = s.do("GET", "/api/collections/workspace_github/records", alice, nil)
		if strings.Contains(string(raw), ghToken) {
			t.Error("the records API leaked the token")
		}
	})

	// A page of the project's own, written before anything syncs.
	s.obj(200, "PATCH", "/api/workspaces/"+ws+"/document", alice,
		map[string]any{"path": "docs/mine.md", "base": tree.Hash(""), "content": "# Mine\n"})
	if doc := read("docs/mine.md"); doc["wiki_from"] != nil {
		t.Errorf("nothing syncs yet: %v", doc["wiki_from"])
	}

	var repoID string
	t.Run("the picker lists, linking registers the hook and syncs", func(t *testing.T) {
		var list []map[string]any
		_, raw := s.do("GET", base+"/repos", alice, nil)
		if err := json.Unmarshal(raw, &list); err != nil || len(list) != 3 || list[0]["full_name"] != "acme/engine" || list[0]["linked"] != false {
			t.Fatalf("picker: %s", raw)
		}
		got := s.obj(200, "POST", base+"/repos", alice, map[string]any{"repo": "acme/engine"})
		repoID = got["id"].(string)
		if got["url"] != "https://github.com/acme/engine" || got["wiki_dir"] != "engine" || got["gh_hook"] != float64(77) || got["hooked"] != true {
			t.Errorf("linked: %v", got)
		}
		hooks, _, _ := gh.snapshot()
		h := hooks[77]
		cfg, _ := h["config"].(map[string]any)
		if h["repo"] != "acme/engine" || cfg["url"] != "http://example.com/api/hooks/github/"+repoID ||
			cfg["content_type"] != "json" || cfg["secret"] == "" || fmt.Sprint(h["events"]) != "[push pull_request pull_request_review deployment_status]" {
			t.Errorf("hook registered as %v", h)
		}
		if doc := read("docs/engine/intro.md"); doc["content"] != "# Intro\n\nHello.\n" || doc["source"] != "acme/engine" ||
			doc["source_url"] != "https://github.com/acme/engine/blob/HEAD/docs/intro.md" {
			t.Errorf("intro: %v", doc)
		}
		if doc := read("docs/engine/guide/setup.md"); doc["content"] != "# Setup\n" {
			t.Errorf("nested page: %v", doc["content"])
		}
		if doc := read("docs/engine/board.excalidraw"); doc["content"] != `{"type":"excalidraw"}` {
			t.Errorf("drawing: %v", doc["content"])
		}
		var tr struct{ Entries []tree.Entry }
		_, raw = s.do("GET", "/api/workspaces/"+ws+"/tree", alice, nil)
		_ = json.Unmarshal(raw, &tr)
		paths := []string{}
		for _, e := range tr.Entries {
			if !e.Dir && strings.HasPrefix(e.Path, "docs/engine/") {
				paths = append(paths, e.Path)
			}
		}
		if want := "[docs/engine/board.excalidraw docs/engine/guide/diagram.md docs/engine/guide/setup.md docs/engine/intro.md]"; fmt.Sprint(paths) != want {
			t.Errorf("synced %v, want %s", paths, want)
		}
		if n := s.count("events", "workspace = '"+ws+"' && kind = 'doc-changed'"); n != 2 {
			t.Errorf("%d events, want two: my page, then one for the sync", n)
		}
		_, raw = s.do("GET", base+"/repos", alice, nil)
		_ = json.Unmarshal(raw, &list)
		if list[0]["linked"] != true {
			t.Errorf("the linked repository is not marked: %v", list[0])
		}
	})

	t.Run("the synced folder is read-only, through both doors", func(t *testing.T) {
		doc := read("docs/engine/intro.md")
		c, raw := s.do("PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/engine/intro.md", "base": doc["hash"], "content": "edited"})
		if c != 400 || !strings.Contains(string(raw), "This page comes from GitHub (acme/engine); change it there.") {
			t.Errorf("edit: %d %s", c, raw)
		}
		if c := s.code("PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/Engine/new.md", "base": tree.Hash(""), "content": "x"}); c != 400 {
			t.Errorf("a new page in the folder: %d", c)
		}
		if c := s.code("DELETE", "/api/workspaces/"+ws+"/document?path=docs/engine/intro.md", alice, nil); c != 400 {
			t.Errorf("delete: %d", c)
		}
		if c := s.code("POST", "/api/workspaces/"+ws+"/document/move", alice,
			map[string]any{"from": "docs/engine/intro.md", "to": "docs/intro.md"}); c != 400 {
			t.Errorf("rename out: %d", c)
		}
		if c := s.code("POST", "/api/workspaces/"+ws+"/document/move", alice,
			map[string]any{"from": "docs/mine.md", "to": "docs/engine/mine.md"}); c != 400 {
			t.Errorf("rename in: %d", c)
		}
		text := s.toolText(alice, "document_replace", map[string]any{
			"project": "alpha", "path": "docs/engine/intro.md", "base": doc["hash"], "content": "edited",
		})
		if !strings.Contains(text, "comes from GitHub (acme/engine)") {
			t.Errorf("MCP replace: %s", text)
		}
		text = s.toolText(alice, "document_delete", map[string]any{"project": "alpha", "path": "docs/engine/intro.md"})
		if !strings.Contains(text, "comes from GitHub (acme/engine)") {
			t.Errorf("MCP delete: %s", text)
		}
		if read("docs/engine/intro.md")["content"] != "# Intro\n\nHello.\n" {
			t.Error("the page changed")
		}
	})

	files := func(prefix string) []string {
		t.Helper()
		var tr struct{ Entries []tree.Entry }
		_, raw := s.do("GET", "/api/workspaces/"+ws+"/tree", alice, nil)
		_ = json.Unmarshal(raw, &tr)
		out := []string{}
		for _, e := range tr.Entries {
			if !e.Dir && strings.HasPrefix(e.Path, prefix) {
				out = append(out, e.Path)
			}
		}
		sort.Strings(out)
		return out
	}

	t.Run("images under docs/ are mirrored into assets/ and the pages find them", func(t *testing.T) {
		if got := fmt.Sprint(files("assets/")); got != "[assets/github/engine/img/arch.png assets/github/engine/logo.png]" {
			t.Errorf("mirrored %s", got)
		}
		doc := read("docs/engine/guide/diagram.md")
		if !strings.HasPrefix(doc["content"].(string), "# Diagram\n\n![arch](../img/arch.png)") {
			t.Errorf("the page was rewritten: %q", doc["content"])
		}
		html := doc["html"].(string)
		served := `src="/api/workspaces/` + ws + `/file?path=assets/github/engine/img/arch.png"`
		if n := strings.Count(html, served); n != 2 {
			t.Errorf("%d links to the mirror, want 2 (relative and from the root): %s", n, html)
		}
		if !strings.Contains(html, `src="https://x.test/a.png"`) || !strings.Contains(html, `src="missing.png"`) {
			t.Errorf("a link that is not a mirrored image changed: %s", html)
		}
		c, raw := s.do("GET", "/api/workspaces/"+ws+"/file?path=assets/github/engine/img/arch.png", alice, nil)
		if c != 200 || string(raw) != "PNG-ARCH" {
			t.Errorf("serving the image: %d %q", c, raw)
		}
	})

	t.Run("while a repository syncs, the whole wiki is changed on GitHub", func(t *testing.T) {
		const whole = "This project's wiki comes from GitHub (acme/engine); change it with a commit there."
		mine := read("docs/mine.md")
		if fmt.Sprint(mine["wiki_from"]) != "[acme/engine]" || mine["source"] != nil {
			t.Errorf("a page of our own: %v %v", mine["wiki_from"], mine["source"])
		}
		c, raw := s.do("PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/mine.md", "base": mine["hash"], "content": "edited"})
		if c != 400 || !strings.Contains(string(raw), whole) {
			t.Errorf("edit a page of our own: %d %s", c, raw)
		}
		if c := s.code("PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/notes/new.md", "base": tree.Hash(""), "content": "x"}); c != 400 {
			t.Errorf("a new page outside the folder: %d", c)
		}
		if c := s.code("POST", "/api/workspaces/"+ws+"/document/move", alice,
			map[string]any{"from": "docs/mine.md", "to": "docs/ours.md"}); c != 400 {
			t.Errorf("rename: %d", c)
		}
		if c := s.code("DELETE", "/api/workspaces/"+ws+"/document?path=docs/mine.md", alice, nil); c != 400 {
			t.Errorf("delete: %d", c)
		}
		if text := s.toolText(alice, "document_replace", map[string]any{
			"project": "alpha", "path": "docs/mine.md", "base": mine["hash"], "content": "edited",
		}); !strings.Contains(text, "wiki comes from GitHub (acme/engine)") {
			t.Errorf("MCP replace: %s", text)
		}
		if read("docs/mine.md")["content"] != "# Mine\n" {
			t.Error("the page changed")
		}
		// The README and a thread's document are not the wiki.
		readme := read("README.md")
		s.obj(200, "PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "README.md", "base": readme["hash"], "content": "# Alpha\n\nOurs.\n"})
		if p, _ := s.obj(200, "GET", "/api/collections/threads/records/"+thread, alice, nil)["doc_path"].(string); p == "" {
			t.Error("the thread has no document path")
		} else {
			if d := read(p); d["wiki_from"] != nil {
				t.Errorf("a thread's document says where the wiki comes from: %v", d["wiki_from"])
			}
		}
	})

	secret := func() string {
		hooks, _, _ := gh.snapshot()
		return hooks[77]["config"].(map[string]any)["secret"].(string)
	}()
	push := func(body string, sign bool) (int, map[string]any) {
		t.Helper()
		headers := []string{"X-GitHub-Event", "push"}
		if sign {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write([]byte(body))
			headers = append(headers, "X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
		c, raw := s.do("POST", "/api/hooks/github/"+repoID, "", []byte(body), headers...)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return c, out
	}
	const toMain = `{"ref":"refs/heads/main","repository":{"default_branch":"main"},"commits":[]}`

	t.Run("pushes sync only the default branch, only what changed, signed", func(t *testing.T) {
		gh.set("acme/engine", "docs/intro.md", "# Intro\n\nChanged.\n")
		gh.set("acme/engine", "docs/new.md", "# New\n")
		gh.set("acme/engine", "docs/guide/setup.md", "")
		gh.set("acme/engine", "docs/logo.png", "")
		_, _, blobs := gh.snapshot()

		if c, _ := push(toMain, false); c != 401 {
			t.Errorf("an unsigned push answered %d", c)
		}
		if c, out := push(`{"ref":"refs/heads/feature","repository":{"default_branch":"main"},"commits":[]}`, true); c != 200 || out["wiki"] != false {
			t.Errorf("a feature branch push: %d %v", c, out)
		}
		if read("docs/engine/intro.md")["content"] != "# Intro\n\nHello.\n" {
			t.Fatal("a push to another branch synced")
		}
		if c, out := push(toMain, true); c != 200 || out["wiki"] != true {
			t.Fatalf("a push to main: %d %v", c, out)
		}
		if got := read("docs/engine/intro.md")["content"]; got != "# Intro\n\nChanged.\n" {
			t.Errorf("changed page: %q", got)
		}
		if got := read("docs/engine/new.md")["content"]; got != "# New\n" {
			t.Errorf("added page: %q", got)
		}
		if got := read("docs/engine/guide/setup.md")["content"]; got != "" {
			t.Errorf("removed page still there: %q", got)
		}
		if got := fmt.Sprint(files("assets/github/engine/")); got != "[assets/github/engine/img/arch.png]" {
			t.Errorf("after the push the mirror holds %s", got)
		}
		if _, _, after := gh.snapshot(); after-blobs != 2 {
			t.Errorf("fetched %d blobs, want the 2 that changed", after-blobs)
		}
		if n := s.count("events", "workspace = '"+ws+"' && kind = 'doc-changed'"); n != 4 {
			t.Errorf("%d doc-changed events, want 4 (my page, sync, README, sync)", n)
		}
		// Delivered again, nothing changed: no commit, no event.
		push(toMain, true)
		if n := s.count("events", "workspace = '"+ws+"' && kind = 'doc-changed'"); n != 4 {
			t.Errorf("a push with nothing new recorded an event (%d)", n)
		}
	})

	t.Run("a sync warms nothing and is no thread's pulse", func(t *testing.T) {
		if got := heat(); got != warmBefore {
			t.Errorf("the thread's evidence moved: %s, was %s", got, warmBefore)
		}
	})

	t.Run("BW-n in a push still leaves evidence", func(t *testing.T) {
		body := fmt.Sprintf(`{"ref":"refs/heads/main","repository":{"default_branch":"main","html_url":"https://github.com/acme/engine"},`+
			`"commits":[{"id":"abcdef1234","message":"fix BW-%d","url":"https://github.com/acme/engine/commit/abcdef1"}]}`, seq)
		if c, out := push(body, true); c != 200 || out["threads"] != float64(1) {
			t.Errorf("push with BW-%d: %d %v", seq, c, out)
		}
		if n := s.count("thread_links", "thread = '"+thread+"'"); n != 1 {
			t.Errorf("%d links, want 1", n)
		}
	})

	t.Run("a failed sync is retried", func(t *testing.T) {
		gh.mu.Lock()
		gh.failing = true
		gh.mu.Unlock()
		gh.set("acme/engine", "docs/later.md", "# Later\n")
		push(toMain, true)
		row := s.obj(200, "GET", "/api/collections/workspace_repos/records/"+repoID, alice, nil)
		if row["wiki_pending"] != true || row["wiki_attempts"] != float64(1) || row["wiki_error"] == "" {
			t.Errorf("after a failure: %v", row)
		}
		gh.mu.Lock()
		gh.failing = false
		gh.mu.Unlock()
		if n := bubble.RetryWikiSyncs(s.app, s.tree, time.Now()); n != 0 {
			t.Errorf("retried %d before its backoff", n)
		}
		if n := bubble.RetryWikiSyncs(s.app, s.tree, time.Now().Add(time.Hour)); n != 1 {
			t.Errorf("retried %d, want 1", n)
		}
		if got := read("docs/engine/later.md")["content"]; got != "# Later\n" {
			t.Errorf("after the retry: %q", got)
		}
		row = s.obj(200, "GET", "/api/collections/workspace_repos/records/"+repoID, alice, nil)
		if row["wiki_pending"] != false || row["wiki_error"] != "" {
			t.Errorf("after the retry: %v", row)
		}
	})

	t.Run("the sync's state is not the records API's to write", func(t *testing.T) {
		s.obj(200, "PATCH", "/api/collections/workspace_repos/records/"+repoID, alice,
			map[string]any{"wiki_dir": "elsewhere", "gh_hook": 5, "name": "Engine"})
		row := s.obj(200, "GET", "/api/collections/workspace_repos/records/"+repoID, alice, nil)
		if row["wiki_dir"] != "engine" || row["gh_hook"] != float64(77) || row["name"] != "Engine" {
			t.Errorf("after a PATCH: %v", row)
		}
	})

	t.Run("a second repository of the same name gets owner-name", func(t *testing.T) {
		got := s.obj(200, "POST", base+"/repos", alice, map[string]any{"repo": "https://github.com/other/engine"})
		if got["wiki_dir"] != "other-engine" {
			t.Errorf("folder %v", got["wiki_dir"])
		}
		if read("docs/other-engine/a.md")["content"] != "# A\n" {
			t.Error("the second repository did not sync")
		}
		// Disconnecting: off GitHub, the pages stay and are editable.
		if c := s.code("DELETE", "/api/repos/"+got["id"].(string)+"/hook", alice, nil); c != 204 {
			t.Fatalf("disconnect: %d", c)
		}
		if _, deleted, _ := gh.snapshot(); fmt.Sprint(deleted) != fmt.Sprint([]int64{int64(got["gh_hook"].(float64))}) {
			t.Errorf("deleted hooks %v", deleted)
		}
		// It no longer comes from GitHub, but acme/engine still syncs the wiki.
		doc := read("docs/other-engine/a.md")
		if doc["source"] != nil || fmt.Sprint(doc["wiki_from"]) != "[acme/engine]" {
			t.Errorf("after disconnecting: %v %v", doc["source"], doc["wiki_from"])
		}
		if c := s.code("PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/other-engine/a.md", "base": doc["hash"], "content": "# Mine now\n"}); c != 400 {
			t.Errorf("written while acme/engine syncs: %d", c)
		}

		// Unlinking with purge takes its wiki folder too: one commit, one event.
		other := got["id"].(string)
		if c := s.code("DELETE", "/api/repos/"+other+"?purge=true", bob, nil); c != 403 {
			t.Errorf("a member unlinked: %d", c)
		}
		events := s.count("events", "workspace = '"+ws+"' && kind = 'doc-changed'")
		out := s.obj(200, "DELETE", "/api/repos/"+other+"?purge=true", alice, nil)
		if out["deleted"] != true || out["purged"] != "docs/other-engine/" || out["removed"] != float64(2) {
			t.Errorf("unlink with purge answered %v", out)
		}
		if left := append(files("docs/other-engine/"), files("assets/github/other-engine/")...); len(left) > 0 {
			t.Errorf("the purge left %v", left)
		}
		if n := s.count("events", "workspace = '"+ws+"' && kind = 'doc-changed'"); n != events+1 {
			t.Errorf("%d doc-changed events after the purge, want %d", n, events+1)
		}
		if read("docs/engine/intro.md")["source"] != "acme/engine" {
			t.Error("the purge touched another repository's folder")
		}
	})

	t.Run("unlinking deletes the hook and leaves the pages editable", func(t *testing.T) {
		if c := s.code("DELETE", "/api/collections/workspace_repos/records/"+repoID, bob, nil); c == 204 {
			t.Fatal("a member unlinked")
		}
		if c := s.code("DELETE", "/api/collections/workspace_repos/records/"+repoID, alice, nil); c != 204 {
			t.Fatalf("unlink: %d", c)
		}
		if _, deleted, _ := gh.snapshot(); len(deleted) != 2 || deleted[1] != 77 {
			t.Errorf("deleted hooks %v, want 77 last", deleted)
		}
		doc := read("docs/engine/intro.md")
		if doc["content"] != "# Intro\n\nChanged.\n" || doc["source"] != nil {
			t.Errorf("after unlinking: %v", doc)
		}
		s.obj(200, "PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/engine/intro.md", "base": doc["hash"], "content": "# Ours\n"})
		// Nothing syncs any more: the whole wiki is ours again.
		mine := read("docs/mine.md")
		if mine["wiki_from"] != nil {
			t.Errorf("still synced from %v", mine["wiki_from"])
		}
		s.obj(200, "PATCH", "/api/workspaces/"+ws+"/document", alice,
			map[string]any{"path": "docs/mine.md", "base": mine["hash"], "content": "# Mine, again\n"})
	})

	t.Run("clearing the token", func(t *testing.T) {
		if got := s.obj(200, "POST", base, alice, map[string]any{"clear": true}); got["connected"] != false {
			t.Errorf("cleared: %v", got)
		}
		if c := s.code("GET", base+"/repos", alice, nil); c != 400 {
			t.Errorf("listing without a token: %d", c)
		}
	})
}
