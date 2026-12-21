// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

var _ gateway.V2CompletionGatewayBackend = (*PluginV2GatewayBackend)(nil)

func (b *PluginV2GatewayBackend) GetPluginStatus(_ context.Context, callerPluginID, targetPluginID string) (*gateway.V2PluginStatusResponse, error) {
	if targetPluginID == "" {
		targetPluginID = callerPluginID
	}
	st, appErr := b.apiFor(callerPluginID).GetPluginStatus(targetPluginID)
	if appErr != nil {
		return nil, appErr
	}
	if st == nil {
		return &gateway.V2PluginStatusResponse{PluginID: targetPluginID}, nil
	}
	return &gateway.V2PluginStatusResponse{
		PluginID:  st.PluginId,
		Name:      st.Name,
		Version:   st.Version,
		State:     int32(st.State),
		ClusterID: st.ClusterId,
		IsActive:  st.State == model.PluginStateRunning,
	}, nil
}

func (b *PluginV2GatewayBackend) DisablePlugin(_ context.Context, callerPluginID string) error {
	if callerPluginID == "" {
		return errors.New("pluginv2: caller plugin ID required")
	}
	if appErr := b.app.DisablePlugin(callerPluginID); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) HasPermissionTo(_ context.Context, pluginID, userID, permissionID string) (bool, error) {
	return b.apiFor(pluginID).HasPermissionTo(userID, &model.Permission{Id: permissionID}), nil
}

func (b *PluginV2GatewayBackend) GetDiagnosticId(_ context.Context, pluginID string) (string, error) {
	return b.apiFor(pluginID).GetDiagnosticId(), nil
}

func (b *PluginV2GatewayBackend) GetChannelStats(_ context.Context, pluginID, channelID string) (*gateway.V2ChannelStatsResponse, error) {
	stats, appErr := b.apiFor(pluginID).GetChannelStats(channelID)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2ChannelStatsResponse{
		ChannelID:       stats.ChannelId,
		MemberCount:     stats.MemberCount,
		GuestCount:      stats.GuestCount,
		PinnedPostCount: stats.PinnedPostCount,
	}, nil
}

func (b *PluginV2GatewayBackend) GetChannelByNameForTeamName(_ context.Context, pluginID string, req *gateway.V2GetChannelByNameForTeamNameRequest) (*gateway.V2Channel, error) {
	ch, appErr := b.apiFor(pluginID).GetChannelByNameForTeamName(req.TeamName, req.ChannelName, req.IncludeDeleted)
	if appErr != nil {
		return nil, appErr
	}
	return modelChannelToV2(ch), nil
}

func (b *PluginV2GatewayBackend) GetChannelMembers(_ context.Context, pluginID string, req *gateway.V2GetChannelMembersRequest) ([]*gateway.V2ChannelMember, error) {
	perPage := int(req.PerPage)
	if perPage <= 0 {
		perPage = 60
	}
	members, appErr := b.apiFor(pluginID).GetChannelMembers(req.ChannelID, int(req.Page), perPage)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2ChannelMember, 0, len(members))
	for i := range members {
		m := members[i]
		out = append(out, &gateway.V2ChannelMember{
			ChannelID: m.ChannelId,
			UserID:    m.UserId,
			Roles:     m.Roles,
		})
	}
	return out, nil
}

func (b *PluginV2GatewayBackend) GetUsers(_ context.Context, pluginID string, req *gateway.V2GetUsersRequest) ([]*gateway.V2User, error) {
	perPage := int(req.PerPage)
	if perPage <= 0 {
		perPage = 60
	}
	users, appErr := b.apiFor(pluginID).GetUsers(&model.UserGetOptions{
		Page:     int(req.Page),
		PerPage:  perPage,
		Active:   req.Active,
		Inactive: req.Inactive,
		Role:     req.Role,
	})
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2User, 0, len(users))
	for _, u := range users {
		out = append(out, modelUserToV2(u))
	}
	return out, nil
}

func (b *PluginV2GatewayBackend) GetUsersInChannel(_ context.Context, pluginID string, req *gateway.V2GetUsersInChannelRequest) ([]*gateway.V2User, error) {
	perPage := int(req.PerPage)
	if perPage <= 0 {
		perPage = 60
	}
	users, appErr := b.apiFor(pluginID).GetUsersInChannel(req.ChannelID, req.SortBy, int(req.Page), perPage)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2User, 0, len(users))
	for _, u := range users {
		out = append(out, modelUserToV2(u))
	}
	return out, nil
}

func (b *PluginV2GatewayBackend) DeleteEphemeralPost(_ context.Context, pluginID, userID, postID string) error {
	b.apiFor(pluginID).DeleteEphemeralPost(userID, postID)
	return nil
}
