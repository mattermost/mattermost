// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cluster

import (
	"errors"
	"fmt"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/stretchr/testify/require"
)

const (
	callsID = "com.mattermost.calls"
	jiraID  = "jira"
)

var (
	pluginMixed      = want{state: healthcheck.StateUnknown, messageID: "health.rule.cluster_plugin_drift.message.mixed_builds"}
	pluginNoMajority = want{state: healthcheck.StateUnknown, messageID: "health.rule.cluster_plugin_drift.message.no_majority"}
)

func running(id, version string) model.NodePlugin {
	return model.NodePlugin{ID: id, Version: version, State: model.PluginStateRunning}
}

// pluginNodes builds nodes on one build, the first one leading, each reporting the plugins
// given for it. A nil list is a node whose build does not report its plugins.
func pluginNodes(plugins ...[]model.NodePlugin) []*healthcheck.NodeSnapshot {
	nodes := make([]*healthcheck.NodeSnapshot, 0, len(plugins))
	for i, list := range plugins {
		node := diagNode(fmt.Sprintf("app-%d.example.com", i+1), i == 0, func(diag *model.SupportPacketDiagnostics) {
			diag.Server.BuildHash = "abc123"
		})
		if list == nil {
			delete(node.Diagnostics.Errors, model.SectionNodePlugins)
		}
		node.Diagnostics.Plugins = list
		nodes = append(nodes, node)
	}
	return nodes
}

// pluginsOn turns clustering and plugins on and enables ids in the plugin states.
func pluginsOn(ids ...string) func(*model.Config) {
	return func(cfg *model.Config) {
		clusterOn(cfg)
		cfg.PluginSettings.Enable = new(true)
		cfg.PluginSettings.PluginStates = map[string]*model.PluginState{}
		for _, id := range ids {
			cfg.PluginSettings.PluginStates[id] = &model.PluginState{Enable: true}
		}
	}
}

func pluginsMissing(missing string) want {
	return firing("health.rule.cluster_plugin_drift.message.missing", map[string]string{"missing": missing})
}

func pluginVersions(versions string) want {
	return firing("health.rule.cluster_plugin_drift.message.versions", map[string]string{"versions": versions})
}

func nodeMissing(missing string) want {
	return firing("health.rule.cluster_plugin_drift.message.node.missing", map[string]string{"missing": missing})
}

func nodeVersions(versions, majority string) want {
	return firing("health.rule.cluster_plugin_drift.message.node.versions", map[string]string{"versions": versions, "majority": majority})
}

func TestPluginDrift(t *testing.T) {
	t.Parallel()

	both := []model.NodePlugin{running(callsID, "1.0.0"), running(jiraID, "4.0.0")}
	callsOnly := []model.NodePlugin{running(callsID, "1.0.0")}

	stopped := []model.NodePlugin{running(callsID, "1.0.0"), {ID: jiraID, Version: "4.0.0", State: model.PluginStateFailedToStayRunning}}
	starting := []model.NodePlugin{running(callsID, "1.0.0"), {ID: jiraID, Version: "4.0.0", State: model.PluginStateStarting}}

	failed := pluginNodes(both, both, both)
	failed[1].Diagnostics.Errors[model.SectionNodePlugins] = errors.New("unable to get plugin statuses")
	failedUnknown := want{state: healthcheck.StateUnknown, messageID: healthcheck.ReasonDiagnosticsFailed, details: map[string]string{"error": "unable to get plugin statuses"}}

	unlicensed := pluginNodes(both, both, callsOnly)
	unlicensed[0].Diagnostics.Diagnostics.License = model.SupportPacketLicense{}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		global   want
		nodes    []want
	}{
		{
			name:     "every node has the same plugins",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(both, both, both)...),
			global:   resolved,
			nodes:    []want{resolved, resolved, resolved},
		},
		{
			name:     "an enabled plugin is missing on one node",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(both, both, callsOnly)...),
			global:   pluginsMissing(jiraID + " (app-3.example.com)"),
			nodes:    []want{resolved, resolved, nodeMissing(jiraID)},
		},
		{
			name:     "plugins missing on different nodes are listed per plugin",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(both, []model.NodePlugin{running(jiraID, "4.0.0")}, callsOnly, []model.NodePlugin{})...),
			global:   pluginsMissing(callsID + " (app-2.example.com, app-4.example.com); " + jiraID + " (app-3.example.com, app-4.example.com)"),
			nodes:    []want{resolved, nodeMissing(callsID), nodeMissing(jiraID), nodeMissing(callsID + ", " + jiraID)},
		},
		{
			name:     "an enabled plugin missing on every node is a leftover state entry",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(callsOnly, callsOnly, callsOnly)...),
			global:   resolved,
			nodes:    []want{resolved, resolved, resolved},
		},
		{
			name:     "a plugin disabled in config may be missing on some nodes",
			snapshot: configSnapshot(pluginsOn(callsID), pluginNodes(both, both, callsOnly)...),
			global:   resolved,
			nodes:    []want{resolved, resolved, resolved},
		},
		{
			name:     "a plugin on a different version on one node",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(both, []model.NodePlugin{running(callsID, "1.1.0"), running(jiraID, "4.0.0")}, both)...),
			global:   pluginVersions(callsID + " (1.0.0: app-1.example.com, app-3.example.com | 1.1.0: app-2.example.com)"),
			nodes:    []want{resolved, nodeVersions(callsID+" 1.1.0", callsID+" 1.0.0"), resolved},
		},
		{
			name:     "a plugin on two versions with no majority",
			snapshot: configSnapshot(pluginsOn(callsID), pluginNodes(callsOnly, []model.NodePlugin{running(callsID, "1.1.0")})...),
			global:   pluginVersions(callsID + " (1.0.0: app-1.example.com | 1.1.0: app-2.example.com)"),
			nodes:    []want{pluginNoMajority, pluginNoMajority},
		},
		{
			name: "a node missing one plugin and on a different version of another",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID),
				pluginNodes(both, both, []model.NodePlugin{running(callsID, "0.9.0")})...),
			global: firing("health.rule.cluster_plugin_drift.message", map[string]string{
				"missing":  jiraID + " (app-3.example.com)",
				"versions": callsID + " (0.9.0: app-3.example.com | 1.0.0: app-1.example.com, app-2.example.com)",
			}),
			nodes: []want{resolved, resolved, firing("health.rule.cluster_plugin_drift.message.node", map[string]string{
				"missing":  jiraID,
				"versions": callsID + " 0.9.0",
				"majority": callsID + " 1.0.0",
			})},
		},
		{
			name:     "a plugin that is installed but not running is left to PLUGIN_NOT_RUNNING",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(both, stopped, starting)...),
			global:   resolved,
			nodes:    []want{resolved, resolved, resolved},
		},
		{
			name:     "different builds",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), withBuild(pluginNodes(both, both, callsOnly), 2, "11.2.0", "def456")...),
			global:   pluginMixed,
			nodes:    []want{pluginMixed, pluginMixed, pluginMixed},
		},
		{
			name:     "a node whose build does not report its plugins",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(both, callsOnly, nil)...),
			global:   diagUnknown,
			nodes:    []want{resolved, nodeMissing(jiraID), diagUnknown},
		},
		{
			name:     "a node whose plugin list failed",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), failed...),
			global:   failedUnknown,
			nodes:    []want{resolved, failedUnknown, resolved},
		},
		{
			name:     "a node that did not reply",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), noReply(pluginNodes(both, both, callsOnly), 2)...),
			global:   diagUnknown,
			nodes:    []want{resolved, resolved, diagUnknown},
		},
		{
			name:     "the only other node did not reply",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), noReply(pluginNodes(both, callsOnly), 1)...),
			global:   diagUnknown,
			nodes:    []want{diagUnknown, diagUnknown},
		},
		{
			name:     "a single node",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), pluginNodes(callsOnly)...),
			global:   resolved,
			nodes:    []want{resolved},
		},
		{
			name: "plugins disabled",
			snapshot: configSnapshot(all(pluginsOn(callsID, jiraID), func(cfg *model.Config) {
				cfg.PluginSettings.Enable = new(false)
			}), pluginNodes(both, both, callsOnly)...),
			global: resolved,
			nodes:  []want{resolved, resolved, resolved},
		},
		{
			name: "cluster disabled",
			snapshot: configSnapshot(all(pluginsOn(callsID, jiraID), func(cfg *model.Config) {
				cfg.ClusterSettings.Enable = new(false)
			}), pluginNodes(both, both, callsOnly)...),
			global: resolved,
			nodes:  []want{resolved, resolved, resolved},
		},
		{
			name:     "without the cluster feature",
			snapshot: configSnapshot(pluginsOn(callsID, jiraID), unlicensed...),
			global:   resolved,
			nodes:    []want{resolved, resolved, resolved},
		},
		{
			name:     "config absent",
			snapshot: healthcheck.NewSnapshot(pluginNodes(both, callsOnly)),
			global:   configUnknown,
			nodes:    []want{configUnknown, configUnknown},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			nodes := tc.snapshot.Nodes()
			require.Len(t, nodes, len(tc.nodes))

			// Versions are counted in a map, so repeat to catch results that depend on its order.
			for range 20 {
				assertResult(t, tc.global, pluginDrift.Eval(tc.snapshot), "global")
				for i, node := range nodes {
					assertResult(t, tc.nodes[i], pluginDrift.EvalNode(tc.snapshot, node), node.Hostname)
				}
			}
		})
	}
}
