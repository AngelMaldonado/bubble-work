package bubble

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/md"
)

// Ephemeral artifacts: what gets thought through BEFORE the work exists.
//
// The first kind is the grill — rounds of structured questions an agent asks and
// a person answers, here or in their terminal. The model is general (`kind`);
// a new kind adds entry types and a validator to `kinds`, not collections.
//
// None of it is evidence. It lives outside git and outside the board, warms
// nothing, and is deleted `tuning.artifact_days` after it last moved unless
// somebody pins it. What is worth keeping goes into a thread at hand-off.

// ---- the pure part: what an entry may say, and what the entries add up to ----

// Entry is one append-only line of an artifact.
type Entry struct {
	Seq    int            `json:"seq"`
	Type   string         `json:"type"`
	Data   map[string]any `json:"data"`
	Author string         `json:"author,omitempty"`
	Via    string         `json:"via,omitempty"`
	At     string         `json:"at,omitempty"`
	// HTML is the note's text rendered — for the web only (see withHTML).
	HTML string `json:"html,omitempty"`
}

// kind is what one class of artifact accepts.
type kind struct {
	// validate checks one new entry against what is already there (prior) and
	// what comes before it in the same batch.
	validate func(e Entry, prior []Entry) error
}

var kinds = map[string]kind{
	"grill":    {validate: validateGrill},
	"markdown": {validate: validateMarkdown},
}

// Question is a grill question with everything derived about it.
type Question struct {
	ID             string   `json:"id"`
	Round          int      `json:"round"`
	Title          string   `json:"title"`
	Body           string   `json:"body"`
	Choices        []string `json:"choices,omitempty"`
	Recommendation string   `json:"recommendation"`
	DependsOn      []string `json:"depends_on,omitempty"`
	Answer         *Answer  `json:"answer,omitempty"`
	// Rendered by the server for the web, with the engine every document goes
	// through. Empty over MCP: an agent reads the markdown it wrote.
	BodyHTML           string `json:"body_html,omitempty"`
	RecommendationHTML string `json:"recommendation_html,omitempty"`
	// answered · frontier (askable now: every dependency answered) · blocked
	State string `json:"state"`
}

// Answer is the latest answer a question got. Append-only: answering again
// replaces the verdict, not the row.
type Answer struct {
	Verdict string `json:"verdict"` // accepted | override
	Text    string `json:"text,omitempty"`
	Via     string `json:"via"`
	At      string `json:"at,omitempty"`
	HTML    string `json:"html,omitempty"`
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func strs(m map[string]any, k string) ([]string, error) {
	raw, ok := m[k]
	if !ok || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a list of strings", k)
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a list of strings", k)
		}
		out = append(out, strings.TrimSpace(s))
	}
	return out, nil
}

func questionIDs(entries []Entry) map[string]bool {
	ids := map[string]bool{}
	for _, e := range entries {
		if e.Type == "question" {
			ids[str(e.Data, "id")] = true
		}
	}
	return ids
}

// waitingOn lists what question `id` still waits for: the questions it depends
// on that have no answer in `entries` yet.
func waitingOn(id string, entries []Entry) []string {
	var deps []string
	answered := map[string]bool{}
	for _, e := range entries {
		switch e.Type {
		case "question":
			if str(e.Data, "id") == id {
				deps, _ = strs(e.Data, "depends_on")
			}
		case "answer":
			answered[str(e.Data, "question")] = true
		}
	}
	var out []string
	for _, d := range deps {
		if !answered[d] {
			out = append(out, d)
		}
	}
	return out
}

func validateGrill(e Entry, prior []Entry) error {
	ids := questionIDs(prior)
	switch e.Type {
	case "question":
		id := str(e.Data, "id")
		if id == "" || str(e.Data, "title") == "" || str(e.Data, "body") == "" {
			return fmt.Errorf("a question needs id, title and body")
		}
		if ids[id] {
			return fmt.Errorf("question %s already exists; a question is not rewritten, ask a new one", id)
		}
		if r, ok := e.Data["round"].(float64); !ok || r < 1 {
			return fmt.Errorf("question %s needs a round (1, 2, …)", id)
		}
		if _, err := strs(e.Data, "choices"); err != nil {
			return err
		}
		deps, err := strs(e.Data, "depends_on")
		if err != nil {
			return err
		}
		for _, d := range deps {
			if !ids[d] {
				return fmt.Errorf("question %s depends on %s, which was never asked", id, d)
			}
		}
	case "answer":
		q := str(e.Data, "question")
		if !ids[q] {
			return fmt.Errorf("there is no question %q to answer", q)
		}
		// A question that depends on another follows from its answer: it
		// waits until that one is answered (earlier, or before it in the batch).
		if w := waitingOn(q, prior); len(w) > 0 {
			return fmt.Errorf("question %s waits for %s: answer that first", q, strings.Join(w, ", "))
		}
		switch str(e.Data, "verdict") {
		case "accepted":
		case "override":
			if str(e.Data, "text") == "" {
				return fmt.Errorf("an override of %s needs the text that replaces the recommendation", q)
			}
		default:
			return fmt.Errorf("an answer's verdict is accepted or override")
		}
	case "note":
		if str(e.Data, "text") == "" {
			return fmt.Errorf("a note needs text")
		}
	default:
		return fmt.Errorf("a grill takes question, answer or note entries, not %q (hand-off is its own call)", e.Type)
	}
	return nil
}

// DeriveQuestions folds a grill's entries into its questions, each with its
// latest answer and its state. Nothing of this is stored: the tree and the
// frontier are a function of what was asked and answered.
func DeriveQuestions(entries []Entry) []Question {
	var qs []Question
	idx := map[string]int{}
	for _, e := range entries {
		switch e.Type {
		case "question":
			choices, _ := strs(e.Data, "choices")
			deps, _ := strs(e.Data, "depends_on")
			round, _ := e.Data["round"].(float64)
			idx[str(e.Data, "id")] = len(qs)
			qs = append(qs, Question{
				ID: str(e.Data, "id"), Round: int(round), Title: str(e.Data, "title"),
				Body: str(e.Data, "body"), Choices: choices,
				Recommendation: str(e.Data, "recommendation"), DependsOn: deps,
			})
		case "answer":
			if i, ok := idx[str(e.Data, "question")]; ok {
				qs[i].Answer = &Answer{
					Verdict: str(e.Data, "verdict"), Text: str(e.Data, "text"), Via: e.Via, At: e.At,
				}
			}
		}
	}
	for i := range qs {
		switch {
		case qs[i].Answer != nil:
			qs[i].State = "answered"
		default:
			qs[i].State = "frontier"
			for _, d := range qs[i].DependsOn {
				if j, ok := idx[d]; ok && qs[j].Answer == nil {
					qs[i].State = "blocked"
					break
				}
			}
		}
	}
	return qs
}

// ExpiresAt is when an unpinned artifact goes: N days after it last moved.
// Zero when pinned, which is what "never" looks like here.
func ExpiresAt(touched time.Time, pinned bool, days int) time.Time {
	if pinned {
		return time.Time{}
	}
	if days < 1 {
		days = 30
	}
	return touched.Add(time.Duration(days) * 24 * time.Hour)
}

// ---- the stored part ----

// agentLive is how recent an agent's last call has to be to count as connected.
// A token is stamped at most once a minute (tokens.go), and an agent waiting for
// a person to answer makes no calls at all, so the window is wider than that.
const agentLive = 5 * time.Minute

var errHandedOff = errors.New("this artifact was handed off; it is read-only now")

// An artifact lives in its creator's Brain. A grill may be addressed to
// another person (`addressee`): it is in their Brain too, to read and answer.
// Nobody else sees it, not even a global lead.

func canTouchArtifact(auth, art *core.Record) bool {
	return isPersonAuth(auth) && art.GetString("creator") == auth.Id
}

func canSeeArtifact(auth, art *core.Record) bool {
	return canTouchArtifact(auth, art) ||
		(isPersonAuth(auth) && art.GetString("addressee") != "" && art.GetString("addressee") == auth.Id)
}

var errOnlyCreator = Forbidden(i18n.Errorf("only whoever opened this grill does that; you answer it"))

// artifactFor is an artifact its creator acts on (asks, hands off, pins,
// deletes). The person it is addressed to sees it but may not: 403.
func artifactFor(app core.App, auth *core.Record, id string) (*core.Record, error) {
	art, err := artifactSeen(app, auth, id)
	if err != nil {
		return nil, err
	}
	if !canTouchArtifact(auth, art) {
		return nil, errOnlyCreator
	}
	return art, nil
}

// artifactSeen is an artifact its creator or its addressee reads and answers.
func artifactSeen(app core.App, auth *core.Record, id string) (*core.Record, error) {
	art, err := app.FindRecordById("artifacts", id)
	if err != nil || !canSeeArtifact(auth, art) {
		return nil, ErrDenied
	}
	return art, nil
}

func artifactDays(app core.App) int {
	rows, err := app.FindAllRecords("tuning")
	if err != nil || len(rows) == 0 {
		return 30
	}
	if d := rows[0].GetInt("artifact_days"); d > 0 {
		return d
	}
	return 30
}

func loadEntries(app core.App, artID string) ([]Entry, error) {
	rows, err := app.FindRecordsByFilter("artifact_entries", "artifact = {:a}", "seq", 0, 0, dbx.Params{"a": artID})
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		var data map[string]any
		_ = json.Unmarshal([]byte(r.GetString("data")), &data)
		out = append(out, Entry{
			Seq: r.GetInt("seq"), Type: r.GetString("type"), Data: data,
			Author: r.GetString("author"), Via: r.GetString("via"), At: r.GetString("created"),
		})
	}
	return out, nil
}

// ArtifactStart opens an artifact in the person's Brain about `topic`, or about
// a Dump idea they can see (its text becomes the title). It hangs from
// nothing: thinking something through does not put anything in the Dump.
// `forWho`, for a grill only, addresses it to another person (an id, an
// email or a name): they answer it in the app, and it is in their Brain too.
func ArtifactStart(app core.App, auth *core.Record, kindName, idea, topic, forWho string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	if _, ok := kinds[kindName]; !ok {
		return nil, fmt.Errorf("no artifact kind %q (there are: grill, markdown)", kindName)
	}
	addressee := ""
	if strings.TrimSpace(forWho) != "" {
		if kindName != "grill" {
			return nil, Invalid(i18n.Errorf("only a grill is addressed to someone (`for`)"))
		}
		u, err := ResolvePerson(app, auth, forWho)
		if err != nil {
			return nil, err
		}
		if u.Id == auth.Id {
			return nil, Invalid(i18n.Errorf("a grill for yourself takes no `for`: leave it empty"))
		}
		addressee = u.Id
	}
	title := strings.TrimSpace(topic)
	if title == "" && idea != "" {
		r, err := ideaFor(app, auth, idea)
		if err != nil {
			return nil, err
		}
		title = r.GetString("note")
	}
	if title == "" {
		return nil, fmt.Errorf("say what it is about: a topic, or a Dump idea")
	}
	if len([]rune(title)) > 300 {
		title = string([]rune(title)[:300])
	}
	col, err := app.FindCollectionByNameOrId("artifacts")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	art := core.NewRecord(col)
	art.Set("kind", kindName)
	art.Set("title", title)
	art.Set("creator", auth.Id)
	art.Set("addressee", addressee)
	art.Set("status", "open")
	art.Set("touched_at", now)
	art.Set("agent_at", now)
	art.Set("watch_key", security.RandomString(40))
	if err := app.Save(art); err != nil {
		return nil, err
	}
	return art, nil
}

// ArtifactAppend adds entries in order. `via` is "harness" for an agent and
// "app" for the web; an answer the person gave in the terminal is written by the
// agent with via=harness, so the record has no holes.
//
// The person a grill is addressed to only answers it: asking and noting are
// its creator's.
func ArtifactAppend(app core.App, auth *core.Record, id string, entries []Entry, via string) ([]Entry, error) {
	// Who may append these entries: the creator anything, the addressee answers.
	reach := func(tx core.App) (*core.Record, error) {
		for _, e := range entries {
			if strings.TrimSpace(e.Type) != "answer" {
				return artifactFor(tx, auth, id)
			}
		}
		return artifactSeen(tx, auth, id)
	}
	art, err := reach(app)
	if err != nil {
		return nil, err
	}
	if art.GetString("status") != "open" {
		return nil, errHandedOff
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("nothing to append")
	}
	if art.GetString("kind") == "markdown" && via != "harness" {
		return nil, ErrDenied // documents are published by the agent, never edited in the web
	}
	k := kinds[art.GetString("kind")]
	var written []Entry
	err = app.RunInTransaction(func(tx core.App) error {
		// Recheck under the write transaction: a handoff may have committed
		// while this publisher was waiting for the transaction lock.
		art, err = reach(tx)
		if err != nil {
			return err
		}
		if art.GetString("status") != "open" {
			return errHandedOff
		}
		prior, err := loadEntries(tx, art.Id)
		if err != nil {
			return err
		}
		next := 1
		if len(prior) > 0 {
			next = prior[len(prior)-1].Seq + 1
		}
		col, err := tx.FindCollectionByNameOrId("artifact_entries")
		if err != nil {
			return err
		}
		for i, e := range entries {
			e.Type = strings.TrimSpace(e.Type)
			if e.Data == nil {
				e.Data = map[string]any{}
			}
			if err := k.validate(e, prior); err != nil {
				return fmt.Errorf("entry %d: %w", i+1, err)
			}
			e.Seq, e.Author, e.Via = next, auth.Id, via
			r := core.NewRecord(col)
			r.Set("artifact", art.Id)
			r.Set("seq", e.Seq)
			r.Set("type", e.Type)
			r.Set("data", e.Data)
			r.Set("author", auth.Id)
			r.Set("via", via)
			if err := tx.Save(r); err != nil {
				return err
			}
			e.At = r.GetString("created")
			prior = append(prior, e)
			written = append(written, e)
			next++
		}
		// An answer given, here or in the terminal, settles its unsent draft.
		var answered []string
		for _, e := range written {
			if e.Type == "answer" {
				answered = append(answered, str(e.Data, "question"))
			}
		}
		if err := dropAnsweredDrafts(tx, art.Id, answered); err != nil {
			return err
		}
		now := time.Now().UTC()
		art.Set("touched_at", now)
		if via == "harness" {
			art.Set("agent_at", now)
		}
		return tx.Save(art)
	})
	return written, err
}

// ArtifactView is an artifact as both doors show it.
type ArtifactView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Pinned    bool   `json:"pinned"`
	Creator   string `json:"creator"`
	TouchedAt string `json:"touched_at"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Live      bool   `json:"live"`
	// An agent is blocked right now waiting for this person to answer.
	Watched bool   `json:"watched"`
	URL     string `json:"url,omitempty"`
	// What an agent with a shell runs to be told when the person presses
	// «Send». Only over MCP: it carries the watch key.
	WatchCommand string            `json:"watch_command,omitempty"`
	Questions    []Question        `json:"questions,omitempty"`
	Total        int               `json:"total"`
	Answered     int               `json:"answered"`
	Waiting      int               `json:"waiting"`
	Entries      []Entry           `json:"entries,omitempty"`
	Document     *ArtifactDocument `json:"document,omitempty"`
	// A grill addressed to another person: whom it is for, and who opened
	// it. Both only when it has an addressee.
	For  *PersonFace `json:"for,omitempty"`
	From *PersonFace `json:"from,omitempty"`
	// The caller answers it and did not open it (it was addressed to them).
	answerer bool
}

// PersonFace is a person as a screen draws them: id, name and avatar. The
// avatar is the file's name on their users record ("" without one), and
// avatar_url where it is served from ("" without one).
type PersonFace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
	AvatarURL string `json:"avatar_url"`
	// the avatar's path on this server, before the caller's base is known
	path string
}

// faceOf is a person's face; nil when there is no such person.
func faceOf(app core.App, id string) *PersonFace {
	if id == "" {
		return nil
	}
	u, err := app.FindRecordById("users", id)
	if err != nil {
		return nil
	}
	f := &PersonFace{ID: u.Id, Name: personName(u), Avatar: u.GetString("avatar")}
	if f.Avatar != "" {
		f.path = "/api/files/" + u.BaseFilesPath() + "/" + f.Avatar
	}
	return f
}

// at is the face with its avatar's absolute URL, as `base` reaches this server.
func (f *PersonFace) at(base string) *PersonFace {
	if f == nil {
		return nil
	}
	out := *f
	if f.path != "" {
		out.AvatarURL = strings.TrimRight(base, "/") + f.path
	}
	return &out
}

// withFaces completes the view's faces with the caller's base: both doors
// call it, as they know where the caller reached the server.
func withFaces(v ArtifactView, base string) ArtifactView {
	v.For, v.From = v.For.at(base), v.From.at(base)
	return v
}

// BaseURL is where this server is reached, as the caller reached it: the agent
// that called /mcp can reach that address, which is the one its script needs.
// Behind a proxy the forwarded headers say it; AppURL is the fallback.
func BaseURL(app core.App, r *http.Request) string {
	if r != nil && r.Host != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
			scheme = strings.TrimSpace(strings.Split(p, ",")[0])
		}
		host := r.Host
		if h := r.Header.Get("X-Forwarded-Host"); h != "" {
			host = strings.TrimSpace(strings.Split(h, ",")[0])
		}
		return scheme + "://" + host
	}
	return strings.TrimRight(app.Settings().Meta.AppURL, "/")
}

// WithLinks adds what only the agent's door carries: the link to give the
// person, and the command that waits for their answers. `since` is the last
// seq the agent has seen, so the command does not wake it for old answers.
//
// The command is its creator's agent's: the person a grill is addressed to
// answers it, and nothing waits on their side.
func WithLinks(app core.App, v ArtifactView, base string) ArtifactView {
	base = strings.TrimRight(base, "/")
	v = withFaces(v, base)
	v.URL = base + "/artifact/" + v.ID
	art, err := app.FindRecordById("artifacts", v.ID)
	if err != nil || art.GetString("watch_key") == "" || v.Status != "open" || v.Kind != "grill" || v.answerer {
		return v
	}
	since := 0
	if entries, err := loadEntries(app, v.ID); err == nil && len(entries) > 0 {
		since = entries[len(entries)-1].Seq
	}
	v.WatchCommand = watchCommand(InstanceLang(app), base, v.ID, art.GetString("watch_key"), since)
	return v
}

// watchCommand prints ONE line per «Send» and nothing else — under Claude
// Code's Monitor every line wakes the agent, so there is no heartbeat. It asks
// again every 55 s so a proxy never sees an idle connection, backs off on an
// error instead of hammering, and exits when the artifact is handed off or gone.
// The closing line starts with `fin:` (Spanish) or `end:` (English); the script
// stops on either, so a script and a server that disagree on the language still
// end.
func watchCommand(lang, base, id, key string, since int) string {
	url := fmt.Sprintf("%s/api/artifacts/%s/wait?key=%s", base, id, key)
	gone := i18n.T(lang, "end: the artifact is no longer available")
	return fmt.Sprintf(`S=%d; while :; do r=$(curl -s --max-time 60 -w '|HTTP:%%{http_code}' "%s&since=$S") || { sleep 5; continue; }; c=${r##*|HTTP:}; r=$(printf '%%s' "${r%%|HTTP:*}"); case "$c" in 404) echo "%s seq=$S"; exit 0;; 204) continue;; 200) ;; *) sleep 5; continue;; esac; [ -z "$r" ] && continue; echo "$r"; case "$r" in fin*|end*) exit 0;; esac; S=${r##*seq=}; done`, since, url, gone)
}

// ---- waiting for the person ----

// waiters remembers which artifacts an agent is blocked on right now, so the
// UI can say «your agent is waiting» rather than guess. In memory: it is a
// fact about this process's open connections, and a restart ends them anyway.
var waiters sync.Map // artifact id -> time.Time of the last wait call

const watchedFor = 75 * time.Second // > one wait call plus the script's backoff

func isWatched(id string) bool {
	if t, ok := waiters.Load(id); ok {
		return time.Since(t.(time.Time)) < watchedFor
	}
	return false
}

// Answered is what a wait reports: the questions answered in the app after
// `since`, and the seq to wait from next. Closed means handed off or gone.
type Answered struct {
	Questions []string `json:"answered,omitempty"`
	Seq       int      `json:"seq"`
	Closed    bool     `json:"closed,omitempty"`
}

// ArtifactWait is WaitAnswers for the artifact's creator: their agent is the
// one waiting. Whom a grill is addressed to answers; they wait on nothing.
func ArtifactWait(ctx context.Context, app core.App, auth *core.Record, id string, since int, max time.Duration) (Answered, error) {
	if _, err := artifactFor(app, auth, id); err != nil {
		return Answered{}, err
	}
	return WaitAnswers(ctx, app, id, since, max)
}

// WaitAnswers blocks until the person answers in the app (one «Send» is one
// batch), the artifact closes, `max` passes, or ctx ends. Answers the
// creator's agent recorded from the terminal do not count: that agent already
// knows them. Those of the person a grill is addressed to always do, however
// they came.
func WaitAnswers(ctx context.Context, app core.App, id string, since int, max time.Duration) (Answered, error) {
	waiters.Store(id, time.Now())
	defer waiters.Store(id, time.Now())
	deadline := time.Now().Add(max)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		art, err := app.FindRecordById("artifacts", id)
		if err != nil {
			return Answered{Closed: true, Seq: since}, nil
		}
		entries, err := loadEntries(app, id)
		if err != nil {
			return Answered{}, err
		}
		out := Answered{Seq: since}
		seen := map[string]bool{}
		for _, e := range entries {
			if e.Seq <= since {
				continue
			}
			out.Seq = e.Seq
			if e.Type == "answer" && (e.Via == "app" || e.Author != art.GetString("creator")) {
				if q := str(e.Data, "question"); !seen[q] {
					seen[q] = true
					out.Questions = append(out.Questions, q)
				}
			}
		}
		if art.GetString("status") != "open" {
			out.Closed = true
			return out, nil
		}
		if len(out.Questions) > 0 {
			return out, nil
		}
		if time.Now().After(deadline) {
			return Answered{Seq: since}, nil
		}
		select {
		case <-ctx.Done():
			return Answered{Seq: since}, nil
		case <-tick.C:
			waiters.Store(id, time.Now())
		}
	}
}

func waitSeconds(raw string, def, ceiling int) time.Duration {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		n = def
	}
	if n > ceiling {
		n = ceiling
	}
	return time.Duration(n) * time.Second
}

func viewOf(app core.App, art *core.Record, entries []Entry, withEntries bool) ArtifactView {
	qs := DeriveQuestions(entries)
	v := ArtifactView{
		ID: art.Id, Kind: art.GetString("kind"), Title: art.GetString("title"),
		Status: art.GetString("status"), Pinned: art.GetBool("pinned"),
		Creator:   art.GetString("creator"),
		TouchedAt: art.GetString("touched_at"), Watched: isWatched(art.Id),
	}
	if t := ExpiresAt(art.GetDateTime("touched_at").Time(), v.Pinned, artifactDays(app)); !t.IsZero() {
		v.ExpiresAt = t.UTC().Format(time.RFC3339)
	}
	if a := art.GetDateTime("agent_at"); !a.IsZero() && time.Since(a.Time()) < agentLive && v.Status == "open" {
		v.Live = true
	}
	v.Total = len(qs)
	for _, q := range qs {
		switch q.State {
		case "answered":
			v.Answered++
		case "frontier":
			v.Waiting++
		}
	}
	if v.Kind == "markdown" {
		v.Document = latestDocument(entries)
		if !withEntries && v.Document != nil {
			v.Document.Markdown = ""
		}
	}
	if withEntries {
		v.Questions = qs
		v.Entries = entries
	}
	if a := art.GetString("addressee"); a != "" {
		v.For, v.From = faceOf(app, a), faceOf(app, v.Creator)
	}
	return v
}

// viewFor is viewOf as `auth` sees it: whether they answer it, not opened it.
func viewFor(app core.App, auth, art *core.Record, entries []Entry, withEntries bool) ArtifactView {
	v := viewOf(app, art, entries, withEntries)
	v.answerer = !canTouchArtifact(auth, art)
	return v
}

// ArtifactRead returns an artifact with its derived questions. `since` keeps
// only entries after that seq, for an agent catching up between rounds; the
// questions are always derived from the whole record.
func ArtifactRead(app core.App, auth *core.Record, id string, since int) (ArtifactView, error) {
	art, err := artifactSeen(app, auth, id)
	if err != nil {
		return ArtifactView{}, err
	}
	entries, err := loadEntries(app, art.Id)
	if err != nil {
		return ArtifactView{}, err
	}
	v := viewFor(app, auth, art, entries, true)
	if since > 0 {
		var tail []Entry
		for _, e := range entries {
			if e.Seq > since {
				tail = append(tail, e)
			}
		}
		v.Entries = tail
	}
	return v, nil
}

// withHTML renders every markdown field of a view for the WEB, through the same
// goldmark the threads use (`md.RenderHTML`): one engine, so a question reads
// the way a document does — and mermaid, excalidraw and folded images come from
// `Prose` on top, like everywhere else. MCP never calls this; an agent gets its
// own markdown back, not a second copy of it in HTML.
func withHTML(v ArtifactView) ArtifactView {
	if v.Document != nil {
		doc := *v.Document
		doc.HTML = md.RenderHTML(doc.Markdown)
		v.Document = &doc
	}
	for i := range v.Questions {
		q := &v.Questions[i]
		q.BodyHTML = md.RenderHTML(q.Body)
		q.RecommendationHTML = md.RenderHTML(q.Recommendation)
		if q.Answer != nil && q.Answer.Text != "" {
			a := *q.Answer
			a.HTML = md.RenderHTML(a.Text)
			q.Answer = &a
		}
	}
	for i := range v.Entries {
		if v.Entries[i].Type == "note" {
			v.Entries[i].HTML = md.RenderHTML(str(v.Entries[i].Data, "text"))
		}
	}
	return v
}

// Target is where the work went at hand-off.
type Target struct {
	Kind string `json:"kind"` // thread | bubble
	ID   string `json:"id"`
}

// ArtifactHandoff closes the thinking: the work now lives in the targets, which
// the agent has ALREADY written so they stand on their own (decisions with what
// they rejected, open questions, first steps). No link back — the artifact will
// be deleted.
func ArtifactHandoff(app core.App, auth *core.Record, id string, targets []Target) (ArtifactView, error) {
	art, err := artifactFor(app, auth, id)
	if err != nil {
		return ArtifactView{}, err
	}
	if art.GetString("status") != "open" {
		return ArtifactView{}, errHandedOff
	}
	if len(targets) == 0 {
		return ArtifactView{}, fmt.Errorf("say where the work went: at least one thread or bubble")
	}
	var thread, bubbleID string
	for _, t := range targets {
		switch t.Kind {
		case "thread":
			if _, _, _, err := ThreadFor(app, auth, t.ID); err != nil {
				return ArtifactView{}, fmt.Errorf("thread %q: %w", t.ID, err)
			}
			if thread == "" {
				thread = t.ID
			}
		case "bubble":
			b, err := app.FindRecordById("bubbles", t.ID)
			if err != nil {
				return ArtifactView{}, fmt.Errorf("no bubble %q", t.ID)
			}
			if _, _, err := WorkspaceFor(app, auth, b.GetString("workspace")); err != nil {
				return ArtifactView{}, fmt.Errorf("bubble %q: %w", t.ID, err)
			}
			if bubbleID == "" {
				bubbleID = t.ID
			}
		default:
			return ArtifactView{}, fmt.Errorf("a target is a thread or a bubble, not %q", t.Kind)
		}
	}
	err = app.RunInTransaction(func(tx core.App) error {
		prior, err := loadEntries(tx, art.Id)
		if err != nil {
			return err
		}
		next := 1
		if len(prior) > 0 {
			next = prior[len(prior)-1].Seq + 1
		}
		col, err := tx.FindCollectionByNameOrId("artifact_entries")
		if err != nil {
			return err
		}
		r := core.NewRecord(col)
		r.Set("artifact", art.Id)
		r.Set("seq", next)
		r.Set("type", "handoff")
		r.Set("data", map[string]any{"targets": targets})
		r.Set("author", auth.Id)
		r.Set("via", "harness")
		if err := tx.Save(r); err != nil {
			return err
		}
		art.Set("status", "handed_off")
		art.Set("touched_at", time.Now().UTC()) // the clock restarts at hand-off
		if err := tx.Save(art); err != nil {
			return err
		}
		// Nothing is answered any more: what was not sent goes.
		return forgetArtifactDrafts(tx, art.Id)
	})
	if err != nil {
		return ArtifactView{}, err
	}
	return ArtifactRead(app, auth, id, 0)
}

// ArtifactDelete removes the ephemeral record and its entries, never durable
// work. Recheck access inside the same transaction as deletion.
func ArtifactDelete(app core.App, auth *core.Record, id string) error {
	return app.RunInTransaction(func(tx core.App) error {
		art, err := artifactFor(tx, auth, id)
		if err != nil {
			return err
		}
		return tx.Delete(art)
	})
}

// ArtifactPin fixes an artifact so it never expires, or lets it go again —
// which restarts its clock, so unpinning is not a delete by surprise.
func ArtifactPin(app core.App, auth *core.Record, id string, pinned bool) error {
	art, err := artifactFor(app, auth, id)
	if err != nil {
		return err
	}
	art.Set("pinned", pinned)
	if !pinned {
		art.Set("touched_at", time.Now().UTC())
	}
	return app.Save(art)
}

// sweepArtifacts deletes what expired. Hard delete: none of it is in git, and
// its entries go with it (cascade).
func sweepArtifacts(app core.App, now time.Time) int {
	days := artifactDays(app)
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour).UTC()
	rows, err := app.FindRecordsByFilter("artifacts", "pinned = false && touched_at < {:c}", "", 0, 0,
		dbx.Params{"c": cutoff.Format("2006-01-02 15:04:05.000Z")})
	if err != nil {
		return 0
	}
	n := 0
	for _, r := range rows {
		if err := app.Delete(r); err == nil {
			n++
		}
	}
	return n
}

// agentStatus says whether one of this person's agents called the MCP lately.
func agentStatus(app core.App, auth *core.Record) map[string]any {
	rows, err := app.FindRecordsByFilter("agent_tokens", "owner = {:o} && revoked_at = ''", "-last_used_at", 1, 0,
		dbx.Params{"o": auth.Id})
	out := map[string]any{"live": false, "last_used_at": ""}
	if err != nil || len(rows) == 0 {
		return out
	}
	last := rows[0].GetDateTime("last_used_at")
	if last.IsZero() {
		return out
	}
	out["last_used_at"] = last.Time().UTC().Format(time.RFC3339)
	out["live"] = time.Since(last.Time()) < agentLive
	return out
}

func registerArtifacts(app core.App) {
	app.Cron().MustAdd("bubbleArtifactsExpire", "17 * * * *", func() {
		if n := sweepArtifacts(app, time.Now()); n > 0 {
			app.Logger().Info("artifacts expired", "count", n)
		}
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// The Brain lists mine; nobody lists anyone else's.
		se.Router.GET("/api/artifacts", func(e *core.RequestEvent) error {
			if !isPersonAuth(e.Auth) {
				return e.UnauthorizedError("sign in first", nil)
			}
			list, err := ArtifactsOf(e.App, e.Auth)
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			base := BaseURL(e.App, e.Request)
			for i := range list {
				list[i] = withFaces(list[i], base)
			}
			return e.JSON(http.StatusOK, map[string]any{
				"agent": agentStatus(e.App, e.Auth), "artifacts": list,
			})
		}).Bind(apis.RequireAuth())

		// What a waiting agent's script asks. The watch key IS the credential —
		// the script cannot hold the agent's token — and it opens only this:
		// one line when the person presses «Send», nothing else. 204 when the
		// wait times out, so the script just asks again.
		se.Router.GET("/api/artifacts/{id}/wait", func(e *core.RequestEvent) error {
			id := e.Request.PathValue("id")
			art, err := e.App.FindRecordById("artifacts", id)
			key := e.Request.URL.Query().Get("key")
			if err != nil || key == "" ||
				subtle.ConstantTimeCompare([]byte(key), []byte(art.GetString("watch_key"))) != 1 {
				return e.NotFoundError("not found", nil)
			}
			since, _ := strconv.Atoi(e.Request.URL.Query().Get("since"))
			got, err := WaitAnswers(e.Request.Context(), e.App, id, since,
				waitSeconds(e.Request.URL.Query().Get("timeout"), 50, 55))
			if err != nil {
				return e.InternalServerError(err.Error(), err)
			}
			lang := InstanceLang(e.App)
			switch {
			case got.Closed:
				return e.String(http.StatusOK, i18n.Sprintf(lang, "end: the artifact was closed seq=%d\n", got.Seq))
			case len(got.Questions) > 0:
				return e.String(http.StatusOK, i18n.Sprintf(lang,
					"answered %s — call artifact_read(%q) seq=%d\n",
					strings.Join(got.Questions, ","), id, got.Seq))
			default:
				return e.NoContent(http.StatusNoContent)
			}
		})

		se.Router.GET("/api/artifacts/{id}", func(e *core.RequestEvent) error {
			v, err := ArtifactRead(e.App, e.Auth, e.Request.PathValue("id"), 0)
			if err != nil {
				return Fail(e, err)
			}
			return e.JSON(http.StatusOK, withFaces(withHTML(v), BaseURL(e.App, e.Request)))
		}).Bind(apis.RequireAuth())

		se.Router.DELETE("/api/artifacts/{id}", func(e *core.RequestEvent) error {
			if err := ArtifactDelete(e.App, e.Auth, e.Request.PathValue("id")); err != nil {
				return Fail(e, err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(apis.RequireAuth())

		// Answers from the web. Only answers: asking is the agent's.
		se.Router.POST("/api/artifacts/{id}/answers", func(e *core.RequestEvent) error {
			var body struct {
				Answers []struct {
					Question string `json:"question"`
					Verdict  string `json:"verdict"`
					Text     string `json:"text"`
				} `json:"answers"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("could not read the body", err)
			}
			entries := make([]Entry, 0, len(body.Answers))
			for _, a := range body.Answers {
				entries = append(entries, Entry{Type: "answer", Data: map[string]any{
					"question": a.Question, "verdict": a.Verdict, "text": a.Text,
				}})
			}
			if _, err := ArtifactAppend(e.App, e.Auth, e.Request.PathValue("id"), entries, "app"); err != nil {
				return Fail(e, err)
			}
			v, err := ArtifactRead(e.App, e.Auth, e.Request.PathValue("id"), 0)
			if err != nil {
				return Fail(e, err)
			}
			return e.JSON(http.StatusOK, withFaces(withHTML(v), BaseURL(e.App, e.Request)))
		}).Bind(apis.RequireAuth())

		se.Router.POST("/api/artifacts/{id}/pin", func(e *core.RequestEvent) error {
			var body struct {
				Pinned bool `json:"pinned"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("could not read the body", err)
			}
			if err := ArtifactPin(e.App, e.Auth, e.Request.PathValue("id"), body.Pinned); err != nil {
				return Fail(e, err)
			}
			v, err := ArtifactRead(e.App, e.Auth, e.Request.PathValue("id"), 0)
			if err != nil {
				return Fail(e, err)
			}
			return e.JSON(http.StatusOK, withFaces(withHTML(v), BaseURL(e.App, e.Request)))
		}).Bind(apis.RequireAuth())
		return se.Next()
	})
}
