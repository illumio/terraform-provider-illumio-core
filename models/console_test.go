// Copyright 2021 Illumio, Inc. All Rights Reserved.

package models

import (
	"encoding/json"
	"testing"
)

func marshal(t *testing.T, m Model) string {
	t.Helper()
	asMap, err := m.ToMap()
	if err != nil {
		t.Fatalf("ToMap: %v", err)
	}
	b, err := json.Marshal(asMap)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return string(b)
}

// Create sends roles as a plain array and leaves optional fields out.
func TestConsoleUserCreatePayload(t *testing.T) {
	got := marshal(t, &ConsoleUser{
		FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com", Type: "local",
		RolesAndScopes: &[]ConsoleRoleAndScope{{Role: ConsoleRoleRef{ID: "owner"}, Scope: []ConsoleScope{}}},
	})
	want := `{"email":"ada@example.com","first_name":"Ada","last_name":"Lovelace","roles_and_scopes":[{"role":{"id":"owner"},"scope":[]}],"type":"local"}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	minimal := marshal(t, &ConsoleUser{FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com"})
	if minimal != `{"email":"ada@example.com","first_name":"Ada","last_name":"Lovelace"}` {
		t.Errorf("minimal create carries extra fields: %s", minimal)
	}
}

// Update wraps roles in items, and an empty items list must survive
// serialisation because it is the only way to remove every role. Clearing the
// access restriction is an empty object.
func TestConsoleUserUpdatePayload(t *testing.T) {
	got := marshal(t, &ConsoleUserUpdate{
		RolesAndScopes:    &ConsoleRolesAndScopesList{Items: []ConsoleRoleAndScope{}},
		AccessRestriction: &ConsoleAccessRestriction{},
	})
	want := `{"access_restriction":{},"roles_and_scopes":{"items":[]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	if !(&ConsoleUserUpdate{}).IsEmpty() {
		t.Error("an update with no fields must report empty")
	}
	locked := false
	if (&ConsoleUserUpdate{Locked: &locked}).IsEmpty() {
		t.Error("locked=false is a change, not an empty update")
	}
}

// A service account update replaces everything, so roles are never omitted.
func TestConsoleServiceAccountPayload(t *testing.T) {
	got := marshal(t, &ConsoleServiceAccount{Name: "ci", RolesAndScopes: []ConsoleRoleAndScope{}})
	if got != `{"name":"ci","roles_and_scopes":[]}` {
		t.Errorf("got %s", got)
	}
}

// Claim is immutable and is left out of an update.
func TestConsoleExternalGroupUpdateOmitsClaim(t *testing.T) {
	got := marshal(t, &ConsoleExternalGroup{Name: "Admins"})
	if got != `{"name":"Admins"}` {
		t.Errorf("got %s", got)
	}
}
