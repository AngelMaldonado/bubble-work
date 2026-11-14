package main

import (
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// Simulated dev people: `just dev seed agents` creates them with an email at
// `simulatedDomain`, and this removes them completely when dev stops.
//
// Runs without a server, against the data directory: `just dev stop`, `just dev`
// (which replaces the session) and the server window when it ends (Ctrl-C or a
// crash) call it with the server already down, so nothing is left half-done
// between one session and the next.
//
// "Completely" means DELETING, not the app's soft delete: a simulated person
// signed nobody's work. Every collection and every relation pointing at one of
// them is walked: a single-person relation (owner, author) deletes the row; a
// multi-person one (assignees) only removes them from the list. Walking rather
// than listing: whatever a future version of the seed touches goes too, without
// remembering to add it here.
//
// Rejected: cleaning through the API before stopping the server. It does not
// cover a Ctrl-C or a crash, which is exactly when nobody remembers to clean.
const simulatedDomain = "@simulado.test"

func simulatedCommand(app *pocketbase.PocketBase) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "simulated",
		Short: "Simulated people of the development environment",
	}
	cmd.AddCommand(&cobra.Command{
		Use:          "purge",
		Short:        "Deletes the " + simulatedDomain + " people and everything pointing at them",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			people, rows, err := purgeSimulated(app)
			if err != nil {
				return err
			}
			if people > 0 {
				fmt.Printf("simulated: %d people and %d of their rows deleted\n", people, rows)
			}
			return nil
		},
	})
	return cmd
}

func purgeSimulated(app core.App) (people, rows int, err error) {
	sims, err := app.FindRecordsByFilter("users", "email ~ {:d}", "", 0, 0, dbx.Params{"d": simulatedDomain})
	if err != nil || len(sims) == 0 {
		return 0, 0, err
	}
	ids := map[string]bool{}
	for _, u := range sims {
		// `~` is "contains": the suffix is checked here.
		if strings.HasSuffix(strings.ToLower(u.Email()), simulatedDomain) {
			ids[u.Id] = true
		}
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return 0, 0, err
	}
	cols, err := app.FindAllCollections(core.CollectionTypeBase, core.CollectionTypeAuth)
	if err != nil {
		return 0, 0, err
	}

	err = app.RunInTransaction(func(tx core.App) error {
		for _, col := range cols {
			for _, f := range col.Fields {
				rel, ok := f.(*core.RelationField)
				if !ok || rel.CollectionId != users.Id {
					continue
				}
				for id := range ids {
					n, err := dropReferences(tx, col, rel, id, ids)
					if err != nil {
						return fmt.Errorf("%s.%s: %w", col.Name, rel.Name, err)
					}
					rows += n
				}
			}
		}
		for _, u := range sims {
			if !ids[u.Id] {
				continue
			}
			// It may already have gone in a cascade.
			fresh, err := tx.FindRecordById("users", u.Id)
			if err != nil {
				continue
			}
			if err := tx.Delete(fresh); err != nil {
				return fmt.Errorf("delete %s: %w", u.Email(), err)
			}
			people++
		}
		return nil
	})
	return people, rows, err
}

// dropReferences removes `id` from a relation to `users`.
func dropReferences(app core.App, col *core.Collection, rel *core.RelationField, id string, sims map[string]bool) (int, error) {
	op := "="
	if rel.IsMultiple() {
		op = "?="
	}
	recs, err := app.FindRecordsByFilter(col.Name, rel.Name+" "+op+" {:id}", "", 0, 0, dbx.Params{"id": id})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range recs {
		// A simulated person pointing at another goes anyway, as a person.
		if col.Name == "users" && sims[r.Id] {
			continue
		}
		if rel.IsMultiple() {
			left := []string{}
			for _, v := range r.GetStringSlice(rel.Name) {
				if v != id {
					left = append(left, v)
				}
			}
			if len(left) > 0 || !rel.Required {
				r.Set(rel.Name, left)
				if err := app.Save(r); err != nil {
					return n, err
				}
				n++
				continue
			}
		}
		if err := app.Delete(r); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
