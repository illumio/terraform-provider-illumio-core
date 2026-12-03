// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const consoleUserResourceName = "illumio-core_console_user"

func resourceIllumioConsoleUser() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioConsoleUserCreate,
		ReadContext:   resourceIllumioConsoleUserRead,
		UpdateContext: resourceIllumioConsoleUserUpdate,
		DeleteContext: resourceIllumioConsoleUserDelete,

		SchemaVersion: 1,
		Description: "Manages a user of the Illumio Console and the roles granted to them. " +
			"Requires `console_host` on the provider: users live in the tenant's Console " +
			"(`https://<tenant>.illumio.ai`), not in the PCE. The API key needs the Owner role.",

		Schema: map[string]*schema.Schema{
			"email": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "Email address. Identifies the user and cannot be changed",
			},
			"first_name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "First name",
			},
			"last_name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "Last name",
			},
			"type": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "local",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(consoleUserTypeValidValues, false)),
				Description: "`local` (signs in with a password or passkey and receives an invitation email) or " +
					"`external` (signs in through the tenant's identity provider). Changing it converts the user; " +
					"converting to `external` deletes their passkeys and API keys. Default: `local`. " +
					"Note: a tenant with both passwords and passkeys disabled creates every user as `external`",
			},
			"locked": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Whether the user is locked out. Locking signs the user out. Default: false",
			},
			"access_restriction_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "ID of an access restriction to apply to the user. Unset to remove it",
			},
			"roles_and_scopes": consoleRolesAndScopesSchema(false),
			"display_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Display name as shown in the Console",
			},
			"managed": {
				Type:     schema.TypeBool,
				Computed: true,
				Description: "True when the user is managed by a managed service provider. " +
					"The Console refuses to update, convert or remove a managed user",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp when the user was created",
			},
			"last_active_time": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp of the user's last activity",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func resourceIllumioConsoleUserCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserResourceName)
	if diags.HasError() {
		return diags
	}

	user := &models.ConsoleUser{
		FirstName: d.Get("first_name").(string),
		LastName:  d.Get("last_name").(string),
		Email:     d.Get("email").(string),
		Type:      d.Get("type").(string),
	}
	if grants := expandConsoleRolesAndScopes(d.Get("roles_and_scopes")); len(grants) > 0 {
		user.RolesAndScopes = &grants
	}
	if id := d.Get("access_restriction_id").(string); id != "" {
		user.AccessRestriction = expandConsoleAccessRestriction(id)
	}

	_, data, err := console.Create("/users", user)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating Console user %s: %w", user.Email, err))
	}
	id := gabsString(data, "id")
	if id == "" {
		return diag.Errorf("[%s] the Console returned no id for user %s: %s", consoleUserResourceName, user.Email, data.String())
	}
	d.SetId(id)

	// Locking is not part of creation, so a user that starts locked needs a
	// follow-up update. Done before the read so the state is right first time.
	if d.Get("locked").(bool) {
		locked := true
		if _, err := console.Update("/users/"+id, &models.ConsoleUserUpdate{Locked: &locked}); err != nil {
			return diag.FromErr(fmt.Errorf("locking Console user %s after creation: %w", user.Email, err))
		}
	}

	return resourceIllumioConsoleUserRead(ctx, d, m)
}

func resourceIllumioConsoleUserRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserResourceName)
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get("/users/"+d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, consoleUserResourceName)
	}

	// A removed user answers 404, but guard against a listing-style response
	// that still carries the record with deleted set.
	if deleted, _ := data.S("deleted").Data().(bool); deleted {
		d.SetId("")
		return nil
	}

	setConsoleUserState(data, d)
	return nil
}

// setConsoleUserState writes a PublicUser into resource state.
func setConsoleUserState(data *gabs.Container, d *schema.ResourceData) {
	for _, key := range []string{"email", "first_name", "last_name", "type", "display_name", "created_at", "last_active_time"} {
		d.Set(key, gabsString(data, key))
	}
	for _, key := range []string{"locked", "managed"} {
		v, _ := data.S(key).Data().(bool)
		d.Set(key, v)
	}
	d.Set("access_restriction_id", gabsString(data, "access_restriction", "id"))
	d.Set("roles_and_scopes", flattenConsoleRolesAndScopes(data.S("roles_and_scopes")))
}

func resourceIllumioConsoleUserUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserResourceName)
	if diags.HasError() {
		return diags
	}
	id := d.Id()

	// Type conversion is its own endpoint.
	if d.HasChange("type") {
		conversion := &models.ConsoleUserType{Type: d.Get("type").(string)}
		if _, err := console.Update(fmt.Sprintf("/users/%s/type", id), conversion); err != nil {
			return diag.FromErr(fmt.Errorf("converting Console user %s to %s: %w", id, conversion.Type, err))
		}
	}

	// Everything else is one PUT that only carries what changed; a PUT with
	// nothing in it is rejected by the Console.
	update := &models.ConsoleUserUpdate{}
	if d.HasChange("first_name") {
		update.FirstName = PtrTo(d.Get("first_name").(string))
	}
	if d.HasChange("last_name") {
		update.LastName = PtrTo(d.Get("last_name").(string))
	}
	if d.HasChange("locked") {
		update.Locked = PtrTo(d.Get("locked").(bool))
	}
	if d.HasChange("access_restriction_id") {
		// An empty id serialises as {}, which removes the restriction.
		update.AccessRestriction = expandConsoleAccessRestriction(d.Get("access_restriction_id").(string))
	}
	if d.HasChange("roles_and_scopes") {
		// The update endpoint wants the grants wrapped in items; an empty
		// list removes every role.
		update.RolesAndScopes = &models.ConsoleRolesAndScopesList{
			Items: expandConsoleRolesAndScopes(d.Get("roles_and_scopes")),
		}
	}
	if !update.IsEmpty() {
		if _, err := console.Update("/users/"+id, update); err != nil {
			return diag.FromErr(fmt.Errorf("updating Console user %s: %w", id, err))
		}
	}

	return resourceIllumioConsoleUserRead(ctx, d, m)
}

func resourceIllumioConsoleUserDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserResourceName)
	if diags.HasError() {
		return diags
	}

	_, err := console.Delete("/users/" + d.Id())
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("removing Console user %s: %w", d.Id(), err))
	}

	d.SetId("")
	return nil
}
