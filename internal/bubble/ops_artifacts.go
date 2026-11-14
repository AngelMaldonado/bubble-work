package bubble

import (
	"fmt"
	"sort"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// ArtifactsOf lists the caller's artifacts (or, with `all`, also those of the
// teams they lead), open ones first. The same list as
// `GET /api/artifacts`.
func ArtifactsOf(app core.App, auth *core.Record, all bool) ([]ArtifactView, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	filter := "creator = {:c}"
	params := dbx.Params{"c": auth.Id}
	if all {
		led := LedTeams(app, auth)
		if len(led) == 0 {
			return nil, i18n.Errorf("only a team lead reads their team's artifacts")
		}
		scope := []string{filter}
		for i, t := range led {
			k := fmt.Sprintf("t%d", i)
			params[k] = t
			scope = append(scope, "inbox_item.team = {:"+k+"}")
		}
		filter = strings.Join(scope, " || ")
	}
	rows, err := app.FindRecordsByFilter("artifacts", filter, "-touched_at", 0, 0, params)
	if err != nil {
		return nil, err
	}
	list := make([]ArtifactView, 0, len(rows))
	for _, r := range rows {
		entries, _ := loadEntries(app, r.Id)
		list = append(list, viewOf(app, r, entries, false))
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].Status == "open" && list[j].Status != "open"
	})
	return list, nil
}
