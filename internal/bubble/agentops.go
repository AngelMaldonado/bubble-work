package bubble

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/fury"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

// What an agent can do besides writing documents: the ideas inbox, My space,
// pins, repositories and inventory, people, department changes, and the
// fields of a thread that are not its name.
//
// Same rules as the app: `app.Save` does not know the collections' rules, so
// each function says which rule it mirrors and checks it here.
// ADMINISTRATION (people, roles, tokens, memberships, channels, inventory
// access, prompts) stays in the app, by hand, on purpose.

// ---- people ---------------------------------------------------------------------

// Person is someone in the department, as an agent needs them to assign or
// set owners: their id, name and role. No email: none of that needs it and
// it has no reason to travel.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	Me   bool   `json:"me,omitempty"`
}

func personName(u *core.Record) string {
	for _, k := range []string{"display_name", "name"} {
		if n := strings.TrimSpace(u.GetString(k)); n != "" {
			return n
		}
	}
	return i18n.T(prompts.Lang(), "(no name)")
}

// People lists the active people. Mirrors `users.ListRule`: anyone signed in.
// With `project`, only those who see that project (whom it makes sense to
// assign or make owner); with `team`, those in that team.
func People(app core.App, auth *core.Record, project, team string) ([]Person, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	wsID := ""
	if project != "" {
		ws, _, err := WorkspaceFor(app, auth, project)
		if err != nil {
			return nil, err
		}
		wsID = ws.Id
	}
	teamID := ""
	if team != "" {
		id, err := ResolveTeam(app, auth, team)
		if err != nil {
			return nil, err
		}
		teamID = id
	}
	rows, err := app.FindRecordsByFilter("users", "deleted_at = ''", "display_name", 0, 0)
	if err != nil {
		return nil, err
	}
	out := make([]Person, 0, len(rows))
	for _, u := range rows {
		if wsID != "" && !canSee(app, u, wsID) {
			continue
		}
		if teamID != "" && !InTeam(app, u, teamID) {
			continue
		}
		out = append(out, Person{ID: u.Id, Name: personName(u), Role: u.GetString("role"), Me: u.Id == auth.Id})
	}
	return out, nil
}

// joinAssigned: assigning is inviting. Whoever becomes owner of a module or
// assignee of a thread and does not see the project joins it as a member (sees
// THAT project, nothing else of the team), as long as the assigner can invite:
// a lead of the project or of its team. If not, it is refused: assigning is
// not a door to skip who invites. Returns whom it added.
func joinAssigned(app core.App, auth *core.Record, ids []string, wsID string) ([]string, error) {
	joined := []string{}
	var col *core.Collection
	for _, id := range ids {
		u, err := app.FindRecordById("users", id)
		if err != nil || canSee(app, u, wsID) {
			continue
		}
		if IsSuperuser(auth) || !leadsWorkspace(app, auth, wsID) {
			return nil, i18n.Errorf("%s is not in this project, and only a lead of the project or of its team can invite them: ask them to invite them", personName(u))
		}
		if col == nil {
			if col, err = app.FindCollectionByNameOrId("memberships"); err != nil {
				return nil, err
			}
		}
		m := core.NewRecord(col)
		m.Set("workspace", wsID)
		m.Set("user", id)
		m.Set("role", "member")
		if err := app.Save(m); err != nil {
			return nil, err
		}
		joined = append(joined, personName(u))
	}
	return joined, nil
}

// assignedOnRequest does the same over the REST API (the UI): a people field
// (a module's `owners`, a thread's `assignees`) that brings in someone who does
// not see the project adds them, in the same transaction as the write.
func assignedOnRequest(field string) func(e *core.RecordRequestEvent) error {
	return func(e *core.RecordRequestEvent) error {
		if !isPersonAuth(e.Auth) {
			return e.Next()
		}
		before := map[string]bool{}
		if !e.Record.IsNew() {
			for _, id := range e.Record.Original().GetStringSlice(field) {
				before[id] = true
			}
		}
		fresh := []string{}
		for _, id := range e.Record.GetStringSlice(field) {
			if !before[id] {
				fresh = append(fresh, id)
			}
		}
		if len(fresh) == 0 {
			return e.Next()
		}
		return e.App.RunInTransaction(func(tx core.App) error {
			defer swapApp(e, tx)()
			if _, err := joinAssigned(tx, e.Auth, fresh, e.Record.GetString("workspace")); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.Next()
		})
	}
}

func peopleNamed(app core.App, ids []string) []Person {
	out := []Person{}
	for _, id := range ids {
		if u, err := app.FindRecordById("users", id); err == nil {
			out = append(out, Person{ID: u.Id, Name: personName(u), Role: u.GetString("role")})
		}
	}
	return out
}

// activePeople checks that each id is an active person.
func activePeople(app core.App, ids []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		u, err := app.FindRecordById("users", id)
		if err != nil || u.GetString("deleted_at") != "" {
			return nil, i18n.Errorf("there is no active person with id %q (people_list lists them)", id)
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// ---- inbox: ideas, not work -----------------------------------------------------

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

// ---- My space -------------------------------------------------------------------

// The 24 note colours, with their names, the same as
// `frontend/src/lib/projectColors.svelte.ts`.
var noteColors = map[string]string{
	"fresa": "#ffb8b8", "coral": "#ffc9c2", "mandarina": "#ffd0a8", "durazno": "#ffdfc4",
	"arena": "#efe3d0", "mostaza": "#f7e3a1", "limón": "#fff0b3", "crema": "#fff7dc",
	"lima": "#e4f2b8", "pistacho": "#d4ecb0", "salvia": "#cfe3cf", "menta": "#bcebd9",
	"agua": "#b8eee8", "cielo": "#bcecf5", "celeste": "#cfe6ff", "azul": "#c9dafc",
	"pervinca": "#d3d4fb", "lavanda": "#dfd3ff", "lila": "#f1d4f5", "orquídea": "#f6c9ea",
	"rosa": "#fbd1df", "chicle": "#ffc2d8", "niebla": "#e3e6ec", "piedra": "#d6d9e0",
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// NoteColorNames is the list of names `color` accepts, for the tools'
// descriptions.
func NoteColorNames() string {
	names := make([]string, 0, len(noteColors))
	for k := range noteColors {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

func noteColor(c string) (string, error) {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" || hexColor.MatchString(c) {
		return c, nil
	}
	if hex, ok := noteColors[c]; ok {
		return hex, nil
	}
	return "", i18n.Errorf("color %q: use a palette name (%s) or a #rrggbb", c, NoteColorNames())
}

// SpaceNote is a My space note: each person's private canvas.
type SpaceNote struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body,omitempty"`
	Color   string `json:"color,omitempty"`
	Project string `json:"project,omitempty"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

func spaceOf(r *core.Record) SpaceNote {
	return SpaceNote{
		ID: r.Id, Title: r.GetString("title"), Body: r.GetString("body"),
		Color: r.GetString("color"), Project: r.GetString("workspace"),
		X: r.GetInt("x"), Y: r.GetInt("y"), W: r.GetInt("w"), H: r.GetInt("h"),
	}
}

// SpaceEdit is the fields of a note that can change; nil = unchanged.
type SpaceEdit struct {
	Title, Body, Color, Project *string
	X, Y, W, H                  *int
}

// noteFor mirrors the rules of `personal_notes`: ONLY its owner, not even the
// global lead.
func noteFor(app core.App, auth *core.Record, id string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	r, err := app.FindRecordById("personal_notes", id)
	if err != nil || r.GetString("owner") != auth.Id {
		return nil, ErrDenied
	}
	return r, nil
}

func applySpace(app core.App, auth *core.Record, r *core.Record, in SpaceEdit) error {
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return i18n.Errorf("a note needs a title")
		}
		if len([]rune(t)) > 150 {
			return i18n.Errorf("the title is over 150 characters")
		}
		r.Set("title", t)
	}
	if in.Body != nil {
		r.Set("body", *in.Body)
	}
	if in.Color != nil {
		c, err := noteColor(*in.Color)
		if err != nil {
			return err
		}
		r.Set("color", c)
	}
	if in.Project != nil {
		ws := ""
		if *in.Project != "" {
			// Mirrors the rule: only a project the person sees.
			w, _, err := WorkspaceFor(app, auth, *in.Project)
			if err != nil {
				return err
			}
			ws = w.Id
		}
		r.Set("workspace", ws)
	}
	clamp := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	if in.X != nil {
		r.Set("x", clamp(*in.X, -1000000, 1000000))
	}
	if in.Y != nil {
		r.Set("y", clamp(*in.Y, -1000000, 1000000))
	}
	if in.W != nil {
		r.Set("w", clamp(*in.W, 180, 1200))
	}
	if in.H != nil {
		h := *in.H
		if h != 0 {
			h = clamp(h, 140, 1600)
		}
		r.Set("h", h)
	}
	return nil
}

// Space lists the caller's My space notes.
func Space(app core.App, auth *core.Record) ([]SpaceNote, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	rows, err := app.FindRecordsByFilter("personal_notes", "owner = {:me}", "-updated", 0, 0, dbx.Params{"me": auth.Id})
	if err != nil {
		return nil, err
	}
	out := make([]SpaceNote, 0, len(rows))
	for _, r := range rows {
		out = append(out, spaceOf(r))
	}
	return out, nil
}

// SpaceCreate creates a note. Without a position, it goes right of the existing ones.
func SpaceCreate(app core.App, auth *core.Record, in SpaceEdit) (SpaceNote, error) {
	if !isPersonAuth(auth) {
		return SpaceNote{}, ErrNotAPerson
	}
	if in.Title == nil {
		return SpaceNote{}, i18n.Errorf("a note needs a title")
	}
	col, err := app.FindCollectionByNameOrId("personal_notes")
	if err != nil {
		return SpaceNote{}, err
	}
	r := core.NewRecord(col)
	r.Set("owner", auth.Id)
	r.Set("w", 240)
	if in.X == nil || in.Y == nil {
		x, y := -120, -110
		if mine, err := Space(app, auth); err == nil && len(mine) > 0 {
			x, y = mine[0].X, mine[0].Y
			for _, n := range mine {
				w := n.W
				if w == 0 {
					w = 240
				}
				if n.X+w+40 > x {
					x = n.X + w + 40
				}
				if n.Y < y {
					y = n.Y
				}
			}
		}
		if in.X == nil {
			in.X = &x
		}
		if in.Y == nil {
			in.Y = &y
		}
	}
	if err := applySpace(app, auth, r, in); err != nil {
		return SpaceNote{}, err
	}
	if err := app.Save(r); err != nil {
		return SpaceNote{}, err
	}
	return spaceOf(r), nil
}

// SpaceUpdate changes a note.
func SpaceUpdate(app core.App, auth *core.Record, id string, in SpaceEdit) (SpaceNote, error) {
	r, err := noteFor(app, auth, id)
	if err != nil {
		return SpaceNote{}, err
	}
	if err := applySpace(app, auth, r, in); err != nil {
		return SpaceNote{}, err
	}
	if err := app.Save(r); err != nil {
		return SpaceNote{}, err
	}
	return spaceOf(r), nil
}

// SpaceMove is where a note ends up when arranging several.
type SpaceMove struct {
	Note string `json:"note"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    *int   `json:"w,omitempty"`
	H    *int   `json:"h,omitempty"`
}

// SpaceArrange arranges several notes at once: all or none.
func SpaceArrange(app core.App, auth *core.Record, moves []SpaceMove) ([]SpaceNote, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	if len(moves) == 0 {
		return nil, i18n.Errorf("`notes` is empty: there is nothing to arrange")
	}
	out := []SpaceNote{}
	err := app.RunInTransaction(func(tx core.App) error {
		for _, m := range moves {
			r, err := noteFor(tx, auth, m.Note)
			if err != nil {
				return i18n.Errorf("note %q: %v", m.Note, err)
			}
			x, y := m.X, m.Y
			if err := applySpace(tx, auth, r, SpaceEdit{X: &x, Y: &y, W: m.W, H: m.H}); err != nil {
				return err
			}
			if err := tx.Save(r); err != nil {
				return err
			}
			out = append(out, spaceOf(r))
		}
		return nil
	})
	return out, err
}

// SpaceDelete deletes a note (and what it had attached, in cascade).
func SpaceDelete(app core.App, auth *core.Record, id string) error {
	r, err := noteFor(app, auth, id)
	if err != nil {
		return err
	}
	return app.Delete(r)
}

// ---- thread pins ----------------------------------------------------------------

// Pins are PERSONAL shortcuts to threads, stored in each person's
// `prefs.value.thread_pins`. Mirrors `prefs`: only the owner.

func prefsOf(app core.App, auth *core.Record) (*core.Record, map[string]any, error) {
	r, err := app.FindFirstRecordByData("prefs", "user", auth.Id)
	if err != nil {
		col, err := app.FindCollectionByNameOrId("prefs")
		if err != nil {
			return nil, nil, err
		}
		r = core.NewRecord(col)
		r.Set("user", auth.Id)
	}
	value := map[string]any{}
	_ = r.UnmarshalJSONField("value", &value)
	return r, value, nil
}

func pinIDs(value map[string]any) []string {
	out := []string{}
	if list, ok := value["thread_pins"].([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok && len(s) == 15 {
				out = append(out, s)
			}
		}
	}
	return out
}

// Pin is a pinned thread, with what it takes to recognise it.
type Pin struct {
	Thread  string `json:"thread"`
	Name    string `json:"name"`
	Project string `json:"project"`
}

// Pins lists the caller's pins, in their order. Those of threads no longer
// reachable (or deleted) are left out.
func Pins(app core.App, auth *core.Record) ([]Pin, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	_, value, err := prefsOf(app, auth)
	if err != nil {
		return nil, err
	}
	out := []Pin{}
	for _, id := range pinIDs(value) {
		th, ws, _, err := ThreadFor(app, auth, id)
		if err != nil {
			continue
		}
		out = append(out, Pin{Thread: th.Id, Name: th.GetString("name"), Project: ws.GetString("slug")})
	}
	return out, nil
}

// SetPin pins or unpins a thread.
func SetPin(app core.App, auth *core.Record, thread string, pinned bool) ([]Pin, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	if pinned {
		if _, _, _, err := ThreadFor(app, auth, thread); err != nil {
			return nil, err
		}
	}
	r, value, err := prefsOf(app, auth)
	if err != nil {
		return nil, err
	}
	ids := []any{}
	for _, id := range pinIDs(value) {
		if id != thread {
			ids = append(ids, id)
		}
	}
	if pinned {
		ids = append(ids, thread)
	}
	value["thread_pins"] = ids
	r.Set("value", value)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	return Pins(app, auth)
}

// ---- repositories ---------------------------------------------------------------

// leadsWorkspace mirrors the write rule of `workspace_repos`: a lead of the
// project's team, or a lead of that project.
func leadsWorkspace(app core.App, auth *core.Record, wsID string) bool {
	if LeadsWorkspaceTeam(app, auth, wsID) {
		return true
	}
	if !isPersonAuth(auth) {
		return false
	}
	var n int
	err := app.DB().NewQuery(
		`SELECT COUNT(*) FROM memberships WHERE workspace = {:ws} AND user = {:u} AND role = 'lead'`).
		Bind(dbx.Params{"ws": wsID, "u": auth.Id}).Row(&n)
	return err == nil && n > 0
}

// RepoLink links a repository to a project.
func RepoLink(app core.App, auth *core.Record, ws *core.Record, raw, name string) (Repo, error) {
	if !leadsWorkspace(app, auth, ws.Id) {
		return Repo{}, i18n.Errorf("only a lead of the project (or the global lead) links repositories")
	}
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || strings.Trim(u.Path, "/") == "" {
		return Repo{}, i18n.Errorf("%q is not a repository URL", raw)
	}
	col, err := app.FindCollectionByNameOrId("workspace_repos")
	if err != nil {
		return Repo{}, err
	}
	r := core.NewRecord(col)
	r.Set("workspace", ws.Id)
	r.Set("url", raw)
	r.Set("name", strings.TrimSpace(name))
	if err := app.Save(r); err != nil {
		return Repo{}, err
	}
	return Repo{ID: r.Id, URL: raw, Name: r.GetString("name")}, nil
}

// RepoUnlink removes a linked repository.
func RepoUnlink(app core.App, auth *core.Record, id string) error {
	r, err := app.FindRecordById("workspace_repos", id)
	if err != nil {
		return ErrDenied
	}
	if _, _, err := WorkspaceFor(app, auth, r.GetString("workspace")); err != nil {
		return err
	}
	if !leadsWorkspace(app, auth, r.GetString("workspace")) {
		return i18n.Errorf("only a lead of the project (or the global lead) removes repositories")
	}
	return app.Delete(r)
}

// ---- inventory ------------------------------------------------------------------

// Writing the inventory mirrors `inventory_groups/items` Create/Update/Delete:
// only the global lead. Who sees it (`inventory_access`) is administration and
// stays in the app.

// InvEdit is the fields of a group or a thing; nil = unchanged.
type InvEdit struct {
	Group, Name, Provider, URL, Vault, Notes, Renews, Cost *string
}

func invLead(auth *core.Record) error {
	if !isGlobalLead(auth) {
		return i18n.Errorf("only the global lead writes the inventory")
	}
	return nil
}

func optURL(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", i18n.Errorf("`%s` must be an http(s) link, not %q", field, v)
	}
	return v, nil
}

func applyInv(app core.App, r *core.Record, in InvEdit, item bool) error {
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return i18n.Errorf("it needs a name")
		}
		r.Set("name", strings.TrimSpace(*in.Name))
	}
	if !item {
		if in.Notes != nil {
			r.Set("note", *in.Notes)
		}
		return nil
	}
	if in.Group != nil {
		if _, err := app.FindRecordById("inventory_groups", *in.Group); err != nil {
			return i18n.Errorf("there is no group %q (inventory_list lists them)", *in.Group)
		}
		r.Set("group", *in.Group)
	}
	if in.Provider != nil {
		r.Set("provider", strings.TrimSpace(*in.Provider))
	}
	if in.Cost != nil {
		r.Set("cost", strings.TrimSpace(*in.Cost))
	}
	if in.Notes != nil {
		r.Set("notes", *in.Notes)
	}
	for field, v := range map[string]*string{"url": in.URL, "vault": in.Vault} {
		if v == nil {
			continue
		}
		ok, err := optURL(field, *v)
		if err != nil {
			return err
		}
		r.Set(field, ok)
	}
	if in.Renews != nil {
		d := strings.TrimSpace(*in.Renews)
		if d == "" {
			r.Set("renews_at", "")
		} else {
			if !dayOnly.MatchString(d) {
				return i18n.Errorf("a date is a day: 2026-09-15, not %q", d)
			}
			r.Set("renews_at", d+" 00:00:00.000Z")
		}
	}
	return nil
}

// InvGroupSave creates (empty id) or changes an inventory group.
func InvGroupSave(app core.App, auth *core.Record, id string, in InvEdit) (*core.Record, error) {
	if err := invLead(auth); err != nil {
		return nil, err
	}
	var r *core.Record
	if id == "" {
		col, err := app.FindCollectionByNameOrId("inventory_groups")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		if in.Name == nil {
			return nil, i18n.Errorf("a group needs a name")
		}
	} else {
		found, err := app.FindRecordById("inventory_groups", id)
		if err != nil {
			return nil, ErrDenied
		}
		r = found
	}
	if err := applyInv(app, r, in, false); err != nil {
		return nil, err
	}
	return r, app.Save(r)
}

// InvGroupDelete deletes an EMPTY group. Deleting it with things inside would
// take them along in cascade, and that is not done without looking: first they
// are moved or deleted.
func InvGroupDelete(app core.App, auth *core.Record, id string) error {
	if err := invLead(auth); err != nil {
		return err
	}
	r, err := app.FindRecordById("inventory_groups", id)
	if err != nil {
		return ErrDenied
	}
	items, _ := app.FindAllRecords("inventory_items", dbx.HashExp{"group": id})
	if len(items) > 0 {
		return i18n.Errorf("the group has %d things: move or delete them first", len(items))
	}
	return app.Delete(r)
}

// InvItemSave creates (empty id) or changes an inventory thing.
func InvItemSave(app core.App, auth *core.Record, id string, in InvEdit) (*core.Record, error) {
	if err := invLead(auth); err != nil {
		return nil, err
	}
	var r *core.Record
	if id == "" {
		col, err := app.FindCollectionByNameOrId("inventory_items")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		if in.Name == nil || in.Group == nil {
			return nil, i18n.Errorf("an inventory thing needs `name` and `group`")
		}
	} else {
		found, err := app.FindRecordById("inventory_items", id)
		if err != nil {
			return nil, ErrDenied
		}
		r = found
	}
	if err := applyInv(app, r, in, true); err != nil {
		return nil, err
	}
	return r, app.Save(r)
}

// InvItemDelete deletes an inventory thing.
func InvItemDelete(app core.App, auth *core.Record, id string) error {
	if err := invLead(auth); err != nil {
		return err
	}
	r, err := app.FindRecordById("inventory_items", id)
	if err != nil {
		return ErrDenied
	}
	return app.Delete(r)
}

// ---- the whole thread -----------------------------------------------------------

// ThreadInfo is a thread's record card: everything that is not its document.
type ThreadInfo struct {
	ID        string      `json:"id"`
	Seq       int         `json:"seq"`
	Name      string      `json:"name"`
	Project   string      `json:"project"`
	Team      TeamRef     `json:"team"`
	Bubble    string      `json:"bubble,omitempty"`
	BubbleNm  string      `json:"bubble_name,omitempty"`
	State     string      `json:"state"`
	Group     string      `json:"state_group"`
	States    []StateView `json:"states"`
	Assignees []Person    `json:"assignees"`
	Labels    []string    `json:"labels"`
	// The tags from its document's frontmatter: changed by editing it.
	Tags      []string       `json:"tags"`
	Due       string         `json:"due_date,omitempty"`
	Priority  string         `json:"priority,omitempty"`
	Sequence  int            `json:"sequence,omitempty"`
	Relations []RelationView `json:"relations"`
	Evidence  []Evidence     `json:"evidence"`
	DocPath   string         `json:"doc_path"`
	Pinned    bool           `json:"pinned"`
	// The AI fury, if it is on and some rule fired (fury.go).
	Fury *fury.Verdict `json:"fury,omitempty"`
}

// StateView is a possible state of the project; `group` says what it means
// (backlog, unstarted, started, completed, cancelled).
type StateView struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}

type RelationView struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Thread string `json:"thread"`
	Name   string `json:"name"`
}

type Evidence struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// ThreadGet builds the record card of a thread the person reaches.
func ThreadGet(app core.App, auth *core.Record, id string) (ThreadInfo, error) {
	th, ws, _, err := ThreadFor(app, auth, id)
	if err != nil {
		return ThreadInfo{}, err
	}
	v := ThreadInfo{
		ID: th.Id, Seq: th.GetInt("seq"), Name: th.GetString("name"), Project: ws.GetString("slug"),
		Team:   TeamRefOf(app, ws.GetString("team")),
		Bubble: th.GetString("bubble"), Priority: th.GetString("priority"), Sequence: th.GetInt("sequence"),
		DocPath: th.GetString("doc_path"), Assignees: peopleNamed(app, th.GetStringSlice("assignees")),
		Labels: []string{}, Tags: append([]string{}, threadTags(th)...), Relations: []RelationView{}, Evidence: []Evidence{}, States: []StateView{},
	}
	if b, err := app.FindRecordById("bubbles", v.Bubble); err == nil {
		v.BubbleNm = b.GetString("name")
	}
	if st, err := app.FindRecordById("states", th.GetString("state")); err == nil {
		v.State, v.Group = st.GetString("name"), st.GetString("group")
	}
	if states, err := app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0, dbx.Params{"ws": ws.Id}); err == nil {
		for _, s := range states {
			v.States = append(v.States, StateView{Name: s.GetString("name"), Group: s.GetString("group")})
		}
	}
	for _, l := range th.GetStringSlice("labels") {
		if r, err := app.FindRecordById("labels", l); err == nil {
			v.Labels = append(v.Labels, r.GetString("name"))
		}
	}
	if d := th.GetDateTime("due_date"); !d.IsZero() {
		v.Due = d.String()[:10]
	}
	if rels, err := app.FindRecordsByFilter("thread_relations", "thread = {:t} || related = {:t}", "created", 0, 0, dbx.Params{"t": th.Id}); err == nil {
		for _, r := range rels {
			other, kind := r.GetString("related"), r.GetString("type")
			if other == th.Id {
				// The same row read from the other side.
				other = r.GetString("thread")
				switch kind {
				case "blocking":
					kind = "blocked_by"
				case "blocked_by":
					kind = "blocking"
				}
			}
			name := ""
			if o, err := app.FindRecordById("threads", other); err == nil {
				name = o.GetString("name")
			}
			v.Relations = append(v.Relations, RelationView{ID: r.Id, Type: kind, Thread: other, Name: name})
		}
	}
	if links, err := app.FindRecordsByFilter("thread_links", "thread = {:t}", "created", 0, 0, dbx.Params{"t": th.Id}); err == nil {
		for _, l := range links {
			v.Evidence = append(v.Evidence, Evidence{URL: l.GetString("url"), Title: l.GetString("title")})
		}
	}
	if _, value, err := prefsOf(app, auth); err == nil {
		for _, p := range pinIDs(value) {
			if p == th.Id {
				v.Pinned = true
			}
		}
	}
	v.Fury = ThreadFury(app, ws, th.Id)
	return v, nil
}

// setThreadMore applies what ThreadEdit brings besides name, module and
// priority. Mirrors `threads.UpdateRule`: any member.
func setThreadMore(app core.App, auth *core.Record, th, ws *core.Record, in ThreadEdit) (completed bool, err error) {
	if in.Assignees != nil {
		ids, err := activePeople(app, *in.Assignees)
		if err != nil {
			return false, err
		}
		if _, err := joinAssigned(app, auth, ids, ws.Id); err != nil {
			return false, err
		}
		th.Set("assignees", ids)
	}
	if in.Due != nil {
		d := strings.TrimSpace(*in.Due)
		if d == "" {
			th.Set("due_date", "")
		} else {
			if !dayOnly.MatchString(d) {
				return false, i18n.Errorf("a date is a day: 2026-09-15, not %q", d)
			}
			th.Set("due_date", d+" 00:00:00.000Z")
		}
	}
	if in.State != nil {
		want := strings.TrimSpace(*in.State)
		states, err := app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0, dbx.Params{"ws": ws.Id})
		if err != nil {
			return false, err
		}
		var hit *core.Record
		names := []string{}
		for _, s := range states {
			names = append(names, s.GetString("name"))
			if s.Id == want || strings.EqualFold(s.GetString("name"), want) {
				hit = s
			}
		}
		// A group works too (`review`, `started`, `committed`…): an agent should
		// not need to know what each workspace calls its states. The first
		// state of that group, by position.
		if hit == nil {
			group := strings.ToLower(want)
			if group == "committed" {
				group = "unstarted"
			}
			for _, s := range states {
				if s.GetString("group") == group {
					hit = s
					break
				}
			}
		}
		if hit == nil {
			return false, i18n.Errorf("the project has no state %q; it has: %s", want, strings.Join(names, ", "))
		}
		was := completedState(app, th.GetString("state"))
		th.Set("state", hit.Id)
		setActor(th, auth)
		completed = !was && hit.GetString("group") == "completed"
	}
	if in.Labels != nil {
		ids := []string{}
		for _, name := range *in.Labels {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			l, err := app.FindFirstRecordByFilter("labels", "workspace = {:ws} && name = {:n}", dbx.Params{"ws": ws.Id, "n": name})
			if err != nil {
				// Mirrors `labels.CreateRule`: any member creates a label.
				col, err := app.FindCollectionByNameOrId("labels")
				if err != nil {
					return false, err
				}
				l = core.NewRecord(col)
				l.Set("workspace", ws.Id)
				l.Set("name", name)
				if err := app.Save(l); err != nil {
					return false, err
				}
			}
			ids = append(ids, l.Id)
		}
		th.Set("labels", ids)
	}
	return completed, nil
}

// ThreadRelate records a relation between two threads the person reaches.
// Mirrors `thread_relations.CreateRule`.
func ThreadRelate(app core.App, auth *core.Record, thread, related, kind string) (RelationView, error) {
	switch kind {
	case "relates_to", "duplicate", "blocking", "blocked_by":
	default:
		return RelationView{}, i18n.Errorf("a relation is relates_to, duplicate, blocking or blocked_by, not %q", kind)
	}
	if thread == related {
		return RelationView{}, i18n.Errorf("a thread is not related to itself")
	}
	if _, _, _, err := ThreadFor(app, auth, thread); err != nil {
		return RelationView{}, err
	}
	other, _, _, err := ThreadFor(app, auth, related)
	if err != nil {
		return RelationView{}, err
	}
	if dup, err := app.FindFirstRecordByFilter("thread_relations",
		"(thread = {:a} && related = {:b}) || (thread = {:b} && related = {:a})", dbx.Params{"a": thread, "b": related}); err == nil {
		return RelationView{}, i18n.Errorf("those two threads are already related (%s, id %s); remove it first to change it", dup.GetString("type"), dup.Id)
	}
	col, err := app.FindCollectionByNameOrId("thread_relations")
	if err != nil {
		return RelationView{}, err
	}
	r := core.NewRecord(col)
	r.Set("thread", thread)
	r.Set("related", related)
	r.Set("type", kind)
	if err := app.Save(r); err != nil {
		return RelationView{}, err
	}
	return RelationView{ID: r.Id, Type: kind, Thread: related, Name: other.GetString("name")}, nil
}

// ThreadUnrelate removes a relation. Mirrors `thread_relations.DeleteRule`.
func ThreadUnrelate(app core.App, auth *core.Record, id string) error {
	r, err := app.FindRecordById("thread_relations", id)
	if err != nil {
		return ErrDenied
	}
	if _, _, _, err := ThreadFor(app, auth, r.GetString("thread")); err != nil {
		return err
	}
	return app.Delete(r)
}

// ---- sequence -------------------------------------------------------------------

// SetSequence puts a thread or a module in its team's sequence.
// Mirrors `threads.UpdateRule`: `sequence` is written by a lead of the team.
func SetSequence(app core.App, auth *core.Record, kind, id string, n int) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	if n < 0 {
		return nil, i18n.Errorf("the sequence is 0 (out) or a positive step")
	}
	var r *core.Record
	switch kind {
	case "thread":
		th, _, _, err := ThreadFor(app, auth, id)
		if err != nil {
			return nil, err
		}
		r = th
	case "bubble":
		b, err := app.FindRecordById("bubbles", id)
		if err != nil {
			return nil, ErrDenied
		}
		if _, _, err := WorkspaceFor(app, auth, b.GetString("workspace")); err != nil {
			return nil, err
		}
		r = b
	default:
		return nil, i18n.Errorf("give a `thread` or a `bubble`")
	}
	if !LeadsWorkspaceTeam(app, auth, r.GetString("workspace")) {
		return nil, i18n.Errorf("only a lead of the team orders its sequence")
	}
	r.Set("sequence", n)
	return r, app.Save(r)
}

// ---- department changes ---------------------------------------------------------

// Change is something that happened: a log event, with names.
type Change struct {
	At      string         `json:"at"`
	Kind    string         `json:"kind"`
	Warms   bool           `json:"warms"`
	Project string         `json:"project"`
	Team    string         `json:"team"`
	Thread  string         `json:"thread,omitempty"`
	Name    string         `json:"name,omitempty"`
	Actor   string         `json:"actor,omitempty"`
	Meta    map[string]any `json:"meta,omitempty"`
}

// Changes is what happened in the projects the person sees since `since`.
// Mirrors `events.ListRule`: the global lead, or each project's members.
func Changes(app core.App, auth *core.Record, since, project string, limit int) ([]Change, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	from := time.Now().UTC().Add(-24 * time.Hour)
	switch s := strings.TrimSpace(since); {
	case s == "":
	case s == "cycle":
		if t, err := time.Parse(time.RFC3339, sinceOf(app, "cycle")); err == nil {
			from = t
		}
	case dayOnly.MatchString(s):
		t, _ := time.Parse("2006-01-02", s)
		from = t
	default:
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, i18n.Errorf("`since` is a day (2026-10-12), an RFC 3339 date or «cycle», not %q", s)
		}
		from = t.UTC()
	}
	if limit < 1 || limit > 500 {
		limit = 200
	}
	wss := []*core.Record{}
	if project != "" {
		ws, _, err := WorkspaceFor(app, auth, project)
		if err != nil {
			return nil, err
		}
		wss = append(wss, ws)
	} else {
		all, err := app.FindAllRecords("workspaces")
		if err != nil {
			return nil, err
		}
		for _, w := range all {
			if canSee(app, auth, w.Id) {
				wss = append(wss, w)
			}
		}
	}
	out := []Change{}
	if len(wss) == 0 {
		return out, nil
	}
	slug := map[string]string{}
	teamName := map[string]string{}
	rows := []*core.Record{}
	at := from.Format("2006-01-02 15:04:05.000Z")
	for _, w := range wss {
		slug[w.Id] = w.GetString("slug")
		teamName[w.Id] = TeamRefOf(app, w.GetString("team")).Name
		part, err := app.FindRecordsByFilter("events", "at >= {:from} && workspace = {:ws}", "-at", limit, 0,
			dbx.Params{"from": at, "ws": w.Id})
		if err != nil {
			return nil, err
		}
		rows = append(rows, part...)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].GetDateTime("at").After(rows[j].GetDateTime("at")) })
	if len(rows) > limit {
		rows = rows[:limit]
	}
	names := map[string]string{}
	for _, e := range rows {
		c := Change{
			At: e.GetDateTime("at").String(), Kind: e.GetString("kind"), Project: slug[e.GetString("workspace")],
			Team: teamName[e.GetString("workspace")],
		}
		switch c.Kind {
		case EvDocumentChanged, EvThreadCreated, EvThreadCompleted, EvLinkAdded:
			c.Warms = true
		}
		if e.GetString("target_type") == "thread" {
			c.Thread = e.GetString("target")
			if _, ok := names[c.Thread]; !ok {
				if th, err := app.FindRecordById("threads", c.Thread); err == nil {
					names[c.Thread] = th.GetString("name")
				}
			}
			c.Name = names[c.Thread]
		}
		if u, err := app.FindRecordById("users", e.GetString("actor")); err == nil {
			c.Actor = personName(u)
		}
		meta := map[string]any{}
		if e.UnmarshalJSONField("meta", &meta) == nil && len(meta) > 0 {
			c.Meta = meta
		}
		out = append(out, c)
	}
	return out, nil
}

// ---- artifacts ------------------------------------------------------------------

// ArtifactsOf lists the caller's artifacts (or, with `all`, also those of the
// teams they lead), open ones first. The same list as
// `GET /api/artifacts`.
func ArtifactsOf(app core.App, auth *core.Record, all bool) ([]ArtifactView, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	filter := "creator = {:c}"
	params := dbx.Params{"c": auth.Id}
	if all {
		led := LedTeams(app, auth)
		if len(led) == 0 {
			return nil, i18n.Errorf("only a team lead reads their team's artifacts")
		}
		scope := []string{filter}
		for i, t := range led {
			k := fmt.Sprintf("t%d", i)
			params[k] = t
			scope = append(scope, "inbox_item.team = {:"+k+"}")
		}
		filter = strings.Join(scope, " || ")
	}
	rows, err := app.FindRecordsByFilter("artifacts", filter, "-touched_at", 0, 0, params)
	if err != nil {
		return nil, err
	}
	list := make([]ArtifactView, 0, len(rows))
	for _, r := range rows {
		entries, _ := loadEntries(app, r.Id)
		list = append(list, viewOf(app, r, entries, false))
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].Status == "open" && list[j].Status != "open"
	})
	return list, nil
}

// InvGroup is an inventory group.
type InvGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// InventoryGroups lists the groups, empty ones too, with the same read rule as
// the inventory.
func InventoryGroups(app core.App, auth *core.Record) ([]InvGroup, error) {
	if !SeesInventory(app, auth) {
		return nil, ErrDenied
	}
	rows, err := app.FindRecordsByFilter("inventory_groups", "", "position", 0, 0)
	if err != nil {
		return nil, err
	}
	out := make([]InvGroup, 0, len(rows))
	for _, g := range rows {
		out = append(out, InvGroup{ID: g.Id, Name: g.GetString("name"), Note: g.GetString("note")})
	}
	return out, nil
}
