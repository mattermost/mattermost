// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cluster

import (
	"maps"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

func init() {
	healthcheck.Register(pluginDrift)
}

var (
	reasonPluginMixedBuilds = healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.mixed_builds")
	reasonPluginNoMajority  = healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.no_majority")
)

// pluginDrift compares the enabled plugins each node has installed. Whether they run is left to
// PLUGIN_NOT_RUNNING, so the two rules never report the same problem.
var pluginDrift = healthcheck.Rule{
	Code:     "CLUSTER_PLUGIN_DRIFT",
	Area:     model.AreaCluster,
	Severity: healthcheck.SeverityWarning,
	RuleText: model.RuleText{
		TitleID:       healthcheck.TranslationId("health.rule.cluster_plugin_drift.title"),
		RemediationID: healthcheck.TranslationId("health.rule.cluster_plugin_drift.remediation"),
		ConsolePath:   "/admin_console/plugins/plugin_management",
	},
	Surface:    healthcheck.SurfaceProduct,
	Volatility: healthcheck.VolatilityTopology,
	Subject:    "cluster.plugins",
	Eval:       clusterLicensed(healthcheck.Gate(clusterPluginsEnabled, healthcheck.ReasonConfigUnavailable, evalPluginDriftGlobal)),
	EvalNode:   healthcheck.LicensedNode(healthcheck.FeatureCluster, healthcheck.GateNode(clusterPluginsEnabled, healthcheck.ReasonConfigUnavailable, evalPluginDriftNode)),
}

func clusterPluginsEnabled(s *healthcheck.Snapshot) (enabled, ok bool) {
	enabled, ok = s.ClusterEnabled()
	if !ok || !enabled {
		return false, ok
	}
	return s.ConfigBool(func(cfg *model.Config) *bool { return cfg.PluginSettings.Enable })
}

// pluginSpread is where one enabled plugin is installed: the hostnames by version, and the
// hostnames it is missing from.
type pluginSpread struct {
	id       string
	versions map[string][]string
	missing  []string
}

// pluginSpreads returns the spread of each plugin enabled in the config over nodes, which must
// all have reported their plugins, sorted by plugin ID. A plugin installed on no node is left
// out: its state entry outlived the plugin, and no node differs.
func pluginSpreads(s *healthcheck.Snapshot, nodes []*healthcheck.NodeSnapshot) []pluginSpread {
	cfg, _ := s.ConfigRoot()
	states := cfg.PluginSettings.PluginStates

	var spreads []pluginSpread
	for _, id := range slices.Sorted(maps.Keys(states)) {
		if states[id] == nil || !states[id].Enable {
			continue
		}

		spread := pluginSpread{id: id, versions: map[string][]string{}}
		for _, node := range nodes {
			plugins, _ := node.Plugins()
			if i := slices.IndexFunc(plugins, func(p model.NodePlugin) bool { return p.ID == id }); i >= 0 {
				spread.versions[plugins[i].Version] = append(spread.versions[plugins[i].Version], node.Hostname)
			} else {
				spread.missing = append(spread.missing, node.Hostname)
			}
		}
		if len(spread.versions) > 0 {
			spreads = append(spreads, spread)
		}
	}
	return spreads
}

// majorityVersion returns the version most nodes run. ok is false on a tie.
func (p pluginSpread) majorityVersion() (version string, ok bool) {
	top, tied := 0, false
	for candidate, hostnames := range p.versions {
		switch {
		case len(hostnames) > top:
			version, top, tied = candidate, len(hostnames), false
		case len(hostnames) == top:
			tied = true
		}
	}
	return version, !tied
}

// describeVersions lists the plugin's versions with the nodes on each, e.g.
// "com.example.plugin (1.0.0: app-1, app-2 | 1.1.0: app-3)".
func (p pluginSpread) describeVersions() string {
	groups := make([]string, 0, len(p.versions))
	for _, version := range slices.Sorted(maps.Keys(p.versions)) {
		groups = append(groups, version+": "+strings.Join(p.versions[version], ", "))
	}
	return p.id + " (" + strings.Join(groups, " | ") + ")"
}

func evalPluginDriftGlobal(s *healthcheck.Snapshot) healthcheck.Result {
	nodes := s.Nodes()
	if len(nodes) < 2 {
		return healthcheck.Resolved()
	}
	for _, node := range nodes {
		if _, ok := node.Plugins(); !ok {
			return node.Unavailable(model.SectionNodePlugins)
		}
	}
	// Prepackaged plugin versions differ legitimately between builds; CLUSTER_VERSION_SKEW
	// reports the builds themselves.
	if mixedBuilds(nodes) {
		return healthcheck.Unknown(reasonPluginMixedBuilds)
	}

	var missing, versions []string
	for _, spread := range pluginSpreads(s, nodes) {
		if len(spread.missing) > 0 {
			missing = append(missing, spread.id+" ("+strings.Join(spread.missing, ", ")+")")
		}
		if len(spread.versions) > 1 {
			versions = append(versions, spread.describeVersions())
		}
	}

	switch {
	case len(missing) > 0 && len(versions) > 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_plugin_drift.message")).
			WithDetail("missing", strings.Join(missing, "; ")).
			WithDetail("versions", strings.Join(versions, "; "))
	case len(missing) > 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.missing")).
			WithDetail("missing", strings.Join(missing, "; "))
	case len(versions) > 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.versions")).
			WithDetail("versions", strings.Join(versions, "; "))
	default:
		return healthcheck.Resolved()
	}
}

// evalPluginDriftNode compares the node with the other nodes that reported their plugins. A
// node that did not reply is left to NODE_NOT_RESPONDING rather than hiding every other
// node's drift.
func evalPluginDriftNode(s *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
	nodes := s.Nodes()
	if len(nodes) < 2 {
		return healthcheck.Resolved()
	}
	if _, ok := n.Plugins(); !ok {
		return n.Unavailable(model.SectionNodePlugins)
	}
	reporting := slices.DeleteFunc(nodes, func(node *healthcheck.NodeSnapshot) bool {
		_, ok := node.Plugins()
		return !ok
	})
	if len(reporting) < 2 {
		return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
	}
	if mixedBuilds(reporting) {
		return healthcheck.Unknown(reasonPluginMixedBuilds)
	}

	var missing, versions, majorities []string
	tied := false
	for _, spread := range pluginSpreads(s, reporting) {
		if slices.Contains(spread.missing, n.Hostname) {
			missing = append(missing, spread.id)
			continue
		}
		if len(spread.versions) < 2 {
			continue
		}
		majority, ok := spread.majorityVersion()
		if !ok {
			tied = true
			continue
		}
		if !slices.Contains(spread.versions[majority], n.Hostname) {
			for version, hostnames := range spread.versions {
				if slices.Contains(hostnames, n.Hostname) {
					versions = append(versions, spread.id+" "+version)
				}
			}
			majorities = append(majorities, spread.id+" "+majority)
		}
	}

	switch {
	case len(missing) > 0 && len(versions) > 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.node")).
			WithDetail("missing", strings.Join(missing, ", ")).
			WithDetail("versions", strings.Join(versions, ", ")).
			WithDetail("majority", strings.Join(majorities, ", "))
	case len(missing) > 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.node.missing")).
			WithDetail("missing", strings.Join(missing, ", "))
	case len(versions) > 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_plugin_drift.message.node.versions")).
			WithDetail("versions", strings.Join(versions, ", ")).
			WithDetail("majority", strings.Join(majorities, ", "))
	case tied:
		return healthcheck.Unknown(reasonPluginNoMajority)
	default:
		return healthcheck.Resolved()
	}
}
