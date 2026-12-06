Status: implemented — see docs/mcp.md for the user/operator guide; this file is the original design record.

# MCP server — architecture plan

Goal: let an AI client (Claude, Cursor, etc.) manage a user's onepixel links over the
[Model Context Protocol](https://modelcontextprotocol.io), authenticating with the MCP
authorization spec (OAuth 2.1 + PKCE), **without duplicating any business logic that the HTTP API
already has**.

## 1. Non-negotiable principle: one logic layer, two transports

```
 HTTP (fiber)                          MCP (go-sdk, streamable HTTP)
 src/routes/api/*  ──┐            ┌──  src/mcp/tools/*, src/mcp/resources/*
 parse → validate    │            │    decode (SDK does it) → validate
                     ▼            ▼
              src/server/validators      (shared field validation, returns AppError)
                     ▼            ▼
                  src/controllers/*      (ALL business logic, ownership, billing, limits)
                     ▼            ▼
                  src/db/models, db      (unchanged)
                     ▼            ▼
                  src/dtos/*             (shared request/response DTOs + converters + error mapping)
```

Rules:

1. Routes (HTTP) and tools (MCP) are **thin adapters**: decode input → call validator → call one
   controller method → convert with a `dtos.Create…Response` converter → encode. No ownership
   checks, group lookups, billing checks, hit counting or error-message mapping in either adapter.
2. Anything an adapter currently does that is really business logic moves **down** into a
   controller method (today: `getOwnedUrlGroup` in `routes/api/urls.go`).
3. Request/response DTOs are the same Go types for both transports. They carry `json` tags (HTTP)
   and `jsonschema` tags (MCP tool schemas are inferred from them).
4. Errors: controllers/validators return errors implementing `dtos.AppError`
   (`ErrorDetails() (status int, message string)`). One helper, `dtos.ErrorResponseFrom(err)`,
   turns any error into an `ErrorResponse`; HTTP sends it with that status, MCP returns it as a
   tool error result (`isError: true`) with the same message.

## 2. New / changed shared code (controllers, validators, dtos)

### 2.1 `controllers.UrlsController` (src/controllers/urls.go, events.go)

Existing methods stay (tests and redirect path use them). New:

| Method | Purpose |
|---|---|
| `GetOwnedUrlGroup(userID uint64, group string) (*models.UrlGroup, error)` | Looks group up by name; `UrlGroupNotFound` / `UrlGroupForbiddenError`. Replaces route-level `getOwnedUrlGroup`. |
| `CreateUrl(userID uint64, p CreateUrlParams) (*models.Url, error)` | `CreateUrlParams{LongURL, ShortCode, Group string}`; empty `ShortCode` ⇒ random, empty `Group` ⇒ default group. Resolves group, sets `url.UrlGroup`, then dispatches to the 4 existing `Create*` methods. Both HTTP create routes and the MCP `create_url` tool call this. |
| `ListUrls(userID *uint64, opts ListUrlsOptions) (*UrlPage, error)` | `ListUrlsOptions{Group *string, Limit, Offset int}`, `UrlPage{Urls []models.Url, Total int64}`. `GetUrls` becomes a thin wrapper (HTTP output unchanged). |
| `GetOwnedUrl(userID uint64, group, shortcode string) (*models.Url, error)` | Url + `UrlGroup` preloaded; `UrlNotFound`, `UrlGroupNotFound`, new `UrlForbiddenOwnerError` (403 "URL does not belong to the user"). |
| `GetOwnedUrlDetails(userID uint64, group, shortcode string) (*UrlDetails, error)` | `GetOwnedUrl` + stats from the events controller. |
| `UpdateUrl(userID uint64, group, shortcode, longURL string) (*models.Url, error)` | Ownership + `HasActiveBillingAccess` (read-only accounts → `AccountReadOnlyError`), updates `long_url` only (short code/group are immutable), returns refreshed row. |

`EventsController`:

* `GetRedirectsCountForUrl(url *models.Url) (int64, error)` — counts by the **canonical**
  `short_url` the redirect path logs (`code` for default group, `group/code` for grouped). This
  also fixes an existing bug where `GetUrlInfoInGroup` counted by bare shortcode (grouped URLs
  always showed 0 / collided with default-group codes). `GetUrlInfoInGroup` switches to it.
* `GetRedirectStatsForUrl(url *models.Url, now time.Time) (*models.UrlStats, error)` — total,
  last-24h / 7d / 30d counts, last hit time, top 5 countries, top 5 referers. Plain
  `count`/`group by` SQL that works on duckdb/sqlite (tests) and clickhouse/postgres (prod).

### 2.2 `validators` (src/server/validators)

Pure functions returning `*ValidationError` (already an `AppError`); no fiber use except the
existing `SendValidationError`. Add `ValidateUpdateUrlRequest`, `ValidateOptionalShortCode`,
`ValidateOptionalGroup`, `ValidateUrlRef`, and `ValidateCreateUrlParams` (composes the existing
ones so HTTP and MCP run exactly the same checks).

### 2.3 `dtos`

* `UrlResponse` gains additive fields `short_code`, `group` (omitempty), `created_at`.
* New: `UpdateUrlRequest{long_url}`, `UrlRef{group, short_code}`, `UrlDetailsResponse`
  (UrlResponse + hit_count, windows, last_hit_at, top_countries, top_referers),
  `UrlListResponse{urls,total,limit,offset}` (MCP), `CountBucket{key,count}`.
* `jsonschema:"…"` descriptions on every request/response field used by tools.
* `ErrorResponseFrom(err error) ErrorResponse` (uses `errors.As` to `AppError`; unknown ⇒ 500
  "something went wrong"). `routes/api/urls.go#sendUrlControllerError` becomes a 2-line wrapper.

### 2.4 New HTTP routes (needed anyway for "update URL"; same controller method)

* `PATCH /api/v1/urls/:shortcode` — body `{long_url}`, JWT required.
* `PATCH /api/v1/urls/groups/:group/:shortcode` — same, grouped.
* Existing grouped/ungrouped create routes are refactored to call `CreateUrl`.
* Swagger annotations added; `src/docs` regenerated if `swag` is available.

## 3. MCP server (src/mcp, src/routes/mcp)

> **Update:** the Go toolchain was later raised (Docker/CI Go 1.26, `go 1.25.0` in go.mod) and the SDK
> upgraded to **v1.9.0**. The v1.2.0 / Go 1.24 constraints below describe the original design.

SDK: `github.com/modelcontextprotocol/go-sdk` **v1.2.0** (v1.4+ requires Go 1.25; the repo's
Dockerfile pins golang:1.24, so v1.2.0 is the newest that builds there). It ships the
streamable-HTTP transport and `auth.RequireBearerToken` / protected-resource-metadata helpers.

```
src/mcp/server.go              NewServer(deps) *sdk.Server — registers tools/resources
src/mcp/deps.go                Deps{Urls *UrlsController; Users *UsersController} (constructed once)
src/mcp/errors.go              toolError(err) -> *sdk.CallToolResult via dtos.ErrorResponseFrom
src/mcp/auth.go                userIDFromRequest(req) from auth.TokenInfo
src/mcp/tools/urls.go          list_urls, get_url, create_url, update_url
src/mcp/tools/groups.go        list_groups, create_group
src/mcp/resources/account.go   resource onepixel://account (UserResponse DTO: tier, limits, can_create…)
src/routes/mcp/mcp.go          fiber wiring: /mcp  → bearer-auth middleware → StreamableHTTPHandler
```

Tools (names are `snake_case`, each with description, annotations `readOnlyHint` /
`idempotentHint` / `destructiveHint:false`, typed In/Out structs = shared DTOs):

| Tool | Input | Controller call | Output |
|---|---|---|---|
| `list_urls` | `group?`, `limit?` (default 50, max 200), `offset?` | `ListUrls` | `UrlListResponse` |
| `get_url` | `UrlRef` | `GetOwnedUrlDetails` | `UrlDetailsResponse` |
| `create_url` | `long_url`, `short_code?`, `group?` | `CreateUrl` | `UrlResponse` |
| `update_url` | `UrlRef` + `long_url` | `UpdateUrl` | `UrlResponse` |
| `list_groups` | – | `GetUrlGroupsByCreator` | `{groups: []UrlGroupResponse}` |
| `create_group` | `short_path` | `CreateUrlGroup` | `UrlGroupResponse` |

Transport: `StreamableHTTPOptions{Stateless: true, JSONResponse: true}` — each POST is a plain
request/response, so it works through the Fiber `adaptor` (no SSE flushing needed) and scales
horizontally with no session affinity. The user id comes from the verified bearer token on every
request. Mounted on the **admin host** at `/mcp` (the host already serving `/api/v1`, `/docs`).

## 4. Authentication (MCP authorization spec: OAuth 2.1, RFC 9728/8414/7591, PKCE)

The onepixel app is both the resource server and the authorization server.

| Endpoint | Spec | Notes |
|---|---|---|
| `POST /mcp` without/with bad token → `401` + `WWW-Authenticate: Bearer resource_metadata="<base>/.well-known/oauth-protected-resource/mcp"` | RFC 9728 §5 | via SDK `RequireBearerToken` |
| `GET /.well-known/oauth-protected-resource[/mcp]` | RFC 9728 | `resource=<base>/mcp`, `authorization_servers=[<base>]` |
| `GET /.well-known/oauth-authorization-server` | RFC 8414 | issuer=`<base>`; `response_types=[code]`, `grant_types=[authorization_code, refresh_token]`, `code_challenge_methods=[S256]`, `token_endpoint_auth_methods=[none]` |
| `POST /oauth/register` | RFC 7591 DCR | public clients only. Redirect URIs: `https`, loopback `http`, or private-use schemes; never `javascript:`/`data:`/`file:`. |
| `GET /oauth/authorize` | OAuth 2.1 | validates `client_id`, exact `redirect_uri`, `response_type=code`, **S256 PKCE required**, `state`, `resource`; renders the HTML sign-in/consent page ("<client name> wants access to your onepixel links"). |
| `POST /oauth/authorize` | | verifies email+password via `UsersController.VerifyEmailAndPassword`, 302 to `redirect_uri?code=…&state=…`. Rate-limited. |
| `POST /oauth/token` | | `authorization_code` (+ `code_verifier`) and `refresh_token` grants; `Cache-Control: no-store`; RFC 6749 JSON errors. |

Token design (stateless, no new tables):

* **Separate signing key.** Every OAuth artifact is signed with a key derived as
  `HMAC-SHA256(JWT_SIGNING_KEY, "onepixel-oauth-v1")`, never the raw REST key. `/oauth/register`
  is unauthenticated and hands out signed JWTs, so they must not be verifiable by the REST path.
* Every artifact is an HS256 JWT with a `use` claim (`client` | `code` | `access` | `refresh`) that
  verifiers check, with `jwt.WithValidMethods(HS256)`, so one kind can't be replayed as another.
* `client_id` = signed JWT carrying `{client_name, redirect_uris}` (DCR needs no storage).
* auth `code` (5 min): `{sub, client_id, redirect_uri, code_challenge, resource}`; single-use enforced
  by an in-process `jti` set (documented limitation for multi-replica; PKCE bounds the risk).
* `access_token` (1 h): `aud=<base>/mcp`, `sub=<user id>`. MCP verifier **requires** `aud` to equal
  the MCP resource (spec: audience binding, no token passthrough).
* `refresh_token` (30 d): a refresh returns a *new* access + refresh pair (sliding expiry). Because the
  design is stateless the old refresh token stays valid until it expires — there is no revocation
  or reuse detection. Documented limitation.
* `security.ValidateJWT` (REST) is hardened in the same change: `jwt.WithValidMethods(HS256)`,
  no `lo.Must` on claims (a validly signed token without `sub`/`exp` currently **panics** the
  request), and tokens carrying `aud`/`use` are rejected. Test: a fresh `client_id` used as a REST
  bearer returns 401 and does not panic.
* Scope: a single implicit full-access scope for now (`onepixel`); write tools are annotated so
  clients can prompt appropriately.

Protocol details:

* `/oauth/token` takes `application/x-www-form-urlencoded`; `/oauth/register` takes JSON.
* `resource` param: if absent, default to the MCP resource; if present, compare normalized
  (trailing slash, case of scheme/host) and reject a mismatch with `invalid_target`.
* Rate limiters (`/oauth/authorize` POST, `/oauth/register`, `/oauth/token`) key on the first
  `X-Forwarded-For` hop (as `redirect.go` does); behind Railway `c.IP()` is the proxy.

Config additions: `config.AdminBaseUrl` (`https://<ADMIN_SITE_HOST>` in production,
`http://<ADMIN_SITE_HOST>:<PORT>` otherwise), `config.McpResourceUrl`, token TTL consts.
No new required env vars.

### 3.1 Verified SDK v1.2.0 behaviour (spike, via `fiber` `adaptor` + `app.Test`)

* `auth.TokenInfo` has `UserID string`; it is available in a tool handler both through
  `auth.TokenInfoFromContext(ctx)` and `req.Extra.TokenInfo`.
* In stateless mode `tools/call` / `tools/list` work on a fresh request with **no prior
  `initialize`**.
* Requests need `Accept: application/json, text/event-stream` (both) or get 400.
* 401 challenge is `WWW-Authenticate: Bearer resource_metadata=<url>`.
* Input schemas are inferred with `additionalProperties:false`; a field is `required` unless its
  json tag has `omitempty`. The `jsonschema:"…"` tag is **plain description text** (no `key=value`).
  `time.Time` infers as `string`; slices as `array` (initialize them so they never marshal `null`).

## 5. Tests

* Unit (controllers): `CreateUrl`, `GetOwnedUrl*`, `UpdateUrl` (ownership, read-only account,
  group scoping), `ListUrls` paging/group filter, `GetRedirectsCountForUrl` grouped vs default.
* Unit (security): PKCE verify, token kinds cannot be cross-used, expiry, REST `ValidateJWT`
  rejects MCP tokens.
* E2E (`tests/e2e`): PATCH routes; full OAuth dance (register → authorize → token → refresh)
  against `tests.App`; MCP JSON-RPC calls (`initialize`, `tools/list`, each tool, 401 challenge,
  error mapping, cross-user isolation).

## 6. Work split (parallel)

Agents each work in their **own clove clone** (own `app.db`/`events.db`; DuckDB is single-writer
and `make test_clean` deletes the DBs, so a shared checkout would clobber). The lead merges
branches into `main`.

* **Wave 1** (file-disjoint, separate clones): **A** `mcp-core`: shared core (§2) + HTTP routes + tests;
  **B** `mcp-oauth`: OAuth authorization server (§4) + config + security + tests.
* **Wave 2**: **C** MCP server (§3) built on A's controller API and B's verifier
  (`security.VerifyMcpAccessToken`); **D** docs (README/AGENTS.md/docs/mcp.md) in parallel.
* **Wave 3**: integration, e2e tests, `go vet`, full `make test`, code review, push to `main`.

Go-version guard (all agents): never `go get …go-sdk` without `@v1.2.0`; no `go mod tidy` until the
SDK is imported by non-test code; at the end `go` directive is still `1.24` and
`go list -m -f '{{.Path}} {{.GoVersion}}' all` shows nothing above 1.24. Swagger: `swag@v1.16.4`.

ClickHouse caveats for stats SQL: `max(created_at)` over zero rows is epoch not NULL (set
`last_hit_at` only when count > 0); avoid `key`/`count` as column aliases.

## 7. Known follow-ups (explicitly out of scope)

* Redirects use `301`; browsers cache them so an edited `long_url` may not take effect for
  returning visitors until cache expiry. Switching to `302` is a behavior change we are not making
  silently.
* `long_url` is only checked for non-emptiness (existing behavior).
* Browser (CORS) clients of `/mcp` and `/oauth/*`; per-scope authorization; revocation of
  refresh tokens (stateless design).
