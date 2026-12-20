// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cutover

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
)

// WebappAssetStore stores plugin webapp bundles (main.js) and static public/ assets
// content-addressed by BundleHash side by side with previous versions. The active served
// hash flips ONLY after RegisterReplica succeeds and rolls back cleanly with the Deployment.
type WebappAssetStore struct {
	mu           sync.RWMutex
	bundles      map[string]map[string][]byte            // pluginID -> bundleHash -> main.js bytes
	publicAssets map[string]map[string]map[string][]byte // pluginID -> bundleHash -> relPath -> bytes
	active       map[string]string                       // pluginID -> active bundleHash
	prev         map[string]string                       // pluginID -> previous bundleHash for rollback
}

func NewWebappAssetStore() *WebappAssetStore {
	return &WebappAssetStore{
		bundles:      make(map[string]map[string][]byte),
		publicAssets: make(map[string]map[string]map[string][]byte),
		active:       make(map[string]string),
		prev:         make(map[string]string),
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

// UploadPublicAssets attaches static public/ assets (e.g. icons, SVGs, CSS) to an already-uploaded
// bundleHash so that bundle activation and rollback flip public/* assets atomically with main.js.
func (s *WebappAssetStore) UploadPublicAssets(pluginID, bundleHash string, files map[string][]byte) error {
	cleaned := make(map[string][]byte, len(files))
	for rawPath, data := range files {
		rel, ok := cleanPublicRelPath(rawPath)
		if !ok {
			return errors.New("cutover/assets: invalid public asset path")
		}
		cp := make([]byte, len(data))
		copy(cp, data)
		cleaned[rel] = cp
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bundles[pluginID][bundleHash]; !ok {
		return errors.New("cutover/assets: bundle hash not uploaded")
	}
	if s.publicAssets[pluginID] == nil {
		s.publicAssets[pluginID] = make(map[string]map[string][]byte)
	}
	if s.publicAssets[pluginID][bundleHash] == nil {
		s.publicAssets[pluginID][bundleHash] = make(map[string][]byte, len(cleaned))
	}
	for rel, data := range cleaned {
		s.publicAssets[pluginID][bundleHash][rel] = data
	}
	return nil
}

// GetPublicAsset returns a copy of the active bundle's static public/ asset at relPath.
func (s *WebappAssetStore) GetPublicAsset(pluginID, rawPath string) ([]byte, string, bool) {
	rel, ok := cleanPublicRelPath(rawPath)
	if !ok {
		return nil, "", false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	hash := s.active[pluginID]
	if hash == "" {
		return nil, "", false
	}
	data, found := s.publicAssets[pluginID][hash][rel]
	if !found {
		return nil, "", false
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, hash, true
}

// PublicAssetHandler returns an http.Handler serving /plugins/<pluginID>/public/<relPath>
// from the plugin's currently active bundleHash.
func (s *WebappAssetStore) PublicAssetHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		pluginID, relPath, ok := parsePluginPublicPath(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, hash, found := s.GetPublicAsset(pluginID, relPath)
		if !found {
			http.NotFound(w, r)
			return
		}
		ct := mime.TypeByExtension(path.Ext(relPath))
		if ct == "" {
			ct = http.DetectContentType(data)
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("ETag", `"`+hash+`"`)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	})
}

func parsePluginPublicPath(urlPath string) (pluginID, relPath string, ok bool) {
	const prefix = "/plugins/"
	if !strings.HasPrefix(urlPath, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(urlPath, prefix)
	id, afterID, found := strings.Cut(rest, "/public/")
	if !found || id == "" || strings.Contains(id, "/") {
		return "", "", false
	}
	rel, valid := cleanPublicRelPath(afterID)
	if !valid {
		return "", "", false
	}
	return id, rel, true
}

func cleanPublicRelPath(raw string) (string, bool) {
	if raw == "" || strings.Contains(raw, "\\") || strings.HasPrefix(raw, "/") {
		return "", false
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", false
		}
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "..") {
		return "", false
	}
	return cleaned, true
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
