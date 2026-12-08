package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// A mascot's drawing is a stored job (internal/bubble/avatars.go): the request
// returns at once and the drawing runs in the background.
//
//   - `project_avatars.job`: what is being drawn for the iteration, "draw" (its
//     base) or "variants" (its four band variants); empty when nothing is.
//   - `job_started`: when that job began. A job older than the server's window
//     is not running (the server restarted mid-way): derived from this and
//     `now`, never stored.
//   - `job_error`: why the last job failed, if it did.
//
// Read by whoever reads the iteration (the collection's rules); written only
// by the server. They are the state of a job, not a verdict over other rows,
// and nothing here warms or counts as pulse.
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("project_avatars")
		if err != nil {
			return err
		}
		add := func(f core.Field) {
			if c.Fields.GetByName(f.GetName()) == nil {
				c.Fields.Add(f)
			}
		}
		add(&core.SelectField{Name: "job", MaxSelect: 1, Values: []string{"draw", "variants"}})
		add(&core.DateField{Name: "job_started"})
		add(&core.TextField{Name: "job_error", Max: 2000})
		c.AddIndex("idx_project_avatars_job", false, "job, job_started", "")
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("project_avatars")
		if err != nil {
			return err
		}
		c.RemoveIndex("idx_project_avatars_job")
		for _, f := range []string{"job", "job_started", "job_error"} {
			c.Fields.RemoveByName(f)
		}
		return app.Save(c)
	})
}
