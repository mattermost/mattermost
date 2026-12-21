// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdktest

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type harnessConfig struct {
	pluginID       string
	pluginConfig   map[string]any
	logger         *slog.Logger
	stableDB       *sdk.StableDB
	fakeGateway    *FakeGateway
	autoActivate   bool
	enforceScopes  bool
	declaredScopes []string
}

// HarnessOption customizes NewHarness.
type HarnessOption func(*harnessConfig)

func WithPluginID(id string) HarnessOption {
	return func(c *harnessConfig) { c.pluginID = id }
}

func WithPluginConfig(cfg map[string]any) HarnessOption {
	return func(c *harnessConfig) { c.pluginConfig = cfg }
}

func WithLogger(logger *slog.Logger) HarnessOption {
	return func(c *harnessConfig) { c.logger = logger }
}

func WithStableDB(db *sdk.StableDB) HarnessOption {
	return func(c *harnessConfig) { c.stableDB = db }
}

func WithFakeGateway(gw *FakeGateway) HarnessOption {
	return func(c *harnessConfig) { c.fakeGateway = gw }
}

// WithAutoActivate controls whether NewHarness invokes Server.Activate automatically
// (default true). Set to false when testing activation failure or pre-activation state.
func WithAutoActivate(enabled bool) HarnessOption {
	return func(c *harnessConfig) { c.autoActivate = enabled }
}

// WithDeclaredScopes enables scope enforcement on the FakeGateway so that any
// CoreGatewayService RPC whose required_scope is not in scopes is rejected with
// codes.PermissionDenied.
func WithDeclaredScopes(scopes ...string) HarnessOption {
	return func(c *harnessConfig) {
		c.enforceScopes = true
		c.declaredScopes = append([]string(nil), scopes...)
	}
}

// Harness wires a Plugin v2 implementation to an in-memory FakeGateway and an in-memory
// gRPC PluginHooksService server over bufconn so plugin authors can test hooks, streaming
// ServeHTTP, lifecycle ordering, and gateway RPCs without starting Mattermost Core.
type Harness struct {
	Gateway *FakeGateway
	Server  *sdk.Server
	Hooks   *sdk.UDSClient
	Runtime *sdk.Runtime

	plugin any
	ownGW  bool
	ln     *bufconn.Listener
}

// NewHarness builds and starts an in-process test harness for plugin, registering cleanup on t.
func NewHarness(t testing.TB, plugin any, opts ...HarnessOption) *Harness {
	t.Helper()
	if plugin == nil {
		t.Fatal("sdktest: plugin must not be nil")
	}

	cfg := harnessConfig{
		pluginID:     "com.example.testplugin",
		autoActivate: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if cfg.logger == nil {
		cfg.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	gw := cfg.fakeGateway
	ownGW := false
	if gw == nil {
		var err error
		gw, err = NewFakeGateway()
		if err != nil {
			t.Fatalf("sdktest: create fake gateway: %v", err)
		}
		ownGW = true
	}
	if cfg.pluginConfig != nil {
		gw.SetPluginConfig(cfg.pluginConfig)
	}
	if cfg.enforceScopes {
		gw.SetDeclaredScopes(cfg.declaredScopes)
	}

	srv := sdk.NewServer(nil, sdk.WithServerPluginID(cfg.pluginID))
	srv.RegisterHooks(plugin)

	ln := bufconn.Listen(bufConnSize)
	rt := &sdk.Runtime{
		PluginID: cfg.pluginID,
		Mode:     sdk.ModeLocal,
		Gateway:  gw.Client(),
		DB:       cfg.stableDB,
		Logger:   cfg.logger,
		Server:   srv,
	}
	if ra, ok := plugin.(sdk.RuntimeAware); ok {
		ra.SetRuntime(rt)
	}

	h := &Harness{
		Gateway: gw,
		Server:  srv,
		Runtime: rt,
		plugin:  plugin,
		ownGW:   ownGW,
		ln:      ln,
	}
	t.Cleanup(func() {
		_ = h.Close()
	})

	if err := srv.ServeListener(ln); err != nil {
		t.Fatalf("sdktest: serve hooks on bufconn: %v", err)
	}
	hooksConn, err := grpc.NewClient(
		"passthrough:///bufconn",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return ln.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatalf("sdktest: dial hooks bufconn: %v", err)
	}
	h.Hooks = sdk.NewGRPCPluginClient(hooksConn)

	if cfg.autoActivate {
		if err := srv.Activate(context.Background()); err != nil {
			t.Fatalf("sdktest: auto-activate plugin: %v", err)
		}
	}

	return h
}

// Close tears down the in-memory hooks server, client connection, and owned FakeGateway.
func (h *Harness) Close() error {
	var firstErr error
	if h.Hooks != nil {
		firstErr = h.Hooks.Close()
	}
	if h.Server != nil {
		if err := h.Server.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if h.ln != nil {
		_ = h.ln.Close()
	}
	if h.ownGW && h.Gateway != nil {
		if err := h.Gateway.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// GatewayClient returns the real *sdk.GatewayClient wired to h.Gateway.
func (h *Harness) GatewayClient() *sdk.GatewayClient {
	return h.Gateway.Client()
}

// Activate runs Server.Activate (OnConfigurationChange -> OnActivate -> gRPC health SERVING).
func (h *Harness) Activate(ctx context.Context) error {
	return h.Server.Activate(ctx)
}

// Shutdown drains the in-memory hooks server and invokes optional sdk.ShutdownHook.OnShutdown
// (matching SIGTERM/SIGINT behavior without calling OnDeactivate).
func (h *Harness) Shutdown(ctx context.Context) error {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	err := h.Server.Drain(ctx)
	if sh, ok := h.plugin.(sdk.ShutdownHook); ok {
		if shErr := sh.OnShutdown(ctx); shErr != nil && err == nil {
			err = shErr
		}
	}
	return err
}

func (h *Harness) CheckReady(ctx context.Context) (bool, error) {
	return h.Hooks.CheckReady(ctx)
}

func (h *Harness) ImplementedHooks(ctx context.Context) ([]string, error) {
	return h.Hooks.GetImplemented(ctx)
}

func (h *Harness) MessageWillBePosted(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
	return h.Hooks.MessageWillBePosted(ctx, req)
}

func (h *Harness) MessageWillBeUpdated(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
	return h.Hooks.MessageWillBeUpdated(ctx, req)
}

func (h *Harness) MessageHasBeenPosted(ctx context.Context, req *sdk.MessageHookRequest) error {
	return h.Hooks.MessageHasBeenPosted(ctx, req)
}

func (h *Harness) MessageHasBeenUpdated(ctx context.Context, req *sdk.MessageHookRequest) error {
	return h.Hooks.MessageHasBeenUpdated(ctx, req)
}

func (h *Harness) ValidateMessage(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.ValidationResponse, error) {
	return h.Hooks.ValidateMessage(ctx, req)
}

func (h *Harness) ExecuteCommand(ctx context.Context, req *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
	return h.Hooks.ExecuteCommand(ctx, req)
}

func (h *Harness) EntityLookup(ctx context.Context, req *sdk.EntityLookupRequest) (*sdk.EntityLookupResponse, error) {
	return h.Hooks.EntityLookup(ctx, req)
}

func (h *Harness) DeliverEvent(ctx context.Context, req *sdk.DeliverEventRequest) (*sdk.DeliverEventResponse, error) {
	return h.Hooks.DeliverEvent(ctx, req)
}

func (h *Harness) ReceiveReplicaEvent(ctx context.Context, ev *sdk.ReplicaEvent) error {
	return h.Hooks.ReceiveReplicaEvent(ctx, ev)
}

func (h *Harness) ChannelWillBeArchived(ctx context.Context, req *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error) {
	return h.Hooks.ChannelWillBeArchived(ctx, req)
}

func (h *Harness) ChannelWillBeRestored(ctx context.Context, req *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error) {
	return h.Hooks.ChannelWillBeRestored(ctx, req)
}

func (h *Harness) PropertyValuesHaveBeenUpdated(ctx context.Context, req *sdk.PropertyValuesUpdatedRequest) error {
	return h.Hooks.PropertyValuesHaveBeenUpdated(ctx, req)
}

func (h *Harness) GenerateSupportData(ctx context.Context) (*sdk.SupportDataResponse, error) {
	return h.Hooks.GenerateSupportData(ctx)
}

func (h *Harness) OnConfigurationChange(ctx context.Context, req *sdk.ConfigurationChangeRequest) error {
	return h.Hooks.OnConfigurationChange(ctx, req)
}

func (h *Harness) OnInstall(ctx context.Context, req *sdk.LifecycleRequest) error {
	return h.Hooks.OnInstall(ctx, req)
}

func (h *Harness) OnClusterDisable(ctx context.Context, req *sdk.LifecycleRequest) error {
	return h.Hooks.OnClusterDisable(ctx, req)
}

func (h *Harness) OnDeactivate(ctx context.Context) error {
	return h.Hooks.OnDeactivate(ctx)
}

func (h *Harness) InvokeRawHook(ctx context.Context, method string, payload []byte) ([]byte, error) {
	return h.Hooks.Call(ctx, method, payload)
}

func (h *Harness) DoHTTP(req *http.Request) (*http.Response, error) {
	return h.Hooks.DoHTTP(req)
}

func (h *Harness) ProxyHTTP(ctx context.Context, req *sdk.HTTPProxyRequest) (*sdk.HTTPProxyResponse, error) {
	return h.Hooks.ProxyHTTP(ctx, req)
}
