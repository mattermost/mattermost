// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/eventbus"
	"github.com/mattermost/mattermost/server/v8/channels/app/imaging"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/services/imageproxy"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

type configService interface {
	Config() *model.Config
	AddConfigListener(listener func(*model.Config, *model.Config)) string
	RemoveConfigListener(id string)
	UpdateConfig(f func(*model.Config))
	SaveConfigWithOptions(newCfg *model.Config, sendConfigChangeClusterMessage bool, opts platform.SaveConfigOptions) (*model.Config, *model.Config, error)
}

// Channels contains all channels related state.
type Channels struct {
	srv             *Server
	cfgSvc          configService
	filestore       filestore.FileBackend
	exportFilestore filestore.FileBackend

	postActionCookieSecret   []byte
	samlRelayStateSigningKey []byte

	pluginCommandsLock            sync.RWMutex
	pluginCommands                []*PluginCommand
	pluginsLock                   sync.RWMutex
	pluginsEnvironment            *plugin.Environment
	pluginRuntime                 *PluginRuntimeManager
	stopRemotePluginSync          func()
	pluginConfigListenerID        string
	pluginLicenseListenerID       string
	pluginClusterLeaderListenerID string

	eventBus         *eventbus.Bus
	eventBusCauseKey atomic.Pointer[[]byte]

	// guardCache caches ChannelGuards rows by ChannelId -> []*store.ChannelGuard.
	guardCache atomic.Pointer[sync.Map]

	// guardCacheRetryInFlight collapses concurrent reload-failure retries to a single goroutine.
	// See scheduleGuardCacheReloadRetry.
	guardCacheRetryInFlight atomic.Bool

	imageProxy *imageproxy.ImageProxy

	agentsBridge AgentsBridge

	// cached counts that are used during notice condition validation
	cachedPostCount   int64
	cachedUserCount   int64
	cachedDBMSVersion string
	// previously fetched notices
	cachedNotices model.ProductNotices

	managedCategoryGroupID string
	managedCategoryFieldID string

	importMarkerGroupID string
	importMarkerFieldID string

	AccountMigration einterfaces.AccountMigrationInterface
	Compliance       einterfaces.ComplianceInterface
	DataRetention    einterfaces.DataRetentionInterface
	MessageExport    einterfaces.MessageExportInterface
	Saml             einterfaces.SamlInterface
	Notification     einterfaces.NotificationInterface
	Ldap             einterfaces.LdapInterface
	AccessControl    einterfaces.AccessControlServiceInterface
	Intune           einterfaces.IntuneInterface

	attributeViewRefreshMut   sync.Mutex
	attributeViewRefreshLast  time.Time
	attributeViewNeedsRefresh atomic.Bool

	// These are used to prevent concurrent upload requests
	// for a given upload session which could cause inconsistencies
	// and data corruption.
	uploadLockMapMut sync.Mutex
	uploadLockMap    map[string]bool

	imgDecoder *imaging.Decoder
	imgEncoder *imaging.Encoder

	dndTask            clusterTask
	postReminderTask   clusterTask
	scheduledPostTask  clusterTask
	inviteReminderTask clusterTask

	healthCheckWorkers *jobs.Workers
	cancelHealthCheck  context.CancelFunc

	interruptQuitChan chan struct{}
}

func NewChannels(s *Server) (*Channels, error) {
	ch := &Channels{
		srv:               s,
		imageProxy:        imageproxy.MakeImageProxy(s.platform, s.httpService, s.Log()),
		uploadLockMap:     map[string]bool{},
		filestore:         s.FileBackend(),
		exportFilestore:   s.ExportFileBackend(),
		cfgSvc:            s.Platform(),
		interruptQuitChan: make(chan struct{}),
	}
	ch.guardCache.Store(&sync.Map{})

	var err error
	if ch.eventBus, err = newEventBus(ch); err != nil {
		return nil, errors.Wrap(err, "failed to create the plugin event bus")
	}

	if s.agentsBridgeOverride != nil {
		ch.agentsBridge = s.agentsBridgeOverride
	} else {
		ch.agentsBridge = newLiveAgentsBridge(ch)
	}

	// We are passing a partially filled Channels struct so that the enterprise
	// methods can have access to app methods.
	// Otherwise, passing server would mean it has to call s.Channels(),
	// which would be nil at this point.
	if complianceInterface != nil {
		ch.Compliance = complianceInterface(New(ServerConnector(ch)))
	}
	if messageExportInterface != nil {
		ch.MessageExport = messageExportInterface(New(ServerConnector(ch)))
	}
	if dataRetentionInterface != nil {
		ch.DataRetention = dataRetentionInterface(New(ServerConnector(ch)))
	}
	if accountMigrationInterface != nil {
		ch.AccountMigration = accountMigrationInterface(New(ServerConnector(ch)))
	}
	if ldapInterface != nil {
		ch.Ldap = ldapInterface(New(ServerConnector(ch)))
	}
	if notificationInterface != nil {
		ch.Notification = notificationInterface(New(ServerConnector(ch)))
	}
	if samlInterface != nil {
		ch.Saml = samlInterface(New(ServerConnector(ch)))
		ch.configureSaml(request.EmptyContext(s.Log()))

		ch.AddConfigListener(func(_, _ *model.Config) {
			ch.configureSaml(request.EmptyContext(s.Log()))
		})
	}

	if intuneInterface != nil {
		ch.Intune = intuneInterface(New(ServerConnector(ch)))
	}

	if pushProxyInterface != nil {
		app := New(ServerConnector(ch))
		s.PushProxy = pushProxyInterface(app)

		// Add config listener to regenerate token when push proxy URL changes
		app.AddConfigListener(func(oldCfg, newCfg *model.Config) {
			// Only cluster leader should regenerate to avoid duplicate requests
			if !app.IsLeader() {
				return
			}

			oldURL := model.SafeDereference(oldCfg.EmailSettings.PushNotificationServer)
			newURL := model.SafeDereference(newCfg.EmailSettings.PushNotificationServer)

			// If push proxy URL changed
			if oldURL != newURL {
				if newURL != "" {
					// URL changed to a new value, regenerate token
					s.Log().Info("Push notification server URL changed, regenerating auth token",
						mlog.String("old_url", oldURL),
						mlog.String("new_url", newURL))

					if err := s.PushProxy.GenerateAuthToken(); err != nil {
						s.Log().Error("Failed to regenerate auth token after config change", mlog.Err(err))
					}
				} else if oldURL != "" {
					// URL was cleared, delete the old token
					s.Log().Info("Push notification server URL cleared, removing auth token")
					if err := s.PushProxy.DeleteAuthToken(); err != nil {
						s.Log().Error("Failed to delete auth token after URL cleared", mlog.Err(err))
					}
				}
			}
		})
	}

	if accessControlServiceInterface != nil {
		app := New(ServerConnector(ch))
		ch.AccessControl = accessControlServiceInterface(app)

		appErr := ch.AccessControl.Init(request.EmptyContext(s.Log()))
		if appErr != nil && appErr.StatusCode != http.StatusNotImplemented {
			s.Log().Error("An error occurred while initializing Access Control", mlog.Err(appErr))
		}

		app.AddLicenseListener(func(newCfg, old *model.License) {
			if ch.AccessControl != nil {
				if appErr := ch.AccessControl.Init(request.EmptyContext(s.Log())); appErr != nil && appErr.StatusCode != http.StatusNotImplemented {
					s.Log().Error("An error occurred while initializing Access Control", mlog.Err(appErr))
				}
			}
		})
	}

	var imgErr error
	decoderConcurrency := int(*ch.cfgSvc.Config().FileSettings.MaxImageDecoderConcurrency)
	if decoderConcurrency == -1 {
		decoderConcurrency = runtime.NumCPU()
	}
	ch.imgDecoder, imgErr = imaging.NewDecoder(imaging.DecoderOptions{
		ConcurrencyLevel:     decoderConcurrency,
		MaxDecodedResolution: *ch.cfgSvc.Config().FileSettings.MaxImageResolution,
	})
	if imgErr != nil {
		return nil, errors.Wrap(imgErr, "failed to create image decoder")
	}
	ch.imgEncoder, imgErr = imaging.NewEncoder(imaging.EncoderOptions{
		ConcurrencyLevel: runtime.NumCPU(),
	})
	if imgErr != nil {
		return nil, errors.Wrap(imgErr, "failed to create image encoder")
	}

	// Setup routes.
	pluginsRoute := ch.srv.Router.PathPrefix("/plugins/{plugin_id:[A-Za-z0-9\\_\\-\\.]+}").Subrouter()
	pluginsRoute.HandleFunc("", ch.ServePluginRequest)
	pluginsRoute.HandleFunc("/public/{public_file:.*}", ch.ServePluginPublicRequest)
	pluginsRoute.HandleFunc("/{anything:.*}", ch.ServePluginRequest)

	if err := ch.reloadGuardCache(request.EmptyContext(s.Log()), s.Store()); err != nil {
		s.Log().Warn(
			"Failed to load channel guard cache at startup; retry scheduled",
			mlog.Bool("clustered", s.platform.Cluster() != nil),
			mlog.Err(err),
		)
		ch.scheduleGuardCacheReloadRetry()
	}

	return ch, nil
}

func (ch *Channels) SetAgentsBridge(bridge AgentsBridge) {
	ch.agentsBridge = bridge
}

func (ch *Channels) Start() error {
	// Plugins may emit events from OnActivate, which needs the key to sign their delivery causes.
	if err := ch.ensurePluginEventBusCauseKey(); err != nil {
		return errors.Wrapf(err, "unable to ensure plugin event bus cause key")
	}

	// Start plugins
	ctx := request.EmptyContext(ch.srv.Log())
	ch.initPlugins(ctx, *ch.cfgSvc.Config().PluginSettings.Directory, *ch.cfgSvc.Config().PluginSettings.ClientDirectory)

	interruptChan := make(chan os.Signal, 1)
	signal.Notify(interruptChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		select {
		case <-interruptChan:
			if err := ch.Stop(); err != nil {
				ch.srv.Log().Warn("Error stopping channels", mlog.Err(err))
			}
			os.Exit(1)
		case <-ch.interruptQuitChan:
			return
		}
	}()

	ch.AddConfigListener(func(prevCfg, cfg *model.Config) {
		// We compute the difference between configs
		// to ensure we don't re-init plugins unnecessarily.
		diffs, err := config.Diff(prevCfg, cfg)
		if err != nil {
			ch.srv.Log().Warn("Error in comparing configs", mlog.Err(err))
			return
		}

		hasDiff := false
		// TODO: This could be a method on ConfigDiffs itself
		for _, diff := range diffs {
			if strings.HasPrefix(diff.Path, "PluginSettings.") {
				hasDiff = true
				break
			}
		}

		// Do only if some plugin related settings has changed.
		if hasDiff {
			if *cfg.PluginSettings.Enable {
				ch.initPlugins(ctx, *cfg.PluginSettings.Directory, *ch.cfgSvc.Config().PluginSettings.ClientDirectory)
			} else {
				ch.ShutDownPlugins()
				ch.revokeAllScopedSessions()
			}
		}
	})

	ch.AddConfigListener(ch.clearABACRenderCachesOnFlip)
	ch.AddConfigListener(ch.clearLatestVersionCacheOnFlip)

	// TODO: This should be moved to the platform service.
	if err := ch.srv.platform.EnsureAsymmetricSigningKey(); err != nil {
		return errors.Wrapf(err, "unable to ensure asymmetric signing key")
	}

	if err := ch.ensurePostActionCookieSecret(); err != nil {
		return errors.Wrapf(err, "unable to ensure PostAction cookie secret")
	}

	if err := ch.ensureSamlRelayStateSigningKey(); err != nil {
		return errors.Wrapf(err, "unable to ensure SAML RelayState signing key")
	}

	return nil
}

func (ch *Channels) Stop() error {
	ch.ShutDownPlugins()
	if ch.eventBus != nil {
		ch.eventBus.Close()
	}

	ch.dndTask.stop()
	ch.postReminderTask.stop()
	ch.scheduledPostTask.stop()
	ch.inviteReminderTask.stop()
	ch.stopHealthCheckWorkers()

	close(ch.interruptQuitChan)

	return nil
}

func (ch *Channels) AddConfigListener(listener func(*model.Config, *model.Config)) string {
	return ch.cfgSvc.AddConfigListener(listener)
}

func (ch *Channels) RemoveConfigListener(id string) {
	ch.cfgSvc.RemoveConfigListener(id)
}

func (ch *Channels) RunMultiHook(hookRunnerFunc func(hooks plugin.Hooks, manifest *model.Manifest) bool, hookId int) {
	ch.RunMultiHookExcluding(nil, hookRunnerFunc, hookId)
}

// HasPluginImplementing reports whether an active v1 or v2 plugin implements hookId.
func (ch *Channels) HasPluginImplementing(hookId int) bool {
	env := ch.GetPluginsEnvironment()
	if env == nil {
		return false
	}
	if env.HasPluginImplementing(hookId) {
		return true
	}
	rt := ch.GetPluginRuntime()
	return rt != nil && len(rt.V2().activeImplementing(plugin.HookName(hookId))) > 0
}

// v2FanOut returns the v2 runtime and the hook's name, or nil if hookId needs no fan-out to v2.
func (ch *Channels) v2FanOut(hookId int) (*V2PluginRuntime, string) {
	name := plugin.HookName(hookId)
	rt := ch.GetPluginRuntime()
	if rt == nil || hooksWithOwnDispatch[name] {
		return nil, ""
	}
	return rt.V2(), name
}

// RunMultiHookExcluding is like RunMultiHook but skips plugins whose IDs appear in excludePluginIDs.
// Fail-open semantics are preserved.
func (ch *Channels) RunMultiHookExcluding(excludePluginIDs []string, hookRunnerFunc func(plugin.Hooks, *model.Manifest) bool, hookId int) {
	env := ch.GetPluginsEnvironment()
	if env == nil {
		return
	}
	proceed := true
	run := func(hooks plugin.Hooks, manifest *model.Manifest) bool {
		proceed = hookRunnerFunc(hooks, manifest)
		return proceed
	}
	env.RunMultiPluginHookExcluding(excludePluginIDs, run, hookId)
	if !proceed {
		return
	}
	if v2, name := ch.v2FanOut(hookId); v2 != nil {
		v2.DispatchHookToActive(name, excludePluginIDs, run)
	}
}

// RunMultiHookWithRPCErr dispatches a hook closure across active plugins, surfacing RPC transport
// errors. Returns nil in two cases that callers must distinguish themselves: (a) the plugin
// environment is unavailable (plugins disabled, or not yet initialized), so the closure was never
// invoked; (b) iteration completed and every closure invocation returned nil. Callers that need
// fail-closed semantics on case (a) must check `ch.GetPluginsEnvironment() != nil` at the call site
// before invoking — the right policy when plugins are disabled by config is caller-specific.
func (ch *Channels) RunMultiHookWithRPCErr(hookRunnerFunc func(hooks plugin.HooksWithRPCErr, manifest *model.Manifest) (bool, error), hookId int) error {
	env := ch.GetPluginsEnvironment()
	if env == nil {
		return nil
	}
	proceed := true
	run := func(hooks plugin.HooksWithRPCErr, manifest *model.Manifest) (bool, error) {
		var err error
		proceed, err = hookRunnerFunc(hooks, manifest)
		return proceed, err
	}
	if err := env.RunMultiPluginHookWithRPCErr(run, hookId); err != nil || !proceed {
		return err
	}
	v2, name := ch.v2FanOut(hookId)
	if v2 == nil {
		return nil
	}
	for _, mp := range v2.activeImplementing(name) {
		if cont, err := run(v2.hooksWithRPCErr(mp), mp.manifest); err != nil || !cont {
			return err
		}
	}
	return nil
}

func (ch *Channels) HooksForPlugin(id string) (plugin.Hooks, error) {
	rt := ch.GetPluginRuntime()
	if ch.GetPluginsEnvironment() == nil || rt == nil {
		return nil, errors.New("plugins are not initialized")
	}
	return rt.HooksForPlugin(id)
}

// HooksForPluginWithRPCErr returns the full *WithRPCErr hook surface for the named plugin.
// Returns an error if the plugin environment is unavailable, the plugin is not found, or not active.
func (ch *Channels) HooksForPluginWithRPCErr(id string) (plugin.HooksWithRPCErr, error) {
	rt := ch.GetPluginRuntime()
	if ch.GetPluginsEnvironment() == nil || rt == nil {
		return nil, errors.New("plugin environment not available")
	}
	return rt.HooksForPluginWithRPCErr(id)
}
