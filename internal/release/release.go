// Package release answers one question: is there a newer version than this one?
//
// The answer lives here and not in the browser for two reasons. An instance
// with twenty open tabs would ask GitHub twenty times, which limits by IP and
// would answer 403 just when somebody is looking. And the comparison belongs to
// the SERVER: it knows which binary is running, and the browser only knows what
// it was told.
package release

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Repo is where the binaries are published from. A constant and not a setting:
// an updater that points wherever it is told is an updater that can be told to
// point somewhere else.
const Repo = "AngelMaldonado/bubble-work"

// Semver of this series, and only that. `v1.0.0-12-gabc1234-dirty` — what
// `git describe` gives on a working machine — is NOT a published version, and
// comparing against it would produce a permanent update notice on the desk of
// whoever is writing the code.
var semver = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// Newer says whether `latest` is later than `current`.
//
// False at any doubt: if either is not a version of this series, there is
// nothing to compare. Announcing an update that does not exist teaches people to
// ignore the notice, and then the one that matters is not read either.
func Newer(current, latest string) bool {
	a, ok1 := parse(current)
	b, ok2 := parse(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return b[i] > a[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	m := semver.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Cache keeps GitHub's last answer for a while.
//
// `/api/version` is the container's health check: it answers on every start
// and every thirty seconds, and cannot depend on a call to the internet. So
// this NEVER blocks — it returns what it has and refreshes behind. An instance
// with no way out to the internet answers the same as one with it: its own
// version, and no notice.
type Cache struct {
	Every time.Duration
	HTTP  *http.Client

	mu      sync.Mutex
	tag     string
	checked time.Time
	asking  bool
}

// New makes a cache that asks at most every `every`.
func New(every time.Duration) *Cache {
	return &Cache{
		Every: every,
		HTTP:  &http.Client{Timeout: 10 * time.Second},
	}
}

// Latest returns the last known tag and when it was learnt. It never waits for
// the network: if what it has is old, it fires a query and answers with what
// there is — which the first time is nothing.
func (c *Cache) Latest() (tag string, checked time.Time) {
	c.mu.Lock()
	tag, checked = c.tag, c.checked
	stale := time.Since(c.checked) > c.Every
	if stale && !c.asking {
		c.asking = true
		go c.refresh()
	}
	c.mu.Unlock()
	return tag, checked
}

func (c *Cache) refresh() {
	tag, err := fetch(context.Background(), c.HTTP)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asking = false
	if err != nil {
		// The clock is touched anyway: an instance with no network must not
		// retry on every health request, which are two a minute.
		c.checked = time.Now()
		return
	}
	c.tag, c.checked = tag, time.Now()
}

func fetch(ctx context.Context, cl *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET",
		"https://api.github.com/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errStatus(res.StatusCode)
	}
	var out struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.Tag, nil
}

type errStatus int

func (e errStatus) Error() string { return "github answered " + strconv.Itoa(int(e)) }
