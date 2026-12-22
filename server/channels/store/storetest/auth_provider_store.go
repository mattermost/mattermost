// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const encryptedSecret = "v1:00ff00ff00ff00ff:c2VjcmV0"

func TestAuthProviderStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("SaveAndGet", func(t *testing.T) { testAuthProviderSaveAndGet(t, ss, s) })
	t.Run("GetAll", func(t *testing.T) { testAuthProviderGetAll(t, ss, s) })
	t.Run("Update", func(t *testing.T) { testAuthProviderUpdate(t, ss, s) })
	t.Run("UpdateConcurrently", func(t *testing.T) { testAuthProviderUpdateConcurrently(t, ss, s) })
	t.Run("Delete", func(t *testing.T) { testAuthProviderDelete(t, ss, s) })
	t.Run("Invalid", func(t *testing.T) { testAuthProviderInvalid(t, ss, s) })
	t.Run("UnreadableRow", func(t *testing.T) { testAuthProviderUnreadableRow(t, ss, s) })
	t.Run("DatabaseErrors", func(t *testing.T) { testAuthProviderDatabaseErrors(t, ss, s) })
}

func resetAuthProviders(t *testing.T, s SqlStore) {
	t.Helper()
	deleteRows := func() {
		_, err := s.GetMaster().Exec("DELETE FROM AuthProviders")
		require.NoError(t, err)
	}
	deleteRows()
	t.Cleanup(deleteRows)
}

func fullAuthProvider() *model.AuthProvider {
	return &model.AuthProvider{
		Id:               model.NewId(),
		Type:             model.SignInProviderOpenId,
		Name:             "Partner",
		Enabled:          true,
		EmailDomains:     []string{"example.com", "partner.example.com"},
		MfaMapping:       model.ProviderMfaMapping{Acr: []string{"phr"}, Amr: []string{"mfa", "otp"}, AuthnContext: []string{"ctx"}},
		Settings:         json.RawMessage(`{"Id": "client", "Scope": "openid"}`),
		ProtectedSecrets: model.ProtectedSecrets{"Secret": encryptedSecret},
		UsedBy:           model.AuthProviderUsedByGuests,
		OnSignInPage:     true,
		DisplayOrder:     3,
		ButtonColor:      "#145DBF",
		CreateAccounts:   true,
		SessionPolicyId:  model.NewId(),
	}
}

func builtInAuthProvider(id string) *model.AuthProvider {
	return &model.AuthProvider{Id: id, Type: id, BuiltIn: true}
}

func testAuthProviderSaveAndGet(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	_, err := ss.AuthProvider().Get(model.SignInProviderSaml)
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, err, &nfErr)

	full := fullAuthProvider()
	saved, err := ss.AuthProvider().Save(full)
	require.NoError(t, err)
	assert.Zero(t, full.CreateAt, "the caller's provider is left as it was")
	assert.NotZero(t, saved.CreateAt)
	assert.Equal(t, saved.CreateAt, saved.UpdateAt)

	got, err := ss.AuthProvider().Get(full.Id)
	require.NoError(t, err)
	assert.Equal(t, saved, got)

	want := full.Clone()
	want.CreateAt, want.UpdateAt = got.CreateAt, got.UpdateAt
	assert.JSONEq(t, string(want.Settings), string(got.Settings))
	want.Settings = got.Settings
	assert.Equal(t, want, got)

	_, err = ss.AuthProvider().Save(full)
	var conflictErr *store.ErrConflict
	require.ErrorAs(t, err, &conflictErr)

	saved, err = ss.AuthProvider().Save(builtInAuthProvider(model.SignInProviderSaml))
	require.NoError(t, err)
	assert.Equal(t, []string{}, saved.EmailDomains)
	assert.Equal(t, model.ProviderMfaMapping{Acr: []string{}, Amr: []string{}, AuthnContext: []string{}}, saved.MfaMapping)
	assert.JSONEq(t, `{}`, string(saved.Settings))
	assert.Equal(t, model.ProtectedSecrets{}, saved.ProtectedSecrets)
	assert.False(t, saved.OnSignInPage)
	assert.False(t, saved.CreateAccounts)
}

func testAuthProviderGetAll(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	all, err := ss.AuthProvider().GetAll()
	require.NoError(t, err)
	assert.Equal(t, []*model.AuthProvider{}, all)

	for id, order := range map[string]int{model.SignInProviderSaml: 1, model.SignInProviderLdap: 1, model.SignInProviderEmail: 2, model.SignInProviderPasskey: 0} {
		provider := builtInAuthProvider(id)
		provider.DisplayOrder = order
		_, err = ss.AuthProvider().Save(provider)
		require.NoError(t, err)
	}
	all, err = ss.AuthProvider().GetAll()
	require.NoError(t, err)
	var ids []string
	for _, provider := range all {
		ids = append(ids, provider.Id)
	}
	assert.Equal(t, []string{model.SignInProviderPasskey, model.SignInProviderLdap, model.SignInProviderSaml, model.SignInProviderEmail}, ids)
}

func testAuthProviderUpdate(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	first, err := ss.AuthProvider().Save(fullAuthProvider())
	require.NoError(t, err)

	change := first.Clone()
	change.Name = "Renamed"
	change.Enabled = false
	change.EmailDomains = nil
	change.MfaMapping = model.ProviderMfaMapping{}
	change.Settings = json.RawMessage(`{"Id": "other"}`)
	change.ProtectedSecrets = nil
	change.UsedBy = model.AuthProviderUsedByUsers
	change.OnSignInPage = false
	change.DisplayOrder = 9
	change.ButtonColor = ""
	change.CreateAccounts = false
	change.SessionPolicyId = ""
	change.CreateAt = 1
	second, err := ss.AuthProvider().Update(change, first.UpdateAt)
	require.NoError(t, err)
	assert.Greater(t, second.UpdateAt, first.UpdateAt)

	want := change.Clone()
	want.SetDefaults()
	want.CreateAt, want.UpdateAt = first.CreateAt, second.UpdateAt
	assert.Equal(t, want, second, "everything but the creation time changes")
	stored, err := ss.AuthProvider().Get(first.Id)
	require.NoError(t, err)
	assert.Equal(t, second, stored)

	t.Run("from an older version", func(t *testing.T) {
		stale := first.Clone()
		stale.Name = "Lost"
		_, err := ss.AuthProvider().Update(stale, first.UpdateAt)
		var conflictErr *store.ErrConflict
		require.ErrorAs(t, err, &conflictErr)
		got, err := ss.AuthProvider().Get(first.Id)
		require.NoError(t, err)
		assert.Equal(t, second, got)
	})

	t.Run("to another type", func(t *testing.T) {
		other := second.Clone()
		other.Type = model.SignInProviderSaml
		_, err := ss.AuthProvider().Update(other, second.UpdateAt)
		var invalidErr *store.ErrInvalidInput
		require.ErrorAs(t, err, &invalidErr)
	})

	t.Run("that does not exist", func(t *testing.T) {
		_, err := ss.AuthProvider().Update(fullAuthProvider(), 1)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
	})
}

func testAuthProviderUpdateConcurrently(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	saved, err := ss.AuthProvider().Save(fullAuthProvider())
	require.NoError(t, err)

	var updated, conflicts atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := ss.AuthProvider().Update(saved, saved.UpdateAt)
			var conflictErr *store.ErrConflict
			if err == nil {
				updated.Add(1)
			} else if assert.ErrorAs(t, err, &conflictErr) {
				conflicts.Add(1)
			}
		})
	}
	wg.Wait()
	assert.EqualValues(t, 1, updated.Load())
	assert.EqualValues(t, 7, conflicts.Load())
}

func testAuthProviderDelete(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	saved, err := ss.AuthProvider().Save(fullAuthProvider())
	require.NoError(t, err)
	_, err = ss.AuthProvider().Save(builtInAuthProvider(model.SignInProviderSaml))
	require.NoError(t, err)

	require.NoError(t, ss.AuthProvider().Delete(saved.Id))
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, ss.AuthProvider().Delete(saved.Id), &nfErr)

	var invalidErr *store.ErrInvalidInput
	require.ErrorAs(t, ss.AuthProvider().Delete(model.SignInProviderSaml), &invalidErr)
	_, err = ss.AuthProvider().Get(model.SignInProviderSaml)
	require.NoError(t, err)
}

func testAuthProviderInvalid(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	saved, err := ss.AuthProvider().Save(fullAuthProvider())
	require.NoError(t, err)

	for name, change := range map[string]func(*model.AuthProvider){
		"unknown type":         func(p *model.AuthProvider) { p.Type = "kerberos" },
		"invalid ID":           func(p *model.AuthProvider) { p.Id = "contract_a" },
		"secret in plain text": func(p *model.AuthProvider) { p.ProtectedSecrets = model.ProtectedSecrets{"Secret": "s3cret"} },
	} {
		t.Run(name, func(t *testing.T) {
			provider := fullAuthProvider()
			change(provider)
			var appErr *model.AppError
			_, err := ss.AuthProvider().Save(provider)
			require.ErrorAs(t, err, &appErr)

			provider = saved.Clone()
			change(provider)
			_, err = ss.AuthProvider().Update(provider, saved.UpdateAt)
			require.ErrorAs(t, err, &appErr)
		})
	}
	assert.Equal(t, 1, countRows(t, s, "AuthProviders"))
}

func testAuthProviderUnreadableRow(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)

	_, err := s.GetMaster().Exec(`INSERT INTO AuthProviders (Id, Type, EmailDomains, CreateAt, UpdateAt) VALUES ('broken', 'saml', '{}', 1, 1)`)
	require.NoError(t, err)
	_, err = ss.AuthProvider().Get("broken")
	require.ErrorContains(t, err, "broken")
	_, err = ss.AuthProvider().GetAll()
	require.ErrorContains(t, err, "broken")
}

func testAuthProviderDatabaseErrors(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthProviders(t, s)
	_, err := s.GetMaster().Exec(`ALTER TABLE AuthProviders RENAME TO AuthProvidersAway`)
	require.NoError(t, err)
	defer func() {
		_, err = s.GetMaster().Exec(`ALTER TABLE AuthProvidersAway RENAME TO AuthProviders`)
		require.NoError(t, err)
	}()

	provider := fullAuthProvider()
	_, err = ss.AuthProvider().Save(provider)
	assert.ErrorContains(t, err, "failed to save")
	_, err = ss.AuthProvider().Update(provider, 1)
	assert.ErrorContains(t, err, "failed to update")
	_, err = ss.AuthProvider().Get(provider.Id)
	assert.ErrorContains(t, err, "failed to get")
	_, err = ss.AuthProvider().GetAll()
	assert.ErrorContains(t, err, "failed to get")
	assert.ErrorContains(t, ss.AuthProvider().Delete(provider.Id), "failed to delete")
}
