package devdemo

import (
	"github.com/AngelMaldonado/bubble-work/internal/testapp"
	"testing"

	"github.com/pocketbase/pocketbase/core"

	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

func TestDemoAccountPassword(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testapp.Close(app) })
	if _, err := core.NewMigrationsRunner(app, core.AppMigrations).Up(); err != nil {
		t.Fatal(err)
	}

	k := &kit{app: app}
	var newcomer persona
	for _, p := range personas {
		if p.Newcomer {
			newcomer = p
		}
	}
	if newcomer.Email == "" {
		t.Fatal("no newcomer persona")
	}
	u, err := k.create(nil, newcomer, "")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := app.FindAuthRecordByEmail("users", u.Email())
	if err != nil {
		t.Fatal(err)
	}
	if !stored.Verified() || !stored.ValidatePassword("demo1234") {
		t.Fatal("demo account must be verified and accept the documented password")
	}
	if stored.GetString("role") != "member" {
		t.Fatal("password sign-in must not grant a global lead role")
	}
}
