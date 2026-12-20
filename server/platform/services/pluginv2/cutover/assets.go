// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cutover

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
)

// WebappAssetStore stores plugin webapp bundles (main.js) content-addressed by BundleHash
// side by side with previous versions. The active served hash flips ONLY after RegisterReplica
// succeeds and rolls back cleanly with the Deployment.
type WebappAssetStore struct {
	mu      sync.RWMutex
	bundles map[string]map[string][]byte // pluginID -> bundleHash -> bytes
	active  map[string]string            // pluginID -> active bundleHash
	prev    map[string]string            // pluginID -> previous bundleHash for rollback
}

func NewWebappAssetStore() *WebappAssetStore {
	return &WebappAssetStore{
		bundles: make(map[string]map[string][]byte),
		active:  make(map[string]string),
		prev:    make(map[string]string),
	}
}

// UploadWebappBundle stores bundleBytes under its SHA-256 hash without changing the active hash.
func (s *WebappAssetStore) UploadWebappBundle(pluginID string, bundleBytes []byte) string {
	sum := sha256.Sum256(bundleBytes)
	hash := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bundles[pluginID] == nil {
		s.bundles[pluginID] = make(map[string][]byte)
	}
	cp := make([]byte, len(bundleBytes))
	copy(cp, bundleBytes)
	s.bundles[pluginID][hash] = cp
	return hash
}

// ActivateBundle flips the served webapp bundle hash only if bundleHash was already uploaded.
func (s *WebappAssetStore) ActivateBundle(pluginID, bundleHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bundles[pluginID][bundleHash]; !ok {
		return errors.New("cutover/assets: bundle hash not uploaded")
	}
	if cur, ok := s.active[pluginID]; ok && cur != bundleHash {
		s.prev[pluginID] = cur
	}
	s.active[pluginID] = bundleHash
	return nil
}

// RollbackBundle restores the previously active webapp bundle hash.
func (s *WebappAssetStore) RollbackBundle(pluginID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.prev[pluginID]
	if !ok || p == "" {
		return "", false
	}
	s.active[pluginID] = p
	return p, true
}

func (s *WebappAssetStore) ActiveHash(pluginID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active[pluginID]
}
