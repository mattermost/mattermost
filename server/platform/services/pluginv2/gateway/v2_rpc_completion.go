// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

type V2PluginStatusResponse struct {
	PluginID  string `json:"plugin_id"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
	State     int32  `json:"state,omitempty"`
	ClusterID string `json:"cluster_id,omitempty"`
	IsActive  bool   `json:"is_active,omitempty"`
}

type V2ChannelStatsResponse struct {
	ChannelID       string `json:"channel_id"`
	MemberCount     int64  `json:"member_count"`
	GuestCount      int64  `json:"guest_count"`
	PinnedPostCount int64  `json:"pinned_post_count"`
}

type V2GetChannelByNameForTeamNameRequest struct {
	TeamName       string `json:"team_name"`
	ChannelName    string `json:"channel_name"`
	IncludeDeleted bool   `json:"include_deleted,omitempty"`
}

type V2GetChannelMembersRequest struct {
	ChannelID string `json:"channel_id"`
	Page      int32  `json:"page,omitempty"`
	PerPage   int32  `json:"per_page,omitempty"`
}

type V2GetUsersRequest struct {
	Page     int32  `json:"page,omitempty"`
	PerPage  int32  `json:"per_page,omitempty"`
	Active   bool   `json:"active,omitempty"`
	Inactive bool   `json:"inactive,omitempty"`
	Role     string `json:"role,omitempty"`
}

type V2GetUsersInChannelRequest struct {
	ChannelID string `json:"channel_id"`
	SortBy    string `json:"sort_by,omitempty"`
	Page      int32  `json:"page,omitempty"`
	PerPage   int32  `json:"per_page,omitempty"`
}

// V2CompletionGatewayBackend is an optional interface implemented by Core backends for the
// plugin status, permission, diagnostic, channel, user, and ephemeral post RPCs.
type V2CompletionGatewayBackend interface {
	GetPluginStatus(ctx context.Context, callerPluginID, targetPluginID string) (*V2PluginStatusResponse, error)
	DisablePlugin(ctx context.Context, callerPluginID string) error
	HasPermissionTo(ctx context.Context, pluginID, userID, permissionID string) (bool, error)
	GetDiagnosticId(ctx context.Context, pluginID string) (string, error)
	GetChannelStats(ctx context.Context, pluginID, channelID string) (*V2ChannelStatsResponse, error)
	GetChannelByNameForTeamName(ctx context.Context, pluginID string, req *V2GetChannelByNameForTeamNameRequest) (*V2Channel, error)
	GetChannelMembers(ctx context.Context, pluginID string, req *V2GetChannelMembersRequest) ([]*V2ChannelMember, error)
	GetUsers(ctx context.Context, pluginID string, req *V2GetUsersRequest) ([]*V2User, error)
	GetUsersInChannel(ctx context.Context, pluginID string, req *V2GetUsersInChannelRequest) ([]*V2User, error)
	DeleteEphemeralPost(ctx context.Context, pluginID, userID, postID string) error
}

// v2UsersToProto drops nil entries.
func v2UsersToProto(users []*V2User) *pb.UsersListResponse {
	out := &pb.UsersListResponse{Users: make([]*pb.UserResponse, 0, len(users))}
	for _, u := range users {
		if u != nil {
			out.Users = append(out.Users, v2UserToProto(u))
		}
	}
	return out
}

func (g *coreGatewayGRPCServer) GetPluginStatus(ctx context.Context, req *pb.GetPluginStatusRequest) (*pb.PluginStatusResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetPluginStatus")
	if err != nil {
		return nil, err
	}
	caller := PluginIDFromContext(ctx)
	target := req.GetPluginId()
	if target == "" {
		target = caller
	}
	resp, err := comp.GetPluginStatus(ctx, caller, target)
	if err != nil {
		return nil, err
	}
	return &pb.PluginStatusResponse{
		PluginId:  resp.PluginID,
		Name:      resp.Name,
		Version:   resp.Version,
		State:     resp.State,
		ClusterId: resp.ClusterID,
		IsActive:  resp.IsActive,
	}, nil
}

func (g *coreGatewayGRPCServer) DisablePlugin(ctx context.Context, req *pb.DisablePluginRequest) (*pb.EmptyResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "DisablePlugin")
	if err != nil {
		return nil, err
	}
	caller := PluginIDFromContext(ctx)
	// plugins:write only lets a plugin disable itself.
	if req.GetPluginId() != "" && req.GetPluginId() != caller {
		return nil, status.Errorf(codes.PermissionDenied, "DisablePlugin may only disable the calling plugin %q, not %q", caller, req.GetPluginId())
	}
	if err := comp.DisablePlugin(ctx, caller); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) HasPermissionTo(ctx context.Context, req *pb.HasPermissionToRequest) (*pb.PermissionResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "HasPermissionTo")
	if err != nil {
		return nil, err
	}
	allowed, err := comp.HasPermissionTo(ctx, PluginIDFromContext(ctx), req.GetUserId(), req.GetPermissionId())
	if err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: allowed}, nil
}

func (g *coreGatewayGRPCServer) GetDiagnosticId(ctx context.Context, _ *pb.EmptyRequest) (*pb.DiagnosticIdResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetDiagnosticId")
	if err != nil {
		return nil, err
	}
	id, err := comp.GetDiagnosticId(ctx, PluginIDFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return &pb.DiagnosticIdResponse{DiagnosticId: id}, nil
}

func (g *coreGatewayGRPCServer) GetChannelStats(ctx context.Context, req *pb.GetChannelStatsRequest) (*pb.ChannelStatsResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetChannelStats")
	if err != nil {
		return nil, err
	}
	resp, err := comp.GetChannelStats(ctx, PluginIDFromContext(ctx), req.GetChannelId())
	if err != nil {
		return nil, err
	}
	return &pb.ChannelStatsResponse{
		ChannelId:       resp.ChannelID,
		MemberCount:     resp.MemberCount,
		GuestCount:      resp.GuestCount,
		PinnedPostCount: resp.PinnedPostCount,
	}, nil
}

func (g *coreGatewayGRPCServer) GetChannelByNameForTeamName(ctx context.Context, req *pb.GetChannelByNameForTeamNameRequest) (*pb.ChannelResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetChannelByNameForTeamName")
	if err != nil {
		return nil, err
	}
	ch, err := comp.GetChannelByNameForTeamName(ctx, PluginIDFromContext(ctx), &V2GetChannelByNameForTeamNameRequest{
		TeamName:       req.GetTeamName(),
		ChannelName:    req.GetChannelName(),
		IncludeDeleted: req.GetIncludeDeleted(),
	})
	if err != nil {
		return nil, err
	}
	return v2ChannelToProto(ch), nil
}

func (g *coreGatewayGRPCServer) GetChannelMembers(ctx context.Context, req *pb.GetChannelMembersRequest) (*pb.ChannelMembersListResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetChannelMembers")
	if err != nil {
		return nil, err
	}
	members, err := comp.GetChannelMembers(ctx, PluginIDFromContext(ctx), &V2GetChannelMembersRequest{
		ChannelID: req.GetChannelId(),
		Page:      req.GetPage(),
		PerPage:   req.GetPerPage(),
	})
	if err != nil {
		return nil, err
	}
	out := &pb.ChannelMembersListResponse{Members: make([]*pb.ChannelMemberResponse, 0, len(members))}
	for _, m := range members {
		if m != nil {
			out.Members = append(out.Members, &pb.ChannelMemberResponse{
				ChannelId: m.ChannelID,
				UserId:    m.UserID,
				Roles:     m.Roles,
			})
		}
	}
	return out, nil
}

func (g *coreGatewayGRPCServer) GetUsers(ctx context.Context, req *pb.GetUsersRequest) (*pb.UsersListResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetUsers")
	if err != nil {
		return nil, err
	}
	users, err := comp.GetUsers(ctx, PluginIDFromContext(ctx), &V2GetUsersRequest{
		Page:     req.GetPage(),
		PerPage:  req.GetPerPage(),
		Active:   req.GetActive(),
		Inactive: req.GetInactive(),
		Role:     req.GetRole(),
	})
	if err != nil {
		return nil, err
	}
	return v2UsersToProto(users), nil
}

func (g *coreGatewayGRPCServer) GetUsersInChannel(ctx context.Context, req *pb.GetUsersInChannelRequest) (*pb.UsersListResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "GetUsersInChannel")
	if err != nil {
		return nil, err
	}
	users, err := comp.GetUsersInChannel(ctx, PluginIDFromContext(ctx), &V2GetUsersInChannelRequest{
		ChannelID: req.GetChannelId(),
		SortBy:    req.GetSortBy(),
		Page:      req.GetPage(),
		PerPage:   req.GetPerPage(),
	})
	if err != nil {
		return nil, err
	}
	return v2UsersToProto(users), nil
}

func (g *coreGatewayGRPCServer) DeleteEphemeralPost(ctx context.Context, req *pb.DeleteEphemeralPostRequest) (*pb.EmptyResponse, error) {
	comp, err := optionalBackend[V2CompletionGatewayBackend](g, "DeleteEphemeralPost")
	if err != nil {
		return nil, err
	}
	if err := comp.DeleteEphemeralPost(ctx, PluginIDFromContext(ctx), req.GetUserId(), req.GetPostId()); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}
