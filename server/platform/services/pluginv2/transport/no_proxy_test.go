// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport_test

import (
	"context"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

const internalAddress = "mm-core-gateway.mattermost.invalid:8444"

var internalCalls = map[string]func(ctx context.Context, tls *mtls.CertReloader) error{
	"plain gRPC": func(ctx context.Context, _ *mtls.CertReloader) error {
		conn, err := grpc.NewClient("passthrough:///"+internalAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer conn.Close()
		_, err = pb.NewBridgeServiceClient(conn).Implemented(ctx, &pb.EmptyRequest{})
		return err
	},
	"runner to Core": func(ctx context.Context, tls *mtls.CertReloader) error {
		client := gateway.NewClient("https://"+internalAddress, "core", tls)
		defer client.Close()
		_, err := client.CallLegacyAPI(ctx, "GetConfig", nil)
		return err
	},
	"Core to runner": func(ctx context.Context, tls *mtls.CertReloader) error {
		resolver := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
		defer resolver.Close()
		resolver.UpdateEndpoints([]string{internalAddress})
		client := transport.NewBridgeClient("p", "plugin", tls, resolver)
		defer client.Close()
		_, err := client.Implemented(ctx)
		return err
	},
	"v2 plugin to Core": func(ctx context.Context, tls *mtls.CertReloader) error {
		client := sdk.NewMTLSGatewayClient("https://"+internalAddress, "core", tls)
		defer client.Close()
		_, err := client.GetConfig(ctx)
		return err
	},
	"Core to v2 plugin": func(ctx context.Context, tls *mtls.CertReloader) error {
		client := sdk.NewMTLSPluginClient(internalAddress, "plugin", tls)
		defer client.Close()
		_, err := client.GetImplemented(ctx)
		return err
	},
}

func TestInternalConnectionsIgnoreTheProxy(t *testing.T) {
	const childEnv = "NO_PROXY_TEST_CALL"
	if name := os.Getenv(childEnv); name != "" {
		ca, err := mtls.GenerateInternalCA("test", time.Hour)
		require.NoError(t, err)
		cert, key, err := ca.IssueLeafCert("client", time.Hour)
		require.NoError(t, err)
		dir := t.TempDir()
		require.NoError(t, mtls.WriteCertDir(dir, cert, key, ca.CertPEM))
		reloader, err := mtls.NewCertReloader(dir)
		require.NoError(t, err)
		defer reloader.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		require.Error(t, internalCalls[name](ctx, reloader))
		return
	}

	for name := range internalCalls {
		t.Run(name, func(t *testing.T) {
			proxy, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer proxy.Close()
			contacted := make(chan struct{}, 100)
			go func() {
				for {
					conn, acceptErr := proxy.Accept()
					if acceptErr != nil {
						return
					}
					contacted <- struct{}{}
					conn.Close()
				}
			}()

			// Go reads the proxy from the environment only once per process.
			cmd := exec.Command(os.Args[0], "-test.run=^TestInternalConnectionsIgnoreTheProxy$")
			cmd.Env = append(os.Environ(), childEnv+"="+name, "HTTPS_PROXY=http://"+proxy.Addr().String(), "NO_PROXY=", "no_proxy=")
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			if name == "plain gRPC" {
				require.NotEmpty(t, contacted, "gRPC uses the proxy unless it is told not to")
			} else {
				require.Empty(t, contacted)
			}
		})
	}
}
