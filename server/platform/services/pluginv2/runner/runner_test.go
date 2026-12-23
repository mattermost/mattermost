// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

type healthTarget struct {
	http.Handler
	check atomic.Pointer[func() error]
}

func (*healthTarget) OnActivate(context.Context) error { return nil }
func (*healthTarget) OnDeactivate() error              { return nil }
func (*healthTarget) HandleBridgeCall(_ context.Context, _ string, payload []byte) ([]byte, error) {
	return payload, nil
}

func (h *healthTarget) PerformHealthCheck() error {
	if check := h.check.Load(); check != nil {
		return (*check)()
	}
	return nil
}

// startRunner runs r with a Core that allows everything.
func startRunner(t *testing.T, r *runner.Runner) (stopped chan error) {
	t.Helper()
	core := &answerCore{answer: func(string, int) (transport.RunnerAnswer, error) { return yes, nil }}
	stopped = make(chan error, 1)
	go func() { stopped <- r.Run(t.Context(), core, "") }()
	return stopped
}

// activate returns when the plugin is active, or why it is not.
func activate(t *testing.T, r *runner.Runner) error {
	t.Helper()
	stopped := startRunner(t, r)
	for httpGetStatus(t, "http://"+r.ProbeAddr()+"/readyz") != http.StatusOK {
		select {
		case err := <-stopped:
			return err
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

func startHealthRunner(t *testing.T, h *v1TestHarness, target *healthTarget) (*runner.Runner, chan error) {
	t.Helper()
	target.Handler = http.NotFoundHandler()
	r := runner.NewRunner(runner.Config{
		TLSAddr:        "127.0.0.1:0",
		ProbeAddr:      "127.0.0.1:0",
		Reloader:       h.pluginRel,
		CoreSAN:        h.coreSAN,
		Target:         target,
		HealthInterval: 20 * time.Millisecond,
		HealthTimeout:  100 * time.Millisecond,
	})
	require.NoError(t, r.Start())
	t.Cleanup(func() { _ = r.Drain(context.Background()) })
	stopped := startRunner(t, r)
	require.Eventually(t, func() bool { return httpGetStatus(t, "http://"+r.ProbeAddr()+"/readyz") == http.StatusOK }, 5*time.Second, 10*time.Millisecond)
	return r, stopped
}

func TestRunnerIsUnhealthyWhenThePluginStopped(t *testing.T) {
	hung := make(chan struct{})
	t.Cleanup(func() { close(hung) })
	for name, check := range map[string]func() error{
		"the plugin died":  func() error { return errors.New("connection is shut down") },
		"the plugin hangs": func() error { <-hung; return nil },
	} {
		t.Run(name, func(t *testing.T) {
			h := newV1TestHarness(t, "com.example.health", newFakeCoreAPI("https://mm.example.test", nil))
			target := &healthTarget{}
			r, stopped := startHealthRunner(t, h, target)
			probes := "http://" + r.ProbeAddr()

			conn, err := grpc.NewClient(r.TLSAddr(), grpc.WithTransportCredentials(credentials.NewTLS(h.coreRel.ClientTLSConfig(h.pluginSAN))))
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()
			grpcHealth := func() grpc_health_v1.HealthCheckResponse_ServingStatus {
				resp, err := grpc_health_v1.NewHealthClient(conn).Check(t.Context(), &grpc_health_v1.HealthCheckRequest{})
				require.NoError(t, err)
				return resp.Status
			}

			time.Sleep(100 * time.Millisecond)
			require.Equal(t, http.StatusOK, httpGetStatus(t, probes+"/livez"))
			require.Equal(t, http.StatusOK, httpGetStatus(t, probes+"/readyz"))
			require.Equal(t, grpc_health_v1.HealthCheckResponse_SERVING, grpcHealth())

			target.check.Store(&check)
			require.ErrorContains(t, wait(t, stopped), "the plugin stopped working")
			require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, probes+"/livez"))
			require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, probes+"/readyz"))
			require.Equal(t, grpc_health_v1.HealthCheckResponse_NOT_SERVING, grpcHealth())
		})
	}
}

func TestOnlyCoreMayCallTheRunner(t *testing.T) {
	h := newV1TestHarness(t, "com.example.identity", newFakeCoreAPI("https://mm.example.test", nil))
	r, _ := startHealthRunner(t, h, &healthTarget{})
	call := func(rel *mtls.CertReloader) error {
		res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
		defer res.Close()
		res.UpdateEndpoints([]string{r.TLSAddr()})
		client := transport.NewBridgeClient(h.pluginID, h.pluginSAN, rel, res)
		defer func() { _ = client.Close() }()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		_, err := client.Call(ctx, "OnConfigurationChange", nil)
		return err
	}
	require.NoError(t, call(h.coreRel))
	// A plugin's certificate comes from the same CA.
	require.Error(t, call(h.pluginRel))

	require.ErrorContains(t, runner.NewRunner(runner.Config{Reloader: h.pluginRel, Target: &healthTarget{}}).Start(), "the DNS name in Core's certificate is required")
}
