// Command bubble is the Bubble Work server.
//
// One binary: PocketBase as an embedded Go framework carrying the database,
// identity, API rules, realtime and the admin dashboard, with Bubble's own model
// mounted on top of it. See PLAN.md.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"
	"github.com/pocketbase/pocketbase/tools/osutils"

	"github.com/AngelMaldonado/bubble-work/internal/aiedit"
	"github.com/AngelMaldonado/bubble-work/internal/boot"
	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/bwdist"
	"github.com/AngelMaldonado/bubble-work/internal/channels"
	"github.com/AngelMaldonado/bubble-work/internal/devdemo"
	"github.com/AngelMaldonado/bubble-work/internal/devices"
	"github.com/AngelMaldonado/bubble-work/internal/dumper"
	"github.com/AngelMaldonado/bubble-work/internal/grillme"
	"github.com/AngelMaldonado/bubble-work/internal/mcpapi"
	"github.com/AngelMaldonado/bubble-work/internal/release"
	"github.com/AngelMaldonado/bubble-work/internal/report"
	"github.com/AngelMaldonado/bubble-work/internal/skilldist"
	"github.com/AngelMaldonado/bubble-work/internal/tree"
	"github.com/AngelMaldonado/bubble-work/internal/watcher"
	"github.com/AngelMaldonado/bubble-work/web"

	// Registers the schema migrations by side effect. Without this import the
	// binary starts against an empty database and every rule silently refers to
	// collections that do not exist.
	_ "github.com/AngelMaldonado/bubble-work/migrations"
)

// version is stamped at build time from git — see scripts/build.sh. A deployed
// binary that cannot say what it is makes every incident start with a guess.
var version = "dev"

func main() {
	app := pocketbase.New()
	app.RootCmd.Version = version

	// Automigrate writes a migration file when the schema is changed from the
	// dashboard, and only while running under `go run` — so a change made by
	// clicking in dev still ends up in the repository, and a production binary
	// never writes to its own source tree.
	migratecmd.MustRegister(app, app.RootCmd, migratecmd.Config{
		Automigrate: osutils.IsProbablyGoRun(),
	})

	// Where the markdown tree lives: one git repository per workspace, beside the
	// database rather than inside it. `BUBBLE_REPOS` moves it without touching a row.
	repos := os.Getenv("BUBBLE_REPOS")
	if repos == "" {
		repos = "./repos"
	}
	t, err := tree.New(repos)
	if err != nil {
		log.Fatal(err)
	}

	app.RootCmd.AddCommand(personCommand(app))
	// The people `just dev seed agents` creates, and their purge when dev stops.
	app.RootCmd.AddCommand(simulatedCommand(app))

	// The launcher that can undo an update. `serve` is still there and still
	// serves: `boot` is what launches and watches it, and in development —
	// where the binary is rebuilt by hand — `serve` is used directly.
	app.RootCmd.AddCommand(bootCommand(version))

	bubble.Register(app, t)

	// The agent surface. Every tool calls the same function the REST route calls,
	// so the two cannot drift and neither can bypass what the other enforces.
	mcpapi.Register(app, t)
	grillme.Register(app, t)
	// Reports: drafted at a person's checkout by `bw collect`, confirmed by them.
	report.Register(app, t)
	// A person's own hardware (the ESP collector), over the embedded MQTT broker.
	devices.Register(app, devdemo.Enabled())
	// Edit with AI: a proposal for a document's text, applied by the person.
	aiedit.Register(app)
	// The Watcher: wraps up each team's window of work on a schedule.
	runner := watcher.Register(app, t)
	// The Dumper: labels what lands in the Dump and keeps its themes.
	sorter := dumper.Register(app)
	// The dev demo kit, only under `just dev` (BUBBLE_DEV_DEMO=1).
	devdemo.Register(app, t, runner, sorter)

	// Where what is not written in the app enters the Dump. Each channel is a
	// compiled plugin that registers itself (see `whatsapp.go`); here only the
	// ones the binary brings are mounted.
	channels.Mount(app)

	// What is running here. With no session and without touching the database
	// on purpose: it is the container's health check and what an updater looks
	// at before and after changing the image, and an answer that needs the
	// database cannot tell "starting" from "broken". The version of a
	// self-hosted binary is not a secret: whoever can ask for it can read the
	// same number in the interface.
	// And whether there is a newer one. The cache never waits for the network:
	// this route is the container's health check — twice a minute — and one
	// that depended on the internet would declare sick an instance that is only
	// isolated.
	latest := release.New(6 * time.Hour)
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/version", func(e *core.RequestEvent) error {
			tag, checked := latest.Latest()
			out := map[string]any{"version": version, "latest": tag}
			out["stale"] = release.Newer(version, tag)
			if !checked.IsZero() {
				out["checked"] = checked.UTC().Format(time.RFC3339)
			}
			// Whether it can update itself. The UI offers no button that would
			// do nothing: an instance launched with `serve` by hand has nobody to
			// undo the update, so it is not offered one.
			out["boot"] = os.Getenv(boot.ChildEnv) != ""
			return e.JSON(http.StatusOK, out)
		})
		return se.Next()
	})

	mountUpdate(app, version, latest)

	// bw, served by the instance (before the SPA: /bw/<code> is its page).
	bwdist.Register(app)
	skilldist.Register(app)

	// The SPA, last: a catch-all route must not shadow /api or /mcp, and
	// registering it after them is what keeps that true. `true` serves index.html
	// for an unknown path, which is what a client-side router needs.
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/{path...}", apis.Static(web.Dist(), true))
		return se.Next()
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
