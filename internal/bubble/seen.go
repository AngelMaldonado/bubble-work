package bubble

import (
	"net/http"
	"sort"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

// Seen threads: when a person last opened each thread (`thread_seen`). It
// makes the Inbox of a team that works without the betting table: what was
// assigned to you and you have not opened yet. Assigning someone again
// forgets that they saw it. Not evidence: nothing here warms anything.

// MarkSeen records that the person opened a thread.
func MarkSeen(app core.App, auth *core.Record, thread string, now time.Time) error {
	if !isPersonAuth(auth) {
		return ErrNotAPerson
	}
	if _, _, _, err := ThreadFor(app, auth, thread); err != nil {
		return err
	}
	r, err := app.FindFirstRecordByFilter("thread_seen", "user = {:u} && thread = {:t}", dbx.Params{"u": auth.Id, "t": thread})
	if err != nil {
		col, err := app.FindCollectionByNameOrId("thread_seen")
		if err != nil {
			return err
		}
		r = core.NewRecord(col)
		r.Set("user", auth.Id)
		r.Set("thread", thread)
	}
	r.Set("seen_at", now.UTC())
	return app.Save(r)
}

// TaskCard is a thread as a betting-free Inbox shows it.
type TaskCard struct {
	ID            string `json:"id"`
	Seq           int    `json:"seq"`
	Name          string `json:"name"`
	Workspace     string `json:"workspace"`
	WorkspaceName string `json:"workspace_name"`
	Team          string `json:"team"`
	TeamName      string `json:"team_name"`
	Bubble        string `json:"bubble_name,omitempty"`
	Priority      string `json:"priority,omitempty"`
	Due           string `json:"due,omitempty"`
	Group         string `json:"group"`
	Updated       string `json:"updated"`
}

// UnseenTasks are the open threads assigned to the person, in the teams that
// work without the betting table, that they have not opened since.
func UnseenTasks(app core.App, auth *core.Record) ([]TaskCard, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	rows, err := app.FindRecordsByFilter("threads", "assignees ~ {:me}", "-updated", 300, 0, dbx.Params{"me": auth.Id})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	if ss, err := app.FindRecordsByFilter("thread_seen", "user = {:me}", "", 0, 0, dbx.Params{"me": auth.Id}); err == nil {
		for _, s := range ss {
			seen[s.GetString("thread")] = true
		}
	}
	out := []TaskCard{}
	for _, th := range rows {
		if seen[th.Id] {
			continue
		}
		ws, err := app.FindRecordById("workspaces", th.GetString("workspace"))
		if err != nil {
			continue
		}
		team := ws.GetString("team")
		if FeatureOn(app, team, "betting") {
			continue // that team's Inbox is its bets
		}
		group := ""
		if st, err := app.FindRecordById("states", th.GetString("state")); err == nil {
			group = st.GetString("group")
		}
		if group == "completed" || group == "cancelled" {
			continue
		}
		card := TaskCard{
			ID: th.Id, Seq: th.GetInt("seq"), Name: th.GetString("name"), Workspace: ws.GetString("slug"), WorkspaceName: ws.GetString("name"),
			Team: team, TeamName: TeamRefOf(app, team).Name, Priority: th.GetString("priority"), Due: th.GetString("due_date"),
			Group: group, Updated: th.GetDateTime("updated").String(),
		}
		if b, err := app.FindRecordById("bubbles", th.GetString("bubble")); err == nil {
			card.Bubble = b.GetString("name")
		}
		out = append(out, card)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Priority != "") != (out[j].Priority != "") {
			return out[i].Priority != ""
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].Updated > out[j].Updated
	})
	return out, nil
}

// forgetSeenOnAssign: someone newly assigned has not seen it as theirs yet.
func forgetSeenOnAssign(e *core.RecordEvent) error {
	was := map[string]bool{}
	for _, u := range e.Record.Original().GetStringSlice("assignees") {
		was[u] = true
	}
	for _, u := range e.Record.GetStringSlice("assignees") {
		if !was[u] {
			_, _ = e.App.DB().NewQuery("DELETE FROM {{thread_seen}} WHERE [[user]] = {:u} AND [[thread]] = {:t}").
				Bind(dbx.Params{"u": u, "t": e.Record.Id}).Execute()
		}
	}
	return e.Next()
}

func registerSeen(app core.App) {
	app.OnRecordAfterUpdateSuccess("threads").BindFunc(forgetSeenOnAssign)
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/threads/{id}/seen", func(e *core.RequestEvent) error {
			if err := MarkSeen(e.App, e.Auth, e.Request.PathValue("id"), time.Now()); err != nil {
				return e.NotFoundError("not found", nil)
			}
			return e.NoContent(http.StatusNoContent)
		}).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}
