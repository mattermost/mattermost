// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/pkg/errors"
)

const (
	broadcastAddMentions        = "add_mentions"
	broadcastAddFollowers       = "add_followers"
	broadcastPostedAck          = "posted_ack"
	broadcastPermalink          = "permalink"
	broadcastChannelMentions    = "channel_mentions"
	broadcastBurnOnRead         = "burn_on_read"
	broadcastBurnOnReadReaction = "burn_on_read_reaction"
	broadcastAbacFiles          = "abac_files"
	broadcastAbacBookmarks      = "abac_bookmarks"
	broadcastOnlyChannelAdmins  = "only_channel_admins"
	broadcastChannelReadAccess  = "channel_read_access"

	broadcastChannelReadAccessRedact = "channel_read_access_redact"
	broadcastDMGMReadAccess          = "dm_gm_read_access"
	broadcastOnlySession             = "only_session"
)

func (s *Server) makeBroadcastHooks() map[string]platform.BroadcastHook {
	return map[string]platform.BroadcastHook{
		broadcastAddMentions:        &addMentionsBroadcastHook{},
		broadcastAddFollowers:       &addFollowersBroadcastHook{},
		broadcastPostedAck:          &postedAckBroadcastHook{},
		broadcastPermalink:          &permalinkBroadcastHook{},
		broadcastChannelMentions:    &channelMentionsBroadcastHook{},
		broadcastBurnOnRead:         &burnOnReadBroadcastHook{},
		broadcastBurnOnReadReaction: &burnOnReadReactionBroadcastHook{},
		broadcastAbacFiles:          &abacFilesBroadcastHook{},
		broadcastAbacBookmarks:      &abacBookmarksBroadcastHook{},
		broadcastOnlyChannelAdmins:  &onlyChannelAdminsBroadcastHook{},
		broadcastChannelReadAccess:  &channelReadAccessBroadcastHook{},

		broadcastChannelReadAccessRedact: &channelReadAccessRedactBroadcastHook{},
		broadcastDMGMReadAccess:          &dmGmReadAccessBroadcastHook{},
		broadcastOnlySession:             &onlySessionBroadcastHook{},
	}
}

type addMentionsBroadcastHook struct{}

func (h *addMentionsBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	mentions, err := getTypedArg[model.StringArray](args, "mentions")
	if err != nil {
		return errors.Wrap(err, "Invalid mentions value passed to addMentionsBroadcastHook")
	}

	if len(mentions) > 0 && slices.Contains(mentions, webConn.UserId) {
		// Note that the client expects this field to be stringified
		msg.Add("mentions", model.ArrayToJSON([]string{webConn.UserId}))
	}

	return nil
}

func useAddMentionsHook(message *model.WebSocketEvent, mentionedUsers model.StringArray) {
	message.GetBroadcast().AddHook(broadcastAddMentions, map[string]any{
		"mentions": mentionedUsers,
	})
}

type addFollowersBroadcastHook struct{}

func (h *addFollowersBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	followers, err := getTypedArg[model.StringArray](args, "followers")
	if err != nil {
		return errors.Wrap(err, "Invalid followers value passed to addFollowersBroadcastHook")
	}

	if len(followers) > 0 && slices.Contains(followers, webConn.UserId) {
		// Note that the client expects this field to be stringified
		msg.Add("followers", model.ArrayToJSON([]string{webConn.UserId}))
	}

	return nil
}

func useAddFollowersHook(message *model.WebSocketEvent, followers model.StringArray) {
	message.GetBroadcast().AddHook(broadcastAddFollowers, map[string]any{
		"followers": followers,
	})
}

type postedAckBroadcastHook struct{}

func usePostedAckHook(message *model.WebSocketEvent, postedUserId string, channelType model.ChannelType, usersToNotify []string) {
	message.GetBroadcast().AddHook(broadcastPostedAck, map[string]any{
		"posted_user_id": postedUserId,
		"channel_type":   channelType,
		"users":          usersToNotify,
	})
}

func (h *postedAckBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	// Don't ACK unless we say to explicitly
	if !(webConn.PostedAck && webConn.Active.Load()) {
		return nil
	}

	postedUserId, err := getTypedArg[string](args, "posted_user_id")
	if err != nil {
		return errors.Wrap(err, "Invalid posted_user_id value passed to postedAckBroadcastHook")
	}

	// Don't ACK your own posts
	if postedUserId == webConn.UserId {
		return nil
	}

	// Add if we have mentions or followers
	// This works since we currently do have an order for broadcast hooks, but this probably should be reworked going forward
	if msg.Get("followers") != nil || msg.Get("mentions") != nil {
		msg.Add("should_ack", true)
		incrementWebsocketCounter(webConn)
		return nil
	}

	channelType, err := getTypedArg[model.ChannelType](args, "channel_type")
	if err != nil {
		return errors.Wrap(err, "Invalid channel_type value passed to postedAckBroadcastHook")
	}

	// Always ACK direct channels
	if channelType == model.ChannelTypeDirect {
		msg.Add("should_ack", true)
		incrementWebsocketCounter(webConn)
		return nil
	}

	users, err := getTypedArg[model.StringArray](args, "users")
	if err != nil {
		return errors.Wrap(err, "Invalid users value passed to postedAckBroadcastHook")
	}

	if len(users) > 0 && slices.Contains(users, webConn.UserId) {
		msg.Add("should_ack", true)
		incrementWebsocketCounter(webConn)
	}

	return nil
}

func usePermalinkHook(message *model.WebSocketEvent, previewChannel *model.Channel, permalinkPreviewedPost *model.PreviewPost, previewProp string) {
	message.GetBroadcast().AddHook(broadcastPermalink, map[string]any{
		"preview_channel":          previewChannel,
		"permalink_previewed_post": permalinkPreviewedPost,
		"preview_prop":             previewProp,
	})
}

func useBurnOnReadHook(message *model.WebSocketEvent, authorID string, revealedPostJSON, postJSON string) {
	message.GetBroadcast().AddHook(broadcastBurnOnRead, map[string]any{
		"author_id":          authorID,
		"post_json":          postJSON,
		"revealed_post_json": revealedPostJSON,
	})
}

type permalinkBroadcastHook struct{}

// Process adds the post metadata from usePermalinkHook to the websocket event
// if the user has access to the containing channel.
// This hook reads from the current post in the message
// (which may have been modified by other hooks)
// and adds permalink metadata to it.
func (h *permalinkBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	previewChannel, err := getTypedArg[*model.Channel](args, "preview_channel")
	if err != nil {
		return errors.Wrap(err, "Invalid preview_channel value passed to permalinkBroadcastHook")
	}

	rctx, hasSession := webConnSessionContext(webConn)
	if !hasSession {
		// The sanitized post is already attached to the ws event.
		return nil
	}
	ok, isMember := webConn.Suite.HasPermissionToReadChannel(rctx, webConn.UserId, previewChannel)
	if !ok {
		// Do nothing.
		// In this case, the sanitized post is already attached to the ws event.
		return nil
	}

	permalinkPreviewedPost, err := getTypedArg[*model.PreviewPost](args, "permalink_previewed_post")
	if err != nil {
		return errors.Wrap(err, "Invalid permalink_previewed_post value passed to permalinkBroadcastHook")
	}

	previewProp, err := getTypedArg[string](args, "preview_prop")
	if err != nil {
		return errors.Wrap(err, "Invalid preview_prop value passed to permalinkBroadcastHook")
	}

	// Strip files from the referenced post for recipients denied download access.
	stripFiles := false
	if previewedPost := permalinkPreviewedPost.Post; previewedPost != nil &&
		(len(previewedPost.FileIds) > 0 || (previewedPost.Metadata != nil && len(previewedPost.Metadata.Files) > 0)) {
		stripFiles = !webConn.Suite.HasPermissionToChannelAction(rctx, webConn.UserId, rctx.Session().Roles, previewedPost.ChannelId, model.AccessControlPolicyActionDownloadFileAttachment)
	}

	// The previewed post is broadcast verbatim, so its channel mentions have to be filtered
	// for this recipient as well.
	var embedMentions, filteredEmbedMentions map[string]any
	if permalinkPreviewedPost.Post != nil {
		embedMentions, _ = permalinkPreviewedPost.Post.GetProp(model.PostPropsChannelMentions).(map[string]any)
	}
	if embedMentions != nil {
		filteredEmbedMentions = filterChannelMentionsForWebConn(rctx, msg.Cache(), webConn, embedMentions)
	}

	rewriteKey := permalinkPostRewriteKey{
		previewProp: previewProp,
		stripFiles:  stripFiles,
		mentions:    channelMentionNamesKey(filteredEmbedMentions),
	}
	err = rewritePostInMessage(msg, rewriteKey, func(post *model.Post) {
		embedData := permalinkEmbedForRecipient(permalinkPreviewedPost, stripFiles, embedMentions != nil, filteredEmbedMentions)
		post.AddProp(model.PostPropsPreviewedPost, previewProp)
		post.Metadata.Embeds = append(post.Metadata.Embeds, &model.PostEmbed{Type: model.PostEmbedPermalink, Data: embedData})
	})
	if err != nil {
		return errors.Wrap(err, "permalinkBroadcastHook failed to rewrite post")
	}

	auditRec := webConn.Suite.MakeAuditRecord(rctx, model.AuditEventWebsocketPost, model.AuditStatusSuccess)
	defer webConn.Suite.LogAuditRec(rctx, auditRec, nil)
	model.AddEventParameterToAuditRec(auditRec, "channel_id", previewChannel.Id)
	model.AddEventParameterToAuditRec(auditRec, "user_id", webConn.UserId)
	model.AddEventParameterToAuditRec(auditRec, "source", "permalinkBroadcastHook")

	if !isMember {
		model.AddEventParameterToAuditRec(auditRec, "non_channel_member_access", true)
	}

	return nil
}

type permalinkPostRewriteKey struct {
	previewProp string
	stripFiles  bool
	mentions    string
}

// permalinkEmbedForRecipient returns the preview to embed for one recipient. It clones
// before changing anything, because the preview is a hook arg shared by every recipient.
func permalinkEmbedForRecipient(preview *model.PreviewPost, stripFiles, filterMentions bool, filteredMentions map[string]any) *model.PreviewPost {
	embedData := preview
	if stripFiles {
		postCopy := preview.Post.Clone()
		if postCopy.Metadata == nil {
			postCopy.Metadata = &model.PostMetadata{}
		}
		actualCount := len(postCopy.Metadata.Files)
		if actualCount == 0 {
			actualCount = len(postCopy.FileIds)
		}
		postCopy.Metadata.RedactedFileCount = actualCount
		postCopy.Metadata.Files = nil
		postCopy.FileIds = model.StringArray{}
		previewCopy := *preview
		previewCopy.Post = postCopy
		embedData = &previewCopy
	}

	if filterMentions {
		postCopy := embedData.Post.Clone()
		if len(filteredMentions) > 0 {
			postCopy.AddProp(model.PostPropsChannelMentions, filteredMentions)
		} else {
			postCopy.DelProp(model.PostPropsChannelMentions)
		}
		previewCopy := *embedData
		previewCopy.Post = postCopy
		embedData = &previewCopy
	}

	return embedData
}

// webConnSessionContext returns a context carrying the connection's session and the
// request-scoped session attributes of its upgrade request, so a channel access rule over
// user.session.* is evaluated against this connection. Evaluated without them, the subject
// has no session attributes: a rule that requires one denies everyone, and a rule that
// tolerates a missing one admits a denied session. Callers fail closed when the connection
// has no session.
func webConnSessionContext(webConn *platform.WebConn) (request.CTX, bool) {
	session := webConn.GetSession()
	if session == nil {
		return nil, false
	}
	rctx := request.EmptyContext(webConn.Platform.Log()).WithSession(session)
	return WithRequestSessionAttributes(rctx, webConn.RequestSessionAttributes), true
}

// filterChannelMentionsForWebConn keeps only the channel mentions whose channel the recipient
// may resolve. Mentions without a usable channel id can't be checked, so they are dropped.
// Channel lookups are shared through cache; the permission check runs for every recipient.
func filterChannelMentionsForWebConn(rctx request.CTX, cache *platform.BroadcastHookCache, webConn *platform.WebConn, channelMentions map[string]any) map[string]any {
	filteredMentions := make(map[string]any, len(channelMentions))

	for channelName, channelInfo := range channelMentions {
		channelInfoMap, ok := channelInfo.(map[string]any)
		if !ok {
			continue
		}

		channelID, ok := channelInfoMap["id"].(string)
		if !ok || channelID == "" {
			continue
		}

		channel := platform.GetOrCompute(cache, mentionedChannelKey{channelID: channelID}, func() *model.Channel {
			channel, err := webConn.Platform.Store.Channel().Get(channelID, true)
			if err != nil {
				return nil
			}
			return channel
		})
		if channel == nil {
			continue
		}

		if webConn.Suite.HasPermissionToResolveChannelMention(rctx, webConn.UserId, channel) {
			filteredMentions[channelName] = channelInfo
		}
	}

	return filteredMentions
}

func useChannelMentionsHook(message *model.WebSocketEvent, channelMentions map[string]any) {
	message.GetBroadcast().AddHook(broadcastChannelMentions, map[string]any{
		"channel_mentions": channelMentions,
	})
}

type channelMentionsBroadcastHook struct{}

// Process filters channel mentions from the post based on the recipient's permissions.
// This hook works with the current post in the message (which may have been modified by other hooks)
// and filters channel mentions so that only channels the recipient can read are included.
func (h *channelMentionsBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	channelMentions, err := getTypedArg[map[string]any](args, "channel_mentions")
	if err != nil {
		return errors.Wrap(err, "Invalid channel_mentions value passed to channelMentionsBroadcastHook")
	}

	// If no channel mentions, nothing to filter
	if len(channelMentions) == 0 {
		return nil
	}

	// Filter channel mentions based on recipient's permissions. Without a session no
	// mention can be checked, so none is resolved.
	filteredMentions := map[string]any{}
	if rctx, hasSession := webConnSessionContext(webConn); hasSession {
		filteredMentions = filterChannelMentionsForWebConn(rctx, msg.Cache(), webConn, channelMentions)
	}

	// The post in the message (which earlier hooks like permalink may have rewritten) carries
	// no channel mentions, so it is rewritten even when the recipient may resolve all of them.
	rewriteKey := channelMentionsPostRewriteKey{mentions: channelMentionNamesKey(filteredMentions)}
	err = rewritePostInMessage(msg, rewriteKey, func(post *model.Post) {
		if len(filteredMentions) > 0 {
			post.AddProp(model.PostPropsChannelMentions, filteredMentions)
		} else {
			post.DelProp(model.PostPropsChannelMentions)
		}
	})
	if err != nil {
		return errors.Wrap(err, "channelMentionsBroadcastHook failed to rewrite post")
	}

	return nil
}

type mentionedChannelKey struct {
	channelID string
}

type channelMentionsPostRewriteKey struct {
	mentions string
}

// channelMentionNamesKey identifies a filtered subset of one broadcast's channel mentions.
// The mentions all come from the same hook arg, so their names are enough.
func channelMentionNamesKey(mentions map[string]any) string {
	return strings.Join(slices.Sorted(maps.Keys(mentions)), "\x00")
}

type burnOnReadBroadcastHook struct{}

func (h *burnOnReadBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	userID := webConn.UserId
	authorID, err := getTypedArg[string](args, "author_id")
	if err != nil {
		return errors.Wrap(err, "Invalid author_id value passed to burnOnReadBroadcastHook")
	}
	if userID == authorID {
		postJSON, tErr := getTypedArg[string](args, "revealed_post_json")
		if tErr != nil {
			return errors.Wrap(tErr, "Invalid revealed_post_json value passed to burnOnReadBroadcastHook")
		}
		msg.Add("post", postJSON)
		return nil
	}

	postJSON, err := getTypedArg[string](args, "post_json")
	if err != nil {
		return errors.Wrap(err, "Invalid post_json value passed to burnOnReadBroadcastHook")
	}

	var post model.Post
	err = json.Unmarshal([]byte(postJSON), &post)
	if err != nil {
		return errors.Wrap(err, "Invalid post value passed to burnOnReadBroadcastHook")
	}
	post.Metadata.Embeds = []*model.PostEmbed{}
	post.Metadata.Emojis = []*model.Emoji{}
	post.Metadata.Reactions = []*model.Reaction{}
	post.Metadata.Files = nil
	post.FileIds = model.StringArray{}
	post.Hashtags = ""
	post.DelProp(model.PostPropsChannelMentions)
	postJSON, err = post.ToJSON()
	if err != nil {
		return errors.Wrap(err, "Invalid post value passed to burnOnReadBroadcastHook")
	}

	msg.Add("post", postJSON)

	return nil
}

type burnOnReadReactionBroadcastHook struct{}

func (h *burnOnReadReactionBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	userID := webConn.UserId
	authorID, err := getTypedArg[string](args, "author_id")
	if err != nil {
		return errors.Wrap(err, "Invalid author_id value passed to burnOnReadReactionBroadcastHook")
	}

	// If user is the author, they can always see reactions
	if userID == authorID {
		return nil
	}

	postID, err := getTypedArg[string](args, "post_id")
	if err != nil {
		return errors.Wrap(err, "Invalid post_id value passed to burnOnReadReactionBroadcastHook")
	}

	// Check if user has a valid read receipt
	rctx := request.EmptyContext(webConn.Platform.Log())
	receipt, err := webConn.Platform.Store.ReadReceipt().Get(rctx, postID, userID)
	if err != nil && !store.IsErrNotFound(err) {
		return errors.Wrap(err, "Failed to get read receipt in burnOnReadReactionBroadcastHook")
	}

	// If no receipt or receipt expired, remove reaction data
	if receipt == nil || receipt.ExpireAt < model.GetMillis() {
		msg.Reject()
		return nil
	}

	// User has valid receipt, allow the reaction event
	return nil
}

func useBurnOnReadReactionHook(message *model.WebSocketEvent, authorID, postID string) {
	message.GetBroadcast().AddHook(broadcastBurnOnReadReaction, map[string]any{
		"author_id": authorID,
		"post_id":   postID,
	})
}

type abacFilesBroadcastHook struct{}

func useAbacFilesHook(message *model.WebSocketEvent, channelID string, fileCount int) {
	message.GetBroadcast().AddHook(broadcastAbacFiles, map[string]any{
		"channel_id": channelID,
		"file_count": fileCount,
	})
}

// Process strips file metadata for recipients denied the download_file_attachment action.
// Once a deny decision is made, all subsequent errors strip defensively (fail closed).
// Errors before the permission check allow pass-through (no decision made yet).
func (h *abacFilesBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	channelID, err := getTypedArg[string](args, "channel_id")
	if err != nil {
		return errors.Wrap(err, "Invalid channel_id value passed to abacFilesBroadcastHook")
	}

	fileCount, err := getTypedArg[int](args, "file_count")
	if err != nil {
		return errors.Wrap(err, "Invalid file_count value passed to abacFilesBroadcastHook")
	}

	// The ABAC evaluator resolves role from rctx.Session(), not Subject.Role.
	// Fail-secure: if the session is nil we cannot evaluate permissions, so strip files.
	if rctx, hasSession := webConnSessionContext(webConn); hasSession {
		if webConn.Suite.HasPermissionToChannelAction(rctx, webConn.UserId, rctx.Session().Roles, channelID, model.AccessControlPolicyActionDownloadFileAttachment) {
			return nil
		}
	}

	err = rewritePostInMessage(msg, abacFilesPostRewriteKey{channelID: channelID, fileCount: fileCount}, func(post *model.Post) {
		if post.Metadata == nil {
			post.Metadata = &model.PostMetadata{}
		}

		// Use live count; fall back to registered arg if a prior hook already cleared Files.
		actualCount := len(post.Metadata.Files)
		if actualCount == 0 {
			actualCount = len(post.FileIds)
		}
		if actualCount == 0 {
			actualCount = fileCount
		}

		post.Metadata.RedactedFileCount = actualCount
		post.Metadata.Files = nil
		post.FileIds = model.StringArray{}
	})
	if err != nil {
		mlog.Warn("abacFilesBroadcastHook: failed to rewrite post, stripping defensively",
			mlog.String("user_id", webConn.UserId),
			mlog.Err(err),
		)
		return h.stripFilesFromMessage(msg, fileCount)
	}

	return nil
}

type abacFilesPostRewriteKey struct {
	channelID string
	fileCount int
}

// stripFilesFromMessage is the fallback strip path when the post cannot be fully reconstructed.
func (h *abacFilesBroadcastHook) stripFilesFromMessage(msg *platform.HookedWebSocketEvent, redactedCount int) error {
	post, err := getPostFromMessage(msg)
	if err != nil {
		mlog.Warn("abacFilesBroadcastHook: failed to parse post in fallback strip; rejecting event", mlog.Err(err))
		msg.Reject()
		return nil
	}
	if post.Metadata == nil {
		post.Metadata = &model.PostMetadata{}
	}
	post.Metadata.RedactedFileCount = redactedCount
	post.Metadata.Files = nil
	post.FileIds = model.StringArray{}
	if postJSON, jsonErr := post.ToJSON(); jsonErr == nil {
		msg.Add("post", postJSON)
	} else {
		mlog.Warn("abacFilesBroadcastHook: failed to marshal post in fallback strip; rejecting event", mlog.Err(jsonErr))
		msg.Reject()
	}
	return nil
}

type abacBookmarksBroadcastHook struct{}

func useAbacBookmarksHook(message *model.WebSocketEvent, channelID, field string) {
	message.GetBroadcast().AddHook(broadcastAbacBookmarks, map[string]any{
		"channel_id": channelID,
		"field":      field,
	})
}

// abacFileActionsActive reports whether ABAC file action policies are evaluated on this server.
// This is the same condition sanitizeFileAttachmentsForUser gates on; kept as a thin alias here
// since callers in this file reason about broadcast hooks, not post sanitization.
func (a *App) abacFileActionsActive() bool {
	return a.fileAttachmentPoliciesActive()
}

// setupBroadcastHookForAbacBookmarks registers abacBookmarksBroadcastHook when ABAC is active
// and at least one of the broadcast bookmarks carries file info.
func (a *App) setupBroadcastHookForAbacBookmarks(message *model.WebSocketEvent, channelID, field string, bookmarks ...*model.ChannelBookmarkWithFileInfo) {
	if !a.abacFileActionsActive() {
		return
	}

	hasFileInfo := false
	for _, bookmark := range bookmarks {
		if bookmark != nil && bookmark.FileInfo != nil {
			hasFileInfo = true
			break
		}
	}
	if !hasFileInfo {
		return
	}

	useAbacBookmarksHook(message, channelID, field)
}

// Process strips bookmark file info for recipients denied the download_file_attachment action.
// Once a deny decision is made, any serialisation failure rejects the event for that recipient.
func (h *abacBookmarksBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	channelID, err := getTypedArg[string](args, "channel_id")
	if err != nil {
		return errors.Wrap(err, "Invalid channel_id value passed to abacBookmarksBroadcastHook")
	}

	field, err := getTypedArg[string](args, "field")
	if err != nil {
		return errors.Wrap(err, "Invalid field value passed to abacBookmarksBroadcastHook")
	}

	// The ABAC evaluator resolves role from rctx.Session(), not Subject.Role.
	// Fail-secure: if the session is nil we cannot evaluate permissions, so strip file info.
	if rctx, hasSession := webConnSessionContext(webConn); hasSession {
		if webConn.Suite.HasPermissionToChannelAction(rctx, webConn.UserId, rctx.Session().Roles, channelID, model.AccessControlPolicyActionDownloadFileAttachment) {
			return nil
		}
	}

	rawJSON, ok := msg.Get(field).(string)
	if !ok {
		mlog.Warn("abacBookmarksBroadcastHook: no bookmark payload in message; rejecting event",
			mlog.String("user_id", webConn.UserId),
			mlog.String("field", field),
		)
		msg.Reject()
		return nil
	}

	var payload any
	if jsonErr := json.Unmarshal([]byte(rawJSON), &payload); jsonErr != nil {
		mlog.Warn("abacBookmarksBroadcastHook: failed to deserialise bookmark payload; rejecting event",
			mlog.String("user_id", webConn.UserId),
			mlog.Err(jsonErr),
		)
		msg.Reject()
		return nil
	}

	stripBookmarkFileInfo(payload)

	updatedJSON, jsonErr := json.Marshal(payload)
	if jsonErr != nil {
		mlog.Warn("abacBookmarksBroadcastHook: failed to marshal bookmark payload; rejecting event",
			mlog.String("user_id", webConn.UserId),
			mlog.Err(jsonErr),
		)
		msg.Reject()
		return nil
	}

	msg.Add(field, string(updatedJSON))
	return nil
}

// stripBookmarkFileInfo walks a decoded bookmark payload of any shape and clears every "file" entry.
func stripBookmarkFileInfo(value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			if key == "file" {
				typed[key] = nil
				continue
			}
			stripBookmarkFileInfo(nested)
		}
	case []any:
		for _, item := range typed {
			stripBookmarkFileInfo(item)
		}
	}
}

// onlyChannelAdminsBroadcastHook narrows a channel-scoped broadcast to the
// channel-admin subset of the channel's members. The hook arg
// `channel_admin_user_ids` is the precomputed list of admin user ids at publish
// time; recipients not in that set have the event rejected.
//
// Pair with `Broadcast{ChannelId: channelId}` so the platform's existing
// channel-member fan-out is the outer bound and this hook simply filters
// non-admin members out.
type onlyChannelAdminsBroadcastHook struct{}

func useOnlyChannelAdminsHook(message *model.WebSocketEvent, channelAdminUserIds []string) {
	message.GetBroadcast().AddHook(broadcastOnlyChannelAdmins, map[string]any{
		"channel_admin_user_ids": model.StringArray(channelAdminUserIds),
	})
}

func (h *onlyChannelAdminsBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	adminUserIDs, err := getTypedArg[model.StringArray](args, "channel_admin_user_ids")
	if err != nil {
		return errors.Wrap(err, "Invalid channel_admin_user_ids value passed to onlyChannelAdminsBroadcastHook")
	}

	if !slices.Contains(adminUserIDs, webConn.UserId) {
		msg.Reject()
	}
	return nil
}

// channelReadAccessBroadcastHook drops a channel-scoped event for any recipient the ABAC
// channel_read_access policy denies. The channel gates cover what a session can fetch, but
// a post arriving over the websocket was never fetched, so without this a session
// that has lost access keeps receiving the channel's traffic until it reloads.
// Rejection lands before the event burns a sequence number or enters the reconnect
// replay queue, so a dropped event leaves no gap for the client to notice.
type channelReadAccessBroadcastHook struct{}

// channelReadAccessExemptEvents are the channel-scoped events attachChannelReadAccessHook
// leaves unfiltered:
//   - membership and lifecycle events, which carry only ids and let a denied user's
//     client drop or update the channel;
//   - events that echo the recipient's own action back to them;
//   - typing, which shows activity rather than content;
//   - channel_access_control_updated, which denied users need and which strips the
//     channel for them through channelReadAccessRedactBroadcastHook instead.
var channelReadAccessExemptEvents = map[model.WebsocketEventType]struct{}{
	model.WebsocketEventUserAdded:                           {},
	model.WebsocketEventUserRemoved:                         {},
	model.WebsocketEventChannelDeleted:                      {},
	model.WebsocketEventChannelRestored:                     {},
	model.WebsocketEventChannelSchemeUpdated:                {},
	model.WebsocketEventReceivedGroupAssociatedToChannel:    {},
	model.WebsocketEventReceivedGroupNotAssociatedToChannel: {},
	model.WebsocketEventChannelAccessControlUpdated:         {},

	model.WebsocketEventEphemeralMessage:      {},
	model.WebsocketEventDraftCreated:          {},
	model.WebsocketEventDraftUpdated:          {},
	model.WebsocketEventDraftDeleted:          {},
	model.WebsocketEventFileDownloadRejected:  {},
	model.WebsocketEventFileUploadRejected:    {},
	model.WebsocketEventPostUnread:            {},
	model.WebsocketEventPostBurned:            {},
	model.WebsocketEventBurnOnReadAllRevealed: {},
	model.WebsocketEventThreadReadChanged:     {},

	model.WebsocketEventTyping: {},
}

func useChannelReadAccessHook(message *model.WebSocketEvent, channelID string) {
	message.GetBroadcast().AddHook(broadcastChannelReadAccess, map[string]any{
		"channel_id": channelID,
	})
}

func (h *channelReadAccessBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	channelID, err := getTypedArg[string](args, "channel_id")
	if err != nil {
		// Without the channel there is no telling whom the policy allows; drop the event
		// rather than deliver it to everyone the broadcast names.
		msg.Reject()
		return errors.Wrap(err, "Invalid channel_id value passed to channelReadAccessBroadcastHook")
	}

	// A rule may reference the session's device or network, so the evaluation needs
	// this connection's session; without one there is nothing to evaluate.
	rctx, hasSession := webConnSessionContext(webConn)
	if !hasSession {
		msg.Reject()
		return nil
	}

	if !webConn.Suite.HasChannelReadAccessByID(rctx, webConn.UserId, channelID) {
		msg.Reject()
	}
	return nil
}

// dmGmReadAccessBroadcastHook drops an event about direct or group messages for any session
// the dm_gm_read_access policy denies. It is evaluated live for each recipient, per
// conversation only when a rule about its other members decides it; see
// HasDirectAndGroupReadAccessForSession. channel_id names the conversation, and is empty
// for an event about several.
type dmGmReadAccessBroadcastHook struct{}

func useDMGMReadAccessHook(message *model.WebSocketEvent, channelID string) {
	message.GetBroadcast().AddHook(broadcastDMGMReadAccess, map[string]any{
		"channel_id": channelID,
	})
}

func (h *dmGmReadAccessBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	// A rule may reference the session's device or network, so the evaluation needs
	// this connection's session and request attributes; without a session there is
	// nothing to evaluate.
	rctx, ok := webConnSessionContext(webConn)
	if !ok {
		msg.Reject()
		return nil
	}

	// A hook from a node that predates the argument carries none; it is checked like an
	// event about several conversations.
	channelID, _ := getTypedArg[string](args, "channel_id")

	if !webConn.Suite.HasDirectAndGroupReadAccessForSession(rctx, channelID) {
		msg.Reject()
	}
	return nil
}

// onlySessionBroadcastHook narrows an event addressed to a user down to one of their sessions.
// A broadcast can name a user or a connection but not a session, so the event goes to the user
// and every connection on another session drops it. The args carry the session id, never the
// token, since they cross the cluster.
type onlySessionBroadcastHook struct{}

func useOnlySessionHook(message *model.WebSocketEvent, sessionID string) {
	message.GetBroadcast().AddHook(broadcastOnlySession, map[string]any{
		"session_id": sessionID,
	})
}

func (h *onlySessionBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	sessionID, err := getTypedArg[string](args, "session_id")
	if err != nil {
		return errors.Wrap(err, "Invalid session_id value passed to onlySessionBroadcastHook")
	}

	if session := webConn.GetSession(); session == nil || session.Id != sessionID {
		msg.Reject()
	}
	return nil
}

// channelReadAccessRedactBroadcastHook strips the channel from an event that has to reach
// recipients the channel_read_access policy denies. channel_access_control_updated is how
// a client learns its access changed, so a denied recipient still gets it, but without the
// channel's content.
type channelReadAccessRedactBroadcastHook struct{}

func useChannelReadAccessRedactHook(message *model.WebSocketEvent, channelID string) {
	message.GetBroadcast().AddHook(broadcastChannelReadAccessRedact, map[string]any{
		"channel_id": channelID,
	})
}

func (h *channelReadAccessRedactBroadcastHook) Process(msg *platform.HookedWebSocketEvent, webConn *platform.WebConn, args map[string]any) error {
	channelID, err := getTypedArg[string](args, "channel_id")
	if err != nil {
		msg.Add("channel", "")
		return errors.Wrap(err, "Invalid channel_id value passed to channelReadAccessRedactBroadcastHook")
	}

	// As in channelReadAccessBroadcastHook, the evaluation needs this connection's
	// session; without one the channel stays out.
	if rctx, hasSession := webConnSessionContext(webConn); hasSession {
		if webConn.Suite.HasChannelReadAccessByID(rctx, webConn.UserId, channelID) {
			return nil
		}
	}

	msg.Add("channel", "")
	return nil
}

func incrementWebsocketCounter(wc *platform.WebConn) {
	if wc.Platform.Metrics() == nil {
		return
	}

	if !*wc.Platform.Config().MetricsSettings.EnableNotificationMetrics {
		return
	}

	wc.Platform.Metrics().IncrementNotificationCounter(model.NotificationTypeWebsocket, model.NotificationNoPlatform)
}

type postRewriteKey struct {
	postJSON string
	key      any
}

type postRewriteResult struct {
	postJSON string
	err      error
}

// rewritePostInMessage applies rewrite to the post in msg and writes the result back. key
// must capture everything about the recipient that rewrite depends on: recipients with the
// same key and the same current post share one rewrite per hub instead of each parsing and
// serializing the post.
func rewritePostInMessage(msg *platform.HookedWebSocketEvent, key any, rewrite func(post *model.Post)) error {
	currentPostJSON, err := postJSONFromMessage(msg)
	if err != nil {
		return err
	}

	result := platform.GetOrCompute(msg.Cache(), postRewriteKey{postJSON: currentPostJSON, key: key}, func() postRewriteResult {
		post, err := unmarshalPost(currentPostJSON)
		if err != nil {
			return postRewriteResult{err: err}
		}
		rewrite(post)
		updatedPostJSON, err := post.ToJSON()
		if err != nil {
			return postRewriteResult{err: errors.Wrap(err, "Failed to marshal post")}
		}
		return postRewriteResult{postJSON: updatedPostJSON}
	})
	if result.err != nil {
		return result.err
	}

	msg.Add("post", result.postJSON)
	return nil
}

// getPostFromMessage extracts and unmarshals the current post from the WebSocket message.
// This is used by hooks that need to read and modify the post in the message.
func getPostFromMessage(msg *platform.HookedWebSocketEvent) (*model.Post, error) {
	currentPostJSON, err := postJSONFromMessage(msg)
	if err != nil {
		return nil, err
	}
	return unmarshalPost(currentPostJSON)
}

func postJSONFromMessage(msg *platform.HookedWebSocketEvent) (string, error) {
	currentPostData := msg.Get("post")
	if currentPostData == nil {
		return "", errors.New("No post found in message")
	}

	currentPostJSON, ok := currentPostData.(string)
	if !ok {
		return "", errors.New("Invalid post type in message")
	}

	return currentPostJSON, nil
}

func unmarshalPost(postJSON string) (*model.Post, error) {
	var post model.Post
	if err := json.Unmarshal([]byte(postJSON), &post); err != nil {
		return nil, errors.Wrap(err, "Failed to unmarshal post")
	}
	return &post, nil
}

// getTypedArg returns a correctly typed hook argument with the given key, reinterpreting the type using JSON encoding
// if necessary. This is needed because broadcast hook args are JSON encoded in a multi-server environment, and any
// type information is lost because those types aren't known at decode time.
func getTypedArg[T any](args map[string]any, key string) (T, error) {
	var value T

	untyped, ok := args[key]
	if !ok {
		return value, fmt.Errorf("No argument found with key: %s", key)
	}

	// If the value is already correct, just return it
	if typed, ok := untyped.(T); ok {
		return typed, nil
	}

	// Marshal and unmarshal the data with the correct typing information
	buf, err := json.Marshal(untyped)
	if err != nil {
		return value, err
	}

	err = json.Unmarshal(buf, &value)
	return value, err
}
