// Package testapp holds what the Go tests share about a PocketBase app.
package testapp

import "github.com/pocketbase/pocketbase/core"

// Close ends a test's app the way PocketBase's own test harness does: the
// terminate event first, which writes the logs still batched and stops the
// logger's ticker, and only then the reset. Resetting directly races the
// logger's background flush (it reads whether the app is bootstrapped while
// the reset clears it), which the race detector reports.
func Close(app core.App) error {
	event := new(core.TerminateEvent)
	event.App = app
	_ = app.OnTerminate().Trigger(event, func(e *core.TerminateEvent) error { return e.Next() })
	return app.ResetBootstrapState()
}
