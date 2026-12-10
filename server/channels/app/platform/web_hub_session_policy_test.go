// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"encoding/json"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestWebConnSessionMetadata(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupChallengeHelper(t)
	s := httptest.NewServer(discardingWebsocketHandler())
	t.Cleanup(s.Close)

	signedIn := model.GetMillis() - 10_000
	session := &model.Session{
		Id:              model.NewId(),
		UserId:          th.BasicUser.Id,
		SessionPolicyId: "policy-1",
		SignedInAt:      signedIn,
		Token:           model.NewId(),
	}
	wc := newChallengeWebConn(t, th, s.Listener.Addr(), session)

	assert.Equal(t, session.Id, wc.SessionID())
	assert.Equal(t, "policy-1", wc.SessionPolicyID())
	assert.Equal(t, signedIn, wc.SignedInAt())

	// InvalidateCache clears the cached session object, but keeps the metadata
	// so hub close-by-session and close-by-policy still match.
	wc.InvalidateCache()
	assert.Nil(t, wc.GetSession())
	assert.Equal(t, session.Id, wc.SessionID())
	assert.Equal(t, "policy-1", wc.SessionPolicyID())
	assert.Equal(t, signedIn, wc.SignedInAt())
}

func TestWebHubCloseAndPeriodicSessionPolicyEnforcement(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupChallengeHelper(t)
	s := httptest.NewServer(discardingWebsocketHandler())
	t.Cleanup(s.Close)

	fakeClock := clockwork.NewFakeClock()
	th.Service.SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.Service.SetMultiAuthPolicyEnabled(false) })
	th.Service.HubStop()
	th.Service.SetSessionPolicyClock(fakeClock, time.Minute)
	th.Service.hubStart(nil)
	fakeClock.BlockUntil(len(th.Service.hubs))

	register := func(userID, policyID string) *WebConn {
		sess := &model.Session{
			Id:              model.NewId(),
			UserId:          userID,
			SessionPolicyId: policyID,
			SignedInAt:      model.GetMillis(),
			Token:           model.NewId(),
		}
		wc := newChallengeWebConn(t, th, s.Listener.Addr(), sess)
		wc.SetSessionExpiresAt(model.GetMillis() + time.Hour.Milliseconds())
		require.NoError(t, th.Service.HubRegister(wc))
		return wc
	}

	waitClosed := func(t *testing.T, wc *WebConn) {
		t.Helper()
		require.Eventually(t, func() bool {
			return wc.sendClosed.Load()
		}, 5*time.Second, 10*time.Millisecond)
		assert.Equal(t, int32(model.WebSocketCloseSessionExpired), wc.closeCode.Load())
	}

	t.Run("close by session closes only that session", func(t *testing.T) {
		userID := model.NewId()
		c1 := register(userID, "p1")
		c2 := register(userID, "p1")

		th.Service.CloseWebConnsForSession(userID, c1.SessionID())
		waitClosed(t, c1)
		assert.False(t, c2.sendClosed.Load())
		th.Service.HubUnregister(c2)
	})

	t.Run("close by user closes all connections for that user", func(t *testing.T) {
		u1, u2 := model.NewId(), model.NewId()
		c1 := register(u1, "p1")
		c2 := register(u1, "p2")
		other := register(u2, "p1")

		th.Service.CloseWebConnsForUser(u1)
		waitClosed(t, c1)
		waitClosed(t, c2)
		assert.False(t, other.sendClosed.Load())
		th.Service.HubUnregister(other)
	})

	t.Run("cluster event closes connections by session policy", func(t *testing.T) {
		c1 := register(model.NewId(), "policy-evict")
		c2 := register(model.NewId(), "policy-keep")

		data, err := json.Marshal(closeWebConnsMsg{SessionPolicyID: "policy-evict"})
		require.NoError(t, err)
		th.Service.clusterCloseWebConnsHandler(&model.ClusterMessage{
			Event: model.ClusterEventCloseWebConns,
			Data:  data,
		})

		waitClosed(t, c1)
		assert.False(t, c2.sendClosed.Load())
		th.Service.HubUnregister(c2)
	})

	t.Run("periodic check with FakeClock closes ended sessions", func(t *testing.T) {
		var endPolicy atomic.Value
		endPolicy.Store("")
		th.Service.SetSessionEndChecker(func(sess *model.Session) string {
			if sess.SessionPolicyId == endPolicy.Load().(string) {
				return "idle_timeout"
			}
			return ""
		})
		t.Cleanup(func() { th.Service.SetSessionEndChecker(nil) })

		c1 := register(model.NewId(), "policy-idle")
		c2 := register(model.NewId(), "policy-ok")

		// Advance clock before policy ends: both stay open.
		fakeClock.Advance(time.Minute)
		time.Sleep(30 * time.Millisecond)
		assert.False(t, c1.sendClosed.Load())
		assert.False(t, c2.sendClosed.Load())

		// Now policy-idle fails the check; next tick closes c1 with 4001.
		endPolicy.Store("policy-idle")
		fakeClock.Advance(time.Minute)
		waitClosed(t, c1)
		assert.False(t, c2.sendClosed.Load())
		th.Service.HubUnregister(c2)
	})
}
