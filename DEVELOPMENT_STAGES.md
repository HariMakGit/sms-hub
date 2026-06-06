# SMS Hub — Development Stages

Ordered build plan from current state to first paying customer and beyond.

## Current State (as of June 2026)

| Area | Status |
|---|---|
| Backend services | ✅ All 30 coded across 5 phases |
| docker-compose.local.yml | ✅ All profiles wired |
| Pulsar contract schemas | ✅ All 6 topics locked in `contracts/` |
| Frontend Phase 1 | ✅ Login, Messages, Balance, API Keys |
| `go.sum` files | ❌ Missing on all 17 Go services — **blocks all builds** |
| CI/CD pipeline | ❌ `.github/` does not exist |
| Go unit tests | ❌ Only 4 of 17 services have `_test.go` coverage |
| .NET test projects | ❌ No `.Tests/` directories exist |
| Frontend Phases 2–9 | ❌ 30 pages unbuilt (see `FRONTEND_PLAN.md`) |
| Helm charts | ❌ Stubs only in `infra/helm/` |
| OpenTofu / AWS infra | ❌ Stubs only in `infra/opentofu/` |
| Shared libs | ❌ Stubs only in `libs/go/` and `libs/dotnet/` |

---

## Dependency Graph

```
Stage 1 (go.sum)
  └── Stage 2 (verify stack runs)
        ├── Stage 3 (Frontend Phase 2)
        │     └── Stage 5 (Frontend Phase 3)
        │           └── Stage 7 (Frontend Phase 4)
        │                 ├── Stage 8 (Frontend Phase 5)
        │                 ├── Stage 9 (Frontend Phase 6)
        │                 ├── Stage 10 (Frontend Phase 7)
        │                 ├── Stage 11 (Frontend Phase 8)
        │                 └── Stage 12 (Frontend Phase 9)
        └── Stage 4 (CI/CD)
              └── Stage 6 (Testing foundation)
                    └── Stage 13 (Infrastructure as Code)
                          └── Stage 14 (Load testing)
                                └── Stage 15 (First customer)
```

---

## Stage 1 — Generate go.sum Files

**Goal:** Unblock all Go service builds.  
**Effort:** 15 minutes  
**Blocks:** Everything else.

No `go.sum` files are committed. Every `docker build` for a Go service fails at `go mod download` until this is fixed.

```bash
# Run from repo root
for svc in services/smpp-gateway services/routing-engine services/delivery-manager \
  services/cdr-generator services/http-gateway services/fraud-detection \
  services/sandbox-service services/sms-firewall services/number-intelligence \
  services/metrics-aggregator services/whatsapp-gateway services/rcs-gateway \
  services/viber-gateway services/telegram-gateway services/diameter-gateway \
  services/ss7-gateway services/carrier-firewall; do
  echo "==> $svc"
  (cd "$svc" && make tidy)
done
```

Also tidy the carrier-simulator tool:
```bash
(cd tools/carrier-simulator && go mod tidy)
```

**Gate:** `ls services/*/go.sum | wc -l` returns 17.

---

## Stage 2 — Verify Local Stack Runs

**Goal:** Confirm the core pipeline starts clean end-to-end.  
**Effort:** 1–2 hours  
**Depends on:** Stage 1

```bash
docker compose -f docker-compose.local.yml --profile core up -d
```

Wait 90 seconds for Pulsar warm-up, then health-check every core service:

```bash
for port in 8083 8084 8085 8086 8087 8090 8093 8098 8104; do
  echo -n "Port $port: "
  curl -sf http://localhost:$port/health && echo "OK" || echo "FAIL"
done
```

Send a smoke-test message:
```bash
curl -s -X POST http://localhost:8090/v2/messages \
  -H "Content-Type: application/json" \
  -d '{"source_addr":"Test","destination_addr":"66812345678","message_text":"Stage 2 smoke test"}'
```

**Gate:** All 9 `/health` endpoints return 200; CDR row appears in PostgreSQL `cdrs` table within 5 seconds.

---

## Stage 3 — Frontend Phase 2: Dashboard & Core Messaging

**Goal:** Replace the bare portal with a real operator dashboard — live stats, send messages, full message log.  
**Effort:** 3–5 days  
**Depends on:** Stage 2 (backend must be running to develop against)

### Deliverables
- `DashboardPage` — stats row (messages today, delivery rate, TPS, balance), 24-hour traffic area chart (Recharts), quick-action buttons
- `SendMessagePage` — single send form + CSV batch upload tab
- `MessageLogPage` — replaces `MessagesPage`; full CDR search with date range, status, source/destination filters; row-expand DLR trace drawer; CSV export

### New files
```
src/api/messages.ts       # POST /v2/messages, GET /cdrs/{uuid}
src/api/analytics.ts      # GET /api/analytics/traffic, /summary
src/components/StatCard.tsx
src/components/StatusChip.tsx
src/components/ChannelBadge.tsx
src/components/DateRangePicker.tsx
src/components/EmptyState.tsx
src/components/PageHeader.tsx
src/store/uiStore.ts      # toast notifications, sidebar collapse state
```

### Dependencies to install
```bash
npm install recharts date-fns @mui/x-date-pickers
```

### Vite proxy additions (`vite.config.ts`)
```ts
'/api/v2':        { target: 'http://localhost:8090' },
'/cdrs':          { target: 'http://localhost:8086' },
'/api/analytics': { target: 'http://localhost:8096' },
```

**Gate:** Operator can send a message via the portal form and see it appear in the Message Log within 5 seconds.

---

## Stage 4 — CI/CD Pipeline

**Goal:** Every push to `main` runs lint → test → docker build → contract schema validation automatically.  
**Effort:** 2–3 days  
**Depends on:** Stage 1

### Deliverables
Create `.github/workflows/`:

| Workflow file | Trigger | Steps |
|---|---|---|
| `ci-go.yml` | push / PR (Go file changed) | go vet → go test → docker build |
| `ci-dotnet.yml` | push / PR (.cs file changed) | dotnet build → dotnet test → docker build |
| `ci-frontend.yml` | push / PR (portal-frontend changed) | npm ci → lint → build |
| `ci-contracts.yml` | push / PR (contracts/ changed) | validate each schema JSON is well-formed |

Matrix strategy: each workflow runs all services in that stack in parallel jobs.

### Contract validation step (all Go producer services)
```yaml
- name: Validate contract schemas
  run: |
    for schema in contracts/*.schema.json; do
      python3 -c "import json,sys; json.load(open('$schema'))" || exit 1
    done
```

**Gate:** A PR with a deliberate `go vet` error is blocked by CI before merge.

---

## Stage 5 — Frontend Phase 3: Routing & Carrier Management

**Goal:** Operators manage carriers and routes from the portal — no direct database access needed.  
**Effort:** 2–3 days  
**Depends on:** Stage 3

### Deliverables
- `CarriersPage` (`/routing/carriers`) — CRUD table, add/edit dialog with Zod validation, test-connection button
- `RoutesPage` (`/routing/routes`) — prefix routing table, strategy selector (LCR/WATERFALL), drag-reorder for waterfall priority, route test tool (enter phone number → show selected carrier)
- `MnpLookupPage` (`/routing/mnp`) — single + batch MSISDN lookup, MCC/MNC/network result

### New files
```
src/api/config.ts          # /api/carriers, /api/routes, /api/tenants (config-service :8087)
src/pages/routing/CarriersPage.tsx
src/pages/routing/RoutesPage.tsx
src/pages/routing/MnpLookupPage.tsx
src/components/ConfirmDialog.tsx
```

### Vite proxy additions
```ts
'/api/mnp':    { target: 'http://localhost:8092' },
'/api/lookup': { target: 'http://localhost:8102' },
```

**Gate:** Add a new carrier via the portal, assign it a route, send a message, confirm it routes to that carrier in the CDR.

---

## Stage 6 — Testing Foundation

**Goal:** Core business-logic services have unit test coverage ≥ 80%; CI gates enforce it.  
**Effort:** 1 week  
**Depends on:** Stage 4 (CI must exist to enforce coverage gates)

### Go — priority services

| Service | Test files to create | Key scenarios |
|---|---|---|
| routing-engine | `internal/router/router_test.go` | Longest-prefix match, LCR selection, waterfall fallback, quota enforcement |
| fraud-detection | Already has `_test.go` — expand | Velocity at threshold, grey-route match, pumping detection, first-BLOCK-wins |
| cdr-generator | `internal/store/store_test.go` | Idempotent upsert (ON CONFLICT), status transition SUBMITTED→DELIVERED |
| billing-api (Go consumer) | `internal/consumer/consumer_test.go` | Rate card longest-prefix match, balance deduction atomicity |
| smpp-gateway | `internal/pdu/pdu_test.go` | PDU parse round-trip, fuzz target for malformed PDUs |

Use `testify/mock` for the `Publisher` interface; real containers (testcontainers-go) for PostgreSQL and Valkey integration tests.

### .NET — create test projects

For each service below, add a `<ServiceName>.Tests/` xUnit project:

| Service | Critical tests |
|---|---|
| billing-api | Rate card precedence (tenant-specific > default), concurrent balance deduction (no double-charge) |
| auth-service | PBKDF2 verify, JWT claims round-trip, API key hash+validate, refresh token rotation |
| compliance-engine | DNC block, quiet-hours timezone edge cases, 10DLC allow |

```bash
# Example: scaffold a .NET test project
dotnet new xunit -o services/billing-api/BillingApi.Tests
dotnet add services/billing-api/BillingApi.Tests/BillingApi.Tests.csproj \
  reference services/billing-api/BillingApi.csproj
```

**Gate:** `make test` green on all 6 services above; coverage ≥ 80% reported in CI.

---

## Stage 7 — Frontend Phase 4: Campaigns & Number Management

**Goal:** Marketing teams can build, schedule, and track bulk messaging campaigns end-to-end.  
**Effort:** 4–6 days  
**Depends on:** Stage 5

### Deliverables
- `CampaignsPage` + `CampaignDetailPage` — wizard (stepper): name → contact list → template → schedule → launch; live progress bar (polling); pause/resume/cancel
- `ContactListsPage` — list management, CSV import, custom fields
- `TemplatesPage` — `{{variable}}` editor with live preview, character counter
- `SenderIdsPage` — registration form, per-country approval matrix
- `ShortCodesPage` — keyword management (STOP/HELP/custom), MO routing rules

### New files
```
src/api/campaigns.ts
src/api/senderIds.ts
src/api/shortCodes.ts
src/components/CsvUploader.tsx
src/components/CampaignWizard.tsx
src/components/TemplateEditor.tsx
src/pages/campaigns/CampaignsPage.tsx
src/pages/campaigns/CampaignDetailPage.tsx
src/pages/campaigns/ContactListsPage.tsx
src/pages/campaigns/TemplatesPage.tsx
src/pages/numbers/SenderIdsPage.tsx
src/pages/numbers/ShortCodesPage.tsx
```

**Gate:** Create a 10-contact campaign, schedule it 1 minute out, watch it dispatch; confirm 10 CDR rows in the message log.

---

## Stage 8 — Frontend Phase 5: Analytics & Revenue Reports

**Goal:** Full self-service reporting — traffic, delivery, revenue, carrier performance.  
**Effort:** 3–4 days  
**Depends on:** Stage 7

### Deliverables
- `TrafficAnalyticsPage` — area chart (volume over time), bar chart (top destination countries), multi-carrier TPS comparison, time-bucket selector (hour/day/week)
- `DeliveryReportsPage` — delivery rate trend, failed-reason breakdown pie, DLR latency histogram
- `RevenueReportsPage` — margin waterfall chart, rate card utilisation, revenue-assurance discrepancy list
- `ScheduledReportsPage` — saved report configs, email delivery schedule

### New files
```
src/components/ChartCard.tsx
src/pages/analytics/TrafficPage.tsx
src/pages/analytics/DeliveryPage.tsx
src/pages/analytics/RevenuePage.tsx
src/pages/analytics/ScheduledPage.tsx
```

### Vite proxy additions
```ts
'/api/revenue-assurance': { target: 'http://localhost:8103' },
```

**Gate:** 30-day traffic chart renders with real CDR data; revenue discrepancy list shows any mismatches.

---

## Stage 9 — Frontend Phase 6: Security & Compliance

**Goal:** Security teams manage firewall rules and compliance lists live — no service restarts.  
**Effort:** 3–4 days  
**Depends on:** Stage 7

### Deliverables
- `SmsFirewallPage` — source blocks, dest blocks, content patterns; live add/delete; block-rate stat strip
- `FraudRulesPage` — velocity/pumping threshold sliders, grey-route list, recent BLOCK event log, inline message tester
- `CarrierFirewallPage` — blocked GTs, blocked IMSIs, GT prefix rules (Admin role only)
- `CompliancePage` — DNC registry (global + tenant), TCPA quiet-hours scheduler, 10DLC campaigns, GDPR data-subject requests

### New files
```
src/components/RuleTable.tsx        # generic add/delete table, reused in all 4 pages
src/pages/security/SmsFirewallPage.tsx
src/pages/security/FraudRulesPage.tsx
src/pages/security/CarrierFirewallPage.tsx
src/pages/security/CompliancePage.tsx
```

### Vite proxy additions
```ts
'/api/firewall':          { target: 'http://localhost:8099' },
'/api/fraud':             { target: 'http://localhost:8093' },
'/api/carrier-firewall':  { target: 'http://localhost:8111' },
'/api/compliance':        { target: 'http://localhost:8101' },
```

**Gate:** Add a source block, send a message from that source, confirm it is BLOCKED in the fraud event log.

---

## Stage 10 — Frontend Phase 7: OTT Channel Configuration

**Goal:** Business owners configure WhatsApp / RCS / Viber / Telegram without DevOps.  
**Effort:** 2 days  
**Depends on:** Stage 7

### Deliverables
- `ChannelsPage` (`/channels`) — four tabs (one per channel); each tab: status card, credential fields (masked), webhook URL (read-only + copy), send-test form, last 10 webhook events log

### Vite proxy additions
```ts
'/api/whatsapp': { target: 'http://localhost:8105' },
'/api/rcs':      { target: 'http://localhost:8106' },
'/api/viber':    { target: 'http://localhost:8107' },
'/api/telegram': { target: 'http://localhost:8108' },
```

**Gate:** Send a WhatsApp test message in mock mode from the portal; see it logged in the webhook event list.

---

## Stage 11 — Frontend Phase 8: NOC Dashboard & Administration

**Goal:** Operations team gets live carrier health; platform admins manage tenants, users, and rate cards.  
**Effort:** 4–5 days  
**Depends on:** Stage 7

### Deliverables
- `NocDashboardPage` — live carrier health grid (health score gauge, TPS bar, DLR rate), alert feed via SignalR, alert rules CRUD, 24 h health trend chart
- `TenantsPage` — tenant CRUD, suspend/reactivate
- `UsersPage` — invite users, role assignment, password reset
- `RateCardsPage` — prefix rate CRUD, bulk CSV import, margin calculator
- `PaymentMethodsPage` — saved cards, auto top-up rule, payment history
- `ResellerPage` — per-tenant markup %, white-label branding (Admin only)

### New dependency
```bash
npm install @microsoft/signalr
```

### Vite proxy additions
```ts
'/api/noc':      { target: 'http://localhost:8100' },
'/hubs/noc':     { target: 'http://localhost:8100', ws: true },
'/api/payments': { target: 'http://localhost:8097' },
```

**Gate:** NOC dashboard shows carrier health scores updating in real-time via SignalR without page refresh.

---

## Stage 12 — Frontend Phase 9: Developer Zone

**Goal:** Technical users self-serve — sandbox testing, webhook inspection, interactive API docs.  
**Effort:** 2–3 days  
**Depends on:** Stage 11

### Deliverables
- `SandboxPage` — active SMPP sessions, per-session DLR config, message replay, connect guide
- `WebhooksPage` — inbound webhook URL, event log, full JSON inspector drawer, retry button
- `ApiDocsPage` — embedded Swagger UI pointed at http-gateway `/openapi.json`, API key auto-fill

### New dependencies
```bash
npm install swagger-ui-react react-syntax-highlighter
```

**Gate:** Developer can send a sandbox message, trigger a synthetic DLR, and view both in the portal without leaving the browser.

---

## Stage 13 — Infrastructure as Code

**Goal:** Full platform deployable to AWS EKS via a single Helm install; OpenTofu provisions all cloud resources.  
**Effort:** 2–3 weeks  
**Depends on:** Stage 6 (tests must be green before infra work)

### Deliverables

**Helm (`infra/helm/`):**
- One chart per service in `charts/<service>/` — Deployment, Service, ConfigMap, HorizontalPodAutoscaler
- Umbrella chart in `umbrella/` — depends on all 30 service charts + infra charts (Pulsar, PostgreSQL, Valkey)
- Standalone `firewall-product/` chart — sms-firewall + carrier-firewall as a sellable MNO product

**OpenTofu (`infra/opentofu/`):**
```
modules/
  eks/          — EKS cluster, node groups (gateway/processing/app/portal pools)
  rds/          — PostgreSQL RDS Multi-AZ
  elasticache/  — Valkey ElastiCache
  pulsar/       — self-hosted Pulsar on EKS (standalone → cluster in Phase 3)
  clickhouse/   — ClickHouse on EKS
envs/
  local/        — kind cluster (free)
  staging/      — ap-southeast-1 (Singapore), minimal size
  prod-sin/     — Singapore production
  prod-mum/     — Mumbai production
  prod-fra/     — Frankfurt (GDPR boundary)
```

**ArgoCD (`infra/argocd/`):**
- `Application` manifests per service, synced from `main` branch

**Gate:** `helm install smshub infra/helm/umbrella/` on a local `kind` cluster starts all 30 services successfully.

---

## Stage 14 — Load Testing & Performance Tuning

**Goal:** Prove the Phase 1 gate: 1,000 TPS sustained for 1 hour with zero message loss.  
**Effort:** 1 week  
**Depends on:** Stage 13 (needs a real cluster, not just Docker Compose)

### Deliverables

**Build `tools/smpp-load-tester/`:**
- Go binary that opens N concurrent SMPP sessions, submits messages at target TPS, tracks message UUIDs, waits for DLRs, reports loss count

```bash
# Example usage
./smpp-load-tester --host localhost:2776 --tps 1000 --duration 3600s \
  --system-id testclient --password password --report results.json
```

**k6 scripts for HTTP load:**
```bash
k6 run --vus 100 --duration 1h tools/k6/http-gateway-load.js
```

**CDR validation:**
```bash
# Build tools/cdr-validator — queries PostgreSQL after the run
./cdr-validator --dsn "postgres://..." --expected 3600000 --tolerance 0
```

**Gate:** 1,000 TPS × 1 hour → CDR count = submitted count (zero loss); DLR p99 < 5 s.

---

## Stage 15 — Security Review & First Customer

**Goal:** First paying customer onboarded; platform is secure, monitored, and carrier-accepted.  
**Effort:** 2–4 weeks  
**Depends on:** Stage 14

### Security checklist
- [ ] OWASP ZAP automated scan against http-gateway + portal-frontend
- [ ] Trivy CVE scan on all 30 Docker images — block on CRITICAL
- [ ] `npm audit` on portal-frontend — no HIGH or CRITICAL
- [ ] `govulncheck ./...` on all Go services
- [ ] Rotate all default secrets: `JWT_SECRET`, `SEED_ADMIN_PASSWORD`, `STRIPE_WEBHOOK_SECRET`
- [ ] External penetration test

### Carrier acceptance checklist
- [ ] Lab test with 2 carrier SMPP simulators (not `carrier-simulator`)
- [ ] DLR round-trip verified at 100 TPS × 30 minutes per carrier
- [ ] Failover test: kill primary carrier session → traffic switches to secondary within 10 s
- [ ] Confirm CDR count = submitted count for each carrier

### First customer onboarding
- [ ] Create tenant in portal (auth-service + config-service)
- [ ] Assign rate card (billing-api)
- [ ] Issue API key (auth-service)
- [ ] Customer sends first live message via SMPP or HTTP
- [ ] Customer views CDR in portal

**Gate: First revenue.**

---

## Summary Table

| Stage | Name | Effort | Key Deliverable | Gate |
|---|---|---|---|---|
| **1** | Go Dependencies | 15 min | go.sum on all 17 services | `ls services/*/go.sum \| wc -l` = 17 |
| **2** | Verify Stack | 1–2 h | Core pipeline end-to-end | All /health → 200; CDR row written |
| **3** | Frontend Ph2 | 3–5 d | Dashboard + Send + Message Log | Send from portal, see in log |
| **4** | CI/CD | 2–3 d | GitHub Actions per stack | Bad PR blocked by CI |
| **5** | Frontend Ph3 | 2–3 d | Carriers + Routes + MNP | Add carrier, route message to it |
| **6** | Testing | 1 wk | Unit + integration tests | make test green, ≥80% coverage |
| **7** | Frontend Ph4 | 4–6 d | Campaigns + Templates + Numbers | Schedule campaign, confirm CDRs |
| **8** | Frontend Ph5 | 3–4 d | Analytics + Revenue reports | 30-day chart renders |
| **9** | Frontend Ph6 | 3–4 d | Firewall + Fraud + Compliance | Block a sender from portal |
| **10** | Frontend Ph7 | 2 d | OTT channel config | Mock WhatsApp send from portal |
| **11** | Frontend Ph8 | 4–5 d | NOC + Admin | Live health scores via SignalR |
| **12** | Frontend Ph9 | 2–3 d | Sandbox + Webhooks + API Docs | Full developer self-service |
| **13** | Infrastructure | 2–3 wk | Helm + OpenTofu + ArgoCD | helm install on kind succeeds |
| **14** | Load Testing | 1 wk | 1,000 TPS × 1 h, zero loss | CDR count = submitted count |
| **15** | First Customer | 2–4 wk | Secure + carrier-accepted | First revenue |

**Start here today → Stage 1.**
