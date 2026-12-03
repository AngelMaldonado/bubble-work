package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// `grill_drafts`: what a person picked in a grill and has not sent yet, so it
// follows them across browsers and devices. One row per person and per grill
// artifact or Grill Me chat (exactly one of the two); `round` is the Grill Me
// round the picks are for. `draft` holds the picks themselves.
//
// Its own table, not a field on the artifact or the chat: saving a pick must
// not touch the row it belongs to (an artifact's `touched_at` is its expiry, a
// chat's `updated` its place in the list, and the chat's row is written by the
// AI's turn at the same time), and a draft is a person's, whoever else may
// one day look at the same thing.
//
// No rule opens it: it is read and written only through bubble's operations
// (internal/bubble/grill_drafts.go), by its person. Not evidence: it warms
// nothing. It goes with its artifact, chat or person (cascade).
func init() {
	m.Register(func(app core.App) error {
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		artifacts, err := app.FindCollectionByNameOrId("artifacts")
		if err != nil {
			return err
		}
		sessions, err := app.FindCollectionByNameOrId("grillme_sessions")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("grill_drafts")
		c.Fields.Add(&core.RelationField{Name: "person", CollectionId: users.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.RelationField{Name: "artifact", CollectionId: artifacts.Id, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.RelationField{Name: "session", CollectionId: sessions.Id, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.TextField{Name: "round", Max: 200})
		c.Fields.Add(&core.JSONField{Name: "draft", MaxSize: 400000})
		c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		c.AddIndex("idx_grill_drafts", true, "person, artifact, session", "")
		c.ListRule, c.ViewRule, c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil, nil, nil
		return app.Save(c)
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("grill_drafts")
		if err != nil {
			return err
		}
		return app.Delete(c)
	})
}
