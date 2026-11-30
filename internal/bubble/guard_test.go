package bubble_test

import (
	"errors"
	"testing"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// The guard asks its questions in order and keeps the first failure, with
// the kind the doors answer by: a non-lead is Forbidden (403), a team's own
// thing is invisible to a non-lead (404), a switch that is off is Forbidden.
func TestGuard(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}

	if err := bubble.Act(w.app, nil).Team(team).Err(); !errors.Is(err, bubble.ErrNotAPerson) {
		t.Errorf("nobody: %v", err)
	}
	g := bubble.Act(w.app, w.person).Team(team).Lead().Feature("betting")
	if g.Err() != nil || g.TeamID() != team {
		t.Errorf("the lead, betting on: %v %q", g.Err(), g.TeamID())
	}
	if err := bubble.Act(w.app, bea).Team(team).Lead().Feature("betting").Err(); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("a member is not a lead: %v (kind %d)", err, bubble.KindOf(err))
	}
	if err := bubble.Act(w.app, bea).Team(team).LeadOrDenied().Err(); !errors.Is(err, bubble.ErrDenied) {
		t.Errorf("a team's own thing is invisible to a member: %v", err)
	}
	if err := bubble.Act(w.app, bea).Team(team).Member().Err(); err != nil {
		t.Errorf("a member is a member: %v", err)
	}
	if _, err := bubble.SetTeamFeature(w.app, w.person, team, "betting", "off"); err != nil {
		t.Fatal(err)
	}
	if err := bubble.Act(w.app, w.person).Team(team).Lead().Feature("betting").Err(); bubble.KindOf(err) != bubble.KindForbidden {
		t.Errorf("betting off: %v", err)
	}
	stranger := w.user(t, "cal@example.com", "Cal")
	if err := bubble.Act(w.app, stranger).On(team).Member().Err(); !errors.Is(err, bubble.ErrDenied) {
		t.Errorf("someone outside the team: %v", err)
	}
}

func TestKindOf(t *testing.T) {
	cases := map[error]bubble.Kind{
		bubble.ErrDenied:                                  bubble.KindDenied,
		bubble.ErrConflict:                                bubble.KindConflict,
		bubble.ErrNotAPerson:                              bubble.KindForbidden,
		bubble.Forbidden(errors.New("x")):                 bubble.KindForbidden,
		bubble.NotFound(errors.New("x")):                  bubble.KindNotFound,
		errors.New("anything else"):                       bubble.KindInvalid,
		bubble.Invalid(bubble.Forbidden(errors.New("x"))): bubble.KindInvalid,
	}
	for err, want := range cases {
		if got := bubble.KindOf(err); got != want {
			t.Errorf("%v: kind %d, want %d", err, got, want)
		}
	}
}
