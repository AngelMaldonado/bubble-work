package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/boot"
	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/internal/release"
)

// mountUpdate puts up the door that updates this instance.
//
// It updates nothing by itself: it downloads, checks, leaves the binary
// installed and exits with `PendingExit`. Whoever changes the version in force
// and knows how to undo it is `bubble boot`, the outer process — and it is
// outside precisely so it stays alive when the inner one does not start.
//
// Only the global lead. It is the same boundary as the rest of the
// department's layer, and here it is also the only one: updating affects
// everybody. Messages are in the request's language.
func mountUpdate(app core.App, version string, latest *release.Cache) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/update", func(e *core.RequestEvent) error {
			auth := e.Auth
			lang := bubble.RequestLang(e)
			if auth == nil || auth.Collection().Name != "users" || auth.GetString("role") != "lead" {
				return e.JSON(http.StatusForbidden, map[string]string{
					"message": i18n.Sprintf(lang, "updating belongs to the department's lead"),
				})
			}
			// With no watching launcher there is nobody to ask, and letting
			// someone press a button that does nothing is worse than not having it.
			if os.Getenv(boot.ChildEnv) == "" {
				return e.JSON(http.StatusConflict, map[string]string{
					"message": i18n.Sprintf(lang, "this instance does not run under `bubble boot`, so it cannot update itself"),
				})
			}

			tag, _ := latest.Latest()
			if body := struct {
				Version string `json:"version"`
			}{}; e.BindBody(&body) == nil && body.Version != "" {
				tag = body.Version
			}
			if !release.Newer(version, tag) {
				return e.JSON(http.StatusBadRequest, map[string]string{
					"message": i18n.Sprintf(lang, "there is nothing newer than %s", version),
				})
			}

			store := boot.Store{Dir: boot.Dir(os.Getenv("BUBBLE_DATA"))}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()

			dst := store.Binary(tag)
			if err := os.MkdirAll(store.Dir+"/versions", 0o755); err != nil {
				return e.JSON(http.StatusInternalServerError, map[string]string{"message": err.Error()})
			}
			cl := &http.Client{Timeout: 5 * time.Minute}
			if err := release.Download(ctx, cl, tag, runtime.GOOS, runtime.GOARCH, dst); err != nil {
				return e.JSON(http.StatusBadGateway, map[string]string{"message": i18n.Render(err, lang)})
			}

			// The copy BEFORE restarting, and not optional here.
			//
			// Going back returns the binary, not the schema: migrations run on
			// start and only go one way. If the new version migrates and then
			// fails, this copy is all that is left. It is a file of the
			// database, not a backup of the whole volume.
			name := fmt.Sprintf("antes-de-%s.zip", tag)
			if err := app.CreateBackup(ctx, name); err != nil {
				return e.JSON(http.StatusInternalServerError, map[string]string{
					"message": i18n.Sprintf(lang, "could not copy the database before updating, so not updating: %s", err.Error()),
				})
			}

			if err := store.SetNext(tag); err != nil {
				return e.JSON(http.StatusInternalServerError, map[string]string{"message": err.Error()})
			}

			// It answers BEFORE leaving: whoever pressed the button has the right
			// to know it was accepted, and as soon as this process ends there
			// will be nobody to tell them.
			_ = e.JSON(http.StatusAccepted, map[string]any{
				"from": version, "to": tag, "backup": name,
			})
			go func() {
				time.Sleep(time.Second)
				os.Exit(boot.PendingExit)
			}()
			return nil
		})
		return se.Next()
	})
}
