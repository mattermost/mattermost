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
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// TestMigration000247 covers the Release 1A phase 1 schema: sign-in record
// columns on Sessions and DesktopTokens and the SignInEvents table. The
// binary-only rollback depends on these being additive, so an older binary's
// column lists must keep working against them.
func TestMigration000247(t *testing.T) {
	logger := mlog.CreateTestLogger(t)
	settings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	if err != nil {
		t.Skip(err)
	}
	store, err := New(*settings, logger, nil)
	require.NoError(t, err)
	defer store.Close()
	master := store.GetMaster()
	rctx := request.TestContext(t)

	columnsOf := func(t *testing.T, table string) []string {
		t.Helper()
		var cols []string
		require.NoError(t, master.Select(&cols,
			`SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = ? ORDER BY column_name`, table))
		return cols
	}
	tableExists := func(t *testing.T, table string) bool {
		t.Helper()
		var n int
		require.NoError(t, master.Get(&n,
			`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?`, table))
		return n == 1
	}
	sessionRecordCols := []string{"authpolicyid", "confirmedat", "credentialtype", "identityid", "idtokencheck", "mfamethod", "providerid", "providersessionid", "sessionpolicyid", "signedinat"}
	desktopRecordCols := []string{"credentialtype", "identityid", "idtokencheck", "mfamethod", "providerid", "providersessionid", "signedinat"}

	t.Run("adds the columns and table", func(t *testing.T) {
		assert.Subset(t, columnsOf(t, "sessions"), sessionRecordCols)
		assert.Subset(t, columnsOf(t, "desktoptokens"), desktopRecordCols)
		assert.True(t, tableExists(t, "signinevents"))

		var indexes []string
		require.NoError(t, master.Select(&indexes, `SELECT indexname FROM pg_indexes WHERE tablename = 'signinevents' ORDER BY indexname`))
		assert.Equal(t, []string{
			"idx_signinevents_createat",
			"idx_signinevents_ipaddress_reason_lastat",
			"idx_signinevents_userid_createat",
			"signinevents_pkey",
		}, indexes)
	})

	t.Run("a session an older binary wrote reads with an empty record", func(t *testing.T) {
		id, token, userID := model.NewId(), model.NewId(), model.NewId()
		_, err := master.Exec(`INSERT INTO Sessions (Id, Token, CreateAt, ExpiresAt, LastActivityAt, UserId, DeviceId, Roles, IsOAuth, ExpiredNotify, Props)
			VALUES (?, ?, 1, 0, 1, ?, '', '', false, false, '{}')`, id, token, userID)
		require.NoError(t, err)

		got, err := store.Session().Get(rctx, id)
		require.NoError(t, err)
		assert.Empty(t, got.ProviderId)
		assert.Empty(t, got.MfaMethod)
		assert.Zero(t, got.SignedInAt)
		assert.Empty(t, got.ProviderSessionId)
	})

	t.Run("a session with a record reads back, and an older binary still reads it", func(t *testing.T) {
		s := &model.Session{
			UserId:            model.NewId(),
			IdentityId:        model.NewId(),
			ProviderId:        "saml",
			MfaMethod:         "provider",
			SignedInAt:        1234,
			CredentialType:    "sso",
			IdTokenCheck:      "",
			AuthPolicyId:      model.NewId(),
			SessionPolicyId:   model.NewId(),
			ProviderSessionId: "idx-1",
			ConfirmedAt:       1234,
		}
		saved, err := store.Session().Save(rctx, s)
		require.NoError(t, err)

		got, err := store.Session().Get(rctx, saved.Id)
		require.NoError(t, err)
		assert.Equal(t, s.IdentityId, got.IdentityId)
		assert.Equal(t, "saml", got.ProviderId)
		assert.Equal(t, "provider", got.MfaMethod)
		assert.EqualValues(t, 1234, got.SignedInAt)
		assert.Equal(t, "sso", got.CredentialType)
		assert.Equal(t, s.AuthPolicyId, got.AuthPolicyId)
		assert.Equal(t, s.SessionPolicyId, got.SessionPolicyId)
		assert.Equal(t, "idx-1", got.ProviderSessionId)
		assert.EqualValues(t, 1234, got.ConfirmedAt)

		var idTokenCheck *string
		require.NoError(t, master.Get(&idTokenCheck, `SELECT IdTokenCheck FROM Sessions WHERE Id = ?`, saved.Id))
		assert.Nil(t, idTokenCheck, "an unset value stays NULL, as an older binary leaves it")

		var legacy struct {
			Id     string
			UserId string
			Props  string
		}
		require.NoError(t, master.Get(&legacy, `SELECT Id, UserId, Props FROM Sessions WHERE Id = ?`, saved.Id))
		assert.Equal(t, saved.UserId, legacy.UserId)

		require.NoError(t, store.DesktopTokens().Insert(model.NewId(), model.GetMillis(), saved.UserId, nil), "an older binary's desktop token insert still works")
	})

	t.Run("down and up again", func(t *testing.T) {
		migrations := []string{
			"000252_create_signinevents_ipaddress_reason_lastat_index",
			"000251_create_signinevents_userid_createat_index",
			"000250_create_signinevents_createat_index",
			"000249_create_signinevents",
			"000248_add_sign_in_record_to_desktoptokens",
			"000247_add_sign_in_record_to_sessions",
		}
		for _, m := range migrations {
			_, err := master.ExecNoTimeout(readMigrationSQL(t, m+".down.sql"))
			require.NoError(t, err, m)
		}
		assert.NotContains(t, columnsOf(t, "sessions"), "providerid")
		assert.NotContains(t, columnsOf(t, "desktoptokens"), "providerid")
		assert.False(t, tableExists(t, "signinevents"))

		for _, m := range slices.Backward(migrations) {
			for range 2 {
				_, err := master.ExecNoTimeout(readMigrationSQL(t, m+".up.sql"))
				require.NoError(t, err, "%s must be safe to run twice", m)
			}
		}
		assert.Subset(t, columnsOf(t, "sessions"), sessionRecordCols)
		assert.True(t, tableExists(t, "signinevents"))
	})
}
