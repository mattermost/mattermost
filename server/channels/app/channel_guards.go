// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// Backoff bounds for the guard-cache reload retry. Package vars (not consts) so tests can shrink
// them via t.Cleanup-restored override.
var (
	guardCacheRetryInitialDelay = 1 * time.Second
	guardCacheRetryMaxDelay     = 5 * time.Minute
)

const clusterEventInvalidateChannelGuardCache = model.ClusterEvent("inv_channel_guards")

// maxChannelGuardsBulkSize is the maximum number of channel IDs accepted by RegisterChannelGuards
// and UnregisterChannelGuards in a single call. PostgreSQL caps bind parameters at 65535; SaveBulk
// uses three per row, so 21845 would be the hard ceiling. Using a conservative 10000 keeps well
// below that limit and matches the scale of real workloads.
const maxChannelGuardsBulkSize = 10000

// reloadGuardCache scans the ChannelGuards table and atomically replaces the in-memory cache with
// the result. Used both at startup (from NewChannels) and as a fallback when an incremental refresh
// is not possible. Forces a master read because all callers (post-write reload, cluster
// invalidation) can race with replica lag.
func (ch *Channels) reloadGuardCache(rctx request.CTX, s store.Store) error {
	guards, err := s.ChannelGuard().GetAll(store.RequestContextWithMaster(rctx))
	if err != nil {
		return err
	}

	fresh := &sync.Map{}
	grouped := map[string][]*store.ChannelGuard{}
	for _, g := range guards {
		grouped[g.ChannelId] = append(grouped[g.ChannelId], g)
	}
	for channelID, slice := range grouped {
		fresh.Store(channelID, slice)
	}

	ch.guardCache.Store(fresh)
	return nil
}

// refreshGuardCacheForChannels updates only the cache entries for the given channelIDs by fetching
// their current guards from the store. Guards for channels not in channelIDs are left untouched.
// A channel whose guards were all deleted is cleared from the cache.
func (ch *Channels) refreshGuardCacheForChannels(rctx request.CTX, s store.Store, channelIDs []string) error {
	guards, err := s.ChannelGuard().GetForChannels(store.RequestContextWithMaster(rctx), channelIDs)
	if err != nil {
		return err
	}

	// Group fetched guards by channelID. Pre-seed all requested IDs so channels with no
	// remaining guards get cleared from the cache.
	byChannel := make(map[string][]*store.ChannelGuard, len(channelIDs))
	for _, id := range channelIDs {
		byChannel[id] = nil
	}
	for _, g := range guards {
		byChannel[g.ChannelId] = append(byChannel[g.ChannelId], g)
	}

	m := ch.guardCache.Load()
	if m == nil {
		m = &sync.Map{}
		ch.guardCache.Store(m)
	}
	for channelID, slice := range byChannel {
		if len(slice) == 0 {
			m.Delete(channelID)
		} else {
			m.Store(channelID, slice)
		}
	}
	return nil
}

// getGuardsForChannel returns the cached guard slice for a channel, or nil if none.
func (ch *Channels) getGuardsForChannel(channelID string) []*store.ChannelGuard {
	m := ch.guardCache.Load()
	if m == nil {
		return nil
	}
	v, ok := m.Load(channelID)
	if !ok {
		return nil
	}
	guards, _ := v.([]*store.ChannelGuard)
	return guards
}

// clusterInvalidateGuardCacheHandler is registered as the receive-side handler for
// clusterEventInvalidateChannelGuardCache. When the message carries channel IDs the handler
// refreshes only those entries; otherwise it falls back to a full table reload.
func (ch *Channels) clusterInvalidateGuardCacheHandler(msg *model.ClusterMessage) {
	rctx := request.EmptyContext(ch.srv.Log())

	if len(msg.Data) > 0 {
		var channelIDs []string
		if jsonErr := json.Unmarshal(msg.Data, &channelIDs); jsonErr == nil && len(channelIDs) > 0 {
			if err := ch.refreshGuardCacheForChannels(rctx, ch.srv.Store(), channelIDs); err != nil {
				ch.srv.Log().Warn(
					"Failed to refresh channel guard cache for channels after cluster invalidation; retry scheduled",
					mlog.String("event", string(msg.Event)),
					mlog.Err(err),
				)
				ch.scheduleGuardCacheReloadRetry()
			}
			return
		}
	}

	// Empty or unparseable payload: full reload.
	if err := ch.reloadGuardCache(rctx, ch.srv.Store()); err != nil {
		ch.srv.Log().Warn(
			"Failed to reload channel guard cache after cluster invalidation; retry scheduled",
			mlog.String("event", string(msg.Event)),
			mlog.Err(err),
		)
		ch.scheduleGuardCacheReloadRetry()
	}
}

// broadcastChannelGuardInvalidation tells the rest of the cluster to update their guard caches.
// channelIDs is encoded in the message payload so receivers can do an incremental refresh.
func (ch *Channels) broadcastChannelGuardInvalidation(channelIDs []string) {
	cluster := ch.srv.platform.Cluster()
	if cluster == nil {
		return
	}

	var data []byte
	if len(channelIDs) > 0 {
		data, _ = json.Marshal(channelIDs)
	}

	msg := &model.ClusterMessage{
		Event:            clusterEventInvalidateChannelGuardCache,
		SendType:         model.ClusterSendReliable,
		WaitForAllToSend: true,
		Data:             data,
	}
	cluster.SendClusterMessage(msg)
}

// RegisterChannelGuard records that pluginID claims channelID. The caller's pluginID is expected to
// be lowercased.
func (a *App) RegisterChannelGuard(rctx request.CTX, channelID, pluginID string) *model.AppError {
	if channelID == "" {
		return model.NewAppError("RegisterChannelGuard", "app.channel_guard.register.empty_channel.app_error", nil, "", http.StatusBadRequest)
	}
	if !model.IsValidId(channelID) {
		return model.NewAppError("RegisterChannelGuard", "app.channel_guard.invalid_channel.app_error", nil, "", http.StatusBadRequest)
	}

	guard := &store.ChannelGuard{
		ChannelId: channelID,
		PluginId:  pluginID,
		CreatedAt: model.GetMillis(),
	}
	if err := a.Srv().Store().ChannelGuard().Save(rctx, guard); err != nil {
		return model.NewAppError("RegisterChannelGuard", "app.channel_guard.register.app_error", nil, err.Error(), http.StatusInternalServerError).Wrap(err)
	}

	ch := a.Channels()
	if err := ch.refreshGuardCacheForChannels(rctx, a.Srv().Store(), []string{channelID}); err != nil {
		a.Srv().Log().Warn(
			"Failed to refresh channel guard cache after Register; retry scheduled",
			mlog.String("channel_id", channelID),
			mlog.String("plugin_id", pluginID),
			mlog.Err(err),
		)
		ch.scheduleGuardCacheReloadRetry()
	}
	ch.broadcastChannelGuardInvalidation([]string{channelID})
	return nil
}

// RegisterChannelGuards records that pluginID claims all given channelIDs in a single bulk
// operation. Any channel ID that is empty or not a valid model ID is rejected and the whole
// call returns an error without touching the store. The caller's pluginID is expected to be
// lowercased.
func (a *App) RegisterChannelGuards(rctx request.CTX, channelIDs []string, pluginID string) *model.AppError {
	if len(channelIDs) == 0 {
		return nil
	}
	if len(channelIDs) > maxChannelGuardsBulkSize {
		return model.NewAppError("RegisterChannelGuards", "app.channel_guard.register_bulk.too_many.app_error",
			map[string]any{"Max": maxChannelGuardsBulkSize, "Got": len(channelIDs)},
			"", http.StatusBadRequest)
	}
	for _, channelID := range channelIDs {
		if channelID == "" {
			return model.NewAppError("RegisterChannelGuards", "app.channel_guard.register.empty_channel.app_error", nil, "", http.StatusBadRequest)
		}
		if !model.IsValidId(channelID) {
			return model.NewAppError("RegisterChannelGuards", "app.channel_guard.invalid_channel.app_error", nil, "", http.StatusBadRequest)
		}
	}

	now := model.GetMillis()
	guards := make([]*store.ChannelGuard, len(channelIDs))
	for i, id := range channelIDs {
		guards[i] = &store.ChannelGuard{ChannelId: id, PluginId: pluginID, CreatedAt: now}
	}
	if err := a.Srv().Store().ChannelGuard().SaveBulk(rctx, guards); err != nil {
		return model.NewAppError("RegisterChannelGuards", "app.channel_guard.register_bulk.app_error", nil, err.Error(), http.StatusInternalServerError).Wrap(err)
	}

	ch := a.Channels()
	if err := ch.refreshGuardCacheForChannels(rctx, a.Srv().Store(), channelIDs); err != nil {
		a.Srv().Log().Warn(
			"Failed to refresh channel guard cache after bulk Register; retry scheduled",
			mlog.String("plugin_id", pluginID),
			mlog.Int("count", len(channelIDs)),
			mlog.Err(err),
		)
		ch.scheduleGuardCacheReloadRetry()
	}
	ch.broadcastChannelGuardInvalidation(channelIDs)
	return nil
}

// UnregisterChannelGuard removes pluginID's claim on channelID. If pluginID has no claim on the
// channel, this is a no-op (returns nil). The store-level DELETE matches by both ChannelId and
// PluginId, so other plugins' claims on the same channel are left untouched.
func (a *App) UnregisterChannelGuard(rctx request.CTX, channelID, pluginID string) *model.AppError {
	if channelID == "" {
		return model.NewAppError("UnregisterChannelGuard", "app.channel_guard.unregister.empty_channel.app_error", nil, "", http.StatusBadRequest)
	}
	if !model.IsValidId(channelID) {
		return model.NewAppError("UnregisterChannelGuard", "app.channel_guard.invalid_channel.app_error", nil, "", http.StatusBadRequest)
	}

	rowsAffected, err := a.Srv().Store().ChannelGuard().Delete(rctx, channelID, pluginID)
	if err != nil {
		return model.NewAppError("UnregisterChannelGuard", "app.channel_guard.unregister.app_error", nil, err.Error(), http.StatusInternalServerError).Wrap(err)
	}
	if rowsAffected == 0 {
		a.Srv().Log().Warn(
			"UnregisterChannelGuard removed no rows; pluginID does not match any guard for this channel",
			mlog.String("error_id", "unregister_no_matching_guard"),
			mlog.String("channel_id", channelID),
			mlog.String("plugin_id", pluginID),
		)
	}

	ch := a.Channels()
	if err := ch.refreshGuardCacheForChannels(rctx, a.Srv().Store(), []string{channelID}); err != nil {
		a.Srv().Log().Warn(
			"Failed to refresh channel guard cache after Unregister; retry scheduled",
			mlog.String("channel_id", channelID),
			mlog.String("plugin_id", pluginID),
			mlog.Err(err),
		)
		ch.scheduleGuardCacheReloadRetry()
	}
	ch.broadcastChannelGuardInvalidation([]string{channelID})
	return nil
}

// UnregisterChannelGuards removes pluginID's claim on all given channelIDs in a single bulk
// operation. Any channel ID that is empty or not a valid model ID is rejected and the whole
// call returns an error without touching the store. The caller's pluginID is expected to be
// lowercased.
func (a *App) UnregisterChannelGuards(rctx request.CTX, channelIDs []string, pluginID string) *model.AppError {
	if len(channelIDs) == 0 {
		return nil
	}
	if len(channelIDs) > maxChannelGuardsBulkSize {
		return model.NewAppError("UnregisterChannelGuards", "app.channel_guard.unregister_bulk.too_many.app_error",
			map[string]any{"Max": maxChannelGuardsBulkSize, "Got": len(channelIDs)},
			"", http.StatusBadRequest)
	}
	for _, channelID := range channelIDs {
		if channelID == "" {
			return model.NewAppError("UnregisterChannelGuards", "app.channel_guard.unregister.empty_channel.app_error", nil, "", http.StatusBadRequest)
		}
		if !model.IsValidId(channelID) {
			return model.NewAppError("UnregisterChannelGuards", "app.channel_guard.invalid_channel.app_error", nil, "", http.StatusBadRequest)
		}
	}

	rowsAffected, err := a.Srv().Store().ChannelGuard().DeleteBulk(rctx, channelIDs, pluginID)
	if err != nil {
		return model.NewAppError("UnregisterChannelGuards", "app.channel_guard.unregister_bulk.app_error", nil, err.Error(), http.StatusInternalServerError).Wrap(err)
	}
	if rowsAffected == 0 {
		a.Srv().Log().Warn(
			"UnregisterChannelGuards removed no rows; pluginID does not match any guard for the given channels",
			mlog.String("error_id", "unregister_bulk_no_matching_guards"),
			mlog.String("plugin_id", pluginID),
			mlog.Int("count", len(channelIDs)),
		)
	}

	ch := a.Channels()
	if err := ch.refreshGuardCacheForChannels(rctx, a.Srv().Store(), channelIDs); err != nil {
		a.Srv().Log().Warn(
			"Failed to refresh channel guard cache after bulk Unregister; retry scheduled",
			mlog.String("plugin_id", pluginID),
			mlog.Int("count", len(channelIDs)),
			mlog.Err(err),
		)
		ch.scheduleGuardCacheReloadRetry()
	}
	ch.broadcastChannelGuardInvalidation(channelIDs)
	return nil
}

// scheduleGuardCacheReloadRetry kicks off a single in-flight retry goroutine that calls
// reloadGuardCache with exponential backoff until success or until the server is shutting down.
// Multiple concurrent calls collapse to a single retry — useful when Register, Unregister, the
// cluster handler, and the startup loader can all see the same DB outage simultaneously.
//
// Returns true if a new retry goroutine was scheduled, false if one was already in flight. Call
// sites can ignore the return value; tests use it to assert single-flight semantics.
func (ch *Channels) scheduleGuardCacheReloadRetry() bool {
	if !ch.guardCacheRetryInFlight.CompareAndSwap(false, true) {
		return false
	}
	go ch.runGuardCacheReloadRetry()
	return true
}

func (ch *Channels) runGuardCacheReloadRetry() {
	defer ch.guardCacheRetryInFlight.Store(false)
	rctx := request.EmptyContext(ch.srv.Log())

	delay := guardCacheRetryInitialDelay
	for attempt := 1; ; attempt++ {
		timer := time.NewTimer(delay)
		select {
		case <-ch.interruptQuitChan:
			timer.Stop()
			ch.srv.Log().Info(
				"Channel guard cache reload retry cancelled by shutdown",
				mlog.Int("attempt", attempt),
			)
			return
		case <-timer.C:
		}

		if err := ch.reloadGuardCache(rctx, ch.srv.Store()); err != nil {
			ch.srv.Log().Info(
				"Channel guard cache reload retry attempt failed; will retry",
				mlog.Int("attempt", attempt),
				mlog.Err(err),
			)
			delay *= 2
			if delay > guardCacheRetryMaxDelay {
				delay = guardCacheRetryMaxDelay
			}
			continue
		}

		ch.srv.Log().Info(
			"Channel guard cache reload retry succeeded",
			mlog.Int("attempt", attempt),
		)
		return
	}
}
