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
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

const clusterEventPluginV2ConsentInvalidate = model.ClusterEvent("plugin_v2_consent_invalidate")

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

func (s *Server) clusterPluginV2ConsentInvalidateHandler(msg *model.ClusterMessage) {
	s.InvalidatePluginV2ConsentCache(msg.Props["plugin_id"], false)
}

// InvalidatePluginV2ConsentCache makes this node read the approval of pluginID (or of all plugins
// if pluginID == "") from the database again and optionally tells the other nodes to do the same.
func (s *Server) InvalidatePluginV2ConsentCache(pluginID string, broadcast bool) {
	if s == nil {
		return
	}
	if consent := s.PluginV2ConsentEvaluator(); consent != nil {
		consent.InvalidateDecisions(pluginID)
	}
	if broadcast && s.platform != nil && s.platform.Cluster() != nil {
		s.platform.Cluster().SendClusterMessage(&model.ClusterMessage{
			Event:    clusterEventPluginV2ConsentInvalidate,
			SendType: model.ClusterSendReliable,
			Props:    map[string]string{"plugin_id": pluginID},
		})
	}
}
