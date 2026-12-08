package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func b64Answer(img []byte) string {
	return `{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(img) + `"}]}`
}

// A generation is JSON: model, prompt, a square transparent PNG; the answer's
// b64_json comes back as a square PNG.
func TestImageGenerate(t *testing.T) {
	want := tinyPNG(t)
	var got map[string]any
	var path, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(b64Answer(want)))
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL + "/v1", Key: "k"}

	img, err := c.Generate(context.Background(), "gpt-image-2", "a fox")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(img)); err != nil || cfg.Width != imageSide || cfg.Height != imageSide {
		t.Errorf("the image comes back as a %d px square PNG: %+v %v", imageSide, cfg, err)
	}
	if path != "/v1/images/generations" || auth != "Bearer k" {
		t.Errorf("path %q, auth %q", path, auth)
	}
	for k, v := range map[string]any{"model": "gpt-image-2", "prompt": "a fox", "size": "1024x1024", "background": "transparent", "output_format": "png"} {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if _, ok := got["quality"]; ok {
		t.Errorf("a generation sets no quality: %v", got["quality"])
	}

	if err := c.Probe(context.Background(), "gpt-image-2"); err != nil || got["quality"] != "low" {
		t.Errorf("a probe is low quality: %v %v", got["quality"], err)
	}
}

// An edit is multipart: the fields and the PNG in `image`.
func TestImageEdit(t *testing.T) {
	src, want := tinyPNG(t), tinyPNG(t)
	fields := map[string]string{}
	var file []byte
	var fileType, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Error(err)
		}
		for k, v := range r.MultipartForm.Value {
			fields[k] = v[0]
		}
		f, h, err := r.FormFile("image")
		if err != nil {
			t.Error(err)
		} else {
			file, _ = io.ReadAll(f)
			fileType = h.Header.Get("Content-Type")
		}
		_, _ = w.Write([]byte(b64Answer(want)))
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, Key: "k"}

	img, err := c.Edit(context.Background(), "gpt-image-2", src, "give it a hat")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(img)); err != nil || cfg.Width != imageSide || path != "/images/edits" {
		t.Errorf("path %q, image %+v %v", path, cfg, err)
	}
	if !bytes.Equal(file, src) || fileType != "image/png" {
		t.Errorf("the source image: %d bytes, %q", len(file), fileType)
	}
	for k, v := range map[string]string{"model": "gpt-image-2", "prompt": "give it a hat", "background": "transparent", "size": "1024x1024"} {
		if fields[k] != v {
			t.Errorf("%s = %q, want %q", k, fields[k], v)
		}
	}
}

// The proxy's own sentence on a failure; no image, bad base64 and non-JSON are
// errors; a JPEG is turned into a PNG.
func TestImageAnswers(t *testing.T) {
	var status int
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, Key: "k"}
	gen := func() ([]byte, error) { return c.Generate(context.Background(), "m", "p") }

	status, body = 400, `{"error":{"message":"model gpt-image-1 is not supported"}}`
	if _, err := gen(); err == nil || !strings.Contains(err.Error(), "400: model gpt-image-1 is not supported") {
		t.Errorf("error mapping: %v", err)
	}
	status, body = 200, `{"data":[]}`
	if _, err := gen(); err == nil || !strings.Contains(err.Error(), "no image") {
		t.Errorf("no image: %v", err)
	}
	status, body = 200, `{"data":[{"b64_json":"%%%"}]}`
	if _, err := gen(); err == nil || !strings.Contains(err.Error(), "base64") {
		t.Errorf("bad base64: %v", err)
	}
	status, body = 200, `<html>`
	if _, err := gen(); err == nil || !strings.Contains(err.Error(), "not JSON") {
		t.Errorf("not JSON: %v", err)
	}

	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	status, body = 200, b64Answer(jb.Bytes())
	img, err := gen()
	if err != nil || !bytes.HasPrefix(img, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("a JPEG comes back as PNG: %v", err)
	}
}

// The proxy does not keep to the size asked: what it draws is trimmed of its
// transparent margins and centred on a square, filling imageFill of its side.
func TestSquarePNG(t *testing.T) {
	encode := func(img image.Image) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	read := func(b []byte) image.Image {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	fill := imageFill
	long := int(fill*imageSide + 0.5)

	// A wide drawing in a margin of transparency, off centre.
	src := image.NewNRGBA(image.Rect(0, 0, 1312, 1199))
	for y := 300; y < 500; y++ {
		for x := 100; x < 500; x++ {
			src.Set(x, y, color.NRGBA{B: 255, A: 255})
		}
	}
	out, err := squarePNG(encode(src))
	if err != nil {
		t.Fatal(err)
	}
	img := read(out)
	box := opaqueBounds(img)
	if img.Bounds().Dx() != imageSide || img.Bounds().Dy() != imageSide {
		t.Fatalf("size %v", img.Bounds())
	}
	if d := box.Dx() - long; d < -2 || d > 2 {
		t.Errorf("the longer side fills %d px, want ~%d", box.Dx(), long)
	}
	if d := box.Dy() - long/2; d < -2 || d > 2 {
		t.Errorf("the shorter side keeps the proportion: %d px, want ~%d", box.Dy(), long/2)
	}
	if l, r := box.Min.X, imageSide-box.Max.X; l-r < -2 || l-r > 2 {
		t.Errorf("centred across: %d left, %d right", l, r)
	}
	if top, bottom := box.Min.Y, imageSide-box.Max.Y; top-bottom < -2 || top-bottom > 2 {
		t.Errorf("centred down: %d above, %d below", top, bottom)
	}
	if _, _, _, a := img.At(2, 2).RGBA(); a != 0 {
		t.Errorf("the margin stays transparent: alpha %d", a)
	}

	// An opaque picture (no margins to trim) is padded, not cut.
	full := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	for i := range full.Pix {
		full.Pix[i] = 200
	}
	out, err = squarePNG(encode(full))
	if err != nil {
		t.Fatal(err)
	}
	if box := opaqueBounds(read(out)); box.Dx() < long-2 || box.Dx() > long+2 {
		t.Errorf("an opaque picture fills %d px across, want ~%d", box.Dx(), long)
	}
}
