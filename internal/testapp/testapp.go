// Package testapp holds what the Go tests share about a PocketBase app.
package testapp

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

// Close ends a test's app the way PocketBase's own test harness does: the
// terminate event first, which writes the logs still batched and stops the
// logger's ticker, and only then the reset. Resetting directly races the
// logger's background flush (it reads whether the app is bootstrapped while
// the reset clears it), which the race detector reports.
func Close(app core.App) error {
	event := new(core.TerminateEvent)
	event.App = app
	_ = app.OnTerminate().Trigger(event, func(e *core.TerminateEvent) error { return e.Next() })
	return app.ResetBootstrapState()
}

var (
	migratedOnce  sync.Once
	migratedFiles map[string][]byte
	migratedErr   error
)

// MigratedDir returns a fresh temporary PocketBase DataDir pre-populated with
// all registered core.AppMigrations already applied. The migrations run once
// per test binary into a closed snapshot held in memory, so every test gets an
// isolated SQLite database without paying full migration cost on every boot.
func MigratedDir(t testing.TB) string {
	t.Helper()
	migratedOnce.Do(func() {
		src, err := os.MkdirTemp("", "bubble-test-migrated-*")
		if err != nil {
			migratedErr = err
			return
		}
		defer os.RemoveAll(src)

		app := core.NewBaseApp(core.BaseAppConfig{DataDir: src})
		if err := app.Bootstrap(); err != nil {
			migratedErr = fmt.Errorf("bootstrap template app: %w", err)
			return
		}
		if _, err := core.NewMigrationsRunner(app, core.AppMigrations).Up(); err != nil {
			_ = Close(app)
			migratedErr = fmt.Errorf("migrate template app: %w", err)
			return
		}
		if err := Close(app); err != nil {
			migratedErr = fmt.Errorf("close template app: %w", err)
			return
		}

		entries, err := os.ReadDir(src)
		if err != nil {
			migratedErr = err
			return
		}
		snap := make(map[string][]byte, len(entries))
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			b, err := os.ReadFile(filepath.Join(src, e.Name()))
			if err != nil {
				migratedErr = err
				return
			}
			snap[e.Name()] = b
		}
		migratedFiles = snap
	})
	if migratedErr != nil {
		t.Fatal(migratedErr)
	}

	dir := t.TempDir()
	for name, data := range migratedFiles {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
