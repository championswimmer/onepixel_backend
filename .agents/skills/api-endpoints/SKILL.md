---
name: api-endpoints
description: Reference for all onepixel API endpoints, their HTTP methods, paths, auth requirements, and behavior.
---

# API Endpoints Skill

Use this skill when adding, modifying, or debugging API routes, middleware, or authentication logic.

## Authentication types

Four auth middleware are defined in `src/security/middlewares.go`:

- **MandatoryAdminApiKeyAuthMiddleware** – requires `X-API-Key` header matching `config.AdminApiKey`. Sets `admin=true` in Fiber locals.
- **OptionalAdminApiKeyAuthMiddleware** – same check, but proceeds without error if header is absent.
- **MandatoryJwtAuthMiddleware** – requires `Authorization: Bearer <token>`. Stores decoded `*models.User` in Fiber locals.
- **OptionalJwtAuthMiddleware** – same check, but proceeds without error if header is absent.

## Users endpoints (`/api/v1/users`)

Source: `src/routes/api/users.go`

| Method  | Path                | Auth                     | Description                                                        |
| ------- | ------------------- | ------------------------ | ------------------------------------------------------------------ |
| `POST`  | `/users`            | **X-API-Key** (required) | Register a new user. Returns JWT token. 409 if email exists.       |
| `POST`  | `/users/login`      | None                     | Login with email/password. Returns JWT token. 401 if invalid.      |
| `GET`   | `/users/{userid}`   | **JWT** (required)       | Get user info (currently returns placeholder).                     |
| `PATCH` | `/users/{userid}`   | **JWT** (required)       | Update user password. Returns updated user and new JWT token.      |
| `PATCH` | `/users/{userid}/tier` | **X-API-Key** (required) | Set account tier (`free`, `trial`, `pro`). 422 if invalid, 404 if user unknown. |

User responses include `tier`. New users start on `free`. See "Account tiers" below.

## URLs endpoints (`/api/v1/urls`)

Source: `src/routes/api/urls.go`

| Method  | Path                                      | Auth                                       | Description                                                                 |
| ------- | ----------------------------------------- | ------------------------------------------ | --------------------------------------------------------------------------- |
| `GET`   | `/urls`                                   | **JWT** (optional) + **X-API-Key** (optional) | Get all URLs. Admin can filter by `?userid=`. Returns 401 if neither auth.  |
| `GET`   | `/urls/groups`                            | **JWT** (required)                         | Get URL groups created by the authenticated user.                           |
| `POST`  | `/urls/groups`                            | **JWT** or **X-API-Key** (one required)    | Create a URL group; the caller becomes its owner. Admin may pass `creator_id` to create on behalf of a user (403 if a non-admin passes someone else's id). 403 unless the owner is on the `pro` tier. |
| `POST`  | `/urls/groups/{group}/shorten`            | **JWT** (required)                         | Create a random short URL inside a group the user owns. 403 unless user is `pro`. |
| `POST`  | `/urls/groups/{group}/shorten/{shortcode}`| **JWT** (required)                         | Create a specific short URL inside a group the user owns. 403 unless user is `pro`. |
| `GET`   | `/urls/groups/{group}/{shortcode}`        | None                                       | Get URL info (long URL + hit count) for a grouped short URL.               |
| `POST`  | `/urls`                                   | **JWT** (required)                         | Create a random short URL for the authenticated user.                       |
| `PUT`   | `/urls/{shortcode}`                       | **JWT** (required)                         | Create a short URL with a specific shortcode. 409 if exists, 403 if forbidden. |
| `GET`   | `/urls/{shortcode}`                       | None                                       | Get URL info (long URL + hit count). 404 if not found.                      |

Group names use the radix64 alphabet (max 10 chars) and may not start with `0`: a group's ID is its name decoded, so `0A` and `A` would be the same group, and `0` is the default group. Redirects rely on this to find a grouped URL with a single query.

## Stats endpoints (`/api/v1/stats`)

Source: `src/routes/api/stats.go`

| Method | Path                  | Auth                 | Description                                                         |
| ------ | --------------------- | -------------------- | ------------------------------------------------------------------- |
| `GET`  | `/stats`              | **JWT** (optional)   | Get redirect statistics for the authenticated user.                 |
| `GET`  | `/stats/{shortcode}`  | None                 | Get stats for a specific short URL (currently returns placeholder). |

## Redirect endpoints (Main app – `MAIN_SITE_HOST`)

Source: `src/routes/redirect/redirect.go`, `src/server/server.go`

| Method | Path                    | Auth | Description                                                         |
| ------ | ----------------------- | ---- | ------------------------------------------------------------------- |
| `GET`  | `/{group}/{shortcode}`  | None | Redirect to the long URL via group + shortcode. Logs event async.   |
| `GET`  | `/{shortcode}`          | None | Redirect to the long URL via shortcode. Logs event async.           |
| `GET`  | `/`                     | None | Redirect to admin host. Logs event async.                           |

## Static and documentation (Admin app)

Source: `src/server/server.go`

| Method | Path      | Auth | Description                                                  |
| ------ | --------- | ---- | ------------------------------------------------------------ |
| `GET`  | `/docs/*` | None | Swagger UI for OpenAPI documentation.                        |
| `GET`  | `/`       | None | Static files from `./public_html` (gzip, 1-hour cache).     |

## Account tiers

`models.User.Tier` is `free` (default), `trial` or `pro`. The tier is **not** in the JWT; it is read from the DB when checked, so tier changes apply immediately.

- Group creation and grouped short-URL creation require `pro` (`AccountTier.CanUseGroups()` in `src/db/models/user.go` is the single place to change this; `trial` currently gets no group access). Enforced in `UrlsController` (`ensureUserCanUseGroups`), returning 403 `URL groups require a pro account`.
- Reads (group listing, grouped URL info, redirects) are not gated, so a downgraded user's existing grouped links keep working.
- Ungrouped URL creation is available on every tier.

## X-API-Key summary

Only these endpoints require or accept the `X-API-Key` header:

- `POST /api/v1/users` – **required** (admin-only user registration)
- `PATCH /api/v1/users/{userid}/tier` – **required** (admin-only tier changes)
- `POST /api/v1/urls/groups` – **optional** (admin may create a group on behalf of any user via `creator_id`; regular users use their JWT)
- `GET  /api/v1/urls` – **optional** (admin access to query any user's URLs)
