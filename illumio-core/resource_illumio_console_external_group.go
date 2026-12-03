// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const consoleExternalGroupResourceName = "illumio-core_console_external_group"

func resourceIllumioConsoleExternalGroup() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioConsoleExternalGroupCreate,
		ReadContext:   resourceIllumioConsoleExternalGroupRead,
		UpdateContext: resourceIllumioConsoleExternalGroupUpdate,
		DeleteContext: resourceIllumioConsoleExternalGroupDelete,

		SchemaVersion: 1,
		Description: "Manages an external group of the Illumio Console: a mapping from a group claim sent by " +
			"the tenant's identity provider to a set of roles. A user who signs in as a member of the group " +
			"named in `claim` receives the group's roles. Requires `console_host` on the provider.",

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the group",
			},
			"claim": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description: "Group name as it appears in the identity provider's claim. Matched ignoring case, " +
					"unique per tenant, and cannot be changed",
			},
			"roles_and_scopes": consoleRolesAndScopesSchema(false),
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func resourceIllumioConsoleExternalGroupCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleExternalGroupResourceName)
	if diags.HasError() {
		return diags
	}

	grants := expandConsoleRolesAndScopes(d.Get("roles_and_scopes"))
	group := &models.ConsoleExternalGroup{
		Name:           d.Get("name").(string),
		Claim:          d.Get("claim").(string),
		RolesAndScopes: &grants,
	}

	_, data, err := console.Create("/external_groups", group)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating Console external group %s: %w", group.Name, err))
	}
	id := gabsString(data, "id")
	if id == "" {
		return diag.Errorf("[%s] the Console returned no id for external group %s: %s", consoleExternalGroupResourceName, group.Name, data.String())
	}
	d.SetId(id)

	return resourceIllumioConsoleExternalGroupRead(ctx, d, m)
}

func resourceIllumioConsoleExternalGroupRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleExternalGroupResourceName)
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get("/external_groups/"+d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, consoleExternalGroupResourceName)
	}

	d.Set("name", gabsString(data, "name"))
	d.Set("claim", gabsString(data, "claim"))
	d.Set("roles_and_scopes", flattenConsoleRolesAndScopes(data.S("roles_and_scopes")))
	return nil
}

func resourceIllumioConsoleExternalGroupUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleExternalGroupResourceName)
	if diags.HasError() {
		return diags
	}

	// The update replaces the roles wholesale and omitting them removes them
	// all, so the full set is always sent. The claim is immutable and left out.
	grants := expandConsoleRolesAndScopes(d.Get("roles_and_scopes"))
	group := &models.ConsoleExternalGroup{
		Name:           d.Get("name").(string),
		RolesAndScopes: &grants,
	}

	if _, err := console.Update("/external_groups/"+d.Id(), group); err != nil {
		return diag.FromErr(fmt.Errorf("updating Console external group %s: %w", d.Id(), err))
	}

	return resourceIllumioConsoleExternalGroupRead(ctx, d, m)
}

func resourceIllumioConsoleExternalGroupDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleExternalGroupResourceName)
	if diags.HasError() {
		return diags
	}

	_, err := console.Delete("/external_groups/" + d.Id())
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("removing Console external group %s: %w", d.Id(), err))
	}

	d.SetId("")
	return nil
}
