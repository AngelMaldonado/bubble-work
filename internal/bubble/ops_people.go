package bubble

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

// Person is someone in the department, as an agent needs them to assign or
// set owners: their id, name and role. No email: none of that needs it and
// it has no reason to travel.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Role is the department role: lead (a global lead) or member.
	Role string `json:"role"`
	// Leads names the shared teams this person leads, among those the caller
	// sees: a member who leads one is a team lead there (PersonRoleOf).
	Leads []string `json:"leads,omitempty"`
	Me    bool     `json:"me,omitempty"`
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
	// The teams the caller sees, by id: whom someone leads is told only there.
	seen, err := TeamsOf(app, auth)
	if err != nil {
		return nil, err
	}
	teamName := map[string]string{}
	for _, t := range seen {
		teamName[t.ID] = t.Name
	}
	out := make([]Person, 0, len(rows))
	for _, u := range rows {
		if wsID != "" && !canSee(app, u, wsID) {
			continue
		}
		if teamID != "" && !InTeam(app, u, teamID) {
			continue
		}
		var leads []string
		for t := range sharedLeadRows(app, u.Id) {
			if name, ok := teamName[t]; ok {
				leads = append(leads, name)
			}
		}
		sort.Strings(leads)
		out = append(out, Person{ID: u.Id, Name: personName(u), Role: u.GetString("role"), Leads: leads, Me: u.Id == auth.Id})
	}
	return out, nil
}

// ResolvePerson finds one active person among those the caller sees (People):
// by id, by email, or by name (case does not matter). A name that two people
// share is refused: then the id or the email says which.
func ResolvePerson(app core.App, auth *core.Record, who string) (*core.Record, error) {
	who = strings.TrimSpace(who)
	people, err := People(app, auth, "", "")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(people))
	for _, p := range people {
		ids = append(ids, p.ID)
	}
	rows, err := app.FindRecordsByIds("users", ids)
	if err != nil {
		return nil, err
	}
	for _, u := range rows {
		if u.Id == who {
			return u, nil
		}
	}
	for _, u := range rows {
		if strings.EqualFold(u.GetString("email"), who) {
			return u, nil
		}
	}
	var named []*core.Record
	for _, u := range rows {
		if strings.EqualFold(personName(u), who) || strings.EqualFold(strings.TrimSpace(u.GetString("name")), who) {
			named = append(named, u)
		}
	}
	switch {
	case who != "" && len(named) == 1:
		return named[0], nil
	case len(named) > 1:
		return nil, Invalid(i18n.Errorf("%d people are called %q: say which with their id or email (people_list)", len(named), who))
	}
	return nil, NotFound(i18n.Errorf("there is nobody called %q among the people you see: give their id, email or name (people_list)", who))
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

// A bubble and a thread always start with an owner, a person: unless people
// are named, it is whoever creates it. Only people own (fury and buoyancy read
// people), and nothing is refused for the lack of one. Applies when creating:
// what already exists, and unassigning later, are left alone.
var ownerField = map[string]string{"bubbles": "owners", "threads": "assignees"}

// ownedByCreator gives a new record its creator as owner when it names none.
func ownedByCreator(r *core.Record, auth *core.Record) {
	f := ownerField[r.Collection().Name]
	if f != "" && isPersonAuth(auth) && len(r.GetStringSlice(f)) == 0 {
		r.Set(f, []string{auth.Id})
	}
}

// creatorSaw: a thread its creator is assigned to does not wait in their
// Inbox as unseen; they made it.
func creatorSaw(app core.App, auth, th *core.Record) {
	if th.Collection().Name != "threads" || !isPersonAuth(auth) || !slices.Contains(th.GetStringSlice("assignees"), auth.Id) {
		return
	}
	_ = MarkSeen(app, auth, th.Id, time.Now())
}

// ownedOnRequest does both over the REST API (the UI creates through it).
func ownedOnRequest(e *core.RecordRequestEvent) error {
	ownedByCreator(e.Record, e.Auth)
	if err := e.Next(); err != nil {
		return err
	}
	creatorSaw(e.App, e.Auth, e.Record)
	return nil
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
	case s == "window" || s == "cycle": // the heat window; "cycle" is its old name
		if t, err := time.Parse(time.RFC3339, sinceOf(app, "window")); err == nil {
			from = t
		}
	case dayOnly.MatchString(s):
		t, _ := time.Parse("2006-01-02", s)
		from = t
	default:
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, i18n.Errorf("`since` is a day (2026-10-12), an RFC 3339 date or «window» (the heat window), not %q", s)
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

// PersonName is how a person is named to others: their display name or name.
func PersonName(u *core.Record) string { return personName(u) }

// IsPerson says whether an auth record is a person (not a superuser, not nobody).
func IsPerson(auth *core.Record) bool { return isPersonAuth(auth) }
