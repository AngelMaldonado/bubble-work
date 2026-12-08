package migrations

import (
	"strings"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// A project's mascot.
//
//   - `ai_config.image_model`: the model behind `/images/generations` and
//     `/images/edits` (gpt-image-2 through CLIProxyAPI). Empty: no mascots.
//   - `project_avatars`: one row per iteration. `base` is the character; `hot`,
//     `dormant`, `rip` and `closed` are the same character in each band, edits
//     of the base. `parent` is the iteration it was edited from (none: generated
//     from the project's name). Members of the project read them; only the
//     server writes them (`internal/bubble/avatars.go`).
//   - `workspaces.avatar`: the chosen iteration. Set only through the server's
//     operation, which checks it belongs to the project and has its four
//     variants: a client may not write it on the record.
//
// A mascot is decoration. Nothing here warms or counts as pulse.
const avatarGuard = ` && @request.body.avatar:isset = false`

func avatarFile(name string, thumbs ...string) *core.FileField {
	return &core.FileField{Name: name, MaxSelect: 1, MaxSize: 20 << 20, MimeTypes: []string{"image/png"}, Thumbs: thumbs}
}

func init() {
	m.Register(func(app core.App) error {
		ai, err := app.FindCollectionByNameOrId("ai_config")
		if err != nil {
			return err
		}
		if ai.Fields.GetByName("image_model") == nil {
			ai.Fields.Add(&core.TextField{Name: "image_model", Max: 200})
		}
		if err := app.Save(ai); err != nil {
			return err
		}

		ws, err := app.FindCollectionByNameOrId("workspaces")
		if err != nil {
			return err
		}
		users, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("project_avatars")
		c.Fields.Add(&core.RelationField{Name: "workspace", CollectionId: ws.Id, Required: true, MaxSelect: 1, CascadeDelete: true})
		c.Fields.Add(&core.TextField{Name: "prompt", Max: 4000})
		c.Fields.Add(avatarFile("base", "128x128", "256x256"))
		for _, band := range []string{"hot", "dormant", "rip", "closed"} {
			c.Fields.Add(avatarFile(band, "64x64", "128x128"))
		}
		c.Fields.Add(&core.RelationField{Name: "author", CollectionId: users.Id, MaxSelect: 1})
		c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
		c.Fields.Add(&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
		c.AddIndex("idx_project_avatars_ws", false, "workspace, created", "")
		// Read by whoever sees the project: its team's leads (the global lead
		// for a shared team) and its members. Written only by the server.
		see := types.Pointer(teamLead("workspace.") + ` || (workspace.memberships_via_workspace.user ?= @request.auth.id)`)
		c.ListRule, c.ViewRule = see, see
		c.CreateRule, c.UpdateRule, c.DeleteRule = nil, nil, nil
		if err := app.Save(c); err != nil {
			return err
		}
		// The iteration it was edited from: the collection must exist first.
		c.Fields.Add(&core.RelationField{Name: "parent", CollectionId: c.Id, MaxSelect: 1})
		if err := app.Save(c); err != nil {
			return err
		}

		ws.Fields.Add(&core.RelationField{Name: "avatar", CollectionId: c.Id, MaxSelect: 1})
		for _, rule := range []**string{&ws.CreateRule, &ws.UpdateRule} {
			if *rule != nil && **rule != "" && !strings.HasSuffix(**rule, avatarGuard) {
				*rule = types.Pointer("(" + **rule + ")" + avatarGuard)
			}
		}
		return app.Save(ws)
	}, func(app core.App) error {
		ws, err := app.FindCollectionByNameOrId("workspaces")
		if err != nil {
			return err
		}
		ws.Fields.RemoveByName("avatar")
		for _, rule := range []**string{&ws.CreateRule, &ws.UpdateRule} {
			if *rule != nil && strings.HasSuffix(**rule, avatarGuard) {
				s := strings.TrimSuffix(**rule, avatarGuard)
				*rule = types.Pointer(strings.TrimSuffix(strings.TrimPrefix(s, "("), ")"))
			}
		}
		if err := app.Save(ws); err != nil {
			return err
		}
		if c, err := app.FindCollectionByNameOrId("project_avatars"); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
		ai, err := app.FindCollectionByNameOrId("ai_config")
		if err != nil {
			return err
		}
		ai.Fields.RemoveByName("image_model")
		return app.Save(ai)
	})
}
