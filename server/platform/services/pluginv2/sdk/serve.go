// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
)

const MaxUDSSocketPathBytes = 107 // Linux sockaddr_un.sun_path is 108 bytes incl. NUL (GC5 #3).

var ErrSocketPathTooLong = errors.New("sdk: UDS socket path must be < 108 bytes")

// HookHandler processes an inbound v2 hook invocation and honors ctx cancellation on deadline.
type HookHandler func(ctx context.Context, method string, payload []byte) ([]byte, error)

// Server is the dual-mode Plugin v2 Go SDK server: the exact same binary serves over
// Linux UDS (Mode 3) and Kubernetes :8443 mTLS (Mode 4) (GC5 #1).
type Server struct {
	handler HookHandler
	srv     *http.Server
	ln      net.Listener
}

func NewServer(handler HookHandler) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/hook/", func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[len("/v2/hook/"):]
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out, err := handler(r.Context(), method, body)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				status = http.StatusGatewayTimeout
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(out)
	})
	return &Server{
		handler: handler,
		srv: &http.Server{
			Handler:           mux,
			ReadHeaderTimeout: 10 * time.Second,
		},
	}
}

// SocketPathForPlugin constructs a short deterministic UDS path guaranteed < 108 bytes,
// hashing baseDir if needed for long tarball fallback paths (GC5 #3).
func SocketPathForPlugin(baseDir, dnsSlug string) string {
	candidate := filepath.Join(baseDir, fmt.Sprintf("p-%s.sock", dnsSlug))
	if len(candidate) <= MaxUDSSocketPathBytes {
		return candidate
	}
	h := sha256.Sum256([]byte(baseDir + ":" + dnsSlug))
	return filepath.Join(os.TempDir(), "mm-"+hex.EncodeToString(h[:8])+".sock")
}

// ServeUDS starts the server on a Mode 3 Linux Unix Domain Socket with 0600 permissions.
func (s *Server) ServeUDS(socketPath string) error {
	if len(socketPath) > MaxUDSSocketPathBytes {
		return fmt.Errorf("%w: len=%d path=%q", ErrSocketPathTooLong, len(socketPath), socketPath)
	}
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(socketPath, 0600); err != nil {
		_ = ln.Close()
		return err
	}
	s.ln = ln
	go func() { _ = s.srv.Serve(ln) }()
	return nil
}

// ServeMTLS starts the same server over Mode 4 Kubernetes :8443 mTLS.
func (s *Server) ServeMTLS(addr string, reloader *mtls.CertReloader) (string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	s.ln = ln
	s.srv.TLSConfig = reloader.ServerTLSConfig()
	go func() { _ = s.srv.ServeTLS(ln, "", "") }()
	return ln.Addr().String(), nil
}

func (s *Server) Close() error {
	if s.srv != nil {
		return s.srv.Close()
	}
	return nil
}

// UDSClient invokes a Mode 3 plugin over its Unix Domain Socket, propagating request deadlines.
type UDSClient struct {
	httpClient *http.Client
}

func NewUDSClient(socketPath string) *UDSClient {
	return &UDSClient{
		httpClient: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", socketPath)
				},
				MaxIdleConns:        256,
				MaxIdleConnsPerHost: 256,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

func (c *UDSClient) Call(ctx context.Context, method string, payload []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://uds/v2/hook/"+method, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("uds status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}
