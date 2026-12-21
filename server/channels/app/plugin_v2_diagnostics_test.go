// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestNormalizePluginDBTier(t *testing.T) {
	tests := []struct {
		name               string
		manifest           *model.Manifest
		regEntry           *registry.PluginEntry
		wantTier           string
		wantIsolation      string
		wantPrivileged     bool
		wantPrivilegedAppr bool
	}{
		{
			name:          "default none when empty",
			wantTier:      "none",
			wantIsolation: "none",
		},
		{
			name: "manifest own_tables",
			manifest: &model.Manifest{
				Permissions: &model.ManifestPermissions{DatabaseTier: "own_tables"},
			},
			wantTier:      "own_tables",
			wantIsolation: "isolated",
		},
		{
			name: "manifest dedicated alias normalizes to own_tables",
			manifest: &model.Manifest{
				Permissions: &model.ManifestPermissions{DatabaseTier: "dedicated"},
			},
			wantTier:      "own_tables",
			wantIsolation: "isolated",
		},
		{
			name: "registry privileged with approval",
			regEntry: &registry.PluginEntry{
				Privileged:         true,
				PrivilegedApproved: true,
			},
			wantTier:           "privileged",
			wantIsolation:      "shared",
			wantPrivileged:     true,
			wantPrivilegedAppr: true,
		},
		{
			name: "manifest privileged without registry approval",
			manifest: &model.Manifest{
				Permissions: &model.ManifestPermissions{DatabaseTier: "privileged", Privileged: true},
			},
			wantTier:           "privileged",
			wantIsolation:      "shared",
			wantPrivileged:     true,
			wantPrivilegedAppr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tier, iso, priv, appr := normalizePluginDBTier(tc.manifest, tc.regEntry)
			assert.Equal(t, tc.wantTier, tier)
			assert.Equal(t, tc.wantIsolation, iso)
			assert.Equal(t, tc.wantPrivileged, priv)
			assert.Equal(t, tc.wantPrivilegedAppr, appr)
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
