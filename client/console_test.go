// Copyright 2021 Illumio, Inc. All Rights Reserved.

package client

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/time/rate"
)

func newTestConsole(t *testing.T, handler http.Handler) *V2 {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c, err := NewConsole(srv.URL+"/", "api_user", "api_secret", 5,
		rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", "")
	if err != nil {
		t.Fatalf("NewConsole: %v", err)
	}
	return c
}

// The Console lives on a different host and a different API version from the
// PCE. The request must land on /api/public/v3 with the key as Basic auth,
// since that is the only authentication the Console API accepts.
func TestConsoleRequestsUseV3PathAndBasicAuth(t *testing.T) {
	var got *http.Request
	c := newTestConsole(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"users": []}`))
	}))

	_, data, err := c.Get("/users", &map[string]string{"email": "a@example.com"})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.URL.Path != "/api/public/v3/users" {
		t.Errorf("path = %q, want /api/public/v3/users", got.URL.Path)
	}
	if got.URL.Query().Get("email") != "a@example.com" {
		t.Errorf("query = %q, want email filter", got.URL.RawQuery)
	}
	user, secret, ok := got.BasicAuth()
	if !ok || user != "api_user" || secret != "api_secret" {
		t.Errorf("basic auth = %q/%q/%v, want api_user/api_secret", user, secret, ok)
	}
	if !data.Exists("users") {
		t.Errorf("response not parsed despite charset parameter: %s", data.String())
	}
	if c.OrgID != 0 {
		t.Errorf("OrgID = %d, want 0: the Console has no org in its paths", c.OrgID)
	}
}

// Trailing slashes and a bare hostname are the two ways people write a URL;
// both must produce the same base URL as the documented form.
func TestConsoleHostURLNormalisation(t *testing.T) {
	for _, host := range []string{"https://acme.illumio.ai", "https://acme.illumio.ai/"} {
		c, err := NewConsole(host, "u", "s", 5, rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", "")
		if err != nil {
			t.Fatalf("NewConsole(%q): %v", host, err)
		}
		if c.HostURL != "https://acme.illumio.ai/api/public/v3" {
			t.Errorf("HostURL for %q = %q", host, c.HostURL)
		}
	}
	if _, err := NewConsole("acme.illumio.ai", "u", "s", 5, rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", ""); err == nil {
		t.Error("a host without a scheme was accepted")
	}
}

// A duplicate is a 409 on the Console. Callers detect it the same way as the
// PCE's 406, through errors.Is(err, ErrConflict).
func TestConsoleConflictIsTyped(t *testing.T) {
	c := newTestConsole(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"A user with this email already exists"}`))
	}))

	_, _, err := c.Create("/users", &mapModel{"email": "a@example.com"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, ErrConflict) {
		t.Errorf("409 not recognised as a conflict: %v", err)
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("409 wrongly recognised as not found: %v", err)
	}
}

// A removed Console user is a 404, and must surface as ErrNotFound so the
// resource drops it from state. The path in the message must not carry the
// API prefix, to match how PCE paths are reported.
func TestConsoleNotFoundStripsPrefix(t *testing.T) {
	c := newTestConsole(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))

	_, _, err := c.Get("/users/abc", nil)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err.Error() != "not-found: /users/abc" {
		t.Errorf("message = %q", err.Error())
	}
}

func TestIsJSONContentType(t *testing.T) {
	for ct, want := range map[string]bool{
		"application/json":                true,
		"application/json; charset=utf-8": true,
		"Application/JSON":                true,
		"text/html":                       false,
		"":                                false,
	} {
		if got := isJSONContentType(ct); got != want {
			t.Errorf("isJSONContentType(%q) = %v, want %v", ct, got, want)
		}
	}
}

// mapModel is the smallest models.Model for a request body.
type mapModel map[string]interface{}

func (m *mapModel) ToMap() (map[string]interface{}, error) { return *m, nil }

// A tenant without the public API enabled answers 403 with a token and a
// message. That message is the only thing that tells the user what to fix,
// so it must reach them rather than the generic "forbidden".
func TestConsoleForbiddenCarriesTheTenantMessage(t *testing.T) {
	c := newTestConsole(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"httpStatus":403,"token":"tenant_not_gateway_enabled_authenticate_public_api_client","message":"The public API is not enabled for this tenant","errorId":"x"}`))
	}))

	_, _, err := c.Get("/roles", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	want := "forbidden: The public API is not enabled for this tenant (tenant_not_gateway_enabled_authenticate_public_api_client)"
	if err.Error() != want {
		t.Errorf("got  %q\nwant %q", err.Error(), want)
	}

	// No body: the PCE wording is unchanged.
	bare := newTestConsole(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	if _, _, err := bare.Get("/roles", nil); err == nil || err.Error() != "forbidden: you do not have permission OR org_id is invalid" {
		t.Errorf("bare 403 message changed: %v", err)
	}
}
