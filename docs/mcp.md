# onepixel MCP server

onepixel exposes a [Model Context Protocol](https://modelcontextprotocol.io) server so that AI
clients (Claude Code, Claude Desktop / claude.ai, Cursor, any MCP client) can manage your short
links on your behalf: list them, create them, read their stats and change where they point.

* Design record: [`mcp-server-plan.md`](./mcp-server-plan.md)
* REST API reference: Swagger UI at `/docs/` on the admin host

## 1. What you get

| | |
|---|---|
| Endpoint | `https://<admin host>/mcp` (for `1px.li` the admin host is the one serving `/api/v1` and `/docs`) |
| Transport | MCP streamable HTTP, **stateless** (every request is a plain JSON request/response; no session, no SSE stream) |
| Auth | OAuth 2.1 + PKCE with dynamic client registration; you sign in with your onepixel email and password |
| Scope | One implicit full-access scope: the client acts as you, with your tier's limits |

Clients must send `Accept: application/json, text/event-stream` (both media types) on POST
requests, otherwise the server answers `400`. Real MCP clients do this already; it matters only
when you hand-roll requests with `curl`.

## 2. Connecting a client

You never copy tokens or API keys around. The client discovers everything from the URL, opens a
browser window, you sign in once, and it stores the (refreshable) tokens itself.

### Claude Code

```bash
claude mcp add --transport http onepixel https://<admin host>/mcp
```

Then run `/mcp` inside Claude Code, pick `onepixel`, and choose *Authenticate*. A browser tab
opens with the onepixel sign-in page.

### Claude Desktop / claude.ai (custom connector)

Settings -> Connectors -> *Add custom connector*, name it `onepixel`, and paste
`https://<admin host>/mcp` as the URL. Leave any OAuth client id/secret fields empty (the client
registers itself dynamically). Click *Connect* and sign in in the browser window.

### Any other MCP client

Clients that support remote HTTP servers with OAuth take a snippet along these lines (exact keys
differ per client):

```json
{
  "mcpServers": {
    "onepixel": {
      "type": "http",
      "url": "https://<admin host>/mcp"
    }
  }
}
```

Clients that only speak stdio can bridge with a tool such as `mcp-remote`:
`npx mcp-remote https://<admin host>/mcp`.

### What you will see

1. The client contacts `/mcp`, gets `401`, and discovers the authorization server (section 5).
2. Your browser opens `/oauth/authorize`: a plain page titled **"<client name> wants to access your
   onepixel links"** showing which host you will be sent back to afterwards.
3. Enter the **email and password of your onepixel account** and press *Sign in and allow*. A wrong
   combination shows a generic "Incorrect email or password." message (it never says which part).
4. You are redirected back to the client (often a `localhost` address or a custom URL scheme) and
   the client is connected. There is no separate scope or consent screen: signing in is the consent.

The sign-in page is the only way to authorize a client; there is no social login. Only continue if
you trust the application named on the page.

## 3. Tools and resource

All tools act on **your** links only. Tool results are JSON; failures come back as an MCP tool
error (`isError: true`) carrying the same `{status, message}` the REST API would return.

| Tool | Arguments | Returns | Typical errors |
|---|---|---|---|
| `list_urls` | `group?` (limit to one URL group), `limit?` (default 50, max 200), `offset?` | `{urls: [...], total, limit, offset}`; each URL has `short_url`, `long_url`, `short_code`, `group?`, `creator_id`, `created_at` | `403` group is not yours, `404` group not found |
| `get_url` | `short_code`, `group?` | The URL fields plus stats: `hit_count`, `hits_last_24h`, `hits_last_7d`, `hits_last_30d`, `last_hit_at?`, `top_countries` and `top_referers` (top 5, `{value, hits}`) | `404` URL or group not found, `403` not yours, `422` malformed code/group |
| `create_url` | `long_url`, `short_code?` (random 6 characters when omitted), `group?` (default group when omitted) | The created URL | `402` account read-only / tier lacks groups / trial limit (10 links total) reached, `403` short code not allowed or group not yours, `404` group not found, `409` short code already taken, `422` missing `long_url` or bad code/group, `429` tier rate limit (Pro: 20 links per rolling day; Max: 10 per minute) |
| `update_url` | `short_code`, `group?`, `long_url` | The updated URL. Only the destination changes; short code and group are immutable | `402` account read-only, `403` not yours, `404` not found, `422` missing `long_url` or malformed code/group |
| `list_groups` | none | `{groups: [{short_path, creator_id}]}` | none typical |
| `create_group` | `short_path` | The created group | `402` read-only account, tier without groups (Free/Trial) or group limit reached (Pro: 1, Max: 10), `409` group exists, `422` invalid name or too short for the tier (Pro: 5+, Max: 3+ characters) |

Short codes and group names use the radix64 alphabet (letters, digits, `-`, `_`), and group names
may not start with `0`.

Billing rules that explain the `402`s: Free accounts and accounts without an active subscription
and payment method are **read-only**. They can still `list_urls`, `get_url`, `list_groups` and read
the account resource, but cannot create or update anything.

**Resource `onepixel://account`**: your account as JSON (the `UserResponse` DTO also returned by
`GET /api/v1/users/me`, with a `null` token): `email`, `tier`, `subscription_status`,
`can_create_urls`, `can_use_groups` and the tier `limits`. A client can read it to know up front whether creating a link will work.

### Example prompts

* "Shorten https://example.com/blog/2026/launch-post and call it `launch`."
* "Which of my links got the most traffic this week? Show the top 5 countries for it."
* "List all the links in my `teamA` group and point `teamA/sale` at the new landing page."
* "Create a group called `docs-links`, then make three links in it for these URLs: ..."
* "Am I close to my link limit?" (reads `onepixel://account`)

## 4. Architecture: one logic layer, two transports

The MCP server adds a second *transport* to the app, not a second implementation. REST routes and
MCP tools are both thin adapters over the same controllers, validators and DTOs.

```
 HTTP (fiber)                          MCP (go-sdk, streamable HTTP)
 src/routes/api/*  --+            +--  src/mcp/tools/*, src/mcp/resources/*
 parse -> validate   |            |    SDK decodes input -> validate
                     v            v
              src/server/validators      shared field validation (returns AppError)
                     v            v
                  src/controllers/*      ALL business logic: ownership, billing, limits
                     v            v
                  src/dtos/*             shared request/response DTOs, converters, error mapping
```

Rules that keep it that way:

1. **Adapters stay thin.** Decode -> validate -> call one controller method -> convert with a
   `dtos.Create...Response` converter -> encode. No ownership checks, group lookups, billing checks
   or error-message mapping in a route or a tool.
2. **Business logic lives in `src/controllers`.** If an adapter starts deciding something, move it
   down into a controller method.
3. **DTOs are shared.** The same Go types carry `json` tags (REST) and `jsonschema` descriptions
   (MCP tool schemas are inferred from them).
4. **One error path.** Controllers and validators return errors implementing `dtos.AppError`
   (`ErrorDetails() (status, message)`). `dtos.ErrorResponseFrom(err)` turns any error into an
   `ErrorResponse`; REST sends it with that status, MCP returns it as a tool error with the same
   message. Unknown errors become `500 "something went wrong"`.

### Adding a new capability

1. **Controller:** add the method (with ownership and billing checks) in `src/controllers`, plus
   unit tests. Return `AppError`s, never fiber responses.
2. **Validator:** add input checks in `src/server/validators` returning `*ValidationError`, so both
   transports run identical checks.
3. **DTOs:** add request/response types and a `Create...Response` converter in `src/dtos`, with
   `json` and `jsonschema` tags on every field.
4. **Adapters:** add the REST route in `src/routes/api` (with Swagger annotations; run `make docs`)
   and the MCP tool in `src/mcp/tools` (register it in `src/mcp/server.go`). Both only call the
   pieces from steps 1-3 and map errors through `dtos.ErrorResponseFrom`.
5. **Tests:** controller unit tests, an e2e test for the REST route, and an MCP e2e test
   (`tools/call` happy path, error mapping, cross-user isolation).

## 5. Authentication architecture

The onepixel app is both the OAuth **resource server** (`/mcp`) and the **authorization server**
(`/oauth/*`, `/.well-known/*`), on the admin host. It is stateless: no new tables, and everything
the server must remember is carried in signed tokens.

### Discovery and endpoints

| Endpoint | Purpose |
|---|---|
| `POST /mcp` (no/bad token) | `401` with `WWW-Authenticate: Bearer resource_metadata="<base>/.well-known/oauth-protected-resource/mcp"` (RFC 9728) |
| `GET /.well-known/oauth-protected-resource` and `.../mcp` | Protected-resource metadata: `resource=<base>/mcp`, `authorization_servers=[<base>]` |
| `GET /.well-known/oauth-authorization-server` | RFC 8414 metadata: `response_types=[code]`, `grant_types=[authorization_code, refresh_token]`, `code_challenge_methods=[S256]`, `token_endpoint_auth_methods=[none]` |
| `POST /oauth/register` | RFC 7591 dynamic client registration (JSON), public clients only |
| `GET /oauth/authorize` | Validates the request and shows the sign-in page |
| `POST /oauth/authorize` | Verifies email and password, then `302` to `redirect_uri?code=...&state=...` |
| `POST /oauth/token` | `authorization_code` and `refresh_token` grants (form encoded), `Cache-Control: no-store` |

The well-known documents are served with `Access-Control-Allow-Origin: *` and a 1 hour cache.

### Sequence

```
 MCP client                       onepixel (admin host)                       user / browser
     |  POST /mcp (no token)             |                                          |
     |---------------------------------->|                                          |
     |  401 + WWW-Authenticate:          |                                          |
     |  resource_metadata=...            |                                          |
     |<----------------------------------|                                          |
     |  GET /.well-known/oauth-protected-resource/mcp   (RFC 9728)                  |
     |  GET /.well-known/oauth-authorization-server     (RFC 8414)                  |
     |---------------------------------->|                                          |
     |  POST /oauth/register  {client_name, redirect_uris}   (RFC 7591)             |
     |---------------------------------->|                                          |
     |  201 {client_id}  (signed, stateless)                                        |
     |<----------------------------------|                                          |
     |  open /oauth/authorize?client_id&redirect_uri&state                          |
     |        &code_challenge=S256(verifier)&code_challenge_method=S256&resource    |
     |------------------------------------------------------------------------------>|
     |                                   |  GET /oauth/authorize -> sign-in page    |
     |                                   |<-----------------------------------------|
     |                                   |  POST email + password                   |
     |                                   |<-----------------------------------------|
     |  302 redirect_uri?code=...&state=...                                         |
     |<------------------------------------------------------------------------------|
     |  POST /oauth/token  grant_type=authorization_code                            |
     |        code, code_verifier, redirect_uri, client_id                          |
     |---------------------------------->|                                          |
     |  {access_token (1h), refresh_token (30d), expires_in: 3600}                  |
     |<----------------------------------|                                          |
     |  POST /mcp  Authorization: Bearer <access_token>                             |
     |---------------------------------->|  tools / resources, acting as the user   |
     |  ... after 1h: POST /oauth/token grant_type=refresh_token -> new pair        |
```

### Token design

* **Separate signing key.** Every OAuth artifact is an HS256 JWT signed with
  `HMAC-SHA256(JWT_SIGNING_KEY, "onepixel-oauth-v1")`, never the raw REST key.
  `/oauth/register` is unauthenticated and hands out signed JWTs, so they must not be verifiable by
  the REST path (and are not).
* **Kinds cannot be swapped.** A `use` claim (`client`, `code`, `access`, `refresh`) is checked by
  every verifier, together with the algorithm, so a client id or refresh token cannot be replayed as
  an access token.
* **REST JWTs and OAuth tokens are not interchangeable.** A REST login token is rejected by `/mcp`
  (wrong key, no audience) and an OAuth access token is rejected by `/api/v1/*`.
* **Audience bound.** Access tokens carry `aud=<base>/mcp` and `/mcp` requires exactly that, so a
  token issued for this server cannot be passed through to anything else. A `resource` parameter,
  if sent, must match the MCP resource (compared case-insensitively on scheme/host, ignoring a
  trailing slash) or the request fails with `invalid_target`; if omitted it defaults to it.
* **Lifetimes:** authorization code 5 minutes (single use), access token **1 hour**, refresh token
  **30 days** with a sliding window: each refresh returns a new access and refresh pair.
* **Client id** is itself a signed JWT carrying `{client_name, redirect_uris}`; codes and refresh
  tokens are bound to the client by a hash of the client id. Registration needs no storage.
* **PKCE S256 is mandatory.** `/oauth/authorize` rejects requests without a `code_challenge` of
  method `S256` (the `plain` method does not exist here). `/oauth/token` requires `code`,
  `redirect_uri` and `code_verifier` for the code grant (the redirect URI is always required and
  must match the one the code was issued for).

### Registration rules (`POST /oauth/register`)

* Public clients only: `token_endpoint_auth_method` must be absent or `none`; `grant_types` may only
  contain `authorization_code` / `refresh_token`, `response_types` only `code`.
* 1 to **10** `redirect_uris`; each at most **512** bytes and **1024** bytes in total; request body
  at most 16 KiB; `client_name` is trimmed, stripped of control characters and cut to **100**
  characters (empty becomes "Unnamed application").
* Allowed redirect URIs: `https`, `http` on `localhost` / `127.0.0.1` / `::1`, or a private-use
  scheme (e.g. `cursor://...`). No fragments, no whitespace, and never `javascript`, `data`, `file`,
  `vbscript`, `blob`, `about`, `ftp`, `ws`, `wss`.
* `/oauth/authorize` requires an exact string match of `redirect_uri` against the registered ones.
  If the client id or redirect URI is bad, the error is shown on the page and **never** redirected.

### Errors from `/oauth/token` and `/oauth/register`

RFC 6749 JSON `{error, error_description}`: `invalid_request` (missing parameter), `invalid_client`
(unrecognized client id), `invalid_grant` (code or refresh token invalid, expired, already used,
for another client/redirect URI, bad PKCE verifier, or the user no longer exists),
`unsupported_grant_type`, `invalid_target`, `invalid_client_metadata` / `invalid_redirect_uri`
(registration), `server_error`. Failed authorization requests with a trusted redirect URI are
redirected back with `error` and `error_description`.

## 6. Operator notes

* **No new environment variables.** The MCP server and OAuth layer are always on and derive
  everything from the existing config.
* **Base URL.** `config.AdminBaseUrl` is `https://<ADMIN_SITE_HOST>` when the environment is
  `production` (`RAILWAY_ENVIRONMENT`, falling back to `ENV`), otherwise `http://<ADMIN_SITE_HOST>:<PORT>`. It is the OAuth issuer and the base of every URL in
  the metadata documents. The MCP resource (token audience) is `AdminBaseUrl + "/mcp"`.
  The public URL must therefore match what clients actually use; behind a proxy or custom domain,
  make sure `ADMIN_SITE_HOST` is that public host and TLS is terminated in front of the app.
* **Reachable at exactly `/mcp`** on the admin host (no path prefix stripping or rewriting): the
  token audience and the protected-resource metadata both embed that path.
* **`JWT_SIGNING_KEY`** is the root of both the REST JWTs and the derived OAuth key. Rotating it
  invalidates *everything*: all REST sessions, and every OAuth client id, access token and refresh
  token. Every client must re-register and users must sign in again.
* **Rate limits** (per client IP per minute, keyed on the first `X-Forwarded-For` hop and disabled
  when the environment is `test`): `POST /oauth/register` 10, `POST /oauth/authorize` 10, `POST /oauth/token` 60.
  Link creation is additionally limited by tier (see the tools table), identical to the REST API.
* **Headers.** The sign-in page sets its own strict CSP (`default-src 'none'`, no framing,
  `no-store`), replacing the admin app's global CSP for that page only.
* **Multiple replicas** work (no session affinity needed) with one caveat, see below.

## 7. Known limitations

* **Authorization codes are single-use per process.** Replay protection is an in-memory set. With
  several replicas, a stolen code could be redeemed once on each replica within its 5 minutes; an
  attacker would also need the PKCE `code_verifier`. Closing this fully needs a shared store.
* **No refresh-token revocation or reuse detection.** Refreshing issues a new pair, but the old
  refresh token stays valid until it expires (30 days). The only global kill switch is rotating
  `JWT_SIGNING_KEY`.
* **Changing your password does not revoke tokens.** Existing access and refresh tokens keep
  working until they expire (the token endpoint does refuse to issue or refresh tokens for a user
  that no longer exists).
* **No CORS for browser-based clients.** Only simple cross-origin `GET`s of the `/.well-known/*`
  metadata documents are allowed (they send `Access-Control-Allow-Origin: *`). CORS preflights are
  answered by the server-wide CORS middleware in `main.go`, which only allows `ALLOWED_ORIGINS`.
  Browser-resident MCP clients therefore cannot call `/oauth/*` or `/mcp` directly; desktop and
  CLI clients and server-side connectors are unaffected.
* **301 redirects are cached by browsers.** Short links redirect with `301 Moved Permanently`, so
  after `update_url` returning visitors may keep going to the old destination until their cache
  expires. New visitors see the new target immediately.
* **`long_url` is only checked for non-emptiness.** Any non-empty string is accepted (existing
  behaviour of the REST API); the tools do not verify that it is a reachable or well-formed URL.
* **Single implicit scope.** A token can do everything the user can via the MCP tools; there are no
  per-tool scopes.
