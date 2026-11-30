// Package skilldist serves the agent skills and the optional native setup.
package skilldist

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/bwdist"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

//go:embed SKILL.md
var skill string

//go:embed LEAD.md
var leadSkill string

//go:embed install.sh
var script string

func installer(base string) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	return strings.NewReplacer(
		"{{SKILL_MD}}", strings.TrimSuffix(skill, "\n"), "{{LEAD_MD}}", strings.TrimSuffix(leadSkill, "\n"),
		"{{GRILL_MD}}", strings.TrimSuffix(prompts.GrillSkill(), "\n"),
		"{{COLLECT_MD}}", strings.TrimSuffix(prompts.CollectSkill(), "\n"),
		"{{BASE_URL}}", quote(base), "{{NATIVE_FILES}}", quote(strings.Join(bwdist.Files(), " ")),
	).Replace(script)
}

func archive(name, markdown string) ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	f, err := z.Create(name + "/SKILL.md")
	if err != nil {
		return nil, err
	}
	if _, err := f.Write([]byte(markdown)); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Register mounts the shell installer and the portable archive for chat apps.
func Register(app core.App) {
	skills := []struct {
		name, title string
		markdown    func() string
	}{
		{"bubble-work", "Operator · bubble-work", func() string { return skill }},
		{"bubble-work-lead", "Lead · bubble-work-lead", func() string { return leadSkill }},
		{"bubble-work-grill", "Grill Me · bubble-work-grill", prompts.GrillSkill},
		{"collect", "Collect · /collect", prompts.CollectSkill},
	}
	for _, s := range skills {
		bubble.RegisterSkillPrompt(s.name, s.title, s.markdown)
	}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/skill/install.sh", func(e *core.RequestEvent) error {
			e.Response.Header().Set("Content-Disposition", `attachment; filename="install-bubble-skill.sh"`)
			e.Response.Header().Set("Cache-Control", "no-cache")
			return e.Blob(http.StatusOK, "text/x-shellscript; charset=utf-8", []byte(installer(bubble.BaseURL(e.App, e.Request))))
		})
		for _, s := range skills {
			se.Router.GET("/skill/"+s.name+".zip", func(e *core.RequestEvent) error {
				bundle, err := archive(s.name, s.markdown())
				if err != nil {
					return err
				}
				e.Response.Header().Set("Content-Disposition", `attachment; filename="`+s.name+`.zip"`)
				e.Response.Header().Set("Cache-Control", "no-cache")
				return e.Blob(http.StatusOK, "application/zip", bundle)
			})
		}
		return se.Next()
	})
}
