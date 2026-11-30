package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

// The update notice, the way gh gives its own. The instance serves the bw
// built with it (`bw update`) and says which version it is in
// /bw/versions.json; bw's version is its own (cmd/bw/VERSION), apart from the
// server's. When the instance serves a later bw, say so: at most once a day,
// on stderr, after the command's own output. Only for a person at a terminal:
// never in CI, never into a pipe or an agent's context; BW_NO_UPDATE_NOTIFIER
// silences it.

const noticeEvery = 24 * time.Hour

// noticeState is the last check, in ~/.bubble/state/update-check.json.
type noticeState struct {
	CheckedAt time.Time `json:"checked_at"`
	Instance  string    `json:"instance"`
	Version   string    `json:"version,omitempty"`
}

// noticeWanted says whether this run may check: not for the commands that
// manage bw itself or feed a shell, not in CI, not silenced, only at a
// terminal, and only from a version (vX.Y.Z; anything else has nothing to compare).
func noticeWanted(cmd, current string, getenv func(string) string, tty bool) bool {
	switch cmd {
	case "update", "uninstall", "hook", "login", "logout":
		return false
	}
	for _, k := range []string{"BW_NO_UPDATE_NOTIFIER", "CI", "BUILD_NUMBER", "RUN_ID"} {
		if getenv(k) != "" {
			return false
		}
	}
	return tty && isRelease(current)
}

// noticeDue says whether the last check is old enough, or was of another instance.
func noticeDue(st noticeState, base string, now time.Time) bool {
	return st.Instance != base || now.Sub(st.CheckedAt) >= noticeEvery
}

// noticeText is what is printed, or nothing when this bw is current.
func noticeText(current, latest, host string) string {
	if !newerVersion(current, latest) {
		return ""
	}
	return fmt.Sprintf("\nA newer bw is available from %s: %s → %s\nUpdate with: bw update\n", host, current, latest)
}

// startNotice checks, beside the command, and returns what to run after it.
// The wait at the end is short and happens at most once a day; an instance
// that does not answer is not asked again until the next day either.
func startNotice(cmd string) func() {
	none := func() {}
	if !noticeWanted(cmd, version, os.Getenv, isTerminal(os.Stdout) && isTerminal(os.Stderr)) {
		return none
	}
	cur, err := loadLogins().current()
	if err != nil {
		return none
	}
	base := baseOf(cur.Endpoint)
	path := homePath("state", "update-check.json")
	var st noticeState
	_ = readJSON(path, &st)
	if !noticeDue(st, base, time.Now()) {
		return none
	}
	got := make(chan string, 1)
	go func() {
		v, _ := servedVersion(base, 2*time.Second)
		got <- v
	}()
	return func() {
		select {
		case v := <-got:
			_ = writeJSON(path, noticeState{CheckedAt: time.Now(), Instance: base, Version: v}, 0o600)
			if msg := noticeText(version, v, hostOf(cur.Endpoint)); msg != "" {
				fmt.Fprint(os.Stderr, msg)
			}
		case <-time.After(2500 * time.Millisecond):
		}
	}
}

// servedVersion is the bw an instance serves: /bw/versions.json, which needs
// no session. An instance without it (older than bw) serves no version.
func servedVersion(base string, timeout time.Duration) (string, error) {
	res, err := (&http.Client{Timeout: timeout}).Get(base + "/bw/versions.json")
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("%s/bw/versions.json answered %d", base, res.StatusCode)
	}
	var out struct {
		Version string `json:"bw"`
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	return out.Version, nil
}

// A version, vX.Y.Z, and only that: `git describe` output
// (v1.6.3-49-gabc1234-dirty) and "dev" are not versions.
var releaseTag = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

func isRelease(v string) bool { return releaseTag.MatchString(v) }

// newerVersion says whether latest is a later version than current. False at
// any doubt, like the server's own notice (internal/release.Newer): an update
// that does not exist, announced, teaches people to ignore the real one.
func newerVersion(current, latest string) bool {
	a, b := releaseTag.FindStringSubmatch(current), releaseTag.FindStringSubmatch(latest)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return y > x
		}
	}
	return false
}

// isTerminal: a character device, as a terminal is; a pipe or a file is not.
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
