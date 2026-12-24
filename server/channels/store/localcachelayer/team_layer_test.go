// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestTeamStore(t *testing.T) {
	StoreTest(t, storetest.TestTeamStore)
}

func TestTeamStoreCache(t *testing.T) {
	fakeUserId := "123"
	fakeUserTeamIds := []string{"1", "2", "3"}
	logger := mlog.CreateConsoleTestLogger(t)

	t.Run("first call not cached, second cached and returning same data", func(t *testing.T) {
		mockStore := getMockStore(t)
		mockCacheProvider := getMockCacheProvider()
		cachedStore, err := NewLocalCacheLayer(mockStore, nil, nil, mockCacheProvider, logger)
		require.NoError(t, err)

		gotUserTeamIds, err := cachedStore.Team().GetUserTeamIds(fakeUserId, true)
		require.NoError(t, err)
		assert.Equal(t, fakeUserTeamIds, gotUserTeamIds)
		mockStore.Team().(*mocks.TeamStore).AssertNumberOfCalls(t, "GetUserTeamIds", 1)

		gotUserTeamIds, err = cachedStore.Team().GetUserTeamIds(fakeUserId, true)
		require.NoError(t, err)
		assert.Equal(t, fakeUserTeamIds, gotUserTeamIds)
		mockStore.Team().(*mocks.TeamStore).AssertNumberOfCalls(t, "GetUserTeamIds", 1)
	})

	t.Run("first call not cached, second force not cached", func(t *testing.T) {
		mockStore := getMockStore(t)
		mockCacheProvider := getMockCacheProvider()
		cachedStore, err := NewLocalCacheLayer(mockStore, nil, nil, mockCacheProvider, logger)
		require.NoError(t, err)

		gotUserTeamIds, err := cachedStore.Team().GetUserTeamIds(fakeUserId, true)
		require.NoError(t, err)
		assert.Equal(t, fakeUserTeamIds, gotUserTeamIds)
		mockStore.Team().(*mocks.TeamStore).AssertNumberOfCalls(t, "GetUserTeamIds", 1)

		gotUserTeamIds, err = cachedStore.Team().GetUserTeamIds(fakeUserId, false)
		require.NoError(t, err)
		assert.Equal(t, fakeUserTeamIds, gotUserTeamIds)
		mockStore.Team().(*mocks.TeamStore).AssertNumberOfCalls(t, "GetUserTeamIds", 2)
	})

	t.Run("first call not cached, invalidate, and then not cached again", func(t *testing.T) {
		mockStore := getMockStore(t)
		mockCacheProvider := getMockCacheProvider()
		cachedStore, err := NewLocalCacheLayer(mockStore, nil, nil, mockCacheProvider, logger)
		require.NoError(t, err)

		gotUserTeamIds, err := cachedStore.Team().GetUserTeamIds(fakeUserId, true)
		require.NoError(t, err)
		assert.Equal(t, fakeUserTeamIds, gotUserTeamIds)
		mockStore.Team().(*mocks.TeamStore).AssertNumberOfCalls(t, "GetUserTeamIds", 1)

		cachedStore.Team().InvalidateAllTeamIdsForUser(fakeUserId)

		gotUserTeamIds, err = cachedStore.Team().GetUserTeamIds(fakeUserId, true)
		require.NoError(t, err)
		assert.Equal(t, fakeUserTeamIds, gotUserTeamIds)
		mockStore.Team().(*mocks.TeamStore).AssertNumberOfCalls(t, "GetUserTeamIds", 2)
	})
}

func TestTeamStoreTeamMemberRolesCache(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)
	ctxType := mock.AnythingOfType("*request.Context")
	expectedRoles := store.TeamMemberRoles{Roles: "custom_role team_user team_admin", SchemeUser: true, SchemeAdmin: true}
	member := &model.TeamMember{TeamId: "team1", UserId: "user1"}

	guestRoles := store.TeamMemberRoles{Roles: "team_guest", SchemeGuest: true}

	// user1 is a member of team1 only; user2 is a member of team1 and team2, with a
	// different role in each.
	newCachedStore := func(t *testing.T) (LocalCacheStore, *mocks.TeamStore) {
		mockStore := getMockStore(t)
		mockTeamStore := mockStore.Team().(*mocks.TeamStore)
		for _, allowFromCache := range []bool{true, false} {
			mockTeamStore.On("GetTeamMemberRoles", ctxType, "user1", []string{"team1"}, allowFromCache).
				Return(map[string]store.TeamMemberRoles{"team1": expectedRoles}, nil)
		}
		mockTeamStore.On("GetTeamMemberRoles", ctxType, "user1", []string{"team2"}, true).
			Return(map[string]store.TeamMemberRoles{}, nil)
		mockTeamStore.On("GetTeamMemberRoles", ctxType, "user1", []string{"team1", "team2"}, true).
			Return(map[string]store.TeamMemberRoles{"team1": expectedRoles}, nil)
		mockTeamStore.On("GetTeamMemberRoles", ctxType, "user2", []string{"team1"}, true).
			Return(map[string]store.TeamMemberRoles{"team1": expectedRoles}, nil)
		mockTeamStore.On("GetTeamMemberRoles", ctxType, "user2", []string{"team2"}, true).
			Return(map[string]store.TeamMemberRoles{"team2": guestRoles}, nil)

		mockTeamStore.On("SaveMember", ctxType, mock.Anything, mock.Anything).Return(func(_ request.CTX, m *model.TeamMember, _ int) *model.TeamMember { return m }, nil)
		mockTeamStore.On("SaveMultipleMembers", mock.Anything, mock.Anything).Return(func(ms []*model.TeamMember, _ int) []*model.TeamMember { return ms }, nil)
		mockTeamStore.On("UpdateMember", ctxType, mock.Anything).Return(func(_ request.CTX, m *model.TeamMember) *model.TeamMember { return m }, nil)
		mockTeamStore.On("UpdateMultipleMembers", mock.Anything).Return(func(ms []*model.TeamMember) []*model.TeamMember { return ms }, nil)
		mockTeamStore.On("RemoveMember", ctxType, mock.Anything, mock.Anything).Return(nil)
		mockTeamStore.On("RemoveMembers", ctxType, mock.Anything, mock.Anything).Return(nil)
		mockTeamStore.On("UpdateMembersRole", "team1", []string{"user1"}).Return([]*model.TeamMember{member}, nil)
		mockTeamStore.On("RemoveAllMembersByTeam", mock.Anything).Return(nil)
		mockTeamStore.On("RemoveAllMembersByUser", ctxType, mock.Anything).Return(nil)
		mockTeamStore.On("MigrateTeamMembers", mock.Anything, mock.Anything).Return(map[string]string{}, nil)
		mockTeamStore.On("ClearAllCustomRoleAssignments").Return(nil)

		mockUserStore := mockStore.User().(*mocks.UserStore)
		mockUserStore.On("PromoteGuestToUser", ctxType, "user1").Return(nil)
		mockUserStore.On("DemoteUserToGuest", ctxType, "user1").Return(&model.User{Id: "user1"}, nil)

		cachedStore, err := NewLocalCacheLayer(mockStore, nil, nil, getMockCacheProvider(), logger)
		require.NoError(t, err)
		return cachedStore, mockTeamStore
	}

	getRoles := func(t *testing.T, cachedStore LocalCacheStore, teamIDs ...string) map[string]store.TeamMemberRoles {
		t.Helper()
		memberRoles, err := cachedStore.Team().GetTeamMemberRoles(request.TestContext(t), "user1", teamIDs, true)
		require.NoError(t, err)
		return memberRoles
	}

	// fetchCount is how many times the store was asked for user1's roles in exactly teamIDs.
	fetchCount := func(mockTeamStore *mocks.TeamStore, teamIDs ...string) int {
		count := 0
		for _, call := range mockTeamStore.Calls {
			if call.Method == "GetTeamMemberRoles" && assert.ObjectsAreEqual(teamIDs, call.Arguments.Get(2)) {
				count++
			}
		}
		return count
	}

	t.Run("a second call is served from the cache", func(t *testing.T) {
		cachedStore, mockTeamStore := newCachedStore(t)

		assert.Equal(t, map[string]store.TeamMemberRoles{"team1": expectedRoles}, getRoles(t, cachedStore, "team1"))
		assert.Equal(t, map[string]store.TeamMemberRoles{"team1": expectedRoles}, getRoles(t, cachedStore, "team1"))
		assert.Equal(t, 1, fetchCount(mockTeamStore, "team1"))
	})

	t.Run("only the teams missing from the cache are fetched", func(t *testing.T) {
		cachedStore, mockTeamStore := newCachedStore(t)

		getRoles(t, cachedStore, "team1")
		assert.Equal(t, map[string]store.TeamMemberRoles{"team1": expectedRoles}, getRoles(t, cachedStore, "team1", "team2"))
		assert.Equal(t, 1, fetchCount(mockTeamStore, "team2"))
		assert.Equal(t, 0, fetchCount(mockTeamStore, "team1", "team2"))
	})

	t.Run("a mixed hit and miss returns the cached and the fetched roles together", func(t *testing.T) {
		cachedStore, mockTeamStore := newCachedStore(t)
		rctx := request.TestContext(t)

		_, err := cachedStore.Team().GetTeamMemberRoles(rctx, "user2", []string{"team1"}, true)
		require.NoError(t, err)
		memberRoles, err := cachedStore.Team().GetTeamMemberRoles(rctx, "user2", []string{"team1", "team2"}, true)
		require.NoError(t, err)
		assert.Equal(t, map[string]store.TeamMemberRoles{"team1": expectedRoles, "team2": guestRoles}, memberRoles)
		mockTeamStore.AssertNumberOfCalls(t, "GetTeamMemberRoles", 2)

		memberRoles, err = cachedStore.Team().GetTeamMemberRoles(rctx, "user2", []string{"team1", "team2"}, true)
		require.NoError(t, err)
		assert.Equal(t, map[string]store.TeamMemberRoles{"team1": expectedRoles, "team2": guestRoles}, memberRoles)
		mockTeamStore.AssertNumberOfCalls(t, "GetTeamMemberRoles", 2)
	})

	t.Run("a team the user is not a member of is not cached", func(t *testing.T) {
		cachedStore, mockTeamStore := newCachedStore(t)

		assert.Empty(t, getRoles(t, cachedStore, "team2"))
		assert.Empty(t, getRoles(t, cachedStore, "team2"))
		assert.Equal(t, 2, fetchCount(mockTeamStore, "team2"))
	})

	t.Run("not allowing the cache always reads the store", func(t *testing.T) {
		cachedStore, mockTeamStore := newCachedStore(t)

		getRoles(t, cachedStore, "team1")
		_, err := cachedStore.Team().GetTeamMemberRoles(request.TestContext(t), "user1", []string{"team1"}, false)
		require.NoError(t, err)
		assert.Equal(t, 2, fetchCount(mockTeamStore, "team1"))
	})

	rctx := request.TestContext(t)
	invalidations := map[string]func(t *testing.T, cachedStore LocalCacheStore){
		"saving the membership": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().SaveMember(rctx, member, 0)
			require.NoError(t, err)
		},
		"saving several memberships": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().SaveMultipleMembers([]*model.TeamMember{member}, 0)
			require.NoError(t, err)
		},
		"updating the membership": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().UpdateMember(rctx, member)
			require.NoError(t, err)
		},
		"updating several memberships": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().UpdateMultipleMembers([]*model.TeamMember{member})
			require.NoError(t, err)
		},
		"removing the member": func(t *testing.T, cachedStore LocalCacheStore) {
			require.NoError(t, cachedStore.Team().RemoveMember(rctx, "team1", "user1"))
		},
		"removing several members": func(t *testing.T, cachedStore LocalCacheStore) {
			require.NoError(t, cachedStore.Team().RemoveMembers(rctx, "team1", []string{"user1"}))
		},
		"syncing the members' admin role": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().UpdateMembersRole("team1", []string{"user1"})
			require.NoError(t, err)
		},
		"removing every member of the team": func(t *testing.T, cachedStore LocalCacheStore) {
			require.NoError(t, cachedStore.Team().RemoveAllMembersByTeam("team1"))
		},
		"removing every membership of the user": func(t *testing.T, cachedStore LocalCacheStore) {
			require.NoError(t, cachedStore.Team().RemoveAllMembersByUser(rctx, "user1"))
		},
		"migrating team members": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().MigrateTeamMembers("", "")
			require.NoError(t, err)
		},
		"clearing custom role assignments": func(t *testing.T, cachedStore LocalCacheStore) {
			require.NoError(t, cachedStore.Team().ClearAllCustomRoleAssignments())
		},
		"promoting the guest": func(t *testing.T, cachedStore LocalCacheStore) {
			require.NoError(t, cachedStore.User().PromoteGuestToUser(rctx, "user1"))
		},
		"demoting the user": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.User().DemoteUserToGuest(rctx, "user1")
			require.NoError(t, err)
		},
		"clearing the team caches": func(t *testing.T, cachedStore LocalCacheStore) {
			cachedStore.Team().ClearCaches()
		},
		"a cluster invalidation for the membership": func(t *testing.T, cachedStore LocalCacheStore) {
			cachedStore.team.handleClusterInvalidateTeamMemberRoles(&model.ClusterMessage{Data: []byte(teamMemberRolesKey("user1", "team1"))})
		},
		"a cluster purge": func(t *testing.T, cachedStore LocalCacheStore) {
			cachedStore.team.handleClusterInvalidateTeamMemberRoles(&model.ClusterMessage{Data: clearCacheMessageData})
		},
	}
	for name, invalidate := range invalidations {
		t.Run(name+" drops the cached roles", func(t *testing.T) {
			cachedStore, mockTeamStore := newCachedStore(t)

			getRoles(t, cachedStore, "team1")
			invalidate(t, cachedStore)
			getRoles(t, cachedStore, "team1")
			assert.Equal(t, 2, fetchCount(mockTeamStore, "team1"))
		})
	}

	kept := map[string]func(t *testing.T, cachedStore LocalCacheStore){
		"updating the user's membership in another team": func(t *testing.T, cachedStore LocalCacheStore) {
			_, err := cachedStore.Team().UpdateMember(rctx, &model.TeamMember{TeamId: "team2", UserId: "user1"})
			require.NoError(t, err)
		},
		"a cluster invalidation for another membership": func(t *testing.T, cachedStore LocalCacheStore) {
			cachedStore.team.handleClusterInvalidateTeamMemberRoles(&model.ClusterMessage{Data: []byte(teamMemberRolesKey("user2", "team1"))})
		},
	}
	for name, keep := range kept {
		t.Run(name+" keeps the cached roles", func(t *testing.T) {
			cachedStore, mockTeamStore := newCachedStore(t)

			getRoles(t, cachedStore, "team1")
			keep(t, cachedStore)
			getRoles(t, cachedStore, "team1")
			assert.Equal(t, 1, fetchCount(mockTeamStore, "team1"))
		})
	}
}
