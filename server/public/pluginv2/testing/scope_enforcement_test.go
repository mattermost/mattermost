// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdktest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

type noopPlugin struct{}

func TestHarness_RejectsUndeclaredScope(t *testing.T) {
	h := NewHarness(t, &noopPlugin{}, WithDeclaredScopes("config:site"))
	h.Gateway.Posts["p1"] = &pb.PostResponse{Id: "p1", ChannelId: "c1", Message: "hi"}

	// Declared scope succeeds.
	_, err := h.Runtime.Gateway.GetServerVersion(context.Background())
	require.NoError(t, err)

	_, _, err = h.Runtime.Gateway.KVGet(context.Background(), "k")
	require.NoError(t, err, "KV needs no declared scope")

	// Undeclared scope (posts:read) is rejected with PermissionDenied.
	_, err = h.Runtime.Gateway.GetPost(context.Background(), "", "p1")
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "posts:read")
}
