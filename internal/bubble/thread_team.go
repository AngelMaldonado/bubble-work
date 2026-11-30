package bubble

import (
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// A thread's team is DERIVED by the server (E1). With a project, it is the
// project's, and whatever the client sends is overwritten: letting it choose
// would allow a thread to claim a team other than its project's, and once the
// rules read it that would be a door.
//
// It lives in validation (not in the request hook) to also cover `app.Save`:
// MCP, channels and migrations.
func registerThreadTeam(app core.App) {
	app.OnRecordValidate("threads").BindFunc(func(e *core.RecordEvent) error {
		if ws := e.Record.GetString("workspace"); ws != "" {
			w, err := e.App.FindRecordById("workspaces", ws)
			if err != nil {
				return err
			}
			e.Record.Set("team", w.GetString("team"))
		}
		return e.Next()
	})

	// Moving a project to another team drags its threads along, in the same
	// transaction: if they cannot be updated, the project does not move.
	app.OnRecordUpdate("workspaces").BindFunc(func(e *core.RecordEvent) error {
		now := e.Record.GetString("team")
		if now == e.Record.Original().GetString("team") {
			return e.Next()
		}
		return e.App.RunInTransaction(func(tx core.App) error {
			e.App = tx
			if err := e.Next(); err != nil {
				return err
			}
			_, err := tx.DB().NewQuery(`UPDATE threads SET team = {:t} WHERE workspace = {:w}`).
				Bind(dbx.Params{"t": now, "w": e.Record.Id}).Execute()
			return err
		})
	})
}
