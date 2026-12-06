---
name: landing-page
description: Operate, develop, preview, screenshot, test, and deploy the onepixel.link static landing page served from public_html/ by the Go admin app.
---

# Landing Page Skill

Use this skill when editing, previewing, screenshotting, verifying, or deploying the `onepixel.link` landing page.

## Overview and file map

The `onepixel.link` landing page is static HTML/CSS/JS stored in `public_html/` and served directly by the Go admin Fiber app (`server.CreateAdminApp()` in `src/server/server.go`), **not** by the `dashboard/` Vite app:

- `public_html/index.html`: main landing page (Bootstrap 5.3.2 & Bootstrap Icons 1.11.3 via `cdn.jsdelivr.net`, GA4 + PostHog snippets, Getting Started / Stripe Subscribe CTAs, Trial / Pro / Max plan cards, feature cards, and `#contactModal`).
- `public_html/style.css`: Stripe button theme variables/classes (`--color-stripe*`, `.btn-stripe`) and responsive border helpers (`.border-md-start`, `.border-lg-start`).
- `public_html/script.js`: reads `prefers-color-scheme` and keeps `<html data-bs-theme="light|dark">` synced on load and system theme change.
- `public_html/privacy.html`, `public_html/tnc.html`: legal pages linked from the footer.
- `src/server/server.go`: mounts `app.Static("/", "./public_html", ...)` and sets the `Content-Security-Policy` response header.
- `src/main.go`: dispatches requests by `Host` header (port stripped) to `adminApp` (`ADMIN_SITE_HOST`) or `mainApp` (`MAIN_SITE_HOST`).

> **Do not confuse with `dashboard/`**: `dashboard/` is a separate Vue/Vite SPA deployed to GitHub Pages (`app.onepixel.link`) via `.github/workflows/deploy-dashboard.yaml`.

## Local development

### Option A: Full-fidelity Go backend (recommended & required before finishing)

Running through the Go binary matches production host dispatch, `/docs` Swagger routing, and `Content-Security-Policy` headers.

1. **Avoid GeoIP re-download on startup**: `db.GetGeoIPDB()` (`src/db/init.go`) checks whether `./GeoLite2-City.mmdb` is fresher than 30 days and otherwise deletes and re-downloads it (~63 MB) from `https://git.io/GeoLite2-City.mmdb` (panicking if offline). If the file already exists locally and is stale, refresh its mtime first:
   ```bash
   touch GeoLite2-City.mmdb
   ```
2. **Build and start the server**:
   ```bash
   make build DOCS=false
   ./bin/onepixel
   ```
   (Or `make run DOCS=false` to build and run in one step. If using `air` for Go hot-reload, note `.air.toml` watches `go, tpl, tmpl, html` only—not `.css` or `.js`.)
3. **Open the exact `ADMIN_SITE_HOST` URL**:
   - `onepixel.local.env` sets `ADMIN_SITE_HOST=127.0.0.1`, `MAIN_SITE_HOST=0.0.0.0`, `PORT=3000`.
   - Visit **`http://127.0.0.1:3000/`** for the landing page.
   - Do **not** use `http://localhost:3000/`—`src/main.go` returns `404 {"message":"called via unsupported host"}` for any host other than `ADMIN_SITE_HOST` or `MAIN_SITE_HOST` (unless you override `ADMIN_SITE_HOST=localhost`).
   - Visit `http://0.0.0.0:3000/` to test the `1px.li` root redirect (`301` -> `http://127.0.0.1:3000`).
4. **Static caching caveat**: `app.Static` configures `Compress: true`, `MaxAge: 3600`, `CacheDuration: time.Hour * 1`, and writes gitignored `public_html/*.fiber.gz` files. After editing files in `public_html/`, remove stale compressed artifacts if needed (`rm -f public_html/*.fiber.gz`), restart `./bin/onepixel`, and bypass browser cache when reloading.

### Option B: Fast static-only iteration (CSS/layout tweaking)

For rapid visual iteration with zero caching and no DB/GeoIP startup:

```bash
python3 -m http.server 8080 --directory public_html
```

Open `http://127.0.0.1:8080/`. Because this bypasses `src/server/server.go`'s `Content-Security-Policy` middleware and `/docs` route, always re-test via **Option A** before completing work.

## Testing and visual verification

### 1. HTTP and header smoke checks

With `./bin/onepixel` running on port `3000`:

```bash
curl -sS -D - -o /dev/null http://127.0.0.1:3000/
curl -sS -o /dev/null -w "style.css:%{http_code} script.js:%{http_code} tnc:%{http_code} privacy:%{http_code} docs:%{http_code}\n" \
  http://127.0.0.1:3000/style.css \
  http://127.0.0.1:3000/script.js \
  http://127.0.0.1:3000/tnc.html \
  http://127.0.0.1:3000/privacy.html \
  http://127.0.0.1:3000/docs/index.html
curl -sS -D - -o /dev/null http://0.0.0.0:3000/
curl -sS -i http://localhost:3000/
```

Expected:
- `http://127.0.0.1:3000/` returns `200 OK` with `Content-Security-Policy` and `Cache-Control: public, max-age=3600`.
- `style.css`, `script.js`, `tnc.html`, `privacy.html`, and `/docs/index.html` all return `200`.
- `http://0.0.0.0:3000/` returns `301 Moved Permanently` with `Location: http://127.0.0.1:3000`.
- `http://localhost:3000/` returns `404` with `{"message":"called via unsupported host"}`.

### 2. Capturing screenshots (headless Chrome)

Always write temporary screenshots and helper scripts outside the repo (e.g., `/tmp/` or your conversation scratch directory)—never commit screenshots to the repo.

**Quick single screenshot (desktop light mode):**

```bash
google-chrome --headless=new --disable-gpu --no-sandbox --window-size=1440,1600 \
  --screenshot=/tmp/onepixel-landing-desktop.png \
  http://127.0.0.1:3000/
```

**Dark mode, mobile viewport, and full-page captures:**

`public_html/script.js` toggles `data-bs-theme` via `window.matchMedia('(prefers-color-scheme: dark)')`. To verify both themes and mobile responsiveness, drive `google-chrome --headless=new --remote-debugging-port=9222` over CDP (using Node's built-in `fetch` + `WebSocket`, or Playwright if installed):
- Light desktop: `1440x900`, `prefers-color-scheme: light` (`data-bs-theme="light"`), `Page.captureScreenshot` with `captureBeyondViewport: true`.
- Dark desktop: `Emulation.setEmulatedMedia` with `{ features: [{ name: 'prefers-color-scheme', value: 'dark' }] }` (verify `data-bs-theme="dark"`).
- Mobile: `Emulation.setDeviceMetricsOverride` (`width: 390, height: 844, deviceScaleFactor: 2, mobile: true`).

Inspect captured PNGs directly to verify layout, contrast, card alignment, and icon rendering.

### 3. Content-Security-Policy (CSP) and functional checklist

`src/server/server.go` enforces a strict `Content-Security-Policy` on all `adminApp` responses:
- `default-src 'self'`
- `script-src`: `'self' 'unsafe-inline' https://cdn.jsdelivr.net https://www.googletagmanager.com https://us-assets.i.posthog.com https://*.posthog.com https://*.stripe.com https://*.link.com`
- `style-src`: `'self' 'unsafe-inline' https://cdn.jsdelivr.net https://*.stripe.com`
- `font-src`: `'self' data: https://cdn.jsdelivr.net`
- `img-src`: `'self' data: https://*.stripe.com https://*.link.com`
- `connect-src`: `'self' https://www.googletagmanager.com https://www.google-analytics.com https://us.i.posthog.com https://*.posthog.com https://*.stripe.com https://*.link.com`
- `frame-src`: `'self' https://*.stripe.com https://*.link.com`

If you add any new external script, stylesheet, font, image, or API origin to `public_html/`, you **must** update `cspHeader` in `src/server/server.go` or the browser will block it. (Also watch browser console for CSP messages—for example, GA4 may attempt regional beacons like `region1.google-analytics.com` if not wildcarded.)

Visual/functional checklist:
- Bootstrap CSS, Bootstrap JS (`window.bootstrap`), and Bootstrap Icons all load cleanly.
- Both light and dark themes render with readable contrast (`data-bs-theme` updates).
- Plan cards (Trial, Pro, Max) and Feature cards align on desktop and stack cleanly on mobile (`390px`).
- Footer `Contact` link opens `#contactModal`.
- Links work: `https://app.onepixel.link`, `https://app.onepixel.link/#/signup`, `https://app.onepixel.link/#/login`, `./docs`, `./tnc.html`, `./privacy.html`.
- Run `make build DOCS=false` (and `make test` if `src/server/server.go` was modified) before handoff.

## Deployment

- **Platform**: Auto-deployed to **Railway** on pushes to `main` using `Dockerfile` and `railway.json`.
- **Trigger paths (`railway.json`)**: `watchPatterns` includes `"public_html/**"`, `"src/**"`, `"Dockerfile"`, `"*.env"`, `"go.mod"`, `"go.sum"`, and `"/railway.json"`. Changes to `public_html/` alone trigger a Railway rebuild/redeploy.
- **Container packaging (`Dockerfile` / `Dockerfile.arm64`)**: Builder stage compiles `./bin/onepixel` with `make build DOCS=false`; final `debian:bookworm-slim` stage copies `*.env`, `bin/onepixel`, and `./public_html` into `/app/` and runs `./onepixel`.
- **Production routing (`onepixel.production.env`)**: Active when `ENV=production` or `RAILWAY_ENVIRONMENT=production`. Sets `ADMIN_SITE_HOST=onepixel.link` and `MAIN_SITE_HOST=1px.li`:
  - `https://onepixel.link/` serves `public_html/index.html` (plus `/docs/*`, `/api/v1/*`, `/privacy.html`, `/tnc.html`).
  - `https://1px.li/` (`MAIN_SITE_HOST`) 301-redirects `/` to `https://onepixel.link`.
- **CI checks**: `.github/workflows/build_test_release.yaml` runs `make build DOCS=false`, `make test_unit`, and `make test_e2e` on PRs and pushes to `main`.

## Common pitfalls

- Using `http://localhost:3000/` instead of `http://127.0.0.1:3000/` -> `404 {"message":"called via unsupported host"}`.
- Editing `public_html/*` while the Go server is running and seeing stale content due to Fiber's `1h` cache / `public_html/*.fiber.gz`.
- Adding a new CDN/asset URL in `public_html/` without updating `cspHeader` in `src/server/server.go`.
- Forgetting `touch GeoLite2-City.mmdb` when the local GeoIP file is >30 days old, causing startup to delete and re-download it (or fail offline).
- Confusing `public_html/` (`onepixel.link`, Railway) with `dashboard/` (`app.onepixel.link`, GitHub Pages).
