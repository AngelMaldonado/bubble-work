package bubble

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A 422 carries its reason in `errors`; the message says it, not only
// "Validation Failed".
func TestGitHubErrorReason(t *testing.T) {
	body := `{"message":"Validation Failed","errors":[{"resource":"Hook","code":"custom","message":"url is not supported because it isn't reachable over the public Internet (localhost)"},{"resource":"Hook","field":"config","code":"invalid"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	old := GitHubAPI
	GitHubAPI = srv.URL
	defer func() { GitHubAPI = old }()

	_, err := ghCreateHook("t", "o/r", "http://localhost:5173/api/hooks/github/x", "s")
	want := "GitHub answered 422: Validation Failed (url is not supported because it isn't reachable over the public Internet (localhost); config invalid)"
	if err == nil || err.Error() != want {
		t.Errorf("got %v\nwant %s", err, want)
	}
}
