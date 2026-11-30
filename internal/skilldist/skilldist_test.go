package skilldist

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/prompts"
)

func TestDownloadsServeSameSkill(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	Register(app)
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	var handler http.Handler
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: router}, func(e *core.ServeEvent) error {
		mux, err := e.Router.BuildMux()
		handler = mux
		return err
	}); err != nil {
		t.Fatal(err)
	}
	get := func(path string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	sh := get("/skill/install.sh")
	for _, placeholder := range []string{"{{SKILL_MD}}", "{{LEAD_MD}}", "{{GRILL_MD}}", "{{COLLECT_MD}}", "{{BASE_URL}}", "{{NATIVE_FILES}}"} {
		if bytes.Contains(sh, []byte(placeholder)) {
			t.Fatalf("installer has an unexpanded placeholder: %s", placeholder)
		}
	}
	home := t.TempDir()
	config := filepath.Join(home, ".claude")
	for _, flag := range []string{"", "--with-collect", "--without-collect"} {
		args := []string{"-s", "--", "--preview", "--skills-only", "--operator-only"}
		if flag != "" {
			args = append(args, flag)
		}
		cmd := exec.Command("bash", append(args, "claude")...)
		cmd.Env = append(os.Environ(), "HOME="+home, "CLAUDE_CONFIG_DIR="+config, "NO_COLOR=1")
		cmd.Stdin = bytes.NewReader(sh)
		out, err := cmd.CombinedOutput()
		if err != nil || bytes.Contains(out, []byte(filepath.Join(config, "skills", "collect", "SKILL.md"))) != (flag == "--with-collect") {
			t.Fatalf("installer preview (collect flag %q): %v\n%s", flag, err, out)
		}
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatalf("preview wrote to the Claude directory: %v", err)
	}
	for name, skill := range map[string]string{"bubble-work": skill, "bubble-work-lead": leadSkill, "bubble-work-grill": prompts.GrillSkill(), "collect": prompts.CollectSkill()} {
		if !bytes.Contains(sh, []byte(skill)) {
			t.Fatalf("installer is missing %s", name)
		}
		bundle := get("/skill/" + name + ".zip")
		z, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
		if err != nil {
			t.Fatal(err)
		}
		f, err := z.Open(name + "/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil || string(body) != skill {
			t.Fatalf("%s archive does not match installer: %v", name, err)
		}
	}
}
