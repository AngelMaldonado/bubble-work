package bubble

import (
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// People management: the global lead adds, changes the role, deletes and
// restores.
//
// Until this, a person could only be created from the terminal (`just dev person`)
// and never deleted: a comment needs an author. Deleting is MARKING (`deleted_at`);
// see the `soft_delete_users` migration for what that implies.
//
// Own routes rather than the records API for what has locks a rule cannot
// express: a rule answers "may you touch this row?", never "how many global
// leads would be left?".

// deletedPersonKeep: how long a deleted person's personal data is kept. Within
// that window, restoring them leaves them as they were; after it, the job
// purges it and only the account remains, as the signature of what they wrote.
const deletedPersonKeep = 30 * 24 * time.Hour

// personalData: what belongs to the PERSON and not to the work — it goes with
// the purge. What they wrote (threads, comments, events, artifacts, versions)
// stays: it is the department's history, and carries their name.
var personalData = []struct{ collection, field string }{
	{"agent_tokens", "owner"},
	{"prefs", "user"},
	{"presence", "user"},
	{"personal_notes", "owner"},
	{"personal_assets", "owner"},
	{"inventory_access", "user"},
	{"memberships", "user"},
	{"team_members", "user"},
}

// sweepDeletedPeople purges whoever has been deleted for more than
// `deletedPersonKeep` and was not purged since. Returns how many.
func sweepDeletedPeople(app core.App, now time.Time) int {
	cutoff := now.Add(-deletedPersonKeep).UTC().Format("2006-01-02 15:04:05.000Z")
	rows, err := app.FindRecordsByFilter("users",
		"deleted_at != '' && deleted_at < {:c} && (purged_at = '' || purged_at < deleted_at)", "", 0, 0,
		dbx.Params{"c": cutoff})
	if err != nil {
		return 0
	}
	n := 0
	for _, u := range rows {
		if err := purgePerson(app, u, now); err != nil {
			app.Logger().Error("no se pudo purgar a una persona borrada", "user", u.Id, "error", err)
			continue
		}
		n++
	}
	return n
}

// purgePerson deletes their personal data, in one transaction: all or nothing.
// The account stays (name and email), so what they wrote is still signed.
func purgePerson(app core.App, u *core.Record, now time.Time) error {
	return app.RunInTransaction(func(tx core.App) error {
		for _, d := range personalData {
			rows, err := tx.FindRecordsByFilter(d.collection, d.field+" = {:u}", "", 0, 0, dbx.Params{"u": u.Id})
			if err != nil {
				continue // the collection does not exist in this instance
			}
			for _, r := range rows {
				if err := tx.Delete(r); err != nil {
					return err
				}
			}
		}
		// Their personal team goes with them, unless it has projects: those are
		// work, and deleting them would delete history.
		teams, _ := tx.FindRecordsByFilter("teams", "personal = true && owner = {:u}", "", 0, 0, dbx.Params{"u": u.Id})
		for _, t := range teams {
			if ws, _ := tx.FindRecordsByFilter("workspaces", "team = {:t}", "", 1, 0, dbx.Params{"t": t.Id}); len(ws) > 0 {
				continue
			}
			if err := tx.Delete(t); err != nil {
				return err
			}
		}
		stamp, _ := types.ParseDateTime(now)
		u.Set("avatar", nil)
		u.Set("purged_at", stamp)
		return tx.Save(u)
	})
}

func registerPeople(app core.App) {
	app.OnRecordUpdateRequest("users").BindFunc(keepAGlobalLead)
	app.Cron().MustAdd("bubblePeoplePurge", "41 3 * * *", func() {
		if n := sweepDeletedPeople(app, time.Now()); n > 0 {
			app.Logger().Info("deleted people purged", "count", n)
		}
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/people", createPerson).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/people/{id}/delete", softDeletePerson).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/people/{id}/restore", restorePerson).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}

// liveLeads counts the global leads that are not deleted.
func liveLeads(app core.App) (int, error) {
	var n int
	err := app.DB().Select("count(*)").From("users").
		Where(dbx.HashExp{"role": "lead"}).
		AndWhere(dbx.NewExp("(deleted_at = '' OR deleted_at IS NULL)")).
		Row(&n)
	return n, err
}

// keepAGlobalLead: removing the role from yourself, or from the last global
// lead, leaves the department with nobody to shape the plan or manage people —
// and only a superuser from the dashboard could fix it.
func keepAGlobalLead(e *core.RecordRequestEvent) error {
	info, err := e.RequestInfo()
	if err != nil {
		return err
	}
	role, sets := info.Body["role"]
	if !sets || e.Record.Original().GetString("role") != "lead" || role == "lead" {
		return e.Next()
	}
	if e.Auth != nil && e.Auth.Id == e.Record.Id {
		err := i18n.Errorf("you cannot remove the global lead role from yourself: ask another lead")
		return e.BadRequestError(err.Error(), err)
	}
	n, err := liveLeads(e.App)
	if err != nil {
		return err
	}
	if n <= 1 {
		err := i18n.Errorf("this is the last global lead: name another before removing the role")
		return e.BadRequestError(err.Error(), err)
	}
	return e.Next()
}

func requireGlobalLead(e *core.RequestEvent) error {
	if !isGlobalLead(e.Auth) {
		err := i18n.Errorf("only the global lead manages people")
		return e.ForbiddenError(err.Error(), err)
	}
	return nil
}

// createPerson adds a verified person: someone the lead vouches for, as with
// `just dev person` in the terminal.
func createPerson(e *core.RequestEvent) error {
	if err := requireGlobalLead(e); err != nil {
		return err
	}
	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := e.BindBody(&body); err != nil {
		err := i18n.Errorf("unreadable body")
		return e.BadRequestError(err.Error(), err)
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	if email == "" || len(body.Password) < 8 {
		err := i18n.Errorf("an email and a password of at least 8 characters are needed")
		return e.BadRequestError(err.Error(), err)
	}
	role := body.Role
	if role != "lead" {
		role = "member"
	}
	if _, err := e.App.FindAuthRecordByEmail("users", email); err == nil {
		err := i18n.Errorf("there is already an account with that email (if it is deleted, restore it)")
		return e.BadRequestError(err.Error(), err)
	}
	col, err := e.App.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}
	r := core.NewRecord(col)
	r.SetEmail(email)
	r.SetPassword(body.Password)
	r.SetVerified(true)
	// Nameable, like any new person (see `nameable`): without a visible email
	// they cannot be picked to be invited or put in charge.
	r.SetEmailVisibility(true)
	r.Set("display_name", strings.TrimSpace(body.Name))
	r.Set("role", role)
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, personJSON(r))
}

func personJSON(r *core.Record) map[string]any {
	return map[string]any{
		"id":           r.Id,
		"email":        r.Email(),
		"display_name": r.GetString("display_name"),
		"role":         r.GetString("role"),
		"deleted_at":   r.GetString("deleted_at"),
		"purged_at":    r.GetString("purged_at"),
	}
}

// softDeletePerson marks the person and removes them from everywhere at once:
// their `tokenKey` is rotated — no open session survives — and their agent
// tokens stop working through the middleware. Their memberships and what they
// wrote stay.
func softDeletePerson(e *core.RequestEvent) error {
	if err := requireGlobalLead(e); err != nil {
		return err
	}
	r, err := e.App.FindRecordById("users", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("", err)
	}
	if r.Id == e.Auth.Id {
		err := i18n.Errorf("you cannot delete yourself")
		return e.BadRequestError(err.Error(), err)
	}
	if !r.GetDateTime("deleted_at").IsZero() {
		return e.JSON(http.StatusOK, personJSON(r))
	}
	if r.GetString("role") == "lead" {
		n, err := liveLeads(e.App)
		if err != nil {
			return err
		}
		if n <= 1 {
			err := i18n.Errorf("this is the last global lead: name another before deleting them")
			return e.BadRequestError(err.Error(), err)
		}
	}
	stamp, _ := types.ParseDateTime(time.Now())
	r.Set("deleted_at", stamp)
	r.RefreshTokenKey()
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, personJSON(r))
}

// restorePerson clears the mark. They come back with their memberships and
// tokens as they were; they have to sign in again, because the sessions died
// when they were deleted.
func restorePerson(e *core.RequestEvent) error {
	if err := requireGlobalLead(e); err != nil {
		return err
	}
	r, err := e.App.FindRecordById("users", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("", err)
	}
	r.Set("deleted_at", types.DateTime{})
	if err := e.App.Save(r); err != nil {
		return e.BadRequestError(err.Error(), err)
	}
	return e.JSON(http.StatusOK, personJSON(r))
}
