// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package e2e_test

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

// TestPluginV2LoadAndFaultInjection checks the hook p99 latency budget under concurrent
// load, and that injected transient errors and handler panics leave the server serving.
func TestPluginV2LoadAndFaultInjection(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "load-fault.sock")

	var callNum atomic.Int64
	srv := sdk.NewServer(nil)
	srv.OnMessageWillBePosted(func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		n := callNum.Add(1)
		switch {
		case n%50 == 0:
			// Inject a panic to prove the SDK recover interceptor keeps the server alive.
			panic("injected handler panic")
		case n%25 == 0:
			return nil, status.Error(codes.Unavailable, "injected transient fault")
		default:
			return &sdk.MessageHookResponse{
				ModifiedMessage: req.Message,
			}, nil
		}
	})

	require.NoError(t, srv.Activate(context.Background()))
	go func() { _ = srv.ServeUDS(sock) }()
	defer srv.Close()

	ctx := context.Background()
	require.Eventually(t, func() bool {
		cli := sdk.NewUDSClient(sock)
		defer cli.Close()
		ready, err := cli.CheckReady(ctx)
		return err == nil && ready
	}, 5*time.Second, 20*time.Millisecond)

	cli := sdk.NewUDSClient(sock)
	defer cli.Close()

	const (
		workers       = 8
		reqsPerWorker = 40
	)
	var (
		mu        sync.Mutex
		latencies = make([]time.Duration, 0, workers*reqsPerWorker)
		succeeded atomic.Int64
		faulted   atomic.Int64
	)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range reqsPerWorker {
				start := time.Now()
				resp, err := cli.MessageWillBePosted(ctx, &sdk.MessageHookRequest{
					PostID:    "p1",
					ChannelID: "ch1",
					Message:   "budget-check",
				})
				dur := time.Since(start)
				if err != nil {
					faulted.Add(1)
					continue
				}
				if resp != nil && resp.ModifiedMessage == "budget-check" {
					succeeded.Add(1)
					mu.Lock()
					latencies = append(latencies, dur)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()

	require.Greater(t, faulted.Load(), int64(0), "expected injected faults/panics to fire")
	require.Greater(t, succeeded.Load(), int64(250), "expected healthy calls to succeed despite faults and panics")

	slices.Sort(latencies)
	p99 := latencies[int(float64(len(latencies))*0.99)]
	// 100ms leaves headroom for a UDS round trip under -race.
	require.Less(t, p99, 100*time.Millisecond, "hook p99 latency exceeded budget: %v", p99)

	ready, err := cli.CheckReady(ctx)
	require.NoError(t, err)
	require.True(t, ready)
}
