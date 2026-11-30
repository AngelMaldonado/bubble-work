package bubble_test

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
)

func TestCanonicalNumber(t *testing.T) {
	for in, want := range map[string]string{
		"+52 55 1234 5678":   "525512345678",
		"5215512345678":      "525512345678", // WhatsApp's form of a Mexican mobile
		"+54 9 11 2345 6789": "541123456789", // and an Argentinian one
		"+1 (415) 555-0100":  "14155550100",
		"":                   "",
	} {
		if got := bubble.CanonicalNumber(in); got != want {
			t.Errorf("CanonicalNumber(%q) = %q, want %q", in, got, want)
		}
	}
}

// A WhatsApp capture is signed by whoever linked the sender's number, if they
// are in the team; linking a number claims what already came from it.
func TestWhatsAppCapturesAreSignedBySender(t *testing.T) {
	w := newWorld(t)
	team := w.ws.GetString("team")
	users, _ := w.app.FindCollectionByNameOrId("users")
	beto := core.NewRecord(users)
	beto.Set("email", "beto@example.com")
	beto.Set("name", "Beto")
	beto.Set("role", "member")
	beto.Set("verified", true)
	beto.SetPassword("longpassword1")
	if err := w.app.Save(beto); err != nil {
		t.Fatal(err)
	}

	// Before anybody linked it: signed by the channel's owner, sender unknown.
	signer, unknown := bubble.CaptureSender(w.app, team, w.person.Id, "5215512345678")
	if signer != w.person.Id || !unknown {
		t.Fatalf("unlinked number: signed by %q, unknown %v", signer, unknown)
	}

	// An earlier capture from Beto's phone, signed by the owner.
	dump, _ := w.app.FindCollectionByNameOrId("dump_items")
	old := core.NewRecord(dump)
	old.Set("note", "Check the fares")
	old.Set("team", team)
	old.Set("source", "whatsapp")
	old.Set("source_from", "Beto (+52 1 55 1234 5678) · WhatsApp")
	old.Set("captured_by", w.person.Id)
	old.Set("sender_unknown", true)
	if err := w.app.Save(old); err != nil {
		t.Fatal(err)
	}

	// Beto links his number while not in the team: nothing of the team's is his.
	link, err := bubble.LinkWhatsApp(w.app, beto, "+52 55 1234 5678")
	if err != nil || link.Number != "525512345678" || link.Claimed != 0 {
		t.Fatalf("link outside the team: %+v, %v", link, err)
	}
	if s, _ := bubble.CaptureSender(w.app, team, w.person.Id, "5215512345678"); s != w.person.Id {
		t.Error("someone outside the team never signs its captures")
	}

	// In the team, linking again claims the earlier capture.
	members, _ := w.app.FindCollectionByNameOrId("team_members")
	row := core.NewRecord(members)
	row.Set("team", team)
	row.Set("user", beto.Id)
	row.Set("role", "member")
	if err := w.app.Save(row); err != nil {
		t.Fatal(err)
	}
	link, err = bubble.LinkWhatsApp(w.app, beto, "+52 55 1234 5678")
	if err != nil || link.Claimed != 1 {
		t.Fatalf("link in the team: %+v, %v", link, err)
	}
	got, _ := w.app.FindRecordById("dump_items", old.Id)
	if got.GetString("captured_by") != beto.Id || got.GetBool("sender_unknown") {
		t.Errorf("the earlier capture is not his: by %q, unknown %v", got.GetString("captured_by"), got.GetBool("sender_unknown"))
	}
	if s, u := bubble.CaptureSender(w.app, team, w.person.Id, "5215512345678"); s != beto.Id || u {
		t.Errorf("a new capture is signed by %q (unknown %v), want Beto", s, u)
	}

	// Nobody else may take the same number; a bad one is refused.
	if _, err := bubble.LinkWhatsApp(w.app, w.person, "52 55 1234 5678"); err == nil {
		t.Error("a number somebody linked is refused to another person")
	}
	if _, err := bubble.LinkWhatsApp(w.app, w.person, "123"); err == nil {
		t.Error("a number without enough digits is refused")
	}
	// Clearing it unlinks.
	if link, err := bubble.LinkWhatsApp(w.app, beto, ""); err != nil || link.Number != "" {
		t.Errorf("clearing: %+v, %v", link, err)
	}
}
