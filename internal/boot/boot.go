// Package boot is the launcher that can undo an update.
//
// The binary that is installed — the image's, or the one a person put there —
// serves NOTHING: it resolves which version is in force, launches it as a child
// and watches it. If that version never answers, it goes back to the last one
// that did and relaunches it. The one undoing is never the one that was
// updated, which is the only way somebody is left to undo it.
//
//	<dir>/versions/v1.0.0    the binaries, one per version
//	<dir>/current            which version is being served
//	<dir>/last-good          the last one that really answered
//	<dir>/next               what the server left requested when updating
//	<dir>/failed             the last version that never answered
//
// The binaries live in the DATA DIRECTORY and not in the image on purpose. In
// the image, a `docker compose up` would erase them and the instance would
// "go back" to the image's version with nobody understanding why. The volume is
// the state; the image is only the launcher.
//
// Except when the image brings a NEWER version than the one in force: then it
// is an update arriving by the other road — an orchestrator changing the image,
// like Coolify — and it is adopted like the button's, with the one in force as
// the net. An older image never overwrites anything: whoever updated with the
// button does not go back because somebody restarted the container.
package boot

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/release"
)

const (
	// PendingExit is how the server asks to be relaunched with another version:
	// it exits with this code and the launcher reads `next`. An exit code and
	// not a signal or a socket, because it is the only thing a child can tell
	// its parent without inventing a channel.
	PendingExit = 75 // EX_TEMPFAIL

	// ChildEnv marks the child. Without it, the server would launch itself again
	// and the recursion would only show when processes ran out.
	ChildEnv = "BUBBLE_CHILD"

	current  = "current"
	lastGood = "last-good"
	next     = "next"
	failed   = "failed"
	versions = "versions"
)

// Store is the directory where the versions and the pointers live.
type Store struct{ Dir string }

// Dir returns where to keep the binaries: `BUBBLE_BIN_DIR`, or `bin/` next to
// the data directory — which is the place already backed up.
func Dir(data string) string {
	if d := os.Getenv("BUBBLE_BIN_DIR"); d != "" {
		return d
	}
	if data == "" {
		data = "pb_data"
	}
	return filepath.Join(filepath.Dir(data), "bin")
}

func (s Store) path(name string) string  { return filepath.Join(s.Dir, name) }
func (s Store) Binary(tag string) string { return filepath.Join(s.Dir, versions, tag) }

func (s Store) read(name string) string {
	b, err := os.ReadFile(s.path(name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// write leaves a pointer in one piece, ATOMICALLY: written beside and renamed.
// A half-written `current` is an instance that does not start, and that is the
// one failure this package cannot recover from.
func (s Store) write(name, tag string) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp := s.path(name + ".tmp")
	if err := os.WriteFile(tmp, []byte(tag+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

func (s Store) Current() string  { return s.read(current) }
func (s Store) LastGood() string { return s.read(lastGood) }
func (s Store) Next() string     { return s.read(next) }

func (s Store) SetCurrent(tag string) error  { return s.write(current, tag) }
func (s Store) SetLastGood(tag string) error { return s.write(lastGood, tag) }
func (s Store) SetNext(tag string) error     { return s.write(next, tag) }
func (s Store) ClearNext() error             { return os.Remove(s.path(next)) }
func (s Store) Failed() string               { return s.read(failed) }
func (s Store) SetFailed(tag string) error   { return s.write(failed, tag) }

// Seed installs the version this binary brings, if there was none or if the
// one it brings is newer than the one in force.
//
// It is what makes a new instance start without downloading anything: the
// first version in force is, literally, a copy of the executable the image
// carries.
//
// With a version in force, only a NEWER one replaces it, and without touching
// `last-good`: if the image's does not answer, the launcher goes back to the
// one that served. And one that already failed is not retried on every
// container restart — each attempt is a minute without service —; the next
// image, or the button, does retry.
func (s Store) Seed(exe, tag string) error {
	if tag == "" {
		return i18n.Errorf("a binary without a version cannot be installed: there would be no way to name it")
	}
	if cur := s.Current(); cur != "" {
		if _, err := os.Stat(s.Binary(cur)); err == nil {
			if !s.Adopts(tag) {
				return nil
			}
			if err := s.Install(exe, tag); err != nil {
				return err
			}
			return s.SetCurrent(tag)
		}
		// The pointer points at something that is not there. It happens if
		// someone cleaned the volume by hand; it is reinstalled instead of dying.
	}
	if err := s.Install(exe, tag); err != nil {
		return err
	}
	if err := s.SetCurrent(tag); err != nil {
		return err
	}
	return s.SetLastGood(tag)
}

// Adopts says whether seeding `tag` would replace a working version in force:
// it is newer and not the one that already failed. The launcher asks BEFORE
// seeding, to copy the database while nobody is writing it.
func (s Store) Adopts(tag string) bool {
	cur := s.Current()
	if cur == "" {
		return false
	}
	if _, err := os.Stat(s.Binary(cur)); err != nil {
		return false
	}
	return release.Newer(cur, tag) && s.Failed() != tag
}

// Snapshot copies the data directory into `<data>/backups/<name>`, shaped like
// a PocketBase backup — a zip of the directory without `backups/` — so it can
// be restored from the dashboard like any other.
//
// It is the copy `POST /api/update` makes with the server alive, made here
// cold: it is called before launching the child, so SQLite is not half
// written.
func Snapshot(data, name string) error {
	dir := filepath.Join(data, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, name+".partial")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	walk := filepath.WalkDir(data, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(data, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "backups" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
	if err := errors.Join(walk, zw.Close(), f.Close()); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

// Install copies a binary to its place under its name. Copy and rename, never
// write over the one that is running.
func (s Store) Install(src, tag string) error {
	if err := os.MkdirAll(filepath.Join(s.Dir, versions), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := s.Binary(tag) + ".partial"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.Binary(tag))
}

// Decision is what to do when the child ends.
type Decision struct {
	Tag      string // the version to launch now
	Rollback bool   // ...because the previous one did not work
	Why      string // for the log, which is where a rollback is understood
}

// Decide answers the launcher's only question: the child left, now what?
//
// Kept apart from the processes so it can be tested: what has to be asserted
// is this table, not that os/exec works.
func Decide(cur, good, pending string, healthy bool, code int) Decision {
	switch {
	case code == PendingExit && pending != "":
		return Decision{Tag: pending, Why: "actualizando a " + pending}

	case !healthy && good != "" && good != cur:
		// It never answered. The case all of this exists for.
		return Decision{Tag: good, Rollback: true,
			Why: fmt.Sprintf("%s no llegó a contestar; volviendo a %s", cur, good)}

	case !healthy:
		// Nowhere to go back to: the failing one is the only one. It is retried,
		// because the cause may be outside — a full disk, a busy port — and
		// giving up would leave the instance dead without having looked.
		return Decision{Tag: cur, Why: "no llegó a contestar y no hay versión anterior; reintentando"}

	default:
		// It served and died. The same one is relaunched: that is a service, not
		// a failed update.
		return Decision{Tag: cur, Why: "se detuvo; relanzando"}
	}
}
