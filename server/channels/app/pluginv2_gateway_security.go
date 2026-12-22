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

// InvalidatePluginV2ConsentCache makes this node read the approval of pluginID (or of all plugins
// if pluginID == "") from the database again.
func (s *Server) InvalidatePluginV2ConsentCache(pluginID string) {
	if consent := s.PluginV2ConsentEvaluator(); consent != nil {
		consent.InvalidateDecisions(pluginID)
	}
}
