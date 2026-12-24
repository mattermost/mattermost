// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// PGOperatorBundleStore implements OperatorBundleStore backed by the PostgreSQL
// plugin_operator_desired_state table (migration 000255) so multiple Core replicas
// return the same monotonically growing revision across restarts.
type PGOperatorBundleStore struct {
	db        *sql.DB
	bundleDir string

	mu       sync.RWMutex
	bundles  map[string][]byte
	notifyCh chan struct{}
}

// NewPGOperatorBundleStore creates a PostgreSQL-backed OperatorBundleStore.
func NewPGOperatorBundleStore(db *sql.DB, bundleDir string) (*PGOperatorBundleStore, error) {
	if db == nil {
		return nil, fmt.Errorf("%w: nil sql.DB", ErrInvalidInput)
	}
	if bundleDir != "" {
		if err := os.MkdirAll(bundleDir, 0700); err != nil {
			return nil, fmt.Errorf("create bundle dir %q: %w", bundleDir, err)
		}
	}
	return &PGOperatorBundleStore{
		db:        db,
		bundleDir: bundleDir,
		bundles:   make(map[string][]byte),
		notifyCh:  make(chan struct{}),
	}, nil
}

// inTx runs fn in a transaction. Writers exclude readers, so a reader never sees a revision whose
// row is not committed yet; a watcher would skip that row for good.
func (s *PGOperatorBundleStore) inTx(ctx context.Context, lockFunc string, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT `+lockFunc+`(hashtext('plugin_operator_desired_state'))`); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

const (
	operatorReadLock  = "pg_advisory_xact_lock_shared"
	operatorWriteLock = "pg_advisory_xact_lock"
)

func currentRevision(ctx context.Context, tx *sql.Tx) (int64, error) {
	var rev int64
	err := tx.QueryRowContext(ctx, `
		SELECT GREATEST(
			COALESCE((SELECT MAX(revision) FROM plugin_operator_desired_state), 0),
			COALESCE((SELECT last_value FROM plugin_operator_desired_state_revision_seq WHERE is_called), 0)
		)`).Scan(&rev)
	return rev, err
}

func (s *PGOperatorBundleStore) ListDesiredPlugins(ctx context.Context) (DesiredPluginsResponse, error) {
	var resp DesiredPluginsResponse
	err := s.inTx(ctx, operatorReadLock, func(tx *sql.Tx) (err error) {
		resp, err = listDesiredPlugins(ctx, tx)
		return err
	})
	return resp, err
}

func listDesiredPlugins(ctx context.Context, tx *sql.Tx) (DesiredPluginsResponse, error) {
	rev, err := currentRevision(ctx, tx)
	if err != nil {
		return DesiredPluginsResponse{}, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT plugin_id, revision, version, bundle_sha256, permissions_sha256,
		       database_access, enabled, consent_approved, privileged_approved, desired_json
		FROM plugin_operator_desired_state
		ORDER BY plugin_id ASC`)
	if err != nil {
		return DesiredPluginsResponse{}, err
	}
	defer rows.Close()

	plugins := make([]DesiredPlugin, 0)
	for rows.Next() {
		var (
			p           DesiredPlugin
			desiredJSON []byte
		)
		if err := rows.Scan(
			&p.PluginID,
			&p.Revision,
			&p.Version,
			&p.BundleSHA256,
			&p.PermissionsSHA256,
			&p.DatabaseAccess,
			&p.Enabled,
			&p.ConsentApproved,
			&p.PrivilegedApproved,
			&desiredJSON,
		); err != nil {
			return DesiredPluginsResponse{}, err
		}
		var extra DesiredPlugin
		if err := json.Unmarshal(desiredJSON, &extra); err != nil {
			return DesiredPluginsResponse{}, fmt.Errorf("read the desired state of %s: %w", p.PluginID, err)
		}
		p.Source = extra.Source
		p.BundleURL = extra.BundleURL
		p.Image = extra.Image
		p.ProtocolVersion = extra.ProtocolVersion
		p.Runtime = extra.Runtime
		p.Replicas = extra.Replicas
		p.MaxReplicas = extra.MaxReplicas
		p.Hooks = extra.Hooks
		p.HookFailPolicies = extra.HookFailPolicies
		p.EgressHosts = extra.EgressHosts
		p.CoreMetrics = extra.CoreMetrics
		plugins = append(plugins, p)
	}
	if err := rows.Err(); err != nil {
		return DesiredPluginsResponse{}, err
	}
	return DesiredPluginsResponse{Revision: rev, Plugins: plugins}, nil
}

func (s *PGOperatorBundleStore) WaitForRevision(ctx context.Context, sinceRevision int64) (DesiredPluginsResponse, bool, error) {
	resp, err := s.ListDesiredPlugins(ctx)
	if err != nil {
		return DesiredPluginsResponse{}, false, err
	}
	if resp.Revision > sinceRevision {
		return resp, true, nil
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.mu.RLock()
		ch := s.notifyCh
		s.mu.RUnlock()
		select {
		case <-ctx.Done():
			latest, _ := s.ListDesiredPlugins(context.Background())
			return latest, false, nil
		case <-ch:
		case <-ticker.C:
		}
		latest, err := s.ListDesiredPlugins(ctx)
		if err != nil {
			return DesiredPluginsResponse{}, false, err
		}
		if latest.Revision > sinceRevision {
			return latest, true, nil
		}
	}
}

func (s *PGOperatorBundleStore) UpsertPlugin(ctx context.Context, p DesiredPlugin, bundleBytes []byte) (DesiredPlugin, error) {
	p, err := normalizeDesiredPlugin(p, bundleBytes)
	if err != nil {
		return DesiredPlugin{}, err
	}
	if len(bundleBytes) > 0 {
		if s.bundleDir != "" {
			if err = writeBundleFile(s.bundleDir, p.PluginID, p.BundleSHA256, bundleBytes); err != nil {
				return DesiredPlugin{}, err
			}
		} else {
			s.mu.Lock()
			s.bundles[p.PluginID+"/"+p.BundleSHA256] = bytes.Clone(bundleBytes)
			s.mu.Unlock()
		}
	}

	extraJSON, err := json.Marshal(p)
	if err != nil {
		return DesiredPlugin{}, err
	}

	err = s.inTx(ctx, operatorWriteLock, func(tx *sql.Tx) error {
		var current int64
		if scanErr := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(revision), 0) FROM plugin_operator_desired_state WHERE plugin_id = $1`, p.PluginID).Scan(&current); scanErr != nil {
			return scanErr
		}
		if current != p.Revision {
			return ErrDesiredPluginChanged
		}
		return tx.QueryRowContext(ctx, `
			INSERT INTO plugin_operator_desired_state (
			plugin_id, version, bundle_sha256, permissions_sha256,
			database_access, enabled, consent_approved, privileged_approved, desired_json, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
		ON CONFLICT (plugin_id) DO UPDATE SET
			revision            = nextval(pg_get_serial_sequence('plugin_operator_desired_state', 'revision')),
			version             = EXCLUDED.version,
			bundle_sha256       = EXCLUDED.bundle_sha256,
			permissions_sha256  = EXCLUDED.permissions_sha256,
			database_access     = EXCLUDED.database_access,
			enabled             = EXCLUDED.enabled,
			consent_approved    = EXCLUDED.consent_approved,
			privileged_approved = EXCLUDED.privileged_approved,
			desired_json        = EXCLUDED.desired_json,
			updated_at          = now()
		RETURNING revision`,
			p.PluginID, p.Version, p.BundleSHA256, p.PermissionsSHA256,
			p.DatabaseAccess, p.Enabled, p.ConsentApproved, p.PrivilegedApproved, extraJSON,
		).Scan(&p.Revision)
	})
	if err != nil {
		return DesiredPlugin{}, err
	}
	s.broadcast()
	return p, nil
}

func (s *PGOperatorBundleStore) DeletePlugin(ctx context.Context, pluginID string) error {
	if err := validatePluginID(pluginID); err != nil {
		return err
	}
	err := s.inTx(ctx, operatorWriteLock, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM plugin_operator_desired_state WHERE plugin_id = $1`, pluginID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n == 0 {
			return err
		}
		// Watchers only notice a deletion if the revision grows.
		_, err = tx.ExecContext(ctx, `SELECT nextval(pg_get_serial_sequence('plugin_operator_desired_state', 'revision'))`)
		return err
	})
	if err != nil {
		return err
	}
	s.broadcast()
	return nil
}

func (s *PGOperatorBundleStore) OpenBundle(_ context.Context, pluginID, sha256Hex string) (io.ReadCloser, int64, error) {
	if err := validatePluginID(pluginID); err != nil {
		return nil, 0, err
	}
	if err := validateSHA256Hex(sha256Hex); err != nil {
		return nil, 0, err
	}
	if s.bundleDir != "" {
		return openBundleFile(bundleFilePath(s.bundleDir, pluginID, sha256Hex))
	}
	s.mu.RLock()
	data, ok := s.bundles[pluginID+"/"+sha256Hex]
	s.mu.RUnlock()
	if !ok {
		return nil, 0, ErrBundleNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), nil
}

func (s *PGOperatorBundleStore) broadcast() {
	s.mu.Lock()
	close(s.notifyCh)
	s.notifyCh = make(chan struct{})
	s.mu.Unlock()
}
