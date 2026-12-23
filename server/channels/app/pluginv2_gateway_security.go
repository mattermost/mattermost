// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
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

// requireActorOrOwnBot returns the user that a call may act as: a bot of the plugin, or the user of
// the actor token. An empty userID means the user of the token.
func (b *PluginV2GatewayBackend) requireActorOrOwnBot(ctx context.Context, pluginID, userID string) (string, error) {
	if userID != "" {
		own, err := b.ownsBot(ctx, pluginID, userID)
		if err != nil {
			return "", err
		}
		if own {
			return userID, nil
		}
	}
	claims, err := b.verifiedActorClaims(ctx, pluginID)
	if err != nil {
		return "", err
	}
	if claims == nil || claims.ActingUserID == "" {
		return "", fmt.Errorf("%w: user %q is not a bot of this plugin", contract.ErrActorTokenRequired, userID)
	}
	return b.enforceActorUserMatch(ctx, pluginID, userID)
}

// ownsBot asks the primary database, because a plugin can post as a bot right after creating it.
func (b *PluginV2GatewayBackend) ownsBot(ctx context.Context, pluginID, userID string) (bool, error) {
	var own bool
	err := b.app.Srv().Store().GetInternalMasterDB().QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM Bots WHERE UserId = $1 AND OwnerId = $2 AND DeleteAt = 0)", userID, pluginID).Scan(&own)
	if err != nil {
		return false, fmt.Errorf("pluginv2: look up the bots of the plugin: %w", err)
	}
	return own, nil
}

// checkPropertyGroupName keeps v2 plugins away from the attributes that access policies use.
func checkPropertyGroupName(name string) error {
	if name == model.AccessControlPropertyGroupName || name == model.DeprecatedCPAPropertyGroupName {
		return fmt.Errorf("%w: plugins cannot use the property group %q", contract.ErrScopeDenied, name)
	}
	return nil
}

// checkPropertyGroup applies checkPropertyGroupName to a group and to the real group of a field. The
// store does not filter on an empty group ID, and an upsert does not check the group of its field.
func (b *PluginV2GatewayBackend) checkPropertyGroup(groupID string, fieldIDs ...string) error {
	var groupIDs []string
	if groupID != "" {
		groupIDs = append(groupIDs, groupID)
	}
	rctx := RequestContextWithMaster(request.EmptyContext(b.app.Log()))
	for _, fieldID := range fieldIDs {
		if fieldID == "" {
			continue
		}
		field, err := b.app.Srv().Store().PropertyField().Get(rctx, "", fieldID)
		if err != nil {
			return err
		}
		groupIDs = append(groupIDs, field.GroupID)
	}
	if len(groupIDs) == 0 {
		return errors.New("pluginv2: group_id is required")
	}
	for _, id := range groupIDs {
		group, err := b.app.Srv().propertyService.GroupByID(id)
		if err != nil {
			return err
		}
		if err := checkPropertyGroupName(group.Name); err != nil {
			return err
		}
	}
	return nil
}
