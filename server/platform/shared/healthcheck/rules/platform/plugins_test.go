// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"maps"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

const (
	callsID  = "com.mattermost.calls"
	gitlabID = "com.github.manland.mattermost-plugin-gitlab"
	jiraID   = "jira"
)

func pluginList(enabled, disabled []string) *model.SupportPacketPluginList {
	list := &model.SupportPacketPluginList{Enabled: []model.Manifest{}, Disabled: []model.Manifest{}}
	for _, id := range enabled {
		list.Enabled = append(list.Enabled, model.Manifest{Id: id})
	}
	for _, id := range disabled {
		list.Disabled = append(list.Disabled, model.Manifest{Id: id})
	}
	return list
}

// pluginSnapshot returns a snapshot with plugins on, the given plugin states, and the plugin list when it is non-nil.
func pluginSnapshot(states map[string]*model.PluginState, plugins *model.SupportPacketPluginList, mutate func(*model.Config)) *healthcheck.Snapshot {
	s := configSnapshot(func(cfg *model.Config) {
		cfg.PluginSettings.PluginStates = states
		if mutate != nil {
			mutate(cfg)
		}
	})
	if plugins != nil {
		s.Plugins = plugins
		s.Sections[model.SectionPlugins] = nil
	}
	return s
}

func TestPluginRules(t *testing.T) {
	t.Parallel()

	rules := []healthcheck.Rule{pluginsOff, pluginHealthOff, pluginNotRunning}
	notRunning := func(ids string) want {
		return firing("health.rule.plugin_not_running.message", map[string]string{"plugins": ids})
	}
	pluginsDisabled := func(cfg *model.Config) {
		cfg.PluginSettings.Enable = new(false)
	}
	allResolved := map[string]want{"PLUGINS_OFF": resolved, "PLUGIN_HEALTH_OFF": resolved, "PLUGIN_NOT_RUNNING": resolved}
	with := func(overrides map[string]want) map[string]want {
		wants := maps.Clone(allResolved)
		maps.Copy(wants, overrides)
		return wants
	}
	pluginsUnknown := want{state: healthcheck.StateUnknown, messageID: healthcheck.ReasonPluginsUnavailable}

	failed := pluginSnapshot(map[string]*model.PluginState{callsID: {Enable: true}}, pluginList(nil, []string{callsID}), nil)
	failed.Sections[model.SectionPlugins] = errors.New("boom")

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     map[string]want
	}{
		{
			name:     "config section absent",
			snapshot: &healthcheck.Snapshot{Plugins: pluginList(nil, nil), Sections: map[model.WorkspaceSection]error{model.SectionPlugins: nil}},
			want:     map[string]want{"PLUGINS_OFF": configUnknown, "PLUGIN_HEALTH_OFF": configUnknown, "PLUGIN_NOT_RUNNING": configUnknown},
		},
		{
			name:     "defaults with no plugins",
			snapshot: pluginSnapshot(nil, pluginList(nil, nil), nil),
			want:     allResolved,
		},
		{
			name: "plugins and health check off",
			snapshot: pluginSnapshot(nil, nil, all(pluginsDisabled, func(cfg *model.Config) {
				cfg.PluginSettings.EnableHealthCheck = new(false)
			})),
			want: with(map[string]want{"PLUGINS_OFF": firing("health.rule.plugins_off.message", nil)}),
		},
		{
			name:     "plugins off with an enabled plugin in the disabled list",
			snapshot: pluginSnapshot(map[string]*model.PluginState{callsID: {Enable: true}}, pluginList(nil, []string{callsID}), pluginsDisabled),
			want:     with(map[string]want{"PLUGINS_OFF": firing("health.rule.plugins_off.message", nil)}),
		},
		{
			name: "health check off",
			snapshot: pluginSnapshot(nil, pluginList(nil, nil), func(cfg *model.Config) {
				cfg.PluginSettings.EnableHealthCheck = new(false)
			}),
			want: with(map[string]want{"PLUGIN_HEALTH_OFF": firing("health.rule.plugin_health_off.message", nil)}),
		},
		{
			name: "health check flag unreadable",
			snapshot: pluginSnapshot(nil, pluginList(nil, nil), func(cfg *model.Config) {
				cfg.PluginSettings.EnableHealthCheck = nil
			}),
			want: with(map[string]want{"PLUGIN_HEALTH_OFF": configUnknown}),
		},
		{
			name: "plugins flag unreadable",
			snapshot: pluginSnapshot(nil, pluginList(nil, nil), func(cfg *model.Config) {
				cfg.PluginSettings.Enable = nil
			}),
			want: map[string]want{"PLUGINS_OFF": configUnknown, "PLUGIN_HEALTH_OFF": configUnknown, "PLUGIN_NOT_RUNNING": configUnknown},
		},
		{
			name:     "enabled plugin in the disabled list",
			snapshot: pluginSnapshot(map[string]*model.PluginState{callsID: {Enable: true}}, pluginList(nil, []string{callsID}), nil),
			want:     with(map[string]want{"PLUGIN_NOT_RUNNING": notRunning(callsID)}),
		},
		{
			name: "every enabled plugin that is not running is listed, sorted",
			snapshot: pluginSnapshot(
				map[string]*model.PluginState{jiraID: {Enable: true}, gitlabID: {Enable: true}, callsID: {Enable: true}},
				pluginList([]string{callsID}, []string{jiraID, gitlabID}),
				nil,
			),
			want: with(map[string]want{"PLUGIN_NOT_RUNNING": notRunning(gitlabID + ", " + jiraID)}),
		},
		{
			name:     "enabled plugin that is running",
			snapshot: pluginSnapshot(map[string]*model.PluginState{callsID: {Enable: true}}, pluginList([]string{callsID}, nil), nil),
			want:     allResolved,
		},
		{
			name:     "plugin disabled in config and in the disabled list",
			snapshot: pluginSnapshot(map[string]*model.PluginState{gitlabID: {Enable: false}}, pluginList(nil, []string{gitlabID}), nil),
			want:     allResolved,
		},
		{
			name:     "plugin in the disabled list with no state entry",
			snapshot: pluginSnapshot(nil, pluginList(nil, []string{gitlabID}), nil),
			want:     allResolved,
		},
		{
			name:     "nil state entry",
			snapshot: pluginSnapshot(map[string]*model.PluginState{gitlabID: nil}, pluginList(nil, []string{gitlabID}), nil),
			want:     allResolved,
		},
		{
			name:     "enabled in config but uninstalled",
			snapshot: pluginSnapshot(map[string]*model.PluginState{jiraID: {Enable: true}}, pluginList([]string{callsID}, []string{gitlabID}), nil),
			want:     allResolved,
		},
		{
			name:     "plugin list absent",
			snapshot: pluginSnapshot(map[string]*model.PluginState{callsID: {Enable: true}}, nil, nil),
			want:     with(map[string]want{"PLUGIN_NOT_RUNNING": pluginsUnknown}),
		},
		{
			name:     "plugin list failed",
			snapshot: failed,
			want:     with(map[string]want{"PLUGIN_NOT_RUNNING": pluginsUnknown}),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertRules(t, rules, tc.snapshot, tc.want)
		})
	}
}

// pluginNode is a node that reports plugins, or, with nil, one whose build does not.
func pluginNode(hostname string, plugins []model.NodePlugin) *healthcheck.NodeSnapshot {
	node := diagNode(hostname, hostname == "app-1.example.com", nil)
	if plugins == nil {
		delete(node.Diagnostics.Errors, model.SectionNodePlugins)
	}
	node.Diagnostics.Plugins = plugins
	return node
}

func nodePlugin(id string, state int) model.NodePlugin {
	return model.NodePlugin{ID: id, Version: "1.0.0", State: state}
}

func TestPluginNotRunningOnEveryNode(t *testing.T) {
	t.Parallel()

	calls := nodePlugin(callsID, model.PluginStateRunning)
	jira := nodePlugin(jiraID, model.PluginStateRunning)
	callsFailed := nodePlugin(callsID, model.PluginStateFailedToStart)
	jiraStopped := nodePlugin(jiraID, model.PluginStateFailedToStayRunning)
	enabled := map[string]*model.PluginState{callsID: {Enable: true}, jiraID: {Enable: true}}
	notRunningOn := func(plugins string) want {
		return firing("health.rule.plugin_not_running.message.nodes", map[string]string{"plugins": plugins})
	}

	// snapshot has the collecting node's list with both plugins running, and the given nodes.
	snapshot := func(states map[string]*model.PluginState, nodes ...*healthcheck.NodeSnapshot) *healthcheck.Snapshot {
		s := configSnapshot(func(cfg *model.Config) { cfg.PluginSettings.PluginStates = states }, nodes...)
		s.Plugins = pluginList([]string{callsID, jiraID}, nil)
		s.Sections[model.SectionPlugins] = nil
		return s
	}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{
			name: "a plugin stopped on a node other than the collecting one",
			snapshot: snapshot(enabled,
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-3.example.com", []model.NodePlugin{calls, jiraStopped}),
			),
			want: notRunningOn(jiraID + " (app-3.example.com)"),
		},
		{
			name: "each plugin lists the nodes it is not running on",
			snapshot: snapshot(enabled,
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", []model.NodePlugin{callsFailed, jiraStopped}),
				pluginNode("app-3.example.com", []model.NodePlugin{calls, jiraStopped}),
			),
			want: notRunningOn(callsID + " (app-2.example.com); " + jiraID + " (app-2.example.com, app-3.example.com)"),
		},
		{
			name: "a starting plugin counts as running",
			snapshot: snapshot(enabled,
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", []model.NodePlugin{calls, nodePlugin(jiraID, model.PluginStateStarting)}),
			),
			want: resolved,
		},
		{
			name: "a plugin missing on a node is left to CLUSTER_PLUGIN_DRIFT",
			snapshot: snapshot(enabled,
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", []model.NodePlugin{calls}),
			),
			want: resolved,
		},
		{
			name: "a plugin disabled in config",
			snapshot: snapshot(map[string]*model.PluginState{callsID: {Enable: true}, jiraID: {Enable: false}},
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", []model.NodePlugin{calls, jiraStopped}),
			),
			want: resolved,
		},
		{
			name: "a node whose build does not report its plugins is skipped",
			snapshot: snapshot(enabled,
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", nil),
				pluginNode("app-3.example.com", []model.NodePlugin{calls, jiraStopped}),
			),
			want: notRunningOn(jiraID + " (app-3.example.com)"),
		},
		{
			name: "nothing stopped but a node without its list is unknown",
			snapshot: snapshot(enabled,
				pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}),
				pluginNode("app-2.example.com", nil),
			),
			want: diagUnknown,
		},
		{
			name: "nothing stopped but a node whose list failed is unknown",
			snapshot: func() *healthcheck.Snapshot {
				failed := pluginNode("app-2.example.com", nil)
				failed.Diagnostics.Errors[model.SectionNodePlugins] = errors.New("statuses failed")
				return snapshot(enabled, pluginNode("app-1.example.com", []model.NodePlugin{calls, jira}), failed)
			}(),
			want: diagError("statuses failed"),
		},
		{
			name:     "a single node gives the message of a packet of it",
			snapshot: snapshot(enabled, pluginNode("app-1.example.com", []model.NodePlugin{calls, jiraStopped})),
			want:     firing("health.rule.plugin_not_running.message", map[string]string{"plugins": jiraID}),
		},
		{
			name: "without any node list the collecting node's list is read",
			snapshot: func() *healthcheck.Snapshot {
				s := snapshot(enabled, pluginNode("app-1.example.com", nil), pluginNode("app-2.example.com", nil))
				s.Plugins = pluginList([]string{callsID}, []string{jiraID})
				return s
			}(),
			want: firing("health.rule.plugin_not_running.message", map[string]string{"plugins": jiraID}),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, pluginNotRunning.Eval(tc.snapshot))
		})
	}
}
