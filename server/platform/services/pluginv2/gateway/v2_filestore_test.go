// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"net"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

type fakeFilestoreBackend struct {
	V2CoreBackend
	scoped *contract.ScopedGateway
	mu     sync.Mutex
	stored map[string][]byte
	files  map[string][]byte
}

func (f *fakeFilestoreBackend) FilesWritePrefix(_ context.Context, pluginID string, req *V2FilesWritePrefixRequest) (*V2FilesWritePrefixResponse, error) {
	cleaned, err := f.scoped.ValidateFilestorePath(pluginID, req.Path)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	if f.stored == nil {
		f.stored = map[string][]byte{}
	}
	f.stored[cleaned] = append([]byte(nil), req.Data...)
	f.mu.Unlock()
	return &V2FilesWritePrefixResponse{Path: cleaned, BytesWritten: int64(len(req.Data))}, nil
}

func (f *fakeFilestoreBackend) FilesReadContent(_ context.Context, _ string, req *V2FilesReadContentRequest) (*V2FilesReadContentResponse, error) {
	return &V2FilesReadContentResponse{Data: f.files[req.FileID]}, nil
}

func TestFilestoreWritePrefix_FilesReadContent_AndNoUnsanitizedConfig(t *testing.T) {
	pluginID := "com.mattermost.legal-hold"
	scoped := contract.NewScopedGateway(nil, nil, nil, nil)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"files:write_prefix":               {},
			"files:read_all_bypass_membership": {},
		},
		AllowedFilestorePrefixes: []string{"legal-hold/"},
	})

	backend := &fakeFilestoreBackend{
		scoped: scoped,
		files:  map[string][]byte{"f-99": []byte("evidence-blob")},
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := NewMode3V2GatewayGRPCServer(pluginID, scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	// 1. Write inside declared prefix succeeds.
	resp, err := cli.FilesWritePrefix(ctx, "legal-hold/2026/export.zip", []byte("zip-bytes"))
	require.NoError(t, err)
	assert.Equal(t, "legal-hold/2026/export.zip", resp.Path)
	assert.Equal(t, int64(len("zip-bytes")), resp.BytesWritten)
	assert.Equal(t, []byte("zip-bytes"), backend.stored["legal-hold/2026/export.zip"])

	// 2. Writes outside declared prefix or with traversal are rejected with PermissionDenied.
	for _, badPath := range []string{
		"other-plugin/export.zip",
		"legal-hold/../secret.key",
		"/legal-hold/export.zip",
		"legal-hold/",
	} {
		_, err := cli.FilesWritePrefix(ctx, badPath, []byte("x"))
		require.Error(t, err, "path=%q", badPath)
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
	}

	// 3. Privileged FilesReadContent succeeds over gRPC server-streaming when granted files:read_all_bypass_membership.
	data, err := cli.FilesReadContent(ctx, "f-99")
	require.NoError(t, err)
	assert.Equal(t, []byte("evidence-blob"), data)

	// 4. GetUnsanitizedConfig remains strictly absent from RPCScopeTable and protobuf service.
	_, exists := contract.RPCScopeTable["GetUnsanitizedConfig"]
	assert.False(t, exists, "GetUnsanitizedConfig must stay absent")
}
