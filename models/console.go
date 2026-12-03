// Copyright 2021 Illumio, Inc. All Rights Reserved.

package models

// Models for the Illumio Console REST API (/api/public/v3), which manages the
// tenant's users and their permissions. Permissions are not an object of
// their own: a user, external group or service account carries a list of
// roles, each with the scope it applies to.

// ConsoleRoleRef names a role by id, e.g. "owner" or "ruleset_manager".
type ConsoleRoleRef struct {
	ID string `json:"id"`
}

// ConsoleScope narrows a role to a label or label group.
type ConsoleScope struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ConsoleRoleAndScope is one role grant. Scope is sent as an empty array, not
// omitted, for an unscoped role: that is the shape the API documents.
type ConsoleRoleAndScope struct {
	Role  ConsoleRoleRef `json:"role"`
	Scope []ConsoleScope `json:"scope"`
}

// ConsoleRolesAndScopesList is the wrapper the user update endpoint expects.
// Items is never omitted: an empty list is how all roles are removed.
type ConsoleRolesAndScopesList struct {
	Items []ConsoleRoleAndScope `json:"items"`
}

// ConsoleAccessRestriction references an access restriction by id. Sending it
// with an empty ID serialises as {}, which is how an update clears it.
type ConsoleAccessRestriction struct {
	ID string `json:"id,omitempty"`
}

// ConsoleUser is the body of POST /users.
type ConsoleUser struct {
	FirstName         string                    `json:"first_name"`
	LastName          string                    `json:"last_name"`
	Email             string                    `json:"email"`
	Type              string                    `json:"type,omitempty"`
	RolesAndScopes    *[]ConsoleRoleAndScope    `json:"roles_and_scopes,omitempty"`
	AccessRestriction *ConsoleAccessRestriction `json:"access_restriction,omitempty"`
}

func (u *ConsoleUser) ToMap() (map[string]interface{}, error) { return toMap(u) }

// ConsoleUserUpdate is the body of PUT /users/{id}. Every field is optional
// and an omitted field is left unchanged; a body with no fields is rejected,
// so callers check IsEmpty before sending.
type ConsoleUserUpdate struct {
	FirstName         *string                    `json:"first_name,omitempty"`
	LastName          *string                    `json:"last_name,omitempty"`
	Locked            *bool                      `json:"locked,omitempty"`
	AccessRestriction *ConsoleAccessRestriction  `json:"access_restriction,omitempty"`
	RolesAndScopes    *ConsoleRolesAndScopesList `json:"roles_and_scopes,omitempty"`
}

func (u *ConsoleUserUpdate) ToMap() (map[string]interface{}, error) { return toMap(u) }

// IsEmpty reports whether the update would change nothing.
func (u *ConsoleUserUpdate) IsEmpty() bool {
	return u.FirstName == nil && u.LastName == nil && u.Locked == nil &&
		u.AccessRestriction == nil && u.RolesAndScopes == nil
}

// ConsoleUserType is the body of PUT /users/{id}/type.
type ConsoleUserType struct {
	Type string `json:"type"`
}

func (u *ConsoleUserType) ToMap() (map[string]interface{}, error) { return toMap(u) }

// ConsoleExternalGroup is the body of POST and PUT /external_groups. The
// claim is immutable, so updates leave it out.
type ConsoleExternalGroup struct {
	Name           string                 `json:"name"`
	Claim          string                 `json:"claim,omitempty"`
	RolesAndScopes *[]ConsoleRoleAndScope `json:"roles_and_scopes,omitempty"`
}

func (g *ConsoleExternalGroup) ToMap() (map[string]interface{}, error) { return toMap(g) }

// ConsoleServiceAccount is the body of POST and PUT /service_accounts. An
// update replaces every field, so Description and AccessRestriction are
// always sent; the API clears whatever is omitted.
type ConsoleServiceAccount struct {
	Name              string                    `json:"name"`
	Description       *string                   `json:"description,omitempty"`
	AccessRestriction *ConsoleAccessRestriction `json:"access_restriction,omitempty"`
	ExpiresInSeconds  *int                      `json:"expires_in_seconds,omitempty"`
	RolesAndScopes    []ConsoleRoleAndScope     `json:"roles_and_scopes"`
}

func (s *ConsoleServiceAccount) ToMap() (map[string]interface{}, error) { return toMap(s) }
