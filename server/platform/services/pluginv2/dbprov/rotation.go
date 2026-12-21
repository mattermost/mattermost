// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/lib/pq"
)

type Slot string

const (
	SlotA Slot = "a"
	SlotB Slot = "b"
)

type RotationState string

const (
	StateIdle       RotationState = "idle"
	StateDualActive RotationState = "dual_active"
	StateAborted    RotationState = "aborted"
)

const (
	defaultHeartbeatTTL = 5 * time.Minute
	defaultLockTimeout  = 3 * time.Second
	// minLiveReplicas keeps a rotation from finalizing when no replica is reporting.
	minLiveReplicas = 1
)

var pgIdentPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func validatePGIdent(kind, name string) error {
	if !pgIdentPattern.MatchString(name) {
		return fmt.Errorf("dbprov: invalid %s identifier %q", kind, name)
	}
	return nil
}

type heartbeatEntry struct {
	slot   Slot
	seenAt time.Time
}

type RotationManager struct {
	mu           sync.Mutex
	activeSlot   Slot
	pendingSlot  Slot
	state        RotationState
	heartbeats   map[string]heartbeatEntry
	heartbeatTTL time.Duration
	nowFn        func() time.Time
}

func NewRotationManager(initial Slot) *RotationManager {
	if initial == "" {
		initial = SlotA
	}
	return &RotationManager{
		activeSlot:   initial,
		state:        StateIdle,
		heartbeats:   make(map[string]heartbeatEntry),
		heartbeatTTL: defaultHeartbeatTTL,
		nowFn:        time.Now,
	}
}

func (m *RotationManager) SetHeartbeatTTL(ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.heartbeatTTL = ttl
}

func (m *RotationManager) ActiveSlot() Slot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeSlot
}

func (m *RotationManager) State() RotationState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *RotationManager) RecordHeartbeat(replicaID string, slot Slot) {
	m.mu.Lock()
	m.heartbeats[replicaID] = heartbeatEntry{slot: slot, seenAt: m.nowFn()}
	m.mu.Unlock()
}

func (m *RotationManager) pruneStaleLocked(now time.Time) {
	if m.heartbeatTTL <= 0 {
		return
	}
	for id, hb := range m.heartbeats {
		if now.Sub(hb.seenAt) > m.heartbeatTTL {
			delete(m.heartbeats, id)
		}
	}
}

func (m *RotationManager) BeginRotation() Slot {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := SlotB
	if m.activeSlot == SlotB {
		next = SlotA
	}
	m.pendingSlot = next
	m.state = StateDualActive
	return next
}

func (m *RotationManager) CanFinalize() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateDualActive {
		return false
	}
	m.pruneStaleLocked(m.nowFn())
	if len(m.heartbeats) < minLiveReplicas {
		return false
	}
	for _, hb := range m.heartbeats {
		if hb.slot != m.pendingSlot {
			return false
		}
	}
	return true
}

func (m *RotationManager) Finalize(emergency bool) (retired Slot, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateDualActive {
		return "", errors.New("dbprov: no rotation in progress")
	}
	if !emergency {
		m.pruneStaleLocked(m.nowFn())
		if len(m.heartbeats) < minLiveReplicas {
			return "", fmt.Errorf("dbprov: insufficient live replica heartbeats (%d < %d)", len(m.heartbeats), minLiveReplicas)
		}
		for rep, hb := range m.heartbeats {
			if hb.slot != m.pendingSlot {
				return "", fmt.Errorf("dbprov: replica %s still heartbeating slot %s", rep, hb.slot)
			}
		}
	}
	retired = m.activeSlot
	m.activeSlot = m.pendingSlot
	m.pendingSlot = ""
	m.state = StateIdle
	return retired, nil
}

func (m *RotationManager) Abort() Slot {
	m.mu.Lock()
	defer m.mu.Unlock()
	discarded := m.pendingSlot
	m.pendingSlot = ""
	m.state = StateAborted
	return discarded
}

// AdoptLoginRole binds the login role to ownerRole in the current database and verifies
// on a fresh connection that current_user resolves to ownerRole before traffic enters PgBouncer.
func AdoptLoginRole(ctx context.Context, loginDSN, ownerRole string) error {
	if err := validatePGIdent("owner role", ownerRole); err != nil {
		return err
	}
	db, err := sql.Open("postgres", loginDSN)
	if err != nil {
		return err
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `RESET ROLE`); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `SET default_transaction_read_only = off`); err != nil {
		return err
	}
	var dbName string
	if err := conn.QueryRowContext(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(
		`ALTER ROLE CURRENT_USER IN DATABASE %s SET role = %s`,
		pq.QuoteIdentifier(dbName),
		pq.QuoteIdentifier(ownerRole),
	)); err != nil {
		return err
	}
	_ = conn.Close()

	verifyDB, err := sql.Open("postgres", loginDSN)
	if err != nil {
		return err
	}
	defer verifyDB.Close()
	var curUser string
	if err := verifyDB.QueryRowContext(ctx, `SELECT current_user`).Scan(&curUser); err != nil {
		return err
	}
	if curUser != ownerRole {
		return fmt.Errorf("dbprov: adopt verification failed: current_user=%q expected=%q", curUser, ownerRole)
	}
	return nil
}

// ValidateRoleDrift returns both database-scoped and cluster-wide settings for roleName
// from pg_db_role_setting, skipping when isolationLevel == "shared".
func ValidateRoleDrift(ctx context.Context, db *sql.DB, roleName, isolationLevel string) ([]string, error) {
	if isolationLevel == "shared" {
		return nil, nil
	}
	var cfg []string
	rows, err := db.QueryContext(ctx, `
		SELECT unnest(s.setconfig)
		FROM pg_db_role_setting s
		JOIN pg_roles r ON r.oid = s.setrole
		WHERE r.rolname = $1
		  AND s.setdatabase IN (0, (SELECT oid FROM pg_database WHERE datname = current_database()))
		ORDER BY s.setdatabase DESC`,
		roleName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		cfg = append(cfg, s)
	}
	return cfg, rows.Err()
}

// beginWithLockTimeout starts a transaction that fails on a contended table lock instead of
// queueing behind it and blocking every later query on the table.
func beginWithLockTimeout(ctx context.Context, db *sql.DB, lockTimeout time.Duration) (*sql.Tx, error) {
	if lockTimeout <= 0 {
		lockTimeout = defaultLockTimeout
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = '%dms'`, lockTimeout.Milliseconds())); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func CutoverMoveTable(ctx context.Context, db *sql.DB, tableName, targetSchema, ownerRole string, lockTimeout time.Duration) error {
	if err := validatePGIdent("table", tableName); err != nil {
		return err
	}
	if err := validatePGIdent("target schema", targetSchema); err != nil {
		return err
	}
	if err := validatePGIdent("owner role", ownerRole); err != nil {
		return err
	}
	tx, err := beginWithLockTimeout(ctx, db, lockTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	qTable := pq.QuoteIdentifier(tableName)
	qSchema := pq.QuoteIdentifier(targetSchema)
	qOwner := pq.QuoteIdentifier(ownerRole)

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE public.%s SET SCHEMA %s`, qTable, qSchema)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE %s.%s OWNER TO %s`, qSchema, qTable, qOwner)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`CREATE OR REPLACE VIEW public.%s AS SELECT * FROM %s.%s`, qTable, qSchema, qTable)); err != nil {
		return err
	}
	return tx.Commit()
}

func UnfinalizeCutover(ctx context.Context, db *sql.DB, tableName, targetSchema, restoreOwner string, lockTimeout time.Duration) error {
	if err := validatePGIdent("table", tableName); err != nil {
		return err
	}
	if err := validatePGIdent("target schema", targetSchema); err != nil {
		return err
	}
	if restoreOwner != "" {
		if err := validatePGIdent("restore owner", restoreOwner); err != nil {
			return err
		}
	}
	tx, err := beginWithLockTimeout(ctx, db, lockTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	qTable := pq.QuoteIdentifier(tableName)
	qSchema := pq.QuoteIdentifier(targetSchema)

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DROP VIEW IF EXISTS public.%s`, qTable)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE %s.%s SET SCHEMA public`, qSchema, qTable)); err != nil {
		return err
	}
	if restoreOwner != "" {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE public.%s OWNER TO %s`, qTable, pq.QuoteIdentifier(restoreOwner))); err != nil {
			return err
		}
	}
	return tx.Commit()
}
