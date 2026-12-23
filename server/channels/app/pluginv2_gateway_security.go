// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"database/sql"
	"errors"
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
