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
	allowed = a.hasDMGMAccess(rctx, key, func(request.CTX) ([]string, *model.AppError) { return otherUserIDs, nil })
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

// hasConversationAccess evaluates a direct and group message action in channel. An
// action whose rules may read context.other_user is evaluated with the conversation's
// other members, and memoised per conversation.
func (a *App) hasConversationAccess(rctx request.CTX, userID string, channel *model.Channel, action string) bool {
	if !model.ActionAllowsContextOtherUser(action) {
		return a.HasDMGMAccess(rctx, userID, action)
	}
	return a.hasDMGMAccess(rctx, channelAccessKey{userID: userID, channelID: channel.Id, action: action}, func(rctx request.CTX) ([]string, *model.AppError) {
		return a.conversationOtherUserIDs(rctx, userID, channel)
	})
}

// hasDMGMAccess memoises a direct and group message decision under key. otherUserIDs,
// when set, supplies whom context.other_user is paired with; it is called only when a
// policy governs the action.
func (a *App) hasDMGMAccess(rctx request.CTX, key channelAccessKey, otherUserIDs func(request.CTX) ([]string, *model.AppError)) bool {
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
func (a *App) conversationOtherUserIDs(rctx request.CTX, userID string, channel *model.Channel) ([]string, *model.AppError) {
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
	members, err := a.Srv().Store().Channel().GetAllChannelMemberIdsByChannelId(channel.Id)
	if err != nil {
		return nil, model.NewAppError("conversationOtherUserIDs", "app.channel.get_members.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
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
func (a *App) GetDirectOrGroupChannelByName(rctx request.CTX, name string) (*model.Channel, *model.AppError) {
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

// DirectAndGroupHidden reports whether the user's direct and group messages are
// hidden from them, which is what list predicates exclude.
func (a *App) DirectAndGroupHidden(rctx request.CTX, userID string) bool {
	return userID != "" && a.ChannelAccessEnforcementActive() &&
		!a.HasDMGMAccess(rctx, userID, model.AccessControlPolicyActionDMGMReadAccess)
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

// dmGmReadDecision is a session's cached dm_gm_read_access decision and a digest of
// the inputs it was evaluated from.
type dmGmReadDecision struct {
	Inputs  string
	Allowed bool
}

// HasDirectAndGroupReadAccessForSession reports whether the session in rctx may read
// direct and group messages. Only the WebSocket hook uses it: it runs for every
// recipient of every conversation event, so the decision is cached per session and
// reused while the inputs it was evaluated from are unchanged. REST requests always
// evaluate live, through HasDMGMAccess.
func (a *App) HasDirectAndGroupReadAccessForSession(rctx request.CTX) bool {
	session := rctx.Session()
	if session.UserId == "" || !a.ChannelAccessEnforcementActive() {
		return true
	}

	inputs, err := a.dmGmReadDecisionInputs(rctx)
	if err != nil {
		rctx.Logger().Debug("Failed to read the inputs of the cached direct and group message decision; evaluating without the cache",
			mlog.String("user_id", session.UserId),
			mlog.Err(err),
		)
		allowed, _ := a.evaluateDMGMAccess(rctx, session.UserId, model.AccessControlPolicyActionDMGMReadAccess)
		return allowed
	}

	var cached dmGmReadDecision
	if a.ch.dmGmReadDecisions.Get(session.Id, &cached) == nil && cached.Inputs == inputs {
		return cached.Allowed
	}

	allowed, appErr := a.evaluateDMGMAccess(rctx, session.UserId, model.AccessControlPolicyActionDMGMReadAccess)
	if appErr != nil {
		// Denied, and not cached, so the next event evaluates again.
		return false
	}
	if err := a.ch.dmGmReadDecisions.SetWithDefaultExpiry(session.Id, dmGmReadDecision{Inputs: inputs, Allowed: allowed}); err != nil {
		rctx.Logger().Debug("Failed to cache the direct and group message decision", mlog.Err(err))
	}
	return allowed
}

// dmGmReadDecisionInputs digests what a session's direct and group message decision
// is evaluated from: its session attributes as the policy sees them (TTL and grace
// applied), the user's property values, the session roles, the user record and the
// permission policies. Any change to them misses the cache.
func (a *App) dmGmReadDecisionInputs(rctx request.CTX) (string, error) {
	session := rctx.Session()

	attrs, appErr := a.GetSessionAttributes(rctx, session.Id)
	if appErr != nil {
		return "", appErr
	}
	attrsJSON, err := json.Marshal(attrs)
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
		a.setupBroadcastHookForConversationReadAccess(message)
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
// event that only concerns direct and group messages. The hook is left off while no policy
// governs reading them, so the event costs nothing then.
func (a *App) setupBroadcastHookForConversationReadAccess(message *model.WebSocketEvent) {
	if !a.ChannelAccessEnforcementActive() ||
		!a.dmGmActionGoverned(request.EmptyContext(a.Log()), model.AccessControlPolicyActionDMGMReadAccess) {
		return
	}
	useDMGMReadAccessHook(message)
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
func (a *App) evaluateDMGMAccess(rctx request.CTX, userID, action string) (bool, *model.AppError) {
	decision, appErr := a.evaluateDMGMDecision(rctx, userID, action, nil)
	return decision.Decision, appErr
}

// evaluateDMGMDecision evaluates a direct and group message action for userID
// against the system permission resource, never the conversation. It expects
// enforcement to be active. Session attributes are included only when userID is
// the session user; anyone else, such as a push recipient, is evaluated without
// a session. otherUserIDs, when set and the action's rules may read
// context.other_user, supplies whom it is paired with. A subject-build, member
// read or PDP error denies and is returned.
func (a *App) evaluateDMGMDecision(rctx request.CTX, userID, action string, otherUserIDs func(request.CTX) ([]string, *model.AppError)) (model.AccessDecision, *model.AppError) {
	if !a.dmGmActionGoverned(rctx, action) {
		return model.AccessDecision{Decision: true}, nil
	}

	var requestContext *model.AccessRequestContext
	if otherUserIDs != nil && model.ActionAllowsContextOtherUser(action) {
		ids, appErr := otherUserIDs(rctx)
		if appErr != nil {
			rctx.Logger().Info("Failed to read the other users of a direct and group message evaluation; denying",
				mlog.String("action", action),
				mlog.String("user_id", userID),
				mlog.Err(appErr),
			)
			return model.AccessDecision{Decision: false}, appErr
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
		var appErr *model.AppError
		if !errors.As(err, &appErr) {
			appErr = model.NewAppError("evaluateDMGMAccess", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
		return model.AccessDecision{Decision: false}, appErr
	}

	return a.evaluateDMGMSubject(rctx, *subject, action, requestContext)
}

// evaluateDMGMSubject evaluates a direct and group message action for subject against the
// system permission resource, with requestContext naming the other users when there are
// any. A PDP error denies and is returned.
func (a *App) evaluateDMGMSubject(rctx request.CTX, subject model.Subject, action string, requestContext *model.AccessRequestContext) (model.AccessDecision, *model.AppError) {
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
		was, appErr := a.evaluateDMGMSubject(rctx, withSession(before), action, nil)
		if appErr != nil || dependsOnOtherUsers(was) {
			return true
		}
		is, appErr := a.evaluateDMGMSubject(rctx, withSession(after), action, nil)
		if appErr != nil || dependsOnOtherUsers(is) || was.Decision != is.Decision {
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
