# Pulsar Topic Contracts

Golden-file JSON Schemas for every Pulsar topic. Every producer service validates its output against the relevant schema in CI. **Breaking changes** (removed fields, type changes, removed enum values) must update the schema AND bump the topic name — never silently break consumers.

| Schema file | Topic | Locked since | Producers |
|---|---|---|---|
| `ingest.smpp.raw.schema.json` | `persistent://public/default/ingest.smpp.raw` | Phase 1 | smpp-gateway, http-gateway |
| `routing.decisions.schema.json` | `persistent://public/default/routing.decisions` | Phase 1 | routing-engine |
| `delivery.dlr.schema.json` | `persistent://public/default/delivery.dlr` | Phase 1 | delivery-manager |
| `fraud.decisions.schema.json` | `persistent://public/default/fraud.decisions` | Phase 2 | fraud-detection |
| `billing.cdrs.schema.json` | `persistent://public/default/billing.cdrs` | Phase 3 | cdr-generator |
| `carrier.ingress.raw.schema.json` | `persistent://public/default/carrier.ingress.raw` | Phase 5 | diameter-gateway, ss7-gateway |

## Adding a new topic

1. Create `<topic-name>.schema.json` in this directory.
2. Add the schema to the table above.
3. Add a CI step to the producer service that serialises a sample struct and validates it against the schema using `jsonschema` (Go) or `NJsonSchema` (.NET).
