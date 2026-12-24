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

// TestMigration000263 covers the AuthProviders table. The table is new, so an
// older binary after a binary-only rollback never reads it.
func TestMigration000263(t *testing.T) {
	logger := mlog.CreateTestLogger(t)
	settings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	if err != nil {
		t.Skip(err)
	}
	store, err := New(*settings, logger, nil)
	require.NoError(t, err)
	defer store.Close()
	master := store.GetMaster()

	columns := func(t *testing.T) []string {
		t.Helper()
		var names []string
		require.NoError(t, master.Select(&names,
			`SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'authproviders' ORDER BY column_name`))
		return names
	}
	want := []string{
		"builtin", "buttoncolor", "createaccounts", "createat", "displayorder", "emaildomains", "enabled", "id", "mfamapping", "name",
		"onsigninpage", "protectedsecrets", "sessionpolicyid", "settings", "type", "updateat", "usedby",
	}
	require.Equal(t, want, columns(t))

	t.Run("a row with only the required columns reads with the defaults", func(t *testing.T) {
		_, err := master.Exec(`INSERT INTO AuthProviders (Id, Type, BuiltIn, CreateAt, UpdateAt) VALUES ('saml', 'saml', true, 1, 1)`)
		require.NoError(t, err)
		provider, err := store.AuthProvider().Get(model.SignInProviderSaml)
		require.NoError(t, err)
		assert.Nil(t, provider.IsValid())
		assert.False(t, provider.Enabled, "a provider starts off")
		assert.True(t, provider.OnSignInPage)
		assert.True(t, provider.CreateAccounts)
	})

	t.Run("down and up twice", func(t *testing.T) {
		for range 2 {
			for range 2 {
				_, err := master.ExecNoTimeout(readMigrationSQL(t, "000263_create_authproviders.down.sql"))
				require.NoError(t, err, "down must be safe to run twice")
			}
			assert.Empty(t, columns(t))
			for range 2 {
				_, err := master.ExecNoTimeout(readMigrationSQL(t, "000263_create_authproviders.up.sql"))
				require.NoError(t, err, "up must be safe to run twice")
			}
			assert.Equal(t, want, columns(t))
		}
	})
}
