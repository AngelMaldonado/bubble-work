package bubble

import (
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// Evidence kinds.
//
// One kind covers every change to a thread's document. v0 had three —
// `body-updated`, `logbook-updated`, `completed-todo` — because it was inferring
// what had happened from hashes and counters, and the shape of the change was the
// only clue it had about the KIND of work. Owning the write path removes the need
// to guess, and with it the need to distinguish: an edit to a thread is
// production, whatever part of it moved.
//
// What is NOT collapsed is the evidence that is not a file write. A link landing
// and a thread completing say something a document edit does not, and folding them
// in would lose signal quietly.
const (
	EvDocumentChanged = "document-changed" // any write under threads/
	EvThreadCreated   = "thread-created"   // somebody defined a piece of work
	EvThreadCompleted = "thread-completed" // it reached a completed state
	EvLinkAdded       = "link-added"       // external evidence was published

	// A wiki page is recorded and never warms anything. A glossary somebody
	// tidied did not move the work; if it turns out that is where the work
	// actually happens, the rows are already here to reconsider it without a
	// backfill.
	EvDocChanged = "doc-changed"

	// Pulse, not progress: it holds 😴 and blocks 🪦, and never wakes anything.
	EvComment = "comment"

	// The flow log: a thread moved from one state to another. Never warms, and
	// the evidence view leaves it out of the pulse too, so it cannot change
	// buoyancy. Metrics (cycle time, review wait, iterations) read it.
	EvStateChanged = "state-changed"
)

// warms says whether a kind counts towards buoyancy.
func warms(kind string) bool {
	switch kind {
	case EvDocumentChanged, EvThreadCreated, EvThreadCompleted, EvLinkAdded:
		return true
	}
	return false
}

// record appends one evidence row.
//
// Best effort by design: evidence is the account of a write that already
// succeeded, so failing to record it must not undo the work. It is logged loudly
// instead, because silence here is how heat starts lying.
func record(app core.App, workspace, targetType, target, kind, actor string, meta map[string]any) {
	col, err := app.FindCollectionByNameOrId("events")
	if err != nil {
		app.Logger().Error("no events collection", "err", err)
		return
	}
	r := core.NewRecord(col)
	r.Set("workspace", workspace)
	r.Set("target_type", targetType)
	r.Set("target", target)
	r.Set("kind", kind)
	r.Set("at", types_Now())
	if actor != "" {
		r.Set("actor", actor)
	}
	if meta != nil {
		r.Set("meta", meta)
	}
	if err := app.Save(r); err != nil {
		app.Logger().Error("could not record evidence",
			"kind", kind, "target", target, "err", err)
		return
	}
	if targetType == "thread" && (kind == EvDocumentChanged || kind == EvLinkAdded) {
		autoStart(app, target, kind, actor)
	}
}

func types_Now() string { return time.Now().UTC().Format("2006-01-02 15:04:05.000Z") }

// registerEvidence records the production that is not a file write.
//
// A document edit is the common case and is recorded where the write happens; so
// is a thread being created, because that hook already has the request. These are
// what is left: a link landing, a comment, and a thread finishing.
//
// Links and comments need no request context — the server already stamped who
// wrote them, so the row itself says who to credit.
func registerEvidence(app core.App) {
	app.OnRecordAfterCreateSuccess("thread_links").BindFunc(func(e *core.RecordEvent) error {
		th, err := e.App.FindRecordById("threads", e.Record.GetString("thread"))
		if err == nil {
			record(e.App, th.GetString("workspace"), "thread", th.Id,
				EvLinkAdded, e.Record.GetString("added_by"),
				map[string]any{"url": e.Record.GetString("url")})
		}
		return e.Next()
	})

	app.OnRecordAfterCreateSuccess("comments").BindFunc(func(e *core.RecordEvent) error {
		th, err := e.App.FindRecordById("threads", e.Record.GetString("thread"))
		if err == nil {
			record(e.App, th.GetString("workspace"), "thread", th.Id,
				EvComment, e.Record.GetString("author"), nil)
		}
		return e.Next()
	})

	// Completion is a STATE reaching the completed group, not a field somebody
	// sets. Recorded on the transition only: saving a thread that is already
	// finished is not finishing it again.
	app.OnRecordUpdateRequest("threads").BindFunc(func(e *core.RecordRequestEvent) error {
		was := completedState(e.App, currentState(e.App, e.Record.Id))
		if err := e.Next(); err != nil {
			return err
		}
		if !was && completedState(e.App, e.Record.GetString("state")) {
			actor := ""
			if isPersonAuth(e.Auth) {
				actor = e.Auth.Id
			}
			record(e.App, e.Record.GetString("workspace"), "thread", e.Record.Id,
				EvThreadCompleted, actor, map[string]any{"name": e.Record.GetString("name")})
		}
		return nil
	})
}

func currentState(app core.App, threadID string) string {
	th, err := app.FindRecordById("threads", threadID)
	if err != nil {
		return ""
	}
	return th.GetString("state")
}

func completedState(app core.App, stateID string) bool {
	if stateID == "" {
		return false
	}
	st, err := app.FindRecordById("states", stateID)
	if err != nil {
		return false
	}
	return st.GetString("group") == "completed"
}

// Who is saving a record, for the model hooks, which have no request. Keys with
// the "@pbInternal" prefix are never stored nor serialised.
const (
	actorKey  = "@pbInternalActor"
	reasonKey = "@pbInternalReason"
)

// setActor marks who is about to save a thread, so the flow log credits them.
func setActor(r *core.Record, auth *core.Record) {
	if isPersonAuth(auth) {
		r.Set(actorKey, auth.Id)
	}
}

func groupOf(app core.App, stateID string) string {
	if stateID == "" {
		return ""
	}
	st, err := app.FindRecordById("states", stateID)
	if err != nil {
		return ""
	}
	return st.GetString("group")
}

// registerFlowLog logs every state change of a thread, whichever door it came
// through (the app, MCP, Grill Me), in one place: the model hooks.
func registerFlowLog(app core.App) {
	app.OnRecordCreateRequest("threads").BindFunc(func(e *core.RecordRequestEvent) error {
		setActor(e.Record, e.Auth)
		return e.Next()
	})
	app.OnRecordUpdateRequest("threads").BindFunc(func(e *core.RecordRequestEvent) error {
		setActor(e.Record, e.Auth)
		return e.Next()
	})

	app.OnRecordCreate("threads").BindFunc(func(e *core.RecordEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		logStateChange(e.App, e.Record, "")
		return nil
	})
	// The stored state, not Record.Original(): Original is not reset by a save,
	// so a record saved twice would log the same move twice.
	app.OnRecordUpdate("threads").BindFunc(func(e *core.RecordEvent) error {
		from := currentState(e.App, e.Record.Id)
		if err := e.Next(); err != nil {
			return err
		}
		logStateChange(e.App, e.Record, from)
		return nil
	})
}

func logStateChange(app core.App, th *core.Record, from string) {
	to := th.GetString("state")
	if to == from {
		return
	}
	meta := map[string]any{
		"from": from, "to": to,
		"from_group": groupOf(app, from), "to_group": groupOf(app, to),
	}
	if reason, _ := th.Get(reasonKey).(string); reason != "" {
		meta["reason"] = reason
	}
	actor, _ := th.Get(actorKey).(string)
	record(app, th.GetString("workspace"), "thread", th.Id, EvStateChanged, actor, meta)
}

// autoStart moves a thread to `started` on its first evidence. A committed
// thread starts on any evidence: a document edit, a ticked box, a link. A
// backlog thread (or one with no state) starts only on a link: writing its
// document is refining the backlog, which is planning, not work in progress.
//
// The move is logged like any other, credited to whoever produced the
// evidence, with `reason: evidence`. It warms nothing of its own: the evidence
// already did.
func autoStart(app core.App, threadID, kind, actor string) {
	th, err := app.FindRecordById("threads", threadID)
	if err != nil {
		return
	}
	switch g := groupOf(app, th.GetString("state")); {
	case g == "unstarted":
	case (g == "backlog" || g == "") && kind == EvLinkAdded:
	default:
		return
	}
	started, err := app.FindRecordsByFilter("states", "workspace = {:ws} && group = 'started'",
		"position", 1, 0, dbx.Params{"ws": th.GetString("workspace")})
	if err != nil || len(started) == 0 {
		return // a workspace with no started state has nowhere to move it
	}
	th.Set("state", started[0].Id)
	if actor != "" {
		th.Set(actorKey, actor)
	}
	th.Set(reasonKey, "evidence")
	if err := app.Save(th); err != nil {
		app.Logger().Error("could not start the thread on its first evidence", "thread", threadID, "err", err)
	}
}
