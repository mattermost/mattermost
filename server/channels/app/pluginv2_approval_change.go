// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import "github.com/mattermost/mattermost/server/public/model"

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
	s.InvalidatePluginV2ConsentCache(pluginID)
}

func (s *Server) clusterPluginV2ApprovalChangedHandler(msg *model.ClusterMessage) {
	s.InvalidatePluginV2ConsentCache(msg.Props["plugin_id"])
}
