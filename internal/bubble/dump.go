package bubble

import (
	"net/http"
	"net/url"

	"github.com/pocketbase/pocketbase/core"
)

// ideaTeamOnUpdate is the REST door of mayMoveIdea (moving an item to another
// team, or to the bucket) and of IdeaDecide's rule for the bucket: an idea
// from it that becomes work takes the team of that work.
func ideaTeamOnUpdate(e *core.RecordRequestEvent) error {
	if !isPersonAuth(e.Auth) {
		return e.Next()
	}
	if err := mayMoveIdea(e.App, e.Auth, e.Record.Original().GetString("team"), e.Record.GetString("team")); err != nil {
		return e.ForbiddenError(err.Error(), err)
	}
	if e.Record.GetString("team") == "" {
		if th := e.Record.GetString("thread"); th != "" {
			if r, err := e.App.FindRecordById("threads", th); err == nil {
				e.Record.Set("team", WorkspaceTeam(e.App, r.GetString("workspace")).ID)
			}
		} else if b := e.Record.GetString("bubble"); b != "" {
			if r, err := e.App.FindRecordById("bubbles", b); err == nil {
				e.Record.Set("team", WorkspaceTeam(e.App, r.GetString("workspace")).ID)
			}
		}
	}
	return e.Next()
}

// registerDump wires what the Dump needs beyond its rules:
//
//   - who sent a WhatsApp message (`source_from`) reaches the author and the
//     team's leads, not every member who now sees the item;
//   - image links written before the rename (`/api/files/inbox_items/…`) and
//     copied into thread documents keep working.
func registerDump(app core.App) {
	app.OnRecordEnrich("dump_items").BindFunc(func(e *core.RecordEnrichEvent) error {
		auth := e.RequestInfo.Auth
		if auth == nil || (!IsSuperuser(auth) && !mayEditIdea(e.App, auth, e.Record)) {
			e.Record.Hide("source_from")
		}
		return e.Next()
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/files/inbox_items/{record}/{file}", func(e *core.RequestEvent) error {
			to := "/api/files/dump_items/" + url.PathEscape(e.Request.PathValue("record")) + "/" +
				url.PathEscape(e.Request.PathValue("file"))
			if q := e.Request.URL.RawQuery; q != "" {
				to += "?" + q
			}
			return e.Redirect(http.StatusMovedPermanently, to)
		})
		return se.Next()
	})
}
