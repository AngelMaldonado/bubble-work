package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestShellSourceIsScoped(t *testing.T) {
	t.Setenv("BW_HOME", t.TempDir())
	now := time.Now()
	log := fmt.Sprintf("%d\t/work/repo\tgo test ./...\n%d\t/work/repo/sub\tgit commit -m x\n%d\t/other/place\tssh prod\n%d\t/work/repo\told command\n%d\t/work/repo\texport TOKEN=abc123\n",
		now.Unix(), now.Unix(), now.Unix(), now.Add(-48*time.Hour).Unix(), now.Unix())
	check(writeFile(homePath("state", "history.log"), []byte(log), 0o600))
	got := shellSource([]string{"/work/repo"}, now.Add(-time.Hour), now.Add(time.Minute))
	joined := strings.Join(got, "\n")
	if len(got) != 3 || !strings.Contains(joined, "repo/ $ go test") || !strings.Contains(joined, "repo/sub $ git commit") {
		t.Errorf("got %v", got)
	}
	if strings.Contains(joined, "ssh prod") || strings.Contains(joined, "old command") || strings.Contains(joined, "abc123") {
		t.Errorf("out of scope, too old or a secret leaked: %v", got)
	}
}

func TestSessionsAreScoped(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	repo := "/work/my.repo"
	now := time.Now().UTC()
	ts := now.Format(time.RFC3339Nano)
	old := now.Add(-72 * time.Hour).Format(time.RFC3339Nano)
	dir := filepath.Join(h, ".claude", "projects", "-work-my-repo")
	check(writeFile(filepath.Join(dir, "abcdef12-x.jsonl"), []byte(
		`{"type":"user","timestamp":"`+ts+`","message":{"content":"fix the login"}}`+"\n"+
			`{"type":"assistant","timestamp":"`+ts+`","message":{"content":[{"type":"text","text":"done, password=hunter2"}]}}`+"\n"+
			`{"type":"user","timestamp":"`+old+`","message":{"content":"yesterday"}}`+"\n"+
			`{"type":"user","isSidechain":true,"timestamp":"`+ts+`","message":{"content":"a subagent"}}`+"\n"), 0o600))
	got := strings.Join(claudeSessions(repo, now.Add(-time.Hour), now.Add(time.Minute)), "\n")
	if !strings.Contains(got, "user: fix the login") || !strings.Contains(got, "[redacted]") || strings.Contains(got, "hunter2") ||
		strings.Contains(got, "yesterday") || strings.Contains(got, "subagent") {
		t.Errorf("claude: %s", got)
	}
	cdir := filepath.Join(h, ".codex", "sessions", now.Local().Format("2006/01/02"))
	check(writeFile(filepath.Join(cdir, "in.jsonl"), []byte(
		`{"type":"session_meta","payload":{"cwd":"/work/my.repo/sub"}}`+"\n"+
			`{"type":"response_item","timestamp":"`+ts+`","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"add the tests"}]}}`+"\n"+
			`{"type":"response_item","timestamp":"`+ts+`","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"system stuff"}]}}`+"\n"), 0o600))
	check(writeFile(filepath.Join(cdir, "out.jsonl"), []byte(
		`{"type":"session_meta","payload":{"cwd":"/elsewhere"}}`+"\n"+
			`{"type":"response_item","timestamp":"`+ts+`","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"other work"}]}}`+"\n"), 0o600))
	cg := strings.Join(codexSessions(repo, now.Add(-time.Hour), now.Add(time.Minute)), "\n")
	if !strings.Contains(cg, "user: add the tests") || strings.Contains(cg, "system stuff") || strings.Contains(cg, "other work") {
		t.Errorf("codex: %s", cg)
	}
}

func TestScheduleFiles(t *testing.T) {
	p := plistFor("/h/.bubble/bin/bw", "/h/.bubble/logs/collect.log", "/usr/bin:/bin", 18, 30)
	for _, want := range []string{"<string>space.bubble.bw.collect</string>", "<key>Hour</key><integer>18</integer><key>Minute</key><integer>30</integer>", "<string>collect</string><string>now</string>"} {
		if !strings.Contains(p, want) {
			t.Errorf("plist lacks %s", want)
		}
	}
	svc, tim := unitsFor("/h/.bubble/bin/bw", "/usr/bin", 7, 5)
	if !strings.Contains(svc, "ExecStart=/h/.bubble/bin/bw collect now") || !strings.Contains(tim, "OnCalendar=*-*-* 07:05:00") {
		t.Errorf("units:\n%s\n%s", svc, tim)
	}
	auto := plistFor("/h/.bubble/bin/bw", "/h/.bubble/logs/collect.log", "/usr/bin:/bin", -1, 0)
	for _, want := range []string{"<string>collect</string><string>due</string>", "<key>StartInterval</key><integer>300</integer>", "<key>RunAtLoad</key><true/>"} {
		if !strings.Contains(auto, want) || strings.Contains(auto, "StartCalendarInterval") {
			t.Errorf("auto plist lacks %s:\n%s", want, auto)
		}
	}
	asvc, atim := unitsFor("/h/.bubble/bin/bw", "/usr/bin", -1, 0)
	if !strings.Contains(asvc, "ExecStart=/h/.bubble/bin/bw collect due") || !strings.Contains(atim, "OnUnitActiveSec=5min") || strings.Contains(atim, "OnCalendar") {
		t.Errorf("auto units:\n%s\n%s", asvc, atim)
	}
	for _, bad := range []string{"24:00", "7", "18:60", "x"} {
		if hhmm.MatchString(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestRepos(t *testing.T) {
	t.Setenv("BW_HOME", t.TempDir())
	repo := t.TempDir()
	check(os.Mkdir(filepath.Join(repo, ".git"), 0o755))
	s := &CollectState{Repos: []string{repo, "/does/not/exist"}}
	if got := s.repos(Config{CollectRepos: []string{repo}}); len(got) != 1 {
		t.Errorf("repos %v", got)
	}
}

// A collect reads today since the last one, or a past day whole; a day to
// come is refused.
func TestCollectWindow(t *testing.T) {
	loc := time.FixedZone("x", -6*3600)
	at := func(s string) time.Time { v, _ := time.ParseInLocation("2006-01-02 15:04", s, loc); return v }
	now := at("2026-12-04 09:00")
	since, until, today, err := collectWindow(at("2026-12-03 18:30"), now, "2026-12-03")
	if err != nil || today || !since.Equal(at("2026-12-03 18:30")) || !until.Equal(at("2026-12-04 00:00")) {
		t.Errorf("yesterday after its own collect: %v %v %v %v", since, until, today, err)
	}
	since, until, _, _ = collectWindow(at("2026-12-01 18:30"), now, "2026-12-03")
	if !since.Equal(at("2026-12-03 00:00")) || !until.Equal(at("2026-12-04 00:00")) {
		t.Errorf("a missed day, whole: %v %v", since, until)
	}
	since, until, today, _ = collectWindow(at("2026-12-04 00:00"), now, "2026-12-04")
	if !today || !since.Equal(at("2026-12-04 00:00")) || !until.Equal(now) {
		t.Errorf("today: %v %v %v", since, until, today)
	}
	if _, _, _, err := collectWindow(time.Time{}, now, "2026-12-05"); err == nil {
		t.Error("tomorrow was collected")
	}
}

// owed is what `collect due` would collect, and what status shows: never a
// day before auto was turned on, never one already tried here.
func TestOwed(t *testing.T) {
	ep := "https://bubble.example/mcp"
	st := CollectState{
		AutoSince: time.Date(2026, 12, 4, 15, 0, 0, 0, time.Local),
		Tried:     map[string][]string{ep: {"2026-12-05"}, "https://other.example/mcp": {"2026-12-07"}},
	}
	got := st.owed(ep, []string{"2026-12-03", "2026-12-04", "2026-12-05", "2026-12-07"})
	if want := []string{"2026-12-04", "2026-12-07"}; !slices.Equal(got, want) {
		t.Fatalf("owed = %v, want %v", got, want)
	}
	if got := (CollectState{}).owed(ep, []string{"2026-12-03"}); !slices.Equal(got, []string{"2026-12-03"}) {
		t.Fatalf("without auto_since, owed = %v", got)
	}
}

func TestCutsKeepUTF8(t *testing.T) {
	// "á" is two bytes: a byte cut at 1 would split it.
	if got := cutBytes("áé", 1); got != "" {
		t.Fatalf("cutBytes split a character: %q", got)
	}
	long := strings.Repeat("a", 399) + "ñandú 🎉 " + strings.Repeat("é", 500)
	for _, s := range []string{capText(long, 400), message("user", time.Now(), long), message("assistant", time.Now(), long)} {
		if !utf8.ValidString(s) {
			t.Fatalf("invalid UTF-8 after a cut: %q", s)
		}
	}
}

func TestOpenAIStrictSchema(t *testing.T) {
	in := json.RawMessage(`{"type":"object","additionalProperties":false,"required":["a"],"properties":{
		"a":{"type":"string"},
		"b":{"type":"string","enum":["","x"]},
		"c":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["d"],"properties":{
			"d":{"type":"string"},"e":{"type":"boolean"}}}}}}`)
	out, err := openAIStrict(in)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Required   []string                   `json:"required"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	check(json.Unmarshal(out, &s))
	if strings.Join(s.Required, ",") != "a,b,c" {
		t.Fatalf("every property required: %v", s.Required)
	}
	for k, want := range map[string]string{"a": `"string"`, "b": `["string","null"]`} {
		var p struct {
			Type json.RawMessage `json:"type"`
		}
		check(json.Unmarshal(s.Properties[k], &p))
		if string(p.Type) != want {
			t.Fatalf("%s type: %s, want %s", k, p.Type, want)
		}
	}
	if !strings.Contains(string(s.Properties["b"]), `"enum":["","x",null]`) {
		t.Fatalf("an optional enum takes null: %s", s.Properties["b"])
	}
	if !strings.Contains(string(s.Properties["c"]), `"required":["d","e"]`) {
		t.Fatalf("nested objects too: %s", s.Properties["c"])
	}

	got, err := dropNulls([]byte(`{"a":"x","b":null,"c":[{"d":"y","e":null}]}`))
	check(err)
	if string(got) != `{"a":"x","c":[{"d":"y"}]}` {
		t.Fatalf("nulls dropped: %s", got)
	}
}
