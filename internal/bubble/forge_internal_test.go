package bubble

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
)

func TestRefs(t *testing.T) {
	got := refs("fix BW-3 and bw-12; BW-3 again; notBW-4; BW-0; (BW-7)")
	if !slices.Equal(got, []int{3, 12, 7}) {
		t.Errorf("refs %v, want [3 12 7]", got)
	}
}

func TestValidSignature(t *testing.T) {
	body := []byte(`{"a":1}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !validSignature("s3cret", body, good) {
		t.Error("a correct signature was refused")
	}
	if validSignature("other", body, good) || validSignature("s3cret", body, "sha256=00") ||
		validSignature("", body, good) || validSignature("s3cret", body, "") {
		t.Error("a wrong or missing signature was accepted")
	}
}

func TestGithubFacts(t *testing.T) {
	cases := []struct {
		event, body string
		want        []Fact
	}{
		{"push", `{"ref":"refs/heads/bw-4-port","commits":[{"id":"abcdef123","message":"Port it\n\nBW-2","url":"https://g/c/abcdef1"}]}`,
			[]Fact{{Kind: FactCommitPushed, Text: "Port it\n\nBW-2\nbw-4-port", URL: "https://g/c/abcdef1", Title: "abcdef1 Port it"}}},
		{"pull_request", `{"action":"opened","pull_request":{"number":9,"title":"BW-5 engine","body":"","html_url":"https://g/pr/9","head":{"ref":"x"}}}`,
			[]Fact{{Kind: FactChangeOpened, Text: "BW-5 engine\n\nx", URL: "https://g/pr/9", Title: "PR #9 BW-5 engine"}}},
		{"pull_request", `{"action":"review_requested","pull_request":{"title":"BW-5","head":{"ref":"x"}}}`,
			[]Fact{{Kind: FactReviewAsked, Text: "BW-5\n\nx"}}},
		{"pull_request", `{"action":"closed","pull_request":{"number":9,"title":"BW-5","merged":true,"merge_commit_sha":"m1","html_url":"https://g/pr/9","head":{"ref":"x"}},"repository":{"html_url":"https://g"}}`,
			[]Fact{{Kind: FactChangeMerged, Text: "BW-5\n\nx", URL: "https://g/commit/m1", Title: "merged PR #9 BW-5"}}},
		{"pull_request", `{"action":"closed","pull_request":{"merged":false,"title":"BW-5"}}`, []Fact{}},
		{"pull_request_review", `{"action":"submitted","review":{"state":"changes_requested","html_url":"https://g/r/1"},"pull_request":{"title":"BW-5","head":{"ref":"x"}}}`,
			[]Fact{{Kind: FactReviewAnswered, Text: "BW-5\n\nx", ChangesRequested: true, URL: "https://g/r/1"}}},
		{"deployment_status", `{"deployment_status":{"state":"failure","log_url":"https://g/l","environment":"prod"}}`,
			[]Fact{{Kind: FactDeployFailed, URL: "https://g/l", Title: "deploy prod failure"}}},
	}
	for _, c := range cases {
		got, err := githubFacts(c.event, []byte(c.body))
		if err != nil {
			t.Fatalf("%s: %v", c.event, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %+v\nwant %+v", c.event, got, c.want)
		}
	}
}

// The guide drops a feature's blocks when it is off and never shows the marks.
// A mark for something that is no longer a switch (a lead's edited guide may
// still mark the sequence) always keeps its block.
func TestCutGuide(t *testing.T) {
	text := "a\n<!-- if:code -->\nrepos\n<!-- end -->\n<!-- if:fury -->\nfury\n<!-- end -->\n<!-- if:sequence -->\nseq\n<!-- end -->\nb"
	if got := CutGuide(text, map[string]bool{"code": true}); got != "a\nrepos\nseq\nb" {
		t.Errorf("got %q", got)
	}
	if got := CutGuide(text, map[string]bool{}); got != "a\nseq\nb" {
		t.Errorf("all switches off, got %q", got)
	}
	if got := CutGuide(text, nil); got != "a\nrepos\nfury\nseq\nb" {
		t.Errorf("nil keeps every block, got %q", got)
	}
}

func TestGitHubNames(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/acme/engine":      "acme/engine",
		"https://github.com/acme/engine.git":  "acme/engine",
		"https://www.github.com/acme/engine/": "acme/engine",
		"https://gitlab.com/acme/engine":      "",
		"https://github.com/acme":             "",
		"https://github.com/acme/engine/tree": "",
	} {
		if got := ghFullName(in); got != want {
			t.Errorf("ghFullName(%q) = %q, want %q", in, got, want)
		}
	}
	// git's own ids: the empty blob, and "hello\n".
	if got := gitBlobSHA(nil); got != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391" {
		t.Errorf("empty blob %s", got)
	}
	if got := gitBlobSHA([]byte("hello\n")); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("hello blob %s", got)
	}
	for p, want := range map[string]bool{
		"docs/a.md": true, "docs/x/y.MD": true, "docs/d.excalidraw": true,
		"docs/logo.png": false, "README.md": false, "docsy/a.md": false, "src/docs/a.md": false,
	} {
		if wikiFile(p) != want {
			t.Errorf("wikiFile(%q) = %v", p, !want)
		}
	}
}
