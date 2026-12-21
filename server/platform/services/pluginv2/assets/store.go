// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package assets

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

var (
	ErrAssetNotFound    = errors.New("pluginv2/assets: asset not found")
	ErrInvalidAssetPath = errors.New("pluginv2/assets: invalid asset path")
	ErrNoRollbackTarget = errors.New("pluginv2/assets: no previous asset hash available for rollback")
)

// FileBackend abstracts Mattermost's file store for content-addressed webapp bundles.
type FileBackend interface {
	WriteFile(relPath string, data []byte) error
	ReadFile(relPath string) ([]byte, error)
	RemoveFile(relPath string) error
	FileExists(relPath string) (bool, error)
}

// LocalFileBackend implements FileBackend on a local directory (for tests and local file stores).
type LocalFileBackend struct {
	root string
}

func NewLocalFileBackend(root string) (*LocalFileBackend, error) {
	if err := os.MkdirAll(root, 0750); err != nil {
		return nil, err
	}
	return &LocalFileBackend{root: root}, nil
}

func (b *LocalFileBackend) fullPath(rel string) (string, error) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || strings.HasPrefix(clean, "..") {
		return "", ErrInvalidAssetPath
	}
	return filepath.Join(b.root, filepath.FromSlash(clean)), nil
}

func (b *LocalFileBackend) WriteFile(relPath string, data []byte) error {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fp), 0750); err != nil {
		return err
	}
	return os.WriteFile(fp, data, 0640)
}

func (b *LocalFileBackend) ReadFile(relPath string) ([]byte, error) {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrAssetNotFound
		}
		return nil, err
	}
	return data, nil
}

func (b *LocalFileBackend) RemoveFile(relPath string) error {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(fp); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (b *LocalFileBackend) FileExists(relPath string) (bool, error) {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(fp)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// AssetRecord represents a staged or active content-addressed webapp bundle row.
type AssetRecord struct {
	PluginID  string
	AssetHash string
	Version   string
	FilePath  string
	Active    bool
}

// Store manages side-by-side content-addressed plugin webapp assets in PostgreSQL
// (plugin_webapp_assets, migration 000256) and a shared FileBackend.
type Store struct {
	db *sql.DB
	fs FileBackend
}

func NewStore(db *sql.DB, fs FileBackend) (*Store, error) {
	if db == nil || fs == nil {
		return nil, errors.New("pluginv2/assets: db and file backend are required")
	}
	return &Store{db: db, fs: fs}, nil
}

func bundleFilePath(pluginID, assetHash string) string {
	return path.Join("plugins", pluginID, "webapp", assetHash, "main.js")
}

func publicAssetFilePath(pluginID, assetHash, rel string) string {
	return path.Join("plugins", pluginID, "webapp", assetHash, "public", rel)
}

// CleanPublicRelPath validates and normalizes a relative path under public/.
func CleanPublicRelPath(raw string) (string, bool) {
	if raw == "" || strings.Contains(raw, "\x00") || strings.Contains(raw, "\\") {
		return "", false
	}
	if slices.Contains(strings.Split(raw, "/"), "..") {
		return "", false
	}
	cleaned := path.Clean("/" + raw)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || strings.HasPrefix(cleaned, "..") {
		return "", false
	}
	return cleaned, true
}

// StageBundle writes bundleBytes (and optional publicFiles) into the file store under the
// bundle's SHA-256 hash and records an inactive row in plugin_webapp_assets.
// The currently served active hash is NOT changed until ActivateOnReplicaRegister is called.
func (s *Store) StageBundle(ctx context.Context, pluginID, version string, bundleBytes []byte, publicFiles map[string][]byte) (AssetRecord, error) {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	if pluginID == "" || len(bundleBytes) == 0 {
		return AssetRecord{}, errors.New("pluginv2/assets: pluginID and bundleBytes are required")
	}
	sum := sha256.Sum256(bundleBytes)
	hash := hex.EncodeToString(sum[:])
	filePath := bundleFilePath(pluginID, hash)

	if err := s.fs.WriteFile(filePath, bundleBytes); err != nil {
		return AssetRecord{}, fmt.Errorf("write webapp bundle: %w", err)
	}
	for rawRel, data := range publicFiles {
		rel, ok := CleanPublicRelPath(rawRel)
		if !ok {
			return AssetRecord{}, fmt.Errorf("%w: %q", ErrInvalidAssetPath, rawRel)
		}
		if err := s.fs.WriteFile(publicAssetFilePath(pluginID, hash, rel), data); err != nil {
			return AssetRecord{}, fmt.Errorf("write public asset %q: %w", rel, err)
		}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO plugin_webapp_assets (plugin_id, asset_hash, version, file_path, active, created_at)
		VALUES ($1, $2, $3, $4, false, now())
		ON CONFLICT (plugin_id, asset_hash) DO UPDATE SET
			version   = EXCLUDED.version,
			file_path = EXCLUDED.file_path`,
		pluginID, hash, version, filePath,
	)
	if err != nil {
		return AssetRecord{}, err
	}
	return AssetRecord{
		PluginID:  pluginID,
		AssetHash: hash,
		Version:   version,
		FilePath:  filePath,
		Active:    false,
	}, nil
}

// ActivateOnReplicaRegister atomically switches the served active hash for pluginID
// to the staged asset matching versionOrHash (matching either asset_hash or version).
// If no staged asset matches, it returns (false, nil) and keeps the current active asset unchanged.
func (s *Store) ActivateOnReplicaRegister(ctx context.Context, pluginID, versionOrHash string) (bool, error) {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	versionOrHash = strings.TrimSpace(versionOrHash)
	if pluginID == "" || versionOrHash == "" {
		return false, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var targetHash string
	err = tx.QueryRowContext(ctx, `
		SELECT asset_hash
		FROM plugin_webapp_assets
		WHERE plugin_id = $1 AND (asset_hash = $2 OR version = $2)
		ORDER BY created_at DESC
		LIMIT 1`,
		pluginID, versionOrHash,
	).Scan(&targetHash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if err := activateAndCommit(ctx, tx, pluginID, targetHash); err != nil {
		return false, err
	}
	return true, nil
}

// activateAndCommit makes assetHash the only active asset for pluginID and commits tx.
func activateAndCommit(ctx context.Context, tx *sql.Tx, pluginID, assetHash string) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE plugin_webapp_assets
		SET active = false
		WHERE plugin_id = $1 AND active = true AND asset_hash <> $2`,
		pluginID, assetHash,
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE plugin_webapp_assets
		SET active = true, activated_at = now()
		WHERE plugin_id = $1 AND asset_hash = $2`,
		pluginID, assetHash,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// Rollback atomically switches the active asset hash back to the most recently previously
// activated hash for pluginID (side-by-side rollback).
func (s *Store) Rollback(ctx context.Context, pluginID string) (AssetRecord, error) {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AssetRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var prev AssetRecord
	err = tx.QueryRowContext(ctx, `
		SELECT plugin_id, asset_hash, version, file_path
		FROM plugin_webapp_assets
		WHERE plugin_id = $1 AND active = false AND activated_at IS NOT NULL
		ORDER BY activated_at DESC
		LIMIT 1`,
		pluginID,
	).Scan(&prev.PluginID, &prev.AssetHash, &prev.Version, &prev.FilePath)
	if errors.Is(err, sql.ErrNoRows) {
		return AssetRecord{}, ErrNoRollbackTarget
	}
	if err != nil {
		return AssetRecord{}, err
	}

	if err := activateAndCommit(ctx, tx, pluginID, prev.AssetHash); err != nil {
		return AssetRecord{}, err
	}
	prev.Active = true
	return prev, nil
}

// ActiveRecord returns the currently active AssetRecord for pluginID.
func (s *Store) ActiveRecord(ctx context.Context, pluginID string) (AssetRecord, error) {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	var rec AssetRecord
	err := s.db.QueryRowContext(ctx, `
		SELECT plugin_id, asset_hash, version, file_path, active
		FROM plugin_webapp_assets
		WHERE plugin_id = $1 AND active = true
		LIMIT 1`,
		pluginID,
	).Scan(&rec.PluginID, &rec.AssetHash, &rec.Version, &rec.FilePath, &rec.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return AssetRecord{}, ErrAssetNotFound
	}
	return rec, err
}

// ActiveBundleBytes returns the active bundle's hash and JS bytes from the shared file store.
func (s *Store) ActiveBundleBytes(ctx context.Context, pluginID string) (string, []byte, error) {
	rec, err := s.ActiveRecord(ctx, pluginID)
	if err != nil {
		return "", nil, err
	}
	data, err := s.fs.ReadFile(rec.FilePath)
	if err != nil {
		return "", nil, err
	}
	return rec.AssetHash, data, nil
}

// ActivePublicAsset returns the active bundle's public/ asset bytes and detected content type.
func (s *Store) ActivePublicAsset(ctx context.Context, pluginID, rawRelPath string) (string, []byte, string, error) {
	rel, ok := CleanPublicRelPath(rawRelPath)
	if !ok {
		return "", nil, "", ErrInvalidAssetPath
	}
	rec, err := s.ActiveRecord(ctx, pluginID)
	if err != nil {
		return "", nil, "", err
	}
	data, err := s.fs.ReadFile(publicAssetFilePath(rec.PluginID, rec.AssetHash, rel))
	if err != nil {
		return "", nil, "", err
	}
	ct := mime.TypeByExtension(path.Ext(rel))
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	return rec.AssetHash, data, ct, nil
}

// CleanupOldHashes keeps the active asset and the keepPrevious most recent inactive ones.
// For every other hash it removes main.js from the file store and the row from
// plugin_webapp_assets.
func (s *Store) CleanupOldHashes(ctx context.Context, pluginID string, keepPrevious int) (int, error) {
	pluginID = strings.ToLower(strings.TrimSpace(pluginID))
	if keepPrevious < 0 {
		keepPrevious = 0
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT asset_hash, file_path
		FROM plugin_webapp_assets
		WHERE plugin_id = $1 AND active = false
		ORDER BY COALESCE(activated_at, created_at) DESC
		OFFSET $2`,
		pluginID, keepPrevious,
	)
	if err != nil {
		return 0, err
	}
	type staleRow struct {
		hash     string
		filePath string
	}
	var stale []staleRow
	for rows.Next() {
		var r staleRow
		if err := rows.Scan(&r.hash, &r.filePath); err != nil {
			rows.Close()
			return 0, err
		}
		stale = append(stale, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	removed := 0
	for _, r := range stale {
		_ = s.fs.RemoveFile(r.filePath)
		if _, err := s.db.ExecContext(ctx, `
			DELETE FROM plugin_webapp_assets
			WHERE plugin_id = $1 AND asset_hash = $2 AND active = false`,
			pluginID, r.hash,
		); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// ServeActiveBundle writes the active webapp main.js bundle with content-addressed ETag headers.
func (s *Store) ServeActiveBundle(ctx context.Context, w http.ResponseWriter, r *http.Request, pluginID string) {
	hash, data, err := s.ActiveBundleBytes(ctx, pluginID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	etag := `"` + hash + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
