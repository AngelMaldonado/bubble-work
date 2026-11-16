package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// The Dump and the Brain, apart.
//
//   - `inbox_items` becomes `dump_items`: what was captured and is not work yet.
//     "Inbox" now names the bets a person owns (a view, no table).
//   - `team` is optional: an item without one sits in the global bucket, where
//     the global lead dumps ideas that still have to find their team.
//   - The whole team sees its Dump (themes need everyone's items); only the
//     author and the team's leads change or delete an item. Who sent a
//     WhatsApp message is hidden from members by a hook, not by a rule.
//   - Artifacts (grills, published markdown) belong to the Brain: they no
//     longer hang from an item, and only their creator sees them. Not even a
//     global lead.
//   - `personal_notes.kind`: a quick `dump` in the Brain, or a `note`.
//
// Files are served under the collection's name, so image links written into
// bodies are rewritten here; links already copied into thread documents keep
// working through a redirect (internal/bubble/dump.go).
func init() {
	m.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("inbox_items")
		if err != nil {
			return err
		}
		c.Name = "dump_items"
		c.RemoveIndex("idx_inbox_source_ref")
		c.RemoveIndex("idx_inbox_team")
		c.RemoveIndex("idx_inbox_captured_by")
		c.AddIndex("idx_dump_source_ref", true, "team, source, source_ref", "source_ref != ''")
		c.AddIndex("idx_dump_team", false, "team", "")
		c.AddIndex("idx_dump_captured_by", false, "captured_by", "")
		c.Fields.GetByName("team").(*core.RelationField).Required = false

		mine := "captured_by = @request.auth.id"
		bucket := "(team = '' && " + leadRole + ")"
		view := types.Pointer(mine + " || " + bucket + " || (team != '' && " + teamMember("") + ")")
		edit := types.Pointer(mine + " || " + bucket + " || (team != '' && " + teamLead("") + ")")
		c.ListRule, c.ViewRule, c.UpdateRule, c.DeleteRule = view, view, edit, edit
		c.CreateRule = types.Pointer(`@request.auth.id != "" && (team = "" || ` + teamMember("") + `)`)
		if err := app.Save(c); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(
			"UPDATE {{dump_items}} SET [[body]] = REPLACE([[body]], '/api/files/inbox_items/', '/api/files/dump_items/') " +
				"WHERE [[body]] LIKE '%/api/files/inbox_items/%'").Execute(); err != nil {
			return err
		}

		art, err := app.FindCollectionByNameOrId("artifacts")
		if err != nil {
			return err
		}
		art.RemoveIndex("idx_artifacts_inbox")
		art.Fields.RemoveByName("inbox_item")
		creator := types.Pointer("creator = @request.auth.id")
		art.ListRule, art.ViewRule = creator, creator
		if err := app.Save(art); err != nil {
			return err
		}
		ent, err := app.FindCollectionByNameOrId("artifact_entries")
		if err != nil {
			return err
		}
		theirs := types.Pointer("artifact.creator = @request.auth.id")
		ent.ListRule, ent.ViewRule = theirs, theirs
		if err := app.Save(ent); err != nil {
			return err
		}

		notes, err := app.FindCollectionByNameOrId("personal_notes")
		if err != nil {
			return err
		}
		notes.Fields.Add(&core.SelectField{Name: "kind", MaxSelect: 1, Values: []string{"note", "dump"}})
		return app.Save(notes)
	}, func(app core.App) error {
		notes, err := app.FindCollectionByNameOrId("personal_notes")
		if err != nil {
			return err
		}
		notes.Fields.RemoveByName("kind")
		if err := app.Save(notes); err != nil {
			return err
		}

		c, err := app.FindCollectionByNameOrId("dump_items")
		if err != nil {
			return err
		}
		// The bucket has nowhere to go back to but the first shared team.
		if t, err := app.FindFirstRecordByFilter("teams", "personal = false"); err == nil {
			if _, err := app.DB().NewQuery("UPDATE {{dump_items}} SET [[team]] = {:t} WHERE [[team]] = '' OR [[team]] IS NULL").
				Bind(map[string]any{"t": t.Id}).Execute(); err != nil {
				return err
			}
		}
		if _, err := app.DB().NewQuery(
			"UPDATE {{dump_items}} SET [[body]] = REPLACE([[body]], '/api/files/dump_items/', '/api/files/inbox_items/') " +
				"WHERE [[body]] LIKE '%/api/files/dump_items/%'").Execute(); err != nil {
			return err
		}
		c.Name = "inbox_items"
		c.RemoveIndex("idx_dump_source_ref")
		c.RemoveIndex("idx_dump_team")
		c.RemoveIndex("idx_dump_captured_by")
		c.AddIndex("idx_inbox_source_ref", true, "team, source, source_ref", "source_ref != ''")
		c.AddIndex("idx_inbox_team", false, "team", "")
		c.AddIndex("idx_inbox_captured_by", false, "captured_by", "")
		c.Fields.GetByName("team").(*core.RelationField).Required = true
		idea := types.Pointer("captured_by = @request.auth.id || " + teamLead(""))
		c.ListRule, c.ViewRule, c.UpdateRule, c.DeleteRule = idea, idea, idea, idea
		if err := app.Save(c); err != nil {
			return err
		}

		// The link to an item cannot come back: artifacts made since have none.
		art, err := app.FindCollectionByNameOrId("artifacts")
		if err != nil {
			return err
		}
		art.Fields.Add(&core.RelationField{Name: "inbox_item", CollectionId: c.Id, MaxSelect: 1, CascadeDelete: true})
		art.AddIndex("idx_artifacts_inbox", false, "inbox_item", "")
		art.ListRule = types.Pointer("creator = @request.auth.id || " + teamLead("inbox_item."))
		art.ViewRule = art.ListRule
		if err := app.Save(art); err != nil {
			return err
		}
		ent, err := app.FindCollectionByNameOrId("artifact_entries")
		if err != nil {
			return err
		}
		ent.ListRule = types.Pointer("artifact.creator = @request.auth.id || " + teamLead("artifact.inbox_item."))
		ent.ViewRule = ent.ListRule
		return app.Save(ent)
	})
}
