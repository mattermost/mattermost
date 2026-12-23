// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mattermost/mattermost/server/public/pluginv2/contract"
)

const (
	// ModeLocal is the canonical MM_PLUGIN_MODE value for Mode 3 local UDS plugins.
	// "uds" is also accepted as a backwards-compatible alias and normalized to ModeLocal.
	ModeLocal = "local"
	ModeUDS   = ModeLocal
	ModeMTLS  = "mtls"

	DefaultListenAddr   = ":8443"
	DefaultProbeAddr    = ":9090"
	DefaultDBDriver     = "postgres"
	DefaultDBIsolation  = "isolated"
	DefaultDrainTimeout = 25 * time.Second
)

// NormalizeMode validates and normalizes an MM_PLUGIN_MODE string.
// Empty input returns ("", nil) to allow auto-detection from SocketPath/TLSDir.
func NormalizeMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case ModeLocal, "uds":
		return ModeLocal, nil
	case ModeMTLS:
		return ModeMTLS, nil
	default:
		return "", fmt.Errorf("sdk: unsupported mode %q (expected %q or %q)", raw, ModeLocal, ModeMTLS)
	}
}

// Runtime holds the initialized SDK dependencies injected into plugins that embed BasePlugin
// (or implement RuntimeAware) before OnConfigurationChange and OnActivate run.
type Runtime struct {
	PluginID   string
	Mode       string
	ListenAddr string
	ProbeAddr  string
	Gateway    *GatewayClient
	DB         *StableDB
	Logger     *slog.Logger
	Server     *Server
}

// RuntimeAware is implemented by BasePlugin so Run automatically injects Gateway, DB, and Logger.
type RuntimeAware interface {
	SetRuntime(rt *Runtime)
}

// BasePlugin is an optional struct plugins can embed (like v1's plugin.MattermostPlugin)
// for clean access to Gateway(), DB(), Logger(), PluginID(), and Server().
type BasePlugin struct {
	mu sync.RWMutex
	rt *Runtime
}

func (b *BasePlugin) SetRuntime(rt *Runtime) {
	b.mu.Lock()
	b.rt = rt
	b.mu.Unlock()
}

func (b *BasePlugin) runtime() *Runtime {
	b.mu.RLock()
	rt := b.rt
	b.mu.RUnlock()
	return rt
}

func (b *BasePlugin) Gateway() *GatewayClient {
	if rt := b.runtime(); rt != nil {
		return rt.Gateway
	}
	return nil
}

func (b *BasePlugin) DB() *StableDB {
	if rt := b.runtime(); rt != nil {
		return rt.DB
	}
	return nil
}

func (b *BasePlugin) Logger() *slog.Logger {
	if rt := b.runtime(); rt != nil && rt.Logger != nil {
		return rt.Logger
	}
	return slog.Default()
}

func (b *BasePlugin) PluginID() string {
	if rt := b.runtime(); rt != nil {
		return rt.PluginID
	}
	return ""
}

func (b *BasePlugin) Server() *Server {
	if rt := b.runtime(); rt != nil {
		return rt.Server
	}
	return nil
}

// RunConfig holds the runtime configuration for sdk.Run / sdk.Main.
// RunConfigFromEnv populates it from standard MM_PLUGIN_* / MM_CORE_* environment variables.
type RunConfig struct {
	PluginID          string
	Version           string // Plugin version (MM_PLUGIN_VERSION)
	PermissionsSHA256 string // Canonical permissions SHA-256 (MM_PLUGIN_PERMISSIONS_SHA256)
	Mode              string // "local" (alias "uds") or "mtls" (auto-detected from SocketPath / TLSDir if empty)
	SocketPath        string // Mode 3 UDS socket path (MM_PLUGIN_SOCKET_PATH)
	ListenAddr        string // Mode 4 mTLS listen address (MM_PLUGIN_LISTEN_ADDR, default ":8443" in mtls mode)
	TLSDir            string // Mode 4 mTLS cert directory (MM_PLUGIN_TLS_DIR)
	ProbeAddr         string // Plaintext probe/metrics addr (MM_PLUGIN_METRICS_ADDR / MM_PLUGIN_PROBE_ADDR; default ":9090" in mtls mode, "disabled" in local mode)
	GatewaySocket     string // Mode 3 Gateway UDS socket path (MM_PLUGIN_GATEWAY_SOCKET)
	GatewayURL        string // Mode 4 / HTTP Gateway URL (MM_CORE_GATEWAY_URL / MM_PLUGIN_GATEWAY_URL)
	GatewaySAN        string // DNS name in Core's certificate (MM_CORE_GATEWAY_SAN / MM_PLUGIN_GATEWAY_SAN)
	DBDSNFile         string // Optional 0600 Postgres DSN file (MM_PLUGIN_DB_DSN_FILE)
	DBDriver          string // SQL driver name (MM_PLUGIN_DB_DRIVER, default "postgres")
	DBIsolation       string // "isolated" | "shared" | "none" (MM_PLUGIN_DB_ISOLATION, or derived from MM_PLUGIN_DB_ACCESS)
	DrainTimeout      time.Duration

	// Optional overrides (useful for tests or custom dependency injection).
	GatewayClient *GatewayClient
	StableDB      *StableDB
	TLSProvider   ServerTLSProvider
	Logger        *slog.Logger
	OnReady       func(rt *Runtime)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// RunConfigFromEnv builds a RunConfig from standard Plugin v2 environment variables.
func RunConfigFromEnv() RunConfig {
	drainTimeout := DefaultDrainTimeout
	if raw := strings.TrimSpace(os.Getenv("MM_PLUGIN_DRAIN_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			drainTimeout = d
		}
	}

	var isolation string
	if access := strings.TrimSpace(os.Getenv(contract.EnvDBAccess)); access != "" {
		isolation = string(contract.IsolationForDatabaseAccess(access))
	}

	return RunConfig{
		PluginID:          firstNonEmpty(os.Getenv("MM_PLUGIN_ID")),
		Version:           firstNonEmpty(os.Getenv("MM_PLUGIN_VERSION")),
		PermissionsSHA256: firstNonEmpty(os.Getenv("MM_PLUGIN_PERMISSIONS_SHA256")),
		Mode:              strings.ToLower(firstNonEmpty(os.Getenv("MM_PLUGIN_MODE"))),
		SocketPath:        firstNonEmpty(os.Getenv("MM_PLUGIN_SOCKET_PATH")),
		ListenAddr:        firstNonEmpty(os.Getenv("MM_PLUGIN_LISTEN_ADDR")),
		TLSDir:            firstNonEmpty(os.Getenv("MM_PLUGIN_TLS_DIR")),
		ProbeAddr:         firstNonEmpty(os.Getenv("MM_PLUGIN_METRICS_ADDR"), os.Getenv("MM_PLUGIN_PROBE_ADDR")),
		GatewaySocket:     firstNonEmpty(os.Getenv("MM_PLUGIN_GATEWAY_SOCKET")),
		GatewayURL:        firstNonEmpty(os.Getenv("MM_CORE_GATEWAY_URL"), os.Getenv("MM_PLUGIN_GATEWAY_URL")),
		GatewaySAN:        firstNonEmpty(os.Getenv("MM_CORE_GATEWAY_SAN"), os.Getenv("MM_PLUGIN_GATEWAY_SAN")),
		DBDSNFile:         firstNonEmpty(os.Getenv("MM_PLUGIN_DB_DSN_FILE")),
		DBDriver:          firstNonEmpty(os.Getenv("MM_PLUGIN_DB_DRIVER"), DefaultDBDriver),
		DBIsolation:       firstNonEmpty(os.Getenv("MM_PLUGIN_DB_ISOLATION"), isolation, DefaultDBIsolation),
		DrainTimeout:      drainTimeout,
	}
}

// RunOption customizes sdk.Run and sdk.Main behavior.
type RunOption func(*RunConfig)

func WithRunConfig(cfg RunConfig) RunOption {
	return func(c *RunConfig) { *c = cfg }
}

func WithSocketPath(path string) RunOption {
	return func(c *RunConfig) {
		c.SocketPath = path
		if c.Mode == "" {
			c.Mode = ModeUDS
		}
	}
}

func WithListenAddr(addr string) RunOption {
	return func(c *RunConfig) { c.ListenAddr = addr }
}

func WithTLSDir(dir string) RunOption {
	return func(c *RunConfig) {
		c.TLSDir = dir
		if c.Mode == "" {
			c.Mode = ModeMTLS
		}
	}
}

func WithProbeAddr(addr string) RunOption {
	return func(c *RunConfig) { c.ProbeAddr = addr }
}

func WithGatewayURL(rawURL, san string) RunOption {
	return func(c *RunConfig) {
		c.GatewayURL = rawURL
		c.GatewaySAN = san
	}
}

func WithGatewayClient(client *GatewayClient) RunOption {
	return func(c *RunConfig) { c.GatewayClient = client }
}

func WithDBDSNFile(path string) RunOption {
	return func(c *RunConfig) { c.DBDSNFile = path }
}

func WithDBDriver(driver string) RunOption {
	return func(c *RunConfig) { c.DBDriver = driver }
}

func WithStableDB(db *StableDB) RunOption {
	return func(c *RunConfig) { c.StableDB = db }
}

func WithLogger(logger *slog.Logger) RunOption {
	return func(c *RunConfig) { c.Logger = logger }
}

func WithDrainTimeout(d time.Duration) RunOption {
	return func(c *RunConfig) { c.DrainTimeout = d }
}

func WithOnReady(fn func(rt *Runtime)) RunOption {
	return func(c *RunConfig) { c.OnReady = fn }
}

func WithVersion(version string) RunOption {
	return func(c *RunConfig) { c.Version = version }
}

func WithPermissionsSHA256(sha string) RunOption {
	return func(c *RunConfig) { c.PermissionsSHA256 = sha }
}

// Main is the idiomatic entry point for a Plugin v2 Go binary (analogous to v1's plugin.ClientMain).
// It reads environment configuration, wires Gateway/DB/TLS/probes, serves UDS or mTLS, handles
// SIGINT/SIGTERM with graceful Drain (plus optional OnShutdown), and exits non-zero on fatal errors.
// OnDeactivate is NOT called on SIGTERM/SIGINT; it is dispatched only via PluginHooksService.OnDeactivate.
func Main(plugin any, opts ...RunOption) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := Run(ctx, plugin, opts...); err != nil {
		fmt.Fprintf(os.Stderr, "plugin exited with error: %v\n", err)
		os.Exit(1)
	}
}

// Run executes the full Plugin v2 lifecycle until ctx is canceled, then drains in-flight
// requests, invokes optional ShutdownHook.OnShutdown (NOT OnDeactivate), and closes managed resources.
func Run(ctx context.Context, plugin any, opts ...RunOption) error {
	if plugin == nil {
		return errors.New("sdk: plugin implementation must not be nil")
	}

	cfg := RunConfigFromEnv()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if cfg.DrainTimeout <= 0 {
		cfg.DrainTimeout = DefaultDrainTimeout
	}
	if cfg.DBDriver == "" {
		cfg.DBDriver = DefaultDBDriver
	}
	if cfg.DBIsolation == "" {
		cfg.DBIsolation = DefaultDBIsolation
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	}

	mode, err := NormalizeMode(cfg.Mode)
	if err != nil {
		return err
	}
	if mode == "" {
		switch {
		case cfg.SocketPath != "":
			mode = ModeLocal
		case cfg.TLSDir != "" || cfg.TLSProvider != nil:
			mode = ModeMTLS
		default:
			return errors.New("sdk: configure either MM_PLUGIN_SOCKET_PATH (local) or MM_PLUGIN_TLS_DIR (mtls)")
		}
	}

	switch mode {
	case ModeLocal:
		if cfg.ListenAddr != "" {
			return fmt.Errorf("sdk: MM_PLUGIN_LISTEN_ADDR (%q) cannot be set in %q mode", cfg.ListenAddr, ModeLocal)
		}
		if cfg.ProbeAddr == "" {
			cfg.ProbeAddr = "disabled"
		}
	case ModeMTLS:
		if cfg.GatewaySAN, err = gatewayName(cfg); err != nil {
			return err
		}
		if cfg.ListenAddr == "" {
			cfg.ListenAddr = DefaultListenAddr
		}
		if cfg.ProbeAddr == "" {
			cfg.ProbeAddr = DefaultProbeAddr
		}
	}

	tlsProvider := cfg.TLSProvider
	if tlsProvider == nil && cfg.TLSDir != "" {
		reloader, reloadErr := NewCertReloader(cfg.TLSDir)
		if reloadErr != nil {
			return fmt.Errorf("sdk: init cert reloader: %w", reloadErr)
		}
		defer func() { _ = reloader.Close() }()
		tlsProvider = reloader
	}
	clientTLS, _ := tlsProvider.(ClientTLSProvider)

	var spawnToken string
	if mode == ModeLocal {
		if spawnToken, err = ReadSpawnTokenFromEnv(); err != nil {
			return err
		}
	}

	gwClient := cfg.GatewayClient
	if gwClient == nil {
		gwClient, err = buildGatewayClient(cfg, clientTLS)
		if err != nil {
			return err
		}
		if gwClient != nil {
			defer func() { _ = gwClient.Close() }()
		}
	}
	if spawnToken != "" && gwClient != nil {
		gwClient.SetSpawnToken(spawnToken)
	}

	db := cfg.StableDB
	if db == nil && cfg.DBDSNFile != "" {
		db, err = OpenStableDB(cfg.DBDriver, cfg.DBDSNFile, cfg.DBIsolation)
		if err != nil {
			return fmt.Errorf("sdk: open stable db: %w", err)
		}
		defer func() { _ = db.Close() }()
	}

	srv := NewServer(nil, WithServerPluginID(cfg.PluginID))
	if spawnToken != "" {
		srv.SetSpawnToken(spawnToken)
	}
	srv.RegisterHooks(plugin)

	rt := &Runtime{
		PluginID: cfg.PluginID,
		Mode:     mode,
		Gateway:  gwClient,
		DB:       db,
		Logger:   logger,
		Server:   srv,
	}
	if ra, ok := plugin.(RuntimeAware); ok {
		ra.SetRuntime(rt)
	}

	if cfg.ProbeAddr != "disabled" && cfg.ProbeAddr != "-" {
		probeAddr, err := srv.StartProbeServer(cfg.ProbeAddr)
		if err != nil {
			return fmt.Errorf("sdk: start probe server: %w", err)
		}
		rt.ProbeAddr = probeAddr
	}

	switch mode {
	case ModeLocal:
		if cfg.SocketPath == "" {
			_ = srv.Close()
			return errors.New("sdk: MM_PLUGIN_SOCKET_PATH is required in local mode")
		}
		if err := srv.ServeUDS(cfg.SocketPath); err != nil {
			_ = srv.Close()
			return fmt.Errorf("sdk: serve local uds: %w", err)
		}
		rt.ListenAddr = cfg.SocketPath
	case ModeMTLS:
		if tlsProvider == nil {
			_ = srv.Close()
			return errors.New("sdk: MM_PLUGIN_TLS_DIR is required in mtls mode")
		}
		addr, err := srv.ServeMTLS(cfg.ListenAddr, tlsProvider, cfg.GatewaySAN)
		if err != nil {
			_ = srv.Close()
			return fmt.Errorf("sdk: serve mtls: %w", err)
		}
		rt.ListenAddr = addr
	}

	if gwClient != nil {
		regCtx, regCancel := context.WithTimeout(ctx, 10*time.Second)
		regResp, regErr := gwClient.RegisterReplica(regCtx, &RegisterReplicaRequest{
			PluginID:          cfg.PluginID,
			Version:           cfg.Version,
			PermissionsSHA256: cfg.PermissionsSHA256,
			IsolationLevel:    cfg.DBIsolation,
		})
		regCancel()
		if regErr != nil {
			_ = srv.Close()
			return fmt.Errorf("sdk: register replica: %w", regErr)
		}
		if !regResp.Accepted {
			_ = srv.Close()
			return fmt.Errorf("sdk: register replica rejected: %s", cmp.Or(regResp.RejectReason, "rejected by gateway"))
		}
	}

	if err := srv.Activate(ctx); err != nil {
		drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = srv.Drain(drainCtx)
		cancel()
		return fmt.Errorf("sdk: activate plugin: %w", err)
	}

	if cfg.OnReady != nil {
		cfg.OnReady(rt)
	}

	<-ctx.Done()

	drainCtx, cancel := context.WithTimeout(context.Background(), cfg.DrainTimeout)
	defer cancel()

	var shutdownErr error
	if err := srv.Drain(drainCtx); err != nil {
		shutdownErr = fmt.Errorf("sdk: drain server: %w", err)
	}

	// SIGTERM/SIGINT represents a process restart or rolling update, never a plugin
	// deactivation. OnDeactivate runs exclusively when Core dispatches PluginHooksService.OnDeactivate.
	if shutdownHook, ok := plugin.(ShutdownHook); ok {
		if err := shutdownHook.OnShutdown(drainCtx); err != nil && shutdownErr == nil {
			shutdownErr = fmt.Errorf("sdk: shutdown plugin: %w", err)
		}
	}

	return shutdownErr
}

func buildGatewayClient(cfg RunConfig, clientTLS ClientTLSProvider) (*GatewayClient, error) {
	if cfg.GatewaySocket != "" {
		return NewUDSGatewayClient(cfg.GatewaySocket), nil
	}
	if cfg.GatewayURL == "" {
		return nil, nil
	}
	if clientTLS != nil && !strings.HasPrefix(strings.ToLower(cfg.GatewayURL), "http://") {
		san, err := gatewayName(cfg)
		if err != nil {
			return nil, err
		}
		return NewMTLSGatewayClient(cfg.GatewayURL, san, clientTLS), nil
	}
	return NewInsecureGatewayClient(cfg.GatewayURL), nil
}

// gatewayName returns the DNS name in Core's certificate: MM_CORE_GATEWAY_SAN, or else the host in
// MM_CORE_GATEWAY_URL. The plugin checks it both when it calls Core and when Core calls the plugin.
func gatewayName(cfg RunConfig) (string, error) {
	if cfg.GatewaySAN != "" {
		return cfg.GatewaySAN, nil
	}
	if cfg.GatewayURL == "" {
		return "", errors.New("sdk: MM_CORE_GATEWAY_SAN or MM_CORE_GATEWAY_URL is required in mtls mode, because only Core may call the plugin")
	}
	gatewayURL := cfg.GatewayURL
	if !strings.Contains(gatewayURL, "://") {
		gatewayURL = "https://" + gatewayURL
	}
	u, err := url.Parse(gatewayURL)
	if err != nil {
		return "", fmt.Errorf("sdk: invalid gateway url: %w", err)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("sdk: gateway url %q has no host", cfg.GatewayURL)
	}
	return u.Hostname(), nil
}
