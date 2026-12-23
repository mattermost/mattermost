// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/loader"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
)

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func main() {
	tlsDir := strings.TrimSpace(os.Getenv("MM_PLUGIN_TLS_DIR"))
	if tlsDir == "" {
		fmt.Fprintln(os.Stderr, "MM_PLUGIN_TLS_DIR is required")
		os.Exit(2)
	}
	tlsAddr := firstNonEmpty(os.Getenv("MM_PLUGIN_LISTEN_ADDR"), ":9443")
	probeAddr := firstNonEmpty(os.Getenv("MM_PLUGIN_METRICS_ADDR"), os.Getenv("MM_PLUGIN_PROBE_ADDR"), ":9090")
	bundleDir := firstNonEmpty(os.Getenv("PLUGIN_BUNDLE_DIR"), os.Getenv("MM_PLUGIN_BUNDLE_DIR"), loader.DefaultBundleDir)
	gatewayURL := firstNonEmpty(os.Getenv("MM_CORE_GATEWAY_URL"), os.Getenv("MM_PLUGIN_GATEWAY_URL"))
	if gatewayURL == "" {
		fmt.Fprintln(os.Stderr, "MM_CORE_GATEWAY_URL is required")
		os.Exit(2)
	}

	gatewaySAN := firstNonEmpty(os.Getenv("MM_CORE_GATEWAY_SAN"), os.Getenv("MM_PLUGIN_GATEWAY_SAN"))
	if gatewaySAN == "" {
		u, err := url.Parse(gatewayURL)
		if err != nil || u.Hostname() == "" {
			fmt.Fprintf(os.Stderr, "invalid MM_CORE_GATEWAY_URL %q: %v\n", gatewayURL, err)
			os.Exit(2)
		}
		gatewaySAN = u.Hostname()
	}

	db, err := sdk.OpenDatabase(context.Background(), strings.TrimSpace(os.Getenv(sdkcontract.EnvDBAccess)), strings.TrimSpace(os.Getenv(sdkcontract.EnvDBDSNFile)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "open the database: %v\n", err)
		os.Exit(1)
	}
	if db != nil {
		defer func() { _ = db.Close() }()
	}

	reloader, err := mtls.NewCertReloader(tlsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init cert reloader: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = reloader.Close() }()

	logger, err := mlog.NewLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "init logger: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = logger.Shutdown() }()

	gwClient := gateway.NewClient(gatewayURL, gatewaySAN, reloader)
	defer func() { _ = gwClient.Close() }()
	target, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     bundleDir,
		GatewayClient: gwClient,
		DB:            db,
		Logger:        logger,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "init v1 supervisor: %v\n", err)
		os.Exit(1)
	}

	// Many v1 plugins write to the folder they start in.
	workDir := firstNonEmpty(os.Getenv("MM_PLUGIN_WORK_DIR"), os.TempDir())
	if err := os.Chdir(workDir); err != nil {
		fmt.Fprintf(os.Stderr, "use the working folder: %v\n", err)
		os.Exit(1)
	}

	r := runner.NewRunner(runner.Config{
		TLSAddr:   tlsAddr,
		ProbeAddr: probeAddr,
		Reloader:  reloader,
		Target:    target,
		CoreSAN:   gatewaySAN,
		Logf:      func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) },
	})
	if err := r.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "start plugin-runner: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	runErr := r.Run(ctx, gwClient, target.Manifest().Version)
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "%v\n", runErr)
	}

	drainLimit := 25 * time.Second
	if runErr != nil {
		drainLimit = 5 * time.Second
	}
	drainCtx, cancel := context.WithTimeout(context.Background(), drainLimit)
	defer cancel()
	if err := r.Drain(drainCtx); err != nil {
		fmt.Fprintf(os.Stderr, "drain plugin-runner: %v\n", err)
		os.Exit(1)
	}
	if runErr != nil {
		os.Exit(1)
	}
}
