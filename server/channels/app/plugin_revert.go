// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"os"

	"github.com/Masterminds/semver/v3"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// ### Reverting to a prepackaged plugin
//
// A plugin installed by upload, from a URL or from the Marketplace is written to the file store,
// and from then on it takes precedence over a prepackaged bundle of the same plugin that is not
// newer. Removing it with RemovePlugin also disables the plugin, so there was no way to return
// to the version shipped with the server.
//
// RevertToPrepackagedPlugin removes the file store copy and installs the prepackaged bundle in
// its place on every server in the cluster, keeping the plugin's enabled state. Transitionally
// prepackaged plugins are never offered: they are not in the prepackaged list, and their file
// store copy is what keeps them installed once they stop being shipped.

// getRevertPrepackagedPlugin returns the prepackaged bundle a plugin would be reverted to: the
// newest prepackaged bundle with that id, or nil if there is none.
func (ch *Channels) getRevertPrepackagedPlugin(pluginID string) *plugin.PrepackagedPlugin {
	pluginsEnvironment := ch.GetPluginsEnvironment()
	if pluginsEnvironment == nil {
		return nil
	}

	var best *plugin.PrepackagedPlugin
	var bestVersion *semver.Version
	for _, p := range pluginsEnvironment.PrepackagedPlugins() {
		if p.Manifest == nil || p.Manifest.Id != pluginID {
			continue
		}
		v, err := semver.StrictNewVersion(p.Manifest.Version)
		if err != nil {
			continue
		}
		if bestVersion == nil || v.GreaterThan(bestVersion) {
			best, bestVersion = p, v
		}
	}

	return best
}

// installPrepackagedPluginLocally verifies a prepackaged bundle and installs it on this server,
// replacing any installed version of the plugin, even a newer one. The plugin is activated if it
// is enabled.
func (ch *Channels) installPrepackagedPluginLocally(logger *mlog.Logger, p *plugin.PrepackagedPlugin) (*model.Manifest, *model.AppError) {
	bundle, err := os.Open(p.Path)
	if err != nil {
		return nil, model.NewAppError("installPrepackagedPluginLocally", "app.plugin.revert.open_bundle.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	defer bundle.Close()

	signature, err := os.Open(p.SignaturePath)
	if err != nil {
		return nil, model.NewAppError("installPrepackagedPluginLocally", "app.plugin.revert.open_bundle.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	defer signature.Close()

	if appErr := ch.verifyPlugin(logger, bundle, signature); appErr != nil {
		return nil, appErr
	}

	// The upload being replaced is usually newer, so this is often a downgrade.
	return ch.installPluginLocally(bundle, installPluginLocallyAlways)
}

// RevertToPrepackagedPlugin removes the file store copy of a plugin, installed by upload, from a
// URL or from the Marketplace, and installs the version prepackaged with the server in its place
// on every server in the cluster. The plugin's enabled state is kept.
func (ch *Channels) RevertToPrepackagedPlugin(pluginID string) (*model.Manifest, *model.AppError) {
	logger := ch.srv.Log().With(mlog.String("plugin_id", pluginID))

	if ch.GetPluginsEnvironment() == nil {
		return nil, model.NewAppError("RevertToPrepackagedPlugin", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
	}

	if !*ch.cfgSvc.Config().PluginSettings.AutomaticPrepackagedPlugins {
		return nil, model.NewAppError("RevertToPrepackagedPlugin", "app.plugin.revert.automatic_prepackaged_disabled.app_error", nil, "", http.StatusBadRequest)
	}

	p := ch.getRevertPrepackagedPlugin(pluginID)
	if p == nil {
		return nil, model.NewAppError("RevertToPrepackagedPlugin", "app.plugin.revert.not_prepackaged.app_error", nil, "", http.StatusBadRequest)
	}

	bundlePath := getBundleStorePath(pluginID)
	exists, err := ch.srv.fileExists(bundlePath)
	if err != nil {
		return nil, model.NewAppError("RevertToPrepackagedPlugin", "app.plugin.remove_bundle.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if !exists {
		return nil, model.NewAppError("RevertToPrepackagedPlugin", "app.plugin.revert.not_in_filestore.app_error", nil, "", http.StatusBadRequest)
	}

	logger = logger.With(mlog.String("prepackaged_version", p.Manifest.Version))
	logger.Info("Reverting plugin to its prepackaged version")

	// The file store decides what every server installs when it starts, so change it first. If a
	// later step fails, every server installs the prepackaged bundle the next time it starts.
	if err := ch.srv.removeFile(bundlePath); err != nil {
		return nil, model.NewAppError("RevertToPrepackagedPlugin", "app.plugin.remove_bundle.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if appErr := ch.removeSignature(pluginID); appErr != nil {
		logger.Warn("Can't remove signature", mlog.Err(appErr))
	}

	manifest, appErr := ch.installPrepackagedPluginLocally(logger, p)
	if appErr != nil {
		return nil, appErr
	}

	ch.notifyClusterPluginEvent(
		model.ClusterEventRevertPlugin,
		model.PluginEventData{
			Id: pluginID,
		},
	)

	if err := ch.notifyPluginEnabled(manifest); err != nil {
		logger.Warn("Failed to notify plugin enabled", mlog.Err(err))
	}

	ch.notifyPluginStatusesChanged()

	return manifest, nil
}

// revertPluginFromClusterMessage is called when a peer reverts a plugin to its prepackaged
// version, signalling all other servers to do the same.
func (ch *Channels) revertPluginFromClusterMessage(pluginID string) {
	logger := ch.srv.Log().With(mlog.String("plugin_id", pluginID))

	logger.Info("Reverting plugin to its prepackaged version as per cluster message")

	p := ch.getRevertPrepackagedPlugin(pluginID)
	if p == nil {
		// Servers in a cluster ship the same bundles, so this only happens during an upgrade. The
		// file store copy is already gone, so this server installs the right version when it
		// restarts.
		logger.Warn("No prepackaged bundle to revert to, keeping the installed plugin until restart")
		return
	}

	manifest, appErr := ch.installPrepackagedPluginLocally(logger, p)
	if appErr != nil {
		logger.Error("Failed to revert plugin to its prepackaged version", mlog.Err(appErr))
		return
	}

	if err := ch.notifyPluginEnabled(manifest); err != nil {
		logger.Error("Failed notify plugin enabled", mlog.Err(err))
	}

	ch.notifyPluginStatusesChanged()
}

// RevertToPrepackagedPlugin removes the file store copy of a plugin and installs the version
// prepackaged with the server in its place.
func (a *App) RevertToPrepackagedPlugin(pluginID string) (*model.Manifest, *model.AppError) {
	return a.ch.RevertToPrepackagedPlugin(pluginID)
}

// setPluginRevertVersions fills in RevertVersion on each status: the prepackaged version the
// plugin can be reverted to, if it is installed from the file store and a prepackaged bundle of
// it exists. The file store and prepackaged bundles are the same on every server, so this is
// computed once for the statuses of the whole cluster.
func (ch *Channels) setPluginRevertVersions(statuses model.PluginStatuses) {
	if len(statuses) == 0 || !*ch.cfgSvc.Config().PluginSettings.AutomaticPrepackagedPlugins {
		return
	}

	fileStorePlugins, appErr := ch.getPluginsFromFolder()
	if appErr != nil {
		ch.srv.Log().Warn("Failed to list plugins in the file store, not offering to revert any", mlog.Err(appErr))
		return
	}

	for _, status := range statuses {
		if _, inFileStore := fileStorePlugins[status.PluginId]; !inFileStore {
			continue
		}
		if p := ch.getRevertPrepackagedPlugin(status.PluginId); p != nil {
			status.RevertVersion = p.Manifest.Version
		}
	}
}
