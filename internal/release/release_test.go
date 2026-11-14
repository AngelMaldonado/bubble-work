package release

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
		why             string
	}{
		{"v1.0.0", "v1.0.1", true, "a patch is newer"},
		{"v1.0.0", "v1.1.0", true, "so is a minor"},
		{"v1.9.0", "v2.0.0", true, "and a major"},
		{"v1.0.0", "v1.0.0", false, "the same one is not newer"},
		{"v1.2.0", "v1.1.9", false, "nor an older one"},
		{"v1.10.0", "v1.9.0", false, "ten is more than nine, not less"},

		// What prevents the permanent notice on the machine of whoever writes.
		{"v1.0.0-12-gabc1234-dirty", "v1.0.0", false, "a describe is not a version"},
		{"dev", "v1.0.0", false, "nor `dev`"},
		{"v1.0.0", "", false, "nor an empty answer from github"},
		{"v1.0.0", "v0-plane-as-record", false, "nor a named tag"},
	}
	for _, c := range cases {
		if got := Newer(c.current, c.latest); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v: %s", c.current, c.latest, got, c.want, c.why)
		}
	}
}

func TestSumFor(t *testing.T) {
	sums := "abc123  bubble-linux-amd64\ndef456  bubble-darwin-arm64\n"
	if got := sumFor(sums, "bubble-darwin-arm64"); got != "def456" {
		t.Errorf("sumFor = %q", got)
	}
	// A platform that release did not publish: it has to be possible to SAY so,
	// not download another architecture's binary and find out on restart.
	if got := sumFor(sums, "bubble-windows-amd64"); got != "" {
		t.Errorf("sumFor of something absent = %q, want empty", got)
	}
}

func TestAsset(t *testing.T) {
	if got := Asset("linux", "arm64"); got != "bubble-linux-arm64" {
		t.Errorf("Asset = %q", got)
	}
}
