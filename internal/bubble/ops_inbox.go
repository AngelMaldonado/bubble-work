package bubble

import (
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Capture puts a note in the department's inbox. Mirrors
// `inbox_items.CreateRule` — anybody signed in — and stamps the author like a
// comment: nobody captures as somebody else.
//
// Capturing is NOT evidence. A note has no outcome and no output; the thread it
// becomes is what warms anything.
func Capture(app core.App, auth *core.Record, team, note string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, fmt.Errorf("a note needs something in it")
	}
	teamID, err := ResolveTeam(app, auth, team)
	if err != nil {
		return nil, err
	}
	if !InTeam(app, auth, teamID) {
		return nil, i18n.Errorf("an idea goes to the inbox of a team you are part of")
	}
	col, err := app.FindCollectionByNameOrId("inbox_items")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("note", note)
	r.Set("captured_by", auth.Id)
	r.Set("team", teamID)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return r, nil
}

// Idea is an inbox note. It is an IDEA: something someone captured and nobody
// has decided on. It is neither a thread nor a module, and it is not executed
// until a person decides to turn it into work.
type Idea struct {
	ID         string   `json:"id"`
	Team       string   `json:"team"`
	TeamName   string   `json:"team_name"`
	Note       string   `json:"note"`
	Body       string   `json:"body,omitempty"`
	Source     string   `json:"source"`
	From       string   `json:"from,omitempty"`
	CapturedBy string   `json:"captured_by"`
	Created    string   `json:"created"`
	Thread     string   `json:"thread,omitempty"`
	Bubble     string   `json:"bubble,omitempty"`
	Decided    bool     `json:"decided"`
	Files      []string `json:"files,omitempty"`
}

func ideaOf(app core.App, r *core.Record, full bool) Idea {
	src := r.GetString("source")
	if src == "" {
		src = "app"
	}
	by := ""
	if u, err := app.FindRecordById("users", r.GetString("captured_by")); err == nil {
		by = personName(u)
	}
	team := ""
	if t, err := app.FindRecordById("teams", r.GetString("team")); err == nil {
		team = t.GetString("name")
	}
	v := Idea{
		ID: r.Id, Team: r.GetString("team"), TeamName: team, Note: r.GetString("note"), Source: src, From: r.GetString("source_from"),
		CapturedBy: by, Created: r.GetDateTime("created").String(),
		Thread: r.GetString("thread"), Bubble: r.GetString("bubble"),
	}
	v.Decided = v.Thread != "" || v.Bubble != ""
	if full {
		v.Body = r.GetString("body")
		v.Files = r.GetStringSlice("files")
	}
	return v
}

// ideaFor mirrors `inbox_items.ViewRule`: whoever captured it, or a lead of its
// team. What comes in through a team's WhatsApp is captured by whoever turned
// that channel on, and belongs to that team.
func ideaFor(app core.App, auth *core.Record, id string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	r, err := app.FindRecordById("inbox_items", id)
	if err != nil || (r.GetString("captured_by") != auth.Id && !LeadsTeam(app, auth, r.GetString("team"))) {
		return nil, ErrDenied
	}
	return r, nil
}

// Ideas lists the inbox the person can see: their own, and that of the teams
// they lead. `team` limits to one team; `source` filters (`whatsapp`, `app`);
// `decided` includes those already turned into work.
func Ideas(app core.App, auth *core.Record, team, source string, decided bool) ([]Idea, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	params := dbx.Params{"me": auth.Id}
	scope := []string{"captured_by = {:me}"}
	for i, t := range LedTeams(app, auth) {
		k := fmt.Sprintf("t%d", i)
		params[k] = t
		scope = append(scope, "team = {:"+k+"}")
	}
	where := []string{"(" + strings.Join(scope, " || ") + ")"}
	if team != "" {
		id, err := ResolveTeam(app, auth, team)
		if err != nil {
			return nil, err
		}
		params["team"] = id
		where = append(where, "team = {:team}")
	}
	switch source {
	case "":
	case "app":
		where = append(where, "source = ''")
	default:
		where = append(where, "source = {:src}")
		params["src"] = source
	}
	if !decided {
		where = append(where, "thread = '' && bubble = ''")
	}
	rows, err := app.FindRecordsByFilter("inbox_items", strings.Join(where, " && "), "-created", 200, 0, params)
	if err != nil {
		return nil, err
	}
	out := make([]Idea, 0, len(rows))
	for _, r := range rows {
		out = append(out, ideaOf(app, r, false))
	}
	return out, nil
}

// IdeaRead fetches a whole idea: its text, its body and its files.
func IdeaRead(app core.App, auth *core.Record, id string) (Idea, error) {
	r, err := ideaFor(app, auth, id)
	if err != nil {
		return Idea{}, err
	}
	return ideaOf(app, r, true), nil
}

// IdeaCapture records an idea in the inbox of a team the person is part of
// (empty: their default team). Mirrors `inbox_items.CreateRule` and the hooks
// that sign `captured_by` and fill in `team`.
func IdeaCapture(app core.App, auth *core.Record, team, note, body string) (Idea, error) {
	if !isPersonAuth(auth) {
		return Idea{}, ErrNotAPerson
	}
	teamID, err := ResolveTeam(app, auth, team)
	if err != nil {
		return Idea{}, err
	}
	if !InTeam(app, auth, teamID) {
		return Idea{}, i18n.Errorf("an idea goes to the inbox of a team you are part of")
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return Idea{}, i18n.Errorf("an idea needs a text (`note`)")
	}
	col, err := app.FindCollectionByNameOrId("inbox_items")
	if err != nil {
		return Idea{}, err
	}
	r := core.NewRecord(col)
	r.Set("note", note)
	r.Set("body", body)
	r.Set("captured_by", auth.Id)
	r.Set("team", teamID)
	if err := app.Save(r); err != nil {
		return Idea{}, err
	}
	return ideaOf(app, r, true), nil
}

// IdeaUpdate corrects an idea's text. Mirrors `inbox_items.UpdateRule`.
func IdeaUpdate(app core.App, auth *core.Record, id string, note, body *string) (Idea, error) {
	r, err := ideaFor(app, auth, id)
	if err != nil {
		return Idea{}, err
	}
	if note != nil {
		if strings.TrimSpace(*note) == "" {
			return Idea{}, i18n.Errorf("an idea needs a text (`note`)")
		}
		r.Set("note", strings.TrimSpace(*note))
	}
	if body != nil {
		r.Set("body", *body)
	}
	if err := app.Save(r); err != nil {
		return Idea{}, err
	}
	return ideaOf(app, r, true), nil
}

// IdeaDecide records which work an idea became, as the app's triage does: the
// note is not deleted, it points to the thread or the module. Empty leaves it
// undecided again.
func IdeaDecide(app core.App, auth *core.Record, id, thread, bubble string) (Idea, error) {
	r, err := ideaFor(app, auth, id)
	if err != nil {
		return Idea{}, err
	}
	// An idea becomes work in ITS team: the context it was born in.
	same := func(wsTeam string) error {
		if wsTeam != r.GetString("team") {
			return i18n.Errorf("that idea belongs to another team: it becomes work in a project of its own team")
		}
		return nil
	}
	if thread != "" {
		_, ws, _, err := ThreadFor(app, auth, thread)
		if err != nil {
			return Idea{}, err
		}
		if err := same(ws.GetString("team")); err != nil {
			return Idea{}, err
		}
	}
	if bubble != "" {
		b, err := app.FindRecordById("bubbles", bubble)
		if err != nil {
			return Idea{}, ErrDenied
		}
		ws, _, err := WorkspaceFor(app, auth, b.GetString("workspace"))
		if err != nil {
			return Idea{}, err
		}
		if err := same(ws.GetString("team")); err != nil {
			return Idea{}, err
		}
	}
	r.Set("thread", thread)
	r.Set("bubble", bubble)
	if err := app.Save(r); err != nil {
		return Idea{}, err
	}
	return ideaOf(app, r, true), nil
}

// IdeaDelete discards an idea. Mirrors `inbox_items.DeleteRule`.
func IdeaDelete(app core.App, auth *core.Record, id string) error {
	r, err := ideaFor(app, auth, id)
	if err != nil {
		return err
	}
	return app.Delete(r)
}
