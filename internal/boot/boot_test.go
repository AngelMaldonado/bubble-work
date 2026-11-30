package boot

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The table the launcher has to honour. It is why `Decide` is kept apart from
// the processes: what has to be asserted is this, not that os/exec works.
func TestDecide(t *testing.T) {
	cases := []struct {
		name               string
		cur, good, pending string
		healthy            bool
		code               int
		wantTag            string
		wantRollback       bool
	}{
		{"a requested update is applied",
			"v1.0.0", "v1.0.0", "v1.1.0", true, PendingExit, "v1.1.0", false},

		{"the new one did not answer: go back to the last good",
			"v1.1.0", "v1.0.0", "", false, 1, "v1.0.0", true},

		{"...no matter how it died",
			"v1.1.0", "v1.0.0", "", false, 0, "v1.0.0", true},

		{"no previous version to go back to: retry",
			"v1.0.0", "v1.0.0", "", false, 1, "v1.0.0", false},

		{"it was serving and crashed: relaunch the same one, not a failed update",
			"v1.1.0", "v1.1.0", "", true, 1, "v1.1.0", false},

		{"an update exit code with nothing pending does not invent a version",
			"v1.0.0", "v1.0.0", "", true, PendingExit, "v1.0.0", false},
	}
	for _, c := range cases {
		got := Decide(c.cur, c.good, c.pending, c.healthy, c.code)
		if got.Tag != c.wantTag || got.Rollback != c.wantRollback {
			t.Errorf("%s: Decide(%q,%q,%q,%v,%d) = {%q rollback:%v}, want {%q rollback:%v}",
				c.name, c.cur, c.good, c.pending, c.healthy, c.code,
				got.Tag, got.Rollback, c.wantTag, c.wantRollback)
		}
		if got.Why == "" {
			t.Errorf("%s: no explanation; an unexplained rollback is a mystery in the log", c.name)
		}
	}
}

func TestSeedYPunteros(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bubble-falso")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Store{Dir: filepath.Join(dir, "bin")}

	if err := s.Seed(exe, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if s.Current() != "v1.0.0" || s.LastGood() != "v1.0.0" {
		t.Fatalf("after seeding: current=%q last-good=%q", s.Current(), s.LastGood())
	}
	st, err := os.Stat(s.Binary("v1.0.0"))
	if err != nil {
		t.Fatalf("the binary was not installed: %v", err)
	}
	if st.Mode()&0o111 == 0 {
		t.Error("it has no execute permission, which is half of installing it")
	}

	// Seeding again does not overwrite what is there: an instance that already
	// updated must not go back to the image's version every time it restarts.
	if err := s.SetCurrent("v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(exe, "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(exe, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if s.Current() != "v1.1.0" {
		t.Errorf("seeding overwrote the version in force: %q", s.Current())
	}

	// A pointer to a binary that is no longer there is reinstalled instead of
	// leaving the instance unable to start.
	if err := os.Remove(s.Binary("v1.1.0")); err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(exe, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if s.Current() != "v1.0.0" {
		t.Errorf("with the binary missing it should be reinstalled, and current is %q", s.Current())
	}
}

func TestSeedAdoptaUnaImagenMasNueva(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bubble-falso")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Store{Dir: filepath.Join(dir, "bin")}
	if err := s.Seed(exe, "v1.1.0"); err != nil {
		t.Fatal(err)
	}

	if s.Adopts("v1.1.0") || s.Adopts("v1.0.0") || s.Adopts("dev") {
		t.Error("only a newer version is adopted")
	}
	if !s.Adopts("v1.2.0") {
		t.Error("a newer image should be adopted")
	}

	// Coolify changed the image: the new version becomes the one in force, and
	// the previous one stays the net.
	if err := s.Seed(exe, "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	if s.Current() != "v1.2.0" {
		t.Errorf("a newer image should be adopted, and current is %q", s.Current())
	}
	if s.LastGood() != "v1.1.0" {
		t.Errorf("adopting it must not mark it good before it answers: last-good=%q", s.LastGood())
	}
	if _, err := os.Stat(s.Binary("v1.2.0")); err != nil {
		t.Errorf("the image's binary was not installed: %v", err)
	}

	// An older image, or the same one, touches nothing.
	for _, tag := range []string{"v1.0.0", "v1.2.0", "dev"} {
		if err := s.Seed(exe, tag); err != nil {
			t.Fatal(err)
		}
		if s.Current() != "v1.2.0" {
			t.Errorf("seeding %s moved the version in force to %q", tag, s.Current())
		}
	}

	// The one that already failed is not retried when restarting with the same image.
	if err := s.SetCurrent("v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFailed("v1.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Seed(exe, "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	if s.Current() != "v1.1.0" {
		t.Errorf("retried a version that had already failed: current=%q", s.Current())
	}
	// ...but the next image is.
	if err := s.Seed(exe, "v1.3.0"); err != nil {
		t.Fatal(err)
	}
	if s.Current() != "v1.3.0" {
		t.Errorf("a failed one must not block the next: current=%q", s.Current())
	}
}

func TestSnapshot(t *testing.T) {
	data := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(data, "data.db"), []byte("base"), 0o644))
	must(os.MkdirAll(filepath.Join(data, "storage", "x"), 0o755))
	must(os.WriteFile(filepath.Join(data, "storage", "x", "a.png"), []byte("png"), 0o644))
	must(os.MkdirAll(filepath.Join(data, "backups"), 0o755))
	must(os.WriteFile(filepath.Join(data, "backups", "vieja.zip"), []byte("zip"), 0o644))

	must(Snapshot(data, "antes-de-v1.2.0.zip"))

	zr, err := zip.OpenReader(filepath.Join(data, "backups", "antes-de-v1.2.0.zip"))
	must(err)
	defer zr.Close()
	got := map[string]bool{}
	for _, f := range zr.File {
		got[f.Name] = true
	}
	if !got["data.db"] || !got["storage/x/a.png"] {
		t.Errorf("the backup lacks the database and the files: %v", got)
	}
	for name := range got {
		if strings.HasPrefix(name, "backups/") {
			t.Errorf("the backup included itself or earlier backups: %s", name)
		}
	}
}

func TestHealthURL(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:8090": "http://127.0.0.1:8090/api/version",
		// What the image brings. Listening "on all" is not an address that can
		// be called, and asking 0.0.0.0 fails silently — which here would mean
		// declaring dead a version that was alive.
		"0.0.0.0:8090": "http://127.0.0.1:8090/api/version",
		":8090":        "http://127.0.0.1:8090/api/version",
		"":             "http://127.0.0.1:8090/api/version",
	}
	for addr, want := range cases {
		if got := HealthURL(addr); got != want {
			t.Errorf("HealthURL(%q) = %q, want %q", addr, got, want)
		}
	}
}
