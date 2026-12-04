package bubble_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// Member, team lead and global lead, set from Settings → People. Team lead is
// the per-team leadership LeadsTeam reads, so a person leads the teams named
// and stays a member of the rest; going back to member keeps them in their
// teams without leading any. Only the global lead does it, and none of it
// warms anything.
func TestSetPersonRole(t *testing.T) {
	w := newWorld(t)
	ana := w.person
	equipo := w.ws.GetString("team")
	otro, err := bubble.CreateTeam(w.app, ana, "Otro", false)
	if err != nil {
		t.Fatal(err)
	}
	mine, err := w.app.FindFirstRecordByFilter("teams", "personal = true && owner = {:o}", dbx.Params{"o": ana.Id})
	if err != nil {
		t.Fatal(err)
	}
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, ana, otro.Id, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}
	th := w.thread(t, "Keep warm")
	events, heat := eventCount(t, w.app), evidenceOf(t, w.app, th.Id)

	fresh := func(u *core.Record) *core.Record {
		t.Helper()
		r, err := w.app.FindRecordById("users", u.Id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	set := func(person *core.Record, role string, teams ...string) bubble.PersonRole {
		t.Helper()
		got, err := bubble.SetPersonRole(w.app, ana, person.Id, role, teams)
		if err != nil {
			t.Fatalf("%s %v: %v", role, teams, err)
		}
		return got
	}

	got := set(bea, bubble.RoleTeamLead, equipo)
	if got.Role != bubble.RoleTeamLead || !slices.Equal(got.Teams, []string{equipo}) {
		t.Errorf("team lead of Equipo: %+v", got)
	}
	if b := fresh(bea); !bubble.LeadsTeam(w.app, b, equipo) || bubble.LeadsTeam(w.app, b, otro.Id) || !bubble.InTeam(w.app, b, otro.Id) {
		t.Error("leads Equipo, and is still a member of Otro")
	}
	if fresh(bea).GetString("role") != "member" {
		t.Error("a team lead is not a global lead")
	}

	// Named by name too; the team no longer named goes back to member.
	got = set(bea, bubble.RoleTeamLead, "Otro")
	if !slices.Equal(got.Teams, []string{otro.Id}) {
		t.Errorf("team lead of Otro only: %+v", got)
	}
	if b := fresh(bea); bubble.LeadsTeam(w.app, b, equipo) || !bubble.InTeam(w.app, b, equipo) || !bubble.LeadsTeam(w.app, b, otro.Id) {
		t.Error("no longer leads Equipo but is still in it; leads Otro")
	}

	got = set(bea, bubble.RoleMember)
	if got.Role != bubble.RoleMember || len(got.Teams) != 0 {
		t.Errorf("member: %+v", got)
	}
	if b := fresh(bea); bubble.LeadsTeam(w.app, b, otro.Id) || !bubble.InTeam(w.app, b, otro.Id) || !bubble.InTeam(w.app, b, equipo) {
		t.Error("a member leads nothing and stays in their teams")
	}

	got = set(bea, bubble.RoleGlobalLead)
	if got.Role != bubble.RoleGlobalLead || fresh(bea).GetString("role") != "lead" {
		t.Errorf("global lead: %+v", got)
	}
	// From global lead down to member: no lead row of any shared team survives
	// (joining the default team as a global lead gave them one).
	set(bea, bubble.RoleTeamLead, equipo)
	if got := set(bea, bubble.RoleMember); got.Role != bubble.RoleMember || bubble.PersonRoleOf(w.app, fresh(bea)).Role != bubble.RoleMember {
		t.Errorf("back to member: %+v", got)
	}

	// A personal team is never what a team lead leads; and a team lead leads one.
	if _, err := bubble.SetPersonRole(w.app, ana, bea.Id, bubble.RoleTeamLead, []string{mine.Id}); bubble.KindOf(err) != bubble.KindInvalid || err == nil {
		t.Errorf("a personal team: %v", err)
	}
	if _, err := bubble.SetPersonRole(w.app, ana, bea.Id, bubble.RoleTeamLead, nil); bubble.KindOf(err) != bubble.KindInvalid || err == nil {
		t.Errorf("no team: %v", err)
	}
	if _, err := bubble.SetPersonRole(w.app, ana, bea.Id, "boss", nil); bubble.KindOf(err) != bubble.KindInvalid || err == nil {
		t.Errorf("an unknown role: %v", err)
	}
	if _, err := bubble.SetPersonRole(w.app, ana, "nobody", bubble.RoleMember, nil); bubble.KindOf(err) != bubble.KindNotFound {
		t.Errorf("an unknown person: %v", err)
	}
	// The global lead role is not dropped by its own holder.
	if _, err := bubble.SetPersonRole(w.app, ana, ana.Id, bubble.RoleTeamLead, []string{equipo}); err == nil || fresh(ana).GetString("role") != "lead" {
		t.Errorf("dropping your own global lead role: %v", err)
	}

	// The guard: only the global lead manages people, a team lead included.
	set(bea, bubble.RoleTeamLead, equipo)
	cal := w.user(t, "cal@example.com", "Cal")
	if _, err := bubble.SetPersonRole(w.app, fresh(bea), cal.Id, bubble.RoleTeamLead, []string{equipo}); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("a team lead does not manage people: %v (kind %d)", err, bubble.KindOf(err))
	}
	if _, err := bubble.SetPersonRole(w.app, cal, bea.Id, bubble.RoleMember, nil); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("a member does not manage people: %v", err)
	}
	if _, err := bubble.SetPersonRole(w.app, nil, bea.Id, bubble.RoleMember, nil); !errors.Is(err, bubble.ErrNotAPerson) {
		t.Errorf("nobody: %v", err)
	}
	if bubble.PersonRoleOf(w.app, fresh(bea)).Role != bubble.RoleTeamLead {
		t.Error("refused changes changed nothing")
	}

	if n := eventCount(t, w.app); n != events {
		t.Errorf("role changes wrote %d events", n-events)
	}
	if after := evidenceOf(t, w.app, th.Id); after != heat {
		t.Errorf("role changes moved the heat inputs: before %v, after %v", heat, after)
	}
}

// The people listing (people_list over MCP, read only) says who leads which
// team, so an agent can tell a team lead from a member; and only among the
// teams the caller sees, so it never names a team they do not.
func TestPeopleSaysWhoLeadsATeam(t *testing.T) {
	w := newWorld(t)
	ana := w.person
	otro, err := bubble.CreateTeam(w.app, ana, "Otro", false)
	if err != nil {
		t.Fatal(err)
	}
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, ana, otro.Id, bea.Id, "lead"); err != nil {
		t.Fatal(err)
	}
	leadsOf := func(viewer *core.Record, id string) []string {
		t.Helper()
		people, err := bubble.People(w.app, viewer, "", "")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range people {
			if p.ID == id {
				return p.Leads
			}
		}
		t.Fatalf("%s is not in the listing", id)
		return nil
	}

	if got := leadsOf(ana, bea.Id); !slices.Equal(got, []string{"Otro"}) {
		t.Errorf("Bea leads Otro, as Ana sees it: %v", got)
	}
	// Carl is in no team with Otro: Bea's leadership there is not his to see.
	carl := w.user(t, "carl@example.com", "Carl")
	if got := leadsOf(carl, bea.Id); len(got) != 0 {
		t.Errorf("Carl does not see Otro, so it is not named to him: %v", got)
	}
}
