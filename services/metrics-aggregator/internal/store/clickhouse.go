package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// MetricRow is a single business metric data point stored in ClickHouse.
type MetricRow struct {
	Timestamp   time.Time
	ServiceName string
	TenantID    string
	MetricName  string
	Labels      map[string]string
	Value       float64
}

// Store wraps a ClickHouse connection.
type Store struct {
	conn driver.Conn
	db   string
}

func New(ctx context.Context, addr, db, user, password string) (*Store, error) {
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{addr},
		Auth: clickhouse.Auth{
			Database: db,
			Username: user,
			Password: password,
		},
		DialTimeout:     10 * time.Second,
		MaxOpenConns:    5,
		MaxIdleConns:    2,
		ConnMaxLifetime: time.Hour,
	})
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(ctx); err != nil {
		return nil, err
	}
	return &Store{conn: conn, db: db}, nil
}

func (s *Store) EnsureSchema(ctx context.Context) error {
	if err := s.conn.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+s.db); err != nil {
		return err
	}
	return s.conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS `+s.db+`.service_metrics (
			timestamp   DateTime,
			service_name LowCardinality(String),
			tenant_id    LowCardinality(String),
			metric_name  LowCardinality(String),
			labels       String,
			value        Float64
		) ENGINE = MergeTree()
		ORDER BY (timestamp, service_name, tenant_id, metric_name)
	`)
}

func (s *Store) WriteBatch(ctx context.Context, rows []MetricRow) error {
	if len(rows) == 0 {
		return nil
	}
	batch, err := s.conn.PrepareBatch(ctx, "INSERT INTO "+s.db+".service_metrics")
	if err != nil {
		return err
	}
	for _, r := range rows {
		labelsJSON, _ := json.Marshal(r.Labels)
		if err := batch.Append(r.Timestamp, r.ServiceName, r.TenantID, r.MetricName, string(labelsJSON), r.Value); err != nil {
			return err
		}
	}
	return batch.Send()
}

func (s *Store) Close() error {
	return s.conn.Close()
}
