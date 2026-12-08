package bubble_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// imageProxy is a fake OpenAI-compatible image proxy: every generation or
// edit answers a small PNG, and what was asked is kept. While `gate` is set,
// answers wait for it to close (a drawing under way); a prompt that contains
// `fail` is answered with an error.
type imageProxy struct {
	mu      sync.Mutex
	gens    []string // generation prompts
	edits   []string // edit prompts
	sources int      // edits that carried a PNG
	gate    chan struct{}
	fail    string
}

func (p *imageProxy) hold() (release func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	g := make(chan struct{})
	p.gate = g
	return func() {
		p.mu.Lock()
		p.gate = nil
		p.mu.Unlock()
		close(g)
	}
}

func (p *imageProxy) failing(s string) {
	p.mu.Lock()
	p.fail = s
	p.mu.Unlock()
}

// asked is how many generations and edits the proxy was asked for.
func (p *imageProxy) asked() (gens, edits int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.gens), len(p.edits)
}

func (p *imageProxy) serve(t *testing.T) *httptest.Server {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.NRGBA{G: 200, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	answer := `{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(b.Bytes()) + `"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var prompt string
		switch r.URL.Path {
		case "/v1/images/generations":
			var body struct{ Prompt string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			prompt = body.Prompt
		case "/v1/images/edits":
			if err := r.ParseMultipartForm(10 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			prompt = r.FormValue("prompt")
		default:
			http.NotFound(w, r)
			return
		}
		p.mu.Lock()
		if r.URL.Path == "/v1/images/generations" {
			p.gens = append(p.gens, prompt)
		} else {
			p.edits = append(p.edits, prompt)
			if f, _, err := r.FormFile("image"); err == nil {
				f.Close()
				p.sources++
			}
		}
		gate, fail := p.gate, p.fail
		p.mu.Unlock()
		if gate != nil {
			<-gate
		}
		if fail != "" && strings.Contains(prompt, fail) {
			http.Error(w, `{"error":{"message":"the proxy is down"}}`, http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setImageAI(t *testing.T, app core.App, baseURL, model string) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("ai_config")
	if err != nil {
		t.Fatal(err)
	}
	r, err := app.FindFirstRecordByFilter("ai_config", "id != ''")
	if err != nil {
		r = core.NewRecord(col)
	}
	r.Set("base_url", baseURL)
	r.Set("api_key", "k")
	r.Set("model", "m")
	r.Set("image_model", model)
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
}

// settled is iteration `id` once the drawings in the background are done.
func settled(t *testing.T, app core.App, auth *core.Record, ws, id string) bubble.AvatarIteration {
	t.Helper()
	bubble.WaitAvatarJobs()
	list, err := bubble.Avatars(app, auth, ws)
	if err != nil {
		t.Fatal(err)
	}
	if list.Drawing {
		t.Errorf("still drawing once the jobs are done")
	}
	for _, it := range list.Iterations {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("iteration %s is not listed", id)
	return bubble.AvatarIteration{}
}

// mascotWorld is a project with a member (bea), a thread whose heat must not
// move, and the fake proxy as the image model.
func mascotWorld(t *testing.T) (world, *core.Record, *imageProxy) {
	t.Helper()
	w := newWorld(t)
	team := w.ws.GetString("team")
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}
	ms, _ := w.app.FindCollectionByNameOrId("memberships")
	m := core.NewRecord(ms)
	m.Set("workspace", w.ws.Id)
	m.Set("user", bea.Id)
	m.Set("role", "member")
	if err := w.app.Save(m); err != nil {
		t.Fatal(err)
	}
	proxy := &imageProxy{}
	setImageAI(t, w.app, proxy.serve(t).URL+"/v1", "gpt-image-2")
	return w, bea, proxy
}

// A project's mascot: drawn from its name, edited, given its four variants and
// chosen, each drawing a job in the background. Who may rename the project
// draws; its members only read. Nothing of it is an event, warms a thread or
// counts as pulse.
func TestProjectAvatars(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}
	ms, _ := w.app.FindCollectionByNameOrId("memberships")
	m := core.NewRecord(ms)
	m.Set("workspace", w.ws.Id)
	m.Set("user", bea.Id)
	m.Set("role", "member")
	if err := w.app.Save(m); err != nil {
		t.Fatal(err)
	}
	th := w.thread(t, "Port the engine")
	before, events := evidenceOf(t, w.app, th.Id), eventCount(t, w.app)

	// No image model: said, not drawn.
	if _, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", ""); err == nil || bubble.KindOf(err) != bubble.KindInvalid ||
		!strings.Contains(err.Error(), "no image model") {
		t.Fatalf("without an image model: %v", err)
	}
	proxy := &imageProxy{}
	setImageAI(t, w.app, proxy.serve(t).URL+"/v1", "gpt-image-2")

	// A member reads, and may not draw.
	list, err := bubble.Avatars(w.app, bea, w.ws.Id)
	if err != nil || list.CanEdit || !list.Images || len(list.Iterations) != 0 || list.Drawing {
		t.Fatalf("a member's list: %+v %v", list, err)
	}
	if _, err := bubble.AvatarCreate(w.app, bea, w.ws.Id, "", ""); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("a member draws: %v", err)
	}

	// The first one, from the project's name: the job at once, the picture later.
	started, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if started.Job != "draw" || started.JobStarted == "" || started.Base != "" {
		t.Errorf("a drawing under way: %+v", started)
	}
	first := settled(t, w.app, w.person, w.ws.Id, started.ID)
	if len(proxy.gens) != 1 || !strings.Contains(proxy.gens[0], `"Alpha"`) || !strings.Contains(proxy.gens[0], "transparent background") {
		t.Errorf("generation prompt: %q", proxy.gens)
	}
	if first.Base == "" || first.Job != "" || first.JobError != "" || len(first.Variants) != 0 || first.Parent != "" {
		t.Errorf("first: %+v", first)
	}

	// A change is an edit of the iteration's base.
	if _, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", first.ID); bubble.KindOf(err) != bubble.KindInvalid {
		t.Errorf("an edit with nothing to change: %v", err)
	}
	hat, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "give it a hat", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	hat = settled(t, w.app, w.person, w.ws.Id, hat.ID)
	if hat.Base == "" || hat.Parent != first.ID || hat.Prompt != "give it a hat" || proxy.sources != 1 || !strings.Contains(proxy.edits[0], "give it a hat") {
		t.Errorf("edit: %+v, edits %q", hat, proxy.edits)
	}

	// Choosing needs the four variants.
	if _, err := bubble.AvatarChoose(w.app, w.person, w.ws.Id, hat.ID); bubble.KindOf(err) != bubble.KindInvalid {
		t.Errorf("chose an incomplete one: %v", err)
	}
	if _, err := bubble.AvatarVariants(w.app, bea, hat.ID); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("a member draws variants: %v", err)
	}
	job, err := bubble.AvatarVariants(w.app, w.person, hat.ID)
	if err != nil || job.Job != "variants" {
		t.Fatalf("variants started: %+v %v", job, err)
	}
	full := settled(t, w.app, w.person, w.ws.Id, hat.ID)
	if len(full.Variants) != 4 || full.Job != "" || len(proxy.edits) != 5 || proxy.sources != 5 {
		t.Errorf("variants: %+v; %d edits", full, len(proxy.edits))
	}
	// Again: nothing missing, nothing drawn.
	if again, err := bubble.AvatarVariants(w.app, w.person, hat.ID); err != nil || again.Job != "" || len(proxy.edits) != 5 {
		t.Errorf("variants again drew %d: %+v %v", len(proxy.edits), again, err)
	}
	if _, err := bubble.AvatarChoose(w.app, bea, w.ws.Id, hat.ID); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("a member chooses: %v", err)
	}
	list, err = bubble.AvatarChoose(w.app, w.person, w.ws.Id, hat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if list.Chosen != hat.ID || len(list.Iterations) != 2 || list.Iterations[0].ID != hat.ID {
		t.Errorf("chosen %q, newest first: %+v", list.Chosen, list.Iterations)
	}
	if ws, _ := w.app.FindRecordById("workspaces", w.ws.Id); ws.GetString("avatar") != hat.ID {
		t.Errorf("workspaces.avatar = %q", ws.GetString("avatar"))
	}

	// An iteration of another project is not this one's.
	other, err := bubble.CreateWorkspace(w.app, w.person, "Beta", "beta", team)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.AvatarChoose(w.app, w.person, other.Id, hat.ID); bubble.KindOf(err) != bubble.KindNotFound {
		t.Errorf("chose another project's: %v", err)
	}
	if _, err := bubble.AvatarCreate(w.app, w.person, other.Id, "a hat", hat.ID); bubble.KindOf(err) != bubble.KindNotFound {
		t.Errorf("edited another project's: %v", err)
	}

	if n := eventCount(t, w.app); n != events {
		t.Errorf("mascots recorded %d events", n-events)
	}
	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("mascots changed heat: %v → %v", before, after)
	}

	// Back to the band icons; and a project with a mascot can still be deleted.
	if list, err := bubble.AvatarChoose(w.app, w.person, w.ws.Id, ""); err != nil || list.Chosen != "" {
		t.Errorf("clear: %q %v", list.Chosen, err)
	}
	if _, err := bubble.AvatarChoose(w.app, w.person, w.ws.Id, hat.ID); err != nil {
		t.Fatal(err)
	}
	ws, _ := w.app.FindRecordById("workspaces", w.ws.Id)
	if err := w.app.Delete(ws); err != nil {
		t.Fatalf("delete a project with a mascot: %v", err)
	}
	if n, _ := w.app.CountRecords("project_avatars"); n != 0 {
		t.Errorf("%d iterations outlived their project", n)
	}
}

// Asking again while a drawing runs starts nothing: a new iteration answers
// the one under way, variants answer the iteration whose variants are being
// drawn, and variants of one still being drawn are refused.
func TestAvatarJobsAreIdempotent(t *testing.T) {
	w, bea, proxy := mascotWorld(t)
	th := w.thread(t, "Port the engine")
	before, events := evidenceOf(t, w.app, th.Id), eventCount(t, w.app)

	release := proxy.hold()
	first, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "with a hat", "")
	if err != nil || again.ID != first.ID || again.Job != "draw" {
		t.Errorf("a second drawing while one runs: %+v %v", again, err)
	}
	if _, err := bubble.AvatarVariants(w.app, w.person, first.ID); bubble.KindOf(err) != bubble.KindInvalid {
		t.Errorf("variants of one still being drawn: %v", err)
	}
	if list, err := bubble.Avatars(w.app, bea, w.ws.Id); err != nil || !list.Drawing || len(list.Iterations) != 1 || list.Iterations[0].Job != "draw" {
		t.Errorf("a member sees the drawing under way: %+v %v", list, err)
	}
	release()
	settled(t, w.app, w.person, w.ws.Id, first.ID)
	if gens, _ := proxy.asked(); gens != 1 {
		t.Errorf("%d generations for one drawing", gens)
	}

	release = proxy.hold()
	job, err := bubble.AvatarVariants(w.app, w.person, first.ID)
	if err != nil || job.Job != "variants" {
		t.Fatalf("variants: %+v %v", job, err)
	}
	if again, err := bubble.AvatarVariants(w.app, w.person, first.ID); err != nil || again.Job != "variants" || again.JobStarted != job.JobStarted {
		t.Errorf("variants again while they run: %+v %v", again, err)
	}
	if again, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", ""); err != nil || again.ID != first.ID || again.Job != "variants" {
		t.Errorf("a new drawing while variants run: %+v %v", again, err)
	}
	release()
	if it := settled(t, w.app, w.person, w.ws.Id, first.ID); len(it.Variants) != 4 {
		t.Errorf("variants: %v", it.Variants)
	}
	if gens, edits := proxy.asked(); gens != 1 || edits != 4 {
		t.Errorf("asked for %d generations and %d edits", gens, edits)
	}

	if n := eventCount(t, w.app); n != events {
		t.Errorf("mascot jobs recorded %d events", n-events)
	}
	if after := evidenceOf(t, w.app, th.Id); after != before {
		t.Errorf("mascot jobs changed heat: %v → %v", before, after)
	}
}

// A job older than the window was cut off (the server restarted): it is not
// running, and it may be started again. Nothing stores that verdict.
func TestStaleAvatarJob(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if !bubble.AvatarJobLive("draw", now.Add(-4*time.Minute), now) ||
		bubble.AvatarJobLive("draw", now.Add(-bubble.AvatarJobWindow), now) ||
		bubble.AvatarJobLive("", now, now) || bubble.AvatarJobLive("variants", time.Time{}, now) {
		t.Errorf("AvatarJobLive")
	}

	w, _, proxy := mascotWorld(t)
	col, _ := w.app.FindCollectionByNameOrId("project_avatars")
	cut := core.NewRecord(col)
	cut.Set("workspace", w.ws.Id)
	cut.Set("job", "draw")
	cut.Set("job_started", time.Now().Add(-10*time.Minute))
	if err := w.app.Save(cut); err != nil {
		t.Fatal(err)
	}
	list, err := bubble.Avatars(w.app, w.person, w.ws.Id)
	if err != nil || list.Drawing || list.Iterations[0].Job != "" {
		t.Errorf("a stale job is listed as running: %+v %v", list, err)
	}
	if _, err := bubble.AvatarVariants(w.app, w.person, cut.Id); bubble.KindOf(err) != bubble.KindInvalid {
		t.Errorf("variants of one with no drawing: %v", err)
	}
	// A new drawing starts, and the cut-off one, with no picture, goes.
	fresh, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", "")
	if err != nil || fresh.ID == cut.Id || fresh.Job != "draw" {
		t.Fatalf("a drawing over a stale one: %+v %v", fresh, err)
	}
	settled(t, w.app, w.person, w.ws.Id, fresh.ID)
	if _, err := w.app.FindRecordById("project_avatars", cut.Id); err == nil {
		t.Errorf("the cut-off drawing was kept")
	}

	// Variants cut off half-way may be asked for again.
	r, _ := w.app.FindRecordById("project_avatars", fresh.ID)
	r.Set("job", "variants")
	r.Set("job_started", time.Now().Add(-6*time.Minute))
	if err := w.app.Save(r); err != nil {
		t.Fatal(err)
	}
	job, err := bubble.AvatarVariants(w.app, w.person, fresh.ID)
	if err != nil || job.Job != "variants" {
		t.Fatalf("variants over a stale job: %+v %v", job, err)
	}
	if it := settled(t, w.app, w.person, w.ws.Id, fresh.ID); len(it.Variants) != 4 {
		t.Errorf("variants: %v", it.Variants)
	}
	if _, edits := proxy.asked(); edits != 4 {
		t.Errorf("%d edits", edits)
	}
}

// A drawing that fails says why on its iteration, and the job ends; variants
// drawn before another failed are kept.
func TestAvatarJobError(t *testing.T) {
	w, _, proxy := mascotWorld(t)
	proxy.failing("mascot character")
	job, err := bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	failed := settled(t, w.app, w.person, w.ws.Id, job.ID)
	if failed.Job != "" || failed.Base != "" || failed.JobError == "" {
		t.Errorf("a failed drawing: %+v", failed)
	}

	proxy.failing("tombstone")
	job, err = bubble.AvatarCreate(w.app, w.person, w.ws.Id, "", "")
	if err != nil || job.ID == failed.ID {
		t.Fatalf("drawing again: %+v %v", job, err)
	}
	// The failed one, with no picture, gave way to the new one.
	if _, err := w.app.FindRecordById("project_avatars", failed.ID); err == nil {
		t.Errorf("the failed drawing was kept")
	}
	settled(t, w.app, w.person, w.ws.Id, job.ID)
	if _, err := bubble.AvatarVariants(w.app, w.person, job.ID); err != nil {
		t.Fatal(err)
	}
	it := settled(t, w.app, w.person, w.ws.Id, job.ID)
	if len(it.Variants) != 3 || it.Variants["rip"] != "" || it.JobError == "" || it.Job != "" {
		t.Errorf("variants with one failed: %+v", it)
	}
	// Asked again, only the missing one is drawn, and the error goes.
	proxy.failing("")
	if _, err := bubble.AvatarVariants(w.app, w.person, job.ID); err != nil {
		t.Fatal(err)
	}
	if it := settled(t, w.app, w.person, w.ws.Id, job.ID); len(it.Variants) != 4 || it.JobError != "" {
		t.Errorf("the missing variant: %+v", it)
	}
	if _, edits := proxy.asked(); edits != 5 {
		t.Errorf("%d edits", edits)
	}
}

// A client cannot set a project's mascot on the record: only the operation,
// which checks it.
func TestAvatarNotWritableOnTheRecord(t *testing.T) {
	w := newWorld(t)
	c, err := w.app.FindCollectionByNameOrId("workspaces")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []*string{c.CreateRule, c.UpdateRule} {
		if rule == nil || !strings.HasSuffix(*rule, "@request.body.avatar:isset = false") {
			t.Errorf("rule without the avatar guard: %v", rule)
		}
	}
	a, err := w.app.FindCollectionByNameOrId("project_avatars")
	if err != nil {
		t.Fatal(err)
	}
	if a.CreateRule != nil || a.UpdateRule != nil || a.DeleteRule != nil || a.ListRule == nil {
		t.Errorf("project_avatars rules: only the server writes, members read")
	}
}
