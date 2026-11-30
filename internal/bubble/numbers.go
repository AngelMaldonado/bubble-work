package bubble

import (
	"errors"
	"fmt"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// nextThreadNumber reserves a project's next #N. One statement: the upsert
// bumps the counter and returns it, so two creations at once cannot read the
// same number, and a number never comes back even if its thread is deleted. If
// the creation then fails, a gap is left: a gap confuses nobody; a repeated
// number opens another thread from an old URL.
//
// It never goes below what already exists: if the counter fell behind the
// threads (a lost row, hand-imported data), it starts from MAX(seq).
func nextThreadNumber(app core.App, workspaceID string) (int, error) {
	if workspaceID == "" {
		return 0, errors.New("a thread is numbered within a workspace")
	}
	var next int
	err := app.DB().NewQuery(`INSERT INTO thread_counters (scope_kind, scope_id, last)
		VALUES ('workspace', {:ws}, (SELECT COALESCE(MAX(seq), 0) FROM threads WHERE workspace = {:ws}) + 1)
		ON CONFLICT (scope_kind, scope_id)
		DO UPDATE SET last = MAX(thread_counters.last, excluded.last - 1) + 1
		RETURNING last`).
		Bind(dbx.Params{"ws": workspaceID}).Row(&next)
	if err != nil {
		return 0, fmt.Errorf("next thread number: %w", err)
	}
	return next, nil
}
