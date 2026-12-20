// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
)

type noopTarget struct{}

func (noopTarget) OnActivate(_ context.Context) error { return nil }
func (noopTarget) OnDeactivate() error                { return nil }
func (noopTarget) HandleBridgeCall(_ context.Context, methodID string, payload []byte) ([]byte, error) {
	return payload, nil
}
func (noopTarget) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func main() {
	tlsDir := os.Getenv("MM_PLUGIN_TLS_DIR")
	if tlsDir == "" {
		fmt.Fprintln(os.Stderr, "MM_PLUGIN_TLS_DIR is required")
		os.Exit(2)
	}
	tlsAddr := os.Getenv("MM_PLUGIN_LISTEN_ADDR")
	if tlsAddr == "" {
		tlsAddr = ":8443"
	}
	probeAddr := os.Getenv("MM_PLUGIN_PROBE_ADDR")
	if probeAddr == "" {
		probeAddr = ":9090"
	}

	reloader, err := mtls.NewCertReloader(tlsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init cert reloader: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = reloader.Close() }()

	r := runner.NewRunner(runner.Config{
		TLSAddr:   tlsAddr,
		ProbeAddr: probeAddr,
		Reloader:  reloader,
		Target:    noopTarget{},
	})
	if err := r.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "start plugin-runner: %v\n", err)
		os.Exit(1)
	}
	if err := r.Activate(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "activate plugin: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	<-ctx.Done()

	drainCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	_ = r.Drain(drainCtx)
}
