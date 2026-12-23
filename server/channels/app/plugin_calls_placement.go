// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"os"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/pluginapi"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// pluginPlacement is ResolvePluginPlacement, except that Calls only runs in a pod if it uses rtcd.
// Otherwise the pod would have to receive the audio and video of every call.
func (ch *Channels) pluginPlacement(manifest *model.Manifest, entry *registry.PluginEntry) PluginMode {
	mode := ResolvePluginPlacement(manifest, entry)
	if mode == PluginMode2RemoteRunner && entry.PluginID == model.PluginIdCalls &&
		!callsUsesRTCD(ch.cfgSvc.Config(), ch.srv.License()) {
		return PluginMode1InProcessV1
	}
	return mode
}

// callsUsesRTCD decides like Calls itself, which ignores the address if the license does not allow rtcd.
func callsUsesRTCD(cfg *model.Config, license *model.License) bool {
	if !pluginapi.IsE20LicensedOrDevelopment(cfg, license) && !license.IsCloud() {
		return false
	}
	// Calls still accepts the second name, which is deprecated.
	for _, name := range []string{"MM_CALLS_RTCD_SERVICE_URL", "MM_CALLS_RTCD_URL"} {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			return true
		}
	}
	for key, value := range cfg.PluginSettings.Plugins[model.PluginIdCalls] {
		if url, ok := value.(string); ok && strings.EqualFold(key, "RTCDServiceURL") && strings.TrimSpace(url) != "" {
			return true
		}
	}
	return false
}
