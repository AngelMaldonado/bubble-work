package bubble

import (
	"sort"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// ArtifactsOf lists the caller's artifacts, and the grills addressed to them,
// open ones first: their Brain. The same list as `GET /api/artifacts`.
func ArtifactsOf(app core.App, auth *core.Record) ([]ArtifactView, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	filter := "creator = {:c} || addressee = {:c}"
	params := dbx.Params{"c": auth.Id}
	rows, err := app.FindRecordsByFilter("artifacts", filter, "-touched_at", 0, 0, params)
	if err != nil {
		return nil, err
	}
	list := make([]ArtifactView, 0, len(rows))
	for _, r := range rows {
		entries, _ := loadEntries(app, r.Id)
		list = append(list, viewFor(app, auth, r, entries, false))
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].Status == "open" && list[j].Status != "open"
	})
	return list, nil
}
