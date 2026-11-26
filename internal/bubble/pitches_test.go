package bubble_test

import (
	"testing"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

// A lead shapes a pitch from a Dump idea, takes it to the table and bets on it:
// a bubble in the team's project, owned by a member, due at the cycle's end,
// in that member's Inbox. Past its cycle and still open, it is over appetite.
func TestPitchBetInbox(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	bea := w.user(t, "bea@example.com", "Bea")
	if err := bubble.SetTeamMember(w.app, w.person, team, bea.Id, "member"); err != nil {
		t.Fatal(err)
	}
	idea, err := bubble.IdeaCapture(w.app, bea, team, "Saved cards", "three buyers asked")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := bubble.PitchFromIdea(w.app, bea, idea.ID); err == nil {
		t.Error("a member shaped a pitch")
	}
	p, err := bubble.PitchFromIdea(w.app, w.person, idea.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "draft" || p.Title != "Saved cards" || len(p.Ideas) != 1 {
		t.Fatalf("a pitch from an idea: %+v", p)
	}
	if _, err := bubble.PitchRead(w.app, bea, p.ID); err == nil {
		t.Error("a member read a draft")
	}
	now := time.Now()
	in := bubble.BetIn{Workspace: w.ws.Id, Owners: []string{bea.Id}}
	if _, err := bubble.Bet(w.app, w.person, p.ID, in, now); err == nil {
		t.Error("a draft was bet on")
	}
	ready, small := "ready", "small"
	if _, err := bubble.PitchWrite(w.app, w.person, p.ID, bubble.PitchEdit{Status: &ready, Appetite: &small}); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.PitchRead(w.app, bea, p.ID); err != nil {
		t.Errorf("the team does not read a ready pitch: %v", err)
	}
	if _, err := bubble.Bet(w.app, w.person, p.ID, bubble.BetIn{Workspace: w.ws.Id}, now); err == nil {
		t.Error("a bet with no owner")
	}

	bet, err := bubble.Bet(w.app, w.person, p.ID, in, now)
	if err != nil {
		t.Fatal(err)
	}
	if bet.Status != "bet" || bet.Bubble == "" {
		t.Fatalf("after the bet: %+v", bet)
	}
	b, err := w.app.FindRecordById("bubbles", bet.Bubble)
	if err != nil {
		t.Fatal(err)
	}
	cycles, _ := bubble.TeamBetCycles(w.app, team, now)
	if b.GetString("pitch") != p.ID || b.GetInt("bet_cycle") != cycles.Next.Number || b.GetString("appetite") != "small" {
		t.Errorf("the bubble does not carry its bet: pitch %q cycle %d appetite %q", b.GetString("pitch"), b.GetInt("bet_cycle"), b.GetString("appetite"))
	}
	if got := b.GetStringSlice("owners"); len(got) != 1 || got[0] != bea.Id {
		t.Errorf("owners %v", got)
	}
	// The betting table reads the bet back off the pitch: cycle and owners.
	if got, err := bubble.PitchRead(w.app, w.person, p.ID); err != nil || got.BetCycle != cycles.Next.Number || len(got.Owners) != 1 || got.Owners[0].ID != bea.Id || got.BetAt == "" || got.Closed {
		t.Errorf("the pitch does not say its bet: %+v, %v", got, err)
	}
	if it, _ := w.app.FindRecordById("dump_items", idea.ID); it.GetString("bubble") != bet.Bubble {
		t.Error("the idea it was shaped from does not point at the bet")
	}

	cards, err := bubble.Inbox(w.app, bea, now)
	if err != nil || len(cards) != 1 || !cards[0].Mine || cards[0].When != "next" || cards[0].OverAppetite {
		t.Fatalf("bea's Inbox: %+v, %v", cards, err)
	}
	late := cycles.Next.End.Add(time.Hour)
	if cards, _ := bubble.Inbox(w.app, bea, late); len(cards) != 1 || !cards[0].OverAppetite {
		t.Errorf("past its cycle and open, not over appetite: %+v", cards)
	}
	stranger := w.user(t, "cal@example.com", "Cal")
	if cards, _ := bubble.Inbox(w.app, stranger, now); len(cards) != 0 {
		t.Errorf("someone else's Inbox shows the bet: %d", len(cards))
	}
}

// Passing sends a ready pitch back to draft; nothing waits in a queue.
func TestPitchPass(t *testing.T) {
	w := newWorld(t)
	title, ready := "Supplier portal", "ready"
	p, err := bubble.PitchWrite(w.app, w.person, "", bubble.PitchEdit{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.PitchWrite(w.app, w.person, p.ID, bubble.PitchEdit{Status: &ready}); err != nil {
		t.Fatal(err)
	}
	got, err := bubble.Pass(w.app, w.person, p.ID, time.Now())
	if err != nil || got.Status != "draft" || got.PassedAt == "" {
		t.Errorf("passed: %+v, %v", got, err)
	}
}

// A bet can be taken back while its owners have not broken it down: the
// pitch returns to the table, its bubble goes and its idea is back in the
// Dump. Once its bubble has threads it is work, and it is refused.
func TestUnbet(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	idea, err := bubble.IdeaCapture(w.app, w.person, team, "Saved cards", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := bubble.PitchFromIdea(w.app, w.person, idea.ID)
	if err != nil {
		t.Fatal(err)
	}
	ready := "ready"
	if _, err := bubble.PitchWrite(w.app, w.person, p.ID, bubble.PitchEdit{Status: &ready}); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.Unbet(w.app, w.person, p.ID); bubble.KindOf(err) != bubble.KindInvalid {
		t.Errorf("a pitch not bet on was un-bet: %v", err)
	}
	bet, err := bubble.Bet(w.app, w.person, p.ID, bubble.BetIn{Workspace: w.ws.Id, Owners: []string{w.person.Id}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	back, err := bubble.Unbet(w.app, w.person, p.ID)
	if err != nil || back.Status != "ready" || back.Bubble != "" {
		t.Fatalf("unbet: %+v %v", back, err)
	}
	if _, err := w.app.FindRecordById("bubbles", bet.Bubble); err == nil {
		t.Error("the bet's bubble is still there")
	}
	if it, _ := w.app.FindRecordById("dump_items", idea.ID); it.GetString("bubble") != "" {
		t.Error("the idea still points at the bubble that went")
	}

	bet, err = bubble.Bet(w.app, w.person, p.ID, bubble.BetIn{Workspace: w.ws.Id, Owners: []string{w.person.Id}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.CreateThread(w.app, w.person, w.ws, "Save the card", bet.Bubble); err != nil {
		t.Fatal(err)
	}
	if _, err := bubble.Unbet(w.app, w.person, p.ID); err == nil {
		t.Error("a bet broken down into threads was taken back")
	}
}
