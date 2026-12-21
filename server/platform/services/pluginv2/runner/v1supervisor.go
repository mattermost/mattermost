// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

// V1SupervisorConfig configures the invisible Mode 2 supervisor that runs an
// unmodified Mattermost v1 plugin binary inside plugin-runner.
type V1SupervisorConfig struct {
	// BundleDir is the unpacked plugin bundle directory (PLUGIN_BUNDLE_DIR, e.g. /run/plugin-bundle).
	// Both flat (<BundleDir>/plugin.json) and single-root archive (<BundleDir>/<id>/plugin.json)
	// layouts are supported cleanly under readOnlyRootFilesystem: true.
	BundleDir string

	// GatewayClient forwards every v1 plugin.API call over mTLS to Core's :8444 Gateway.
	GatewayClient *gateway.Client

	// LegacySharedOptIn preserves Core DB/Redis env vars when explicitly opted in;
	// default false scrubs all Core DB/Redis credentials via SanitizeChildEnv.
	LegacySharedOptIn bool

	// Driver is an optional AppDriver for legacy shared-DB opt-in plugins.
	Driver plugin.AppDriver

	// DSNFile is an optional 0600/0400 Postgres DSN file (MM_PLUGIN_DB_DSN_FILE)
	// opened via sdk.OpenStableDB inside plugin-runner and never exposed to the v1 child.
	DSNFile string

	// DBTier selects the Mode 2 DB tier ("own_tables", "dedicated", or "privileged"), driven strictly from CR/env (MM_PLUGIN_DB_TIER).
	// When empty, defaults to DBTierNone (fail closed if a DSN file is present).
	DBTier string

	// SQLDriverName overrides the database/sql driver name (defaults to "postgres").
	SQLDriverName string

	// Logger receives child stdout/stderr and supervisor lifecycle logs.
	Logger *mlog.Logger

	// StartTimeout bounds child process handshake startup (defaults to 15s).
	StartTimeout time.Duration
}

// V1Supervisor hosts a completely unmodified Mattermost v1 plugin binary over a
// pod-local HashiCorp go-plugin Unix socket and implements PluginTarget,
// ConfigurableTarget, and StoppableTarget for Runner.
//
// The hosted v1 binary has zero awareness of Plugin v2 or Kubernetes:
//   - Incoming :8443 mTLS Bridge RPCs (hooks, ExecuteCommand, OnConfigurationChange,
//     DeactivateCluster) and ServeHTTP requests forward directly to the local child.
//   - Outgoing plugin.API calls from the child forward transparently over :8444 mTLS
//     to Core's Gateway, while GetBundlePath() returns the pod-local bundle path.
//   - SIGTERM / Stop() shuts down the local child cleanly WITHOUT invoking cluster-wide
//     OnDeactivate(); OnDeactivate() runs only on explicit DeactivateCluster RPCs.
type V1Supervisor struct {
	cfg        V1SupervisorConfig
	bundleInfo *model.BundleInfo
	bundleRoot string
	execPath   string

	mu          sync.RWMutex
	sup         *plugin.BundleSupervisor
	dispatcher  plugin.LegacyCallFunc
	apiCloser   io.Closer
	ownedDriver *StableDBDriver
	activated   atomic.Bool
	stopped     atomic.Bool
}

var (
	_ PluginTarget       = (*V1Supervisor)(nil)
	_ ConfigurableTarget = (*V1Supervisor)(nil)
	_ StoppableTarget    = (*V1Supervisor)(nil)
)

// NewV1Supervisor validates PLUGIN_BUNDLE_DIR, parses plugin.json, locates and verifies
// the OS/arch v1 executable inside the bundle, and prepares the supervisor for activation.
func NewV1Supervisor(cfg V1SupervisorConfig) (*V1Supervisor, error) {
	if strings.TrimSpace(cfg.BundleDir) == "" {
		return nil, errors.New("v1supervisor: BundleDir (PLUGIN_BUNDLE_DIR) is required")
	}
	if cfg.GatewayClient == nil {
		return nil, errors.New("v1supervisor: GatewayClient is required")
	}

	bundleRoot, bundleInfo, err := resolveV1Bundle(cfg.BundleDir)
	if err != nil {
		return nil, err
	}
	execPath, err := resolveV1Executable(bundleRoot, bundleInfo.Manifest)
	if err != nil {
		return nil, err
	}

	var ownedDriver *StableDBDriver
	if cfg.Driver == nil && strings.TrimSpace(cfg.DSNFile) != "" {
		tier := strings.TrimSpace(cfg.DBTier)
		if tier == "" {
			tier = DBTierNone
		}
		if strings.EqualFold(tier, DBTierNone) {
			return nil, fmt.Errorf("v1supervisor: plugin %q has DB tier %q but received a DSN file", bundleInfo.Manifest.Id, DBTierNone)
		}
		drv, err := NewStableDBDriverFromFile(cfg.SQLDriverName, cfg.DSNFile, tier)
		if err != nil {
			return nil, fmt.Errorf("v1supervisor: init DB driver for %q: %w", bundleInfo.Manifest.Id, err)
		}
		cfg.Driver = drv
		ownedDriver = drv
	}

	return &V1Supervisor{
		cfg:         cfg,
		bundleInfo:  bundleInfo,
		bundleRoot:  bundleRoot,
		execPath:    execPath,
		ownedDriver: ownedDriver,
	}, nil
}

// Manifest returns the parsed plugin.json manifest for the supervised v1 bundle.
func (s *V1Supervisor) Manifest() *model.Manifest {
	return s.bundleInfo.Manifest
}

// BundlePath returns the resolved absolute bundle directory returned to the v1 plugin by GetBundlePath().
func (s *V1Supervisor) BundlePath() string {
	return s.bundleRoot
}

// ExecutablePath returns the resolved absolute path of the v1 plugin binary.
func (s *V1Supervisor) ExecutablePath() string {
	return s.execPath
}

// OnConfigurationChange forwards runtime configuration updates to the supervised v1 child.
// During initial Runner.Activate() startup (before OnActivate spawns the child), this is a
// no-op because Mattermost's go-plugin hooksRPCServer.OnActivate runs SetAPI ->
// OnConfigurationChange -> OnActivate atomically inside the child before OnActivate returns.
func (s *V1Supervisor) OnConfigurationChange() error {
	if !s.activated.Load() {
		return nil
	}
	s.mu.RLock()
	sup := s.sup
	s.mu.RUnlock()
	if sup == nil {
		return errors.New("v1supervisor: plugin child not running")
	}
	appErr, rpcErr := sup.HooksWithRPCErr().OnConfigurationChangeWithRPCErr()
	if rpcErr != nil {
		return fmt.Errorf("v1supervisor: OnConfigurationChange RPC failed: %w", rpcErr)
	}
	return appErr
}

// OnActivate spawns the unmodified v1 child over a pod-local Unix socket, wires its
// plugin.API to Core's :8444 mTLS Gateway, and executes OnConfigurationChange + OnActivate
// inside the child. Runner keeps /readyz at 503 until this method returns nil.
func (s *V1Supervisor) OnActivate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	if s.stopped.Load() {
		s.mu.Unlock()
		return errors.New("v1supervisor: supervisor already stopped")
	}
	if s.sup != nil {
		s.mu.Unlock()
		return nil
	}

	gwAPI, apiCloser := newGatewayBackedAPI(s.bundleRoot, s.cfg.GatewayClient)
	childEnv := SanitizeChildEnv(os.Environ(), s.cfg.LegacySharedOptIn)

	sup, err := plugin.StartBundleSupervisor(plugin.BundleSupervisorConfig{
		BundleInfo:   s.bundleInfo,
		API:          gwAPI,
		Driver:       s.cfg.Driver,
		Logger:       s.cfg.Logger,
		Env:          childEnv,
		StartTimeout: s.cfg.StartTimeout,
	})
	if err != nil {
		_ = apiCloser.Close()
		s.mu.Unlock()
		return fmt.Errorf("v1supervisor: start v1 plugin %q: %w", s.bundleInfo.Manifest.Id, err)
	}
	s.sup = sup
	s.apiCloser = apiCloser
	s.mu.Unlock()

	type activateResult struct {
		err error
	}
	done := make(chan activateResult, 1)
	go func() {
		done <- activateResult{err: sup.Hooks().OnActivate()}
	}()

	select {
	case <-ctx.Done():
		_ = s.Stop()
		return ctx.Err()
	case res := <-done:
		if res.err != nil {
			_ = s.Stop()
			return fmt.Errorf("v1supervisor: OnActivate failed for %q: %w", s.bundleInfo.Manifest.Id, res.err)
		}
	}

	dispatcher := plugin.NewHooksDispatcher(sup.Hooks(), sup.ImplementedHooks())

	s.mu.Lock()
	if s.stopped.Load() {
		s.mu.Unlock()
		return errors.New("v1supervisor: stopped during activation")
	}
	s.dispatcher = dispatcher
	s.activated.Store(true)
	s.mu.Unlock()

	return nil
}

// OnDeactivate explicitly invokes OnDeactivate() on the supervised v1 child.
// Runner calls this ONLY for DeactivateCluster RPCs (cluster disable / uninstall),
// never on pod SIGTERM / Drain.
func (s *V1Supervisor) OnDeactivate() error {
	s.mu.RLock()
	sup := s.sup
	s.mu.RUnlock()
	if sup == nil {
		return nil
	}
	appErr, rpcErr := sup.HooksWithRPCErr().OnDeactivateWithRPCErr()
	if rpcErr != nil {
		return fmt.Errorf("v1supervisor: OnDeactivate RPC failed: %w", rpcErr)
	}
	return appErr
}

// Stop terminates the local v1 child process cleanly without firing cluster-wide
// OnDeactivate(). Called by Runner.Drain() after :8443 finishes draining on SIGTERM.
func (s *V1Supervisor) Stop() error {
	s.stopped.Store(true)
	s.activated.Store(false)

	s.mu.Lock()
	sup := s.sup
	apiCloser := s.apiCloser
	ownedDriver := s.ownedDriver
	s.sup = nil
	s.dispatcher = nil
	s.apiCloser = nil
	s.ownedDriver = nil
	s.mu.Unlock()

	if sup != nil {
		sup.Shutdown()
	}
	if s.cfg.Driver != nil {
		s.cfg.Driver.ShutdownConns(s.bundleInfo.Manifest.Id)
	}
	var firstErr error
	if ownedDriver != nil {
		firstErr = ownedDriver.Close()
	}
	if apiCloser != nil {
		if err := apiCloser.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// HandleBridgeCall forwards an inbound :8443 mTLS Bridge v1 RPC (slash commands, hooks,
// OnConfigurationChange, Implemented) directly to the supervised v1 child over local UDS.
func (s *V1Supervisor) HandleBridgeCall(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
	if !s.activated.Load() {
		return nil, errors.New("v1supervisor: plugin not active")
	}
	s.mu.RLock()
	dispatcher := s.dispatcher
	s.mu.RUnlock()
	if dispatcher == nil {
		return nil, errors.New("v1supervisor: plugin dispatcher unavailable")
	}

	method := strings.TrimPrefix(methodID, "Plugin.")
	switch method {
	case "OnActivate":
		return nil, nil
	case "OnDeactivate":
		return nil, s.OnDeactivate()
	default:
		return dispatcher(ctx, method, payload)
	}
}

// ServeHTTP forwards inbound :8443 HTTP requests directly to the supervised v1 child's
// ServeHTTP hook over the pod-local go-plugin UDS MuxBroker.
func (s *V1Supervisor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.activated.Load() {
		http.Error(w, "plugin not active", http.StatusServiceUnavailable)
		return
	}
	s.mu.RLock()
	sup := s.sup
	s.mu.RUnlock()
	if sup == nil {
		http.Error(w, "plugin child unavailable", http.StatusServiceUnavailable)
		return
	}

	reqID := r.Header.Get("X-Request-Id")
	if reqID == "" {
		reqID = model.NewId()
	}
	pctx := &plugin.Context{
		RequestId:      reqID,
		SessionId:      r.Header.Get("Mattermost-Session-Id"),
		IPAddress:      r.RemoteAddr,
		AcceptLanguage: r.Header.Get("Accept-Language"),
		UserAgent:      r.UserAgent(),
		ConnectionId:   r.Header.Get(model.ConnectionId),
	}

	sup.Hooks().ServeHTTP(pctx, w, r)
}

// Ping verifies the pod-local go-plugin RPC channel to the v1 child is alive.
func (s *V1Supervisor) Ping() error {
	s.mu.RLock()
	sup := s.sup
	s.mu.RUnlock()
	if sup == nil {
		return errors.New("v1supervisor: child not running")
	}
	return sup.Ping()
}

// ImplementedHooks returns the hook names reported by the supervised v1 child.
func (s *V1Supervisor) ImplementedHooks() []string {
	s.mu.RLock()
	sup := s.sup
	s.mu.RUnlock()
	if sup == nil {
		return nil
	}
	return sup.ImplementedHooks()
}

// gatewayBackedAPI implements plugin.API inside plugin-runner by forwarding every
// plugin.API method over :8444 mTLS to Core's Gateway, while serving GetBundlePath()
// from the pod-local PLUGIN_BUNDLE_DIR and relaying PluginHTTP via Core's HTTP relay.
type gatewayBackedAPI struct {
	plugin.API
	bundleRoot string
	gwClient   *gateway.Client
}

func newGatewayBackedAPI(bundleRoot string, gwClient *gateway.Client) (plugin.API, io.Closer) {
	baseAPI, closer := plugin.NewRPCClientAPI(func(ctx context.Context, method string, payload []byte) ([]byte, error) {
		return gwClient.CallLegacyAPI(ctx, method, payload)
	})
	return &gatewayBackedAPI{
		API:        baseAPI,
		bundleRoot: bundleRoot,
		gwClient:   gwClient,
	}, closer
}

func (a *gatewayBackedAPI) GetBundlePath() (string, error) {
	return a.bundleRoot, nil
}

func (a *gatewayBackedAPI) PluginHTTP(req *http.Request) *http.Response {
	if req == nil {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Body:       io.NopCloser(strings.NewReader("nil request")),
			Header:     make(http.Header),
		}
	}
	ctx := req.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	resp, err := a.gwClient.RelayPluginHTTP(ctx, req)
	if err != nil {
		return &http.Response{
			StatusCode: http.StatusBadGateway,
			Status:     http.StatusText(http.StatusBadGateway),
			Body:       io.NopCloser(bytes.NewBufferString(err.Error())),
			Header:     make(http.Header),
			Request:    req,
		}
	}
	return resp
}

func (a *gatewayBackedAPI) InstallPlugin(_ io.Reader, _ bool) (*model.Manifest, *model.AppError) {
	return nil, model.NewAppError("InstallPlugin", "plugin.runner.unsupported", nil, "InstallPlugin streaming is not supported over remote plugin-runner gateway", http.StatusNotImplemented)
}

func (a *gatewayBackedAPI) ReceiveSharedChannelAttachmentSyncMsg(_, _ string, _ *model.FileInfo, _ io.Reader) (*model.FileInfo, error) {
	return nil, errors.New("ReceiveSharedChannelAttachmentSyncMsg is Mode-1-only and unsupported in plugin-runner")
}

const maxUploadDataBytes = 64 << 20 // 64 MiB

func (a *gatewayBackedAPI) UploadData(us *model.UploadSession, rd io.Reader) (*model.FileInfo, error) {
	if us == nil {
		return nil, errors.New("v1supervisor: UploadData requires a non-nil UploadSession")
	}
	if rd == nil {
		return nil, errors.New("v1supervisor: UploadData requires a non-nil reader")
	}
	data, err := io.ReadAll(io.LimitReader(rd, maxUploadDataBytes+1))
	if err != nil {
		return nil, fmt.Errorf("v1supervisor: UploadData read: %w", err)
	}
	if int64(len(data)) > maxUploadDataBytes {
		return nil, fmt.Errorf("v1supervisor: UploadData payload exceeds %d byte limit", maxUploadDataBytes)
	}
	fi, appErr := a.API.UploadFile(data, us.ChannelId, us.Filename)
	if appErr != nil {
		return nil, appErr
	}
	return fi, nil
}

// resolveV1Bundle locates plugin.json in bundleDir (supporting both flat extraction
// <bundleDir>/plugin.json and standard Mattermost tarball extraction <bundleDir>/<id>/plugin.json).
func resolveV1Bundle(bundleDir string) (string, *model.BundleInfo, error) {
	absDir, err := filepath.Abs(bundleDir)
	if err != nil {
		return "", nil, fmt.Errorf("v1supervisor: resolve bundle dir %q: %w", bundleDir, err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return "", nil, fmt.Errorf("v1supervisor: stat bundle dir %q: %w", absDir, err)
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("v1supervisor: bundle path %q is not a directory", absDir)
	}

	direct := model.BundleInfoForPath(absDir)
	if direct.Manifest != nil && direct.ManifestError == nil {
		return absDir, direct, nil
	}

	// Standard Mattermost plugin tarballs unpack into a single top-level directory (<plugin-id>/).
	entries, readErr := os.ReadDir(absDir)
	if readErr != nil {
		return "", nil, fmt.Errorf("v1supervisor: read bundle dir %q: %w", absDir, readErr)
	}
	var foundRoot string
	var foundInfo *model.BundleInfo
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		candidateDir := filepath.Join(absDir, entry.Name())
		candidate := model.BundleInfoForPath(candidateDir)
		if candidate.Manifest != nil && candidate.ManifestError == nil {
			if foundInfo != nil {
				return "", nil, fmt.Errorf("v1supervisor: multiple plugin manifests found under %q", absDir)
			}
			foundRoot = candidateDir
			foundInfo = candidate
		}
	}
	if foundInfo != nil {
		return foundRoot, foundInfo, nil
	}

	if direct.ManifestError != nil {
		return "", nil, fmt.Errorf("v1supervisor: parse plugin manifest in %q: %w", absDir, direct.ManifestError)
	}
	return "", nil, fmt.Errorf("v1supervisor: no plugin.json manifest found in %q", absDir)
}

// resolveV1Executable finds the OS/arch v1 executable declared in plugin.json and
// ensures it resolves to a regular file strictly inside bundleRoot.
func resolveV1Executable(bundleRoot string, manifest *model.Manifest) (string, error) {
	if manifest == nil || !manifest.HasServer() {
		return "", errors.New("v1supervisor: plugin manifest has no server section")
	}
	relExec := manifest.GetExecutableForRuntime(runtime.GOOS, runtime.GOARCH)
	if relExec == "" {
		return "", fmt.Errorf("v1supervisor: no backend executable in manifest %q for %s/%s", manifest.Id, runtime.GOOS, runtime.GOARCH)
	}
	if filepath.IsAbs(relExec) || strings.HasPrefix(relExec, "/") || strings.HasPrefix(relExec, "\\") {
		return "", fmt.Errorf("v1supervisor: executable path %q must be relative to bundle dir", relExec)
	}

	cleaned := filepath.Clean(filepath.Join(".", relExec))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("v1supervisor: executable path %q escapes bundle dir", relExec)
	}

	fullPath := filepath.Join(bundleRoot, cleaned)
	relCheck, err := filepath.Rel(bundleRoot, fullPath)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("v1supervisor: executable path %q escapes bundle dir", relExec)
	}

	stat, err := os.Lstat(fullPath)
	if err != nil {
		return "", fmt.Errorf("v1supervisor: stat executable %q: %w", fullPath, err)
	}
	if stat.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(fullPath)
		if err != nil {
			return "", fmt.Errorf("v1supervisor: resolve executable symlink %q: %w", fullPath, err)
		}
		realRoot, err := filepath.EvalSymlinks(bundleRoot)
		if err != nil {
			realRoot = bundleRoot
		}
		relResolved, err := filepath.Rel(realRoot, resolved)
		if err != nil || relResolved == ".." || strings.HasPrefix(relResolved, ".."+string(os.PathSeparator)) {
			return "", fmt.Errorf("v1supervisor: executable symlink %q escapes bundle dir", relExec)
		}
		stat, err = os.Stat(resolved)
		if err != nil {
			return "", fmt.Errorf("v1supervisor: stat resolved executable %q: %w", resolved, err)
		}
		fullPath = resolved
	}
	if !stat.Mode().IsRegular() {
		return "", fmt.Errorf("v1supervisor: executable %q is not a regular file", fullPath)
	}
	return fullPath, nil
}
