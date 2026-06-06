package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS pending_dlr (
    carrier_msg_id     TEXT        PRIMARY KEY,
    message_uuid       TEXT        NOT NULL,
    tenant_id          TEXT        NOT NULL,
    carrier_id         TEXT        NOT NULL,
    carrier_session_id TEXT        NOT NULL DEFAULT '',
    source_addr        TEXT        NOT NULL DEFAULT '',
    destination_addr   TEXT        NOT NULL DEFAULT '',
    submitted_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at         TIMESTAMPTZ NOT NULL
);
ALTER TABLE pending_dlr ADD COLUMN IF NOT EXISTS carrier_session_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_pending_dlr_expires ON pending_dlr(expires_at);
`

// PendingDLR is stored when a message is submitted to a carrier and removed when the DLR arrives.
type PendingDLR struct {
	CarrierMsgID     string
	MessageUUID      string
	TenantID         string
	CarrierID        string
	CarrierSessionID string
	SourceAddr       string
	DestinationAddr  string
	ExpiresAt        time.Time
}

// Store wraps a pgxpool for DLR correlation operations.
type Store struct {
	pool *pgxpool.Pool
}

// New connects to PostgreSQL and ensures the pending_dlr schema exists.
func New(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool: %w", err)
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("schema init: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Ping checks the database connection.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Close releases all connections.
func (s *Store) Close() {
	s.pool.Close()
}

// Save inserts a pending DLR record; silently ignores duplicate carrier_msg_id.
func (s *Store) Save(ctx context.Context, p PendingDLR) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO pending_dlr
		     (carrier_msg_id, message_uuid, tenant_id, carrier_id,
		      carrier_session_id, source_addr, destination_addr, expires_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT (carrier_msg_id) DO NOTHING`,
		p.CarrierMsgID, p.MessageUUID, p.TenantID, p.CarrierID,
		p.CarrierSessionID, p.SourceAddr, p.DestinationAddr, p.ExpiresAt,
	)
	return err
}

// Lookup retrieves a pending DLR by the carrier-assigned message ID.
// Returns (record, true, nil) on success, (zero, false, nil) if not found.
func (s *Store) Lookup(ctx context.Context, carrierMsgID string) (PendingDLR, bool, error) {
	var p PendingDLR
	err := s.pool.QueryRow(ctx,
		`SELECT carrier_msg_id, message_uuid, tenant_id, carrier_id,
		        carrier_session_id, source_addr, destination_addr, expires_at
		 FROM pending_dlr WHERE carrier_msg_id = $1`,
		carrierMsgID,
	).Scan(
		&p.CarrierMsgID, &p.MessageUUID, &p.TenantID, &p.CarrierID,
		&p.CarrierSessionID, &p.SourceAddr, &p.DestinationAddr, &p.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PendingDLR{}, false, nil
		}
		return PendingDLR{}, false, err
	}
	return p, true, nil
}

// Delete removes a pending DLR record after it has been fully processed.
func (s *Store) Delete(ctx context.Context, carrierMsgID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM pending_dlr WHERE carrier_msg_id = $1`,
		carrierMsgID,
	)
	return err
}

// DeleteExpired removes all records whose TTL has passed.
// Returns the number of rows deleted.
func (s *Store) DeleteExpired(ctx context.Context) (int64, error) {
	result, err := s.pool.Exec(ctx, `DELETE FROM pending_dlr WHERE expires_at < NOW()`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
