package bubble

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Teams: the boundary of CONTENT.
//
// A team groups projects and has its leads. A person's `lead` role is about
// ADMINISTRATION (people, tokens, prompts, inventory) and also makes them an
// implicit lead of every team that is not personal. A personal team is seen
// only by whoever is in it: not even another global lead. Inviting someone to a
// project (project membership) shows them that project and nothing else of the
// team.
//
// The same questions the collection rules ask (migrations/1788532000_teams.go),
// asked here for the doors that do not go through them: MCP, own routes and
// `app.Save`.

// TeamView is a team as the asker sees it.
type TeamView struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Personal bool         `json:"personal"`
	Owner    string       `json:"owner,omitempty"`
	Role     string       `json:"role"`               // lead | member: yours
	Implicit bool         `json:"implicit,omitempty"` // lead by being a global lead
	Members  []TeamMember `json:"members,omitempty"`
	// What the team decides for each feature: "on", "off" or "" (inherits the
	// department's). features.go
	Features map[string]string `json:"features"`
	// The team's iteration: its length in weeks (0 is none) and the day the
	// first one started. flow.go
	CycleWeeks    int    `json:"cycle_weeks"`
	CooldownWeeks int    `json:"cooldown_weeks"`
	CycleStart    string `json:"cycle_start,omitempty"`
	// Minutes its people's Reports wait for answers.
	ReportExpiry int `json:"report_expiry_minutes"`
	// Days before its cycle's end that it is about to end (supercut.go).
	EndingDays int `json:"ending_days"`
	// Its people's checkout (checkout.go): the time ("" none), the working
	// days (ISO weekdays) and the holidays.
	CheckoutTime string   `json:"checkout_time"`
	CheckoutDays []int    `json:"checkout_days"`
	Holidays     []string `json:"holidays"`
}

// TeamMember is a row of a team. `global` says they are a global lead: lead of
// every shared team whatever their row says.
type TeamMember struct {
	User   string `json:"user"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Global bool   `json:"global,omitempty"`
}

func teamRow(app core.App, teamID, userID string) *core.Record {
	if teamID == "" || userID == "" {
		return nil
	}
	r, err := app.FindFirstRecordByFilter("team_members", "team = {:t} && user = {:u}",
		dbx.Params{"t": teamID, "u": userID})
	if err != nil {
		return nil
	}
	return r
}

// LeadsTeam: the global lead if the team is not personal, or a lead row.
func LeadsTeam(app core.App, auth *core.Record, teamID string) bool {
	if IsSuperuser(auth) {
		return true
	}
	if !isPersonAuth(auth) || teamID == "" {
		return false
	}
	t, err := app.FindRecordById("teams", teamID)
	if err != nil {
		return false
	}
	if isGlobalLead(auth) && !t.GetBool("personal") {
		return true
	}
	r := teamRow(app, teamID, auth.Id)
	return r != nil && r.GetString("role") == "lead"
}

// InTeam: lead of the team, or any row in it.
func InTeam(app core.App, auth *core.Record, teamID string) bool {
	return LeadsTeam(app, auth, teamID) || (isPersonAuth(auth) && teamRow(app, teamID, auth.Id) != nil)
}

// TeamRef is the context of something, as an agent reads it: which team and
// whether it is personal (private).
type TeamRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Personal bool   `json:"personal"`
}

// TeamRefOf describes a team by its id; empty if it does not exist.
func TeamRefOf(app core.App, teamID string) TeamRef {
	t, err := app.FindRecordById("teams", teamID)
	if err != nil {
		return TeamRef{ID: teamID}
	}
	return TeamRef{ID: t.Id, Name: t.GetString("name"), Personal: t.GetBool("personal")}
}

// WorkspaceTeam is the context of a project.
func WorkspaceTeam(app core.App, wsID string) TeamRef {
	return TeamRefOf(app, teamOfWorkspace(app, wsID))
}

// teamOfWorkspace is the team of a project.
func teamOfWorkspace(app core.App, wsID string) string {
	ws, err := app.FindRecordById("workspaces", wsID)
	if err != nil {
		return ""
	}
	return ws.GetString("team")
}

// LeadsWorkspaceTeam: do you lead this project's team?
func LeadsWorkspaceTeam(app core.App, auth *core.Record, wsID string) bool {
	return LeadsTeam(app, auth, teamOfWorkspace(app, wsID))
}

// TeamsOf are the teams the person sees, with their role in each: shared ones
// first, personal ones last.
func TeamsOf(app core.App, auth *core.Record) ([]TeamView, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	rows, err := app.FindRecordsByFilter("teams", "", "position,name", 0, 0)
	if err != nil {
		return nil, err
	}
	out := []TeamView{}
	for _, t := range rows {
		v := TeamView{ID: t.Id, Name: t.GetString("name"), Personal: t.GetBool("personal"), Owner: t.GetString("owner")}
		if r := teamRow(app, t.Id, auth.Id); r != nil {
			v.Role = r.GetString("role")
		}
		if v.Role != "lead" && isGlobalLead(auth) && !v.Personal {
			v.Role, v.Implicit = "lead", true
		}
		if v.Role == "" {
			continue
		}
		v.Features = TeamFeatures(app, t.Id)
		v.CycleWeeks = t.GetInt("cycle_weeks")
		v.CooldownWeeks = t.GetInt("cooldown_weeks")
		v.ReportExpiry = TeamReportExpiry(t)
		v.EndingDays = TeamEndingDays(t)
		v.CheckoutTime, v.CheckoutDays, v.Holidays = t.GetString("checkout_time"), isoDays(t.GetString("checkout_days")), []string{}
		if len(v.CheckoutDays) == 0 {
			v.CheckoutDays = DefaultCheckoutDays
		}
		_ = json.Unmarshal([]byte(t.GetString("holidays")), &v.Holidays)
		if v.Holidays == nil {
			v.Holidays = []string{}
		}
		if d := t.GetDateTime("cycle_start"); !d.IsZero() {
			v.CycleStart = d.Time().Format("2006-01-02")
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return !out[i].Personal && out[j].Personal })
	return out, nil
}

// LedTeams are the ids of the teams the person leads.
func LedTeams(app core.App, auth *core.Record) []string {
	ts, _ := TeamsOf(app, auth)
	out := []string{}
	for _, t := range ts {
		if t.Role == "lead" {
			out = append(out, t.ID)
		}
	}
	return out
}

// DefaultTeam is where what names no team goes: the one the person picked in
// the app (`prefs.team`), or their first shared team, or the personal one.
func DefaultTeam(app core.App, auth *core.Record) string {
	if !isPersonAuth(auth) {
		return ""
	}
	if _, value, err := prefsOf(app, auth); err == nil {
		if t, ok := value["team"].(string); ok && t != "" && InTeam(app, auth, t) {
			return t
		}
	}
	ts, _ := TeamsOf(app, auth)
	for _, t := range ts {
		if !t.Implicit || len(ts) == 1 {
			return t.ID
		}
	}
	if len(ts) > 0 {
		return ts[0].ID
	}
	return ""
}

// ResolveTeam accepts the id or the name of a team the person sees; empty is
// their default team.
func ResolveTeam(app core.App, auth *core.Record, idOrName string) (string, error) {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		if t := DefaultTeam(app, auth); t != "" {
			return t, nil
		}
		return "", i18n.Errorf("you are not in any team: ask a lead to add you")
	}
	ts, err := TeamsOf(app, auth)
	if err != nil {
		return "", err
	}
	names := []string{}
	for _, t := range ts {
		if t.ID == idOrName || strings.EqualFold(t.Name, idOrName) {
			return t.ID, nil
		}
		names = append(names, t.Name)
	}
	return "", i18n.Errorf("you see no team %q; yours: %s", idOrName, strings.Join(names, ", "))
}

// TeamMembersOf is who is in a team (the explicit rows).
func TeamMembersOf(app core.App, teamID string) []TeamMember { return teamMembersOf(app, teamID) }

func teamMembersOf(app core.App, teamID string) []TeamMember {
	rows, _ := app.FindRecordsByFilter("team_members", "team = {:t}", "created", 0, 0, dbx.Params{"t": teamID})
	out := []TeamMember{}
	for _, r := range rows {
		name, global := "", false
		if u, err := app.FindRecordById("users", r.GetString("user")); err == nil {
			name, global = personName(u), u.GetString("role") == "lead"
		}
		out = append(out, TeamMember{User: r.GetString("user"), Name: name, Role: r.GetString("role"), Global: global})
	}
	return out
}

// ---- hooks ---------------------------------------------------------------------

// A project is born in a team you are part of; empty, in your default one.
// Moving it to another team is for a global lead who leads both.
func workspaceTeamOnCreate(e *core.RecordRequestEvent) error {
	if !isPersonAuth(e.Auth) {
		return e.Next()
	}
	t := e.Record.GetString("team")
	if t == "" {
		t = DefaultTeam(e.App, e.Auth)
		e.Record.Set("team", t)
	}
	if t == "" || !InTeam(e.App, e.Auth, t) {
		err := i18n.Errorf("a project is born in a team you are part of")
		return e.BadRequestError(err.Error(), err)
	}
	return e.Next()
}

func workspaceTeamOnUpdate(e *core.RecordRequestEvent) error {
	if !isPersonAuth(e.Auth) {
		return e.Next()
	}
	was := e.Record.Original().GetString("team")
	now := e.Record.GetString("team")
	if was != now {
		if !isGlobalLead(e.Auth) || !LeadsTeam(e.App, e.Auth, was) || !LeadsTeam(e.App, e.Auth, now) {
			err := i18n.Errorf("moving a project to another team is for a global lead who leads both teams")
			return e.ForbiddenError(err.Error(), err)
		}
	}
	return e.Next()
}

// An idea goes to a team you are part of; empty, to your default one. The
// global lead's empty is the global bucket: what still has to find its team.
func ideaTeamOnCreate(e *core.RecordRequestEvent) error {
	if !isPersonAuth(e.Auth) {
		return e.Next()
	}
	t := e.Record.GetString("team")
	if t == "" && isGlobalLead(e.Auth) {
		return e.Next()
	}
	if t == "" {
		t = DefaultTeam(e.App, e.Auth)
		e.Record.Set("team", t)
	}
	if t == "" || !InTeam(e.App, e.Auth, t) {
		err := i18n.Errorf("an idea goes to the Dump of a team you are part of")
		return e.BadRequestError(err.Error(), err)
	}
	return e.Next()
}

// An objective or a calendar date belongs to a team and is set by a lead of
// that team; with no team, the default one. `denied` is what the others hear.
func ledTeamOnCreate(denied error) func(e *core.RecordRequestEvent) error {
	return func(e *core.RecordRequestEvent) error {
		if !isPersonAuth(e.Auth) {
			return e.Next()
		}
		t := e.Record.GetString("team")
		if t == "" {
			t = DefaultTeam(e.App, e.Auth)
			e.Record.Set("team", t)
		}
		if t == "" || !LeadsTeam(e.App, e.Auth, t) {
			return e.ForbiddenError(denied.Error(), denied)
		}
		return e.Next()
	}
}

// ---- routes ----------------------------------------------------------------------

// A module hangs from an objective of ITS team: its project's.
func bubbleObjectiveSameTeam(e *core.RecordRequestEvent) error {
	if o := e.Record.GetString("objective"); o != "" {
		obj, err := e.App.FindRecordById("objectives", o)
		if err != nil || obj.GetString("team") != teamOfWorkspace(e.App, e.Record.GetString("workspace")) {
			err := i18n.Errorf("a module hangs from an objective of its project's team")
			return e.BadRequestError(err.Error(), err)
		}
	}
	return e.Next()
}

// A new person joins the first shared team (the usual one, TI) as a member:
// with no team they could not even capture an idea. At record level, not
// request level, so `bubble person` does it too.
func joinDefaultTeam(e *core.RecordEvent) error {
	if err := e.Next(); err != nil {
		return err
	}
	if e.Record.GetString("deleted_at") != "" {
		return nil
	}
	t, err := e.App.FindFirstRecordByFilter("teams", "personal = false", dbx.Params{})
	if err != nil {
		return nil
	}
	rows, _ := e.App.FindRecordsByFilter("teams", "personal = false", "position,created", 1, 0)
	if len(rows) > 0 {
		t = rows[0]
	}
	if teamRow(e.App, t.Id, e.Record.Id) != nil {
		return nil
	}
	mc, err := e.App.FindCollectionByNameOrId("team_members")
	if err != nil {
		return nil
	}
	row := core.NewRecord(mc)
	row.Set("team", t.Id)
	row.Set("user", e.Record.Id)
	role := "member"
	if e.Record.GetString("role") == "lead" {
		role = "lead"
	}
	row.Set("role", role)
	if err := e.App.Save(row); err != nil {
		e.App.Logger().Error("could not add the person to their team", "user", e.Record.Id, "error", err)
	}
	ensurePersonal(e.App, e.Record)
	return nil
}

// ensurePersonal: every global lead has their personal team, their private
// context. It is created when they are added as a lead or promoted; removing
// the role does not take it away (it is still theirs).
func ensurePersonal(app core.App, u *core.Record) {
	if u.GetString("role") != "lead" || u.GetString("deleted_at") != "" {
		return
	}
	if _, err := app.FindFirstRecordByFilter("teams", "personal = true && owner = {:o}", dbx.Params{"o": u.Id}); err == nil {
		return
	}
	if _, err := CreateTeam(app, u, "", true); err != nil {
		app.Logger().Error("could not create the personal team", "user", u.Id, "error", err)
	}
}

func personalOnPromote(e *core.RecordEvent) error {
	if err := e.Next(); err != nil {
		return err
	}
	ensurePersonal(e.App, e.Record)
	return nil
}

func registerTeams(app core.App) {
	app.OnRecordAfterCreateSuccess("users").BindFunc(joinDefaultTeam)
	app.OnRecordAfterUpdateSuccess("users").BindFunc(personalOnPromote)
	// A new one has an owner: its creator unless people are named.
	app.OnRecordCreateRequest("bubbles").BindFunc(ownedOnRequest)
	app.OnRecordCreateRequest("threads").BindFunc(ownedOnRequest)
	// Assigning is inviting (see joinAssigned).
	app.OnRecordCreateRequest("bubbles").BindFunc(assignedOnRequest("owners"))
	app.OnRecordUpdateRequest("bubbles").BindFunc(assignedOnRequest("owners"))
	app.OnRecordCreateRequest("threads").BindFunc(assignedOnRequest("assignees"))
	app.OnRecordUpdateRequest("threads").BindFunc(assignedOnRequest("assignees"))
	app.OnRecordCreateRequest("bubbles").BindFunc(bubbleObjectiveSameTeam)
	app.OnRecordUpdateRequest("bubbles").BindFunc(bubbleObjectiveSameTeam)
	app.OnRecordCreateRequest("workspaces").BindFunc(workspaceTeamOnCreate)
	app.OnRecordUpdateRequest("workspaces").BindFunc(workspaceTeamOnUpdate)
	app.OnRecordCreateRequest("dump_items").BindFunc(ideaTeamOnCreate)
	app.OnRecordUpdateRequest("dump_items").BindFunc(ideaTeamOnUpdate)
	app.OnRecordCreateRequest("objectives").BindFunc(ledTeamOnCreate(i18n.Errorf("an objective is set by a lead of the team")))
	app.OnRecordCreateRequest("calendar_events").BindFunc(ledTeamOnCreate(i18n.Errorf("a calendar date is set by a lead of the team")))

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		person := apis.RequireAuth("users")

		se.Router.GET("/api/teams", func(e *core.RequestEvent) error {
			ts, err := TeamsOf(e.App, e.Auth)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			for i := range ts {
				ts[i].Members = teamMembersOf(e.App, ts[i].ID)
			}
			return e.JSON(http.StatusOK, map[string]any{"teams": ts, "default": DefaultTeam(e.App, e.Auth)})
		}).Bind(person)

		// A shared team is created by an admin (global lead).
		se.Router.POST("/api/teams", func(e *core.RequestEvent) error {
			if !isGlobalLead(e.Auth) {
				err := i18n.Errorf("a team is created by a global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			var body struct {
				Name string `json:"name"`
			}
			if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Name) == "" {
				err := i18n.Errorf("a team needs a name")
				return e.BadRequestError(err.Error(), err)
			}
			t, err := CreateTeam(e.App, e.Auth, body.Name, false)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"id": t.Id, "name": t.GetString("name")})
		}).Bind(person)

		// My personal team: one per global lead.
		se.Router.POST("/api/teams/personal", func(e *core.RequestEvent) error {
			if !isGlobalLead(e.Auth) {
				err := i18n.Errorf("a personal team belongs to a global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			var body struct {
				Name string `json:"name"`
			}
			_ = e.BindBody(&body)
			t, err := CreateTeam(e.App, e.Auth, body.Name, true)
			if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"id": t.Id, "name": t.GetString("name")})
		}).Bind(person)

		se.Router.PATCH("/api/teams/{id}", func(e *core.RequestEvent) error {
			id := e.Request.PathValue("id")
			if !LeadsTeam(e.App, e.Auth, id) {
				return e.NotFoundError("", nil)
			}
			// Partial: the name, the cycle, or both.
			var body struct {
				Name *string `json:"name"`
				CycleSettings
			}
			if err := e.BindBody(&body); err != nil {
				err := i18n.Errorf("the change was not understood")
				return e.BadRequestError(err.Error(), err)
			}
			t, err := e.App.FindRecordById("teams", id)
			if err != nil {
				return e.NotFoundError("", err)
			}
			if body.Name != nil {
				if strings.TrimSpace(*body.Name) == "" {
					err := i18n.Errorf("a team needs a name")
					return e.BadRequestError(err.Error(), err)
				}
				t.Set("name", strings.TrimSpace(*body.Name))
			}
			if err := applyCycleSettings(t, body.CycleSettings); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			if err := e.App.Save(t); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"id": t.Id, "name": t.GetString("name")})
		}).Bind(person)

		se.Router.DELETE("/api/teams/{id}", func(e *core.RequestEvent) error {
			id := e.Request.PathValue("id")
			t, err := e.App.FindRecordById("teams", id)
			if err != nil || !LeadsTeam(e.App, e.Auth, id) {
				return e.NotFoundError("", nil)
			}
			if !t.GetBool("personal") && !isGlobalLead(e.Auth) {
				err := i18n.Errorf("a shared team is deleted by a global lead")
				return e.ForbiddenError(err.Error(), err)
			}
			var n int
			_ = e.App.DB().NewQuery("SELECT COUNT(*) FROM workspaces WHERE team = {:t}").Bind(dbx.Params{"t": id}).Row(&n)
			if n > 0 {
				err := i18n.Errorf("the team has %d projects: move or delete them first", n)
				return e.BadRequestError(err.Error(), err)
			}
			if err := e.App.Delete(t); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(person)

		// What a team decides about its features (features.go). A lead of the
		// team decides; an empty `value` inherits the department's again.
		se.Router.POST("/api/teams/{id}/features", func(e *core.RequestEvent) error {
			var body struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			}
			if err := e.BindBody(&body); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			f, err := SetTeamFeature(e.App, e.Auth, e.Request.PathValue("id"), body.Key, body.Value)
			if fe, ok := err.(*featureError); ok {
				return e.Error(fe.status, fe.msg.Error(), fe.msg)
			} else if err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"features": f})
		}).Bind(person)

		// Who is in a team. A lead of the team manages it; nobody else joins a
		// personal one: another person is invited to a PROJECT, not the team.
		se.Router.POST("/api/teams/{id}/members", func(e *core.RequestEvent) error {
			id := e.Request.PathValue("id")
			var body struct {
				User string `json:"user"`
				Role string `json:"role"`
			}
			if err := e.BindBody(&body); err != nil {
				err := i18n.Errorf("could not read")
				return e.BadRequestError(err.Error(), err)
			}
			if err := SetTeamMember(e.App, e.Auth, id, body.User, body.Role); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"members": teamMembersOf(e.App, id)})
		}).Bind(person)

		se.Router.DELETE("/api/teams/{id}/members/{user}", func(e *core.RequestEvent) error {
			id := e.Request.PathValue("id")
			if err := SetTeamMember(e.App, e.Auth, id, e.Request.PathValue("user"), ""); err != nil {
				return e.BadRequestError(err.Error(), err)
			}
			return e.JSON(http.StatusOK, map[string]any{"members": teamMembersOf(e.App, id)})
		}).Bind(person)
		return se.Next()
	})
}

// CreateTeam creates a team. A personal one belongs to whoever creates it, who
// is its lead; there can only be one per person.
func CreateTeam(app core.App, auth *core.Record, name string, personal bool) (*core.Record, error) {
	name = strings.TrimSpace(name)
	if personal {
		if _, err := app.FindFirstRecordByFilter("teams", "personal = true && owner = {:o}", dbx.Params{"o": auth.Id}); err == nil {
			return nil, i18n.Errorf("you already have a personal team")
		}
		if name == "" {
			name = "Personal · " + personName(auth)
			if n, _ := app.CountRecords("teams", dbx.HashExp{"name": name}); n > 0 {
				name = fmt.Sprintf("%s (%s)", name, strings.SplitN(auth.GetString("email"), "@", 2)[0])
			}
		}
	}
	if name == "" {
		return nil, i18n.Errorf("a team needs a name")
	}
	col, err := app.FindCollectionByNameOrId("teams")
	if err != nil {
		return nil, err
	}
	t := core.NewRecord(col)
	t.Set("name", name)
	t.Set("personal", personal)
	if personal {
		t.Set("owner", auth.Id)
	}
	var max int
	_ = app.DB().NewQuery("SELECT COALESCE(MAX(position),0) FROM teams").Row(&max)
	t.Set("position", max+1)
	err = app.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(t); err != nil {
			return err
		}
		if !personal {
			return nil
		}
		mc, err := tx.FindCollectionByNameOrId("team_members")
		if err != nil {
			return err
		}
		row := core.NewRecord(mc)
		row.Set("team", t.Id)
		row.Set("user", auth.Id)
		row.Set("role", "lead")
		return tx.Save(row)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// SetTeamMember puts (role lead|member) or removes (empty role) someone in a
// team. A lead of the team does it. Nobody else joins a personal one.
func SetTeamMember(app core.App, auth *core.Record, teamID, user, role string) error {
	t, err := app.FindRecordById("teams", teamID)
	if err != nil {
		return ErrDenied
	}
	if err := ActOrRoot(app, auth).On(teamID).LeadOrDenied().Err(); err != nil {
		return err
	}
	if t.GetBool("personal") {
		return i18n.Errorf("nobody else joins a personal team: invite the person to a PROJECT of the team")
	}
	row := teamRow(app, teamID, user)
	if role == "" {
		if row == nil {
			return nil
		}
		return app.Delete(row)
	}
	if role != "lead" && role != "member" {
		return i18n.Errorf("the role in a team is lead or member, not %q", role)
	}
	if _, err := activePeople(app, []string{user}); err != nil {
		return err
	}
	if row == nil {
		mc, err := app.FindCollectionByNameOrId("team_members")
		if err != nil {
			return err
		}
		row = core.NewRecord(mc)
		row.Set("team", teamID)
		row.Set("user", user)
	}
	row.Set("role", role)
	return app.Save(row)
}
