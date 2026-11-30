package report

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// publish applies a Report as its person: each included item through the
// operation that already exists for it, so every rule, log entry and bit of
// heat is the one that operation has. A Logbook line says it came from the
// Report, and from its expiry when nobody answered.
func publish(app core.App, auth *core.Record, s *stored, byExpiry bool, now time.Time) error {
	if repoTree == nil {
		return errors.New("reports: the repository tree is not set")
	}
	items, excluded, unanswered := s.effective()
	day := s.rec.GetString("day")
	expired := byExpiry && len(unanswered) > 0
	label := "Report"
	if expired {
		label = "Report, by expiry"
	}
	out := []Outcome{}
	for _, it := range items {
		o := Outcome{Item: it.ID}
		switch {
		case excluded[it.ID]:
			o.Skipped = true
		case it.Problem != "":
			o.Error = it.Problem
		default:
			line := ""
			if l := oneLine(it.Proposed.Logbook); l != "" {
				line = fmt.Sprintf("- %s · %s: %s", day, label, l)
			}
			var err error
			switch it.Destination {
			case "thread":
				o.Thread, o.Ticked, o.Missing, err = toThread(app, auth, it.Thread, day, line, it.Proposed)
			case "new-thread":
				o.Thread, err = newThread(app, auth, it, day, line)
			case "dump":
				err = toDump(app, auth, it)
			case "unmatched":
				// The Report itself is the destination.
			default:
				err = i18n.Errorf("an item goes to a thread, a new thread or the Dump, not %q", it.Destination)
			}
			if err != nil {
				o.Error = err.Error()
			} else {
				o.OK = true
			}
		}
		out = append(out, o)
	}
	s.outcome = out
	stamp, _ := types.ParseDateTime(now)
	s.rec.Set("status", "published")
	s.rec.Set("published_at", stamp)
	s.rec.Set("by_expiry", expired)
	return s.save(app)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// toThread ticks the named checkboxes and adds the line to the thread's
// Logbook in one write (a conflict reads again and retries once), then moves
// its state if the item says so.
func toThread(app core.App, auth *core.Record, id, day, line string, p Proposed) (ref string, ticked, missing []string, err error) {
	th, ws, repo, err := bubble.ThreadFor(app, auth, id)
	if err != nil {
		return "", nil, nil, err
	}
	ref = fmt.Sprintf("%s#%d", ws.GetString("slug"), th.GetInt("seq"))
	doc := th.GetString("doc_path")
	for attempt := 0; attempt < 2; attempt++ {
		content, hash, rerr := repoTree.Read(repo, doc)
		if rerr != nil {
			return ref, nil, nil, rerr
		}
		var next string
		next, ticked, missing = applyToDoc(content, line, p.Ticks)
		if next == content {
			break
		}
		_, err = bubble.Apply(app, auth, repoTree, ws, repo, doc, th.GetString("name"),
			bubble.Patch{Base: hash, Message: "Report " + day, Content: &next})
		if err == nil || !errors.Is(err, bubble.ErrConflict) {
			break
		}
	}
	if err != nil {
		return ref, ticked, missing, err
	}
	if st := strings.TrimSpace(p.State); st != "" {
		if _, err := bubble.SetThread(app, auth, id, bubble.ThreadEdit{State: &st}); err != nil {
			return ref, ticked, missing, err
		}
	}
	return ref, ticked, missing, nil
}

// newThread opens the thread the item asks for (its creator, the person, owns
// it), in its bubble or project, and writes its line.
func newThread(app core.App, auth *core.Record, it Item, day, line string) (string, error) {
	name := strings.TrimSpace(it.NewThreadName)
	if name == "" {
		name = strings.TrimSpace(it.Title)
	}
	wsID, bubbleID := strings.TrimSpace(it.Project), ""
	if b := strings.TrimSpace(it.NewThreadBubble); b != "" {
		// By id only: the context gave the AI ids, and a name could be another
		// team's bubble.
		rec, err := app.FindRecordById("bubbles", b)
		if err != nil {
			return "", bubble.NotFound(i18n.Errorf("there is no bubble %q for the new thread", b))
		}
		wsID, bubbleID = rec.GetString("workspace"), rec.Id
	}
	if wsID == "" {
		return "", bubble.Invalid(i18n.Errorf("a new thread needs its bubble or its project"))
	}
	ws, _, err := bubble.WorkspaceFor(app, auth, wsID)
	if err != nil {
		return "", err
	}
	th, err := bubble.CreateThread(app, auth, ws, name, bubbleID)
	if err != nil {
		return "", err
	}
	if it.What != "" && line == "" {
		line = fmt.Sprintf("- %s · Report: %s", day, oneLine(it.What))
	}
	ref, _, _, err := toThread(app, auth, th.Id, day, line, Proposed{State: it.Proposed.State})
	return ref, err
}

// toDump captures a loose idea in the person's default team's Dump.
func toDump(app core.App, auth *core.Record, it Item) error {
	note := strings.TrimSpace(it.Title)
	if w := strings.TrimSpace(it.What); w != "" {
		if note != "" {
			note += ": "
		}
		note += w
	}
	_, err := bubble.Capture(app, auth, "", note)
	return err
}

// ExpireDue publishes, as their person, every Report whose wait is over:
// unanswered questions take their recommendation.
func ExpireDue(app core.App, now time.Time) int {
	stamp, _ := types.ParseDateTime(now)
	rows, err := app.FindRecordsByFilter("reports", "status != 'published' && expires_at != '' && expires_at <= {:now}",
		"expires_at", 50, 0, dbx.Params{"now": stamp.String()})
	if err != nil {
		return 0
	}
	n := 0
	for _, rec := range rows {
		person, err := app.FindRecordById("users", rec.GetString("person"))
		if err != nil {
			continue
		}
		if err := publish(app, person, decode(rec), true, now); err != nil {
			app.Logger().Warn("report expiry", "report", rec.Id, "error", err)
			continue
		}
		n++
	}
	return n
}
