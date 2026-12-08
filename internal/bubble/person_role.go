package bubble

import (
	"sort"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// A person's role in the department, as Settings → People shows and sets it:
//
//   - member: leads no shared team;
//   - team lead: leads one or more shared teams by their own row in
//     `team_members` (the same per-team leadership LeadsTeam reads);
//   - global lead: `users.role = lead`, implicit lead of every shared team.
//
// Team lead is not stored anywhere else: it is read from the team rows, so a
// person can still lead one team and be a member of another. Personal teams
// never count: whoever owns one leads it. Changing a role warms nothing.

// The roles a person can be given.
const (
	RoleMember     = "member"
	RoleTeamLead   = "team_lead"
	RoleGlobalLead = "lead"
)

// PersonRole is a person's role, and the shared teams they lead by their own
// row (a global lead may have some too; they lead every shared team anyway).
type PersonRole struct {
	Person string   `json:"person"`
	Role   string   `json:"role"`
	Teams  []string `json:"teams"`
}

type personRoleIn struct {
	Person string   `json:"person"`
	Role   string   `json:"role"`
	Teams  []string `json:"teams,omitempty"`
}

func init() {
	// REST only: managing people is a person's decision in Settings, not a tool.
	Declare(Op[personRoleIn, PersonRole]{
		Kind:   OpSets,
		Routes: []string{"PUT /api/people/{person}/role"},
		Run: func(c Ctx, in personRoleIn) (PersonRole, error) {
			return SetPersonRole(c.App, c.Auth, in.Person, in.Role, in.Teams)
		},
	})
}

// sharedLeadRows are the person's lead rows in shared teams, by team id.
func sharedLeadRows(app core.App, userID string) map[string]*core.Record {
	rows, _ := app.FindRecordsByFilter("team_members", "user = {:u} && role = 'lead' && team.personal = false", "", 0, 0,
		dbx.Params{"u": userID})
	out := map[string]*core.Record{}
	for _, r := range rows {
		out[r.GetString("team")] = r
	}
	return out
}

// PersonRoleOf is a person's role as Settings → People shows it.
func PersonRoleOf(app core.App, u *core.Record) PersonRole {
	out := PersonRole{Person: u.Id, Role: RoleMember, Teams: []string{}}
	for t := range sharedLeadRows(app, u.Id) {
		out.Teams = append(out.Teams, t)
	}
	sort.Strings(out.Teams)
	switch {
	case u.GetString("role") == "lead":
		out.Role = RoleGlobalLead
	case len(out.Teams) > 0:
		out.Role = RoleTeamLead
	}
	return out
}

// canDropGlobalLead: removing the role from yourself, or from the last global
// lead, leaves the department with nobody to shape the plan or manage people,
// and only a superuser from the dashboard could fix it.
func canDropGlobalLead(app core.App, auth, target *core.Record) error {
	if auth != nil && auth.Id == target.Id {
		return i18n.Errorf("you cannot remove the global lead role from yourself: ask another lead")
	}
	n, err := liveLeads(app)
	if err != nil {
		return err
	}
	if n <= 1 {
		return i18n.Errorf("this is the last global lead: name another before removing the role")
	}
	return nil
}

// SetPersonRole makes someone a member, a team lead of `teams` (ids or names
// of shared teams) or a global lead. Only the global lead manages people.
//
// Team lead writes through the per-team leadership (SetTeamMember): a lead
// row in each team named, and a member row in the shared teams they led and
// no longer do. Member takes away every shared team's lead row, keeping them
// in those teams. Global lead leaves the team rows as they are.
func SetPersonRole(app core.App, auth *core.Record, person, role string, teams []string) (PersonRole, error) {
	if err := Act(app, auth).Err(); err != nil {
		return PersonRole{}, err
	}
	if !isGlobalLead(auth) {
		return PersonRole{}, Forbidden(i18n.Errorf("only the global lead manages people"))
	}
	u, err := app.FindRecordById("users", strings.TrimSpace(person))
	if err != nil || u.GetString("deleted_at") != "" {
		return PersonRole{}, NotFound(i18n.Errorf("there is no active person with id %q (people_list lists them)", person))
	}
	if role != RoleMember && role != RoleTeamLead && role != RoleGlobalLead {
		return PersonRole{}, Invalid(i18n.Errorf("a person's role is member, team_lead or lead, not %q", role))
	}

	// The teams they will lead, resolved and checked before anything is written.
	lead := map[string]bool{}
	if role == RoleTeamLead {
		for _, ref := range teams {
			if strings.TrimSpace(ref) == "" {
				continue
			}
			id, err := ResolveTeam(app, auth, ref)
			if err != nil {
				return PersonRole{}, Invalid(err)
			}
			if TeamRefOf(app, id).Personal {
				return PersonRole{}, Invalid(i18n.Errorf("a team lead leads shared teams; %q is a personal one", TeamRefOf(app, id).Name))
			}
			lead[id] = true
		}
		if len(lead) == 0 {
			return PersonRole{}, Invalid(i18n.Errorf("a team lead leads at least one team: say which"))
		}
	}

	global := "member"
	if role == RoleGlobalLead {
		global = "lead"
	}
	if u.GetString("role") == "lead" && global != "lead" {
		if err := canDropGlobalLead(app, auth, u); err != nil {
			return PersonRole{}, Invalid(err)
		}
	}

	err = app.RunInTransaction(func(tx core.App) error {
		if u.GetString("role") != global {
			u.Set("role", global)
			if err := tx.Save(u); err != nil {
				return err
			}
		}
		if role == RoleGlobalLead {
			return nil
		}
		for t := range sharedLeadRows(tx, u.Id) {
			if !lead[t] {
				if err := SetTeamMember(tx, auth, t, u.Id, "member"); err != nil {
					return err
				}
			}
		}
		for t := range lead {
			if err := SetTeamMember(tx, auth, t, u.Id, "lead"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return PersonRole{}, err
	}
	fresh, err := app.FindRecordById("users", u.Id)
	if err != nil {
		return PersonRole{}, err
	}
	return PersonRoleOf(app, fresh), nil
}
