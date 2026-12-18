// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
package app

import (
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
)

// ReattachPlugin allows the server to bind to an existing plugin instance launched elsewhere.
func (a *App) ReattachPlugin(manifest *model.Manifest, pluginReattachConfig *model.PluginReattachConfig) error {
	return a.ch.ReattachPlugin(manifest, pluginReattachConfig)
}

// ReattachPlugin allows the server to bind to an existing plugin instance launched elsewhere.
func (ch *Channels) ReattachPlugin(manifest *model.Manifest, pluginReattachConfig *model.PluginReattachConfig) error {
	if model.IsReservedPluginID(manifest.Id) {
		return model.NewAppError("ReattachPlugin", "app.plugin.reserved_id.app_error", map[string]any{"ID": manifest.Id}, "", http.StatusBadRequest)
	}

	pluginsEnvironment := ch.GetPluginsEnvironment()
	if pluginsEnvironment == nil {
		return model.NewAppError("ReattachPlugin", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
	}

	err := ch.DetachPlugin(manifest.Id)
	if err != nil {
		return err
	}

	// Reattach to the plugin
	if err = pluginsEnvironment.Reattach(manifest, pluginReattachConfig); err != nil {
		return model.NewAppError("ReattachPlugin", "app.plugin.reattach.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

// DetachPlugin allows the server to bind to an existing plugin instance launched elsewhere.
func (a *App) DetachPlugin(pluginId string) error {
	return a.ch.DetachPlugin(pluginId)
}

// DetachPlugin allows the server to bind to an existing plugin instance launched elsewhere.
func (ch *Channels) DetachPlugin(pluginID string) error {
	pluginsEnvironment := ch.GetPluginsEnvironment()
	if pluginsEnvironment == nil {
		return model.NewAppError("DetachPlugin", "app.plugin.disabled.app_error", nil, "", http.StatusNotImplemented)
	}

	// Deactivate and remove any existing plugin, if present.
	pluginsEnvironment.Deactivate(pluginID)
	pluginsEnvironment.RemovePlugin(pluginID)
	ch.revokeScopedSessionsForPlugin(pluginID)

	return nil
}
