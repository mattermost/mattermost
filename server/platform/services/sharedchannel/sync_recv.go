// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sharedchannel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/platform/services/remotecluster"
)

var (
	ErrRemoteIDMismatch  = errors.New("remoteID mismatch")
	ErrChannelIDMismatch = errors.New("channelID mismatch")
	ErrUserDMPermission  = errors.New("users cannot DM each other")
	ErrChannelNotShared  = errors.New("channel is no longer shared")
)

func (scs *Service) onReceiveSyncMessage(msg model.RemoteClusterMsg, rc *model.RemoteCluster, response *remotecluster.Response) error {
	if msg.Topic != TopicSync && msg.Topic != TopicChannelMembership && msg.Topic != TopicGlobalUserSync {
		return fmt.Errorf("wrong topic, expected sync-related topic, got `%s`", msg.Topic)
	}
	if len(msg.Payload) == 0 {
		return errors.New("empty sync message")
	}

	if scs.server.Log().IsLevelEnabled(mlog.LvlSharedChannelServiceMessagesInbound) {
		scs.server.Log().Log(mlog.LvlSharedChannelServiceMessagesInbound, "inbound message",
			mlog.String("remote", rc.DisplayName),
			mlog.String("msg", msg.Payload),
		)
	}

	var sm model.SyncMsg
	if err := json.Unmarshal(msg.Payload, &sm); err != nil {
		return fmt.Errorf("invalid sync message: %w", err)
	}
	return scs.processSyncMessageForRemote(request.EmptyContext(scs.server.Log()), &sm, rc, response)
}

// processGlobalUserSync processes a global user sync message from a remote cluster or plugin.
// Returns the SyncResponse directly.
func (scs *Service) processGlobalUserSync(rctx request.CTX, syncMsg *model.SyncMsg, rc *model.RemoteCluster) (model.SyncResponse, error) {
	syncResp := model.SyncResponse{
		UserErrors: make([]string, 0),
		UsersSyncd: make([]string, 0),
	}

	scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Processing global user sync",
		mlog.String("remote", rc.Name),
		mlog.Int("user_count", len(syncMsg.Users)),
	)

	// Process all users in the sync message
	for _, user := range syncMsg.Users {
		if userSaved, err := scs.upsertSyncUser(rctx, user, nil, rc, syncMsg.GuestRolesSynced); err != nil {
			syncResp.UserErrors = append(syncResp.UserErrors, user.Id)
		} else {
			syncResp.UsersSyncd = append(syncResp.UsersSyncd, userSaved.Id)
			if syncResp.UsersLastUpdateAt < user.UpdateAt {
				syncResp.UsersLastUpdateAt = user.UpdateAt
			}
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Global user upserted via sync",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", user.Id),
			)
		}
	}

	return syncResp, nil
}

// ProcessSyncMessage processes an inbound sync message from a remote cluster or plugin.
// Returns the SyncResponse directly.
func (scs *Service) ProcessSyncMessage(rctx request.CTX, syncMsg *model.SyncMsg, rc *model.RemoteCluster) (model.SyncResponse, error) {
	var targetChannel *model.Channel
	var team *model.Team

	var err error
	syncResp := model.SyncResponse{
		UserErrors:            make([]string, 0),
		UsersSyncd:            make([]string, 0),
		PostErrors:            make([]string, 0),
		ReactionErrors:        make([]string, 0),
		AcknowledgementErrors: make([]string, 0),
		MembershipErrors:      make([]string, 0),
	}

	scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Sync msg received",
		mlog.String("remote", rc.Name),
		mlog.String("channel_id", syncMsg.ChannelId),
		mlog.Int("user_count", len(syncMsg.Users)),
		mlog.Int("post_count", len(syncMsg.Posts)),
		mlog.Int("reaction_count", len(syncMsg.Reactions)),
		mlog.Int("acknowledgement_count", len(syncMsg.Acknowledgements)),
		mlog.Int("status_count", len(syncMsg.Statuses)),
		mlog.Int("membership_change_count", len(syncMsg.MembershipChanges)),
	)

	// Check if this is a global user sync message (no channel ID and only users)
	if syncMsg.ChannelId == "" {
		if len(syncMsg.Posts) != 0 ||
			len(syncMsg.Reactions) != 0 ||
			len(syncMsg.Statuses) != 0 {
			return syncResp, fmt.Errorf("global user sync message should not contain posts, reactions or statuses")
		}

		if len(syncMsg.Users) == 0 {
			return syncResp, nil
		}
		// Check if feature flag is enabled
		if !scs.isGlobalUserSyncEnabled() {
			return syncResp, nil
		}
		return scs.processGlobalUserSync(rctx, syncMsg, rc)
	}

	// For regular sync messages, we need a specific channel
	if targetChannel, err = scs.server.GetStore().Channel().Get(syncMsg.ChannelId, true); err != nil {
		// if the channel doesn't exist then none of these sync items are going to work.
		return syncResp, fmt.Errorf("channel not found processing sync message: %w", err)
	}

	// make sure target channel is shared with the remote
	exists, err := scs.server.GetStore().SharedChannel().HasRemote(targetChannel.Id, rc.RemoteId)
	if err != nil {
		return syncResp, fmt.Errorf("cannot check channel share state for sync message: %w", err)
	}
	if !exists {
		return syncResp, fmt.Errorf("cannot process sync message; %w: %s",
			ErrChannelNotShared, syncMsg.ChannelId)
	}

	// add/update users before posts
	for _, user := range syncMsg.Users {
		if userSaved, err := scs.upsertSyncUser(rctx, user, targetChannel, rc, syncMsg.GuestRolesSynced); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error upserting sync user",
				mlog.String("remote", rc.Name),
				mlog.String("channel_id", syncMsg.ChannelId),
				mlog.String("user_id", user.Id),
				mlog.Err(err))
		} else {
			syncResp.UsersSyncd = append(syncResp.UsersSyncd, userSaved.Id)
			if syncResp.UsersLastUpdateAt < user.UpdateAt {
				syncResp.UsersLastUpdateAt = user.UpdateAt
			}
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "User upserted via sync",
				mlog.String("remote", rc.Name),
				mlog.String("channel_id", syncMsg.ChannelId),
				mlog.String("user_id", user.Id),
			)
		}
	}

	var propertyValuesByPost map[string]*model.SyncPostPropertyValues
	if len(syncMsg.PostPropertyValues) > 0 && scs.postPropertySyncEnabled() {
		propertyValuesByPost = make(map[string]*model.SyncPostPropertyValues, len(syncMsg.PostPropertyValues))
		for _, snapshot := range syncMsg.PostPropertyValues {
			if snapshot != nil {
				propertyValuesByPost[snapshot.PostId] = snapshot
			}
		}
	}

	for _, post := range syncMsg.Posts {
		if syncMsg.ChannelId != post.ChannelId {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "ChannelId mismatch",
				mlog.String("remote", rc.Name),
				mlog.String("sm_channel_id", syncMsg.ChannelId),
				mlog.String("sm_post_channel_id", post.ChannelId),
				mlog.String("post_id", post.Id),
			)
			syncResp.PostErrors = append(syncResp.PostErrors, post.Id)
			continue
		}

		if (targetChannel.Type != model.ChannelTypeDirect && targetChannel.Type != model.ChannelTypeGroup) && team == nil {
			var err2 error
			team, err2 = scs.server.GetStore().Channel().GetTeamForChannel(syncMsg.ChannelId)
			if err2 != nil {
				scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error getting Team for Channel",
					mlog.String("channel_id", post.ChannelId),
					mlog.String("post_id", post.Id),
					mlog.String("remote", rc.Name),
					mlog.Err(err2),
				)
				syncResp.PostErrors = append(syncResp.PostErrors, post.Id)
				continue
			}
		}

		// process perma-links for remote
		if team != nil {
			post.Message = scs.processPermalinkFromRemote(post, team)
		}

		// add/update post
		rpost, err := scs.upsertSyncPost(post, targetChannel, rc, syncMsg.MentionTransforms)
		if err != nil {
			syncResp.PostErrors = append(syncResp.PostErrors, post.Id)
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error upserting sync post",
				mlog.String("post_id", post.Id),
				mlog.String("channel_id", post.ChannelId),
				mlog.String("remote", rc.Name),
				mlog.Err(err),
			)
		} else {
			if syncResp.PostsLastUpdateAt < rpost.UpdateAt {
				syncResp.PostsLastUpdateAt = rpost.UpdateAt
			}
			if snapshot := propertyValuesByPost[post.Id]; snapshot != nil {
				if err := scs.upsertSyncPostPropertyValues(rctx, rc, rpost, targetChannel, snapshot); err != nil {
					syncResp.PostPropertyValueErrors = append(syncResp.PostPropertyValueErrors, post.Id)
					scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error upserting sync post property values",
						mlog.String("post_id", post.Id),
						mlog.String("channel_id", post.ChannelId),
						mlog.String("remote", rc.Name),
						mlog.Err(err),
					)
				}
			}
		}
	}

	// add/remove reactions
	for _, reaction := range syncMsg.Reactions {
		if _, err := scs.upsertSyncReaction(reaction, targetChannel, rc); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error upserting sync reaction",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", reaction.UserId),
				mlog.String("post_id", reaction.PostId),
				mlog.String("emoji", reaction.EmojiName),
				mlog.Int("delete_at", reaction.DeleteAt),
				mlog.Err(err),
			)
		} else {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Reaction upserted via sync",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", reaction.UserId),
				mlog.String("post_id", reaction.PostId),
				mlog.String("emoji", reaction.EmojiName),
				mlog.Int("delete_at", reaction.DeleteAt),
			)

			if syncResp.ReactionsLastUpdateAt < reaction.UpdateAt {
				syncResp.ReactionsLastUpdateAt = reaction.UpdateAt
			}
		}
	}

	// add/remove acknowledgements
	for _, acknowledgement := range syncMsg.Acknowledgements {
		if _, err := scs.upsertSyncAcknowledgement(acknowledgement, targetChannel, rc); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error upserting sync acknowledgement",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", acknowledgement.UserId),
				mlog.String("post_id", acknowledgement.PostId),
				mlog.Int("acknowledged_at", acknowledgement.AcknowledgedAt),
				mlog.Err(err),
			)
			syncResp.AcknowledgementErrors = append(syncResp.AcknowledgementErrors, acknowledgement.PostId)
		} else {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Acknowledgement upserted via sync",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", acknowledgement.UserId),
				mlog.String("post_id", acknowledgement.PostId),
				mlog.Int("acknowledged_at", acknowledgement.AcknowledgedAt),
			)

			if syncResp.AcknowledgementsLastUpdateAt < acknowledgement.AcknowledgedAt {
				syncResp.AcknowledgementsLastUpdateAt = acknowledgement.AcknowledgedAt
			}
		}
	}

	for _, status := range syncMsg.Statuses {
		if err := scs.upsertSyncUserStatus(rctx, status, rc); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error upserting sync user status",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", status.UserId),
				mlog.Err(err))
			syncResp.StatusErrors = append(syncResp.StatusErrors, status.UserId)
		}
	}

	// Process membership changes after users have been synced
	if len(syncMsg.MembershipChanges) > 0 {
		if err := scs.onReceiveMembershipChanges(syncMsg, rc); err != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error processing membership changes",
				mlog.String("remote", rc.Name),
				mlog.String("channel_id", syncMsg.ChannelId),
				mlog.Int("change_count", len(syncMsg.MembershipChanges)),
				mlog.Err(err),
			)
			syncResp.MembershipErrors = append(syncResp.MembershipErrors, err.Error())
			// Don't fail the entire sync if membership changes fail
		}
	}

	return syncResp, nil
}

// processSyncMessageForRemote wraps ProcessSyncMessage for the remote cluster transport layer.
func (scs *Service) processSyncMessageForRemote(rctx request.CTX, syncMsg *model.SyncMsg, rc *model.RemoteCluster, response *remotecluster.Response) error {
	syncResp, err := scs.ProcessSyncMessage(rctx, syncMsg, rc)
	if err != nil {
		return err
	}
	return response.SetPayload(syncResp)
}

func (scs *Service) upsertSyncUser(rctx request.CTX, user *model.User, channel *model.Channel, rc *model.RemoteCluster, canPromote bool) (*model.User, error) {
	var err error

	// Check if user already exists
	euser, err := scs.server.GetStore().User().Get(rctx, user.Id)
	if err != nil {
		if _, ok := err.(errNotFound); !ok {
			return nil, fmt.Errorf("error checking sync user: %w", err)
		}
	}

	var userSaved *model.User
	if euser == nil {
		// new user.  Make sure the remoteID is correct and insert the record
		// Preserve original remote ID before overwriting RemoteId
		originalRemoteId := user.GetRemoteID()
		prepareRemoteEmailForSync(user)
		user.RemoteId = new(rc.RemoteId)
		if user.Props == nil || user.Props[model.UserPropsKeyOriginalRemoteId] == "" {
			originalRemoteId = cmp.Or(originalRemoteId, rc.RemoteId) // If no original RemoteId, use current sync sender
			user.SetProp(model.UserPropsKeyOriginalRemoteId, originalRemoteId)
		}
		if userSaved, err = scs.insertSyncUser(rctx, user, channel, rc); err != nil {
			return nil, err
		}
	} else {
		// existing user. Make sure user belongs to the remote that issued the update
		if euser.GetRemoteID() != rc.RemoteId {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "RemoteID mismatch sync'ing user",
				mlog.String("remote", rc.Name),
				mlog.String("user_id", user.Id),
				mlog.String("existing_user_remote_id", euser.GetRemoteID()),
				mlog.String("update_user_remote_id", user.GetRemoteID()),
			)
			return nil, fmt.Errorf("error updating user: %w", ErrRemoteIDMismatch)
		}
		user.SetProp(model.UserPropsKeyRemoteUsername, user.Username)
		remoteEmail, hasRemoteEmail := prepareRemoteEmailForSync(user)

		patch := &model.UserPatch{
			Username:  &user.Username,
			Nickname:  &user.Nickname,
			FirstName: &user.FirstName,
			LastName:  &user.LastName,
			Props:     user.Props,
			Position:  &user.Position,
			Locale:    &user.Locale,
			Timezone:  user.Timezone,
		}
		// Never use a forwarded user's synthetic Email as the original email.
		if user.GetRemoteID() == "" || hasRemoteEmail {
			patch.Email = &remoteEmail
		}

		isGuest := user.IsGuest()
		if userSaved, err = scs.updateSyncUser(rctx, patch, euser, channel, rc); err != nil {
			return nil, err
		}
		if userSaved, err = scs.updateSyncUserGuestRole(rctx, userSaved, isGuest, canPromote); err != nil {
			return nil, err
		}
	}

	// Add user to team and channel. We do this here regardless of whether the user was
	// just created or patched since there are three steps to adding a user
	// (insert rec, add to team, add to channel) and any one could fail.
	// Instead of undoing what succeeded on any failure we simply do all steps each
	// time. AddUserToChannel & AddUserToTeamByTeamId do not error if user was already
	// added and exit quickly.  Not needed for DMs where teamId is empty.
	if channel != nil && channel.TeamId != "" {
		// add user to team
		if err := scs.app.AddUserToTeamByTeamId(rctx, channel.TeamId, userSaved); err != nil {
			return nil, fmt.Errorf("error adding sync user to Team: %w", err)
		}
		// add user to channel
		if _, err := scs.app.AddUserToChannel(rctx, userSaved, channel, false); err != nil {
			return nil, fmt.Errorf("error adding sync user to ChannelMembers: %w", err)
		}
	}

	return userSaved, nil
}

func (scs *Service) insertSyncUser(rctx request.CTX, user *model.User, _ *model.Channel, rc *model.RemoteCluster) (*model.User, error) {
	var err error
	var userSaved *model.User
	var suffix string

	// ensure the new user is created with system_user or system_guest role and random password.
	user = sanitizeUserForSync(user)
	if user.IsGuest() && user.DeleteAt == 0 && !scs.guestAccountsEnabled() {
		user.DeleteAt = model.GetMillis()
	}

	// RemoteEmail was selected before the incoming RemoteId was rewritten.
	// Preserve it instead of replacing it with a synthetic email.
	user.SetProp(model.UserPropsKeyRemoteUsername, user.Username)

	// Apply a suffix to the username until it is unique. Collisions will be quite
	// rare since we are joining a username that is unique at a remote site with a unique
	// name for that site. However we need to truncate the combined name to 64 chars and
	// that might introduce a collision.
	for i := 1; i <= MaxUpsertRetries; i++ {
		if i > 1 {
			suffix = strconv.FormatInt(int64(i), 10)
		}

		user.Username = mungUsername(user.Username, rc.Name, suffix, model.UserNameMaxLength)
		user.Email = model.NewId()

		if userSaved, err = scs.server.GetStore().User().Save(rctx, user); err != nil {
			field, ok := isConflictError(err)
			if !ok {
				break
			}
			if field == "email" || field == "username" {
				// username or email collision; try again with different suffix
				scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Collision inserting sync user",
					mlog.String("field", field),
					mlog.String("username", user.Username),
					mlog.String("email", user.Email),
					mlog.Int("attempt", i),
					mlog.Err(err),
				)
			}
		} else {
			scs.app.NotifySharedChannelUserUpdate(userSaved)
			return userSaved, nil
		}
	}
	return nil, fmt.Errorf("error inserting sync user %s: %w", user.Id, err)
}

func (scs *Service) updateSyncUser(rctx request.CTX, patch *model.UserPatch, user *model.User, _ *model.Channel, rc *model.RemoteCluster) (*model.User, error) {
	var err error
	var update *model.UserUpdate
	var suffix string

	// preserve existing real username/email since Patch will over-write them;
	// the real username/email in props can be updated if they don't contain colons,
	// meaning the update is coming from the user's origin server (not munged).
	realUsername, _ := user.GetProp(model.UserPropsKeyRemoteUsername)
	realEmail, _ := user.GetProp(model.UserPropsKeyRemoteEmail)

	if patch.Username != nil && !strings.Contains(*patch.Username, ":") {
		realUsername = *patch.Username
	}
	if patch.Email != nil && !strings.Contains(*patch.Email, ":") {
		realEmail = *patch.Email
	}

	user.Patch(patch)
	user = sanitizeUserForSync(user)
	user.SetProp(model.UserPropsKeyRemoteUsername, realUsername)
	user.SetProp(model.UserPropsKeyRemoteEmail, realEmail)

	// Apply a suffix to the username until it is unique.
	for i := 1; i <= MaxUpsertRetries; i++ {
		if i > 1 {
			suffix = strconv.FormatInt(int64(i), 10)
		}
		user.Username = mungUsername(user.Username, rc.Name, suffix, model.UserNameMaxLength)
		user.Email = model.NewId()

		if update, err = scs.server.GetStore().User().Update(rctx, user, false); err != nil {
			field, ok := isConflictError(err)
			if !ok {
				break
			}
			if field == "email" || field == "username" {
				// username or email collision; try again with different suffix
				scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Collision updating sync user",
					mlog.String("field", field),
					mlog.String("username", user.Username),
					mlog.String("email", user.Email),
					mlog.Int("attempt", i),
					mlog.Err(err),
				)
			}
		} else {
			scs.platform.InvalidateCacheForUser(update.New.Id)
			scs.app.NotifySharedChannelUserUpdate(update.New)
			return update.New, nil
		}
	}
	return nil, fmt.Errorf("error updating sync user %s: %w", user.Id, err)
}

// User().Update does not change roles, so guest status is synced here.
func (scs *Service) updateSyncUserGuestRole(rctx request.CTX, user *model.User, isGuest, canPromote bool) (*model.User, error) {
	if user.IsBot {
		return user, nil
	}

	if user.IsGuest() != isGuest && (isGuest || canPromote) {
		var appErr *model.AppError
		if isGuest {
			appErr = scs.app.DemoteUserToGuest(rctx, user)
		} else {
			appErr = scs.app.PromoteGuestToUser(rctx, user, "")
		}
		if appErr != nil {
			return nil, fmt.Errorf("error updating guest role for sync user %s: %w", user.Id, appErr)
		}

		updated, err := scs.server.GetStore().User().Get(rctx, user.Id)
		if err != nil {
			return nil, fmt.Errorf("error fetching sync user %s after guest role update: %w", user.Id, err)
		}
		user = updated
	}

	// Outside the role-change branch so a retry finishes a deactivation that failed after the demote.
	if user.IsGuest() && user.DeleteAt == 0 && !scs.guestAccountsEnabled() {
		deactivated, appErr := scs.app.UpdateActive(rctx, user, false)
		if appErr != nil {
			return nil, fmt.Errorf("error deactivating sync guest %s: %w", user.Id, appErr)
		}
		user = deactivated
	}
	return user, nil
}

func (scs *Service) guestAccountsEnabled() bool {
	return *scs.server.Config().GuestAccountsSettings.Enable
}

// dropMetadataPropertyValues clears the property values a remote put in a post's metadata.
func (scs *Service) dropMetadataPropertyValues(post *model.Post, rc *model.RemoteCluster) {
	if post.Metadata == nil {
		return
	}
	values := post.Metadata.GetPropertyValues()
	if len(values) > 0 && !scs.postPropertySyncEnabled() {
		scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Dropping property values from sync post",
			mlog.String("post_id", post.Id),
			mlog.String("remote_id", rc.RemoteId),
			mlog.Int("value_count", len(values)),
		)
	}
	post.Metadata.PropertyValues = nil
}

func (scs *Service) upsertSyncPost(post *model.Post, targetChannel *model.Channel, rc *model.RemoteCluster, mentionTransforms map[string]string) (*model.Post, error) {
	var appErr *model.AppError

	post.RemoteId = new(rc.RemoteId)
	rctx := request.EmptyContext(scs.server.Log())
	rpost, err := scs.server.GetStore().Post().GetSingle(rctx, post.Id, true)
	if err != nil {
		if _, ok := err.(errNotFound); !ok {
			return nil, fmt.Errorf("error checking sync post: %w", err)
		}
	}

	// ensure the post is in the target channel. This ensures the post can only be associated with a channel
	// that is shared with the remote.
	if post.ChannelId != targetChannel.Id || (rpost != nil && rpost.ChannelId != targetChannel.Id) {
		return nil, fmt.Errorf("post sync failed: %w", ErrChannelIDMismatch)
	}

	// Rewrite once, before the edit check: the stored message was rewritten on create, and rewriting is not idempotent.
	if rpost == nil || post.DeleteAt == 0 {
		scs.transformMentionsOnReceive(rctx, post, targetChannel, rc, mentionTransforms)
	}

	if rpost == nil {
		// post doesn't exist; check that user belongs to remote and create post.
		// user is not checked for edit/delete because admins can perform those actions
		user, err := scs.server.GetStore().User().Get(rctx, post.UserId)
		if err != nil {
			return nil, fmt.Errorf("error fetching user for post sync: %w", err)
		}
		if user.GetRemoteID() != rc.RemoteId {
			return nil, fmt.Errorf("post sync failed: %w", ErrRemoteIDMismatch)
		}

		// Property values in the post's metadata are never applied: they carry the remote's field
		// and option IDs. With SharedChannelsPostPropertySync on, values arrive as a separate
		// snapshot matched by name, applied after the post is saved. Otherwise they don't sync.
		scs.dropMetadataPropertyValues(post, rc)

		// The post is federated (RemoteId set) and its author is verified above
		// to belong to the remote, which already enforced mm_blocks_actions
		// authority. Preserve the prop through the create-time strip, mirroring
		// how SanitizeProps preserves integration/notification props for
		// federated posts.
		rpost, _, appErr = scs.app.CreatePost(rctx, post, targetChannel, model.CreatePostFlags{
			TriggerWebhooks:      true,
			SetOnline:            true,
			AllowMmBlocksActions: post.GetProp(model.PostPropsMmBlocksActions) != nil,
		})
		if appErr == nil {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Created sync post",
				mlog.String("post_id", post.Id),
				mlog.String("channel_id", post.ChannelId),
			)
		}
	} else if post.DeleteAt > 0 {
		// make sure the post being deleted is owned by the remote
		if rpost.GetRemoteID() != rc.RemoteId {
			return nil, fmt.Errorf("post sync failed: %w", ErrRemoteIDMismatch)
		}
		// delete post
		rpost, appErr = scs.app.DeletePost(rctx, post.Id, post.UserId)
		if appErr == nil {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Deleted sync post",
				mlog.String("post_id", post.Id),
				mlog.String("channel_id", post.ChannelId),
			)
		}
	} else {
		contentChanged := post.EditAt > rpost.EditAt || post.Message != rpost.Message || post.UpdateAt > rpost.UpdateAt
		if !contentChanged && post.Metadata == nil {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Update to sync post ignored",
				mlog.String("post_id", post.Id),
				mlog.String("channel_id", post.ChannelId),
			)
			return rpost, nil
		}

		// make sure the post being edited is owned by the remote
		if rpost.GetRemoteID() != rc.RemoteId {
			return nil, fmt.Errorf("post sync failed: %w", ErrRemoteIDMismatch)
		}

		var priority *model.PostPriority
		var acknowledgements []*model.PostAcknowledgement
		if post.Metadata != nil {
			priority = post.Metadata.Priority
			acknowledgements = post.Metadata.Acknowledgements
		}

		// The sender re-sends each post on every sync, so only a content change
		// updates the post; an update bumps UpdateAt and echoes the post back.
		if contentChanged {
			// As on create, the post's own metadata never carries values to apply: UpdatePost takes
			// the incoming metadata as is, so the remote's values would otherwise go out in
			// `post_edited` without being saved.
			scs.dropMetadataPropertyValues(post, rc)
			// The post is federated and remote-owned (verified above); the origin
			// cluster already enforced both mm_blocks_actions and integration-prop
			// authority, so allow the synced values through the UpdatePost freeze —
			// button edits made upstream propagate, and the remote's display-identity
			// values are honored instead of restoring stale local ones from the prior post.
			rpost, _, appErr = scs.app.UpdatePost(rctx, post, &model.UpdatePostOptions{
				AllowMmBlocksActionsUpdate: true,
				AllowIdentityPropsUpdate:   true,
			})
			if appErr != nil {
				return nil, errors.New(appErr.Error())
			}
		}

		if priority != nil {
			rpost = scs.syncRemotePriorityMetadata(rctx, post, priority, rpost)
		}

		if acknowledgements != nil {
			rpost = scs.syncRemoteAcknowledgementsMetadata(rctx, post, acknowledgements, rpost)
		}
	}

	var rerr error
	if appErr != nil {
		rerr = errors.New(appErr.Error())
	}
	return rpost, rerr
}

// syncRemotePriorityMetadata handles syncing priority metadata from a remote post.
// It completely replaces existing priority settings with the ones from the remote post,
// regardless of update type.
func (scs *Service) syncRemotePriorityMetadata(rctx request.CTX, post *model.Post, priority *model.PostPriority, rpost *model.Post) *model.Post {
	// First, create a new priority object with proper post and channel IDs
	newPriority := &model.PostPriority{
		PostId:    post.Id,
		ChannelId: post.ChannelId,
	}

	// Copy the priority values from the remote post
	if priority.Priority != nil {
		newPriority.Priority = priority.Priority
	}

	if priority.RequestedAck != nil {
		newPriority.RequestedAck = priority.RequestedAck
	}

	if priority.PersistentNotifications != nil {
		newPriority.PersistentNotifications = priority.PersistentNotifications
	}

	// Save the new priority - this will replace any existing priority for the post
	savedPriority, priorityErr := scs.server.GetStore().PostPriority().Save(newPriority)
	if priorityErr != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "Error saving post priority from remote",
			mlog.String("post_id", post.Id),
			mlog.String("channel_id", post.ChannelId),
			mlog.Err(priorityErr),
		)
	} else {
		// If the priority is successfully saved, ensure it's in the returned post
		if rpost.Metadata == nil {
			rpost.Metadata = &model.PostMetadata{}
		}
		// Use the saved priority from the database operation
		rpost.Metadata.Priority = savedPriority
	}

	return rpost
}

// syncRemoteAcknowledgementsMetadata handles syncing acknowledgements metadata from a remote post.
// It replaces all existing acknowledgements with the ones from the remote post.
func (scs *Service) syncRemoteAcknowledgementsMetadata(rctx request.CTX, post *model.Post, acknowledgements []*model.PostAcknowledgement, rpost *model.Post) *model.Post {
	existingAcks, appErrGet := scs.app.GetAcknowledgementsForPost(post.Id)
	if appErrGet != nil {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error getting existing acknowledgements for remote sync",
			mlog.String("post_id", post.Id),
			mlog.Err(appErrGet),
		)
	} else if sameAcknowledgedUsers(existingAcks, acknowledgements) {
		// The replace below writes new rows with a new AcknowledgedAt and no RemoteId,
		// which the next sync sends back as local changes. Skip it when nothing changed.
		if rpost.Metadata == nil {
			rpost.Metadata = &model.PostMetadata{}
		}
		rpost.Metadata.Acknowledgements = existingAcks
		return rpost
	} else if len(existingAcks) > 0 {
		// Use batch delete for better performance
		if nErr := scs.server.GetStore().PostAcknowledgement().BatchDelete(existingAcks); nErr != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error batch deleting acknowledgements for remote sync",
				mlog.String("post_id", post.Id),
				mlog.Int("count", len(existingAcks)),
				mlog.Err(nErr),
			)
		}
	}

	// Extract all user IDs from acknowledgements for batch processing
	userIDs := make([]string, 0, len(acknowledgements))
	for _, ack := range acknowledgements {
		userIDs = append(userIDs, ack.UserId)
	}

	// Use batch operation to save all acknowledgements at once
	var savedAcks []*model.PostAcknowledgement

	if len(userIDs) > 0 {
		var appErrAck *model.AppError
		savedAcks, appErrAck = scs.app.SaveAcknowledgementsForPost(rctx, post.Id, userIDs)
		if appErrAck != nil {
			scs.server.Log().LogM(mlog.MlvlSharedChannelServiceWarn, "Error syncing remote post acknowledgements",
				mlog.String("post_id", post.Id),
				mlog.Int("count", len(userIDs)),
				mlog.Err(appErrAck),
			)
			// Fall back to original acknowledgements if batch save fails
			savedAcks = acknowledgements
		}
	}

	// Update acknowledgements in the returned post
	if rpost.Metadata == nil {
		rpost.Metadata = &model.PostMetadata{}
	}
	rpost.Metadata.Acknowledgements = savedAcks

	return rpost
}

// sameAcknowledgedUsers reports whether the received active acknowledgements
// belong to the same set of users as the existing ones.
func sameAcknowledgedUsers(existing, received []*model.PostAcknowledgement) bool {
	receivedUsers := make(map[string]struct{}, len(received))
	for _, ack := range received {
		if ack.AcknowledgedAt != 0 {
			receivedUsers[ack.UserId] = struct{}{}
		}
	}
	if len(receivedUsers) != len(existing) {
		return false
	}
	for _, ack := range existing {
		if _, ok := receivedUsers[ack.UserId]; !ok {
			return false
		}
	}
	return true
}

func (scs *Service) upsertSyncReaction(reaction *model.Reaction, targetChannel *model.Channel, rc *model.RemoteCluster) (*model.Reaction, error) {
	savedReaction := reaction
	var appErr *model.AppError

	// check that the reaction's post is in the target channel. This ensures the reaction can only be associated with a post
	// that is in a channel shared with the remote.
	rctx := request.EmptyContext(scs.server.Log())
	post, err := scs.server.GetStore().Post().GetSingle(rctx, reaction.PostId, true)
	if err != nil {
		return nil, fmt.Errorf("error fetching post for reaction sync: %w", err)
	}
	if post.ChannelId != targetChannel.Id {
		return nil, fmt.Errorf("reaction sync failed: %w", ErrChannelIDMismatch)
	}

	// GetSingle only matches rows owned by this remote, including soft-deleted ones, so a remote
	// can never delete a reaction it does not own.
	existingReaction, err := scs.server.GetStore().Reaction().GetSingle(reaction.UserId, reaction.PostId, rc.RemoteId, reaction.EmojiName)
	if err != nil && !isNotFoundError(err) {
		return nil, fmt.Errorf("error fetching reaction for sync: %w", err)
	}
	isActive := existingReaction != nil && existingReaction.DeleteAt == 0

	// The sender sends each reaction's current state and may re-send it.
	// Keeping the remote's ID on deleted rows stops the removal echoing back.
	reaction.RemoteId = new(rc.RemoteId)

	if reaction.DeleteAt == 0 {
		if isActive {
			return existingReaction, nil
		}
		user, err := scs.server.GetStore().User().Get(rctx, reaction.UserId)
		if err != nil {
			return nil, fmt.Errorf("error fetching user for reaction sync: %w", err)
		}
		if user.GetRemoteID() != rc.RemoteId {
			return nil, fmt.Errorf("reaction sync failed: %w", ErrRemoteIDMismatch)
		}
		savedReaction, appErr = scs.app.SaveReactionForPost(request.EmptyContext(scs.server.Log()), reaction)
	} else {
		if !isActive {
			return reaction, nil
		}
		appErr = scs.app.DeleteReactionForPost(request.EmptyContext(scs.server.Log()), reaction)
	}

	var retErr error
	if appErr != nil {
		retErr = errors.New(appErr.Error())
	}
	return savedReaction, retErr
}

func (scs *Service) upsertSyncAcknowledgement(acknowledgement *model.PostAcknowledgement, targetChannel *model.Channel, rc *model.RemoteCluster) (*model.PostAcknowledgement, error) {
	savedAcknowledgement := acknowledgement
	var appErr *model.AppError

	// check that the acknowledgement's post is in the target channel. This ensures the acknowledgement can only be associated with a post
	// that is in a channel shared with the remote.
	rctx := request.EmptyContext(scs.server.Log())
	post, err := scs.server.GetStore().Post().GetSingle(rctx, acknowledgement.PostId, true)
	if err != nil {
		return nil, fmt.Errorf("error fetching post for acknowledgement sync: %w", err)
	}
	if post.ChannelId != targetChannel.Id {
		return nil, fmt.Errorf("acknowledgement sync failed: %w", ErrChannelIDMismatch)
	}

	// GetSingle also returns withdrawn rows, which have AcknowledgedAt == 0.
	existingAcknowledgement, err := scs.server.GetStore().PostAcknowledgement().GetSingle(acknowledgement.UserId, acknowledgement.PostId, rc.RemoteId)
	if err != nil && !isNotFoundError(err) {
		return nil, fmt.Errorf("error fetching acknowledgement for sync: %w", err)
	}
	isActive := existingAcknowledgement != nil && existingAcknowledgement.AcknowledgedAt != 0

	// The sender sends each acknowledgement's current state and may re-send it.
	if acknowledgement.AcknowledgedAt != 0 {
		if isActive {
			return existingAcknowledgement, nil
		}
		if existingAcknowledgement == nil {
			activeAcknowledgement, err := scs.activeAcknowledgementFromOtherOrigin(acknowledgement.UserId, acknowledgement.PostId)
			if err != nil {
				return nil, err
			}
			if activeAcknowledgement != nil {
				return activeAcknowledgement, nil
			}
		}
		// check that user belongs to remote before creating or re-activating the acknowledgement;
		// this is not done for delete since deletion can be done by admins on the remote
		user, err := scs.server.GetStore().User().Get(rctx, acknowledgement.UserId)
		if err != nil {
			return nil, fmt.Errorf("error fetching user for acknowledgement sync: %w", err)
		}
		if user.GetRemoteID() != rc.RemoteId {
			return nil, fmt.Errorf("acknowledgement sync failed: %w", ErrRemoteIDMismatch)
		}
		acknowledgement.RemoteId = new(rc.RemoteId)
		acknowledgement.ChannelId = targetChannel.Id
		savedAcknowledgement, appErr = scs.app.SaveAcknowledgementForPostWithModel(request.EmptyContext(scs.server.Log()), acknowledgement)
	} else {
		if !isActive {
			return acknowledgement, nil
		}
		// make sure the acknowledgement being deleted is owned by the remote
		if existingAcknowledgement.GetRemoteID() != rc.RemoteId {
			return nil, fmt.Errorf("acknowledgement sync failed: %w", ErrRemoteIDMismatch)
		}
		appErr = scs.app.DeleteAcknowledgementForPostWithModel(request.EmptyContext(scs.server.Log()), acknowledgement)
	}

	var retErr error
	if appErr != nil {
		retErr = errors.New(appErr.Error())
	}
	return savedAcknowledgement, retErr
}

// activeAcknowledgementFromOtherOrigin returns the user's active acknowledgement of the post when
// it comes from a different origin (local or another remote), or nil when there is none.
// PostAcknowledgements holds one row per (PostId, UserId) and its upsert keeps the existing RemoteId,
// so saving over such a row would never make it match the sending remote: every sync would save it
// again and bump Posts.UpdateAt, which starts another sync.
func (scs *Service) activeAcknowledgementFromOtherOrigin(userID, postID string) (*model.PostAcknowledgement, error) {
	acknowledgements, appErr := scs.app.GetAcknowledgementsForPost(postID)
	if appErr != nil {
		return nil, fmt.Errorf("error fetching acknowledgements for sync: %w", appErr)
	}
	for _, ack := range acknowledgements {
		if ack.UserId == userID && ack.AcknowledgedAt != 0 {
			return ack, nil
		}
	}
	return nil, nil
}

func (scs *Service) upsertSyncUserStatus(rctx request.CTX, status *model.Status, rc *model.RemoteCluster) error {
	user, err := scs.server.GetStore().User().Get(rctx, status.UserId)
	if err != nil {
		return fmt.Errorf("error getting user when syncing status: %w", err)
	}

	if user.GetRemoteID() != rc.RemoteId {
		scs.server.Log().LogM(mlog.MlvlSharedChannelServiceError, "RemoteID mismatch sync'ing user status",
			mlog.String("remote", rc.Name),
			mlog.String("user_id", status.UserId),
			mlog.String("user_remote_id", user.GetRemoteID()),
		)
		return fmt.Errorf("error updating user status: %w", ErrRemoteIDMismatch)
	}

	scs.app.SaveAndBroadcastStatus(status)

	return nil
}

// transformMentionsOnReceive transforms mentions in received posts using explicit mentionTransforms.
func (scs *Service) transformMentionsOnReceive(rctx request.CTX, post *model.Post, targetChannel *model.Channel, rc *model.RemoteCluster, mentionTransforms map[string]string) {
	if post.Message == "" || len(mentionTransforms) == 0 {
		return
	}

	// Process mentions directly using mentionTransforms - no need to re-parse with regex
	for mention, userID := range mentionTransforms {
		oldMention := "@" + mention
		var newMention string

		// Get the user to determine transformation type
		if user, err := scs.server.GetStore().User().Get(rctx, userID); err == nil && user != nil {
			// User exists in receiver's database
			if strings.Contains(mention, ":") {
				// Colon mention (e.g., "@admin:remote1") - always use the user's actual username
				newMention = "@" + user.Username
			} else {
				// Simple mention (e.g., "@admin")
				if user.GetRemoteID() == "" {
					// This is a local user, keep as-is
					newMention = "@" + mention
				} else {
					// This is a remote user that was synced, use their synced username
					newMention = "@" + user.Username
				}
			}
		} else {
			// User doesn't exist in receiver's database
			if strings.Contains(mention, ":") {
				// Colon mention for unknown user - keep as-is
				newMention = oldMention
			} else {
				// Simple mention for unknown user - add cluster suffix to indicate it's from remote
				newMention = "@" + mention + ":" + rc.Name
			}
		}
		post.Message = strings.ReplaceAll(post.Message, oldMention, newMention)
	}
}
