package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/jpeg" // a proxy that ignores output_format may answer a JPEG
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"golang.org/x/image/draw"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Images: the OpenAI-compatible `/images/generations` and `/images/edits`
// routes (gpt-image-2 through CLIProxyAPI). Project mascots are drawn with
// them. The proxy does not keep to the size asked (1024x1024 comes back as
// 1312x1199), so every image is made square here: its transparent margins
// trimmed, the drawing centred at a fixed share of a 1024 px side, as PNG.

// Imager draws images: the proxy's Client, or a fake in tests.
type Imager interface {
	// Generate draws an image from a prompt.
	Generate(ctx context.Context, model, prompt string) ([]byte, error)
	// Edit draws a new image from a PNG and a prompt that says what to change.
	Edit(ctx context.Context, model string, png []byte, prompt string) ([]byte, error)
}

const (
	// An image in base64 is a few MB; a 1024 px PNG with alpha can reach ~3 MB,
	// 4 MB in base64. The shared cap (8 MB) is for text.
	imageCap = 40 << 20
	// A drawing takes 20–60 s; beyond this it is a hung proxy.
	imageTimeout = 3 * time.Minute
	imageSize    = "1024x1024"
	// The side of every image, and how much of it the drawing fills by its
	// longer side, as the app's 3D icons.
	imageSide = 1024
	imageFill = 0.86
)

func (c Client) imageHTTP() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: imageTimeout}
}

// Generate draws an image from a prompt.
func (c Client) Generate(ctx context.Context, model, prompt string) ([]byte, error) {
	return c.generate(ctx, model, prompt, "")
}

// Probe draws one small, low-quality image: whether the proxy answers the
// image model at all (Settings → AI, "Check").
func (c Client) Probe(ctx context.Context, model string) error {
	_, err := c.generate(ctx, model, "A small blue dot.", "low")
	return err
}

func (c Client) generate(ctx context.Context, model, prompt, quality string) ([]byte, error) {
	body := map[string]any{
		"model": model, "prompt": prompt, "n": 1, "size": imageSize,
		"background": "transparent", "output_format": "png",
	}
	if quality != "" {
		body["quality"] = quality
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url("/images/generations"), bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.image(req)
}

// Edit draws a new image from a PNG and a prompt (multipart, the image in
// `image`).
func (c Client) Edit(ctx context.Context, model string, src []byte, prompt string) ([]byte, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range map[string]string{
		"model": model, "prompt": prompt, "n": "1", "size": imageSize,
		"background": "transparent", "output_format": "png",
	} {
		_ = w.WriteField(k, v)
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="image"; filename="mascot.png"`)
	h.Set("Content-Type", "image/png")
	part, err := w.CreatePart(h)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(src); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url("/images/edits"), &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	return c.image(req)
}

// image sends a request and decodes the first image of the answer.
func (c Client) image(req *http.Request) ([]byte, error) {
	req.Header.Set("Authorization", "Bearer "+c.Key)
	res, err := c.imageHTTP().Do(req)
	if err != nil {
		return nil, i18n.Errorf("could not reach the proxy: %v", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, imageCap))
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		return nil, proxyError(res.StatusCode, raw)
	}
	var out struct {
		Data []struct {
			B64 string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, i18n.Errorf("the proxy answered something that is not JSON: %v", err)
	}
	if len(out.Data) == 0 || out.Data[0].B64 == "" {
		return nil, i18n.Errorf("the proxy answered with no image")
	}
	img, err := base64.StdEncoding.DecodeString(out.Data[0].B64)
	if err != nil {
		return nil, i18n.Errorf("the proxy's image is not valid base64: %v", err)
	}
	return squarePNG(img)
}

// squarePNG reads what the proxy drew (PNG, or a JPEG from a proxy that
// ignores output_format), trims its transparent margins, and centres the
// drawing on a transparent square: imageSide px, the drawing filling
// imageFill of it by its longer side.
func squarePNG(b []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, i18n.Errorf("the proxy's image could not be read: %v", err)
	}
	box := opaqueBounds(src)
	if box.Empty() {
		box = src.Bounds()
	}
	scale := imageFill * imageSide / float64(max(box.Dx(), box.Dy()))
	w, h := int(float64(box.Dx())*scale+0.5), int(float64(box.Dy())*scale+0.5)
	at := image.Pt((imageSide-w)/2, (imageSide-h)/2)
	dst := image.NewNRGBA(image.Rect(0, 0, imageSide, imageSide))
	draw.CatmullRom.Scale(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}, src, box, draw.Over, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// opaqueBounds is the box around the pixels that show (alpha above a faint
// fringe); empty when none does.
func opaqueBounds(img image.Image) image.Rectangle {
	b := img.Bounds()
	x0, y0, x1, y1 := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0x0800 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x1 <= x0 {
		return image.Rectangle{}
	}
	return image.Rect(x0, y0, x1, y1)
}

// proxyError is a failed answer, in the proxy's own words when it gave some
// ("invalid api key", "model not found").
func proxyError(status int, raw []byte) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	msg := strings.TrimSpace(string(raw))
	if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
		msg = e.Error.Message
	}
	if r := []rune(msg); len(r) > 300 {
		msg = string(r[:300]) + "…"
	}
	return i18n.Errorf("the proxy answered %d: %s", status, msg)
}
