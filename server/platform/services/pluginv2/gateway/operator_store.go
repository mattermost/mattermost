// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
)

type BundleSource string

const (
	SourceBundle BundleSource = "bundle"
	SourceOCI    BundleSource = "oci"
)

var (
	ErrBundleNotFound = errors.New("gateway: plugin bundle not found")
	ErrBundleMismatch = errors.New("gateway: plugin bundle sha256 mismatch")
	ErrInvalidInput   = errors.New("gateway: invalid plugin or bundle identifier")
	// ErrDesiredPluginChanged means that somebody else has changed the plugin since the caller read it.
	ErrDesiredPluginChanged = errors.New("gateway: the desired state of the plugin changed at the same time")
)

// DesiredPlugin describes a Console/Marketplace-installed plugin in Core's desired state
// consumed by the Mattermost Operator over mTLS (:8444).
type DesiredPlugin struct {
	PluginID           string       `json:"plugin_id"`
	Version            string       `json:"version"`
	Enabled            bool         `json:"enabled"`
	Source             BundleSource `json:"source"`
	BundleSHA256       string       `json:"bundle_sha256,omitempty"`
	BundleURL          string       `json:"bundle_url,omitempty"`
	Image              string       `json:"image,omitempty"`
	PermissionsSHA256  string       `json:"permissions_sha256"`
	ConsentApproved    bool         `json:"consent_approved"`
	Revision           int64        `json:"revision"`
	ProtocolVersion    int          `json:"protocol_version,omitempty"`
	Runtime            string       `json:"runtime,omitempty"`
	DatabaseAccess     string       `json:"database_access,omitempty"`
	PrivilegedApproved bool         `json:"privileged_approved,omitempty"`
	Replicas           int32        `json:"replicas,omitempty"`
	MaxReplicas        int32        `json:"max_replicas,omitempty"`
	// Hooks and HookFailPolicies are for the registry entry that the Operator writes.
	Hooks            []string          `json:"hooks,omitempty"`
	HookFailPolicies map[string]string `json:"hook_fail_policies,omitempty"`
	// EgressHosts (sorted) and CoreMetrics are for the network policy of the plugin's pods.
	EgressHosts []string `json:"egress_hosts,omitempty"`
	CoreMetrics bool     `json:"core_metrics,omitempty"`
}

// DesiredPluginsResponse is the JSON envelope returned by GET /v2/operator/desired-plugins.
type DesiredPluginsResponse struct {
	Revision int64           `json:"revision"`
	Plugins  []DesiredPlugin `json:"plugins"`
}

// OperatorBundleStore backs the Core :8444 Operator desired-state and bundle-streaming endpoints.
type OperatorBundleStore interface {
	ListDesiredPlugins(ctx context.Context) (DesiredPluginsResponse, error)
	WaitForRevision(ctx context.Context, sinceRevision int64) (DesiredPluginsResponse, bool, error)
	// UpsertPlugin returns ErrDesiredPluginChanged unless plugin.Revision is the revision of the stored
	// plugin, or 0 if there is none.
	UpsertPlugin(ctx context.Context, plugin DesiredPlugin, bundleBytes []byte) (DesiredPlugin, error)
	DeletePlugin(ctx context.Context, pluginID string) error
	OpenBundle(ctx context.Context, pluginID, sha256Hex string) (io.ReadCloser, int64, error)
}

// LocalOperatorBundleStore implements OperatorBundleStore with in-memory desired-state metadata
// and either filesystem-backed (when bundleDir != "") or in-memory bundle storage.
type LocalOperatorBundleStore struct {
	bundleDir string

	mu       sync.RWMutex
	revision int64
	plugins  map[string]DesiredPlugin
	bundles  map[string][]byte // key: pluginID + "/" + sha256 (used when bundleDir == "")
	notifyCh chan struct{}
}

// NewLocalOperatorBundleStore creates a store backed by bundleDir on disk when non-empty,
// or pure in-memory storage when bundleDir is empty.
func NewLocalOperatorBundleStore(bundleDir string) (*LocalOperatorBundleStore, error) {
	if bundleDir != "" {
		if err := os.MkdirAll(bundleDir, 0700); err != nil {
			return nil, fmt.Errorf("create bundle dir %q: %w", bundleDir, err)
		}
	}
	return &LocalOperatorBundleStore{
		bundleDir: bundleDir,
		plugins:   make(map[string]DesiredPlugin),
		bundles:   make(map[string][]byte),
		notifyCh:  make(chan struct{}),
	}, nil
}

func validatePluginID(pluginID string) error {
	if pluginID == "" || len(pluginID) > 190 || strings.Contains(pluginID, "..") {
		return fmt.Errorf("%w: invalid plugin_id %q", ErrInvalidInput, pluginID)
	}
	for _, r := range pluginID {
		isValid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_'
		if !isValid {
			return fmt.Errorf("%w: invalid character in plugin_id %q", ErrInvalidInput, pluginID)
		}
	}
	return nil
}

func validateSHA256Hex(sha string) error {
	if len(sha) != 64 {
		return fmt.Errorf("%w: sha256 must be 64 lowercase hex chars", ErrInvalidInput)
	}
	for _, r := range sha {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return fmt.Errorf("%w: sha256 must be lowercase hex", ErrInvalidInput)
		}
	}
	return nil
}

func bundleFilePath(bundleDir, pluginID, sha256Hex string) string {
	return filepath.Join(bundleDir, pluginID, sha256Hex+".tar.gz")
}

// openBundleFile returns ErrBundleNotFound when there is no file at path.
func openBundleFile(path string) (io.ReadCloser, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, ErrBundleNotFound
		}
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}

func (s *LocalOperatorBundleStore) snapshotLocked() DesiredPluginsResponse {
	out := make([]DesiredPlugin, 0, len(s.plugins))
	for _, p := range s.plugins {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b DesiredPlugin) int { return strings.Compare(a.PluginID, b.PluginID) })
	return DesiredPluginsResponse{
		Revision: s.revision,
		Plugins:  out,
	}
}

func (s *LocalOperatorBundleStore) broadcastLocked() {
	close(s.notifyCh)
	s.notifyCh = make(chan struct{})
}

func (s *LocalOperatorBundleStore) ListDesiredPlugins(_ context.Context) (DesiredPluginsResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked(), nil
}

func (s *LocalOperatorBundleStore) WaitForRevision(ctx context.Context, sinceRevision int64) (DesiredPluginsResponse, bool, error) {
	for {
		s.mu.RLock()
		if s.revision > sinceRevision {
			snap := s.snapshotLocked()
			s.mu.RUnlock()
			return snap, true, nil
		}
		ch := s.notifyCh
		snap := s.snapshotLocked()
		s.mu.RUnlock()

		select {
		case <-ch:
			continue
		case <-ctx.Done():
			return snap, false, nil
		}
	}
}

// normalizeDesiredPlugin validates plugin and fills in the fields derived from others.
func normalizeDesiredPlugin(plugin DesiredPlugin, bundleBytes []byte) (DesiredPlugin, error) {
	if err := validatePluginID(plugin.PluginID); err != nil {
		return DesiredPlugin{}, err
	}
	if plugin.Source == "" {
		if len(bundleBytes) > 0 || plugin.BundleSHA256 != "" {
			plugin.Source = SourceBundle
		} else {
			plugin.Source = SourceOCI
		}
	}
	if plugin.Source != SourceBundle && plugin.Source != SourceOCI {
		return DesiredPlugin{}, fmt.Errorf("%w: unsupported source %q", ErrInvalidInput, plugin.Source)
	}
	if plugin.Runtime != "" && plugin.Runtime != "runner" && plugin.Runtime != "native" {
		return DesiredPlugin{}, fmt.Errorf("%w: unsupported runtime %q", ErrInvalidInput, plugin.Runtime)
	}
	if plugin.Runtime == "" {
		switch plugin.ProtocolVersion {
		case 1:
			plugin.Runtime = "runner"
		case 2:
			plugin.Runtime = "native"
		}
	} else if plugin.ProtocolVersion == 0 {
		switch plugin.Runtime {
		case "runner":
			plugin.ProtocolVersion = 1
		case "native":
			plugin.ProtocolVersion = 2
		}
	}
	if err := sdkcontract.CheckDatabaseAccess(plugin.DatabaseAccess); err != nil {
		return DesiredPlugin{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	if err := model.ValidateEgressHosts(plugin.EgressHosts); err != nil {
		return DesiredPlugin{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	if plugin.Replicas < 0 || plugin.MaxReplicas < 0 {
		return DesiredPlugin{}, fmt.Errorf("%w: replicas and max_replicas must be non-negative", ErrInvalidInput)
	}

	if len(bundleBytes) > 0 {
		sum := sha256.Sum256(bundleBytes)
		computed := hex.EncodeToString(sum[:])
		if plugin.BundleSHA256 != "" && plugin.BundleSHA256 != computed {
			return DesiredPlugin{}, fmt.Errorf("%w: declared %s != computed %s", ErrBundleMismatch, plugin.BundleSHA256, computed)
		}
		plugin.BundleSHA256 = computed
		if plugin.BundleURL == "" {
			plugin.BundleURL = fmt.Sprintf("%s%s/%s", OperatorBundlesPathPrefix, plugin.PluginID, computed)
		}
	} else if plugin.BundleSHA256 != "" {
		if err := validateSHA256Hex(plugin.BundleSHA256); err != nil {
			return DesiredPlugin{}, err
		}
	}
	return plugin, nil
}

func writeBundleFile(bundleDir, pluginID, sha256Hex string, bundleBytes []byte) error {
	dir := filepath.Join(bundleDir, pluginID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create plugin bundle dir: %w", err)
	}
	dst := bundleFilePath(bundleDir, pluginID, sha256Hex)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, bundleBytes, 0600); err != nil {
		return fmt.Errorf("write temp bundle: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename bundle: %w", err)
	}
	return nil
}

func (s *LocalOperatorBundleStore) UpsertPlugin(_ context.Context, plugin DesiredPlugin, bundleBytes []byte) (DesiredPlugin, error) {
	plugin, err := normalizeDesiredPlugin(plugin, bundleBytes)
	if err != nil {
		return DesiredPlugin{}, err
	}
	if len(bundleBytes) > 0 && s.bundleDir != "" {
		if err := writeBundleFile(s.bundleDir, plugin.PluginID, plugin.BundleSHA256, bundleBytes); err != nil {
			return DesiredPlugin{}, err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plugins[plugin.PluginID].Revision != plugin.Revision {
		return DesiredPlugin{}, ErrDesiredPluginChanged
	}
	if len(bundleBytes) > 0 && s.bundleDir == "" {
		cp := make([]byte, len(bundleBytes))
		copy(cp, bundleBytes)
		s.bundles[plugin.PluginID+"/"+plugin.BundleSHA256] = cp
	}
	s.revision++
	plugin.Revision = s.revision
	s.plugins[plugin.PluginID] = plugin
	s.broadcastLocked()
	return plugin, nil
}

func (s *LocalOperatorBundleStore) DeletePlugin(_ context.Context, pluginID string) error {
	if err := validatePluginID(pluginID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.plugins[pluginID]; !ok {
		return nil
	}
	delete(s.plugins, pluginID)
	s.revision++
	s.broadcastLocked()
	return nil
}

func (s *LocalOperatorBundleStore) OpenBundle(_ context.Context, pluginID, sha256Hex string) (io.ReadCloser, int64, error) {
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
