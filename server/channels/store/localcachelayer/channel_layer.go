// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer

import (
	"bytes"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

type LocalCacheChannelStore struct {
	store.ChannelStore
	rootStore *LocalCacheStore
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelMemberCounts(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelMemberCountsCache.Purge()
	} else {
		s.rootStore.channelMemberCountsCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelPinnedPostCount(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelPinnedPostCountsCache.Purge()
	} else {
		s.rootStore.channelPinnedPostCountsCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelGuestCounts(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelGuestCountCache.Purge()
	} else {
		s.rootStore.channelGuestCountCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelById(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelByIdCache.Purge()
		s.rootStore.deliveryTracking.purgeChannels()
	} else {
		s.rootStore.channelByIdCache.Remove(string(msg.Data))
		s.rootStore.deliveryTracking.invalidateChannel(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelForUser(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelMembersForUserCache.Purge()
	} else {
		s.rootStore.channelMembersForUserCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelMemberRoles(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelMemberRolesCache.Purge()
	} else {
		s.rootStore.channelMemberRolesCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelMembersNotifyProps(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelMembersNotifyPropsCache.Purge()
	} else {
		s.rootStore.channelMembersNotifyPropsCache.Remove(string(msg.Data))
	}
}

func (s *LocalCacheChannelStore) handleClusterInvalidateChannelByName(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		s.rootStore.channelByNameCache.Purge()
	} else {
		s.rootStore.channelByNameCache.Remove(string(msg.Data))
	}
}

func (s LocalCacheChannelStore) ClearMembersForUserCache() {
	s.rootStore.doClearCacheCluster(s.rootStore.channelMembersForUserCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelMemberRolesCache)
}

func (s LocalCacheChannelStore) ClearCaches() {
	s.rootStore.doClearCacheCluster(s.rootStore.channelMemberCountsCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelPinnedPostCountsCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelGuestCountCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelByIdCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelMembersForUserCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelMemberRolesCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelMembersNotifyPropsCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelByNameCache)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMemberCountsCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelPinnedPostCountsCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelGuestCountCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByIdCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMembersForUserCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMemberRolesCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMembersNotifyPropsCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByNameCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidatePinnedPostCount(channelId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelPinnedPostCountsCache, channelId, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelPinnedPostCountsCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidateMemberCount(channelId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelMemberCountsCache, channelId, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMemberCountsCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidateGuestCount(channelId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelGuestCountCache, channelId, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelGuestCountCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidateChannel(channelId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelByIdCache, channelId, nil)
	s.rootStore.deliveryTracking.invalidateChannel(channelId)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByIdCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidateAllChannelMembersForUser(userId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelMembersForUserCache, userId, nil)
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelMembersForUserCache, userId+"_deleted", nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMembersForUserCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidateCacheForChannelMembersNotifyProps(channelId string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelMembersNotifyPropsCache, channelId, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMembersNotifyPropsCache.Name())
	}
}

func (s LocalCacheChannelStore) InvalidateChannelByName(teamId, name string) {
	props := make(map[string]string)
	props["name"] = name
	if teamId == "" {
		props["id"] = "dm"
	} else {
		props["id"] = teamId
	}

	s.rootStore.doInvalidateCacheCluster(s.rootStore.channelByNameCache, teamId+name, props)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByNameCache.Name())
	}
}

func (s LocalCacheChannelStore) GetMemberCount(channelId string, allowFromCache bool) (int64, error) {
	if allowFromCache {
		var count int64
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelMemberCountsCache, channelId, &count); err == nil {
			return count, nil
		}
	}
	count, err := s.ChannelStore.GetMemberCount(channelId, allowFromCache)

	if allowFromCache && err == nil {
		s.rootStore.doStandardAddToCache(s.rootStore.channelMemberCountsCache, channelId, count)
	}

	return count, err
}

func (s LocalCacheChannelStore) GetGuestCount(channelId string, allowFromCache bool) (int64, error) {
	if allowFromCache {
		var count int64
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelGuestCountCache, channelId, &count); err == nil {
			return count, nil
		}
	}
	count, err := s.ChannelStore.GetGuestCount(channelId, allowFromCache)

	if allowFromCache && err == nil {
		s.rootStore.doStandardAddToCache(s.rootStore.channelGuestCountCache, channelId, count)
	}

	return count, err
}

func (s LocalCacheChannelStore) GetMemberCountFromCache(channelId string) int64 {
	var count int64
	if err := s.rootStore.doStandardReadCache(s.rootStore.channelMemberCountsCache, channelId, &count); err == nil {
		return count
	}

	count, err := s.GetMemberCount(channelId, true)
	if err != nil {
		return 0
	}

	return count
}

func (s LocalCacheChannelStore) GetPinnedPostCount(channelId string, allowFromCache bool) (int64, error) {
	if allowFromCache {
		var count int64
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelPinnedPostCountsCache, channelId, &count); err == nil {
			return count, nil
		}
	}

	count, err := s.ChannelStore.GetPinnedPostCount(channelId, allowFromCache)
	if err != nil {
		return 0, err
	}

	if allowFromCache {
		s.rootStore.doStandardAddToCache(s.rootStore.channelPinnedPostCountsCache, channelId, count)
	}

	return count, nil
}

func (s LocalCacheChannelStore) Save(rctx request.CTX, channel *model.Channel, maxChannelsPerTeam int64, channelOptions ...model.ChannelOption) (*model.Channel, error) {
	newChannel, err := s.ChannelStore.Save(rctx, channel, maxChannelsPerTeam, channelOptions...)
	// Space backing channels are excluded from the generic by-id Get/GetMany (SQL) and resolve
	// only through GetChannelOfType; caching them here would let the generic cached lookups
	// return them and defeat that exclusion.
	if err == nil && !newChannel.IsSpace() {
		s.rootStore.doStandardAddToCache(s.rootStore.channelByIdCache, newChannel.Id, newChannel)
	}
	return newChannel, err
}

func (s LocalCacheChannelStore) Update(rctx request.CTX, channel *model.Channel) (*model.Channel, error) {
	updatedChannel, err := s.ChannelStore.Update(rctx, channel)
	if err == nil {
		s.rootStore.doInvalidateCacheCluster(s.rootStore.channelByIdCache, channel.Id, nil)
	}
	return updatedChannel, err
}

func (s LocalCacheChannelStore) UpdateAndRemoveFromSpace(rctx request.CTX, channel *model.Channel) (*model.Channel, string, error) {
	// The by-name entry of the team the channel is leaving is only known from the stored channel.
	var previous *model.Channel
	if channels, getErr := s.ChannelStore.GetMany([]string{channel.Id}, false); getErr == nil && len(channels) == 1 {
		previous = channels[0]
	}

	updatedChannel, previousSpaceID, err := s.ChannelStore.UpdateAndRemoveFromSpace(rctx, channel)
	if err == nil {
		if previous != nil {
			s.InvalidateChannelByName(previous.TeamId, previous.Name)
		}
		s.InvalidateChannelByName(channel.TeamId, channel.Name)
		s.rootStore.doInvalidateCacheCluster(s.rootStore.channelByIdCache, channel.Id, nil)
	}
	return updatedChannel, previousSpaceID, err
}

func (s LocalCacheChannelStore) SetSpaceId(channelIDs []string, spaceID string) error {
	err := s.ChannelStore.SetSpaceId(channelIDs, spaceID)
	s.invalidateChannelsAfterSpaceChange(channelIDs)
	return err
}

func (s LocalCacheChannelStore) SetSpaceIdIfCurrent(channelIDs []string, expectedSpaceID, spaceID string) ([]string, error) {
	changed, err := s.ChannelStore.SetSpaceIdIfCurrent(channelIDs, expectedSpaceID, spaceID)
	s.invalidateChannelsAfterSpaceChange(channelIDs)
	return changed, err
}

func (s LocalCacheChannelStore) ClearSpaceIdForChannel(channelID, expectedSpaceID string) (bool, error) {
	changed, err := s.ChannelStore.ClearSpaceIdForChannel(channelID, expectedSpaceID)
	s.invalidateChannelsAfterSpaceChange([]string{channelID})
	return changed, err
}

// invalidateChannelsAfterSpaceChange drops the cached copies of channels whose space was written. The
// by-name cache holds whole channels too, so the channels are looked up to find their names. A failed
// write may still have changed rows, so whatever the lookup finds is invalidated regardless. When the
// lookup fails the names are not known, so the whole by-name cache is cleared on every node instead of
// leaving entries that still carry the old space.
func (s LocalCacheChannelStore) invalidateChannelsAfterSpaceChange(channelIDs []string) {
	if len(channelIDs) > 0 {
		channels, getErr := s.ChannelStore.GetMany(channelIDs, false)
		if getErr != nil {
			s.rootStore.doClearCacheCluster(s.rootStore.channelByNameCache)
			if s.rootStore.metrics != nil {
				s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByNameCache.Name())
			}
		} else {
			for _, channel := range channels {
				s.InvalidateChannelByName(channel.TeamId, channel.Name)
			}
		}
	}
	for _, channelID := range channelIDs {
		s.InvalidateChannel(channelID)
	}
}

func (s LocalCacheChannelStore) ClearSpaceId(spaceID string) error {
	err := s.ChannelStore.ClearSpaceId(spaceID)

	// The affected channels are not known to the caller, and may include deleted ones that the
	// by-name caches can still serve, so drop both caches entirely.
	s.rootStore.doClearCacheCluster(s.rootStore.channelByIdCache)
	s.rootStore.doClearCacheCluster(s.rootStore.channelByNameCache)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByIdCache.Name())
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelByNameCache.Name())
	}
	return err
}

func (s LocalCacheChannelStore) Get(id string, allowFromCache bool) (*model.Channel, error) {
	if allowFromCache {
		var cacheItem *model.Channel
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelByIdCache, id, &cacheItem); err == nil {
			return cacheItem, nil
		}
	}

	ch, err := s.ChannelStore.Get(id, allowFromCache)

	if allowFromCache && err == nil {
		s.rootStore.doStandardAddToCache(s.rootStore.channelByIdCache, id, ch)
	}

	return ch, err
}

func (s LocalCacheChannelStore) GetMany(ids []string, allowFromCache bool) (model.ChannelList, error) {
	var foundChannels []*model.Channel
	var channelsToQuery []string

	if !allowFromCache {
		return s.ChannelStore.GetMany(ids, allowFromCache)
	}

	toPass := allocateCacheTargets[*model.Channel](len(ids))
	errs := s.rootStore.doMultiReadCache(s.rootStore.channelByIdCache, ids, toPass)
	for i, err := range errs {
		if err != nil {
			if err != cache.ErrKeyNotFound {
				s.rootStore.logger.Warn("Error in Channelstore.GetMany: ", mlog.Err(err))
			}
			channelsToQuery = append(channelsToQuery, ids[i])
		} else {
			gotChannel := *(toPass[i].(**model.Channel))
			if gotChannel != nil {
				foundChannels = append(foundChannels, gotChannel)
			} else {
				s.rootStore.logger.Warn("Found nil channel in GetMany. This is not expected")
			}
		}
	}

	if len(channelsToQuery) == 0 {
		return foundChannels, nil
	}

	channels, err := s.ChannelStore.GetMany(channelsToQuery, allowFromCache)
	if err != nil {
		return nil, err
	}

	for _, ch := range channels {
		s.rootStore.doStandardAddToCache(s.rootStore.channelByIdCache, ch.Id, ch)
	}

	return append(foundChannels, channels...), nil
}

func (s LocalCacheChannelStore) GetAllChannelMembersForUser(rctx request.CTX, userId string, allowFromCache bool, includeDeleted bool) (map[string]string, error) {
	cache_key := userId
	if includeDeleted {
		cache_key += "_deleted"
	}
	if allowFromCache {
		var ids model.StringMap
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelMembersForUserCache, cache_key, &ids); err == nil {
			return ids, nil
		}
	}

	ids, err := s.ChannelStore.GetAllChannelMembersForUser(rctx, userId, allowFromCache, includeDeleted)
	if err != nil {
		return nil, err
	}

	if allowFromCache {
		s.rootStore.doStandardAddToCache(s.rootStore.channelMembersForUserCache, cache_key, ids)
	}

	return ids, nil
}

func channelMemberRolesKey(userID, channelID string) string {
	return userID + ":" + channelID
}

// GetChannelMemberRoles caches each membership on its own, so a single-channel lookup (the
// channel_read_access broadcast hook makes one per recipient, on the hub) decodes one small
// value. Only memberships that exist are cached: a join can never leave a stale "not a
// member" behind, and the membership writes below invalidate what is cached.
func (s LocalCacheChannelStore) GetChannelMemberRoles(rctx request.CTX, userID string, channelIDs []string, allowFromCache bool) (map[string]store.ChannelMemberRoles, error) {
	if !allowFromCache {
		return s.ChannelStore.GetChannelMemberRoles(rctx, userID, channelIDs, allowFromCache)
	}

	memberRoles := make(map[string]store.ChannelMemberRoles, len(channelIDs))
	keys := make([]string, len(channelIDs))
	for i, channelID := range channelIDs {
		keys[i] = channelMemberRolesKey(userID, channelID)
	}

	var missing []string
	toPass := allocateCacheTargets[store.ChannelMemberRoles](len(keys))
	errs := s.rootStore.doMultiReadCache(s.rootStore.channelMemberRolesCache, keys, toPass)
	for i, err := range errs {
		if err != nil {
			if err != cache.ErrKeyNotFound {
				s.rootStore.logger.Warn("Error in Channelstore.GetChannelMemberRoles: ", mlog.Err(err))
			}
			missing = append(missing, channelIDs[i])
			continue
		}
		memberRoles[channelIDs[i]] = *(toPass[i].(*store.ChannelMemberRoles))
	}

	if len(missing) == 0 {
		return memberRoles, nil
	}

	fetched, err := s.ChannelStore.GetChannelMemberRoles(rctx, userID, missing, allowFromCache)
	if err != nil {
		return nil, err
	}
	for channelID, roles := range fetched {
		s.rootStore.doStandardAddToCache(s.rootStore.channelMemberRolesCache, channelMemberRolesKey(userID, channelID), roles)
		memberRoles[channelID] = roles
	}

	return memberRoles, nil
}

// invalidateChannelMemberRoles drops the cached roles of userIDs in channelID.
func (s LocalCacheChannelStore) invalidateChannelMemberRoles(channelID string, userIDs ...string) {
	if len(userIDs) == 0 {
		return
	}
	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = channelMemberRolesKey(userID, channelID)
	}
	s.rootStore.doMultiInvalidateCacheCluster(s.rootStore.channelMemberRolesCache, keys, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMemberRolesCache.Name())
	}
}

// clearChannelMemberRoles drops every cached membership role, for the writes that change
// memberships without saying which.
func (s LocalCacheChannelStore) clearChannelMemberRoles() {
	s.rootStore.doClearCacheCluster(s.rootStore.channelMemberRolesCache)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.channelMemberRolesCache.Name())
	}
}

func (s LocalCacheChannelStore) GetAllChannelMembersNotifyPropsForChannel(channelId string, allowFromCache bool) (map[string]model.StringMap, error) {
	if allowFromCache {
		var cacheItem map[string]model.StringMap
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelMembersNotifyPropsCache, channelId, &cacheItem); err == nil {
			return cacheItem, nil
		}
	}

	props, err := s.ChannelStore.GetAllChannelMembersNotifyPropsForChannel(channelId, allowFromCache)
	if err != nil {
		return nil, err
	}

	if allowFromCache {
		s.rootStore.doStandardAddToCache(s.rootStore.channelMembersNotifyPropsCache, channelId, props)
	}

	return props, nil
}

func (s LocalCacheChannelStore) GetByNamesIncludeDeleted(teamId string, names []string, allowFromCache bool) ([]*model.Channel, error) {
	return s.getByNames(teamId, names, allowFromCache, true)
}

func (s LocalCacheChannelStore) GetByNames(teamId string, names []string, allowFromCache bool) ([]*model.Channel, error) {
	return s.getByNames(teamId, names, allowFromCache, false)
}

func (s LocalCacheChannelStore) getByNames(teamId string, names []string, allowFromCache, includeArchivedChannels bool) ([]*model.Channel, error) {
	var channels []*model.Channel

	if allowFromCache {
		var misses []string
		visited := make(map[string]struct{})
		var newKeys []string
		for _, name := range names {
			if _, ok := visited[name]; ok {
				continue
			}
			visited[name] = struct{}{}
			newKeys = append(newKeys, teamId+name)
		}

		toPass := allocateCacheTargets[*model.Channel](len(newKeys))
		errs := s.rootStore.doMultiReadCache(s.rootStore.channelByNameCache, newKeys, toPass)
		for i, err := range errs {
			if err != nil {
				if err != cache.ErrKeyNotFound {
					s.rootStore.logger.Warn("Error in Channelstore.GetByNames: ", mlog.Err(err))
				}
				misses = append(misses, strings.TrimPrefix(newKeys[i], teamId))
			} else {
				gotChannel := *(toPass[i].(**model.Channel))
				if (gotChannel != nil) && (includeArchivedChannels || gotChannel.DeleteAt == 0) {
					channels = append(channels, gotChannel)
				} else if gotChannel == nil {
					s.rootStore.logger.Warn("Found nil channel in getByNames. This is not expected")
				}
			}
		}
		names = misses
	}

	if len(names) > 0 {
		var dbChannels []*model.Channel
		var err error
		if includeArchivedChannels {
			dbChannels, err = s.ChannelStore.GetByNamesIncludeDeleted(teamId, names, allowFromCache)
		} else {
			dbChannels, err = s.ChannelStore.GetByNames(teamId, names, allowFromCache)
		}
		if err != nil {
			return nil, err
		}

		for _, channel := range dbChannels {
			if allowFromCache {
				s.rootStore.doStandardAddToCache(s.rootStore.channelByNameCache, teamId+channel.Name, channel)
			}
			channels = append(channels, channel)
		}
	}

	return channels, nil
}

func (s LocalCacheChannelStore) GetByNameIncludeDeleted(teamId string, name string, allowFromCache bool) (*model.Channel, error) {
	return s.getByName(teamId, name, allowFromCache, true)
}

func (s LocalCacheChannelStore) GetByName(teamId string, name string, allowFromCache bool) (*model.Channel, error) {
	return s.getByName(teamId, name, allowFromCache, false)
}

func (s LocalCacheChannelStore) getByName(teamId string, name string, allowFromCache, includeArchivedChannels bool) (*model.Channel, error) {
	var channel *model.Channel

	if allowFromCache {
		if err := s.rootStore.doStandardReadCache(s.rootStore.channelByNameCache, teamId+name, &channel); err == nil {
			if includeArchivedChannels || channel.DeleteAt == 0 {
				return channel, nil
			}
		}
	}

	var err error
	if includeArchivedChannels {
		channel, err = s.ChannelStore.GetByNameIncludeDeleted(teamId, name, allowFromCache)
	} else {
		channel, err = s.ChannelStore.GetByName(teamId, name, allowFromCache)
	}
	if err != nil {
		return nil, err
	}

	if allowFromCache {
		s.rootStore.doStandardAddToCache(s.rootStore.channelByNameCache, teamId+name, channel)
	}

	return channel, nil
}

func (s LocalCacheChannelStore) SaveMember(rctx request.CTX, member *model.ChannelMember) (*model.ChannelMember, error) {
	member, err := s.ChannelStore.SaveMember(rctx, member)
	if err != nil {
		return nil, err
	}

	// For redis, directly increment member count.
	if externalCache, ok := s.rootStore.channelMemberCountsCache.(cache.ExternalCache); ok {
		s.rootStore.doIncrementCache(externalCache, member.ChannelId, 1)
	} else {
		s.InvalidateMemberCount(member.ChannelId)
	}
	return member, nil
}

func (s LocalCacheChannelStore) SaveMultipleMembers(members []*model.ChannelMember) ([]*model.ChannelMember, error) {
	members, err := s.ChannelStore.SaveMultipleMembers(members)
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		// For redis, directly increment member count.
		// It should be possible to group the members from the slice
		// by channelID and increment it once per channel. But it depends
		// on whether all members are part of the same channel or not.
		if externalCache, ok := s.rootStore.channelMemberCountsCache.(cache.ExternalCache); ok {
			s.rootStore.doIncrementCache(externalCache, member.ChannelId, 1)
		} else {
			s.InvalidateMemberCount(member.ChannelId)
		}
	}
	return members, nil
}

func (s LocalCacheChannelStore) GetChannelsMemberCount(channelIDs []string) (_ map[string]int64, err error) {
	counts := make(map[string]int64)
	remainingChannels := make([]string, 0)

	toPass := allocateCacheTargets[int64](len(channelIDs))
	errs := s.rootStore.doMultiReadCache(s.rootStore.channelMemberCountsCache, channelIDs, toPass)
	for i, err := range errs {
		if err != nil {
			if err != cache.ErrKeyNotFound {
				s.rootStore.logger.Warn("Error in Channelstore.GetChannelsMemberCount: ", mlog.Err(err))
			}
			remainingChannels = append(remainingChannels, channelIDs[i])
		} else {
			gotCount := *(toPass[i].(*int64))
			if gotCount != 0 {
				counts[channelIDs[i]] = gotCount
			}
		}
	}

	if len(remainingChannels) > 0 {
		remainingChannels, err := s.ChannelStore.GetChannelsMemberCount(remainingChannels)
		if err != nil {
			return nil, err
		}

		for id, count := range remainingChannels {
			s.rootStore.doStandardAddToCache(s.rootStore.channelMemberCountsCache, id, count)
			counts[id] = count
		}
	}

	return counts, nil
}

func (s LocalCacheChannelStore) UpdateMember(rctx request.CTX, member *model.ChannelMember) (*model.ChannelMember, error) {
	member, err := s.ChannelStore.UpdateMember(rctx, member)
	if err != nil {
		return nil, err
	}
	s.InvalidateMemberCount(member.ChannelId)
	s.invalidateChannelMemberRoles(member.ChannelId, member.UserId)
	return member, nil
}

func (s LocalCacheChannelStore) UpdateMultipleMembers(members []*model.ChannelMember) ([]*model.ChannelMember, error) {
	members, err := s.ChannelStore.UpdateMultipleMembers(members)
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		s.InvalidateMemberCount(member.ChannelId)
		s.invalidateChannelMemberRoles(member.ChannelId, member.UserId)
	}
	return members, nil
}

func (s LocalCacheChannelStore) RemoveMember(rctx request.CTX, channelId, userId string) error {
	err := s.ChannelStore.RemoveMember(rctx, channelId, userId)
	if err != nil {
		return err
	}
	s.invalidateChannelMemberRoles(channelId, userId)

	// For redis, directly decrement member count.
	if externalCache, ok := s.rootStore.channelMemberCountsCache.(cache.ExternalCache); ok {
		s.rootStore.doDecrementCache(externalCache, channelId, 1)
	} else {
		s.InvalidateMemberCount(channelId)
	}
	return nil
}

func (s LocalCacheChannelStore) RemoveMembers(rctx request.CTX, channelId string, userIds []string) error {
	err := s.ChannelStore.RemoveMembers(rctx, channelId, userIds)
	if err != nil {
		return err
	}
	s.invalidateChannelMemberRoles(channelId, userIds...)
	// For redis, directly decrement member count.
	if externalCache, ok := s.rootStore.channelMemberCountsCache.(cache.ExternalCache); ok {
		s.rootStore.doDecrementCache(externalCache, channelId, len(userIds))
	} else {
		s.InvalidateMemberCount(channelId)
	}
	return nil
}

func (s LocalCacheChannelStore) UpdateMembersRole(channelID string, userIDs []string) ([]*model.ChannelMember, error) {
	updated, err := s.ChannelStore.UpdateMembersRole(channelID, userIDs)
	if err != nil {
		return nil, err
	}
	for _, member := range updated {
		s.invalidateChannelMemberRoles(member.ChannelId, member.UserId)
	}
	return updated, nil
}

func (s LocalCacheChannelStore) RemoveAllDeactivatedMembers(rctx request.CTX, channelID string) error {
	if err := s.ChannelStore.RemoveAllDeactivatedMembers(rctx, channelID); err != nil {
		return err
	}
	s.clearChannelMemberRoles()
	return nil
}

func (s LocalCacheChannelStore) PermanentDeleteMembersByChannel(rctx request.CTX, channelID string) error {
	if err := s.ChannelStore.PermanentDeleteMembersByChannel(rctx, channelID); err != nil {
		return err
	}
	s.clearChannelMemberRoles()
	return nil
}

func (s LocalCacheChannelStore) PermanentDeleteMembersByUser(rctx request.CTX, userID string) error {
	if err := s.ChannelStore.PermanentDeleteMembersByUser(rctx, userID); err != nil {
		return err
	}
	s.clearChannelMemberRoles()
	return nil
}

func (s LocalCacheChannelStore) MigrateChannelMembers(fromChannelID string, fromUserID string) (map[string]string, error) {
	result, err := s.ChannelStore.MigrateChannelMembers(fromChannelID, fromUserID)
	if err != nil {
		return nil, err
	}
	s.clearChannelMemberRoles()
	return result, nil
}

func (s LocalCacheChannelStore) ClearAllCustomRoleAssignments() error {
	if err := s.ChannelStore.ClearAllCustomRoleAssignments(); err != nil {
		return err
	}
	s.clearChannelMemberRoles()
	return nil
}
