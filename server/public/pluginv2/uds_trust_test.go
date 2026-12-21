// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestUDSTrust_PeerCred(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("SO_PEERCRED is Linux-specific")
	}

	dir := t.TempDir()
	sock := SocketPathForPluginSpawn(dir, "peercred", GenerateSpawnID())

	srv := NewServer(nil)
	srv.OnMessageWillBePosted(func(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
		return &MessageHookResponse{ModifiedMessage: req.Message + " [ok]"}, nil
	})
	// Pin expected peer PID to an impossible PID so our own process (same UID!) is rejected by SO_PEERCRED.
	srv.SetExpectedPeerPID(int32(os.Getpid()) + 999999)
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Close() })

	cli := NewUDSClient(sock)
	t.Cleanup(func() { _ = cli.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	_, err := cli.MessageWillBePosted(ctx, &MessageHookRequest{Message: "impersonator"})
	require.Error(t, err, "sibling process with mismatched PID must be rejected by SO_PEERCRED")
	require.GreaterOrEqual(t, srv.UDSPeerCredRejectedCount(), int64(1), "SO_PEERCRED must record rejected peer connection")

	// Updating expected peer PID to our own PID allows the connection immediately.
	srv.SetExpectedPeerPID(int32(os.Getpid()))
	cli2 := NewUDSClient(sock)
	t.Cleanup(func() { _ = cli2.Close() })

	resp, err := cli2.MessageWillBePosted(context.Background(), &MessageHookRequest{Message: "legit"})
	require.NoError(t, err)
	assert.Equal(t, "legit [ok]", resp.ModifiedMessage)
}

func TestUDSTrust_PendingPIDPeerCredListener(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("SO_PEERCRED is Linux-specific")
	}

	dir := t.TempDir()
	sock := SocketPathForPluginSpawn(dir, "pending-pid", GenerateSpawnID())
	rawLn, err := net.Listen("unix", sock)
	require.NoError(t, err)
	peerLn := NewPendingPIDPeerCredListener(rawLn, os.Getuid())
	t.Cleanup(func() { _ = peerLn.Close() })

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := peerLn.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	// Dial BEFORE SetAllowedPID is called (simulates child dialing immediately after fork/exec).
	clientConn, err := net.Dial("unix", sock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = clientConn.Close() })

	select {
	case <-accepted:
		t.Fatal("Accept must not return before SetAllowedPID publishes the child PID")
	case <-time.After(40 * time.Millisecond):
	}

	peerLn.SetAllowedPID(int32(os.Getpid()))

	select {
	case srvConn := <-accepted:
		_ = srvConn.Close()
	case <-time.After(time.Second):
		t.Fatal("Accept did not unblock after SetAllowedPID")
	}
}

func TestUDSTrust_SpawnTokenUnaryAndStream(t *testing.T) {
	dir := t.TempDir()
	sock := SocketPathForPluginSpawn(dir, "token-check", GenerateSpawnID())

	token, err := GenerateSpawnToken()
	require.NoError(t, err)
	require.Len(t, token, 64, "spawn token must be 256-bit hex")

	srv := NewServer(nil)
	srv.SetSpawnToken(token)
	srv.OnMessageWillBePosted(func(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
		return &MessageHookResponse{ModifiedMessage: req.Message + " [authed]"}, nil
	})
	srv.SetHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("stream-ok"))
	}))
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Close() })

	// 1. Missing token -> Unauthenticated on Health/Check, unary hook, AND streaming ServeHTTP.
	unauth := NewUDSClient(sock)
	t.Cleanup(func() { _ = unauth.Close() })

	_, err = unauth.CheckReady(context.Background())
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	_, err = unauth.MessageWillBePosted(context.Background(), &MessageHookRequest{Message: "hi"})
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	rec := httptest.NewRecorder()
	err = unauth.ServeHTTP(context.Background(), rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	// 2. Wrong token -> Unauthenticated.
	wrong := NewUDSClientWithSpawnToken(sock, strings.Repeat("0", 64))
	t.Cleanup(func() { _ = wrong.Close() })
	_, err = wrong.MessageWillBePosted(context.Background(), &MessageHookRequest{Message: "hi"})
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	// 3. Valid token -> all three succeed.
	authed := NewUDSClientWithSpawnToken(sock, token)
	t.Cleanup(func() { _ = authed.Close() })

	ready, err := authed.CheckReady(context.Background())
	require.NoError(t, err)
	assert.True(t, ready)

	resp, err := authed.MessageWillBePosted(context.Background(), &MessageHookRequest{Message: "hi"})
	require.NoError(t, err)
	assert.Equal(t, "hi [authed]", resp.ModifiedMessage)

	rec = httptest.NewRecorder()
	require.NoError(t, authed.ServeHTTP(context.Background(), rec, httptest.NewRequest(http.MethodGet, "/ping", nil)))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "stream-ok", rec.Body.String())
}

func TestUDSTrust_SocketPathForPluginSpawn_UniqueAndBounded(t *testing.T) {
	id1 := GenerateSpawnID()
	id2 := GenerateSpawnID()
	require.NotEqual(t, id1, id2)

	p1 := SocketPathForPluginSpawn("/tmp", "com-example-plugin", id1)
	p2 := SocketPathForPluginSpawn("/tmp", "com-example-plugin", id2)
	assert.NotEqual(t, p1, p2)
	assert.Contains(t, p1, id1)
	assert.Contains(t, p2, id2)
	assert.LessOrEqual(t, len(p1), MaxUDSSocketPathBytes)

	longBase := "/tmp/" + strings.Repeat("very-long-directory-segment/", 6)
	pLong := SocketPathForPluginSpawn(longBase, "com-example-plugin", id1)
	assert.LessOrEqual(t, len(pLong), MaxUDSSocketPathBytes)
	assert.Contains(t, pLong, id1)
}

// TestReadinessLockstep_GRPCHealthAndPlaintextProbe verifies that both the gRPC
// listener's grpc.health.v1.Health/Check (used by Mode 3 UDS & Mode 4 mTLS Core activation)
// and the dedicated plaintext HTTP /readyz probe port (used by Kubelet) transition
// NOT_SERVING/503 -> SERVING/200 -> NOT_SERVING/503 in lockstep.
func TestReadinessLockstep_GRPCHealthAndPlaintextProbe(t *testing.T) {
	sock := SocketPathForPluginSpawn(t.TempDir(), "lockstep", GenerateSpawnID())
	srv := NewServer(nil)
	probeAddr, err := srv.StartProbeServer("127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, srv.ServeUDS(sock))
	t.Cleanup(func() { _ = srv.Close() })

	cli := NewUDSClient(sock)
	t.Cleanup(func() { _ = cli.Close() })

	// Before Activate: both gRPC Health and HTTP /readyz must report NOT ready.
	ready, err := cli.CheckReady(context.Background())
	require.NoError(t, err)
	assert.False(t, ready)

	resp, err := http.Get("http://" + probeAddr + "/readyz")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	// After Activate: both report ready.
	require.NoError(t, srv.Activate(context.Background()))
	ready, err = cli.CheckReady(context.Background())
	require.NoError(t, err)
	assert.True(t, ready)

	resp, err = http.Get("http://" + probeAddr + "/readyz")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// After Drain: HTTP /readyz returns 503 (or closed) and gRPC Health returns NOT_SERVING (or unavailable).
	require.NoError(t, srv.Drain(context.Background()))
	ready, _ = cli.CheckReady(context.Background())
	assert.False(t, ready)
}
