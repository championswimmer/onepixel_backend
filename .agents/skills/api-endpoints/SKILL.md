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
| `POST`  | `/users`            | **X-API-Key** (required) | Register a new user (admin). Returns JWT token. 409 if email exists. |
| `POST`  | `/users/signup`     | None (rate-limited)      | Public self-signup (password >= 8 chars). Starts on `free`. Returns JWT token. 409 if email exists. |
| `POST`  | `/users/login`      | None                     | Login with email/password. Returns JWT token. 401 if invalid.      |
| `GET`   | `/users/me`         | **JWT** (required)       | Get the authenticated user's fresh account & billing state.        |
| `GET`   | `/users/{userid}`   | **JWT** (required)       | Get user info (owner or admin only; 403 otherwise).                |
| `PATCH` | `/users/{userid}`   | **JWT** (required)       | Update user password (owner only; 403 otherwise). Returns updated user and new JWT token. |
| `PATCH` | `/users/{userid}/tier` | **X-API-Key** (required) | Set account tier (`free`, `trial`, `pro`, `max`). 422 if invalid, 404 if user unknown. |

User responses include `tier`, `subscription_status`, `has_payment_method`, `has_billing_account`, `billing_risk_flag`, `trial_ends_at`, `current_period_end`, `cancel_at_period_end`, `can_create_urls`, `can_use_groups`, and `limits`. New/older users without a card start on `free` (`subscription_status: none`). See "Account tiers" below.

## Billing endpoints (`/api/v1/billing`)

Source: `src/routes/api/billing.go`

| Method | Path                         | Auth                 | Description                                                                 |
| ------ | ---------------------------- | -------------------- | --------------------------------------------------------------------------- |
| `GET`  | `/billing/plans`             | None                 | List public Pro ($10/yr) & Max ($40/yr) plan metadata and 30-day trial info. |
| `POST` | `/billing/checkout-session`  | **JWT** (required)   | Create a Stripe Managed Payments subscription Checkout Session (`pro_yearly` or `max_yearly`). 409 if active/trialing subscription already exists. |
| `POST` | `/billing/portal-session`    | **JWT** (required)   | Create a Stripe Customer Portal session for an existing billing customer. 400 if no Stripe customer on file. |
| `POST` | `/billing/webhook`           | **Stripe-Signature** | Verified, idempotent Stripe webhook receiver syncing subscriptions, trials, renewals, and risk flags. |

## URLs endpoints (`/api/v1/urls`)

Source: `src/routes/api/urls.go`

| Method  | Path                                      | Auth                                       | Description                                                                 |
| ------- | ----------------------------------------- | ------------------------------------------ | --------------------------------------------------------------------------- |
| `GET`   | `/urls`                                   | **JWT** (optional) + **X-API-Key** (optional) | Get all URLs. Admin can filter by `?userid=`. Returns 401 if neither auth.  |
| `GET`   | `/urls/groups`                            | **JWT** (required)                         | Get URL groups created by the authenticated user.                           |
| `POST`  | `/urls/groups`                            | **JWT** or **X-API-Key** (one required)    | Create a URL group; the caller becomes its owner. Admin may pass `creator_id` to create on behalf of a user (403 if a non-admin passes someone else's id). 402 if read-only, tier lacks groups, or group quota reached; 422 if group name is below tier minimum length. |
| `POST`  | `/urls/groups/{group}/shorten`            | **JWT** (required)                         | Create a random short URL inside a group the user owns. 402 if read-only/tier lacks groups/trial limit reached; 403 if not owner; 429 if rate limit exceeded. |
| `POST`  | `/urls/groups/{group}/shorten/{shortcode}`| **JWT** (required)                         | Create a specific short URL inside a group the user owns. 402 if read-only/tier lacks groups/trial limit reached; 403 if not owner; 429 if rate limit exceeded. |
| `GET`   | `/urls/groups/{group}/{shortcode}`        | None                                       | Get URL info (long URL + hit count) for a grouped short URL.               |
| `POST`  | `/urls`                                   | **JWT** (required)                         | Create a random short URL for the authenticated user. 402 if read-only (`free` / no card on file) or trial limit reached; 429 if rate limit exceeded. |
| `PUT`   | `/urls/{shortcode}`                       | **JWT** (required)                         | Create a short URL with a specific shortcode. 409 if exists, 402 if read-only or trial limit reached, 403 if forbidden, 429 if rate limit exceeded. |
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

`models.User.Tier` is `free` (default), `trial`, `pro`, or `max`. Tier and billing state are **not** in the JWT; they are read from the DB when checked, so changes apply immediately.

- **`free` (or no card on file / older accounts / suspended)**: Read-only. Users can read their info, URLs, groups, and stats, and existing redirects continue working, but creating URLs or groups returns `402 Payment Required`.
- **`trial`** (1-month / 30-day trial with card on file, or admin-comped): Up to **10 total links** (`402` above limit); **no URL group creation** (`402`).
- **`pro`** ($10/yr): Up to **20 links per 24h** (`429` above limit); **1 URL group max** (`402` above limit) with group name **>= 5 characters** (`422` if shorter).
- **`max`** ($40/yr): No daily/total link cap, **10 links per minute** safety rate limit (`429` above limit, contact support to change); **10 URL groups max** (`402` above limit) with group name **>= 3 characters** (`422` if 1–2 chars).
- Admin-granted tiers (`PATCH /api/v1/users/{userid}/tier`) mark `subscription_status = "comped"` when no Stripe subscription is attached so admin/contributor accounts can operate under that tier's quotas without a card on file.
- Reads (URL listing, group listing, grouped URL info, redirects) are never gated, so downgraded or read-only users' existing links keep working.

## X-API-Key summary

Only these endpoints require or accept the `X-API-Key` header:

- `POST /api/v1/users` – **required** (admin-only user registration)
- `PATCH /api/v1/users/{userid}/tier` – **required** (admin-only tier changes)
- `POST /api/v1/urls/groups` – **optional** (admin may create a group on behalf of any user via `creator_id`; regular users use their JWT)
- `GET  /api/v1/urls` – **optional** (admin access to query any user's URLs)
