<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/banner-light.svg">
    <img src="assets/banner.svg" alt="Codex2API" width="100%">
  </picture>
</p>

<p align="center">
  <b>English</b> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26">
  <img src="https://img.shields.io/badge/Gin-1.12-00ACD7?style=for-the-badge" alt="Gin 1.12">
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=for-the-badge&logo=react&logoColor=111827" alt="React 19">
  <img src="https://img.shields.io/badge/Vite-8-646CFF?style=for-the-badge&logo=vite&logoColor=white" alt="Vite 8">
  <img src="https://img.shields.io/badge/DB-PostgreSQL%20%7C%20SQLite-4169E1?style=for-the-badge&logo=postgresql&logoColor=white" alt="Database">
  <img src="https://img.shields.io/badge/Cache-Redis%20%7C%20Memory-DC382D?style=for-the-badge&logo=redis&logoColor=white" alt="Cache">
  <img src="https://img.shields.io/badge/API-OpenAI%20%7C%20Anthropic-10A37F?style=for-the-badge" alt="OpenAI and Anthropic API">
  <img src="https://img.shields.io/badge/Docker-Ready-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker Ready">
  <img src="https://img.shields.io/badge/License-MIT-22C55E?style=for-the-badge" alt="MIT License">
</p>

<p align="center">
  <a href="#quick-start">Quick Start</a> ·
  <a href="#live-demo">Live Demo</a> ·
  <a href="#supported-channels">Channels</a> ·
  <a href="#public-api">Public API</a> ·
  <a href="#admin-console">Admin Console</a> ·
  <a href="#documentation">Documentation</a>
</p>

---

**Turn multi-channel AI account pools into an observable, schedulable, production-ready OpenAI & Anthropic gateway.**

Codex2API is a long-running AI access hub written in Go with an embedded React admin console. Rather than acting as a thin reverse proxy, it unifies **Codex, Claude, Grok, Antigravity, Kiro, and OpenCode** upstream channels behind a single gateway—exposing `/v1/chat/completions`, `/v1/responses` (HTTP & WebSocket), `/v1/messages`, Images, Videos, and Models while managing OAuth/token lifecycles, health-scored scheduling, dynamic concurrency, proxy pools, billing, prompt filtering, and operational telemetry.

Deploy it as a scalable **PostgreSQL + Redis** cluster for production, or as a single-container **SQLite + in-memory cache** node for lightweight environments. Point Codex CLI, Claude Code, OpenAI SDK, or any compatible client at one Base URL.

## Highlights

| Capability | Description |
| --- | --- |
| **Unified Protocol Gateway** | Exposes OpenAI Chat Completions, Responses (HTTP & WebSocket), Images, Videos, and Anthropic Messages—plus prefixless compatibility routes and native Codex Responses forwarding. |
| **Multi-Channel Account Pools** | Manages Codex, Claude, Grok, Antigravity, Kiro, and OpenCode credentials with automated OAuth PKCE / device-code flows, batch import/export, and per-account token lifecycle maintenance. |
| **Health-Aware Scheduler** | Selects accounts by strict priority, health tier (`healthy` / `warm` / `risky` / `banned`), real-time score, dynamic concurrency, and cooldown recovery. Supports `round_robin`, `remaining_quota`, and `fill_first` modes across `legacy`, `shadow`, and `indexed` engines. |
| **Embedded Admin Console & Portals** | Built-in React 19 + Vite 8 dashboard covering accounts, API keys, proxy pools, Image Studio, prompt filtering, payload rules, model pricing, usage analytics, channel monitoring, and operations—plus standalone non-admin portals (`/image-studio`, `/key-usage`, `/account-portal`). |
| **Billing, Budgets & Quality Checks** | Windowed 5h/7d USD cost tracking, per-account credit billing flags, API key quota and weekly model request budgets, automated degradation checks (Intelligence Check), and interactive SVG/HTML quality comparisons. |
| **Flexible Deployment** | Prebuilt multi-arch Docker images (`PostgreSQL + Redis` or single-container `SQLite + Memory`), one-command interactive deploy script (`deploy.sh`), source builds, and Render cloud deployment. |

---

## Live Demo

- **Demo URL**: [https://codex2api-latest-vu8j.onrender.com](https://codex2api-latest-vu8j.onrender.com)
- **Demo Password**: `codex2api`

> [!WARNING]
> The live demo is strictly for previewing the admin interface and workflows. **Never** upload real Refresh Tokens, Access Tokens, API keys, or any sensitive credentials.

---

## Screenshots

> Demo data is shown below. Actual metrics, charts, and logs reflect your runtime account pool and traffic.

![Codex2API Dashboard](docs/screenshots/dashboard.png)

<details>
<summary>View more admin console screenshots</summary>

| Accounts | Dashboard Trends |
| --- | --- |
| ![Accounts](docs/screenshots/accounts.png) | ![Dashboard Trends](docs/screenshots/dashboard-trends.png) |

| Image Studio | Prompt Filter |
| --- | --- |
| ![Image Studio](docs/screenshots/image-studio.png) | ![Prompt Filter](docs/screenshots/prompt-filter.png) |

| Operations | Usage Analytics |
| --- | --- |
| ![Operations](docs/screenshots/operations.png) | ![Usage Analytics](docs/screenshots/usage.png) |

| Usage Guide | API Reference |
| --- | --- |
| ![Usage Guide](docs/screenshots/guide.png) | ![API Reference](docs/screenshots/api-reference.png) |

</details>

---

## Supported Channels

Codex2API organizes upstream providers into dedicated channels that share unified routing, API key permissions, billing, and observability:

| Channel | Credential Types | Primary Protocols & Capabilities | Reference |
| --- | --- | --- | --- |
| **Codex (OpenAI)** | Refresh Token (OAuth PKCE), Access Token (AT-only), Responses Relay | `/v1/responses` (HTTP & WS), `/v1/chat/completions`, `/v1/messages` bridge, `/v1/images/*`, `/v1/responses/compact`, `/v1/alpha/search` | [API.md](docs/API.md) · [USAGE.md](docs/USAGE.md) |
| **Claude (Anthropic)** | OAuth, Setup Token, API Key + Base URL | Native `/v1/messages` passthrough, protocol bridge fallback, subscription usage sampling | [API.md](docs/API.md#claude-凭据与原生-messages) |
| **Grok (xAI)** | Grok credentials | Chat/Responses, Grok Imagine Images (`/v1/images/*`) & Videos (`/v1/videos/*`) | [API.md](docs/API.md#4-videos-grok-生视频) |
| **Antigravity (Google)** | Browser/imported OAuth (`v1internal`), optional API Key (experimental, fail-closed) | Gemini / Cloud Code adapter, secret-bearing JSON/ZIP export, sanitized state & capability probing. Gemini Interactions supports JSON, SSE, tool calls and usage reporting. Regular API Key traffic requires `ANTIGRAVITY_ENABLE_EXPERIMENTAL_INTERACTIONS=true` and live verification is pending. | [ANTIGRAVITY.md](docs/ANTIGRAVITY.md) |
| **Kiro** | Social OAuth (Google/GitHub), AWS Builder ID, IAM Identity Center, external IdP, API Key | Go port of [kiro.rs](https://github.com/ZyphrZero/kiro.rs); native `/v1/messages`, dedicated `/v1/responses` & `/v1/chat/completions` bridge with custom tools & web search | [KIRO.md](docs/KIRO.md) |
| **OpenCode** | OpenCode channel accounts | OpenCode upstream routing, model sync, usage queries | [API.md](docs/API.md#opencode-渠道) |

---

## Quick Start

> For production hardening, reverse proxy templates, Render deployment, and backup/restore runbooks, see [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

### Option 1: One-Click Interactive Script (Recommended)

`deploy.sh` walks you through a 6-step setup (port, bind address, database mode, secrets, build strategy, confirmation), generates `.env`, and starts the stack. Re-running it automatically loads your existing `.env` values as defaults.

```bash
# Run directly without cloning first
bash <(curl -sSL https://raw.githubusercontent.com/james-6-23/codex2api/main/deploy.sh)
```

Or run from a local clone:

```bash
git clone https://github.com/james-6-23/codex2api.git
cd codex2api
bash deploy.sh
```

### Option 2: Docker Compose

| Deployment Mode | Compose File | Stack | Default Bind | Best For |
| --- | --- | --- | --- | --- |
| **Standard (Prebuilt Image)** | `docker-compose.yml` | PostgreSQL 18 + Redis 7 | `0.0.0.0` | Production & multi-user servers |
| **Standard (Local Build)** | `docker-compose.local.yml` | PostgreSQL 18 + Redis 7 | `0.0.0.0` | Verifying local source changes |
| **SQLite (Prebuilt Image)** | `docker-compose.sqlite.yml` | Single container (SQLite + Memory) | `127.0.0.1` | Lightweight single-node setups |
| **SQLite (Local Build)** | `docker-compose.sqlite.local.yml` | Single container (SQLite + Memory) | `127.0.0.1` | Local source verification (SQLite) |

**Standard PostgreSQL + Redis (recommended for production):**

```bash
git clone https://github.com/james-6-23/codex2api.git
cd codex2api
cp .env.example .env
# Edit .env to set strong passwords and ADMIN_SECRET
docker compose pull && docker compose up -d
docker compose logs -f codex2api
```

**Lightweight SQLite + Memory (single container):**

```bash
cp .env.sqlite.example .env
docker compose -f docker-compose.sqlite.yml pull
docker compose -f docker-compose.sqlite.yml up -d
docker compose -f docker-compose.sqlite.yml logs -f codex2api
```

### First-Run Access

- **Admin Console**: `http://localhost:8080/admin/`
- **Health Check**: `http://localhost:8080/health`

> [!IMPORTANT]
> - **SQLite security default**: SQLite compose files bind to `127.0.0.1` by default. Set `BIND_HOST=0.0.0.0` in `.env` if you need external network access.
> - **Switching modes**: Replace `.env` with the matching template (`.env.example` vs `.env.sqlite.example`) before switching between PostgreSQL and SQLite compose files. Named volumes are isolated per compose project; `docker compose down` preserves volumes unless `-v` is passed.
> - **Persistent storage**: Docker setups persist `/data` (SQLite database, Image Studio library `/data/images`, uploaded backgrounds `/data/backgrounds`).

---

## Architecture & Scheduling

```mermaid
flowchart LR
    Clients["Clients<br/>Codex CLI / Claude Code / OpenAI SDK / Browser"] --> Ingress["HTTP & WS Router (Gin)<br/>RPM Limiter · Request Memory Budget · Auth"]
    Ingress --> Public["Proxy Handler (/v1/* · /admin)"]
    Ingress --> Admin["Admin API (/api/admin/*)<br/>Embedded React SPA (/admin/)"]
    Public --> Scheduler["Account Pool & Scheduler (auth.Store)<br/>Priority · Health Tier · Dynamic Concurrency · Cooldown"]
    Scheduler --> Upstream["Multi-Channel Upstreams<br/>Codex · Claude · Grok · Antigravity · Kiro · OpenCode"]
    Public --> Data["Persistence & Cache<br/>PostgreSQL / SQLite · Redis / Memory"]
    Admin --> Data
```

### Scheduler Core (`auth.Store`)

Every request is routed through a health-aware scheduler that evaluates strict `SchedulerPriority`, health tier, real-time score (100 baseline with decaying error penalties), dynamic concurrency, and session affinity:

| Health Tier | Effective Concurrency | Behavior |
| --- | --- | --- |
| `healthy` | System / group / account `MaxConcurrency` | Preferred tier for scheduling |
| `warm` | `max(1, base / 2)` | Degraded capacity under soft pressure |
| `risky` | Fixed `1` | Minimal probe traffic until recovered |
| `banned` | `0` (not schedulable) | Periodic low-frequency background recovery probes |

- **Scheduler Modes** (`scheduler_mode`):
  - `round_robin` *(default)*: Score-weighted round-robin within the highest valid priority/health tier.
  - `remaining_quota`: Prefers accounts with lower usage percentage; ties break via round-robin.
  - `fill_first`: Drains the account with the least remaining quota until exhausted or rate-limited, then moves to the next (`A → B → C`).
- **Scheduler Engines** (`scheduler_engine` / `CODEX_SCHEDULER_ENGINE`):
  - `legacy` → `shadow` (1-in-64 parity sampling) → `indexed` (priority/health buckets, sparse API-key sub-pools, event-driven availability waits).
- **Multi-user Affinity**: Pass `X-Codex2API-Affinity-Key` with a stable end-user or conversation ID when sharing one API key; Codex2API hashes it locally for sticky routing and never forwards it upstream.
- **Credit & Cost Controls**: Per-account `credit_enabled` / `credit_skip_usage_window` flags bypass 5h/7d usage-window penalties for credit-billed accounts, while the Accounts view tracks real 5h and 7d windowed USD spending aligned to reset boundaries.

## Upgrade and Local Development

Upgrade the standard image deployment:

```bash
git pull && docker compose pull && docker compose up -d && docker compose logs -f codex2api
```

Back up the database before upgrading:

```bash
docker exec codex2api-postgres pg_dump -U codex2api codex2api > backup_$(date +%Y%m%d_%H%M%S).sql
```

Restore from a backup if needed:

```bash
docker exec -i codex2api-postgres psql -U codex2api codex2api < backup_xxx.sql
```

Unless you explicitly need to recreate resources, avoid `docker compose down` during upgrades. `pull + up -d` keeps existing containers and named volumes.

### Local Development

Backend:

```bash
cp .env.example .env
cd frontend && npm ci && npm run build && cd ..
go run .
```

The frontend must be built before the first backend run because Go embeds `frontend/dist` through `go:embed`.

Frontend dev server:

```bash
cd frontend && npm ci && npm run dev
```

Vite proxies `/api` and `/health` to the backend. During development, open `http://localhost:5173/admin/`.

---

## Configuration

### Environment Variables

> For the full configuration reference, see [CONFIGURATION.md](docs/CONFIGURATION.md).

| Variable | Description |
| --- | --- |
| `CODEX_PORT` | HTTP port, default `8080` |
| `CODEX_MAX_REQUEST_BODY_SIZE_MB` | HTTP request body limit in MB, default `48` |
| `ADMIN_SECRET` | Admin dashboard secret. When set, `/admin` prompts for authentication |
| `DATABASE_DRIVER` | Database driver: `postgres`, `mysql`, or `sqlite` |
| `DATABASE_PATH` | SQLite database file path, used when `DATABASE_DRIVER=sqlite` |
| `DATABASE_HOST` | PostgreSQL/MySQL host |
| `DATABASE_PORT` | PostgreSQL/MySQL port, default `5432` for PostgreSQL and `3306` for MySQL |
| `DATABASE_USER` | PostgreSQL/MySQL user |
| `DATABASE_PASSWORD` | PostgreSQL/MySQL password |
| `DATABASE_NAME` | PostgreSQL/MySQL database name |
| `DATABASE_SSLMODE` | PostgreSQL SSL mode, default `disable` |
| `DATABASE_CHARSET` | MySQL charset, default `utf8` for MySQL 5.6 compatibility |
| `CACHE_DRIVER` | Cache driver: `redis` or `memory` |
| `REDIS_ADDR` | Redis address, for example `redis:6379`, `redis://default:pass@host:6379/0`, or `rediss://default:pass@host:6379/0` |
| `REDIS_USERNAME` | Optional Redis ACL username |
| `REDIS_PASSWORD` | Redis password |
| `REDIS_DB` | Redis database number |
| `REDIS_TLS` | Enable TLS for `host:port` Redis addresses |
| `REDIS_INSECURE_SKIP_VERIFY` | Skip Redis TLS certificate verification, default `false` |
| `CODEX_USAGE_LOG_CAPTURE_REQUEST_CONTENT` | Capture `session_id` / `conversation_id` / `previous_response_id` / `request_text` into `usage_logs`; default `false` |
| `CODEX_CONVERSATION_RECORDING_ENABLED` | Store user messages and final assistant replies as plaintext in the independent `conversation_records` table; default `true`, commentary/tool-call intermediate output is excluded, and records do not expire automatically |
| `CODEX_CONVERSATION_EXCLUDE` | Archive exclusion list: matching requests are never captured. Comma/space separated, mix `machine:<installation_id>`, `client:<client_id>`, `ip:<ip or cidr>`, `key:<api_key_id>` |
| `CODEX_USAGE_LOG_MASTER_KEY` | Optional base64-encoded 32-byte key for encrypting `usage_logs.request_text` before storage |
| `CODEX_DOWNLOADS_DIR` | Physical toolkit directory; when set, `/downloads/*.zip` is served from this path first, recommended: `/deploy/codex2api/downloads` |
| `TZ` | Timezone, for example `Asia/Shanghai` |

Cloud Redis providers such as Aiven and Upstash often require TLS. Prefer a `rediss://...` URL when your provider gives one.

The standard `.env.example` declares `DATABASE_DRIVER=postgres` and `CACHE_DRIVER=redis`. For the lightweight SQLite mode, use `.env.sqlite.example`.

### Runtime Settings

Runtime business settings are stored in the database `SystemSettings` table and can be updated from the admin settings page.

Examples include `MaxConcurrency`, `GlobalRPM`, `TestModel`, `TestContent`, `TestConcurrency`, `ProxyURL`, `PgMaxConns`, `RedisPoolSize`, `AdminSecret`, `SchedulerMode`, and auto-cleanup switches.

Default settings are written automatically on first startup.

#### Response Context Cache

Locally reconstructed HTTP Responses continuations that use `previous_response_id` are protected by a bounded, per-process L1 cache. Its defaults are 64 MiB of logical retained JSON payload, 8 MiB per admitted entry, 2,000 entries, a 10-minute absolute TTL, and at most 200 raw items per entry.

The Settings page exposes three persisted integer-MiB budgets:

| Budget | Default | Allowed Range |
| --- | --- | --- |
| Local L1 total | 64 MiB | 8-4096 MiB |
| Local L1 entry admission | 8 MiB | 1-256 MiB and no greater than the total |
| Backend reconstruction | 64 MiB | 8-512 MiB |

With Redis, a shared context that is within the reconstruction limit but above the L1 admission budget can still serve the request; it is not promoted into the local cache. Memory mode has no shared response-context fallback, so a dependent continuation whose context was oversized or evicted can return HTTP `409 response_context_unavailable`. A dependent continuation can return HTTP `503` when its shared backend is temporarily unavailable and no eligible relay fallback can preserve `previous_response_id`.

Each successful budget change receives a read-only generation and is polled by every instance every five seconds. Operations shows effective/applied generations, synchronization state, logical cache bytes and counters, process memory, Go heap fields, and GC count. Logical cache bytes do not include Go/container overhead and are not an RSS or process-memory hard limit. During a rolling upgrade, a newer frontend tolerates an older backend that omits the new settings or Operations fields.

### API Keys and Admin Secret

- Public API keys come from the database API Keys table. If no key is configured, `/v1/*` skips API key authentication.
- Admin Secret priority:
  - If `ADMIN_SECRET` is set in `.env`, the environment variable wins.
  - Otherwise, the database `AdminSecret` value is used.
  - If neither is set, `/admin` opens the first-run setup page. It requires the one-time bootstrap token printed in the service log (`docker compose logs codex2api | grep "bootstrap token"`); the token is per-process, regenerated on restart, and revoked once setup succeeds.
  - After login, the frontend sends `X-Admin-Key` when calling `/api/admin/*`.

For deep architectural internals, see [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## Public API

[GPT-6.3 Astra](docs/API.md#gpt-63-astra) supports pinned snapshots, fixed reasoning levels, persistent reasoning and audio input. See the [pricing rules](docs/CONFIGURATION.md#gpt-63-astra-计费) for the long-context threshold and Codex subscription policy. See [background responses](docs/API.md#responses-后台任务) for opt-in HTTP job creation, retrieval, stream resumption and cancellation.

All public endpoints are available under `/v1/*` and also as prefixless routes (for clients whose `base_url` already omits `/v1`). Codex native passthrough is also exposed under `/backend-api/codex/*`.

| Endpoint | Protocol / Purpose |
| --- | --- |
| `POST /v1/chat/completions` | OpenAI Chat Completions (streaming SSE & JSON) |
| `POST /v1/responses` | OpenAI Responses API (streaming SSE, JSON, `previous_response_id`) |
| `GET /v1/responses` | Native Responses WebSocket (`response.create`, `response.interrupt`) |
| `POST /v1/responses/compact` | Context compaction endpoint |
| `POST /v1/messages` | Anthropic Messages API (native Claude passthrough or Codex/Kiro bridge) |
| `POST /v1/images/generations` · `/v1/images/edits` | Synchronous image generation & editing (`gpt-image-*`, `grok-imagine`) |
| `POST /v1/images/jobs` · `GET /v1/images/jobs/:id` | Asynchronous image generation jobs & asset downloads |
| `POST /v1/videos/generations` · `/edits` · `/extensions` | Grok Imagine async video workflows (`GET /v1/videos/:id`, `/content` with Range) |
| `POST /v1/messages/count_tokens` · `/v1/responses/input_tokens` | Local token estimation compatibility endpoints |
| `GET /v1/models` | OpenAI model list (or Codex client manifest when `client_version` is sent) |
| `GET /health` | Service health check |

> Full request/response schemas, pricing, error codes, and rate-limit semantics are documented in [docs/API.md](docs/API.md) and [docs/USAGE.md](docs/USAGE.md).

<details>
<summary>Quick Admin API examples: adding accounts & OAuth PKCE</summary>

All `/api/admin/*` endpoints authenticate with `X-Admin-Key: <ADMIN_SECRET>`.

```bash
# Add Refresh Token account(s) (newline-separated for batch, up to 100 per request)
curl -X POST http://localhost:8080/api/admin/accounts \
  -H "X-Admin-Key: your-admin-secret" \
  -H "Content-Type: application/json" \
  -d '{"name": "my-account", "refresh_token": "rt_xxxxxxxxxxxx"}'

# Add Access Token (AT-only) account(s)
curl -X POST http://localhost:8080/api/admin/accounts/at \
  -H "X-Admin-Key: your-admin-secret" \
  -H "Content-Type: application/json" \
  -d '{"name": "my-at", "access_token": "eyJhbGciOiJSUzI1NiIs..."}'

# Batch file import (format: txt | json | at_txt; automatic deduplication)
curl -X POST http://localhost:8080/api/admin/accounts/import \
  -H "X-Admin-Key: your-admin-secret" \
  -F "file=@tokens.txt" \
  -F "format=txt"

# OAuth PKCE: Step 1 — generate auth URL; Step 2 — exchange callback code
curl -X POST http://localhost:8080/api/admin/oauth/generate-auth-url \
  -H "X-Admin-Key: your-admin-secret" -H "Content-Type: application/json" -d '{}'
curl -X POST http://localhost:8080/api/admin/oauth/exchange-code \
  -H "X-Admin-Key: your-admin-secret" -H "Content-Type: application/json" \
  -d '{"session_id": "...", "code": "...", "state": "..."}'
```

</details>

---

## Admin Console

Visit `/admin/` for the built-in management dashboard, plus standalone API-key-scoped portals for end users:

| Section | Path | Purpose |
| --- | --- | --- |
| **Dashboard** | `/admin/` | Overview KPIs, request & latency trends, token breakdown, model rankings |
| **Accounts (Multi-Channel)** | `/admin/accounts` *(+ `/claude`, `/grok`, `/antigravity`, `/kiro`, `/opencode`)* | Import, OAuth sign-in, testing, batch operations, credit flags, scheduler state |
| **API Keys** | `/admin/api-keys` | Key lifecycle, channel/model/group scoping, USD quotas, weekly model request budgets |
| **Proxies** | `/admin/proxies` | Managed proxy pool, sticky bindings, Resin egress status, connectivity checks |
| **Image Studio** | `/admin/images/studio` | Text-to-image, image-to-image, prompt templates, async job history, server gallery |
| **Intelligence & Quality Checks** | `/admin/intelligence-check` · `/admin/quality-test` | Automated degradation checks with auto-actions; side-by-side HTML/SVG pelican quality tests |
| **Prompt Filter & Payload Rules** | `/admin/prompt-filter/overview` · `/admin/payload-rules/editor` | Guardrail rules, audit hit logs, JSON request body override/default rules |
| **Usage & Model Pricing** | `/admin/usage` · `/admin/model-pricing` | Request logs, cost analytics, automated official model & price sync, per-image pricing |
| **Operations & Monitoring** | `/admin/ops/overview` · `/ops/scheduler` · `/ops/runtime` · `/ops/errors` · `/admin/channel-monitor` | Scheduler board, response-context cache metrics, Go heap/GC, error diagnostics, channel health |
| **Settings & Built-in Docs** | `/admin/settings` · `/admin/docs` | Runtime parameters, global upstream request header overrides, response-context budgets, interactive client integration guide & API reference |
| **Standalone User Portals** | `/image-studio` · `/key-usage` · `/account-portal` | Non-admin portals for teammates using their own API keys (image generation, quota lookup, account submission) |

---

## Configuration & Security Model

Codex2API separates infrastructure configuration (`.env` / environment variables) from business runtime settings (stored in the `SystemSettings` database table and editable live in `/admin/settings`).

### Core Environment Variables

> See [docs/CONFIGURATION.md](docs/CONFIGURATION.md) for the complete reference, including Responses context cache budgets, WebSocket pools, continuous retry policies, and model/price auto-sync.

| Variable | Default | Description |
| --- | --- | --- |
| `CODEX_PORT` | `8080` | HTTP listen port |
| `BIND_HOST` | `0.0.0.0` (PG) / `127.0.0.1` (SQLite) | Docker host interface bind address |
| `ADMIN_SECRET` | — | Admin console secret (overrides database `AdminSecret`) |
| `CODEX_ALLOW_ANONYMOUS` | `false` | Set `true` only for trusted private tests to allow `/v1/*` when no API keys exist |
| `CODEX_MAX_REQUEST_BODY_SIZE_MB` | `48` | Max HTTP request body size (MiB) |
| `DATABASE_DRIVER` | `postgres` | `postgres` or `sqlite` |
| `DATABASE_HOST` / `PORT` / `USER` / `PASSWORD` / `NAME` | — | PostgreSQL connection parameters (`DATABASE_SSLMODE` defaults to `disable`) |
| `DATABASE_PATH` | — | SQLite file path when `DATABASE_DRIVER=sqlite` (e.g. `/data/codex2api.db`) |
| `CACHE_DRIVER` | `redis` | `redis` or `memory` |
| `REDIS_ADDR` / `USERNAME` / `PASSWORD` / `DB` / `TLS` | — | Redis connection (`rediss://...` recommended for managed TLS Redis such as Aiven/Upstash) |
| `TZ` | `UTC` | Container/runtime timezone (e.g. `Asia/Shanghai`) |
| `CODEX_LANG` | `zh` | Language for server logs and API error/status messages: `zh`, `zh-TW`, `en` or `ja`. The admin UI asks for its own UI language per request (`X-Codex-Lang`); downstream API clients opt in with `X-Codex-Lang` (`Accept-Language` is ignored for API responses). Untranslated messages fall back to Chinese (`ja` falls back to English first) |

### Authentication Priority

- **Public API (`/v1/*`)**: Authenticated by API keys created in the admin console (`Authorization: Bearer <key>`, or `x-api-key` for `/v1/messages`). **Closed by default**—when no API key exists, `/v1/*` rejects requests unless `CODEX_ALLOW_ANONYMOUS=true` is explicitly set (async image jobs always require a valid API key).
- **Admin Console (`/admin` & `/api/admin/*`)**:
  1. `ADMIN_SECRET` environment variable takes highest precedence.
  2. Falls back to `SystemSettings.AdminSecret` in the database.
  3. If neither is configured, `/admin` opens the **first-run setup wizard**, which requires the one-time per-process bootstrap token logged on startup (`docker compose logs codex2api | grep "bootstrap token"`).

---

## Documentation

Browse the full documentation index in [docs/README.md](docs/README.md):

| Document | Audience & Topics |
| --- | --- |
| [Usage Guide (`docs/USAGE.md`)](docs/USAGE.md) | First-time client onboarding (Codex CLI, Claude Code, SDKs), streaming, media jobs, error matrix |
| [Deployment Guide (`docs/DEPLOYMENT.md`)](docs/DEPLOYMENT.md) | `deploy.sh`, Docker Compose modes, Nginx reverse proxy, Render deployment, upgrade & backup/restore |
| [Configuration Guide (`docs/CONFIGURATION.md`)](docs/CONFIGURATION.md) | All env vars, database settings, Responses context cache budgets, scheduler & retry policies, weekly model budgets |
| [API Reference (`docs/API.md`)](docs/API.md) | Complete public & admin API specification, schemas, error codes, rate limits |
| [Architecture (`docs/ARCHITECTURE.md`)](docs/ARCHITECTURE.md) | System architecture, multi-channel routing, scheduler algorithm, storage & security design |
| [Troubleshooting (`docs/TROUBLESHOOTING.md`)](docs/TROUBLESHOOTING.md) | Diagnostics, common failure playbooks, token refresh recovery, WS 1009, performance tuning |
| [Antigravity Integration (`docs/ANTIGRAVITY.md`)](docs/ANTIGRAVITY.md) | Google OAuth & experimental API Key channel, models, security risks, certification checklist |
| [Kiro Integration (`docs/KIRO.md`)](docs/KIRO.md) | Kiro credential formats, sign-in flows, protocol bridge, credit & catalog sync |
| [Codex Multi-Agent v2 (`docs/CODEX_MULTI_AGENT_V2_COMPAT.md`)](docs/CODEX_MULTI_AGENT_V2_COMPAT.md) | Opt-in compatibility for third-party subagents, rollout & rollback |
| [Contributing (`docs/CONTRIBUTING.md`)](docs/CONTRIBUTING.md) | Development workflow, Go/TypeScript standards, testing & PR checklist |

---

## Upgrade & Local Development

### Upgrading Docker Deployments

Back up your database before upgrading, then pull and recreate in place (avoid `docker compose down` during normal upgrades so named volumes remain intact):

```bash
# 1. Backup PostgreSQL
docker exec codex2api-postgres pg_dump -U codex2api codex2api > backup_$(date +%Y%m%d_%H%M%S).sql

# 2. Pull and rolling restart
git pull && docker compose pull && docker compose up -d && docker compose logs -f codex2api
```

### Local Development

Prerequisites: **Go 1.26.12+**, **Node.js 22.12+**.

```bash
# Build embedded frontend (required before first `go run .`)
cp .env.example .env
cd frontend && npm ci && npm run build && cd ..

# Run backend
go run .
```

For frontend hot-reload development (Vite proxies `/api`, `/v1`, and `/health` to `:8080`, served at `http://localhost:5173/admin/`):

```bash
cd frontend && npm run dev
```

<details>
<summary>Project Structure & Manual Versioned Builds</summary>

```text
codex2api/
├── main.go                          # Application entrypoint & embedded SPA mount
├── deploy.sh                        # Interactive 6-step deployment script
├── Dockerfile                       # Multi-stage Go + Vite container build
├── docker-compose.yml               # Production PostgreSQL + Redis (prebuilt image)
├── docker-compose.local.yml         # Production stack (local source build)
├── docker-compose.sqlite.yml        # Lightweight single-container SQLite (prebuilt image)
├── docker-compose.sqlite.local.yml  # Lightweight SQLite (local source build)
├── .env.example / .env.sqlite.example
├── admin/                           # Admin REST API, accounts, usage, ops, settings
├── api/                             # Shared API middleware, errors, validation
├── auth/                            # Multi-channel account pools, scheduler, proxy pool
├── cache/                           # Redis & in-memory cache drivers
├── config/                          # Environment configuration loader
├── database/                        # PostgreSQL & SQLite repositories and migrations
├── internal/                        # Shared internal utilities & version metadata
├── proxy/                           # Public gateway handlers, protocol bridges, streaming
├── security/                        # Prompt filtering, audit logging, redaction
├── frontend/                        # React 19 + Vite 8 + Tailwind 4 admin console
│   ├── src/pages/                   # Dashboard, Accounts, API Keys, Studio, Ops, Settings, Docs...
│   ├── src/components/              # Reusable UI components
│   ├── src/locales/                 # zh / en i18n bundles
│   └── vite.config.js               # Vite & dev proxy configuration
└── docs/                            # User, operator, and architecture documentation
```

For manual binary builds, pass the same version to both frontend (`VITE_APP_VERSION`) and Go (`-ldflags '-X github.com/codex2api/internal/version.Version=...'`), building `frontend/` first so `go:embed` embeds matching assets.

</details>

---

## Community

- **QQ Group**: [Join the "codex2api" group chat](https://qun.qq.com/universal-share/share?ac=1&authKey=6vwawW4MeqdACT7PajnHlf2lLkjfuNXEMSos67l9FBiAJ8t%2BKeaXJXB0dgsnhFa1&busi_data=eyJncm91cENvZGUiOiI4MTY3Mzk4NDIiLCJ0b2tlbiI6ImU1YW1KR3dNaXZoUXZDUWpYTWVncmdmMXhQV1RwQ21tbEhkdjB5VW45aWVPSjhFM2grMkRHNGdhWnhEU29oS08iLCJ1aW4iOiIxMTYzNDc2OTQ5In0%3D&data=adSomD6r40Al25rBr8PocFCKumQR5oxi1kq5jXjXxeJ49Z5cj4QLzbNf6vfIQKWMORrJntrZtcoyQuHg2ksUeA&svctype=4&tempid=h5_group_info) (Group ID: `816739842`)
- **Telegram**: [Join the Telegram group](https://t.me/+9hJAA3ZWQxxmMzE5)

---

## Disclaimer & License

- This project is intended for learning, research, and technical exchange only.
- Licensed under the `MIT License`.
- Provided "as is" without warranty of any kind; production usage is at your own risk.

---

## Star History

<a href="https://star-history.dera.page/#james-6-23/codex2api&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://star-history.dera.page/svg?repos=james-6-23/codex2api&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://star-history.dera.page/svg?repos=james-6-23/codex2api&type=Date" />
    <img alt="Star History Chart" src="https://star-history.dera.page/svg?repos=james-6-23/codex2api&type=Date" />
  </picture>
</a>

---

## Links

- [LINUX DO](https://linux.do/)
