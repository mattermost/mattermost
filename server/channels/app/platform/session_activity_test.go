// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestWebSocketActivityRecordsSessionActivity(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupChallengeHelper(t)
	s := httptest.NewServer(discardingWebsocketHandler())
	t.Cleanup(s.Close)

	staleConn := func(t *testing.T) (*WebConn, *model.Session, int64) {
		t.Helper()
		session := createUserSession(t, th, th.BasicUser.Id)
		wc := newChallengeWebConn(t, th, s.Listener.Addr(), session)
		stale := model.GetMillis() - time.Hour.Milliseconds()
		require.NoError(t, th.Service.Store.Session().UpdateLastActivityAt(session.Id, stale))
		staleSession := session.DeepCopy()
		staleSession.LastActivityAt = stale
		wc.SetSession(staleSession)
		wc.SetSessionExpiresAt(model.GetMillis() + time.Hour.Milliseconds())
		return wc, session, stale
	}
	serveAction := func(wc *WebConn) {
		th.Service.WebSocketRouter.ServeWebSocket(wc, &model.WebSocketRequest{Seq: 2, Action: "user_typing"})
	}
	storedActivity := func(t *testing.T, id string) int64 {
		t.Helper()
		session, err := th.Service.Store.Session().Get(th.Context, id)
		require.NoError(t, err)
		return session.LastActivityAt
	}

	t.Run("a message moves the session's activity time on", func(t *testing.T) {
		th.Service.SetMultiAuthPolicyEnabled(true)
		defer th.Service.SetMultiAuthPolicyEnabled(false)
		wc, session, stale := staleConn(t)

		serveAction(wc)
		assert.Greater(t, storedActivity(t, session.Id), stale)
		assert.Greater(t, wc.GetSession().LastActivityAt, stale, "the connection keeps the new time, so the next message writes nothing")
	})

	t.Run("with the flag off the time is left as it is", func(t *testing.T) {
		wc, session, stale := staleConn(t)

		serveAction(wc)
		assert.Equal(t, stale, storedActivity(t, session.Id))
	})
}
