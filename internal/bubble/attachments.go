package bubble

import (
	"bytes"
	"crypto/subtle"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/pocketbase/pocketbase/tools/security"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decodes webp so it can be shrunk

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Attachments for the agent.
//
// An attachment lives in one of four places: a project's `assets/` (in git),
// an inbox idea's files, My space's files and an inventory thing's image. The
// agent only comes in through `/mcp`, so until now it could neither see them
// nor upload one. Now:
//
//   - SEE: `attachment_read` sends the image as `image` content (shrunk a
//     little), a text as text, and ALWAYS a single-use download link: not
//     every harness passes a tool's image to the model, but all of them have a
//     terminal and can read a file from disk.
//   - UPLOAD: `attachment_upload` gives a signed single-use link the agent
//     uploads to with `curl -F`. The bytes do not go through the model (in
//     base64, a 1 MB image would be hundreds of thousands of tokens) and the
//     agent's token does not have to be in the terminal.
//
// The rules are the usual ones, repeated here as at every agent door: a
// project you see, an idea of yours or of a team you lead, My space only for
// its owner, the inventory if you were assigned it.

// AttachRef says where an attachment is. One of four, with its fields.
type AttachRef struct {
	Project string `json:"project,omitempty"` // + Path
	Path    string `json:"path,omitempty"`    // assets/…
	Idea    string `json:"idea,omitempty"`    // + File
	File    string `json:"file,omitempty"`    // the name inbox_read gives
	Space   string `json:"space,omitempty"`   // the id of a My space file
	Inv     string `json:"inventory,omitempty"`
}

// Attachment is an attachment that was read.
type Attachment struct {
	Name  string
	MIME  string
	Bytes []byte
	Where string // where it is, in words
}

// AttachInfo is a row of `attachment_list`.
type AttachInfo struct {
	Ref   AttachRef `json:"ref"`
	Name  string    `json:"name"`
	Image bool      `json:"image"`
	Bytes int64     `json:"bytes,omitempty"`
	Note  string    `json:"note,omitempty"` // the My space note it is stuck to
}

func (r AttachRef) kind() string {
	switch {
	case r.Project != "" && r.Path != "":
		return "project"
	case r.Idea != "" && r.File != "":
		return "idea"
	case r.Space != "":
		return "space"
	case r.Inv != "":
		return "inventory"
	}
	return ""
}

var errWhich = i18n.Errorf("say which attachment: `project`+`path` (assets/…), `idea`+`file`, `space` or `inventory`")

// ReadAttachment reads an attachment, with the rules of the place it is in.
func ReadAttachment(app core.App, auth *core.Record, t *tree.Tree, ref AttachRef) (Attachment, error) {
	if !isPersonAuth(auth) {
		return Attachment{}, ErrNotAPerson
	}
	switch ref.kind() {
	case "project":
		ws, repo, err := WorkspaceFor(app, auth, ref.Project)
		if err != nil {
			return Attachment{}, err
		}
		p := path.Clean(strings.TrimPrefix(ref.Path, "/"))
		if !strings.HasPrefix(p, tree.DirAssets+"/") || !tree.IsAttachment(p) {
			return Attachment{}, i18n.Errorf("a project attachment lives in assets/ (images, pdf, txt, csv, json)")
		}
		body, err := t.ReadBytes(repo, p)
		if err != nil {
			return Attachment{}, i18n.Errorf("there is no %s in %s", p, ws.GetString("slug"))
		}
		return Attachment{Name: path.Base(p), MIME: mimeOf(p), Bytes: body, Where: ws.GetString("slug") + "/" + p}, nil
	case "idea":
		r, err := ideaFor(app, auth, ref.Idea)
		if err != nil {
			return Attachment{}, err
		}
		if !contains(r.GetStringSlice("files"), ref.File) {
			return Attachment{}, i18n.Errorf("the idea has no file %q: inbox_read says which it has", ref.File)
		}
		return recordFile(app, r, ref.File, "idea «"+r.GetString("note")+"»")
	case "space":
		r, err := app.FindRecordById("personal_assets", ref.Space)
		if err != nil || r.GetString("owner") != auth.Id {
			return Attachment{}, ErrDenied
		}
		a, err := recordFile(app, r, r.GetString("file"), i18n.T(InstanceLang(app), "My space"))
		if err == nil && r.GetString("name") != "" {
			a.Name = r.GetString("name")
		}
		return a, err
	case "inventory":
		if !SeesInventory(app, auth) {
			return Attachment{}, ErrDenied
		}
		for _, col := range []string{"inventory_items", "inventory_groups"} {
			if r, err := app.FindRecordById(col, ref.Inv); err == nil {
				if r.GetString("image") == "" {
					return Attachment{}, i18n.Errorf("«%s» has no image", r.GetString("name"))
				}
				return recordFile(app, r, r.GetString("image"), i18n.Sprintf(InstanceLang(app), "inventory «%s»", r.GetString("name")))
			}
		}
		return Attachment{}, ErrDenied
	}
	return Attachment{}, errWhich
}

// ListAttachments: the attachments of a place. `where` is project, idea, space
// or inventory; project and idea ask for their id.
func ListAttachments(app core.App, auth *core.Record, t *tree.Tree, where, id string) ([]AttachInfo, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	out := []AttachInfo{}
	switch where {
	case "project":
		ws, repo, err := WorkspaceFor(app, auth, id)
		if err != nil {
			return nil, err
		}
		entries, err := t.Tree(repo)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Path, tree.DirAssets+"/") && tree.IsAttachment(e.Path) {
				out = append(out, AttachInfo{Ref: AttachRef{Project: ws.GetString("slug"), Path: e.Path},
					Name: path.Base(e.Path), Image: tree.IsImage(e.Path)})
			}
		}
	case "idea":
		r, err := ideaFor(app, auth, id)
		if err != nil {
			return nil, err
		}
		for _, f := range r.GetStringSlice("files") {
			out = append(out, AttachInfo{Ref: AttachRef{Idea: r.Id, File: f}, Name: f, Image: true})
		}
	case "space":
		rows, err := app.FindRecordsByFilter("personal_assets", "owner = {:me}", "-created", 0, 0, map[string]any{"me": auth.Id})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			name := r.GetString("name")
			out = append(out, AttachInfo{Ref: AttachRef{Space: r.Id}, Name: name, Image: tree.IsImage(name), Note: r.GetString("note")})
		}
	case "inventory":
		if !SeesInventory(app, auth) {
			return nil, ErrDenied
		}
		for _, col := range []string{"inventory_groups", "inventory_items"} {
			rows, err := app.FindAllRecords(col)
			if err != nil {
				continue
			}
			for _, r := range rows {
				if r.GetString("image") != "" {
					out = append(out, AttachInfo{Ref: AttachRef{Inv: r.Id}, Name: r.GetString("name"), Image: true})
				}
			}
		}
	default:
		return nil, i18n.Errorf("`where` is project, idea, space or inventory")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// RecordFile reads the file `name` of a record (Grill Me: a session's images
// and audio), with the same limit as an attachment.
func RecordFile(app core.App, r *core.Record, name string) (Attachment, error) {
	return recordFile(app, r, name, r.Collection().Name+"/"+r.Id)
}

func recordFile(app core.App, r *core.Record, name, where string) (Attachment, error) {
	fsys, err := app.NewFilesystem()
	if err != nil {
		return Attachment{}, err
	}
	defer fsys.Close()
	rd, err := fsys.GetReader(r.BaseFilesPath() + "/" + name)
	if err != nil {
		return Attachment{}, i18n.Errorf("the file %s is no longer there", name)
	}
	defer rd.Close()
	body, err := io.ReadAll(io.LimitReader(rd, 64<<20))
	if err != nil {
		return Attachment{}, err
	}
	return Attachment{Name: name, MIME: mimeOf(name), Bytes: body, Where: where}, nil
}

func mimeOf(name string) string {
	if ct := mime.TypeByExtension(strings.ToLower(path.Ext(name))); ct != "" {
		return strings.Split(ct, ";")[0]
	}
	return "application/octet-stream"
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// ---- light shrinking --------------------------------------------------------

// maxEdge: the long side an image reaches the model with. Light: vision models
// work around 1500–2000 px and shrink what goes beyond by themselves; sending
// more is paying context for pixels nobody looks at.
const maxEdge = 2000

// maxInline: what is sent as is, without re-encoding, if it already fits in maxEdge.
const maxInline = 2 << 20

// ForModel prepares an image to be sent as `image` content: the original if it
// is already small, otherwise shrunk to maxEdge and as PNG (with transparency or
// few colours) or JPEG. `ok` is false if it cannot be decoded (AVIF, broken):
// the download remains.
func ForModel(a Attachment) (body []byte, mimeType string, ok bool) {
	switch a.MIME {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return nil, "", false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(a.Bytes))
	if err != nil {
		return nil, "", false
	}
	small := cfg.Width <= maxEdge && cfg.Height <= maxEdge
	if small && len(a.Bytes) <= maxInline && a.MIME != "image/gif" {
		return a.Bytes, a.MIME, true
	}
	src, _, err := image.Decode(bytes.NewReader(a.Bytes)) // an animated GIF: its first frame
	if err != nil {
		return nil, "", false
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if !small {
		if w >= h {
			h, w = h*maxEdge/w, maxEdge
		} else {
			w, h = w*maxEdge/h, maxEdge
		}
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
		src = dst
	}
	var buf bytes.Buffer
	if a.MIME != "image/jpeg" {
		if err := png.Encode(&buf, src); err == nil && buf.Len() <= maxInline {
			return buf.Bytes(), "image/png", true
		}
		buf.Reset()
	}
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", false
	}
	return buf.Bytes(), "image/jpeg", true
}

var _ = gif.Decode // registers the GIF decoder

// IsText says whether an attachment can be sent as text.
func IsText(a Attachment) bool {
	switch a.MIME {
	case "text/plain", "text/csv", "application/json", "image/svg+xml", "text/markdown":
		return true
	}
	return strings.HasPrefix(a.MIME, "text/")
}

// ---- single-use links -------------------------------------------------------

// linkTTL: how long a link is valid. What an agent takes to run the curl it
// was just given, with room to spare.
const linkTTL = 10 * time.Minute

type oneLink struct {
	user    string    // who asked for it: re-checked when it is used
	expires time.Time // expires by itself
	get     *AttachRef
	put     *UploadTarget
}

// UploadTarget says where an upload goes.
type UploadTarget struct {
	Project string `json:"project,omitempty"` // to the project's assets/
	Idea    string `json:"idea,omitempty"`    // to an idea's files
	Space   bool   `json:"space,omitempty"`   // to My space
	Note    string `json:"note,omitempty"`    // …stuck to this note
	Name    string `json:"name,omitempty"`    // the name it is saved under
}

var links = struct {
	sync.Mutex
	m map[string]oneLink
}{m: map[string]oneLink{}}

func newLink(l oneLink) string {
	key := security.RandomString(40)
	links.Lock()
	defer links.Unlock()
	now := time.Now()
	for k, v := range links.m { // expired ones go when another is asked for
		if now.After(v.expires) {
			delete(links.m, k)
		}
	}
	links.m[key] = l
	return key
}

// takeLink consumes a link: it is valid once.
func takeLink(key string) (oneLink, bool) {
	links.Lock()
	defer links.Unlock()
	for k, v := range links.m {
		if subtle.ConstantTimeCompare([]byte(k), []byte(key)) == 1 {
			delete(links.m, k)
			if time.Now().After(v.expires) {
				return oneLink{}, false
			}
			return v, true
		}
	}
	return oneLink{}, false
}

// DownloadLink checks that the person sees the attachment and gives a link to download it.
func DownloadLink(app core.App, auth *core.Record, t *tree.Tree, base string, ref AttachRef) (string, Attachment, error) {
	a, err := ReadAttachment(app, auth, t, ref)
	if err != nil {
		return "", Attachment{}, err
	}
	key := newLink(oneLink{user: auth.Id, expires: time.Now().Add(linkTTL), get: &ref})
	return strings.TrimRight(base, "/") + "/api/attachments/" + key, a, nil
}

// UploadLink checks that the person can write there and gives a link to upload.
func UploadLink(app core.App, auth *core.Record, base string, to UploadTarget) (string, error) {
	if !isPersonAuth(auth) {
		return "", ErrNotAPerson
	}
	n := 0
	if to.Project != "" {
		n++
		w, _, err := WorkspaceFor(app, auth, to.Project)
		if err != nil {
			return "", err
		}
		to.Project = w.Id
	}
	if to.Idea != "" {
		n++
		if _, err := ideaFor(app, auth, to.Idea); err != nil {
			return "", err
		}
	}
	if to.Space {
		n++
		if to.Note != "" {
			if _, err := noteFor(app, auth, to.Note); err != nil {
				return "", err
			}
		}
	}
	if n != 1 {
		return "", i18n.Errorf("say where it is uploaded: `project`, `idea` or `space`")
	}
	key := newLink(oneLink{user: auth.Id, expires: time.Now().Add(linkTTL), put: &to})
	return strings.TrimRight(base, "/") + "/api/attachments/" + key, nil
}

// whoFor re-reads whoever asked for the link: if they were deleted meanwhile, it is no longer valid.
func whoFor(app core.App, l oneLink) (*core.Record, error) {
	u, err := app.FindRecordById("users", l.user)
	if err != nil || !u.GetDateTime("deleted_at").IsZero() {
		return nil, ErrDenied
	}
	return u, nil
}

func registerAttachments(app core.App, t *tree.Tree) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// No session: the link IS the credential, single-use and for 10 minutes.
		se.Router.GET("/api/attachments/{key}", func(e *core.RequestEvent) error {
			l, ok := takeLink(e.Request.PathValue("key"))
			if !ok || l.get == nil {
				err := i18n.Errorf("this link was already used or expired: ask for another with attachment_read")
				return e.NotFoundError(err.Error(), err)
			}
			u, err := whoFor(e.App, l)
			if err != nil {
				return e.NotFoundError("", nil)
			}
			a, err := ReadAttachment(e.App, u, t, *l.get)
			if err != nil {
				return e.NotFoundError("", err)
			}
			h := e.Response.Header()
			h.Set("Content-Type", a.MIME)
			h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", a.Name))
			h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Cache-Control", "no-store")
			_, werr := e.Response.Write(a.Bytes)
			return werr
		})

		se.Router.POST("/api/attachments/{key}", func(e *core.RequestEvent) error {
			l, ok := takeLink(e.Request.PathValue("key"))
			if !ok || l.put == nil {
				err := i18n.Errorf("this link was already used or expired: ask for another with attachment_upload")
				return e.NotFoundError(err.Error(), err)
			}
			u, err := whoFor(e.App, l)
			if err != nil {
				return e.NotFoundError("", nil)
			}
			limit := int64(20 << 20)
			if l.put.Project != "" {
				limit = assetLimit()
			}
			e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, limit+1024)
			if err := e.Request.ParseMultipartForm(limit + 1024); err != nil {
				err := i18n.Errorf("could not read the file (at most %d bytes)", limit)
				return e.BadRequestError(err.Error(), err)
			}
			file, header, err := e.Request.FormFile("file")
			if err != nil {
				err := i18n.Errorf("send the file as `file`: curl -F file=@path")
				return e.BadRequestError(err.Error(), err)
			}
			defer file.Close()
			body, err := io.ReadAll(io.LimitReader(file, limit+1))
			if err != nil || int64(len(body)) > limit {
				err := i18n.Errorf("the file is over %d bytes", limit)
				return e.BadRequestError(err.Error(), err)
			}
			name := strings.TrimSpace(l.put.Name)
			if name == "" {
				name = header.Filename
			}
			out, err := storeUpload(e.App, u, t, *l.put, slugifyFile(name), body)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, out)
		})
		return se.Next()
	})
}

// storeUpload stores the upload where the link says, as the app would.
func storeUpload(app core.App, u *core.Record, t *tree.Tree, to UploadTarget, name string, body []byte) (map[string]any, error) {
	switch {
	case to.Project != "":
		ws, repo, err := WorkspaceFor(app, u, to.Project)
		if err != nil {
			return nil, err
		}
		p := path.Join(tree.DirAssets, name)
		if !tree.IsAttachment(p) {
			return nil, i18n.Errorf("assets/ holds images (png, jpg, gif, webp, svg, avif) and documents (pdf, txt, csv, json)")
		}
		p, err = placeAsset(t, repo, p, body, actorLabel(u))
		if err != nil {
			return nil, err
		}
		cite := "[" + path.Base(p) + "](" + p + ")"
		if tree.IsImage(p) {
			cite = "!" + cite
		}
		// An image is not production: it warms nothing. What uses it does.
		return map[string]any{"project": ws.GetString("slug"), "path": p, "bytes": len(body),
			"markdown": cite, "next": i18n.Sprintf(InstanceLang(app), "cite it in the thread's document with document_edit: %s", cite)}, nil
	case to.Idea != "":
		r, err := ideaFor(app, u, to.Idea)
		if err != nil {
			return nil, err
		}
		before := r.GetStringSlice("files")
		f, err := filesystem.NewFileFromBytes(body, name)
		if err != nil {
			return nil, err
		}
		r.Set("files+", f)
		if err := app.Save(r); err != nil {
			return nil, i18n.Errorf("the idea did not accept the file (png, jpg, webp, gif or avif, up to 10 MB): %v", err)
		}
		added := ""
		for _, n := range r.GetStringSlice("files") {
			if !contains(before, n) {
				added = n
			}
		}
		return map[string]any{"idea": r.Id, "file": added, "bytes": len(body)}, nil
	default:
		col, err := app.FindCollectionByNameOrId("personal_assets")
		if err != nil {
			return nil, err
		}
		f, err := filesystem.NewFileFromBytes(body, name)
		if err != nil {
			return nil, err
		}
		r := core.NewRecord(col)
		r.Set("owner", u.Id)
		r.Set("name", name)
		r.Set("file", f)
		if to.Note != "" {
			r.Set("note", to.Note)
		}
		if err := app.Save(r); err != nil {
			return nil, err
		}
		return map[string]any{"space": r.Id, "name": name, "bytes": len(body), "note": to.Note}, nil
	}
}
