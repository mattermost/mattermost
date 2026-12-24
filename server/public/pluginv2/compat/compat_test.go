// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package compat_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	pluginv2 "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/public/pluginv2/compat"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

type fakeCompletionServer struct {
	pb.UnimplementedCoreGatewayServiceServer
	kv               map[string][]byte
	deletedEphemeral string
	disabledPlugin   string
}

func (f *fakeCompletionServer) GetConfig(_ context.Context, _ *pb.EmptyRequest) (*pb.SiteConfigResponse, error) {
	return &pb.SiteConfigResponse{
		SiteUrl:                             "https://mm.example.invalid",
		SiteName:                            "Mattermost Test",
		DefaultClientLocale:                 "en",
		EnableCustomEmoji:                   true,
		EnableLinkPreviews:                  true,
		EnablePostUsernameOverride:          true,
		EnablePostIconOverride:              true,
		EnableUserAccessTokens:              true,
		ShowEmailAddress:                    true,
		AllowedUntrustedInternalConnections: "10.0.0.0/8",
		EnableInsecureOutgoingConnections:   true,
	}, nil
}

func (f *fakeCompletionServer) GetDiagnosticId(_ context.Context, _ *pb.EmptyRequest) (*pb.DiagnosticIdResponse, error) {
	return &pb.DiagnosticIdResponse{DiagnosticId: "diag-123"}, nil
}

func (f *fakeCompletionServer) GetPluginStatus(_ context.Context, req *pb.GetPluginStatusRequest) (*pb.PluginStatusResponse, error) {
	return &pb.PluginStatusResponse{PluginId: req.GetPluginId(), Version: "2.0.0", State: 2, IsActive: true}, nil
}

func (f *fakeCompletionServer) DisablePlugin(_ context.Context, req *pb.DisablePluginRequest) (*pb.EmptyResponse, error) {
	f.disabledPlugin = req.GetPluginId()
	return &pb.EmptyResponse{}, nil
}

func (f *fakeCompletionServer) HasPermissionTo(_ context.Context, req *pb.HasPermissionToRequest) (*pb.PermissionResponse, error) {
	return &pb.PermissionResponse{Allowed: req.GetUserId() == "admin" && req.GetPermissionId() == "manage_system"}, nil
}

func (f *fakeCompletionServer) GetChannelStats(_ context.Context, req *pb.GetChannelStatsRequest) (*pb.ChannelStatsResponse, error) {
	return &pb.ChannelStatsResponse{ChannelId: req.GetChannelId(), MemberCount: 42, GuestCount: 3, PinnedPostCount: 5}, nil
}

func (f *fakeCompletionServer) GetChannelByNameForTeamName(_ context.Context, req *pb.GetChannelByNameForTeamNameRequest) (*pb.ChannelResponse, error) {
	return &pb.ChannelResponse{Id: "ch-1", Name: req.GetChannelName(), DisplayName: "Town Square"}, nil
}

func (f *fakeCompletionServer) GetChannelMembers(_ context.Context, req *pb.GetChannelMembersRequest) (*pb.ChannelMembersListResponse, error) {
	return &pb.ChannelMembersListResponse{
		Members: []*pb.ChannelMemberResponse{{ChannelId: req.GetChannelId(), UserId: "u1", Roles: "channel_user"}},
	}, nil
}

func (f *fakeCompletionServer) GetUsers(_ context.Context, _ *pb.GetUsersRequest) (*pb.UsersListResponse, error) {
	return &pb.UsersListResponse{Users: []*pb.UserResponse{{Id: "u1", Username: "alice"}}}, nil
}

func (f *fakeCompletionServer) GetUsersInChannel(_ context.Context, _ *pb.GetUsersInChannelRequest) (*pb.UsersListResponse, error) {
	return &pb.UsersListResponse{Users: []*pb.UserResponse{{Id: "u2", Username: "bob"}}}, nil
}

func (f *fakeCompletionServer) DeleteEphemeralPost(_ context.Context, req *pb.DeleteEphemeralPostRequest) (*pb.EmptyResponse, error) {
	f.deletedEphemeral = req.GetUserId() + ":" + req.GetPostId()
	return &pb.EmptyResponse{}, nil
}

func (f *fakeCompletionServer) KVSet(_ context.Context, req *pb.KVSetRequest) (*pb.EmptyResponse, error) {
	f.kv[req.GetKey()] = append([]byte(nil), req.GetValue()...)
	return &pb.EmptyResponse{}, nil
}

func (f *fakeCompletionServer) KVGet(_ context.Context, req *pb.KVGetRequest) (*pb.KVGetResponse, error) {
	v, ok := f.kv[req.GetKey()]
	return &pb.KVGetResponse{Found: ok, Value: v}, nil
}

func TestCompatAPI_AllCompletionMethods(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	fake := &fakeCompletionServer{kv: make(map[string][]byte)}
	gs := grpc.NewServer()
	pb.RegisterCoreGatewayServiceServer(gs, fake)
	go func() { _ = gs.Serve(ln) }()
	defer gs.Stop()

	gw := pluginv2.NewInsecureGatewayClient(ln.Addr().String())
	defer gw.Close()

	api := compat.New(gw).WithTimeout(5 * time.Second)

	cfg, err := api.GetConfig()
	require.NoError(t, err)
	require.Equal(t, "Mattermost Test", cfg.SiteName)
	require.Equal(t, "en", cfg.DefaultClientLocale)
	require.True(t, cfg.EnableCustomEmoji)
	require.True(t, cfg.EnableUserAccessTokens)
	require.True(t, cfg.ShowEmailAddress)
	require.Equal(t, "10.0.0.0/8", cfg.AllowedUntrustedInternalConnections)
	require.True(t, cfg.EnableInsecureOutgoingConnections)

	diagID, err := api.GetDiagnosticId()
	require.NoError(t, err)
	require.Equal(t, "diag-123", diagID)

	st, err := api.GetPluginStatus("com.example.port")
	require.NoError(t, err)
	require.True(t, st.IsActive)
	require.Equal(t, "2.0.0", st.Version)

	require.NoError(t, api.DisableSelf("com.example.port"))
	require.Equal(t, "com.example.port", fake.disabledPlugin)

	allowed, err := api.HasPermissionTo("admin", "manage_system")
	require.NoError(t, err)
	require.True(t, allowed)

	stats, err := api.GetChannelStats("ch-1")
	require.NoError(t, err)
	require.Equal(t, int64(42), stats.MemberCount)

	ch, err := api.GetChannelByNameForTeamName("core", "town-square", false)
	require.NoError(t, err)
	require.Equal(t, "ch-1", ch.ID)

	members, err := api.GetChannelMembers("ch-1", 0, 10)
	require.NoError(t, err)
	require.Len(t, members, 1)

	users, err := api.GetUsers(&pluginv2.GetUsersOptions{Active: true})
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Equal(t, "alice", users[0].Username)

	inCh, err := api.GetUsersInChannel("ch-1", "username", 0, 10)
	require.NoError(t, err)
	require.Len(t, inCh, 1)
	require.Equal(t, "bob", inCh[0].Username)

	require.NoError(t, api.DeleteEphemeralPost("u1", "ep-9"))
	require.Equal(t, "u1:ep-9", fake.deletedEphemeral)

	require.NoError(t, api.KVSetJSON("state", map[string]int{"count": 7}))
	var out map[string]int
	found, err := api.KVGetJSON("state", &out)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, 7, out["count"])
}
