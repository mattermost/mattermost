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
	"google.golang.org/protobuf/types/descriptorpb"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
)

type testCoreGatewayServer struct {
	pb.UnimplementedCoreGatewayServiceServer
}

func (s *testCoreGatewayServer) GetServerVersion(_ context.Context, _ *pb.EmptyRequest) (*pb.ServerVersionResponse, error) {
	return &pb.ServerVersionResponse{Version: "10.5.0"}, nil
}

func (s *testCoreGatewayServer) GetPostThread(_ context.Context, req *pb.GetPostThreadRequest) (*pb.PostsListResponse, error) {
	return &pb.PostsListResponse{
		Posts: []*pb.PostResponse{{Id: req.GetPostId(), Message: "root"}},
	}, nil
}

func (s *testCoreGatewayServer) FilesWritePrefix(_ context.Context, req *pb.FilesWritePrefixRequest) (*pb.FilesWritePrefixResponse, error) {
	return &pb.FilesWritePrefixResponse{
		Path:         req.GetPath(),
		BytesWritten: int64(len(req.GetData())),
	}, nil
}

func TestGRPCStubsRoundTripAndRequiredScopeExtension(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer lis.Close()

	srv := grpc.NewServer()
	pb.RegisterCoreGatewayServiceServer(srv, &testCoreGatewayServer{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	cli := pb.NewCoreGatewayServiceClient(conn)
	ctx := context.Background()

	ver, err := cli.GetServerVersion(ctx, &pb.EmptyRequest{})
	require.NoError(t, err)
	assert.Equal(t, "10.5.0", ver.GetVersion())

	thread, err := cli.GetPostThread(ctx, &pb.GetPostThreadRequest{PostId: "p-root"})
	require.NoError(t, err)
	require.Len(t, thread.GetPosts(), 1)
	assert.Equal(t, "p-root", thread.GetPosts()[0].GetId())

	fw, err := cli.FilesWritePrefix(ctx, &pb.FilesWritePrefixRequest{Path: "legal-hold/a.zip", Data: []byte("abc")})
	require.NoError(t, err)
	assert.Equal(t, "legal-hold/a.zip", fw.GetPath())
	assert.Equal(t, int64(3), fw.GetBytesWritten())

	// Verify custom required_scope method option is embedded in generated descriptor.
	svcDesc := pb.File_plugin_v2_proto.Services().ByName("CoreGatewayService")
	require.NotNil(t, svcDesc)
	m := svcDesc.Methods().ByName("FilesWritePrefix")
	require.NotNil(t, m)
	opts, ok := m.Options().(*descriptorpb.MethodOptions)
	require.True(t, ok)
	scope := proto.GetExtension(opts, pb.E_RequiredScope).(string)
	assert.Equal(t, "files:write_prefix", scope)

	// Verify all four gRPC services exist in the descriptor.
	for _, svcName := range []string{"PluginHooksService", "CoreGatewayService", "BridgeService", "LegacyBridgeGatewayService"} {
		require.NotNil(t, pb.File_plugin_v2_proto.Services().ByName(protoreflect.Name(svcName)), "service %s missing", svcName)
	}
}
