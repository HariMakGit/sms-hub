# SMS Hub — Runbook

Quick reference for starting, stopping, and verifying the platform locally.

---

## Prerequisites

| Tool | Version | Install |
|---|---|---|
| Docker Desktop | Latest | https://www.docker.com/products/docker-desktop — allocate **10 GB RAM** in Settings → Resources |
| Git | Any | Pre-installed on most systems |
| Node.js | 22 LTS | https://nodejs.org (only needed for portal-frontend local dev) |

> No local Go or .NET SDK required — all compilation runs inside Docker containers.

---

## One-Time Setup

```bash
# Clone the repo
git clone https://github.com/HariMakGit/sms-hub.git
cd sms-hub
```

---

## Starting the Stack

Profiles are cumulative — each higher profile includes all services from the lower ones.

### Profile: `core` — Minimal messaging pipeline (~10 services)

```bash
docker compose -f docker-compose.local.yml --profile core up -d
```

Starts: **Infrastructure** (Pulsar, PostgreSQL, Valkey, OpenBao, Prometheus, Grafana, ClickHouse) + carrier-simulator + config-service + smpp-gateway + routing-engine + delivery-manager + cdr-generator + http-gateway + fraud-detection + sandbox-service + metrics-aggregator

### Profile: `billing` — Core + billing & self-service (~17 services)

```bash
docker compose -f docker-compose.local.yml --profile billing up -d
```

Adds: billing-api + sender-id-manager + mnp-service + short-code-manager + campaign-service + payment-service + analytics-api

### Profile: `portal` — Billing + customer portal (~19 services)

```bash
docker compose -f docker-compose.local.yml --profile portal up -d
```

Adds: auth-service + portal-frontend

### Profile: `security` — Billing + security services (~21 services)

```bash
docker compose -f docker-compose.local.yml --profile security up -d
```

Adds: sms-firewall + noc-backend + compliance-engine + number-intelligence + revenue-assurance + auth-service + portal-frontend

### Profile: `full-local` — All 30 services

```bash
docker compose -f docker-compose.local.yml --profile full-local up -d
```

Adds everything above + whatsapp-gateway + rcs-gateway + viber-gateway + telegram-gateway + diameter-gateway + ss7-gateway + carrier-firewall

---

## Stopping the Stack

```bash
# Stop all containers (preserves volumes/data)
docker compose -f docker-compose.local.yml down

# Stop and delete all data volumes (full reset)
docker compose -f docker-compose.local.yml down -v
```

---

## Checking Health

```bash
# See all running containers and their status
docker compose -f docker-compose.local.yml ps

# Follow logs for a specific service
docker compose -f docker-compose.local.yml logs -f smpp-gateway

# Follow logs for multiple services
docker compose -f docker-compose.local.yml logs -f routing-engine delivery-manager cdr-generator
```

### Quick health-check all HTTP services

```bash
# Core services
curl -s http://localhost:8083/health   # smpp-gateway
curl -s http://localhost:8084/health   # routing-engine
curl -s http://localhost:8085/health   # delivery-manager
curl -s http://localhost:8086/health   # cdr-generator
curl -s http://localhost:8087/health   # config-service
curl -s http://localhost:8090/health   # http-gateway
curl -s http://localhost:8093/health   # fraud-detection
curl -s http://localhost:8098/health   # sandbox-service
curl -s http://localhost:8104/health   # metrics-aggregator

# Billing services
curl -s http://localhost:8088/health   # billing-api
curl -s http://localhost:8091/health   # sender-id-manager
curl -s http://localhost:8092/health   # mnp-service
curl -s http://localhost:8094/health   # campaign-service
curl -s http://localhost:8095/health   # short-code-manager
curl -s http://localhost:8096/health   # analytics-api
curl -s http://localhost:8097/health   # payment-service

# Portal services
curl -s http://localhost:8089/health   # auth-service

# Security services
curl -s http://localhost:8099/health   # sms-firewall
curl -s http://localhost:8100/health   # noc-backend
curl -s http://localhost:8101/health   # compliance-engine
curl -s http://localhost:8102/health   # number-intelligence
curl -s http://localhost:8103/health   # revenue-assurance

# Phase 5 carrier interconnect
curl -s http://localhost:8109/health   # diameter-gateway
curl -s http://localhost:8110/health   # ss7-gateway
curl -s http://localhost:8111/health   # carrier-firewall
```

---

## Service URLs

### Observability

| Service | URL | Credentials |
|---|---|---|
| Grafana | http://localhost:3001 | admin / admin |
| Prometheus | http://localhost:9090 | — |
| Pulsar Admin | http://localhost:8081 | — |

### Customer Portal

| Service | URL |
|---|---|
| Portal Frontend | http://localhost:5173 |
| Auth Service API | http://localhost:8089 |

Default admin account (seeded on first start):
- Email: `admin@smshub.local`
- Password: `ChangeMe123!`

### Infrastructure

| Service | Host:Port | Notes |
|---|---|---|
| PostgreSQL | localhost:5432 | DB: smshub_dev, User: postgres, Pass: dev_password |
| Valkey (Redis) | localhost:6379 | — |
| OpenBao (Vault) | http://localhost:8200 | Token: dev-root-token |
| ClickHouse HTTP | http://localhost:8123 | DB: smshub_metrics |
| ClickHouse native | localhost:9000 | — |

### SMPP Endpoints

| Service | Host:Port | System ID | Password |
|---|---|---|---|
| carrier-simulator | localhost:2775 | simulator | password |
| smpp-gateway (ingress) | localhost:2776 | testclient | password |
| sandbox-service | localhost:2777 | sandbox | password |

---

## Sending a Test Message (HTTP API)

```bash
# Send a single SMS via http-gateway
curl -s -X POST http://localhost:8090/v2/messages \
  -H "Content-Type: application/json" \
  -d '{
    "source_addr": "TestSender",
    "destination_addr": "66812345678",
    "message_text": "Hello from SMS Hub!"
  }' | jq .

# Check the CDR was written
curl -s "http://localhost:8086/cdrs/<message_uuid_from_above>" | jq .
```

---

## Sending a Test Message (SMPP)

Use any SMPP client (e.g. SMPP Simulator, gosmpp test client) with:

```
Host:      localhost
Port:      2776
System ID: testclient
Password:  password
```

---

## Portal-Frontend Local Dev (without Docker)

```bash
cd services/portal-frontend

# First time — use npm install (no package-lock.json yet)
# Run from a native Windows terminal, NOT via Claude Code tools
npm install --strict-ssl=false

# Start Vite dev server (proxies /api/* to backend ports)
npm run dev
# Open http://localhost:5173
```

> **Note:** Always run npm commands from a native Windows terminal. Running via bash/WSL installs the wrong esbuild binary for Windows.

---

## Building Individual Services

From within any service directory:

```bash
# Go services
make tidy    # go mod tidy
make vet     # go vet
make test    # go test ./...
make build   # docker build

# .NET services
make build   # docker build

# Frontend
make install  # npm ci (requires package-lock.json)
make build    # npm run build
make lint     # npm run lint
```

Run a single Go test package without a local Go installation:

```bash
docker run --rm -v "$(pwd):/workspace" -w /workspace golang:1.23-alpine \
  sh -c "go mod tidy && go test ./internal/rules/..."
```

---

## Startup Order Notes

Docker Compose handles dependencies automatically via `depends_on` + health checks. The slowest services to start:

1. **Pulsar** — takes 30–60 s to become healthy (large JVM warm-up)
2. **PostgreSQL** — 5–10 s
3. **ClickHouse** — 10–20 s
4. **Go services** — retry Pulsar connection every 5 s for up to 150 s; they will come up automatically once Pulsar is healthy

If a service exits at startup, it's almost always waiting for Pulsar. Wait 60 s after `up -d` and run:

```bash
docker compose -f docker-compose.local.yml ps
```

All services should show `Up` or `Up (healthy)`.

---

## Environment Variables Reference (Key Overrides)

| Variable | Default | Service | Purpose |
|---|---|---|---|
| `CARRIER_CREDENTIALS` | carrier-simulator | delivery-manager | JSON array of real carrier SMPP creds |
| `ROUTES_JSON` | built-in default | routing-engine | Override routing table without config-service |
| `AUTH_SERVICE_URL` | "" (bypass) | http-gateway | Set to `http://auth-service:8080` to enforce API key auth |
| `WA_ACCESS_TOKEN` | "" (mock) | whatsapp-gateway | Meta WhatsApp API token |
| `RCS_API_KEY` | "" (mock) | rcs-gateway | Google RCS API key |
| `VIBER_AUTH_TOKEN` | "" (mock) | viber-gateway | Viber bot auth token |
| `TELEGRAM_BOT_TOKEN` | "" (mock) | telegram-gateway | Telegram bot token |
| `DIAMETER_ORIGIN_HOST` | "" (mock) | diameter-gateway | Set to activate real Diameter TCP listener |
| `SS7_POINT_CODE` | "" (mock) | ss7-gateway | Set to activate real M3UA TCP listener |
| `JWT_SECRET` | dev-jwt-secret... | auth-service | **Change before any production use** |
| `SEED_ADMIN_PASSWORD` | ChangeMe123! | auth-service | **Change before any production use** |
