// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// postIDsOfPropertyValues returns the distinct posts the values are attached to.
func postIDsOfPropertyValues(values []*model.PropertyValue) []string {
	var ids []string
	for _, v := range values {
		if v != nil && v.TargetType == model.PropertyValueTargetTypePost && !slices.Contains(ids, v.TargetID) {
			ids = append(ids, v.TargetID)
		}
	}
	return ids
}

// notifyPostPropertyValuesChanged makes shared channel sync pick up post property values that
// changed. Sync follows a post's UpdateAt, which a value write doesn't move, so it moves the
// post's UpdateAt, leaving EditAt alone, and notifies the sync service. It does nothing unless the
// SharedChannelsPostPropertySync feature flag is on, the values are in the post_attributes group
// and the post's channel is shared. It is best effort: a failure is logged and never fails the write.
func (a *App) notifyPostPropertyValuesChanged(rctx request.CTX, groupID string, postIDs ...string) {
	if len(postIDs) == 0 || !a.Config().FeatureFlags.SharedChannelsPostPropertySync {
		return
	}

	group, appErr := a.GetPropertyGroup(rctx, model.PostAttributesPropertyGroupName)
	if appErr != nil || group.ID != groupID {
		if appErr != nil && appErr.StatusCode != http.StatusNotFound {
			rctx.Logger().Warn("Failed to look up post attributes group for shared channel sync", mlog.Err(appErr))
		}
		return
	}

	notified := make(map[string]bool, len(postIDs))
	for _, postID := range postIDs {
		channelID, ok := a.touchSharedChannelPost(rctx, postID)
		if !ok || notified[channelID] {
			continue
		}
		notified[channelID] = true

		if syncService := a.Srv().GetSharedChannelSyncService(); syncService != nil {
			syncService.NotifyChannelChanged(channelID)
		}
	}
}

// touchSharedChannelPost moves UpdateAt of a post in a shared channel, and returns the channel.
func (a *App) touchSharedChannelPost(rctx request.CTX, postID string) (channelID string, touched bool) {
	post, err := a.Srv().Store().Post().GetSingle(rctx, postID, false)
	if err != nil {
		rctx.Logger().Warn("Failed to load post for shared channel property value sync", mlog.String("post_id", postID), mlog.Err(err))
		return "", false
	}

	channel, err := a.Srv().Store().Channel().Get(post.ChannelId, true)
	if err != nil {
		rctx.Logger().Warn("Failed to load channel for shared channel property value sync", mlog.String("post_id", postID), mlog.String("channel_id", post.ChannelId), mlog.Err(err))
		return "", false
	}
	if !channel.IsShared() {
		return "", false
	}

	if err := a.Srv().Store().Post().TouchUpdateAt(post.Id, model.GetMillis()); err != nil {
		rctx.Logger().Warn("Failed to touch post for shared channel property value sync", mlog.String("post_id", postID), mlog.Err(err))
		return "", false
	}
	a.invalidateCacheForChannelPosts(channel.Id)
	return channel.Id, true
}
