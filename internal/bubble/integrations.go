package bubble

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
)

// Integrations: another system leaves work here deterministically.
//
// cuby.work is the first: its task proposals arrive as ideas in a team's Dump,
// and a task that becomes formal ensures its project, its bubble and its
// thread. On the other side, webhooks (webhooks.go) tell it when it finished.
//
// The caller is a PERSON: the account the integration writes here with
// ("cuby.work"), with its usual agent token. What it creates is signed by it,
// under the same rules as anybody; whoever asked for the work over there
// travels as `from`, like the sender of a WhatsApp. Rejected: a service token
// writing on behalf of each person, because here what is written is signed with
// the name of whoever wrote it.
//
// Everything is idempotent by (source, ref): retrying after a lost answer finds
// what was already created instead of opening another.

var sourceName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// IntegrationIdeaIn is a proposal arriving from outside.
type IntegrationIdeaIn struct {
	// Source names the system (`cuby`); Ref, the thing over there (`task:123`).
	Source string `json:"source"`
	Ref    string `json:"ref"`
	// Team: id or name; empty, the account's default team.
	Team string `json:"team"`
	Note string `json:"note"`
	Body string `json:"body"`
	// From: who asked for it over there, as it reads here.
	From string `json:"from"`
}

func checkSource(source, ref string) error {
	if !sourceName.MatchString(source) {
		return i18n.Errorf("`source` is the system's name: lowercase letters, digits and hyphens (e.g. `cuby`)")
	}
	if strings.TrimSpace(ref) == "" || len(ref) > 200 {
		return i18n.Errorf("`ref` says what the thing is over there, up to 200 characters")
	}
	return nil
}

// IntegrateIdea creates the idea, or updates the one that same ref already
// brought.
func IntegrateIdea(app core.App, auth *core.Record, in IntegrationIdeaIn) (Idea, bool, error) {
	if !isPersonAuth(auth) {
		return Idea{}, false, ErrNotAPerson
	}
	if err := checkSource(in.Source, in.Ref); err != nil {
		return Idea{}, false, err
	}
	teamID, err := ResolveTeam(app, auth, in.Team)
	if err != nil {
		return Idea{}, false, err
	}
	if !InTeam(app, auth, teamID) {
		return Idea{}, false, i18n.Errorf("an idea goes to the Dump of a team the account is part of")
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return Idea{}, false, i18n.Errorf("an idea needs a text (`note`)")
	}
	r, err := app.FindFirstRecordByFilter("dump_items",
		"team = {:t} && source = {:s} && source_ref = {:r}",
		dbx.Params{"t": teamID, "s": in.Source, "r": in.Ref})
	created := false
	if err != nil {
		col, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return Idea{}, false, err
		}
		r = core.NewRecord(col)
		r.Set("team", teamID)
		r.Set("captured_by", auth.Id)
		r.Set("source", in.Source)
		r.Set("source_ref", in.Ref)
		created = true
	}
	r.Set("note", note)
	r.Set("body", in.Body)
	r.Set("source_from", truncateText(strings.TrimSpace(in.From), 200))
	if err := app.Save(r); err != nil {
		return Idea{}, false, err
	}
	return ideaOf(app, auth, r, true), created, nil
}

// IntegrationWorkIn is a task that became formal over there: here its project,
// its bubble (optional) and its thread are ensured.
type IntegrationWorkIn struct {
	Source string `json:"source"`
	// Ref is the thread's: the task over there.
	Ref     string `json:"ref"`
	Team    string `json:"team"`
	Project struct {
		Ref  string `json:"ref"`
		Name string `json:"name"`
		// Slug, if given, adopts an existing project with that address.
		Slug string `json:"slug"`
	} `json:"project"`
	Bubble *struct {
		Ref     string `json:"ref"`
		Name    string `json:"name"`
		Outcome string `json:"outcome"`
	} `json:"bubble,omitempty"`
	Thread struct {
		Name string `json:"name"`
		// Body: the initial document; only written when the thread is created.
		Body string `json:"body"`
		// Assignees: by email; whoever does not see the project joins it, as
		// when assigning in the app. Nil leaves the assignees alone.
		Assignees *[]string `json:"assignees,omitempty"`
		Due       *string   `json:"due,omitempty"`
	} `json:"thread"`
	// Idea: the ref of the proposal that arrived earlier; it is marked as work.
	Idea string `json:"idea"`
}

// IntegrationWorkOut says what resulted and what was new.
type IntegrationWorkOut struct {
	Project struct {
		ID      string `json:"id"`
		Slug    string `json:"slug"`
		Name    string `json:"name"`
		Created bool   `json:"created"`
	} `json:"project"`
	Bubble *struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Created bool   `json:"created"`
	} `json:"bubble,omitempty"`
	Thread struct {
		ID      string `json:"id"`
		Seq     int    `json:"seq"`
		Name    string `json:"name"`
		URL     string `json:"url"`
		Created bool   `json:"created"`
	} `json:"thread"`
	// Idea: the id of the idea marked as work, if there was one.
	Idea string `json:"idea,omitempty"`
	// Unknown: emails of nobody here; the thread is left without them.
	Unknown []string `json:"unknown,omitempty"`
}

// findRef: the id here of a thing over there, or empty.
func findRef(app core.App, source, kind, ref string) string {
	r, err := app.FindFirstRecordByFilter("external_refs",
		"source = {:s} && kind = {:k} && ref = {:r}", dbx.Params{"s": source, "k": kind, "r": ref})
	if err != nil {
		return ""
	}
	return r.GetString("target")
}

func saveRef(app core.App, source, kind, ref, target, workspace string) error {
	col, err := app.FindCollectionByNameOrId("external_refs")
	if err != nil {
		return err
	}
	r := core.NewRecord(col)
	r.Set("source", source)
	r.Set("kind", kind)
	r.Set("ref", ref)
	r.Set("target", target)
	r.Set("workspace", workspace)
	return app.Save(r)
}

// IntegrateWork ensures the project, bubble and thread of an outside task.
func IntegrateWork(app core.App, auth *core.Record, t *tree.Tree, base string, in IntegrationWorkIn) (IntegrationWorkOut, error) {
	var out IntegrationWorkOut
	if !isPersonAuth(auth) {
		return out, ErrNotAPerson
	}
	if err := checkSource(in.Source, in.Ref); err != nil {
		return out, err
	}
	if strings.TrimSpace(in.Project.Ref) == "" && strings.TrimSpace(in.Project.Slug) == "" {
		return out, i18n.Errorf("the project needs a `ref` or a `slug`")
	}
	teamID, err := ResolveTeam(app, auth, in.Team)
	if err != nil {
		return out, err
	}

	// The project: that ref's; otherwise that slug's; otherwise a new one.
	var ws *core.Record
	var repo string
	if in.Project.Ref != "" {
		if id := findRef(app, in.Source, "project", in.Project.Ref); id != "" {
			if ws, repo, err = WorkspaceFor(app, auth, id); err != nil {
				return out, err
			}
		}
	}
	if ws == nil && in.Project.Slug != "" {
		if found, r, err := WorkspaceFor(app, auth, in.Project.Slug); err == nil {
			ws, repo = found, r
		}
	}
	if ws == nil {
		name := strings.TrimSpace(in.Project.Name)
		if name == "" {
			return out, i18n.Errorf("creating the project needs its `name`")
		}
		created, err := CreateWorkspace(app, auth, name, in.Project.Slug, teamID)
		if err != nil {
			return out, err
		}
		if ws, repo, err = WorkspaceFor(app, auth, created.Id); err != nil {
			return out, err
		}
		out.Project.Created = true
	}
	if ws.GetString("team") != teamID {
		return out, i18n.Errorf("the project %q belongs to another team", ws.GetString("slug"))
	}
	if in.Project.Ref != "" && findRef(app, in.Source, "project", in.Project.Ref) == "" {
		if err := saveRef(app, in.Source, "project", in.Project.Ref, ws.Id, ws.Id); err != nil {
			return out, err
		}
	}
	out.Project.ID, out.Project.Slug, out.Project.Name = ws.Id, ws.GetString("slug"), ws.GetString("name")

	// The bubble, if asked for: that ref's, or a new one.
	bubbleID := ""
	if in.Bubble != nil {
		b := in.Bubble
		if strings.TrimSpace(b.Ref) == "" {
			return out, i18n.Errorf("the bubble needs a `ref`")
		}
		out.Bubble = &struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Created bool   `json:"created"`
		}{}
		if id := findRef(app, in.Source, "bubble", b.Ref); id != "" {
			if r, err := app.FindRecordById("bubbles", id); err == nil && r.GetString("workspace") == ws.Id {
				bubbleID = r.Id
				out.Bubble.Name = r.GetString("name")
			}
		}
		if bubbleID == "" {
			r, err := CreateBubble(app, auth, ws, b.Name, b.Outcome)
			if err != nil {
				return out, err
			}
			if err := saveRef(app, in.Source, "bubble", b.Ref, r.Id, ws.Id); err != nil {
				return out, err
			}
			bubbleID = r.Id
			out.Bubble.Name = r.GetString("name")
			out.Bubble.Created = true
		}
		out.Bubble.ID = bubbleID
	}

	// The thread: that ref's, or a new one with its initial document.
	var th *core.Record
	if id := findRef(app, in.Source, "thread", in.Ref); id != "" {
		if r, _, _, err := ThreadFor(app, auth, id); err == nil {
			th = r
		}
	}
	if th == nil {
		th, err = CreateThread(app, auth, ws, in.Thread.Name, bubbleID)
		if err != nil {
			return out, err
		}
		if err := saveRef(app, in.Source, "thread", in.Ref, th.Id, ws.Id); err != nil {
			return out, err
		}
		if body := in.Thread.Body; strings.TrimSpace(body) != "" {
			_, err := Apply(app, auth, t, ws, repo, th.GetString("doc_path"), th.GetString("name"),
				Patch{Base: tree.Hash(""), Content: &body, Message: "desde " + in.Source})
			if err != nil {
				return out, err
			}
		}
		out.Thread.Created = true
	}

	// Assignees and due date: set every time they come, so repeating the call
	// leaves the same.
	edit := ThreadEdit{Due: in.Thread.Due}
	if in.Thread.Assignees != nil {
		ids := []string{}
		for _, email := range *in.Thread.Assignees {
			email = strings.TrimSpace(strings.ToLower(email))
			if email == "" {
				continue
			}
			u, err := app.FindAuthRecordByEmail("users", email)
			if err != nil || !u.GetDateTime("deleted_at").IsZero() {
				out.Unknown = append(out.Unknown, email)
				continue
			}
			ids = append(ids, u.Id)
		}
		edit.Assignees = &ids
	}
	if edit.Assignees != nil || edit.Due != nil {
		if th, err = SetThread(app, auth, th.Id, edit); err != nil {
			return out, err
		}
	}
	out.Thread.ID, out.Thread.Seq, out.Thread.Name = th.Id, th.GetInt("seq"), th.GetString("name")
	out.Thread.URL = strings.TrimRight(base, "/") + fmt.Sprintf("/w/%s/t/%d", ws.GetString("slug"), th.GetInt("seq"))

	// The proposal that arrived earlier: now it points at its thread.
	if in.Idea != "" {
		idea, err := app.FindFirstRecordByFilter("dump_items",
			"team = {:t} && source = {:s} && source_ref = {:r}",
			dbx.Params{"t": teamID, "s": in.Source, "r": in.Idea})
		if err == nil {
			if _, err := IdeaDecide(app, auth, idea.Id, th.Id, ""); err != nil {
				return out, err
			}
			out.Idea = idea.Id
		}
	}
	return out, nil
}

func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func registerIntegrations(app core.App, t *tree.Tree) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		fail := func(e *core.RequestEvent, err error) error {
			if errors.Is(err, ErrDenied) {
				msg := i18n.Errorf("it does not exist or you do not see it")
				return e.NotFoundError(msg.Error(), msg)
			}
			return e.BadRequestError(err.Error(), err)
		}
		se.Router.POST("/api/integrations/ideas", func(e *core.RequestEvent) error {
			var in IntegrationIdeaIn
			if err := e.BindBody(&in); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			idea, created, err := IntegrateIdea(e.App, e.Auth, in)
			if err != nil {
				return fail(e, err)
			}
			status := http.StatusOK
			if created {
				status = http.StatusCreated
			}
			return e.JSON(status, map[string]any{"idea": idea, "created": created})
		}).Bind(apis.RequireAuth("users"))

		se.Router.POST("/api/integrations/work", func(e *core.RequestEvent) error {
			var in IntegrationWorkIn
			if err := e.BindBody(&in); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			out, err := IntegrateWork(e.App, e.Auth, t, BaseURL(e.App, e.Request), in)
			if err != nil {
				return fail(e, err)
			}
			return e.JSON(http.StatusOK, out)
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}
