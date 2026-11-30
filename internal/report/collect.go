package report

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

type collectIn struct {
	Project string          `json:"project" jsonschema:"one shared Bubble project, by slug or id"`
	Day     string          `json:"day" jsonschema:"the person's local day, YYYY-MM-DD"`
	Summary string          `json:"summary" jsonschema:"a short summary of verified changes in this project"`
	Items   []collectedItem `json:"items" jsonschema:"1 to 20 verified items; group updates to the same thread"`
}

type collectedItem struct {
	Title  string `json:"title"`
	Kind   string `json:"kind" jsonschema:"work, decision or blocker"`
	What   string `json:"what" jsonschema:"what changed and the evidence for it, in one short factual line; never paste a transcript"`
	Thread string `json:"thread,omitempty" jsonschema:"an existing matching thread in this project, as project#number, id or same-instance URL; omit to keep the item only in the Report"`
}

type collectOut struct {
	ID      string    `json:"id"`
	URL     string    `json:"url"`
	Status  string    `json:"status"`
	Outcome []Outcome `json:"outcome"`
}

func init() {
	bubble.Declare(bubble.Op[collectIn, collectOut]{
		Name: "report_collect", Group: "Reports", Title: "Publish collected work", Kind: bubble.OpAdds,
		Description: "Publish verified work in one shared project as your Report for the day, without a draft or expiry. " +
			"Matched items add a Logbook line; unmatched items stay in the Report. Never creates threads or changes their state or checks. " +
			"Only call when the person invoked collection. Does not replace an existing Report. Check each outcome before claiming a thread was updated.",
		Routes: []string{"POST /api/reports/collect"}, Run: collect,
	})
}

func collect(c bubble.Ctx, in collectIn) (collectOut, error) {
	if err := person(c); err != nil {
		return collectOut{}, err
	}
	if _, err := time.Parse(time.DateOnly, in.Day); err != nil || strings.TrimSpace(in.Project) == "" {
		return collectOut{}, bubble.Invalid(i18n.Errorf("collection needs a project and a day written YYYY-MM-DD"))
	}
	ws, _, err := bubble.WorkspaceFor(c.App, c.Auth, in.Project)
	if err != nil {
		return collectOut{}, err
	}
	team := bubble.WorkspaceTeam(c.App, ws.Id)
	if team.Personal || !bubble.InTeam(c.App, c.Auth, team.ID) {
		return collectOut{}, bubble.ErrDenied
	}
	if repoTree == nil {
		return collectOut{}, errors.New("reports: the repository tree is not set")
	}
	in.Summary = oneLine(in.Summary)
	if in.Summary == "" || len(in.Summary) > 2000 || len(in.Items) == 0 || len(in.Items) > 20 {
		return collectOut{}, bubble.Invalid(i18n.Errorf("collection needs a short summary and 1 to 20 items"))
	}
	if _, err := findDay(c.App, c.Auth.Id, in.Day); !errors.Is(err, sql.ErrNoRows) {
		if err != nil {
			return collectOut{}, err
		}
		return collectOut{}, bubble.Invalid(i18n.Errorf("the Report of %s already exists", in.Day))
	}

	// Resolve every destination before creating the Report or touching documents.
	items := make([]Item, 0, len(in.Items))
	threads := map[string]bool{}
	for i, input := range in.Items {
		it := Item{ID: fmt.Sprintf("c%d", i+1), Title: oneLine(input.Title), Kind: input.Kind, What: oneLine(input.What),
			Project: ws.GetString("slug"), Destination: "unmatched"}
		if it.Title == "" || len(it.Title) > 250 || it.What == "" || len(it.What) > 2000 ||
			(it.Kind != "work" && it.Kind != "decision" && it.Kind != "blocker") {
			return collectOut{}, bubble.Invalid(i18n.Errorf("each collected item needs a short title, factual description and kind: work, decision or blocker"))
		}
		if strings.TrimSpace(input.Thread) != "" {
			id, err := bubble.ResolveThreadRef(c.App, c.Auth, c.Base, input.Thread)
			if err != nil {
				return collectOut{}, err
			}
			_, target, _, err := bubble.ThreadFor(c.App, c.Auth, id)
			if err != nil || target.Id != ws.Id {
				return collectOut{}, bubble.ErrDenied
			}
			if threads[id] {
				return collectOut{}, bubble.Invalid(i18n.Errorf("group collected updates to the same thread in one item"))
			}
			threads[id] = true
			it.Thread, it.Destination, it.Proposed.Logbook = id, "thread", it.What
		}
		items = append(items, it)
	}

	col, err := c.App.FindCollectionByNameOrId("reports")
	if err != nil {
		return collectOut{}, err
	}
	r := core.NewRecord(col)
	r.Set("person", c.Auth.Id)
	r.Set("day", in.Day)
	r.Set("summary", in.Summary)
	r.Set("status", "published")
	stamp, _ := types.ParseDateTime(c.Now)
	r.Set("checkout_at", stamp)
	r.Set("published_at", stamp)
	s := decode(r)
	s.items = items
	s.parts = []Part{{Host: "/collect", At: c.Now.UTC().Format(time.RFC3339), Project: ws.Id}}
	// Reserve the unique person/day before writing to Git. A concurrent or
	// interrupted retry must not append the same Logbook lines twice. Don't
	// claim any Logbook write until publish has checked its outcome.
	for _, it := range items {
		o := Outcome{Item: it.ID, OK: it.Destination == "unmatched"}
		if !o.OK {
			o.Error = i18n.Sprintf(bubble.InstanceLang(c.App), "the Logbook update was not confirmed")
		}
		s.outcome = append(s.outcome, o)
	}
	if err := s.save(c.App); err != nil {
		return collectOut{}, err
	}
	if err := publish(c.App, c.Auth, s, false, c.Now); err != nil {
		return collectOut{}, err
	}
	return collectOut{ID: r.Id, URL: strings.TrimRight(c.Base, "/") + "/report/" + r.Id, Status: "published", Outcome: s.outcome}, nil
}

// ScopedTeam is the current team of a /collect Report's project. An archived
// or missing project does not turn a scoped Report into a legacy global one.
func ScopedTeam(app core.App, r *core.Record) (team string, scoped bool) {
	var parts []Part
	if r.UnmarshalJSONField("parts", &parts) != nil || len(parts) != 1 || parts[0].Project == "" {
		return "", false
	}
	return bubble.WorkspaceTeam(app, parts[0].Project).ID, true
}
