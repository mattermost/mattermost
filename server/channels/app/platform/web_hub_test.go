// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
	platform_mocks "github.com/mattermost/mattermost/server/v8/channels/app/platform/mocks"
	smocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

func dummyWebsocketHandler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		upgrader := &websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
		}
		conn, err := upgrader.Upgrade(w, req, nil)
		for err == nil {
			_, _, err = conn.ReadMessage()
		}
		if _, ok := err.(*websocket.CloseError); !ok {
			require.NoError(t, err)
		}
	}
}

func registerDummyWebConn(t *testing.T, th *TestHelper, addr net.Addr, session *model.Session) *WebConn {
	d := websocket.Dialer{}
	c, _, err := d.Dial("ws://"+addr.String()+"/ws", nil)
	require.NoError(t, err)

	cfg := &WebConnConfig{
		WebSocket: c,
		Session:   *session,
		TFunc:     i18n.IdentityTfunc(),
		Locale:    "en",
	}
	wc := th.Service.NewWebConn(cfg, th.Suite, &hookRunner{})
	require.NoError(t, th.Service.HubRegister(wc))
	go wc.Pump()
	return wc
}

// loadChannelIDs loads a user's channel IDs the way Hub.Register does.
func loadChannelIDs(tb testing.TB, th *TestHelper, userID string) channelList {
	tb.Helper()
	channelIDs, err := th.Service.loadChannelMembership(userID)
	require.NoError(tb, err)
	return channelIDs
}

func TestHubStopWithMultipleConnections(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	s := httptest.NewServer(dummyWebsocketHandler(t))
	defer s.Close()

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	wc1 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	wc2 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	wc3 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	defer wc1.Close()
	defer wc2.Close()
	defer wc3.Close()
}

// TestHubStopRaceCondition verifies that attempts to use the hub after it has shutdown does not
// block the caller indefinitely.
func TestHubStopRaceCondition(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	s := httptest.NewServer(dummyWebsocketHandler(t))

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	wc1 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	defer wc1.Close()

	hub := th.Service.hubs[0]
	th.Shutdown(t)

	done := make(chan bool)
	go func() {
		wc4 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
		wc5 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
		require.NoError(t, hub.Register(wc4))
		require.NoError(t, hub.Register(wc5))

		hub.UpdateActivity("userId", "sessionToken", 0)

		for i := 0; i <= broadcastQueueSize; i++ {
			hub.Broadcast(model.NewWebSocketEvent("", "", "", "", nil, ""))
		}

		hub.InvalidateUser("userId")
		hub.Unregister(wc4)
		hub.Unregister(wc5)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		require.FailNow(t, "hub call did not return within 15 seconds after stop")
	}
}

func TestHubSessionRevokeRace(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	// This needs to be false for the condition to trigger
	th.Service.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ExtendSessionLengthWithActivity = false
	})

	s := httptest.NewServer(dummyWebsocketHandler(t))
	defer s.Close()

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: model.NewId(),
	})
	require.NoError(t, err)

	wc1 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	hub := th.Service.GetHubForUserId(wc1.UserId)

	done := make(chan bool)

	time.Sleep(2 * time.Second)
	// We override the LastActivityAt which happens in NewWebConn.
	// This is needed to call RevokeSessionById which triggers the race.

	err = th.Service.AddSessionToCache(session)
	require.NoError(t, err)

	go func() {
		for i := 0; i <= broadcastQueueSize; i++ {
			hub.Broadcast(model.NewWebSocketEvent("", "teamID", "", "", nil, ""))
		}
		close(done)
	}()

	// This call should happen _after_ !wc.IsAuthenticated() and _before_wc.isMemberOfTeam().
	// There's no guarantee this will happen. But that's our best bet to trigger this race.
	wc1.InvalidateCache()

	for range 10 {
		// If broadcast buffer has not emptied,
		// we sleep for a second and check again
		if len(hub.broadcast) > 0 {
			time.Sleep(time.Second)
			continue
		}
	}
	if len(hub.broadcast) > 0 {
		require.Fail(t, "hub is deadlocked")
	}
}

func TestHubUnregisterKeepsDeactivatedUsersLastActivity(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	s := httptest.NewServer(dummyWebsocketHandler(t))
	defer s.Close()

	lastActivityAt := model.GetMillis() - time.Hour.Milliseconds()

	// connect registers a connection for the user, then seeds an old
	// LastActivityAt with the given presence.
	connect := func(user *model.User, presence string) *WebConn {
		session, err := th.Service.CreateSession(th.Context, &model.Session{UserId: user.Id})
		require.NoError(t, err)
		wc := registerDummyWebConn(t, th, s.Listener.Addr(), session)

		// NewWebConn sets the user online asynchronously: wait for it, so
		// that it can't overwrite the seeded status.
		require.Eventually(t, func() bool {
			status, appErr := th.Service.GetStatus(user.Id)
			return appErr == nil && status.Status == model.StatusOnline
		}, 5*time.Second, 50*time.Millisecond)
		th.Service.SaveAndBroadcastStatus(&model.Status{UserId: user.Id, Status: presence, LastActivityAt: lastActivityAt})
		return wc
	}

	deactivated, err := th.Service.Store.User().Save(th.Context, &model.User{
		Email:    model.NewTestEmail(),
		Username: "un_" + model.NewId(),
		Password: model.NewTestPassword(),
		DeleteAt: model.GetMillis(),
	})
	require.NoError(t, err)
	active := th.CreateUserOrGuest(t, false)

	// Deactivation has already set the deactivated user offline.
	deactivatedConn := connect(deactivated, model.StatusOffline)
	activeConn := connect(active, model.StatusOnline)

	// Disconnect the deactivated user and wait for their disconnect callback
	// to finish. Close returns once the hub has received the unregister; the
	// hub answers IsRegistered only after handling it, which includes starting
	// the callback through ProcessAsync; and every semaphore slot is free only
	// once that callback has returned.
	deactivatedConn.Close()
	hub := th.Service.GetHubForUserId(deactivated.Id)
	hub.IsRegistered(deactivated.Id, deactivatedConn.GetSessionToken())
	for range hubSemaphoreCount {
		hub.hubSemaphore <- struct{}{}
	}
	for range hubSemaphoreCount {
		<-hub.hubSemaphore
	}

	// Without the guard, the deactivated user's update would be queued before
	// the active user's, and the status processor caches a batch before it
	// saves it: once the active user's update is in the database, the
	// deactivated user's would be in the cache.
	activeConn.Close()
	require.Eventually(t, func() bool {
		status, err := th.Service.Store.Status().Get(active.Id)
		return err == nil && status.Status == model.StatusOffline && status.LastActivityAt > lastActivityAt
	}, 5*time.Second, 100*time.Millisecond, "an active user's disconnect should still advance their last activity")

	status, appErr := th.Service.GetStatus(deactivated.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.StatusOffline, status.Status)
	assert.Equal(t, lastActivityAt, status.LastActivityAt, "a deactivated user's disconnect must not advance their last activity")
}

func TestHubConnIndex(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	_, err := th.Service.Store.Channel().SaveMember(th.Context, &model.ChannelMember{
		ChannelId:   th.BasicChannel.Id,
		UserId:      th.BasicUser.Id,
		NotifyProps: model.GetDefaultChannelNotifyProps(),
		SchemeGuest: th.BasicUser.IsGuest(),
		SchemeUser:  !th.BasicUser.IsGuest(),
	})
	require.NoError(t, err)
	_, err = th.Service.Store.Channel().SaveMember(th.Context, &model.ChannelMember{
		ChannelId:   th.BasicChannel.Id,
		UserId:      th.BasicUser2.Id,
		NotifyProps: model.GetDefaultChannelNotifyProps(),
		SchemeGuest: th.BasicUser2.IsGuest(),
		SchemeUser:  !th.BasicUser2.IsGuest(),
	})
	require.NoError(t, err)

	for _, fastIterate := range []bool{true, false} {
		t.Run(fmt.Sprintf("fastIterate=%t", fastIterate), func(t *testing.T) {
			t.Run("Basic", func(t *testing.T) {
				connIndex := newHubConnectionIndex(1*time.Second, fastIterate)

				// User1
				wc1 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   model.NewId(),
				}
				wc1.SetConnectionID(model.NewId())
				wc1.SetSession(&model.Session{})

				// User2
				wc2 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   model.NewId(),
				}
				wc2.SetConnectionID(model.NewId())
				wc2.SetSession(&model.Session{})

				wc3 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   wc2.UserId,
				}
				wc3.SetConnectionID(model.NewId())
				wc3.SetSession(&model.Session{})

				wc4 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   wc2.UserId,
				}
				wc4.SetConnectionID(model.NewId())
				wc4.SetSession(&model.Session{})

				connIndex.Add(wc1, channelList{})
				connIndex.Add(wc2, channelList{})
				connIndex.Add(wc3, channelList{})
				connIndex.Add(wc4, channelList{})

				t.Run("Basic", func(t *testing.T) {
					assert.True(t, connIndex.Has(wc1))
					assert.True(t, connIndex.Has(wc2))

					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc2.UserId)), []*WebConn{wc2, wc3, wc4})
					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc1.UserId)), []*WebConn{wc1})
					assert.True(t, connIndex.Has(wc2))
					assert.True(t, connIndex.Has(wc1))
					assert.Len(t, connIndex.All(), 4)
				})

				t.Run("RemoveMiddleUser2", func(t *testing.T) {
					connIndex.Remove(wc3) // Remove from middle from user2

					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc2.UserId)), []*WebConn{wc2, wc4})
					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc1.UserId)), []*WebConn{wc1})
					assert.True(t, connIndex.Has(wc2))
					assert.False(t, connIndex.Has(wc3))
					assert.True(t, connIndex.Has(wc4))
					assert.Len(t, connIndex.All(), 3)
				})

				t.Run("RemoveUser1", func(t *testing.T) {
					connIndex.Remove(wc1) // Remove sole connection from user1

					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc2.UserId)), []*WebConn{wc2, wc4})
					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc1.UserId)), []*WebConn{})
					assert.Len(t, slices.Collect(connIndex.ForUser(wc1.UserId)), 0)
					assert.Len(t, connIndex.All(), 2)
					assert.False(t, connIndex.Has(wc1))
					assert.True(t, connIndex.Has(wc2))
				})

				t.Run("RemoveEndUser2", func(t *testing.T) {
					connIndex.Remove(wc4) // Remove from end from user2

					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc2.UserId)), []*WebConn{wc2})
					assert.ElementsMatch(t, slices.Collect(connIndex.ForUser(wc1.UserId)), []*WebConn{})
					assert.True(t, connIndex.Has(wc2))
					assert.False(t, connIndex.Has(wc3))
					assert.False(t, connIndex.Has(wc4))
					assert.Len(t, connIndex.All(), 1)
				})
			})

			t.Run("ByConnectionId", func(t *testing.T) {
				connIndex := newHubConnectionIndex(1*time.Second, fastIterate)

				// User1
				wc1ID := model.NewId()
				wc1 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   th.BasicUser.Id,
				}
				wc1.SetConnectionID(wc1ID)
				wc1.SetSession(&model.Session{})

				// User2
				wc2ID := model.NewId()
				wc2 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   th.BasicUser2.Id,
				}
				wc2.SetConnectionID(wc2ID)
				wc2.SetSession(&model.Session{})

				wc3ID := model.NewId()
				wc3 := &WebConn{
					Platform: th.Service,
					Suite:    th.Suite,
					UserId:   wc2.UserId,
				}
				wc3.SetConnectionID(wc3ID)
				wc3.SetSession(&model.Session{})

				t.Run("no connections", func(t *testing.T) {
					assert.False(t, connIndex.Has(wc1))
					assert.False(t, connIndex.Has(wc2))
					assert.False(t, connIndex.Has(wc3))
					assert.Empty(t, connIndex.byConnectionId)
				})

				t.Run("adding", func(t *testing.T) {
					connIndex.Add(wc1, channelList{})
					connIndex.Add(wc3, channelList{})

					assert.Len(t, connIndex.byConnectionId, 2)
					assert.Equal(t, wc1, connIndex.ForConnection(wc1ID))
					assert.Equal(t, wc3, connIndex.ForConnection(wc3ID))
					assert.Equal(t, (*WebConn)(nil), connIndex.ForConnection(wc2ID))
				})

				t.Run("removing", func(t *testing.T) {
					connIndex.Remove(wc3)

					assert.Len(t, connIndex.byConnectionId, 1)
					assert.Equal(t, wc1, connIndex.ForConnection(wc1ID))
					assert.Equal(t, (*WebConn)(nil), connIndex.ForConnection(wc3ID))
					assert.Equal(t, (*WebConn)(nil), connIndex.ForConnection(wc2ID))
				})
			})
		})
	}

	t.Run("ByChannelId", func(t *testing.T) {
		connIndex := newHubConnectionIndex(1*time.Second, true)

		// User1
		wc1ID := model.NewId()
		wc1 := &WebConn{
			Platform: th.Service,
			Suite:    th.Suite,
			UserId:   th.BasicUser.Id,
		}
		wc1.SetConnectionID(wc1ID)
		wc1.SetSession(&model.Session{})

		// User2
		wc2ID := model.NewId()
		wc2 := &WebConn{
			Platform: th.Service,
			Suite:    th.Suite,
			UserId:   th.BasicUser2.Id,
		}
		wc2.SetConnectionID(wc2ID)
		wc2.SetSession(&model.Session{})

		wc3ID := model.NewId()
		wc3 := &WebConn{
			Platform: th.Service,
			Suite:    th.Suite,
			UserId:   wc2.UserId,
		}
		wc3.SetConnectionID(wc3ID)
		wc3.SetSession(&model.Session{})

		connIndex.Add(wc1, loadChannelIDs(t, th, wc1.UserId))
		connIndex.Add(wc2, loadChannelIDs(t, th, wc2.UserId))
		connIndex.Add(wc3, loadChannelIDs(t, th, wc3.UserId))

		t.Run("ForChannel", func(t *testing.T) {
			require.Len(t, connIndex.byChannelKey, 1)
			ids := make([]string, 0)
			for c := range forChannel(connIndex, th.BasicChannel.Id) {
				ids = append(ids, c.GetConnectionID())
			}
			require.ElementsMatch(t, []string{wc1ID, wc2ID, wc3ID}, ids)
			require.Len(t, slices.Collect(forChannel(connIndex, "notexist")), 0)
		})

		ch := th.CreateChannel(t, th.BasicTeam)
		_, err = th.Service.Store.Channel().SaveMember(th.Context, &model.ChannelMember{
			ChannelId:   ch.Id,
			UserId:      th.BasicUser2.Id,
			NotifyProps: model.GetDefaultChannelNotifyProps(),
			SchemeGuest: th.BasicUser2.IsGuest(),
			SchemeUser:  !th.BasicUser2.IsGuest(),
		})
		require.NoError(t, err)

		t.Run("InvalidateCMCacheForUser", func(t *testing.T) {
			connIndex.InvalidateCMCacheForUser(th.BasicUser2.Id, loadChannelIDs(t, th, th.BasicUser2.Id))
			require.Len(t, connIndex.byChannelKey, 2)
			require.Len(t, slices.Collect(forChannel(connIndex, th.BasicChannel.Id)), 3)
			require.Len(t, slices.Collect(forChannel(connIndex, ch.Id)), 2)
		})

		t.Run("Remove", func(t *testing.T) {
			connIndex.Remove(wc3)
			require.Len(t, connIndex.byChannelKey, 2)
			require.Len(t, slices.Collect(forChannel(connIndex, th.BasicChannel.Id)), 2)
		})
	})
}

func TestHubConnIndexDropsEmptyEntries(t *testing.T) {
	mainHelper.Parallel(t)

	newConn := func(userID string) *WebConn {
		wc := &WebConn{UserId: userID}
		wc.SetConnectionID(model.NewId())
		return wc
	}
	channels := func(ids ...string) channelList {
		m := make(map[string]string, len(ids))
		for _, id := range ids {
			m[id] = ""
		}
		return newChannelList(m)
	}
	channel1, channel2, channel3 := model.NewId(), model.NewId(), model.NewId()

	t.Run("Remove drops the user's and the channels' entries once empty", func(t *testing.T) {
		connIndex := newHubConnectionIndex(1*time.Second, true)
		wc1 := newConn("user1")
		wc2 := newConn("user1")
		connIndex.Add(wc1, channels(channel1, channel2))
		connIndex.Add(wc2, channels(channel1))

		connIndex.Remove(wc1)
		assert.Len(t, connIndex.byUserId, 1)
		assert.Len(t, connIndex.byChannelKey, 1, "channel2 had no other connection")

		connIndex.Remove(wc2)
		assert.Empty(t, connIndex.byUserId)
		assert.Empty(t, connIndex.byChannelKey)
	})

	t.Run("InvalidateCMCacheForUser drops channels the user left", func(t *testing.T) {
		connIndex := newHubConnectionIndex(1*time.Second, true)
		wc := newConn("user1")
		other := newConn("user2")
		connIndex.Add(wc, channels(channel1, channel2))
		connIndex.Add(other, channels(channel1))

		connIndex.InvalidateCMCacheForUser("user1", channels(channel3))
		assert.ElementsMatch(t, [][16]byte{decodeChannelID(channel1), decodeChannelID(channel3)}, slices.Collect(maps.Keys(connIndex.byChannelKey)))
	})

	t.Run("Remove drops the user's entry with channel iteration off", func(t *testing.T) {
		connIndex := newHubConnectionIndex(1*time.Second, false)
		wc := newConn("user1")
		connIndex.Add(wc, channelList{})

		connIndex.Remove(wc)
		assert.Empty(t, connIndex.byUserId)
	})
}

func TestHubConnIndexIncorrectRemoval(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	connIndex := newHubConnectionIndex(1*time.Second, false)

	// User2
	wc2 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   model.NewId(),
	}
	wc2.SetConnectionID("first")
	wc2.SetSession(&model.Session{})

	wc3 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   wc2.UserId,
	}
	wc3.SetConnectionID("myID")
	wc3.SetSession(&model.Session{})

	wc4 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   wc2.UserId,
	}
	wc4.SetConnectionID("last")
	wc4.SetSession(&model.Session{})

	connIndex.Add(wc2, channelList{})
	connIndex.Add(wc3, channelList{})
	connIndex.Add(wc4, channelList{})

	for wc := range connIndex.ForUser(wc2.UserId) {
		if !connIndex.Has(wc) {
			require.Failf(t, "Failed to find connection", "connection: %v", wc)
			continue
		}

		if connIndex.ForConnection("myID") != nil {
			connIndex.Remove(wc)
		}
	}
}

func TestHubConnIndexInactive(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	connIndex := newHubConnectionIndex(2*time.Second, false)

	// User1
	wc1 := &WebConn{
		Platform: th.Service,
		UserId:   model.NewId(),
	}
	wc1.Active.Store(true)
	wc1.SetConnectionID("conn1")
	wc1.SetSession(&model.Session{})

	// User2
	wc2 := &WebConn{
		Platform: th.Service,
		UserId:   model.NewId(),
	}
	wc2.Active.Store(true)
	wc2.SetConnectionID("conn2")
	wc2.SetSession(&model.Session{})

	wc3 := &WebConn{
		Platform: th.Service,
		UserId:   wc2.UserId,
	}
	wc3.Active.Store(false)
	wc3.SetConnectionID("conn3")
	wc3.SetSession(&model.Session{})

	connIndex.Add(wc1, channelList{})
	connIndex.Add(wc2, channelList{})
	connIndex.Add(wc3, channelList{})

	assert.Nil(t, connIndex.RemoveInactiveByConnectionID(wc2.UserId, "conn2"))
	assert.Equal(t, connIndex.ForUserActiveCount(wc2.UserId), 1)
	assert.NotNil(t, connIndex.RemoveInactiveByConnectionID(wc2.UserId, "conn3"))
	assert.Equal(t, connIndex.ForUserActiveCount(wc2.UserId), 1)
	assert.Nil(t, connIndex.RemoveInactiveByConnectionID(wc1.UserId, "conn3"))
	assert.False(t, connIndex.Has(wc3))
	assert.Len(t, slices.Collect(connIndex.ForUser(wc2.UserId)), 1)

	wc3.lastUserActivityAt = model.GetMillis()
	connIndex.Add(wc3, channelList{})
	connIndex.RemoveInactiveConnections()
	assert.True(t, connIndex.Has(wc3))
	assert.Len(t, slices.Collect(connIndex.ForUser(wc2.UserId)), 2)
	assert.Equal(t, connIndex.ForUserActiveCount(wc2.UserId), 1)
	assert.Len(t, connIndex.All(), 3)

	wc3.lastUserActivityAt = model.GetMillis() - (time.Minute).Milliseconds()
	connIndex.RemoveInactiveConnections()
	assert.False(t, connIndex.Has(wc3))
	assert.Len(t, slices.Collect(connIndex.ForUser(wc2.UserId)), 1)
	assert.Equal(t, connIndex.ForUserActiveCount(wc2.UserId), 1)
	assert.Len(t, connIndex.All(), 2)
}

func TestReliableWebSocketSend(t *testing.T) {
	mainHelper.Parallel(t)
	testCluster := &testlib.FakeClusterInterface{}

	th := SetupWithCluster(t, testCluster)

	ev := model.NewWebSocketEvent("test_unreliable_event", "", "", "", nil, "")
	ev = ev.SetBroadcast(&model.WebsocketBroadcast{})
	th.Service.Publish(ev)
	ev2 := model.NewWebSocketEvent("test_reliable_event", "", "", "", nil, "")

	ev2 = ev2.SetBroadcast(&model.WebsocketBroadcast{
		ReliableClusterSend: true,
	})
	th.Service.Publish(ev2)

	messages := testCluster.GetMessages()

	evJSON, err := ev.ToJSON()
	require.NoError(t, err)
	ev2JSON, err := ev2.ToJSON()
	require.NoError(t, err)

	require.Contains(t, messages, &model.ClusterMessage{
		Event:    model.ClusterEventPublish,
		Data:     evJSON,
		SendType: model.ClusterSendBestEffort,
	})
	require.Contains(t, messages, &model.ClusterMessage{
		Event:    model.ClusterEventPublish,
		Data:     ev2JSON,
		SendType: model.ClusterSendReliable,
	})
}

// registerResumableWebConn registers a pumped connection with its own connection ID.
// Closing it leaves it in the hub as inactive, ready to be resumed.
func registerResumableWebConn(t *testing.T, th *TestHelper, addr net.Addr, userID string, deadQueue ...*model.WebSocketEvent) *WebConn {
	c, _, err := (&websocket.Dialer{}).Dial("ws://"+addr.String()+"/ws", nil)
	require.NoError(t, err)

	wc := th.Service.NewWebConn(&WebConnConfig{
		WebSocket:    c,
		Session:      model.Session{UserId: userID},
		ConnectionID: model.NewId(),
	}, th.Suite, &hookRunner{})
	for _, ev := range deadQueue {
		wc.addToDeadQueue(ev)
	}
	require.NoError(t, th.Service.HubRegister(wc))
	go wc.Pump()
	return wc
}

type wsQueuesCluster struct {
	testlib.FakeClusterInterface
	queues map[string]*model.WSQueues
	err    error
}

func (c *wsQueuesCluster) GetWSQueues(userID, connectionID string, seqNum int64) (map[string]*model.WSQueues, error) {
	return c.queues, c.err
}

func TestCheckWebConn(t *testing.T) {
	mainHelper.Parallel(t)

	s := httptest.NewServer(dummyWebsocketHandler(t))
	defer s.Close()

	t.Run("single node", func(t *testing.T) {
		th := Setup(t)

		t.Run("should resume an inactive connection", func(t *testing.T) {
			wc := registerResumableWebConn(t, th, s.Listener.Addr(), model.NewId())
			wc.Close()

			res, reason, isRemote := th.Service.CheckWebConn(wc.UserId, wc.GetConnectionID(), 5)
			require.NotNil(t, res)
			assert.Equal(t, wc.GetConnectionID(), res.ConnectionID)
			assert.Empty(t, reason)
			assert.False(t, isRemote)
		})

		t.Run("should report a connection still active on this node", func(t *testing.T) {
			wc := registerResumableWebConn(t, th, s.Listener.Addr(), model.NewId())

			res, reason, isRemote := th.Service.CheckWebConn(wc.UserId, wc.GetConnectionID(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureOldConnStillOpen, reason)
			assert.False(t, isRemote)
		})

		t.Run("should not report another user's active connection", func(t *testing.T) {
			wc := registerResumableWebConn(t, th, s.Listener.Addr(), model.NewId())

			res, reason, isRemote := th.Service.CheckWebConn(model.NewId(), wc.GetConnectionID(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureConnNotFound, reason)
			assert.False(t, isRemote)
		})

		t.Run("should report an unknown connection as not found", func(t *testing.T) {
			res, reason, isRemote := th.Service.CheckWebConn(model.NewId(), model.NewId(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureConnNotFound, reason)
			assert.False(t, isRemote)
		})
	})

	t.Run("cluster", func(t *testing.T) {
		cluster := &wsQueuesCluster{}
		th := SetupWithCluster(t, cluster)

		t.Run("should report a connection active on another node", func(t *testing.T) {
			cluster.queues = map[string]*model.WSQueues{
				"node1": nil,
				"node2": {Status: model.WSQueuesStatusOldConnStillOpen},
			}
			cluster.err = nil

			res, reason, isRemote := th.Service.CheckWebConn(model.NewId(), model.NewId(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureOldConnStillOpen, reason)
			assert.True(t, isRemote)
		})

		t.Run("should report message loss on another node", func(t *testing.T) {
			cluster.queues = map[string]*model.WSQueues{
				"node1": {Status: model.WSQueuesStatusMissedEventsEvicted},
			}
			cluster.err = nil

			res, reason, isRemote := th.Service.CheckWebConn(model.NewId(), model.NewId(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureMissedEventsEvicted, reason)
			assert.True(t, isRemote)
		})

		t.Run("should prefer a connection active on this node over a remote failure", func(t *testing.T) {
			cluster.queues = map[string]*model.WSQueues{
				"node1": {Status: model.WSQueuesStatusMissedEventsEvicted},
			}
			cluster.err = nil
			wc := registerResumableWebConn(t, th, s.Listener.Addr(), model.NewId())

			res, reason, isRemote := th.Service.CheckWebConn(wc.UserId, wc.GetConnectionID(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureOldConnStillOpen, reason)
			assert.False(t, isRemote)
		})

		t.Run("should report a cluster error", func(t *testing.T) {
			cluster.queues = nil
			cluster.err = errors.New("timed out")

			res, reason, isRemote := th.Service.CheckWebConn(model.NewId(), model.NewId(), 5)
			assert.Nil(t, res)
			assert.Equal(t, reconnectFailureClusterLookupFailed, reason)
			assert.False(t, isRemote)
		})
	})
}

func TestHubIsRegistered(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	mockSuite := &platform_mocks.SuiteIFace{}
	mockSuite.On("GetSession", session.Token).Return(session, nil)
	mockSuite.On("MFARequired", mock.Anything, mock.Anything).Return(nil)
	th.Suite = mockSuite

	s := httptest.NewServer(dummyWebsocketHandler(t))
	defer s.Close()

	wc1 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	wc2 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	wc3 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	defer wc1.Close()
	defer wc2.Close()
	defer wc3.Close()

	assert.True(t, th.Service.SessionIsRegistered(*wc1.GetSession()))
	assert.True(t, th.Service.SessionIsRegistered(*wc2.GetSession()))
	assert.True(t, th.Service.SessionIsRegistered(*wc3.GetSession()))

	session4, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser2.Id,
	})
	require.NoError(t, err)
	assert.False(t, th.Service.SessionIsRegistered(*session4))
}

func TestHubWebConnCount(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	mockSuite := &platform_mocks.SuiteIFace{}
	mockSuite.On("GetSession", session.Token).Return(session, nil)
	mockSuite.On("MFARequired", mock.Anything, mock.Anything).Return(nil)
	th.Suite = mockSuite

	s := httptest.NewServer(dummyWebsocketHandler(t))
	defer s.Close()

	wc1 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	wc2 := registerDummyWebConn(t, th, s.Listener.Addr(), session)
	defer wc1.Close()

	assert.Equal(t, 2, th.Service.WebConnCountForUser(th.BasicUser.Id))

	wc2.Close()

	assert.Equal(t, 1, th.Service.WebConnCountForUser(th.BasicUser.Id))
	assert.Equal(t, 0, th.Service.WebConnCountForUser("none"))
}

var globalIter iter.Seq[*WebConn]

func BenchmarkHubConnIndexIteratorForUser(b *testing.B) {
	th := Setup(b)

	connIndex := newHubConnectionIndex(2*time.Second, false)

	// User1
	wc1 := &WebConn{
		Platform: th.Service,
		UserId:   model.NewId(),
	}
	wc1.Active.Store(true)
	wc1.SetConnectionID("conn1")
	wc1.SetSession(&model.Session{})

	// User2
	wc2 := &WebConn{
		Platform: th.Service,
		UserId:   model.NewId(),
	}
	wc2.Active.Store(true)
	wc2.SetConnectionID("conn2")
	wc2.SetSession(&model.Session{})

	wc3 := &WebConn{
		Platform: th.Service,
		UserId:   wc2.UserId,
	}
	wc3.Active.Store(false)
	wc3.SetConnectionID("conn3")
	wc3.SetSession(&model.Session{})

	connIndex.Add(wc1, channelList{})
	connIndex.Add(wc2, channelList{})
	connIndex.Add(wc3, channelList{})

	b.Run("2 users", func(b *testing.B) {
		for b.Loop() {
			globalIter = connIndex.ForUser(wc2.UserId)
		}
	})

	wc4 := &WebConn{
		Platform: th.Service,
		UserId:   wc2.UserId,
	}
	wc4.Active.Store(false)
	wc4.SetConnectionID("conn4")
	wc4.SetSession(&model.Session{})

	connIndex.Add(wc4, channelList{})
	b.Run("3 users", func(b *testing.B) {
		for b.Loop() {
			globalIter = connIndex.ForUser(wc2.UserId)
		}
	})

	wc5 := &WebConn{
		Platform: th.Service,
		UserId:   wc2.UserId,
	}
	wc5.Active.Store(false)
	wc5.SetConnectionID("conn5")
	wc5.SetSession(&model.Session{})

	connIndex.Add(wc5, channelList{})
	b.Run("4 users", func(b *testing.B) {
		for b.Loop() {
			globalIter = connIndex.ForUser(wc2.UserId)
		}
	})
}

func BenchmarkHubConnIndexIteratorForChannel(b *testing.B) {
	th := Setup(b).InitBasic(b)

	_, err := th.Service.Store.Channel().SaveMember(th.Context, &model.ChannelMember{
		ChannelId:   th.BasicChannel.Id,
		UserId:      th.BasicUser.Id,
		NotifyProps: model.GetDefaultChannelNotifyProps(),
		SchemeGuest: th.BasicUser.IsGuest(),
		SchemeUser:  !th.BasicUser.IsGuest(),
	})
	require.NoError(b, err)
	_, err = th.Service.Store.Channel().SaveMember(th.Context, &model.ChannelMember{
		ChannelId:   th.BasicChannel.Id,
		UserId:      th.BasicUser2.Id,
		NotifyProps: model.GetDefaultChannelNotifyProps(),
		SchemeGuest: th.BasicUser2.IsGuest(),
		SchemeUser:  !th.BasicUser2.IsGuest(),
	})
	require.NoError(b, err)

	connIndex := newHubConnectionIndex(1*time.Second, true)

	// User1
	wc1ID := model.NewId()
	wc1 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   th.BasicUser.Id,
	}
	wc1.SetConnectionID(wc1ID)
	wc1.SetSession(&model.Session{})

	// User2
	wc2ID := model.NewId()
	wc2 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   th.BasicUser2.Id,
	}
	wc2.SetConnectionID(wc2ID)
	wc2.SetSession(&model.Session{})

	wc3ID := model.NewId()
	wc3 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   wc2.UserId,
	}
	wc3.SetConnectionID(wc3ID)
	wc3.SetSession(&model.Session{})

	connIndex.Add(wc1, loadChannelIDs(b, th, wc1.UserId))
	connIndex.Add(wc2, loadChannelIDs(b, th, wc2.UserId))
	connIndex.Add(wc3, loadChannelIDs(b, th, wc3.UserId))

	for b.Loop() {
		globalIter = forChannel(connIndex, th.BasicChannel.Id)
	}
}

// Always run this with -benchtime=0.1s
// See: https://github.com/golang/go/issues/27217.
func BenchmarkHubConnIndex(b *testing.B) {
	th := Setup(b).InitBasic(b)
	connIndex := newHubConnectionIndex(1*time.Second, false)

	// User1
	wc1 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   model.NewId(),
	}

	// User2
	wc2 := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   model.NewId(),
	}
	b.Run("Add", func(b *testing.B) {
		for b.Loop() {
			connIndex.Add(wc1, channelList{})
			connIndex.Add(wc2, channelList{})

			// Cleanup
			b.StopTimer()
			connIndex.Remove(wc1)
			connIndex.Remove(wc2)
			b.StartTimer()
		}
	})

	b.Run("Remove", func(b *testing.B) {
		for b.Loop() {
			// Setup
			b.StopTimer()
			connIndex.Add(wc1, channelList{})
			connIndex.Add(wc2, channelList{})

			b.StartTimer()
			connIndex.Remove(wc1)
			connIndex.Remove(wc2)
		}
	})
}

// BenchmarkHubConnIndexRetainedAfterRemove reports the heap an index still holds after every
// connection has been removed, for 20000 users in 200 channels each drawn from 20000 channels.
func BenchmarkHubConnIndexRetainedAfterRemove(b *testing.B) {
	const users, perUser, channels = 20000, 200, 20000
	channelIDs := make([]string, channels)
	for i := range channelIDs {
		channelIDs[i] = model.NewId()
	}
	heap := func() uint64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}

	for b.Loop() {
		connIndex := newHubConnectionIndex(1*time.Second, true)
		conns := make([]*WebConn, users)
		base := heap()
		for u := range conns {
			wc := &WebConn{UserId: fmt.Sprintf("user%d", u)}
			wc.SetConnectionID(model.NewId())
			membership := make(map[string]string, perUser)
			for k := range perUser {
				membership[channelIDs[(u*perUser+k)%channels]] = ""
			}
			connIndex.Add(wc, newChannelList(membership))
			conns[u] = wc
		}
		full := heap()
		for _, wc := range conns {
			connIndex.Remove(wc)
		}
		b.ReportMetric(float64(full-base)/1e6, "full-MB")
		b.ReportMetric(float64(heap()-base)/1e6, "retained-MB")
		runtime.KeepAlive(connIndex)
	}
}

func TestHubConnIndexRemoveMemLeak(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	connIndex := newHubConnectionIndex(1*time.Second, false)

	wc := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
	}
	wc.SetConnectionID(model.NewId())
	wc.SetSession(&model.Session{})

	ch := make(chan struct{})

	runtime.SetFinalizer(wc, func(*WebConn) {
		close(ch)
	})

	connIndex.Add(wc, channelList{})
	connIndex.Remove(wc)

	runtime.GC()

	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()

	select {
	case <-ch:
	case <-timer.C:
		require.Fail(t, "timeout waiting for collection of wc")
	}

	assert.Len(t, connIndex.byConnection, 0)
}

var hubSink *Hub

func BenchmarkGetHubForUserId(b *testing.B) {
	th := Setup(b).InitBasic(b)

	err := th.Service.Start(nil)
	require.NoError(b, err)

	for b.Loop() {
		hubSink = th.Service.GetHubForUserId(th.BasicUser.Id)
	}
}

func TestClusterBroadcast(t *testing.T) {
	mainHelper.Parallel(t)
	testCluster := &testlib.FakeClusterInterface{}

	th := SetupWithCluster(t, testCluster)

	ev := model.NewWebSocketEvent("test_event", "", "", "", nil, "")
	broadcast := &model.WebsocketBroadcast{
		ContainsSanitizedData: true,
		ContainsSensitiveData: true,
	}
	ev = ev.SetBroadcast(broadcast)
	th.Service.Publish(ev)

	messages := testCluster.GetMessages()

	var clusterEvent struct {
		Event     string                    `json:"event"`
		Data      map[string]any            `json:"data"`
		Broadcast *model.WebsocketBroadcast `json:"broadcast"`
		Sequence  int64                     `json:"seq"`
	}

	err := json.Unmarshal(messages[0].Data, &clusterEvent)
	require.NoError(t, err)
	require.Equal(t, clusterEvent.Broadcast, broadcast)
}

func TestClusterBroadcastHooks(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should send broadcast hook information across cluster", func(t *testing.T) {
		testCluster := &testlib.FakeClusterInterface{}

		th := SetupWithCluster(t, testCluster)

		hookID := broadcastTest
		hookArgs := map[string]any{
			"makes_changes": true,
		}

		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
		event.GetBroadcast().AddHook(hookID, hookArgs)

		th.Service.Publish(event)

		received, err := model.WebSocketEventFromJSON(bytes.NewReader(testCluster.GetMessages()[0].Data))

		require.NoError(t, err)
		assert.Equal(t, []string{hookID}, received.GetBroadcast().BroadcastHooks)
		assert.Equal(t, []map[string]any{hookArgs}, received.GetBroadcast().BroadcastHookArgs)
	})

	t.Run("should not preserve type information for args", func(t *testing.T) {
		// This behaviour isn't ideal, but this test confirms that it hasn't changed
		testCluster := &testlib.FakeClusterInterface{}

		th := SetupWithCluster(t, testCluster)

		hookID := "test_broadcast_hook_with_args"
		hookArgs := map[string]any{
			"user":  &model.User{Id: "user1"},
			"array": []string{"a", "b", "c"},
		}

		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, "")
		event.GetBroadcast().AddHook(hookID, hookArgs)

		th.Service.Publish(event)

		received, err := model.WebSocketEventFromJSON(bytes.NewReader(testCluster.GetMessages()[0].Data))

		require.NoError(t, err)
		assert.Equal(t, []string{hookID}, received.GetBroadcast().BroadcastHooks)
		assert.IsType(t, map[string]any{}, received.GetBroadcast().BroadcastHookArgs[0]["user"])
		assert.IsType(t, []any{}, received.GetBroadcast().BroadcastHookArgs[0]["array"])
	})
}

func TestConnSet(t *testing.T) {
	newConns := func(n int) []*WebConn {
		conns := make([]*WebConn, n)
		for i := range conns {
			conns[i] = &WebConn{}
		}
		return conns
	}

	t.Run("stays a slice up to the limit, then becomes a map", func(t *testing.T) {
		conns := newConns(connSetSmallMax + 1)
		var s connSet
		for _, wc := range conns[:connSetSmallMax] {
			s.add(wc)
		}
		s.add(conns[0])
		require.Nil(t, s.large)
		require.Equal(t, connSetSmallMax, s.len(), "adding a member twice keeps one")
		s.add(conns[connSetSmallMax])
		require.Nil(t, s.small)
		require.Equal(t, connSetSmallMax+1, s.len())
		require.ElementsMatch(t, conns[:connSetSmallMax+1], slices.Collect(s.all()))
	})

	t.Run("removing the visited member while iterating visits every member once", func(t *testing.T) {
		conns := newConns(10)
		var s connSet
		for _, wc := range conns {
			s.add(wc)
		}
		var visited []*WebConn
		for wc := range s.all() {
			visited = append(visited, wc)
			s.remove(wc)
		}
		require.ElementsMatch(t, conns, visited)
		require.Zero(t, s.len())
	})
}

// forChannel returns the connections for channelID, decoding it as the hub does.
func forChannel(connIndex *hubConnectionIndex, channelID string) iter.Seq[*WebConn] {
	return connIndex.ForChannel(decodeChannelID(channelID))
}

func discardingWebsocketHandler() http.HandlerFunc {
	upgrader := &websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024}
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}
}

type sessionLookupSuite struct {
	*mockSuite
	ps *PlatformService
}

func (s *sessionLookupSuite) GetSession(token string) (*model.Session, *model.AppError) {
	session, err := s.ps.GetSession(request.EmptyContext(s.ps.Log()), token)
	if err != nil {
		return nil, model.NewAppError("GetSession", "api.context.invalid_token.error", nil, "", http.StatusUnauthorized)
	}
	return session, nil
}

func setupChallengeHelper(t *testing.T) *TestHelper {
	t.Helper()

	th := Setup(t).InitBasic(t)
	th.Suite = &sessionLookupSuite{mockSuite: &mockSuite{}, ps: th.Service}
	preWarmStatusOnline(th, th.BasicUser.Id)
	preWarmStatusOnline(th, th.BasicUser2.Id)
	return th
}

func createUserSession(t *testing.T, th *TestHelper, userID string) *model.Session {
	t.Helper()

	session, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userID})
	require.NoError(t, err)
	return session
}

func newChallengeWebConn(t *testing.T, th *TestHelper, addr net.Addr, session *model.Session) *WebConn {
	t.Helper()

	c, _, err := websocket.DefaultDialer.Dial("ws://"+addr.String()+"/ws", nil)
	require.NoError(t, err)

	wc := th.Service.NewWebConn(&WebConnConfig{
		WebSocket:    c,
		Session:      *session,
		TFunc:        i18n.IdentityTfunc(),
		Locale:       "en",
		ConnectionID: model.NewId(),
	}, th.Suite, &hookRunner{})

	t.Cleanup(func() {
		c.Close()
		go wc.Pump()
		<-wc.pumpFinished
	})
	return wc
}

func serveChallenge(th *TestHelper, wc *WebConn, seq int64, token any) {
	th.Service.WebSocketRouter.ServeWebSocket(wc, &model.WebSocketRequest{
		Seq:    seq,
		Action: string(model.WebsocketAuthenticationChallenge),
		Data:   map[string]any{"token": token},
	})
}

func websocketClosed(t *testing.T, wc *WebConn) bool {
	t.Helper()

	err := wc.WebSocket.UnderlyingConn().SetWriteDeadline(time.Time{})
	if err == nil {
		return false
	}
	require.ErrorIs(t, err, net.ErrClosed)
	return true
}

func waitForClearedSessionToken(t *testing.T, th *TestHelper, wc *WebConn, session *model.Session) {
	t.Helper()

	require.NoError(t, th.Service.RevokeSession(th.Context, session))
	require.Eventually(t, func() bool { return wc.GetSession() == nil }, 5*time.Second, 10*time.Millisecond)
	require.False(t, wc.IsBasicAuthenticated())
	require.Empty(t, wc.GetSessionToken())
}

func closeSendQueue(t *testing.T, th *TestHelper, wc *WebConn) {
	t.Helper()

	hub := th.Service.GetHubForUserId(wc.UserId)
	require.NotNil(t, hub)
	for i := range sendQueueSize + 1 {
		hub.SendMessage(wc, model.NewWebSocketResponse(model.StatusOk, int64(i+1), nil))
	}
	require.Eventually(t, wc.sendClosed.Load, 5*time.Second, 10*time.Millisecond)
}

func TestServeWebSocketAuthenticationChallenge(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupChallengeHelper(t)

	s := httptest.NewServer(discardingWebsocketHandler())
	t.Cleanup(s.Close)

	t.Run("first challenge binds the connection", func(t *testing.T) {
		session := createUserSession(t, th, th.BasicUser.Id)
		wc := newChallengeWebConn(t, th, s.Listener.Addr(), &model.Session{})
		require.Empty(t, wc.UserId)

		serveChallenge(th, wc, 1, session.Token)

		assert.Equal(t, th.BasicUser.Id, wc.UserId)
		assert.Equal(t, session.Token, wc.GetSessionToken())
		assert.True(t, th.Service.SessionIsRegistered(*session))
		assert.False(t, websocketClosed(t, wc))
	})

	t.Run("first challenge closes without binding when resolveRequestAttributes revokes the session", func(t *testing.T) {
		session := createUserSession(t, th, th.BasicUser.Id)
		wc := newChallengeWebConn(t, th, s.Listener.Addr(), &model.Session{})
		wc.resolveRequestAttributes = func(s *model.Session) *RequestSessionAttributes {
			require.NoError(t, th.Service.RevokeSession(th.Context, s))
			return nil
		}

		serveChallenge(th, wc, 1, session.Token)

		assert.True(t, websocketClosed(t, wc))
		assert.Empty(t, wc.UserId)
		assert.Empty(t, wc.GetSessionToken())
		assert.Empty(t, wc.GetSession().Id)
		assert.False(t, th.Service.SessionIsRegistered(*session))
	})

	t.Run("first challenge on an authenticated connection keeps it open and unchanged", func(t *testing.T) {
		session := createUserSession(t, th, th.BasicUser.Id)
		other := createUserSession(t, th, th.BasicUser2.Id)
		wc := newChallengeWebConn(t, th, s.Listener.Addr(), session)
		require.NoError(t, th.Service.HubRegister(wc))
		require.True(t, th.Service.SessionIsRegistered(*session))

		serveChallenge(th, wc, 1, other.Token)

		assert.False(t, websocketClosed(t, wc))
		assert.Equal(t, th.BasicUser.Id, wc.UserId)
		assert.Equal(t, session.Token, wc.GetSessionToken())
		assert.True(t, th.Service.SessionIsRegistered(*session))
		assert.False(t, th.Service.SessionIsRegistered(*other))
	})

	t.Run("first challenge after the upgrade token is cleared closes the connection", func(t *testing.T) {
		session := createUserSession(t, th, th.BasicUser.Id)
		other := createUserSession(t, th, th.BasicUser2.Id)
		wc := newChallengeWebConn(t, th, s.Listener.Addr(), session)
		require.NoError(t, th.Service.HubRegister(wc))
		require.True(t, th.Service.SessionIsRegistered(*session))

		waitForClearedSessionToken(t, th, wc, session)
		require.False(t, websocketClosed(t, wc))
		serveChallenge(th, wc, 1, other.Token)

		assert.True(t, websocketClosed(t, wc))
		assert.Equal(t, th.BasicUser.Id, wc.UserId)
		assert.False(t, th.Service.SessionIsRegistered(*other))
	})

	testCases := []struct {
		name   string
		revoke bool
		token  func(own, other *model.Session) any
	}{
		{
			name:  "same session token",
			token: func(own, _ *model.Session) any { return own.Token },
		},
		{
			name:  "another user's session token",
			token: func(_, other *model.Session) any { return other.Token },
		},
		{
			name:   "another user's session token after the session is revoked",
			revoke: true,
			token:  func(_, other *model.Session) any { return other.Token },
		},
		{
			name:  "empty token",
			token: func(_, _ *model.Session) any { return "" },
		},
		{
			name:  "non-string token",
			token: func(_, _ *model.Session) any { return true },
		},
	}

	for _, tc := range testCases {
		t.Run("second challenge closes the connection with "+tc.name, func(t *testing.T) {
			own := createUserSession(t, th, th.BasicUser.Id)
			other := createUserSession(t, th, th.BasicUser2.Id)
			wc := newChallengeWebConn(t, th, s.Listener.Addr(), &model.Session{})
			serveChallenge(th, wc, 1, own.Token)
			require.True(t, th.Service.SessionIsRegistered(*own))

			if tc.revoke {
				waitForClearedSessionToken(t, th, wc, own)
			}

			require.False(t, websocketClosed(t, wc))
			serveChallenge(th, wc, 2, tc.token(own, other))

			assert.True(t, websocketClosed(t, wc))
			assert.Equal(t, th.BasicUser.Id, wc.UserId)
			assert.False(t, th.Service.SessionIsRegistered(*other))
		})
	}
}

func TestHubKeepsConnectionsAfterChallengeOnClosedConn(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupChallengeHelper(t)

	s := httptest.NewServer(discardingWebsocketHandler())
	t.Cleanup(s.Close)

	bystanderSession := createUserSession(t, th, th.BasicUser.Id)
	bystander := newChallengeWebConn(t, th, s.Listener.Addr(), bystanderSession)
	require.NoError(t, th.Service.HubRegister(bystander))
	require.Equal(t, 1, th.Service.WebConnCountForUser(th.BasicUser.Id))

	attackerSession := createUserSession(t, th, th.BasicUser.Id)
	attacker := newChallengeWebConn(t, th, s.Listener.Addr(), &model.Session{})
	serveChallenge(th, attacker, 1, attackerSession.Token)
	require.True(t, th.Service.SessionIsRegistered(*attackerSession))
	require.Equal(t, 2, th.Service.WebConnCountForUser(th.BasicUser.Id))

	waitForClearedSessionToken(t, th, attacker, attackerSession)
	closeSendQueue(t, th, attacker)
	require.Equal(t, 1, th.Service.WebConnCountForUser(th.BasicUser.Id))

	secondSession := createUserSession(t, th, th.BasicUser.Id)
	require.False(t, websocketClosed(t, attacker))
	serveChallenge(th, attacker, 2, secondSession.Token)

	assert.True(t, websocketClosed(t, attacker))
	assert.Equal(t, 1, th.Service.WebConnCountForUser(th.BasicUser.Id))
	assert.True(t, th.Service.SessionIsRegistered(*bystanderSession))
	assert.False(t, th.Service.SessionIsRegistered(*secondSession))
}

func TestHubRegisterIgnoresClosedConn(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupChallengeHelper(t)

	s := httptest.NewServer(discardingWebsocketHandler())
	t.Cleanup(s.Close)

	bystanderSession := createUserSession(t, th, th.BasicUser.Id)
	bystander := newChallengeWebConn(t, th, s.Listener.Addr(), bystanderSession)
	require.NoError(t, th.Service.HubRegister(bystander))

	session := createUserSession(t, th, th.BasicUser.Id)
	wc := newChallengeWebConn(t, th, s.Listener.Addr(), session)
	require.NoError(t, th.Service.HubRegister(wc))
	require.Equal(t, 2, th.Service.WebConnCountForUser(th.BasicUser.Id))

	closeSendQueue(t, th, wc)
	require.Equal(t, 1, th.Service.WebConnCountForUser(th.BasicUser.Id))

	require.NoError(t, th.Service.HubRegister(wc))
	require.NoError(t, th.Service.HubRegister(wc))

	assert.Equal(t, 1, th.Service.WebConnCountForUser(th.BasicUser.Id))
	assert.True(t, th.Service.SessionIsRegistered(*bystanderSession))
	assert.False(t, th.Service.SessionIsRegistered(*session))
}

func TestCloseAndRemoveConnClosesOnce(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	connIndex := newHubConnectionIndex(time.Second, true)
	wc := &WebConn{
		Platform: th.Service,
		Suite:    th.Suite,
		UserId:   th.BasicUser.Id,
		send:     make(chan model.WebSocketMessage, 1),
	}
	wc.SetConnectionID(model.NewId())
	wc.SetSession(&model.Session{})
	connIndex.Add(wc, loadChannelIDs(t, th, wc.UserId))
	require.True(t, connIndex.Has(wc))

	closeAndRemoveConn(connIndex, wc)
	require.NotPanics(t, func() { closeAndRemoveConn(connIndex, wc) })

	assert.True(t, wc.sendClosed.Load())
	assert.False(t, connIndex.Has(wc))
	_, open := <-wc.send
	assert.False(t, open)
}

func TestInvalidateCacheForChannel(t *testing.T) {
	t.Run("uses empty team ID for DM and GM channels", func(t *testing.T) {
		mockStore := &smocks.Store{}
		mockChannelStore := &smocks.ChannelStore{}
		mockStore.On("Channel").Return(mockChannelStore)
		mockChannelStore.On("InvalidateChannel", "dm-channel-id").Once()
		mockChannelStore.On("InvalidateChannelByName", "", "user1__user2").Once()

		ps := &PlatformService{Store: mockStore}
		ps.InvalidateCacheForChannel(&model.Channel{
			Id:   "dm-channel-id",
			Name: "user1__user2",
			Type: model.ChannelTypeDirect,
		})

		mockChannelStore.AssertExpectations(t)
	})

	t.Run("preserves team ID for team channels", func(t *testing.T) {
		mockStore := &smocks.Store{}
		mockChannelStore := &smocks.ChannelStore{}
		mockStore.On("Channel").Return(mockChannelStore)
		mockChannelStore.On("InvalidateChannel", "team-channel-id").Once()
		mockChannelStore.On("InvalidateChannelByName", "team-1", "town-square").Once()

		ps := &PlatformService{Store: mockStore}
		ps.InvalidateCacheForChannel(&model.Channel{
			Id:     "team-channel-id",
			TeamId: "team-1",
			Name:   "town-square",
			Type:   model.ChannelTypeOpen,
		})

		mockChannelStore.AssertExpectations(t)
	})
}
