# SMS Hub — Architecture

Enterprise A2P SMS messaging platform built as multi-tenant SaaS. Supports SMPP, HTTP, OTT (WhatsApp, RCS, Viber, Telegram), and direct MNO carrier interconnect (Diameter, SS7).

---

## Table of Contents

1. [System Overview](#1-system-overview)
2. [Service Inventory](#2-service-inventory)
3. [Message Flow](#3-message-flow)
4. [Architecture Patterns](#4-architecture-patterns)
5. [Data Architecture](#5-data-architecture)
6. [Infrastructure](#6-infrastructure)
7. [Multi-Tenant SaaS Design](#7-multi-tenant-saas-design)
8. [Security Architecture](#8-security-architecture)
9. [Frontend Architecture](#9-frontend-architecture)
10. [Deployment Architecture](#10-deployment-architecture)
11. [Port Reference](#11-port-reference)

---

## 1. System Overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           INGRESS LAYER                                     │
│                                                                             │
│   ESME Client          REST Client          OTT Apps          MNO Carrier  │
│   (SMPP :2775)        (HTTP :8090)    (WA/RCS/Viber/TG)    (Diameter/SS7)  │
│        │                   │                  │                   │         │
│   smpp-gateway       http-gateway         OTT gateways      carrier-gateways│
└────────────────────────────────────────────┼────────────────────────────────┘
                                             │
                              ingest.smpp.raw (Pulsar)
                                             │
┌────────────────────────────────────────────┼────────────────────────────────┐
│                         PROCESSING LAYER   │                                │
│                                            ▼                                │
│        ┌─────────────────────────────────────────────────┐                 │
│        │              Parallel consumers                  │                 │
│        │   fraud-detection   sms-firewall   routing-engine│                 │
│        │   cdr-generator     carrier-firewall             │                 │
│        └─────────────────────────────────────────────────┘                 │
│                                            │                                │
│                              routing.decisions (Pulsar)                     │
│                                            │                                │
│                                   delivery-manager                          │
└────────────────────────────────────────────┼────────────────────────────────┘
                                             │
                              Carrier SMPP :2775 (delivery)
                                             │ DLR callback
                              delivery.dlr (Pulsar)
                                             │
┌────────────────────────────────────────────┼────────────────────────────────┐
│                         BUSINESS LAYER     │                                │
│                                            ▼                                │
│            cdr-generator ──── billing-api ──── analytics-api               │
│                │                                      │                    │
│            cdrs table                         ClickHouse metrics           │
└─────────────────────────────────────────────────────────────────────────────┘
```

**Technology stack:**
- **Go 1.23** — 17 telecom/infrastructure services
- **ASP.NET Core 9** — 12 business/management services
- **React 19 + Vite 6** — operator portal frontend
- **Apache Pulsar** — async message bus
- **PostgreSQL 16** — transactional data
- **Valkey (Redis-compatible)** — caching, rate limiting, fraud counters
- **ClickHouse** — time-series analytics
- **OpenBao (Vault-compatible)** — secrets management

---

## 2. Service Inventory

### Phase 1 — Core SMS Pipeline (Go)

| Service | Port | Role |
|---|---|---|
| smpp-gateway | 2776 (SMPP), 8083 (HTTP) | Accepts ESME SMPP v3.4 connections; produces to `ingest.smpp.raw` |
| http-gateway | 8090 | REST API for message submission; auth via API keys |
| routing-engine | 8084 | Consumes `ingest.smpp.raw`; selects carrier via LCR/prefix/priority rules; produces to `routing.decisions` |
| delivery-manager | 8085 | Consumes `routing.decisions`; delivers to carrier SMPP; handles DLR callbacks; produces to `delivery.dlr` |
| cdr-generator | 8086 | Consumes `ingest.smpp.raw` + `delivery.dlr`; writes CDR records to PostgreSQL |
| fraud-detection | 8093 | Consumes `ingest.smpp.raw`; velocity/greyroute/pumping checks via Valkey Lua scripts |
| sandbox-service | 2777 (SMPP), 8098 (HTTP) | SMPP simulator for developer testing; configurable DLR behaviour |
| metrics-aggregator | 8104 | Scrapes Prometheus; batches to ClickHouse |

### Phase 1 — Core Business Services (.NET)

| Service | Port | Role |
|---|---|---|
| config-service | 8087 | Carrier, route, tenant configuration store |
| billing-api | 8088 | Balance management, rate cards, billing records |
| auth-service | 8089 | JWT issuance, API key management, RBAC |

### Phase 2 — Self-Service & Analytics (.NET)

| Service | Port | Role |
|---|---|---|
| sender-id-manager | 8091 | Sender ID registration and approval workflow |
| mnp-service | 8092 | Mobile Number Portability lookups (PostgreSQL-backed) |
| campaign-service | 8094 | Bulk campaign scheduling; dispatches to http-gateway |
| short-code-manager | 8095 | Short code registry |
| analytics-api | 8096 | Delivery summaries and traffic charts from ClickHouse |
| payment-service | 8097 | Payment method management |

### Phase 3 — Security & Compliance (.NET + Go)

| Service | Port | Role |
|---|---|---|
| sms-firewall | 8099 | Content and source filtering engine (in-memory rule set) |
| noc-backend | 8100 | Real-time carrier health; SignalR push to portal |
| compliance-engine | 8101 | DNC list, quiet-hours enforcement, GDPR |
| number-intelligence | 8102 | HLR/MNP enrichment; static MCC/MNC table |
| revenue-assurance | 8103 | CDR vs billing-record reconciliation |

### Phase 4 — OTT Gateways (Go)

| Service | Port | Role |
|---|---|---|
| whatsapp-gateway | 8105 | Meta WhatsApp Business API; webhook verification |
| rcs-gateway | 8106 | Google RCS Business Messaging; SMS fallback |
| viber-gateway | 8107 | Viber bot messaging |
| telegram-gateway | 8108 | Telegram bot; webhook token validation |

### Phase 5 — Carrier Interconnect (Go)

| Service | Port | Role |
|---|---|---|
| diameter-gateway | 3868 (Diameter), 8109 (HTTP) | RFC 6733 Diameter/SGd/S6c; AVP parsing |
| ss7-gateway | 2905 (M3UA), 8110 (HTTP) | RFC 4666 M3UA over TCP; MAP MT/MO-ForwardSM |
| carrier-firewall | 8111 | Filters carrier-originating traffic before ingest |

### Portal Frontend

| Component | Port | Role |
|---|---|---|
| portal-frontend | 5173 (dev), 80 (Docker) | React 19 operator portal; Nginx in production |

### Tools

| Tool | Role |
|---|---|
| carrier-simulator | SMPP test carrier; configurable delivery outcomes |

---

## 3. Message Flow

### 3.1 Outbound SMS (SMPP origination)

```
ESME  ──SMPP bind──►  smpp-gateway
                           │
                           ├── validates session credentials
                           ├── generates message_uuid
                           └── publishes MessageEnvelope ──► ingest.smpp.raw
                                                                    │
                    ┌───────────────────────────────────────────────┤
                    │               │               │               │
              fraud-detection   sms-firewall   cdr-generator  routing-engine
              (parallel,        (parallel,      (writes        (selects
               Shared sub)       Shared sub)    SUBMITTED CDR)  carrier)
                    │                                               │
              fraud.decisions                            routing.decisions
                    │                                               │
                    │                                      delivery-manager
                    │                                    (delivers to carrier)
                    │                                               │
                    │                                    Carrier SMPP :2775
                    │                                               │ DLR
                    │                                       delivery.dlr
                    │                                               │
                    │                                       cdr-generator
                    │                                    (updates CDR status)
                    │                                               │
                    │                                       billing-api
                    │                                    (creates billing record)
                    │
               smpp-gateway DLR dispatcher
               (deliver_sm back to ESME)
```

### 3.2 Outbound SMS (REST origination)

```
REST Client  ──POST /v2/messages──►  http-gateway
                                          │
                                  validates API key (optional)
                                  applies rate limiting
                                  generates message_uuid
                                          │
                                  publishes ──► ingest.smpp.raw
                                          │
                              (same pipeline as SMPP above)
```

### 3.3 OTT Channel Flow

```
WhatsApp/RCS/Viber/Telegram  ──webhook──►  OTT gateway
                                                │
                                      normalises to MessageEnvelope
                                                │
                                     ──► ingest.smpp.raw
                                                │
                              (same core pipeline — transparent)
```

### 3.4 Carrier Interconnect (MNO originating)

```
MNO ──Diameter :3868──► diameter-gateway ─┐
MNO ──M3UA :2905──────► ss7-gateway       ├──► carrier.ingress.raw
                                           │
                                    carrier-firewall
                                           │
                                   ──► ingest.smpp.raw
                                           │
                              (same core pipeline)
```

### 3.5 Pulsar Topic Map

| Topic | Producers | Consumers |
|---|---|---|
| `ingest.smpp.raw` | smpp-gateway, http-gateway, OTT gateways, carrier-firewall | routing-engine, fraud-detection, sms-firewall, cdr-generator |
| `routing.decisions` | routing-engine | delivery-manager |
| `delivery.dlr` | delivery-manager | cdr-generator, billing-api |
| `fraud.decisions` | fraud-detection | (observability only) |
| `carrier.ingress.raw` | diameter-gateway, ss7-gateway | carrier-firewall |

**All topics** use `Shared` subscription type with `DLQ: &pulsar.DLQPolicy{MaxDeliveries: 3}`.

---

## 4. Architecture Patterns

### 4.1 Go Services — Hexagonal Architecture

Every Go service follows the same internal structure:

```
cmd/<service>/
  main.go                  ← wiring only; no business logic

internal/
  config/config.go         ← flat Config struct; loaded from env vars via envOr()
  handler/ or consumer/    ← inbound adapter (HTTP handler or Pulsar consumer)
    interface.go           ← Publisher interface (enables mock injection in tests)
  processor/ or store/     ← domain logic (pure functions where possible)
  publisher/publisher.go   ← outbound adapter (concrete Pulsar producer)
  model/                   ← data transfer objects
  metrics/metrics.go       ← prometheus.MustRegister in init(); blank-imported by main
```

**Key invariants:**
- `handler`/`consumer` packages define their own `Publisher` interface — the concrete `*publisher.Publisher` satisfies it. Tests inject a mock without a live broker.
- No shared libraries between services (until `libs/go/` is built). Each service is self-contained.
- Config is always a flat struct, never nested — maps directly to `docker-compose` environment blocks.

**Shutdown pattern:**
```go
ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
defer stop()
// consumers use ctx; defer wg.Wait() drains in-flight goroutines
```

**Startup retry pattern:**
```go
for {
    select {
    case <-ctx.Done():
        os.Exit(1)
    case <-time.After(retryDelay):
        if err := connect(); err == nil { break }
    }
}
```

### 4.2 .NET Services — Vertical Slice / Minimal API

```
Program.cs                 ← DI registration + WaitForDatabaseAsync + MapXEndpoints()
Endpoints/
  CarrierEndpoints.cs      ← one static class per resource; self-contained slice
  RouteEndpoints.cs
Data/
  AppDbContext.cs           ← EF Core context; EnsureCreatedAsync on startup
Models/
  Carrier.cs, Route.cs     ← EF Core entities
```

**No MVC controllers.** Every endpoint is registered via extension methods:
```csharp
app.MapGet("/api/carriers", async (ConfigDbContext db) => { ... });
app.MapPost("/api/carriers", async (CarrierRequest req, ConfigDbContext db) => { ... });
```

**Database initialisation (all .NET services):**
```csharp
await db.Database.EnsureCreatedAsync();           // creates schema if DB is new
var creator = db.Database.GetService<IRelationalDatabaseCreator>();
try { await creator.CreateTablesAsync(); }        // creates tables in existing DB
catch (PostgresException ex) when (ex.SqlState == "42P07") { } // ignore if already exist
```

### 4.3 Fraud Detection — Rule Engine Pattern

```
RuleStore interface  ←──  ValkeyStore (Lua atomic INCR+EXPIRE)
                               │
                        Three rules evaluated in order:
                        1. Velocity  (messages/min per source)
                        2. Greyroute (destination prefix blacklist)
                        3. Pumping   (unusual destination spread)
                               │
                        First BLOCK wins; ALLOW continues pipeline
```

### 4.4 Firewall Services — In-Memory Engine with RWMutex

Both `sms-firewall` and `carrier-firewall` use:
```go
type Engine struct {
    mu    sync.RWMutex
    rules []Rule
}

func (e *Engine) Evaluate(msg) Decision  { e.mu.RLock(); ... }  // concurrent reads
func (e *Engine) AddRule(rule)           { e.mu.Lock(); ... }   // exclusive write
```

Rules loaded from API calls; evaluation is lock-free read path.

### 4.5 Delivery Manager — Carrier Session Pool

```
CarrierPool
  └── map[carrierID]*smppSession
        └── reconnect loop (exponential backoff, context-aware)

pending_dlr table (PostgreSQL)
  ├── message_uuid  (lookup key for DLR matching)
  ├── carrier_msg_id (returned by carrier on submit)
  └── carrier_session_id (for DLR dispatcher routing)

Registry (in-memory)
  └── map[messageUUID]chan DLREvent  (smpp-gateway DLR response channel)
```

`CarrierSessionID` flows end-to-end:
`MessageEnvelope` → `RoutingDecision` → `pending_dlr` → `DLREvent` → `cdrs`

---

## 5. Data Architecture

### 5.1 PostgreSQL Schema (shared DB: `smshub_dev`)

Each service owns its tables. **No cross-service foreign keys.**

```
config-service owns:
  Carriers (id, name, smpp_host, smpp_port, system_id, password, active)
  Routes   (id, destination_prefix, carrier_id, strategy, priority, cost_per_message)
  Tenants  (id, name, status, created_at)

cdr-generator owns:
  cdrs        (message_uuid PK, tenant_id, carrier_id, source_addr, destination_addr,
               status, submitted_at_ms, done_at_ms, error_code, carrier_session_id)
  pending_dlr (message_uuid PK, carrier_msg_id, carrier_session_id, carrier_id)

billing-api owns:
  balances         (tenant_id PK, balance, currency, credit_limit)
  billing_records  (id, tenant_id, message_uuid, rate, currency, status)
  rate_cards       (id, tenant_id, carrier_id, destination_prefix, rate)

auth-service owns:
  users     (id, tenant_id, email, password_hash, role)
  api_keys  (id, tenant_id, user_id, name, key_hash, scopes, active)

revenue-assurance owns:
  ra_discrepancies  (own tables, reads cdrs + billing_records via raw SQL)
```

### 5.2 ClickHouse Schema

```
smshub_metrics database:
  message_metrics (
    ts           DateTime,
    tenant_id    String,
    carrier_id   String,
    source_addr  String,
    dest_addr    String,
    status       String,
    encoding     String
  )
  ENGINE = MergeTree()
  ORDER BY (ts, tenant_id)
  PARTITION BY toYYYYMM(ts)
```

analytics-api queries this table directly for dashboards and summaries.

### 5.3 Valkey (Redis) Key Schema

```
fraud:velocity:{source_addr}        → counter (TTL: 60s)
fraud:greyroute:{prefix}            → set member
fraud:pumping:{source_addr}:dests   → HyperLogLog (TTL: 3600s)

routing:cache:{prefix}              → JSON RoutingDecision (TTL: 300s)
quota:{tenant_id}:tps               → sliding window counter
```

### 5.4 Message Envelope Schema

All services exchange messages via this Avro-validated envelope (schema locked in `contracts/`):

```json
{
  "message_uuid":        "string (UUID)",
  "tenant_id":           "string",
  "carrier_session_id":  "string",
  "source_addr":         "string",
  "destination_addr":    "string",
  "message_text":        "string",
  "encoding":            "string (GSM7|UCS2|BINARY)",
  "submitted_at_ms":     "int64 (unix ms)",
  "metadata":            "map<string,string>"
}
```

**Breaking changes** (removed fields, type changes) require updating the corresponding file in `contracts/`. All producers validate output against the schema before publishing.

---

## 6. Infrastructure

### 6.1 Local Docker Compose Profiles

Profiles are **not** cumulative — each service independently lists its profiles.

```
core        → Infra + smpp-gateway + http-gateway + routing-engine +
              delivery-manager + cdr-generator + fraud-detection +
              sandbox-service + metrics-aggregator + config-service +
              carrier-simulator

billing     → core + billing-api + sender-id-manager + mnp-service +
              short-code-manager + campaign-service + payment-service +
              analytics-api

portal      → billing + auth-service + portal-frontend

security    → billing + sms-firewall + noc-backend + compliance-engine +
              number-intelligence + revenue-assurance + auth-service +
              portal-frontend

full-local  → security + whatsapp-gateway + rcs-gateway + viber-gateway +
              telegram-gateway + diameter-gateway + ss7-gateway +
              carrier-firewall
```

### 6.2 Startup Order

Docker Compose `depends_on` + health checks enforce:

```
PostgreSQL, Valkey (healthy)
        │
        ▼
Pulsar (healthy — takes 30-60s JVM warm-up)
        │
        ▼
Go services (retry Pulsar every 5s, up to 150s)
.NET services (retry PostgreSQL every 3s, up to 30 attempts)
        │
        ▼
portal-frontend (after auth-service healthy)
```

### 6.3 Build Infrastructure

Two custom Docker base images eliminate Zscaler TLS proxy issues in CI/CD:

**`smshub/go-builder:1.23-alpine`** (`docker/go-builder/`)
- Extends `golang:1.23-alpine`
- Injects Zscaler Root CA into Alpine trust store
- Sets `GONOSUMDB=*` and `GOPROXY=https://proxy.golang.org|https://goproxy.io`
- Installs `git` for GOPROXY direct fallback
- All 17 Go service Dockerfiles use this as builder stage

**`smshub/dotnet-builder:9.0-alpine`** (`docker/dotnet-builder/`)
- Extends `mcr.microsoft.com/dotnet/sdk:9.0-alpine`
- Appends Zscaler Root CA to `/etc/ssl/certs/ca-certificates.crt`
- All 12 .NET service Dockerfiles use this as builder stage

**Go vendor mode:** All 17 Go services have `vendor/` directories. Dockerfiles use `-mod=vendor` — zero network access during `docker build`. Vendor dirs are gitignored; regenerate with `go mod vendor` (see `CLAUDE.md`).

---

## 7. Multi-Tenant SaaS Design

The platform is architected for multi-tenancy from the ground up.

### 7.1 Tenant Isolation Model

| Layer | Isolation mechanism |
|---|---|
| API | JWT `tenant_id` claim; auth-service validates on every request |
| Data | `tenant_id` column on all business tables; no cross-tenant queries |
| Messaging | `tenant_id` in `MessageEnvelope`; all CDRs and billing records tenant-scoped |
| Analytics | All ClickHouse queries filtered by `tenant_id` |
| Rate limiting | Per-tenant TPS quota enforced in http-gateway via Valkey |
| Billing | Per-tenant balance, rate cards, billing records |

### 7.2 Tenant Lifecycle

```
Admin POST /api/tenants          → creates tenant record (config-service)
Admin POST /api/users            → creates admin user for tenant (auth-service)
Admin POST /api/rate-cards       → assigns pricing (billing-api)
Admin POST /api/balances/top-up  → credits balance (billing-api)

Tenant POST /api/api-keys        → self-service API key creation
Tenant POST /api/sender-ids      → register sender IDs
Tenant POST /v2/messages         → send messages (X-API-Key auth)
```

### 7.3 Authentication Flow

```
Client ──POST /api/auth/login──► auth-service
                                      │
                              validates email + PBKDF2 password hash
                              issues JWT (RS256):
                                {
                                  sub: user_id,
                                  tenant_id: "...",
                                  email: "...",
                                  role: "admin|operator|viewer"
                                }
                                      │
                              returns { access_token, refresh_token }

Client ──POST /v2/messages──► http-gateway
  X-API-Key: <key>                   │
                              if AUTH_SERVICE_URL set:
                                POST /api/api-keys/validate ──► auth-service
                                returns { tenant_id, scopes }
                              extracts tenant_id → injects into MessageEnvelope
```

### 7.4 RBAC Roles

| Role | Permissions |
|---|---|
| `admin` | Full access — tenant config, users, rate cards, all reports |
| `operator` | Send messages, view CDRs, manage sender IDs, campaigns |
| `viewer` | Read-only: CDRs, analytics, balance |
| `reseller` | Admin scope limited to sub-tenants |

---

## 8. Security Architecture

### 8.1 Network Boundaries

```
Internet / ESME Clients
        │
    [ Firewall ]
        │
    smpp-gateway :2776    (SMPP — authenticated by system_id/password)
    http-gateway :8090    (HTTPS — authenticated by X-API-Key)
        │
    [ Internal Docker network ]
        │
    All other services (not exposed to internet)
        │
    [ Admin / Portal ]
    auth-service :8089   (HTTPS — JWT issuance)
    portal-frontend :5173 (HTTPS — JWT-authenticated portal)
```

### 8.2 Secrets Management

- **OpenBao (Vault-compatible)** at `:8200` — API keys, SMPP credentials in production
- **Local dev:** credentials in `docker-compose.local.yml` environment blocks (never in code)
- **JWT signing key:** `JWT_SECRET` env var on auth-service (rotate before production)
- **Admin seed password:** `SEED_ADMIN_PASSWORD` env var (change before production)

### 8.3 Fraud Protection

Three-layer fraud detection runs on every inbound message:

```
Layer 1: Velocity check
  — message count per source address per minute
  — threshold configurable via API

Layer 2: Greyroute check
  — destination prefix matched against known grey-route ranges
  — updated in real-time via API

Layer 3: Pumping detection
  — HyperLogLog tracks unique destinations per source per hour
  — excessive spread = artificial inflation (SIM farm detection)
```

Uses Lua scripts on Valkey for atomic INCR+EXPIRE — no race conditions under concurrent load.

### 8.4 Content Filtering

`sms-firewall` evaluates messages against:
- Keyword blocklists (per-tenant and global)
- Sender ID blacklists
- Destination country restrictions
- Content pattern matching (regex rules)

Rules loaded into memory on startup; updated via PATCH `/api/rules` with write-lock; evaluated with read-lock (high-concurrency read path).

---

## 9. Frontend Architecture

### 9.1 Structure

```
portal-frontend/src/
  api/              ← typed API modules, one per backend domain
    client.ts       ← base apiFetch(); injects Bearer token; handles 401
    auth.ts         ← login, API keys
    billing.ts      ← balance, billing records
    messages.ts     ← send message, CDR lookup  (Phase 2+)
    analytics.ts    ← summary stats, traffic    (Phase 2+)
  pages/            ← one file per route; React Query hooks colocated
  components/       ← AppLayout (nav+drawer), ProtectedRoute
  store/
    authStore.ts    ← Zustand (persisted); token + tenant_id + role
```

### 9.2 State Management Strategy

| State type | Tool | Why |
|---|---|---|
| Server state (API data) | TanStack Query | Caching, background refresh, optimistic updates |
| Auth session | Zustand (localStorage) | Survives page reload; single source of truth |
| Form state | React Hook Form + Zod | Minimal re-renders; schema validation colocated |
| UI state | React `useState` | Local only — dialogs, pagination |

No Redux. No global Context for data. Each page is self-contained.

### 9.3 API Proxy (Dev)

Vite proxies all `/api/*` requests to the appropriate backend service:

```
/api/auth, /api/users, /api/api-keys  →  auth-service :8089
/api/balances, /api/billing-records   →  billing-api  :8088
/api/carriers, /api/routes, /api/tenants →  config-service :8087
/api/analytics                        →  analytics-api :8096
/v2/messages                          →  http-gateway :8090
/api/cdrs                             →  cdr-generator :8086
```

In production, nginx (`nginx.conf`) handles the same routing.

### 9.4 Frontend Build Phases

| Phase | Pages | Status |
|---|---|---|
| 1 | Login, Messages, Balance, API Keys | Done |
| 2 | Dashboard, Send Message, Message Log | Next |
| 3 | Carriers, Routes, MNP Lookup | Pending |
| 4 | Campaigns, Templates, Sender IDs, Short Codes | Pending |
| 5 | Traffic Analytics, Delivery Reports, Revenue Reports | Pending |
| 6 | SMS Firewall, Fraud Rules, Carrier Firewall, Compliance | Pending |
| 7 | OTT Channel Config (WhatsApp, RCS, Viber, Telegram) | Pending |
| 8 | NOC Dashboard, Tenants, Users, Rate Cards, Admin | Pending |
| 9 | Sandbox, Webhooks, API Docs | Pending |

---

## 10. Deployment Architecture

### 10.1 Target: Kubernetes (AWS EKS)

```
┌──────────────────────────────────────────────────────────┐
│                      AWS EKS Cluster                      │
│                                                          │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐  │
│  │  Go services│  │.NET services│  │  Frontend       │  │
│  │  (Deployments│  │ (Deployments│  │  (Deployment)   │  │
│  │   HPA-scaled)│  │  HPA-scaled)│  │  ClusterIP      │  │
│  └─────────────┘  └─────────────┘  └─────────────────┘  │
│                                                          │
│  ┌──────────────────────────────────────────────────┐    │
│  │              AWS Managed Services                 │    │
│  │  RDS PostgreSQL  ElastiCache(Redis)  MSK(Pulsar)  │    │
│  │  S3(backups)     CloudWatch(logs)                 │    │
│  └──────────────────────────────────────────────────┘    │
└──────────────────────────────────────────────────────────┘
```

### 10.2 GitOps Pipeline

```
Developer push
     │
     ▼
GitHub Actions CI
  ├── go test ./... (per service)
  ├── dotnet test (per service)
  ├── docker build (verify image builds)
  └── contract schema validate
     │
     ▼
Docker image pushed to ECR
     │
     ▼
ArgoCD detects Helm chart change
     │
     ▼
kubectl apply (rolling update, zero downtime)
```

### 10.3 Infrastructure as Code

Planned (Stage 13):
- **Helm charts** — one per service in `infra/helm/`
- **OpenTofu modules** — EKS, RDS, ElastiCache, MSK in `infra/opentofu/`
- **ArgoCD ApplicationSets** — in `infra/argocd/`

---

## 11. Port Reference

### Infrastructure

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
| ClickHouse native | 19000 | TCP |

> **Note:** ClickHouse native mapped to host port 19000 (not 9000) because Zscaler ZSATunnel occupies port 9000.

### Application Services

| Service | Host Port | Protocol |
|---|---|---|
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
