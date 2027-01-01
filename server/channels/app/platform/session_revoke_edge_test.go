// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type revokeTestListFailSessionStore struct {
	store.SessionStore
}

func (s *revokeTestListFailSessionStore) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	return nil, errRevokeTestStore
}

type revokeTestListFailStore struct {
	store.Store
	session store.SessionStore
	oauth   *revokeTestOAuthStore
}

func (s *revokeTestListFailStore) Session() store.SessionStore { return s.session }
func (s *revokeTestListFailStore) OAuth() store.OAuthStore     { return s.oauth }

func TestRevokeSessionsExceptDeletesGrantsWhenListingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	realStore := th.Service.Store

	userID := model.NewId()
	grantToken := model.NewId()
	_, err := realStore.OAuth().SaveAccessData(&model.AccessData{
		ClientId:     model.NewId(),
		UserId:       userID,
		Token:        grantToken,
		RefreshToken: model.NewId(),
		RedirectUri:  "http://example.com",
		ExpiresAt:    model.GetMillis() + dayInMillis,
	})
	require.NoError(t, err)

	authData, err := realStore.OAuth().SaveAuthData(&model.AuthData{
		ClientId:    model.NewId(),
		UserId:      userID,
		Code:        model.NewId(),
		ExpiresIn:   model.AuthCodeExpireTime,
		RedirectUri: "http://example.com",
		State:       "state",
		Scope:       "user",
	})
	require.NoError(t, err)

	ws := &revokeTestListFailStore{
		Store:   realStore,
		session: &revokeTestListFailSessionStore{SessionStore: realStore.Session()},
		oauth: &revokeTestOAuthStore{
			OAuthStore:           realStore.OAuth(),
			failRemoveAccessData: map[string]bool{},
		},
	}
	th.Service.Store = ws
	t.Cleanup(func() { th.Service.Store = realStore })

	_, err = th.Service.RevokeSessionsExcept(th.Context, userID, "")
	th.Service.Store = realStore

	require.Error(t, err, "a failure to list sessions must be reported")
	assert.ErrorIs(t, err, GetSessionError)

	// The grant and auth code deletes are by user and don't need the session list.
	assert.True(t, ws.oauth.called("PermanentDeleteAuthDataByUser"), "grant delete must still run")
	assert.True(t, ws.oauth.called("RemoveAuthDataByUserId"), "auth code delete must still run")

	_, err = realStore.OAuth().GetAccessData(grantToken)
	assert.Error(t, err, "the user's OAuth grants must be deleted")

	_, err = realStore.OAuth().GetAuthData(authData.Code)
	assert.Error(t, err, "the user's OAuth auth codes must be deleted")
}
