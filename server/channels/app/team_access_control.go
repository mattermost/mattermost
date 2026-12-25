// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	teamPoliciesDefaultPerPage = 10
	teamPoliciesMaxFetch       = 1000
)

// SearchTeamAccessPolicies returns parent policies stored with this team's
// scope that the requester satisfies. Fetches the matching policies first,
// applies self-inclusion filtering, then paginates the result to keep totals accurate.
func (a *App) SearchTeamAccessPolicies(rctx request.CTX, teamID, requesterID string, opts model.AccessControlPolicySearch) ([]*model.AccessControlPolicy, int64, *model.AppError) {
	requestedCursor := opts.Cursor
	requestedLimit := opts.Limit
	if requestedLimit <= 0 {
		requestedLimit = teamPoliciesDefaultPerPage
	}

	// Parents listed for a team are those stored with that team's scope,
	// regardless of where their channels are.
	scopeOpts := opts
	scopeOpts.Type = model.AccessControlPolicyTypeParent
	scopeOpts.Scope = model.AccessControlPolicyScopeTeam
	scopeOpts.ScopeID = teamID
	scopeOpts.TeamID = ""
	scopeOpts.IncludeChildren = true
	scopeOpts.Cursor = model.AccessControlPolicyCursor{}
	scopeOpts.Limit = teamPoliciesMaxFetch

	policies, _, appErr := a.SearchAccessControlPolicies(rctx, scopeOpts)
	if appErr != nil {
		return nil, 0, appErr
	}

	// Sort by ID for stable cursor-based pagination.
	slices.SortFunc(policies, func(a, b *model.AccessControlPolicy) int {
		return cmp.Compare(a.ID, b.ID)
	})

	// Single batched Channel lookup for all policies' child_ids so we don't
	// issue GetChannelsByIds once per policy (N+1).
	unionSet := make(map[string]struct{})
	for _, policy := range policies {
		ids, ok := childIDsFromPolicyProps(policy)
		if !ok {
			continue
		}
		for _, id := range ids {
			unionSet[id] = struct{}{}
		}
	}
	union := make([]string, 0, len(unionSet))
	for id := range unionSet {
		union = append(union, id)
	}
	slices.Sort(union)

	var idToType map[string]model.ChannelType
	batchLookupFailed := false
	if len(union) > 0 {
		channels, err := a.Srv().Store().Channel().GetChannelsByIds(union, true)
		if err != nil {
			rctx.Logger().Warn("Failed to look up child channels for self-inclusion gating batch; keeping the filter on",
				mlog.Err(err),
				mlog.Int("policy_count", len(policies)),
			)
			batchLookupFailed = true
		} else {
			if len(channels) != len(union) {
				rctx.Logger().Warn("Partial batch child-channel lookup for self-inclusion gating",
					mlog.Int("requested", len(union)),
					mlog.Int("returned", len(channels)),
				)
			}
			idToType = make(map[string]model.ChannelType, len(channels))
			for _, ch := range channels {
				idToType[ch.Id] = ch.Type
			}
		}
	} else {
		idToType = map[string]model.ChannelType{}
	}

	// Filter by self-inclusion. Skip the filter for parent policies whose
	// children are all public channels — public-channel ABAC is advisory and
	// can never lock the requesting admin out, so a non-matching expression
	// is not a reason to hide the policy from them. Parents with no children
	// keep the filter, so the list matches what get, update and delete allow.
	filtered := make([]*model.AccessControlPolicy, 0, len(policies))
	for _, policy := range policies {
		otherTeam, otherTeamErr := a.parentAssignedToOtherTeam(rctx, policy.ID, teamID)
		if otherTeamErr != nil {
			rctx.Logger().Warn("Failed to check team assignments for policy",
				mlog.String("policy_id", policy.ID), mlog.Err(otherTeamErr))
			continue
		}
		if otherTeam {
			continue
		}

		visible, matchErr := a.teamPolicyVisibleToRequester(rctx, policy, requesterID, idToType, batchLookupFailed)
		if matchErr != nil {
			rctx.Logger().Warn("Failed to validate self-inclusion for policy",
				mlog.String("policy_id", policy.ID), mlog.Err(matchErr))
			continue
		}
		if !visible {
			continue
		}
		filtered = append(filtered, policy)
	}

	total := int64(len(filtered))

	// Paginate the filtered results. If the cursor ID was removed by
	// self-inclusion filtering, startIdx stays 0 (resets to first page).
	startIdx := 0
	if !requestedCursor.IsEmpty() {
		for i, p := range filtered {
			if p.ID == requestedCursor.ID {
				startIdx = i + 1
				break
			}
		}
	}

	endIdx := min(startIdx+requestedLimit, len(filtered))

	return filtered[startIdx:endIdx], total, nil
}

// ValidateTeamAdminPolicyOwnership reports whether a parent policy belongs to teamID.
// A parent belongs to a team only when both its current stored scope and its
// first stored revision have scope=team and scope_id equal to that team, and it
// is not assigned to any other team's team resource.
// Returns (true, nil) when it does, (false, nil) when it does not,
// or (false, err) when the lookup fails.
func (a *App) ValidateTeamAdminPolicyOwnership(rctx request.CTX, teamID, policyID string) (bool, *model.AppError) {
	// Read from the primary so an assignment or scope change made just before is not missed.
	rctx = store.RequestContextWithMaster(rctx)
	scopeResults, _, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
		IDs:     []string{policyID},
		Type:    model.AccessControlPolicyTypeParent,
		Scope:   model.AccessControlPolicyScopeTeam,
		ScopeID: teamID,
		Limit:   1,
	})
	if err != nil {
		return false, model.NewAppError("ValidateTeamAdminPolicyOwnership",
			"app.team.access_policies.ownership_check.app_error",
			nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if len(scopeResults) == 0 {
		return false, nil
	}

	otherTeam, otherTeamErr := a.parentAssignedToOtherTeam(rctx, policyID, teamID)
	if otherTeamErr != nil {
		return false, model.AsAppError(otherTeamErr)
	}
	return !otherTeam, nil
}

// parentAssignedToOtherTeam reports whether a parent policy is assigned to the
// team resource of any team other than teamID. Team child policies use the team ID as their ID.
func (a *App) parentAssignedToOtherTeam(rctx request.CTX, policyID, teamID string) (bool, error) {
	teamChildren, _, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
		ParentID: policyID,
		Type:     model.AccessControlPolicyTypeTeam,
		Limit:    teamPoliciesMaxFetch,
	})
	if err != nil {
		return false, model.NewAppError("parentAssignedToOtherTeam",
			"app.team.access_policies.ownership_check.app_error",
			nil, "", http.StatusInternalServerError).Wrap(err)
	}

	for _, child := range teamChildren {
		if child.ID != teamID {
			return true, nil
		}
	}
	return false, nil
}

// teamPolicyVisibleToRequester is the per-policy self-inclusion predicate used
// by SearchTeamAccessPolicies and ValidateTeamAdminPolicySelfInclusion. A
// parent stays visible when it has no effective rules, or when it has children
// and none of them is a private channel. Otherwise, including for a parent
// with no children, the requester must satisfy at least one membership rule.
//
// visible is false when the requester does not satisfy any membership rule. A
// non-nil error means the expression could not be evaluated; the listing hides
// the policy, and a single-policy caller fails closed.
func (a *App) teamPolicyVisibleToRequester(rctx request.CTX, policy *model.AccessControlPolicy, requesterID string, idToType map[string]model.ChannelType, batchLookupFailed bool) (bool, error) {
	if len(policy.EffectiveRules()) == 0 {
		return true, nil
	}
	if childIDs, ok := childIDsFromPolicyProps(policy); ok && len(childIDs) > 0 &&
		!policyAppliesToPrivateChannel(rctx, policy, idToType, batchLookupFailed) {
		return true, nil
	}
	return a.requesterMatchesAnyMembershipRule(rctx, policy, requesterID)
}

// requesterMatchesAnyMembershipRule reports whether requesterID satisfies any
// membership rule in the policy. The engine ORs membership rules together, so
// this function checks all rules with the membership action (or legacy "*") and
// returns true if the requester matches at least one. No effective rules is a
// match. Expression errors are returned to the caller.
func (a *App) requesterMatchesAnyMembershipRule(rctx request.CTX, policy *model.AccessControlPolicy, requesterID string) (bool, error) {
	effectiveRules := policy.EffectiveRules()
	if len(effectiveRules) == 0 {
		return true, nil
	}

	// Filter for membership rules (membership action or legacy "*").
	var membershipRules []model.AccessControlPolicyRule
	for _, rule := range effectiveRules {
		if slices.Contains(rule.Actions, model.AccessControlPolicyActionMembership) || slices.Contains(rule.Actions, "*") {
			membershipRules = append(membershipRules, rule)
		}
	}

	// If there are no membership rules, treat it as a match to maintain
	// backwards compatibility with permission-only policies.
	if len(membershipRules) == 0 {
		return true, nil
	}

	// Check each membership rule. Return true if any matches (OR semantics).
	for _, rule := range membershipRules {
		matches, appErr := a.ValidateExpressionAgainstRequester(rctx, rule.Expression, requesterID)
		if appErr != nil {
			return false, appErr
		}
		if matches {
			return true, nil
		}
	}

	// No membership rule matched.
	return false, nil
}

// ValidateTeamAdminPolicySelfInclusion reports whether userID satisfies the
// stored rules of a parent policy. addedChannelIDs are included with the
// policy's children before teamPolicyVisibleToRequester runs, so a channel
// being assigned is part of the same check the team policy list uses.
//
// Returns (true, nil) when the check passes, (false, nil) when it does not,
// or (false, err) when the policy cannot be loaded or the expression cannot
// be evaluated.
func (a *App) ValidateTeamAdminPolicySelfInclusion(rctx request.CTX, userID, policyID string, addedChannelIDs []string) (bool, error) {
	acs := a.Srv().ch.AccessControl
	if acs == nil {
		return false, model.NewAppError("ValidateTeamAdminPolicySelfInclusion", "app.pap.search_access_control_policies.app_error", nil, "Policy Administration Point is not initialized", http.StatusNotImplemented)
	}

	policies, _, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
		IDs:             []string{policyID},
		Type:            model.AccessControlPolicyTypeParent,
		IncludeChildren: true,
		Limit:           1,
	})
	if err != nil {
		return false, model.NewAppError("ValidateTeamAdminPolicySelfInclusion",
			"app.team.access_policies.ownership_check.app_error",
			nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if len(policies) == 0 || policies[0] == nil {
		return false, model.NewAppError("ValidateTeamAdminPolicySelfInclusion",
			"app.team.access_policies.ownership_check.app_error",
			nil, "policy not found", http.StatusInternalServerError)
	}

	policy, appErr := acs.NormalizePolicy(rctx, policies[0])
	if appErr != nil {
		return false, appErr
	}
	if policy == nil {
		return false, model.NewAppError("ValidateTeamAdminPolicySelfInclusion",
			"app.team.access_policies.ownership_check.app_error",
			nil, "policy not found", http.StatusInternalServerError)
	}
	addChildChannelIDs(policy, addedChannelIDs)

	childIDs, propsOk := childIDsFromPolicyProps(policy)
	var idToType map[string]model.ChannelType
	batchLookupFailed := false
	if propsOk {
		idToType, batchLookupFailed = a.childChannelTypesForSelfInclusion(rctx, childIDs)
	}
	return a.teamPolicyVisibleToRequester(rctx, policy, userID, idToType, batchLookupFailed)
}

// addChildChannelIDs appends channel IDs onto Props["child_ids"] when that
// value is already a string list. An unreadable shape is left unchanged so
// policyAppliesToPrivateChannel keeps the filter on.
func addChildChannelIDs(policy *model.AccessControlPolicy, added []string) {
	if policy == nil || len(added) == 0 {
		return
	}
	existing, ok := childIDsFromPolicyProps(policy)
	if !ok {
		return
	}

	seen := make(map[string]struct{}, len(existing)+len(added))
	merged := make([]string, 0, len(existing)+len(added))
	for _, id := range existing {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		merged = append(merged, id)
	}
	for _, id := range added {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		merged = append(merged, id)
	}
	if policy.Props == nil {
		policy.Props = map[string]any{}
	}
	policy.Props["child_ids"] = merged
}

// childChannelTypesForSelfInclusion loads channel types for a single policy's
// children. On a store error it reports batchLookupFailed so the caller keeps
// the self-inclusion filter on, matching SearchTeamAccessPolicies.
func (a *App) childChannelTypesForSelfInclusion(rctx request.CTX, childIDs []string) (map[string]model.ChannelType, bool) {
	if len(childIDs) == 0 {
		return map[string]model.ChannelType{}, false
	}

	unionSet := make(map[string]struct{}, len(childIDs))
	for _, id := range childIDs {
		if id != "" {
			unionSet[id] = struct{}{}
		}
	}
	union := make([]string, 0, len(unionSet))
	for id := range unionSet {
		union = append(union, id)
	}
	slices.Sort(union)
	if len(union) == 0 {
		return map[string]model.ChannelType{}, false
	}

	channels, err := a.Srv().Store().Channel().GetChannelsByIds(union, true)
	if err != nil {
		rctx.Logger().Warn("Failed to look up child channels for self-inclusion gating; keeping the filter on",
			mlog.Err(err),
		)
		return nil, true
	}
	if len(channels) != len(union) {
		rctx.Logger().Warn("Partial batch child-channel lookup for self-inclusion gating",
			mlog.Int("requested", len(union)),
			mlog.Int("returned", len(channels)),
		)
	}
	idToType := make(map[string]model.ChannelType, len(channels))
	for _, ch := range channels {
		idToType[ch.Id] = ch.Type
	}
	return idToType, false
}

// ReconcilePolicyTeamScope leaves a parent policy's scope unchanged, except when
// the policy already has scope=team and it is assigned to another team's team
// resource or a channel's team is not ScopeID. In that case the scope is cleared.
// An empty scope stays empty, including when every channel is in one team. A team
// scope stays in place when there are no other assignments, when a channel lookup
// is short, or when every assignment is in ScopeID.
func (a *App) ReconcilePolicyTeamScope(rctx request.CTX, policyID string) *model.AppError {
	// Runs right after an assign or unassign: read the assignments from the primary.
	rctx = store.RequestContextWithMaster(rctx)

	// Fetch the parent policy directly from the store (not the enterprise layer)
	// to avoid unnecessary CEL expression normalization — we only need scope fields.
	policy, storeErr := a.Srv().Store().AccessControlPolicy().Get(rctx, policyID)
	if storeErr != nil {
		return model.NewAppError("ReconcilePolicyTeamScope",
			"app.team.access_policies.reconcile_scope.app_error",
			nil, "", http.StatusInternalServerError).Wrap(storeErr)
	}

	if policy.Scope != model.AccessControlPolicyScopeTeam {
		return nil
	}

	otherTeam, otherTeamErr := a.parentAssignedToOtherTeam(rctx, policyID, policy.ScopeID)
	if otherTeamErr != nil {
		return model.AsAppError(otherTeamErr)
	}
	if otherTeam {
		return model.AsAppError(a.clearPolicyTeamScope(rctx, policy))
	}

	// Find all child channel policies for this parent.
	// Limit of 1000 is ok, since In practice a single policy will not have 1000+ channel
	// private children.
	children, _, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
		ParentID: policyID,
		Type:     model.AccessControlPolicyTypeChannel,
		Limit:    1000,
	})
	if err != nil {
		return model.NewAppError("ReconcilePolicyTeamScope",
			"app.team.access_policies.reconcile_scope.app_error",
			nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// No channels — keep existing scope unchanged
	if len(children) == 0 {
		return nil
	}

	// Collect channel IDs (child policy ID = channel ID)
	channelIDs := make([]string, len(children))
	for i, child := range children {
		channelIDs[i] = child.ID
	}

	// Resolve channels to determine their teams.
	// If some channels were deleted after being assigned, GetChannels returns
	// fewer results — skip reconciliation to avoid stamping a stale scope.
	channels, appErr := a.GetChannels(rctx, channelIDs)
	if appErr != nil {
		return appErr
	}
	if len(channels) != len(channelIDs) {
		return nil
	}

	for _, ch := range channels {
		if ch.TeamId != policy.ScopeID {
			return model.AsAppError(a.clearPolicyTeamScope(rctx, policy))
		}
	}

	return nil
}

func (a *App) clearPolicyTeamScope(rctx request.CTX, policy *model.AccessControlPolicy) error {
	policy.Scope = ""
	policy.ScopeID = ""

	// Save directly via the store — scope is metadata that doesn't require
	// enterprise-layer CEL normalization. This avoids re-processing expressions
	// and works consistently regardless of the enterprise layer state.
	if _, err := a.Srv().Store().AccessControlPolicy().Save(rctx, policy); err != nil {
		return model.NewAppError("ReconcilePolicyTeamScope",
			"app.team.access_policies.reconcile_scope.app_error",
			nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return nil
}

// ValidateTeamScopePolicyChannelAssignment validates that all channels are eligible
// for team policy assignment, is the gate that run before channels are attached to a 'team' policy:
//   - At least one channel provided
//   - All channels exist
//   - All channels belong to the given team
//   - All channels are public or private (DM/GM excluded)
//   - No group-constrained channels
//   - No shared channels
//   - No team default channels (e.g. town-square)
func (a *App) ValidateTeamScopePolicyChannelAssignment(rctx request.CTX, teamID string, channelIDs []string) *model.AppError {
	if len(channelIDs) == 0 {
		return model.NewAppError("ValidateTeamScopePolicyChannelAssignment",
			"app.team.access_policies.channels_required.app_error",
			nil, "at least one channel is required", http.StatusBadRequest)
	}

	channels, appErr := a.GetChannels(rctx, channelIDs)
	if appErr != nil {
		return appErr
	}

	if len(channels) != len(channelIDs) {
		return model.NewAppError("ValidateTeamScopePolicyChannelAssignment",
			"app.team.access_policies.channel_not_found.app_error",
			nil, "one or more channels not found", http.StatusBadRequest)
	}

	for _, channel := range channels {
		if channel.TeamId != teamID {
			return model.NewAppError("ValidateTeamScopePolicyChannelAssignment",
				"app.team.access_policies.channel_wrong_team.app_error",
				map[string]any{"ChannelId": channel.Id},
				"channel does not belong to this team", http.StatusBadRequest)
		}

		if appErr := a.ValidateChannelEligibilityForAccessControl(rctx, channel); appErr != nil {
			return appErr
		}
	}

	return nil
}

// ValidateTeamAdminSelfInclusion ensures the requesting admin satisfies the given
// CEL expression. Returns an error if the admin would be excluded by the expression.
func (a *App) ValidateTeamAdminSelfInclusion(rctx request.CTX, userID, expression string) *model.AppError {
	if expression == "" {
		return nil
	}

	matches, appErr := a.ValidateExpressionAgainstRequester(rctx, expression, userID)
	if appErr != nil {
		return model.NewAppError("ValidateTeamAdminSelfInclusion",
			"app.team.access_policies.validation_error.app_error",
			nil, "", http.StatusInternalServerError).Wrap(appErr)
	}

	if !matches {
		return model.NewAppError("ValidateTeamAdminSelfInclusion",
			"app.team.access_policies.self_exclusion.app_error",
			nil, "policy rules would exclude the requesting admin", http.StatusBadRequest)
	}

	return nil
}

// SendTeamAccessControlRemovalNotification DMs the user, from the system bot,
// that the team's membership policy removed them. The message carries only the
// team name — never any policy/attribute detail.
// The systemBot may be pre-resolved by the caller (the sync worker resolves it
// once per team rather than once per user, since GetSystemBot is not free); pass
// nil to have it resolved here.
func (a *App) SendTeamAccessControlRemovalNotification(rctx request.CTX, systemBot *model.Bot, userID string, team *model.Team) *model.AppError {
	locale := ""
	if user, err := a.GetUser(rctx, userID); err == nil {
		locale = user.Locale
	}
	T := i18n.GetUserTranslations(locale)
	message := T("api.team.access_control.removed.system_message", map[string]any{"TeamName": team.DisplayName})
	return a.sendTeamAccessControlMembershipDM(rctx, systemBot, userID, team, model.PostTypeAccessControlTeamRemoval, message)
}

// SendTeamAccessControlAdditionNotification DMs the user, from the system bot,
// that they were added to the team because they meet its membership policy. Like
// the removal DM, it leaks no policy detail. The membership audit record is
// emitted by AddTeamMemberByAccessPolicy, not here, so the two Send* helpers stay
// DM-only.
func (a *App) SendTeamAccessControlAdditionNotification(rctx request.CTX, systemBot *model.Bot, userID string, team *model.Team) *model.AppError {
	locale := ""
	if user, err := a.GetUser(rctx, userID); err == nil {
		locale = user.Locale
	}
	T := i18n.GetUserTranslations(locale)
	message := T("api.team.access_control.added.system_message", map[string]any{"TeamName": team.DisplayName})
	return a.sendTeamAccessControlMembershipDM(rctx, systemBot, userID, team, model.PostTypeAccessControlTeamAddition, message)
}

func (a *App) sendTeamAccessControlMembershipDM(rctx request.CTX, systemBot *model.Bot, userID string, team *model.Team, postType, message string) *model.AppError {
	if systemBot == nil {
		var appErr *model.AppError
		if systemBot, appErr = a.GetSystemBot(rctx); appErr != nil {
			return appErr
		}
	}

	channel, appErr := a.GetOrCreateDirectChannel(rctx, userID, systemBot.UserId)
	if appErr != nil {
		return appErr
	}

	post := &model.Post{
		ChannelId: channel.Id,
		Message:   message,
		Type:      postType,
		UserId:    systemBot.UserId,
		Props:     model.StringInterface{"team_name": team.DisplayName},
	}

	if _, _, appErr := a.CreatePost(rctx, post, channel, model.CreatePostFlags{SetOnline: true}); appErr != nil {
		return appErr
	}
	return nil
}

// childIDsFromPolicyProps reads Props["child_ids"], which is normally []string
// (set by the policy store) but may be []any after JSON round-trip.
// If ok is false, the shape is unsupported and callers should treat it as unknown.
func childIDsFromPolicyProps(policy *model.AccessControlPolicy) (ids []string, ok bool) {
	if policy == nil || policy.Props == nil {
		return nil, false
	}
	switch raw := policy.Props["child_ids"].(type) {
	case []string:
		return raw, true
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if id, itemOk := item.(string); itemOk {
				out = append(out, id)
			}
		}
		return out, true
	default:
		return nil, false
	}
}

// policyAppliesToPrivateChannel reports whether a parent policy has at least
// one private child channel — used to gate the self-inclusion filter, which
// only matters when a non-matching admin could actually be locked out. Public
// channels under ABAC are advisory (no member removal, anyone can join), so
// a non-matching admin is never at risk there.
//
// idToType maps channel ID → channel type from a batched GetChannelsByIds;
// batchLookupFailed means the batch store call failed and the conservative
// answer is to apply the filter.
//
// Returns `true` (i.e. apply the filter) on metadata or lookup errors, since
// the safer fallback is to keep the existing behavior rather than silently
// expose a policy a private channel might depend on.
func policyAppliesToPrivateChannel(rctx request.CTX, policy *model.AccessControlPolicy, idToType map[string]model.ChannelType, batchLookupFailed bool) bool {
	if policy == nil || policy.Props == nil {
		return true
	}

	childIDs, propsOk := childIDsFromPolicyProps(policy)
	if !propsOk {
		return true
	}

	if len(childIDs) == 0 {
		// Channel-less policy (newly created, not yet assigned).
		return false
	}

	if batchLookupFailed {
		return true
	}

	found := 0
	for _, id := range childIDs {
		if _, ok := idToType[id]; ok {
			found++
		}
	}
	if found != len(childIDs) {
		rctx.Logger().Warn("Partial child-channel lookup for self-inclusion gating; keeping the filter on",
			mlog.String("policy_id", policy.ID),
			mlog.Int("requested", len(childIDs)),
			mlog.Int("returned", found),
		)
		return true
	}
	for _, id := range childIDs {
		if idToType[id] == model.ChannelTypePrivate {
			return true
		}
	}
	return false
}
