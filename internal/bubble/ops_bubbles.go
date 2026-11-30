package bubble

import (
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// CreateBubble makes one, owned by its creator (a caller that knows better
// sets the owners after). Mirrors `bubbles.CreateRule` — any member.
func CreateBubble(app core.App, auth *core.Record, ws *core.Record, name, outcome string) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a bubble needs a name")
	}
	col, err := app.FindCollectionByNameOrId("bubbles")
	if err != nil {
		return nil, err
	}
	r := core.NewRecord(col)
	r.Set("workspace", ws.Id)
	r.Set("name", name)
	r.Set("outcome", strings.TrimSpace(outcome))
	ownedByCreator(r, auth)
	if err := app.Save(r); err != nil {
		return nil, err
	}
	// Creating a bubble is not evidence: an empty grouping has produced
	// nothing. The threads inside it are what warm it.
	return r, nil
}

// BubbleEdit is what may be said about a bubble from outside.
//
// Pointers, so "not mentioned" and "set to empty" are different requests:
// clearing an outcome and leaving it alone are not the same statement.
type BubbleEdit struct {
	Name      *string   `json:"name,omitempty"`
	Outcome   *string   `json:"outcome,omitempty"`
	Owners    *[]string `json:"owners,omitempty" jsonschema:"user ids; empty means nobody is accountable"`
	Closure   *string   `json:"closure,omitempty" jsonschema:"how it ended, in your words"`
	Closed    *bool     `json:"closed,omitempty" jsonschema:"true closes it, false reopens it"`
	Objective *string   `json:"objective,omitempty" jsonschema:"what this work is FOR; empty unfiles it"`
	Impact    *string   `json:"impact,omitempty" jsonschema:"high, mid or low"`
	Urgency   *string   `json:"urgency,omitempty" jsonschema:"high, mid or low"`
	Due       *string   `json:"due,omitempty" jsonschema:"a day, 2026-09-15 — when this body of work has to be done; empty clears it"`
}

// SetBubble edits one. Mirrors `bubbles.UpdateRule` — any member.
func SetBubble(app core.App, auth *core.Record, id string, in BubbleEdit) (*core.Record, error) {
	if !isPersonAuth(auth) {
		return nil, ErrNotAPerson
	}
	b, err := app.FindRecordById("bubbles", id)
	if err != nil {
		return nil, ErrDenied
	}
	if _, _, err := WorkspaceFor(app, auth, b.GetString("workspace")); err != nil {
		return nil, err
	}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return nil, fmt.Errorf("a bubble needs a name")
		}
		b.Set("name", strings.TrimSpace(*in.Name))
	}
	if in.Outcome != nil {
		b.Set("outcome", *in.Outcome)
	}
	if in.Owners != nil {
		owners, err := activePeople(app, *in.Owners)
		if err != nil {
			return nil, err
		}
		if _, err := joinAssigned(app, auth, owners, b.GetString("workspace")); err != nil {
			return nil, err
		}
		*in.Owners = owners
		b.Set("owners", *in.Owners)
	}
	if in.Closure != nil {
		b.Set("closure", *in.Closure)
	}
	if in.Objective != nil {
		if *in.Objective != "" {
			obj, err := app.FindRecordById("objectives", *in.Objective)
			if err != nil {
				return nil, fmt.Errorf("no objective %q", *in.Objective)
			}
			if obj.GetString("team") != teamOfWorkspace(app, b.GetString("workspace")) {
				return nil, i18n.Errorf("a module hangs from an objective of its project's team")
			}
		}
		// An objective belongs to the DEPARTMENT, so a bubble of any project
		// can hang from any of them. That is the strategic layer, not a leak:
		// what makes it worthwhile is that it crosses projects.
		b.Set("objective", *in.Objective)
	}
	for field, v := range map[string]*string{"impact": in.Impact, "urgency": in.Urgency} {
		if v == nil {
			continue
		}
		if *v != "" && *v != "high" && *v != "mid" && *v != "low" {
			return nil, fmt.Errorf("%s is high, mid or low — not %q", field, *v)
		}
		b.Set(field, *v)
	}
	if in.Due != nil {
		day, err := dueDay(*in.Due)
		if err != nil {
			return nil, err
		}
		b.Set("due_date", day)
	}
	if in.Closed != nil {
		if *in.Closed {
			b.Set("closed_at", time.Now().UTC())
		} else {
			// Reopening clears the sentence too: it described an ending that no
			// longer holds.
			b.Set("closed_at", "")
			b.Set("closure", "")
		}
	}
	if err := app.Save(b); err != nil {
		return nil, err
	}
	return b, nil
}
