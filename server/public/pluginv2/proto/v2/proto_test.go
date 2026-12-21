// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package v2

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type testCoreGatewayServer struct {
	UnimplementedCoreGatewayServiceServer
}

func (s *testCoreGatewayServer) GetServerVersion(_ context.Context, _ *EmptyRequest) (*ServerVersionResponse, error) {
	return &ServerVersionResponse{Version: "10.5.0"}, nil
}

func (s *testCoreGatewayServer) GetPostThread(_ context.Context, req *GetPostThreadRequest) (*PostsListResponse, error) {
	return &PostsListResponse{
		Posts: []*PostResponse{{Id: req.GetPostId(), Message: "root"}},
	}, nil
}

func (s *testCoreGatewayServer) FilesWritePrefix(_ context.Context, req *FilesWritePrefixRequest) (*FilesWritePrefixResponse, error) {
	return &FilesWritePrefixResponse{
		Path:         req.GetPath(),
		BytesWritten: int64(len(req.GetData())),
	}, nil
}

func TestGRPCStubsRoundTripAndRequiredScopeExtension(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer lis.Close()

	srv := grpc.NewServer()
	RegisterCoreGatewayServiceServer(srv, &testCoreGatewayServer{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	cli := NewCoreGatewayServiceClient(conn)
	ctx := context.Background()

	ver, err := cli.GetServerVersion(ctx, &EmptyRequest{})
	require.NoError(t, err)
	assert.Equal(t, "10.5.0", ver.GetVersion())

	thread, err := cli.GetPostThread(ctx, &GetPostThreadRequest{PostId: "p-root"})
	require.NoError(t, err)
	require.Len(t, thread.GetPosts(), 1)
	assert.Equal(t, "p-root", thread.GetPosts()[0].GetId())

	fw, err := cli.FilesWritePrefix(ctx, &FilesWritePrefixRequest{Path: "legal-hold/a.zip", Data: []byte("abc")})
	require.NoError(t, err)
	assert.Equal(t, "legal-hold/a.zip", fw.GetPath())
	assert.Equal(t, int64(3), fw.GetBytesWritten())

	// Verify all four gRPC services exist in the global descriptor registry.
	for _, fullName := range []protoreflect.FullName{
		"mattermost.plugin.v2.PluginHooksService",
		"mattermost.plugin.v2.CoreGatewayService",
		"mattermost.plugin.v2.BridgeService",
		"mattermost.plugin.v2.LegacyBridgeGatewayService",
	} {
		desc, findErr := protoregistry.GlobalFiles.FindDescriptorByName(fullName)
		require.NoError(t, findErr, "service %s missing", fullName)
		require.NotNil(t, desc)
	}

	// Verify CoreGatewayService has all 74 RPCs and every RPC declares required_scope.
	svcDesc := File_gateway_proto.Services().ByName("CoreGatewayService")
	require.NotNil(t, svcDesc)
	require.Equal(t, 74, svcDesc.Methods().Len())
	for i := range svcDesc.Methods().Len() {
		m := svcDesc.Methods().Get(i)
		opts, ok := m.Options().(*descriptorpb.MethodOptions)
		require.True(t, ok, "method %s missing options", m.Name())
		scope, ok := proto.GetExtension(opts, E_RequiredScope).(string)
		require.True(t, ok, "method %s missing required_scope", m.Name())
		require.NotEmpty(t, scope, "method %s has empty required_scope", m.Name())
	}

	m := svcDesc.Methods().ByName("FilesWritePrefix")
	require.NotNil(t, m)
	opts := m.Options().(*descriptorpb.MethodOptions)
	assert.Equal(t, "files:write_prefix", proto.GetExtension(opts, E_RequiredScope).(string))
}
