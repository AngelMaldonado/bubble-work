package grillme

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// Las imágenes y los audios de una sesión.
//
// Se suben ANTES de mandar el mensaje (la sesión del primer mensaje todavía no
// existe), sueltos y de quien los sube; al mandarse, se ligan a la sesión. El
// audio se transcribe en el NAVEGADOR (Whisper en un worker) y la transcripción
// llega con él: el servidor no transcribe nada, y al modelo le llega texto.
// Rechazado: transcribir en el servidor —por el proxy no se puede (sólo
// declara texto e imagen) y con un servicio aparte era una clave más—, y
// meter Whisper en el binario, que rompía el binario único.

const (
	maxFiles     = 10       // por sesión
	maxImageSize = 10 << 20 // una foto de un pizarrón cabe de sobra
	maxAudioSize = 25 << 20 // ~30 min de nota de voz comprimida
)

// FileRef es un archivo como lo guarda un mensaje y lo dibuja la pantalla.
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
		// Lo que graba MediaRecorder en Chrome es `audio/webm`, pero un .webm
		// subido a mano llega como video; con su transcripción, da igual.
		return "audio"
	}
	return ""
}

// upload guarda un archivo suelto de quien lo sube.
func upload(e *core.RequestEvent) error {
	if err := e.Request.ParseMultipartForm(maxAudioSize + (1 << 20)); err != nil {
		return e.BadRequestError("no se pudo leer el archivo", err)
	}
	f, h, err := e.Request.FormFile("file")
	if err != nil {
		return e.BadRequestError("falta el archivo", err)
	}
	defer f.Close()
	mime := h.Header.Get("Content-Type")
	kind := kindOf(mime)
	if kind == "" {
		return e.BadRequestError("sólo imágenes y audios", nil)
	}
	limit := int64(maxImageSize)
	if kind == "audio" {
		limit = maxAudioSize
	}
	if h.Size > limit {
		return e.BadRequestError(fmt.Sprintf("demasiado grande: hasta %d MB", limit>>20), nil)
	}
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return e.BadRequestError("no se pudo leer el archivo", err)
	}
	if int64(len(body)) > limit {
		return e.BadRequestError(fmt.Sprintf("demasiado grande: hasta %d MB", limit>>20), nil)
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

// ownFile es un archivo de quien pregunta.
func ownFile(e *core.RequestEvent) (*core.Record, error) {
	r, err := e.App.FindRecordById("grillme_files", e.Request.PathValue("id"))
	if err != nil || r.GetString("owner") != e.Auth.Id {
		return nil, e.NotFoundError("no existe", nil)
	}
	return r, nil
}

// transcribe guarda la transcripción que hizo el navegador.
func transcribe(e *core.RequestEvent) error {
	r, err := ownFile(e)
	if err != nil {
		return err
	}
	var body struct {
		Transcript string `json:"transcript"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("no se pudo leer", err)
	}
	r.Set("transcript", strings.TrimSpace(body.Transcript))
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, fileRef(r))
}

// dropFile quita un archivo que todavía no se mandó.
func dropFile(e *core.RequestEvent) error {
	r, err := ownFile(e)
	if err != nil {
		return err
	}
	if r.GetString("session") != "" {
		return e.BadRequestError("ya va en un mensaje: se borra con la sesión", nil)
	}
	if err := e.App.Delete(r); err != nil {
		return e.InternalServerError(err.Error(), err)
	}
	return e.NoContent(http.StatusNoContent)
}

// claim liga a la sesión los archivos de un mensaje: de quien manda, sueltos
// (o ya de esta sesión), dentro del tope, y los audios con su transcripción.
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
			return nil, fmt.Errorf("un archivo ya no existe: vuelve a adjuntarlo")
		}
		if s := r.GetString("session"); s != "" && s != session {
			return nil, fmt.Errorf("«%s» es de otra sesión", r.GetString("name"))
		}
		if r.GetString("kind") == "audio" && strings.TrimSpace(r.GetString("transcript")) == "" {
			return nil, fmt.Errorf("«%s» todavía se está transcribiendo", r.GetString("name"))
		}
		if r.GetString("session") == "" {
			have.N++
		}
		claimed = append(claimed, r)
	}
	if have.N > maxFiles {
		return nil, fmt.Errorf("una sesión lleva hasta %d archivos", maxFiles)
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

// imagePart es la imagen de un archivo como parte de un mensaje: reducida
// como un adjunto (bubble.ForModel), en data URL. Vacía si ya no está o no se
// puede leer: el texto del mensaje sigue llegando.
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
