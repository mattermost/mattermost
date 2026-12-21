// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// SpawnTokenMetadataKey is the gRPC metadata key carrying the per-spawn 256-bit
	// authentication token exchanged over MM_PLUGIN_AUTH_FD in Mode 3 UDS.
	SpawnTokenMetadataKey = "x-mm-spawn-token"

	// EnvAuthFD names the inherited file descriptor (typically "3") from which a Mode 3
	// child process reads its 256-bit spawn token.
	EnvAuthFD = "MM_PLUGIN_AUTH_FD"

	maxSpawnTokenReadBytes = 512
)

// GenerateSpawnToken generates a cryptographically random 256-bit hex-encoded spawn token.
func GenerateSpawnToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("sdk: generate spawn token: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// GenerateSpawnID generates a short random 8-hex-char spawn identifier used to make
// Mode 3 UDS socket paths unique across overlapping plugin spawns.
func GenerateSpawnID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", os.Getpid())
	}
	return hex.EncodeToString(b[:])
}

// SocketPathForPluginSpawn constructs a short UDS path guaranteed <= 108 bytes that
// includes spawnID so overlapping crash/restart spawns of the same plugin never alias.
func SocketPathForPluginSpawn(baseDir, dnsSlug, spawnID string) string {
	if spawnID == "" {
		return SocketPathForPlugin(baseDir, dnsSlug)
	}
	candidate := filepath.Join(baseDir, fmt.Sprintf("p-%s-%s.sock", dnsSlug, spawnID))
	if len(candidate) <= MaxUDSSocketPathBytes {
		return candidate
	}
	h := sha256.Sum256([]byte(baseDir + ":" + dnsSlug + ":" + spawnID))
	return filepath.Join(os.TempDir(), "mm-"+hex.EncodeToString(h[:8])+"-"+spawnID+".sock")
}

// ReadSpawnTokenFromEnv reads and closes the inherited file descriptor named by
// MM_PLUGIN_AUTH_FD. Returns ("", nil) when MM_PLUGIN_AUTH_FD is unset.
func ReadSpawnTokenFromEnv() (string, error) {
	raw := strings.TrimSpace(os.Getenv(EnvAuthFD))
	if raw == "" {
		return "", nil
	}
	fd, err := strconv.Atoi(raw)
	if err != nil || fd < 3 {
		return "", fmt.Errorf("sdk: invalid %s=%q", EnvAuthFD, raw)
	}
	f := os.NewFile(uintptr(fd), "mm-plugin-auth-fd")
	if f == nil {
		return "", fmt.Errorf("sdk: invalid file descriptor %d for %s", fd, EnvAuthFD)
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxSpawnTokenReadBytes))
	if err != nil {
		return "", fmt.Errorf("sdk: read %s (fd=%d): %w", EnvAuthFD, fd, err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", fmt.Errorf("sdk: empty spawn token read from %s (fd=%d)", EnvAuthFD, fd)
	}
	return token, nil
}

// ValidateSpawnToken checks whether incoming gRPC metadata contains expectedToken using
// constant-time comparison. If expectedToken is empty, validation is a no-op.
func ValidateSpawnToken(ctx context.Context, expectedToken string) error {
	if expectedToken == "" {
		return nil
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "pluginv2: missing spawn token metadata")
	}
	vals := md.Get(SpawnTokenMetadataKey)
	if len(vals) == 0 {
		return status.Error(codes.Unauthenticated, "pluginv2: missing spawn token")
	}
	if subtle.ConstantTimeCompare([]byte(vals[0]), []byte(expectedToken)) != 1 {
		return status.Error(codes.Unauthenticated, "pluginv2: invalid spawn token")
	}
	return nil
}

// SpawnTokenUnaryClientInterceptor attaches the Mode 3 spawn token to outgoing unary RPCs.
func SpawnTokenUnaryClientInterceptor(token string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if token != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, SpawnTokenMetadataKey, token)
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// SpawnTokenStreamClientInterceptor attaches the Mode 3 spawn token to outgoing stream RPCs.
func SpawnTokenStreamClientInterceptor(token string) grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		if token != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, SpawnTokenMetadataKey, token)
		}
		return streamer(ctx, desc, cc, method, opts...)
	}
}

// PeerCredListener wraps a Unix domain socket net.Listener and enforces kernel-level
// peer credential verification (SO_PEERCRED on Linux) on every Accept().
type PeerCredListener struct {
	net.Listener
	allowedUID int
	allowedPID atomic.Int32 // >0 requires exact PID, 0 allows any PID with allowedUID, -1 waits for pidReady

	pidReadyOnce sync.Once
	pidReady     chan struct{}
	pidCanceled  atomic.Bool

	rejected atomic.Int64
}

// WrapUDSPeerCredListener wraps ln so Accept rejects peers whose UID does not match
// allowedUID or (when allowedPID > 0) whose PID does not match allowedPID.
func WrapUDSPeerCredListener(ln net.Listener, allowedUID int, allowedPID int32) *PeerCredListener {
	l := &PeerCredListener{
		Listener:   ln,
		allowedUID: allowedUID,
		pidReady:   make(chan struct{}),
	}
	l.allowedPID.Store(allowedPID)
	l.pidReadyOnce.Do(func() { close(l.pidReady) })
	return l
}

// NewPendingPIDPeerCredListener wraps ln and holds Accept until SetAllowedPID is called
// (after cmd.Start() returns the child PID) or CancelPendingPID is called on start failure.
// This eliminates any race window between fork/exec and the child's first UDS connect.
func NewPendingPIDPeerCredListener(ln net.Listener, allowedUID int) *PeerCredListener {
	l := &PeerCredListener{
		Listener:   ln,
		allowedUID: allowedUID,
		pidReady:   make(chan struct{}),
	}
	l.allowedPID.Store(-1)
	return l
}

// SetAllowedPID publishes the exact child PID allowed to connect and unblocks any pending Accept.
func (l *PeerCredListener) SetAllowedPID(pid int32) {
	if l == nil {
		return
	}
	l.allowedPID.Store(pid)
	l.pidReadyOnce.Do(func() { close(l.pidReady) })
}

// CancelPendingPID unblocks any pending Accept when child startup fails.
func (l *PeerCredListener) CancelPendingPID() {
	if l == nil {
		return
	}
	l.pidCanceled.Store(true)
	l.pidReadyOnce.Do(func() { close(l.pidReady) })
}

// RejectedCount returns the number of UDS connections rejected due to peer credential mismatch.
func (l *PeerCredListener) RejectedCount() int64 {
	if l == nil {
		return 0
	}
	return l.rejected.Load()
}

func (l *PeerCredListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if l.allowedPID.Load() < 0 {
			<-l.pidReady
			if l.pidCanceled.Load() {
				_ = conn.Close()
				return nil, net.ErrClosed
			}
		}
		wantPID := l.allowedPID.Load()
		if verifyErr := verifyUnixPeerCred(conn, l.allowedUID, wantPID); verifyErr != nil {
			l.rejected.Add(1)
			_ = conn.Close()
			if errors.Is(verifyErr, net.ErrClosed) {
				return nil, verifyErr
			}
			continue
		}
		return conn, nil
	}
}
