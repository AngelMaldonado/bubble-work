package bubble

import (
	"net/http"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Thread templates: named starting documents a team lead writes for the team.
// A new thread starts from the team's default unless whoever creates it picks
// another or `none`. Nothing checks the document against its template later.

// Template is a thread template as people and agents read it.
type Template struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Body     string `json:"body"`
	Default  bool   `json:"is_default"`
	Position int    `json:"position"`
}

// TemplateNone is the choice that starts a thread blank.
const TemplateNone = "none"

func templateOf(r *core.Record) Template {
	return Template{ID: r.Id, Name: r.GetString("name"), Body: r.GetString("body"),
		Default: r.GetBool("is_default"), Position: r.GetInt("position")}
}

// TeamTemplates lists a team's templates; anyone in the team reads them.
func TeamTemplates(app core.App, auth *core.Record, team string) ([]Template, error) {
	if !InTeam(app, auth, team) {
		return nil, ErrDenied
	}
	rows, err := app.FindRecordsByFilter("thread_templates", "team = {:t}", "position,name", 0, 0, dbx.Params{"t": team})
	if err != nil {
		return nil, err
	}
	out := make([]Template, 0, len(rows))
	for _, r := range rows {
		out = append(out, templateOf(r))
	}
	return out, nil
}

// TemplateIn is what a lead writes.
type TemplateIn struct {
	Name    string `json:"name"`
	Body    string `json:"body"`
	Default bool   `json:"is_default"`
}

// SaveTemplate creates (empty id) or replaces a team template. Only a lead of
// the team. Making one the default unsets the others.
func SaveTemplate(app core.App, auth *core.Record, team, id string, in TemplateIn) (Template, error) {
	if err := ActOrRoot(app, auth).On(team).LeadOrDenied().Err(); err != nil {
		return Template{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || strings.EqualFold(in.Name, TemplateNone) {
		return Template{}, i18n.Errorf("a template needs a name (and cannot be called «%s»)", TemplateNone)
	}
	var r *core.Record
	if id != "" {
		var err error
		if r, err = app.FindRecordById("thread_templates", id); err != nil || r.GetString("team") != team {
			return Template{}, ErrDenied
		}
	} else {
		col, err := app.FindCollectionByNameOrId("thread_templates")
		if err != nil {
			return Template{}, err
		}
		r = core.NewRecord(col)
		r.Set("team", team)
		n, _ := app.CountRecords("thread_templates", dbx.HashExp{"team": team})
		r.Set("position", n+1)
	}
	r.Set("name", in.Name)
	r.Set("body", in.Body)
	r.Set("is_default", in.Default)
	err := app.RunInTransaction(func(tx core.App) error {
		if in.Default {
			if _, err := tx.DB().NewQuery("UPDATE thread_templates SET is_default = FALSE WHERE team = {:t} AND id != {:id}").
				Bind(dbx.Params{"t": team, "id": r.Id}).Execute(); err != nil {
				return err
			}
		}
		return tx.Save(r)
	})
	if err != nil {
		return Template{}, err
	}
	return templateOf(r), nil
}

// DeleteTemplate removes a template. Only a lead of its team.
func DeleteTemplate(app core.App, auth *core.Record, id string) error {
	r, err := app.FindRecordById("thread_templates", id)
	if err != nil {
		return ErrDenied
	}
	if err := ActOrRoot(app, auth).On(r.GetString("team")).LeadOrDenied().Err(); err != nil {
		return err
	}
	return app.Delete(r)
}

// pickTemplate resolves a choice for a team: empty is the default (nil if the
// team has none), `none` is nil, anything else a name or an id.
func pickTemplate(app core.App, team, choice string) (*core.Record, error) {
	choice = strings.TrimSpace(choice)
	if strings.EqualFold(choice, TemplateNone) || team == "" {
		return nil, nil
	}
	rows, err := app.FindRecordsByFilter("thread_templates", "team = {:t}", "position,name", 0, 0, dbx.Params{"t": team})
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, r := range rows {
		if choice == "" && r.GetBool("is_default") {
			return r, nil
		}
		if choice != "" && (r.Id == choice || strings.EqualFold(r.GetString("name"), choice)) {
			return r, nil
		}
		names = append(names, r.GetString("name"))
	}
	if choice == "" {
		return nil, nil
	}
	return nil, i18n.Errorf("the team has no template %q; it has: %s (or %s)", choice, strings.Join(names, ", "), TemplateNone)
}

// StartFromTemplate writes a new thread's first document from a template of
// its team, if there is one to use. It returns the template's name ("" when
// the thread starts blank). `{{name}}` in the body becomes the thread's name.
func StartFromTemplate(app core.App, auth *core.Record, t *tree.Tree, th *core.Record, choice string) (string, error) {
	ws, repo, err := WorkspaceFor(app, auth, th.GetString("workspace"))
	if err != nil {
		return "", err
	}
	tpl, err := pickTemplate(app, ws.GetString("team"), choice)
	if err != nil || tpl == nil || strings.TrimSpace(tpl.GetString("body")) == "" {
		return "", err
	}
	body := strings.ReplaceAll(tpl.GetString("body"), "{{name}}", th.GetString("name"))
	if err := writeFirstDoc(app, auth, t, ws, repo, th, body, "plantilla: "+tpl.GetString("name")); err != nil {
		return "", err
	}
	return tpl.GetString("name"), nil
}

// StartWithDocument writes a new thread's first document from what its
// creator wrote, instead of a template: the brief and checks in the same call
// that opens the thread.
func StartWithDocument(app core.App, auth *core.Record, t *tree.Tree, th *core.Record, body string) error {
	ws, repo, err := WorkspaceFor(app, auth, th.GetString("workspace"))
	if err != nil {
		return err
	}
	return writeFirstDoc(app, auth, t, ws, repo, th, body, th.GetString("name"))
}

// writeFirstDoc writes a thread's document only while nobody has written it.
func writeFirstDoc(app core.App, auth *core.Record, t *tree.Tree, ws *core.Record, repo string, th *core.Record, body, message string) error {
	path := th.GetString("doc_path")
	if path == "" {
		fresh, err := app.FindRecordById("threads", th.Id)
		if err != nil {
			return err
		}
		path = fresh.GetString("doc_path")
	}
	// Only a document nobody has written yet: this never overwrites.
	base := ""
	if doc, err := ReadDoc(app, t, ws, repo, path); err == nil {
		if strings.TrimSpace(doc.Content) != "" {
			return nil
		}
		base = doc.Hash
	}
	_, err := Apply(app, auth, t, ws, repo, path, message, Patch{Base: base, Content: &body})
	return err
}

func registerTemplates(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		person := apis.RequireAuth("users")
		se.Router.GET("/api/teams/{id}/templates", func(e *core.RequestEvent) error {
			ts, err := TeamTemplates(e.App, e.Auth, e.Request.PathValue("id"))
			if err != nil {
				return Fail(e, err)
			}
			return e.JSON(http.StatusOK, map[string]any{"templates": ts})
		}).Bind(person)

		se.Router.POST("/api/teams/{id}/templates", func(e *core.RequestEvent) error {
			var in TemplateIn
			if err := e.BindBody(&in); err != nil {
				return e.BadRequestError("", err)
			}
			t, err := SaveTemplate(e.App, e.Auth, e.Request.PathValue("id"), "", in)
			if err != nil {
				return Fail(e, err)
			}
			return e.JSON(http.StatusOK, t)
		}).Bind(person)

		se.Router.PATCH("/api/templates/{id}", func(e *core.RequestEvent) error {
			r, err := e.App.FindRecordById("thread_templates", e.Request.PathValue("id"))
			if err != nil {
				return e.NotFoundError("", nil)
			}
			var in TemplateIn
			if err := e.BindBody(&in); err != nil {
				return e.BadRequestError("", err)
			}
			t, err := SaveTemplate(e.App, e.Auth, r.GetString("team"), r.Id, in)
			if err != nil {
				return Fail(e, err)
			}
			return e.JSON(http.StatusOK, t)
		}).Bind(person)

		se.Router.DELETE("/api/templates/{id}", func(e *core.RequestEvent) error {
			if err := DeleteTemplate(e.App, e.Auth, e.Request.PathValue("id")); err != nil {
				return Fail(e, err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(person)
		return se.Next()
	})
}
