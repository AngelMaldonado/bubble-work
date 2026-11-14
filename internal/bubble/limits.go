package bubble

import (
	"net/http"

	"github.com/AngelMaldonado/bubble-work/internal/tree"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

// defaultTextMax is what PocketBase applies to a text field without `Max`: an
// "uncapped" field is NOT unlimited. If the client didn't know it, a 5001-char
// name would be exactly the silent rejection this avoids.
const defaultTextMax = 5000

// registerLimits publishes how much fits in each text field.
//
// The server already knows it —it is its schema— and until now only said so
// when REJECTING: a PATCH with a 400 that the screen, which saves on its own
// when you stop typing, had nowhere to show. This way the writer learns before
// saving, while they can still trim.
//
// Derived from the schema on each request and not copied into the client: two
// lists of caps drift apart, and the one left behind is the one saying «fits»
// about something the server rejects. A migration that changes a cap changes
// this by itself.
func registerLimits(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/limits", func(e *core.RequestEvent) error {
			// The caps and what can be uploaded, through the same door: both
			// are «what the server accepts», and the client already asked this once.
			return e.JSON(http.StatusOK, map[string]any{
				"fields": Limits(e.App),
				"accept": tree.Accepts(),
				"bytes":  assetLimit(),
			})
		}).Bind(apis.RequireAuth())
		return se.Next()
	})
}

// Limits: `collection.field` → characters, of each text field of our own
// collections (neither the system ones nor views, which are not written).
func Limits(app core.App) map[string]int {
	out := map[string]int{}
	cols, err := app.FindAllCollections(core.CollectionTypeBase, core.CollectionTypeAuth)
	if err != nil {
		return out
	}
	for _, c := range cols {
		if c.System && c.Name != "users" {
			continue
		}
		for _, f := range c.Fields {
			switch t := f.(type) {
			case *core.TextField:
				if t.Hidden || t.System || t.PrimaryKey {
					continue
				}
				max := t.Max
				if max <= 0 {
					max = defaultTextMax
				}
				out[c.Name+"."+t.Name] = max
			case *core.EditorField:
				// This one is measured in BYTES, not characters. Published anyway:
				// at five megabytes, counting characters instead of bytes is only
				// wrong for text nobody writes by hand.
				if t.Hidden || t.System {
					continue
				}
				out[c.Name+"."+t.Name] = int(t.CalculateMaxBodySize())
			}
		}
	}
	return out
}
