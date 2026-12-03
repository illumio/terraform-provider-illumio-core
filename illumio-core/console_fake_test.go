// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/time/rate"

	"github.com/illumio/terraform-provider-illumio-core/client"
)

// fakeConsole is an in-memory stand-in for the Illumio Console REST API,
// faithful to the documented request and response shapes: 201 with the object
// on create, 409 on a duplicate, 404 for anything removed, items-wrapped roles
// on user update, a secret shown once on service account creation.
type fakeConsole struct {
	mu       sync.Mutex
	users    map[string]map[string]interface{}
	groups   map[string]map[string]interface{}
	accounts map[string]map[string]interface{}
	seq      int
	// requests records every call as "METHOD path" with its decoded body.
	requests []fakeRequest
}

type fakeRequest struct {
	Method string
	Path   string
	Body   map[string]interface{}
}

func newFakeConsole(t *testing.T) (*fakeConsole, Config) {
	t.Helper()
	f := &fakeConsole{
		users:    map[string]map[string]interface{}{},
		groups:   map[string]map[string]interface{}{},
		accounts: map[string]map[string]interface{}{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	c, err := client.NewConsole(srv.URL, "api_user", "api_secret", 5,
		rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", "")
	if err != nil {
		t.Fatalf("NewConsole: %v", err)
	}
	return f, Config{ConsoleClient: c}
}

func (f *fakeConsole) nextID(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s-%d", prefix, f.seq)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeConsole) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if u, p, ok := r.BasicAuth(); !ok || u != "api_user" || p != "api_secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/public/v3")
	var body map[string]interface{}
	if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	f.requests = append(f.requests, fakeRequest{Method: r.Method, Path: path, Body: body})

	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch parts[0] {
	case "users":
		f.serveUsers(w, r, parts, body)
	case "external_groups":
		f.serveCollection(w, r, parts, body, f.groups, "eg", "external_groups", "claim")
	case "service_accounts":
		f.serveServiceAccounts(w, r, parts, body)
	case "roles":
		f.serveRoles(w, parts)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeConsole) serveRoles(w http.ResponseWriter, parts []string) {
	roles := map[string]string{"owner": "unscoped", "admin": "unscoped", "ruleset_manager": "required", "read_only": "optional"}
	if len(parts) == 1 {
		list := []map[string]string{}
		for _, id := range []string{"owner", "admin", "ruleset_manager", "read_only"} {
			list = append(list, map[string]string{"id": id})
		}
		writeJSON(w, 200, map[string]interface{}{"roles": list})
		return
	}
	scope, ok := roles[parts[1]]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	writeJSON(w, 200, map[string]interface{}{"id": parts[1], "system": true, "scope": scope})
}

func (f *fakeConsole) serveUsers(w http.ResponseWriter, r *http.Request, parts []string, body map[string]interface{}) {
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		list := []map[string]interface{}{}
		email := r.URL.Query().Get("email")
		for _, u := range f.users {
			if email != "" && !strings.EqualFold(u["email"].(string), email) {
				continue
			}
			if r.URL.Query().Get("locked") != "" && fmt.Sprint(u["locked"]) != r.URL.Query().Get("locked") {
				continue
			}
			list = append(list, u)
		}
		writeJSON(w, 200, map[string]interface{}{"users": list})
	case len(parts) == 1 && r.Method == http.MethodPost:
		for _, u := range f.users {
			if strings.EqualFold(u["email"].(string), body["email"].(string)) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "A user with this email already exists"})
				return
			}
		}
		id := f.nextID("user")
		u := map[string]interface{}{
			"id": id, "email": body["email"], "first_name": body["first_name"], "last_name": body["last_name"],
			"display_name": fmt.Sprintf("%s %s", body["first_name"], body["last_name"]),
			"type":         "local", "locked": false, "deleted": false, "managed": false,
			"created_at":       "2026-12-03T10:00:00Z",
			"roles_and_scopes": []interface{}{},
		}
		if t, ok := body["type"].(string); ok && t != "" {
			u["type"] = t
		}
		if ras, ok := body["roles_and_scopes"].([]interface{}); ok {
			u["roles_and_scopes"] = ras
		}
		if ar, ok := body["access_restriction"].(map[string]interface{}); ok && ar["id"] != nil {
			u["access_restriction"] = map[string]interface{}{"id": ar["id"], "name": "restriction"}
		}
		f.users[id] = u
		writeJSON(w, http.StatusCreated, u)
	case len(parts) >= 2:
		u, ok := f.users[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch {
		case len(parts) == 3 && parts[2] == "type" && r.Method == http.MethodPut:
			u["type"] = body["type"]
			w.WriteHeader(http.StatusOK)
		case len(parts) == 2 && r.Method == http.MethodGet:
			writeJSON(w, 200, u)
		case len(parts) == 2 && r.Method == http.MethodPut:
			if len(body) == 0 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no fields to update"})
				return
			}
			for _, k := range []string{"first_name", "last_name", "locked"} {
				if v, ok := body[k]; ok {
					u[k] = v
				}
			}
			if ar, ok := body["access_restriction"].(map[string]interface{}); ok {
				if ar["id"] == nil {
					delete(u, "access_restriction")
				} else {
					u["access_restriction"] = map[string]interface{}{"id": ar["id"], "name": "restriction"}
				}
			}
			if ras, ok := body["roles_and_scopes"].(map[string]interface{}); ok {
				items, _ := ras["items"].([]interface{})
				if items == nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "roles_and_scopes must carry items"})
					return
				}
				u["roles_and_scopes"] = items
			}
			writeJSON(w, 200, u)
		case len(parts) == 2 && r.Method == http.MethodDelete:
			delete(f.users, parts[1])
			writeJSON(w, 200, map[string]bool{"deleted": true})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// serveCollection handles a simple id-keyed collection whose create and
// update bodies are stored as-is (external groups).
func (f *fakeConsole) serveCollection(w http.ResponseWriter, r *http.Request, parts []string, body map[string]interface{},
	store map[string]map[string]interface{}, prefix, listKey, uniqueField string) {
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		list := []map[string]interface{}{}
		for _, o := range store {
			list = append(list, o)
		}
		writeJSON(w, 200, map[string]interface{}{listKey: list})
	case len(parts) == 1 && r.Method == http.MethodPost:
		for _, o := range store {
			if strings.EqualFold(fmt.Sprint(o[uniqueField]), fmt.Sprint(body[uniqueField])) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": uniqueField + " already in use"})
				return
			}
		}
		id := f.nextID(prefix)
		o := map[string]interface{}{"id": id}
		for k, v := range body {
			o[k] = v
		}
		if o["roles_and_scopes"] == nil {
			o["roles_and_scopes"] = []interface{}{}
		}
		store[id] = o
		writeJSON(w, http.StatusCreated, o)
	case len(parts) == 2:
		o, ok := store[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, o)
		case http.MethodPut:
			// Full replacement: omitted roles are removed, the claim never changes.
			o["name"] = body["name"]
			if ras, ok := body["roles_and_scopes"].([]interface{}); ok {
				o["roles_and_scopes"] = ras
			} else {
				o["roles_and_scopes"] = []interface{}{}
			}
			writeJSON(w, 200, o)
		case http.MethodDelete:
			delete(store, parts[1])
			writeJSON(w, 200, map[string]bool{"deleted": true})
		}
	}
}

func (f *fakeConsole) serveServiceAccounts(w http.ResponseWriter, r *http.Request, parts []string, body map[string]interface{}) {
	switch {
	case len(parts) == 1 && r.Method == http.MethodPost:
		for _, o := range f.accounts {
			if strings.EqualFold(fmt.Sprint(o["name"]), fmt.Sprint(body["name"])) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "name already in use"})
				return
			}
		}
		ras, _ := body["roles_and_scopes"].([]interface{})
		if len(ras) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one role is required"})
			return
		}
		id := f.nextID("sa")
		o := map[string]interface{}{
			"id": id, "name": body["name"], "description": body["description"], "roles_and_scopes": ras,
			"api_keys": []interface{}{map[string]interface{}{"key_id": "key-" + id, "auth_username": "api_" + id, "state": "active"}},
		}
		if ar, ok := body["access_restriction"].(map[string]interface{}); ok && ar["id"] != nil {
			o["access_restriction"] = map[string]interface{}{"id": ar["id"], "name": "restriction"}
		}
		f.accounts[id] = o
		created := map[string]interface{}{
			"id": id, "name": o["name"], "description": o["description"],
			"key_id": "key-" + id, "auth_username": "api_" + id, "secret": "s3cr3t-" + id,
		}
		if v, ok := body["expires_in_seconds"]; ok {
			created["expires_in_seconds"] = v
		}
		writeJSON(w, http.StatusCreated, created)
	case len(parts) == 2:
		o, ok := f.accounts[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, o)
		case http.MethodPut:
			o["name"] = body["name"]
			o["description"] = body["description"]
			delete(o, "access_restriction")
			if ar, ok := body["access_restriction"].(map[string]interface{}); ok && ar["id"] != nil {
				o["access_restriction"] = map[string]interface{}{"id": ar["id"], "name": "restriction"}
			}
			ras, _ := body["roles_and_scopes"].([]interface{})
			if len(ras) == 0 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one role is required"})
				return
			}
			o["roles_and_scopes"] = ras
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(f.accounts, parts[1])
			writeJSON(w, 200, map[string]bool{"deleted": true})
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// calls returns the recorded requests matching a method and path prefix.
func (f *fakeConsole) calls(method, pathPrefix string) []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeRequest
	for _, r := range f.requests {
		if r.Method == method && strings.HasPrefix(r.Path, pathPrefix) {
			out = append(out, r)
		}
	}
	return out
}
