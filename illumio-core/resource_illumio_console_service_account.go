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

const consoleServiceAccountResourceName = "illumio-core_console_service_account"

func resourceIllumioConsoleServiceAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioConsoleServiceAccountCreate,
		ReadContext:   resourceIllumioConsoleServiceAccountRead,
		UpdateContext: resourceIllumioConsoleServiceAccountUpdate,
		DeleteContext: resourceIllumioConsoleServiceAccountDelete,

		SchemaVersion: 1,
		Description: "Manages a service account of the Illumio Console together with its first API key. " +
			"The key's `secret` is returned once, at creation, and is kept in Terraform state as a sensitive " +
			"value; it cannot be read back from the Console. Requires `console_host` on the provider.",

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the service account. Unique per tenant, ignoring case",
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Description",
			},
			"access_restriction_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "ID of an access restriction to apply. Unset to remove it",
			},
			"expires_in_seconds": {
				Type:             schema.TypeInt,
				Optional:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.Any(validation.IntInSlice([]int{-1}), validation.IntAtLeast(1))),
				Description: "Lifetime of the API key created with the account: `-1` for a key that never expires, " +
					"or 1 to 2147483647 seconds. Bounded by the tenant's `max_expiration_in_seconds` setting, " +
					"which is also the default when omitted. Applies to the initial key only, so changing it " +
					"recreates the account",
			},
			"roles_and_scopes": consoleRolesAndScopesSchema(true),
			"key_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "ID of the API key created with the account",
			},
			"auth_username": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Username of the API key: the `api_username` to authenticate with",
			},
			"secret": {
				Type:        schema.TypeString,
				Computed:    true,
				Sensitive:   true,
				Description: "Secret of the API key. Returned only at creation; empty after import",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func expandConsoleServiceAccount(d *schema.ResourceData) *models.ConsoleServiceAccount {
	account := &models.ConsoleServiceAccount{
		Name:           d.Get("name").(string),
		RolesAndScopes: expandConsoleRolesAndScopes(d.Get("roles_and_scopes")),
	}
	if v := d.Get("description").(string); v != "" {
		account.Description = PtrTo(v)
	}
	if id := d.Get("access_restriction_id").(string); id != "" {
		account.AccessRestriction = expandConsoleAccessRestriction(id)
	}
	return account
}

func resourceIllumioConsoleServiceAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountResourceName)
	if diags.HasError() {
		return diags
	}

	account := expandConsoleServiceAccount(d)
	// Zero is not a valid lifetime (-1 or at least 1), so GetOk's zero check
	// is exactly "was it configured".
	if v, ok := d.GetOk("expires_in_seconds"); ok {
		account.ExpiresInSeconds = PtrTo(v.(int))
	}

	_, data, err := console.Create("/service_accounts", account)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating Console service account %s: %w", account.Name, err))
	}
	id := gabsString(data, "id")
	if id == "" {
		return diag.Errorf("[%s] the Console returned no id for service account %s", consoleServiceAccountResourceName, account.Name)
	}
	d.SetId(id)

	// The key is only ever shown here.
	d.Set("key_id", gabsString(data, "key_id"))
	d.Set("auth_username", gabsString(data, "auth_username"))
	d.Set("secret", gabsString(data, "secret"))

	return resourceIllumioConsoleServiceAccountRead(ctx, d, m)
}

func resourceIllumioConsoleServiceAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountResourceName)
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get("/service_accounts/"+d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, consoleServiceAccountResourceName)
	}

	d.Set("name", gabsString(data, "name"))
	d.Set("description", gabsString(data, "description"))
	d.Set("access_restriction_id", gabsString(data, "access_restriction", "id"))
	d.Set("roles_and_scopes", flattenConsoleRolesAndScopes(data.S("roles_and_scopes")))

	// key_id, auth_username and secret stay as recorded at creation. After an
	// import they are empty, and the key the account was created with is the
	// first in the listing when the Console returns one.
	if d.Get("key_id").(string) == "" {
		if keys := data.S("api_keys").Children(); len(keys) > 0 {
			d.Set("key_id", gabsString(keys[0], "key_id"))
			d.Set("auth_username", gabsString(keys[0], "auth_username"))
		}
	}
	return nil
}

func resourceIllumioConsoleServiceAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountResourceName)
	if diags.HasError() {
		return diags
	}

	// The Console replaces every field on update and clears what is omitted,
	// so the whole account is sent, not just what changed.
	if _, err := console.Update("/service_accounts/"+d.Id(), expandConsoleServiceAccount(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating Console service account %s: %w", d.Id(), err))
	}

	return resourceIllumioConsoleServiceAccountRead(ctx, d, m)
}

func resourceIllumioConsoleServiceAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountResourceName)
	if diags.HasError() {
		return diags
	}

	_, err := console.Delete("/service_accounts/" + d.Id())
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("removing Console service account %s: %w", d.Id(), err))
	}

	d.SetId("")
	return nil
}
