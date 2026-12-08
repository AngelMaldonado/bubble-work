package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The checkout: when a person's machine collects their Report by itself
// (internal/bubble/checkout.go, `bw collect due`). A team sets the default:
// `checkout_time` ("18:30"; empty is none), its working days
// (`checkout_days`, ISO weekdays 1–7; empty is Monday to Friday) and its
// `holidays` (days, "2026-12-25"). A person may set their own time, their
// time zone and the days they said "not today" (`checkout_skips`); hidden
// from the records API, read and written only by the checkout operations.
func init() {
	m.Register(func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		teams.Fields.Add(&core.TextField{Name: "checkout_time", Max: 5})
		teams.Fields.Add(&core.JSONField{Name: "checkout_days", MaxSize: 200})
		teams.Fields.Add(&core.JSONField{Name: "holidays", MaxSize: 20_000})
		if err := app.Save(teams); err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		users.Fields.Add(&core.TextField{Name: "checkout_time", Max: 5, Hidden: true})
		users.Fields.Add(&core.TextField{Name: "tz", Max: 64, Hidden: true})
		users.Fields.Add(&core.JSONField{Name: "checkout_skips", MaxSize: 5_000, Hidden: true})
		return app.Save(users)
	}, func(app core.App) error {
		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		for _, f := range []string{"checkout_time", "checkout_days", "holidays"} {
			teams.Fields.RemoveByName(f)
		}
		if err := app.Save(teams); err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		for _, f := range []string{"checkout_time", "tz", "checkout_skips"} {
			users.Fields.RemoveByName(f)
		}
		return app.Save(users)
	})
}
