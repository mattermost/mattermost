// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// TestMigration000253 covers the Release 1A phase 2 schema. Every table is
// new, so an older binary after a binary-only rollback never reads them.
func TestMigration000253(t *testing.T) {
	logger := mlog.CreateTestLogger(t)
	settings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	if err != nil {
		t.Skip(err)
	}
	store, err := New(*settings, logger, nil)
	require.NoError(t, err)
	defer store.Close()
	master := store.GetMaster()

	tables := []string{"authenticationpolicies", "emergencysetuplinks", "pendingsignins", "sessionpolicies", "settingscopyrecords"}
	existingTables := func(t *testing.T) []string {
		t.Helper()
		var names []string
		require.NoError(t, master.Select(&names,
			`SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ANY(?) ORDER BY table_name`, tables))
		return names
	}
	indexesOf := func(t *testing.T, table string) []string {
		t.Helper()
		var names []string
		require.NoError(t, master.Select(&names, `SELECT indexname FROM pg_indexes WHERE tablename = ? ORDER BY indexname`, table))
		return names
	}

	assertSchema := func(t *testing.T) {
		t.Helper()
		assert.Equal(t, tables, existingTables(t))
		assert.Equal(t, []string{"authenticationpolicies_pkey", "idx_authenticationpolicies_builtin"}, indexesOf(t, "authenticationpolicies"))
		assert.Equal(t, []string{"idx_sessionpolicies_builtin", "sessionpolicies_pkey"}, indexesOf(t, "sessionpolicies"))
		assert.Equal(t, []string{"idx_pendingsignins_expiresat", "pendingsignins_pkey"}, indexesOf(t, "pendingsignins"))
		assert.Equal(t, []string{"emergencysetuplinks_pkey", "idx_emergencysetuplinks_expiresat", "idx_emergencysetuplinks_userid"}, indexesOf(t, "emergencysetuplinks"))
		assert.Equal(t, []string{"settingscopyrecords_pkey"}, indexesOf(t, "settingscopyrecords"))
	}

	t.Run("adds the tables and indexes", func(t *testing.T) {
		assertSchema(t)
	})

	t.Run("a second built-in row of a kind is refused", func(t *testing.T) {
		_, err := master.Exec(`DELETE FROM AuthenticationPolicies`)
		require.NoError(t, err)
		insert := `INSERT INTO AuthenticationPolicies (Id, Name, Position, Mode, BuiltIn, CreateAt, UpdateAt) VALUES (?, 'Default', 1, 'enforced', ?, 1, 1)`
		_, err = master.Exec(insert, model.NewId(), model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		_, err = master.Exec(insert, model.NewId(), model.AuthenticationPolicyBuiltInDefault)
		require.Error(t, err)
		_, err = master.Exec(insert, model.NewId(), "")
		require.NoError(t, err)
		_, err = master.Exec(insert, model.NewId(), "")
		require.NoError(t, err, "policies an admin adds are not built in and may be many")
		_, err = master.Exec(`DELETE FROM AuthenticationPolicies`)
		require.NoError(t, err)
	})

	t.Run("down and up again", func(t *testing.T) {
		migrations := []string{
			"000262_create_settingscopyrecords",
			"000261_create_emergencysetuplinks_userid_index",
			"000260_create_emergencysetuplinks_expiresat_index",
			"000259_create_emergencysetuplinks",
			"000258_create_pendingsignins_expiresat_index",
			"000257_create_pendingsignins",
			"000256_create_sessionpolicies_builtin_index",
			"000255_create_sessionpolicies",
			"000254_create_authenticationpolicies_builtin_index",
			"000253_create_authenticationpolicies",
		}
		for _, m := range migrations {
			for range 2 {
				_, err := master.ExecNoTimeout(readMigrationSQL(t, m+".down.sql"))
				require.NoError(t, err, "%s must be safe to run twice", m)
			}
		}
		assert.Empty(t, existingTables(t))

		for _, m := range slices.Backward(migrations) {
			for range 2 {
				_, err := master.ExecNoTimeout(readMigrationSQL(t, m+".up.sql"))
				require.NoError(t, err, "%s must be safe to run twice", m)
			}
		}
		assertSchema(t)
	})
}
