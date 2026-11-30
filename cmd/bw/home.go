package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Everything bw keeps lives under one folder, ~/.bubble (BW_HOME for tests):
// uninstalling is deleting it, plus the few entries `bw install` added
// elsewhere (install.go records each one).
//
//	~/.bubble/
//	  bin/bw            the binary (the installer puts it here)
//	  config.json       settings (checkout TTL)
//	  login.json        logins, 0600; BubbleBar reads it too
//	  checkouts/        thread copies: <host>/<project>/<seq>-<slug>.md and its folder
//	  state/            what bw remembers: checkouts, bases, what install changed
//	  skill/bubble/     the /bubble skill, linked into each agent's skills folder
func home() string {
	if h := os.Getenv("BW_HOME"); h != "" {
		return h
	}
	u, err := os.UserHomeDir()
	if err != nil {
		fatal(1, "no home folder: %v", err)
	}
	return filepath.Join(u, ".bubble")
}

func homePath(parts ...string) string { return filepath.Join(append([]string{home()}, parts...)...) }

// Config is ~/.bubble/config.json.
type Config struct {
	// Days a checkout without local changes is kept after it was last used.
	CheckoutTTLDays int `json:"checkout_ttl_days"`
	// Repositories the collect reads besides those bw learnt from checkouts.
	CollectRepos []string `json:"collect_repos,omitempty"`
	// The AI CLIs that may draft the Report, in order of preference.
	AI []string `json:"ai,omitempty"`
}

func loadConfig() Config {
	c := Config{CheckoutTTLDays: 7}
	_ = readJSON(homePath("config.json"), &c)
	if c.CheckoutTTLDays < 1 {
		c.CheckoutTTLDays = 7
	}
	if len(c.AI) == 0 {
		c.AI = []string{"claude", "codex"}
	}
	return c
}

func (c Config) ttl() time.Duration { return time.Duration(c.CheckoutTTLDays) * 24 * time.Hour }

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// writeJSON writes atomically (temp file, rename), with the given mode.
func writeJSON(path string, v any, mode os.FileMode) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(b, '\n'), mode)
}

func writeFile(path string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}
