// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestPluginDatabaseAccess(t *testing.T) {
	permissions := func(p model.ManifestPermissions) *model.Manifest { return &model.Manifest{Permissions: &p} }
	tests := []struct {
		name           string
		manifest       *model.Manifest
		regEntry       *registry.PluginEntry
		approval       *model.PluginV2ApprovalStatus
		wantAccess     string
		wantIsolation  string
		wantPrivileged bool
		wantApproved   bool
	}{
		{name: "no database access", wantIsolation: "none"},
		{
			name:          "own tables",
			manifest:      permissions(model.ManifestPermissions{DatabaseAccess: "own_tables"}),
			wantAccess:    "own_tables",
			wantIsolation: "isolated",
		},
		{
			name:           "all tables is always Privileged",
			manifest:       permissions(model.ManifestPermissions{DatabaseAccess: "all_tables"}),
			wantAccess:     "all_tables",
			wantIsolation:  "shared",
			wantPrivileged: true,
		},
		{
			name:           "privileged in the registry does not mean database access",
			regEntry:       &registry.PluginEntry{Privileged: true},
			approval:       &model.PluginV2ApprovalStatus{Allowed: true},
			wantIsolation:  "shared",
			wantPrivileged: true,
			wantApproved:   true,
		},
		{
			name:           "a hook can make a plugin Privileged",
			manifest:       permissions(model.ManifestPermissions{}),
			approval:       &model.PluginV2ApprovalStatus{RiskTier: "privileged"},
			wantIsolation:  "none",
			wantPrivileged: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			access, isolation, privileged, approved := pluginDatabaseAccess(tc.manifest, tc.regEntry, tc.approval)
			assert.Equal(t, tc.wantAccess, access)
			assert.Equal(t, tc.wantIsolation, isolation)
			assert.Equal(t, tc.wantPrivileged, privileged)
			assert.Equal(t, tc.wantApproved, approved)
		})
	}
}

func TestPluginStateName(t *testing.T) {
	assert.Equal(t, "not_running", pluginStateName(model.PluginStateNotRunning))
	assert.Equal(t, "starting", pluginStateName(model.PluginStateStarting))
	assert.Equal(t, "running", pluginStateName(model.PluginStateRunning))
	assert.Equal(t, "failed_to_start", pluginStateName(model.PluginStateFailedToStart))
	assert.Equal(t, "failed_to_stay_running", pluginStateName(model.PluginStateFailedToStayRunning))
	assert.Equal(t, "stopping", pluginStateName(model.PluginStateStopping))
	assert.Equal(t, "unknown", pluginStateName(999))
}
