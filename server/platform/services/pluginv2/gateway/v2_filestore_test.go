// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"io"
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

type fakeStreamingFilestoreBackend struct {
	*fakeFilestoreBackend
	streamCalled bool
	closed       bool
}

func (f *fakeStreamingFilestoreBackend) FilesReadContentStream(_ context.Context, _ string, req *V2FilesReadContentRequest) (io.ReadCloser, error) {
	f.streamCalled = true
	return &trackingReadCloser{
		Reader: bytes.NewReader(f.files[req.FileID]),
		onClose: func() {
			f.closed = true
		},
	}, nil
}

type trackingReadCloser struct {
	io.Reader
	onClose func()
}

func (t *trackingReadCloser) Close() error {
	if t.onClose != nil {
		t.onClose()
	}
	return nil
}

func TestFilestoreStream_EndToEndAndSizeCap(t *testing.T) {
	const pluginID = "com.mattermost.legal-hold"
	payload := bytes.Repeat([]byte("A"), 200*1024) // > 3x 64 KiB chunks

	scoped := contract.NewScopedGateway(nil, nil, nil, nil)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"files:read_all_bypass_membership": {},
		},
	})
	backend := &fakeStreamingFilestoreBackend{
		fakeFilestoreBackend: &fakeFilestoreBackend{
			scoped: scoped,
			stored: map[string][]byte{},
			files:  map[string][]byte{"f-big": payload},
		},
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	srv := NewMode3V2GatewayGRPCServer(pluginID, scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	// 1. Streaming reader pulls all chunks via FilesReadContentStream and closes backend reader.
	rc, err := cli.FilesReadContentStream(ctx, "f-big")
	require.NoError(t, err)
	got, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.True(t, backend.streamCalled)
	assert.True(t, backend.closed)
	assert.Equal(t, payload, got)

	// 2. FilesReadContentWithLimit rejects payloads exceeding maxBytes.
	_, err = cli.FilesReadContentWithLimit(ctx, "f-big", 1024)
	require.Error(t, err)
	assert.ErrorIs(t, err, sdk.ErrFileSizeLimitExceeded)
}
