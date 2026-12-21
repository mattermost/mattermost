// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

func (s *PGOperatorBundleStore) currentRevision(ctx context.Context) (int64, error) {
	var rev int64
	err := s.db.QueryRowContext(ctx, `
		SELECT GREATEST(
			COALESCE((SELECT MAX(revision) FROM plugin_operator_desired_state), 0),
			COALESCE((SELECT last_value FROM plugin_operator_desired_state_revision_seq WHERE is_called), 0)
		)`).Scan(&rev)
	if err != nil {
		// Fall back to the table alone, e.g. if the sequence has a different name.
		if err2 := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(revision), 0) FROM plugin_operator_desired_state`).Scan(&rev); err2 != nil {
			return 0, err2
		}
	}
	return rev, nil
}

func (s *PGOperatorBundleStore) ListDesiredPlugins(ctx context.Context) (DesiredPluginsResponse, error) {
	rev, err := s.currentRevision(ctx)
	if err != nil {
		return DesiredPluginsResponse{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT plugin_id, revision, version, bundle_sha256, permissions_sha256,
		       database_tier, enabled, consent_approved, privileged_approved, desired_json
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
			&p.DatabaseTier,
			&p.Enabled,
			&p.ConsentApproved,
			&p.PrivilegedApproved,
			&desiredJSON,
		); err != nil {
			return DesiredPluginsResponse{}, err
		}
		if len(desiredJSON) > 0 {
			var extra DesiredPlugin
			if json.Unmarshal(desiredJSON, &extra) == nil {
				p.Source = extra.Source
				p.BundleURL = extra.BundleURL
				p.Image = extra.Image
				p.ProtocolVersion = extra.ProtocolVersion
				p.Runtime = extra.Runtime
				p.Replicas = extra.Replicas
				p.MaxReplicas = extra.MaxReplicas
			}
		}
		if p.Revision > rev {
			rev = p.Revision
		}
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
	p.PluginID = strings.ToLower(strings.TrimSpace(p.PluginID))
	if p.PluginID == "" {
		return DesiredPlugin{}, fmt.Errorf("%w: plugin_id is required", ErrInvalidInput)
	}
	if len(bundleBytes) > 0 {
		sum := sha256.Sum256(bundleBytes)
		p.BundleSHA256 = hex.EncodeToString(sum[:])
		p.Source = SourceBundle
		if p.BundleURL == "" {
			p.BundleURL = fmt.Sprintf("%s%s/%s", OperatorBundlesPathPrefix, p.PluginID, p.BundleSHA256)
		}
		if s.bundleDir != "" {
			dir := filepath.Join(s.bundleDir, p.PluginID)
			if err := os.MkdirAll(dir, 0700); err != nil {
				return DesiredPlugin{}, err
			}
			if err := os.WriteFile(bundleFilePath(s.bundleDir, p.PluginID, p.BundleSHA256), bundleBytes, 0600); err != nil {
				return DesiredPlugin{}, err
			}
		} else {
			s.mu.Lock()
			s.bundles[p.PluginID+"/"+p.BundleSHA256] = append([]byte(nil), bundleBytes...)
			s.mu.Unlock()
		}
	}

	extraJSON, err := json.Marshal(p)
	if err != nil {
		return DesiredPlugin{}, err
	}

	var newRev int64
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO plugin_operator_desired_state (
			plugin_id, version, bundle_sha256, permissions_sha256,
			database_tier, enabled, consent_approved, privileged_approved, desired_json, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
		ON CONFLICT (plugin_id) DO UPDATE SET
			revision            = nextval(pg_get_serial_sequence('plugin_operator_desired_state', 'revision')),
			version             = EXCLUDED.version,
			bundle_sha256       = EXCLUDED.bundle_sha256,
			permissions_sha256  = EXCLUDED.permissions_sha256,
			database_tier       = EXCLUDED.database_tier,
			enabled             = EXCLUDED.enabled,
			consent_approved    = EXCLUDED.consent_approved,
			privileged_approved = EXCLUDED.privileged_approved,
			desired_json        = EXCLUDED.desired_json,
			updated_at          = now()
		RETURNING revision`,
		p.PluginID, p.Version, p.BundleSHA256, p.PermissionsSHA256,
		p.DatabaseTier, p.Enabled, p.ConsentApproved, p.PrivilegedApproved, extraJSON,
	).Scan(&newRev)
	if err != nil {
		return DesiredPlugin{}, err
	}
	p.Revision = newRev
	s.broadcast()
	return p, nil
}

func (s *PGOperatorBundleStore) DeletePlugin(ctx context.Context, pluginID string) error {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	if pluginID == "" {
		return nil
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM plugin_operator_desired_state WHERE plugin_id = $1`, pluginID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		// Advance sequence monotonically so watchers see the deletion revision bump.
		_, _ = s.db.ExecContext(ctx, `SELECT nextval(pg_get_serial_sequence('plugin_operator_desired_state', 'revision'))`)
		s.broadcast()
	}
	return nil
}

func (s *PGOperatorBundleStore) OpenBundle(_ context.Context, pluginID, sha256Hex string) (io.ReadCloser, int64, error) {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	if pluginID == "" || sha256Hex == "" {
		return nil, 0, ErrInvalidInput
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
