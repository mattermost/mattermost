// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package outbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

const (
	DefaultMaxBacklog   = 100_000
	DefaultMaxAge       = 24 * time.Hour
	DefaultMaxFastRetry = 3
	NotifyChannel       = "plugin_events_wakeup"
)

type WakeupMode string

const (
	WakeupPoll   WakeupMode = "poll"   // Default behind PgBouncer / pooled Core (S7).
	WakeupListen WakeupMode = "listen" // Direct Postgres connection only (payload length == 0).
)

type DeliveryGuarantee string

const (
	GuaranteeTransactional        DeliveryGuarantee = "transactional"
	GuaranteePostCommitBestEffort DeliveryGuarantee = "post_commit_best_effort"
)

// EventGuaranteeTable freezes the per-event transactional vs. post-commit contract (S7, GC3 #1).
var EventGuaranteeTable = map[string]DeliveryGuarantee{
	"post_created":           GuaranteeTransactional,
	"post_updated":           GuaranteeTransactional,
	"post_deleted":           GuaranteeTransactional, // S11: hook class 4 (soft, permanent, retention purge)
	"channel_created":        GuaranteeTransactional,
	"channel_member_added":   GuaranteeTransactional,
	"channel_member_removed": GuaranteeTransactional,
	"user_has_logged_in":     GuaranteePostCommitBestEffort,
	"user_has_been_created":  GuaranteePostCommitBestEffort,
}

var (
	ErrPartitionHasUnacked = errors.New("outbox: cannot detach partition with unacked deliveries")
	ErrBacklogShed         = errors.New("outbox: delivery shed due to max_backlog cap")
)

// Event is an immutable domain event written to partitioned plugin_events.
type Event struct {
	ID          string
	EventType   string
	OrderingKey string
	PayloadJSON []byte
	CreatedAt   time.Time
}

// Delivery is a single plugin's leased outbox delivery item.
type Delivery struct {
	ID          int64
	EventID     string
	EventType   string
	PluginID    string
	OrderingKey string
	PayloadJSON []byte
	Attempts    int
	CreatedAt   time.Time
}

// DLQEntry is a self-contained dead-letter row carrying its own copy of payload_json (S7, GC3 #4).
type DLQEntry struct {
	ID          int64
	EventID     string
	EventType   string
	PluginID    string
	OrderingKey string
	PayloadJSON []byte
	LastError   string
	FailedAt    time.Time
}

type Config struct {
	WakeupMode   WakeupMode
	MaxBacklog   int
	MaxAge       time.Duration
	MaxRetries   int
	RetryBackoff time.Duration
	LeaseTTL     time.Duration
}

type Outbox struct {
	db        *sql.DB
	cfg       Config
	shedCount atomic.Int64
}

func New(db *sql.DB, cfg Config) *Outbox {
	if cfg.WakeupMode == "" {
		cfg.WakeupMode = WakeupPoll
	}
	if cfg.MaxBacklog <= 0 {
		cfg.MaxBacklog = DefaultMaxBacklog
	}
	if cfg.MaxAge <= 0 {
		cfg.MaxAge = DefaultMaxAge
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = DefaultMaxFastRetry
	}
	if cfg.RetryBackoff <= 0 {
		cfg.RetryBackoff = 50 * time.Millisecond
	}
	if cfg.LeaseTTL <= 0 {
		cfg.LeaseTTL = 5 * time.Second
	}
	return &Outbox{db: db, cfg: cfg}
}

func (o *Outbox) ShedCount() int64 {
	return o.shedCount.Load()
}

// EnsureSchema creates the time-partitioned plugin_events table (with a DEFAULT partition),
// plugin_event_deliveries, and payload-copying plugin_events_dlq.
func (o *Outbox) EnsureSchema(ctx context.Context) error {
	_, err := o.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS plugin_events (
    id           text        NOT NULL,
    event_type   text        NOT NULL,
    ordering_key text        NOT NULL,
    payload_json jsonb       NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

CREATE TABLE IF NOT EXISTS plugin_events_default
    PARTITION OF plugin_events DEFAULT;

CREATE TABLE IF NOT EXISTS plugin_event_deliveries (
    id               bigserial   PRIMARY KEY,
    event_id         text        NOT NULL,
    event_created_at timestamptz NOT NULL,
    plugin_id        text        NOT NULL,
    ordering_key     text        NOT NULL,
    status           text        NOT NULL DEFAULT 'pending', -- pending | leased | acked | dead_lettered
    attempts         int         NOT NULL DEFAULT 0,
    next_attempt_at  timestamptz NOT NULL DEFAULT now(),
    lease_holder     text        NOT NULL DEFAULT '',
    lease_expires_at timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_ped_pending
    ON plugin_event_deliveries (plugin_id, status, next_attempt_at, id);
CREATE INDEX IF NOT EXISTS idx_ped_ordering
    ON plugin_event_deliveries (plugin_id, ordering_key, status, id);
CREATE INDEX IF NOT EXISTS idx_ped_event_ts
    ON plugin_event_deliveries (event_created_at) WHERE status IN ('pending', 'leased');

CREATE TABLE IF NOT EXISTS plugin_events_dlq (
    id           bigserial   PRIMARY KEY,
    event_id     text        NOT NULL,
    event_type   text        NOT NULL,
    plugin_id    text        NOT NULL,
    ordering_key text        NOT NULL,
    payload_json jsonb       NOT NULL,
    last_error   text        NOT NULL,
    failed_at    timestamptz NOT NULL DEFAULT now()
);
`)
	return err
}

// CreateTimePartition attaches a dedicated time range partition for [from, to).
func (o *Outbox) CreateTimePartition(ctx context.Context, name string, from, to time.Time) error {
	q := fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s PARTITION OF plugin_events FOR VALUES FROM ('%s') TO ('%s')`,
		name, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339),
	)
	_, err := o.db.ExecContext(ctx, q)
	return err
}

// EnqueueTx writes the event and matching subscriber delivery rows inside tx (for transactional events).
//   - Zero subscribers -> zero delivery rows (GC3 #9).
//   - Backlog cap -> sheds deliveries above max_backlog and increments ShedCount (GC3 #7).
//   - WakeupListen -> emits payload-free NOTIFY (0 bytes, GC3 #8).
func (o *Outbox) EnqueueTx(ctx context.Context, tx *sql.Tx, ev Event, subscribers []string) (int, error) {
	if len(subscribers) == 0 {
		return 0, nil
	}
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = time.Now().UTC()
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO plugin_events (id, event_type, ordering_key, payload_json, created_at) VALUES ($1, $2, $3, $4, $5)`,
		ev.ID, ev.EventType, ev.OrderingKey, ev.PayloadJSON, ev.CreatedAt,
	); err != nil {
		return 0, err
	}

	inserted := 0
	for _, pluginID := range subscribers {
		var pending int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM plugin_event_deliveries WHERE plugin_id = $1 AND status IN ('pending', 'leased')`,
			pluginID,
		).Scan(&pending); err != nil {
			return inserted, err
		}
		if pending >= o.cfg.MaxBacklog {
			o.shedCount.Add(1)
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO plugin_event_deliveries (event_id, event_created_at, plugin_id, ordering_key, status) VALUES ($1, $2, $3, $4, 'pending')`,
			ev.ID, ev.CreatedAt, pluginID, ev.OrderingKey,
		); err != nil {
			return inserted, err
		}
		inserted++
	}

	if inserted > 0 && o.cfg.WakeupMode == WakeupListen {
		// Payload-free NOTIFY (0 bytes, GC3 #8).
		if _, err := tx.ExecContext(ctx, `SELECT pg_notify($1, '')`, NotifyChannel); err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

// ShedExpiredBacklog drops pending deliveries older than max_age (24h default, GC3 #7).
func (o *Outbox) ShedExpiredBacklog(ctx context.Context) (int64, error) {
	cutoff := time.Now().UTC().Add(-o.cfg.MaxAge)
	res, err := o.db.ExecContext(ctx,
		`DELETE FROM plugin_event_deliveries WHERE status = 'pending' AND created_at < $1`,
		cutoff,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	o.shedCount.Add(n)
	return n, nil
}

// ClaimNext leases the next eligible delivery for pluginID while strictly preserving
// per-(plugin_id, ordering_key) FIFO ordering under redelivery (GC3 #2).
func (o *Outbox) ClaimNext(ctx context.Context, pluginID, holderID string) (*Delivery, error) {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Select oldest pending/expired-lease delivery whose ordering_key has no earlier unacked row.
	var d Delivery
	err = tx.QueryRowContext(ctx, `
WITH candidate AS (
    SELECT d.id
    FROM plugin_event_deliveries d
    WHERE d.plugin_id = $1
      AND (
          (d.status = 'pending' AND d.next_attempt_at <= now())
          OR (d.status = 'leased' AND d.lease_expires_at <= now())
      )
      AND NOT EXISTS (
          SELECT 1 FROM plugin_event_deliveries prev
          WHERE prev.plugin_id = d.plugin_id
            AND prev.ordering_key = d.ordering_key
            AND prev.status IN ('pending', 'leased')
            AND prev.id < d.id
      )
    ORDER BY d.id ASC
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE plugin_event_deliveries d
SET status = 'leased',
    lease_holder = $2,
    lease_expires_at = now() + ($3 * interval '1 millisecond')
FROM candidate, plugin_events e
WHERE d.id = candidate.id
  AND e.id = d.event_id
  AND e.created_at = d.event_created_at
RETURNING d.id, d.event_id, e.event_type, d.plugin_id, d.ordering_key, e.payload_json, d.attempts, e.created_at
`, pluginID, holderID, o.cfg.LeaseTTL.Milliseconds()).Scan(
		&d.ID, &d.EventID, &d.EventType, &d.PluginID, &d.OrderingKey, &d.PayloadJSON, &d.Attempts, &d.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Ack marks a leased delivery as acknowledged.
func (o *Outbox) Ack(ctx context.Context, deliveryID int64) error {
	_, err := o.db.ExecContext(ctx,
		`UPDATE plugin_event_deliveries SET status = 'acked', lease_holder = '', lease_expires_at = NULL WHERE id = $1`,
		deliveryID,
	)
	return err
}

// Fail records a delivery attempt failure. After MaxRetries fast retries, the event payload
// is copied into plugin_events_dlq and the delivery is marked dead_lettered, freeing its
// ordering_key immediately (GC3 #3, #4).
func (o *Outbox) Fail(ctx context.Context, d *Delivery, errMsg string) (deadLettered bool, err error) {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	nextAttempts := d.Attempts + 1
	if nextAttempts >= o.cfg.MaxRetries {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO plugin_events_dlq (event_id, event_type, plugin_id, ordering_key, payload_json, last_error)
             VALUES ($1, $2, $3, $4, $5, $6)`,
			d.EventID, d.EventType, d.PluginID, d.OrderingKey, d.PayloadJSON, errMsg,
		); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE plugin_event_deliveries SET status = 'dead_lettered', attempts = $2, lease_holder = '', lease_expires_at = NULL WHERE id = $1`,
			d.ID, nextAttempts,
		); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE plugin_event_deliveries
         SET status = 'pending',
             attempts = $2,
             lease_holder = '',
             lease_expires_at = NULL,
             next_attempt_at = now() + ($3 * interval '1 millisecond')
         WHERE id = $1`,
		d.ID, nextAttempts, o.cfg.RetryBackoff.Milliseconds(),
	); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

// ReplayDLQ reads the self-contained copied payload from plugin_events_dlq and invokes deliverFn,
// working even after the original plugin_events partition has been detached and dropped (GC3 #4).
func (o *Outbox) ReplayDLQ(ctx context.Context, pluginID string, deliverFn func(DLQEntry) error) (int, error) {
	rows, err := o.db.QueryContext(ctx,
		`SELECT id, event_id, event_type, plugin_id, ordering_key, payload_json, last_error, failed_at
         FROM plugin_events_dlq WHERE plugin_id = $1 ORDER BY id ASC`,
		pluginID,
	)
	if err != nil {
		return 0, err
	}
	var entries []DLQEntry
	for rows.Next() {
		var e DLQEntry
		if err := rows.Scan(&e.ID, &e.EventID, &e.EventType, &e.PluginID, &e.OrderingKey, &e.PayloadJSON, &e.LastError, &e.FailedAt); err != nil {
			rows.Close()
			return 0, err
		}
		entries = append(entries, e)
	}
	rows.Close()

	replayed := 0
	for _, e := range entries {
		if err := deliverFn(e); err != nil {
			return replayed, err
		}
		if _, err := o.db.ExecContext(ctx, `DELETE FROM plugin_events_dlq WHERE id = $1`, e.ID); err != nil {
			return replayed, err
		}
		replayed++
	}
	return replayed, nil
}

// ReleaseHolderLeases immediately releases all leases held by a crashed worker / UDS child (GC3 #10).
func (o *Outbox) ReleaseHolderLeases(ctx context.Context, holderID string) (int64, error) {
	res, err := o.db.ExecContext(ctx,
		`UPDATE plugin_event_deliveries
         SET status = 'pending', lease_holder = '', lease_expires_at = NULL, next_attempt_at = now()
         WHERE status = 'leased' AND lease_holder = $1`,
		holderID,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DetachPartitionConcurrently verifies zero unacked deliveries exist in [from, to) before
// detaching partName. On PostgreSQL 16+, DETACH PARTITION CONCURRENTLY returns SQLSTATE 55000
// whenever a DEFAULT partition exists on the parent table; in that case we fall back to a
// bounded lock_timeout (3s) DETACH PARTITION transaction so CreatePost is never blocked long.
func (o *Outbox) DetachPartitionConcurrently(ctx context.Context, partName string, from, to time.Time) error {
	var unacked int
	if err := o.db.QueryRowContext(ctx,
		`SELECT count(*) FROM plugin_event_deliveries
         WHERE status IN ('pending', 'leased') AND event_created_at >= $1 AND event_created_at < $2`,
		from.UTC(), to.UTC(),
	).Scan(&unacked); err != nil {
		return err
	}
	if unacked > 0 {
		return fmt.Errorf("%w: %d unacked rows in [%s, %s)", ErrPartitionHasUnacked, unacked, from.Format(time.RFC3339), to.Format(time.RFC3339))
	}
	_, err := o.db.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE plugin_events DETACH PARTITION %s CONCURRENTLY`, partName))
	if err == nil {
		return nil
	}
	// PG 16+ SQLSTATE 55000: cannot detach partitions concurrently when a default partition exists.
	tx, txErr := o.db.BeginTx(ctx, nil)
	if txErr != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, lErr := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '3s'`); lErr != nil {
		return lErr
	}
	if _, dErr := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE plugin_events DETACH PARTITION %s`, partName)); dErr != nil {
		return dErr
	}
	return tx.Commit()
}
