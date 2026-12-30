// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"fmt"
	"hash/fnv"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	plugin "github.com/hashicorp/go-plugin"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/utils"
)

var ErrNotFound = errors.New("Item not found")

type apiImplCreatorFunc func(*model.Manifest) API

// registeredPlugin stores the state for a given plugin that has been activated
// or attempted to be activated this server run.
//
// If an installed plugin is missing from the env.registeredPlugins map, then the
// plugin is configured as disabled and has not been activated during this server run.
type registeredPlugin struct {
	BundleInfo *model.BundleInfo
	State      int
	Error      string

	supervisor *supervisor
	// implemented is recorded before OnActivate runs, while supervisor is still nil.
	implemented [TotalHooksID]bool
}

// updateRegisteredPlugin stores registeredPlugin values with sync.Map.CompareAndSwap, which panics
// on values that are not comparable. This fails the build if a field ever makes it so.
var _ = requireComparable[registeredPlugin]

func requireComparable[T comparable]() {}

// PrepackagedPlugin is a plugin prepackaged with the server and found on startup.
type PrepackagedPlugin struct {
	Path          string
	IconData      string
	Manifest      *model.Manifest
	SignaturePath string
}

// Environment represents the execution environment of active plugins.
//
// It is meant for use by the Mattermost server to manipulate, interact with and report on the set
// of active plugins.
type Environment struct {
	registeredPlugins                sync.Map
	pluginHealthCheckJob             *PluginHealthCheckJob
	logger                           *mlog.Logger
	metrics                          metricsInterface
	newAPIImpl                       apiImplCreatorFunc
	dbDriver                         AppDriver
	pluginDir                        string
	webappPluginDir                  string
	prepackagedPlugins               []*PrepackagedPlugin
	transitionallyPrepackagedPlugins []*PrepackagedPlugin
	prepackagedPluginsLock           sync.RWMutex

	onActivate   func(pluginID string)
	onDeactivate func(pluginID string)
}

type EnvironmentOption func(*Environment)

// WithOnActivate sets a callback invoked when a plugin's server starts, before its OnActivate hook.
func WithOnActivate(f func(pluginID string)) EnvironmentOption {
	return func(env *Environment) {
		env.onActivate = f
	}
}

// WithOnDeactivate sets a callback invoked after a plugin is deactivated by any path, and after
// a plugin's OnActivate hook fails.
func WithOnDeactivate(f func(pluginID string)) EnvironmentOption {
	return func(env *Environment) {
		env.onDeactivate = f
	}
}

func NewEnvironment(
	newAPIImpl apiImplCreatorFunc,
	dbDriver AppDriver,
	pluginDir string,
	webappPluginDir string,
	logger *mlog.Logger,
	metrics metricsInterface,
	opts ...EnvironmentOption,
) (*Environment, error) {
	env := &Environment{
		logger:          logger,
		metrics:         metrics,
		newAPIImpl:      newAPIImpl,
		dbDriver:        dbDriver,
		pluginDir:       pluginDir,
		webappPluginDir: webappPluginDir,
	}
	for _, opt := range opts {
		opt(env)
	}
	return env, nil
}

// Performs a full scan of the given path.
//
// This function will return info for all subdirectories that appear to be plugins (i.e. all
// subdirectories containing plugin manifest files, regardless of whether they could actually be
// parsed).
//
// Plugins are found non-recursively and paths beginning with a dot are always ignored.
func scanSearchPath(path string) ([]*model.BundleInfo, error) {
	files, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var ret []*model.BundleInfo
	for _, file := range files {
		if !file.IsDir() || file.Name()[0] == '.' {
			continue
		}
		info := model.BundleInfoForPath(filepath.Join(path, file.Name()))
		if info.Manifest != nil {
			ret = append(ret, info)
		}
	}
	return ret, nil
}

// Returns a list of all plugins within the environment.
func (env *Environment) Available() ([]*model.BundleInfo, error) {
	return scanSearchPath(env.pluginDir)
}

// Returns a list of prepackaged plugins available in the local prepackaged_plugins folder,
// excluding those in transition out of being prepackaged.
//
// The list content is immutable and should not be modified.
func (env *Environment) PrepackagedPlugins() []*PrepackagedPlugin {
	env.prepackagedPluginsLock.RLock()
	defer env.prepackagedPluginsLock.RUnlock()

	return env.prepackagedPlugins
}

// TransitionallyPrepackagedPlugins returns a list of plugins transitionally prepackaged in the
// local prepackaged_plugins folder.
//
// The list content is immutable and should not be modified.
func (env *Environment) TransitionallyPrepackagedPlugins() []*PrepackagedPlugin {
	env.prepackagedPluginsLock.RLock()
	defer env.prepackagedPluginsLock.RUnlock()

	return env.transitionallyPrepackagedPlugins
}

// ClearTransitionallyPrepackagedPlugins clears the list of plugins transitionally prepackaged
// in the local prepackaged_plugins folder.
func (env *Environment) ClearTransitionallyPrepackagedPlugins() {
	env.prepackagedPluginsLock.Lock()
	defer env.prepackagedPluginsLock.Unlock()

	env.transitionallyPrepackagedPlugins = nil
}

// Returns a list of all currently active plugins within the environment.
// The returned list should not be modified.
func (env *Environment) Active() []*model.BundleInfo {
	activePlugins := []*model.BundleInfo{}
	env.registeredPlugins.Range(func(_, value any) bool {
		plugin := value.(registeredPlugin)
		if plugin.isActive() {
			activePlugins = append(activePlugins, plugin.BundleInfo)
		}

		return true
	})

	return activePlugins
}

// IsActive returns true if the plugin with the given id is active.
func (env *Environment) IsActive(id string) bool {
	return env.GetPluginState(id) == model.PluginStateRunning
}

// isActive reports whether this snapshot of a registered plugin is active. Code that already holds
// the entry, as a registeredPlugins.Range callback does, uses this instead of env.IsActive, which
// would look the plugin up again.
func (rp registeredPlugin) isActive() bool {
	return rp.State == model.PluginStateRunning
}

// canRunHook reports whether hooks for hookID can be dispatched to this snapshot of a registered
// plugin: it is active, OnActivate has returned (its supervisor is set), and it implements the hook.
func (rp registeredPlugin) canRunHook(hookID int) bool {
	return rp.supervisor != nil && rp.isActive() && rp.supervisor.Implements(hookID)
}

// IsStarting returns true while the server component of the plugin with the
// given id is still in OnActivate. Its state is already running, so OnActivate
// cannot re-enter activation, but it receives no hooks or inter-plugin requests
// until OnActivate returns.
func (env *Environment) IsStarting(id string) bool {
	rp, ok := env.registeredPlugins.Load(id)
	if !ok {
		return false
	}
	p := rp.(registeredPlugin)
	return p.State == model.PluginStateRunning && p.supervisor == nil && p.BundleInfo.Manifest.HasServer()
}

// updateRegisteredPlugin applies update to the registered plugin with the given id, if any,
// and stores the result.
//
// The store is a compare-and-swap, retried until it lands, so concurrent updates to the same
// plugin cannot overwrite each other, and an update racing RemovePlugin cannot re-register the
// plugin. update may therefore run more than once and must only modify p.
func (env *Environment) updateRegisteredPlugin(id string, update func(p *registeredPlugin)) {
	for {
		old, ok := env.registeredPlugins.Load(id)
		if !ok {
			return
		}

		p := old.(registeredPlugin)
		update(&p)
		if env.registeredPlugins.CompareAndSwap(id, old, p) {
			return
		}
	}
}

func (env *Environment) SetPluginError(id string, err string) {
	env.updateRegisteredPlugin(id, func(p *registeredPlugin) { p.Error = err })
}

func (env *Environment) getPluginError(id string) string {
	if rp, ok := env.registeredPlugins.Load(id); ok {
		return rp.(registeredPlugin).Error
	}

	return ""
}

// GetPluginState returns the current state of a plugin (disabled, running, or error)
func (env *Environment) GetPluginState(id string) int {
	rp, ok := env.registeredPlugins.Load(id)
	if !ok {
		return model.PluginStateNotRunning
	}

	return rp.(registeredPlugin).State
}

// setPluginState sets the current state of a plugin (disabled, running, or error)
func (env *Environment) setPluginState(id string, state int) {
	env.updateRegisteredPlugin(id, func(p *registeredPlugin) { p.State = state })
}

// setPluginSupervisor records the supervisor for a registered plugin.
func (env *Environment) setPluginSupervisor(id string, supervisor *supervisor) {
	env.updateRegisteredPlugin(id, func(p *registeredPlugin) { p.supervisor = supervisor })
}

func (env *Environment) setPluginImplemented(id string, implemented [TotalHooksID]bool) {
	env.updateRegisteredPlugin(id, func(p *registeredPlugin) { p.implemented = implemented })
}

// PluginImplements reports whether the active plugin with the given id implements hookID.
// Unlike HooksForPlugin, it answers while the plugin's OnActivate is still running.
func (env *Environment) PluginImplements(id string, hookID int) bool {
	if hookID < 0 || hookID >= TotalHooksID {
		return false
	}
	rp, ok := env.registeredPlugins.Load(id)
	if !ok {
		return false
	}
	p := rp.(registeredPlugin)
	return p.isActive() && p.implemented[hookID]
}

// PublicFilesPath returns a path and true if the plugin with the given id is active.
// It returns an empty string and false if the path is not set or invalid
func (env *Environment) PublicFilesPath(id string) (string, error) {
	if !env.IsActive(id) {
		return "", fmt.Errorf("plugin not found: %v", id)
	}
	return filepath.Join(env.pluginDir, id, "public"), nil
}

// Statuses returns a list of plugin statuses representing the state of every plugin
func (env *Environment) Statuses() (model.PluginStatuses, error) {
	plugins, err := env.Available()
	if err != nil {
		return nil, errors.Wrap(err, "unable to get plugin statuses")
	}

	pluginStatuses := make(model.PluginStatuses, 0, len(plugins))
	for _, plugin := range plugins {
		// For now we don't handle bad manifests, we should
		if plugin.Manifest == nil {
			continue
		}

		pluginState := env.GetPluginState(plugin.Manifest.Id)
		if env.IsStarting(plugin.Manifest.Id) {
			pluginState = model.PluginStateStarting
		}

		status := &model.PluginStatus{
			PluginId:    plugin.Manifest.Id,
			PluginPath:  filepath.Dir(plugin.ManifestPath),
			State:       pluginState,
			Error:       env.getPluginError(plugin.Manifest.Id),
			Name:        plugin.Manifest.Name,
			Description: plugin.Manifest.Description,
			Version:     plugin.Manifest.Version,
		}

		pluginStatuses = append(pluginStatuses, status)
	}

	return pluginStatuses, nil
}

// GetManifest returns a manifest for a given pluginId.
// Returns ErrNotFound if plugin is not found.
func (env *Environment) GetManifest(pluginId string) (*model.Manifest, error) {
	plugins, err := env.Available()
	if err != nil {
		return nil, errors.Wrap(err, "unable to get plugin statuses")
	}

	for _, plugin := range plugins {
		if plugin.Manifest != nil && plugin.Manifest.Id == pluginId {
			return plugin.Manifest, nil
		}
	}

	return nil, ErrNotFound
}

func checkMinServerVersion(pluginInfo *model.BundleInfo) error {
	if pluginInfo.Manifest.MinServerVersion == "" {
		return nil
	}

	fulfilled, err := pluginInfo.Manifest.MeetMinServerVersion(model.CurrentVersion)
	if err != nil {
		return fmt.Errorf("%v: %v", err.Error(), pluginInfo.Manifest.Id)
	}
	if !fulfilled {
		return fmt.Errorf("plugin requires Mattermost %v: %v", pluginInfo.Manifest.MinServerVersion, pluginInfo.Manifest.Id)
	}

	return nil
}

func (env *Environment) startPluginServer(pluginInfo *model.BundleInfo, opts ...func(*supervisor, *plugin.ClientConfig) error) error {
	sup, err := newSupervisor(pluginInfo, env.newAPIImpl(pluginInfo.Manifest), env.dbDriver, env.logger, env.metrics, opts...)
	if err != nil {
		return errors.Wrapf(err, "unable to start plugin: %v", pluginInfo.Manifest.Id)
	}

	// We pre-emptively set the state to running to prevent re-entrancy issues.
	// The plugin's OnActivate hook can in-turn call UpdateConfiguration
	// which again calls this method. This method is guarded against multiple calls,
	// but fails if it is called recursively.
	//
	// Therefore, setting the state to running prevents this from happening,
	// and in case there is an error, the defer clause will set the proper state anyways.
	env.setPluginState(pluginInfo.Manifest.Id, model.PluginStateRunning)
	env.setPluginImplemented(pluginInfo.Manifest.Id, sup.implemented)

	if env.onActivate != nil {
		env.onActivate(pluginInfo.Manifest.Id)
	}

	if err := sup.Hooks().OnActivate(); err != nil {
		sup.Shutdown()
		// The plugin must no longer count as active when the callback runs, as in deactivateAndTeardown.
		env.setPluginState(pluginInfo.Manifest.Id, model.PluginStateFailedToStart)
		if env.onDeactivate != nil {
			env.onDeactivate(pluginInfo.Manifest.Id)
		}
		return err
	}
	env.setPluginSupervisor(pluginInfo.Manifest.Id, sup)

	return nil
}

func (env *Environment) Activate(id string) (manifest *model.Manifest, activated bool, reterr error) {
	if model.IsReservedPluginID(id) {
		return nil, false, fmt.Errorf("plugin ID %q is reserved for the core server", id)
	}

	defer func() {
		if reterr != nil {
			env.SetPluginError(id, reterr.Error())
		} else {
			env.SetPluginError(id, "")
		}
	}()

	// Check if we are already active
	if env.IsActive(id) {
		return nil, false, nil
	}

	plugins, err := env.Available()
	if err != nil {
		return nil, false, err
	}
	var pluginInfo *model.BundleInfo
	for _, p := range plugins {
		if p.Manifest != nil && p.Manifest.Id == id {
			if pluginInfo != nil {
				return nil, false, fmt.Errorf("multiple plugins found: %v", id)
			}
			pluginInfo = p
		}
	}
	if pluginInfo == nil {
		return nil, false, fmt.Errorf("plugin not found: %v", id)
	}

	rp := newRegisteredPlugin(pluginInfo)
	env.registeredPlugins.Store(id, rp)

	defer func() {
		if reterr == nil {
			env.setPluginState(id, model.PluginStateRunning)
		} else {
			env.setPluginState(id, model.PluginStateFailedToStart)
		}
	}()

	err = checkMinServerVersion(pluginInfo)
	if err != nil {
		return nil, false, err
	}

	componentActivated := false

	if pluginInfo.Manifest.HasWebapp() {
		var updatedManifest *model.Manifest
		updatedManifest, err = env.UnpackWebappBundle(id)
		if err != nil {
			return nil, false, errors.Wrapf(err, "unable to generate webapp bundle: %v", id)
		}
		pluginInfo.Manifest.Webapp.BundleHash = updatedManifest.Webapp.BundleHash

		componentActivated = true
	}

	if pluginInfo.Manifest.HasServer() {
		err = env.startPluginServer(pluginInfo, WithExecutableFromManifest(pluginInfo))
		if err != nil {
			return nil, false, err
		}
		componentActivated = true
	}

	if !componentActivated {
		return nil, false, fmt.Errorf("unable to start plugin: must at least have a web app or server component")
	}

	env.logger.Debug("Plugin activated", mlog.String("plugin_id", pluginInfo.Manifest.Id), mlog.String("version", pluginInfo.Manifest.Version))

	return pluginInfo.Manifest, true, nil
}

// Reattach allows the server to bind to an existing plugin instance launched elsewhere.
func (env *Environment) Reattach(manifest *model.Manifest, pluginReattachConfig *model.PluginReattachConfig) (reterr error) {
	id := manifest.Id
	if model.IsReservedPluginID(id) {
		return fmt.Errorf("plugin ID %q is reserved for the core server", id)
	}

	defer func() {
		if reterr != nil {
			env.SetPluginError(id, reterr.Error())
		} else {
			env.SetPluginError(id, "")
		}
	}()

	// Check if we are already active
	if env.IsActive(id) {
		return nil
	}

	pluginInfo := &model.BundleInfo{
		Path:          "",
		Manifest:      manifest,
		ManifestPath:  "",
		ManifestError: nil,
	}

	rp := newRegisteredPlugin(pluginInfo)
	env.registeredPlugins.Store(id, rp)

	defer func() {
		if reterr == nil {
			env.setPluginState(id, model.PluginStateRunning)
		} else {
			env.setPluginState(id, model.PluginStateFailedToStart)
		}
	}()

	err := checkMinServerVersion(pluginInfo)
	if err != nil {
		return err
	}

	if !pluginInfo.Manifest.HasServer() {
		return errors.New("cannot reattach plugin without server component")
	}

	if pluginInfo.Manifest.HasWebapp() {
		env.logger.Warn("Ignoring webapp for reattached plugin", mlog.String("plugin_id", id))
	}

	err = env.startPluginServer(pluginInfo, WithReattachConfig(pluginReattachConfig))
	if err != nil {
		return err
	}

	env.logger.Debug("Plugin reattached", mlog.String("plugin_id", pluginInfo.Manifest.Id), mlog.String("version", pluginInfo.Manifest.Version))

	return nil
}

func (env *Environment) RemovePlugin(id string) {
	env.registeredPlugins.Delete(id)
}

// deactivateAndTeardown runs OnDeactivate (with a 10-second timeout), then marks the plugin
// as not running and closes its RPC connection. The plugin remains reachable via
// RunMultiPluginHook* throughout OnDeactivate so it can dispatch hooks back to itself.
//
// If the plugin is not currently active, there's nothing to tear down: its state is reconciled
// to not running and no OnDeactivate is dispatched, avoiding a spurious RPC call to an
// already-closed connection.
//
// Deactivation always reconciles the plugin to PluginStateNotRunning, intentionally clearing any
// error state (e.g. PluginStateFailedToStayRunning): once deactivated, the plugin is no longer
// meant to be running, so the error no longer applies. Callers that want to record a more specific
// state deactivate first and set it afterward, as the health check job does when a plugin exceeds
// its restart limit.
func (env *Environment) deactivateAndTeardown(rp registeredPlugin) bool {
	id := rp.BundleInfo.Manifest.Id

	if env.onDeactivate != nil {
		defer env.onDeactivate(id)
	}

	if !env.IsActive(id) {
		env.setPluginState(id, model.PluginStateNotRunning)
		return false
	}

	// A webapp-only plugin has no server process to tear down.
	if rp.supervisor == nil {
		env.setPluginState(id, model.PluginStateNotRunning)
		return true
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := rp.supervisor.Hooks().OnDeactivate(); err != nil {
			env.logger.Error("Plugin OnDeactivate() error", mlog.String("plugin_id", id), mlog.Err(err))
		}
	}()

	select {
	case <-time.After(10 * time.Second):
		env.logger.Warn("Plugin OnDeactivate() failed to complete in 10 seconds", mlog.String("plugin_id", id))
	case <-done:
	}

	env.setPluginState(id, model.PluginStateNotRunning)
	rp.supervisor.Shutdown()

	return true
}

// Deactivate the plugin with the given id.
func (env *Environment) Deactivate(id string) bool {
	p, ok := env.registeredPlugins.Load(id)
	if !ok {
		return false
	}

	return env.deactivateAndTeardown(p.(registeredPlugin))
}

// RestartPlugin deactivates, then activates the plugin with the given id.
func (env *Environment) RestartPlugin(id string) error {
	env.Deactivate(id)
	_, _, err := env.Activate(id)
	return err
}

// Shutdown deactivates all plugins and gracefully shuts down the environment.
func (env *Environment) Shutdown() {
	env.TogglePluginHealthCheckJob(false)

	var wg sync.WaitGroup
	env.registeredPlugins.Range(func(_, value any) bool {
		rp := value.(registeredPlugin)

		wg.Go(func() { env.deactivateAndTeardown(rp) })

		return true
	})

	wg.Wait()

	env.registeredPlugins.Clear()
}

// UnpackWebappBundle unpacks webapp bundle for a given plugin id on disk.
func (env *Environment) UnpackWebappBundle(id string) (*model.Manifest, error) {
	plugins, err := env.Available()
	if err != nil {
		return nil, errors.New("Unable to get available plugins")
	}
	var manifest *model.Manifest
	for _, p := range plugins {
		if p.Manifest != nil && p.Manifest.Id == id {
			if manifest != nil {
				return nil, fmt.Errorf("multiple plugins found: %v", id)
			}
			manifest = p.Manifest
		}
	}
	if manifest == nil {
		return nil, fmt.Errorf("plugin not found: %v", id)
	}

	bundlePath := filepath.Clean(manifest.Webapp.BundlePath)
	if bundlePath == "" || bundlePath[0] == '.' {
		return nil, fmt.Errorf("invalid webapp bundle path")
	}
	bundlePath = filepath.Join(env.pluginDir, id, bundlePath)
	destinationPath := filepath.Join(env.webappPluginDir, id)

	if err = os.RemoveAll(destinationPath); err != nil {
		return nil, errors.Wrapf(err, "unable to remove old webapp bundle directory: %v", destinationPath)
	}

	if err = utils.CopyDir(filepath.Dir(bundlePath), destinationPath); err != nil {
		return nil, errors.Wrapf(err, "unable to copy webapp bundle directory: %v", id)
	}

	sourceBundleFilepath := filepath.Join(destinationPath, filepath.Base(bundlePath))

	sourceBundleFileContents, err := os.ReadFile(sourceBundleFilepath)
	if err != nil {
		return nil, errors.Wrapf(err, "unable to read webapp bundle: %v", id)
	}

	hash := fnv.New64a()
	if _, err = hash.Write(sourceBundleFileContents); err != nil {
		return nil, errors.Wrapf(err, "unable to generate hash for webapp bundle: %v", id)
	}
	manifest.Webapp.BundleHash = hash.Sum([]byte{})

	if err = os.Rename(
		sourceBundleFilepath,
		filepath.Join(destinationPath, fmt.Sprintf("%s_%x_bundle.js", id, manifest.Webapp.BundleHash)),
	); err != nil {
		return nil, errors.Wrapf(err, "unable to rename webapp bundle: %v", id)
	}

	return manifest, nil
}

// HooksForPlugin returns the hooks API for the plugin with the given id.
//
// Consider using RunMultiPluginHook instead.
func (env *Environment) HooksForPlugin(id string) (Hooks, error) {
	if p, ok := env.registeredPlugins.Load(id); ok {
		rp := p.(registeredPlugin)
		if rp.supervisor != nil && rp.isActive() {
			return rp.supervisor.Hooks(), nil
		}
	}

	return nil, fmt.Errorf("plugin not found: %v", id)
}

// HooksForPluginWithRPCErr returns the full *WithRPCErr hook surface for the named plugin.
// Returns an error if the plugin is not found or not active.
func (env *Environment) HooksForPluginWithRPCErr(id string) (HooksWithRPCErr, error) {
	if p, ok := env.registeredPlugins.Load(id); ok {
		rp := p.(registeredPlugin)
		if rp.supervisor != nil && rp.isActive() {
			return rp.supervisor.HooksWithRPCErr(), nil
		}
	}

	return nil, fmt.Errorf("plugin not found: %v", id)
}

// HasPluginImplementing reports whether any active plugin implements hookId. Use this to avoid
// expensive setup when no plugin will actually be called by RunMultiPluginHook.
func (env *Environment) HasPluginImplementing(hookId int) bool {
	for range env.hookRunners(hookId) {
		return true
	}

	return false
}

// hookRunners yields every registered plugin that hooks for hookID can be dispatched to, in
// unspecified order. It reads each plugin's state from the entry it visits rather than looking the
// plugin up again.
func (env *Environment) hookRunners(hookID int) iter.Seq[registeredPlugin] {
	return func(yield func(registeredPlugin) bool) {
		env.registeredPlugins.Range(func(_, value any) bool {
			rp := value.(registeredPlugin)
			if !rp.canRunHook(hookID) {
				return true
			}

			return yield(rp)
		})
	}
}

// observeHookIteration records how long one plugin took to run a multi-plugin hook.
func (env *Environment) observeHookIteration(pluginID string, start time.Time) {
	if env.metrics != nil {
		env.metrics.ObservePluginMultiHookIterationDuration(pluginID, time.Since(start).Seconds())
	}
}

// observeMultiHook records how long a whole multi-plugin hook dispatch took.
func (env *Environment) observeMultiHook(start time.Time) {
	if env.metrics != nil {
		env.metrics.ObservePluginMultiHookDuration(time.Since(start).Seconds())
	}
}

// RunMultiPluginHook invokes hookRunnerFunc for each active plugin that implements the given hookId.
//
// If hookRunnerFunc returns false, iteration will not continue. The iteration order among active
// plugins is not specified.
func (env *Environment) RunMultiPluginHook(hookRunnerFunc func(hooks Hooks, manifest *model.Manifest) bool, hookId int) {
	startTime := time.Now()

	for rp := range env.hookRunners(hookId) {
		hookStartTime := time.Now()
		cont := hookRunnerFunc(rp.supervisor.Hooks(), rp.BundleInfo.Manifest)
		env.observeHookIteration(rp.BundleInfo.Manifest.Id, hookStartTime)

		if !cont {
			break
		}
	}

	env.observeMultiHook(startTime)
}

// RunMultiPluginHookExcluding is like RunMultiPluginHook but skips plugins whose IDs appear in
// excludePluginIDs, otherwise the semantics are the same as RunMultiPluginHook. The exclusion check
// is a linear scan.
func (env *Environment) RunMultiPluginHookExcluding(
	excludePluginIDs []string,
	hookRunnerFunc func(hooks Hooks, manifest *model.Manifest) bool,
	hookId int,
) {
	startTime := time.Now()

	for rp := range env.hookRunners(hookId) {
		id := rp.BundleInfo.Manifest.Id
		if slices.Contains(excludePluginIDs, id) {
			continue
		}

		hookStartTime := time.Now()
		cont := hookRunnerFunc(rp.supervisor.Hooks(), rp.BundleInfo.Manifest)
		env.observeHookIteration(id, hookStartTime)

		if !cont {
			break
		}
	}

	env.observeMultiHook(startTime)
}

// RunMultiPluginHookWithRPCErr is like RunMultiPluginHook but surfaces RPC transport errors. The
// closure receives a HooksWithRPCErr so it can call any *WithRPCErr variant. Iteration stops on the
// first non-nil error returned by the closure.
func (env *Environment) RunMultiPluginHookWithRPCErr(hookRunnerFunc func(hooks HooksWithRPCErr, manifest *model.Manifest) (bool, error), hookId int) error {
	startTime := time.Now()
	var retErr error

	for rp := range env.hookRunners(hookId) {
		hookStartTime := time.Now()
		cont, err := hookRunnerFunc(rp.supervisor.HooksWithRPCErr(), rp.BundleInfo.Manifest)
		env.observeHookIteration(rp.BundleInfo.Manifest.Id, hookStartTime)

		if err != nil {
			retErr = err
			break
		}
		if !cont {
			break
		}
	}

	env.observeMultiHook(startTime)
	return retErr
}

// PerformHealthCheck uses the active plugin's supervisor to verify if the plugin has crashed.
func (env *Environment) PerformHealthCheck(id string) error {
	p, ok := env.registeredPlugins.Load(id)
	if !ok {
		return nil
	}
	rp := p.(registeredPlugin)

	sup := rp.supervisor
	if sup == nil {
		return nil
	}
	return sup.PerformHealthCheck()
}

// SetPrepackagedPlugins saves prepackaged plugins in the environment.
func (env *Environment) SetPrepackagedPlugins(plugins, transitionalPlugins []*PrepackagedPlugin) {
	env.prepackagedPluginsLock.Lock()
	env.prepackagedPlugins = plugins
	env.transitionallyPrepackagedPlugins = transitionalPlugins
	env.prepackagedPluginsLock.Unlock()
}

func newRegisteredPlugin(bundle *model.BundleInfo) registeredPlugin {
	return registeredPlugin{State: model.PluginStateNotRunning, BundleInfo: bundle}
}

// TogglePluginHealthCheckJob starts a new job if one is not running and is set to enabled, or kills an existing one if set to disabled.
func (env *Environment) TogglePluginHealthCheckJob(enable bool) {
	// Config is set to enable. No job exists, start a new job.
	if enable && env.pluginHealthCheckJob == nil {
		env.logger.Debug("Enabling plugin health check job", mlog.Duration("interval_s", HealthCheckInterval))

		job := newPluginHealthCheckJob(env)
		env.pluginHealthCheckJob = job
		go job.run()
	}

	// Config is set to disable. Job exists, kill existing job.
	if !enable && env.pluginHealthCheckJob != nil {
		env.logger.Debug("Disabling plugin health check job")

		env.pluginHealthCheckJob.Cancel()
		env.pluginHealthCheckJob = nil
	}
}

// GetPluginHealthCheckJob returns the configured PluginHealthCheckJob, if any.
func (env *Environment) GetPluginHealthCheckJob() *PluginHealthCheckJob {
	return env.pluginHealthCheckJob
}
