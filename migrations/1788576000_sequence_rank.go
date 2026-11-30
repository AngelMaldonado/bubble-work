package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// The order inside a step of the sequence.
//
// Two threads (or modules) with the same `sequence` run in parallel. A team
// that runs them with one person still has to say which goes first, and it
// changes from one day to the next: `sequence_rank` is that order, 1 first.
// Zero is «not ranked», and goes after the ranked ones. It is an input a lead
// writes, like `sequence`, with the same guard: whoever may not move a thread
// in the line may not reorder it either.
func init() {
	m.Register(func(app core.App) error {
		for _, name := range []string{"threads", "bubbles"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if c.Fields.GetByName("sequence_rank") == nil {
				c.Fields.Add(&core.NumberField{Name: "sequence_rank", OnlyInt: true, Min: types.Pointer(0.0)})
			}
			guard := ` && (@request.body.sequence_rank:isset = false || ` + teamLead("workspace.") + `)`
			if c.CreateRule != nil && *c.CreateRule != "" {
				c.CreateRule = types.Pointer("(" + *c.CreateRule + ")" + guard)
			}
			if c.UpdateRule != nil && *c.UpdateRule != "" {
				c.UpdateRule = types.Pointer("(" + *c.UpdateRule + ")" + guard)
			}
			if err := app.Save(c); err != nil {
				return err
			}
		}
		return nil
	}, func(app core.App) error {
		for _, name := range []string{"threads", "bubbles"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return nil
			}
			c.Fields.RemoveByName("sequence_rank")
			guard := ` && (@request.body.sequence_rank:isset = false || ` + teamLead("workspace.") + `)`
			for _, rule := range []**string{&c.CreateRule, &c.UpdateRule} {
				if *rule != nil {
					if s := **rule; len(s) > len(guard)+2 && s[0] == '(' && s[len(s)-len(guard):] == guard {
						*rule = types.Pointer(s[1 : len(s)-len(guard)-1])
					}
				}
			}
			if err := app.Save(c); err != nil {
				return err
			}
		}
		return nil
	})
}
