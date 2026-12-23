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

	// DSNFile is an optional 0600/0400 Postgres DSN file (MM_PLUGIN_DB_DSN_FILE)
	// opened via sdk.OpenStableDB inside plugin-runner and never exposed to the v1 child.
	DSNFile string

	// DatabaseAccess (MM_PLUGIN_DB_ACCESS) is empty for no database access, or all_tables.
	// It must match whether DSNFile is set.
	DatabaseAccess string

	// SQLDriverName overrides the database/sql driver name (defaults to "postgres").
	SQLDriverName string

	// Logger receives child stdout/stderr and supervisor lifecycle logs.
	Logger *mlog.Logger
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

	mu         sync.RWMutex
	sup        *plugin.BundleSupervisor
	dispatcher plugin.LegacyCallFunc
	apiCloser  io.Closer
	dbDriver   *StableDBDriver
	activated  atomic.Bool
	stopped    atomic.Bool
}

var (
	_ PluginTarget       = (*V1Supervisor)(nil)
	_ ConfigurableTarget = (*V1Supervisor)(nil)
	_ StoppableTarget    = (*V1Supervisor)(nil)
	_ HealthTarget       = (*V1Supervisor)(nil)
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
	if err = checkV1Executable(bundleRoot, bundleInfo.Manifest); err != nil {
		return nil, err
	}

	var dbDriver *StableDBDriver
	dsnFile := strings.TrimSpace(cfg.DSNFile)
	if err = checkDatabaseAccess(strings.TrimSpace(cfg.DatabaseAccess), dsnFile); err != nil {
		return nil, fmt.Errorf("v1supervisor: plugin %q: %w", bundleInfo.Manifest.Id, err)
	}
	if dsnFile != "" {
		dbDriver, err = NewStableDBDriverFromFile(cfg.SQLDriverName, dsnFile)
		if err != nil {
			return nil, fmt.Errorf("v1supervisor: init DB driver for %q: %w", bundleInfo.Manifest.Id, err)
		}
	}

	return &V1Supervisor{
		cfg:        cfg,
		bundleInfo: bundleInfo,
		bundleRoot: bundleRoot,
		dbDriver:   dbDriver,
	}, nil
}

// Manifest returns the parsed plugin.json manifest for the supervised v1 bundle.
func (s *V1Supervisor) Manifest() *model.Manifest {
	return s.bundleInfo.Manifest
}

// child returns the running supervisor, or nil when no child is running.
func (s *V1Supervisor) child() *plugin.BundleSupervisor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sup
}

// OnConfigurationChange forwards runtime configuration updates to the supervised v1 child.
// During initial Runner.Activate() startup (before OnActivate spawns the child), this is a
// no-op because Mattermost's go-plugin hooksRPCServer.OnActivate runs SetAPI ->
// OnConfigurationChange -> OnActivate atomically inside the child before OnActivate returns.
func (s *V1Supervisor) OnConfigurationChange() error {
	if !s.activated.Load() {
		return nil
	}
	sup := s.child()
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

	// A nil *StableDBDriver must reach the supervisor as a nil interface.
	var driver plugin.AppDriver
	if s.dbDriver != nil {
		driver = s.dbDriver
	}

	sup, err := plugin.StartBundleSupervisor(plugin.BundleSupervisorConfig{
		BundleInfo: s.bundleInfo,
		API:        gwAPI,
		Driver:     driver,
		Logger:     s.cfg.Logger,
		Env:        childEnv,
	})
	if err != nil {
		_ = apiCloser.Close()
		s.mu.Unlock()
		return fmt.Errorf("v1supervisor: start v1 plugin %q: %w", s.bundleInfo.Manifest.Id, err)
	}
	s.sup = sup
	s.apiCloser = apiCloser
	s.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		done <- sup.Hooks().OnActivate()
	}()

	select {
	case <-ctx.Done():
		_ = s.Stop()
		return ctx.Err()
	case activateErr := <-done:
		if activateErr != nil {
			_ = s.Stop()
			return fmt.Errorf("v1supervisor: OnActivate failed for %q: %w", s.bundleInfo.Manifest.Id, activateErr)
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
	sup := s.child()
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
	dbDriver := s.dbDriver
	s.sup = nil
	s.dispatcher = nil
	s.apiCloser = nil
	s.dbDriver = nil
	s.mu.Unlock()

	if sup != nil {
		sup.Shutdown()
	}
	var firstErr error
	if dbDriver != nil {
		dbDriver.ShutdownConns(s.bundleInfo.Manifest.Id)
		firstErr = dbDriver.Close()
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
		resp, err := dispatcher(ctx, method, payload)
		if err != nil {
			return nil, err
		}
		// The plugin's process may have died, but a hook without an error result cannot say so.
		if err := s.Ping(); err != nil {
			return nil, fmt.Errorf("v1supervisor: the plugin does not run: %w", err)
		}
		return resp, nil
	}
}

// ServeHTTP forwards inbound :8443 HTTP requests directly to the supervised v1 child's
// ServeHTTP hook over the pod-local go-plugin UDS MuxBroker.
func (s *V1Supervisor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.activated.Load() {
		http.Error(w, "plugin not active", http.StatusServiceUnavailable)
		return
	}
	sup := s.child()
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
	sup := s.child()
	if sup == nil {
		return errors.New("v1supervisor: child not running")
	}
	return sup.Ping()
}

// PerformHealthCheck reports a child that died or no longer answers, by the rules of Core's health
// check for v1 plugins.
func (s *V1Supervisor) PerformHealthCheck() error {
	sup := s.child()
	if sup == nil {
		return errors.New("v1supervisor: child not running")
	}
	return sup.PerformHealthCheck()
}

// ImplementedHooks returns the hook names reported by the supervised v1 child.
func (s *V1Supervisor) ImplementedHooks() []string {
	sup := s.child()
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
	baseAPI, closer := plugin.NewRPCClientAPI(gwClient.CallLegacyAPI)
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
	resp, err := a.gwClient.RelayPluginHTTP(req.Context(), req)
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

// checkV1Executable ensures the OS/arch v1 executable declared in plugin.json
// resolves to a regular file strictly inside bundleRoot.
func checkV1Executable(bundleRoot string, manifest *model.Manifest) error {
	if manifest == nil || !manifest.HasServer() {
		return errors.New("v1supervisor: plugin manifest has no server section")
	}
	relExec := manifest.GetExecutableForRuntime(runtime.GOOS, runtime.GOARCH)
	if relExec == "" {
		return fmt.Errorf("v1supervisor: no backend executable in manifest %q for %s/%s", manifest.Id, runtime.GOOS, runtime.GOARCH)
	}
	if filepath.IsAbs(relExec) || strings.HasPrefix(relExec, "/") || strings.HasPrefix(relExec, "\\") {
		return fmt.Errorf("v1supervisor: executable path %q must be relative to bundle dir", relExec)
	}

	cleaned := filepath.Clean(filepath.Join(".", relExec))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("v1supervisor: executable path %q escapes bundle dir", relExec)
	}

	fullPath := filepath.Join(bundleRoot, cleaned)
	relCheck, err := filepath.Rel(bundleRoot, fullPath)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("v1supervisor: executable path %q escapes bundle dir", relExec)
	}

	stat, err := os.Lstat(fullPath)
	if err != nil {
		return fmt.Errorf("v1supervisor: stat executable %q: %w", fullPath, err)
	}
	if stat.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(fullPath)
		if err != nil {
			return fmt.Errorf("v1supervisor: resolve executable symlink %q: %w", fullPath, err)
		}
		realRoot, err := filepath.EvalSymlinks(bundleRoot)
		if err != nil {
			realRoot = bundleRoot
		}
		relResolved, err := filepath.Rel(realRoot, resolved)
		if err != nil || relResolved == ".." || strings.HasPrefix(relResolved, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("v1supervisor: executable symlink %q escapes bundle dir", relExec)
		}
		stat, err = os.Stat(resolved)
		if err != nil {
			return fmt.Errorf("v1supervisor: stat resolved executable %q: %w", resolved, err)
		}
		fullPath = resolved
	}
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("v1supervisor: executable %q is not a regular file", fullPath)
	}
	return nil
}
