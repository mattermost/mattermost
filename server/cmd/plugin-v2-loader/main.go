// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/loader"
)

func main() {
	cfg, err := loader.ConfigFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "plugin-v2-loader config error: %v\n", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := loader.FetchVerifyAndExtract(ctx, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "plugin-v2-loader failed: %v\n", err)
		os.Exit(1)
	}

	if cfg.ExecutableLink != "" {
		if err := loader.LinkExecutable(cfg.BundleDir, cfg.ExecutableLink); err != nil {
			fmt.Fprintf(os.Stderr, "plugin-v2-loader failed: %v\n", err)
			os.Exit(1)
		}
	}

	if cfg.RootLink != "" {
		if err := loader.LinkRoot(cfg.BundleDir, cfg.RootLink); err != nil {
			fmt.Fprintf(os.Stderr, "plugin-v2-loader failed: %v\n", err)
			os.Exit(1)
		}
	}

	// Default mode (initContainer): exit 0 after verified extraction into PLUGIN_BUNDLE_DIR.
	if cfg.Entrypoint == "" {
		return
	}

	// Optional direct-exec mode: replace process with the extracted plugin entrypoint.
	if err := loader.ExecEntrypoint(cfg.BundleDir, cfg.Entrypoint, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "plugin-v2-loader exec failed: %v\n", err)
		os.Exit(1)
	}
}
