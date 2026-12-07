package bubble

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The GitHub REST API, as much of it as the wiki sync and the repository
// picker need, with a project's token. Nothing else in Bubble Work speaks to
// GitHub: the webhooks come the other way (forge.go).

// GitHubAPI is where the GitHub REST API lives. A variable so tests point it
// at a fake; nothing in production changes it.
var GitHubAPI = "https://api.github.com"

var ghHTTP = &http.Client{Timeout: 20 * time.Second}

// ghError is GitHub answering with something other than success.
type ghError struct {
	Status  int
	Message string
}

func (e *ghError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("GitHub answered %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("GitHub answered %d", e.Status)
}

func ghStatus(err error) int {
	if e, ok := err.(*ghError); ok {
		return e.Status
	}
	return 0
}

// ghDo sends one request with the token and decodes the answer into out (when
// not nil).
func ghDo(token, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, strings.TrimRight(GitHubAPI, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "bubble-work")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := ghHTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		// A 422 says only "Validation Failed"; the reason is in `errors`
		// (a URL GitHub cannot reach, a hook that already exists).
		var msg struct {
			Message string `json:"message"`
			Errors  []struct {
				Message string `json:"message"`
				Field   string `json:"field"`
				Code    string `json:"code"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(raw, &msg)
		text := msg.Message
		var why []string
		for _, e := range msg.Errors {
			switch {
			case e.Message != "":
				why = append(why, e.Message)
			case e.Field != "" || e.Code != "":
				why = append(why, strings.TrimSpace(e.Field+" "+e.Code))
			}
		}
		if len(why) > 0 {
			text += " (" + strings.Join(why, "; ") + ")"
		}
		return &ghError{Status: res.StatusCode, Message: text}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// ghFullName is `owner/repo` from a repository's URL on github.com, or "".
func ghFullName(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Host)
	if host != "github.com" && host != "www.github.com" {
		return ""
	}
	parts := strings.Split(strings.Trim(strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git"), "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

func ghUser(token string) (string, error) {
	var u struct {
		Login string `json:"login"`
	}
	if err := ghDo(token, "GET", "/user", nil, &u); err != nil {
		return "", err
	}
	return u.Login, nil
}

// GitHubRepo is a repository the token can see, as the picker shows it.
type GitHubRepo struct {
	FullName      string `json:"full_name"`
	Name          string `json:"name"`
	HTMLURL       string `json:"html_url"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
	Description   string `json:"description,omitempty"`
	// Whether the token's owner may add a webhook to it.
	Admin bool `json:"admin"`
	// Already linked to this project.
	Linked bool `json:"linked"`
}

type ghRepoJSON struct {
	FullName      string `json:"full_name"`
	Name          string `json:"name"`
	HTMLURL       string `json:"html_url"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
	Description   string `json:"description"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
	Permissions struct {
		Admin bool `json:"admin"`
	} `json:"permissions"`
}

func (r ghRepoJSON) view() GitHubRepo {
	return GitHubRepo{FullName: r.FullName, Name: r.Name, HTMLURL: r.HTMLURL, Private: r.Private,
		DefaultBranch: r.DefaultBranch, Description: r.Description, Admin: r.Permissions.Admin}
}

func ghRepos(token string) ([]GitHubRepo, error) {
	var rows []ghRepoJSON
	if err := ghDo(token, "GET", "/user/repos?per_page=100&sort=pushed", nil, &rows); err != nil {
		return nil, err
	}
	out := make([]GitHubRepo, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.view())
	}
	return out, nil
}

func ghRepo(token, full string) (ghRepoJSON, error) {
	var r ghRepoJSON
	err := ghDo(token, "GET", "/repos/"+full, nil, &r)
	return r, err
}

// ghEvents is what a webhook asks GitHub for: the same set the manual flow
// asks a person to tick.
var ghEvents = []string{"push", "pull_request", "pull_request_review", "deployment_status"}

func ghCreateHook(token, full, target, secret string) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	err := ghDo(token, "POST", "/repos/"+full+"/hooks", map[string]any{
		"name": "web", "active": true, "events": ghEvents,
		"config": map[string]any{"url": target, "content_type": "json", "secret": secret, "insecure_ssl": "0"},
	}, &out)
	return out.ID, err
}

// ghDeleteHook removes a webhook; one that is already gone is not an error.
func ghDeleteHook(token, full string, id int64) error {
	err := ghDo(token, "DELETE", fmt.Sprintf("/repos/%s/hooks/%d", full, id), nil, nil)
	if ghStatus(err) == http.StatusNotFound {
		return nil
	}
	return err
}

// ghHead is the commit a branch points at, and that commit's tree.
func ghHead(token, full, branch string) (sha, tree string, err error) {
	var c struct {
		SHA    string `json:"sha"`
		Commit struct {
			Tree struct {
				SHA string `json:"sha"`
			} `json:"tree"`
		} `json:"commit"`
	}
	if err := ghDo(token, "GET", "/repos/"+full+"/commits/"+url.PathEscape(branch), nil, &c); err != nil {
		return "", "", err
	}
	return c.SHA, c.Commit.Tree.SHA, nil
}

type ghTreeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}

func ghTree(token, full, sha string) ([]ghTreeEntry, bool, error) {
	var t struct {
		Tree      []ghTreeEntry `json:"tree"`
		Truncated bool          `json:"truncated"`
	}
	if err := ghDo(token, "GET", "/repos/"+full+"/git/trees/"+sha+"?recursive=1", nil, &t); err != nil {
		return nil, false, err
	}
	return t.Tree, t.Truncated, nil
}

func ghBlob(token, full, sha string) ([]byte, error) {
	var b struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := ghDo(token, "GET", "/repos/"+full+"/git/blobs/"+sha, nil, &b); err != nil {
		return nil, err
	}
	if b.Encoding != "base64" {
		return []byte(b.Content), nil
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(b.Content, "\n", ""))
}
