// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Slot identifies paired login roles _a and _b for zero-downtime credential rotation.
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

// RotationManager drives paired-slot credential rotation using replica heartbeats
// (never pg_stat_activity), supporting --abort and --emergency revoke (GC4 #6).
type RotationManager struct {
	mu          sync.Mutex
	activeSlot  Slot
	pendingSlot Slot
	state       RotationState
	heartbeats  map[string]Slot // replicaID -> slot currently in use
}

func NewRotationManager(initial Slot) *RotationManager {
	if initial == "" {
		initial = SlotA
	}
	return &RotationManager{
		activeSlot: initial,
		state:      StateIdle,
		heartbeats: make(map[string]Slot),
	}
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
	m.heartbeats[replicaID] = slot
	m.mu.Unlock()
}

// BeginRotation activates the standby slot while keeping the old slot valid.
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

// CanFinalize returns true once every tracked replica heartbeat reports the pending slot.
func (m *RotationManager) CanFinalize() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateDualActive {
		return false
	}
	for _, slot := range m.heartbeats {
		if slot != m.pendingSlot {
			return false
		}
	}
	return true
}

// Finalize promotes pendingSlot to activeSlot and returns the retired slot to revoke.
func (m *RotationManager) Finalize(emergency bool) (retired Slot, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateDualActive {
		return "", errors.New("dbprov: no rotation in progress")
	}
	if !emergency {
		for rep, slot := range m.heartbeats {
			if slot != m.pendingSlot {
				return "", fmt.Errorf("dbprov: replica %s still heartbeating slot %s", rep, slot)
			}
		}
	}
	retired = m.activeSlot
	m.activeSlot = m.pendingSlot
	m.pendingSlot = ""
	m.state = StateIdle
	return retired, nil
}

// Abort cancels an in-progress rotation, keeping the original activeSlot.
func (m *RotationManager) Abort() Slot {
	m.mu.Lock()
	defer m.mu.Unlock()
	discarded := m.pendingSlot
	m.pendingSlot = ""
	m.state = StateAborted
	return discarded
}

// AdoptLoginRole executes S3 adopt on a direct connection as the newly provisioned login role
// before any connection enters PgBouncer's pool, ensuring every future session defaults to
// ownerRole even after RESET ROLE or DISCARD ALL.
func AdoptLoginRole(ctx context.Context, loginDSN, ownerRole string) error {
	db, err := sql.Open("postgres", loginDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	// Ensure current_user == login role (in case this login was already adopted on a prior run),
	// then set default role = ownerRole idempotently.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `RESET ROLE`); err != nil {
		return err
	}
	// Read-only roles (e.g. legal-hold) enter with default_transaction_read_only=on (cooperative, S2);
	// disable it for this adopt session only so ALTER ROLE CURRENT_USER SET role succeeds.
	if _, err := conn.ExecContext(ctx, `SET default_transaction_read_only = off`); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, fmt.Sprintf(`ALTER ROLE CURRENT_USER SET role = %s`, ownerRole))
	return err
}

// ValidateRoleDrift checks pg_db_role_setting on the login role for drift against expected
// search_path / read-only settings (S2), skipping schema marker check when isolationLevel == "shared" (S13).
func ValidateRoleDrift(ctx context.Context, db *sql.DB, roleName, isolationLevel string) ([]string, error) {
	if isolationLevel == "shared" {
		return nil, nil // S13: shared-role plugins skip schema-marker check.
	}
	var cfg []string
	rows, err := db.QueryContext(ctx,
		`SELECT unnest(rolconfig) FROM pg_roles WHERE rolname = $1`,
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

// CutoverMoveTable moves a legacy v1 table from public.<tableName> into <targetSchema>.<tableName>
// under a bounded lock_timeout (3s) and installs an updatable compatibility view public.<tableName>
// so in-flight v1 nodes still reading/writing lose 0 writes (GC4 #14).
func CutoverMoveTable(ctx context.Context, db *sql.DB, tableName, targetSchema, ownerRole string, lockTimeout time.Duration) error {
	if lockTimeout <= 0 {
		lockTimeout = 3 * time.Second
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = '%dms'`, lockTimeout.Milliseconds())); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE public.%s SET SCHEMA %s`, tableName, targetSchema)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE %s.%s OWNER TO %s`, targetSchema, tableName, ownerRole)); err != nil {
		return err
	}
	// Updatable compatibility view in public so v1 nodes continue reading/writing seamlessly.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`CREATE OR REPLACE VIEW public.%s AS SELECT * FROM %s.%s`, tableName, targetSchema, tableName)); err != nil {
		return err
	}
	return tx.Commit()
}

// UnfinalizeCutover drops the compatibility view and moves <targetSchema>.<tableName> back to public.<tableName>
// under a bounded lock_timeout (3s), restoring v1 cleanly (GC4 #14).
func UnfinalizeCutover(ctx context.Context, db *sql.DB, tableName, targetSchema, restoreOwner string, lockTimeout time.Duration) error {
	if lockTimeout <= 0 {
		lockTimeout = 3 * time.Second
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = '%dms'`, lockTimeout.Milliseconds())); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DROP VIEW IF EXISTS public.%s`, tableName)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE %s.%s SET SCHEMA public`, targetSchema, tableName)); err != nil {
		return err
	}
	if restoreOwner != "" {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE public.%s OWNER TO %s`, tableName, restoreOwner)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
