# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository Overview

Enterprise A2P SMS messaging hub — a multi-service platform for receiving, routing, and delivering messages via SMPP, HTTP, OTT channels, and direct MNO carrier interconnect. Stack: Go 1.23 (telecom services), ASP.NET Core 9 (business services), React 19 + Vite 6 (frontend). Local orchestration via Docker Compose; production targets Kubernetes with Helm + ArgoCD + OpenTofu.

All 30 services across 5 phases are coded. The authoritative 24-month build plan lives at `C:\Users\Haresh.Makwana\.claude\plans\want-to-build-messaging-declarative-crane.md`.

**Other reference docs in repo root:**
- `RUNBOOK.md` — step-by-step startup guide, health-check URLs, SMPP test commands
- `FRONTEND_PLAN.md` — 9-phase portal frontend build plan (Phase 1 done, Phases 2–9 pending)

## First-Time Setup

**Go services have no `go.sum` files committed.** Before any `make build` or `make test` will succeed, run `make tidy` inside each service directory to generate `go.sum`. One-liner for all Go services:

```bash
for svc in services/smpp-gateway services/routing-engine services/delivery-manager \
  services/cdr-generator services/http-gateway services/fraud-detection \
  services/sandbox-service services/sms-firewall services/number-intelligence \
  services/metrics-aggregator services/whatsapp-gateway services/rcs-gateway \
  services/viber-gateway services/telegram-gateway services/diameter-gateway \
  services/ss7-gateway services/carrier-firewall; do
  (cd "$svc" && make tidy)
done
```

**Behind a Zscaler (or other TLS-inspection) proxy:** `make tidy` runs inside `golang:1.23-alpine` which does not trust your corporate CA. The container will fail with `x509: certificate signed by unknown authority` or `unexpected EOF`. Work around it by running `go mod tidy` directly with the Zscaler root cert injected:

```powershell
# 1. Export Zscaler root CA once
$zsCert = Get-ChildItem Cert:\LocalMachine\Root | Where-Object { $_.Subject -like "*Zscaler Root CA*" } | Select-Object -First 1
$pem = "-----BEGIN CERTIFICATE-----`n" + [Convert]::ToBase64String($zsCert.GetRawCertData(), [System.Base64FormattingOptions]::InsertLineBreaks) + "`n-----END CERTIFICATE-----"
[System.IO.File]::WriteAllText("$pwd\zscaler-root-ca.crt", $pem)

# 2. Tidy all 17 services (uses shared module cache volume for speed)
docker volume create go-mod-cache
$base = $pwd; $certFile = "$base\zscaler-root-ca.crt"
foreach ($svc in @("smpp-gateway","routing-engine","delivery-manager","cdr-generator","http-gateway",
  "fraud-detection","sandbox-service","sms-firewall","number-intelligence","metrics-aggregator",
  "whatsapp-gateway","rcs-gateway","viber-gateway","telegram-gateway","diameter-gateway",
  "ss7-gateway","carrier-firewall")) {
  $svcPath = "$base\services\$svc"
  docker run --rm -v "${svcPath}:/workspace" -v "${certFile}:/usr/local/share/ca-certificates/zscaler.crt" `
    -v "go-mod-cache:/root/go/pkg/mod" -w /workspace -e GONOSUMDB="*" `
    -e GOPROXY="https://proxy.golang.org|direct" golang:1.23-alpine `
    sh -c "update-ca-certificates 2>/dev/null && apk add --no-cache git 2>/dev/null && go mod tidy"
  Write-Host "$svc: $LASTEXITCODE"
}
Remove-Item zscaler-root-ca.crt -Force
```

## Build and Test Commands

**No local Go or .NET toolchain required.** All compilation runs inside throwaway Docker containers.

### Go services

From within the service directory (e.g. `services/smpp-gateway`):

```bash
make tidy     # go mod tidy — generates go.sum; required on first run
make vet      # go mod tidy && go vet ./...
make test     # go mod tidy && go test ./...
make build    # docker build -t smshub/<service>:local .
make up       # docker compose --profile <profile> up -d --build <service>
make down     # docker compose down
make logs     # docker compose logs -f <service>
```

Run a single Go test package without local Go:
```bash
docker run --rm -v "$(pwd):/workspace" -w /workspace golang:1.23-alpine \
  sh -c "go mod tidy && go test ./internal/rules/..."
```

### .NET services

```bash
make build    # docker build -t smshub/<service>:local .
make up       # docker compose --profile <core|billing|portal|security|full-local> up -d --build <service>
```

### Frontend (portal-frontend)

```bash
make dev            # npm run dev  (Vite dev server, proxies /api/* to backend ports)
make build          # npm run build
make lint           # npm run lint
make docker-build   # builds smshub/portal-frontend:latest
```

**Windows note:** `make install` runs `npm ci` which requires a `package-lock.json` (not committed). On Windows, always run npm commands from a **native Windows terminal** — never via the Bash tool, which installs a Linux esbuild binary that Vite cannot use. Use `--strict-ssl=false` if behind a corporate proxy:
```
npm install --strict-ssl=false
```

### Running the full local stack

```bash
# Core — infra + config-service + smpp-gateway + routing-engine + delivery-manager + cdr-generator + http-gateway + fraud-detection + sandbox-service + metrics-aggregator
docker compose -f docker-compose.local.yml --profile core up -d

# + billing-api + sender-id-manager + mnp-service + short-code-manager + campaign-service + payment-service + analytics-api:
docker compose -f docker-compose.local.yml --profile billing up -d

# + auth-service + portal-frontend:
docker compose -f docker-compose.local.yml --profile portal up -d

# + sms-firewall + noc-backend + compliance-engine + number-intelligence + revenue-assurance + auth-service + portal-frontend:
docker compose -f docker-compose.local.yml --profile security up -d

# All 30 services + OTT gateways + carrier interconnect:
docker compose -f docker-compose.local.yml --profile full-local up -d
```

Infrastructure (Pulsar, PostgreSQL, Valkey, OpenBao, Prometheus, Grafana, ClickHouse) starts with every profile. Pulsar takes 30–60 s to become healthy; all Go services retry the connection automatically.

## Message Flow Architecture

### Main SMS pipeline

```
ESME client              REST client / campaign-service
  ↓ SMPP :2775               ↓ HTTP :8090
smpp-gateway            http-gateway
  └──────────────────────────┘
           ↓ ingest.smpp.raw (Pulsar)
           ├── fraud-detection ──► fraud.decisions
           ├── sms-firewall ──► sms.filtered (optional filtered copy)
           └── routing-engine
                    ↓ routing.decisions (Pulsar)
               delivery-manager ──► carrier SMPP :2775
                    ↓                         │ DLR
               delivery.dlr (Pulsar) ◄────────┘
                 │        │
          cdr-generator  billing-api
          (cdrs table)   (billing_records)
                 │
          smpp-gateway DLR dispatcher
          (deliver_sm back to ESME)
```

### Phase 5 carrier interconnect path

```
MNO --[Diameter :3868]--> diameter-gateway ─┐
MNO --[M3UA :2905]------> ss7-gateway       ├──► carrier.ingress.raw (Pulsar)
                                             └──► carrier-firewall ──► ingest.smpp.raw
```

### Key Pulsar topics

| Topic | Producer(s) | Consumer(s) |
|---|---|---|
| `ingest.smpp.raw` | smpp-gateway, http-gateway, carrier-firewall, OTT gateways | routing-engine, fraud-detection, sms-firewall, cdr-generator |
| `routing.decisions` | routing-engine | delivery-manager |
| `delivery.dlr` | delivery-manager | cdr-generator, billing-api |
| `fraud.decisions` | fraud-detection | (observability only) |
| `billing.cdrs` | cdr-generator | (analytics-api and revenue-assurance read PostgreSQL directly) |
| `carrier.ingress.raw` | diameter-gateway, ss7-gateway | carrier-firewall |

All topic schemas are golden-file locked in `contracts/`. Every producer must validate its output against the relevant schema — breaking changes (removed fields, type changes) must update the schema file.

## Go Service Patterns

All 17 Go services follow these conventions:

**Shutdown:** `signal.NotifyContext` instead of manual signal channels. Consumer `Run()` methods use `defer wg.Wait()` so in-flight goroutines drain before returning.

**Startup retry:** Context-aware `select { case <-ctx.Done(): os.Exit(1); case <-time.After(delay): }` — never plain `time.Sleep`.

**Metrics:** Each service has `internal/metrics/metrics.go` with `prometheus.MustRegister` in `init()`. The blank import `_ ".../internal/metrics"` in `main.go` triggers registration. `/metrics` served by `promhttp.Handler()` on the same mux as `/health`.

**Pulsar consumers:** `Shared` subscription type, `DLQ: &pulsar.DLQPolicy{MaxDeliveries: 3}` (field is `DLQ`, type is `DLQPolicy`). Semaphore-bounded (`chan struct{}`) goroutine pool for bounded concurrency.

**Database (pgx/v5):** Schema created via `CREATE TABLE IF NOT EXISTS` + `ALTER TABLE … ADD COLUMN IF NOT EXISTS` on startup. `ON CONFLICT DO NOTHING` / `DO UPDATE` for idempotent re-delivery.

**Config:** Flat `Config` struct in `internal/config/config.go`, loaded from env vars with `envOr(key, default)`. No config files — all wired via docker-compose environment blocks.

**Mock mode (gateways):** All channel/carrier gateways check credentials on startup. When empty → log a warning and skip opening the protocol listener or return mock responses. This keeps the full pipeline runnable in local dev without real carrier accounts.

**Publisher interface:** Each gateway/consumer service defines a `Publisher` interface in `internal/handler` or `internal/consumer`. The concrete `*publisher.Publisher` satisfies it — this enables mock injection in unit tests without a live Pulsar broker.

## Data Model: CarrierSessionID Propagation

`CarrierSessionID` (the smpp-gateway internal session ID) travels end-to-end:

`MessageEnvelope.carrier_session_id` → `RoutingDecision.carrier_session_id` → `pending_dlr.carrier_session_id` (PostgreSQL) → `DLREvent.carrier_session_id` → `cdrs.carrier_session_id`

The smpp-gateway DLR dispatcher resolves the session by `message_uuid` via the in-memory `registry.Registry` (not by `carrier_session_id`) because the registry is local to the process.

## .NET Service Patterns

All .NET services use:
- `ASPNETCORE_ENVIRONMENT: Development`
- `DB_DSN` in Npgsql key=value format: `Host=postgres;Database=smshub_dev;Username=postgres;Password=dev_password`
- `EnsureCreatedAsync` on startup with a 30×3s retry loop
- Minimal API (`app.MapGet/Post/Put/Delete`) — no MVC controllers
- snake_case JSON (`JsonNamingPolicy.SnakeCaseLower`) to match Go services

Services that publish to Pulsar use DotPulsar 3.3.0 and env vars `PULSAR_URL` + `PULSAR_TOPIC`.

**analytics-api exception:** read-only, uses `db.Database.SqlQueryRaw<T>()` with no DbSets. Bucket param whitelisted to `hour/day/week` to prevent SQL injection.

**revenue-assurance exception:** reads `cdrs` and `billing_records` (not owned tables) via raw SQL. Only writes to its own `ra_*` tables.

## Service-Specific Patterns Reference

| Service | Key pattern |
|---|---|
| fraud-detection | `RuleStore` interface backed by `ValkeyStore` (Lua INCR+EXPIRE atomic). Three rules: velocity, greyroute, pumping. First BLOCK wins. |
| sandbox-service | Per-session DLR config snapshot copied at bind time. Ring buffer for messages per session. SMPP v3.4 adapted from carrier-simulator. |
| sms-firewall / carrier-firewall | In-memory `Engine` with `sync.RWMutex`. Read lock for `Evaluate`, write lock for mutations. |
| number-intelligence | No Pulsar dependency. Read-only PostgreSQL for MNP data. Static MCC/MNC map in `internal/mccmnc/table.go`. |
| metrics-aggregator | ClickHouse `clickhouse-go/v2` batch inserts via `PrepareBatch → Append → Send`. Scrapes Prometheus `/api/v1/query`. |
| noc-backend | SignalR groups per carrier (`carrier:{id}`). `HealthPoller` BackgroundService uses `IServiceScopeFactory` for scoped DbContext per tick. |
| compliance-engine | `CheckMessageAsync` chains DNC → quiet-hours → allow. Timezone-aware using `TimeZoneInfo.FindSystemTimeZoneById`. |
| whatsapp-gateway | GET /webhook for Meta verification challenge (`hub.mode==subscribe`). Graph API v19.0 `/{phoneNumberId}/messages`. |
| rcs-gateway | Google RCS API `https://rcsbusinessmessaging.googleapis.com/v1/phones/{to}/agentMessages`. SMS fallback via `SMS_FALLBACK_ENABLED`. |
| viber-gateway | `X-Viber-Auth-Token` header. Only `event==message && type==text` processed. |
| telegram-gateway | `X-Telegram-Bot-Api-Secret-Token` header validation. SourceAddr = sender user ID, DestinationAddr = chat ID. |
| diameter-gateway | Pure Go RFC 6733 TCP Diameter server. AVP parsing in `internal/diameter/protocol.go`. App-ID 16777313 (SGd/S6c). |
| ss7-gateway | Pure Go RFC 4666 M3UA over TCP (SCTP in production). SCCP UDT GT BCD decoding. MAP op codes 44/46 (MT/MO-ForwardSM). |

## Infrastructure Ports (local)

| Service | Host Port | Protocol |
|---|---|---|
| Pulsar broker | 6650 | Pulsar native |
| Pulsar admin | 8081 | HTTP |
| PostgreSQL | 5432 | Postgres |
| Valkey | 6379 | Redis |
| OpenBao | 8200 | HTTP |
| Prometheus | 9090 | HTTP |
| Grafana | 3001 | HTTP |
| ClickHouse HTTP | 8123 | HTTP |
| ClickHouse native | 19000 | TCP (host 9000 reserved by Zscaler) |
| carrier-simulator SMPP | 2775 | SMPP |
| carrier-simulator HTTP | 8082 | HTTP |
| smpp-gateway SMPP | 2776 | SMPP |
| smpp-gateway HTTP | 8083 | HTTP |
| routing-engine | 8084 | HTTP |
| delivery-manager | 8085 | HTTP |
| cdr-generator | 8086 | HTTP |
| config-service | 8087 | HTTP |
| billing-api | 8088 | HTTP |
| auth-service | 8089 | HTTP |
| portal-frontend | 5173 | HTTP |
| http-gateway | 8090 | HTTP |
| sender-id-manager | 8091 | HTTP |
| mnp-service | 8092 | HTTP |
| fraud-detection | 8093 | HTTP |
| campaign-service | 8094 | HTTP |
| short-code-manager | 8095 | HTTP |
| analytics-api | 8096 | HTTP |
| payment-service | 8097 | HTTP |
| sandbox-service HTTP | 8098 | HTTP |
| sandbox-service SMPP | 2777 | SMPP |
| sms-firewall | 8099 | HTTP |
| noc-backend | 8100 | HTTP + SignalR |
| compliance-engine | 8101 | HTTP |
| number-intelligence | 8102 | HTTP |
| revenue-assurance | 8103 | HTTP |
| metrics-aggregator | 8104 | HTTP |
| whatsapp-gateway | 8105 | HTTP |
| rcs-gateway | 8106 | HTTP |
| viber-gateway | 8107 | HTTP |
| telegram-gateway | 8108 | HTTP |
| diameter-gateway HTTP | 8109 | HTTP |
| diameter-gateway | 3868 | Diameter/TCP |
| ss7-gateway HTTP | 8110 | HTTP |
| ss7-gateway | 2905 | M3UA/TCP |
| carrier-firewall | 8111 | HTTP |

## Stub Directories

The following directories contain only `.gitkeep` placeholders — nothing is implemented yet:

**`libs/go/`** — future shared Go packages (pulsar-client, valkey-client, smpp wrapper, telemetry, middleware, firewall). Until these exist, each service bundles its own copy of these concerns.

**`libs/dotnet/`** — future shared .NET libraries (Shared entities, Messaging, Auth middleware). Until built, each service is self-contained.

**`tools/`** — only `carrier-simulator` is implemented. `smpp-load-tester`, `cdr-validator`, `mnp-importer`, and `chaos/` experiments are stubs.

**`infra/`** — only `infra/prometheus/prometheus.yml` exists. Helm charts, OpenTofu modules, and ArgoCD manifests are all `.gitkeep`.

When implementing a new Go service, copy the structure from an existing one: smpp-gateway or routing-engine for Pulsar consumers; fraud-detection for Valkey-backed rules; sms-firewall for in-memory filter engines.

## What Is Not Built Yet

| Area | Status |
|---|---|
| `go.sum` files | Missing on all 17 Go services — run `make tidy` before first build |
| CI/CD | `.github/` does not exist — no GitHub Actions pipelines yet |
| Go unit tests | Only fraud-detection, sms-firewall, http-gateway, number-intelligence have `_test.go` files |
| .NET test projects | No `.Tests/` directories exist for any .NET service |
| Helm charts | All `.gitkeep` stubs in `infra/helm/` |
| OpenTofu / AWS | All `.gitkeep` stubs in `infra/opentofu/` |
| Frontend phases 2–9 | Only Phase 1 (Login, Messages, Balance, API Keys) is built — see `FRONTEND_PLAN.md` |
| Shared libs | All `.gitkeep` in `libs/go/` and `libs/dotnet/` |
| Load testing tools | `tools/smpp-load-tester/` is a stub |
