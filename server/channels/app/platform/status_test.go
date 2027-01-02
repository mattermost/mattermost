// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestSaveStatus(t *testing.T) {
	th := Setup(t).InitBasic(t)

	user := th.BasicUser

	for _, statusString := range []string{
		model.StatusOnline,
		model.StatusAway,
		model.StatusDnd,
		model.StatusOffline,
	} {
		t.Run(statusString, func(t *testing.T) {
			status := &model.Status{
				UserId: user.Id,
				Status: statusString,
			}

			th.Service.SaveAndBroadcastStatus(status)

			after, err := th.Service.GetStatus(user.Id)
			require.Nil(t, err, "failed to get status after save: %v", err)
			require.Equal(t, statusString, after.Status, "failed to save status, got %v, expected %v", after.Status, statusString)
		})
	}
}

func TestTruncateDNDEndTime(t *testing.T) {
	// 2025-Jan-20 at 17:13:32 GMT becomes 17:13:00
	assert.Equal(t, int64(1737393180), truncateDNDEndTime(1737393212))

	// 2025-Jan-20 at 17:13:00 GMT remains unchanged
	assert.Equal(t, int64(1737393180), truncateDNDEndTime(1737393180))

	// 2025-Jan-20 at 00:00:10 GMT becomes 00:00:00
	assert.Equal(t, int64(1737331200), truncateDNDEndTime(1737331210))

	// 2025-Jan-20 at 00:00:10 GMT remains unchanged
	assert.Equal(t, int64(1737331200), truncateDNDEndTime(1737331200))
}

func TestQueueSetStatusOffline(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// Create multiple user IDs
	userIDs := []string{
		th.BasicUser.Id,
		model.NewId(),
		model.NewId(),
		model.NewId(),
	}

	// Add duplicate user IDs to test duplicate handling
	// The second occurrence should override the first
	userIDs = append(userIDs, userIDs[0], userIDs[1])

	// Initially set all users to online
	for _, userID := range userIDs {
		th.Service.SetStatusOnline(userID, false)
		status, err := th.Service.GetStatus(userID)
		require.Nil(t, err, "Failed to get initial status")
		require.Equal(t, model.StatusOnline, status.Status, "User should be online initially")
	}

	// Queue status updates to offline
	for i, userID := range userIDs {
		// Set every other status as manual to test both cases
		manual := i%2 == 0
		th.Service.QueueSetStatusOffline(userID, manual)
	}

	// Wait for the background processor to handle the updates
	// Use eventually consistent approach with retries
	for idx, userID := range userIDs {
		var status *model.Status
		var err *model.AppError

		// Use poll-wait pattern to account for async processing
		require.Eventually(t, func() bool {
			status, err = th.Service.GetStatus(userID)
			return err == nil && status.Status == model.StatusOffline
		}, 5*time.Second, 100*time.Millisecond, "Status wasn't updated to offline")

		// For the duplicated user IDs, check that manual setting is based on the last call
		// User[0] and User[1] are duplicated at the end of the slice
		switch idx {
		case 0, 4: // first duplicated user
			// Last update for userIDs[0] was at index 4 (i%2 == 0, so manual = true)
			require.True(t, status.Manual, "User should have manual status (duplicate case)")
		case 1, 5:
			// Last update for userIDs[1] was at index 5 (i%2 == 1, so manual = false)
			require.False(t, status.Manual, "User should have automatic status (duplicate case)")
		default:
			require.Equal(t, idx%2 == 0, status.Manual, "Manual flag incorrect")
		}
	}

	// Verify all relevant status fields
	for _, userID := range model.RemoveDuplicateStrings(userIDs) {
		status, err := th.Service.GetStatus(userID)
		require.Nil(t, err, "Failed to get status")
		require.Equal(t, model.StatusOffline, status.Status, "User should be offline")
		require.Equal(t, "", status.ActiveChannel, "ActiveChannel should be empty")
	}

	// First shut down the test environment
	th.Shutdown(t)

	// Then verify that the status update processor has properly shut down
	// by checking that the done signal channel is closed
	select {
	case _, ok := <-th.Service.statusUpdateDoneSignal:
		// If channel is closed, ok will be false
		assert.False(t, ok, "statusUpdateDoneSignal channel should be closed after teardown")
	case <-time.After(5 * time.Second):
		require.Fail(t, "Timed out waiting for status update processor to shut down")
	}
}

func TestSetStatusOffline(t *testing.T) {
	th := Setup(t).InitBasic(t)

	user := th.BasicUser

	t.Run("when user statuses are disabled", func(t *testing.T) {
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserStatuses = false
		})

		// Set initial status to online
		status := &model.Status{
			UserId: user.Id,
			Status: model.StatusOnline,
		}
		th.Service.SaveAndBroadcastStatus(status)

		// Try to set offline
		th.Service.SetStatusOffline(user.Id, false, false)

		// Enable user statuses to see what is really in the database
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserStatuses = true
		})

		// Status should remain unchanged
		after, err := th.Service.GetStatus(user.Id)
		require.Nil(t, err)
		assert.Equal(t, model.StatusOnline, after.Status)
	})

	t.Run("when setting status manually over manually set status", func(t *testing.T) {
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserStatuses = true
		})

		// Set initial status to online manually
		status := &model.Status{
			UserId: user.Id,
			Status: model.StatusOnline,
			Manual: true,
		}
		th.Service.SaveAndBroadcastStatus(status)

		// Try to set offline non-manually
		th.Service.SetStatusOffline(user.Id, false, false)

		// Status should remain unchanged because manual status takes precedence
		after, err := th.Service.GetStatus(user.Id)
		require.Nil(t, err)
		assert.Equal(t, model.StatusOnline, after.Status)
		assert.True(t, after.Manual)
	})

	t.Run("when force flag is true over manually set status", func(t *testing.T) {
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserStatuses = true
		})

		// Set initial status to online manually
		status := &model.Status{
			UserId: user.Id,
			Status: model.StatusOnline,
			Manual: true,
		}
		th.Service.SaveAndBroadcastStatus(status)

		// Try to set offline with force flag
		th.Service.SetStatusOffline(user.Id, false, true)

		// Status should change despite being manual
		after, err := th.Service.GetStatus(user.Id)
		require.Nil(t, err)
		assert.Equal(t, model.StatusOffline, after.Status)
		assert.False(t, after.Manual)
	})

	t.Run("when setting status normally", func(t *testing.T) {
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserStatuses = true
		})

		// Set initial status to online
		status := &model.Status{
			UserId: user.Id,
			Status: model.StatusOnline,
			Manual: false,
		}
		th.Service.SaveAndBroadcastStatus(status)

		// Set offline
		th.Service.SetStatusOffline(user.Id, false, false)

		// Status should change
		after, err := th.Service.GetStatus(user.Id)
		require.Nil(t, err)
		assert.Equal(t, model.StatusOffline, after.Status)
		assert.False(t, after.Manual)
	})

	t.Run("when setting status manually over normal status", func(t *testing.T) {
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserStatuses = true
		})

		// Set initial status to online
		status := &model.Status{
			UserId: user.Id,
			Status: model.StatusOnline,
			Manual: false,
		}
		th.Service.SaveAndBroadcastStatus(status)

		// Set offline manually
		th.Service.SetStatusOffline(user.Id, true, false)

		// Status should change and be marked as manual
		after, err := th.Service.GetStatus(user.Id)
		require.Nil(t, err)
		assert.Equal(t, model.StatusOffline, after.Status)
		assert.True(t, after.Manual)
	})
}

func TestOfflineStatusStoreErrors(t *testing.T) {
	mainHelper.Parallel(t)

	setup := func(t *testing.T) (*TestHelper, *mocks.StatusStore) {
		th := SetupWithStoreMock(t)
		return th, th.Service.Store.Status().(*mocks.StatusStore)
	}

	t.Run("a failed read sets the user offline with the current time", func(t *testing.T) {
		th, statusMock := setup(t)
		userID := model.NewId()
		statusMock.On("Get", userID).Return(nil, errors.New("connection reset"))

		before := model.GetMillis()
		th.Service.SetStatusOfflineForDeactivation(th.Context, userID)

		status := th.Service.GetStatusFromCache(userID)
		require.NotNil(t, status)
		assert.Equal(t, model.StatusOffline, status.Status)
		assert.GreaterOrEqual(t, status.LastActivityAt, before)
		statusMock.AssertCalled(t, "SaveOrUpdate", status)
	})

	t.Run("deactivation keeps activity recorded during its database read", func(t *testing.T) {
		th, statusMock := setup(t)
		online := &model.Status{UserId: model.NewId(), Status: model.StatusOnline, LastActivityAt: 100}
		th.Service.AddStatusCache(online)
		statusMock.On("Get", online.UserId).Run(func(mock.Arguments) {
			// A throttled SetStatusOnline: it reaches the cache, not the database.
			th.Service.AddStatusCache(&model.Status{UserId: online.UserId, Status: model.StatusOnline, LastActivityAt: 150})
		}).Return(online, nil)

		th.Service.SetStatusOfflineForDeactivation(th.Context, online.UserId)

		status := th.Service.GetStatusFromCache(online.UserId)
		require.NotNil(t, status)
		assert.Equal(t, model.StatusOffline, status.Status)
		assert.Equal(t, int64(150), status.LastActivityAt)
	})

	for name, setOffline := range map[string]func(th *TestHelper, userID string){
		"deactivation": func(th *TestHelper, userID string) {
			th.Service.SetStatusOfflineForDeactivation(th.Context, userID)
		},
		"a disconnect": func(th *TestHelper, userID string) {
			th.Service.SetStatusOffline(userID, false, false)
		},
	} {
		t.Run("the next disconnect retries a failed write by "+name+" without advancing the last activity", func(t *testing.T) {
			th, statusMock := setup(t)
			// Replace the helper's succeeding SaveOrUpdate. Unset can't do it:
			// it can't match a call registered with mock.AnythingOfType.
			statusMock.ExpectedCalls = slices.DeleteFunc(statusMock.ExpectedCalls, func(call *mock.Call) bool {
				return call.Method == "SaveOrUpdate"
			})
			var saved []*model.Status
			record := func(args mock.Arguments) { saved = append(saved, args.Get(0).(*model.Status)) }
			statusMock.On("SaveOrUpdate", mock.Anything).Run(record).Return(errors.New("connection reset")).Once()
			statusMock.On("SaveOrUpdate", mock.Anything).Run(record).Return(nil).Once()

			online := &model.Status{UserId: model.NewId(), Status: model.StatusOnline, LastActivityAt: 100}
			th.Service.AddStatusCache(online)
			statusMock.On("Get", online.UserId).Return(online, nil)

			setOffline(th, online.UserId)
			th.Service.SetStatusOffline(online.UserId, false, false)

			require.Len(t, saved, 2)
			assert.Equal(t, model.StatusOffline, saved[0].Status)
			assert.Equal(t, saved[0], saved[1])
		})
	}
}

func TestStatusUpdatesForOfflineUsers(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	lastActivityAt := model.GetMillis() - time.Hour.Milliseconds()
	seedOffline := func() string {
		userID := model.NewId()
		th.Service.SaveAndBroadcastStatus(&model.Status{UserId: userID, Status: model.StatusOffline, LastActivityAt: lastActivityAt})
		return userID
	}
	requireStatus := func(t *testing.T, userID, want string) *model.Status {
		t.Helper()
		status, appErr := th.Service.GetStatus(userID)
		require.Nil(t, appErr)
		require.Equal(t, want, status.Status)
		return status
	}

	t.Run("an automatic SetStatusOffline keeps the last activity", func(t *testing.T) {
		userID := seedOffline()

		th.Service.SetStatusOffline(userID, false, false)

		assert.Equal(t, lastActivityAt, requireStatus(t, userID, model.StatusOffline).LastActivityAt)
	})

	t.Run("an automatic QueueSetStatusOffline keeps the last activity and repairs the database", func(t *testing.T) {
		// An offline that never reached the database: the cache has it, the
		// database still says online.
		offlineID := model.NewId()
		require.NoError(t, th.Service.Store.Status().SaveOrUpdate(&model.Status{UserId: offlineID, Status: model.StatusOnline, LastActivityAt: lastActivityAt}))
		th.Service.AddStatusCache(&model.Status{UserId: offlineID, Status: model.StatusOffline, LastActivityAt: lastActivityAt})
		onlineID := model.NewId()
		th.Service.SaveAndBroadcastStatus(&model.Status{UserId: onlineID, Status: model.StatusOnline, LastActivityAt: lastActivityAt})

		th.Service.QueueSetStatusOffline(offlineID, false)
		th.Service.QueueSetStatusOffline(onlineID, false)

		var offline, online *model.Status
		require.Eventually(t, func() bool {
			var err1, err2 error
			offline, err1 = th.Service.Store.Status().Get(offlineID)
			online, err2 = th.Service.Store.Status().Get(onlineID)
			return err1 == nil && err2 == nil && offline.Status == model.StatusOffline && online.Status == model.StatusOffline
		}, 5*time.Second, 100*time.Millisecond, "both queued updates should reach the database")
		assert.Equal(t, lastActivityAt, offline.LastActivityAt)
		assert.Greater(t, online.LastActivityAt, lastActivityAt, "an online user's automatic offline should still advance their last activity")
	})

	t.Run("SetStatusLastActivityAt keeps the last activity", func(t *testing.T) {
		userID := seedOffline()

		// What the hub does when one of the user's websockets closes while
		// an idle one stays open.
		th.Service.SetStatusLastActivityAt(userID, lastActivityAt-time.Minute.Milliseconds())

		assert.Equal(t, lastActivityAt, requireStatus(t, userID, model.StatusOffline).LastActivityAt)
	})

	t.Run("a manual offline still marks the status manual", func(t *testing.T) {
		userID := seedOffline()

		th.Service.SetStatusOffline(userID, true, false)

		assert.True(t, requireStatus(t, userID, model.StatusOffline).Manual)
	})

	t.Run("an idle check brings a user who is still connected back as away", func(t *testing.T) {
		userID := seedOffline()

		// What a pong or an inactive-status request from a live websocket
		// does, when a late disconnect has set its user offline.
		th.Service.SetStatusAwayIfNeeded(userID, false)

		assert.Equal(t, lastActivityAt, requireStatus(t, userID, model.StatusAway).LastActivityAt)
	})
}
