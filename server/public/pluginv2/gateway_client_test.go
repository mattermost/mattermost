// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

type stubCoreGatewayServer struct {
	ownConfig string
	pb.UnimplementedCoreGatewayServiceServer
	seenRPC   string
	seenToken string
}

func (s *stubCoreGatewayServer) CreatePost(ctx context.Context, req *pb.CreatePostRequest) (*pb.PostResponse, error) {
	s.seenRPC = "CreatePost"
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(ActorTokenMetadataKey); len(vals) > 0 {
			s.seenToken = vals[0]
		}
	}
	return &pb.PostResponse{
		Id:        "p-1",
		ChannelId: req.GetChannelId(),
		Type:      req.GetType(),
		RootId:    req.GetRootId(),
		FileIds:   req.GetFileIds(),
	}, nil
}

func (s *stubCoreGatewayServer) GetOwnPluginConfig(context.Context, *pb.GetOwnPluginConfigRequest) (*pb.GetOwnPluginConfigResponse, error) {
	return &pb.GetOwnPluginConfigResponse{ConfigJson: []byte(s.ownConfig)}, nil
}

func (s *stubCoreGatewayServer) DeletePost(_ context.Context, _ *pb.DeletePostRequest) (*pb.EmptyResponse, error) {
	s.seenRPC = "DeletePost"
	return nil, status.Error(codes.PermissionDenied, "scope denied")
}

func (s *stubCoreGatewayServer) FilesReadContent(_ *pb.FilesReadContentRequest, stream pb.CoreGatewayService_FilesReadContentServer) error {
	for _, chunk := range [][]byte{[]byte("chunk-1-"), []byte("chunk-2")} {
		if err := stream.Send(&pb.FileContentChunk{Data: chunk}); err != nil {
			return err
		}
	}
	return nil
}

func TestGatewayClient_GRPCAndErrorHandling(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer lis.Close()

	stub := &stubCoreGatewayServer{}
	gs := grpc.NewServer()
	pb.RegisterCoreGatewayServiceServer(gs, stub)
	go func() { _ = gs.Serve(lis) }()
	defer gs.Stop()

	cli := NewInsecureGatewayClient(lis.Addr().String())
	defer func() { _ = cli.Close() }()

	p, err := cli.CreatePost(context.Background(), "actor-tok-1", &CreatePostRequest{
		ChannelID: "ch-1",
		Message:   "hello",
		Type:      "custom_zoom",
		RootID:    "root-1",
		FileIDs:   []string{"f1"},
	})
	require.NoError(t, err)
	require.Equal(t, "CreatePost", stub.seenRPC)
	require.Equal(t, "actor-tok-1", stub.seenToken)
	require.Equal(t, "p-1", p.ID)
	require.Equal(t, "custom_zoom", p.Type)
	require.Equal(t, "root-1", p.RootID)
	require.Equal(t, []string{"f1"}, p.FileIDs)

	// Streaming FilesReadContent reassembles chunks.
	data, err := cli.FilesReadContent(context.Background(), "file-1")
	require.NoError(t, err)
	require.Equal(t, []byte("chunk-1-chunk-2"), data)

	// Canonical gRPC PermissionDenied error.
	err = cli.DeletePost(context.Background(), "", "p-1")
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "scope denied")

	stub.ownConfig = `{"token":"real-value"}`
	cfg, err := cli.GetOwnPluginConfig(context.Background(), "")
	require.NoError(t, err)
	require.Equal(t, map[string]any{"token": "real-value"}, cfg)

	stub.ownConfig = `{"token":"` + maskedSetting + `"}`
	_, err = cli.GetOwnPluginConfig(context.Background(), "")
	require.ErrorContains(t, err, `masked value for the setting "token"`)
}
