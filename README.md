# onepixel (1px.li)

"onepixel" is an API-first URL shortener. 

#### Why this name? 
A URL shortener should have a short domain name, possibly 2 or 3 letter in length.   
"1 pixel" is the smallest unit of a screen.   
So `1px.li` stands for `one pixel links` - i.e. smallest possible links :) 


#### Status Badges 
[![codecov](https://codecov.io/gh/championswimmer/onepixel_backend/graph/badge.svg?token=DL3DR6CS40)](https://codecov.io/gh/championswimmer/onepixel_backend)
[![Build and test](https://github.com/championswimmer/onepixel_backend/actions/workflows/build_test_release.yaml/badge.svg)](https://github.com/championswimmer/onepixel_backend/actions/workflows/build_test_release.yaml)

## Hosted Instance (1px.li) 
The latest version of the code is automatically deployed via [Railway](https://railway.com?referralCode=arnavg)
to   
<big><https://onepixel.link></big>


You can deploy your own instance too
[![Deploy on Railway](https://railway.app/button.svg)](https://railway.com/template/xAJ1-J?referralCode=arnavg)

## Features

* Short links with random or custom short codes, and URL groups (`1px.li/<group>/<code>`)
* Redirect analytics (hits, countries, referers) with GeoIP enrichment
* REST API with Swagger docs (`/docs/`), including `PATCH` to change where a short link points
* **MCP server** so AI assistants can manage your links (see below)
* **CLI client (`onepixel` / `1px`)** to shorten, inspect, update and manage links from your terminal (see below)

## MCP server

The admin host also serves a [Model Context Protocol](https://modelcontextprotocol.io) server at
`/mcp` (streamable HTTP, OAuth 2.1 sign-in with your onepixel account). With it, Claude and other
MCP clients can list, create, update and inspect your short links:

```bash
claude mcp add --transport http onepixel https://<admin host>/mcp
```

See [docs/mcp.md](docs/mcp.md) for setup of other clients, the tools, the auth flow, operator
notes and known limitations. The design record is in [docs/mcp-server-plan.md](docs/mcp-server-plan.md).

## CLI client (`onepixel` / `1px`)

Install the CLI (and optionally the `1px` shortcut) to manage short links, groups, stats and billing from your terminal:

**Linux / macOS (Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/championswimmer/onepixel_backend/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/championswimmer/onepixel_backend/main/scripts/install.ps1 | iex
```

Quick start:
```bash
1px login
1px shorten https://example.com
```

See [docs/cli.md](docs/cli.md) for full installation options, self-hosting config, command reference and CI usage.

## Databases 

There are two databases used in this project 

1. **Application DB**  
   This stores users, shortlinks and link groups 
2. **Events/Analytics DB**   
   This stores every redirection event used for analytics and stats 


#### Production Configuration

| Purpose        | Database                                 |
|----------------|------------------------------------------|
| Application DB | [PostgreSQL](https://www.postgresql.org) |
| Events DB      | [Clickhouse](https://clickhouse.com/)    |

#### Test Configuration 
For tests on CI it is better to use small embedded databases
instead of spinning up a full database server. 

| Purpose        | Database                                    |
|----------------|---------------------------------------------|
| Application DB | [SQLite](https://www.sqlite.org/index.html) |
| Events DB      | [DuckDB](https://duckdb.org/)               |

> [!NOTE]
> You can also override `.onepixel.local.env` to use
> the embedded databases for local development
> but they are not recommended for production use.

## Observability (OpenTelemetry → duckparq)

onepixel can export traces, metrics and logs over OTLP/HTTP, for example to a [duckparq](https://github.com/championswimmer/duckparq) instance. It is **off unless `OTEL_EXPORTER_OTLP_ENDPOINT` is set**, so local development and tests are unaffected.

```env
OTEL_EXPORTER_OTLP_ENDPOINT=https://<your-duckparq-host>
OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer <duckparq ingest key>
OTEL_SERVICE_NAME=onepixel
```

- Only `http/protobuf` is supported. If onepixel and duckparq are in different Railway projects, use duckparq's public URL, not `*.railway.internal`.
- Keep `OTEL_SERVICE_NAME` explicit and unique per app: duckparq tags hang off `service.name`. The admin and redirect apps share one process, so tell them apart by route or host attributes.
- **Traces are sampled**: a parent-based 10% ratio by default. Override with the standard `OTEL_TRACES_SAMPLER` / `OTEL_TRACES_SAMPLER_ARG` (for example `always_on`, or `parentbased_traceidratio` with `0.05`). Metrics are not sampled, so counts stay exact.
- HTTP spans and `http.server.*` metrics come from Fiber middleware on both apps. Span names, `http.route` and `url.path` are the route pattern (`GET /:shortcode`), never the raw short code, group or user id; the client IP is not recorded, query strings are dropped, and incoming `traceparent` headers are ignored.
- `applogger` records at Info and above are also exported as OTel logs (Trace and Debug are not). Stdout/stderr output is unchanged.
- On SIGTERM/SIGINT, pending telemetry is flushed as the last step of shutdown.
- Once data arrives, tag the service in duckparq's Services page (for example `project:onepixel`, `lang:go`, `role:api`).

Never commit an ingest key; set it as a Railway/environment variable.

## Development 

### Pre-requisites

#### Install air

```bash
go install github.com/air-verse/air@latest
```
#### Install swag

```bash
go install github.com/swaggo/swag/cmd/swag@latest
```

### Deploy everything (with Docker)

Simplest way to get it running is 

1. make a `./data` directory where your database will be stored 
2. run `docker-compose up`

### Run with hot-reload for local development 

### With Docker

We will use docker to run an instance of our databases, but we will run the project using [air](https://github.com/cosmtrek/air) locally  

1. make the following directories where your database will be stored
   1. `./data` for postgres
   2. `./clk_data` for clickhouse
   3. `./clk_logs` for clickhouse logs
2. run `docker-compose up -d postgres clickhouse`
3. run `air` in the root directory of the project <sup>1</sup>

### Without Docker

We will be using the embedded databases for local development without docker

1. Make the following changes in `.onepixel.local.env`
   ```env
   DB_DIALECT=sqlite
   DATABASE_URL="app.db"
   USE_FILE_DB=true
   
   EVENTDB_DIALECT=duckdb
   EVENTDB_URL="events.db"
   ```
2. run `air` in the root directory of the project <sup>1</sup>

> Note[1]: you can also run `go run src/main.go` but it will not reload on changes
