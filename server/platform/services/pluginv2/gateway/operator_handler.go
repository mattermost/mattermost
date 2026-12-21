// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const (
	OperatorDesiredPluginsPath = "/v2/operator/desired-plugins"
	OperatorBundlesPathPrefix  = "/v2/operator/bundles/"
	DefaultLongPollTimeout     = 30 * time.Second
	DefaultMaxBundleServeBytes = 256 << 20 // 256 MiB
)

func (s *Server) isOperatorSAN(san string) bool {
	_, ok := s.operatorSANs[san]
	return ok
}

func (s *Server) canFetchBundle(san, pluginID string) bool {
	if s.isOperatorSAN(san) {
		return true
	}
	if _, ok := s.loaderSANs[san]; ok {
		return true
	}
	if s.reg != nil {
		if entry, ok := s.reg.LookupBySAN(san); ok && entry.Placement == registry.PlacementRemote && entry.PluginID == pluginID {
			return true
		}
	}
	return false
}

func (s *Server) handleOperatorDesiredPlugins(w http.ResponseWriter, r *http.Request, san string) {
	if !s.isOperatorSAN(san) {
		http.Error(w, "client SAN is not authorized for operator desired-plugins", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.operatorStore == nil {
		http.Error(w, "operator bundle store not configured", http.StatusNotImplemented)
		return
	}

	var resp DesiredPluginsResponse
	var err error
	if sinceRaw := r.URL.Query().Get("since_revision"); sinceRaw != "" {
		sinceRev, parseErr := strconv.ParseInt(sinceRaw, 10, 64)
		if parseErr != nil || sinceRev < 0 {
			http.Error(w, "invalid since_revision query parameter", http.StatusBadRequest)
			return
		}
		timeout := s.longPollTimeout
		if timeoutRaw := r.URL.Query().Get("timeout_ms"); timeoutRaw != "" {
			ms, msErr := strconv.ParseInt(timeoutRaw, 10, 64)
			if msErr != nil || ms < 0 {
				http.Error(w, "invalid timeout_ms query parameter", http.StatusBadRequest)
				return
			}
			requested := time.Duration(ms) * time.Millisecond
			if requested < timeout {
				timeout = requested
			}
		}
		waitCtx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		var changed bool
		resp, changed, err = s.operatorStore.WaitForRevision(waitCtx, sinceRev)
		if err != nil {
			http.Error(w, fmt.Sprintf("wait desired plugins: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-MM-Plugin-Revision", strconv.FormatInt(resp.Revision, 10))
		if !changed {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	} else {
		resp, err = s.operatorStore.ListDesiredPlugins(r.Context())
		if err != nil {
			http.Error(w, fmt.Sprintf("list desired plugins: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-MM-Plugin-Revision", strconv.FormatInt(resp.Revision, 10))
	}

	if resp.Plugins == nil {
		resp.Plugins = []DesiredPlugin{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleOperatorBundleDownload(w http.ResponseWriter, r *http.Request, san string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.operatorStore == nil {
		http.Error(w, "operator bundle store not configured", http.StatusNotImplemented)
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, OperatorBundlesPathPrefix)
	pluginID, sha256Hex, ok := strings.Cut(rest, "/")
	if !ok || pluginID == "" || sha256Hex == "" || strings.Contains(sha256Hex, "/") {
		http.Error(w, "expected /v2/operator/bundles/{plugin_id}/{sha256}", http.StatusBadRequest)
		return
	}
	if err := validatePluginID(pluginID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := validateSHA256Hex(sha256Hex); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if !s.canFetchBundle(san, pluginID) {
		http.Error(w, "client SAN is not authorized for requested plugin bundle", http.StatusForbidden)
		return
	}

	rc, size, err := s.operatorStore.OpenBundle(r.Context(), pluginID, sha256Hex)
	if err != nil {
		if errors.Is(err, ErrBundleNotFound) {
			http.Error(w, "bundle not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("open bundle: %v", err), http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	// Verify exact SHA-256 before writing 200 OK so hash mismatches always return 409 Conflict.
	if rs, ok := rc.(io.ReadSeeker); ok {
		hasher := sha256.New()
		n, copyErr := io.Copy(hasher, io.LimitReader(rs, DefaultMaxBundleServeBytes+1))
		if copyErr != nil {
			http.Error(w, fmt.Sprintf("hash bundle: %v", copyErr), http.StatusInternalServerError)
			return
		}
		if n > DefaultMaxBundleServeBytes {
			http.Error(w, "bundle exceeds maximum serve size", http.StatusRequestEntityTooLarge)
			return
		}
		if got := hex.EncodeToString(hasher.Sum(nil)); got != sha256Hex {
			http.Error(w, fmt.Sprintf("bundle sha256 mismatch: expected %s got %s", sha256Hex, got), http.StatusConflict)
			return
		}
		if _, seekErr := rs.Seek(0, io.SeekStart); seekErr != nil {
			http.Error(w, fmt.Sprintf("rewind bundle: %v", seekErr), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("X-Bundle-SHA256", sha256Hex)
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, rs)
		return
	}

	// Fallback for non-seekable readers: buffer within cap, verify hash, then write.
	data, readErr := io.ReadAll(io.LimitReader(rc, DefaultMaxBundleServeBytes+1))
	if readErr != nil {
		http.Error(w, fmt.Sprintf("read bundle: %v", readErr), http.StatusInternalServerError)
		return
	}
	if int64(len(data)) > DefaultMaxBundleServeBytes {
		http.Error(w, "bundle exceeds maximum serve size", http.StatusRequestEntityTooLarge)
		return
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != sha256Hex {
		http.Error(w, fmt.Sprintf("bundle sha256 mismatch: expected %s got %s", sha256Hex, got), http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("X-Bundle-SHA256", sha256Hex)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, bytes.NewReader(data))
}
