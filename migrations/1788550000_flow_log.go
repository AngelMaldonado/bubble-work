package migrations

import (
	"slices"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// The flow log.
//
//   - `states.group` gains `review`: a thread whose worker asked for a review.
//   - `events.kind` gains `state-changed`: every move from one state to another,
//     with the groups it left and entered. It never warms.
//   - The evidence view leaves `state-changed` out of the pulse (`last_any_at`)
//     too, so logging state changes cannot keep anything out of 🪦. Buoyancy is
//     exactly what it was.
//   - Every workspace gets a state in `unstarted` (Comprometido: the thread is
//     committed) and one in `review` (En revisión), unless it already has one in
//     that group. Each is inserted after the states of the groups before it.
func init() {
	m.Register(func(app core.App) error {
		states, err := app.FindCollectionByNameOrId("states")
		if err != nil {
			return err
		}
		group := states.Fields.GetByName("group").(*core.SelectField)
		if !slices.Contains(group.Values, "review") {
			group.Values = []string{"backlog", "unstarted", "started", "review", "completed", "cancelled"}
		}
		if err := app.Save(states); err != nil {
			return err
		}

		events, err := app.FindCollectionByNameOrId("events")
		if err != nil {
			return err
		}
		kind := events.Fields.GetByName("kind").(*core.SelectField)
		if !slices.Contains(kind.Values, "state-changed") {
			kind.Values = append(kind.Values, "state-changed")
		}
		if err := app.Save(events); err != nil {
			return err
		}

		ev, err := app.FindCollectionByNameOrId("thread_evidence")
		if err != nil {
			return err
		}
		ev.ViewQuery = evidenceSelectFlowLog()
		if err := app.Save(ev); err != nil {
			return err
		}

		workspaces, err := app.FindAllRecords("workspaces")
		if err != nil {
			return err
		}
		for _, ws := range workspaces {
			if err := seedFlowStates(app, ws.Id); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		// Threads in a seeded state go back where they would have been: a
		// committed thread to the default state, one in review to started.
		for _, s := range []struct{ name, group, back string }{
			{flowCommitted, "unstarted", ""},
			{flowReview, "review", "started"},
		} {
			rows, err := app.FindRecordsByFilter("states", "name = {:n} && group = {:g}", "", 0, 0,
				dbx.Params{"n": s.name, "g": s.group})
			if err != nil {
				return err
			}
			for _, st := range rows {
				back := ""
				if s.back != "" {
					if b, err := app.FindFirstRecordByFilter("states", "workspace = {:ws} && group = {:g}",
						dbx.Params{"ws": st.GetString("workspace"), "g": s.back}); err == nil {
						back = b.Id
					}
				} else if b, err := app.FindFirstRecordByFilter("states", "workspace = {:ws} && is_default = true",
					dbx.Params{"ws": st.GetString("workspace")}); err == nil {
					back = b.Id
				}
				if _, err := app.DB().NewQuery("UPDATE threads SET state = {:back} WHERE state = {:st}").
					Bind(dbx.Params{"back": back, "st": st.Id}).Execute(); err != nil {
					return err
				}
				if err := app.Delete(st); err != nil {
					return err
				}
			}
		}

		ev, err := app.FindCollectionByNameOrId("thread_evidence")
		if err != nil {
			return err
		}
		ev.ViewQuery = evidenceSelectNoClassified()
		if err := app.Save(ev); err != nil {
			return err
		}

		if _, err := app.DB().NewQuery(`DELETE FROM events WHERE kind = 'state-changed'`).Execute(); err != nil {
			return err
		}
		events, err := app.FindCollectionByNameOrId("events")
		if err != nil {
			return err
		}
		kind := events.Fields.GetByName("kind").(*core.SelectField)
		kind.Values = slices.DeleteFunc(kind.Values, func(v string) bool { return v == "state-changed" })
		if err := app.Save(events); err != nil {
			return err
		}

		// A lead may have made review states of their own; those cannot be
		// un-grouped, so they move to `started` before the value goes.
		if _, err := app.DB().NewQuery(`UPDATE states SET [[group]] = 'started' WHERE [[group]] = 'review'`).Execute(); err != nil {
			return err
		}
		states, err := app.FindCollectionByNameOrId("states")
		if err != nil {
			return err
		}
		group := states.Fields.GetByName("group").(*core.SelectField)
		group.Values = slices.DeleteFunc(group.Values, func(v string) bool { return v == "review" })
		return app.Save(states)
	})
}

// The names of the seeded states. Spanish, like the founding states, until the
// language work decides how state names follow an instance's language.
const (
	flowCommitted = "Comprometido"
	flowReview    = "En revisión"
)

var groupOrder = map[string]int{
	"backlog": 0, "unstarted": 1, "started": 2, "review": 3, "completed": 4, "cancelled": 5,
}

// seedFlowStates gives a workspace a Committed state and a Review state when it
// has none in those groups. Used by this migration for existing workspaces; new
// workspaces get them from their founding states.
func seedFlowStates(app core.App, workspace string) error {
	col, err := app.FindCollectionByNameOrId("states")
	if err != nil {
		return err
	}
	for _, want := range []struct{ name, group string }{
		{flowCommitted, "unstarted"},
		{flowReview, "review"},
	} {
		rows, err := app.FindRecordsByFilter("states", "workspace = {:ws}", "position", 0, 0,
			dbx.Params{"ws": workspace})
		if err != nil {
			return err
		}
		taken := false
		for _, s := range rows {
			if s.GetString("group") == want.group || strings.EqualFold(s.GetString("name"), want.name) {
				taken = true
				break
			}
		}
		if taken {
			continue
		}
		// After the last state of an earlier group; everything from there on
		// moves down one.
		pos := 1
		for _, s := range rows {
			if groupOrder[s.GetString("group")] < groupOrder[want.group] && s.GetInt("position") >= pos {
				pos = s.GetInt("position") + 1
			}
		}
		for _, s := range rows {
			if s.GetInt("position") >= pos {
				s.Set("position", s.GetInt("position")+1)
				if err := app.Save(s); err != nil {
					return err
				}
			}
		}
		r := core.NewRecord(col)
		r.Set("workspace", workspace)
		r.Set("name", want.name)
		r.Set("group", want.group)
		r.Set("position", pos)
		if err := app.Save(r); err != nil {
			return err
		}
	}
	return nil
}

// evidenceSelectFlowLog is evidenceSelectNoClassified with `state-changed` also
// left out of the pulse. Written whole, like the ones before it: the view IS
// the string, and PocketBase derives its fields from this list.
func evidenceSelectFlowLog() string {
	warming := []string{"document-changed", "thread-created", "thread-completed", "link-added"}
	quoted := "'" + strings.Join(warming, "','") + "'"
	return "SELECT t.id AS id, t.workspace AS workspace, t.bubble AS bubble," +
		" t.seq AS seq, t.name AS name, t.state AS state, t.created AS created, t.assignees AS assignees," +
		" CAST((SELECT MAX(e.at) FROM events e WHERE e.target = t.id AND e.kind IN (" + quoted + ")) AS TEXT) AS last_warm_at," +
		" CAST((SELECT MAX(e.at) FROM events e WHERE e.target = t.id AND e.kind NOT IN ('document-classified', 'state-changed')) AS TEXT) AS last_any_at," +
		" CAST((SELECT COUNT(*) FROM events e WHERE e.target = t.id AND e.kind IN (" + quoted + ")) AS INT) AS warm_count" +
		" FROM threads t"
}
