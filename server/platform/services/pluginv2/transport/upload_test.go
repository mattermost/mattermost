// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
)

// uploadClient returns a client for one replica per config.
func uploadClient(t *testing.T, replicas ...BridgeServerConfig) *BridgeClient {
	t.Helper()
	ca, err := mtls.GenerateInternalCA("test", time.Hour)
	require.NoError(t, err)
	reloader := func(name string) *mtls.CertReloader {
		cert, key, err := ca.IssueLeafCert(name, time.Hour, net.ParseIP("127.0.0.1"))
		require.NoError(t, err)
		dir := t.TempDir()
		require.NoError(t, mtls.WriteCertDir(dir, cert, key, ca.CertPEM))
		r, err := mtls.NewCertReloader(dir)
		require.NoError(t, err)
		t.Cleanup(func() { _ = r.Close() })
		return r
	}
	serverTLS := reloader("plugin").ServerTLSConfig()
	var addrs []string
	for _, cfg := range replicas {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(serverTLS)))
		pb.RegisterBridgeServiceServer(srv, NewBridgeGRPCService(cfg))
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(srv.Stop)
		addrs = append(addrs, ln.Addr().String())
	}
	resolver := NewEndpointResolver(ResolverConfig{Mode: ModeEndpointSlice})
	t.Cleanup(resolver.Close)
	resolver.UpdateEndpoints(addrs)
	client := NewBridgeClient("com.example.upload", "plugin", reloader("core"), resolver)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestFileWillBeUploadedStreamsBothWays(t *testing.T) {
	large := bytes.Repeat([]byte("0123456789abcdef"), 2<<20) // 32 MiB, more than gRPC buffers

	for name, tc := range map[string]struct {
		handler UploadHandler
		want    []byte
	}{
		"reads the file and changes nothing": {
			handler: func(_ context.Context, _ []byte, file io.Reader, _ io.Writer) ([]byte, error) {
				got, err := io.ReadAll(file)
				if err == nil && !bytes.Equal(got, large) {
					err = errors.New("the file changed on the way")
				}
				return []byte("ok"), err
			},
		},
		"does not read the file": {
			handler: func(context.Context, []byte, io.Reader, io.Writer) ([]byte, error) { return []byte("ok"), nil },
		},
		"reads the start only": {
			handler: func(_ context.Context, _ []byte, file io.Reader, _ io.Writer) ([]byte, error) {
				_, err := io.ReadFull(file, make([]byte, 512))
				return []byte("ok"), err
			},
		},
		"writes while it reads": {
			handler: func(_ context.Context, _ []byte, file io.Reader, replacement io.Writer) ([]byte, error) {
				_, err := io.Copy(replacement, file)
				return []byte("ok"), err
			},
			want: large,
		},
		"writes before it reads": {
			handler: func(_ context.Context, _ []byte, file io.Reader, replacement io.Writer) ([]byte, error) {
				if _, err := replacement.Write(large); err != nil {
					return nil, err
				}
				_, err := io.Copy(io.Discard, file)
				return []byte("ok"), err
			},
			want: large,
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := uploadClient(t, BridgeServerConfig{UploadHandler: func(ctx context.Context, arguments []byte, file io.Reader, replacement io.Writer) ([]byte, error) {
				if string(arguments) != "arguments" {
					return nil, errors.New("wrong arguments")
				}
				return tc.handler(ctx, arguments, file, replacement)
			}})
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			var replacement bytes.Buffer
			result, err := client.FileWillBeUploaded(ctx, []byte("arguments"), bytes.NewReader(large), &replacement, func() {})
			require.NoError(t, err)
			require.Equal(t, "ok", string(result))
			require.True(t, bytes.Equal(tc.want, replacement.Bytes()))
		})
	}
}

func TestFileWillBeUploadedFailures(t *testing.T) {
	copyFile := func(_ context.Context, _ []byte, file io.Reader, replacement io.Writer) ([]byte, error) {
		_, err := io.Copy(replacement, file)
		return []byte("ok"), err
	}
	upload := func(client *BridgeClient, file io.Reader) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		var replacement bytes.Buffer
		_, err := client.FileWillBeUploaded(ctx, nil, file, &replacement, func() {})
		return replacement.String(), err
	}

	t.Run("a replica that is not active is passed over before the file is read", func(t *testing.T) {
		client := uploadClient(t, BridgeServerConfig{OnStart: func(string) bool { return false }}, BridgeServerConfig{UploadHandler: copyFile})
		for range 4 {
			got, err := upload(client, strings.NewReader("data"))
			require.NoError(t, err)
			require.Equal(t, "data", got)
		}
	})

	t.Run("the plugin fails", func(t *testing.T) {
		client := uploadClient(t, BridgeServerConfig{UploadHandler: func(context.Context, []byte, io.Reader, io.Writer) ([]byte, error) {
			return nil, errors.New("plugin is broken")
		}})
		_, err := upload(client, strings.NewReader("data"))
		require.ErrorContains(t, err, "plugin is broken")
	})

	t.Run("the file cannot be read to its end", func(t *testing.T) {
		result := make(chan error, 1)
		client := uploadClient(t, BridgeServerConfig{UploadHandler: func(_ context.Context, _ []byte, file io.Reader, _ io.Writer) ([]byte, error) {
			_, err := io.ReadAll(file)
			result <- err
			return []byte("ok"), nil
		}})
		broken := errors.New("the browser went away")
		_, err := upload(client, io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken)))
		require.ErrorIs(t, err, broken)
		require.Error(t, <-result, "the plugin must not take half a file for a whole one")
	})
}
