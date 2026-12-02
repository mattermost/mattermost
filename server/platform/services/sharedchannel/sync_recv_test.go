// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sharedchannel

import (
	"net/http"
	"testing"

	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestProcessSyncMessage(t *testing.T) {
	remoteID := model.NewId()
	channelID := model.NewId()
	rc := &model.RemoteCluster{
		RemoteId: remoteID,
		Name:     "test-remote",
	}

	makeConfig := func() *model.Config {
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.FeatureFlags.EnableSharedChannelsMemberSync = false
		return cfg
	}

	t.Run("returns SyncResponse directly for empty sync message", func(t *testing.T) {
		channel := &model.Channel{Id: channelID, Type: model.ChannelTypeOpen}

		mockChannelStore := &mocks.ChannelStore{}
		mockChannelStore.On("Get", channelID, true).Return(channel, nil)

		mockSCStore := &mocks.SharedChannelStore{}
		mockSCStore.On("HasRemote", channelID, remoteID).Return(true, nil)

		mockStore := &mocks.Store{}
		mockStore.On("Channel").Return(mockChannelStore)
		mockStore.On("SharedChannel").Return(mockSCStore)

		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(logger)
		mockServer.On("Config").Return(makeConfig())

		scs := &Service{server: mockServer}

		syncMsg := &model.SyncMsg{
			ChannelId: channelID,
		}

		resp, err := scs.ProcessSyncMessage(request.TestContext(t), syncMsg, rc)
		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)
		assert.Empty(t, resp.UserErrors)
	})

	t.Run("returns error when channel not found", func(t *testing.T) {
		mockChannelStore := &mocks.ChannelStore{}
		mockChannelStore.On("Get", channelID, true).Return(nil, store.NewErrNotFound("Channel", channelID))

		mockStore := &mocks.Store{}
		mockStore.On("Channel").Return(mockChannelStore)

		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(logger)
		mockServer.On("Config").Return(makeConfig())

		scs := &Service{server: mockServer}

		syncMsg := &model.SyncMsg{
			ChannelId: channelID,
		}

		_, err := scs.ProcessSyncMessage(request.TestContext(t), syncMsg, rc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "channel not found")
	})

	t.Run("returns error when channel not shared with remote", func(t *testing.T) {
		channel := &model.Channel{Id: channelID, Type: model.ChannelTypeOpen}

		mockChannelStore := &mocks.ChannelStore{}
		mockChannelStore.On("Get", channelID, true).Return(channel, nil)

		mockSCStore := &mocks.SharedChannelStore{}
		mockSCStore.On("HasRemote", channelID, remoteID).Return(false, nil)

		mockStore := &mocks.Store{}
		mockStore.On("Channel").Return(mockChannelStore)
		mockStore.On("SharedChannel").Return(mockSCStore)

		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(logger)
		mockServer.On("Config").Return(makeConfig())

		scs := &Service{server: mockServer}

		syncMsg := &model.SyncMsg{
			ChannelId: channelID,
		}

		_, err := scs.ProcessSyncMessage(request.TestContext(t), syncMsg, rc)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrChannelNotShared)
	})

	t.Run("returns error for global user sync with posts", func(t *testing.T) {
		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("Log").Return(logger)
		mockServer.On("Config").Return(makeConfig())

		scs := &Service{server: mockServer}

		syncMsg := &model.SyncMsg{
			ChannelId: "", // global user sync
			Posts:     []*model.Post{{Id: model.NewId()}},
		}

		_, err := scs.ProcessSyncMessage(request.TestContext(t), syncMsg, rc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "should not contain posts")
	})

	t.Run("returns empty response for global user sync with no users", func(t *testing.T) {
		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("Log").Return(logger)
		mockServer.On("Config").Return(makeConfig())

		scs := &Service{server: mockServer}

		syncMsg := &model.SyncMsg{
			ChannelId: "", // global user sync
		}

		resp, err := scs.ProcessSyncMessage(request.TestContext(t), syncMsg, rc)
		require.NoError(t, err)
		assert.Empty(t, resp.UsersSyncd)
	})

	t.Run("post with mismatched channelID is reported in PostErrors", func(t *testing.T) {
		channel := &model.Channel{Id: channelID, Type: model.ChannelTypeOpen}
		wrongChannelID := model.NewId()
		postID := model.NewId()

		mockChannelStore := &mocks.ChannelStore{}
		mockChannelStore.On("Get", channelID, true).Return(channel, nil)

		mockSCStore := &mocks.SharedChannelStore{}
		mockSCStore.On("HasRemote", channelID, remoteID).Return(true, nil)

		mockStore := &mocks.Store{}
		mockStore.On("Channel").Return(mockChannelStore)
		mockStore.On("SharedChannel").Return(mockSCStore)

		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(logger)
		mockServer.On("Config").Return(makeConfig())

		scs := &Service{server: mockServer}

		syncMsg := &model.SyncMsg{
			ChannelId: channelID,
			Posts: []*model.Post{
				{Id: postID, ChannelId: wrongChannelID},
			},
		}

		resp, err := scs.ProcessSyncMessage(request.TestContext(t), syncMsg, rc)
		require.NoError(t, err)
		assert.Contains(t, resp.PostErrors, postID)
	})
}

func TestUpsertSyncUserStatus(t *testing.T) {
	setup := func(remoteID string, user *model.User) (*Service, *MockAppIface, *model.Status, *model.RemoteCluster) {
		var userID string
		if user == nil {
			userID = model.NewId()
		} else {
			userID = user.Id
		}

		status := &model.Status{
			UserId: userID,
			Status: model.StatusDnd,
		}
		remoteCluster := &model.RemoteCluster{
			RemoteId: remoteID,
			Name:     "test-remote",
		}

		mockUserStore := &mocks.UserStore{}
		if user == nil {
			mockUserStore.On("Get", mockTypeContext, mock.Anything).Return(nil, store.NewErrNotFound("User", userID))
		} else {
			mockUserStore.On("Get", mockTypeContext, user.Id).Return(user, nil)
		}

		mockStore := &mocks.Store{}
		mockStore.On("User").Return(mockUserStore)

		logger := mlog.CreateConsoleTestLogger(t)

		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(logger)

		mockApp := &MockAppIface{}
		mockApp.On("SaveAndBroadcastStatus", status).Return()

		scs := &Service{
			server: mockServer,
			app:    mockApp,
		}

		return scs, mockApp, status, remoteCluster
	}

	t.Run("should broadcast changes to a remote user's status", func(t *testing.T) {
		remoteID := model.NewId()
		user := &model.User{
			Id:       model.NewId(),
			RemoteId: model.NewPointer(remoteID),
		}

		scs, mockApp, status, remoteCluster := setup(remoteID, user)

		err := scs.upsertSyncUserStatus(request.TestContext(t), status, remoteCluster)

		require.NoError(t, err)
		mockApp.AssertCalled(t, "SaveAndBroadcastStatus", status)
	})

	t.Run("should return an error when the user doesn't exist locally", func(t *testing.T) {
		remoteID := model.NewId()
		var user *model.User

		scs, mockApp, status, remoteCluster := setup(remoteID, user)

		rctx := request.TestContext(t)
		err := scs.upsertSyncUserStatus(rctx, status, remoteCluster)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "error getting user when syncing status")
		mockApp.AssertNotCalled(t, "SaveAndBroadcastStatus")
	})

	t.Run("should return an error when attempting to sync a local user", func(t *testing.T) {
		remoteID := model.NewId()
		user := &model.User{
			Id:       model.NewId(),
			RemoteId: nil,
		}

		scs, mockApp, status, remoteCluster := setup(remoteID, user)

		rctx := request.TestContext(t)
		err := scs.upsertSyncUserStatus(rctx, status, remoteCluster)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrRemoteIDMismatch)
		assert.Contains(t, err.Error(), "error updating user status")
		mockApp.AssertNotCalled(t, "SaveAndBroadcastStatus")
	})

	t.Run("should return an error when attempting to sync a user from a different remote", func(t *testing.T) {
		remoteID := model.NewId()
		anotherRemoteID := model.NewId()
		user := &model.User{
			Id:       model.NewId(),
			RemoteId: model.NewPointer(anotherRemoteID),
		}

		scs, mockApp, status, remoteCluster := setup(remoteID, user)

		rctx := request.TestContext(t)
		err := scs.upsertSyncUserStatus(rctx, status, remoteCluster)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrRemoteIDMismatch)
		assert.Contains(t, err.Error(), "error updating user status")
		mockApp.AssertNotCalled(t, "SaveAndBroadcastStatus")
	})
}

func TestUpsertSyncPost(t *testing.T) {
	remoteID := model.NewId()
	channelID := model.NewId()
	channel := &model.Channel{Id: channelID, Type: model.ChannelTypeOpen}
	rc := &model.RemoteCluster{RemoteId: remoteID, Name: "test-remote"}

	setup := func(t *testing.T, existing *model.Post) (*Service, *MockAppIface) {
		mockPostStore := &mocks.PostStore{}
		mockPostStore.On("GetSingle", mock.Anything, existing.Id, true).Return(existing, nil)

		mockStore := &mocks.Store{}
		mockStore.On("Post").Return(mockPostStore)

		logger := mlog.CreateConsoleTestLogger(t)
		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(logger)

		mockApp := &MockAppIface{}

		return &Service{server: mockServer, app: mockApp}, mockApp
	}

	t.Run("rejects edit of a post owned by a different remote", func(t *testing.T) {
		otherRemoteID := model.NewId()
		postID := model.NewId()
		existing := &model.Post{Id: postID, ChannelId: channelID, Message: "original", RemoteId: model.NewPointer(otherRemoteID)}

		scs, mockApp := setup(t, existing)

		_, err := scs.upsertSyncPost(&model.Post{Id: postID, ChannelId: channelID, Message: "tampered"}, channel, rc, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrRemoteIDMismatch)
		mockApp.AssertNotCalled(t, "UpdatePost", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("rejects delete of a post owned by a local user", func(t *testing.T) {
		postID := model.NewId()
		existing := &model.Post{Id: postID, ChannelId: channelID, Message: "original", RemoteId: nil}

		scs, mockApp := setup(t, existing)

		_, err := scs.upsertSyncPost(&model.Post{Id: postID, ChannelId: channelID, DeleteAt: model.GetMillis()}, channel, rc, nil)

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrRemoteIDMismatch)
		mockApp.AssertNotCalled(t, "DeletePost", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("allows edit of a post owned by the sending remote", func(t *testing.T) {
		postID := model.NewId()
		existing := &model.Post{Id: postID, ChannelId: channelID, Message: "original", RemoteId: model.NewPointer(remoteID)}

		scs, mockApp := setup(t, existing)
		updated := &model.Post{Id: postID, ChannelId: channelID, Message: "updated"}
		mockApp.On("UpdatePost", mock.Anything, mock.Anything, mock.Anything).Return(updated, false, (*model.AppError)(nil))

		_, err := scs.upsertSyncPost(&model.Post{Id: postID, ChannelId: channelID, Message: "updated"}, channel, rc, nil)

		require.NoError(t, err)
		mockApp.AssertCalled(t, "UpdatePost", mock.Anything, mock.Anything, mock.Anything)
	})
}

type noopPlatform struct{}

func (*noopPlatform) InvalidateCacheForUser(string)            {}
func (*noopPlatform) InvalidateCacheForChannel(*model.Channel) {}

func TestUpsertSyncUserGuestRole(t *testing.T) {
	newServiceWithGuests := func(t *testing.T, userStore *mocks.UserStore, mockApp *MockAppIface, guestsEnabled bool) *Service {
		mockStore := &mocks.Store{}
		mockStore.On("User").Return(userStore)

		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.GuestAccountsSettings.Enable = model.NewPointer(guestsEnabled)

		mockServer := &MockServerIface{}
		mockServer.On("GetStore").Return(mockStore)
		mockServer.On("Log").Return(mlog.CreateConsoleTestLogger(t))
		mockServer.On("Config").Return(cfg)

		mockApp.On("NotifySharedChannelUserUpdate", mock.Anything).Return()

		return &Service{
			server:   mockServer,
			platform: &noopPlatform{},
			app:      mockApp,
		}
	}
	newService := func(t *testing.T, userStore *mocks.UserStore, mockApp *MockAppIface) *Service {
		return newServiceWithGuests(t, userStore, mockApp, true)
	}

	t.Run("insert", func(t *testing.T) {
		tests := []struct {
			name      string
			roles     string
			wantRoles string
		}{
			{name: "guest stays guest", roles: model.SystemGuestRoleId, wantRoles: model.SystemGuestRoleId},
			{name: "user stays user", roles: model.SystemUserRoleId, wantRoles: model.SystemUserRoleId},
			{name: "admin becomes user", roles: model.SystemAdminRoleId + " " + model.SystemUserRoleId, wantRoles: model.SystemUserRoleId},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
				incoming := &model.User{Id: model.NewId(), Username: "alice", Email: "alice@example.com", Roles: tt.roles}

				userStore := &mocks.UserStore{}
				userStore.On("Get", mock.Anything, incoming.Id).Return(nil, store.NewErrNotFound("User", incoming.Id))
				userStore.On("Save", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
					return u.Roles == tt.wantRoles
				})).Return(incoming, nil)

				mockApp := &MockAppIface{}
				scs := newService(t, userStore, mockApp)

				saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
				require.NoError(t, err)
				assert.Equal(t, tt.wantRoles, saved.Roles)
				mockApp.AssertNotCalled(t, "DemoteUserToGuest", mock.Anything, mock.Anything)
				mockApp.AssertNotCalled(t, "PromoteGuestToUser", mock.Anything, mock.Anything, mock.Anything)
			})
		}
	})

	t.Run("update", func(t *testing.T) {
		tests := []struct {
			name          string
			existingRoles string
			incomingRoles string
			oldSender     bool
			wantDemote    bool
			wantPromote   bool
		}{
			{name: "user demoted to guest", existingRoles: model.SystemUserRoleId, incomingRoles: model.SystemGuestRoleId, wantDemote: true},
			{name: "guest promoted to user", existingRoles: model.SystemGuestRoleId, incomingRoles: model.SystemUserRoleId, wantPromote: true},
			{name: "old sender demotes user to guest", existingRoles: model.SystemUserRoleId, incomingRoles: model.SystemGuestRoleId, oldSender: true, wantDemote: true},
			{name: "old sender cannot promote guest", existingRoles: model.SystemGuestRoleId, incomingRoles: model.SystemUserRoleId, oldSender: true},
			{name: "guest unchanged", existingRoles: model.SystemGuestRoleId, incomingRoles: model.SystemGuestRoleId},
			{name: "user unchanged", existingRoles: model.SystemUserRoleId, incomingRoles: model.SystemUserRoleId},
			{name: "admin roles from remote ignored", existingRoles: model.SystemUserRoleId, incomingRoles: model.SystemAdminRoleId + " " + model.SystemUserRoleId},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
				existing := &model.User{
					Id:       model.NewId(),
					Username: "alice:test-remote",
					Email:    model.NewId(),
					RemoteId: model.NewPointer(rc.RemoteId),
					Roles:    tt.existingRoles,
				}
				incoming := &model.User{Id: existing.Id, Username: "alice", Email: "alice@example.com", Roles: tt.incomingRoles}

				wantRoles := tt.existingRoles
				if tt.wantDemote {
					wantRoles = model.SystemGuestRoleId
				}
				if tt.wantPromote {
					wantRoles = model.SystemUserRoleId
				}
				refreshed := existing.DeepCopy()
				refreshed.Roles = wantRoles

				userStore := &mocks.UserStore{}
				userStore.On("Get", mock.Anything, existing.Id).Return(existing, nil).Once()
				userStore.On("Get", mock.Anything, existing.Id).Return(refreshed, nil).Once()
				userStore.On("Update", mock.Anything, mock.Anything, false).Return(func(_ request.CTX, u *model.User, _ bool) *model.UserUpdate {
					// Update does not change roles.
					updated := u.DeepCopy()
					updated.Roles = tt.existingRoles
					return &model.UserUpdate{New: updated}
				}, nil)

				mockApp := &MockAppIface{}
				if tt.wantDemote {
					mockApp.On("DemoteUserToGuest", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
						return u.Id == existing.Id
					})).Return(nil).Once()
				}
				if tt.wantPromote {
					mockApp.On("PromoteGuestToUser", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
						return u.Id == existing.Id
					}), "").Return(nil).Once()
				}
				scs := newService(t, userStore, mockApp)

				saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, !tt.oldSender)
				require.NoError(t, err)
				assert.Equal(t, wantRoles, saved.Roles)
				mockApp.AssertExpectations(t)
				if !tt.wantDemote {
					mockApp.AssertNotCalled(t, "DemoteUserToGuest", mock.Anything, mock.Anything)
				}
				if !tt.wantPromote {
					mockApp.AssertNotCalled(t, "PromoteGuestToUser", mock.Anything, mock.Anything, mock.Anything)
				}
			})
		}
	})

	t.Run("insert deactivates guest when guest accounts are disabled", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		incoming := &model.User{Id: model.NewId(), Username: "alice", Email: "alice@example.com", Roles: model.SystemGuestRoleId}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, incoming.Id).Return(nil, store.NewErrNotFound("User", incoming.Id))
		userStore.On("Save", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
			return u.Roles == model.SystemGuestRoleId && u.DeleteAt > 0
		})).Return(incoming, nil)

		scs := newServiceWithGuests(t, userStore, &MockAppIface{}, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.NoError(t, err)
		assert.Positive(t, saved.DeleteAt)
	})

	t.Run("insert keeps user active when guest accounts are disabled", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		incoming := &model.User{Id: model.NewId(), Username: "alice", Email: "alice@example.com", Roles: model.SystemUserRoleId}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, incoming.Id).Return(nil, store.NewErrNotFound("User", incoming.Id))
		userStore.On("Save", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
			return u.Roles == model.SystemUserRoleId && u.DeleteAt == 0
		})).Return(incoming, nil)

		scs := newServiceWithGuests(t, userStore, &MockAppIface{}, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.NoError(t, err)
		assert.Zero(t, saved.DeleteAt)
	})

	t.Run("demote deactivates user when guest accounts are disabled", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		existing := &model.User{
			Id:       model.NewId(),
			Username: "alice:test-remote",
			Email:    model.NewId(),
			RemoteId: model.NewPointer(rc.RemoteId),
			Roles:    model.SystemUserRoleId,
		}
		incoming := &model.User{Id: existing.Id, Username: "alice", Email: "alice@example.com", Roles: model.SystemGuestRoleId}

		demoted := existing.DeepCopy()
		demoted.Roles = model.SystemGuestRoleId
		deactivated := demoted.DeepCopy()
		deactivated.DeleteAt = model.GetMillis()

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, existing.Id).Return(existing, nil).Once()
		userStore.On("Get", mock.Anything, existing.Id).Return(demoted, nil).Once()
		userStore.On("Update", mock.Anything, mock.Anything, false).Return(func(_ request.CTX, u *model.User, _ bool) *model.UserUpdate {
			updated := u.DeepCopy()
			updated.Roles = model.SystemUserRoleId
			return &model.UserUpdate{New: updated}
		}, nil)

		mockApp := &MockAppIface{}
		mockApp.On("DemoteUserToGuest", mock.Anything, mock.Anything).Return(nil).Once()
		mockApp.On("UpdateActive", mock.Anything, demoted, false).Return(deactivated, nil).Once()
		scs := newServiceWithGuests(t, userStore, mockApp, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.NoError(t, err)
		assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
		assert.Positive(t, saved.DeleteAt)
		mockApp.AssertExpectations(t)
	})

	t.Run("active guest is deactivated when guest accounts are disabled", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		existing := &model.User{
			Id:       model.NewId(),
			Username: "alice:test-remote",
			Email:    model.NewId(),
			RemoteId: model.NewPointer(rc.RemoteId),
			Roles:    model.SystemGuestRoleId,
		}
		incoming := &model.User{Id: existing.Id, Username: "alice", Email: "alice@example.com", Roles: model.SystemGuestRoleId}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, existing.Id).Return(existing, nil).Once()
		userStore.On("Update", mock.Anything, mock.Anything, false).Return(func(_ request.CTX, u *model.User, _ bool) *model.UserUpdate {
			return &model.UserUpdate{New: u.DeepCopy()}
		}, nil)

		deactivated := existing.DeepCopy()
		deactivated.DeleteAt = model.GetMillis()

		mockApp := &MockAppIface{}
		mockApp.On("UpdateActive", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
			return u.Id == existing.Id
		}), false).Return(deactivated, nil).Once()
		scs := newServiceWithGuests(t, userStore, mockApp, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.NoError(t, err)
		assert.Positive(t, saved.DeleteAt)
		mockApp.AssertExpectations(t)
		mockApp.AssertNotCalled(t, "DemoteUserToGuest", mock.Anything, mock.Anything)
	})

	t.Run("guest kept by old sender is deactivated when guest accounts are disabled", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		existing := &model.User{
			Id:       model.NewId(),
			Username: "alice:test-remote",
			Email:    model.NewId(),
			RemoteId: model.NewPointer(rc.RemoteId),
			Roles:    model.SystemGuestRoleId,
		}
		incoming := &model.User{Id: existing.Id, Username: "alice", Email: "alice@example.com", Roles: model.SystemUserRoleId}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, existing.Id).Return(existing, nil).Once()
		userStore.On("Update", mock.Anything, mock.Anything, false).Return(func(_ request.CTX, u *model.User, _ bool) *model.UserUpdate {
			updated := u.DeepCopy()
			updated.Roles = model.SystemGuestRoleId
			return &model.UserUpdate{New: updated}
		}, nil)

		deactivated := existing.DeepCopy()
		deactivated.DeleteAt = model.GetMillis()

		mockApp := &MockAppIface{}
		mockApp.On("UpdateActive", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
			return u.Id == existing.Id
		}), false).Return(deactivated, nil).Once()
		scs := newServiceWithGuests(t, userStore, mockApp, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, false)
		require.NoError(t, err)
		assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
		assert.Positive(t, saved.DeleteAt)
		mockApp.AssertExpectations(t)
		mockApp.AssertNotCalled(t, "PromoteGuestToUser", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("insert bot with guest role as user", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		incoming := &model.User{Id: model.NewId(), Username: "botty", Email: "botty@example.com", Roles: model.SystemGuestRoleId, IsBot: true}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, incoming.Id).Return(nil, store.NewErrNotFound("User", incoming.Id))
		userStore.On("Save", mock.Anything, mock.MatchedBy(func(u *model.User) bool {
			return u.Roles == model.SystemUserRoleId && u.DeleteAt == 0
		})).Return(incoming, nil)

		scs := newServiceWithGuests(t, userStore, &MockAppIface{}, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.NoError(t, err)
		assert.Equal(t, model.SystemUserRoleId, saved.Roles)
		assert.Zero(t, saved.DeleteAt)
	})

	t.Run("update ignores guest role for bot", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		existing := &model.User{
			Id:       model.NewId(),
			Username: "botty:test-remote",
			Email:    model.NewId(),
			RemoteId: model.NewPointer(rc.RemoteId),
			Roles:    model.SystemUserRoleId,
			IsBot:    true,
		}
		incoming := &model.User{Id: existing.Id, Username: "botty", Email: "botty@example.com", Roles: model.SystemGuestRoleId, IsBot: true}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, existing.Id).Return(existing, nil).Once()
		userStore.On("Update", mock.Anything, mock.Anything, false).Return(func(_ request.CTX, u *model.User, _ bool) *model.UserUpdate {
			updated := u.DeepCopy()
			updated.Roles = model.SystemUserRoleId
			return &model.UserUpdate{New: updated}
		}, nil)

		mockApp := &MockAppIface{}
		scs := newServiceWithGuests(t, userStore, mockApp, false)

		saved, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.NoError(t, err)
		assert.Equal(t, model.SystemUserRoleId, saved.Roles)
		assert.Zero(t, saved.DeleteAt)
		mockApp.AssertNotCalled(t, "DemoteUserToGuest", mock.Anything, mock.Anything)
		mockApp.AssertNotCalled(t, "UpdateActive", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("update returns error when demote fails", func(t *testing.T) {
		rc := &model.RemoteCluster{RemoteId: model.NewId(), Name: "test-remote"}
		existing := &model.User{
			Id:       model.NewId(),
			Username: "alice:test-remote",
			Email:    model.NewId(),
			RemoteId: model.NewPointer(rc.RemoteId),
			Roles:    model.SystemUserRoleId,
		}
		incoming := &model.User{Id: existing.Id, Username: "alice", Email: "alice@example.com", Roles: model.SystemGuestRoleId}

		userStore := &mocks.UserStore{}
		userStore.On("Get", mock.Anything, existing.Id).Return(existing, nil).Once()
		userStore.On("Update", mock.Anything, mock.Anything, false).Return(func(_ request.CTX, u *model.User, _ bool) *model.UserUpdate {
			updated := u.DeepCopy()
			updated.Roles = model.SystemUserRoleId
			return &model.UserUpdate{New: updated}
		}, nil)

		mockApp := &MockAppIface{}
		mockApp.On("DemoteUserToGuest", mock.Anything, mock.Anything).
			Return(model.NewAppError("DemoteUserToGuest", "test", nil, "", http.StatusInternalServerError))
		scs := newService(t, userStore, mockApp)

		_, err := scs.upsertSyncUser(request.TestContext(t), incoming, nil, rc, true)
		require.Error(t, err)
	})
}
