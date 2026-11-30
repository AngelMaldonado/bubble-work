package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// The Dumper: an AI that keeps a team's Dump in order.
//
//   - `features.dumper` / `team_features.dumper`: its switch, experimental.
//   - `dumper_config`: one row, the global lead's: when the daily reorganizing
//     runs (HH:MM UTC), the model, and the embedding model (empty: themes are
//     found by the language model alone).
//   - `dump_items` gets what the Dumper says of an item, as SUGGESTIONS a
//     person overrides: a title, a kind, a summary, the team it seems to
//     belong to, its theme, and `signal` (the first item of the repeats it
//     joined). `label_human` says a person set the kind or the theme: the
//     Dumper leaves those alone from then on.
//   - `dump_themes`: the regions of a team's Dump. A person may rename or pin
//     one (`human`): the Dumper never renames, merges or dissolves it.
//   - `dump_vectors`: an item's embedding, for finding its neighbours. Server
//     only.
//
// None of it touches heat, priority or fury: it describes inputs, not work.
func init() {
	m.Register(func(app core.App) error {
		for _, name := range []string{"features", "team_features"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if name == "features" {
				c.Fields.Add(&core.BoolField{Name: "dumper"})
			} else {
				c.Fields.Add(&core.SelectField{Name: "dumper", MaxSelect: 1, Values: []string{"on", "off"}})
			}
			if err := app.Save(c); err != nil {
				return err
			}
		}

		cfg := core.NewBaseCollection("dumper_config")
		cfg.Fields.Add(&core.TextField{Name: "at", Max: 5})
		cfg.Fields.Add(&core.TextField{Name: "model", Max: 200})
		cfg.Fields.Add(&core.TextField{Name: "embed_model", Max: 200})
		cfg.Fields.Add(&core.NumberField{Name: "embed_dims", OnlyInt: true})
		cfg.Fields.Add(&core.JSONField{Name: "last_runs", MaxSize: 64 << 10})
		cfg.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		if err := app.Save(cfg); err != nil {
			return err
		}

		teams, err := app.FindCollectionByNameOrId("teams")
		if err != nil {
			return err
		}
		themes := core.NewBaseCollection("dump_themes")
		themes.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		themes.Fields.Add(&core.TextField{Name: "label", Required: true, Max: 80})
		themes.Fields.Add(&core.TextField{Name: "summary", Max: 1000})
		themes.Fields.Add(&core.BoolField{Name: "pinned"})
		themes.Fields.Add(&core.BoolField{Name: "human"})
		themes.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		themes.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		themes.AddIndex("idx_dump_themes_team", false, "team", "")
		member := types.Pointer(teamMember(""))
		themes.ListRule, themes.ViewRule = member, member
		// Renaming and pinning go through the server (it marks them a person's).
		themes.CreateRule, themes.UpdateRule, themes.DeleteRule = nil, nil, nil
		if err := app.Save(themes); err != nil {
			return err
		}

		items, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		items.Fields.Add(&core.TextField{Name: "title", Max: 160})
		items.Fields.Add(&core.SelectField{Name: "kind", MaxSelect: 1, Values: []string{"bug", "request", "idea", "question", "chore"}})
		items.Fields.Add(&core.TextField{Name: "summary", Max: 600})
		items.Fields.Add(&core.RelationField{Name: "suggested_team", CollectionId: teams.Id, MaxSelect: 1})
		items.Fields.Add(&core.RelationField{Name: "theme", CollectionId: themes.Id, MaxSelect: 1})
		items.Fields.Add(&core.RelationField{Name: "signal", CollectionId: items.Id, MaxSelect: 1})
		items.Fields.Add(&core.BoolField{Name: "label_human"})
		items.Fields.Add(&core.DateField{Name: "labeled_at"})
		items.Fields.Add(&core.NumberField{Name: "label_tries", OnlyInt: true})
		items.AddIndex("idx_dump_theme", false, "theme", "theme != ''")
		items.AddIndex("idx_dump_signal", false, "signal", "signal != ''")
		if err := app.Save(items); err != nil {
			return err
		}

		vec := core.NewBaseCollection("dump_vectors")
		vec.Fields.Add(&core.RelationField{Name: "item", CollectionId: items.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		vec.Fields.Add(&core.RelationField{Name: "team", CollectionId: teams.Id, MaxSelect: 1, CascadeDelete: true})
		vec.Fields.Add(&core.TextField{Name: "model", Max: 200})
		vec.Fields.Add(&core.NumberField{Name: "dims", OnlyInt: true})
		// float32 little-endian, base64: PocketBase has no blob field.
		vec.Fields.Add(&core.TextField{Name: "vec", Max: 64 << 10})
		vec.AddIndex("idx_dump_vectors_item", true, "item", "")
		vec.AddIndex("idx_dump_vectors_team", false, "team", "")
		return app.Save(vec)
	}, func(app core.App) error {
		for _, name := range []string{"dump_vectors"} {
			if c, err := app.FindCollectionByNameOrId(name); err == nil {
				if err := app.Delete(c); err != nil {
					return err
				}
			}
		}
		items, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		items.RemoveIndex("idx_dump_theme")
		items.RemoveIndex("idx_dump_signal")
		for _, f := range []string{"title", "kind", "summary", "suggested_team", "theme", "signal", "label_human", "labeled_at", "label_tries"} {
			items.Fields.RemoveByName(f)
		}
		if err := app.Save(items); err != nil {
			return err
		}
		for _, name := range []string{"dump_themes", "dumper_config"} {
			if c, err := app.FindCollectionByNameOrId(name); err == nil {
				if err := app.Delete(c); err != nil {
					return err
				}
			}
		}
		for _, name := range []string{"features", "team_features"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			c.Fields.RemoveByName("dumper")
			if err := app.Save(c); err != nil {
				return err
			}
		}
		return nil
	})
}
