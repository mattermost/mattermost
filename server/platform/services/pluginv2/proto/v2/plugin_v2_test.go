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

	// Verify custom required_scope method option is embedded in generated descriptor.
	svcDesc := File_plugin_v2_proto.Services().ByName("CoreGatewayService")
	require.NotNil(t, svcDesc)
	m := svcDesc.Methods().ByName("FilesWritePrefix")
	require.NotNil(t, m)
	opts, ok := m.Options().(*descriptorpb.MethodOptions)
	require.True(t, ok)
	scope := proto.GetExtension(opts, E_RequiredScope).(string)
	assert.Equal(t, "files:write_prefix", scope)
}
