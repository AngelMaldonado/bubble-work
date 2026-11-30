package migrations

import (
	"strings"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Who sent a WhatsApp capture.
//
// A team's WhatsApp is linked by one person, and everything it captures was
// signed by them: the real sender was only in `source_from`, a name and a
// phone number that members are not shown. Now each person may give their own
// WhatsApp number (`users.whatsapp`, hidden: only the server and its owner,
// through bubble.MyWhatsApp, read it), and a capture from that number is
// theirs.
//
// `dump_items.sender_unknown` marks the captures still signed by whoever
// linked the channel in the name of a sender nobody linked: every WhatsApp one
// so far. Linking a number claims the ones that came from it.
//
// The number is written only by that operation (it normalizes it and refuses
// one somebody else linked), never straight onto the record; `sender_unknown`
// only by the capture and the claim, never by a client.
const whatsappGuard = ` && @request.body.whatsapp:isset = false`
const senderGuard = ` && @request.body.sender_unknown:isset = false`

func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		if users.Fields.GetByName("whatsapp") == nil {
			users.Fields.Add(&core.TextField{Name: "whatsapp", Hidden: true, Max: 32})
		}
		users.AddIndex("idx_users_whatsapp", true, "whatsapp", "whatsapp != ''")
		for _, rule := range []**string{&users.CreateRule, &users.UpdateRule} {
			if *rule != nil && **rule != "" && !strings.HasSuffix(**rule, whatsappGuard) {
				*rule = types.Pointer("(" + **rule + ")" + whatsappGuard)
			}
		}
		if err := app.Save(users); err != nil {
			return err
		}

		dump, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		if dump.Fields.GetByName("sender_unknown") == nil {
			dump.Fields.Add(&core.BoolField{Name: "sender_unknown"})
		}
		for _, rule := range []**string{&dump.CreateRule, &dump.UpdateRule} {
			if *rule != nil && **rule != "" && !strings.HasSuffix(**rule, senderGuard) {
				*rule = types.Pointer("(" + **rule + ")" + senderGuard)
			}
		}
		if err := app.Save(dump); err != nil {
			return err
		}
		_, err = app.DB().NewQuery("UPDATE dump_items SET sender_unknown = TRUE WHERE source = 'whatsapp'").Execute()
		return err
	}, func(app core.App) error {
		if users, err := app.FindCollectionByNameOrId("users"); err == nil {
			users.RemoveIndex("idx_users_whatsapp")
			users.Fields.RemoveByName("whatsapp")
			for _, rule := range []**string{&users.CreateRule, &users.UpdateRule} {
				if *rule != nil {
					s := **rule
					if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"+whatsappGuard) {
						*rule = types.Pointer(s[1 : len(s)-len(whatsappGuard)-1])
					}
				}
			}
			if err := app.Save(users); err != nil {
				return err
			}
		}
		if dump, err := app.FindCollectionByNameOrId("dump_items"); err == nil {
			dump.Fields.RemoveByName("sender_unknown")
			for _, rule := range []**string{&dump.CreateRule, &dump.UpdateRule} {
				if *rule != nil {
					s := **rule
					if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"+senderGuard) {
						*rule = types.Pointer(s[1 : len(s)-len(senderGuard)-1])
					}
				}
			}
			return app.Save(dump)
		}
		return nil
	})
}
