// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package registry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOperatorRegistry_PrivilegedCRGateAndGitOpsPrecedence(t *testing.T) {
	reg := NewOperatorRegistry()

	// 1. Mode 4 Operator refuses to start a privileged plugin without privilegedApproved: true.
	err := reg.Upsert(PluginEntry{
		PluginID:           "com.mattermost.legal-hold",
		Placement:          PlacementRemote,
		Runtime:            RuntimeRunner,
		Namespace:          "mattermost",
		Privileged:         true,
		PrivilegedApproved: false,
	})
	require.ErrorIs(t, err, ErrPrivilegedNotApproved)
	_, ok := reg.Get("com.mattermost.legal-hold")
	assert.False(t, ok)

	// 2. Console install path refuses unless BOTH Privileged tier consent AND admin acknowledgement succeeded.
	err = reg.UpsertFromConsoleInstall(PluginEntry{
		PluginID:   "com.mattermost.legal-hold",
		Placement:  PlacementRemote,
		Runtime:    RuntimeRunner,
		Namespace:  "mattermost",
		Privileged: true,
	}, true, false)
	require.ErrorIs(t, err, ErrPrivilegedNotApproved)

	err = reg.UpsertFromConsoleInstall(PluginEntry{
		PluginID:   "com.mattermost.legal-hold",
		Placement:  PlacementRemote,
		Runtime:    RuntimeRunner,
		Namespace:  "mattermost",
		Privileged: true,
	}, false, true)
	require.ErrorIs(t, err, ErrPrivilegedNotApproved)

	// 3. Console install path sets privilegedApproved: true after both gates pass.
	err = reg.UpsertFromConsoleInstall(PluginEntry{
		PluginID:   "com.mattermost.legal-hold",
		Placement:  PlacementRemote,
		Runtime:    RuntimeRunner,
		Namespace:  "mattermost",
		Privileged: true,
	}, true, true)
	require.NoError(t, err)
	got, ok := reg.Get("com.mattermost.legal-hold")
	require.True(t, ok)
	assert.True(t, got.PrivilegedApproved)
	assert.Equal(t, "console", got.ManagedBy)

	// 4. GitOps CR takes precedence over Console mutations.
	require.NoError(t, reg.Upsert(PluginEntry{
		PluginID:           "com.mattermost.legal-hold",
		Placement:          PlacementRemote,
		Runtime:            RuntimeRunner,
		Namespace:          "mattermost",
		Privileged:         true,
		PrivilegedApproved: true,
		ManagedBy:          "gitops",
	}))
	err = reg.UpsertFromConsoleInstall(PluginEntry{
		PluginID:   "com.mattermost.legal-hold",
		Placement:  PlacementRemote,
		Runtime:    RuntimeRunner,
		Namespace:  "mattermost",
		Privileged: true,
	}, true, true)
	require.ErrorIs(t, err, ErrGitOpsPrecedence)
}
