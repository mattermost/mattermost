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
)

type LocalCacheAccessControlPolicyStore struct {
	store.AccessControlPolicyStore
	rootStore *LocalCacheStore
}

func (s *LocalCacheAccessControlPolicyStore) handleClusterInvalidateAccessControlPolicyEtag(msg *model.ClusterMessage) {
	if bytes.Equal(msg.Data, clearCacheMessageData) {
		if err := s.rootStore.accessControlPolicyEtagCache.Purge(); err != nil {
			s.rootStore.logger.Warn("failed to purge access control policy etag cache", mlog.Err(err))
		}
	} else if err := s.rootStore.accessControlPolicyEtagCache.Remove(string(msg.Data)); err != nil {
		s.rootStore.logger.Warn("failed to remove access control policy etag cache entry", mlog.Err(err))
	}
}

// Keyed by channel ID, with the empty string as the system-scoped-only bucket. Every channel's
// epoch folds in the permission policies, so a permission-policy change has to clear the whole
// cache; a single channel's change only invalidates its own key. A team's policy changes clear
// the whole cache too, since the team's channels are not known here.
//
// The entry records the team it was computed for, so a channel moved to another team misses
// instead of serving the old team's epoch, while invalidation stays keyed by channel alone.
func (s LocalCacheAccessControlPolicyStore) GetEtagEpoch(rctx request.CTX, channelID, teamID string) (string, error) {
	var entry string
	if err := s.rootStore.doStandardReadCache(s.rootStore.accessControlPolicyEtagCache, channelID, &entry); err == nil {
		if cachedTeamID, epoch, ok := strings.Cut(entry, etagEpochTeamSeparator); ok && cachedTeamID == teamID {
			return epoch, nil
		}
	}

	epoch, err := s.AccessControlPolicyStore.GetEtagEpoch(rctx, channelID, teamID)
	if err != nil {
		return "", err
	}

	s.rootStore.doStandardAddToCache(s.rootStore.accessControlPolicyEtagCache, channelID, teamID+etagEpochTeamSeparator+epoch)
	return epoch, nil
}

// etagEpochTeamSeparator cannot occur in an ID or in an epoch.
const etagEpochTeamSeparator = "/"

func (s LocalCacheAccessControlPolicyStore) InvalidateEtagForChannel(channelID string) {
	s.rootStore.doInvalidateCacheCluster(s.rootStore.accessControlPolicyEtagCache, channelID, nil)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.accessControlPolicyEtagCache.Name())
	}
}

func (s LocalCacheAccessControlPolicyStore) ClearEtagCache() {
	s.rootStore.doClearCacheCluster(s.rootStore.accessControlPolicyEtagCache)
	if s.rootStore.metrics != nil {
		s.rootStore.metrics.IncrementMemCacheInvalidationCounter(s.rootStore.accessControlPolicyEtagCache.Name())
	}
}
