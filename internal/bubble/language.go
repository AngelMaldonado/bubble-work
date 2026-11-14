package bubble

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/inflector"
	"github.com/pocketbase/pocketbase/tools/router"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
	"github.com/AngelMaldonado/bubble-work/prompts"
)

// The instance's language (`features.language`, set by a global lead): the
// default for people and the language agents are addressed in. A person may
// read the UI in another (their prefs); the app tells the server which with the
// X-Bubble-Lang header.

// InstanceLang is the instance's language; English if unset.
func InstanceLang(app core.App) string {
	if app == nil {
		return i18n.EN
	}
	f, err := app.FindFirstRecordByFilter("features", "id != ''")
	if err == nil {
		if l := f.GetString("language"); i18n.Supported(l) {
			return l
		}
	}
	return i18n.EN
}

// RequestLang is the language a request is answered in: what the app says the
// person reads, else the instance's.
func RequestLang(e *core.RequestEvent) string {
	if l := e.Request.Header.Get("X-Bubble-Lang"); i18n.Supported(l) {
		return l
	}
	return InstanceLang(e.App)
}

// registerLanguage renders translatable errors (i18n.Errorf) in the request's
// language at the edge, and points the embedded prompts at the instance's
// language.
func registerLanguage(app core.App) {
	prompts.Lang = func() string { return InstanceLang(app) }
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.BindFunc(func(e *core.RequestEvent) error {
			err := e.Next()
			if err == nil {
				return nil
			}
			var apiErr *router.ApiError
			if errors.As(err, &apiErr) {
				if raw, ok := apiErr.RawData().(error); ok {
					var m *i18n.Msg
					if errors.As(raw, &m) {
						// Sentenize, as PocketBase does when it builds the error.
						apiErr.Message = inflector.Sentenize(m.In(RequestLang(e)))
					}
				}
				return err
			}
			var m *i18n.Msg
			if errors.As(err, &m) {
				return e.BadRequestError(m.In(RequestLang(e)), err)
			}
			return err
		})
		return se.Next()
	})
}
