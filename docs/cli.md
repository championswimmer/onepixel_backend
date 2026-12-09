# onepixel CLI (`onepixel` / `1px`)

The `onepixel` CLI (also invocable via the `1px` shortcut) lets you authenticate, shorten URLs, manage link groups, inspect click stats, manage billing, and perform admin operations from your terminal. It works out of the box against the hosted instance (`https://onepixel.link`) or any self-hosted onepixel server.

* MCP server guide: [`mcp.md`](./mcp.md)
* REST API reference: Swagger UI at `/docs/` on the admin host

## 1. Installation

### Linux and macOS (Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/championswimmer/onepixel_backend/main/scripts/install.sh | bash
```

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/championswimmer/onepixel_backend/main/scripts/install.ps1 | iex
```

### The `onepixel` / `1px` alias

During installation, both install scripts prompt whether to also create a `1px` shortcut/symlink alongside `onepixel`. Both names run the same binary and work identically—usage text and help output adapt automatically to whichever name you invoked (`onepixel` or `1px`).

For example, `onepixel shorten https://example.com` and `1px shorten https://example.com` behave identically.

### Non-interactive installation

Set these environment variables when running the installer in scripts or CI environments:

| Variable | Description | Example |
|---|---|---|
| `ONEPIXEL_CREATE_ALIAS` | Control whether the `1px` shortcut is created (`yes` or `no`) without prompting | `ONEPIXEL_CREATE_ALIAS=yes` |
| `ONEPIXEL_VERSION` | Install a specific release tag instead of the latest release | `ONEPIXEL_VERSION=v1.2.3` |
| `ONEPIXEL_INSTALL_DIR` | Override the target installation directory | `ONEPIXEL_INSTALL_DIR=$HOME/.local/bin` |
| `ONEPIXEL_REPO` | Override the GitHub repository (`owner/name`) used to fetch releases | `ONEPIXEL_REPO=championswimmer/onepixel_backend` |
| `ONEPIXEL_DOWNLOAD_BASE_URL` | Override the release asset download base URL (useful for mirrors or testing) | `ONEPIXEL_DOWNLOAD_BASE_URL=https://mirror.example.com/cli` |

`scripts/install.sh` also accepts equivalent flags when invoked via `bash -s --`: `--version <tag>`, `--dir <path>`, `--with-1px`, `--no-1px`, and `--repo <owner/name>`.

Example (non-interactive Linux/macOS install with `1px` alias):

```bash
curl -fsSL https://raw.githubusercontent.com/championswimmer/onepixel_backend/main/scripts/install.sh | ONEPIXEL_CREATE_ALIAS=yes bash
```

### Build from source

Requires Go installed on your machine:

```bash
# Using the repository Makefile (outputs bin/onepixel-cli)
make build_cli

# Or directly with go build
go build -o onepixel ./cli
```

If you build from source and also want the `1px` shortcut, create a symlink in your `PATH` (for example, `ln -s /path/to/onepixel ~/.local/bin/1px`).

## 2. Configuration, authentication, and self-hosting

### Config file and permissions

Credentials and the active API URL are stored in `<UserConfigDir>/onepixel/config.json` with `0600` file permissions:

* **Linux:** `~/.config/onepixel/config.json`
* **macOS:** `~/Library/Application Support/onepixel/config.json`
* **Windows:** `%AppData%\onepixel\config.json`

You can override the config file path with the `--config` flag or `ONEPIXEL_CONFIG` environment variable. Print the resolved path at any time with:

```bash
1px config path
```

### Precedence order

Configuration values are resolved in the following order (highest priority first):

1. **CLI flags:** `--api-url`, `--token`, `--api-key`
2. **Environment variables:** `ONEPIXEL_API_URL`, `ONEPIXEL_TOKEN`, `ONEPIXEL_API_KEY`
3. **Config file:** `<UserConfigDir>/onepixel/config.json` (or `--config` / `ONEPIXEL_CONFIG`)
4. **Default:** `https://onepixel.link`

### Authenticating

Sign in interactively (or via flags / stdin) to save a JWT to your config file:

```bash
# Interactive email and password prompt
1px login

# Non-interactive login or saving an existing JWT
1px login --email you@example.com --password "your-password"
1px login --email you@example.com --password-stdin < password.txt
1px login --token "$ONEPIXEL_TOKEN"

# Create a new account (password must be at least 8 characters)
1px signup

# Check your current account, tier, and limits
1px whoami

# Update your password and refresh the stored JWT
1px auth password

# Clear stored token and user metadata
1px logout
```

> `1px auth login`, `1px auth signup`, `1px auth logout`, and `1px auth status` are equivalent to `1px login`, `1px signup`, `1px logout`, and `1px whoami` (alias `1px me`).

### Self-hosted instances

Point the CLI at your own onepixel admin host permanently via config, or temporarily per shell/command:

```bash
# Save permanently in config.json
1px config set-url https://links.example.com

# Or override via environment variable
export ONEPIXEL_API_URL=https://links.example.com

# Or override for a single command
1px --api-url https://links.example.com whoami
```

Inspect the effective configuration (secrets are redacted) with:

```bash
1px config show
```

## 3. Global flags

Every command accepts these global flags:

| Flag | Env var | Description |
|---|---|---|
| `--api-url <url>` | `ONEPIXEL_API_URL` | Override the onepixel admin API base URL |
| `--token <jwt>` | `ONEPIXEL_TOKEN` | Override the Bearer JWT for user commands |
| `--api-key <key>` | `ONEPIXEL_API_KEY` | Admin API key (`X-API-Key`) for admin commands |
| `--config <path>` | `ONEPIXEL_CONFIG` | Path to an alternate `config.json` file |
| `--json` | — | Output raw JSON responses (useful for scripting with `jq`) |
| `-q`, `--quiet` | — | Minimal output (for `shorten`, prints only the short URL) |

## 4. Command reference and examples

### Links

```bash
# Create a random short URL (aliases: s, new, create)
1px shorten https://example.com/very/long/path

# Print only the short URL (ideal for scripts/clipboard)
1px shorten -q https://example.com/very/long/path

# Create a custom short code (positional or via -c/--code)
1px shorten https://example.com/launch launch26
1px shorten -c launch26 https://example.com/launch

# Create a short URL inside a group
1px shorten -g teamA https://example.com/roadmap
1px shorten -g teamA -c roadmap https://example.com/roadmap
```

List, inspect, and update links:

```bash
# List your URLs (aliases: urls list, ls, list)
1px ls
1px urls list --group teamA

# Look up a URL (aliases: urls get, info, get)
# Accepts a short code, group/code, or full short URL
1px info launch26
1px urls get teamA/roadmap
1px urls get -g teamA roadmap
1px get https://1px.li/launch26

# Update a link destination (aliases: urls update, update, edit)
1px update launch26 https://example.com/v2-launch
1px urls update -g teamA roadmap https://example.com/new-roadmap
```

> Short codes and group names follow the radix64 alphabet (letters, digits, `-`, `_`).

### Groups

```bash
# List your URL groups (alias: groups ls)
1px groups list

# Create a new URL group (alias: groups new)
1px groups create teamA
```

When using an admin API key (`--api-key` / `ONEPIXEL_API_KEY`), `groups create` also supports `--creator-id <user-id>`, and `urls list` supports `--user-id <user-id>`.

### Analytics & Billing

```bash
# View redirect counts per short URL
1px stats

# List public billing plans (no login required)
1px billing plans

# Start a checkout session (pro_yearly or max_yearly)
1px billing checkout pro_yearly

# Open/create a billing portal session
1px billing portal
```

### Admin operations

Admin commands require an admin API key via `--api-key` or `ONEPIXEL_API_KEY`:

```bash
export ONEPIXEL_API_KEY="your-admin-api-key"

# Create a user
1px admin create-user --email alice@example.com --password "strong-password"

# Update a user's tier (free, trial, pro, or max)
1px admin set-tier 42 pro

# Fetch user details
1px admin get-user 42
```

### Shell completion and version

```bash
# Print CLI version
1px version

# Generate shell completions (bash, zsh, fish, or powershell)
1px completion bash > /etc/bash_completion.d/onepixel
1px completion zsh > "${fpath[1]}/_onepixel"
1px completion fish > ~/.config/fish/completions/onepixel.fish
1px completion powershell > onepixel.ps1
```

### JSON output for scripting

Pass `--json` to any command to get machine-readable output:

```bash
1px shorten --json https://example.com | jq -r '.short_url'
1px stats --json
```

## 5. CI and release artifacts

Tagged releases (`v*.*.*` and standalone `cli-v*.*.*` tags) are built and published via GitHub Actions to [GitHub Releases](https://github.com/championswimmer/onepixel_backend/releases):

* On `v*.*.*` tags, the CLI release workflow cross-compiles prebuilt CLI binaries for Linux, macOS, and Windows across architectures and attaches them alongside the server binaries on the GitHub Release; `cli-v*.*.*` tags publish standalone CLI releases.
* `scripts/install.sh` and `scripts/install.ps1` fetch the matching platform binary from GitHub Releases (latest by default, or pinned via `ONEPIXEL_VERSION=<tag>`).
* For CI pipelines, use non-interactive flags and environment variables:
  * Install a pinned version without prompts:
    ```bash
    curl -fsSL https://raw.githubusercontent.com/championswimmer/onepixel_backend/main/scripts/install.sh | ONEPIXEL_VERSION=v1.2.3 ONEPIXEL_CREATE_ALIAS=yes bash
    ```
  * Authenticate using `ONEPIXEL_TOKEN` (or `ONEPIXEL_API_KEY` for admin tasks) instead of interactive `login`, and pass `-q` or `--json` to parse outputs cleanly.
* For local or custom builds, `make build_cli` outputs `bin/onepixel-cli`, and `go build -o onepixel ./cli` compiles directly for your current platform.
