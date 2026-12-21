// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package outbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"
)

const (
	DefaultMaxBacklog     = 100_000
	DefaultMaxAge         = 24 * time.Hour
	DefaultMaxFastRetry   = 3
	DefaultClaimBatchSize = 64
	NotifyChannel         = "plugin_events_wakeup"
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
	"post_created":            GuaranteeTransactional,
	"post_updated":            GuaranteeTransactional,
	"post_deleted":            GuaranteeTransactional, // S11: hook class 4 (soft, permanent, retention purge)
	"channel_created":         GuaranteeTransactional,
	"channel_member_added":    GuaranteeTransactional,
	"channel_member_removed":  GuaranteeTransactional,
	"property_values_updated": GuaranteeTransactional,
	"user_has_logged_in":      GuaranteePostCommitBestEffort,
	"user_has_been_created":   GuaranteePostCommitBestEffort,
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
	WakeupMode     WakeupMode
	MaxBacklog     int
	MaxAge         time.Duration
	MaxRetries     int
	RetryBackoff   time.Duration
	LeaseTTL       time.Duration
	ClaimBatchSize int
}

type Outbox struct {
	db        *sql.DB
	cfg       Config
	shedCount atomic.Int64

	backlogMu sync.RWMutex
	backlog   map[string]*atomic.Int64

	stmtMu         sync.Mutex
	claimStmt      *sql.Stmt
	claimBatchStmt *sql.Stmt
	ackStmt        *sql.Stmt
	ackBatchStmt   *sql.Stmt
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
	if cfg.ClaimBatchSize <= 0 {
		cfg.ClaimBatchSize = DefaultClaimBatchSize
	}
	return &Outbox{
		db:      db,
		cfg:     cfg,
		backlog: make(map[string]*atomic.Int64),
	}
}

func (o *Outbox) backlogGauge(pluginID string) *atomic.Int64 {
	o.backlogMu.RLock()
	g, ok := o.backlog[pluginID]
	o.backlogMu.RUnlock()
	if ok {
		return g
	}
	o.backlogMu.Lock()
	defer o.backlogMu.Unlock()
	if g, ok = o.backlog[pluginID]; ok {
		return g
	}
	g = &atomic.Int64{}
	o.backlog[pluginID] = g
	return g
}

// RefreshBacklogGauge periodically reconciles the in-memory per-plugin backlog gauges
// against Postgres off the CreatePost hot path.
func (o *Outbox) RefreshBacklogGauge(ctx context.Context) error {
	rows, err := o.db.QueryContext(ctx,
		`SELECT plugin_id, count(*) FROM plugin_event_deliveries WHERE status IN ('pending', 'leased') GROUP BY plugin_id`,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	seen := make(map[string]int64)
	for rows.Next() {
		var pid string
		var cnt int64
		if err := rows.Scan(&pid, &cnt); err != nil {
			return err
		}
		seen[pid] = cnt
	}
	if err := rows.Err(); err != nil {
		return err
	}
	o.backlogMu.Lock()
	for pid, g := range o.backlog {
		g.Store(seen[pid])
	}
	for pid, cnt := range seen {
		if _, ok := o.backlog[pid]; !ok {
			g := &atomic.Int64{}
			g.Store(cnt)
			o.backlog[pid] = g
		}
	}
	o.backlogMu.Unlock()
	return nil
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
) WITH (fillfactor = 70);

CREATE INDEX IF NOT EXISTS idx_ped_pending
    ON plugin_event_deliveries (plugin_id, id) WHERE status IN ('pending', 'leased');
CREATE INDEX IF NOT EXISTS idx_ped_ordering
    ON plugin_event_deliveries (plugin_id, ordering_key, id) WHERE status IN ('pending', 'leased');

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
//   - Backlog cap -> checked against the in-memory cached backlog gauge (zero synchronous SELECT count(*))
//     and sheds deliveries above max_backlog, incrementing ShedCount (GC3 #7).
//   - Batches all eligible subscriber deliveries into a single unnest-based INSERT CTE per event.
//   - WakeupListen -> emits payload-free NOTIFY (0 bytes, GC3 #8).
func (o *Outbox) EnqueueTx(ctx context.Context, tx *sql.Tx, ev Event, subscribers []string) (int, error) {
	if len(subscribers) == 0 {
		return 0, nil
	}
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = time.Now().UTC()
	}

	eligible := make([]string, 0, len(subscribers))
	gauges := make([]*atomic.Int64, 0, len(subscribers))
	maxBacklog := int64(o.cfg.MaxBacklog)
	for _, pluginID := range subscribers {
		g := o.backlogGauge(pluginID)
		if g.Load() >= maxBacklog {
			o.shedCount.Add(1)
			continue
		}
		eligible = append(eligible, pluginID)
		gauges = append(gauges, g)
	}
	if len(eligible) == 0 {
		return 0, nil
	}

	// Single round-trip CTE: insert the shared event row and batch all subscriber deliveries via unnest.
	if _, err := tx.ExecContext(ctx, `
WITH ev AS (
    INSERT INTO plugin_events (id, event_type, ordering_key, payload_json, created_at)
    VALUES ($1, $2, $3, $4, $5)
    RETURNING id, created_at, ordering_key
)
INSERT INTO plugin_event_deliveries (event_id, event_created_at, plugin_id, ordering_key, status)
SELECT ev.id, ev.created_at, sub.plugin_id, ev.ordering_key, 'pending'
FROM ev
CROSS JOIN unnest($6::text[]) AS sub(plugin_id)
`, ev.ID, ev.EventType, ev.OrderingKey, ev.PayloadJSON, ev.CreatedAt, pq.Array(eligible)); err != nil {
		return 0, err
	}

	for _, g := range gauges {
		g.Add(1)
	}

	if o.cfg.WakeupMode == WakeupListen {
		// Payload-free NOTIFY (0 bytes, GC3 #8).
		if _, err := tx.ExecContext(ctx, `SELECT pg_notify($1, '')`, NotifyChannel); err != nil {
			return len(eligible), err
		}
	}
	return len(eligible), nil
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

const claimNextSQL = `
WITH candidate AS (
    SELECT d.id
    FROM plugin_event_deliveries d
    WHERE d.plugin_id = $1
      AND d.status IN ('pending', 'leased')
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
`

const claimBatchSQL = `
WITH candidate AS (
    SELECT d.id
    FROM plugin_event_deliveries d
    WHERE d.plugin_id = $1
      AND d.status IN ('pending', 'leased')
      AND (
          (d.status = 'pending' AND d.next_attempt_at <= now())
          OR (d.status = 'leased' AND d.lease_expires_at <= now())
      )
      AND NOT EXISTS (
          SELECT 1 FROM plugin_event_deliveries prev
          WHERE prev.plugin_id = $1
            AND prev.ordering_key = d.ordering_key
            AND prev.status IN ('pending', 'leased')
            AND prev.id < d.id
      )
    ORDER BY d.id ASC
    LIMIT $4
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
`

const ackSQL = `UPDATE plugin_event_deliveries SET status = 'acked', lease_holder = '', lease_expires_at = NULL WHERE id = $1 AND status <> 'acked' RETURNING plugin_id`

const ackBatchSQL = `
WITH acked AS (
    UPDATE plugin_event_deliveries
    SET status = 'acked', lease_holder = '', lease_expires_at = NULL
    WHERE id = ANY($1::bigint[]) AND status <> 'acked'
    RETURNING plugin_id
)
SELECT plugin_id, count(*) FROM acked GROUP BY plugin_id
`

func (o *Outbox) getClaimStmt() (*sql.Stmt, error) {
	o.stmtMu.Lock()
	defer o.stmtMu.Unlock()
	if o.claimStmt != nil {
		return o.claimStmt, nil
	}
	stmt, err := o.db.PrepareContext(context.Background(), claimNextSQL)
	if err != nil {
		return nil, err
	}
	o.claimStmt = stmt
	return stmt, nil
}

func (o *Outbox) getClaimBatchStmt() (*sql.Stmt, error) {
	o.stmtMu.Lock()
	defer o.stmtMu.Unlock()
	if o.claimBatchStmt != nil {
		return o.claimBatchStmt, nil
	}
	stmt, err := o.db.PrepareContext(context.Background(), claimBatchSQL)
	if err != nil {
		return nil, err
	}
	o.claimBatchStmt = stmt
	return stmt, nil
}

func (o *Outbox) getAckStmt() (*sql.Stmt, error) {
	o.stmtMu.Lock()
	defer o.stmtMu.Unlock()
	if o.ackStmt != nil {
		return o.ackStmt, nil
	}
	stmt, err := o.db.PrepareContext(context.Background(), ackSQL)
	if err != nil {
		return nil, err
	}
	o.ackStmt = stmt
	return stmt, nil
}

func (o *Outbox) getAckBatchStmt() (*sql.Stmt, error) {
	o.stmtMu.Lock()
	defer o.stmtMu.Unlock()
	if o.ackBatchStmt != nil {
		return o.ackBatchStmt, nil
	}
	stmt, err := o.db.PrepareContext(context.Background(), ackBatchSQL)
	if err != nil {
		return nil, err
	}
	o.ackBatchStmt = stmt
	return stmt, nil
}

// Close releases any lazily prepared statements held by the Outbox.
func (o *Outbox) Close() error {
	o.stmtMu.Lock()
	defer o.stmtMu.Unlock()
	var firstErr error
	for _, sp := range []**sql.Stmt{&o.claimStmt, &o.claimBatchStmt, &o.ackStmt, &o.ackBatchStmt} {
		if *sp != nil {
			if err := (*sp).Close(); err != nil && firstErr == nil {
				firstErr = err
			}
			*sp = nil
		}
	}
	return firstErr
}

// ClaimNext leases the next eligible delivery for pluginID while strictly preserving
// per-(plugin_id, ordering_key) FIFO ordering under redelivery (GC3 #2).
func (o *Outbox) ClaimNext(ctx context.Context, pluginID, holderID string) (*Delivery, error) {
	stmt, err := o.getClaimStmt()
	if err != nil {
		return nil, err
	}
	var d Delivery
	err = stmt.QueryRowContext(ctx, pluginID, holderID, o.cfg.LeaseTTL.Milliseconds()).Scan(
		&d.ID, &d.EventID, &d.EventType, &d.PluginID, &d.OrderingKey, &d.PayloadJSON, &d.Attempts, &d.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ClaimBatch leases up to batchSize head-of-line deliveries for pluginID in a single
// FOR UPDATE SKIP LOCKED statement while preserving strict per-(plugin_id, ordering_key)
// FIFO ordering (at most one head-of-line row per ordering_key passes NOT EXISTS).
func (o *Outbox) ClaimBatch(ctx context.Context, pluginID, holderID string, batchSize int) ([]Delivery, error) {
	if batchSize <= 0 {
		batchSize = o.cfg.ClaimBatchSize
	}
	stmt, err := o.getClaimBatchStmt()
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(ctx, pluginID, holderID, o.cfg.LeaseTTL.Milliseconds(), batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Delivery, 0, batchSize)
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.ID, &d.EventID, &d.EventType, &d.PluginID, &d.OrderingKey, &d.PayloadJSON, &d.Attempts, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Ack marks a leased delivery as acknowledged and decrements the cached backlog gauge.
func (o *Outbox) Ack(ctx context.Context, deliveryID int64) error {
	stmt, err := o.getAckStmt()
	if err != nil {
		return err
	}
	var pluginID string
	err = stmt.QueryRowContext(ctx, deliveryID).Scan(&pluginID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if g := o.backlogGauge(pluginID); g.Add(-1) < 0 {
		g.Store(0)
	}
	return nil
}

// AckBatch acknowledges multiple leased deliveries in a single statement and updates
// the cached per-plugin backlog gauges.
func (o *Outbox) AckBatch(ctx context.Context, deliveryIDs []int64) error {
	if len(deliveryIDs) == 0 {
		return nil
	}
	stmt, err := o.getAckBatchStmt()
	if err != nil {
		return err
	}
	rows, err := stmt.QueryContext(ctx, pq.Array(deliveryIDs))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var pluginID string
		var cnt int64
		if err := rows.Scan(&pluginID, &cnt); err != nil {
			return err
		}
		if g := o.backlogGauge(pluginID); g.Add(-cnt) < 0 {
			g.Store(0)
		}
	}
	return rows.Err()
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
		if err := tx.Commit(); err != nil {
			return false, err
		}
		if g := o.backlogGauge(d.PluginID); g.Add(-1) < 0 {
			g.Store(0)
		}
		return true, nil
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
	qPart := pq.QuoteIdentifier(partName)
	_, err := o.db.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE plugin_events DETACH PARTITION %s CONCURRENTLY`, qPart))
	if err == nil {
		return nil
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		tx, txErr := o.db.BeginTx(ctx, nil)
		if txErr != nil {
			return err
		}
		if _, lErr := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '500ms'`); lErr != nil {
			_ = tx.Rollback()
			return lErr
		}
		_, dErr := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE plugin_events DETACH PARTITION %s`, qPart))
		if dErr == nil {
			return tx.Commit()
		}
		_ = tx.Rollback()
		lastErr = dErr
		var pqErr *pq.Error
		if !errors.As(dErr, &pqErr) || pqErr.Code != "55P03" {
			return dErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 100 * time.Millisecond):
		}
	}
	return lastErr
}
