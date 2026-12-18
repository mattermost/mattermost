// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// staleReplicaSessionStore answers GetSessions calls that do not ask for the master database
// with the sessions listed before, as a read replica that has not caught up with removals would.
type staleReplicaSessionStore struct {
	store.SessionStore
	before []*model.Session
}

func (s *staleReplicaSessionStore) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	if store.HasMaster(rctx.Context()) {
		return s.SessionStore.GetSessions(rctx, userID)
	}
	sessions := make([]*model.Session, 0, len(s.before))
	for _, session := range s.before {
		sessions = append(sessions, session.DeepCopy())
	}
	return sessions, nil
}

func TestSessionNotRecachedByBackgroundUpdatesAfterDeactivation(t *testing.T) {
	th := Setup(t)

	testCases := []struct {
		name string
		// inFlight deactivates the account while an update that already loaded session is running.
		inFlight func(t *testing.T, user *model.User, session *model.Session)
	}{
		{
			name: "last activity recorded after the deactivation",
			inFlight: func(t *testing.T, user *model.User, session *model.Session) {
				loaded := session.DeepCopy()
				loaded.LastActivityAt = model.GetMillis() - model.SessionActivityTimeout - 1000

				deactivateUserForTest(t, th, user.Id)

				th.App.Srv().Platform().UpdateLastActivityAtIfNeeded(*loaded)
			},
		},
		{
			name: "guest flag updated from a lagging replica after the deactivation",
			inFlight: func(t *testing.T, user *model.User, session *model.Session) {
				listed, err := th.App.Srv().Store().Session().GetSessions(th.Context, user.Id)
				require.NoError(t, err)
				require.NotEmpty(t, listed)
				loadedUser := user.DeepCopy()

				deactivateUserForTest(t, th, user.Id)

				overrideSessionStore(t, th, &staleReplicaSessionStore{SessionStore: th.App.Srv().Store().Session(), before: listed})
				_ = th.App.Srv().Platform().UpdateSessionsIsGuest(th.Context, loadedUser, true)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := th.CreateUser(t)
			session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
			require.Nil(t, appErr)

			tc.inFlight(t, user, session)

			_, getErr := th.App.GetSession(session.Token)
			assert.NotNil(t, getErr, "session of a deactivated account must not be usable after the deactivation")
		})
	}
}
