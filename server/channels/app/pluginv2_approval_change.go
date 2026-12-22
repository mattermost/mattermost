// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const clusterEventPluginV2ApprovalChanged = model.ClusterEvent("plugin_v2_approval_changed")

// pluginV2ApprovalChanged makes every node act on an approved or revoked version.
// An empty sha means all versions of the plugin.
func (s *Server) pluginV2ApprovalChanged(pluginID, sha, action string) {
	if s.platform != nil && s.platform.Cluster() != nil {
		s.platform.Cluster().SendClusterMessage(&model.ClusterMessage{
			Event:    clusterEventPluginV2ApprovalChanged,
			SendType: model.ClusterSendReliable,
			Props: map[string]string{
				"plugin_id":          pluginID,
				"permissions_sha256": sha,
				"action":             action,
			},
		})
	}
	if rt := s.Channels().GetPluginRuntime(); rt != nil && action == contract.ApprovalEventApproved {
		rt.V2().runners.allowAnotherSwitch(pluginID)
	}
	s.applyPluginV2ApprovalChange(pluginID, sha)
	s.Channels().syncPluginV2OperatorOnApprovalChange(pluginID)
}

func (s *Server) clusterPluginV2ApprovalChangedHandler(msg *model.ClusterMessage) {
	pluginID, sha := msg.Props["plugin_id"], msg.Props["permissions_sha256"]
	s.InvalidatePluginV2ConsentCache(pluginID)
	if s.Channels() == nil {
		return
	}
	// Starting a plugin can take a while, so don't hold up other cluster messages.
	s.Go(func() { s.applyPluginV2ApprovalChange(pluginID, sha) })
}

// applyPluginV2ApprovalChange starts, restarts or stops the plugin on this node. It reads the
// approval again instead of trusting the event, so events that arrive out of order end in the same state.
func (s *Server) applyPluginV2ApprovalChange(pluginID, sha string) {
	s.InvalidatePluginV2ConsentCache(pluginID)

	ch := s.Channels()
	if ch == nil {
		return
	}
	rt := ch.GetPluginRuntime()
	eval := s.PluginV2ConsentEvaluator()
	if rt == nil || eval == nil {
		return
	}

	s.pluginV2ApprovalChangeMu.Lock()
	defer s.pluginV2ApprovalChangeMu.Unlock()
	defer ch.notifyPluginStatusesChanged()

	ch.stopDisallowedV2Plugins(pluginID)
	if entry := ch.pluginV2RegistryEntry(pluginID); entry != nil && entry.Placement == registry.PlacementRemote {
		// This leaves a v1 plugin alone that still runs in Mode 1, where it needs no approval.
		ch.runnerChanged(entry.PluginID)
		return
	}

	bundle := rt.installedBundle(pluginID)
	if bundle == nil || !usesPluginV2Permissions(bundle.Manifest) {
		return
	}
	// Approving a waiting upgrade or revoking an older version must not touch the running one.
	permissions := ManifestPermissionsFromModel(bundle.Manifest)
	if sha != "" && !strings.EqualFold(sha, permissions.PermissionsSHA256()) {
		return
	}

	logger := s.Log().With(mlog.String("plugin_id", pluginID))
	if !eval.Preview(permissions).Allowed {
		if rt.V1().Deactivate(pluginID) {
			ch.revokeScopedSessionsForPlugins([]string{pluginID})
			if bundle.Manifest.HasClient() {
				message := model.NewWebSocketEvent(model.WebsocketEventPluginDisabled, "", "", "", nil, "")
				message.Add("manifest", bundle.Manifest.ClientManifest())
				s.platform.Publish(message)
			}
		}
		logger.Info("Stopped plugin because its permissions are not approved")
		return
	}

	if !ch.isPluginDesiredEnabled(bundle.Manifest) {
		return
	}
	rt.Deactivate(pluginID)
	manifest, _, err := rt.ActivateBundle(bundle)
	if err != nil {
		logger.Error("Failed to restart plugin after its permissions were approved", mlog.Err(err))
		return
	}
	if manifest != nil {
		if err := ch.notifyPluginEnabled(manifest); err != nil {
			logger.Warn("Failed to notify plugin enabled", mlog.Err(err))
		}
	}
}
