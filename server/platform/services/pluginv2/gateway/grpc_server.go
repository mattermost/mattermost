// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

const fileStreamChunkSize = 64 * 1024

type coreGatewayGRPCServer struct {
	pb.UnimplementedCoreGatewayServiceServer
	backend V2CoreBackend
}

func newCoreGatewayGRPCServer(backend V2CoreBackend) *coreGatewayGRPCServer {
	return &coreGatewayGRPCServer{backend: backend}
}

func (g *coreGatewayGRPCServer) requireBackend() (V2CoreBackend, error) {
	if g.backend == nil {
		return nil, status.Error(codes.Unimplemented, "v2 gateway backend not configured")
	}
	return g.backend, nil
}

// Protobuf conversion helpers.

func v2PostToProto(p *V2Post) *pb.PostResponse {
	if p == nil {
		return &pb.PostResponse{}
	}
	return &pb.PostResponse{
		Id:        p.ID,
		ChannelId: p.ChannelID,
		UserId:    p.UserID,
		Message:   p.Message,
		Props:     p.Props,
		Type:      p.Type,
		RootId:    p.RootID,
		FileIds:   p.FileIDs,
		CreateAt:  p.CreateAt,
		UpdateAt:  p.UpdateAt,
		DeleteAt:  p.DeleteAt,
		PropsJson: p.PropsJSON,
	}
}

func v2PostsListToProto(resp *V2PostsListResponse) *pb.PostsListResponse {
	if resp == nil {
		return &pb.PostsListResponse{}
	}
	out := make([]*pb.PostResponse, 0, len(resp.Posts))
	for _, p := range resp.Posts {
		out = append(out, v2PostToProto(p))
	}
	return &pb.PostsListResponse{Posts: out}
}

func v2UserToProto(u *V2User) *pb.UserResponse {
	if u == nil {
		return &pb.UserResponse{}
	}
	return &pb.UserResponse{
		Id:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Nickname:  u.Nickname,
		Roles:     u.Roles,
		IsBot:     u.IsBot,
		DeleteAt:  u.DeleteAt,
		Props:     u.Props,
		Locale:    u.Locale,
	}
}

func v2UserFromProto(u *pb.UserResponse) *V2User {
	if u == nil {
		return nil
	}
	return &V2User{
		ID:        u.GetId(),
		Username:  u.GetUsername(),
		Email:     u.GetEmail(),
		FirstName: u.GetFirstName(),
		LastName:  u.GetLastName(),
		Nickname:  u.GetNickname(),
		Roles:     u.GetRoles(),
		IsBot:     u.GetIsBot(),
		DeleteAt:  u.GetDeleteAt(),
		Props:     u.GetProps(),
		Locale:    u.GetLocale(),
	}
}

func v2ChannelToProto(ch *V2Channel) *pb.ChannelResponse {
	if ch == nil {
		return &pb.ChannelResponse{}
	}
	return &pb.ChannelResponse{
		Id:          ch.ID,
		TeamId:      ch.TeamID,
		Type:        ch.Type,
		Name:        ch.Name,
		DisplayName: ch.DisplayName,
		Header:      ch.Header,
		Purpose:     ch.Purpose,
		DeleteAt:    ch.DeleteAt,
	}
}

func v2TeamToProto(tm *V2Team) *pb.TeamResponse {
	if tm == nil {
		return &pb.TeamResponse{}
	}
	return &pb.TeamResponse{
		Id:          tm.ID,
		Name:        tm.Name,
		DisplayName: tm.DisplayName,
		Type:        tm.Type,
		DeleteAt:    tm.DeleteAt,
	}
}

func v2FileInfoToProto(fi *V2FileInfo) *pb.FileInfoResponse {
	if fi == nil {
		return &pb.FileInfoResponse{}
	}
	return &pb.FileInfoResponse{
		Id:        fi.ID,
		UserId:    fi.UserID,
		PostId:    fi.PostID,
		ChannelId: fi.ChannelID,
		Name:      fi.Name,
		Extension: fi.Extension,
		Size:      fi.Size,
		MimeType:  fi.MimeType,
		CreateAt:  fi.CreateAt,
	}
}

func v2ReactionToProto(r *V2Reaction) *pb.ReactionResponse {
	if r == nil {
		return &pb.ReactionResponse{}
	}
	return &pb.ReactionResponse{
		UserId:    r.UserID,
		PostId:    r.PostID,
		EmojiName: r.EmojiName,
		CreateAt:  r.CreateAt,
	}
}

func v2PropertyFieldToProto(f *V2PropertyField) *pb.PropertyFieldResponse {
	if f == nil {
		return &pb.PropertyFieldResponse{}
	}
	return &pb.PropertyFieldResponse{
		Id:         f.ID,
		GroupId:    f.GroupID,
		Name:       f.Name,
		Type:       f.Type,
		AttrsJson:  f.AttrsJSON,
		TargetId:   f.TargetID,
		TargetType: f.TargetType,
		ObjectType: f.ObjectType,
		CreateAt:   f.CreateAt,
		UpdateAt:   f.UpdateAt,
		DeleteAt:   f.DeleteAt,
	}
}

func v2PropertyFieldFromProto(f *pb.PropertyFieldResponse) *V2PropertyField {
	if f == nil {
		return &V2PropertyField{}
	}
	return &V2PropertyField{
		ID:         f.GetId(),
		GroupID:    f.GetGroupId(),
		Name:       f.GetName(),
		Type:       f.GetType(),
		AttrsJSON:  f.GetAttrsJson(),
		TargetID:   f.GetTargetId(),
		TargetType: f.GetTargetType(),
		ObjectType: f.GetObjectType(),
		CreateAt:   f.GetCreateAt(),
		UpdateAt:   f.GetUpdateAt(),
		DeleteAt:   f.GetDeleteAt(),
	}
}

func v2PropertyValueToProto(v *V2PropertyValue) *pb.PropertyValueResponse {
	if v == nil {
		return &pb.PropertyValueResponse{}
	}
	return &pb.PropertyValueResponse{
		Id:         v.ID,
		TargetId:   v.TargetID,
		TargetType: v.TargetType,
		GroupId:    v.GroupID,
		FieldId:    v.FieldID,
		ValueJson:  v.ValueJSON,
		CreateAt:   v.CreateAt,
		UpdateAt:   v.UpdateAt,
		DeleteAt:   v.DeleteAt,
	}
}

func v2PropertyValueFromProto(v *pb.PropertyValueResponse) *V2PropertyValue {
	if v == nil {
		return &V2PropertyValue{}
	}
	return &V2PropertyValue{
		ID:         v.GetId(),
		TargetID:   v.GetTargetId(),
		TargetType: v.GetTargetType(),
		GroupID:    v.GetGroupId(),
		FieldID:    v.GetFieldId(),
		ValueJSON:  v.GetValueJson(),
		CreateAt:   v.GetCreateAt(),
		UpdateAt:   v.GetUpdateAt(),
		DeleteAt:   v.GetDeleteAt(),
	}
}

// ============================================================================
// CoreGatewayService RPC Implementations (all 74 RPCs)
// ============================================================================

func (g *coreGatewayGRPCServer) RegisterReplica(ctx context.Context, req *pb.RegisterReplicaRequest) (*pb.RegisterReplicaResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: RegisterReplica", ErrUnknownV2RPC)
	}
	resp, err := ext.RegisterReplica(ctx, PluginIDFromContext(ctx), &V2RegisterReplicaRequest{
		PluginID:          req.GetPluginId(),
		Version:           req.GetVersion(),
		PermissionsSHA256: req.GetPermissionsSha256(),
		IsolationLevel:    req.GetIsolationLevel(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.RegisterReplicaResponse{
		Accepted:       resp.Accepted,
		IsolationLevel: resp.IsolationLevel,
		RejectReason:   resp.RejectReason,
	}, nil
}

func (g *coreGatewayGRPCServer) GetOwnPluginConfig(ctx context.Context, req *pb.GetOwnPluginConfigRequest) (*pb.GetOwnPluginConfigResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetOwnPluginConfig(ctx, PluginIDFromContext(ctx), &V2GetOwnPluginConfigRequest{PluginID: req.GetPluginId()})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(resp.Config)
	if err != nil {
		return nil, err
	}
	return &pb.GetOwnPluginConfigResponse{ConfigJson: raw}, nil
}

func (g *coreGatewayGRPCServer) SavePluginConfig(ctx context.Context, req *pb.SavePluginConfigRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: SavePluginConfig", ErrUnknownV2RPC)
	}
	var cfg map[string]any
	if len(req.GetConfigJson()) > 0 {
		if err := json.Unmarshal(req.GetConfigJson(), &cfg); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "decode config_json: %v", err)
		}
	}
	if err := ext.SavePluginConfig(ctx, PluginIDFromContext(ctx), &V2SavePluginConfigRequest{Config: cfg}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) GetConfig(ctx context.Context, _ *pb.EmptyRequest) (*pb.SiteConfigResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetConfig(ctx, PluginIDFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return &pb.SiteConfigResponse{
		SiteUrl:               resp.SiteURL,
		MaxFileSize:           resp.MaxFileSize,
		EnableFileAttachments: resp.EnableFileAttachments,
		ChimeraOauthProxyUrl:  resp.ChimeraOAuthProxyURL,
	}, nil
}

func (g *coreGatewayGRPCServer) GetLicense(ctx context.Context, _ *pb.EmptyRequest) (*pb.LicenseResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: GetLicense", ErrUnknownV2RPC)
	}
	resp, err := ext.GetLicense(ctx, PluginIDFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return &pb.LicenseResponse{
		Id:           resp.ID,
		SkuShortName: resp.SkuShortName,
		FeaturesJson: resp.FeaturesJSON,
		Licensed:     resp.Licensed,
	}, nil
}

func (g *coreGatewayGRPCServer) GetServerVersion(ctx context.Context, _ *pb.EmptyRequest) (*pb.ServerVersionResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: GetServerVersion", ErrUnknownV2RPC)
	}
	resp, err := ext.GetServerVersion(ctx, PluginIDFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return &pb.ServerVersionResponse{Version: resp.Version}, nil
}

func (g *coreGatewayGRPCServer) GetPost(ctx context.Context, req *pb.GetPostRequest) (*pb.PostResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetPost(ctx, PluginIDFromContext(ctx), &V2GetPostRequest{PostID: req.GetPostId()})
	if err != nil {
		return nil, err
	}
	return v2PostToProto(resp), nil
}

func (g *coreGatewayGRPCServer) CreatePost(ctx context.Context, req *pb.CreatePostRequest) (*pb.PostResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.CreatePost(ctx, PluginIDFromContext(ctx), &V2CreatePostRequest{
		ChannelID: req.GetChannelId(),
		UserID:    req.GetUserId(),
		Message:   req.GetMessage(),
		Type:      req.GetType(),
		RootID:    req.GetRootId(),
		FileIDs:   req.GetFileIds(),
		Props:     req.GetProps(),
		PropsJSON: req.GetPropsJson(),
		CreateAt:  req.GetCreateAt(),
	})
	if err != nil {
		return nil, err
	}
	return v2PostToProto(resp), nil
}

func (g *coreGatewayGRPCServer) UpdatePost(ctx context.Context, req *pb.UpdatePostRequest) (*pb.PostResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.UpdatePost(ctx, PluginIDFromContext(ctx), &V2UpdatePostRequest{
		ID:        req.GetId(),
		ChannelID: req.GetChannelId(),
		UserID:    req.GetUserId(),
		Message:   req.GetMessage(),
		Type:      req.GetType(),
		RootID:    req.GetRootId(),
		FileIDs:   req.GetFileIds(),
		Props:     req.GetProps(),
		PropsJSON: req.GetPropsJson(),
	})
	if err != nil {
		return nil, err
	}
	return v2PostToProto(resp), nil
}

func (g *coreGatewayGRPCServer) DeletePost(ctx context.Context, req *pb.DeletePostRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	if err := b.DeletePost(ctx, PluginIDFromContext(ctx), &V2DeletePostRequest{PostID: req.GetPostId()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) GetPostsSince(ctx context.Context, req *pb.GetPostsSinceRequest) (*pb.PostsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetPostsSince(ctx, PluginIDFromContext(ctx), &V2GetPostsSinceRequest{
		ChannelID: req.GetChannelId(),
		SinceMS:   req.GetSinceMs(),
	})
	if err != nil {
		return nil, err
	}
	return v2PostsListToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetPostThread(ctx context.Context, req *pb.GetPostThreadRequest) (*pb.PostsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PostAndFileExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: GetPostThread", ErrUnknownV2RPC)
	}
	resp, err := ext.GetPostThread(ctx, PluginIDFromContext(ctx), &V2GetPostThreadRequest{PostID: req.GetPostId()})
	if err != nil {
		return nil, err
	}
	return v2PostsListToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetPostsForChannel(ctx context.Context, req *pb.GetPostsForChannelRequest) (*pb.PostsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PostAndFileExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: GetPostsForChannel", ErrUnknownV2RPC)
	}
	resp, err := ext.GetPostsForChannel(ctx, PluginIDFromContext(ctx), &V2GetPostsForChannelRequest{
		ChannelID: req.GetChannelId(),
		Page:      int(req.GetPage()),
		PerPage:   int(req.GetPerPage()),
	})
	if err != nil {
		return nil, err
	}
	return v2PostsListToProto(resp), nil
}

func (g *coreGatewayGRPCServer) SendEphemeralPost(ctx context.Context, req *pb.SendEphemeralPostRequest) (*pb.PostResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.SendEphemeralPost(ctx, PluginIDFromContext(ctx), &V2SendEphemeralPostRequest{
		UserID:    req.GetUserId(),
		ChannelID: req.GetChannelId(),
		Message:   req.GetMessage(),
		Type:      req.GetType(),
		RootID:    req.GetRootId(),
		Props:     req.GetProps(),
		PropsJSON: req.GetPropsJson(),
	})
	if err != nil {
		return nil, err
	}
	return v2PostToProto(resp), nil
}

func (g *coreGatewayGRPCServer) PostsQueryByProp(ctx context.Context, req *pb.PostsQueryByPropRequest) (*pb.PostsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: PostsQueryByProp", ErrUnknownV2RPC)
	}
	resp, err := ext.PostsQueryByProp(ctx, PluginIDFromContext(ctx), &V2PostsQueryByPropRequest{
		ChannelID: req.GetChannelId(),
		Key:       req.GetKey(),
		Value:     req.GetValue(),
	})
	if err != nil {
		return nil, err
	}
	return v2PostsListToProto(resp), nil
}

func (g *coreGatewayGRPCServer) PublishWebSocketEvent(ctx context.Context, req *pb.PublishWebSocketEventRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	if err := b.PublishWebSocketEvent(ctx, PluginIDFromContext(ctx), &V2PublishWebSocketEventRequest{
		Event:       req.GetEvent(),
		PayloadJSON: req.GetPayloadJson(),
		UserID:      req.GetUserId(),
		ChannelID:   req.GetChannelId(),
		TeamID:      req.GetTeamId(),
		OmitUsers:   req.GetOmitUsers(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) GetUser(ctx context.Context, req *pb.GetUserRequest) (*pb.UserResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetUser(ctx, PluginIDFromContext(ctx), &V2GetUserRequest{UserID: req.GetUserId()})
	if err != nil {
		return nil, err
	}
	return v2UserToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetUserByUsername(ctx context.Context, req *pb.GetUserByUsernameRequest) (*pb.UserResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: GetUserByUsername", ErrUnknownV2RPC)
	}
	resp, err := ext.GetUserByUsername(ctx, PluginIDFromContext(ctx), &V2GetUserByUsernameRequest{Username: req.GetUsername()})
	if err != nil {
		return nil, err
	}
	return v2UserToProto(resp), nil
}

func (g *coreGatewayGRPCServer) UpdateUser(ctx context.Context, req *pb.UpdateUserRequest) (*pb.UserResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: UpdateUser", ErrUnknownV2RPC)
	}
	resp, err := ext.UpdateUser(ctx, PluginIDFromContext(ctx), &V2UpdateUserRequest{User: v2UserFromProto(req.GetUser())})
	if err != nil {
		return nil, err
	}
	return v2UserToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetChannel(ctx context.Context, req *pb.GetChannelRequest) (*pb.ChannelResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetChannel(ctx, PluginIDFromContext(ctx), &V2GetChannelRequest{ChannelID: req.GetChannelId()})
	if err != nil {
		return nil, err
	}
	return v2ChannelToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetChannelMember(ctx context.Context, req *pb.GetChannelMemberRequest) (*pb.ChannelMemberResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetChannelMember(ctx, PluginIDFromContext(ctx), &V2GetChannelMemberRequest{
		ChannelID: req.GetChannelId(),
		UserID:    req.GetUserId(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.ChannelMemberResponse{
		ChannelId:   resp.ChannelID,
		UserId:      resp.UserID,
		Roles:       resp.Roles,
		SchemeUser:  resp.SchemeUser,
		SchemeAdmin: resp.SchemeAdmin,
		SchemeGuest: resp.SchemeGuest,
	}, nil
}

func (g *coreGatewayGRPCServer) GetDirectChannel(ctx context.Context, req *pb.GetDirectChannelRequest) (*pb.ChannelResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetDirectChannel(ctx, PluginIDFromContext(ctx), &V2GetDirectChannelRequest{
		UserID1: req.GetUserId_1(),
		UserID2: req.GetUserId_2(),
	})
	if err != nil {
		return nil, err
	}
	return v2ChannelToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetChannelsForTeamForUser(ctx context.Context, req *pb.GetChannelsForTeamForUserRequest) (*pb.ChannelsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetChannelsForTeamForUser(ctx, PluginIDFromContext(ctx), &V2GetChannelsForTeamForUserRequest{
		TeamID:         req.GetTeamId(),
		UserID:         req.GetUserId(),
		IncludeDeleted: req.GetIncludeDeleted(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*pb.ChannelResponse, 0, len(resp.Channels))
	for _, ch := range resp.Channels {
		out = append(out, v2ChannelToProto(ch))
	}
	return &pb.ChannelsListResponse{Channels: out}, nil
}

func (g *coreGatewayGRPCServer) GetTeam(ctx context.Context, req *pb.GetTeamRequest) (*pb.TeamResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetTeam(ctx, PluginIDFromContext(ctx), &V2GetTeamRequest{TeamID: req.GetTeamId()})
	if err != nil {
		return nil, err
	}
	return v2TeamToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetTeamsForUser(ctx context.Context, req *pb.GetTeamsForUserRequest) (*pb.TeamsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetTeamsForUser(ctx, PluginIDFromContext(ctx), &V2GetTeamsForUserRequest{UserID: req.GetUserId()})
	if err != nil {
		return nil, err
	}
	out := make([]*pb.TeamResponse, 0, len(resp.Teams))
	for _, tm := range resp.Teams {
		out = append(out, v2TeamToProto(tm))
	}
	return &pb.TeamsListResponse{Teams: out}, nil
}

func (g *coreGatewayGRPCServer) HasPermissionToChannel(ctx context.Context, req *pb.HasPermissionToChannelRequest) (*pb.PermissionResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.HasPermissionToChannel(ctx, PluginIDFromContext(ctx), &V2HasPermissionToChannelRequest{
		UserID:     req.GetUserId(),
		ChannelID:  req.GetChannelId(),
		Permission: req.GetPermission(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: resp.Allowed}, nil
}

func (g *coreGatewayGRPCServer) HasPermissionToTeam(ctx context.Context, req *pb.HasPermissionToTeamRequest) (*pb.PermissionResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.HasPermissionToTeam(ctx, PluginIDFromContext(ctx), &V2HasPermissionToTeamRequest{
		UserID:     req.GetUserId(),
		TeamID:     req.GetTeamId(),
		Permission: req.GetPermission(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: resp.Allowed}, nil
}

func (g *coreGatewayGRPCServer) HasPermissionToFileAction(ctx context.Context, req *pb.HasPermissionToFileActionRequest) (*pb.PermissionResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: HasPermissionToFileAction", ErrUnknownV2RPC)
	}
	resp, err := ext.HasPermissionToFileAction(ctx, PluginIDFromContext(ctx), &V2HasPermissionToFileActionRequest{
		SessionID: req.GetSessionId(),
		FileID:    req.GetFileId(),
		Action:    req.GetAction(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: resp.Allowed}, nil
}

func (g *coreGatewayGRPCServer) HasPermissionToChannelAction(ctx context.Context, req *pb.HasPermissionToChannelActionRequest) (*pb.PermissionResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: HasPermissionToChannelAction", ErrUnknownV2RPC)
	}
	resp, err := ext.HasPermissionToChannelAction(ctx, PluginIDFromContext(ctx), &V2HasPermissionToChannelActionRequest{
		SessionID: req.GetSessionId(),
		ChannelID: req.GetChannelId(),
		Action:    req.GetAction(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.PermissionResponse{Allowed: resp.Allowed}, nil
}

func (g *coreGatewayGRPCServer) EnsureBotUser(ctx context.Context, req *pb.EnsureBotUserRequest) (*pb.EnsureBotUserResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.EnsureBotUser(ctx, PluginIDFromContext(ctx), &V2EnsureBotUserRequest{
		Username:    req.GetUsername(),
		DisplayName: req.GetDisplayName(),
		Description: req.GetDescription(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.EnsureBotUserResponse{BotUserId: resp.BotUserID}, nil
}

func (g *coreGatewayGRPCServer) SetProfileImage(ctx context.Context, req *pb.SetProfileImageRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	if err := b.SetProfileImage(ctx, PluginIDFromContext(ctx), &V2SetProfileImageRequest{
		UserID:    req.GetUserId(),
		ImageData: req.GetImageData(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) OpenInteractiveDialog(ctx context.Context, req *pb.OpenInteractiveDialogRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: OpenInteractiveDialog", ErrUnknownV2RPC)
	}
	if err := ext.OpenInteractiveDialog(ctx, PluginIDFromContext(ctx), &V2OpenInteractiveDialogRequest{DialogJSON: req.GetDialogJson()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) LogAuditRec(ctx context.Context, req *pb.LogAuditRecRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: LogAuditRec", ErrUnknownV2RPC)
	}
	if err := ext.LogAuditRec(ctx, PluginIDFromContext(ctx), &V2LogAuditRecRequest{RecordJSON: req.GetRecordJson()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) RegisterChannelGuard(ctx context.Context, req *pb.ChannelGuardRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: RegisterChannelGuard", ErrUnknownV2RPC)
	}
	if err := ext.RegisterChannelGuard(ctx, PluginIDFromContext(ctx), &V2ChannelGuardRequest{ChannelIDs: req.GetChannelIds()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) UnregisterChannelGuard(ctx context.Context, req *pb.ChannelGuardRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: UnregisterChannelGuard", ErrUnknownV2RPC)
	}
	if err := ext.UnregisterChannelGuard(ctx, PluginIDFromContext(ctx), &V2ChannelGuardRequest{ChannelIDs: req.GetChannelIds()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) BroadcastReplicaEvent(ctx context.Context, req *pb.ReplicaEvent) (*pb.ReplicaEventAck, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: BroadcastReplicaEvent", ErrUnknownV2RPC)
	}
	if err := ext.BroadcastReplicaEvent(ctx, PluginIDFromContext(ctx), &V2ReplicaEvent{Topic: req.GetTopic(), Payload: req.GetPayload()}); err != nil {
		return nil, err
	}
	return &pb.ReplicaEventAck{}, nil
}

func (g *coreGatewayGRPCServer) GetFileInfo(ctx context.Context, req *pb.GetFileInfoRequest) (*pb.FileInfoResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetFileInfo(ctx, PluginIDFromContext(ctx), &V2GetFileInfoRequest{FileID: req.GetFileId()})
	if err != nil {
		return nil, err
	}
	return v2FileInfoToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetFile(ctx context.Context, req *pb.GetFileRequest) (*pb.GetFileResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2PostAndFileExtBackend)
	if !ok {
		return nil, fmt.Errorf("%w: GetFile", ErrUnknownV2RPC)
	}
	resp, err := ext.GetFile(ctx, PluginIDFromContext(ctx), &V2GetFileRequest{FileID: req.GetFileId(), UserID: req.GetUserId()})
	if err != nil {
		return nil, err
	}
	return &pb.GetFileResponse{Data: resp.Data}, nil
}

func (g *coreGatewayGRPCServer) UploadFile(ctx context.Context, req *pb.UploadFileRequest) (*pb.FileInfoResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.UploadFile(ctx, PluginIDFromContext(ctx), &V2UploadFileRequest{
		ChannelID: req.GetChannelId(),
		Filename:  req.GetFilename(),
		Data:      req.GetData(),
	})
	if err != nil {
		return nil, err
	}
	return v2FileInfoToProto(resp), nil
}

func (g *coreGatewayGRPCServer) GetReactions(ctx context.Context, req *pb.GetReactionsRequest) (*pb.ReactionsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.GetReactions(ctx, PluginIDFromContext(ctx), &V2GetReactionsRequest{PostID: req.GetPostId()})
	if err != nil {
		return nil, err
	}
	out := make([]*pb.ReactionResponse, 0, len(resp.Reactions))
	for _, r := range resp.Reactions {
		out = append(out, v2ReactionToProto(r))
	}
	return &pb.ReactionsListResponse{Reactions: out}, nil
}

func (g *coreGatewayGRPCServer) AddReaction(ctx context.Context, req *pb.AddReactionRequest) (*pb.ReactionResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	resp, err := b.AddReaction(ctx, PluginIDFromContext(ctx), &V2Reaction{
		UserID:    req.GetUserId(),
		PostID:    req.GetPostId(),
		EmojiName: req.GetEmojiName(),
	})
	if err != nil {
		return nil, err
	}
	return v2ReactionToProto(resp), nil
}

func (g *coreGatewayGRPCServer) ChannelsGetAdmins(ctx context.Context, req *pb.ChannelsGetAdminsRequest) (*pb.UserIDsResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: ChannelsGetAdmins", ErrUnknownV2RPC)
	}
	resp, err := ext.ChannelsGetAdmins(ctx, PluginIDFromContext(ctx), &V2ChannelsGetAdminsRequest{
		ChannelID: req.GetChannelId(),
		Limit:     req.GetLimit(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.UserIDsResponse{UserIds: resp.UserIDs}, nil
}

func (g *coreGatewayGRPCServer) ChannelsGetSchemeRoles(ctx context.Context, req *pb.ChannelsGetSchemeRolesRequest) (*pb.SchemeRolesResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: ChannelsGetSchemeRoles", ErrUnknownV2RPC)
	}
	resp, err := ext.ChannelsGetSchemeRoles(ctx, PluginIDFromContext(ctx), &V2ChannelsGetSchemeRolesRequest{
		ChannelID: req.GetChannelId(),
		TeamID:    req.GetTeamId(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.SchemeRolesResponse{
		ChannelUserRole:  resp.ChannelUserRole,
		ChannelAdminRole: resp.ChannelAdminRole,
		ChannelGuestRole: resp.ChannelGuestRole,
	}, nil
}

func (g *coreGatewayGRPCServer) ClusterListNodes(ctx context.Context, _ *pb.EmptyRequest) (*pb.ClusterNodesResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: ClusterListNodes", ErrUnknownV2RPC)
	}
	resp, err := ext.ClusterListNodes(ctx, PluginIDFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return &pb.ClusterNodesResponse{NodeIds: resp.NodeIDs}, nil
}

func (g *coreGatewayGRPCServer) FilesAttachToPost(ctx context.Context, req *pb.FilesAttachToPostRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: FilesAttachToPost", ErrUnknownV2RPC)
	}
	if err := ext.FilesAttachToPost(ctx, PluginIDFromContext(ctx), &V2FilesAttachToPostRequest{
		FileID:    req.GetFileId(),
		ChannelID: req.GetChannelId(),
		PostID:    req.GetPostId(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) FilesReadContent(req *pb.FilesReadContentRequest, stream pb.CoreGatewayService_FilesReadContentServer) error {
	b, err := g.requireBackend()
	if err != nil {
		return err
	}
	v2Req := &V2FilesReadContentRequest{FileID: req.GetFileId()}
	if sb, ok := b.(V2FilestoreStreamBackend); ok {
		rc, streamErr := sb.FilesReadContentStream(stream.Context(), PluginIDFromContext(stream.Context()), v2Req)
		if streamErr != nil {
			return streamErr
		}
		defer func() { _ = rc.Close() }()
		buf := make([]byte, fileStreamChunkSize)
		for {
			n, readErr := rc.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				if sendErr := stream.Send(&pb.FileContentChunk{Data: chunk}); sendErr != nil {
					return sendErr
				}
			}
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			if readErr != nil {
				return readErr
			}
		}
	}

	fb, ok := b.(V2FilestoreBackend)
	if !ok {
		return fmt.Errorf("%w: FilesReadContent", ErrUnknownV2RPC)
	}
	resp, err := fb.FilesReadContent(stream.Context(), PluginIDFromContext(stream.Context()), v2Req)
	if err != nil {
		return err
	}
	data := resp.Data
	if len(data) == 0 {
		return nil
	}
	for len(data) > 0 {
		n := len(data)
		if n > fileStreamChunkSize {
			n = fileStreamChunkSize
		}
		if err := stream.Send(&pb.FileContentChunk{Data: data[:n]}); err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}

func (g *coreGatewayGRPCServer) FilesWritePrefix(ctx context.Context, req *pb.FilesWritePrefixRequest) (*pb.FilesWritePrefixResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	fb, ok := b.(V2FilestoreBackend)
	if !ok {
		return nil, fmt.Errorf("%w: FilesWritePrefix", ErrUnknownV2RPC)
	}
	resp, err := fb.FilesWritePrefix(ctx, PluginIDFromContext(ctx), &V2FilesWritePrefixRequest{
		Path: req.GetPath(),
		Data: req.GetData(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.FilesWritePrefixResponse{Path: resp.Path, BytesWritten: resp.BytesWritten}, nil
}

func (g *coreGatewayGRPCServer) RegisterCommand(ctx context.Context, req *pb.CommandRegistration) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	if err := b.RegisterCommand(ctx, PluginIDFromContext(ctx), &V2CommandRegistration{
		TeamID:               req.GetTeamId(),
		Trigger:              req.GetTrigger(),
		DisplayName:          req.GetDisplayName(),
		Description:          req.GetDescription(),
		AutoComplete:         req.GetAutoComplete(),
		AutoCompleteDesc:     req.GetAutoCompleteDesc(),
		AutoCompleteHint:     req.GetAutoCompleteHint(),
		AutocompleteDataJSON: req.GetAutocompleteDataJson(),
		AutocompleteIconData: req.GetAutocompleteIconData(),
		IconURL:              req.GetIconUrl(),
		Username:             req.GetUsername(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) UnregisterCommand(ctx context.Context, req *pb.CommandUnregistration) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	if err := b.UnregisterCommand(ctx, PluginIDFromContext(ctx), &V2CommandUnregistration{
		TeamID:  req.GetTeamId(),
		Trigger: req.GetTrigger(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) UpdateHookFilter(ctx context.Context, req *pb.UpdateHookFilterRequest) (*pb.UpdateHookFilterResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: UpdateHookFilter", ErrUnknownV2RPC)
	}
	resp, err := ext.UpdateHookFilter(ctx, PluginIDFromContext(ctx), &V2UpdateHookFilterRequest{
		HookName:         req.GetHookName(),
		ExpectedRevision: req.GetExpectedRevision(),
		ChannelIDs:       req.GetChannelIds(),
		FailPolicy:       req.GetFailPolicy(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.UpdateHookFilterResponse{NewRevision: resp.NewRevision}, nil
}

func (g *coreGatewayGRPCServer) CacheGet(ctx context.Context, req *pb.CacheGetRequest) (*pb.CacheGetResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: CacheGet", ErrUnknownV2RPC)
	}
	resp, err := ext.CacheGet(ctx, PluginIDFromContext(ctx), &V2CacheGetRequest{Key: req.GetKey()})
	if err != nil {
		return nil, err
	}
	return &pb.CacheGetResponse{Found: resp.Found, Value: resp.Value}, nil
}

func (g *coreGatewayGRPCServer) CacheSet(ctx context.Context, req *pb.CacheSetRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: CacheSet", ErrUnknownV2RPC)
	}
	if err := ext.CacheSet(ctx, PluginIDFromContext(ctx), &V2CacheSetRequest{
		Key:        req.GetKey(),
		Value:      req.GetValue(),
		TTLSeconds: req.GetTtlSeconds(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) CacheDelete(ctx context.Context, req *pb.CacheDeleteRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: CacheDelete", ErrUnknownV2RPC)
	}
	if err := ext.CacheDelete(ctx, PluginIDFromContext(ctx), &V2CacheDeleteRequest{Key: req.GetKey()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) CacheIncrWithTTL(ctx context.Context, req *pb.CacheIncrWithTTLRequest) (*pb.CacheIncrWithTTLResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: CacheIncrWithTTL", ErrUnknownV2RPC)
	}
	resp, err := ext.CacheIncrWithTTL(ctx, PluginIDFromContext(ctx), &V2CacheIncrWithTTLRequest{
		Key:        req.GetKey(),
		Delta:      req.GetDelta(),
		TTLSeconds: req.GetTtlSeconds(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.CacheIncrWithTTLResponse{Value: resp.Value}, nil
}

func (g *coreGatewayGRPCServer) LeaseAcquire(ctx context.Context, req *pb.LeaseAcquireRequest) (*pb.LeaseResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	lb, ok := b.(V2LeaseBackend)
	if !ok {
		return nil, fmt.Errorf("%w: LeaseAcquire", ErrUnknownV2RPC)
	}
	resp, err := lb.LeaseAcquire(ctx, PluginIDFromContext(ctx), &V2LeaseRequest{
		Key:        req.GetKey(),
		HolderID:   req.GetHolderId(),
		TTLSeconds: req.GetTtlSeconds(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.LeaseResponse{Acquired: resp.Acquired, CurrentHolder: resp.CurrentHolder}, nil
}

func (g *coreGatewayGRPCServer) LeaseRenew(ctx context.Context, req *pb.LeaseRenewRequest) (*pb.LeaseResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	lb, ok := b.(V2LeaseBackend)
	if !ok {
		return nil, fmt.Errorf("%w: LeaseRenew", ErrUnknownV2RPC)
	}
	resp, err := lb.LeaseRenew(ctx, PluginIDFromContext(ctx), &V2LeaseRequest{
		Key:        req.GetKey(),
		HolderID:   req.GetHolderId(),
		TTLSeconds: req.GetTtlSeconds(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.LeaseResponse{Acquired: resp.Acquired, CurrentHolder: resp.CurrentHolder}, nil
}

func (g *coreGatewayGRPCServer) LeaseRelease(ctx context.Context, req *pb.LeaseReleaseRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	lb, ok := b.(V2LeaseBackend)
	if !ok {
		return nil, fmt.Errorf("%w: LeaseRelease", ErrUnknownV2RPC)
	}
	if err := lb.LeaseRelease(ctx, PluginIDFromContext(ctx), &V2LeaseRequest{
		Key:      req.GetKey(),
		HolderID: req.GetHolderId(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) KVGet(ctx context.Context, req *pb.KVGetRequest) (*pb.KVGetResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	kvb, ok := b.(V2KVBackend)
	if !ok {
		return nil, contract.ErrKVNotConfigured
	}
	resp, err := kvb.KVGet(ctx, PluginIDFromContext(ctx), &V2KVGetRequest{Key: req.GetKey()})
	if err != nil {
		return nil, err
	}
	return &pb.KVGetResponse{Found: resp.Found, Value: resp.Value}, nil
}

func (g *coreGatewayGRPCServer) KVSet(ctx context.Context, req *pb.KVSetRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	kvb, ok := b.(V2KVBackend)
	if !ok {
		return nil, contract.ErrKVNotConfigured
	}
	if err := kvb.KVSet(ctx, PluginIDFromContext(ctx), &V2KVSetRequest{
		Key:        req.GetKey(),
		Value:      req.GetValue(),
		TTLSeconds: req.GetTtlSeconds(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) KVCompareAndSet(ctx context.Context, req *pb.KVCompareAndSetRequest) (*pb.KVCompareAndSetResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	kvb, ok := b.(V2KVBackend)
	if !ok {
		return nil, contract.ErrKVNotConfigured
	}
	resp, err := kvb.KVCompareAndSet(ctx, PluginIDFromContext(ctx), &V2KVCompareAndSetRequest{
		Key:           req.GetKey(),
		HasOldValue:   req.GetHasOldValue(),
		OldValue:      req.GetOldValue(),
		DeleteOnMatch: req.GetDeleteOnMatch(),
		NewValue:      req.GetNewValue(),
		TTLSeconds:    req.GetTtlSeconds(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.KVCompareAndSetResponse{Swapped: resp.Swapped}, nil
}

func (g *coreGatewayGRPCServer) KVDelete(ctx context.Context, req *pb.KVDeleteRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	kvb, ok := b.(V2KVBackend)
	if !ok {
		return nil, contract.ErrKVNotConfigured
	}
	if err := kvb.KVDelete(ctx, PluginIDFromContext(ctx), &V2KVDeleteRequest{Key: req.GetKey()}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) KVList(ctx context.Context, req *pb.KVListRequest) (*pb.KVListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	kvb, ok := b.(V2KVBackend)
	if !ok {
		return nil, contract.ErrKVNotConfigured
	}
	resp, err := kvb.KVList(ctx, PluginIDFromContext(ctx), &V2KVListRequest{
		Prefix:  req.GetPrefix(),
		Page:    int(req.GetPage()),
		PerPage: int(req.GetPerPage()),
	})
	if err != nil {
		return nil, err
	}
	return &pb.KVListResponse{Keys: resp.Keys}, nil
}

func (g *coreGatewayGRPCServer) RecordPostDeliveryToPlugins(ctx context.Context, req *pb.RecordPostDeliveryRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	ext, ok := b.(V2ExtendedGatewayBackend)
	if !ok {
		return nil, fmt.Errorf("%w: RecordPostDeliveryToPlugins", ErrUnknownV2RPC)
	}
	if err := ext.RecordPostDeliveryToPlugins(ctx, PluginIDFromContext(ctx), &V2RecordPostDeliveryRequest{
		PostID:    req.GetPostId(),
		PluginIDs: req.GetPluginIds(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

// ============================================================================
// Properties API (11 RPCs)
// ============================================================================

func (g *coreGatewayGRPCServer) GetPropertyGroup(ctx context.Context, req *pb.GetPropertyGroupRequest) (*pb.PropertyGroupResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.GetPropertyGroup(ctx, PluginIDFromContext(ctx), &V2GetPropertyGroupRequest{Name: req.GetName()})
	if err != nil {
		return nil, err
	}
	return &pb.PropertyGroupResponse{Id: resp.ID, Name: resp.Name}, nil
}

func (g *coreGatewayGRPCServer) GetPropertyField(ctx context.Context, req *pb.GetPropertyFieldRequest) (*pb.PropertyFieldResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.GetPropertyField(ctx, PluginIDFromContext(ctx), &V2GetPropertyFieldRequest{
		GroupID: req.GetGroupId(),
		FieldID: req.GetFieldId(),
	})
	if err != nil {
		return nil, err
	}
	return v2PropertyFieldToProto(resp), nil
}

func (g *coreGatewayGRPCServer) CreatePropertyField(ctx context.Context, req *pb.CreatePropertyFieldRequest) (*pb.PropertyFieldResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.CreatePropertyField(ctx, PluginIDFromContext(ctx), v2PropertyFieldFromProto(req.GetField()))
	if err != nil {
		return nil, err
	}
	return v2PropertyFieldToProto(resp), nil
}

func (g *coreGatewayGRPCServer) UpdatePropertyField(ctx context.Context, req *pb.UpdatePropertyFieldRequest) (*pb.PropertyFieldResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.UpdatePropertyField(ctx, PluginIDFromContext(ctx), v2PropertyFieldFromProto(req.GetField()))
	if err != nil {
		return nil, err
	}
	return v2PropertyFieldToProto(resp), nil
}

func (g *coreGatewayGRPCServer) DeletePropertyField(ctx context.Context, req *pb.DeletePropertyFieldRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	if err := propB.DeletePropertyField(ctx, PluginIDFromContext(ctx), &V2DeletePropertyFieldRequest{
		GroupID: req.GetGroupId(),
		FieldID: req.GetFieldId(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}

func (g *coreGatewayGRPCServer) SearchPropertyFields(ctx context.Context, req *pb.SearchPropertyFieldsRequest) (*pb.PropertyFieldsListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.SearchPropertyFields(ctx, PluginIDFromContext(ctx), &V2SearchPropertyFieldsRequest{
		GroupID:        req.GetGroupId(),
		TargetType:     req.GetTargetType(),
		TargetIDs:      req.GetTargetIds(),
		ObjectType:     req.GetObjectType(),
		IncludeDeleted: req.GetIncludeDeleted(),
		PerPage:        int(req.GetPerPage()),
		CursorID:       req.GetCursorId(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*pb.PropertyFieldResponse, 0, len(resp.Fields))
	for _, f := range resp.Fields {
		out = append(out, v2PropertyFieldToProto(f))
	}
	return &pb.PropertyFieldsListResponse{Fields: out}, nil
}

func (g *coreGatewayGRPCServer) GetPropertyFieldOptions(ctx context.Context, req *pb.GetPropertyFieldOptionsRequest) (*pb.PropertyFieldOptionsResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.GetPropertyFieldOptions(ctx, PluginIDFromContext(ctx), &V2GetPropertyFieldOptionsRequest{FieldID: req.GetFieldId()})
	if err != nil {
		return nil, err
	}
	return &pb.PropertyFieldOptionsResponse{OptionsJson: resp.OptionsJSON}, nil
}

func (g *coreGatewayGRPCServer) SearchPropertyValues(ctx context.Context, req *pb.SearchPropertyValuesRequest) (*pb.PropertyValuesListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.SearchPropertyValues(ctx, PluginIDFromContext(ctx), &V2SearchPropertyValuesRequest{
		GroupID:        req.GetGroupId(),
		TargetType:     req.GetTargetType(),
		TargetIDs:      req.GetTargetIds(),
		FieldID:        req.GetFieldId(),
		IncludeDeleted: req.GetIncludeDeleted(),
		SinceUpdateAt:  req.GetSinceUpdateAt(),
		PerPage:        int(req.GetPerPage()),
		CursorID:       req.GetCursorId(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*pb.PropertyValueResponse, 0, len(resp.Values))
	for _, v := range resp.Values {
		out = append(out, v2PropertyValueToProto(v))
	}
	return &pb.PropertyValuesListResponse{Values: out}, nil
}

func (g *coreGatewayGRPCServer) UpsertPropertyValue(ctx context.Context, req *pb.UpsertPropertyValueRequest) (*pb.PropertyValueResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	resp, err := propB.UpsertPropertyValue(ctx, PluginIDFromContext(ctx), v2PropertyValueFromProto(req.GetValue()))
	if err != nil {
		return nil, err
	}
	return v2PropertyValueToProto(resp), nil
}

func (g *coreGatewayGRPCServer) UpsertPropertyValues(ctx context.Context, req *pb.UpsertPropertyValuesRequest) (*pb.PropertyValuesListResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	vals := make([]*V2PropertyValue, 0, len(req.GetValues()))
	for _, v := range req.GetValues() {
		vals = append(vals, v2PropertyValueFromProto(v))
	}
	resp, err := propB.UpsertPropertyValues(ctx, PluginIDFromContext(ctx), &V2UpsertPropertyValuesRequest{Values: vals})
	if err != nil {
		return nil, err
	}
	out := make([]*pb.PropertyValueResponse, 0, len(resp.Values))
	for _, v := range resp.Values {
		out = append(out, v2PropertyValueToProto(v))
	}
	return &pb.PropertyValuesListResponse{Values: out}, nil
}

func (g *coreGatewayGRPCServer) DeletePropertyValue(ctx context.Context, req *pb.DeletePropertyValueRequest) (*pb.EmptyResponse, error) {
	b, err := g.requireBackend()
	if err != nil {
		return nil, err
	}
	propB, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, ErrPropertiesNotConfigured
	}
	if err := propB.DeletePropertyValue(ctx, PluginIDFromContext(ctx), &V2DeletePropertyValueRequest{
		GroupID: req.GetGroupId(),
		ValueID: req.GetValueId(),
	}); err != nil {
		return nil, err
	}
	return &pb.EmptyResponse{}, nil
}
