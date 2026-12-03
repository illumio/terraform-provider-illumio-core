// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// applyConfig runs a plan/apply cycle for a resource the way Terraform would:
// diff the configuration against the current state, then apply the diff. A
// nil state is a create; a nil config is a destroy.
func applyConfig(t *testing.T, r *schema.Resource, state *terraform.InstanceState, raw map[string]interface{}, meta interface{}) *terraform.InstanceState {
	t.Helper()
	ctx := context.Background()

	var diff *terraform.InstanceDiff
	var err error
	if raw == nil {
		diff = &terraform.InstanceDiff{Destroy: true}
	} else {
		diff, err = r.Diff(ctx, state, terraform.NewResourceConfigRaw(raw), meta)
		if err != nil {
			t.Fatalf("diff: %v", err)
		}
		if diff == nil {
			return state
		}
	}

	newState, diags := r.Apply(ctx, state, diff, meta)
	if diags.HasError() {
		t.Fatalf("apply: %v", diags)
	}
	return newState
}

func grant(roleID string, scopes ...map[string]interface{}) map[string]interface{} {
	scope := []interface{}{}
	for _, s := range scopes {
		scope = append(scope, s)
	}
	return map[string]interface{}{"role_id": roleID, "scope": scope}
}

// Without console_host every Console resource must fail before touching the
// network, and the message must name the provider argument to set.
func TestConsoleResourcesRequireConsoleHost(t *testing.T) {
	ctx := context.Background()
	for name, r := range map[string]*schema.Resource{
		"user":            resourceIllumioConsoleUser(),
		"external_group":  resourceIllumioConsoleExternalGroup(),
		"service_account": resourceIllumioConsoleServiceAccount(),
		"roles":           datasourceIllumioConsoleRoles(),
		"users":           datasourceIllumioConsoleUsers(),
	} {
		d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
		var diags interface{ HasError() bool }
		var summary string
		if r.CreateContext != nil {
			ds := r.CreateContext(ctx, d, Config{})
			diags, summary = ds, ds[0].Summary
		} else {
			ds := r.ReadContext(ctx, d, Config{})
			diags, summary = ds, ds[0].Summary
		}
		if !diags.HasError() || !strings.Contains(summary, "console_host") {
			t.Errorf("%s: expected a console_host error, got %v", name, summary)
		}
	}
}

// console_host is optional and shares credentials with the PCE client.
func TestProviderConfigureBuildsConsoleClientOnlyWhenSet(t *testing.T) {
	p := Provider()
	base := map[string]interface{}{
		pceHostKey: "https://pce.example.com:8443", apiUsernameKey: "api_x", apiSecretKey: "secret",
	}

	d := schema.TestResourceDataRaw(t, p.Schema, base)
	meta, diags := providerConfigure(context.Background(), d)
	if diags.HasError() {
		t.Fatalf("configure: %v", diags)
	}
	if meta.(Config).ConsoleClient != nil {
		t.Error("ConsoleClient built without console_host")
	}

	withConsole := map[string]interface{}{consoleHostKey: "https://acme.illumio.ai/"}
	for k, v := range base {
		withConsole[k] = v
	}
	d = schema.TestResourceDataRaw(t, p.Schema, withConsole)
	meta, diags = providerConfigure(context.Background(), d)
	if diags.HasError() {
		t.Fatalf("configure with console_host: %v", diags)
	}
	console := meta.(Config).ConsoleClient
	if console == nil {
		t.Fatal("ConsoleClient not built although console_host is set")
	}
	if console.HostURL != "https://acme.illumio.ai/api/public/v3" {
		t.Errorf("Console base URL = %q", console.HostURL)
	}

	d = schema.TestResourceDataRaw(t, p.Schema, map[string]interface{}{
		pceHostKey: "https://pce.example.com:8443", apiUsernameKey: "api_x", apiSecretKey: "secret",
		consoleHostKey: "acme.illumio.ai",
	})
	if _, diags := providerConfigure(context.Background(), d); !diags.HasError() {
		t.Error("a console_host without a scheme was accepted")
	}
}

func TestConsoleRolesAndScopesRoundTrip(t *testing.T) {
	api, _ := gabs.ParseJSON([]byte(`[
		{"role": {"id": "owner"}, "scope": []},
		{"role": {"id": "ruleset_manager"}, "scope": [{"type": "label", "value": "lbl-1"}, {"type": "label_group", "value": "lg-2"}]}
	]`))

	flat := flattenConsoleRolesAndScopes(api)
	want := []interface{}{
		map[string]interface{}{"role_id": "owner", "scope": []interface{}{}},
		map[string]interface{}{"role_id": "ruleset_manager", "scope": []interface{}{
			map[string]interface{}{"type": "label", "value": "lbl-1"},
			map[string]interface{}{"type": "label_group", "value": "lg-2"},
		}},
	}
	if !reflect.DeepEqual(flat, want) {
		t.Errorf("flatten:\n got %#v\nwant %#v", flat, want)
	}

	grants := expandConsoleRolesAndScopes(flat)
	if len(grants) != 2 || grants[0].Role.ID != "owner" || len(grants[0].Scope) != 0 {
		t.Errorf("expand lost the unscoped grant: %#v", grants)
	}
	if grants[0].Scope == nil {
		t.Error("an unscoped grant must serialise as \"scope\": [], not be omitted")
	}
	if len(grants[1].Scope) != 2 || grants[1].Scope[1].Value != "lg-2" {
		t.Errorf("expand lost scopes: %#v", grants[1])
	}

	if got := flattenConsoleRolesAndScopes(nil); len(got) != 0 {
		t.Errorf("nil input should flatten to an empty list, got %#v", got)
	}
}

func TestConsoleUserLifecycle(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := resourceIllumioConsoleUser()

	config := map[string]interface{}{
		"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		"locked":           true,
		"roles_and_scopes": []interface{}{grant("owner")},
	}
	state := applyConfig(t, r, nil, config, meta)

	if state.ID != "user-1" {
		t.Fatalf("id = %q", state.ID)
	}
	if state.Attributes["display_name"] != "Ada Lovelace" || state.Attributes["type"] != "local" {
		t.Errorf("computed fields not read back: %v", state.Attributes)
	}
	if state.Attributes["locked"] != "true" {
		t.Error("locked=true at creation was not applied through the follow-up update")
	}
	if len(fake.calls("PUT", "/users/user-1")) != 1 {
		t.Errorf("expected exactly one PUT to lock the user, got %v", fake.calls("PUT", "/users/"))
	}
	if post := fake.calls("POST", "/users"); len(post) != 1 || post[0].Body["type"] != "local" || post[0].Body["locked"] != nil {
		t.Errorf("create body = %v", post[0].Body)
	}

	// Update: rename, convert to external, swap roles, unlock, add restriction.
	fake.requests = nil
	config["last_name"] = "Byron"
	config["type"] = "external"
	config["locked"] = false
	config["access_restriction_id"] = "ar-9"
	config["roles_and_scopes"] = []interface{}{grant("ruleset_manager", map[string]interface{}{"type": "label", "value": "lbl-1"})}
	state = applyConfig(t, r, state, config, meta)

	if typeCalls := fake.calls("PUT", "/users/user-1/type"); len(typeCalls) != 1 || typeCalls[0].Body["type"] != "external" {
		t.Errorf("type conversion must go to /users/{id}/type, got %v", typeCalls)
	}
	puts := fake.calls("PUT", "/users/user-1")
	var update fakeRequest
	for _, p := range puts {
		if p.Path == "/users/user-1" {
			update = p
		}
	}
	if update.Body == nil {
		t.Fatalf("no PUT /users/user-1, calls: %v", puts)
	}
	if update.Body["last_name"] != "Byron" || update.Body["first_name"] != nil {
		t.Errorf("update must carry only changed fields: %v", update.Body)
	}
	if update.Body["locked"] != false {
		t.Errorf("locked=false must be sent explicitly: %v", update.Body)
	}
	ras, _ := update.Body["roles_and_scopes"].(map[string]interface{})
	if ras == nil || ras["items"] == nil {
		t.Errorf("user update must wrap roles in items: %v", update.Body["roles_and_scopes"])
	}
	if state.Attributes["type"] != "external" || state.Attributes["access_restriction_id"] != "ar-9" {
		t.Errorf("state after update: %v", state.Attributes)
	}
	if state.Attributes["roles_and_scopes.#"] != "1" {
		t.Errorf("roles after update: %v", state.Attributes)
	}

	// Removing every role and the restriction: empty items, empty object.
	fake.requests = nil
	delete(config, "roles_and_scopes")
	delete(config, "access_restriction_id")
	state = applyConfig(t, r, state, config, meta)
	update = fake.calls("PUT", "/users/user-1")[0]
	if ras, _ := update.Body["roles_and_scopes"].(map[string]interface{}); ras == nil || len(ras["items"].([]interface{})) != 0 {
		t.Errorf("removing all roles must send empty items: %v", update.Body)
	}
	if ar, _ := update.Body["access_restriction"].(map[string]interface{}); ar == nil || len(ar) != 0 {
		t.Errorf("removing the restriction must send {}: %v", update.Body)
	}
	if state.Attributes["roles_and_scopes.#"] != "0" || state.Attributes["access_restriction_id"] != "" {
		t.Errorf("state after removal: %v", state.Attributes)
	}

	// No change: no PUT at all, since the Console rejects an empty update.
	fake.requests = nil
	applyConfig(t, r, state, config, meta)
	if len(fake.calls("PUT", "/users")) != 0 {
		t.Errorf("a no-op apply sent %v", fake.calls("PUT", "/users"))
	}

	// Destroy, then a second destroy against the now-missing user is a no-op.
	applyConfig(t, r, state, nil, meta)
	if len(fake.users) != 0 {
		t.Error("user still present after destroy")
	}
	d := r.Data(state)
	if diags := r.DeleteContext(context.Background(), d, meta); diags.HasError() {
		t.Errorf("deleting an already removed user must succeed: %v", diags)
	}
}

// A user removed in the Console must drop out of state so the next plan
// recreates it, rather than failing every plan until state is edited by hand.
func TestConsoleUserRemovedOutOfBand(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := resourceIllumioConsoleUser()
	state := applyConfig(t, r, nil, map[string]interface{}{
		"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
	}, meta)

	delete(fake.users, state.ID)

	d := r.Data(state)
	if diags := r.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Id() != "" {
		t.Error("removed user still has an id in state")
	}
}

func TestConsoleUserDuplicateIsConflict(t *testing.T) {
	_, meta := newFakeConsole(t)
	r := resourceIllumioConsoleUser()
	config := map[string]interface{}{"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace"}
	applyConfig(t, r, nil, config, meta)

	d := schema.TestResourceDataRaw(t, r.Schema, config)
	diags := r.CreateContext(context.Background(), d, meta)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "conflict") {
		t.Errorf("expected a conflict error, got %v", diags)
	}
}

func TestConsoleUserImport(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := resourceIllumioConsoleUser()
	created := applyConfig(t, r, nil, map[string]interface{}{
		"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		"roles_and_scopes": []interface{}{grant("owner")},
	}, meta)
	fake.users[created.ID]["locked"] = true

	d := r.Data(&terraform.InstanceState{ID: created.ID})
	if diags := r.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Get("email") != "ada@example.com" || d.Get("locked") != true {
		t.Errorf("imported state incomplete: email=%v locked=%v", d.Get("email"), d.Get("locked"))
	}
	if d.Get("roles_and_scopes").(*schema.Set).Len() != 1 {
		t.Error("imported roles missing")
	}
}

func TestConsoleExternalGroupLifecycle(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := resourceIllumioConsoleExternalGroup()

	config := map[string]interface{}{
		"name": "Platform Admins", "claim": "platform-admins",
		"roles_and_scopes": []interface{}{grant("owner")},
	}
	state := applyConfig(t, r, nil, config, meta)
	if state.ID == "" || state.Attributes["claim"] != "platform-admins" {
		t.Fatalf("state after create: %v", state.Attributes)
	}

	fake.requests = nil
	config["name"] = "Platform Owners"
	config["roles_and_scopes"] = []interface{}{grant("owner"), grant("read_only")}
	state = applyConfig(t, r, state, config, meta)

	put := fake.calls("PUT", "/external_groups/")[0]
	if put.Body["claim"] != nil {
		t.Errorf("claim is immutable and must not be sent on update: %v", put.Body)
	}
	if ras, _ := put.Body["roles_and_scopes"].([]interface{}); len(ras) != 2 {
		t.Errorf("external group update must send the full role list as an array: %v", put.Body)
	}
	if state.Attributes["roles_and_scopes.#"] != "2" || state.Attributes["name"] != "Platform Owners" {
		t.Errorf("state after update: %v", state.Attributes)
	}

	// Dropping the roles block must remove every role, not keep them.
	fake.requests = nil
	delete(config, "roles_and_scopes")
	state = applyConfig(t, r, state, config, meta)
	put = fake.calls("PUT", "/external_groups/")[0]
	if ras, ok := put.Body["roles_and_scopes"].([]interface{}); !ok || len(ras) != 0 {
		t.Errorf("removing roles must send an empty array: %v", put.Body)
	}

	applyConfig(t, r, state, nil, meta)
	if len(fake.groups) != 0 {
		t.Error("group still present after destroy")
	}
}

func TestConsoleServiceAccountLifecycle(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := resourceIllumioConsoleServiceAccount()

	config := map[string]interface{}{
		"name": "terraform-ci", "description": "CI pipeline", "expires_in_seconds": -1,
		"roles_and_scopes": []interface{}{grant("ruleset_manager", map[string]interface{}{"type": "label", "value": "lbl-1"})},
	}
	state := applyConfig(t, r, nil, config, meta)

	if state.Attributes["secret"] != "s3cr3t-"+state.ID || state.Attributes["auth_username"] != "api_"+state.ID {
		t.Errorf("key material from the create response not kept: %v", state.Attributes)
	}
	if post := fake.calls("POST", "/service_accounts")[0]; post.Body["expires_in_seconds"] != float64(-1) {
		t.Errorf("expires_in_seconds not sent: %v", post.Body)
	}

	// The secret is never returned again; an update and read must not lose it.
	fake.requests = nil
	config["description"] = "CI pipeline, prod"
	state = applyConfig(t, r, state, config, meta)
	if state.Attributes["secret"] != "s3cr3t-"+"sa-1" {
		t.Errorf("secret lost after update: %q", state.Attributes["secret"])
	}
	put := fake.calls("PUT", "/service_accounts/")[0]
	if put.Body["name"] != "terraform-ci" || put.Body["description"] != "CI pipeline, prod" {
		t.Errorf("service account update must send the full object: %v", put.Body)
	}
	if put.Body["expires_in_seconds"] != nil {
		t.Errorf("expires_in_seconds applies to the initial key only and must not be sent on update: %v", put.Body)
	}
	if state.Attributes["description"] != "CI pipeline, prod" {
		t.Errorf("description not updated: %v", state.Attributes)
	}

	// Import: no secret, but the key id and username come from the listing.
	d := r.Data(&terraform.InstanceState{ID: state.ID})
	if diags := r.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Get("key_id") != "key-sa-1" || d.Get("auth_username") != "api_sa-1" || d.Get("secret") != "" {
		t.Errorf("imported key fields: key_id=%v auth_username=%v secret=%q", d.Get("key_id"), d.Get("auth_username"), d.Get("secret"))
	}

	applyConfig(t, r, state, nil, meta)
	if len(fake.accounts) != 0 {
		t.Error("service account still present after destroy")
	}
}

func TestConsoleUserDataSourceByEmail(t *testing.T) {
	fake, meta := newFakeConsole(t)
	applyConfig(t, resourceIllumioConsoleUser(), nil, map[string]interface{}{
		"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		"roles_and_scopes": []interface{}{grant("owner")},
	}, meta)

	ds := datasourceIllumioConsoleUser()
	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"email": "ADA@example.com"})
	if diags := ds.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read by email: %v", diags)
	}
	if d.Id() != "user-1" || d.Get("first_name") != "Ada" {
		t.Errorf("lookup by email: id=%q first_name=%v", d.Id(), d.Get("first_name"))
	}
	roles := d.Get("roles_and_scopes").([]interface{})
	if len(roles) != 1 || roles[0].(map[string]interface{})["role_id"] != "owner" {
		t.Errorf("roles in data source: %v", roles)
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"email": "nobody@example.com"})
	diags := ds.ReadContext(context.Background(), d, meta)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "ada@example.com") {
		t.Errorf("a miss must say what exists, got %v", diags)
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"id": "user-1"})
	if diags := ds.ReadContext(context.Background(), d, meta); diags.HasError() || d.Get("email") != "ada@example.com" {
		t.Errorf("lookup by id: %v %v", diags, d.Get("email"))
	}

	// The plural data source only sends a boolean filter that was written.
	fake.users["user-1"]["locked"] = true
	plural := datasourceIllumioConsoleUsers()
	fake.requests = nil
	d = schema.TestResourceDataRaw(t, plural.Schema, map[string]interface{}{})
	if diags := plural.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("list: %v", diags)
	}
	if n := len(d.Get("items").([]interface{})); n != 1 {
		t.Errorf("unfiltered list returned %d users; an unset locked must not filter", n)
	}
}

func TestConsoleRolesDataSource(t *testing.T) {
	_, meta := newFakeConsole(t)
	ds := datasourceIllumioConsoleRoles()
	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if diags := ds.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	items := d.Get("items").([]interface{})
	if len(items) != 4 {
		t.Fatalf("got %d roles", len(items))
	}
	byID := map[string]string{}
	for _, it := range items {
		m := it.(map[string]interface{})
		byID[m["id"].(string)] = m["scope"].(string)
	}
	if byID["owner"] != "unscoped" || byID["ruleset_manager"] != "required" {
		t.Errorf("scope requirements not read: %v", byID)
	}
}
