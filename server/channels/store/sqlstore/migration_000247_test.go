// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// withAttributeViews reverts 000247, putting back UserAttributeView and
// ChannelAttributeView as 000246 left them, and returns a function that drops
// them again. A test of an earlier migration's views calls it before reverting
// anything else. Restoring is left to the caller, as a defer, for the same
// reason as withoutLegacyAttributeView.
func withAttributeViews(t *testing.T, s *SqlStore) func() {
	t.Helper()
	_, err := s.GetMaster().ExecNoTimeout(readMigrationSQL(t, "000247_drop_attribute_views.down.sql"))
	require.NoError(t, err, "reverting 000247")
	return func() {
		_, err := s.GetMaster().ExecNoTimeout(readMigrationSQL(t, "000247_drop_attribute_views.up.sql"))
		assert.NoError(t, err, "re-applying 000247")
	}
}

func refreshAttributeViews(t *testing.T, s *SqlStore) {
	t.Helper()
	for _, view := range []string{"UserAttributeView", "ChannelAttributeView"} {
		_, err := s.GetMaster().Exec("REFRESH MATERIALIZED VIEW " + view)
		require.NoError(t, err, "refreshing %s", view)
	}
}

// TestMigration000247 verifies that the per-object-type views are gone, that
// AttributeView, kept for 11.10, is not, and that the down migration brings
// both views back.
func TestMigration000247(t *testing.T) {
	logger := mlog.CreateTestLogger(t)

	settings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	if err != nil {
		t.Skip(err)
	}

	store, err := New(*settings, logger, nil)
	require.NoError(t, err)
	defer store.Close()

	require.False(t, matviewExists(t, store, "UserAttributeView"))
	require.False(t, matviewExists(t, store, "ChannelAttributeView"))
	require.True(t, matviewExists(t, store, "AttributeView"), "the 11.10 view is kept")

	restore := withAttributeViews(t, store)
	require.True(t, matviewExists(t, store, "UserAttributeView"))
	require.True(t, matviewExists(t, store, "ChannelAttributeView"))
	refreshAttributeViews(t, store)

	restore()
	require.False(t, matviewExists(t, store, "UserAttributeView"))
	require.False(t, matviewExists(t, store, "ChannelAttributeView"))
	require.True(t, matviewExists(t, store, "AttributeView"))
}
