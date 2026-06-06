# Portal Frontend — Phase-wise Build Plan

Enterprise A2P SMS Hub customer portal. Built on React 19 + Vite 6 + MUI v6 + TanStack Query v5 + Zustand v5 + React Hook Form + Zod.

**Current state (Phase 1 complete):** Login, Messages (billing records), Balance, API Keys — 4 pages, auth foundation wired.  
**Target state:** 35 pages across 9 phases covering every backend service.

---

## Baseline — Already Built

| File | What it does |
|---|---|
| `src/store/authStore.ts` | Zustand JWT store, persisted to localStorage |
| `src/api/client.ts` | `apiFetch` — Bearer auth, 401 redirect, 204 handling |
| `src/api/auth.ts` | Login, refresh, API key CRUD |
| `src/api/billing.ts` | Balance, top-up, billing records |
| `src/components/AppLayout.tsx` | Sidebar drawer + AppBar |
| `src/components/ProtectedRoute.tsx` | Auth guard |
| `src/pages/LoginPage.tsx` | Email/password, Zod, JWT parse |
| `src/pages/MessagesPage.tsx` | Billing records table, pagination |
| `src/pages/BalancePage.tsx` | Balance + top-up dialog |
| `src/pages/ApiKeysPage.tsx` | Create/revoke API keys |

Vite proxy already maps `/api/auth`, `/api/balances`, `/api/billing-records`, `/api/carriers`, `/api/routes`, `/api/tenants` to the correct backend ports.

---

## Phase 2 — Dashboard & Core Messaging
**Goal:** Every user lands on a live dashboard and can send messages from the portal.  
**New pages:** 3 | **New API modules:** 3

### Pages

#### `DashboardPage` (`/`)
- **Stats row:** Total messages today, delivery rate %, current TPS, account balance
- **Traffic chart:** Line chart (Recharts) — messages/hour last 24 h (analytics-api `/api/analytics/traffic`)
- **Delivery funnel:** Submitted → Delivered → Failed donut chart
- **Quick actions:** Send Message button, Top-up Balance button
- **Recent messages:** Last 10 CDRs mini-table

#### `SendMessagePage` (`/send`)
- **Single send form:** Source addr, destination (E.164), message text, channel selector (SMS/WhatsApp/RCS/Viber/Telegram), character counter, unicode detection
- **Batch send tab:** CSV upload (drag-drop), column mapping, preview first 5 rows, submit to `http-gateway POST /v2/messages/batch`
- **Response:** Message UUID displayed with copy button, status polling every 2 s for 30 s

#### `MessageLogPage` (`/messages`) — replaces MessagesPage
- **Filters:** Date range picker, status (SUBMITTED/DELIVERED/FAILED), source addr, destination addr, tenant (admin only)
- **Table:** UUID, source, destination, status chip, channel badge, carrier, submitted_at, delivered_at, cost
- **Row expand:** Full CDR detail drawer — DLR trace timeline, raw metadata
- **Export:** CSV download of filtered results

### New API modules
- `src/api/messages.ts` — POST /v2/messages, POST /v2/messages/batch, GET /cdrs/{uuid} (cdr-generator :8086)
- `src/api/analytics.ts` — GET /api/analytics/traffic, /summary, /carriers, /destinations (analytics-api :8096)
- `src/api/config.ts` — GET/POST/PUT/DELETE /api/carriers, /api/routes, /api/tenants (config-service :8087)

### Vite proxy additions
```ts
'/api/v2':    { target: 'http://localhost:8090' },   // http-gateway
'/cdrs':      { target: 'http://localhost:8086' },   // cdr-generator
'/api/analytics': { target: 'http://localhost:8096' } // analytics-api
```

### Components
- `StatCard` — icon + value + delta chip (reused across entire app)
- `StatusChip` — colour-coded (green=DELIVERED, red=FAILED, grey=SUBMITTED)
- `ChannelBadge` — SMS/WA/RCS/Viber/Telegram icon + label
- `DateRangePicker` — wraps MUI DatePicker (date-fns)
- `CsvUploader` — drag-drop zone + column mapper

### Dependencies to add
```bash
npm install recharts date-fns @mui/x-date-pickers
```

---

## Phase 3 — Routing & Carrier Management
**Goal:** Operators can manage carriers, routes, and MNP lookups without touching the database.  
**New pages:** 3 | **Backed by:** config-service, routing-engine, mnp-service, number-intelligence

### Pages

#### `CarriersPage` (`/routing/carriers`)
- Table: carrier name, SMPP host:port, system ID, TPS limit, status
- Add/Edit dialog: form with Zod validation for all SMPP fields
- Delete with confirmation
- **Test connection button** — POST /api/carriers/{id}/test (returns latency)

#### `RoutesPage` (`/routing/routes`)
- Table: destination prefix, carrier, strategy (LCR/WATERFALL), priority, daily quota, TPS limit, active toggle
- Add/Edit dialog: E.164 prefix input with format hint, strategy selector, carrier dropdown (from CarriersPage data)
- Drag-reorder for WATERFALL priority
- **Route test tool** — enter a phone number → shows which route/carrier would be selected

#### `MnpLookupPage` (`/routing/mnp`)
- Single lookup: enter MSISDN → show MCC, MNC, network name, ported status, country
- Batch lookup: paste up to 50 numbers → table of results
- **Backed by:** number-intelligence GET /api/lookup (`:8102`), mnp-service GET /api/mnp (`:8092`)

### Components
- `CarrierForm` — reusable in add/edit dialog
- `RouteForm` — prefix input with E.164 hint, carrier select
- `SortableRouteList` — drag-handle for waterfall ordering (react-beautiful-dnd or MUI SortableContext)

### Vite proxy additions
```ts
'/api/mnp':    { target: 'http://localhost:8092' },
'/api/lookup': { target: 'http://localhost:8102' }
```

---

## Phase 4 — Campaigns, Templates & Number Management
**Goal:** Marketing teams can build, schedule, and track bulk messaging campaigns end-to-end.  
**New pages:** 6 | **Backed by:** campaign-service, sender-id-manager, short-code-manager

### Pages

#### `CampaignsPage` (`/campaigns`)
- Table: name, status chip (DRAFT/SCHEDULED/RUNNING/PAUSED/COMPLETED/FAILED), channel, total contacts, sent, delivered %, created date
- **Create Campaign** wizard (stepper):
  1. Name + channel
  2. Select contact list
  3. Select/create template
  4. Schedule (immediate or datetime picker)
  5. Review + launch
- **Live progress bar** — SignalR or polling while RUNNING
- Pause / Resume / Cancel actions

#### `ContactListsPage` (`/campaigns/contacts`)
- Table of lists: name, contact count, created date
- Create list dialog
- **List detail:** contacts table with search, add individual contact, CSV import
- Custom fields display (JSON badge)

#### `TemplatesPage` (`/campaigns/templates`)
- Table: name, channel, body preview, variable count
- Editor: textarea with `{{variable}}` highlighting, live preview with sample values, character counter

#### `SenderIdsPage` (`/numbers/sender-ids`)
- Table: sender ID, type (ALPHA/SHORT/LONG), status chip, country coverage
- **Register new:** multi-step form (type, value, country list, supporting docs upload)
- Per-country approval status matrix (rows=countries, columns=status)
- View history of status changes

#### `ShortCodesPage` (`/numbers/short-codes`)
- Table: short code, type, country, status
- **Keywords tab:** table of keywords per code, action (RESPOND/FORWARD/UNSUBSCRIBE), case-sensitive toggle
- **MO routing tab:** destination for inbound messages

#### `CampaignDetailPage` (`/campaigns/:id`)
- Header: name, status, channel, schedule time
- Progress ring: sent / total contacts
- Stats: delivered, failed, pending, delivery rate
- Message log filtered to this campaign_id
- Export results CSV

### Components
- `CampaignWizard` — MUI Stepper with validation per step
- `TemplateEditor` — textarea + variable highlight + live preview
- `ContactImporter` — CSV drag-drop + field mapping
- `ProgressRing` — recharts RadialBarChart

### Vite proxy additions
```ts
'/api/campaigns':    { target: 'http://localhost:8094' },
'/api/contact-lists':{ target: 'http://localhost:8094' },
'/api/templates':    { target: 'http://localhost:8094' },
'/api/sender-ids':   { target: 'http://localhost:8091' },
'/api/short-codes':  { target: 'http://localhost:8095' }
```

---

## Phase 5 — Analytics & Revenue Reports
**Goal:** Full self-service reporting — traffic, delivery, revenue, carrier performance.  
**New pages:** 4 | **Backed by:** analytics-api, revenue-assurance

### Pages

#### `TrafficAnalyticsPage` (`/analytics/traffic`)
- **Controls:** date range, bucket (hour/day/week), tenant filter (admin), destination country filter
- **Charts:**
  - Area chart — message volume over time
  - Bar chart — volume by destination country (top 10)
  - Line chart — multi-carrier TPS comparison
- **Table:** time bucket, submitted, delivered, failed, delivery rate

#### `DeliveryReportsPage` (`/analytics/delivery`)
- Delivery rate trend line chart
- Failed reason breakdown pie chart (by carrier return code)
- DLR latency histogram (p50/p95/p99)
- Worst-performing routes table

#### `RevenueReportsPage` (`/analytics/revenue`)
- Revenue vs cost margin waterfall chart
- Rate card utilisation table
- Top tenants by spend (admin only)
- **Revenue assurance:** discrepancy list from revenue-assurance service, severity chips

#### `ScheduledReportsPage` (`/analytics/scheduled`)
- Table of saved report configs (name, frequency, last run, recipients)
- Create/edit: report type + filters + schedule + email recipients

### Components
- `ChartCard` — title + recharts chart + export PNG button
- `MetricsTable` — sortable table with sparkline column
- `DiscrepancyBadge` — MissingBilling (red) / AmountMismatch (orange) / ExtraBilling (yellow)

### Vite proxy additions
```ts
'/api/revenue-assurance': { target: 'http://localhost:8103' }
```

---

## Phase 6 — Security & Compliance
**Goal:** Security teams can manage firewall rules, fraud thresholds, and compliance lists live — no service restarts.  
**New pages:** 4 | **Backed by:** sms-firewall, fraud-detection, compliance-engine, carrier-firewall

### Pages

#### `SmsFirewallPage` (`/security/firewall`)
- **Three tabs:** Source Blocks | Destination Blocks | Content Patterns
- Each tab: rules table with add/delete, live-enable toggle
- **Stats strip:** messages evaluated today, block rate, last rule match
- Rule change confirmation dialog (changes take effect immediately)

#### `FraudRulesPage` (`/security/fraud`)
- **Velocity rule:** current limit (msgs/sender/60s), adjust slider + save
- **SMS Pumping rule:** burst threshold (msgs/prefix/3600s), adjust + save
- **Grey Route list:** table of 4-digit prefixes, add/remove
- **Fraud event log:** recent BLOCK decisions with tenant, source, rule triggered
- POST /api/fraud/check — test a message against all rules

#### `CarrierFirewallPage` (`/security/carrier-firewall`)
- Tabs: Blocked GTs | Blocked IMSIs | GT Prefixes
- Same add/remove table pattern as SmsFirewallPage
- Only visible to Admin role

#### `CompliancePage` (`/security/compliance`)
- **DNC Registry tab:** search MSISDN, add/remove to global or tenant list, expiry date, bulk CSV import
- **Quiet Hours tab:** per-timezone schedule table, add/edit dialog with timezone picker
- **10DLC Campaigns tab:** campaign ID, brand, status, registered numbers
- **GDPR Requests tab:** data subject request log, status (PENDING/COMPLETED), download subject data

### Components
- `RuleTable` — generic add/delete table with confirm dialog (reused in all 4 firewall pages)
- `FraudTestPanel` — inline message tester returning rule match + score
- `TimezoneScheduler` — quiet hours editor with visual 24-h grid

### Vite proxy additions
```ts
'/api/firewall':          { target: 'http://localhost:8099' },
'/api/fraud':             { target: 'http://localhost:8093' },
'/api/carrier-firewall':  { target: 'http://localhost:8111' },
'/api/compliance':        { target: 'http://localhost:8101' }
```

---

## Phase 7 — OTT Channel Configuration
**Goal:** Business owners configure WhatsApp, RCS, Viber, and Telegram without any DevOps involvement.  
**New pages:** 1 multi-tab page | **Backed by:** whatsapp-gateway, rcs-gateway, viber-gateway, telegram-gateway

### Page

#### `ChannelsPage` (`/channels`)
Four tabs — one per channel. Each tab follows the same pattern:

**WhatsApp tab**
- Status card: connected / mock mode
- Fields: Access Token (masked), Phone Number ID
- Webhook URL (read-only, copy button): `https://yourdomain/api/whatsapp/webhook`
- Verify token field + save
- Send test message form

**RCS tab**
- Status card, API Key, Agent ID fields
- SMS Fallback toggle
- Send test message

**Viber tab**
- Status card, Auth Token (masked), Bot Name
- Webhook URL (read-only)
- Send test message

**Telegram tab**
- Status card, Bot Token (masked), Webhook Secret
- Webhook URL (read-only) + Register Webhook button
- Send test message

**Common pattern per tab:**
- Config saved to environment (shows "restart required" notice until service reflects new values)
- Last received webhook event log (last 10 entries)

### Vite proxy additions
```ts
'/api/whatsapp': { target: 'http://localhost:8105' },
'/api/rcs':      { target: 'http://localhost:8106' },
'/api/viber':    { target: 'http://localhost:8107' },
'/api/telegram': { target: 'http://localhost:8108' }
```

---

## Phase 8 — NOC Dashboard & Administration
**Goal:** Operations and platform admins have full control — live carrier health, tenant management, rate cards, user RBAC.  
**New pages:** 6 | **Backed by:** noc-backend (SignalR), auth-service, billing-api, config-service

### Pages

#### `NocDashboardPage` (`/noc`)
- **Live carrier health grid** — card per carrier: health score gauge (0–100), TPS bar, DLR rate, latency, status colour (green/amber/red)
- **Alert feed** — real-time list via SignalR `/hubs/noc`, OPEN/RESOLVED chips
- **Alert rules table** — threshold + metric + carrier + severity, add/edit/delete
- **Health history chart** — 24 h health score trend per carrier
- **SignalR:** `@microsoft/signalr` npm package, reconnects automatically

#### `TenantsPage` (`/admin/tenants`)
- Table: tenant ID, name, status (ACTIVE/SUSPENDED), max TPS, daily quota, created
- Add/Edit dialog: Zod form
- Suspend / reactivate action

#### `UsersPage` (`/admin/users`)
- Table: email, role (Admin/Operator/Viewer), tenant, status, last login
- Invite user dialog: email + role + tenant
- Reset password action
- Role change select

#### `RateCardsPage` (`/admin/rate-cards`)
- Table: destination prefix, rate (per message), currency, tenant (empty = default), effective date
- Add/Edit dialog with prefix format hint
- Bulk CSV import
- **Margin calculator** — enter cost rate → shows margin % and suggested sell rate

#### `PaymentMethodsPage` (`/billing/payments`)
- Saved Stripe cards list (last4, brand, expiry)
- **Auto top-up rule:** threshold amount + top-up amount, toggle on/off
- Payment history table: date, amount, method, status
- Manual top-up form

#### `ResellerPage` (`/admin/reseller`) — Admin only
- Per-tenant markup % configuration table
- White-label branding settings (logo upload, primary colour, portal domain)

### Dependencies to add
```bash
npm install @microsoft/signalr
```

### Vite proxy additions
```ts
'/api/noc':     { target: 'http://localhost:8100' },
'/hubs/noc':    { target: 'http://localhost:8100', ws: true },
'/api/users':   { target: 'http://localhost:8089' },
'/api/payments':{ target: 'http://localhost:8097' }
```

---

## Phase 9 — Developer Zone
**Goal:** Technical users self-serve — sandbox testing, API docs, webhook inspection.  
**New pages:** 3 | **Backed by:** sandbox-service, http-gateway, auth-service

### Pages

#### `SandboxPage` (`/developer/sandbox`)
- **Active sessions table** — session ID, bind time, message count, DLR config
- **Per-session config panel:** DLR delay (ms), success rate slider, max messages
- **Message replay:** select a message → resend DLR with chosen status
- **SMPP connect guide:** copy-paste credentials block (localhost:2777, system_id: sandbox, password: password)
- **Test API section:** form to send a message using a test API key → see the result JSON

#### `WebhooksPage` (`/developer/webhooks`)
- Inbound webhook URL display + copy (for MO messages)
- Event log table: timestamp, event type, payload preview, HTTP status returned
- **Retry** button for failed deliveries
- Payload inspector drawer: full JSON with syntax highlight

#### `ApiDocsPage` (`/developer/api-docs`)
- Embedded Swagger UI pointed at http-gateway's `/openapi.json`
- API key selector (from user's keys) auto-fills the Authorize button
- Code snippets panel: curl / Node.js / Python / Go per endpoint

### Dependencies to add
```bash
npm install swagger-ui-react react-syntax-highlighter
```

### Vite proxy additions
```ts
'/api/sandbox':  { target: 'http://localhost:8098' },
'/sessions':     { target: 'http://localhost:8098' },
'/openapi.json': { target: 'http://localhost:8090' }
```

---

## Cross-Cutting Work (Alongside All Phases)

### Navigation — update `AppLayout.tsx` per phase

Add nav sections as phases land:

```
Phase 2: Dashboard, Send Message, Message Log
Phase 3: Routing → Carriers, Routes, MNP Lookup
Phase 4: Campaigns, Contact Lists, Templates, Sender IDs, Short Codes
Phase 5: Analytics → Traffic, Delivery, Revenue, Scheduled
Phase 6: Security → Firewall, Fraud, Carrier Firewall, Compliance
Phase 7: Channels
Phase 8: NOC, Admin → Tenants, Users, Rate Cards, Reseller, Payments
Phase 9: Developer → Sandbox, Webhooks, API Docs
```

### RBAC — route guards per role

| Route prefix | Admin | Operator | Viewer |
|---|---|---|---|
| `/admin/*` | ✓ | ✗ | ✗ |
| `/noc` | ✓ | ✓ | ✗ |
| `/security/*` | ✓ | ✓ | ✗ |
| `/routing/*` | ✓ | ✓ | ✗ |
| `/analytics/*` | ✓ | ✓ | ✓ |
| `/developer/*` | ✓ | ✓ | ✗ |

Add `RoleGuard` component wrapping role-restricted routes — redirect to `/` with a toast if insufficient role.

### Shared components (build once, reuse everywhere)

| Component | Used in |
|---|---|
| `StatCard` | Dashboard, NOC, Campaign Detail |
| `StatusChip` | Messages, Campaigns, Sender IDs, Users |
| `ChannelBadge` | Messages, Campaigns, Channels |
| `RuleTable` | Firewall, Fraud, Carrier Firewall |
| `ConfirmDialog` | Any destructive action |
| `CsvUploader` | Contact Lists, Rate Cards, DNC |
| `ChartCard` | All analytics pages |
| `EmptyState` | Every empty table |
| `PageHeader` | Title + breadcrumb + primary action button |

### Error handling & UX

- Global error boundary wrapping `<App>`
- Toast notifications (MUI Snackbar) for all mutations: success (green) / error (red)
- Skeleton loaders for all tables and charts while fetching
- Optimistic updates for toggles (firewall rules, route active status)

---

## Phase Summary

| Phase | Pages | Key Feature | Backend Services |
|---|---|---|---|
| **1** ✅ | 4 | Auth, Messages, Balance, API Keys | auth-service, billing-api |
| **2** | 3 | Dashboard, Send, Message Log | http-gateway, cdr-generator, analytics-api |
| **3** | 3 | Carriers, Routes, MNP | config-service, routing-engine, mnp-service, number-intelligence |
| **4** | 6 | Campaigns, Templates, Contacts, Sender IDs, Short Codes | campaign-service, sender-id-manager, short-code-manager |
| **5** | 4 | Traffic, Delivery, Revenue, Scheduled Reports | analytics-api, revenue-assurance |
| **6** | 4 | SMS Firewall, Fraud, Carrier Firewall, Compliance | sms-firewall, fraud-detection, carrier-firewall, compliance-engine |
| **7** | 1 | OTT Channel Config (WA/RCS/Viber/TG) | whatsapp-gateway, rcs-gateway, viber-gateway, telegram-gateway |
| **8** | 6 | NOC Live Dashboard, Tenants, Users, Rate Cards | noc-backend, auth-service, billing-api |
| **9** | 3 | Sandbox, Webhooks, API Docs | sandbox-service, http-gateway |
| **Total** | **34** | Full enterprise portal | All 30 services |

---

## File Structure (Target)

```
src/
├── api/
│   ├── client.ts          (existing)
│   ├── auth.ts            (existing)
│   ├── billing.ts         (existing)
│   ├── messages.ts        Phase 2
│   ├── analytics.ts       Phase 2
│   ├── config.ts          Phase 2/3
│   ├── campaigns.ts       Phase 4
│   ├── senderIds.ts       Phase 4
│   ├── shortCodes.ts      Phase 4
│   ├── firewall.ts        Phase 6
│   ├── fraud.ts           Phase 6
│   ├── compliance.ts      Phase 6
│   ├── channels.ts        Phase 7
│   ├── noc.ts             Phase 8
│   └── sandbox.ts         Phase 9
├── components/
│   ├── AppLayout.tsx      (existing — nav updated each phase)
│   ├── ProtectedRoute.tsx (existing)
│   ├── RoleGuard.tsx      Phase 2
│   ├── StatCard.tsx       Phase 2
│   ├── StatusChip.tsx     Phase 2
│   ├── ChannelBadge.tsx   Phase 2
│   ├── DateRangePicker.tsx Phase 2
│   ├── CsvUploader.tsx    Phase 4
│   ├── RuleTable.tsx      Phase 6
│   ├── ChartCard.tsx      Phase 5
│   ├── ConfirmDialog.tsx  Phase 3
│   ├── EmptyState.tsx     Phase 2
│   └── PageHeader.tsx     Phase 2
├── pages/
│   ├── LoginPage.tsx      (existing)
│   ├── DashboardPage.tsx  Phase 2
│   ├── SendMessagePage.tsx Phase 2
│   ├── MessageLogPage.tsx Phase 2 (replaces MessagesPage)
│   ├── BalancePage.tsx    (existing)
│   ├── ApiKeysPage.tsx    (existing)
│   ├── routing/
│   │   ├── CarriersPage.tsx     Phase 3
│   │   ├── RoutesPage.tsx       Phase 3
│   │   └── MnpLookupPage.tsx    Phase 3
│   ├── campaigns/
│   │   ├── CampaignsPage.tsx    Phase 4
│   │   ├── CampaignDetailPage.tsx Phase 4
│   │   ├── ContactListsPage.tsx Phase 4
│   │   └── TemplatesPage.tsx    Phase 4
│   ├── numbers/
│   │   ├── SenderIdsPage.tsx    Phase 4
│   │   └── ShortCodesPage.tsx   Phase 4
│   ├── analytics/
│   │   ├── TrafficPage.tsx      Phase 5
│   │   ├── DeliveryPage.tsx     Phase 5
│   │   ├── RevenuePage.tsx      Phase 5
│   │   └── ScheduledPage.tsx    Phase 5
│   ├── security/
│   │   ├── SmsFirewallPage.tsx  Phase 6
│   │   ├── FraudRulesPage.tsx   Phase 6
│   │   ├── CarrierFirewallPage.tsx Phase 6
│   │   └── CompliancePage.tsx   Phase 6
│   ├── ChannelsPage.tsx         Phase 7
│   ├── NocDashboardPage.tsx     Phase 8
│   ├── admin/
│   │   ├── TenantsPage.tsx      Phase 8
│   │   ├── UsersPage.tsx        Phase 8
│   │   ├── RateCardsPage.tsx    Phase 8
│   │   ├── ResellerPage.tsx     Phase 8
│   │   └── PaymentMethodsPage.tsx Phase 8
│   └── developer/
│       ├── SandboxPage.tsx      Phase 9
│       ├── WebhooksPage.tsx     Phase 9
│       └── ApiDocsPage.tsx      Phase 9
└── store/
    ├── authStore.ts       (existing)
    └── uiStore.ts         Phase 2 (toast notifications, sidebar collapse)
```
