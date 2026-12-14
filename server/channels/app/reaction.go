// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func (a *App) SaveReactionForPost(rctx request.CTX, reaction *model.Reaction) (*model.Reaction, *model.AppError) {
	reaction.EmojiName = strings.ToLower(reaction.EmojiName)
	post, err := a.GetSinglePost(rctx, reaction.PostId, false)
	if err != nil {
		return nil, err
	}

	if post.Type == model.PostTypeBurnOnRead && post.UserId != reaction.UserId {
		receipt, err := a.Srv().Store().ReadReceipt().Get(rctx, post.Id, reaction.UserId)
		if err != nil && !store.IsErrNotFound(err) {
			return nil, model.NewAppError("SaveReactionForPost", "app.reaction.save.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		if receipt == nil || receipt.ExpireAt < model.GetMillis() {
			return nil, model.NewAppError("SaveReactionForPost", "api.reaction.save.burn_on_read.app_error", nil, "", http.StatusForbidden)
		}
	}

	// Check whether this is a valid emoji
	if _, ok := model.GetSystemEmojiId(reaction.EmojiName); !ok {
		if _, emojiErr := a.GetEmojiByName(rctx, reaction.EmojiName); emojiErr != nil {
			return nil, emojiErr
		}
	}

	existing, dErr := a.Srv().Store().Reaction().ExistsOnPost(reaction.PostId, reaction.EmojiName)
	if dErr != nil {
		return nil, model.NewAppError("SaveReactionForPost", "app.reaction.save.save.app_error", nil, "", http.StatusInternalServerError).Wrap(dErr)
	}

	// If it exists already, we don't need to check for the limit
	if !existing {
		count, dErr := a.Srv().Store().Reaction().GetUniqueCountForPost(reaction.PostId)
		if dErr != nil {
			return nil, model.NewAppError("SaveReactionForPost", "app.reaction.save.save.app_error", nil, "", http.StatusInternalServerError).Wrap(dErr)
		}

		if count >= *a.Config().ServiceSettings.UniqueEmojiReactionLimitPerPost {
			return nil, model.NewAppError("SaveReactionForPost", "app.reaction.save.save.too_many_reactions", nil, "", http.StatusBadRequest)
		}
	}

	channel, err := a.GetChannel(rctx, post.ChannelId)
	if err != nil {
		return nil, err
	}

	restrictDM, appErr := a.CheckIfChannelIsRestrictedDM(rctx, channel)
	if appErr != nil {
		return nil, appErr
	}

	if restrictDM {
		err := model.NewAppError("SaveReactionForPost", "api.reaction.save.restricted_dm.error", nil, "", http.StatusBadRequest)
		return nil, err
	}

	if channel.DeleteAt > 0 {
		return nil, model.NewAppError("SaveReactionForPost", "api.reaction.save.archived_channel.app_error", nil, "", http.StatusForbidden)
	}
	// Pre-populating the channelID to save a DB call in store.
	reaction.ChannelId = post.ChannelId
	reaction, nErr := a.Srv().Store().Reaction().Save(reaction)
	if nErr != nil {
		if appErr, ok := errors.AsType[*model.AppError](nErr); ok {
			return nil, appErr
		}
		return nil, model.NewAppError("SaveReactionForPost", "app.reaction.save.save.app_error", nil, "", http.StatusInternalServerError).Wrap(nErr)
	}

	if post.RootId == "" {
		if appErr := a.ResolvePersistentNotification(rctx, post, reaction.UserId); appErr != nil {
			a.CountNotificationReason(model.NotificationStatusError, model.NotificationTypeAll, model.NotificationReasonResolvePersistentNotificationError, model.NotificationNoPlatform)
			a.Log().LogM(mlog.MlvlNotificationError, "Error resolving persistent notification",
				mlog.String("sender_id", reaction.UserId),
				mlog.String("post_id", post.RootId),
				mlog.String("status", model.NotificationStatusError),
				mlog.String("reason", model.NotificationReasonResolvePersistentNotificationError),
				mlog.Err(appErr),
			)
			return nil, appErr
		}
	}

	// The post is always modified since the UpdateAt always changes
	a.Srv().Store().Post().InvalidateLastPostTimeCache(channel.Id)

	pluginContext := pluginContext(rctx)
	a.Srv().Go(func() {
		a.ch.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
			hooks.ReactionHasBeenAdded(pluginContext, reaction)
			return true
		}, plugin.ReactionHasBeenAddedID)
	})

	a.sendReactionEvent(rctx, model.WebsocketEventReactionAdded, reaction, post)

	a.Srv().Go(func() {
		a.followThreadOnReaction(rctx, reaction.UserId, post, channel)
	})

	return reaction, nil
}

// followThreadOnReaction makes a user who reacted to a post follow that post's thread, when the
// admin allows it, the user has collapsed reply threads on, and the user turned the option on.
// A user who already has a membership in the thread keeps it as it is, so a thread the user
// unfollowed stays unfollowed.
func (a *App) followThreadOnReaction(rctx request.CTX, userID string, post *model.Post, channel *model.Channel) {
	if !*a.Config().ServiceSettings.ThreadAutoFollowOnReaction {
		return
	}

	user, appErr := a.GetUser(rctx, userID)
	if appErr != nil {
		rctx.Logger().Warn("Failed to get the user to follow the thread on reaction", mlog.String("user_id", userID), mlog.Err(appErr))
		return
	}
	if user.NotifyProps[model.AutoFollowThreadsOnReactionProp] != "true" {
		return
	}

	if !a.IsCRTEnabledForUser(rctx, userID) {
		return
	}

	threadID := post.RootId
	if threadID == "" {
		threadID = post.Id
	}

	// Most reactions are in threads the user already has a membership in: this read from the
	// replica skips the write for them.
	if _, err := a.Srv().Store().Thread().GetMembershipForUser(userID, threadID); err == nil {
		return
	} else if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
		rctx.Logger().Warn("Failed to get thread membership to follow the thread on reaction", mlog.String("thread_id", threadID), mlog.Err(err))
		return
	}

	// The replica can lag behind an unfollow, so CreateOnly checks again on the master, in the
	// same transaction as the insert, and leaves a membership that exists there unchanged.
	membership, err := a.Srv().Store().Thread().MaintainMembership(userID, threadID, store.ThreadMembershipOpts{
		Following:             true,
		UpdateFollowing:       true,
		UpdateViewedTimestamp: true,
		CreateOnly:            true,
	})
	if err != nil {
		rctx.Logger().Warn("Failed to follow the thread on reaction", mlog.String("thread_id", threadID), mlog.Err(err))
		return
	}
	if !membership.Following {
		return
	}

	if err := a.publishThreadFollowChanged(userID, channel.TeamId, threadID, true); err != nil {
		rctx.Logger().Warn("Failed to publish the thread follow on reaction", mlog.String("thread_id", threadID), mlog.Err(err))
	}
}

func (a *App) GetReactionsForPost(postID string) ([]*model.Reaction, *model.AppError) {
	reactions, err := a.Srv().Store().Reaction().GetForPost(postID, true)
	if err != nil {
		return nil, model.NewAppError("GetReactionsForPost", "app.reaction.get_for_post.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return reactions, nil
}

func (a *App) DeleteReactionForPost(rctx request.CTX, reaction *model.Reaction) *model.AppError {
	reaction.EmojiName = strings.ToLower(reaction.EmojiName)
	post, err := a.GetSinglePost(rctx, reaction.PostId, false)
	if err != nil {
		return err
	}

	channel, err := a.GetChannel(rctx, post.ChannelId)
	if err != nil {
		return err
	}

	restrictDM, appErr := a.CheckIfChannelIsRestrictedDM(rctx, channel)
	if appErr != nil {
		return appErr
	}

	if restrictDM {
		err := model.NewAppError("DeleteReactionForPost", "api.reaction.delete.restricted_dm.error", nil, "", http.StatusBadRequest)
		return err
	}

	if channel.DeleteAt > 0 {
		return model.NewAppError("DeleteReactionForPost", "api.reaction.delete.archived_channel.app_error", nil, "", http.StatusForbidden)
	}

	if _, err := a.Srv().Store().Reaction().Delete(reaction); err != nil {
		return model.NewAppError("DeleteReactionForPost", "app.reaction.delete_all_with_emoji_name.get_reactions.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// The post is always modified since the UpdateAt always changes
	a.Srv().Store().Post().InvalidateLastPostTimeCache(channel.Id)

	pluginContext := pluginContext(rctx)
	a.Srv().Go(func() {
		a.ch.RunMultiHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
			hooks.ReactionHasBeenRemoved(pluginContext, reaction)
			return true
		}, plugin.ReactionHasBeenRemovedID)
	})

	a.sendReactionEvent(rctx, model.WebsocketEventReactionRemoved, reaction, post)

	return nil
}

func (a *App) sendReactionEvent(rctx request.CTX, event model.WebsocketEventType, reaction *model.Reaction, post *model.Post) {
	// send out that a reaction has been added/removed
	message := model.NewWebSocketEvent(event, "", post.ChannelId, "", nil, "")
	reactionJSON, err := json.Marshal(reaction)
	if err != nil {
		rctx.Logger().Warn("Failed to encode reaction to JSON", mlog.Err(err))
	}
	message.Add("reaction", string(reactionJSON))

	// For burn-on-read posts, filter recipients based on read receipts
	if post.Type == model.PostTypeBurnOnRead {
		useBurnOnReadReactionHook(message, post.UserId, post.Id)
	}

	a.Publish(message)
}
