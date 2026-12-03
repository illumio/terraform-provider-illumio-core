# Illumio Console users and permissions

## Problem

User and permission management moved out of the PCE into the Illumio Console
(illumio.ai tenants). The Console REST API lives on a tenant-specific host
(`https://<subdomain>.illumio.ai`) under `/api/public/v3`, authenticates with
the same API key as HTTP Basic, and has no equivalent in the PCE `/api/v2`
surface the provider talks to today.

Source: https://product-docs-repo.illumio.com/Tech-Docs/Platform/REST-APIs/index.html

## API facts that shape the design

- Base: `https://<subdomain>.illumio.ai/api/public/v3`, Basic auth with the key.
  The subdomain is tenant specific, so it is provider configuration.
- `POST/GET/PUT/DELETE /users[/{id}]`; `PUT /users/{id}/type` converts
  local <-> external. Create takes `roles_and_scopes: [..]`, update takes
  `roles_and_scopes: {items: [..]}` (empty items removes all). Update with no
  fields is rejected. Managed (MSP) users are read only. Removed users 404.
- `roles_and_scopes[]`: `{role: {id}, scope: [{type, value}]}`. Roles are not
  creatable: `GET /roles`, `GET /roles/{id}` -> `{id, system, scope}`.
- External groups (`/external_groups`): name, claim (immutable), roles.
- Service accounts (`/service_accounts`): roles required, secret shown once.
- 409 on duplicate email / claim / name; 404 on unknown ids.

## Design

- Provider: optional `console_host` (env `ILLUMIO_CONSOLE_HOST`). Same
  `api_username`/`api_secret`. Builds a second `client.V2` with base path
  `/api/public/v3`; `Config.ConsoleClient` is nil when unset and every Console
  resource fails with a clear message pointing at `console_host`.
- Client: `NewConsole(...)` sharing transport setup with `NewV2`; 409 ->
  typed conflict; tolerate `application/json; charset=utf-8`.
- Shared `roles_and_scopes` block (set of `{role_id, scope {type, value}}`)
  with one expand/flatten pair used by all three permission carriers.

## Tasks

- [x] client: `NewConsole`, 409 conflict, content-type parsing, unit tests
- [x] provider: `console_host`, `Config.ConsoleClient`, guard helper
- [x] models: console user / update / type, external group, service account
- [x] resource `illumio-core_console_user` (+ type conversion, lock, import)
- [x] resource `illumio-core_console_external_group`
- [x] resource `illumio-core_console_service_account` (secret sensitive)
- [x] data sources `console_user` (id or email), `console_users`, `console_roles`
- [x] unit tests: fake Console server exercising CRUD end to end
- [x] acceptance tests gated on `ILLUMIO_CONSOLE_HOST`
- [x] docs: templates, examples, provider index, CHANGELOG
- [x] go build, go vet, go test, terraform validate on the examples

## Review

Done on branch `feat/console-users-permissions`, uncommitted.

Verified: `go vet ./...`, `go test ./...` (fake Console server drives every
resource through the SDK's Diff/Apply: create, partial update, role removal,
no-op apply sends nothing, destroy, out-of-band removal, import, duplicate
409), gofmt, `terraform validate` of all six new example directories against a
local build, `terraform fmt -check` on examples. Docs generated with
tfplugindocs v0.19.4; regenerated pages of unrelated resources were reverted
(cosmetic version differences only).

Live verification (2026-12-03) against a real illumio.ai Console tenant with
an Owner-role key: all three acceptance tests pass (user
create/update/lock/roles/import/role removal, external group, service account
with secret), and the tenant is clean afterwards. A key from a different PCE is
recognised by the Console but gated with 403 "public API not enabled"; the
provider now passes that message through.
Scope format confirmed as `{type = "label", value = "<label href>"}`. All 13
roles on this tenant report scope `optional`, so tests pick `scope != "required"`.
