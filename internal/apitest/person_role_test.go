package apitest_test

import "testing"

// The role picker's door: PUT /api/people/{person}/role. The global lead sets
// member, team lead (of the teams named) or global lead; anybody else hears
// 403, an unknown person 404, a team lead with no team 400.
func TestPersonRoleRoute(t *testing.T) {
	s := boot(t)
	_, lead := s.person("lead@bubble.test", "Lead", "lead")
	bea, beaTok := s.person("bea@bubble.test", "Bea", "member")
	cal, _ := s.person("cal@bubble.test", "Cal", "member")
	team := s.obj(200, "GET", "/api/teams", lead, nil)["teams"].([]any)[0].(map[string]any)["id"].(string)

	got := s.obj(200, "PUT", "/api/people/"+bea+"/role", lead, map[string]any{"role": "team_lead", "teams": []string{team}})
	if got["role"] != "team_lead" || len(got["teams"].([]any)) != 1 || got["teams"].([]any)[0] != team {
		t.Fatalf("team lead: %v", got)
	}
	// The team's own list says so, as Settings → People reads it.
	for _, x := range s.obj(200, "GET", "/api/teams", lead, nil)["teams"].([]any) {
		tm := x.(map[string]any)
		if tm["id"] != team {
			continue
		}
		for _, m := range tm["members"].([]any) {
			if mm := m.(map[string]any); mm["user"] == bea && mm["role"] != "lead" {
				t.Errorf("Bea's row in the team: %v", mm)
			}
		}
	}

	if c := s.code("PUT", "/api/people/"+cal+"/role", beaTok, map[string]any{"role": "team_lead", "teams": []string{team}}); c != 403 {
		t.Errorf("a team lead managing people: %d, want 403", c)
	}
	if c := s.code("PUT", "/api/people/nobody/role", lead, map[string]any{"role": "member"}); c != 404 {
		t.Errorf("an unknown person: %d, want 404", c)
	}
	if c := s.code("PUT", "/api/people/"+cal+"/role", lead, map[string]any{"role": "team_lead"}); c != 400 {
		t.Errorf("a team lead of no team: %d, want 400", c)
	}

	got = s.obj(200, "PUT", "/api/people/"+bea+"/role", lead, map[string]any{"role": "member"})
	if got["role"] != "member" || len(got["teams"].([]any)) != 0 {
		t.Errorf("back to member: %v", got)
	}
}
