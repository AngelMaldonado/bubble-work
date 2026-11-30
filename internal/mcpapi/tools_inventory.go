package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pocketbase/pocketbase/core"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// addInventoryReadTools registers `inventory_list`.
func addInventoryReadTools(tb *toolbox) {
	add(tb, "Infrastructure", reads, "Inventory", &mcp.Tool{
		Name: "inventory_list",
		Description: "Where what keeps all this running lives: servers, domains, contracted " +
			"services and licences, with their provider, cost and renewal date. Only if you were given " +
			"access. `vault` is a LINK to where a credential is kept, never the credential: this " +
			"server keeps no secrets and cannot give you one.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ none) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		items, err := bubble.Inventory(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		groups, err := bubble.InventoryGroups(c.app, c.auth)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"groups": groups, "items": items}), nil, nil
	})
}

// addInventoryWriteTools registers writing the inventory.
func addInventoryWriteTools(tb *toolbox) {
	invOut := func(r *core.Record) *mcp.CallToolResult {
		return jsonOut(map[string]any{"id": r.Id, "name": r.GetString("name")})
	}
	type invGroupArg struct {
		Group string  `json:"group,omitempty" jsonschema:"the group's id (to change it)"`
		Name  *string `json:"name,omitempty"`
		Note  *string `json:"note,omitempty"`
	}
	add(tb, "Infrastructure", adds, "Create inventory group", &mcp.Tool{
		Name:        "inventory_group_create",
		Description: "Creates an inventory group (VPS, domains, services…). Only the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invGroupArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := bubble.InvGroupSave(c.app, c.auth, "", bubble.InvEdit{Name: in.Name, Notes: in.Note})
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	add(tb, "Infrastructure", sets, "Change inventory group", &mcp.Tool{
		Name:        "inventory_group_update",
		Description: "Changes an inventory group's name or note. Only the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invGroupArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Group == "" {
			return nil, nil, i18n.Errorf("`group` is missing")
		}
		r, err := bubble.InvGroupSave(c.app, c.auth, in.Group, bubble.InvEdit{Name: in.Name, Notes: in.Note})
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	type invGroupIDArg struct {
		Group string `json:"group" jsonschema:"the group's id"`
	}
	add(tb, "Infrastructure", destroys, "Delete inventory group", &mcp.Tool{
		Name:        "inventory_group_delete",
		Description: "Deletes an EMPTY inventory group; with items inside it is refused. Only the global lead.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invGroupIDArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.InvGroupDelete(c.app, c.auth, in.Group); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"group": in.Group, "deleted": true}), nil, nil
	})

	type invItemArg struct {
		Item     string  `json:"item,omitempty" jsonschema:"the item's id (to change it)"`
		Group    *string `json:"group,omitempty" jsonschema:"its group's id"`
		Name     *string `json:"name,omitempty"`
		Provider *string `json:"provider,omitempty"`
		URL      *string `json:"url,omitempty" jsonschema:"its dashboard or its site, http(s)"`
		Vault    *string `json:"vault,omitempty" jsonschema:"LINK to where its credential is kept; NEVER the credential"`
		Notes    *string `json:"notes,omitempty" jsonschema:"no secrets"`
		Renews   *string `json:"renews_at,omitempty" jsonschema:"a day: 2026-12-31; empty clears it"`
		Cost     *string `json:"cost,omitempty" jsonschema:"as it is said: 12 USD/month"`
	}
	itemEdit := func(in invItemArg) bubble.InvEdit {
		return bubble.InvEdit{Group: in.Group, Name: in.Name, Provider: in.Provider, URL: in.URL,
			Vault: in.Vault, Notes: in.Notes, Renews: in.Renews, Cost: in.Cost}
	}
	add(tb, "Infrastructure", adds, "Create inventory item", &mcp.Tool{
		Name: "inventory_item_create",
		Description: "Registers something in the inventory: a server, a domain, a service or a licence, " +
			"with provider, cost and renewal. Only the global lead. NEVER write a credential: `vault` " +
			"is a link to where it is kept. Who sees the inventory is assigned by hand in the app.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invItemArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		r, err := bubble.InvItemSave(c.app, c.auth, "", itemEdit(in))
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	add(tb, "Infrastructure", sets, "Change inventory item", &mcp.Tool{
		Name:        "inventory_item_update",
		Description: "Changes something in the inventory; whatever you omit stays the same. Only the global lead. NEVER write a credential.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invItemArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if in.Item == "" {
			return nil, nil, i18n.Errorf("`item` is missing")
		}
		r, err := bubble.InvItemSave(c.app, c.auth, in.Item, itemEdit(in))
		if err != nil {
			return nil, nil, err
		}
		return invOut(r), nil, nil
	})
	type invItemIDArg struct {
		Item string `json:"item" jsonschema:"the item's id"`
	}
	add(tb, "Infrastructure", destroys, "Delete inventory item", &mcp.Tool{
		Name:        "inventory_item_delete",
		Description: "Removes something from the inventory. Only the global lead, and only if the person asks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in invItemIDArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := bubble.InvItemDelete(c.app, c.auth, in.Item); err != nil {
			return nil, nil, err
		}
		return jsonOut(map[string]any{"item": in.Item, "deleted": true}), nil, nil
	})
}
