// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

type fakeExtendedBackend struct {
	V2CoreBackend

	lastClaims *contract.ActorClaims
	cache      map[string][]byte
	counters   map[string]int64
	attached   []V2FilesAttachToPostRequest
	deliveries []V2RecordPostDeliveryRequest
}

func (f *fakeExtendedBackend) RegisterReplica(_ context.Context, _ string, req *V2RegisterReplicaRequest) (*V2RegisterReplicaResponse, error) {
	return &V2RegisterReplicaResponse{Accepted: true, IsolationLevel: req.IsolationLevel}, nil
}

func (f *fakeExtendedBackend) UpdateHookFilter(_ context.Context, _ string, req *V2UpdateHookFilterRequest) (*V2UpdateHookFilterResponse, error) {
	return &V2UpdateHookFilterResponse{NewRevision: req.ExpectedRevision + 1}, nil
}

func (f *fakeExtendedBackend) CacheGet(_ context.Context, _ string, req *V2CacheGetRequest) (*V2CacheGetResponse, error) {
	v, ok := f.cache[req.Key]
	return &V2CacheGetResponse{Found: ok, Value: v}, nil
}

func (f *fakeExtendedBackend) CacheSet(_ context.Context, _ string, req *V2CacheSetRequest) error {
	if f.cache == nil {
		f.cache = map[string][]byte{}
	}
	f.cache[req.Key] = append([]byte(nil), req.Value...)
	return nil
}

func (f *fakeExtendedBackend) CacheDelete(_ context.Context, _ string, req *V2CacheDeleteRequest) error {
	delete(f.cache, req.Key)
	return nil
}

func (f *fakeExtendedBackend) CacheIncrWithTTL(_ context.Context, _ string, req *V2CacheIncrWithTTLRequest) (*V2CacheIncrWithTTLResponse, error) {
	if f.counters == nil {
		f.counters = map[string]int64{}
	}
	f.counters[req.Key] += req.Delta
	return &V2CacheIncrWithTTLResponse{Value: f.counters[req.Key]}, nil
}

func (f *fakeExtendedBackend) ClusterListNodes(_ context.Context, _ string) (*V2ClusterNodesResponse, error) {
	return &V2ClusterNodesResponse{NodeIDs: []string{"node-1", "node-2"}}, nil
}

func (f *fakeExtendedBackend) ChannelsGetAdmins(ctx context.Context, _ string, _ *V2ChannelsGetAdminsRequest) (*V2UserIDsResponse, error) {
	f.lastClaims = ActorClaimsFromContext(ctx)
	return &V2UserIDsResponse{UserIDs: []string{"u-admin-1"}}, nil
}

func (f *fakeExtendedBackend) ChannelsGetSchemeRoles(_ context.Context, _ string, _ *V2ChannelsGetSchemeRolesRequest) (*V2SchemeRolesResponse, error) {
	return &V2SchemeRolesResponse{
		ChannelUserRole:  "channel_user",
		ChannelAdminRole: "channel_admin",
		ChannelGuestRole: "channel_guest",
	}, nil
}

func (f *fakeExtendedBackend) PostsQueryByProp(_ context.Context, _ string, req *V2PostsQueryByPropRequest) (*V2PostsListResponse, error) {
	return &V2PostsListResponse{Posts: []*V2Post{{ID: "p-prop-1", ChannelID: req.ChannelID, Message: req.Key + "=" + req.Value}}}, nil
}

func (f *fakeExtendedBackend) FilesAttachToPost(_ context.Context, _ string, req *V2FilesAttachToPostRequest) error {
	f.attached = append(f.attached, *req)
	return nil
}

func (f *fakeExtendedBackend) RecordPostDeliveryToPlugins(_ context.Context, _ string, req *V2RecordPostDeliveryRequest) error {
	f.deliveries = append(f.deliveries, *req)
	return nil
}

func TestV2Dispatcher_All12ExtendedRPCsAndActorTokenEnforcement(t *testing.T) {
	auth := contract.NewActorTokenAuthority("k1", []byte("0123456789abcdef0123456789abcdef"))
	scoped := contract.NewScopedGateway(auth, nil, nil, contract.NewLeaseService())

	allScopes := map[string]struct{}{}
	for _, sc := range contract.RPCScopeTable {
		allScopes[sc] = struct{}{}
	}
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: "com.example.ext",
		Scopes:   allScopes,
		QPSLimit: 1000,
	})

	backend := &fakeExtendedBackend{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := NewMode3V2GatewayGRPCServer("com.example.ext", scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	cli := pb.NewCoreGatewayServiceClient(conn)

	ctx := context.Background()
	withActor := func(token string) context.Context {
		return metadata.AppendToOutgoingContext(ctx, ActorTokenHeader, token)
	}

	// 1. RegisterReplica
	regResp, err := cli.RegisterReplica(ctx, &pb.RegisterReplicaRequest{
		PluginId:       "com.example.ext",
		Version:        "1.0.0",
		IsolationLevel: "isolated",
	})
	require.NoError(t, err)
	require.True(t, regResp.GetAccepted())
	require.Equal(t, "isolated", regResp.GetIsolationLevel())

	// 2. UpdateHookFilter
	fResp, err := cli.UpdateHookFilter(ctx, &pb.UpdateHookFilterRequest{
		HookName:         "MessageWillBePosted",
		ExpectedRevision: 0,
		ChannelIds:       []string{"ch1"},
		FailPolicy:       "fail_closed",
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), fResp.GetNewRevision())

	// 3-6. CacheSet, CacheGet, CacheDelete, CacheIncrWithTTL
	_, err = cli.CacheSet(ctx, &pb.CacheSetRequest{Key: "k", Value: []byte("val"), TtlSeconds: 60})
	require.NoError(t, err)
	cgResp, err := cli.CacheGet(ctx, &pb.CacheGetRequest{Key: "k"})
	require.NoError(t, err)
	require.True(t, cgResp.GetFound())
	require.Equal(t, []byte("val"), cgResp.GetValue())
	_, err = cli.CacheDelete(ctx, &pb.CacheDeleteRequest{Key: "k"})
	require.NoError(t, err)
	ciResp, err := cli.CacheIncrWithTTL(ctx, &pb.CacheIncrWithTTLRequest{Key: "cnt", Delta: 5, TtlSeconds: 60})
	require.NoError(t, err)
	require.Equal(t, int64(5), ciResp.GetValue())

	// 7. ClusterListNodes
	clResp, err := cli.ClusterListNodes(ctx, &pb.EmptyRequest{})
	require.NoError(t, err)
	require.Equal(t, []string{"node-1", "node-2"}, clResp.GetNodeIds())

	// 8. ChannelsGetAdmins with valid verified actor token -> claims injected into ctx
	validToken, err := auth.MintWithRequestID("com.example.ext", "user-alice", "sess-1", "req-99", nil, time.Minute)
	require.NoError(t, err)
	adminsResp, err := cli.ChannelsGetAdmins(withActor(validToken), &pb.ChannelsGetAdminsRequest{ChannelId: "ch1", Limit: 10})
	require.NoError(t, err)
	require.Equal(t, []string{"u-admin-1"}, adminsResp.GetUserIds())
	require.NotNil(t, backend.lastClaims)
	require.Equal(t, "user-alice", backend.lastClaims.ActingUserID)
	require.Equal(t, "req-99", backend.lastClaims.RequestID)

	// Tampered / wrong-plugin actor token rejected with PermissionDenied
	wrongPluginToken, err := auth.Mint("com.example.other", "user-alice", "sess-1", nil, time.Minute)
	require.NoError(t, err)
	_, err = cli.ChannelsGetAdmins(withActor(wrongPluginToken), &pb.ChannelsGetAdminsRequest{ChannelId: "ch1"})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = cli.ChannelsGetAdmins(withActor("bad.token"), &pb.ChannelsGetAdminsRequest{ChannelId: "ch1"})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 9. ChannelsGetSchemeRoles
	srResp, err := cli.ChannelsGetSchemeRoles(ctx, &pb.ChannelsGetSchemeRolesRequest{ChannelId: "ch1"})
	require.NoError(t, err)
	require.Equal(t, "channel_admin", srResp.GetChannelAdminRole())

	// 10. PostsQueryByProp
	pqResp, err := cli.PostsQueryByProp(ctx, &pb.PostsQueryByPropRequest{ChannelId: "ch1", Key: "card_id", Value: "c-42"})
	require.NoError(t, err)
	require.Len(t, pqResp.GetPosts(), 1)
	require.Equal(t, "card_id=c-42", pqResp.GetPosts()[0].GetMessage())

	// 11. FilesAttachToPost
	_, err = cli.FilesAttachToPost(ctx, &pb.FilesAttachToPostRequest{FileId: "f1", ChannelId: "ch1", PostId: "p1"})
	require.NoError(t, err)
	require.Len(t, backend.attached, 1)

	// 12. RecordPostDeliveryToPlugins
	_, err = cli.RecordPostDeliveryToPlugins(ctx, &pb.RecordPostDeliveryRequest{PostId: "p1", PluginIds: []string{"com.example.ext"}})
	require.NoError(t, err)
	require.Len(t, backend.deliveries, 1)
}
