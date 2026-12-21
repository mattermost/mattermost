// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

type PluginStatus struct {
	PluginID  string `json:"plugin_id"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
	State     int32  `json:"state,omitempty"`
	ClusterID string `json:"cluster_id,omitempty"`
	IsActive  bool   `json:"is_active,omitempty"`
}

type ChannelStats struct {
	ChannelID       string `json:"channel_id"`
	MemberCount     int64  `json:"member_count"`
	GuestCount      int64  `json:"guest_count"`
	PinnedPostCount int64  `json:"pinned_post_count"`
}

type GetUsersOptions struct {
	Page     int32  `json:"page,omitempty"`
	PerPage  int32  `json:"per_page,omitempty"`
	Active   bool   `json:"active,omitempty"`
	Inactive bool   `json:"inactive,omitempty"`
	Role     string `json:"role,omitempty"`
}

type GetUsersInChannelOptions struct {
	ChannelID string `json:"channel_id"`
	SortBy    string `json:"sort_by,omitempty"`
	Page      int32  `json:"page,omitempty"`
	PerPage   int32  `json:"per_page,omitempty"`
}

func (c *GatewayClient) GetPluginStatus(ctx context.Context, pluginID string) (*PluginStatus, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPluginStatus(ctx, &pb.GetPluginStatusRequest{PluginId: pluginID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &PluginStatus{
		PluginID:  resp.GetPluginId(),
		Name:      resp.GetName(),
		Version:   resp.GetVersion(),
		State:     resp.GetState(),
		ClusterID: resp.GetClusterId(),
		IsActive:  resp.GetIsActive(),
	}, nil
}

func (c *GatewayClient) DisablePlugin(ctx context.Context, pluginID string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.DisablePlugin(ctx, &pb.DisablePluginRequest{PluginId: pluginID})
	return mapGRPCError(err)
}

func (c *GatewayClient) HasPermissionTo(ctx context.Context, userID, permissionID string) (bool, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return false, err
	}
	resp, err := c.client.HasPermissionTo(ctx, &pb.HasPermissionToRequest{
		UserId:       userID,
		PermissionId: permissionID,
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetAllowed(), nil
}

func (c *GatewayClient) GetDiagnosticId(ctx context.Context) (string, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return "", err
	}
	resp, err := c.client.GetDiagnosticId(ctx, &pb.EmptyRequest{})
	if err != nil {
		return "", mapGRPCError(err)
	}
	return resp.GetDiagnosticId(), nil
}

func (c *GatewayClient) GetChannelStats(ctx context.Context, channelID string) (*ChannelStats, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetChannelStats(ctx, &pb.GetChannelStatsRequest{ChannelId: channelID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &ChannelStats{
		ChannelID:       resp.GetChannelId(),
		MemberCount:     resp.GetMemberCount(),
		GuestCount:      resp.GetGuestCount(),
		PinnedPostCount: resp.GetPinnedPostCount(),
	}, nil
}

func (c *GatewayClient) GetChannelByNameForTeamName(ctx context.Context, teamName, channelName string, includeDeleted bool) (*Channel, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetChannelByNameForTeamName(ctx, &pb.GetChannelByNameForTeamNameRequest{
		TeamName:       teamName,
		ChannelName:    channelName,
		IncludeDeleted: includeDeleted,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return channelFromProto(resp), nil
}

func (c *GatewayClient) GetChannelMembers(ctx context.Context, channelID string, page, perPage int32) ([]*ChannelMember, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetChannelMembers(ctx, &pb.GetChannelMembersRequest{
		ChannelId: channelID,
		Page:      page,
		PerPage:   perPage,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	out := make([]*ChannelMember, 0, len(resp.GetMembers()))
	for _, m := range resp.GetMembers() {
		out = append(out, &ChannelMember{
			ChannelID: m.GetChannelId(),
			UserID:    m.GetUserId(),
			Roles:     m.GetRoles(),
		})
	}
	return out, nil
}

func (c *GatewayClient) GetUsers(ctx context.Context, opts *GetUsersOptions) ([]*User, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	req := &pb.GetUsersRequest{}
	if opts != nil {
		req.Page = opts.Page
		req.PerPage = opts.PerPage
		req.Active = opts.Active
		req.Inactive = opts.Inactive
		req.Role = opts.Role
	}
	resp, err := c.client.GetUsers(ctx, req)
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetUsers(), userFromProto), nil
}

func (c *GatewayClient) GetUsersInChannel(ctx context.Context, opts *GetUsersInChannelOptions) ([]*User, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	req := &pb.GetUsersInChannelRequest{}
	if opts != nil {
		req.ChannelId = opts.ChannelID
		req.SortBy = opts.SortBy
		req.Page = opts.Page
		req.PerPage = opts.PerPage
	}
	resp, err := c.client.GetUsersInChannel(ctx, req)
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return convertSlice(resp.GetUsers(), userFromProto), nil
}

func (c *GatewayClient) DeleteEphemeralPost(ctx context.Context, userID, postID string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.DeleteEphemeralPost(ctx, &pb.DeleteEphemeralPostRequest{
		UserId: userID,
		PostId: postID,
	})
	return mapGRPCError(err)
}
