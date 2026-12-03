// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/client"
	"github.com/illumio/terraform-provider-illumio-core/models"
)

// Shared pieces of the illumio-core_console_* resources and data sources.
//
// The Illumio Console (https://<tenant>.illumio.ai) owns users, external
// groups and service accounts, and each of those carries the tenant's
// permission model: a list of roles, each scoped to labels or label groups
// or unscoped. The Console API is a different host and API version from the
// PCE, so these resources use Config.ConsoleClient, which exists only when
// the provider's console_host is set.

var consoleUserTypeValidValues = []string{"local", "external"}

// consoleClient returns the Console client, or a diagnostic that tells the
// user which provider argument is missing. The Console host is tenant
// specific and cannot be derived from the PCE host.
func consoleClient(m interface{}, resourceName string) (*client.V2, diag.Diagnostics) {
	pConfig, _ := m.(Config)
	if pConfig.ConsoleClient == nil {
		return nil, diag.Diagnostics{{
			Severity: diag.Error,
			Summary:  fmt.Sprintf("[%s] console_host is not configured", resourceName),
			Detail: "Users and permissions are managed by the Illumio Console, not the PCE. " +
				"Set console_host on the provider (or the ILLUMIO_CONSOLE_HOST environment variable) " +
				"to your tenant's Console URL, e.g. https://my-tenant.illumio.ai. " +
				"The same api_username and api_secret are used.",
		}}
	}
	return pConfig.ConsoleClient, nil
}

// consoleRolesAndScopesSchema is the roles_and_scopes block shared by users,
// external groups and service accounts.
//
// It is a set because the Console returns grants in its own order. A grant is
// a role id plus the scope it applies to; an unscoped role has no scope block.
func consoleRolesAndScopesSchema(required bool) *schema.Schema {
	s := &schema.Schema{
		Type: schema.TypeSet,
		Description: "Roles granted, each with the scope it applies to. Role ids come from the " +
			"`illumio-core_console_roles` data source. A role whose scope is `unscoped` takes no `scope` block",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"role_id": {
					Type:             schema.TypeString,
					Required:         true,
					ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
					Description:      "ID of the role to grant, e.g. `owner` or `ruleset_manager`",
				},
				"scope": {
					Type:        schema.TypeSet,
					Optional:    true,
					Description: "Labels or label groups the role is limited to. Omit for an unscoped grant",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"type": {
								Type:             schema.TypeString,
								Required:         true,
								ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
								Description:      "Kind of scope object, as the Console names it (e.g. `label`, `label_group`)",
							},
							"value": {
								Type:             schema.TypeString,
								Required:         true,
								ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
								Description:      "Identifier of the scope object",
							},
						},
					},
				},
			},
		},
	}
	if required {
		s.Required = true
		s.MinItems = 1
	} else {
		s.Optional = true
	}
	return s
}

// consoleRolesAndScopesComputedSchema is the read-only shape for data sources.
func consoleRolesAndScopesComputedSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Roles granted, each with the scope it applies to",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"role_id": {
					Type:        schema.TypeString,
					Computed:    true,
					Description: "ID of the granted role",
				},
				"scope": {
					Type:        schema.TypeList,
					Computed:    true,
					Description: "Labels or label groups the role is limited to",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"type": {
								Type:        schema.TypeString,
								Computed:    true,
								Description: "Kind of scope object",
							},
							"value": {
								Type:        schema.TypeString,
								Computed:    true,
								Description: "Identifier of the scope object",
							},
						},
					},
				},
			},
		},
	}
}

// expandConsoleRolesAndScopes converts the roles_and_scopes set into the API
// shape. Scope is always a slice, never nil, so an unscoped grant serialises
// as "scope": [] the way the API documents it.
func expandConsoleRolesAndScopes(raw interface{}) []models.ConsoleRoleAndScope {
	grants := []models.ConsoleRoleAndScope{}
	if raw == nil {
		return grants
	}

	var items []interface{}
	switch v := raw.(type) {
	case *schema.Set:
		items = v.List()
	case []interface{}:
		items = v
	}

	for _, item := range items {
		block, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		grant := models.ConsoleRoleAndScope{
			Role:  models.ConsoleRoleRef{ID: block["role_id"].(string)},
			Scope: []models.ConsoleScope{},
		}
		var scopes []interface{}
		switch s := block["scope"].(type) {
		case *schema.Set:
			scopes = s.List()
		case []interface{}:
			scopes = s
		}
		for _, sc := range scopes {
			m, ok := sc.(map[string]interface{})
			if !ok {
				continue
			}
			grant.Scope = append(grant.Scope, models.ConsoleScope{
				Type:  m["type"].(string),
				Value: m["value"].(string),
			})
		}
		grants = append(grants, grant)
	}
	return grants
}

// flattenConsoleRolesAndScopes converts the API's roles_and_scopes array into
// the block shape. The user update response and the user read both return the
// plain array; only the update *request* wraps it in items.
func flattenConsoleRolesAndScopes(data *gabs.Container) []interface{} {
	out := []interface{}{}
	if data == nil {
		return out
	}
	for _, grant := range data.Children() {
		scopes := []interface{}{}
		for _, sc := range grant.S("scope").Children() {
			scopes = append(scopes, map[string]interface{}{
				"type":  gabsString(sc, "type"),
				"value": gabsString(sc, "value"),
			})
		}
		out = append(out, map[string]interface{}{
			"role_id": gabsString(grant, "role", "id"),
			"scope":   scopes,
		})
	}
	return out
}

// expandConsoleAccessRestriction turns access_restriction_id into the API
// object. An empty id clears the restriction on update, so the caller decides
// whether to send it at all.
func expandConsoleAccessRestriction(id string) *models.ConsoleAccessRestriction {
	return &models.ConsoleAccessRestriction{ID: id}
}

// consoleDeleted handles a DELETE whose target is already gone. The Console
// returns 404 for a removed user, group or service account; Terraform's goal
// is for the object not to exist, so that counts as success.
func consoleDeleted(err error) error {
	if err == nil || client.IsNotFound(err) {
		return nil
	}
	return err
}
