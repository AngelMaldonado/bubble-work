package bubble

import (
	"regexp"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Who sent a WhatsApp capture (migrations/1788577000_whatsapp_people.go).
//
// Each person may link their own WhatsApp number. A capture from it is signed
// by them; one from a number nobody linked stays signed by whoever linked the
// channel, marked `sender_unknown`. The number is hidden: only the server and
// its owner read it, here.

// CanonicalNumber is a phone number as it is stored and compared: digits only,
// with the international code. Mexico's and Argentina's mobile prefix (52 1,
// 54 9) is dropped, because WhatsApp writes some numbers with it and people
// usually type theirs without it.
func CanonicalNumber(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	n := b.String()
	if len(n) == 13 && (strings.HasPrefix(n, "521") || strings.HasPrefix(n, "549")) {
		n = n[:2] + n[3:]
	}
	return n
}

// PersonForNumber is the person who linked this WhatsApp number, if anybody.
func PersonForNumber(app core.App, number string) *core.Record {
	n := CanonicalNumber(number)
	if n == "" {
		return nil
	}
	u, err := app.FindFirstRecordByData("users", "whatsapp", n)
	if err != nil {
		return nil
	}
	return u
}

// The number inside a capture's `source_from` ("Ana (+5215512345678) ·
// WhatsApp", "+52 55 1234 5678 · WhatsApp"): digits, maybe spaced.
var fromNumber = regexp.MustCompile(`\+(\d[\d \-]{5,22}\d)`)

func numberInFrom(from string) string {
	if m := fromNumber.FindStringSubmatch(from); m != nil {
		return CanonicalNumber(m[1])
	}
	return ""
}

// WhatsAppLink is a person's own number, and how many earlier captures
// linking it claimed.
type WhatsAppLink struct {
	Number  string `json:"number"`
	Claimed int    `json:"claimed,omitempty"`
}

type whatsappIn struct {
	Number string `json:"number"`
}

func init() {
	Declare(Op[struct{}, WhatsAppLink]{
		Kind:   OpReads,
		Routes: []string{"GET /api/me/whatsapp"},
		Run: func(c Ctx, _ struct{}) (WhatsAppLink, error) {
			if !isPersonAuth(c.Auth) {
				return WhatsAppLink{}, ErrNotAPerson
			}
			u, err := c.App.FindRecordById("users", c.Auth.Id)
			if err != nil {
				return WhatsAppLink{}, err
			}
			return WhatsAppLink{Number: u.GetString("whatsapp")}, nil
		},
	})
	Declare(Op[whatsappIn, WhatsAppLink]{
		Kind:   OpSets,
		Routes: []string{"PUT /api/me/whatsapp"},
		Run: func(c Ctx, in whatsappIn) (WhatsAppLink, error) {
			return LinkWhatsApp(c.App, c.Auth, in.Number)
		},
	})
}

// LinkWhatsApp sets (or, empty, clears) the person's own WhatsApp number, and
// signs as theirs the earlier captures that came from it in their teams.
func LinkWhatsApp(app core.App, auth *core.Record, number string) (WhatsAppLink, error) {
	if !isPersonAuth(auth) {
		return WhatsAppLink{}, ErrNotAPerson
	}
	n := CanonicalNumber(number)
	if strings.TrimSpace(number) != "" && (len(n) < 8 || len(n) > 15) {
		return WhatsAppLink{}, Invalid(i18n.Errorf("a WhatsApp number has its country code and 8 to 15 digits, like +52 55 1234 5678"))
	}
	if n != "" {
		if other := PersonForNumber(app, n); other != nil && other.Id != auth.Id {
			return WhatsAppLink{}, Invalid(i18n.Errorf("somebody else already linked that number"))
		}
	}
	u, err := app.FindRecordById("users", auth.Id)
	if err != nil {
		return WhatsAppLink{}, err
	}
	u.Set("whatsapp", n)
	if err := app.Save(u); err != nil {
		return WhatsAppLink{}, err
	}
	out := WhatsAppLink{Number: n}
	if n == "" {
		return out, nil
	}
	// What came from it before, in the teams the person is in, and is still
	// signed by whoever linked the channel.
	rows, err := app.FindRecordsByFilter("dump_items", "source = 'whatsapp' && sender_unknown = true", "", 0, 0, dbx.Params{})
	if err != nil {
		return out, nil
	}
	for _, r := range rows {
		if numberInFrom(r.GetString("source_from")) != n || !InTeam(app, u, r.GetString("team")) {
			continue
		}
		r.Set("captured_by", u.Id)
		r.Set("sender_unknown", false)
		if err := app.Save(r); err == nil {
			out.Claimed++
		}
	}
	return out, nil
}

// CaptureSender is whom a capture from a channel is signed by: the person who
// linked the sender's number, if they are in the channel's team; otherwise
// whoever linked the channel, and the sender is unknown.
func CaptureSender(app core.App, team, owner, number string) (signer string, unknown bool) {
	if p := PersonForNumber(app, number); p != nil && InTeam(app, p, team) {
		return p.Id, false
	}
	return owner, true
}
