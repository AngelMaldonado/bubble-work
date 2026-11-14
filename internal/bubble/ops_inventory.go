package bubble

import (
	"net/url"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// InvThing is one thing in the inventory: a VPS, a domain, a contracted service.
//
// `Vault` is a LINK and never a secret — that is the rule the whole inventory is
// built on, and it is repeated here because this door is the one where somebody
// would be tempted to answer "what's the password?".
type InvThing struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	GroupID  string `json:"group_id"`
	Provider string `json:"provider,omitempty"`
	URL      string `json:"url,omitempty"`
	Vault    string `json:"vault,omitempty"`
	Cost     string `json:"cost,omitempty"`
	Renews   string `json:"renews_at,omitempty"`
	Note     string `json:"note,omitempty"`
}

// Inventory reads the department's inventory, mirroring the rule the collections
// carry: the global lead, or whoever was ASSIGNED a row of `inventory_access`.
//
// Writing it is the global lead's (`InvItemSave`, `InvGroupSave`); who sees it
// (`inventory_access`) is administration and assigned by hand in the app.
func Inventory(app core.App, auth *core.Record) ([]InvThing, error) {
	if !SeesInventory(app, auth) {
		return nil, ErrDenied
	}
	groups, err := app.FindAllRecords("inventory_groups")
	if err != nil {
		return nil, err
	}
	named := map[string]string{}
	for _, g := range groups {
		named[g.Id] = g.GetString("name")
	}
	rows, err := app.FindAllRecords("inventory_items")
	if err != nil {
		return nil, err
	}
	out := []InvThing{}
	for _, i := range rows {
		renews := ""
		if at := i.GetDateTime("renews_at"); !at.IsZero() {
			renews = at.String()[:10]
		}
		out = append(out, InvThing{
			ID: i.Id, Name: i.GetString("name"), Group: named[i.GetString("group")], GroupID: i.GetString("group"),
			Provider: i.GetString("provider"), URL: i.GetString("url"),
			Vault: i.GetString("vault"), Cost: i.GetString("cost"),
			Renews: renews, Note: i.GetString("notes"),
		})
	}
	return out, nil
}

// SeesInventory answers the same question `inventory_groups.ListRule` answers:
// the global lead, or one row of `inventory_access` with your name on it.
func SeesInventory(app core.App, auth *core.Record) bool {
	if !isPersonAuth(auth) {
		return false
	}
	if isGlobalLead(auth) {
		return true
	}
	rows, err := app.FindAllRecords("inventory_access", dbx.HashExp{"user": auth.Id})
	return err == nil && len(rows) > 0
}

// InvGroup is an inventory group.
type InvGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// InventoryGroups lists the groups, empty ones too, with the same read rule as
// the inventory.
func InventoryGroups(app core.App, auth *core.Record) ([]InvGroup, error) {
	if !SeesInventory(app, auth) {
		return nil, ErrDenied
	}
	rows, err := app.FindRecordsByFilter("inventory_groups", "", "position", 0, 0)
	if err != nil {
		return nil, err
	}
	out := make([]InvGroup, 0, len(rows))
	for _, g := range rows {
		out = append(out, InvGroup{ID: g.Id, Name: g.GetString("name"), Note: g.GetString("note")})
	}
	return out, nil
}

// Writing the inventory mirrors `inventory_groups/items` Create/Update/Delete:
// only the global lead. Who sees it (`inventory_access`) is administration and
// stays in the app.

// InvEdit is the fields of a group or a thing; nil = unchanged.
type InvEdit struct {
	Group, Name, Provider, URL, Vault, Notes, Renews, Cost *string
}

func invLead(auth *core.Record) error {
	if !isGlobalLead(auth) {
		return i18n.Errorf("only the global lead writes the inventory")
	}
	return nil
}

func optURL(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", i18n.Errorf("`%s` must be an http(s) link, not %q", field, v)
	}
	return v, nil
}

func applyInv(app core.App, r *core.Record, in InvEdit, item bool) error {
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return i18n.Errorf("it needs a name")
		}
		r.Set("name", strings.TrimSpace(*in.Name))
	}
	if !item {
		if in.Notes != nil {
			r.Set("note", *in.Notes)
		}
		return nil
	}
	if in.Group != nil {
		if _, err := app.FindRecordById("inventory_groups", *in.Group); err != nil {
			return i18n.Errorf("there is no group %q (inventory_list lists them)", *in.Group)
		}
		r.Set("group", *in.Group)
	}
	if in.Provider != nil {
		r.Set("provider", strings.TrimSpace(*in.Provider))
	}
	if in.Cost != nil {
		r.Set("cost", strings.TrimSpace(*in.Cost))
	}
	if in.Notes != nil {
		r.Set("notes", *in.Notes)
	}
	for field, v := range map[string]*string{"url": in.URL, "vault": in.Vault} {
		if v == nil {
			continue
		}
		ok, err := optURL(field, *v)
		if err != nil {
			return err
		}
		r.Set(field, ok)
	}
	if in.Renews != nil {
		d := strings.TrimSpace(*in.Renews)
		if d == "" {
			r.Set("renews_at", "")
		} else {
			if !dayOnly.MatchString(d) {
				return i18n.Errorf("a date is a day: 2026-09-15, not %q", d)
			}
			r.Set("renews_at", d+" 00:00:00.000Z")
		}
	}
	return nil
}

// InvGroupSave creates (empty id) or changes an inventory group.
func InvGroupSave(app core.App, auth *core.Record, id string, in InvEdit) (*core.Record, error) {
	if err := invLead(auth); err != nil {
		return nil, err
	}
	var r *core.Record
	if id == "" {
		col, err := app.FindCollectionByNameOrId("inventory_groups")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		if in.Name == nil {
			return nil, i18n.Errorf("a group needs a name")
		}
	} else {
		found, err := app.FindRecordById("inventory_groups", id)
		if err != nil {
			return nil, ErrDenied
		}
		r = found
	}
	if err := applyInv(app, r, in, false); err != nil {
		return nil, err
	}
	return r, app.Save(r)
}

// InvGroupDelete deletes an EMPTY group. Deleting it with things inside would
// take them along in cascade, and that is not done without looking: first they
// are moved or deleted.
func InvGroupDelete(app core.App, auth *core.Record, id string) error {
	if err := invLead(auth); err != nil {
		return err
	}
	r, err := app.FindRecordById("inventory_groups", id)
	if err != nil {
		return ErrDenied
	}
	items, _ := app.FindAllRecords("inventory_items", dbx.HashExp{"group": id})
	if len(items) > 0 {
		return i18n.Errorf("the group has %d things: move or delete them first", len(items))
	}
	return app.Delete(r)
}

// InvItemSave creates (empty id) or changes an inventory thing.
func InvItemSave(app core.App, auth *core.Record, id string, in InvEdit) (*core.Record, error) {
	if err := invLead(auth); err != nil {
		return nil, err
	}
	var r *core.Record
	if id == "" {
		col, err := app.FindCollectionByNameOrId("inventory_items")
		if err != nil {
			return nil, err
		}
		r = core.NewRecord(col)
		if in.Name == nil || in.Group == nil {
			return nil, i18n.Errorf("an inventory thing needs `name` and `group`")
		}
	} else {
		found, err := app.FindRecordById("inventory_items", id)
		if err != nil {
			return nil, ErrDenied
		}
		r = found
	}
	if err := applyInv(app, r, in, true); err != nil {
		return nil, err
	}
	return r, app.Save(r)
}

// InvItemDelete deletes an inventory thing.
func InvItemDelete(app core.App, auth *core.Record, id string) error {
	if err := invLead(auth); err != nil {
		return err
	}
	r, err := app.FindRecordById("inventory_items", id)
	if err != nil {
		return ErrDenied
	}
	return app.Delete(r)
}
