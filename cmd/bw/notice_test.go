package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		cur, latest string
		want        bool
	}{
		{"v1.6.3", "v2.0.0", true},
		{"v1.9.9", "v1.10.0", true},
		{"v2.0.0", "v2.0.0", false},
		{"v2.0.1", "v2.0.0", false},
		{"dev", "v2.0.0", false},
		{"v2.0.0", "v1.6.3-49-gaeebe625-dirty", false},
		{"v1.6.3-49-gaeebe625", "v2.0.0", false},
		{"v2.0.0", "", false},
	} {
		if got := newerVersion(c.cur, c.latest); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.cur, c.latest, got, c.want)
		}
	}
}

func TestNoticeWanted(t *testing.T) {
	env := func(set map[string]string) func(string) string { return func(k string) string { return set[k] } }
	none := env(nil)
	if !noticeWanted("status", "v1.6.3", none, true) {
		t.Error("a release at a terminal is told")
	}
	if noticeWanted("status", "v1.6.3", none, false) {
		t.Error("a pipe (an agent, a script) is never told")
	}
	if noticeWanted("status", "dev", none, true) {
		t.Error("a dev build has nothing to compare")
	}
	for _, k := range []string{"BW_NO_UPDATE_NOTIFIER", "CI", "BUILD_NUMBER", "RUN_ID"} {
		if noticeWanted("status", "v1.6.3", env(map[string]string{k: "1"}), true) {
			t.Errorf("%s silences it", k)
		}
	}
	for _, cmd := range []string{"update", "uninstall", "hook", "login", "logout"} {
		if noticeWanted(cmd, "v1.6.3", none, true) {
			t.Errorf("bw %s does not check", cmd)
		}
	}
}

func TestNoticeOncePerDayPerInstance(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	st := noticeState{CheckedAt: now.Add(-23 * time.Hour), Instance: "https://a.example"}
	if noticeDue(st, "https://a.example", now) {
		t.Error("checked less than a day ago: not again")
	}
	if !noticeDue(st, "https://b.example", now) {
		t.Error("another instance is checked")
	}
	st.CheckedAt = now.Add(-25 * time.Hour)
	if !noticeDue(st, "https://a.example", now) {
		t.Error("a day later, checked again")
	}
	if !noticeDue(noticeState{}, "https://a.example", now) {
		t.Error("never checked: checked")
	}
}

func TestNoticeText(t *testing.T) {
	want := "\nA newer bw is available from bubble.example: v1.6.3 → v2.0.0\nUpdate with: bw update\n"
	if got := noticeText("v1.6.3", "v2.0.0", "bubble.example"); got != want {
		t.Errorf("got %q", got)
	}
	if got := noticeText("v2.0.0", "v2.0.0", "bubble.example"); got != "" {
		t.Errorf("current: says nothing, got %q", got)
	}
}

func TestServedVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bw/versions.json" {
			http.NotFound(w, r)
			return
		}
		// bw's own version, not the server's (which this file does not carry).
		w.Write([]byte(`{"bw":"v1.1.0","bubblebar":"v1.0.0"}`))
	}))
	defer srv.Close()
	v, err := servedVersion(srv.URL, time.Second)
	if err != nil || v != "v1.1.0" {
		t.Fatalf("got %q, %v", v, err)
	}
	if _, err := servedVersion(srv.URL+"/nowhere", time.Second); err == nil {
		t.Error("an instance that serves no versions.json (older than bw) is an error, not a version")
	}
}
