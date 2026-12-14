package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOutline(t *testing.T) {
	doc := "# Title\n\n## Plan\n\n- [ ] one\n- [x] two\n* [X] three\n\n```\n- [ ] not a box\n# not a heading\n```\n\n## Logbook\n- [ ] four\n"
	outline, open, done, lines := outlineOf(doc)
	if !slices.Equal(outline, []string{"# Title", "## Plan", "## Logbook"}) {
		t.Errorf("outline %v", outline)
	}
	if !slices.Equal(open, []string{"one", "four"}) || done != 2 {
		t.Errorf("open %v, done %d", open, done)
	}
	if lines != 15 {
		t.Errorf("lines %d", lines)
	}
}

func TestEndpointOf(t *testing.T) {
	for in, want := range map[string]string{
		"bubble.example.com":               "https://bubble.example.com/mcp",
		"https://bubble.example.com/":      "https://bubble.example.com/mcp",
		"http://127.0.0.1:8090/mcp":        "http://127.0.0.1:8090/mcp",
		"https://bubble.example.com/x?y=1": "https://bubble.example.com/mcp",
	} {
		if got, err := endpointOf(in); err != nil || got != want {
			t.Errorf("endpointOf(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := endpointOf("ftp://x"); err == nil {
		t.Error("ftp accepted")
	}
}

func TestThreadRefs(t *testing.T) {
	if !threadID.MatchString("dcw5lmhcwds2lie") || threadID.MatchString("bubble-work#14") {
		t.Error("thread id pattern")
	}
	for _, ref := range []string{"bubble-work#14", "bubble-work/14"} {
		if m := threadRef.FindStringSubmatch(ref); m == nil || m[1] != "bubble-work" || m[2] != "14" {
			t.Errorf("%s: %v", ref, m)
		}
	}
}

func TestMerge3(t *testing.T) {
	base := "a\nb\nc\nd\ne\n"
	merged, clean, err := merge3("A\nb\nc\nd\ne\n", base, "a\nb\nc\nd\nE\n")
	if err != nil || !clean || merged != "A\nb\nc\nd\nE\n" {
		t.Errorf("non-overlapping: %q clean=%v err=%v", merged, clean, err)
	}
	merged, clean, err = merge3("a\nB1\nc\nd\ne\n", base, "a\nB2\nc\nd\ne\n")
	if err != nil || clean || !strings.Contains(merged, "<<<<<<< yours") || !strings.Contains(merged, ">>>>>>> server") {
		t.Errorf("overlapping: %q clean=%v err=%v", merged, clean, err)
	}
}

// readDoc rebuilds the exact content from document_read's text and checks it
// against the hash, with or without a final newline, and an empty document.
func TestReadDocExact(t *testing.T) {
	for _, content := range []string{"# T\n\nbody\n", "# T\n\nno newline", ""} {
		srv := fakeMCP(t, func(tool string, args map[string]any) (string, bool) {
			if content == "" {
				return "threads/1-t.md · hash " + hashOf("") + "\n(send that hash as `base` when writing)\n\n(empty — nothing has been written here yet)\n", false
			}
			lines := strings.Count(strings.TrimSuffix(content, "\n"), "\n") + 1
			body := strings.TrimSuffix(content, "\n")
			return "threads/1-t.md · hash " + hashOf(content) + " · " + strconv.Itoa(lines) + " lines\n(send that hash as `base` when writing)\n\n" + body + "\n", false
		})
		c := &Client{login: Login{Endpoint: srv.URL + "/mcp", Token: "bw_x"}, http: srv.Client()}
		d, err := readDoc(c, "abc", "")
		if err != nil || d.Content != content || d.Hash != hashOf(content) {
			t.Errorf("%q: got %q, %v", content, d.Content, err)
		}
	}
}

func TestPurgeKeepsChanges(t *testing.T) {
	t.Setenv("BW_HOME", t.TempDir())
	st := loadState()
	mk := func(id, ref string, used time.Time) *Checkout {
		co := &Checkout{Endpoint: "https://b.test/mcp", Thread: id, Ref: ref, Project: "p", DocPath: "threads/" + id + ".md",
			Files: map[string]Base{}, Used: used}
		check(writeFile(co.local(""), []byte("doc\n"), 0o644))
		co.setBase("", "doc\n", hashOf("doc\n"))
		st.Checkouts[id] = co
		return co
	}
	old := time.Now().Add(-10 * 24 * time.Hour)
	clean := mk("1-clean", "p#1", old)
	dirty := mk("2-dirty", "p#2", old)
	fresh := mk("3-fresh", "p#3", time.Now())
	check(os.WriteFile(dirty.local(""), []byte("doc\nmore\n"), 0o644))
	st.Bindings["/repo@main"] = "1-clean"
	removed, kept := purge(st, 7*24*time.Hour, time.Now())
	if !slices.Equal(removed, []string{"p#1"}) || !slices.Equal(kept, []string{"p#2"}) {
		t.Errorf("removed %v kept %v", removed, kept)
	}
	if exists(clean.local("")) || !exists(dirty.local("")) || !exists(fresh.local("")) {
		t.Error("the wrong files were removed")
	}
	if _, ok := st.Bindings["/repo@main"]; ok {
		t.Error("the binding of a removed checkout stayed")
	}
}

func TestNewPagesCount(t *testing.T) {
	t.Setenv("BW_HOME", t.TempDir())
	co := &Checkout{Endpoint: "https://b.test/mcp", Thread: "x", Project: "p", DocPath: "threads/14-x.md", Files: map[string]Base{}}
	check(writeFile(co.local(""), []byte("d\n"), 0o644))
	co.setBase("", "d\n", hashOf("d\n"))
	if len(co.changed()) != 0 {
		t.Fatal("an untouched checkout looks changed")
	}
	check(writeFile(filepath.Join(co.pagesDir(), "notes.md"), []byte("n\n"), 0o644))
	if got := co.changed(); !slices.Equal(got, []string{"notes.md"}) {
		t.Errorf("changed %v", got)
	}
}

func TestClaudeDirs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	check(os.WriteFile(path, []byte(`{"model":"opus","permissions":{"allow":["Bash(ls)"]}}`), 0o644))
	if added, err := editClaudeDirs(path, "/h/.bubble/checkouts", true); err != nil || !added {
		t.Fatalf("add: %v %v", added, err)
	}
	if added, _ := editClaudeDirs(path, "/h/.bubble/checkouts", true); added {
		t.Error("added twice")
	}
	var s map[string]any
	check(readJSON(path, &s))
	if s["model"] != "opus" || len(s["permissions"].(map[string]any)["additionalDirectories"].([]any)) != 1 {
		t.Errorf("after add: %v", s)
	}
	if removed, err := editClaudeDirs(path, "/h/.bubble/checkouts", false); err != nil || !removed {
		t.Fatalf("remove: %v %v", removed, err)
	}
	check(readJSON(path, &s))
	p := s["permissions"].(map[string]any)
	if _, ok := p["additionalDirectories"]; ok || p["allow"] == nil {
		t.Errorf("after remove: %v", s)
	}
}

// fakeMCP answers tools/call with what `answer` says.
func fakeMCP(t *testing.T, answer func(tool string, args map[string]any) (string, bool)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		text, isErr := answer(req.Params.Name, req.Params.Arguments)
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{
			"isError": isErr, "content": []map[string]any{{"type": "text", "text": text}}}})
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message\ndata: " + string(b) + "\n\n"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Uninstalling removes only what bw made: another program's files in the same
// folder, and the person's config.json, stay.
func TestRemoveOwnKeepsOthers(t *testing.T) {
	h := t.TempDir()
	for _, f := range []string{"bin/bw", "login.json", "state/checkouts.json", "skill/bubble/SKILL.md", "checkouts/x/1-a.md", "bubble.db", "config.json"} {
		check(writeFile(filepath.Join(h, f), []byte("x"), 0o600))
	}
	removeOwn(h)
	for _, gone := range []string{"bin", "login.json", "state", "skill", "checkouts"} {
		if exists(filepath.Join(h, gone)) {
			t.Errorf("%s stayed", gone)
		}
	}
	for _, kept := range []string{"bubble.db", "config.json"} {
		if !exists(filepath.Join(h, kept)) {
			t.Errorf("%s was removed", kept)
		}
	}
	h2 := t.TempDir()
	check(writeFile(filepath.Join(h2, "bin/bw"), []byte("x"), 0o700))
	removeOwn(h2)
	if exists(h2) {
		t.Error("an empty home stayed")
	}
}

// `bw new` takes --bubble anywhere after `new`, and the rest is the name.
func TestNewThreadArgs(t *testing.T) {
	in, ok := newThreadArgs([]string{"alpha", "Card", "--bubble", "Check out", "form"})
	if !ok || in["project"] != "alpha" || in["name"] != "Card form" || in["bubble"] != "Check out" {
		t.Errorf("with --bubble: %v %v", in, ok)
	}
	if in, ok := newThreadArgs([]string{"alpha", "Card", "form"}); !ok || in["bubble"] != nil {
		t.Errorf("without --bubble: %v %v", in, ok)
	}
	if _, ok := newThreadArgs([]string{"alpha", "Card", "--bubble"}); ok {
		t.Error("--bubble without a value is a usage error")
	}
}
