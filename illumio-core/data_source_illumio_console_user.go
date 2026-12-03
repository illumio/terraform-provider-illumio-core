// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// consoleUserComputedSchema is the read-only view of a Console user, shared by
// the singular and plural data sources.
func consoleUserComputedSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"id": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "ID of the user",
		},
		"email": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Email address",
		},
		"first_name": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "First name",
		},
		"last_name": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Last name",
		},
		"display_name": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Display name as shown in the Console",
		},
		"type": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "`local` or `external`",
		},
		"locked": {
			Type:        schema.TypeBool,
			Computed:    true,
			Description: "Whether the user is locked out",
		},
		"deleted": {
			Type:        schema.TypeBool,
			Computed:    true,
			Description: "Whether the user has been removed",
		},
		"managed": {
			Type:        schema.TypeBool,
			Computed:    true,
			Description: "Whether the user is managed by a managed service provider",
		},
		"access_restriction_id": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "ID of the access restriction applied to the user, if any",
		},
		"roles_and_scopes": consoleRolesAndScopesComputedSchema(),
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
	}
}

// flattenConsoleUser converts a PublicUser into the computed schema's map.
func flattenConsoleUser(data *gabs.Container) map[string]interface{} {
	m := map[string]interface{}{}
	for _, key := range []string{"id", "email", "first_name", "last_name", "display_name", "type", "created_at", "last_active_time"} {
		m[key] = gabsString(data, key)
	}
	for _, key := range []string{"locked", "deleted", "managed"} {
		v, _ := data.S(key).Data().(bool)
		m[key] = v
	}
	m["access_restriction_id"] = gabsString(data, "access_restriction", "id")
	m["roles_and_scopes"] = flattenConsoleRolesAndScopes(data.S("roles_and_scopes"))
	return m
}

func datasourceIllumioConsoleUser() *schema.Resource {
	s := consoleUserComputedSchema()
	s["id"] = &schema.Schema{
		Type:             schema.TypeString,
		Optional:         true,
		Computed:         true,
		ExactlyOneOf:     []string{"id", "email"},
		ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
		Description:      "ID of the user. Set either this or `email`",
	}
	s["email"] = &schema.Schema{
		Type:             schema.TypeString,
		Optional:         true,
		Computed:         true,
		ExactlyOneOf:     []string{"id", "email"},
		ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
		Description:      "Email address to look the user up by. Must match exactly one user",
	}

	return &schema.Resource{
		ReadContext:   datasourceIllumioConsoleUserRead,
		SchemaVersion: 1,
		Description: "Represents a user of the Illumio Console, looked up by `id` or `email`. " +
			"Requires `console_host` on the provider.",
		Schema: s,
	}
}

func datasourceIllumioConsoleUserRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_user")
	if diags.HasError() {
		return diags
	}

	var user *gabs.Container
	if id := d.Get("id").(string); id != "" {
		_, data, err := console.Get("/users/"+id, nil)
		if err != nil {
			return diag.FromErr(fmt.Errorf("reading Console user %s: %w", id, err))
		}
		user = data
	} else {
		email := d.Get("email").(string)
		_, data, err := console.Get("/users", &map[string]string{"email": email})
		if err != nil {
			return diag.FromErr(fmt.Errorf("looking up Console user %s: %w", email, err))
		}
		user, err = exactlyOneConsoleUser(data.S("users"), email)
		if err != nil {
			// The Console filtered server-side, so a miss has nothing to
			// suggest from. Widen to the whole tenant purely for the message.
			var missing *consoleUserNotFoundError
			if errors.As(err, &missing) {
				if _, all, listErr := console.Get("/users", nil); listErr == nil {
					missing.suggestions = consoleUserEmails(all.S("users"))
				}
			}
			return diag.FromErr(err)
		}
	}

	d.SetId(gabsString(user, "id"))
	for key, value := range flattenConsoleUser(user) {
		d.Set(key, value)
	}
	return nil
}

// consoleUserNotFoundError means no user matched. Suggestions are filled in by
// the caller, which has the client to widen the query with.
type consoleUserNotFoundError struct {
	email       string
	suggestions []string
}

func (e *consoleUserNotFoundError) Error() string {
	return fmt.Sprintf("no Console user matches email %q%s", e.email, suggestionText(e.suggestions))
}

// exactlyOneConsoleUser picks the user whose email matches, ignoring case. The
// Console filters server-side already, but a data source that quietly took the
// first result would be wrong the day the filter becomes a substring match.
func exactlyOneConsoleUser(users *gabs.Container, email string) (*gabs.Container, error) {
	var matched []*gabs.Container
	for _, user := range users.Children() {
		if strings.EqualFold(gabsString(user, "email"), email) {
			matched = append(matched, user)
		}
	}
	switch len(matched) {
	case 1:
		return matched[0], nil
	case 0:
		return nil, &consoleUserNotFoundError{email: email, suggestions: consoleUserEmails(users)}
	default:
		return nil, fmt.Errorf("%d Console users match email %q; use id to name one exactly", len(matched), email)
	}
}

// consoleUserEmails lists the emails in a users collection for a suggestion;
// suggestionText sorts and caps them.
func consoleUserEmails(users *gabs.Container) []string {
	var emails []string
	for _, user := range users.Children() {
		if email := gabsString(user, "email"); email != "" {
			emails = append(emails, email)
		}
	}
	return emails
}

func datasourceIllumioConsoleUsers() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioConsoleUsersRead,
		SchemaVersion: 1,
		Description: "Represents the users of the Illumio Console, optionally filtered. " +
			"Requires `console_host` on the provider.",
		Schema: map[string]*schema.Schema{
			"email": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only users with this email address",
			},
			"type": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(consoleUserTypeValidValues, false)),
				Description:      "Only users of this type: `local` or `external`",
			},
			"locked": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Only locked (true) or unlocked (false) users. Unset returns both",
			},
			"deleted": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Set to true to list removed users, which are otherwise hidden",
			},
			"items": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "List of users",
				Elem:        &schema.Resource{Schema: consoleUserComputedSchema()},
			},
		},
	}
}

func datasourceIllumioConsoleUsersRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_users")
	if diags.HasError() {
		return diags
	}

	params := map[string]string{}
	for _, key := range []string{"email", "type"} {
		if v := d.Get(key).(string); v != "" {
			params[key] = v
		}
	}
	// Booleans are only sent when written in the configuration: an unset
	// locked must not turn into locked=false and hide every locked user.
	for _, key := range []string{"locked", "deleted"} {
		if isConfigured(d, key) {
			params[key] = fmt.Sprintf("%t", d.Get(key).(bool))
		}
	}

	_, data, err := console.Get("/users", &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing Console users: %w", err))
	}

	items := []interface{}{}
	for _, user := range data.S("users").Children() {
		items = append(items, flattenConsoleUser(user))
	}

	d.SetId(fmt.Sprintf("%v", hashcode(fmt.Sprintf("console/users?%v", params))))
	d.Set("items", items)
	return nil
}
