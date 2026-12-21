// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

type fakeWranglerBackend struct {
	V2CoreBackend
	allowedUsers map[string]bool
	files        map[string][]byte
}

func (f *fakeWranglerBackend) GetPostThread(_ context.Context, _ string, req *V2GetPostThreadRequest) (*V2PostsListResponse, error) {
	return &V2PostsListResponse{
		Posts: []*V2Post{
			{ID: req.PostID, ChannelID: "ch1", Message: "root"},
			{ID: "reply-1", ChannelID: "ch1", RootID: req.PostID, Message: "reply"},
		},
	}, nil
}

func (f *fakeWranglerBackend) GetPostsForChannel(_ context.Context, _ string, req *V2GetPostsForChannelRequest) (*V2PostsListResponse, error) {
	return &V2PostsListResponse{
		Posts: []*V2Post{
			{ID: fmt.Sprintf("p-%d-%d", req.Page, req.PerPage), ChannelID: req.ChannelID, Message: "msg"},
		},
	}, nil
}

func (f *fakeWranglerBackend) GetFile(_ context.Context, _ string, req *V2GetFileRequest) (*V2GetFileResponse, error) {
	if !f.allowedUsers[req.UserID] {
		return nil, fmt.Errorf("%w: user %q cannot read file %q", contract.ErrScopeDenied, req.UserID, req.FileID)
	}
	return &V2GetFileResponse{Data: f.files[req.FileID]}, nil
}

func TestWranglerRPCs_ThreadChannelPostsAndActorScopedGetFile(t *testing.T) {
	pluginID := "com.mattermost.wrangler"
	scoped := contract.NewScopedGateway(nil, nil, nil, nil)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"posts:read": {},
			"files:read": {},
		},
	})

	backend := &fakeWranglerBackend{
		allowedUsers: map[string]bool{"u-member": true},
		files:        map[string][]byte{"f1": []byte("attachment-bytes")},
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := NewMode3V2GatewayGRPCServer(pluginID, scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	thread, err := cli.GetPostThread(ctx, "", "root-1")
	require.NoError(t, err)
	require.Len(t, thread, 2)
	assert.Equal(t, "root-1", thread[0].ID)
	assert.Equal(t, "root-1", thread[1].RootID)

	chPosts, err := cli.GetPostsForChannel(ctx, "", "ch-1", 0, 25)
	require.NoError(t, err)
	require.Len(t, chPosts, 1)
	assert.Equal(t, "p-0-25", chPosts[0].ID)

	// Actor-scoped GetFile succeeds for channel member.
	data, err := cli.GetFile(ctx, "", "f1", "u-member")
	require.NoError(t, err)
	assert.Equal(t, []byte("attachment-bytes"), data)

	// Actor-scoped GetFile fails closed for non-member.
	_, err = cli.GetFile(ctx, "", "f1", "u-outsider")
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}
