// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// conversationAction maps a channel-access action to the direct and group
// message action that governs it in a conversation: reading maps to
// dm_gm_read_access, and writing and managing both map to dm_gm_write_access.
func conversationAction(action string) string {
	switch action {
	case model.AccessControlPolicyActionChannelReadAccess:
		return model.AccessControlPolicyActionDMGMReadAccess
	case model.AccessControlPolicyActionChannelWriteAccess,
		model.AccessControlPolicyActionChannelManagementAccess:
		return model.AccessControlPolicyActionDMGMWriteAccess
	default:
		return action
	}
}

// governingAction is the action a channel-access gate evaluates for channel.
func governingAction(channel *model.Channel, action string) string {
	if channel.IsGroupOrDirect() {
		return conversationAction(action)
	}
	return action
}

// HasDMGMAccess reports whether a direct and group message action is allowed
// for userID on their own, with no conversation in view. It is memoised per user
// and action: one evaluation per request, however many conversations it touches.
// A rule that reads context.other_user denies here, so Start and Write gates use
// DMGMAccessWithUsers or the channel gates instead. Like HasChannelReadAccess it
// records nothing for the error contract; enforcement gates use EnforceDMGMAccess.
func (a *App) HasDMGMAccess(rctx request.CTX, userID, action string) bool {
	return a.hasDMGMAccess(rctx, channelAccessKey{userID: userID, action: action}, nil)
}

// DMGMAccessWithUsers reports whether userID may take a direct and group message
// action with the given other users, such as starting a conversation with them or
// posting to one before it exists. byOtherUser is set when a rule about one of
// those users denied it. It records nothing for the error contract.
func (a *App) DMGMAccessWithUsers(rctx request.CTX, userID, action string, otherUserIDs []string) (allowed, byOtherUser bool) {
	key := dmGmUsersKey(userID, action, otherUserIDs)
	allowed = a.hasDMGMAccess(rctx, key, func(request.CTX) ([]string, error) { return otherUserIDs, nil })
	if !allowed {
		if memo := getChannelAccessMemo(rctx); memo != nil {
			byOtherUser = memo.isOtherUserDenial(key)
		}
	}
	return allowed, byOtherUser
}

func dmGmUsersKey(userID, action string, otherUserIDs []string) channelAccessKey {
	ids := slices.Clone(otherUserIDs)
	slices.Sort(ids)
	return channelAccessKey{userID: userID, action: action, otherUserIDs: strings.Join(slices.Compact(ids), ",")}
}

// dmGmScope is how a user's own decision for a direct and group message action applies
// to their conversations.
type dmGmScope int

const (
	// dmGmAllowedEverywhere: no rule denies the user, whoever the conversation is with.
	dmGmAllowedEverywhere dmGmScope = iota
	// dmGmDeniedEverywhere: a rule about the user alone denies them, or the evaluation failed.
	dmGmDeniedEverywhere
	// dmGmPerConversation: the user passes every rule about themselves, and a rule about
	// context.other_user decides each conversation by its other members.
	dmGmPerConversation
)

// dmGmScopeOf classifies a decision evaluated with no other users. An error denies.
func dmGmScopeOf(decision model.AccessDecision) dmGmScope {
	switch {
	case decision.Decision:
		return dmGmAllowedEverywhere
	case dependsOnOtherUsers(decision):
		return dmGmPerConversation
	default:
		return dmGmDeniedEverywhere
	}
}

// dmGmUserScope evaluates action for userID with no other user, memoised per request. Its
// answer settles every conversation unless it is dmGmPerConversation, so the members of a
// conversation are read only when a rule actually reads context.other_user.
func (a *App) dmGmUserScope(rctx request.CTX, userID, action string) dmGmScope {
	if userID == "" || !a.ChannelAccessEnforcementActive() {
		return dmGmAllowedEverywhere
	}

	key := channelAccessKey{userID: userID, action: action}
	memo := getChannelAccessMemo(rctx)
	if memo != nil {
		if scope, ok := memo.getUserScope(key); ok {
			return scope
		}
	}

	decision, _ := a.evaluateDMGMDecision(rctx, userID, action, nil)
	scope := dmGmScopeOf(decision)
	if memo != nil {
		memo.setUserScope(key, scope)
	}
	return scope
}

// hasConversationAccess evaluates a direct and group message action in channel. An
// action whose rules may read context.other_user is first evaluated for the user alone;
// only when a rule needs the other members is it evaluated with the conversation's, and
// memoised per conversation.
func (a *App) hasConversationAccess(rctx request.CTX, userID string, channel *model.Channel, action string) bool {
	if !model.ActionAllowsContextOtherUser(action) {
		return a.HasDMGMAccess(rctx, userID, action)
	}

	switch a.dmGmUserScope(rctx, userID, action) {
	case dmGmAllowedEverywhere:
		return true
	case dmGmDeniedEverywhere:
		return false
	}

	return a.hasDMGMAccess(rctx, channelAccessKey{userID: userID, channelID: channel.Id, action: action}, func(rctx request.CTX) ([]string, error) {
		return a.conversationOtherUserIDs(rctx, userID, channel)
	})
}

// hasDMGMAccess memoises a direct and group message decision under key. otherUserIDs,
// when set, supplies whom context.other_user is paired with; it is called only when a
// policy governs the action.
func (a *App) hasDMGMAccess(rctx request.CTX, key channelAccessKey, otherUserIDs func(request.CTX) ([]string, error)) bool {
	if key.userID == "" || !a.ChannelAccessEnforcementActive() {
		return true
	}

	memo := getChannelAccessMemo(rctx)
	if memo != nil {
		if allowed, ok := memo.get(key); ok {
			return allowed
		}
	}

	decision, _ := a.evaluateDMGMDecision(rctx, key.userID, key.action, otherUserIDs)
	if memo != nil {
		memo.set(key, decision.Decision)
		if !decision.Decision && decision.Reason() == model.AccessDecisionReasonOtherUserDenied {
			memo.setOtherUserDenial(key)
		}
	}
	return decision.Decision
}

// conversationOtherUserIDs returns the members of channel other than userID: the other
// user of a DM, userID itself for a self-DM, and every other member of a GM. The PDP
// drops userID and any deactivated GM member itself.
func (a *App) conversationOtherUserIDs(rctx request.CTX, userID string, channel *model.Channel) ([]string, error) {
	if channel.Type == model.ChannelTypeDirect {
		if other := channel.GetOtherUserIdForDM(userID); other != "" {
			return []string{other}, nil
		}
	}

	memo := getChannelAccessMemo(rctx)
	if memo != nil {
		if members, ok := memo.getConversationMembers(channel.Id); ok {
			return members, nil
		}
	}

	// A group message's members never change: adding someone makes a new conversation.
	// So they are cached across requests, which keeps the WebSocket hook off the store.
	var members []string
	cached := channel.Type == model.ChannelTypeGroup && a.ch.dmGmConversationMembers.Get(channel.Id, &members) == nil
	if !cached {
		var err error
		members, err = a.Srv().Store().Channel().GetAllChannelMemberIdsByChannelId(channel.Id)
		if err != nil {
			return nil, model.NewAppError("conversationOtherUserIDs", "app.channel.get_members.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		if channel.Type == model.ChannelTypeGroup {
			if err := a.ch.dmGmConversationMembers.SetWithDefaultExpiry(channel.Id, members); err != nil {
				rctx.Logger().Debug("Failed to cache the members of a group message", mlog.String("channel_id", channel.Id), mlog.Err(err))
			}
		}
	}
	if memo != nil {
		memo.setConversationMembers(channel.Id, members)
	}
	return members, nil
}

// EnforceDMGMAccess is HasDMGMAccess for an enforcement gate: a denial is
// recorded so the handler reports the action's error id.
func (a *App) EnforceDMGMAccess(rctx request.CTX, userID, action string) bool {
	if a.HasDMGMAccess(rctx, userID, action) {
		return true
	}

	a.noteChannelAccessEnforcementDenial(rctx, userID, "", action)
	return false
}

// EnforceDMGMStart is DMGMStartAllowedForSession for an enforcement gate: a denial is
// recorded so the handler reports Start's error id, or its recipient error id when a
// rule about one of otherUserIDs denied it.
func (a *App) EnforceDMGMStart(rctx request.CTX, userID string, otherUserIDs []string) bool {
	if allowed, _ := a.DMGMStartAllowedForSession(rctx, userID, otherUserIDs); allowed {
		return true
	}

	a.noteEnforcementDenial(rctx, dmGmUsersKey(userID, model.AccessControlPolicyActionDMGMStart, otherUserIDs))
	return false
}

// DMGMStartAllowedForSession reports whether userID may start a new conversation with
// otherUserIDs. Start is evaluated only for the session user: plugins, system bots,
// webhooks, import and shared channels create conversations on nobody's behalf and are
// never refused. byOtherUser is set when a rule about one of otherUserIDs denied it.
func (a *App) DMGMStartAllowedForSession(rctx request.CTX, userID string, otherUserIDs []string) (allowed, byOtherUser bool) {
	if userID == "" || userID != rctx.Session().UserId {
		return true, false
	}
	return a.DMGMAccessWithUsers(rctx, userID, model.AccessControlPolicyActionDMGMStart, otherUserIDs)
}

// GetDirectOrGroupChannelByName returns the conversation with the given name, or nil
// when there is none. Start applies only when a conversation would be created, so
// callers use it to tell reopening from starting.
func (a *App) GetDirectOrGroupChannelByName(rctx request.CTX, name string) (*model.Channel, error) {
	channel, err := a.Srv().Store().Channel().GetByName("", name, true)
	if err != nil {
		var nfErr *store.ErrNotFound
		if errors.As(err, &nfErr) {
			return nil, nil
		}
		return nil, model.NewAppError("GetDirectOrGroupChannelByName", "app.channel.get_by_name.existing.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return channel, nil
}

// DirectAndGroupHidden reports whether all of the user's direct and group messages are
// hidden from them, which is what list predicates exclude. It is false when a rule about
// the other members decides each conversation: see DirectAndGroupReadPerConversation.
func (a *App) DirectAndGroupHidden(rctx request.CTX, userID string) bool {
	return a.dmGmUserScope(rctx, userID, model.AccessControlPolicyActionDMGMReadAccess) == dmGmDeniedEverywhere
}

// FilterReadableConversations drops the items whose channel is a direct or group message
// userID may not read. It does nothing unless DirectAndGroupReadPerConversation: when
// DirectAndGroupHidden, callers leave every conversation out of the query instead, and
// otherwise every conversation is readable. A channel that can't be loaded is dropped. It
// is for lists returned whole; a paged list fills its page with putils.FetchUntil.
func FilterReadableConversations[T any](rctx request.CTX, a *App, userID string, items []T, channelIDOf func(T) string) []T {
	if len(items) == 0 {
		return items
	}
	rctx = WithChannelAccessMemo(rctx)
	if !a.DirectAndGroupReadPerConversation(rctx, userID) {
		return items
	}

	kept := make([]T, 0, len(items))
	for _, item := range items {
		channelID := channelIDOf(item)
		channel, err := a.Srv().getChannel(rctx, channelID)
		if err != nil {
			rctx.Logger().Debug("Failed to load a channel to check direct and group message read access; leaving it out",
				mlog.String("channel_id", channelID),
				mlog.Err(err),
			)
			continue
		}
		if !channel.IsGroupOrDirect() ||
			a.hasConversationAccess(rctx, userID, channel, model.AccessControlPolicyActionDMGMReadAccess) {
			kept = append(kept, item)
		}
	}
	return kept
}

// FilterReadableConversationIDs is FilterReadableConversations for a list of channel ids.
func (a *App) FilterReadableConversationIDs(rctx request.CTX, userID string, channelIDs []string) []string {
	return FilterReadableConversations(rctx, a, userID, channelIDs, func(id string) string { return id })
}

// DirectAndGroupReadPerConversation reports whether a rule about the other members decides,
// conversation by conversation, which of the user's direct and group messages they may read.
// A list that DirectAndGroupHidden doesn't empty must then drop each denied conversation,
// and fill its page past them.
func (a *App) DirectAndGroupReadPerConversation(rctx request.CTX, userID string) bool {
	return a.dmGmUserScope(rctx, userID, model.AccessControlPolicyActionDMGMReadAccess) == dmGmPerConversation
}

// conversationPreviewWithheld reports whether a permalink preview of a post in channel
// must not be unfurled: a conversation post is never embedded while a policy governs
// reading conversations, which avoids evaluating every recipient.
func (a *App) conversationPreviewWithheld(rctx request.CTX, channel *model.Channel) bool {
	return channel.IsGroupOrDirect() && a.ChannelAccessEnforcementActive() &&
		a.dmGmActionGoverned(rctx, model.AccessControlPolicyActionDMGMReadAccess)
}

// dmGmReadDecisionTTL bounds how long a cached session decision lives, for the
// invalidations core can't see, such as a change made inside the policy engine.
const dmGmReadDecisionTTL = time.Minute

// dmGmConversationMembersTTL bounds how long a group message's members stay cached. They
// never change, so this only ages out entries for conversations nobody uses any more.
const dmGmConversationMembersTTL = time.Hour

// dmGmReadDecision is a session's cached dm_gm_read_access decision and a digest of
// the inputs it was evaluated from. Under a session key, PerConversation means the
// session passes every rule about itself and each conversation is decided on its own,
// under a session and conversation key.
type dmGmReadDecision struct {
	Inputs          string
	Allowed         bool
	PerConversation bool
}

// HasDirectAndGroupReadAccessForSession reports whether the session in rctx may read
// the direct or group message channelID, or conversations at large when channelID is
// empty. Only the WebSocket hook uses it: it runs for every recipient of every
// conversation event, so the decision is cached per session and reused while the
// inputs it was evaluated from are unchanged. When a rule about the other members
// decides each conversation, that decision is cached per session and conversation.
// The other members' own attributes are not among the inputs, so a change to them is
// seen within dmGmReadDecisionTTL. REST requests always evaluate live.
func (a *App) HasDirectAndGroupReadAccessForSession(rctx request.CTX, channelID string) bool {
	session := rctx.Session()
	if session.UserId == "" || !a.ChannelAccessEnforcementActive() {
		return true
	}

	// One subject for the digest and every evaluation below, so a decision is cached under
	// the session attributes it was evaluated from, even if one expires in between.
	rctx = WithChannelAccessMemo(rctx)
	inputs, err := a.dmGmReadDecisionInputs(rctx)
	if err != nil {
		rctx.Logger().Debug("Failed to read the inputs of the cached direct and group message decision; evaluating without the cache",
			mlog.String("user_id", session.UserId),
			mlog.Err(err),
		)
		inputs = ""
	}

	scope, err := a.sessionDMGMReadScope(rctx, inputs)
	if err != nil {
		return false
	}
	switch scope {
	case dmGmAllowedEverywhere:
		return true
	case dmGmDeniedEverywhere:
		return false
	}

	// An event about several conversations at once can't be checked against each of
	// them, so it is withheld.
	if channelID == "" {
		return false
	}

	key := session.Id + ":" + channelID
	var cached dmGmReadDecision
	if inputs != "" && a.ch.dmGmReadDecisions.Get(key, &cached) == nil && cached.Inputs == inputs {
		return cached.Allowed
	}

	channel, err := a.Srv().getChannel(rctx, channelID)
	if err != nil {
		rctx.Logger().Debug("Failed to load the conversation for its read decision; denying",
			mlog.String("channel_id", channelID),
			mlog.Err(err),
		)
		return false
	}
	decision, err := a.evaluateDMGMDecision(rctx, session.UserId, model.AccessControlPolicyActionDMGMReadAccess, func(rctx request.CTX) ([]string, error) {
		return a.conversationOtherUserIDs(rctx, session.UserId, channel)
	})
	if err != nil {
		// Denied, and not cached, so the next event evaluates again.
		return false
	}
	if inputs != "" {
		if err := a.ch.dmGmReadDecisions.SetWithDefaultExpiry(key, dmGmReadDecision{Inputs: inputs, Allowed: decision.Decision}); err != nil {
			rctx.Logger().Debug("Failed to cache the direct and group message decision", mlog.Err(err))
		}
	}
	return decision.Decision
}

// sessionDMGMReadScope is the session's own dm_gm_read_access decision, cached under the
// session id while inputs are unchanged. Empty inputs skip the cache. An evaluation error
// is returned and not cached.
func (a *App) sessionDMGMReadScope(rctx request.CTX, inputs string) (dmGmScope, error) {
	session := rctx.Session()
	var cached dmGmReadDecision
	if inputs != "" && a.ch.dmGmReadDecisions.Get(session.Id, &cached) == nil && cached.Inputs == inputs {
		switch {
		case cached.Allowed:
			return dmGmAllowedEverywhere, nil
		case cached.PerConversation:
			return dmGmPerConversation, nil
		default:
			return dmGmDeniedEverywhere, nil
		}
	}

	decision, err := a.evaluateDMGMDecision(rctx, session.UserId, model.AccessControlPolicyActionDMGMReadAccess, nil)
	if err != nil {
		return dmGmDeniedEverywhere, err
	}
	scope := dmGmScopeOf(decision)
	if inputs != "" {
		entry := dmGmReadDecision{Inputs: inputs, Allowed: scope == dmGmAllowedEverywhere, PerConversation: scope == dmGmPerConversation}
		if err := a.ch.dmGmReadDecisions.SetWithDefaultExpiry(session.Id, entry); err != nil {
			rctx.Logger().Debug("Failed to cache the direct and group message decision", mlog.Err(err))
		}
	}
	return scope, nil
}

// dmGmReadDecisionInputs digests what a session's direct and group message decision
// is evaluated from: its session attributes as the policy sees them (TTL and grace
// applied, and the connection's request attributes), the user's property values, the
// session roles, the user record and the permission policies. Any change to them misses
// the cache. The session attributes come from the subject the evaluation uses, which
// rctx's channel access memo keeps.
func (a *App) dmGmReadDecisionInputs(rctx request.CTX) (string, error) {
	session := rctx.Session()

	subject, err := a.channelAccessBaseSubject(rctx, session.UserId)
	if err != nil {
		return "", err
	}
	attrsJSON, err := json.Marshal(subject.Session)
	if err != nil {
		return "", err
	}

	propertyEpoch, err := a.Srv().Store().Attributes().GetUserPropertyValuesEpoch(rctx, session.UserId)
	if err != nil {
		return "", err
	}

	user, appErr := a.GetUser(rctx, session.UserId)
	if appErr != nil {
		return "", appErr
	}

	policyEpoch, err := a.Srv().Store().AccessControlPolicy().GetEtagEpoch(rctx, "")
	if err != nil {
		return "", err
	}

	digest := sha256.New()
	fmt.Fprintf(digest, "%s\x00%s\x00%s\x00%d\x00%s", attrsJSON, propertyEpoch, session.Roles, user.UpdateAt, policyEpoch)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// setupBroadcastHookForDirectAndGroupReadAccess registers dmGmReadAccessBroadcastHook on an
// event about a direct or group message channel, so it reaches only sessions that may read
// conversations. It does nothing for any other channel.
func (a *App) setupBroadcastHookForDirectAndGroupReadAccess(channel *model.Channel, message *model.WebSocketEvent) {
	if channel.IsGroupOrDirect() {
		a.setupBroadcastHookForConversationReadAccess(message, channel.Id)
	}
}

// setupBroadcastHookForDirectAndGroupReadAccessByID is setupBroadcastHookForDirectAndGroupReadAccess
// for a channel id. A channel that can't be loaded gets the channel read hook, which loads it
// again per recipient and evaluates whichever action governs it.
func (a *App) setupBroadcastHookForDirectAndGroupReadAccessByID(channelID string, message *model.WebSocketEvent) {
	if channelID == "" || !a.ChannelAccessEnforcementActive() {
		return
	}

	channel, appErr := a.Srv().getChannel(request.EmptyContext(a.Log()), channelID)
	if appErr != nil {
		useChannelReadAccessHook(message, channelID)
		return
	}
	a.setupBroadcastHookForDirectAndGroupReadAccess(channel, message)
}

// setupBroadcastHookForConversationReadAccess registers dmGmReadAccessBroadcastHook on an
// event that only concerns direct and group messages: the conversation channelID, or
// several when it is empty. The hook is left off while no policy governs reading them, so
// the event costs nothing then.
func (a *App) setupBroadcastHookForConversationReadAccess(message *model.WebSocketEvent, channelID string) {
	if !a.ChannelAccessEnforcementActive() ||
		!a.dmGmActionGoverned(request.EmptyContext(a.Log()), model.AccessControlPolicyActionDMGMReadAccess) {
		return
	}
	useDMGMReadAccessHook(message, channelID)
}

// HasChannelWriteAccess reports whether the user may write in channel, without
// recording a denial.
func (a *App) HasChannelWriteAccess(rctx request.CTX, userID string, channel *model.Channel) bool {
	return a.channelWriteAccessDecision(rctx, userID, channel)
}

func (a *App) dmGmActionGoverned(rctx request.CTX, action string) bool {
	memo := getChannelAccessMemo(rctx)
	if memo != nil {
		if governance, ok := memo.getActionGoverned("", action); ok {
			return governance.governed
		}
	}

	governed, appErr := a.Srv().Channels().AccessControl.ActionHasPermissionPolicy(rctx, action)
	if appErr != nil {
		// A failed governance check says nothing about whether a policy applies,
		// so evaluate rather than skip a gate that would deny.
		rctx.Logger().Debug("Failed to check whether permission policies govern the direct and group message action; evaluating anyway",
			mlog.String("action", action),
			mlog.Err(appErr),
		)
		governed = true
	}

	if memo != nil {
		memo.setActionGoverned("", action, channelGovernance{governed: governed})
	}
	return governed
}

// evaluateDMGMAccess evaluates a direct and group message action for userID on their
// own; see evaluateDMGMDecision.
func (a *App) evaluateDMGMAccess(rctx request.CTX, userID, action string) (bool, error) {
	decision, err := a.evaluateDMGMDecision(rctx, userID, action, nil)
	return decision.Decision, err
}

// evaluateDMGMDecision evaluates a direct and group message action for userID
// against the system permission resource, never the conversation. It expects
// enforcement to be active. Session attributes are included only when userID is
// the session user; anyone else, such as a push recipient, is evaluated without
// a session. otherUserIDs, when set and the action's rules may read
// context.other_user, supplies whom it is paired with. A subject-build, member
// read or PDP error denies and is returned.
func (a *App) evaluateDMGMDecision(rctx request.CTX, userID, action string, otherUserIDs func(request.CTX) ([]string, error)) (model.AccessDecision, error) {
	if !a.dmGmActionGoverned(rctx, action) {
		return model.AccessDecision{Decision: true}, nil
	}

	var requestContext *model.AccessRequestContext
	if otherUserIDs != nil && model.ActionAllowsContextOtherUser(action) {
		ids, err := otherUserIDs(rctx)
		if err != nil {
			rctx.Logger().Info("Failed to read the other users of a direct and group message evaluation; denying",
				mlog.String("action", action),
				mlog.String("user_id", userID),
				mlog.Err(err),
			)
			return model.AccessDecision{Decision: false}, err
		}
		requestContext = &model.AccessRequestContext{OtherUserIDs: ids}
	}

	subject, err := a.channelAccessBaseSubject(rctx, userID)
	if err != nil {
		rctx.Logger().Info("Failed to build ABAC subject for direct and group message evaluation; denying",
			mlog.String("action", action),
			mlog.String("user_id", userID),
			mlog.Err(err),
		)
		return model.AccessDecision{Decision: false}, err
	}

	return a.evaluateDMGMSubject(rctx, *subject, action, requestContext)
}

// evaluateDMGMSubject evaluates a direct and group message action for subject against the
// system permission resource, with requestContext naming the other users when there are
// any. A PDP error denies and is returned.
func (a *App) evaluateDMGMSubject(rctx request.CTX, subject model.Subject, action string, requestContext *model.AccessRequestContext) (model.AccessDecision, error) {
	decision, appErr := a.Srv().Channels().AccessControl.AccessEvaluation(rctx, model.AccessRequest{
		Subject: subject,
		Resource: model.Resource{
			Type: model.AccessControlPolicyTypePermission,
			ID:   "",
		},
		Action:         action,
		RequestContext: requestContext,
	})
	if appErr != nil {
		rctx.Logger().Warn("ABAC direct and group message evaluation failed; denying",
			mlog.String("action", action),
			mlog.String("user_id", subject.ID),
			mlog.Err(appErr),
		)
		return model.AccessDecision{Decision: false}, appErr
	}

	return decision, nil
}

// dmGmPolicySearchPageSize is the page size for listing the permission policies. The store's
// default page is 10, so a search that doesn't set one sees only the first few policies.
const dmGmPolicySearchPageSize = 1000

// dmGmSessionReferences records whether any direct and group message rule references session
// attributes, as of a permission-policy epoch.
type dmGmSessionReferences struct {
	epoch string
	refs  bool
}

// dmGmPoliciesReferenceSessionAttributes reports whether a session's own attributes can change
// one of its direct and group message decisions: some rule for those actions references
// user.session. The answer is cached until the permission policies change.
func (a *App) dmGmPoliciesReferenceSessionAttributes(rctx request.CTX) bool {
	if !a.ChannelAccessEnforcementActive() || !a.sessionAttributesEnabled() {
		return false
	}

	epoch, err := a.Srv().Store().AccessControlPolicy().GetEtagEpoch(rctx, "")
	if err != nil {
		rctx.Logger().Debug("Failed to read the permission policy epoch; assuming direct and group message rules reference the session", mlog.Err(err))
		return true
	}
	if cached := a.ch.dmGmSessionReferences.Load(); cached != nil && cached.epoch == epoch {
		return cached.refs
	}

	refs, err := a.searchDMGMSessionReferences(rctx)
	if err != nil {
		rctx.Logger().Debug("Failed to search the permission policies; assuming direct and group message rules reference the session", mlog.Err(err))
		return true
	}
	a.ch.dmGmSessionReferences.Store(&dmGmSessionReferences{epoch: epoch, refs: refs})
	return refs
}

func (a *App) searchDMGMSessionReferences(rctx request.CTX) (bool, error) {
	cursor := model.AccessControlPolicyCursor{}
	for {
		policies, _, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Type:    model.AccessControlPolicyTypePermission,
			Actions: model.DMGMActions(),
			Cursor:  cursor,
			Limit:   dmGmPolicySearchPageSize,
		})
		if err != nil {
			return false, err
		}

		for _, policy := range policies {
			for _, rule := range policy.Rules {
				// The same lexical check the membership validator uses.
				if slices.ContainsFunc(rule.Actions, model.IsDMGMAction) && strings.Contains(rule.Expression, "user.session") {
					return true, nil
				}
			}
		}

		if len(policies) < dmGmPolicySearchPageSize {
			return false, nil
		}
		cursor = model.AccessControlPolicyCursor{ID: policies[len(policies)-1].ID}
	}
}

// notifySessionIfDMGMDecisionsChanged tells the session in rctx to fetch its direct and group
// message decisions again when its attributes, which were before until this request refreshed
// them, flip one of them. Both snapshots are evaluated here, so the answer doesn't depend on
// which node saw the session's earlier decisions.
func (a *App) notifySessionIfDMGMDecisionsChanged(rctx request.CTX, before map[string]any) {
	session := rctx.Session()

	after, appErr := a.GetSessionAttributes(rctx, session.Id)
	if appErr != nil {
		// Nothing to compare, so the session fetches its decisions again.
		rctx.Logger().Debug("Failed to read the refreshed session attributes", mlog.Err(appErr))
	} else if reflect.DeepEqual(before, after) || !a.dmGmDecisionsChanged(rctx, before, after) {
		return
	}

	a.publishPermissionPolicyUpdateToSession(session.UserId, session.Id)
}

// dmGmDecisionsChanged reports whether any governed direct and group message action is decided
// differently for the session in rctx with the before and after session attributes. An error
// counts as a change, and so does a decision that depends on the other users: the session's
// decisions for each conversation or recipient may have changed, and only the client knows
// which ones it holds.
func (a *App) dmGmDecisionsChanged(rctx request.CTX, before, after map[string]any) bool {
	session := rctx.Session()
	subject, appErr := a.BuildAccessControlSubject(rctx, session.UserId, session.Roles, "")
	if appErr != nil {
		rctx.Logger().Info("Failed to build ABAC subject to compare direct and group message decisions", mlog.Err(appErr))
		return true
	}

	withSession := func(attrs map[string]any) model.Subject {
		s := *subject
		if attrs != nil {
			s.Session = attrs
		}
		return s
	}

	for _, action := range model.DMGMActions() {
		if !a.dmGmActionGoverned(rctx, action) {
			continue
		}
		was, err := a.evaluateDMGMSubject(rctx, withSession(before), action, nil)
		if err != nil || dependsOnOtherUsers(was) {
			return true
		}
		is, err := a.evaluateDMGMSubject(rctx, withSession(after), action, nil)
		if err != nil || dependsOnOtherUsers(is) || was.Decision != is.Decision {
			return true
		}
	}
	return false
}

// dependsOnOtherUsers reports whether decision was denied only because a rule reads
// context.other_user and the request named no one.
func dependsOnOtherUsers(decision model.AccessDecision) bool {
	return !decision.Decision && decision.Reason() == model.AccessDecisionReasonOtherUsersRequired
}
