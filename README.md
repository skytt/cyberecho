# CyberEcho

**English** | [简体中文](./README.zh-CN.md)

An open-source, self-hosted **Tesla vehicle data collection and analytics platform** built with a **Go backend** (`api` + `collector`) and a **WeChat Mini Program** frontend.

Inspired by TeslaMate's PostgreSQL data model and state machine, CyberEcho rewrites the ingestion and API layers in Go with an **embedded Tesla Fleet Telemetry server** (WebSocket + Protobuf + mTLS) and **local JWS signing** — no standalone Vehicle Command Proxy required.

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-blue.svg)](./LICENSE)

## Screenshots

<table>
  <tr>
    <td align="center"><img src="./docs/images/overview.png" width="190" alt="Overview"/><br/><sub><b>Overview</b></sub></td>
    <td align="center"><img src="./docs/images/drives-list.png" width="190" alt="Drives"/><br/><sub><b>Drive History</b></sub></td>
    <td align="center"><img src="./docs/images/battery-charges.png" width="190" alt="Battery & Charges"/><br/><sub><b>Battery & Charges</b></sub></td>
    <td align="center"><img src="./docs/images/settings.png" width="190" alt="Settings"/><br/><sub><b>Settings</b></sub></td>
  </tr>
  <tr>
    <td align="center"><img src="./docs/images/drive-detail-map.png" width="190" alt="Drive Route & Energy"/><br/><sub><b>Route & Energy</b></sub></td>
    <td align="center"><img src="./docs/images/drive-detail-charts.png" width="190" alt="Speed & Power Charts"/><br/><sub><b>Speed & Power Charts</b></sub></td>
    <td align="center"><img src="./docs/images/drive-detail-tpms.png" width="190" alt="TPMS Trends"/><br/><sub><b>TPMS Trends</b></sub></td>
    <td align="center"><img src="./docs/images/charge-detail.png" width="190" alt="Charge Detail"/><br/><sub><b>Charging Curve</b></sub></td>
  </tr>
</table>

## Key Features

- **Fault-Isolated Dual Processes**: `collector` (ingestion & state machine) and `api` (HTTP API) run as independent processes coordinated solely via PostgreSQL `NOTIFY/LISTEN`.
- **Embedded Tesla Fleet Telemetry**: Built-in TLS WebSocket receiver inside `collector` parsing 44 Protobuf telemetry fields, merging partial updates per vehicle, and automatically falling back to REST polling on disconnect.
- **Proxyless JWS Configuration**: Signs `fleet_telemetry_config_jws` locally (`Tesla.SS256` Schnorr/P-256 via Tesla's official `vehicle-command` SDK), eliminating the need to deploy a separate Vehicle Command HTTP Proxy.
- **Multi-Region & Dual API Support**: Separate `cn` / `global` Fleet API configuration with Owner API compatibility fallback.
- **Rich Trip & Charging Analytics**: Automatic merging of consecutive drives within 5 minutes, separate DC/AC charging energy accounting, automatic charge cost calculation, battery module temperature tracking, reverse geocoding (Amap / Tencent Maps), and geofences.
- **WeChat Mini Program Frontend**: Built with TypeScript, Less, and AntV F2 — covering live vehicle overview, trip maps with speed/power charts, charging curves & cost editing, efficiency/mileage stats, geofences, and Tesla OAuth + Virtual Key pairing flows.

## Architecture

```text
               Tesla Fleet Telemetry (WebSocket + Protobuf + mTLS)
                                       │
┌──────────────────────────────────────▼───┐          ┌─────────────────────────┐
│            cyberecho-collector           │          │      cyberecho-api      │
│                                          │   PG     │                         │
│ • VehicleManager (per-car goroutine)     │◀─NOTIFY──│ • Hertz HTTP Handlers   │
│ • Unified State Machine                  │          │ • WeChat Login & JWT    │
│ • Fleet Telemetry WS Server (embedded)   │          │ • Tesla OAuth & Pairing │
│ • Accumulator + Automatic REST Fallback  │          │ • Drives / Charges API  │
└────────────────────┬─────────────────────┘          └────────────┬────────────┘
                     │                                             │
                     └──────────────────────┬──────────────────────┘
                                            ▼
                                       PostgreSQL
                                            ▲
                                            │ HTTPS
                                   ┌────────┴────────┐
                                   │  WeChat Miniapp │
                                   │   (miniapp/)    │
                                   └─────────────────┘
```

For full state machine rules, database schema, and API details, see [docs/architecture.md](./docs/architecture.md).

## Repository Structure

```text
cyberecho/
├── server/                 # Go backend (api + collector binaries)
│   ├── biz/                # Hertz routers, handlers, and generated proto models
│   ├── cmd/                # Entry points for api and collector
│   ├── config/             # Example configuration (config.example.yaml)
│   ├── idl/                # Protobuf API definitions
│   ├── internal/           # State machine, Fleet Telemetry, Tesla API, repo, services
│   ├── migrations/         # PostgreSQL SQL migrations
│   ├── scripts/            # Utility CLIs (local seed, address backfill, telemetry config)
│   ├── Dockerfile          # Multi-stage build (collector / api)
│   └── Makefile            # Build, test, vet, and proto codegen commands
├── miniapp/                # WeChat Mini Program source (TypeScript + Less + AntV F2)
├── deploy/                 # Self-hosted Docker Compose & .env template
├── docs/                   # Architecture and Tesla Fleet setup guides
└── LICENSE                 # GNU AGPL-3.0
```

## Quick Start

### 1. Prepare Server Configuration

```bash
cp server/config/config.example.yaml server/config/config.yaml
cp deploy/.env.example deploy/.env
```

Edit `server/config/config.yaml` and configure at least:

- `database.url`: PostgreSQL connection string
- `encryption_key`: 64-character hex string (`openssl rand -hex 32`) for encrypting stored Tesla tokens
- `jwt_secret`: Secret key for JWT signing
- `wechat.app_id` / `wechat.app_secret`: WeChat Mini Program credentials (optional if testing locally with the `seed` tool)
- `tesla_fleet`: Per-region (`cn` / `global`) Tesla Developer app credentials and ECDSA P-256 key paths (see [docs/tesla-fleet-setup.md](./docs/tesla-fleet-setup.md))
- `geocoding` (optional): Amap or Tencent Maps reverse geocoding key

### 2. Start PostgreSQL & Run Migrations

Start PostgreSQL via Docker Compose (or point to an existing PostgreSQL 16+ instance):

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
```

Apply the `.up.sql` migrations under `server/migrations/` in order:

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cyberecho?sslmode=disable"
for f in server/migrations/*.up.sql; do
  psql "$DATABASE_URL" -f "$f"
done
```

### 3. Run the Backend

**Option A: Docker Compose (recommended for self-hosting)**

```bash
docker compose -f deploy/docker-compose.yml up -d --build
```

**Option B: Run locally with Go**

```bash
cd server
make test
go run ./cmd/api
# In a second terminal:
go run ./cmd/collector
```

For local API testing without WeChat login, or binding via Owner API `refresh_token`:

```bash
cd server
go run ./scripts/seed -jwt
go run ./scripts/seed -bind -token <tesla_refresh_token> -region cn -user 1
```

### 4. Run the WeChat Mini Program

1. Install dependencies:
   ```bash
   cd miniapp
   npm install
   ```
2. Update `baseUrl` in `miniapp/config/config.ts` (`http://localhost:8080` for local development, or your HTTPS API domain for production).
3. Open `miniapp/` in **WeChat DevTools** and replace `appid` in `project.config.json` with your Mini Program AppID (or keep the test mode for local preview).
4. Run **Tools → Build npm** in WeChat DevTools to compile and preview.

## Tesla Fleet API & Telemetry Setup

Setting up Tesla Fleet API requires generating an ECDSA P-256 key pair, hosting `.well-known/appspecific/com.tesla.3p.public-key.pem`, registering your partner domain, pairing the Virtual Key, and exposing the Telemetry TLS/mTLS endpoint. Follow the step-by-step guide:

- [docs/tesla-fleet-setup.md](./docs/tesla-fleet-setup.md)

## Documentation

- [docs/architecture.md](./docs/architecture.md): System architecture, data model, unified state machine, and API overview
- [docs/tesla-fleet-setup.md](./docs/tesla-fleet-setup.md): End-to-end Tesla Fleet API & Fleet Telemetry setup and troubleshooting

## License

This project is licensed under the **[GNU Affero General Public License v3.0 (AGPL-3.0)](./LICENSE)**.

- Personal self-hosting, learning, and pull requests are welcome.
- If you modify this software and provide it as a network service (e.g., hosted SaaS or commercial Mini Program backend), you must make the complete corresponding source code available under AGPL-3.0.
