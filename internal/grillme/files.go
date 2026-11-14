package grillme

import (
	"encoding/base64"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A session's images and audio.
//
// They are uploaded BEFORE the message is sent (the first message's session
// does not exist yet), loose and owned by whoever uploads them; when sent, they
// are tied to the session. Audio is transcribed in the BROWSER (Whisper in a
// worker) and the transcript arrives with it: the server transcribes nothing,
// and the model gets text. Rejected: transcribing on the server — through the
// proxy it cannot be done (it only declares text and image) and a separate
// service was one more key —, and putting Whisper in the binary, which broke
// the single binary.

const (
	maxFiles     = 10       // per session
	maxImageSize = 10 << 20 // a photo of a whiteboard fits easily
	maxAudioSize = 25 << 20 // ~30 min of compressed voice note
)

// FileRef is a file as a message stores it and the screen draws it.
type FileRef struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	File       string `json:"file"`
	Transcript string `json:"transcript,omitempty"`
}

func fileRef(r *core.Record) FileRef {
	return FileRef{ID: r.Id, Kind: r.GetString("kind"), Name: r.GetString("name"),
		File: r.GetString("file"), Transcript: r.GetString("transcript")}
}

func kindOf(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "audio/"), mime == "video/webm", mime == "video/mp4":
		// What MediaRecorder records in Chrome is `audio/webm`, but a .webm
		// uploaded by hand arrives as video; with its transcript, it does not
		// matter.
		return "audio"
	}
	return ""
}

// upload stores a loose file owned by whoever uploads it.
func upload(e *core.RequestEvent) error {
	if err := e.Request.ParseMultipartForm(maxAudioSize + (1 << 20)); err != nil {
		return answer(e, http.StatusBadRequest, i18n.Errorf("could not read the file"))
	}
	f, h, err := e.Request.FormFile("file")
	if err != nil {
		return answer(e, http.StatusBadRequest, i18n.Errorf("the file is missing"))
	}
	defer f.Close()
	mime := h.Header.Get("Content-Type")
	kind := kindOf(mime)
	if kind == "" {
		return answer(e, http.StatusBadRequest, i18n.Errorf("only images and audio"))
	}
	limit := int64(maxImageSize)
	if kind == "audio" {
		limit = maxAudioSize
	}
	if h.Size > limit {
		return answer(e, http.StatusBadRequest, i18n.Errorf("too big: up to %d MB", limit>>20))
	}
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return answer(e, http.StatusBadRequest, i18n.Errorf("could not read the file"))
	}
	if int64(len(body)) > limit {
		return answer(e, http.StatusBadRequest, i18n.Errorf("too big: up to %d MB", limit>>20))
	}
	name := path.Base(strings.TrimSpace(h.Filename))
	if name == "" || name == "." || name == "/" {
		name = kind
	}
	if r := []rune(name); len(r) > 180 {
		name = string(r[:180])
	}
	file, err := filesystem.NewFileFromBytes(body, name)
	if err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	col, err := e.App.FindCollectionByNameOrId("grillme_files")
	if err != nil {
		return e.InternalServerError(err.Error(), err)
	}
	r := core.NewRecord(col)
	r.Set("owner", e.Auth.Id)
	r.Set("kind", kind)
	r.Set("name", name)
	r.Set("file", file)
	r.Set("transcript", strings.TrimSpace(e.Request.FormValue("transcript")))
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusCreated, fileRef(r))
}

// ownFile is a file of the asker.
func ownFile(e *core.RequestEvent) (*core.Record, error) {
	r, err := e.App.FindRecordById("grillme_files", e.Request.PathValue("id"))
	if err != nil || r.GetString("owner") != e.Auth.Id {
		return nil, answer(e, http.StatusNotFound, i18n.Errorf("it does not exist"))
	}
	return r, nil
}

// transcribe stores the transcript the browser made.
func transcribe(e *core.RequestEvent) error {
	r, err := ownFile(e)
	if err != nil {
		return err
	}
	var body struct {
		Transcript string `json:"transcript"`
	}
	if err := e.BindBody(&body); err != nil {
		return answer(e, http.StatusBadRequest, i18n.Errorf("could not read"))
	}
	r.Set("transcript", strings.TrimSpace(body.Transcript))
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, fileRef(r))
}

// dropFile removes a file not sent yet.
func dropFile(e *core.RequestEvent) error {
	r, err := ownFile(e)
	if err != nil {
		return err
	}
	if r.GetString("session") != "" {
		return answer(e, http.StatusBadRequest, i18n.Errorf("it is already in a message: it is deleted with the session"))
	}
	if err := e.App.Delete(r); err != nil {
		return e.InternalServerError(err.Error(), err)
	}
	return e.NoContent(http.StatusNoContent)
}

// claim ties a message's files to the session: the sender's, loose (or already
// this session's), within the cap, and audio with its transcript.
func claim(app core.App, auth *core.Record, session string, ids []string) ([]FileRef, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var have struct {
		N int `db:"n"`
	}
	_ = app.DB().NewQuery("SELECT COUNT(*) AS n FROM grillme_files WHERE session = {:s}").
		Bind(dbx.Params{"s": session}).One(&have)
	var out []FileRef
	var claimed []*core.Record
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		r, err := app.FindRecordById("grillme_files", id)
		if err != nil || r.GetString("owner") != auth.Id {
			return nil, i18n.Errorf("a file no longer exists: attach it again")
		}
		if s := r.GetString("session"); s != "" && s != session {
			return nil, i18n.Errorf("“%s” belongs to another session", r.GetString("name"))
		}
		if r.GetString("kind") == "audio" && strings.TrimSpace(r.GetString("transcript")) == "" {
			return nil, i18n.Errorf("“%s” is still being transcribed", r.GetString("name"))
		}
		if r.GetString("session") == "" {
			have.N++
		}
		claimed = append(claimed, r)
	}
	if have.N > maxFiles {
		return nil, i18n.Errorf("a session carries up to %d files", maxFiles)
	}
	for _, r := range claimed {
		r.Set("session", session)
		if err := app.Save(r); err != nil {
			return nil, err
		}
		out = append(out, fileRef(r))
	}
	return out, nil
}

// imagePart is a file's image as part of a message: reduced like an
// attachment (bubble.ForModel), as a data URL. Empty if it is gone or cannot be
// read: the message's text still arrives.
func imagePart(app core.App, id string) (Part, bool) {
	r, err := app.FindRecordById("grillme_files", id)
	if err != nil {
		return Part{}, false
	}
	a, err := bubble.RecordFile(app, r, r.GetString("file"))
	if err != nil {
		return Part{}, false
	}
	body, mime, ok := bubble.ForModel(a)
	if !ok {
		return Part{}, false
	}
	return Part{Type: "image_url", ImageURL: &ImageURL{
		URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(body)}}, true
}
