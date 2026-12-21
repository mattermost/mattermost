// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

// HookPolicy defines the explicit per-hook timeout and fail-open / fail-closed policy
// enforced by V2PluginRuntime on Core-to-plugin dispatch.
type HookPolicy struct {
	Timeout    time.Duration
	FailPolicy filters.FailPolicy
}

// V2HookPolicies is the explicit per-hook timeout and fail-policy table for Plugin v2.
// FilterStore entries for a plugin may tighten a hook from FailOpen to FailClosed
// (e.g., channel guards), and the server enforces these caps on every outbound call.
var V2HookPolicies = map[string]HookPolicy{
	sdk.HookMessageWillBePosted:   {Timeout: filters.CapClass2Validator, FailPolicy: filters.FailOpen},
	sdk.HookMessageWillBeUpdated:  {Timeout: filters.CapClass2Validator, FailPolicy: filters.FailOpen},
	sdk.HookMessageHasBeenPosted:  {Timeout: 3 * time.Second, FailPolicy: filters.FailOpen},
	sdk.HookExecuteCommand:        {Timeout: filters.CapClass3Interactive, FailPolicy: filters.FailClosed},
	sdk.HookOnConfigurationChange: {Timeout: filters.CapClass4Lifecycle, FailPolicy: filters.FailOpen},
	"OnActivate":                  {Timeout: filters.CapClass4Lifecycle, FailPolicy: filters.FailClosed},
	sdk.HookOnDeactivate:          {Timeout: filters.CapClass4Lifecycle, FailPolicy: filters.FailOpen},
}

func hookPolicyFor(hookName string) HookPolicy {
	if p, ok := V2HookPolicies[hookName]; ok {
		return p
	}
	return HookPolicy{Timeout: 5 * time.Second, FailPolicy: filters.FailOpen}
}

type managedV2Plugin struct {
	pluginID    string
	mode        PluginMode
	bundle      *model.BundleInfo
	manifest    *model.Manifest
	state       int
	lastError   string
	implemented map[string]bool

	// Mode 3 (local UDS) fields.
	pluginSock  string
	gatewaySock string
	gwSrv       *http.Server
	gwLn        net.Listener
	cmd         *exec.Cmd
	procDone    chan struct{}

	// Shared HTTP/UDS or mTLS client + streaming ServeHTTP reverse proxy.
	httpClient  *http.Client
	hookBaseURL string
	httpProxy   http.Handler
	resolver    *transport.EndpointResolver

	// Mode 2 (remote plugin-runner) fields.
	bridgeClient  *transport.BridgeClient
	mode2Hooks    plugin.Hooks
	mode2HooksErr plugin.HooksWithRPCErr
	mode2Closer   io.Closer

	// Optional hook timeout override (used by tests to exercise fail-open/fail-closed fast).
	hookTimeoutOverride time.Duration
}

// V2PluginRuntime implements PluginRuntime for:
//   - Mode 2: v1 plugins hosted remotely behind plugin-runner over mTLS HTTP/2 (gob bridge + streaming reverse proxy)
//   - Mode 3: native v2 plugins launched locally by Core over 0600 Linux UDS (no HashiCorp go-plugin)
//   - Mode 4: native v2 plugins hosted remotely over mTLS HTTP/2
type V2PluginRuntime struct {
	ch  *Channels
	env *plugin.Environment

	mu      sync.RWMutex
	plugins map[string]*managedV2Plugin
	runDir  string
}

func NewV2PluginRuntime(ch *Channels, env *plugin.Environment) *V2PluginRuntime {
	return &V2PluginRuntime{
		ch:      ch,
		env:     env,
		plugins: make(map[string]*managedV2Plugin),
	}
}

func (r *V2PluginRuntime) log() mlog.LoggerIFace {
	if r.ch != nil && r.ch.srv != nil {
		return r.ch.srv.Log()
	}
	l, _ := mlog.NewLogger()
	return l
}

func (r *V2PluginRuntime) ensureRunDir() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runDir != "" {
		if err := os.MkdirAll(r.runDir, 0700); err == nil {
			return r.runDir, nil
		}
	}
	dir, err := os.MkdirTemp("", "mm-pv2-*")
	if err != nil {
		return "", err
	}
	_ = os.Chmod(dir, 0700)
	r.runDir = dir
	return dir, nil
}

func (r *V2PluginRuntime) HasPlugin(pluginID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.plugins[pluginID]
	return ok
}

func (r *V2PluginRuntime) Activate(pluginID string) (*model.Manifest, bool, error) {
	var bundle *model.BundleInfo
	if r.env != nil {
		if avail, err := r.env.Available(); err == nil {
			for _, b := range avail {
				if b.Manifest != nil && b.Manifest.Id == pluginID {
					bundle = b
					break
				}
			}
		}
	}
	var regEntry *registry.PluginEntry
	if r.ch != nil && r.ch.srv != nil {
		if reg := r.ch.srv.PluginV2Registry(); reg != nil {
			if e, ok := reg.Get(pluginID); ok && e != nil {
				cp := *e
				regEntry = &cp
			}
		}
	}
	var manifest *model.Manifest
	if bundle != nil {
		manifest = bundle.Manifest
	}
	mode := ResolvePluginPlacement(manifest, regEntry)
	if bundle == nil && regEntry != nil {
		manifest = &model.Manifest{
			Id:              pluginID,
			Name:            pluginID,
			Version:         "remote",
			ProtocolVersion: regEntry.ProtocolVersion,
			Runtime:         string(regEntry.Runtime),
			Hooks:           append([]string(nil), regEntry.Hooks...),
		}
		bundle = &model.BundleInfo{
			Path:     "remote://" + pluginID,
			Manifest: manifest,
		}
	}
	if bundle == nil {
		return nil, false, fmt.Errorf("pluginv2 runtime: plugin %q not found", pluginID)
	}
	return r.ActivateWithBundle(bundle, mode)
}

func (r *V2PluginRuntime) ActivateWithBundle(bundle *model.BundleInfo, mode PluginMode) (*model.Manifest, bool, error) {
	if bundle == nil || bundle.Manifest == nil {
		return nil, false, errors.New("pluginv2 runtime: nil bundle or manifest")
	}
	pluginID := bundle.Manifest.Id

	r.mu.RLock()
	existing, ok := r.plugins[pluginID]
	if ok && existing.state == model.PluginStateRunning && existing.mode == mode {
		m := existing.manifest
		r.mu.RUnlock()
		return m, false, nil
	}
	r.mu.RUnlock()

	if r.ch != nil && r.ch.srv != nil {
		if err := r.ch.srv.ensurePluginV2Services(); err != nil {
			return nil, false, fmt.Errorf("pluginv2 runtime: init gateway services: %w", err)
		}
		r.ch.srv.SyncPluginV2GrantFromManifest(bundle.Manifest)
		if fs := r.ch.srv.PluginV2FilterStore(); fs != nil {
			fs.ReactivateForPlugin(pluginID)
		}
	}

	var (
		mp  *managedV2Plugin
		err error
	)
	switch mode {
	case PluginMode3LocalUDS:
		mp, err = r.activateMode3LocalUDS(bundle)
	case PluginMode2RemoteRunner:
		mp, err = r.activateMode2RemoteRunner(bundle)
	case PluginMode4RemoteV2:
		mp, err = r.activateMode4RemoteV2(bundle)
	default:
		return nil, false, fmt.Errorf("pluginv2 runtime: unsupported mode %s for %q", mode, pluginID)
	}
	if err != nil {
		r.mu.Lock()
		r.plugins[pluginID] = &managedV2Plugin{
			pluginID:  pluginID,
			mode:      mode,
			bundle:    bundle,
			manifest:  bundle.Manifest,
			state:     model.PluginStateFailedToStart,
			lastError: err.Error(),
		}
		r.mu.Unlock()
		return nil, false, err
	}

	r.mu.Lock()
	r.plugins[pluginID] = mp
	r.mu.Unlock()

	r.log().Info("Activated plugin via PluginRuntime v2",
		mlog.String("plugin_id", pluginID),
		mlog.String("mode", mode.String()),
	)
	return mp.manifest, true, nil
}

// AttachExternalUDSPlugin attaches an already-running v2 sdk.Server listening on pluginSock
// to V2PluginRuntime (primarily for in-process parity/integration tests).
func (r *V2PluginRuntime) AttachExternalUDSPlugin(manifest *model.Manifest, pluginSock string) error {
	if manifest == nil || manifest.Id == "" {
		return errors.New("pluginv2 runtime: manifest with id is required")
	}
	if r.ch != nil && r.ch.srv != nil {
		if err := r.ch.srv.ensurePluginV2Services(); err != nil {
			return err
		}
		r.ch.srv.SyncPluginV2GrantFromManifest(manifest)
	}

	tr := newUDSTransport(pluginSock)
	client := &http.Client{Transport: tr}
	mp := &managedV2Plugin{
		pluginID:    manifest.Id,
		mode:        PluginMode3LocalUDS,
		bundle:      &model.BundleInfo{Path: "uds://" + pluginSock, Manifest: manifest},
		manifest:    manifest,
		state:       model.PluginStateRunning,
		pluginSock:  pluginSock,
		httpClient:  client,
		hookBaseURL: "http://unix",
		implemented: make(map[string]bool),
	}
	mp.httpProxy = r.buildMode3StreamingProxy(manifest.Id, tr)
	r.discoverV2Implemented(context.Background(), mp)

	r.mu.Lock()
	r.plugins[manifest.Id] = mp
	r.mu.Unlock()
	return nil
}

// SetHookTimeoutOverride overrides per-hook timeouts for pluginID (used by tests to
// exercise fail-open and fail-closed timeout enforcement quickly).
func (r *V2PluginRuntime) SetHookTimeoutOverride(pluginID string, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if mp, ok := r.plugins[pluginID]; ok {
		mp.hookTimeoutOverride = d
	}
}

func (r *V2PluginRuntime) activateMode3LocalUDS(bundle *model.BundleInfo) (*managedV2Plugin, error) {
	pluginID := bundle.Manifest.Id
	execRel := bundle.Manifest.GetExecutableForRuntime(runtime.GOOS, runtime.GOARCH)
	if execRel == "" {
		return nil, fmt.Errorf("pluginv2 mode3: manifest %q has no executable for %s-%s", pluginID, runtime.GOOS, runtime.GOARCH)
	}
	execPath := filepath.Join(bundle.Path, filepath.Clean(execRel))
	if !strings.HasPrefix(execPath, filepath.Clean(bundle.Path)+string(os.PathSeparator)) {
		return nil, fmt.Errorf("pluginv2 mode3: executable path %q escapes bundle dir", execRel)
	}

	runDir, err := r.ensureRunDir()
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode3: create socket dir: %w", err)
	}
	slug := shortPluginSlug(pluginID)
	pluginSock := sdk.SocketPathForPlugin(runDir, slug)
	gwSock := sdk.SocketPathForPlugin(runDir, "gw-"+slug)
	_ = os.Remove(pluginSock)
	_ = os.Remove(gwSock)

	// Start per-plugin 0600 Linux UDS Gateway listener so the child can call Core RPCs immediately.
	gwLn, err := net.Listen("unix", gwSock)
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode3: listen gateway UDS %q: %w", gwSock, err)
	}
	if err := os.Chmod(gwSock, 0600); err != nil {
		_ = gwLn.Close()
		_ = os.Remove(gwSock)
		return nil, fmt.Errorf("pluginv2 mode3: chmod gateway UDS: %w", err)
	}

	var gwHandler http.Handler
	if r.ch != nil && r.ch.srv != nil {
		scoped := r.ch.srv.PluginV2ScopedGateway()
		backend := r.ch.srv.PluginV2GatewayBackend()
		if scoped != nil && backend != nil {
			gwHandler = gateway.NewMode3V2GatewayHandler(pluginID, scoped, gateway.NewV2Dispatcher(backend))
		}
	}
	if gwHandler == nil {
		gwHandler = http.NotFoundHandler()
	}
	gwSrv := &http.Server{
		Handler:           gwHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if srvErr := gwSrv.Serve(gwLn); srvErr != nil && !errors.Is(srvErr, http.ErrServerClosed) && !errors.Is(srvErr, net.ErrClosed) {
			r.log().Warn("Mode 3 UDS gateway server stopped", mlog.String("plugin_id", pluginID), mlog.Err(srvErr))
		}
	}()

	cmd := exec.Command(execPath)
	cmd.Dir = bundle.Path
	cmd.Env = sdk.BuildMode3ChildEnv(os.Environ(), map[string]string{
		"MM_PLUGIN_ID":             pluginID,
		"MM_PLUGIN_MODE":           sdk.ModeLocal,
		"MM_PLUGIN_SOCKET_PATH":    pluginSock,
		"MM_PLUGIN_GATEWAY_SOCKET": gwSock,
		"MM_PLUGIN_PROBE_ADDR":     "disabled",
	})
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		_ = gwSrv.Close()
		_ = os.Remove(gwSock)
		return nil, fmt.Errorf("pluginv2 mode3: start %q: %w", execPath, err)
	}

	procDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(procDone)
	}()

	tr := newUDSTransport(pluginSock)
	client := &http.Client{Transport: tr}

	// Poll GET /readyz over the plugin UDS until 200 OK or activation timeout.
	timeout := hookPolicyFor("OnActivate").Timeout
	deadline := time.Now().Add(timeout)
	ready := false
	for time.Now().Before(deadline) {
		select {
		case <-procDone:
			_ = gwSrv.Close()
			_ = os.Remove(gwSock)
			_ = os.Remove(pluginSock)
			return nil, fmt.Errorf("pluginv2 mode3: plugin %q exited before ready: %s", pluginID, strings.TrimSpace(stderrBuf.String()))
		default:
		}
		reqCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://unix/readyz", nil)
		resp, reqErr := client.Do(req)
		cancel()
		if reqErr == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-procDone:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
		}
		_ = gwSrv.Close()
		_ = os.Remove(gwSock)
		_ = os.Remove(pluginSock)
		return nil, fmt.Errorf("pluginv2 mode3: plugin %q timed out waiting for /readyz (%v): %s", pluginID, timeout, strings.TrimSpace(stderrBuf.String()))
	}

	mp := &managedV2Plugin{
		pluginID:    pluginID,
		mode:        PluginMode3LocalUDS,
		bundle:      bundle,
		manifest:    bundle.Manifest,
		state:       model.PluginStateRunning,
		implemented: make(map[string]bool),
		pluginSock:  pluginSock,
		gatewaySock: gwSock,
		gwSrv:       gwSrv,
		gwLn:        gwLn,
		cmd:         cmd,
		procDone:    procDone,
		httpClient:  client,
		hookBaseURL: "http://unix",
		httpProxy:   r.buildMode3StreamingProxy(pluginID, tr),
	}
	r.discoverV2Implemented(context.Background(), mp)
	return mp, nil
}

func (r *V2PluginRuntime) activateMode2RemoteRunner(bundle *model.BundleInfo) (*managedV2Plugin, error) {
	pluginID := bundle.Manifest.Id
	entry, reloader, resolver, err := r.remoteTransportPrereqs(pluginID)
	if err != nil {
		return nil, err
	}

	bridgeClient := transport.NewBridgeClient(pluginID, entry.SAN, reloader, resolver)

	// Query Implemented() from plugin-runner via gob-encoded Bridge RPC.
	ctx, cancel := context.WithTimeout(context.Background(), hookPolicyFor("OnActivate").Timeout)
	defer cancel()
	rawImpl, err := bridgeClient.Call(ctx, "Implemented", nil)
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode2: query Implemented for %q: %w", pluginID, err)
	}
	var implList []string
	if len(rawImpl) > 0 {
		if decErr := gob.NewDecoder(bytes.NewReader(rawImpl)).Decode(&implList); decErr != nil {
			return nil, fmt.Errorf("pluginv2 mode2: decode Implemented for %q: %w", pluginID, decErr)
		}
	}

	ml, _ := mlog.NewLogger()
	rpcHooks, rpcHooksErr, closer := plugin.NewRPCClientHooks(bridgeClient.Call, ml, implList)
	implMap := make(map[string]bool, len(implList))
	for _, h := range implList {
		implMap[h] = true
	}

	proxy := r.buildRemoteStreamingProxy(pluginID, entry.SAN, reloader, resolver)
	return &managedV2Plugin{
		pluginID:      pluginID,
		mode:          PluginMode2RemoteRunner,
		bundle:        bundle,
		manifest:      bundle.Manifest,
		state:         model.PluginStateRunning,
		implemented:   implMap,
		resolver:      resolver,
		bridgeClient:  bridgeClient,
		mode2Hooks:    rpcHooks,
		mode2HooksErr: rpcHooksErr,
		mode2Closer:   closer,
		httpProxy:     proxy,
	}, nil
}

func (r *V2PluginRuntime) activateMode4RemoteV2(bundle *model.BundleInfo) (*managedV2Plugin, error) {
	pluginID := bundle.Manifest.Id
	entry, reloader, resolver, err := r.remoteTransportPrereqs(pluginID)
	if err != nil {
		return nil, err
	}

	tr := &http.Transport{
		TLSClientConfig:     reloader.ClientTLSConfig(entry.SAN),
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
	}
	client := &http.Client{Transport: tr}
	eps, err := resolver.NextEndpoints()
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode4: resolve endpoints for %q: %w", pluginID, err)
	}

	mp := &managedV2Plugin{
		pluginID:    pluginID,
		mode:        PluginMode4RemoteV2,
		bundle:      bundle,
		manifest:    bundle.Manifest,
		state:       model.PluginStateRunning,
		implemented: make(map[string]bool),
		resolver:    resolver,
		httpClient:  client,
		hookBaseURL: "https://" + eps[0],
		httpProxy:   r.buildRemoteStreamingProxy(pluginID, entry.SAN, reloader, resolver),
	}

	// Verify the remote Mode 4 pod is actually reachable and ready before marking Running.
	readyCtx, readyCancel := context.WithTimeout(context.Background(), hookPolicyFor("OnActivate").Timeout)
	defer readyCancel()
	readyReq, reqErr := http.NewRequestWithContext(readyCtx, http.MethodGet, r.pluginBaseURL(mp)+"/readyz", nil)
	if reqErr != nil {
		return nil, fmt.Errorf("pluginv2 mode4: build readyz request for %q: %w", pluginID, reqErr)
	}
	readyResp, doErr := client.Do(readyReq)
	if doErr != nil {
		return nil, fmt.Errorf("pluginv2 mode4: readyz probe failed for %q: %w", pluginID, doErr)
	}
	_ = readyResp.Body.Close()
	if readyResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pluginv2 mode4: readyz returned HTTP %d for %q", readyResp.StatusCode, pluginID)
	}

	r.discoverV2Implemented(context.Background(), mp)
	return mp, nil
}

func (r *V2PluginRuntime) remoteTransportPrereqs(pluginID string) (registry.PluginEntry, *mtls.CertReloader, *transport.EndpointResolver, error) {
	if r.ch == nil || r.ch.srv == nil {
		return registry.PluginEntry{}, nil, nil, errors.New("pluginv2 runtime: server unavailable")
	}
	reg := r.ch.srv.PluginV2Registry()
	if reg == nil {
		return registry.PluginEntry{}, nil, nil, fmt.Errorf("pluginv2 runtime: registry unavailable for %q", pluginID)
	}
	entry, ok := reg.Get(pluginID)
	if !ok || entry == nil {
		return registry.PluginEntry{}, nil, nil, fmt.Errorf("pluginv2 runtime: %q not in PluginV2Registry", pluginID)
	}
	reloader := r.ch.srv.PluginV2CertReloader()
	if reloader == nil {
		return registry.PluginEntry{}, nil, nil, fmt.Errorf("pluginv2 runtime: mTLS reloader unavailable for remote plugin %q", pluginID)
	}
	if len(entry.Endpoints) == 0 {
		return registry.PluginEntry{}, nil, nil, fmt.Errorf("pluginv2 runtime: no endpoints configured for remote plugin %q", pluginID)
	}
	resolver := transport.NewEndpointResolver(transport.ResolverConfig{
		Mode: transport.ModeEndpointSlice,
		Port: "8443",
	})
	resolver.UpdateEndpoints(entry.Endpoints)
	return *entry, reloader, resolver, nil
}

func (r *V2PluginRuntime) SyncRemoteRegistryPlugins(enabled bool) {
	if r.ch == nil || r.ch.srv == nil {
		return
	}
	reg := r.ch.srv.PluginV2Registry()
	if reg == nil {
		return
	}
	entries := reg.List()
	var states map[string]*model.PluginState
	if r.ch.cfgSvc != nil && r.ch.cfgSvc.Config() != nil {
		states = r.ch.cfgSvc.Config().PluginSettings.PluginStates
	}
	for _, entry := range entries {
		if entry.Placement != registry.PlacementRemote {
			continue
		}
		pluginEnabled := enabled
		if st, ok := states[entry.PluginID]; ok && st != nil && !st.Enable {
			pluginEnabled = false
		}
		if !pluginEnabled {
			r.Deactivate(entry.PluginID)
			continue
		}
		if r.IsActive(entry.PluginID) {
			continue
		}
		if _, _, err := r.Activate(entry.PluginID); err != nil {
			r.log().Warn("Failed to activate remote plugin from PluginV2Registry",
				mlog.String("plugin_id", entry.PluginID),
				mlog.Err(err),
			)
		}
	}
}

func (r *V2PluginRuntime) discoverV2Implemented(ctx context.Context, mp *managedV2Plugin) {
	for _, h := range mp.manifest.Hooks {
		mp.implemented[h] = true
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, r.pluginBaseURL(mp)+"/v2/implemented", nil)
	if err != nil {
		return
	}
	resp, err := mp.httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var out struct {
		Hooks []string `json:"hooks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err == nil {
		for _, h := range out.Hooks {
			mp.implemented[h] = true
		}
	}
}

func (r *V2PluginRuntime) Deactivate(pluginID string) bool {
	r.mu.Lock()
	mp, ok := r.plugins[pluginID]
	if !ok {
		r.mu.Unlock()
		return false
	}
	wasRunning := mp.state == model.PluginStateRunning
	mp.state = model.PluginStateNotRunning
	r.mu.Unlock()

	if r.ch != nil {
		r.ch.unregisterPluginCommands(pluginID)
		if r.ch.srv != nil {
			if fs := r.ch.srv.PluginV2FilterStore(); fs != nil {
				fs.DeactivateForPlugin(pluginID)
			}
		}
	}

	if wasRunning {
		ctx, cancel := context.WithTimeout(context.Background(), hookPolicyFor(sdk.HookOnDeactivate).Timeout)
		switch mp.mode {
		case PluginMode2RemoteRunner:
			if mp.bridgeClient != nil {
				_, _ = mp.bridgeClient.Call(ctx, transport.MethodDeactivateCluster, nil)
			}
			if mp.mode2Closer != nil {
				_ = mp.mode2Closer.Close()
			}
		case PluginMode3LocalUDS, PluginMode4RemoteV2:
			if mp.httpClient != nil {
				_, _ = r.invokeV2HookJSON(ctx, mp, sdk.HookOnDeactivate, []byte("{}"))
			}
		}
		cancel()
	}

	if mp.cmd != nil && mp.cmd.Process != nil {
		_ = mp.cmd.Process.Signal(syscall.SIGTERM)
		if mp.procDone != nil {
			select {
			case <-mp.procDone:
			case <-time.After(5 * time.Second):
				_ = mp.cmd.Process.Kill()
				<-mp.procDone
			}
		}
	}
	if mp.gwSrv != nil {
		_ = mp.gwSrv.Close()
	}
	if mp.pluginSock != "" && mp.cmd != nil {
		_ = os.Remove(mp.pluginSock)
	}
	if mp.gatewaySock != "" {
		_ = os.Remove(mp.gatewaySock)
	}
	return wasRunning
}

func (r *V2PluginRuntime) IsActive(pluginID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	mp, ok := r.plugins[pluginID]
	return ok && mp.state == model.PluginStateRunning
}

func (r *V2PluginRuntime) Active() []*model.BundleInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*model.BundleInfo
	for _, mp := range r.plugins {
		if mp.state == model.PluginStateRunning && mp.bundle != nil {
			out = append(out, mp.bundle)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Manifest.Id < out[j].Manifest.Id
	})
	return out
}

func (r *V2PluginRuntime) Shutdown() {
	r.mu.RLock()
	ids := make([]string, 0, len(r.plugins))
	for id := range r.plugins {
		ids = append(ids, id)
	}
	r.mu.RUnlock()
	for _, id := range ids {
		r.Deactivate(id)
	}
	r.mu.Lock()
	runDir := r.runDir
	r.runDir = ""
	r.mu.Unlock()
	if runDir != "" {
		_ = os.RemoveAll(runDir)
	}
}

func (r *V2PluginRuntime) Statuses() (model.PluginStatuses, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(model.PluginStatuses, 0, len(r.plugins))
	for _, mp := range r.plugins {
		name := mp.pluginID
		version := ""
		if mp.manifest != nil {
			if mp.manifest.Name != "" {
				name = mp.manifest.Name
			}
			version = mp.manifest.Version
		}
		path := ""
		if mp.bundle != nil {
			path = mp.bundle.Path
		}
		out = append(out, &model.PluginStatus{
			PluginId:    mp.pluginID,
			PluginPath:  path,
			State:       mp.state,
			Name:        name,
			Version:     version,
			Description: mp.lastError,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PluginId < out[j].PluginId })
	return out, nil
}

func (r *V2PluginRuntime) PerformHealthCheck(pluginID string) error {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return err
	}
	switch mp.mode {
	case PluginMode3LocalUDS:
		if mp.procDone != nil {
			select {
			case <-mp.procDone:
				r.mu.Lock()
				mp.state = model.PluginStateFailedToStart
				r.mu.Unlock()
				return fmt.Errorf("pluginv2 mode3: plugin %q process exited", pluginID)
			default:
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.pluginBaseURL(mp)+"/readyz", nil)
		resp, reqErr := mp.httpClient.Do(req)
		if reqErr != nil {
			return reqErr
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("pluginv2 mode3: /readyz returned %d", resp.StatusCode)
		}
		return nil
	case PluginMode4RemoteV2:
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.pluginBaseURL(mp)+"/readyz", nil)
		resp, reqErr := mp.httpClient.Do(req)
		if reqErr != nil {
			return reqErr
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("pluginv2 mode4: /readyz returned %d", resp.StatusCode)
		}
		return nil
	case PluginMode2RemoteRunner:
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := mp.bridgeClient.Call(ctx, "Implemented", nil)
		return err
	default:
		return ErrPluginNotManagedByRuntime
	}
}

func (r *V2PluginRuntime) OnConfigurationChange(ctx context.Context) {
	list := r.snapshotActiveSorted()
	policy := hookPolicyFor(sdk.HookOnConfigurationChange)
	for _, mp := range list {
		if !mp.implemented[sdk.HookOnConfigurationChange] {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
		var err error
		if mp.mode == PluginMode2RemoteRunner && mp.mode2Hooks != nil {
			err = mp.mode2Hooks.OnConfigurationChange()
		} else {
			_, err = r.invokeV2HookJSON(callCtx, mp, sdk.HookOnConfigurationChange, []byte("{}"))
		}
		cancel()
		if err != nil {
			r.log().Error("Plugin v2 OnConfigurationChange hook failed",
				mlog.String("plugin_id", mp.pluginID),
				mlog.Err(err),
			)
		}
	}
}

func (r *V2PluginRuntime) HooksForPlugin(pluginID string) (plugin.Hooks, error) {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return nil, err
	}
	return r.newV2PluginHooks(mp), nil
}

func (r *V2PluginRuntime) ServeHTTP(pluginID string, pctx *plugin.Context, w http.ResponseWriter, req *http.Request) error {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return err
	}
	if mp.httpProxy == nil {
		http.NotFound(w, req)
		return nil
	}
	cloned := req.Clone(req.Context())
	// Strip any client-supplied actor token before Core mints a signed one.
	cloned.Header.Del(gateway.ActorTokenHeader)
	if pctx != nil {
		if pctx.SessionId != "" {
			cloned.Header.Set(transport.HeaderMattermostSessionID, pctx.SessionId)
		}
		if pctx.RequestId != "" {
			cloned.Header.Set(transport.HeaderRequestID, pctx.RequestId)
		}
	}
	if userID := cloned.Header.Get("Mattermost-User-Id"); userID != "" {
		if token := r.mintActorToken(pluginID, userID, cloned.Header.Get(transport.HeaderMattermostSessionID), cloned.Header.Get(transport.HeaderRequestID)); token != "" {
			cloned.Header.Set(gateway.ActorTokenHeader, token)
		}
	}
	mp.httpProxy.ServeHTTP(w, cloned)
	return nil
}

func (r *V2PluginRuntime) ServeInternalPluginRequest(userID string, w http.ResponseWriter, req *http.Request, sourcePluginID, targetPluginID string) error {
	mp, err := r.activePlugin(targetPluginID)
	if err != nil {
		return err
	}
	pctx := &plugin.Context{
		RequestId: model.NewId(),
		UserAgent: req.UserAgent(),
	}
	cloned := req.Clone(req.Context())
	cloned.Header.Del(gateway.ActorTokenHeader)
	cloned.Header.Set("Mattermost-User-Id", userID)
	if sourcePluginID != "" {
		cloned.Header.Set("Mattermost-Plugin-ID", sourcePluginID)
	} else {
		cloned.Header.Set("Mattermost-Plugin-ID", model.CoreServerPluginID)
	}
	return r.ServeHTTP(mp.pluginID, pctx, w, cloned)
}

func (r *V2PluginRuntime) ExecuteCommand(ctx context.Context, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if mp.mode == PluginMode2RemoteRunner && mp.mode2Hooks != nil {
		return mp.mode2Hooks.ExecuteCommand(pctx, args)
	}

	policy := hookPolicyFor(sdk.HookExecuteCommand)
	callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
	defer cancel()

	sessionID := ""
	requestID := ""
	if pctx != nil {
		sessionID = pctx.SessionId
		requestID = pctx.RequestId
	}
	wireReq := sdk.ExecuteCommandRequest{
		TeamID:     args.TeamId,
		ChannelID:  args.ChannelId,
		UserID:     args.UserId,
		Command:    args.Command,
		RootID:     args.RootId,
		SiteURL:    args.SiteURL,
		ActorToken: r.mintActorToken(pluginID, args.UserId, sessionID, requestID),
	}
	payload, err := json.Marshal(wireReq)
	if err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	rawResp, err := r.invokeV2HookJSON(callCtx, mp, sdk.HookExecuteCommand, payload)
	if err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if len(bytes.TrimSpace(rawResp)) == 0 {
		return &model.CommandResponse{}, nil
	}
	var wireResp sdk.ExecuteCommandResponse
	if err := json.Unmarshal(rawResp, &wireResp); err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return &model.CommandResponse{
		ResponseType: wireResp.ResponseType,
		Text:         wireResp.Text,
		Username:     wireResp.Username,
		IconURL:      wireResp.IconURL,
		Type:         wireResp.Type,
		Props:        wireResp.Props,
		GotoLocation: wireResp.GotoLocation,
	}, nil
}

// DispatchMessageWillBePosted runs Contract A ordered sync interceptors across active
// Mode 2 / Mode 3 / Mode 4 plugins in deterministic PluginId-sorted order.
// FilterStore entries short-circuit non-matching plugins (0 RPCs) and escalate
// FailClosed entries to 503 on error or timeout.
func (r *V2PluginRuntime) DispatchMessageWillBePosted(ctx context.Context, pctx *plugin.Context, post *model.Post) (*model.Post, string, []string, *model.AppError) {
	list := r.snapshotActiveSorted()
	if len(list) == 0 {
		return post, "", nil, nil
	}

	var metadata *model.PostMetadata
	if post.Metadata != nil {
		metadata = post.Metadata.Copy()
	}

	cur := post
	var delivered []string
	policy := hookPolicyFor(sdk.HookMessageWillBePosted)

	for _, mp := range list {
		if !mp.implemented[sdk.HookMessageWillBePosted] {
			continue
		}

		failPolicy := policy.FailPolicy
		if fs := r.filterStore(); fs != nil {
			if entry, ok := fs.Entry(mp.pluginID, sdk.HookMessageWillBePosted); ok {
				if !entry.Matches(buildFilterInput(cur)) {
					continue // Short-circuit: 0 RPCs when filtered out.
				}
				if entry.FailPolicy != "" {
					failPolicy = entry.FailPolicy
				}
			}
		}

		delivered = append(delivered, mp.pluginID)

		if mp.mode == PluginMode2RemoteRunner && mp.mode2HooksErr != nil {
			replacement, reason, rpcErr := mp.mode2HooksErr.MessageWillBePostedWithRPCErr(pctx, cur.ForPlugin())
			if rpcErr != nil {
				if failPolicy == filters.FailClosed {
					return nil, "", delivered, appErrHookFailed(mp.pluginID, "CreatePost", rpcErr)
				}
				continue
			}
			if reason != "" {
				return nil, reason, delivered, buildV2RejectAppError("createPost", reason)
			}
			if replacement != nil {
				cur = replacement
				restorePriorityAndValues(cur, metadata)
			}
			continue
		}

		callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
		wireReq := buildMessageHookRequest(cur, nil, pctx, r.mintActorTokenForPost(mp.pluginID, cur, pctx))
		payload, _ := json.Marshal(wireReq)
		rawResp, err := r.invokeV2HookJSON(callCtx, mp, sdk.HookMessageWillBePosted, payload)
		cancel()

		if err != nil {
			r.log().Warn("Plugin v2 MessageWillBePosted failed",
				mlog.String("plugin_id", mp.pluginID),
				mlog.String("fail_policy", string(failPolicy)),
				mlog.Err(err),
			)
			if failPolicy == filters.FailClosed {
				return nil, "", delivered, appErrHookFailed(mp.pluginID, "CreatePost", err)
			}
			continue
		}

		var wireResp sdk.MessageHookResponse
		if len(bytes.TrimSpace(rawResp)) > 0 {
			if decErr := json.Unmarshal(rawResp, &wireResp); decErr != nil {
				if failPolicy == filters.FailClosed {
					return nil, "", delivered, appErrHookFailed(mp.pluginID, "CreatePost", decErr)
				}
				continue
			}
		}

		nextPost, reason := applyV2MessageHookResponse(cur, &wireResp)
		if reason != "" {
			return nil, reason, delivered, buildV2RejectAppError("createPost", reason)
		}
		if nextPost != nil && nextPost != cur {
			cur = nextPost
			restorePriorityAndValues(cur, metadata)
		}
	}

	return cur, "", delivered, nil
}

// DispatchMessageWillBeUpdated runs Contract A ordered sync interceptors for post updates.
func (r *V2PluginRuntime) DispatchMessageWillBeUpdated(ctx context.Context, pctx *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string, []string, *model.AppError) {
	list := r.snapshotActiveSorted()
	if len(list) == 0 {
		return newPost, "", nil, nil
	}

	cur := newPost
	var delivered []string
	policy := hookPolicyFor(sdk.HookMessageWillBeUpdated)

	for _, mp := range list {
		if !mp.implemented[sdk.HookMessageWillBeUpdated] {
			continue
		}

		failPolicy := policy.FailPolicy
		if fs := r.filterStore(); fs != nil {
			if entry, ok := fs.Entry(mp.pluginID, sdk.HookMessageWillBeUpdated); ok {
				if !entry.Matches(buildFilterInput(cur)) {
					continue
				}
				if entry.FailPolicy != "" {
					failPolicy = entry.FailPolicy
				}
			}
		}

		if mp.mode == PluginMode2RemoteRunner && mp.mode2HooksErr != nil {
			replacement, reason, rpcErr := mp.mode2HooksErr.MessageWillBeUpdatedWithRPCErr(pctx, cur.ForPlugin(), oldPost.ForPlugin())
			if rpcErr != nil {
				if failPolicy == filters.FailClosed {
					return nil, "", delivered, appErrHookFailed(mp.pluginID, "UpdatePost", rpcErr)
				}
				continue
			}
			if reason != "" {
				return nil, reason, delivered, buildV2RejectAppError("UpdatePost", reason)
			}
			if replacement != nil {
				delivered = append(delivered, mp.pluginID)
				cur = replacement
			}
			continue
		}

		callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
		wireReq := buildMessageHookRequest(cur, oldPost, pctx, r.mintActorTokenForPost(mp.pluginID, cur, pctx))
		payload, _ := json.Marshal(wireReq)
		rawResp, err := r.invokeV2HookJSON(callCtx, mp, sdk.HookMessageWillBeUpdated, payload)
		cancel()

		if err != nil {
			if failPolicy == filters.FailClosed {
				return nil, "", delivered, appErrHookFailed(mp.pluginID, "UpdatePost", err)
			}
			continue
		}

		var wireResp sdk.MessageHookResponse
		if len(bytes.TrimSpace(rawResp)) > 0 {
			if decErr := json.Unmarshal(rawResp, &wireResp); decErr != nil {
				if failPolicy == filters.FailClosed {
					return nil, "", delivered, appErrHookFailed(mp.pluginID, "UpdatePost", decErr)
				}
				continue
			}
		}

		nextPost, reason := applyV2MessageHookResponse(cur, &wireResp)
		if reason != "" {
			return nil, reason, delivered, buildV2RejectAppError("UpdatePost", reason)
		}
		delivered = append(delivered, mp.pluginID)
		if nextPost != nil {
			cur = nextPost
		}
	}

	return cur, "", delivered, nil
}

// DispatchMessageHasBeenPosted delivers post-created notifications to active Mode 2/3/4 plugins.
//
// Delivery guarantee: best-effort in-memory dispatch (fail-open, bounded by
// V2HookPolicies[HookMessageHasBeenPosted].Timeout). This is intentionally weaker than
// Mode 1 in-process delivery: events are not persisted to a durable outbox, so a Core
// crash or unreachable remote plugin pod during dispatch will drop the notification.
func (r *V2PluginRuntime) DispatchMessageHasBeenPosted(ctx context.Context, pctx *plugin.Context, post *model.Post) []string {
	list := r.snapshotActiveSorted()
	if len(list) == 0 {
		return nil
	}

	policy := hookPolicyFor(sdk.HookMessageHasBeenPosted)
	var delivered []string
	for _, mp := range list {
		if !mp.implemented[sdk.HookMessageHasBeenPosted] {
			continue
		}
		if fs := r.filterStore(); fs != nil {
			if entry, ok := fs.Entry(mp.pluginID, sdk.HookMessageHasBeenPosted); ok {
				if !entry.Matches(buildFilterInput(post)) {
					continue
				}
			}
		}

		if mp.mode == PluginMode2RemoteRunner && mp.mode2Hooks != nil {
			mp.mode2Hooks.MessageHasBeenPosted(pctx, post)
			delivered = append(delivered, mp.pluginID)
			continue
		}

		callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
		wireReq := buildMessageHookRequest(post, nil, pctx, r.mintActorTokenForPost(mp.pluginID, post, pctx))
		payload, _ := json.Marshal(wireReq)
		_, err := r.invokeV2HookJSON(callCtx, mp, sdk.HookMessageHasBeenPosted, payload)
		cancel()
		if err != nil {
			r.log().Debug("Plugin v2 MessageHasBeenPosted best-effort dispatch failed",
				mlog.String("plugin_id", mp.pluginID),
				mlog.Err(err),
			)
			continue
		}
		delivered = append(delivered, mp.pluginID)
	}
	return delivered
}

// --- Helpers ---

func (r *V2PluginRuntime) buildMode3StreamingProxy(_ string, tr http.RoundTripper) http.Handler {
	targetURL := &url.URL{Scheme: "http", Host: "unix"}
	p := httputil.NewSingleHostReverseProxy(targetURL)
	p.Transport = tr
	p.FlushInterval = -1 // Immediate streaming flush (SSE / chunked HTTP) — never buffers.
	origDirector := p.Director
	p.Director = func(req *http.Request) {
		userID := req.Header.Get("Mattermost-User-Id")
		actorToken := req.Header.Get(gateway.ActorTokenHeader)
		origDirector(req)
		transport.SanitizePluginRequestHeaders(req.Header, userID, nil)
		if actorToken != "" {
			req.Header.Set(gateway.ActorTokenHeader, actorToken)
		}
	}
	return p
}

func (r *V2PluginRuntime) buildRemoteStreamingProxy(_ string, serverSAN string, reloader *mtls.CertReloader, resolver *transport.EndpointResolver) http.Handler {
	return transport.NewPluginReverseProxyWithAuditContext(
		serverSAN,
		reloader,
		resolver,
		nil,
		func(req *http.Request) transport.AuditContext {
			return transport.AuditContext{
				UserID:    req.Header.Get("Mattermost-User-Id"),
				SessionID: req.Header.Get(transport.HeaderMattermostSessionID),
				RequestID: req.Header.Get(transport.HeaderRequestID),
			}
		},
	)
}

func (r *V2PluginRuntime) invokeV2HookJSON(ctx context.Context, mp *managedV2Plugin, method string, payload []byte) ([]byte, error) {
	urlStr := r.pluginBaseURL(mp) + "/v2/hook/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := mp.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pluginv2 hook %s HTTP %d: %s", method, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func (r *V2PluginRuntime) pluginBaseURL(mp *managedV2Plugin) string {
	if mp.mode == PluginMode4RemoteV2 && mp.resolver != nil {
		if eps, err := mp.resolver.NextEndpoints(); err == nil && len(eps) > 0 {
			return "https://" + eps[0]
		}
	}
	return mp.hookBaseURL
}

func (r *V2PluginRuntime) activePlugin(pluginID string) (*managedV2Plugin, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	mp, ok := r.plugins[pluginID]
	if !ok || mp.state != model.PluginStateRunning {
		return nil, ErrPluginNotManagedByRuntime
	}
	return mp, nil
}

func (r *V2PluginRuntime) snapshotActiveSorted() []*managedV2Plugin {
	r.mu.RLock()
	out := make([]*managedV2Plugin, 0, len(r.plugins))
	for _, mp := range r.plugins {
		if mp.state == model.PluginStateRunning {
			out = append(out, mp)
		}
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].pluginID < out[j].pluginID })
	return out
}

func (r *V2PluginRuntime) effectiveTimeout(mp *managedV2Plugin, def time.Duration) time.Duration {
	if mp.hookTimeoutOverride > 0 {
		return mp.hookTimeoutOverride
	}
	return def
}

func (r *V2PluginRuntime) filterStore() *filters.FilterStore {
	if r.ch != nil && r.ch.srv != nil {
		return r.ch.srv.PluginV2FilterStore()
	}
	return nil
}

func (r *V2PluginRuntime) mintActorToken(pluginID, userID, sessionID, requestID string) string {
	if userID == "" || r.ch == nil || r.ch.srv == nil {
		return ""
	}
	auth := r.ch.srv.PluginV2ActorAuthority()
	if auth == nil {
		return ""
	}
	tok, err := auth.MintWithRequestID(pluginID, userID, sessionID, requestID, nil, 30*time.Second)
	if err != nil {
		return ""
	}
	return tok
}

func (r *V2PluginRuntime) mintActorTokenForPost(pluginID string, post *model.Post, pctx *plugin.Context) string {
	if post == nil || post.UserId == "" {
		return ""
	}
	sessionID := ""
	requestID := ""
	if pctx != nil {
		sessionID = pctx.SessionId
		requestID = pctx.RequestId
	}
	return r.mintActorToken(pluginID, post.UserId, sessionID, requestID)
}

func buildFilterInput(post *model.Post) registry.FilterInput {
	if post == nil {
		return registry.FilterInput{}
	}
	return registry.FilterInput{
		ChannelID: post.ChannelId,
		PostType:  post.Type,
	}
}

func buildMessageHookRequest(post, oldPost *model.Post, pctx *plugin.Context, actorToken string) sdk.MessageHookRequest {
	req := sdk.MessageHookRequest{
		PostID:     post.Id,
		ChannelID:  post.ChannelId,
		UserID:     post.UserId,
		Message:    post.Message,
		Type:       post.Type,
		RootID:     post.RootId,
		FileIDs:    append([]string(nil), post.FileIds...),
		ActorToken: actorToken,
	}
	if pctx != nil {
		req.SessionID = pctx.SessionId
	}
	if len(post.Props) > 0 {
		strProps := make(map[string]string, len(post.Props))
		for k, v := range post.Props {
			if s, ok := v.(string); ok {
				strProps[k] = s
			}
		}
		if len(strProps) > 0 {
			req.Props = strProps
		}
		if raw, err := json.Marshal(post.Props); err == nil {
			req.PropsJSON = raw
		}
	}
	if oldPost != nil {
		snap := &sdk.PostSnapshot{
			ID:        oldPost.Id,
			ChannelID: oldPost.ChannelId,
			UserID:    oldPost.UserId,
			Message:   oldPost.Message,
			Type:      oldPost.Type,
			RootID:    oldPost.RootId,
			FileIDs:   append([]string(nil), oldPost.FileIds...),
			CreateAt:  oldPost.CreateAt,
			UpdateAt:  oldPost.UpdateAt,
		}
		if len(oldPost.Props) > 0 {
			if raw, err := json.Marshal(oldPost.Props); err == nil {
				snap.PropsJSON = raw
			}
		}
		req.OldPost = snap
	}
	return req
}

// applyV2MessageHookResponse maps a v2 MessageHookResponse onto orig with bit-identical
// pass, modify, and reject semantics to Mode 1 MessageWillBePosted / MessageWillBeUpdated.
func applyV2MessageHookResponse(orig *model.Post, resp *sdk.MessageHookResponse) (*model.Post, string) {
	if resp == nil {
		return orig, ""
	}
	if resp.RejectReason != "" {
		return nil, resp.RejectReason
	}
	modified := resp.ModifiedMessage != "" || len(resp.ModifiedProps) > 0 || len(resp.ModifiedPropsJSON) > 0 || len(resp.ModifiedFileIDs) > 0
	if !modified {
		return orig, ""
	}

	cloned := orig.Clone()
	if resp.ModifiedMessage != "" {
		cloned.Message = resp.ModifiedMessage
	}
	if len(resp.ModifiedFileIDs) > 0 {
		cloned.FileIds = append([]string(nil), resp.ModifiedFileIDs...)
	}
	if len(resp.ModifiedPropsJSON) > 0 {
		var props map[string]any
		if err := json.Unmarshal(resp.ModifiedPropsJSON, &props); err == nil {
			for k, v := range props {
				cloned.AddProp(k, v)
			}
		}
	}
	for k, v := range resp.ModifiedProps {
		cloned.AddProp(k, v)
	}
	return cloned, ""
}

func buildV2RejectAppError(where, reason string) *model.AppError {
	id := "Post rejected by plugin. " + reason
	if reason == plugin.DismissPostError {
		id = plugin.DismissPostError
	}
	return model.NewAppError(where, id, nil, "", http.StatusBadRequest)
}

func newUDSTransport(sockPath string) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", sockPath)
		},
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     60 * time.Second,
	}
}

func shortPluginSlug(pluginID string) string {
	h := sha256.Sum256([]byte(pluginID))
	return hex.EncodeToString(h[:8])
}

// --- v2PluginHooks facade satisfying plugin.Hooks with accurate Implemented() bitmap ---

type v2PluginHooks struct {
	plugin.Hooks
	rt *V2PluginRuntime
	mp *managedV2Plugin
}

func (r *V2PluginRuntime) newV2PluginHooks(mp *managedV2Plugin) plugin.Hooks {
	if mp.mode == PluginMode2RemoteRunner && mp.mode2Hooks != nil {
		return &v2PluginHooks{
			Hooks: mp.mode2Hooks,
			rt:    r,
			mp:    mp,
		}
	}
	ml, _ := mlog.NewLogger()
	noop, _, closer := plugin.NewRPCClientHooks(func(_ context.Context, _ string, _ []byte) ([]byte, error) {
		return nil, errors.New("noop")
	}, ml, []string{})
	if closer != nil {
		_ = closer.Close()
	}
	return &v2PluginHooks{
		Hooks: noop,
		rt:    r,
		mp:    mp,
	}
}

func (h *v2PluginHooks) Implemented() ([]string, error) {
	if h.mp.mode == PluginMode2RemoteRunner && h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.Implemented()
	}
	out := make([]string, 0, len(h.mp.implemented))
	for name, ok := range h.mp.implemented {
		if ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (h *v2PluginHooks) OnConfigurationChange() error {
	if !h.mp.implemented[sdk.HookOnConfigurationChange] {
		return nil
	}
	if h.mp.mode == PluginMode2RemoteRunner && h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.OnConfigurationChange()
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.rt.effectiveTimeout(h.mp, hookPolicyFor(sdk.HookOnConfigurationChange).Timeout))
	defer cancel()
	_, err := h.rt.invokeV2HookJSON(ctx, h.mp, sdk.HookOnConfigurationChange, []byte("{}"))
	return err
}

func (h *v2PluginHooks) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
	_ = h.rt.ServeHTTP(h.mp.pluginID, c, w, r)
}

func (h *v2PluginHooks) ExecuteCommand(c *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	return h.rt.ExecuteCommand(context.Background(), h.mp.pluginID, c, args)
}

func (h *v2PluginHooks) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
	if !h.mp.implemented[sdk.HookMessageWillBePosted] {
		return post, ""
	}
	if h.mp.mode == PluginMode2RemoteRunner && h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.MessageWillBePosted(c, post)
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.rt.effectiveTimeout(h.mp, hookPolicyFor(sdk.HookMessageWillBePosted).Timeout))
	defer cancel()
	wireReq := buildMessageHookRequest(post, nil, c, h.rt.mintActorTokenForPost(h.mp.pluginID, post, c))
	payload, _ := json.Marshal(wireReq)
	rawResp, err := h.rt.invokeV2HookJSON(ctx, h.mp, sdk.HookMessageWillBePosted, payload)
	if err != nil {
		return post, ""
	}
	var wireResp sdk.MessageHookResponse
	if len(bytes.TrimSpace(rawResp)) > 0 {
		if err := json.Unmarshal(rawResp, &wireResp); err != nil {
			return post, ""
		}
	}
	return applyV2MessageHookResponse(post, &wireResp)
}

func (h *v2PluginHooks) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
	if !h.mp.implemented[sdk.HookMessageWillBeUpdated] {
		return newPost, ""
	}
	if h.mp.mode == PluginMode2RemoteRunner && h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.MessageWillBeUpdated(c, newPost, oldPost)
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.rt.effectiveTimeout(h.mp, hookPolicyFor(sdk.HookMessageWillBeUpdated).Timeout))
	defer cancel()
	wireReq := buildMessageHookRequest(newPost, oldPost, c, h.rt.mintActorTokenForPost(h.mp.pluginID, newPost, c))
	payload, _ := json.Marshal(wireReq)
	rawResp, err := h.rt.invokeV2HookJSON(ctx, h.mp, sdk.HookMessageWillBeUpdated, payload)
	if err != nil {
		return newPost, ""
	}
	var wireResp sdk.MessageHookResponse
	if len(bytes.TrimSpace(rawResp)) > 0 {
		if err := json.Unmarshal(rawResp, &wireResp); err != nil {
			return newPost, ""
		}
	}
	return applyV2MessageHookResponse(newPost, &wireResp)
}

func (h *v2PluginHooks) MessageHasBeenPosted(c *plugin.Context, post *model.Post) {
	if !h.mp.implemented[sdk.HookMessageHasBeenPosted] {
		return
	}
	if h.mp.mode == PluginMode2RemoteRunner && h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.MessageHasBeenPosted(c, post)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.rt.effectiveTimeout(h.mp, hookPolicyFor(sdk.HookMessageHasBeenPosted).Timeout))
	defer cancel()
	wireReq := buildMessageHookRequest(post, nil, c, h.rt.mintActorTokenForPost(h.mp.pluginID, post, c))
	payload, _ := json.Marshal(wireReq)
	_, _ = h.rt.invokeV2HookJSON(ctx, h.mp, sdk.HookMessageHasBeenPosted, payload)
}
