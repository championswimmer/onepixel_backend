---
title: "02 - Stripe Signup & Subscription Billing (Replace LemonSqueezy & Razorpay)"
steps:
  - step: "Resolve open product, pricing, and tax decisions & provision Stripe sandbox catalog"
    done: false
  - step: "Remove LemonSqueezy and Razorpay from static landing page and update signup CTAs"
    done: false
  - step: "Extend User model, add webhook idempotency table, and prepare Postgres migration"
    done: true
  - step: "Add Stripe Go SDK (v87) billing service, config vars, and Go toolchain alignment"
    done: false
  - step: "Implement public signup, /users/me, Checkout Session, Customer Portal, and Webhook APIs"
    done: false
  - step: "Enforce paid-subscription gating & tier limits on URL/group creation while preserving reads and redirects"
    done: true
  - step: "Build Dashboard signup, paywall/billing, checkout success polling, and Account billing UI"
    done: false
  - step: "Add unit & E2E tests (mocked Stripe client + signed webhook payloads), regenerate Swagger, and run go-live checklist"
    done: false
---

# 02 - Stripe Signup & Subscription Billing (Replace LemonSqueezy & Razorpay)

Replace the manual LemonSqueezy and Razorpay payment links on `onepixel.link` with a self-serve Stripe Checkout subscription flow. Users will be able to sign up on their own, complete payment via Stripe-hosted Checkout, and automatically unlock URL shortening and group features via verified Stripe webhooks—while managing upgrades, payment methods, invoices, and cancellations through the Stripe Customer Portal.

## Background Research

### Current State in Repository

1. **Static landing page (`public_html/`)**
   - `public_html/index.html` (lines 78–110) displays two external checkout links:
     - LemonSqueezy (`https://onepixel.lemonsqueezy.com/buy/19afd36f-c293-4585-a46f-b224ab2bd5c4`) using `public_html/lemon.avif`
     - Razorpay (`https://rzp.io/l/1pxli_1y`) using `public_html/razorpay.png`
     - A legacy commented-out Stripe Payment Link (`https://buy.stripe.com/bIY7tIfvucSv94A6oo`)
   - `public_html/style.css` defines `.btn-lemonsqueezy`, `.btn-razorpay`, `.btn-stripe`, and corresponding CSS custom properties.
   - The page already notes: *"A subscription is required for both API and Dashboard"*.

2. **Backend API & Auth (`src/`)**
   - `POST /api/v1/users` is **admin-only** (`X-API-Key`). There is currently no public self-signup endpoint.
   - `GET /api/v1/users/:userid` currently returns a placeholder string (`"GetUserInfo"`).
   - `PATCH /api/v1/users/:userid` updates password by path param without checking `userID == jwtUser.ID` (security gap to close during implementation).
   - Commit `1756152` introduced `models.User.Tier` (`free`, `trial`, `pro`, default `free`), `AccountTier.CanUseGroups()` (`pro`-only), and admin-only `PATCH /api/v1/users/:userid/tier`.
   - Currently, ungrouped URL creation (`POST /api/v1/urls`, `PUT /api/v1/urls/:shortcode`) is allowed on `free`, while URL groups and grouped short URLs require `pro`.
   - `go.mod`, `Dockerfile`, `Dockerfile.arm64`, and `.github/workflows/build_test_release.yaml` currently target **Go 1.22**.

3. **Dashboard SPA (`dashboard/`)**
   - Hosted at `app.onepixel.link` (hash routing via `createWebHashHistory`).
   - Currently only has Login (`#/login`), Dashboard (`#/`), URLs (`#/urls`, `#/urls/new`, `#/urls/:shortcode`), Create Group (`#/groups/new`, currently router-gated to `meta: { admin: true }`), and Account (`#/account`).
   - `useAuth.ts` stores `{ id, email }` + `token` in `localStorage` and does not yet track `tier` or subscription status.

### Connected Stripe Account Audit (`acct_16kCxIFBrDKKi4z4`)

Read-only inspection via Stripe MCP against `arnav.tech (UK)` (`acct_16kCxIFBrDKKi4z4`, `livemode: true`):

- **Account profile**: Individual UK account (`country: GB`, `default_currency: gbp`), `charges_enabled: true`, `payouts_enabled: true`. Active payment method capabilities include cards, Link, Klarna, Revolut Pay, Afterpay/Clearpay, Bancontact, EPS, P24.
- **Products & Prices**:
  - Live `onepixel` products created on `acct_16kCxIFBrDKKi4z4`:
    - **`onepixel Pro`**: Product `prod_Vl1FIRZnKJUJUe` | Default Price `price_1UjVCyFBrDKKi4z4NU9hhPEn` (`$10.00/year` USD, `unit_amount: 1000`, `recurring.interval: year`, `tax_code: txcd_10103000`, `tax_behavior: exclusive`, `metadata: { app: "onepixel", tier: "pro" }`)
    - **`onepixel Max`**: Product `prod_Vl1FfiaZCn48q3` | Default Price `price_1UjVCzFBrDKKi4z438MYNY7Z` (`$40.00/year` USD, `unit_amount: 4000`, `recurring.interval: year`, `tax_code: txcd_10103000`, `tax_behavior: exclusive`, `metadata: { app: "onepixel", tier: "max" }`)
  - Legacy Substack-tagged products (`prod_UKOlGwFilE3zvP` and `prod_UKOlqvBXRW5RGl`, `metadata.substack = "yes"`) remain untouched and unrelated to `onepixel`.
- **Stripe Managed Payments**: Must be activated once in the Stripe Dashboard at `https://dashboard.stripe.com/settings/managed-payments` before creating live Managed Payments Checkout Sessions (the direct UK/`GB` account is eligible, and `txcd_10103000` is an eligible digital SaaS product tax code).
- **Webhook Endpoints**: None configured (`[]`).
- **Billing Portal Configurations**: None configured (`[]`).
- **Stripe Tax Settings**: `status: "active"`, head office set (`Brent, GB, HA9 0FU`), default `tax_behavior: "exclusive"`, default preset `tax_code: "txcd_10103000"` (*Software as a Service (SaaS) - Personal Use*).
- **Stripe Tax Registrations**: **None (`[]`)**. Threshold monitoring has `computed_at: null`, `locations: []`.

### Stripe Implementation Planner Result

Finalized Stripe Implementation Planner guide (`iguide_61VssVn3EYVJD94bN41FBrDKKi4z4`, status: `accepted`):

- **Integration path**: **Stripe-hosted Checkout with Managed Payments** (`mode: "subscription"`, `ui_mode: "hosted_page"`, `managed_payments: { enabled: true }`, `integration_shape`: `integration_identifier: "hosted_web_0001"` / custom identifier with 8-letter random suffix on API `2026-03-25.dahlia+`).
- **Pricing model**: **Flat-rate recurring subscription** across two separate tier Products (`onepixel Pro` at `$10/year` USD and `onepixel Max` at `$40/year` USD).
- **Billing model**: **1-Month Free Trial (`30` days) with Card on File** (`subscription_data: { trial_period_days: 30 }`, `payment_method_collection: "always"`), auto-converting to paid (`pro` or `max`) at trial end via webhooks. Older or canceled accounts without a card on file remain `free` (read-only).
- **Lifecycle management**: **Stripe Customer Portal** + Link order management (`app.link.com`) (upgrades/downgrades, payment method updates, invoices, cancel at period end).
- **Revenue recovery**: **Smart Retries + Automated Failed Payment Emails + Automatic Card Updates** (configured in Stripe Dashboard, zero custom retry loops).
- **Global conversion**: **Dynamic Payment Methods** (never pass `payment_method_types`), **Link**, and **Adaptive Pricing** (enabled automatically with Managed Payments).
- **Tax & Merchant-of-Record compliance**: **Stripe Managed Payments** (3.5% add-on fee) handles indirect tax calculation, collection, filing, and remittance (sales tax, VAT, GST) in 80+ countries, plus fraud prevention (Radar), dispute management, and transaction-level support—leaving only income tax for the merchant (with Stripe Tax threshold monitoring at no extra calculation fee for the small set of countries outside Managed Payments tax coverage).

---

## Architecture & User Flows

### End-to-End Signup & Payment Flow

Why we create the user record first (in an unpaid `free` / `none` state) and then redirect to Stripe Checkout:
1. Users choose their own password at signup (passwords must never pass through Stripe metadata).
2. Abandoned checkouts are recoverable: returning users can sign in, land on a billing paywall, and resume Stripe Checkout without hitting a `409 Conflict` dead-end.
3. Every Checkout Session binds to a first-class Stripe `Customer` (`cus_...`) stored on `users.stripe_customer_id`, so asynchronous webhooks resolve via Stripe's object graph rather than relying solely on metadata.

```mermaid
sequenceDiagram
    actor User
    participant Site as Landing Page (onepixel.link)
    participant Dash as Dashboard SPA (app.onepixel.link)
    participant API as Go Backend (onepixel.link/api/v1)
    participant Stripe as Stripe API / Hosted Checkout

    User->>Site: Click "Sign up with Stripe"
    Site->>Dash: Navigate to https://app.onepixel.link/#/signup
    User->>Dash: Submit email + password (+ billing cadence)
    Dash->>API: POST /api/v1/users/signup
    API-->>Dash: 201 Created (UserResponse tier="free", JWT)
    Dash->>API: POST /api/v1/billing/checkout-session { price_key } (Bearer JWT)
    API->>Stripe: Create Customer (if missing) + Checkout Session (mode=subscription, managed_payments=true)
    Stripe-->>API: session.url, session.id
    API-->>Dash: 200 OK { url, session_id }
    Dash->>Stripe: Redirect browser to Stripe-hosted Checkout
    User->>Stripe: Complete payment
    par Redirect back to app
        Stripe->>Dash: Redirect to #/billing/success?session_id={CHECKOUT_SESSION_ID}
        Dash->>API: Poll GET /api/v1/users/me (Bearer JWT)
    and Async webhook fulfillment (source of truth)
        Stripe->>API: POST /api/v1/billing/webhook (checkout.session.completed / customer.subscription.created)
        API->>API: Verify Stripe-Signature + idempotency check
        API->>API: Map Price/Product ID -> Update User: tier="pro"|"max", subscription_status="active", stripe_subscription_id
        API-->>Stripe: 200 OK
    end
    API-->>Dash: UserResponse { tier: "pro"|"max", subscription_status: "active" }
    Dash->>User: Redirect to #/ Dashboard (URL creation unlocked)
```

### Access Gating Rules & Tier Quotas ("Pay / Card on File to Get to Work")

- **Account tiers (`models.AccountTier`)**: `free` (default), `trial`, `pro` (`$10/year`), `max` (`$40/year`).

| Tier | Payment / Card State | Link Creation Limit | Group Creation Limit | Group Name Min Length |
| --- | --- | --- | --- | --- |
| `free` | No card on file / older / canceled accounts | Read-only (blocked, `402`) | Read-only (blocked, `402`) | — |
| `trial` | 1-month (`30`-day) trial with card on file | **10 total links max** (`402`) | No group creation (`402`) | — |
| `pro` | `$10/year` USD | **20 links per 24h** (`429`) | **1 group max** (`402`) | **>= 5 chars** (`422`) |
| `max` | `$40/year` USD | No daily/total cap; **safety limit 10 links/min** ("contact support to change", `429`) | **10 groups max** (`402`) | **>= 3 chars** (no 1- or 2-char groups, `422`) |

- **Single source of truth** on `models.User` (always read fresh from DB, never cached inside JWT):
  - `User.HasActiveBillingAccess() bool`: returns `false` if `Tier == TierFree` or `BillingRiskFlag == "suspended"`. Admin-comped accounts (`SubscriptionStatus == "comped"`) return `true`. Otherwise requires `HasPaymentMethod == true` AND `SubscriptionStatus` in `{trialing, active, past_due}` (and `TrialEndsAt` not expired when `trialing`).
  - `User.CanCreateUrls() bool`: returns `u.HasActiveBillingAccess() && u.Tier.Limits().CanCreateUrls`.
    - Newly signed-up unpaid users and **older accounts without a card on file** default to `Tier = TierFree`, `SubscriptionStatus = "none"`, `HasPaymentMethod = false` -> **`CanCreateUrls() == false`** (read-only).
    - Admin-provisioned / contributor accounts promoted via `PATCH /api/v1/users/:userid/tier` (with no Stripe subscription attached) receive `SubscriptionStatus = "comped"` and are subject to that tier's link/group quotas.
  - `User.CanUseGroups() bool`: returns `u.HasActiveBillingAccess() && u.Tier.CanUseGroups()` (`TierPro` and `TierMax`).
- **Gated write endpoints** (implemented in `UrlsController`):
  - `POST /api/v1/urls`
  - `PUT /api/v1/urls/:shortcode`
  - `POST /api/v1/urls/groups`
  - `POST /api/v1/urls/groups/:group/shorten`
  - `POST /api/v1/urls/groups/:group/shorten/:shortcode`
- **Never gated (always allowed — including for older / read-only accounts)**:
  - Public redirects (`GET /{shortcode}`, `GET /{group}/{shortcode}`, `GET /`) — existing short links keep resolving even if a user cancels or has no card on file.
  - Public URL info (`GET /api/v1/urls/:shortcode`, `GET /api/v1/urls/groups/:group/:shortcode`).
  - Authenticated reads & account/billing management (`GET /api/v1/users/me`, `GET /api/v1/users/:userid`, `PATCH /api/v1/users/:userid`, `GET /api/v1/urls`, `GET /api/v1/urls/groups`, `GET /api/v1/stats`, `POST /api/v1/billing/checkout-session`, `POST /api/v1/billing/portal-session`).

---

## Detailed Implementation Plan

### 1. Stripe Setup, Environments & Security

- **Environments (Sandboxes first)**:
  - Create dedicated Stripe **sandboxes** (not legacy shared test mode): one for local development and one for staging/CI.
  - Live mode (`acct_16kCxIFBrDKKi4z4`) is only configured once sandbox E2E tests pass.
- **API Version & SDK**:
  - Pin latest Stripe API version **`2026-11-18.endive`** and Go SDK **`github.com/stripe/stripe-go/v87` (`v87.2.0`)**.
  - Always instantiate `sc := stripe.NewClient(config.StripeApiKey)` (never use deprecated global `stripe.Key = ...`).
  - Check `stripe-go/v87` minimum Go version when adding the dependency; bump `go.mod`, `Dockerfile`, `Dockerfile.arm64`, and `.github/workflows/build_test_release.yaml` from Go 1.22 if required (e.g., Go 1.23+).
- **Restricted API Keys (RAKs)**:
  - Use a least-privilege **Restricted API Key** (`rk_test_...` / `rk_live_...`), never a full secret key (`sk_...`), with only:
    - Customers: Write
    - Checkout Sessions: Write
    - Billing Portal Sessions: Write
    - Subscriptions: Read
    - Invoices: Read
    - Charges: Read (for resolving risk webhook events via object graph)
  - Store `STRIPE_API_KEY` and `STRIPE_WEBHOOK_SECRET` in Railway environment secrets (never commit keys to `*.env` or source code).
  - Add a pre-commit hook / secret-scan check rejecting `[sr]k_(live|test)_` and `whsec_` in tracked files.
- **Product Catalog** (live catalog created on `acct_16kCxIFBrDKKi4z4`; replicate matching products/prices in the dev sandbox):
  - **`onepixel Pro`**: Live Product `prod_Vl1FIRZnKJUJUe` | Price `price_1UjVCyFBrDKKi4z4NU9hhPEn` (`$10/year` USD, `unit_amount: 1000`, `tax_code: txcd_10103000`, `tax_behavior: exclusive`, `metadata: { app: "onepixel", tier: "pro" }`).
  - **`onepixel Max`**: Live Product `prod_Vl1FfiaZCn48q3` | Price `price_1UjVCzFBrDKKi4z438MYNY7Z` (`$40/year` USD, `unit_amount: 4000`, `tax_code: txcd_10103000`, `tax_behavior: exclusive`, `metadata: { app: "onepixel", tier: "max" }`).
  - Each tier uses a **separate Product** so Checkout Sessions and invoices clearly display the tier name (`onepixel Pro` vs `onepixel Max`).
- **Dashboard Settings**:
  - **Activate Managed Payments** at `https://dashboard.stripe.com/settings/managed-payments` (required before creating Managed Payments Checkout Sessions; note only **new** subscriptions purchased through a Managed Payments Checkout Session use Managed Payments).
  - Enable **Dynamic Payment Methods** + **Link** + **Adaptive Pricing** in Payment Method Settings (Link & Adaptive Pricing are enabled automatically on Managed Payments sessions).
  - Configure **Customer Portal**: enable `invoice_history`, `payment_method_update`, `subscription_cancel` (at period end), and `subscription_update` (allowing customers to upgrade/downgrade between `onepixel Pro` and `onepixel Max`). Note that customers also receive Link (`app.link.com`) receipt/order management links under Managed Payments.
  - Configure **Billing > Revenue Recovery**: enable **Smart Retries**, **Automated failed payment emails**, and **Automatic card updates**; set final retry exhaustion behavior to cancel or mark unpaid.
  - Note on **Fraud & Disputes**: Under Managed Payments, Stripe manages fraud prevention (Radar) and disputes on your behalf; keep webhook handling for `charge.dispute.created`, `charge.refunded`, and `radar.early_fraud_warning.created` so local account state stays reconciled.
  - Configure **Webhook Endpoint** (`https://onepixel.link/api/v1/billing/webhook`) subscribing **only** to the handled events listed in Section 5.
  - Recommend passkeys / authenticator-app 2FA on the Stripe Dashboard account (avoid SMS 2FA) and IP access policies on production RAKs.

### 2. Static Landing Page (`public_html/`)

- **`public_html/index.html`**:
  - Remove the LemonSqueezy button, Razorpay button, the *"Razorpay recommended for Indian users..."* copy, and the commented-out `buy.stripe.com` Payment Link block (lines 78–110).
  - Replace the "Subscribe Now" column with a clean signup/pricing CTA card:
    - Primary button (`.btn-stripe`): **"Sign up & Subscribe"** linking to `https://app.onepixel.link/#/signup` (with Stripe badge/icon).
    - Secondary text/link: *"Already subscribed? [Sign in to Dashboard](https://app.onepixel.link/#/login)"*.
    - Keep the existing note that a subscription is required for both API and Dashboard, and keep the contributor note (*"Contributors get a free subscription"* — fulfilled via Stripe promotion codes or admin tier override).
- **`public_html/style.css`**:
  - Remove `--color-razorpay*`, `--color-lemonsqueezy*`, `.btn-razorpay`, and `.btn-lemonsqueezy`. Keep `.btn-stripe` and `--color-stripe*`.
- **Delete assets**:
  - Remove `public_html/lemon.avif` and `public_html/razorpay.png`.
- **Security headers**:
  - Add `Content-Security-Policy` middleware in `src/server/server.go` (covering existing Bootstrap CDN, Google Tag Manager, PostHog, and `https://*.stripe.com` / `https://*.link.com` if Stripe.js is loaded).

### 3. Data Model & Database Migrations

- **`src/db/models/user.go`** *(implemented)*:
  - Extended `models.AccountTier` with `TierMax AccountTier = "max"` and `TierLimits` (`Limits()` helper encoding trial/pro/max link and group quotas + min group lengths).
  - Added `SubscriptionStatus` (`none`, `incomplete`, `trialing`, `active`, `past_due`, `canceled`, `unpaid`, `paused`, `comped`) and `BillingRiskFlag` (`none`, `disputed`, `fraud_warning`, `suspended`).
  - Extended `models.User` with billing columns (`StripeCustomerID`, `StripeSubscriptionID`, `SubscriptionStatus`, `HasPaymentMethod`, `TrialEndsAt`, `CurrentPeriodEnd`, `CancelAtPeriodEnd`, `BillingRiskFlag`) — all with safe defaults so existing rows migrate cleanly via GORM `AutoMigrate` as read-only (`free` / `none` / `has_payment_method = false`).
  - Implemented `User.HasActiveBillingAccess()`, `User.CanCreateUrls()`, and `User.CanUseGroups()`.
- **`src/db/models/stripe_webhook_event.go`** *(implemented)*:
  - Idempotency & audit log table `stripe_webhook_events` (`ID`, unique `EventID`, `EventType`, `ProcessedAt`).
- **`src/db/init.go`** *(implemented)*:
  - Added `AutoMigrate(&models.StripeWebhookEvent{})` in `GetAppDB()`.
  - Added `idx_users_stripe_customer_id`, `idx_users_stripe_subscription_id` (partial unique indexes `WHERE ... IS NOT NULL`), `idx_urls_creator_created_at`, and `idx_url_groups_creator_id` in `ensureAppIndexes`.
- **Legacy / older account migration behavior**:
  - By default on deploy, GORM `AutoMigrate` leaves older accounts without a card on file at `tier = 'free'`, `subscription_status = 'none'`, `has_payment_method = false` (**read-only**: they can read their info/URLs/stats and existing links still redirect, but cannot create/edit URLs or groups until they add a card via Stripe Checkout).
  - If any specific contributor or grandfathered paying accounts should stay active without a Stripe subscription, promote them individually via `PATCH /api/v1/users/:userid/tier` (which sets `subscription_status = 'comped'`).

### 4. Configuration (`src/config/`)

Non-secret Stripe catalog metadata (`StripePayments`, `StripePlanConfig`, and `TierForPriceID`) is staged in `src/config/payments.go` with env-var overrides (`STRIPE_PRODUCT_ID_PRO`, `STRIPE_PRICE_ID_PRO_YEARLY`, `STRIPE_PRODUCT_ID_MAX`, `STRIPE_PRICE_ID_MAX_YEARLY`, `STRIPE_MANAGED_PAYMENTS`) for sandbox/dev environments.

Add the remaining runtime defaults in `onepixel.local.env` / `onepixel.test.env` / `onepixel.production.env` and parse in `src/config/vars.go`:
- `STRIPE_API_KEY` (empty in repo env files; set via Railway secrets / local shell)
- `STRIPE_WEBHOOK_SECRET` (empty in repo env files; set via Railway secrets / `stripe listen` output locally)
- `STRIPE_PRODUCT_ID_PRO` / `STRIPE_PRICE_ID_PRO_YEARLY` (defaults in `src/config/payments.go` to `prod_Vl1FIRZnKJUJUe` / `price_1UjVCyFBrDKKi4z4NU9hhPEn`; override with sandbox IDs in local/test)
- `STRIPE_PRODUCT_ID_MAX` / `STRIPE_PRICE_ID_MAX_YEARLY` (defaults in `src/config/payments.go` to `prod_Vl1FfiaZCn48q3` / `price_1UjVCzFBrDKKi4z438MYNY7Z`; override with sandbox IDs in local/test)
- `STRIPE_MANAGED_PAYMENTS` (`bool`, defaults to `true` in `src/config/payments.go`; configurable per env for sandbox testing)
- `STRIPE_PORTAL_CONFIG_ID` (optional; falls back to account default portal config)
- `STRIPE_AUTOMATIC_TAX` (`bool`, default `false` — Managed Payments handles indirect tax on covered countries; keep `false` unless fallback Stripe Tax calculation is intentionally enabled)
- `STRIPE_TAX_ID_COLLECTION` (`bool`, default `false`)
- `DASHBOARD_URL` (e.g., `http://localhost:5173` locally, `https://app.onepixel.link` in production — used for Checkout `success_url` / `cancel_url` and Portal `return_url`)

Also verify `ALLOWED_ORIGINS` in `onepixel.production.env` (`https://*.onepixel.link` — confirm Fiber CORS matches `https://app.onepixel.link` properly; Fiber v2 `AllowOrigins` with wildcards may require explicit `https://app.onepixel.link, https://onepixel.link`!).

### 5. Backend API Endpoints & Stripe Integration (`src/`)

Follow the repository layering convention: `route handler -> parsers -> validators -> controller -> DTO response` and `dtos.CreateErrorResponse` for all error responses.

#### Stripe Service Abstraction (`src/services/billing/stripe_client.go`)
- Define a small `StripeService` interface wrapping:
  - `CreateCustomer(ctx, email, userID) (customerID string, err error)`
  - `CreateCheckoutSession(ctx, params) (url, sessionID string, err error)`
  - `CreatePortalSession(ctx, customerID, returnURL) (url string, err error)`
  - `GetSubscription(ctx, subscriptionID) (*stripe.Subscription, error)`
  - `GetInvoice(ctx, invoiceID) (*stripe.Invoice, error)`
  - `GetCharge(ctx, chargeID) (*stripe.Charge, error)`
  - `ConstructWebhookEvent(payload []byte, sigHeader string) (stripe.Event, error)`
- Production implementation uses `stripe.NewClient(config.StripeApiKey)` (`github.com/stripe/stripe-go/v87`).
- Checkout Session creation rules:
  - `Mode: "subscription"`
  - `UIMode: "hosted_page"`
  - `ManagedPayments: { Enabled: config.StripeManagedPayments }` (requires API version `2025-03-31.basil` or later; `stripe-go/v87` defaults to `2026-11-18.endive`)
  - `PaymentMethodCollection: "always"` (requires card on file for the 1-month trial)
  - `SubscriptionData: { TrialPeriodDays: config.StripePayments.TrialPeriodDays }` (`30` days; configurable per plan/promotion)
  - `IntegrationIdentifier`: set per planner `integration_shape` (`hosted_web_0001` or `onepixel_signup_<8random>` per API `2026-03-25.dahlia+`)
  - **Omit `PaymentMethodTypes` completely** (dynamic payment methods)
  - `Customer: user.StripeCustomerID`, `ClientReferenceID: strconv.FormatUint(user.ID, 10)`
  - `AllowPromotionCodes: true`
  - `CustomerUpdate: { Address: "auto" }` (keeps customer billing address fresh)
  - `TaxIDCollection: { Enabled: config.StripeTaxIDCollection }` (optional B2B)
  - `SuccessURL: fmt.Sprintf("%s/#/billing/success?session_id={CHECKOUT_SESSION_ID}", config.DashboardURL)`
  - `CancelURL: fmt.Sprintf("%s/#/billing?canceled=true", config.DashboardURL)`
- Tests inject a fake/mock `StripeService` (no outbound network calls during `make test`).

#### User Endpoints (`src/routes/api/users.go`, `src/controllers/users.go`)
| Method | Path | Auth | Behavior |
| --- | --- | --- | --- |
| `POST` | `/api/v1/users/signup` | None (rate-limited) | Public self-signup. Validates email format + password (min 8 chars). Creates user with `Tier = free`, `SubscriptionStatus = none`. Returns `201` with `UserResponse` + JWT. `409` if email exists. |
| `GET` | `/api/v1/users/me` | JWT (required) | Fetches fresh user from DB (including `tier`, `subscription_status`, `current_period_end`, `cancel_at_period_end`, `can_create_urls`, `can_use_groups`, `has_billing_account`). |
| `GET` | `/api/v1/users/:userid` | JWT (required) | Replace placeholder `"GetUserInfo"`. Enforce `:userid == jwtUser.ID` (or admin), return `UserResponse` without token. |
| `PATCH` | `/api/v1/users/:userid` | JWT (required) | Add ownership check (`:userid == jwtUser.ID`) so users cannot change another user's password. |
| `POST` | `/api/v1/users` | X-API-Key (existing) | Keep admin provisioning endpoint unchanged for manual/contributor accounts. |
| `PATCH` | `/api/v1/users/:userid/tier` | X-API-Key (existing) | Keep admin tier override; optionally allow setting `comped` status when admin promotes a user to `pro`. |

Extend `dtos.UserResponse` *(implemented in `src/dtos/user_dtos.go`)*:
- `tier` (`free`, `trial`, `pro`, `max`)
- `subscription_status`
- `has_payment_method` (`bool`)
- `trial_ends_at` (`*time.Time`, `omitempty`)
- `current_period_end` (`*time.Time`, `omitempty`)
- `cancel_at_period_end` (`bool`)
- `can_create_urls` (`bool`)
- `can_use_groups` (`bool`)
- *(Later in Step 5)* `has_billing_account` (`bool`)

#### Billing & Webhook Endpoints (`src/routes/api/billing.go`, `src/controllers/billing.go`)
| Method | Path | Auth | Behavior |
| --- | --- | --- | --- |
| `GET` | `/api/v1/billing/plans` | None | Returns configured plan options (`pro_yearly` $10/yr, `max_yearly` $40/yr — key, interval, tier, display label) without exposing internal secrets; frontend sends `price_key` (`pro_yearly` / `max_yearly`) instead of raw Stripe Price IDs. |
| `POST` | `/api/v1/billing/checkout-session` | JWT (required) | Validates `price_key` (`pro_yearly` or `max_yearly`) against server allowlist. Rejects (`409`) if user already has an `active` or `trialing` subscription (they should upgrade/downgrade via Customer Portal). Lazily creates Stripe Customer if `StripeCustomerID == nil`. Creates Managed Payments Checkout Session and returns `{ url, session_id }`. |
| `POST` | `/api/v1/billing/portal-session` | JWT (required) | Requires existing `StripeCustomerID` (`400` if none). Creates Billing Portal session returning to `${DASHBOARD_URL}/#/account` and returns `{ url }`. |
| `POST` | `/api/v1/billing/webhook` | Stripe-Signature | Reads raw body (max 64KB), verifies signature via `ConstructEvent` (`400` on failure). Deduplicates via `stripe_webhook_events`. Processes lifecycle & risk events idempotently. Returns `200 OK`. |

#### Webhook Event Handling Matrix (`src/controllers/billing.go`)
Always resolve Stripe events through Stripe's **object graph** (`customer` -> `users.stripe_customer_id`, `subscription` -> `users.stripe_subscription_id`); use `client_reference_id` / metadata only as fallback on initial Checkout completion.

| Event | Resolution Path | State Transition / Action |
| --- | --- | --- |
| `checkout.session.completed` | `session.Customer.ID` (fallback `session.ClientReferenceID`) | Only fulfill when `session.Mode == "subscription"` and `session.PaymentStatus != "unpaid"`. Persist `StripeCustomerID` & `StripeSubscriptionID`; fetch fresh Subscription from Stripe and map its Price/Product ID (`STRIPE_PRICE_ID_PRO_YEARLY` -> `TierPro`, `STRIPE_PRICE_ID_MAX_YEARLY` -> `TierMax`) and `HasPaymentMethod = (sub.DefaultPaymentMethod != nil)` to sync `Tier`, `SubscriptionStatus`, `TrialEndsAt`, `CurrentPeriodEnd`, `CancelAtPeriodEnd`. |
| `checkout.session.async_payment_succeeded` | `session.Customer.ID` / `session.Subscription.ID` | Fulfill delayed-notification payment methods (e.g., bank debits): fetch Subscription, resolve `TierPro` vs `TierMax` from Price/Product ID, set `HasPaymentMethod = true`, and activate. |
| `checkout.session.async_payment_failed` | `session.Customer.ID` | Keep `TierFree`, set `SubscriptionStatus = "incomplete"`, `HasPaymentMethod = false`, log + emit PostHog event. |
| `customer.subscription.created` / `customer.subscription.updated` | `subscription.Customer.ID` / `subscription.ID` | Sync `StripeSubscriptionID`, `SubscriptionStatus`, `HasPaymentMethod`, `TrialEndsAt`, `CurrentPeriodEnd`, `CancelAtPeriodEnd`. Resolve target paid tier from `subscription.Items.Data[0].Price.ID` (`TierPro` vs `TierMax`, supporting portal upgrades/downgrades). Map status: `trialing` -> **`TierTrial`** (10 total links, no groups, requires `HasPaymentMethod = true`); `active` -> resolved paid tier (`pro`/`max`); `past_due` -> keep paid tier during Smart Retries grace period (or revoke per policy); `canceled`/`unpaid`/`incomplete_expired`/`paused` -> `TierFree` & `HasPaymentMethod = false`. |
| `customer.subscription.deleted` | `subscription.Customer.ID` / `subscription.ID` | Set `Tier = TierFree`, `SubscriptionStatus = "canceled"`, `HasPaymentMethod = false`, `CancelAtPeriodEnd = false`. Account becomes read-only while existing redirects remain active. |
| `invoice.paid` | `invoice.Customer.ID` / `invoice.Parent.SubscriptionDetails.Subscription` | Confirm renewal succeeded; fetch/resolve Subscription tier (`pro`/`max`), set `SubscriptionStatus = "active"`, update `CurrentPeriodEnd`. |
| `invoice.payment_failed` | `invoice.Customer.ID` / subscription | Set `SubscriptionStatus = "past_due"`, log + emit PostHog event. Stripe Smart Retries + automated emails handle recovery; Dashboard shows warning banner with Customer Portal link. |
| `charge.dispute.created` | `dispute.Charge` -> Charge -> Invoice -> Subscription -> User | Set `BillingRiskFlag = "disputed"` (and optionally suspend creation rights), log high-severity alert + PostHog event for immediate operator review/evidence response. |
| `charge.refunded` | `charge.ID` -> Invoice -> Subscription -> User | Log refund reconciliation; if full refund on subscription invoice, alert operator / downgrade if subscription is no longer active. |
| `radar.early_fraud_warning.created` | `efw.Charge` -> Charge -> Invoice -> Subscription -> User | Set `BillingRiskFlag = "fraud_warning"`, alert operator immediately so fraudulent charge can be refunded before escalating to a dispute. |
| `customer.updated` (optional) | `customer.ID` -> User | Log billing metadata change only; **do not** automatically overwrite `User.Email` (prevents unauthorized login-email changes). |

#### URL Creation & Tier Limit Gating (`src/controllers/urls.go`) *(implemented)*
- `ensureCanCreateUrl(userID uint64)` enforces:
  - `user.CanCreateUrls()` -> otherwise `402` `AccountReadOnlyError` (blocks `free`, unpaid, no-card-on-file, expired-trial, and `suspended` accounts).
  - `trial` -> `402` `TrialLinkLimitError` after 10 total URLs (`Unscoped` count).
  - `pro` -> `429` `ProDailyLinkLimitError` after 20 URLs in rolling 24h window.
  - `max` -> `429` `MaxMinuteLinkLimitError` after 10 URLs in rolling 1m safety window ("contact support to change").
- `ensureCanCreateGroup(groupName, userID)` enforces:
  - `user.HasActiveBillingAccess()` -> otherwise `402` `AccountReadOnlyError`.
  - `limits.MaxGroups > 0` -> otherwise `402` `UrlGroupTierError` (`trial` cannot create groups).
  - `len(groupName) >= limits.MinGroupNameLength` -> otherwise `422` (`pro`: >= 5 chars; `max`: >= 3 chars).
  - Existing user group count < `limits.MaxGroups` -> otherwise `402` `UrlGroupLimitError` (`pro`: 1 group; `max`: 10 groups).
- `ensureUrlGroupOwnership(urlGroupID, userID)` verifies `HasActiveBillingAccess()`, `CanUseGroups()`, and group ownership before creating grouped URLs.
- Fixed `createRandomUrl` in `src/routes/api/urls.go` to use `sendUrlControllerError(ctx, createErr)`.

### 6. Dashboard Frontend (`dashboard/`)

- **Types & API clients**:
  - `dashboard/src/types/index.ts`: extend `UserResponse` with `tier`, `subscription_status`, `current_period_end`, `cancel_at_period_end`, `can_create_urls`, `can_use_groups`, `has_billing_account`; add `SignupRequest`, `PlanOption`, `CheckoutSessionResponse`, `PortalSessionResponse`.
  - `dashboard/src/api/users.ts`: add `signupUser(data)` (`POST /users/signup`) and `getMe()` (`GET /users/me`).
  - `dashboard/src/api/billing.ts` (new): `getPlans()`, `createCheckoutSession(priceKey)`, `createPortalSession()`.
  - `dashboard/src/composables/useAuth.ts`: store full user profile, add `signup(...)` and `refreshUser()` (invoked on app startup in `App.vue` when token exists so webhook-driven tier updates appear immediately).
- **Views & Routes (`dashboard/src/router/index.ts`)**:
  - **`#/signup` (`SignupView.vue`, public)**: Email + password + confirm password + plan selector (**Pro — $10/year** vs **Max — $40/year**) -> calls `signup()`, then `createCheckoutSession(priceKey)` (`pro_yearly` / `max_yearly`), and redirects `window.location.href = res.url`.
  - **`#/login` (`LoginView.vue`, public)**: Add *"Need an account? Sign up"* link to `#/signup`.
  - **`#/billing` (`BillingView.vue`, authenticated)**: Paywall / plan selection page for `free` / `canceled` users displaying **Pro ($10/year)** and **Max ($40/year)** cards with **"Subscribe with Stripe"** button, plus clear messaging if returning from `?canceled=true`.
  - **`#/billing/success` (`BillingSuccessView.vue`, authenticated)**: Shown after Stripe redirects back. Polls `refreshUser()` every 1.5s (up to ~20s) until `can_create_urls` becomes `true`, then navigates to `#/`; shows a helpful fallback message if webhook delivery is delayed.
  - **`#/account` (`AccountView.vue`)**: Add **"Subscription & Billing"** card showing tier badge, status, renewal/cancel date, **"Manage Subscription"** button (opens Stripe Customer Portal), or **"Subscribe / Reactivate"** button if inactive.
  - **Global banners (`NavBar.vue` / `App.vue`)**:
    - If `subscription_status === 'past_due'`: yellow warning banner with **"Update payment method"** button (opens Customer Portal).
    - If `!can_create_urls`: info banner linking to `#/billing` (*"Complete your Stripe subscription to create short URLs"*).
  - **Align `CreateGroupView` routing**: Update `#/groups/new` route guard in `dashboard/src/router/index.ts` and nav link in `NavBar.vue` so `pro` users (not just admin-key holders) can access group creation, matching backend PR #79/#80.

### 7. Testing & Verification Strategy

- **Unit tests**:
  - `src/controllers/billing_test.go`: Checkout Session creation (new customer vs existing customer, duplicate active sub rejection, invalid price key rejection), Portal Session creation, Webhook event state machine (`checkout.session.completed` paid vs unpaid, `async_payment_succeeded/failed`, `subscription.updated/deleted`, `invoice.paid/payment_failed`, risk events `dispute`/`refund`/`early_fraud_warning`, duplicate `evt_` idempotency).
  - `src/controllers/urls_test.go`: Verify `free` user is blocked from creating both ungrouped and grouped URLs; `pro` / `trial` user succeeds; existing URLs still resolve after downgrade to `free`.
  - `src/server/validators/dto_user_validators_test.go`: Signup email/password validation rules.
- **E2E tests**:
  - Update `tests/test_utils.go`: `TestUtil_CreateUser` (or a new `TestUtil_CreatePaidUser`) sets `pro` tier for existing URL-creation E2E tests while keeping dedicated tests for unpaid `free` users.
  - `tests/e2e/billing_test.go` (new): Full flow using injected fake `StripeService` and cryptographically signed test webhook payloads (`Stripe-Signature` header):
    - Public signup -> `tier: "free"` -> `POST /api/v1/urls` blocked (`402`)
    - Create checkout session -> returns redirect URL
    - Deliver signed `checkout.session.completed` webhook -> `GET /api/v1/users/me` returns `tier: "pro"`, `POST /api/v1/urls` and `POST /api/v1/urls/groups` now return `201`
    - Deliver invalid webhook signature -> `400`
    - Replay same `evt_id` -> `200`, no duplicate mutation
    - Deliver `customer.subscription.deleted` -> `tier: "free"`, new URL creation blocked, previously created short URL still redirects `301`/`302`
    - Deliver `charge.dispute.created` -> flags user risk status
- **Manual Sandbox Integration Testing**:
  - Run `stripe listen --forward-to http://127.0.0.1:3000/api/v1/billing/webhook` against a dedicated Stripe sandbox.
  - Test full browser signup -> Stripe Checkout (test card `4242...`) -> redirect to `#/billing/success` -> create short URL -> open Customer Portal -> cancel subscription -> verify webhook downgrade.
  - Test failed payment (`stripe trigger invoice.payment_failed`) and dispute/EFV handling.
- **Build & Docs Verification**:
  - `make test` (unit + E2E)
  - `make docs` (regenerate Swagger docs for new user & billing routes)
  - `make build`
  - `cd dashboard && npm run build`
  - Update `.agents/skills/api-endpoints/SKILL.md` with new endpoints and gating rules.

---

## Stripe Managed Payments & Tax Note

- **Chosen Merchant-of-Record model**: Using **Stripe Managed Payments** (3.5% add-on fee) so Stripe acts as Merchant of Record for digital SaaS subscriptions—handling indirect tax (sales tax, VAT, GST) calculation, collection, filing, and remittance across 80+ countries (including UK domestic and US/EU/India cross-border), fraud prevention, dispute handling, and transaction-level customer support via Link (`app.link.com`). You only remain responsible for your own UK income tax and any indirect tax in the small set of countries where Managed Payments does not assume indirect tax liability (where Stripe Tax threshold monitoring applies at no additional calculation charge).
- **Live catalog & account status (`acct_16kCxIFBrDKKi4z4`)**:
  - `onepixel Pro` (`prod_Vl1FIRZnKJUJUe` / `price_1UjVCyFBrDKKi4z4NU9hhPEn`, `$10/year` USD) and `onepixel Max` (`prod_Vl1FfiaZCn48q3` / `price_1UjVCzFBrDKKi4z438MYNY7Z`, `$40/year` USD) are both created with `tax_code: txcd_10103000` (*Software as a Service (SaaS) - personal use*, eligible for Managed Payments; see [Tax Codes Guide](https://docs.stripe.com/tax/tax-codes)) and `tax_behavior: exclusive`.
  - **Required Dashboard step**: Activate Managed Payments at `https://dashboard.stripe.com/settings/managed-payments` before creating live Managed Payments Checkout Sessions (`managed_payments: { enabled: true }`). Note that existing non-Managed-Payments subscriptions cannot be converted; only new subscriptions created via a Managed Payments Checkout Session use Managed Payments.

---

## Open Decisions to Confirm Before Implementation

### Confirmed Decisions
- **Pricing, Currency & Intervals**: `onepixel Pro` at **$10/year USD** (`prod_Vl1FIRZnKJUJUe` / `price_1UjVCyFBrDKKi4z4NU9hhPEn`) and `onepixel Max` at **$40/year USD** (`prod_Vl1FfiaZCn48q3` / `price_1UjVCzFBrDKKi4z438MYNY7Z`).
- **Merchant-of-Record Model**: **Stripe Managed Payments** (3.5% add-on fee; `managed_payments: { enabled: true }` on Checkout Sessions).
- **Product Tax Code & Tax Behavior**: `txcd_10103000` (*Software as a Service (SaaS) - personal use*) and `tax_behavior: exclusive` (tax added on top of $10 / $40).
- **Trial Model**: **1-month (`30`-day) free trial with card on file** (`subscription_data: { trial_period_days: 30 }`, `payment_method_collection: "always"`).
- **Tier Entitlements & Quotas**:
  - `free` (no card on file / older / canceled): read-only (0 links/groups created; reads & redirects work).
  - `trial`: 10 total links max, 0 groups.
  - `pro`: 20 links/day, 1 group max (>= 5 chars).
  - `max`: unlimited daily/total links (safety limit 10 links/min; contact support to change), 10 groups max (>= 3 chars).
- **Older Accounts Without Card on File**: Migrate to `free` / `none` / `has_payment_method = false` as read-only (can read info/URLs/stats; existing redirects stay active; cannot create/edit until subscribing with a card). Admin can still grant `comped` status to specific contributors via `PATCH /users/:userid/tier`.
- **Gating Status Codes**: `402 Payment Required` for read-only / no-card, trial group block, trial 10-link cap, and group count quota limits; `403 Forbidden` for ownership / authorization checks; `422` for group name min length; `429 Too Many Requests` for rolling time-window rate limits (`pro` 20/day, `max` 10/min).

### Remaining Open Decisions
1. **`past_due` Grace Period**: Keep URL creation working during Stripe Smart Retries with a warning banner (currently enabled in `User.HasActiveBillingAccess()`), vs. blocking creation immediately on the first failed renewal?
2. **Email Verification**: Is password signup + Stripe Checkout email receipt sufficient for v1, or do you want an email-verification token step before Checkout?

---

## Risks & Mitigations

| Risk | Mitigation |
| --- | --- |
| Existing paying LemonSqueezy/Razorpay users locked out on deploy | Run `maintenance/stripe_billing_prod.postgres.sql` backfill (`tier='pro', subscription_status='comped'`) **before** deploying write gating. |
| Fulfillment race between Checkout redirect and webhook | Never provision on `/billing/success`; poll `GET /api/v1/users/me` while webhooks act as the sole source of truth. |
| Duplicate or out-of-order Stripe webhooks | Deduplicate via `stripe_webhook_events(event_id)` and fetch authoritative Subscription state from Stripe API when reconciling. |
| Delayed-notification payment methods granted premature access | Gate `checkout.session.completed` on `payment_status != "unpaid"` and handle `checkout.session.async_payment_succeeded` / `async_payment_failed`. |
| Unnoticed chargebacks, refunds, or fraud warnings | Subscribe to `charge.dispute.created`, `charge.refunded`, and `radar.early_fraud_warning.created` and resolve subscriptions via Stripe's object graph. |
| Silent zero tax collection | Keep `STRIPE_AUTOMATIC_TAX` explicit, monitor Dashboard threshold alerts, and verify `taxability_reason != "not_collecting"` after adding registrations. |
| `createRandomUrl` swallowing `UrlError` as `500` | Update `src/routes/api/urls.go` `createRandomUrl` to call `sendUrlControllerError(ctx, createErr)`. |
| `PATCH /api/v1/users/:userid` missing owner check | Add `:userid == jwtUser.ID` guard alongside adding public self-signup. |
| Go 1.22 incompatibility with `stripe-go/v87` | Verify Go version requirement first and update `go.mod`, `Dockerfile`, `Dockerfile.arm64`, and `.github/workflows/build_test_release.yaml` together. |
| Fiber CORS wildcard mismatch for `app.onepixel.link` | Verify `ALLOWED_ORIGINS` against Fiber v2 CORS middleware behavior; list `https://app.onepixel.link,https://onepixel.link` explicitly if wildcard subdomains are not matched. |
| Public signup spam creating junk Stripe Customers | Add Fiber rate-limiting middleware on `/users/signup` and `/users/login`, and create Stripe Customers lazily on `/billing/checkout-session` rather than `/users/signup`. |

---

## Steps

### Step 1: Resolve decisions & provision Stripe sandbox catalog
- [x] Confirm pricing ($10/yr Pro, $40/yr Max USD), MoR model (Stripe Managed Payments), PTC (`txcd_10103000`), and tax behavior (`exclusive`)
- [x] Create `onepixel Pro` (`prod_Vl1FIRZnKJUJUe` / `price_1UjVCyFBrDKKi4z4NU9hhPEn`) and `onepixel Max` (`prod_Vl1FfiaZCn48q3` / `price_1UjVCzFBrDKKi4z438MYNY7Z`) in live mode (`acct_16kCxIFBrDKKi4z4`)
- [ ] Activate Managed Payments in Stripe Dashboard (`https://dashboard.stripe.com/settings/managed-payments`)
- [ ] Confirm remaining open decisions (Pro vs Max feature entitlements, trial vs pay-up-front, `past_due` grace policy, gating status code, existing user backfill, email verification)
- [ ] Create dedicated Stripe dev sandbox + RAK (`rk_test_...`), enable Managed Payments in sandbox, and replicate `onepixel Pro` and `onepixel Max` Products/Prices
- [ ] Configure sandbox Customer Portal (including Pro <-> Max plan switching) & Revenue Recovery (Smart Retries + emails + card updater)

### Step 2: Remove LemonSqueezy & Razorpay from landing page
- [ ] Update `public_html/index.html` to remove LemonSqueezy/Razorpay buttons and add Stripe signup CTA linking to `https://app.onepixel.link/#/signup`
- [ ] Clean up `public_html/style.css` (remove `.btn-lemonsqueezy`, `.btn-razorpay`, and unused color vars)
- [ ] Delete `public_html/lemon.avif` and `public_html/razorpay.png`

### Step 3: Database models & migration prep *(completed)*
- [x] Extend `src/db/models/user.go` with `TierMax`, `TierLimits`, `SubscriptionStatus`, `BillingRiskFlag`, Stripe billing columns, and `HasActiveBillingAccess()` / `CanCreateUrls()` / `CanUseGroups()` helpers
- [x] Create `src/db/models/stripe_webhook_event.go` for webhook idempotency
- [x] Update `src/db/init.go` to migrate `StripeWebhookEvent` and add nullable unique indexes on `stripe_customer_id`/`stripe_subscription_id` plus `urls (creator_id, created_at)` and `url_groups (creator_id)` indexes
- [x] Wire `UsersController.UpdateTier` (`comped` vs `none`) and `UpdateSubscriptionState`, plus `UserResponse` billing/entitlement fields and `free, trial, pro, max` validator

### Step 4: Stripe SDK, config & toolchain alignment
- [x] Stage non-secret Stripe catalog config (`StripePayments`, `StripePlanConfig`, `TierForPriceID`, `TrialPeriodDays: 30`) in `src/config/payments.go`
- [ ] Add `github.com/stripe/stripe-go/v87` (`v87.2.0`) to `go.mod` (bump Go version in `go.mod`, `Dockerfile`, `Dockerfile.arm64`, `.github/workflows/build_test_release.yaml` if required)
- [ ] Add remaining Stripe & `DASHBOARD_URL` config vars in `src/config/vars.go` and non-secret defaults/sandbox overrides in `onepixel.*.env`
- [ ] Implement `src/services/billing/stripe_client.go` (`StripeService` interface + `stripe.NewClient` implementation, dynamic payment methods, `integration_identifier`)

### Step 5: Backend user, billing & webhook endpoints
- [ ] Add `POST /api/v1/users/signup` (rate-limited), `GET /api/v1/users/me`, implement `GET /api/v1/users/:userid`, and add owner check to `PATCH /api/v1/users/:userid`
- [ ] Add `src/dtos/billing_dtos.go` + validators
- [ ] Implement `src/controllers/billing.go` and `src/routes/api/billing.go` (`/plans`, `/checkout-session`, `/portal-session`, `/webhook`)
- [ ] Mount `/api/v1/billing` and add CSP headers in `src/server/server.go`

### Step 6: Paid-subscription gating & tier limits on URL/group creation *(completed)*
- [x] Add `ensureCanCreateUrl`, `ensureCanCreateGroup`, and `HasActiveBillingAccess` checks in `src/controllers/urls.go` (read-only `free`, 10-link `trial`, 20/day + 1 >=5-char group `pro`, 10/min safety + 10 >=3-char groups `max`)
- [x] Fix `createRandomUrl` error mapping in `src/routes/api/urls.go` to use `sendUrlControllerError`
- [x] Verify reads and all redirects remain ungated (with unit & E2E tests)

### Step 7: Dashboard signup & billing UI
- [ ] Update `dashboard/src/types/index.ts`, `dashboard/src/api/users.ts`, `dashboard/src/composables/useAuth.ts`, and add `dashboard/src/api/billing.ts`
- [ ] Add `SignupView.vue` (`#/signup`), `BillingView.vue` (`#/billing`), and `BillingSuccessView.vue` (`#/billing/success`)
- [ ] Update `LoginView.vue`, `AccountView.vue` (Subscription & Billing card + Customer Portal), `NavBar.vue` (past-due/unpaid banners), and `router/index.ts` (including opening `#/groups/new` to `pro` users)

### Step 8: Tests, docs & go-live checklist
- [ ] Add unit tests (`src/controllers/billing_test.go`, updated `src/controllers/urls_test.go`) and E2E tests (`tests/e2e/billing_test.go`, updated `tests/test_utils.go`)
- [ ] Run `make test`, `make docs`, `make build`, and `cd dashboard && npm run build`
- [ ] Update `.agents/skills/api-endpoints/SKILL.md`
- [ ] Run end-to-end manual test in Stripe sandbox with `stripe listen`
- [ ] Activate Managed Payments, configure Customer Portal (Pro <-> Max plan switching), Revenue Recovery, RAK (`rk_live_...`), and Webhook Endpoint in live mode (`acct_16kCxIFBrDKKi4z4`) and run `maintenance/stripe_billing_prod.postgres.sql` before deploy
