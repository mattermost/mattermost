// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/events"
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
	sdk.HookMessageWillBePosted:   {Timeout: filters.CapClass1Transformer, FailPolicy: filters.FailOpen},
	sdk.HookMessageWillBeUpdated:  {Timeout: filters.CapClass1Transformer, FailPolicy: filters.FailOpen},
	sdk.HookValidateMessage:       {Timeout: filters.CapClass2Validator, FailPolicy: filters.FailOpen},
	sdk.HookMessageHasBeenPosted:  {Timeout: 3 * time.Second, FailPolicy: filters.FailOpen},
	sdk.HookFileWillBeUploaded:    {Timeout: time.Minute, FailPolicy: filters.FailOpen},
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

// mode2HookTimeout bounds one call to a v1 plugin that runs remotely. Such plugins were written
// without deadlines, so only the hooks that hold up a message get the short v2 limit.
func mode2HookTimeout(hookName string) time.Duration {
	switch hookName {
	case sdk.HookMessageWillBePosted, sdk.HookMessageWillBeUpdated:
		return hookPolicyFor(hookName).Timeout
	case "OnActivate", sdk.HookOnInstall, sdk.HookOnConfigurationChange, sdk.HookGenerateSupportData,
		"RunDataRetention", "OnSendDailyTelemetry",
		sdk.HookFileWillBeUploaded,
		"OnSharedChannelsSyncMsg", "OnSharedChannelsAttachmentSyncMsg", "OnSharedChannelsProfileImageSyncMsg":
		return 5 * time.Minute
	case sdk.HookExecuteCommand,
		sdk.HookMessageHasBeenPosted, sdk.HookMessageHasBeenUpdated, "MessageHasBeenDeleted",
		"ReactionHasBeenAdded", "ReactionHasBeenRemoved", "PreferencesHaveChanged", sdk.HookPropertyValuesHaveBeenUpdated,
		"UserHasJoinedChannel", "UserHasLeftChannel", "UserHasJoinedTeam", "UserHasLeftTeam", "ChannelHasBeenCreated",
		"UserHasBeenCreated", "UserHasBeenDeactivated", "UserHasLoggedIn",
		"OnPluginClusterEvent", "OnWebSocketConnect", "OnWebSocketDisconnect", "WebSocketMessageHasBeenPosted",
		"OnLicenseChanged", "OnCloudLimitsUpdated":
		return time.Minute
	default:
		return 30 * time.Second
	}
}

// mode4ClientPool caches one mTLS gRPC PluginHooksService client per Mode 4 replica endpoint
// resolved via transport.EndpointResolver, with automatic replica failover on UNAVAILABLE.
type mode4ClientPool struct {
	serverSAN string
	reloader  *mtls.CertReloader
	resolver  *transport.EndpointResolver

	mu      sync.RWMutex
	clients map[string]*sdk.UDSClient
}

func newMode4ClientPool(serverSAN string, reloader *mtls.CertReloader, resolver *transport.EndpointResolver) *mode4ClientPool {
	return &mode4ClientPool{
		serverSAN: serverSAN,
		reloader:  reloader,
		resolver:  resolver,
		clients:   make(map[string]*sdk.UDSClient),
	}
}

func (p *mode4ClientPool) get(endpoint string) *sdk.UDSClient {
	p.mu.RLock()
	cli := p.clients[endpoint]
	p.mu.RUnlock()
	if cli != nil {
		return cli
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if existing := p.clients[endpoint]; existing != nil {
		return existing
	}
	created := sdk.NewMTLSPluginClient(endpoint, p.serverSAN, p.reloader)
	p.clients[endpoint] = created

	// Opportunistically prune pooled clients for endpoints removed by the resolver/informer.
	if p.resolver != nil && len(p.clients) > 1 {
		active := make(map[string]struct{})
		for _, ep := range p.resolver.Endpoints() {
			active[ep] = struct{}{}
		}
		active[endpoint] = struct{}{}
		for ep, old := range p.clients {
			if _, ok := active[ep]; !ok {
				delete(p.clients, ep)
				go func(c *sdk.UDSClient) { _ = c.Close() }(old)
			}
		}
	}
	return created
}

func (p *mode4ClientPool) evict(endpoint string, failed *sdk.UDSClient) {
	p.mu.Lock()
	cur := p.clients[endpoint]
	if cur != nil && (failed == nil || cur == failed) {
		delete(p.clients, endpoint)
	} else {
		cur = nil
	}
	p.mu.Unlock()
	if cur != nil {
		go func() { _ = cur.Close() }()
	}
}

func (p *mode4ClientPool) close() {
	p.mu.Lock()
	clients := p.clients
	p.clients = make(map[string]*sdk.UDSClient)
	p.mu.Unlock()
	for _, cli := range clients {
		_ = cli.Close()
	}
}

func (p *mode4ClientPool) call(ctx context.Context, fn func(cli *sdk.UDSClient) error) error {
	var lastErr error
	for range 2 {
		eps, err := p.resolver.NextEndpoints()
		if err != nil {
			return err
		}
		var retryable bool
		for _, ep := range eps {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			cli := p.get(ep)
			callErr := fn(cli)
			if callErr == nil {
				return nil
			}
			lastErr = callErr
			code := status.Code(callErr)
			if code == codes.Unavailable || (code == codes.Canceled && ctx.Err() == nil) {
				p.evict(ep, cli)
				p.resolver.ResolveNow()
				retryable = true
				continue
			}
			return callErr
		}
		if !retryable {
			break
		}
		_ = p.resolver.ResolveNowSync(ctx)
	}
	return lastErr
}

// errNoPod means that a remote plugin may run, but no pod answers yet.
var errNoPod = errors.New("the plugin does not run in a pod yet")

// remoteBundlePrefix starts the path of a remote plugin that has no bundle on this node.
const remoteBundlePrefix = "remote://"

type managedV2Plugin struct {
	pluginID    string
	mode        PluginMode
	bundle      *model.BundleInfo
	manifest    *model.Manifest
	state       int
	lastError   string
	implemented map[string]bool

	// Mode 3 (local UDS) fields.
	pluginSock   string
	gatewaySock  string
	dsnFile      string
	gwSrv        *grpc.Server
	gwLn         net.Listener
	process      *pluginProcess // nil when Core did not start the plugin
	pluginClient *sdk.UDSClient

	// Mode 4 (remote native v2 mTLS gRPC) fields.
	mode4Pool *mode4ClientPool

	// Shared streaming ServeHTTP gRPC proxy + endpoint resolver + K8s informer.
	httpProxy http.Handler
	hooks     plugin.Hooks
	resolver  *transport.EndpointResolver
	informer  *transport.EndpointSliceInformer

	// Mode 2 (remote plugin-runner mTLS gRPC) fields, nil in every other mode.
	bridgeClient  *transport.BridgeClient
	mode2Hooks    plugin.Hooks
	mode2HooksErr plugin.HooksWithRPCErr
	mode2Closer   io.Closer

	// Answers for a channel guard; see HooksForPluginWithRPCErr.
	unsupportedHooks  plugin.HooksWithRPCErr
	unsupportedCloser io.Closer

	skipHooksUntil atomic.Int64 // Unix milliseconds; see skipsMessageHook

	// Optional hook timeout override (used by tests to exercise fail-open/fail-closed fast).
	hookTimeoutOverride time.Duration
}

// messageHookPause is how long the message hooks of a plugin are left out after one timed out, so that
// not every post waits for a plugin that does not answer.
const messageHookPause = 10 * time.Second

// skipsMessageHook is always false for a hook that must block the message when it fails.
func (mp *managedV2Plugin) skipsMessageHook(failPolicy filters.FailPolicy) bool {
	return failPolicy != filters.FailClosed && time.Now().UnixMilli() < mp.skipHooksUntil.Load()
}

func (r *V2PluginRuntime) messageHookFailed(mp *managedV2Plugin, err error) {
	if !isDeadlineExceeded(err) {
		return
	}
	mp.skipHooksUntil.Store(time.Now().Add(messageHookPause).UnixMilli())
	r.log().Warn("A plugin did not answer in time; its message hooks are left out for a while",
		mlog.String("plugin_id", mp.pluginID), mlog.Duration("pause", messageHookPause))
}

type EndpointSliceInformerFactory func(entry registry.PluginEntry, resolver *transport.EndpointResolver) (*transport.EndpointSliceInformer, error)

const sessionUserCacheSize = 10000

// V2PluginRuntime implements PluginRuntime over protobuf/gRPC (HTTP/2) for:
//   - Mode 2: v1 plugins hosted remotely behind plugin-runner over mTLS gRPC (:9443 BridgeService)
//   - Mode 3: native v2 plugins launched locally by Core over 0600 Linux UDS gRPC (no HashiCorp go-plugin)
//   - Mode 4: native v2 plugins hosted remotely over mTLS gRPC (:8443 PluginHooksService)
type V2PluginRuntime struct {
	ch  *Channels
	env *plugin.Environment

	locks           sync.Map // pluginID -> *pluginLock
	mu              sync.RWMutex
	plugins         map[string]*managedV2Plugin
	runDir          string
	informerFactory EndpointSliceInformerFactory
	syncChainBudget time.Duration
	fallbackLog     *mlog.Logger
	metrics         func() einterfaces.MetricsInterface
	eventDisp       *events.Dispatcher
	runners         *runnerSwitch
	startingSaves   chan struct{} // held while a starting plugin saves settings
	sessionUsers    *lru.Cache[string, string]
}

// SetEndpointSliceInformerFactory overrides the Kubernetes EndpointSlice informer
// constructor used for remote Mode 2/4 plugins (primarily for tests).
func (r *V2PluginRuntime) SetEndpointSliceInformerFactory(fn EndpointSliceInformerFactory) {
	r.mu.Lock()
	r.informerFactory = fn
	r.mu.Unlock()
}

// SyncChainBudget returns the total chain budget enforced across sync hooks (default 12s).
func (r *V2PluginRuntime) SyncChainBudget() time.Duration {
	r.mu.RLock()
	d := r.syncChainBudget
	r.mu.RUnlock()
	if d > 0 {
		return d
	}
	return filters.DefaultChainBudget
}

// SetSyncChainBudget overrides the total sync-hook chain budget (primarily for tests).
func (r *V2PluginRuntime) SetSyncChainBudget(d time.Duration) {
	r.mu.Lock()
	r.syncChainBudget = d
	r.mu.Unlock()
}

func NewV2PluginRuntime(ch *Channels, env *plugin.Environment) *V2PluginRuntime {
	sessionUsers, _ := lru.New[string, string](sessionUserCacheSize) // fails only for a size below 1
	return &V2PluginRuntime{
		sessionUsers:  sessionUsers,
		runners:       &runnerSwitch{ch: ch},
		startingSaves: make(chan struct{}, 1),
		ch:            ch,
		env:           env,
		plugins:       make(map[string]*managedV2Plugin),
		metrics: func() einterfaces.MetricsInterface {
			if ch == nil || ch.srv == nil {
				return nil
			}
			return ch.srv.GetMetrics()
		},
	}
}

func (r *V2PluginRuntime) serverLogger() *mlog.Logger {
	if r.ch != nil && r.ch.srv != nil {
		if l := r.ch.srv.Log(); l != nil {
			return l
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fallbackLog == nil {
		r.fallbackLog, _ = mlog.NewLogger()
	}
	return r.fallbackLog
}

func (r *V2PluginRuntime) log() mlog.LoggerIFace {
	return r.serverLogger()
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
	regEntry := r.ch.pluginV2RegistryEntry(pluginID)
	var manifest *model.Manifest
	if bundle != nil {
		manifest = bundle.Manifest
	}
	mode := r.ch.pluginPlacement(manifest, regEntry)
	if bundle == nil && regEntry != nil {
		bundle = &model.BundleInfo{
			Path:     remoteBundlePrefix + pluginID,
			Manifest: remoteRegistryManifest(pluginID, regEntry),
		}
	}
	if bundle == nil {
		return nil, false, fmt.Errorf("pluginv2 runtime: plugin %q not found", pluginID)
	}
	return r.ActivateWithBundle(bundle, mode)
}

func (r *V2PluginRuntime) ActivateWithBundle(bundle *model.BundleInfo, mode PluginMode) (*model.Manifest, bool, error) {
	return r.activate(bundle, mode, nil)
}

// activate starts a plugin. With failed set it replaces only that run, which the health check found
// broken, and does nothing if somebody stopped or started the plugin since.
func (r *V2PluginRuntime) activate(bundle *model.BundleInfo, mode PluginMode, failed *managedV2Plugin) (*model.Manifest, bool, error) {
	if bundle == nil || bundle.Manifest == nil {
		return nil, false, errors.New("pluginv2 runtime: nil bundle or manifest")
	}
	pluginID := bundle.Manifest.Id
	lock := r.pluginLock(pluginID)
	if start := lock.start.Load(); start != nil {
		// A plugin that saves its settings while it starts makes Core start it again. That call must
		// not wait, because the plugin waits for it.
		if start.sameAs(bundle, mode) {
			return bundle.Manifest, false, nil
		}
		start.cancel()
	}
	lock.Lock()
	defer lock.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if lock.firstStart.IsZero() {
		lock.firstStart = time.Now()
	}
	lock.start.Store(&pluginStart{bundlePath: bundle.Path, version: bundle.Manifest.Version, mode: mode, cancel: cancel, firstStart: lock.firstStart})
	defer lock.start.Store(nil)

	stopLimit, everywhere := r.stopLimit(), true
	if failed != nil {
		r.mu.RLock()
		current := r.plugins[pluginID]
		r.mu.RUnlock()
		if current != failed {
			return bundle.Manifest, false, nil
		}
		stopLimit = mode3ShutdownLimit
	} else if existing, err := r.activePlugin(pluginID); err == nil && existing.mode == mode {
		if mode != PluginMode2RemoteRunner || existing.bundle.Path == bundle.Path && existing.manifest.Version == bundle.Manifest.Version {
			return existing.manifest, false, nil
		}
		// Only the bundle on this server is new, so the plugin goes on in its pod.
		everywhere = false
	}
	// Whatever is left of an earlier run, in another mode or crashed, is stopped first.
	r.stopLocked(pluginID, stopLimit, everywhere)

	if r.ch != nil && r.ch.srv != nil {
		if err := r.ch.srv.ensurePluginV2Services(); err != nil {
			return nil, false, fmt.Errorf("pluginv2 runtime: init gateway services: %w", err)
		}
		r.ch.srv.syncPluginV2Grant(bundle)
	}
	err := r.checkAllowed(bundle.Manifest, mode)
	if err == nil {
		err = checkDeclaredHooks(bundle.Manifest, mode)
	}
	if err != nil {
		r.setFailed(bundle, mode, err)
		return nil, false, fmt.Errorf("pluginv2 runtime: %q: %w", pluginID, err)
	}
	if err = r.unpackWebapp(bundle.Manifest); err != nil {
		if mode == PluginMode3LocalUDS {
			r.setFailed(bundle, mode, err)
			return nil, false, fmt.Errorf("pluginv2 runtime: %q: %w", pluginID, err)
		}
		// A remote plugin can run without its files on this server.
		r.log().Warn("The webapp part of a plugin is not available on this server", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
	if fs := r.filterStore(); fs != nil {
		fs.ReactivateForPlugin(pluginID)
	}

	var mp *managedV2Plugin
	switch mode {
	case PluginMode3LocalUDS:
		mp, err = r.activateMode3LocalUDS(ctx, bundle)
	case PluginMode2RemoteRunner:
		mp, err = r.activateMode2RemoteRunner(ctx, bundle)
	case PluginMode4RemoteV2:
		mp, err = r.activateMode4RemoteV2(ctx, bundle)
	default:
		return nil, false, fmt.Errorf("pluginv2 runtime: unsupported mode %s for %q", mode, pluginID)
	}
	if err != nil {
		r.setFailed(bundle, mode, err)
		if mode != PluginMode3LocalUDS {
			err = fmt.Errorf("%w: %w", errNoPod, err)
		}
		return nil, false, err
	}

	r.mu.Lock()
	r.plugins[pluginID] = mp
	r.mu.Unlock()
	if mp.process != nil {
		go r.watchProcess(mp)
	}

	// The settings or the approval may have changed meanwhile.
	err = r.checkAllowed(mp.manifest, mode)
	if ctx.Err() != nil {
		err = errPluginStartEnded
	}
	if err != nil {
		r.deactivateLocked(pluginID)
		r.setFailed(bundle, mode, err)
		return nil, false, fmt.Errorf("pluginv2 runtime: %q: %w", pluginID, err)
	}

	r.log().Info("Activated plugin via PluginRuntime v2 (gRPC)",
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
	defer r.lockPlugin(manifest.Id)()
	r.deactivateLocked(manifest.Id)
	if r.ch != nil && r.ch.srv != nil {
		if err := r.ch.srv.ensurePluginV2Services(); err != nil {
			return err
		}
		r.ch.srv.SyncPluginV2GrantFromManifest(manifest)
	}

	cli := sdk.NewUDSClient(pluginSock)
	mp := &managedV2Plugin{
		pluginID:     manifest.Id,
		mode:         PluginMode3LocalUDS,
		bundle:       &model.BundleInfo{Path: "uds://" + pluginSock, Manifest: manifest},
		manifest:     manifest,
		state:        model.PluginStateRunning,
		pluginSock:   pluginSock,
		pluginClient: cli,
		implemented:  make(map[string]bool),
	}
	mp.httpProxy = r.buildMode3StreamingProxy(cli)
	mp.hooks = r.newV2PluginHooks(mp)
	r.discoverV2Implemented(mp)
	mp.unsupportedHooks, mp.unsupportedCloser = r.newUnsupportedHooks(mp)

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

func resolveMode3ExecPaths(bundlePath, execRel string) (string, string, error) {
	bundleDir, err := filepath.Abs(bundlePath)
	if err != nil {
		return "", "", fmt.Errorf("pluginv2 mode3: resolve bundle dir %q: %w", bundlePath, err)
	}
	execPath, err := filepath.Abs(filepath.Join(bundleDir, filepath.Clean(execRel)))
	if err != nil {
		return "", "", fmt.Errorf("pluginv2 mode3: resolve executable %q: %w", execRel, err)
	}
	if !strings.HasPrefix(execPath, filepath.Clean(bundleDir)+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("pluginv2 mode3: executable path %q escapes bundle dir", execRel)
	}
	return bundleDir, execPath, nil
}

// unpackWebapp publishes the plugin's webapp bundle under a name that contains its hash, and
// records the hash, because clients build the URL from it.
func (r *V2PluginRuntime) unpackWebapp(manifest *model.Manifest) error {
	if !manifest.HasWebapp() || r.ch == nil {
		return nil
	}
	env := r.ch.GetPluginsEnvironment()
	if env == nil {
		return errPluginsOff
	}
	unpacked, err := env.UnpackWebappBundle(manifest.Id)
	if err != nil {
		return fmt.Errorf("unpack the webapp bundle: %w", err)
	}
	manifest.Webapp.BundleHash = unpacked.Webapp.BundleHash
	return nil
}

func (r *V2PluginRuntime) activateMode3LocalUDS(ctx context.Context, bundle *model.BundleInfo) (*managedV2Plugin, error) {
	pluginID := bundle.Manifest.Id
	execRel := bundle.Manifest.GetExecutableForRuntime(runtime.GOOS, runtime.GOARCH)
	if execRel == "" {
		return nil, fmt.Errorf("pluginv2 mode3: manifest %q has no executable for %s-%s", pluginID, runtime.GOOS, runtime.GOARCH)
	}
	bundleDir, execPath, err := resolveMode3ExecPaths(bundle.Path, execRel)
	if err != nil {
		return nil, err
	}

	runDir, err := r.ensureRunDir()
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode3: create socket dir: %w", err)
	}
	slug := shortPluginSlug(pluginID)
	spawnID := sdk.GenerateSpawnID()
	spawnToken, err := sdk.GenerateSpawnToken()
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode3: generate spawn token: %w", err)
	}
	pluginSock := sdk.SocketPathForPluginSpawn(runDir, slug, spawnID)
	gwSock := sdk.SocketPathForPluginSpawn(runDir, "gw-"+slug, spawnID)
	_ = os.Remove(pluginSock)
	_ = os.Remove(gwSock)

	// Start per-plugin 0600 Linux UDS gRPC Gateway listener guarded by SO_PEERCRED
	// (UID + exact spawned child PID) and a 256-bit per-spawn token delivered on fd 3.
	rawGwLn, err := net.Listen("unix", gwSock)
	if err != nil {
		return nil, fmt.Errorf("pluginv2 mode3: listen gateway UDS %q: %w", gwSock, err)
	}
	if err = os.Chmod(gwSock, 0600); err != nil {
		_ = rawGwLn.Close()
		_ = os.Remove(gwSock)
		return nil, fmt.Errorf("pluginv2 mode3: chmod gateway UDS: %w", err)
	}
	gwPeerLn := sdk.NewPendingPIDPeerCredListener(rawGwLn, os.Getuid())

	var gwSrv *grpc.Server
	if r.ch != nil && r.ch.srv != nil {
		scoped := r.ch.srv.PluginV2ScopedGateway()
		backend := r.ch.srv.PluginV2GatewayBackend()
		if scoped != nil && backend != nil {
			gwSrv = gateway.NewMode3V2GatewayGRPCServerWithToken(pluginID, spawnToken, scoped, backend, r.log())
		}
	}
	if gwSrv == nil {
		gwSrv = gateway.NewMode3V2GatewayGRPCServerWithToken(pluginID, spawnToken, nil, nil, r.log())
	}
	go func() {
		if srvErr := gwSrv.Serve(gwPeerLn); srvErr != nil && !errors.Is(srvErr, grpc.ErrServerStopped) && !errors.Is(srvErr, net.ErrClosed) {
			r.log().Warn("Mode 3 UDS gRPC gateway server stopped", mlog.String("plugin_id", pluginID), mlog.Err(srvErr))
		}
	}()

	abortGateway := func() {
		gwPeerLn.CancelPendingPID()
		gwSrv.Stop()
		_ = os.Remove(gwSock)
	}

	authR, authW, err := os.Pipe()
	if err != nil {
		abortGateway()
		return nil, fmt.Errorf("pluginv2 mode3: create auth token pipe: %w", err)
	}
	if _, err = authW.WriteString(spawnToken + "\n"); err != nil {
		_ = authW.Close()
		_ = authR.Close()
		abortGateway()
		return nil, fmt.Errorf("pluginv2 mode3: write auth token pipe: %w", err)
	}
	_ = authW.Close()

	mpPerms := ManifestPermissionsFromModel(bundle.Manifest)
	childEnvVars := map[string]string{
		"MM_PLUGIN_ID":                 pluginID,
		"MM_PLUGIN_VERSION":            bundle.Manifest.Version,
		"MM_PLUGIN_PERMISSIONS_SHA256": mpPerms.PermissionsSHA256(),
		"MM_PLUGIN_MODE":               sdk.ModeLocal,
		"MM_PLUGIN_SOCKET_PATH":        pluginSock,
		"MM_PLUGIN_GATEWAY_SOCKET":     gwSock,
		"MM_PLUGIN_PROBE_ADDR":         "disabled",
		sdk.EnvAuthFD:                  "3",
	}

	var dsnFile string
	// checkAllowed has verified the approval and that AllowPrivilegedPlugins is on.
	if mpPerms.DatabaseAccess == contract.DatabaseAccessAllTables {
		dsn := r.mode3SQLDSN()
		if dsn == "" {
			_ = authR.Close()
			abortGateway()
			return nil, fmt.Errorf("pluginv2 mode3: plugin %q requests all_tables but Core SQL DataSource is unavailable", pluginID)
		}
		dsnFile = filepath.Join(runDir, fmt.Sprintf("%s-%s.dsn", slug, spawnID))
		if err = sdk.WriteDSNFile0600(dsnFile, dsn); err != nil {
			_ = authR.Close()
			abortGateway()
			return nil, fmt.Errorf("pluginv2 mode3: write DSN file for %q: %w", pluginID, err)
		}
		childEnvVars[sdkcontract.EnvDBDSNFile] = dsnFile
		childEnvVars[sdkcontract.EnvDBAccess] = mpPerms.DatabaseAccess
		if limit := os.Getenv(sdkcontract.EnvDBConnLimit); limit != "" {
			childEnvVars[sdkcontract.EnvDBConnLimit] = limit
		}
	}

	cmd := exec.Command(execPath)
	cmd.Dir = bundleDir
	configureMode3SysProcAttr(cmd)
	cmd.ExtraFiles = []*os.File{authR} // Inherited by child as fd 3 (MM_PLUGIN_AUTH_FD=3).
	cmd.Env = sdk.BuildMode3ChildEnv(os.Environ(), childEnvVars)

	process, err := startPluginProcess(cmd, bundle.WrapLogger(r.serverLogger()))
	if err != nil {
		_ = authR.Close()
		abortGateway()
		if dsnFile != "" {
			_ = os.Remove(dsnFile)
		}
		return nil, fmt.Errorf("pluginv2 mode3: start %q: %w", execPath, err)
	}
	_ = authR.Close()
	gwPeerLn.SetAllowedPID(int32(cmd.Process.Pid))

	pluginClient := sdk.NewUDSClientWithSpawnToken(pluginSock, spawnToken)
	removeSpawn := func() {
		gwSrv.Stop()
		_ = os.Remove(gwSock)
		_ = os.Remove(pluginSock)
		if dsnFile != "" {
			_ = os.Remove(dsnFile)
		}
	}

	// Poll grpc.health.v1.Health/Check over the plugin UDS until SERVING or activation timeout.
	timeout := hookPolicyFor("OnActivate").Timeout
	deadline := time.Now().Add(timeout)
	ready := false
	for ctx.Err() == nil && time.Now().Before(deadline) {
		select {
		case <-process.done:
			_ = pluginClient.Close()
			removeSpawn()
			return nil, fmt.Errorf("pluginv2 mode3: plugin %q exited before ready: %s", pluginID, process.stderr.tail())
		default:
		}
		reqCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		isReady, readyErr := pluginClient.CheckReady(reqCtx)
		cancel()
		if readyErr == nil && isReady {
			ready = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !ready {
		_ = pluginClient.Close()
		process.stop(2 * time.Second)
		removeSpawn()
		if ctx.Err() != nil {
			return nil, errPluginStartEnded
		}
		return nil, fmt.Errorf("pluginv2 mode3: plugin %q timed out waiting for gRPC health SERVING (%v): %s", pluginID, timeout, process.stderr.tail())
	}

	mp := &managedV2Plugin{
		pluginID:     pluginID,
		mode:         PluginMode3LocalUDS,
		bundle:       bundle,
		manifest:     bundle.Manifest,
		state:        model.PluginStateRunning,
		implemented:  make(map[string]bool),
		pluginSock:   pluginSock,
		gatewaySock:  gwSock,
		dsnFile:      dsnFile,
		gwSrv:        gwSrv,
		gwLn:         gwPeerLn,
		process:      process,
		pluginClient: pluginClient,
		httpProxy:    r.buildMode3StreamingProxy(pluginClient),
	}
	mp.hooks = r.newV2PluginHooks(mp)
	r.discoverV2Implemented(mp)
	mp.unsupportedHooks, mp.unsupportedCloser = r.newUnsupportedHooks(mp)
	return mp, nil
}

func (r *V2PluginRuntime) activateMode2RemoteRunner(ctx context.Context, bundle *model.BundleInfo) (*managedV2Plugin, error) {
	pluginID := bundle.Manifest.Id
	entry, reloader, resolver, informer, err := r.remoteTransportPrereqs(ctx, pluginID)
	if err != nil {
		return nil, err
	}

	bridgeClient := transport.NewBridgeClient(pluginID, entry.SAN, reloader, resolver)

	ctx, cancel := context.WithTimeout(ctx, hookPolicyFor("OnActivate").Timeout)
	defer cancel()
	implList, err := bridgeClient.Implemented(ctx)
	if err != nil {
		_ = bridgeClient.Close()
		stopEndpointDiscovery(resolver, informer)
		return nil, fmt.Errorf("pluginv2 mode2: query Implemented for %q: %w", pluginID, err)
	}
	implList = r.mode2ImplementedHooks(pluginID, implList)

	implMap := make(map[string]bool, len(implList))
	for _, h := range implList {
		implMap[h] = true
	}

	mp := &managedV2Plugin{
		pluginID:     pluginID,
		mode:         PluginMode2RemoteRunner,
		bundle:       bundle,
		manifest:     bundle.Manifest,
		state:        model.PluginStateRunning,
		implemented:  implMap,
		resolver:     resolver,
		informer:     informer,
		bridgeClient: bridgeClient,
		httpProxy:    r.buildMode2StreamingProxy(bridgeClient),
	}
	call := func(ctx context.Context, method string, payload []byte) ([]byte, error) {
		return r.callMode2(ctx, mp, method, payload)
	}
	mp.mode2Hooks, mp.mode2HooksErr, mp.mode2Closer = plugin.NewRPCClientHooks(call, r.serverLogger(), implList)
	mp.hooks = r.newV2PluginHooks(mp)
	return mp, nil
}

func (r *V2PluginRuntime) activateMode4RemoteV2(ctx context.Context, bundle *model.BundleInfo) (*managedV2Plugin, error) {
	pluginID := bundle.Manifest.Id
	entry, reloader, resolver, informer, err := r.remoteTransportPrereqs(ctx, pluginID)
	if err != nil {
		return nil, err
	}

	pool := newMode4ClientPool(entry.SAN, reloader, resolver)

	// Only mark the plugin Running once a remote replica answers SERVING.
	readyCtx, readyCancel := context.WithTimeout(ctx, hookPolicyFor("OnActivate").Timeout)
	defer readyCancel()
	if readyErr := pool.call(readyCtx, func(cli *sdk.UDSClient) error {
		ok, checkErr := cli.CheckReady(readyCtx)
		if checkErr != nil {
			return checkErr
		}
		if !ok {
			return fmt.Errorf("health status NOT_SERVING")
		}
		return nil
	}); readyErr != nil {
		pool.close()
		stopEndpointDiscovery(resolver, informer)
		return nil, fmt.Errorf("pluginv2 mode4: gRPC health check failed for %q: %w", pluginID, readyErr)
	}

	mp := &managedV2Plugin{
		pluginID:    pluginID,
		mode:        PluginMode4RemoteV2,
		bundle:      bundle,
		manifest:    bundle.Manifest,
		state:       model.PluginStateRunning,
		implemented: make(map[string]bool),
		resolver:    resolver,
		informer:    informer,
		mode4Pool:   pool,
		httpProxy:   r.buildMode4StreamingProxy(pool),
	}
	mp.hooks = r.newV2PluginHooks(mp)

	r.discoverV2Implemented(mp)
	mp.unsupportedHooks, mp.unsupportedCloser = r.newUnsupportedHooks(mp)
	return mp, nil
}

func (r *V2PluginRuntime) remoteTransportPrereqs(ctx context.Context, pluginID string) (registry.PluginEntry, *mtls.CertReloader, *transport.EndpointResolver, *transport.EndpointSliceInformer, error) {
	if r.ch == nil || r.ch.srv == nil {
		return registry.PluginEntry{}, nil, nil, nil, errors.New("pluginv2 runtime: server unavailable")
	}
	reg := r.ch.srv.PluginV2Registry()
	if reg == nil {
		return registry.PluginEntry{}, nil, nil, nil, fmt.Errorf("pluginv2 runtime: registry unavailable for %q", pluginID)
	}
	entry, ok := reg.Get(pluginID)
	if !ok || entry == nil {
		return registry.PluginEntry{}, nil, nil, nil, fmt.Errorf("pluginv2 runtime: %q not in PluginV2Registry", pluginID)
	}
	reloader := r.ch.srv.PluginV2CertReloader()
	if reloader == nil {
		return registry.PluginEntry{}, nil, nil, nil, fmt.Errorf("pluginv2 runtime: mTLS reloader unavailable for remote plugin %q", pluginID)
	}

	defaultPort := "8443" // the registry sets the port of a runner
	if entry.Port > 0 {
		defaultPort = fmt.Sprintf("%d", entry.Port)
	}
	resolver := transport.NewEndpointResolver(transport.ResolverConfig{
		Mode: transport.ModeEndpointSlice,
		Port: defaultPort,
	})
	if len(entry.Endpoints) > 0 {
		resolver.UpdateEndpoints(entry.Endpoints)
	}

	informer, infErr := r.startEndpointSliceInformer(*entry, defaultPort, resolver)
	if infErr != nil {
		r.log().Warn("Failed to start Kubernetes EndpointSlice informer; falling back to static endpoints",
			mlog.String("plugin_id", pluginID),
			mlog.Err(infErr),
		)
	}

	if len(resolver.Endpoints()) == 0 && informer != nil {
		syncTimeout := hookPolicyFor("OnActivate").Timeout
		select {
		case <-informer.Synced():
		case <-ctx.Done():
		case <-time.After(syncTimeout):
		}
	}
	if len(resolver.Endpoints()) == 0 {
		stopEndpointDiscovery(resolver, informer)
		return registry.PluginEntry{}, nil, nil, nil, fmt.Errorf("pluginv2 runtime: no endpoints configured for remote plugin %q", pluginID)
	}
	return *entry, reloader, resolver, informer, nil
}

// stopEndpointDiscovery releases a remote plugin's resolver and informer; either may be nil.
func stopEndpointDiscovery(resolver *transport.EndpointResolver, informer *transport.EndpointSliceInformer) {
	if informer != nil {
		informer.Stop()
	}
	if resolver != nil {
		resolver.Close()
	}
}

func (r *V2PluginRuntime) startEndpointSliceInformer(entry registry.PluginEntry, defaultPort string, resolver *transport.EndpointResolver) (*transport.EndpointSliceInformer, error) {
	if entry.Namespace == "" || entry.ServiceName == "" {
		return nil, nil
	}
	r.mu.RLock()
	factory := r.informerFactory
	r.mu.RUnlock()

	var (
		informer *transport.EndpointSliceInformer
		err      error
	)
	if factory != nil {
		informer, err = factory(entry, resolver)
	} else if cfg, ok := transport.InClusterEndpointSliceConfig(entry.Namespace, entry.ServiceName, defaultPort); ok {
		informer, err = transport.NewEndpointSliceInformer(cfg, resolver)
	}
	if err != nil || informer == nil {
		return nil, err
	}
	informer.Start(context.Background())
	return informer, nil
}

// deactivatePods deactivates a plugin in pods that this server is not connected to.
func (r *V2PluginRuntime) deactivatePods(pluginID string) {
	ctx, cancel := context.WithTimeout(context.Background(), hookPolicyFor(sdk.HookOnDeactivate).Timeout)
	defer cancel()
	entry, reloader, resolver, informer, err := r.remoteTransportPrereqs(ctx, pluginID)
	if err != nil {
		return // no pod is left
	}
	defer stopEndpointDiscovery(resolver, informer)
	client := transport.NewBridgeClient(pluginID, entry.SAN, reloader, resolver)
	defer client.Close()
	r.logDeactivateFailed(pluginID, client.DeactivateAll(ctx))
}

func (r *V2PluginRuntime) logDeactivateFailed(pluginID string, err error) {
	if err != nil {
		r.log().Warn("A plugin did not deactivate cleanly in its pod", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
}

// withV2Client calls hookName on a v2 plugin and records how long it took.
func (r *V2PluginRuntime) withV2Client(ctx context.Context, mp *managedV2Plugin, hookName string, fn func(cli *sdk.UDSClient) error) error {
	start := time.Now()
	var err error
	switch {
	case mp.mode == PluginMode3LocalUDS && mp.pluginClient != nil:
		err = fn(mp.pluginClient)
	case mp.mode == PluginMode4RemoteV2 && mp.mode4Pool != nil:
		err = mp.mode4Pool.call(ctx, fn)
	default:
		return fmt.Errorf("pluginv2 runtime: plugin %q has no v2 client (mode %s)", mp.pluginID, mp.mode)
	}
	r.observeHook(ctx, mp.pluginID, hookName, start, err)
	return err
}

// callV2 is withV2Client for calls that return a response.
func callV2[T any](ctx context.Context, r *V2PluginRuntime, mp *managedV2Plugin, hookName string, fn func(cli *sdk.UDSClient) (T, error)) (T, error) {
	var resp T
	err := r.withV2Client(ctx, mp, hookName, func(cli *sdk.UDSClient) error {
		var callErr error
		resp, callErr = fn(cli)
		return callErr
	})
	return resp, err
}

// callMode2 sends one hook call to the runner of a v1 plugin.
func (r *V2PluginRuntime) callMode2(ctx context.Context, mp *managedV2Plugin, method string, payload []byte) ([]byte, error) {
	hookName := strings.TrimPrefix(method, "Plugin.")
	ctx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, mode2HookTimeout(hookName)))
	defer cancel()
	start := time.Now()
	resp, err := mp.bridgeClient.Call(ctx, method, payload)
	r.observeHook(ctx, mp.pluginID, hookName, start, err)
	return resp, err
}

func (r *V2PluginRuntime) observeHook(ctx context.Context, pluginID, hookName string, start time.Time, err error) {
	metrics := r.metrics()
	// A canceled call says nothing about the plugin.
	if metrics == nil || (err != nil && errors.Is(ctx.Err(), context.Canceled)) {
		return
	}
	metrics.ObservePluginHookDuration(pluginID, hookName, err == nil, time.Since(start).Seconds())
	if err != nil && isDeadlineExceeded(err) {
		metrics.IncrementPluginHookTimeoutCounter(pluginID, hookName)
	}
}

// isDeadlineExceeded also reads the text, because net/rpc keeps only that from an error.
func isDeadlineExceeded(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || status.Code(err) == codes.DeadlineExceeded ||
		strings.Contains(err.Error(), context.DeadlineExceeded.Error())
}

// discoverV2Implemented lists the hooks Core calls: those the manifest declares, because the
// administrator approved only them.
func (r *V2PluginRuntime) discoverV2Implemented(mp *managedV2Plugin) {
	for _, h := range mp.manifest.Hooks {
		mp.implemented[h] = true
	}
	reqCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	registered, err := callV2(reqCtx, r, mp, "Implemented", func(cli *sdk.UDSClient) ([]string, error) {
		return cli.GetImplemented(reqCtx)
	})
	if err != nil {
		return
	}
	// The plugin's own SDK runs OnActivate.
	undeclared := slices.DeleteFunc(registered, func(h string) bool { return mp.implemented[h] || h == "OnActivate" })
	if len(undeclared) > 0 {
		r.log().Warn("A plugin has hooks that its manifest does not declare; they will not be called",
			mlog.String("plugin_id", mp.pluginID), mlog.Array("hooks", undeclared))
	}
}

// Deactivate stops pluginID, also when it is still starting.
func (r *V2PluginRuntime) Deactivate(pluginID string) bool {
	defer r.lockPlugin(pluginID)()
	r.pluginLock(pluginID).firstStart = time.Time{}
	return r.deactivateLocked(pluginID)
}

func (r *V2PluginRuntime) deactivateLocked(pluginID string) bool {
	return r.stopLocked(pluginID, r.stopLimit(), true)
}

// disconnect stops pluginID on this server only. A remote plugin goes on for the other servers.
func (r *V2PluginRuntime) disconnect(pluginID string) bool {
	defer r.lockPlugin(pluginID)()
	r.pluginLock(pluginID).firstStart = time.Time{}
	return r.stopLocked(pluginID, r.stopLimit(), false)
}

// cancelStart ends a start that is in progress, without waiting for it.
func (r *V2PluginRuntime) cancelStart(pluginID string) {
	if start := r.pluginLock(pluginID).start.Load(); start != nil {
		start.cancel()
	}
}

// stopLocked stops a plugin. everywhere says whether a remote plugin is deactivated too; a local one
// always is.
func (r *V2PluginRuntime) stopLocked(pluginID string, limit time.Duration, everywhere bool) bool {
	r.mu.Lock()
	mp, ok := r.plugins[pluginID]
	if !ok {
		r.mu.Unlock()
		return false
	}
	wasRunning := mp.state == model.PluginStateRunning
	mp.state = model.PluginStateNotRunning
	// Keep only what the status needs, so that nothing is stopped twice.
	r.plugins[pluginID] = &managedV2Plugin{
		pluginID: pluginID,
		mode:     mp.mode,
		bundle:   mp.bundle,
		manifest: mp.manifest,
		state:    model.PluginStateNotRunning,
	}
	r.mu.Unlock()

	if r.ch != nil {
		r.ch.unregisterPluginCommands(pluginID)
	}
	if fs := r.filterStore(); fs != nil {
		fs.DeactivateForPlugin(pluginID)
	}

	if wasRunning && (everywhere || mp.mode == PluginMode3LocalUDS) {
		ctx, cancel := context.WithTimeout(context.Background(), hookPolicyFor(sdk.HookOnDeactivate).Timeout)
		switch mp.mode {
		case PluginMode2RemoteRunner:
			if mp.bridgeClient != nil {
				r.logDeactivateFailed(pluginID, mp.bridgeClient.DeactivateAll(ctx))
			}
		case PluginMode3LocalUDS, PluginMode4RemoteV2:
			if !mp.implemented[sdk.HookOnDeactivate] {
				break
			}
			_ = r.withV2Client(ctx, mp, sdk.HookOnDeactivate, func(cli *sdk.UDSClient) error {
				return cli.OnDeactivate(ctx)
			})
		}
		cancel()
	}

	if mp.mode2Closer != nil {
		_ = mp.mode2Closer.Close()
	}
	if mp.unsupportedCloser != nil {
		_ = mp.unsupportedCloser.Close()
	}
	if mp.bridgeClient != nil {
		_ = mp.bridgeClient.Close()
	}
	if mp.process != nil {
		// The connections stay open until the plugin has answered the requests in progress.
		mp.process.stop(limit)
	}
	if mp.pluginClient != nil {
		_ = mp.pluginClient.Close()
	}
	if mp.mode4Pool != nil {
		mp.mode4Pool.close()
	}
	stopEndpointDiscovery(mp.resolver, mp.informer)

	if mp.gwSrv != nil {
		mp.gwSrv.Stop()
	}
	if mp.pluginSock != "" && mp.process != nil {
		_ = os.Remove(mp.pluginSock)
	}
	if mp.gatewaySock != "" {
		_ = os.Remove(mp.gatewaySock)
	}
	if mp.dsnFile != "" {
		_ = os.Remove(mp.dsnFile)
	}
	return wasRunning
}

func (r *V2PluginRuntime) mode3SQLDSN() string {
	if r.ch == nil || r.ch.cfgSvc == nil {
		return ""
	}
	cfg := r.ch.cfgSvc.Config()
	if cfg == nil || cfg.SqlSettings.DataSource == nil {
		return ""
	}
	return strings.TrimSpace(*cfg.SqlSettings.DataSource)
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
	slices.SortFunc(out, func(a, b *model.BundleInfo) int { return strings.Compare(a.Manifest.Id, b.Manifest.Id) })
	return out
}

func (r *V2PluginRuntime) Shutdown() {
	// Every plugin that was ever started has a lock, even one whose start is still in progress.
	var wg sync.WaitGroup
	r.locks.Range(func(id, _ any) bool {
		wg.Go(func() { r.disconnect(id.(string)) })
		return true
	})
	wg.Wait()
	r.mu.Lock()
	runDir := r.runDir
	r.runDir = ""
	fallbackLog := r.fallbackLog
	r.fallbackLog = nil
	eventDisp := r.eventDisp
	r.eventDisp = nil
	r.mu.Unlock()
	if eventDisp != nil {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = eventDisp.Shutdown(shutCtx)
		shutCancel()
	}
	if fallbackLog != nil {
		_ = fallbackLog.Shutdown()
	}
	if runDir != "" {
		_ = os.RemoveAll(runDir)
	}
}

func (r *V2PluginRuntime) Statuses() (model.PluginStatuses, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(model.PluginStatuses, 0, len(r.plugins))
	for _, mp := range r.plugins {
		name := mp.manifest.Name
		if name == "" {
			name = mp.pluginID
		}
		out = append(out, &model.PluginStatus{
			PluginId:    mp.pluginID,
			PluginPath:  mp.bundle.Path,
			State:       mp.state,
			Name:        name,
			Version:     mp.manifest.Version,
			Description: mp.manifest.Description,
			Error:       mp.lastError,
		})
	}
	slices.SortFunc(out, func(a, b *model.PluginStatus) int { return strings.Compare(a.PluginId, b.PluginId) })
	return out, nil
}

func (r *V2PluginRuntime) PerformHealthCheck(pluginID string) error {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	switch mp.mode {
	case PluginMode3LocalUDS:
		if mp.process != nil {
			select {
			case <-mp.process.done:
				return fmt.Errorf("pluginv2 mode3: plugin %q process exited", pluginID)
			default:
			}
		}
		ok, err := mp.pluginClient.CheckReady(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("pluginv2 mode3: plugin %q health status NOT_SERVING", pluginID)
		}
		return nil
	case PluginMode4RemoteV2:
		return mp.mode4Pool.call(ctx, func(cli *sdk.UDSClient) error {
			ok, err := cli.CheckReady(ctx)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("pluginv2 mode4: plugin %q health status NOT_SERVING", pluginID)
			}
			return nil
		})
	case PluginMode2RemoteRunner:
		_, err := mp.bridgeClient.Implemented(ctx)
		return err
	default:
		return ErrPluginNotManagedByRuntime
	}
}

func (r *V2PluginRuntime) OnConfigurationChange(ctx context.Context) {
	r.runOnConfigurationChange(ctx, r.snapshotActiveSorted())
}

// configurationChanged tells one plugin, which may have missed a change while Core was not connected.
func (r *V2PluginRuntime) configurationChanged(pluginID string) {
	if mp, err := r.activePlugin(pluginID); err == nil {
		r.runOnConfigurationChange(context.Background(), []*managedV2Plugin{mp})
	}
}

func (r *V2PluginRuntime) runOnConfigurationChange(ctx context.Context, list []*managedV2Plugin) {
	policy := hookPolicyFor(sdk.HookOnConfigurationChange)
	for _, mp := range list {
		if !mp.implemented[sdk.HookOnConfigurationChange] {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
		var err error
		if mp.mode2Hooks != nil {
			err = mp.mode2Hooks.OnConfigurationChange()
		} else {
			err = r.withV2Client(callCtx, mp, sdk.HookOnConfigurationChange, func(cli *sdk.UDSClient) error {
				return cli.OnConfigurationChange(callCtx, &sdk.ConfigurationChangeRequest{PluginID: mp.pluginID})
			})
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
	return mp.hooks, nil
}

func (r *V2PluginRuntime) ServeHTTP(pluginID string, pctx *plugin.Context, w http.ResponseWriter, req *http.Request) error {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return err
	}
	if !mp.implemented[sdk.ServeHTTPHookMethod] {
		http.NotFound(w, req)
		return nil
	}
	start := time.Now()
	defer func() { r.observeHook(req.Context(), pluginID, sdk.ServeHTTPHookMethod, start, nil) }()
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
	pctx := &plugin.Context{
		RequestId: model.NewId(),
		UserAgent: req.UserAgent(),
	}
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Mattermost-User-Id", userID)
	if sourcePluginID != "" {
		cloned.Header.Set("Mattermost-Plugin-ID", sourcePluginID)
	} else {
		cloned.Header.Set("Mattermost-Plugin-ID", model.CoreServerPluginID)
	}
	return r.ServeHTTP(targetPluginID, pctx, w, cloned)
}

func (r *V2PluginRuntime) ExecuteCommand(ctx context.Context, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, error) {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if mp.mode2HooksErr != nil {
		resp, appErr, rpcErr := mp.mode2HooksErr.ExecuteCommandWithRPCErr(pctx, args)
		if rpcErr != nil {
			return nil, commandCallFailed(rpcErr)
		}
		return commandResult(resp, appErr)
	}
	if !mp.implemented[sdk.HookExecuteCommand] {
		return nil, commandCallFailed(fmt.Errorf("the manifest of %q does not declare the hook %s", pluginID, sdk.HookExecuteCommand))
	}

	policy := hookPolicyFor(sdk.HookExecuteCommand)
	callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
	defer cancel()

	sessionID := ""
	requestID := ""
	sourceIP := ""
	userAgent := ""
	if pctx != nil {
		sessionID = pctx.SessionId
		requestID = pctx.RequestId
		sourceIP = pctx.IPAddress
		userAgent = pctx.UserAgent
	}
	wireReq := sdk.ExecuteCommandRequest{
		TeamID:     args.TeamId,
		ChannelID:  args.ChannelId,
		UserID:     args.UserId,
		Command:    args.Command,
		RootID:     args.RootId,
		SiteURL:    args.SiteURL,
		TriggerID:  args.TriggerId,
		SessionID:  sessionID,
		RequestID:  requestID,
		SourceIP:   sourceIP,
		UserAgent:  userAgent,
		ActorToken: r.mintActorToken(pluginID, args.UserId, sessionID, requestID),
	}

	wireResp, err := callV2(callCtx, r, mp, sdk.HookExecuteCommand, func(cli *sdk.UDSClient) (*sdk.ExecuteCommandResponse, error) {
		return cli.ExecuteCommand(callCtx, &wireReq)
	})
	if err != nil {
		return nil, commandCallFailed(err)
	}
	if wireResp == nil {
		return &model.CommandResponse{}, nil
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

// commandCallFailed is what the user gets when the plugin did not answer. Returning no error would
// make Core look for another command with the same trigger.
func commandCallFailed(err error) error {
	code := http.StatusInternalServerError
	if isDeadlineExceeded(err) {
		code = http.StatusGatewayTimeout
	}
	return model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", code).Wrap(err)
}

// DispatchMessageWillBePosted runs Phase 1 sequential transformers (MessageWillBePosted)
// followed by Phase 2 parallel validators (ValidateMessage) across active Mode 2/3/4
// plugins within one shared 12s chain budget.
// FilterStore entries short-circuit non-matching plugins (0 RPCs) and escalate
// FailClosed entries to 503 on error, timeout, or chain budget exhaustion.
// Plugins in exclude are skipped; channel guards are called on their own.
func (r *V2PluginRuntime) DispatchMessageWillBePosted(ctx context.Context, pctx *plugin.Context, post *model.Post, exclude ...string) (*model.Post, string, []string, error) {
	list := withoutPlugins(r.snapshotActiveSorted(), exclude)
	if len(list) == 0 {
		return post, "", nil, nil
	}

	chainCtx, chainCancel := context.WithTimeout(ctx, r.SyncChainBudget())
	defer chainCancel()

	var metadata *model.PostMetadata
	if post.Metadata != nil {
		metadata = post.Metadata.Copy()
	}

	cur := post
	var delivered []string
	policy := hookPolicyFor(sdk.HookMessageWillBePosted)

	// Phase 1: Sequential transformers in deterministic PluginId order.
	for _, mp := range list {
		if !r.mayCall(mp, sdk.HookMessageWillBePosted) {
			continue
		}

		ok, failPolicy := r.shouldDispatchPostHook(mp.pluginID, sdk.HookMessageWillBePosted, cur, policy.FailPolicy)
		if !ok || mp.skipsMessageHook(failPolicy) {
			continue
		}

		if chainCtx.Err() != nil {
			if failPolicy == filters.FailClosed {
				return nil, "", delivered, appErrHookFailed(mp.pluginID, "CreatePost", chainCtx.Err())
			}
			continue
		}

		delivered = append(delivered, mp.pluginID)

		if mp.mode2HooksErr != nil {
			replacement, reason, rpcErr := mp.mode2HooksErr.MessageWillBePostedWithRPCErr(pctx, cur.ForPlugin())
			if rpcErr != nil {
				r.messageHookFailed(mp, rpcErr)
				if failPolicy == filters.FailClosed {
					return nil, "", delivered, appErrHookFailed(mp.pluginID, "CreatePost", rpcErr)
				}
				continue
			}
			if reason != "" {
				return nil, reason, delivered, buildRejectAppError("createPost", reason)
			}
			if replacement != nil {
				cur = replacement
				restorePriorityAndValues(cur, metadata)
			}
			continue
		}

		nextPost, reason, err := r.callMessageHook(chainCtx, mp, sdk.HookMessageWillBePosted, pctx, cur, nil)
		if err != nil {
			r.log().Warn("Plugin v2 MessageWillBePosted failed",
				mlog.String("plugin_id", mp.pluginID),
				mlog.String("fail_policy", string(failPolicy)),
				mlog.Err(err),
			)
			if chainCtx.Err() == nil { // else the plugins before it may have used the time
				r.messageHookFailed(mp, err)
			}
			if failPolicy == filters.FailClosed {
				return nil, "", delivered, appErrHookFailed(mp.pluginID, "CreatePost", err)
			}
			continue
		}

		if reason != "" {
			return nil, reason, delivered, buildRejectAppError("createPost", reason)
		}
		if nextPost != nil && nextPost != cur {
			cur = nextPost
			restorePriorityAndValues(cur, metadata)
		}
	}

	// Phase 2: Parallel ValidateMessage validators sharing the remaining chain budget.
	reason, delivered, err := r.dispatchParallelValidators(chainCtx, pctx, cur, nil, "CreatePost", "createPost", list, delivered)
	if err != nil {
		return nil, reason, delivered, err
	}
	return cur, "", delivered, nil
}

// DispatchMessageWillBeUpdated runs Phase 1 sequential transformers (MessageWillBeUpdated)
// followed by Phase 2 parallel validators (ValidateMessage) within one shared 12s chain budget.
func (r *V2PluginRuntime) DispatchMessageWillBeUpdated(ctx context.Context, pctx *plugin.Context, newPost, oldPost *model.Post, exclude ...string) (*model.Post, string, []string, error) {
	list := withoutPlugins(r.snapshotActiveSorted(), exclude)
	if len(list) == 0 {
		return newPost, "", nil, nil
	}

	chainCtx, chainCancel := context.WithTimeout(ctx, r.SyncChainBudget())
	defer chainCancel()

	cur := newPost
	var delivered []string
	policy := hookPolicyFor(sdk.HookMessageWillBeUpdated)

	for _, mp := range list {
		if !r.mayCall(mp, sdk.HookMessageWillBeUpdated) {
			continue
		}

		ok, failPolicy := r.shouldDispatchPostHook(mp.pluginID, sdk.HookMessageWillBeUpdated, cur, policy.FailPolicy)
		if !ok || mp.skipsMessageHook(failPolicy) {
			continue
		}

		if chainCtx.Err() != nil {
			if failPolicy == filters.FailClosed {
				return nil, "", delivered, appErrHookFailed(mp.pluginID, "UpdatePost", chainCtx.Err())
			}
			continue
		}

		if mp.mode2HooksErr != nil {
			replacement, reason, rpcErr := mp.mode2HooksErr.MessageWillBeUpdatedWithRPCErr(pctx, cur.ForPlugin(), oldPost.ForPlugin())
			if rpcErr != nil {
				r.messageHookFailed(mp, rpcErr)
				if failPolicy == filters.FailClosed {
					return nil, "", delivered, appErrHookFailed(mp.pluginID, "UpdatePost", rpcErr)
				}
				continue
			}
			if reason != "" {
				return nil, reason, delivered, buildRejectAppError("UpdatePost", reason)
			}
			if replacement != nil {
				delivered = append(delivered, mp.pluginID)
				cur = replacement
			}
			continue
		}

		nextPost, reason, err := r.callMessageHook(chainCtx, mp, sdk.HookMessageWillBeUpdated, pctx, cur, oldPost)
		if err != nil {
			r.log().Warn("Plugin v2 MessageWillBeUpdated failed",
				mlog.String("plugin_id", mp.pluginID),
				mlog.String("fail_policy", string(failPolicy)),
				mlog.Err(err),
			)
			if chainCtx.Err() == nil { // else the plugins before it may have used the time
				r.messageHookFailed(mp, err)
			}
			if failPolicy == filters.FailClosed {
				return nil, "", delivered, appErrHookFailed(mp.pluginID, "UpdatePost", err)
			}
			continue
		}

		if reason != "" {
			return nil, reason, delivered, buildRejectAppError("UpdatePost", reason)
		}
		delivered = append(delivered, mp.pluginID)
		if nextPost != nil {
			cur = nextPost
		}
	}

	reason, delivered, err := r.dispatchParallelValidators(chainCtx, pctx, cur, oldPost, "UpdatePost", "UpdatePost", list, delivered)
	if err != nil {
		return nil, reason, delivered, err
	}
	return cur, "", delivered, nil
}

type validatorTarget struct {
	mp         *managedV2Plugin
	failPolicy filters.FailPolicy
}

type validatorOutcome struct {
	pluginID  string
	delivered bool
	reason    string
	err       error
}

func (r *V2PluginRuntime) dispatchParallelValidators(
	chainCtx context.Context,
	pctx *plugin.Context,
	post, oldPost *model.Post,
	errWhere, rejectWhere string,
	list []*managedV2Plugin,
	delivered []string,
) (string, []string, error) {
	valPolicy := hookPolicyFor(sdk.HookValidateMessage)
	var targets []validatorTarget
	for _, mp := range list {
		if !r.mayCall(mp, sdk.HookValidateMessage) || mp.mode == PluginMode2RemoteRunner {
			continue
		}
		ok, failPolicy := r.shouldDispatchPostHook(mp.pluginID, sdk.HookValidateMessage, post, valPolicy.FailPolicy)
		if !ok || mp.skipsMessageHook(failPolicy) {
			continue
		}
		targets = append(targets, validatorTarget{mp: mp, failPolicy: failPolicy})
	}
	if len(targets) == 0 {
		return "", delivered, nil
	}

	valCtx, valCancel := context.WithCancel(chainCtx)
	defer valCancel()

	outcomes := make([]validatorOutcome, len(targets))
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(tgt validatorTarget, out *validatorOutcome) {
			defer wg.Done()
			out.pluginID = tgt.mp.pluginID
			if chainCtx.Err() != nil {
				if tgt.failPolicy == filters.FailClosed {
					out.err = appErrHookFailed(tgt.mp.pluginID, errWhere, chainCtx.Err())
				}
				return
			}
			out.delivered = true
			callCtx, cancel := context.WithTimeout(valCtx, r.effectiveTimeout(tgt.mp, valPolicy.Timeout))
			wireReq := buildMessageHookRequest(post, oldPost, pctx, r.mintActorTokenForPost(tgt.mp.pluginID, post, pctx))
			wireResp, err := callV2(callCtx, r, tgt.mp, sdk.HookValidateMessage, func(cli *sdk.UDSClient) (*sdk.ValidationResponse, error) {
				return cli.ValidateMessage(callCtx, &wireReq)
			})
			cancel()

			if err != nil {
				// If a sibling validator already rejected/failed and canceled valCtx while
				// chainCtx is still active, don't misclassify the sibling cancellation as a failure.
				if chainCtx.Err() == nil && valCtx.Err() != nil {
					return
				}
				r.log().Warn("Plugin v2 ValidateMessage failed",
					mlog.String("plugin_id", tgt.mp.pluginID),
					mlog.String("fail_policy", string(tgt.failPolicy)),
					mlog.Err(err),
				)
				if chainCtx.Err() == nil {
					r.messageHookFailed(tgt.mp, err)
				}
				if tgt.failPolicy == filters.FailClosed {
					out.err = appErrHookFailed(tgt.mp.pluginID, errWhere, err)
					valCancel()
				}
				return
			}
			if reason := validationRejectReason(wireResp); reason != "" {
				out.reason = reason
				out.err = buildRejectAppError(rejectWhere, reason)
				valCancel()
			}
		}(target, &outcomes[i])
	}
	wg.Wait()

	var firstReason string
	var firstErr error
	for _, out := range outcomes {
		if out.delivered && !slices.Contains(delivered, out.pluginID) {
			delivered = append(delivered, out.pluginID)
		}
		if firstErr == nil && out.err != nil {
			firstReason = out.reason
			firstErr = out.err
		}
	}
	return firstReason, delivered, firstErr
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
		if !r.mayCall(mp, sdk.HookMessageHasBeenPosted) {
			continue
		}
		if ok, _ := r.shouldDispatchPostHook(mp.pluginID, sdk.HookMessageHasBeenPosted, post, policy.FailPolicy); !ok {
			continue
		}

		var err error
		if mp.mode2HooksErr != nil {
			err = mp.mode2HooksErr.MessageHasBeenPostedWithRPCErr(pctx, post)
		} else {
			callCtx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, policy.Timeout))
			wireReq := buildMessageHookRequest(post, nil, pctx, r.mintActorTokenForPost(mp.pluginID, post, pctx))
			err = r.withV2Client(callCtx, mp, sdk.HookMessageHasBeenPosted, func(cli *sdk.UDSClient) error {
				return cli.MessageHasBeenPosted(callCtx, &wireReq)
			})
			cancel()
		}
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

func (r *V2PluginRuntime) buildMode3StreamingProxy(cli *sdk.UDSClient) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		cloned := req.Clone(req.Context())
		userID := cloned.Header.Get("Mattermost-User-Id")
		actorToken := cloned.Header.Get(gateway.ActorTokenHeader)
		transport.SanitizePluginRequestHeaders(cloned.Header, userID, nil)
		if actorToken != "" {
			cloned.Header.Set(gateway.ActorTokenHeader, actorToken)
		}
		if err := cli.ServeHTTP(req.Context(), w, cloned); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
}

func (r *V2PluginRuntime) buildMode2StreamingProxy(bridgeClient *transport.BridgeClient) http.Handler {
	return transport.NewGRPCBridgeHTTPProxy(
		bridgeClient,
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

type mode4HeaderTrackingWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *mode4HeaderTrackingWriter) WriteHeader(code int) {
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *mode4HeaderTrackingWriter) Write(p []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(p)
}

func (w *mode4HeaderTrackingWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func isRetryableMode4Err(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	code := status.Code(err)
	return code == codes.Unavailable || code == codes.Canceled || errors.Is(err, context.Canceled)
}

func (r *V2PluginRuntime) buildMode4StreamingProxy(pool *mode4ClientPool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		base := req.Clone(req.Context())
		userID := base.Header.Get("Mattermost-User-Id")
		actorToken := base.Header.Get(gateway.ActorTokenHeader)
		ac := transport.AuditContext{
			UserID:    userID,
			SessionID: base.Header.Get(transport.HeaderMattermostSessionID),
			RequestID: base.Header.Get(transport.HeaderRequestID),
		}
		transport.SanitizePluginRequestHeaders(base.Header, userID, nil)
		transport.ApplyAuditContextHeaders(base.Header, ac)
		if actorToken != "" {
			base.Header.Set(gateway.ActorTokenHeader, actorToken)
		}

		var lastErr error
		for attempt := range 2 {
			eps, err := pool.resolver.NextEndpoints()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			var retryable bool
			for i, ep := range eps {
				if req.Context().Err() != nil {
					return
				}
				attemptReq := base
				if i > 0 || attempt > 0 {
					attemptReq = base.Clone(req.Context())
					if base.Body != nil && base.Body != http.NoBody {
						if base.GetBody == nil {
							http.Error(w, lastErr.Error(), http.StatusBadGateway)
							return
						}
						replayed, gbErr := base.GetBody()
						if gbErr != nil {
							http.Error(w, lastErr.Error(), http.StatusBadGateway)
							return
						}
						attemptReq.Body = replayed
					}
				}
				tw := &mode4HeaderTrackingWriter{ResponseWriter: w}
				cli := pool.get(ep)
				callErr := cli.ServeHTTP(req.Context(), tw, attemptReq)
				if callErr == nil {
					return
				}
				lastErr = callErr
				if tw.wroteHeader {
					return
				}
				if isRetryableMode4Err(req.Context(), callErr) {
					pool.evict(ep, cli)
					pool.resolver.ResolveNow()
					retryable = true
					continue
				}
				http.Error(w, callErr.Error(), http.StatusBadGateway)
				return
			}
			if !retryable {
				break
			}
			_ = pool.resolver.ResolveNowSync(req.Context())
		}
		if lastErr != nil {
			http.Error(w, lastErr.Error(), http.StatusBadGateway)
		}
	})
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
	slices.SortFunc(out, func(a, b *managedV2Plugin) int { return strings.Compare(a.pluginID, b.pluginID) })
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

// mintActorTokenForPost lets the plugin act for the author of a post, but only if the author sent
// the post. A post that a plugin wrote has no session, and must not hand out its author.
func (r *V2PluginRuntime) mintActorTokenForPost(pluginID string, post *model.Post, pctx *plugin.Context) string {
	if post == nil || post.UserId == "" || pctx == nil || r.sessionUser(pctx.SessionId) != post.UserId {
		return ""
	}
	return r.mintActorToken(pluginID, post.UserId, pctx.SessionId, pctx.RequestId)
}

// sessionUser returns the user of a session, or "" if it cannot tell. The user of a session never
// changes, so a cached answer stays right.
func (r *V2PluginRuntime) sessionUser(sessionID string) string {
	if sessionID == "" || r.ch == nil || r.ch.srv == nil {
		return ""
	}
	if userID, ok := r.sessionUsers.Get(sessionID); ok {
		return userID
	}
	rctx := RequestContextWithMaster(request.EmptyContext(r.serverLogger()))
	session, err := r.ch.srv.Store().Session().Get(rctx, sessionID)
	if err != nil {
		r.serverLogger().Warn("No actor token for a post: could not read the session", mlog.Err(err))
		return ""
	}
	r.sessionUsers.Add(sessionID, session.UserId)
	return session.UserId
}

func (r *V2PluginRuntime) shouldDispatchPostHook(pluginID, hookName string, post *model.Post, defaultFailPolicy filters.FailPolicy) (bool, filters.FailPolicy) {
	failPolicy := defaultFailPolicy

	regEntry := r.ch.pluginV2RegistryEntry(pluginID)
	var fsEntry *filters.HookFilterEntry
	if fs := r.filterStore(); fs != nil {
		fsEntry, _ = fs.Entry(pluginID, hookName)
	}

	hasRegFilter := regEntry != nil && len(regEntry.StaticFilters) > 0
	if !hasRegFilter && fsEntry == nil {
		return true, failPolicy
	}

	needChannel := fsEntry != nil && fsEntry.NeedsChannel()
	if hasRegFilter {
		if sf, ok := regEntry.StaticFilters[hookName]; ok && (len(sf.TeamIDs) > 0 || len(sf.ChannelTypes) > 0) {
			needChannel = true
		}
	}

	var ch *model.Channel
	if needChannel && post != nil && post.ChannelId != "" && r.ch != nil && r.ch.srv != nil && r.ch.srv.Store() != nil {
		ch, _ = r.ch.srv.Store().Channel().Get(post.ChannelId, true)
	}
	in := buildFilterInput(post, ch)

	if hasRegFilter && !regEntry.ShouldDispatchHook(hookName, in) {
		return false, failPolicy
	}
	if fsEntry != nil {
		if !fsEntry.Matches(in) {
			return false, failPolicy
		}
		if fsEntry.FailPolicy != "" {
			failPolicy = fsEntry.FailPolicy
		}
	}
	return true, failPolicy
}

func buildFilterInput(post *model.Post, ch *model.Channel) registry.FilterInput {
	if post == nil {
		return registry.FilterInput{}
	}
	in := registry.FilterInput{
		ChannelID: post.ChannelId,
		PostType:  post.Type,
		Message:   post.Message,
	}
	if ch != nil {
		in.TeamID = ch.TeamId
		in.ChannelType = string(ch.Type)
	}
	return in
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

// callMessageHook asks a v2 plugin about a post and returns the post with the plugin's changes, or
// the reason why the plugin rejects it.
func (r *V2PluginRuntime) callMessageHook(ctx context.Context, mp *managedV2Plugin, hookName string, pctx *plugin.Context, post, oldPost *model.Post) (*model.Post, string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.effectiveTimeout(mp, hookPolicyFor(hookName).Timeout))
	defer cancel()
	req := buildMessageHookRequest(post, oldPost, pctx, r.mintActorTokenForPost(mp.pluginID, post, pctx))
	resp, err := callV2(ctx, r, mp, hookName, func(cli *sdk.UDSClient) (*sdk.MessageHookResponse, error) {
		if hookName == sdk.HookMessageWillBeUpdated {
			return cli.MessageWillBeUpdated(ctx, &req)
		}
		return cli.MessageWillBePosted(ctx, &req)
	})
	if err != nil {
		return nil, "", err
	}
	replacement, reason := applyV2MessageHookResponse(post, resp)
	if reason == "" && replacement != post && !slices.Contains(r.enforcedPermissions(mp.manifest, mp.mode).Scopes, "posts:write") {
		return nil, "", fmt.Errorf("plugin %q changed a message in %s without the scope posts:write", mp.pluginID, hookName)
	}
	return replacement, reason, nil
}

// applyV2MessageHookResponse maps a v2 MessageHookResponse onto orig with the same
// pass, modify, and reject semantics as Mode 1 MessageWillBePosted / MessageWillBeUpdated.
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

func buildRejectAppError(where, reason string) error {
	id := "Post rejected by plugin. " + reason
	if reason == plugin.DismissPostError {
		id = plugin.DismissPostError
	}
	return model.NewAppError(where, id, nil, "", http.StatusBadRequest)
}

func shortPluginSlug(pluginID string) string {
	h := sha256.Sum256([]byte(pluginID))
	return hex.EncodeToString(h[:8])
}

// v2PluginHooks adapts a managed v2 plugin to plugin.Hooks with an accurate
// Implemented() list.
type v2PluginHooks struct {
	plugin.Hooks
	rt *V2PluginRuntime
	mp *managedV2Plugin
}

func (r *V2PluginRuntime) newV2PluginHooks(mp *managedV2Plugin) plugin.Hooks {
	base := mp.mode2Hooks
	if base == nil {
		base = plugin.NewNoopHooks()
	}
	return &v2PluginHooks{Hooks: base, rt: r, mp: mp}
}

// hookContext bounds one facade call with hookName's policy timeout.
func (h *v2PluginHooks) hookContext(hookName string) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), h.rt.effectiveTimeout(h.mp, hookPolicyFor(hookName).Timeout))
}

func (h *v2PluginHooks) OnActivate() error {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.OnActivate()
	}
	return nil
}

func (h *v2PluginHooks) Implemented() ([]string, error) {
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.Implemented()
	}
	out := make([]string, 0, len(h.mp.implemented))
	for name, ok := range h.mp.implemented {
		if ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (h *v2PluginHooks) OnConfigurationChange() error {
	if !h.mp.implemented[sdk.HookOnConfigurationChange] {
		return nil
	}
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.OnConfigurationChange()
	}
	ctx, cancel := h.hookContext(sdk.HookOnConfigurationChange)
	defer cancel()
	return h.rt.withV2Client(ctx, h.mp, sdk.HookOnConfigurationChange, func(cli *sdk.UDSClient) error {
		return cli.OnConfigurationChange(ctx, &sdk.ConfigurationChangeRequest{PluginID: h.mp.pluginID})
	})
}

func (h *v2PluginHooks) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
	_ = h.rt.ServeHTTP(h.mp.pluginID, c, w, r)
}

func (h *v2PluginHooks) ExecuteCommand(c *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	resp, err := h.rt.ExecuteCommand(context.Background(), h.mp.pluginID, c, args)
	return resp, model.AsAppError(err)
}

func (h *v2PluginHooks) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
	if !h.rt.mayCall(h.mp, sdk.HookMessageWillBePosted) {
		return post, ""
	}
	if h.mp.mode2Hooks != nil {
		return h.mp.mode2Hooks.MessageWillBePosted(c, post)
	}
	replacement, reason, err := h.rt.callMessageHook(context.Background(), h.mp, sdk.HookMessageWillBePosted, c, post, nil)
	if err != nil {
		return post, ""
	}
	return replacement, reason
}

func (h *v2PluginHooks) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
	if !h.rt.mayCall(h.mp, sdk.HookMessageWillBeUpdated) {
		return newPost, ""
	}
	var (
		replacement *model.Post
		reason      string
		err         error
	)
	if h.mp.mode2HooksErr != nil {
		replacement, reason, err = h.mp.mode2HooksErr.MessageWillBeUpdatedWithRPCErr(c, newPost, oldPost)
	} else {
		replacement, reason, err = h.rt.callMessageHook(context.Background(), h.mp, sdk.HookMessageWillBeUpdated, c, newPost, oldPost)
	}
	if err != nil {
		return newPost, ""
	}
	return replacement, reason
}

func (h *v2PluginHooks) MessageHasBeenPosted(c *plugin.Context, post *model.Post) {
	if !h.rt.mayCall(h.mp, sdk.HookMessageHasBeenPosted) {
		return
	}
	if h.mp.mode2Hooks != nil {
		h.mp.mode2Hooks.MessageHasBeenPosted(c, post)
		return
	}
	ctx, cancel := h.hookContext(sdk.HookMessageHasBeenPosted)
	defer cancel()
	wireReq := buildMessageHookRequest(post, nil, c, h.rt.mintActorTokenForPost(h.mp.pluginID, post, c))
	_ = h.rt.withV2Client(ctx, h.mp, sdk.HookMessageHasBeenPosted, func(cli *sdk.UDSClient) error {
		return cli.MessageHasBeenPosted(ctx, &wireReq)
	})
}

// HooksForPluginWithRPCErr returns the hooks used where a plugin that cannot answer must block the
// operation, such as a channel guard.
func (r *V2PluginRuntime) HooksForPluginWithRPCErr(pluginID string) (plugin.HooksWithRPCErr, error) {
	mp, err := r.activePlugin(pluginID)
	if err != nil {
		return nil, err
	}
	return r.hooksWithRPCErr(mp), nil
}

func (r *V2PluginRuntime) hooksWithRPCErr(mp *managedV2Plugin) plugin.HooksWithRPCErr {
	if mp.mode2HooksErr != nil {
		return mp.mode2HooksErr
	}
	return &v2HooksWithRPCErr{HooksWithRPCErr: mp.unsupportedHooks, rt: r, mp: mp}
}

// newUnsupportedHooks returns hooks that fail for every hook the plugin declares and have no
// opinion for the rest, so a guard on a hook that v2 cannot call yet blocks.
func (r *V2PluginRuntime) newUnsupportedHooks(mp *managedV2Plugin) (plugin.HooksWithRPCErr, io.Closer) {
	declared := make([]string, 0, len(mp.implemented))
	for name, ok := range mp.implemented {
		if ok {
			declared = append(declared, name)
		}
	}
	_, hooks, closer := plugin.NewRPCClientHooks(func(_ context.Context, method string, _ []byte) ([]byte, error) {
		return nil, fmt.Errorf("pluginv2 runtime: %s cannot be called on plugin %q", method, mp.pluginID)
	}, r.serverLogger(), declared)
	return hooks, closer
}

type v2HooksWithRPCErr struct {
	plugin.HooksWithRPCErr
	rt *V2PluginRuntime
	mp *managedV2Plugin
}

func (h *v2HooksWithRPCErr) MessageWillBePostedWithRPCErr(c *plugin.Context, post *model.Post) (*model.Post, string, error) {
	return h.guardMessage(sdk.HookMessageWillBePosted, c, post, nil)
}

func (h *v2HooksWithRPCErr) MessageWillBeUpdatedWithRPCErr(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string, error) {
	return h.guardMessage(sdk.HookMessageWillBeUpdated, c, newPost, oldPost)
}

// guardMessage calls the plugin's transformer and then its validator, and returns the post if the
// plugin has either.
func (h *v2HooksWithRPCErr) guardMessage(hookName string, c *plugin.Context, post, oldPost *model.Post) (*model.Post, string, error) {
	var replacement *model.Post
	if h.mp.implemented[hookName] {
		if err := h.rt.checkHookScope(h.mp, hookName); err != nil {
			return nil, "", err
		}
		var reason string
		var err error
		if replacement, reason, err = h.rt.callMessageHook(context.Background(), h.mp, hookName, c, post, oldPost); err != nil || reason != "" {
			return nil, reason, err
		}
		post = replacement
	}

	if h.mp.implemented[sdk.HookValidateMessage] {
		if err := h.rt.checkHookScope(h.mp, sdk.HookValidateMessage); err != nil {
			return nil, "", err
		}
		ctx, cancel := context.WithTimeout(context.Background(), h.rt.effectiveTimeout(h.mp, hookPolicyFor(sdk.HookValidateMessage).Timeout))
		defer cancel()
		req := buildMessageHookRequest(post, oldPost, c, h.rt.mintActorTokenForPost(h.mp.pluginID, post, c))
		resp, err := callV2(ctx, h.rt, h.mp, sdk.HookValidateMessage, func(cli *sdk.UDSClient) (*sdk.ValidationResponse, error) {
			return cli.ValidateMessage(ctx, &req)
		})
		if err != nil {
			return nil, "", err
		}
		if reason := validationRejectReason(resp); reason != "" {
			return nil, reason, nil
		}
		replacement = post
	}
	return replacement, "", nil
}

func validationRejectReason(resp *sdk.ValidationResponse) string {
	if resp == nil || (resp.Allow && resp.RejectReason == "") {
		return ""
	}
	return cmp.Or(resp.RejectReason, "rejected by plugin")
}
