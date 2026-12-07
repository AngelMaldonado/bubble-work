package apitest_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// A project's mascot through its routes: Settings → AI's image model and its
// check, drawing, the variants, choosing, the sidebar's expanded relation and
// the files themselves. Members read; only who may rename the project draws;
// nobody writes the choice on the record; nothing is an event.
func TestProjectAvatarRoutes(t *testing.T) {
	s := boot(t)
	_, lead := s.person("mascot-lead@bubble.test", "Lead", "lead")
	beaID, bea := s.person("mascot-bea@bubble.test", "Bea", "member")

	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	img.Set(2, 2, color.NRGBA{B: 200, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	answer := `{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(b.Bytes()) + `"}]}`
	// Atomic: the four variants are drawn in parallel.
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, answer)
	}))
	defer proxy.Close()

	cfg := s.obj(200, "POST", "/api/ai/config", lead, map[string]any{"base_url": proxy.URL, "api_key": "test-only", "model": "m", "image_model": "gpt-image-2"})
	if cfg["image_model"] != "gpt-image-2" || cfg["images"] != true {
		t.Fatalf("config: %v", cfg)
	}
	if got := s.obj(200, "GET", "/api/ai/config", bea, nil); got["images"] != true || got["image_model"] != nil {
		t.Errorf("a member reads whether there are images, not the model: %v", got)
	}
	if got := s.obj(200, "POST", "/api/ai/test-image", lead, map[string]any{}); got["ok"] != true || calls.Load() != 1 {
		t.Errorf("check: %v, %d calls", got, calls.Load())
	}
	if c := s.code("POST", "/api/ai/test-image", bea, map[string]any{}); c != 403 {
		t.Errorf("a member checks the image model: %d", c)
	}

	ws := s.obj(200, "POST", "/api/collections/workspaces/records", lead, map[string]any{"name": "Falcon", "slug": "falcon"})["id"].(string)
	s.obj(200, "POST", "/api/collections/memberships/records", s.su, map[string]any{"workspace": ws, "user": beaID, "role": "member"})
	events := s.count("events", "id != ''")

	// Drawing is a job: the iteration comes back at once, the picture later.
	first := s.obj(200, "POST", "/api/workspaces/"+ws+"/avatars", lead, map[string]any{})
	id, _ := first["id"].(string)
	if id == "" || first["job"] != "draw" || first["base"] != "" {
		t.Fatalf("drawing: %v", first)
	}
	if c := s.code("POST", "/api/workspaces/"+ws+"/avatars", bea, map[string]any{}); c != 403 {
		t.Errorf("a member draws: %d", c)
	}
	// settled is the list once the drawings in the background are done.
	settled := func(who string) (map[string]any, map[string]any) {
		bubble.WaitAvatarJobs()
		got := s.obj(200, "GET", "/api/workspaces/"+ws+"/avatars", who, nil)
		its := got["iterations"].([]any)
		if len(its) != 1 {
			t.Fatalf("%d iterations", len(its))
		}
		return got, its[0].(map[string]any)
	}
	got, it := settled(bea)
	if got["can_edit"] != false || got["drawing"] != false || it["job"] != "" || it["base"] == "" {
		t.Errorf("a member's list: %v", got)
	}
	if c := s.code("POST", "/api/workspaces/"+ws+"/avatar", lead, map[string]any{"avatar": id}); c != 400 {
		t.Errorf("chose one without variants: %d", c)
	}
	if job := s.obj(200, "POST", "/api/avatars/"+id+"/variants", lead, nil); job["job"] != "variants" {
		t.Fatalf("variants: %v", job)
	}
	if _, it := settled(lead); len(it["variants"].(map[string]any)) != 4 || it["job"] != "" {
		t.Fatalf("variants drawn: %v", it)
	}
	// The record carries the job's state to whoever reads it (the sidebar).
	rec := s.obj(200, "GET", "/api/collections/project_avatars/records/"+id, bea, nil)
	if _, ok := rec["job"]; !ok || rec["job_started"] == "" {
		t.Errorf("the job on the record: %v", rec)
	}
	if got := s.obj(200, "POST", "/api/workspaces/"+ws+"/avatar", lead, map[string]any{"avatar": id}); got["chosen"] != id {
		t.Fatalf("chosen: %v", got)
	}
	if c := s.code("PATCH", "/api/collections/workspaces/records/"+ws, lead, map[string]any{"avatar": ""}); c == 200 {
		t.Errorf("the choice was written on the record")
	}

	// The sidebar: the workspaces list with the chosen one expanded, readable
	// by a member, and its files served.
	list := s.obj(200, "GET", "/api/collections/workspaces/records?expand=avatar", bea, nil)
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("bea sees %d projects", len(items))
	}
	exp, _ := items[0].(map[string]any)["expand"].(map[string]any)
	av, _ := exp["avatar"].(map[string]any)
	hot, _ := av["hot"].(string)
	if hot == "" {
		t.Fatalf("no expanded mascot: %v", items[0])
	}
	for _, q := range []string{"", "?thumb=64x64"} {
		if c := s.code("GET", "/api/files/project_avatars/"+id+"/"+hot+q, "", nil); c != 200 {
			t.Errorf("file %s%s: %d", hot, q, c)
		}
	}

	if n := s.count("events", "id != ''"); n != events {
		t.Errorf("mascots recorded %d events", n-events)
	}
}
