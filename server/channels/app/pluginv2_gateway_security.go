// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

const (
	clusterEventPluginV2ConsentInvalidate = model.ClusterEvent("plugin_v2_consent_invalidate")
	defaultConsentCacheTTL                = 30 * time.Second
)

// pluginV2Enabled reports whether Plugin v2 is enabled via either the persistent
// config setting or the Cloud feature flag.
func pluginV2Enabled(cfg *model.Config) bool {
	if cfg == nil {
		return false
	}
	if cfg.FeatureFlags != nil && cfg.FeatureFlags.PluginV2Gateway {
		return true
	}
	return model.SafeDereference(cfg.PluginSettings.EnablePluginV2)
}

// deleteExpiredPluginV2Rows removes the expired KV, lease and counter rows of v2 plugins.
func (s *Server) deleteExpiredPluginV2Rows() error {
	if !pluginV2Enabled(s.platform.Config()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db := s.Store().GetInternalMasterDB()
	var errs []error
	for _, sweep := range []func(context.Context, *sql.DB) (int64, error){
		contract.SweepExpiredPGDurableKV,
		contract.SweepExpiredPGLeases,
		contract.SweepExpiredPGCounters,
	} {
		_, err := sweep(ctx, db)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// ParsePostgresMajorVersion parses a PostgreSQL server_version string (for example
// "16.4 (Debian 16.4-1.pgdg120+1)", "15.8", or "17beta2") into its major integer version.
func ParsePostgresMajorVersion(versionStr string) (int, error) {
	s := strings.TrimSpace(versionStr)
	if s == "" {
		return 0, fmt.Errorf("empty PostgreSQL version string")
	}
	if sp := strings.IndexByte(s, ' '); sp >= 0 {
		s = s[:sp]
	}
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, fmt.Errorf("unparseable PostgreSQL version %q", versionStr)
	}
	major, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0, fmt.Errorf("parse PostgreSQL major version %q: %w", versionStr, err)
	}
	return major, nil
}

// ValidatePluginV2PostgresVersion returns an error if the PostgreSQL server version
// is older than model.PluginV2MinimumPostgresMajorVersion (16).
func ValidatePluginV2PostgresVersion(versionStr string) error {
	major, err := ParsePostgresMajorVersion(versionStr)
	if err != nil {
		return fmt.Errorf("plugin v2 requires PostgreSQL %d+: %w", model.PluginV2MinimumPostgresMajorVersion, err)
	}
	if major < model.PluginV2MinimumPostgresMajorVersion {
		return fmt.Errorf("plugin v2 requires PostgreSQL %d or newer (found %s)", model.PluginV2MinimumPostgresMajorVersion, versionStr)
	}
	return nil
}

func (s *Server) checkPluginV2PostgresVersion() error {
	if s.Store() == nil {
		return nil
	}
	ver, err := s.Store().GetDbVersion(true)
	if err != nil {
		return fmt.Errorf("plugin v2 failed to query PostgreSQL version: %w", err)
	}
	return ValidatePluginV2PostgresVersion(ver)
}

func (s *Server) validatePluginV2Config(newCfg *model.Config) error {
	if !pluginV2Enabled(newCfg) {
		return nil
	}
	return s.checkPluginV2PostgresVersion()
}

// ValidateCoreVersionSkew checks whether the running Core version satisfies a plugin's
// declared min_server_version (major.minor.patch comparison).
func ValidateCoreVersionSkew(coreVersion, minServerVersion string) error {
	minV := strings.TrimSpace(minServerVersion)
	if minV == "" {
		return nil
	}
	coreParts, err := parseSemverParts(coreVersion)
	if err != nil {
		return fmt.Errorf("invalid core version %q: %w", coreVersion, err)
	}
	minParts, err := parseSemverParts(minV)
	if err != nil {
		return fmt.Errorf("invalid min_server_version %q: %w", minV, err)
	}
	for i := range 3 {
		if coreParts[i] > minParts[i] {
			return nil
		}
		if coreParts[i] < minParts[i] {
			return fmt.Errorf("plugin requires Mattermost Core >= %s (running %s)", minV, coreVersion)
		}
	}
	return nil
}

func parseSemverParts(v string) ([3]int, error) {
	var parts [3]int
	s := strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	raw := strings.Split(s, ".")
	if raw[0] == "" {
		return parts, fmt.Errorf("empty semver")
	}
	for i := 0; i < len(raw) && i < 3; i++ {
		n, err := strconv.Atoi(raw[i])
		if err != nil || n < 0 {
			return parts, fmt.Errorf("invalid semver component %q", raw[i])
		}
		parts[i] = n
	}
	return parts, nil
}

// SanitizeLegacyBridgeConfig returns a deep copy of cfg with all Core credentials
// (database DSNs, file store keys, SMTP passwords, Redis/cluster secrets, salts) stripped
// so the legacy bridge can never leak Core credentials to a plugin.
func SanitizeLegacyBridgeConfig(cfg *model.Config) *model.Config {
	if cfg == nil {
		return nil
	}
	cp := cfg.Clone()
	cp.Sanitize(nil, nil)
	cp.SqlSettings.DataSource = model.NewPointer("")
	cp.SqlSettings.DataSourceReplicas = nil
	cp.SqlSettings.DataSourceSearchReplicas = nil
	cp.FileSettings.AmazonS3SecretAccessKey = model.NewPointer("")
	cp.FileSettings.AmazonS3AccessKeyId = model.NewPointer("")
	cp.EmailSettings.SMTPPassword = model.NewPointer("")
	cp.EmailSettings.SMTPUsername = model.NewPointer("")
	return cp
}

type consentCacheEntry struct {
	err       error
	expiresAt time.Time
}

// ConsentDecisionCache caches per-plugin consent decisions with a bounded TTL
// and supports cluster-wide invalidation when approvals or revocations change.
type ConsentDecisionCache struct {
	mu      sync.RWMutex
	ttl     time.Duration
	entries map[string]consentCacheEntry
}

func NewConsentDecisionCache(ttl time.Duration) *ConsentDecisionCache {
	if ttl <= 0 {
		ttl = defaultConsentCacheTTL
	}
	return &ConsentDecisionCache{
		ttl:     ttl,
		entries: make(map[string]consentCacheEntry),
	}
}

func consentCacheKey(pluginID string, needsSharedDB bool) string {
	if needsSharedDB {
		return pluginID + "|shared"
	}
	return pluginID + "|iso"
}

func (c *ConsentDecisionCache) Get(pluginID string, needsSharedDB bool) (hit bool, err error) {
	if c == nil {
		return false, nil
	}
	c.mu.RLock()
	e, ok := c.entries[consentCacheKey(pluginID, needsSharedDB)]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		return false, nil
	}
	return true, e.err
}

func (c *ConsentDecisionCache) Set(pluginID string, needsSharedDB bool, err error) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries[consentCacheKey(pluginID, needsSharedDB)] = consentCacheEntry{
		err:       err,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
}

func (c *ConsentDecisionCache) Invalidate(pluginID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if pluginID == "" {
		clear(c.entries)
		return
	}
	delete(c.entries, consentCacheKey(pluginID, false))
	delete(c.entries, consentCacheKey(pluginID, true))
}

func (s *Server) clusterPluginV2ConsentInvalidateHandler(msg *model.ClusterMessage) {
	s.InvalidatePluginV2ConsentCache(msg.Props["plugin_id"], false)
}

// InvalidatePluginV2ConsentCache clears the local consent cache for pluginID (or all
// plugins if pluginID == "") and optionally broadcasts the invalidation to cluster peers.
func (s *Server) InvalidatePluginV2ConsentCache(pluginID string, broadcast bool) {
	if s == nil {
		return
	}
	s.pluginV2Mu.Lock()
	cache := s.pluginV2ConsentCache
	s.pluginV2Mu.Unlock()
	cache.Invalidate(pluginID)
	if broadcast && s.platform != nil && s.platform.Cluster() != nil {
		s.platform.Cluster().SendClusterMessage(&model.ClusterMessage{
			Event:    clusterEventPluginV2ConsentInvalidate,
			SendType: model.ClusterSendReliable,
			Props:    map[string]string{"plugin_id": pluginID},
		})
	}
}
