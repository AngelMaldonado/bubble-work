package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Asset is what a platform's binary is called in a release.
func Asset(goos, goarch string) string { return "bubble-" + goos + "-" + goarch }

// Download fetches a version's binary and leaves it in `dst`, only if its bytes
// are the ones the release says. Its errors reach the person updating, so they
// are translatable.
//
// What this checks is INTEGRITY, not provenance: `SHA256SUMS` travels in the
// same release as the binary, so whoever could publish a fake release would
// publish its sums too. It detects a half download, a proxy injecting garbage
// and a stale mirror — and does not detect a hostile release. Signing it is
// what would turn this into trust, and it is not done.
func Download(ctx context.Context, cl *http.Client, tag, goos, goarch, dst string) error {
	name := Asset(goos, goarch)
	sums, err := get(ctx, cl, url(tag, "SHA256SUMS"))
	if err != nil {
		return i18n.Errorf("could not read SHA256SUMS of %s: %v", tag, err)
	}
	want := sumFor(string(sums), name)
	if want == "" {
		return i18n.Errorf("%s does not publish %s: this platform has no binary in that version", tag, name)
	}

	res, err := do(ctx, cl, url(tag, name))
	if err != nil {
		return err
	}
	defer res.Body.Close()

	// To a temporary file and then rename: a half binary under the good name is
	// an instance that does not start.
	tmp := dst + ".partial"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), res.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(tmp)
		return i18n.Errorf("the bytes of %s are not the ones the release says (%s ≠ %s)", name, got[:12], want[:12])
	}
	return os.Rename(tmp, dst)
}

func url(tag, asset string) string {
	return "https://github.com/" + Repo + "/releases/download/" + tag + "/" + asset
}

func do(ctx context.Context, cl *http.Client, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	res, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, i18n.Errorf("%s answered %d", u, res.StatusCode)
	}
	return res, nil
}

func get(ctx context.Context, cl *http.Client, u string) ([]byte, error) {
	res, err := do(ctx, cl, u)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

// sumFor takes a file's sum out of a SHA256SUMS. The format is `sha256sum`'s:
// "<sum>  <name>", with two spaces.
func sumFor(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[1] == name {
			return f[0]
		}
	}
	return ""
}
