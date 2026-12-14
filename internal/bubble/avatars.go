package bubble

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/llm"
)

// A project's mascot: a character drawn by the instance's image model
// (`ai_config.image_model`, Settings → AI), in the app's soft inflated 3D look.
//
// Each iteration (`project_avatars`) is one base image: the first is drawn from
// the project's name, every later one is an edit of an iteration ("give it a
// hat"). The four band variants (hot, dormant, rip, closed) are edits of an
// iteration's base, the same character in each band. Choosing one sets
// `workspaces.avatar`; the sidebar then shows the variant of the project's
// current band.
//
// Drawing is a stored job on the iteration (`job`, `job_started`,
// `job_error`): the request saves it and returns at once, the drawing runs in
// the background and clears it. A project has at most one live job; asking
// again while it runs answers that job instead of starting another. A job
// older than AvatarJobWindow is not running (the server restarted mid-way):
// derived from `job_started` and `now`, never stored.
//
// Who may draw and choose is who may rename the project (leadsWorkspace);
// whoever sees it reads them. A mascot is decoration: nothing here records an
// event, warms or counts as pulse.

// NewImager builds what draws mascots from the instance's config. Tests may
// replace it.
var NewImager = func(c llm.Config) llm.Imager {
	return llm.Client{BaseURL: c.BaseURL, Key: c.Key}
}

// AvatarBands are the bands a mascot has a variant for, in the order shown.
var AvatarBands = []string{"hot", "dormant", "rip", "closed"}

// A drawing takes 20–60 s; four in parallel, about as long.
const avatarTimeout = 3 * time.Minute

// AvatarJobWindow is how long a drawing job counts as running. Longer than
// avatarTimeout, so a job the server is still running is never taken for
// stale; one older than this was cut off (the server restarted) and may be
// started again.
const AvatarJobWindow = 5 * time.Minute

const avatarStyle = "Style: a soft, inflated 3D toy, like a balloon or clay figure: rounded shapes, matte surface " +
	"with gentle highlights, soft studio lighting, three-quarter view. Exactly one character, centered, the whole " +
	"character in frame, no text, no ground shadow, transparent background."

const avatarKeep = "Keep the same character, the same style, the same framing and size, and the transparent background. " +
	"No ground shadow, no text."

// avatarVariant is what each band's edit asks for.
var avatarVariant = map[string]string{
	"hot":     "Make it energetic and glowing, with a little flame beside it.",
	"dormant": "Make it asleep: eyes closed, relaxed, with a small \"z\" floating above it.",
	"rip":     "Make it a faded, ghostly, translucent version of itself, beside a small tombstone.",
	"closed":  "Make it triumphant, holding a small golden trophy.",
}

// AvatarIteration is one iteration as the screen reads it: its base and the
// variants made so far, as file URLs, and the drawing under way, if any.
type AvatarIteration struct {
	ID       string            `json:"id"`
	Prompt   string            `json:"prompt"`
	Parent   string            `json:"parent,omitempty"`
	Author   string            `json:"author,omitempty"`
	Created  string            `json:"created"`
	Base     string            `json:"base"`
	Variants map[string]string `json:"variants"`
	// What is being drawn ("draw": its base, "variants"), or "" when nothing
	// is (or the job is stale).
	Job        string `json:"job"`
	JobStarted string `json:"job_started,omitempty"`
	// Why the last drawing failed, if it did.
	JobError string `json:"job_error,omitempty"`
}

// AvatarList is a project's iterations, newest first, and which is chosen.
type AvatarList struct {
	Iterations []AvatarIteration `json:"iterations"`
	Chosen     string            `json:"chosen"`
	// The asker may draw and choose (who may rename the project).
	CanEdit bool `json:"can_edit"`
	// The instance has an image model (Settings → AI).
	Images bool `json:"images"`
	// A drawing is under way in this project.
	Drawing bool `json:"drawing"`
}

// AvatarJobLive is whether a job started at `started` is still running at
// `now`: there is one, and it is younger than AvatarJobWindow.
func AvatarJobLive(job string, started, now time.Time) bool {
	return job != "" && !started.IsZero() && now.Sub(started) < AvatarJobWindow
}

func avatarJobLive(r *core.Record, now time.Time) bool {
	return AvatarJobLive(r.GetString("job"), r.GetDateTime("job_started").Time(), now)
}

func avatarView(r *core.Record, now time.Time) AvatarIteration {
	url := func(name string) string { return "/api/files/project_avatars/" + r.Id + "/" + name }
	it := AvatarIteration{
		ID: r.Id, Prompt: r.GetString("prompt"), Parent: r.GetString("parent"), Author: r.GetString("author"),
		Created: r.GetString("created"), Variants: map[string]string{},
		JobStarted: r.GetDateTime("job_started").String(), JobError: r.GetString("job_error"),
	}
	if avatarJobLive(r, now) {
		it.Job = r.GetString("job")
	}
	if f := r.GetString("base"); f != "" {
		it.Base = url(f)
	}
	for _, b := range AvatarBands {
		if f := r.GetString(b); f != "" {
			it.Variants[b] = url(f)
		}
	}
	return it
}

// MascotMedia is a project's chosen mascot: its base image and its four band
// variants (paths under /api/files, readable without a session), or empty/nil
// while it has none.
func MascotMedia(app core.App, ws *core.Record) (string, map[string]string) {
	id := ws.GetString("avatar")
	if id == "" {
		return "", nil
	}
	r, err := app.FindRecordById("project_avatars", id)
	if err != nil || !avatarComplete(r) {
		return "", nil
	}
	it := avatarView(r, time.Now())
	return it.Base, it.Variants
}

// MascotURLs is a project's chosen mascot, one image per band (paths under
// /api/files, readable without a session), or nil while it has none.
func MascotURLs(app core.App, ws *core.Record) map[string]string {
	_, variants := MascotMedia(app, ws)
	return variants
}

func avatarComplete(r *core.Record) bool {
	for _, b := range AvatarBands {
		if r.GetString(b) == "" {
			return false
		}
	}
	return true
}

// Avatars lists a project's iterations, for whoever sees it.
func Avatars(app core.App, auth *core.Record, wsRef string) (AvatarList, error) {
	if !isPersonAuth(auth) {
		return AvatarList{}, ErrNotAPerson
	}
	ws, _, err := WorkspaceFor(app, auth, wsRef)
	if err != nil {
		return AvatarList{}, err
	}
	rows, err := app.FindRecordsByFilter("project_avatars", "workspace = {:w}", "-created,-id", 0, 0, dbx.Params{"w": ws.Id})
	if err != nil {
		return AvatarList{}, err
	}
	cfg, _ := llm.LoadConfig(app)
	out := AvatarList{Iterations: []AvatarIteration{}, Chosen: ws.GetString("avatar"),
		CanEdit: leadsWorkspace(app, auth, ws.Id), Images: cfg.CanImage()}
	now := time.Now()
	for _, r := range rows {
		it := avatarView(r, now)
		out.Drawing = out.Drawing || it.Job != ""
		out.Iterations = append(out.Iterations, it)
	}
	return out, nil
}

// avatarWriter is the project, for someone who may draw its mascot.
func avatarWriter(app core.App, auth *core.Record, wsRef string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	ws, _, err := WorkspaceFor(app, auth, wsRef)
	if err != nil {
		return nil, err
	}
	if !leadsWorkspace(app, auth, ws.Id) {
		return nil, Forbidden(i18n.Errorf("a project's mascot is drawn by whoever may rename it: a lead of the project or of its team"))
	}
	return ws, nil
}

func imageConfig(app core.App) (llm.Config, error) {
	cfg, _ := llm.LoadConfig(app)
	if !cfg.CanImage() {
		return cfg, Invalid(i18n.Errorf("the instance has no image model: a global lead sets one in Settings → AI"))
	}
	return cfg, nil
}

// avatarOf is an iteration of a project.
func avatarOf(app core.App, wsID, id string) (*core.Record, error) {
	r, err := app.FindRecordById("project_avatars", id)
	if err != nil || r.GetString("workspace") != wsID {
		return nil, NotFound(i18n.Errorf("that mascot is not one of this project's"))
	}
	return r, nil
}

var (
	// Deciding whether to start a job and saving it is one step at a time:
	// two requests at once would otherwise both start one, and pay twice.
	avatarStart sync.Mutex
	// The jobs running in the background (WaitAvatarJobs).
	avatarJobs sync.WaitGroup
)

// WaitAvatarJobs waits until no mascot drawing runs in the background. For
// tests only: the server never waits for them.
func WaitAvatarJobs() { avatarJobs.Wait() }

// runAvatarJob draws in the background and saves the outcome on iteration
// `id`: the images drawn (field name → PNG), even when another failed, the job
// cleared, and the error, if any, in the instance's language.
func runAvatarJob(app core.App, id string, draw func(ctx context.Context) (map[string][]byte, error)) {
	avatarJobs.Add(1)
	go func() {
		defer avatarJobs.Done()
		ctx, cancel := context.WithTimeout(context.Background(), avatarTimeout)
		defer cancel()
		imgs, failed := draw(ctx)
		r, err := app.FindRecordById("project_avatars", id)
		if err != nil {
			return // its project was deleted meanwhile
		}
		for name, img := range imgs {
			f, err := filesystem.NewFileFromBytes(img, name+".png")
			if err != nil {
				failed = err
				continue
			}
			r.Set(name, f)
		}
		msg := ""
		if failed != nil {
			msg = i18n.Render(failed, InstanceLang(app))
			if r := []rune(msg); len(r) > 2000 {
				msg = string(r[:1999]) + "…"
			}
		}
		r.Set("job", "")
		r.Set("job_error", msg)
		if err := app.Save(r); err != nil {
			app.Logger().Error("mascot: could not save a drawing", "avatar", id, "error", err)
		}
	}()
}

// liveAvatarJob is the project's iteration with a live job, if any.
func liveAvatarJob(app core.App, wsID string, now time.Time) (*core.Record, error) {
	rows, err := app.FindRecordsByFilter("project_avatars", "workspace = {:w} && job != ''", "-job_started", 0, 0, dbx.Params{"w": wsID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if avatarJobLive(r, now) {
			return r, nil
		}
	}
	return nil, nil
}

// AvatarCreate starts drawing a new iteration: from the project's name (and
// `prompt`, if any) when `from` is empty, or as an edit of iteration `from`
// that does what `prompt` says. It returns the iteration at once, with its job
// "draw" and no base yet. While the project has a live job it starts nothing
// and returns that job's iteration.
func AvatarCreate(app core.App, auth *core.Record, wsRef, prompt, from string) (AvatarIteration, error) {
	ws, err := avatarWriter(app, auth, wsRef)
	if err != nil {
		return AvatarIteration{}, err
	}
	cfg, err := imageConfig(app)
	if err != nil {
		return AvatarIteration{}, err
	}
	prompt = strings.TrimSpace(prompt)
	if r := []rune(prompt); len(r) > 2000 {
		return AvatarIteration{}, Invalid(i18n.Errorf("say the change in fewer words (up to 2000 characters)"))
	}
	var parent *core.Record
	var src []byte
	if from != "" {
		if parent, err = avatarOf(app, ws.Id, from); err != nil {
			return AvatarIteration{}, err
		}
		if prompt == "" {
			return AvatarIteration{}, Invalid(i18n.Errorf("say what to change"))
		}
		if parent.GetString("base") == "" {
			return AvatarIteration{}, Invalid(i18n.Errorf("that mascot has no drawing to change"))
		}
		if src, err = readFile(app, parent, parent.GetString("base")); err != nil {
			return AvatarIteration{}, err
		}
	}

	avatarStart.Lock()
	defer avatarStart.Unlock()
	now := time.Now()
	if live, err := liveAvatarJob(app, ws.Id, now); err != nil || live != nil {
		if err != nil {
			return AvatarIteration{}, err
		}
		return avatarView(live, now), nil
	}
	// Drawings that failed or were cut off hold no picture: the new one
	// replaces them.
	if old, err := app.FindRecordsByFilter("project_avatars", "workspace = {:w} && base = ''", "", 0, 0, dbx.Params{"w": ws.Id}); err == nil {
		for _, r := range old {
			_ = app.Delete(r)
		}
	}
	col, err := app.FindCollectionByNameOrId("project_avatars")
	if err != nil {
		return AvatarIteration{}, err
	}
	r := core.NewRecord(col)
	r.Set("workspace", ws.Id)
	r.Set("prompt", prompt)
	if parent != nil {
		r.Set("parent", parent.Id)
	}
	r.Set("author", auth.Id)
	r.Set("job", "draw")
	r.Set("job_started", now)
	if err := app.Save(r); err != nil {
		return AvatarIteration{}, err
	}

	imager, model := NewImager(cfg), cfg.ImageModel
	runAvatarJob(app, r.Id, func(ctx context.Context) (map[string][]byte, error) {
		var img []byte
		var err error
		if parent != nil {
			img, err = imager.Edit(ctx, model, src, "Change this mascot: "+prompt+"\n\n"+avatarKeep)
		} else {
			ask := "A mascot character for a project called \"" + ws.GetString("name") + "\"."
			if prompt != "" {
				ask += " " + prompt
			}
			img, err = imager.Generate(ctx, model, ask+"\n\n"+avatarStyle)
		}
		if err != nil {
			return nil, err
		}
		return map[string][]byte{"base": img}, nil
	})
	return avatarView(r, now), nil
}

// AvatarVariants starts drawing an iteration's missing band variants, in
// parallel in the background, and returns the iteration at once with its job
// "variants". The ones drawn are kept even when another fails; the failure is
// its `job_error`. While its variants are being drawn it starts nothing and
// returns it as it is; while its base is being drawn it refuses.
func AvatarVariants(app core.App, auth *core.Record, id string) (AvatarIteration, error) {
	r, err := app.FindRecordById("project_avatars", id)
	if err != nil {
		return AvatarIteration{}, ErrDenied
	}
	if _, err := avatarWriter(app, auth, r.GetString("workspace")); err != nil {
		return AvatarIteration{}, err
	}
	cfg, err := imageConfig(app)
	if err != nil {
		return AvatarIteration{}, err
	}

	avatarStart.Lock()
	defer avatarStart.Unlock()
	// Read again under the lock: a job may have started or ended meanwhile.
	if r, err = app.FindRecordById("project_avatars", id); err != nil {
		return AvatarIteration{}, ErrDenied
	}
	now := time.Now()
	if avatarJobLive(r, now) {
		if r.GetString("job") == "variants" {
			return avatarView(r, now), nil
		}
		return AvatarIteration{}, Invalid(i18n.Errorf("it is still being drawn: its variants come after"))
	}
	if r.GetString("base") == "" {
		return AvatarIteration{}, Invalid(i18n.Errorf("that mascot has no drawing to make variants of"))
	}
	missing := []string{}
	for _, b := range AvatarBands {
		if r.GetString(b) == "" {
			missing = append(missing, b)
		}
	}
	if len(missing) == 0 {
		return avatarView(r, now), nil
	}
	src, err := readFile(app, r, r.GetString("base"))
	if err != nil {
		return AvatarIteration{}, err
	}
	r.Set("job", "variants")
	r.Set("job_started", now)
	r.Set("job_error", "")
	if err := app.Save(r); err != nil {
		return AvatarIteration{}, err
	}

	imager, model := NewImager(cfg), cfg.ImageModel
	runAvatarJob(app, r.Id, func(ctx context.Context) (map[string][]byte, error) {
		imgs := make([][]byte, len(missing))
		errs := make([]error, len(missing))
		var wg sync.WaitGroup
		for i, band := range missing {
			wg.Add(1)
			go func() {
				defer wg.Done()
				imgs[i], errs[i] = imager.Edit(ctx, model, src, avatarVariant[band]+"\n\n"+avatarKeep)
			}()
		}
		wg.Wait()
		drawn := map[string][]byte{}
		var failed error
		for i, band := range missing {
			if errs[i] != nil {
				if failed == nil {
					failed = errs[i]
				}
				continue
			}
			drawn[band] = imgs[i]
		}
		return drawn, failed
	})
	return avatarView(r, now), nil
}

// AvatarChoose makes an iteration the project's mascot (it must have its four
// variants); an empty id goes back to the band icons.
func AvatarChoose(app core.App, auth *core.Record, wsRef, id string) (AvatarList, error) {
	ws, err := avatarWriter(app, auth, wsRef)
	if err != nil {
		return AvatarList{}, err
	}
	if id != "" {
		r, err := avatarOf(app, ws.Id, id)
		if err != nil {
			return AvatarList{}, err
		}
		if !avatarComplete(r) {
			return AvatarList{}, Invalid(i18n.Errorf("make its four variants before choosing it"))
		}
	}
	if ws.GetString("avatar") != id {
		ws.Set("avatar", id)
		if err := app.Save(ws); err != nil {
			return AvatarList{}, err
		}
	}
	return Avatars(app, auth, ws.Id)
}
