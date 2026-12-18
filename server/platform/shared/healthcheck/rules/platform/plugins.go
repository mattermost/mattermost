// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"maps"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

func init() {
	healthcheck.Register(pluginsOff, pluginHealthOff, pluginNotRunning)
}

const pluginsConsolePath = "/admin_console/plugins/plugin_management"

var pluginsOff = healthcheck.Rule{
	Code:          "PLUGINS_OFF",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.plugins_off.title"),
	RemediationID: healthcheck.TranslationId("health.rule.plugins_off.remediation"),
	ConsolePath:   pluginsConsolePath,
	Surface:       healthcheck.SurfaceInternal,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "PluginSettings.Enable",
	Eval:          healthcheck.Single(evalPluginsOff),
}

var pluginHealthOff = healthcheck.Rule{
	Code:          "PLUGIN_HEALTH_OFF",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.plugin_health_off.title"),
	RemediationID: healthcheck.TranslationId("health.rule.plugin_health_off.remediation"),
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "PluginSettings.EnableHealthCheck",
	Eval:          healthcheck.Gate(pluginsEnabled, healthcheck.ReasonConfigUnavailable, evalPluginHealthOff),
}

var pluginNotRunning = healthcheck.Rule{
	Code:           "PLUGIN_NOT_RUNNING",
	Area:           model.AreaPlatform,
	Severity:       healthcheck.SeverityWarning,
	TitleID:        healthcheck.TranslationId("health.rule.plugin_not_running.title"),
	RemediationID:  healthcheck.TranslationId("health.rule.plugin_not_running.remediation"),
	ConsolePath:    pluginsConsolePath,
	Surface:        healthcheck.SurfaceProduct,
	Volatility:     healthcheck.VolatilityProbe,
	AppliesToCloud: true,
	Subject:        "PluginSettings.PluginStates",
	Eval:           healthcheck.Gate(pluginsEnabled, healthcheck.ReasonConfigUnavailable, evalPluginNotRunning),
}

func pluginsEnabled(s *healthcheck.Snapshot) (bool, bool) {
	return s.ConfigBool(func(cfg *model.Config) *bool { return cfg.PluginSettings.Enable })
}

func evalPluginsOff(s *healthcheck.Snapshot) healthcheck.Result {
	enabled, ok := pluginsEnabled(s)
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case !enabled:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.plugins_off.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalPluginHealthOff(s *healthcheck.Snapshot) healthcheck.Result {
	healthCheck, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.PluginSettings.EnableHealthCheck })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case !healthCheck:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.plugin_health_off.message"))
	default:
		return healthcheck.Resolved()
	}
}

// enabledPluginIDs returns the IDs of the plugins enabled in the config, sorted.
func enabledPluginIDs(s *healthcheck.Snapshot) []string {
	states := s.Config.Config.PluginSettings.PluginStates
	var ids []string
	for _, id := range slices.Sorted(maps.Keys(states)) {
		if states[id] != nil && states[id].Enable {
			ids = append(ids, id)
		}
	}
	return ids
}

// evalPluginNotRunning reads each node's own plugin list where the node reported one, so a
// plugin stopped on any node fires whichever node runs the check. A plugin a node does not
// list is missing there, which CLUSTER_PLUGIN_DRIFT reports, or a leftover state entry.
func evalPluginNotRunning(s *healthcheck.Snapshot) healthcheck.Result {
	var reporting []*healthcheck.NodeSnapshot
	for _, node := range s.Nodes() {
		if _, ok := node.Plugins(); ok {
			reporting = append(reporting, node)
		}
	}
	if len(reporting) == 0 {
		return evalPluginNotRunningLocal(s)
	}

	var ids, perNode []string
	for _, id := range enabledPluginIDs(s) {
		var hostnames []string
		for _, node := range reporting {
			plugins, _ := node.Plugins()
			i := slices.IndexFunc(plugins, func(p model.NodePlugin) bool { return p.ID == id })
			if i >= 0 && plugins[i].State != model.PluginStateRunning && plugins[i].State != model.PluginStateStarting {
				hostnames = append(hostnames, node.Hostname)
			}
		}
		if len(hostnames) > 0 {
			ids = append(ids, id)
			perNode = append(perNode, id+" ("+strings.Join(hostnames, ", ")+")")
		}
	}

	switch {
	case len(ids) == 0:
		return healthcheck.Resolved()
	case len(s.Nodes()) == 1:
		// A single node gives the result a Support Packet of it gives.
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.plugin_not_running.message")).WithDetail("plugins", strings.Join(ids, ", "))
	default:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.plugin_not_running.message.nodes")).WithDetail("plugins", strings.Join(perNode, "; "))
	}
}

// evalPluginNotRunningLocal reads the collecting node's plugin list, which marks a plugin
// enabled only while it runs, so enabled-but-listed-disabled means it stopped.
func evalPluginNotRunningLocal(s *healthcheck.Snapshot) healthcheck.Result {
	if !s.Has(model.SectionPlugins) {
		return healthcheck.Unknown(healthcheck.ReasonPluginsUnavailable)
	}

	var notRunning []string
	for _, id := range enabledPluginIDs(s) {
		// A plugin in neither list is a leftover state entry for an uninstalled plugin.
		if running, listed := s.PluginEnabled(id); listed && !running {
			notRunning = append(notRunning, id)
		}
	}

	if len(notRunning) == 0 {
		return healthcheck.Resolved()
	}
	return healthcheck.Firing(healthcheck.TranslationId("health.rule.plugin_not_running.message")).WithDetail("plugins", strings.Join(notRunning, ", "))
}
