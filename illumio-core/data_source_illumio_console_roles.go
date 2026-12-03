// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func datasourceIllumioConsoleRoles() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioConsoleRolesRead,
		SchemaVersion: 1,
		Description: "Represents the roles that can be granted in the Illumio Console. Roles are built in and " +
			"cannot be created; use this to find the `role_id` values for `roles_and_scopes` blocks and to " +
			"learn whether a role needs a scope. Requires `console_host` on the provider.",
		Schema: map[string]*schema.Schema{
			"items": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "List of roles",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "ID of the role, as used in `role_id`",
						},
						"system": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "Whether this is a built-in system role",
						},
						"scope": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Scope requirement: `required`, `optional` or `unscoped`",
						},
					},
				},
			},
		},
	}
}

func datasourceIllumioConsoleRolesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_roles")
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get("/roles", nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing Console roles: %w", err))
	}

	// The listing carries ids only; the scope requirement needs one GET per
	// role. There are about a dozen roles, so this is cheap.
	items := []interface{}{}
	for _, role := range data.S("roles").Children() {
		id := gabsString(role, "id")
		if id == "" {
			continue
		}
		_, detail, err := console.Get("/roles/"+id, nil)
		if err != nil {
			return diag.FromErr(fmt.Errorf("reading Console role %s: %w", id, err))
		}
		system, _ := detail.S("system").Data().(bool)
		items = append(items, map[string]interface{}{
			"id":     id,
			"system": system,
			"scope":  gabsString(detail, "scope"),
		})
	}

	d.SetId(fmt.Sprintf("%v", hashcode("console/roles")))
	d.Set("items", items)
	return nil
}
