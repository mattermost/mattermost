// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer

import (
	"bytes"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

type LocalCacheTeamStore struct {
	store.TeamStore
	rootStore *LocalCacheStore
}

func (s *LocalCacheTeamStore) handleClusterInvalidateTeam(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.teamAllTeamIdsForUserCache.Purge()
	} else {
		s.rootStore.teamAllTeamIdsForUserCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheTeamStore) handleClusterInvalidateTeamMemberRoles(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.teamMemberRolesCache.Purge()
	} else {
		s.rootStore.teamMemberRolesCache.Remove(string(msg.Data))
	}
}

func (s LocalCacheTeamStore) ClearCaches() {
	s.rootStore.teamAllTeamIdsForUserCache.Purge()
	s.rootStore.doClearCacheCluster(s.rootStore.teamMemberRolesCache)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.teamAllTeamIdsForUserCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.teamMemberRolesCache.Name())
	}
}

func (s LocalCacheTeamStore) InvalidateAllTeamIdsForUser(userId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.teamAllTeamIdsForUserCache, userId, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.teamAllTeamIdsForUserCache.Name())
	}
}

func (s LocalCacheTeamStore) GetUserTeamIds(userID string, allowFromCache bool) ([]string, error) {
	if !allowFromCache {
		return s.TeamStore.GetUserTeamIds(userID, allowFromCache)
	}

	var userTeamIds []string
	if err := s.rootStore.doStandardReadCache(s.rootStore.teamAllTeamIdsForUserCache, userID, &userTeamIds); err == nil {
		return userTeamIds, nil
	}

	userTeamIds, err := s.TeamStore.GetUserTeamIds(userID, allowFromCache)
	if err != nil {
		return nil, err
	}

	if len(userTeamIds) > 0 {
		s.rootStore.doStandardAddToCache(s.rootStore.teamAllTeamIdsForUserCache, userID, userTeamIds)
	}

	return userTeamIds, nil
}

func (s LocalCacheTeamStore) Update(team *model.Team) (*model.Team, error) {
	var oldTeam *model.Team
	var err error
	if team.DeleteAt != 0 {
		oldTeam, err = s.TeamStore.Get(team.Id)
		if err != nil {
			return nil, err
		}
	}

	tm, err := s.TeamStore.Update(team)
	if err != nil {
		return nil, err
	}
	defer s.rootStore.doClearCacheCluster(s.rootStore.rolePermissionsCache)

	if oldTeam != nil && oldTeam.DeleteAt == 0 {
		s.rootStore.doClearCacheCluster(s.rootStore.teamAllTeamIdsForUserCache)
	}

	return tm, err
}

func teamMemberRolesKey(userID, teamID string) string {
	return userID + ":" + teamID
}

// GetTeamMemberRoles caches each membership on its own, as GetChannelMemberRoles does. Only
// memberships that exist are cached, so a join never leaves a stale "not a member" behind;
// the membership writes below invalidate what is cached.
func (s LocalCacheTeamStore) GetTeamMemberRoles(rctx request.CTX, userID string, teamIDs []string, allowFromCache bool) (map[string]store.TeamMemberRoles, error) {
	if !allowFromCache {
		return s.TeamStore.GetTeamMemberRoles(rctx, userID, teamIDs, allowFromCache)
	}

	memberRoles := make(map[string]store.TeamMemberRoles, len(teamIDs))
	keys := make([]string, len(teamIDs))
	for i, teamID := range teamIDs {
		keys[i] = teamMemberRolesKey(userID, teamID)
	}

	var missing []string
	toPass := allocateCacheTargets[store.TeamMemberRoles](len(keys))
	errs := s.rootStore.doMultiReadCache(s.rootStore.teamMemberRolesCache, keys, toPass)
	for i, err := range errs {
		if err != nil {
			if err != cache.ErrKeyNotFound {
				s.rootStore.logger.Warn("Error in TeamStore.GetTeamMemberRoles: ", mlog.Err(err))
			}
			missing = append(missing, teamIDs[i])
			continue
		}
		memberRoles[teamIDs[i]] = *(toPass[i].(*store.TeamMemberRoles))
	}

	if len(missing) == 0 {
		return memberRoles, nil
	}

	fetched, err := s.TeamStore.GetTeamMemberRoles(rctx, userID, missing, allowFromCache)
	if err != nil {
		return nil, err
	}
	for teamID, roles := range fetched {
		s.rootStore.doStandardAddToCache(s.rootStore.teamMemberRolesCache, teamMemberRolesKey(userID, teamID), roles)
		memberRoles[teamID] = roles
	}

	return memberRoles, nil
}

// invalidateTeamMemberRoles drops the cached roles of userIDs in teamID.
func (s LocalCacheTeamStore) invalidateTeamMemberRoles(teamID string, userIDs ...string) {
	if len(userIDs) == 0 {
		return
	}
	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = teamMemberRolesKey(userID, teamID)
	}
	s.rootStore.doMultiInvalidateCacheCluster(s.rootStore.teamMemberRolesCache, keys, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.teamMemberRolesCache.Name())
	}
}

// clearTeamMemberRoles drops every cached team membership role, for the writes that change
// memberships without saying which.
func (s LocalCacheTeamStore) clearTeamMemberRoles() {
	s.rootStore.doClearCacheCluster(s.rootStore.teamMemberRolesCache)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.teamMemberRolesCache.Name())
	}
}

func (s LocalCacheTeamStore) SaveMember(rctx request.CTX, member *model.TeamMember, maxUsersPerTeam int) (*model.TeamMember, error) {
	saved, err := s.TeamStore.SaveMember(rctx, member, maxUsersPerTeam)
	if err != nil {
		return nil, err
	}
	s.invalidateTeamMemberRoles(saved.TeamId, saved.UserId)
	return saved, nil
}

func (s LocalCacheTeamStore) SaveMultipleMembers(members []*model.TeamMember, maxUsersPerTeam int) ([]*model.TeamMember, error) {
	saved, err := s.TeamStore.SaveMultipleMembers(members, maxUsersPerTeam)
	if err != nil {
		return nil, err
	}
	for _, member := range saved {
		s.invalidateTeamMemberRoles(member.TeamId, member.UserId)
	}
	return saved, nil
}

func (s LocalCacheTeamStore) UpdateMember(rctx request.CTX, member *model.TeamMember) (*model.TeamMember, error) {
	updated, err := s.TeamStore.UpdateMember(rctx, member)
	if err != nil {
		return nil, err
	}
	s.invalidateTeamMemberRoles(updated.TeamId, updated.UserId)
	return updated, nil
}

func (s LocalCacheTeamStore) UpdateMultipleMembers(members []*model.TeamMember) ([]*model.TeamMember, error) {
	updated, err := s.TeamStore.UpdateMultipleMembers(members)
	if err != nil {
		return nil, err
	}
	for _, member := range updated {
		s.invalidateTeamMemberRoles(member.TeamId, member.UserId)
	}
	return updated, nil
}

func (s LocalCacheTeamStore) RemoveMember(rctx request.CTX, teamID string, userID string) error {
	if err := s.TeamStore.RemoveMember(rctx, teamID, userID); err != nil {
		return err
	}
	s.invalidateTeamMemberRoles(teamID, userID)
	return nil
}

func (s LocalCacheTeamStore) RemoveMembers(rctx request.CTX, teamID string, userIDs []string) error {
	if err := s.TeamStore.RemoveMembers(rctx, teamID, userIDs); err != nil {
		return err
	}
	s.invalidateTeamMemberRoles(teamID, userIDs...)
	return nil
}

func (s LocalCacheTeamStore) UpdateMembersRole(teamID string, adminIDs []string) ([]*model.TeamMember, error) {
	updated, err := s.TeamStore.UpdateMembersRole(teamID, adminIDs)
	if err != nil {
		return nil, err
	}
	for _, member := range updated {
		s.invalidateTeamMemberRoles(member.TeamId, member.UserId)
	}
	return updated, nil
}

func (s LocalCacheTeamStore) RemoveAllMembersByTeam(teamID string) error {
	if err := s.TeamStore.RemoveAllMembersByTeam(teamID); err != nil {
		return err
	}
	s.clearTeamMemberRoles()
	return nil
}

func (s LocalCacheTeamStore) RemoveAllMembersByUser(rctx request.CTX, userID string) error {
	if err := s.TeamStore.RemoveAllMembersByUser(rctx, userID); err != nil {
		return err
	}
	s.clearTeamMemberRoles()
	return nil
}

func (s LocalCacheTeamStore) MigrateTeamMembers(fromTeamID string, fromUserID string) (map[string]string, error) {
	result, err := s.TeamStore.MigrateTeamMembers(fromTeamID, fromUserID)
	if err != nil {
		return nil, err
	}
	s.clearTeamMemberRoles()
	return result, nil
}

func (s LocalCacheTeamStore) ClearAllCustomRoleAssignments() error {
	if err := s.TeamStore.ClearAllCustomRoleAssignments(); err != nil {
		return err
	}
	s.clearTeamMemberRoles()
	return nil
}
