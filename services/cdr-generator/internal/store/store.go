package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/smshub/cdr-generator/internal/model"
)

const createTable = `
CREATE TABLE IF NOT EXISTS cdrs (
    message_uuid      TEXT PRIMARY KEY,
    tenant_id         TEXT NOT NULL,
    carrier_id        TEXT,
    carrier_msg_id    TEXT,
    carrier_session_id TEXT NOT NULL DEFAULT '',
    source_addr       TEXT NOT NULL,
    destination_addr  TEXT NOT NULL,
    encoding          TEXT,
    submitted_at_ms   BIGINT,
    done_at_ms        BIGINT,
    status            TEXT NOT NULL DEFAULT 'SUBMITTED',
    error_code        TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS cdrs_tenant_id_idx ON cdrs (tenant_id);
CREATE INDEX IF NOT EXISTS cdrs_submitted_at_idx ON cdrs (submitted_at_ms);
ALTER TABLE cdrs ADD COLUMN IF NOT EXISTS carrier_session_id TEXT NOT NULL DEFAULT '';
`

// CDR is a single billing/audit record returned by Lookup.
type CDR struct {
	MessageUUID      string
	TenantID         string
	CarrierID        string
	CarrierMsgID     string
	CarrierSessionID string
	SourceAddr       string
	DestinationAddr  string
	Encoding         string
	SubmittedAtMs    int64
	DoneAtMs         int64
	Status           string
	ErrorCode        string
}

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err := pool.Exec(ctx, createTable); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// RecordSubmit inserts a CDR row when a message enters the platform.
// ON CONFLICT DO NOTHING makes re-delivery of the same Pulsar message a safe no-op.
func (s *Store) RecordSubmit(ctx context.Context, env model.MessageEnvelope) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cdrs (
			message_uuid, tenant_id, source_addr, destination_addr,
			encoding, submitted_at_ms, status, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,'SUBMITTED',now())
		ON CONFLICT (message_uuid) DO NOTHING`,
		env.MessageUUID, env.TenantID, env.SourceAddr, env.DestinationAddr,
		env.Encoding, env.ReceivedAtMs,
	)
	return err
}

// RecordDLR upserts the CDR row with the delivery outcome.
// If the ingest consumer hasn't written the row yet, it creates it;
// otherwise it updates only the delivery fields.
func (s *Store) RecordDLR(ctx context.Context, ev model.DLREvent) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cdrs (
			message_uuid, tenant_id, carrier_id, carrier_msg_id, carrier_session_id,
			source_addr, destination_addr,
			done_at_ms, status, error_code, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,now())
		ON CONFLICT (message_uuid) DO UPDATE SET
			carrier_id         = EXCLUDED.carrier_id,
			carrier_msg_id     = EXCLUDED.carrier_msg_id,
			carrier_session_id = EXCLUDED.carrier_session_id,
			done_at_ms         = EXCLUDED.done_at_ms,
			status             = EXCLUDED.status,
			error_code         = EXCLUDED.error_code,
			updated_at         = now()`,
		ev.MessageUUID, ev.TenantID, ev.CarrierID, ev.CarrierMsgID, ev.CarrierSessionID,
		ev.SourceAddr, ev.DestinationAddr,
		ev.DoneAtMs, ev.Status, ev.ErrorCode,
	)
	return err
}

// Lookup retrieves a CDR by message UUID. Returns (cdr, true, nil) if found,
// (CDR{}, false, nil) if not found, or (CDR{}, false, err) on error.
func (s *Store) Lookup(ctx context.Context, messageUUID string) (CDR, bool, error) {
	var c CDR
	err := s.pool.QueryRow(ctx, `
		SELECT message_uuid, tenant_id,
		       COALESCE(carrier_id,''), COALESCE(carrier_msg_id,''),
		       carrier_session_id,
		       source_addr, destination_addr,
		       COALESCE(encoding,''),
		       COALESCE(submitted_at_ms,0), COALESCE(done_at_ms,0),
		       status, COALESCE(error_code,'')
		FROM cdrs WHERE message_uuid = $1`, messageUUID).
		Scan(
			&c.MessageUUID, &c.TenantID,
			&c.CarrierID, &c.CarrierMsgID,
			&c.CarrierSessionID,
			&c.SourceAddr, &c.DestinationAddr,
			&c.Encoding,
			&c.SubmittedAtMs, &c.DoneAtMs,
			&c.Status, &c.ErrorCode,
		)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return CDR{}, false, nil
		}
		return CDR{}, false, err
	}
	return c, true, nil
}
