// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cutover

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/dbprov"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

var (
	ErrCutoverLeaseBusy = errors.New("cutover: another cutover or rollback is already in flight for plugin")
)

type CutoverRequest struct {
	PluginID            string
	HolderID            string
	TargetPlacement     string // registry.PlacementRemote
	WebappBundle        []byte
	VerifyRemoteHealthy func(ctx context.Context) error
	// Optional SQL move-at-cutover parameters (empty for Tier 0 plugins).
	AdminDB      *sql.DB
	TableName    string
	TargetSchema string
	OwnerRole    string
	LockTimeout  time.Duration
}

type RollbackRequest struct {
	PluginID     string
	HolderID     string
	AdminDB      *sql.DB
	TableName    string
	TargetSchema string
	RestoreOwner string
	LockTimeout  time.Duration
}

// Orchestrator executes single-flight Mode 1 <-> Mode 2/3/4 live cutover and rollback
// under a Core plugin lease, suppressing Mode 1 OnDeactivate during migration and flipping
// placement + content-addressed webapp assets atomically.
type Orchestrator struct {
	leases *contract.LeaseService
	assets *WebappAssetStore

	mu                                 sync.RWMutex
	placement                          map[string]string
	skipDeactivateOnPlacementMigration map[string]bool
}

func NewOrchestrator(leases *contract.LeaseService, assets *WebappAssetStore) *Orchestrator {
	return &Orchestrator{
		leases:                             leases,
		assets:                             assets,
		placement:                          make(map[string]string),
		skipDeactivateOnPlacementMigration: make(map[string]bool),
	}
}

func (o *Orchestrator) Placement(pluginID string) string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if p, ok := o.placement[pluginID]; ok {
		return p
	}
	return registry.PlacementInProcess
}

func (o *Orchestrator) ShouldSkipMode1Deactivate(pluginID string) bool {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.skipDeactivateOnPlacementMigration[pluginID]
}

// CutoverToRemote performs the 5-step single-flight Mode 1 -> Mode 2/3/4 live cutover.
func (o *Orchestrator) CutoverToRemote(ctx context.Context, req CutoverRequest) error {
	leaseKey := "cutover:" + req.PluginID
	ok, _ := o.leases.Acquire(req.PluginID, leaseKey, req.HolderID, 2*time.Minute)
	if !ok {
		return ErrCutoverLeaseBusy
	}
	defer o.leases.Release(req.PluginID, leaseKey, req.HolderID)

	// 1. Upload webapp assets side-by-side without flipping active hash yet.
	var newHash string
	if len(req.WebappBundle) > 0 && o.assets != nil {
		newHash = o.assets.UploadWebappBundle(req.PluginID, req.WebappBundle)
	}

	// 2. Verify remote pods / RegisterReplica healthy before flipping placement.
	if req.VerifyRemoteHealthy != nil {
		if err := req.VerifyRemoteHealthy(ctx); err != nil {
			return fmt.Errorf("cutover: remote readiness check failed: %w", err)
		}
	}

	// 3. Run move-at-cutover with compat views for SQL plugins (lock_timeout 3s).
	if req.AdminDB != nil && req.TableName != "" {
		if err := dbprov.CutoverMoveTable(ctx, req.AdminDB, req.TableName, req.TargetSchema, req.OwnerRole, req.LockTimeout); err != nil {
			return fmt.Errorf("cutover: move-at-cutover failed: %w", err)
		}
	}

	// 4. Suppress Mode 1 OnDeactivate, flip placement & active webapp hash atomically.
	o.mu.Lock()
	o.skipDeactivateOnPlacementMigration[req.PluginID] = true
	if req.TargetPlacement == "" {
		req.TargetPlacement = registry.PlacementRemote
	}
	o.placement[req.PluginID] = req.TargetPlacement
	o.mu.Unlock()

	if newHash != "" && o.assets != nil {
		if err := o.assets.ActivateBundle(req.PluginID, newHash); err != nil {
			return err
		}
	}
	return nil
}

// RollbackToMode1 reverses a cutover: runs UnfinalizeCutover (for SQL plugins), flips placement
// back to Mode 1, and restores the previous webapp bundle hash.
func (o *Orchestrator) RollbackToMode1(ctx context.Context, req RollbackRequest) error {
	leaseKey := "cutover:" + req.PluginID
	ok, _ := o.leases.Acquire(req.PluginID, leaseKey, req.HolderID, 2*time.Minute)
	if !ok {
		return ErrCutoverLeaseBusy
	}
	defer o.leases.Release(req.PluginID, leaseKey, req.HolderID)

	if req.AdminDB != nil && req.TableName != "" {
		if err := dbprov.UnfinalizeCutover(ctx, req.AdminDB, req.TableName, req.TargetSchema, req.RestoreOwner, req.LockTimeout); err != nil {
			return fmt.Errorf("rollback: unfinalize failed: %w", err)
		}
	}

	o.mu.Lock()
	o.placement[req.PluginID] = registry.PlacementInProcess
	o.skipDeactivateOnPlacementMigration[req.PluginID] = false
	o.mu.Unlock()

	if o.assets != nil {
		o.assets.RollbackBundle(req.PluginID)
	}
	return nil
}

// DoctorCheckCorePrivileges implements `mmctl plugin db doctor`: verifies that pluginRole
// has ZERO table privileges granted on Core tables in schema `public`.
func DoctorCheckCorePrivileges(ctx context.Context, db *sql.DB, pluginRole string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT table_name || ':' || privilege_type
FROM information_schema.role_table_grants
WHERE grantee = $1 AND table_schema = 'public'
ORDER BY table_name, privilege_type`, pluginRole)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var violations []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		violations = append(violations, v)
	}
	return violations, rows.Err()
}
