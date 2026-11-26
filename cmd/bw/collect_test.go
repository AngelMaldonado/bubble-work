package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShellSourceIsScoped(t *testing.T) {
	t.Setenv("BW_HOME", t.TempDir())
	now := time.Now()
	log := fmt.Sprintf("%d\t/work/repo\tgo test ./...\n%d\t/work/repo/sub\tgit commit -m x\n%d\t/other/place\tssh prod\n%d\t/work/repo\told command\n%d\t/work/repo\texport TOKEN=abc123\n",
		now.Unix(), now.Unix(), now.Unix(), now.Add(-48*time.Hour).Unix(), now.Unix())
	check(writeFile(homePath("state", "history.log"), []byte(log), 0o600))
	got := shellSource([]string{"/work/repo"}, now.Add(-time.Hour))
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
	got := strings.Join(claudeSessions(repo, now.Add(-time.Hour)), "\n")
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
	cg := strings.Join(codexSessions(repo, now.Add(-time.Hour)), "\n")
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
