// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

func (a *App) SessionHasPermissionTo(session model.Session, permission *model.Permission) bool {
	ok, _ := a.sessionHasPermissionToWithError(session, permission.Id)
	return ok
}

func (a *App) sessionHasPermissionToWithError(session model.Session, permissionID string) (bool, *model.AppError) {
	if session.IsUnrestricted() {
		return true, nil
	}
	return a.rolesGrantPermissionWithError(session.GetUserRoles(), permissionID)
}

// SessionHasPermissionToAndNotRestrictedAdmin is a variant of [App.SessionHasPermissionTo] that
// denies access to restricted system admins. Note that a local session is always unrestricted.
func (a *App) SessionHasPermissionToAndNotRestrictedAdmin(session model.Session, permission *model.Permission) bool {
	if session.IsUnrestricted() {
		return true
	}

	if *a.Config().ExperimentalSettings.RestrictSystemAdmin {
		return false
	}

	return a.RolesGrantPermission(session.GetUserRoles(), permission.Id)
}

func (a *App) SessionHasPermissionToAny(session model.Session, permissions []*model.Permission) bool {
	for _, perm := range permissions {
		if a.SessionHasPermissionTo(session, perm) {
			return true
		}
	}
	return false
}

func (a *App) SessionHasPermissionToTeam(session model.Session, teamID string, permission *model.Permission) bool {
	ok, _ := a.sessionHasPermissionToTeamWithError(session, teamID, permission.Id)
	return ok
}

func (a *App) sessionHasPermissionToTeamWithError(session model.Session, teamID string, permissionID string) (bool, *model.AppError) {
	if teamID == "" {
		return false, model.NewAppError("sessionHasPermissionToTeamWithError", "app.access_control.invalid_resource.app_error", nil, "empty team_id", http.StatusBadRequest)
	}
	if session.IsUnrestricted() {
		return true, nil
	}

	teamMember := session.GetTeamByTeamId(teamID)
	if teamMember != nil {
		granted, err := a.rolesGrantPermissionWithError(teamMember.GetRoles(), permissionID)
		if err != nil {
			return false, err
		}
		if granted {
			return true, nil
		}
	}

	return a.rolesGrantPermissionWithError(session.GetUserRoles(), permissionID)
}

// SessionHasPermissionToTeams returns true only if user has access to all teams.
func (a *App) SessionHasPermissionToTeams(rctx request.CTX, session model.Session, teamIDs []string, permission *model.Permission) bool {
	if len(teamIDs) == 0 {
		return true
	}

	if slices.Contains(teamIDs, "") {
		return false
	}

	// Check session permission, if it allows access, no need to check teams.
	if a.SessionHasPermissionTo(session, permission) {
		return true
	}
	for _, teamID := range teamIDs {
		tm := session.GetTeamByTeamId(teamID)
		if tm != nil {
			// If a team member has permission, then no need to check further.
			if a.RolesGrantPermission(tm.GetRoles(), permission.Id) {
				continue
			}
		}
		return false
	}
	return true
}

// SessionHasPermissionToChannel checks if the session has permission to the given channel.
//
// Permissions registered in model.AccessControlActions are routed through AccessEvaluation so
// existing channel permission callers pick up ABAC policies automatically without a signature
// change, while evaluateRBAC calls sessionHasPermissionToChannelWithError directly underneath.
//
// Returns:
//
//	(hasPermission, isMember)
//
// hasPermission: true if the user has the specified permission for the channel, otherwise false.
// isMember: the real membership even when the policy denies, so a denial is not
// misreported as non-member access in the audit trail.
func (a *App) SessionHasPermissionToChannel(rctx request.CTX, session model.Session, channelID string, permission *model.Permission) (hasPermission bool, isMember bool) {
	if _, registered := model.ActionForPermission(permission.Id); registered && permission.Id != model.PermissionManageSystem.Id {
		evalCtx := rctx
		if evalCtx.Session().UserId != session.UserId || evalCtx.Session().IsUnrestricted() != session.IsUnrestricted() || evalCtx.Session().Roles != session.Roles {
			evalCtx = evalCtx.WithSession(&session)
		}

		var reqSubject model.Subject
		if !session.IsUnrestricted() && a.AttributeBasedAccessControlActive() {
			if evalCtx.Subject() != nil && evalCtx.Subject().ID == session.UserId {
				scoped, appErr := a.attachChannelScopedRole(evalCtx, model.Subject{}, session.UserId, channelID)
				if appErr != nil {
					_, isMember, _ = a.sessionHasPermissionToChannelWithError(evalCtx, session, channelID, permission.Id)
					return false, isMember
				}
				reqSubject = scoped
			} else if evalCtx.Subject() == nil {
				if built, buildErr := a.BuildAccessControlSubjectForSession(evalCtx, channelID); buildErr == nil {
					evalCtx = evalCtx.WithSubject(built)
					reqSubject = *built
				}
			}
		}

		decision, _ := a.AccessEvaluation(evalCtx, model.AccessRequest{
			Subject:  reqSubject,
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: channelID},
			Action:   permission.Id,
		})
		isMember, _ = decision.IsMember()
		if !decision.Decision {
			return false, isMember
		}

		if isChannelReadPermission(permission) || isChannelWritePermission(permission) || isChannelManagementPermission(permission) {
			channel, appErr := a.channelForPermissionCheck(rctx, channelID)
			if appErr != nil {
				return false, isMember
			}
			return a.enforceChannelRoleAccess(rctx, session.UserId, channel, permission), isMember
		}

		return true, isMember
	}

	channel, appErr := a.channelForPermissionCheck(rctx, channelID)
	if appErr != nil {
		return false, false
	}

	hasPermission, isMember, _ = a.sessionHasPermissionToChannelRBAC(rctx, session, channel, permission.Id)
	if !hasPermission {
		return hasPermission, isMember
	}

	return a.enforceChannelRoleAccess(rctx, session.UserId, channel, permission), isMember
}

func (a *App) enforceChannelRoleAccess(rctx request.CTX, userID string, channel *model.Channel, permission *model.Permission) bool {
	switch {
	case isChannelReadPermission(permission):
		return a.EnforceChannelReadAccess(rctx, userID, channel)
	case isChannelWritePermission(permission):
		return a.EnforceChannelWriteAccess(rctx, userID, channel)
	case isChannelManagementPermission(permission):
		return a.EnforceChannelManagementAccess(rctx, userID, channel)
	default:
		return true
	}
}

func (a *App) SessionHasPermissionToChannelRBACOnly(rctx request.CTX, session model.Session, channelID string, permission *model.Permission) (hasPermission bool, isMember bool) {
	hasPermission, isMember, _ = a.sessionHasPermissionToChannelWithError(rctx, session, channelID, permission.Id)
	return hasPermission, isMember
}

func (a *App) channelForPermissionCheck(rctx request.CTX, channelID string) (*model.Channel, *model.AppError) {
	if channelID == "" {
		return nil, model.NewAppError("channelForPermissionCheck", "app.access_control.invalid_resource.app_error", nil, "empty channel_id", http.StatusBadRequest)
	}

	channel, appErr := a.GetChannel(rctx, channelID)
	if appErr != nil {
		if appErr.StatusCode != http.StatusNotFound {
			rctx.Logger().Warn("Failed to get channel", mlog.String("channel_id", channelID), mlog.Err(appErr))
		}
		return nil, appErr
	}

	return channel, nil
}

func (a *App) sessionHasPermissionToChannelWithError(rctx request.CTX, session model.Session, channelID string, permissionID string) (bool, bool, *model.AppError) {
	channel, appErr := a.channelForPermissionCheck(rctx, channelID)
	if appErr != nil {
		return false, false, appErr
	}

	return a.sessionHasPermissionToChannelRBAC(rctx, session, channel, permissionID)
}

func (a *App) sessionHasPermissionToChannelRBAC(rctx request.CTX, session model.Session, channel *model.Channel, permissionID string) (hasPermission bool, isMember bool, appErr *model.AppError) {
	if session.IsUnrestricted() {
		return true, false, nil
	}

	ids, err := a.Srv().Store().Channel().GetAllChannelMembersForUser(rctx, session.UserId, true, true)
	if err != nil {
		return false, false, model.NewAppError("sessionHasPermissionToChannelWithError", "app.channel.get_all_channels.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if roles, ok := ids[channel.Id]; ok {
		isMember = true
		granted, roleErr := a.rolesGrantPermissionWithError(strings.Fields(roles), permissionID)
		if roleErr != nil {
			return false, isMember, roleErr
		}
		if granted {
			return true, isMember, nil
		}
	}

	sysAdmin, sysAdminErr := a.rolesGrantPermissionWithError(session.GetUserRoles(), model.PermissionManageSystem.Id)
	if sysAdminErr != nil {
		return false, isMember, sysAdminErr
	}
	if sysAdmin {
		return true, isMember, nil
	}

	if channel.TeamId != "" {
		granted, teamErr := a.sessionHasPermissionToTeamWithError(session, channel.TeamId, permissionID)
		return granted, isMember, teamErr
	}

	granted, sysErr := a.sessionHasPermissionToWithError(session, permissionID)
	return granted, isMember, sysErr
}

// SessionHasPermissionToChannels returns true only if user has access to all channels.
func (a *App) SessionHasPermissionToChannels(rctx request.CTX, session model.Session, channelIDs []string, permission *model.Permission) bool {
	if len(channelIDs) == 0 {
		return true
	}

	if session.IsUnrestricted() || a.RolesGrantPermission(session.GetUserRoles(), model.PermissionManageSystem.Id) {
		return true
	}

	// make sure all channels exist, otherwise return false.
	for _, channelID := range channelIDs {
		if channelID == "" {
			return false
		}

		_, appErr := a.GetChannel(rctx, channelID)
		if appErr != nil {
			return false
		}
	}

	// if System Roles (i.e. Admin, TeamAdmin) allow permissions
	// if so, no reason to check team
	if a.SessionHasPermissionTo(session, permission) {
		return true
	}

	ids, err := a.Srv().Store().Channel().GetAllChannelMembersForUser(rctx, session.UserId, true, true)
	var channelRoles []string
	for _, channelID := range channelIDs {
		if err == nil {
			// If a channel member has permission, then no need to check further.
			if roles, ok := ids[channelID]; ok {
				channelRoles = strings.Fields(roles)
				if a.RolesGrantPermission(channelRoles, permission.Id) {
					continue
				}
			}
		}
		return false
	}

	return true
}

func (a *App) SessionHasPermissionToGroup(session model.Session, groupID string, permission *model.Permission) bool {
	groupMember, err := a.Srv().Store().Group().GetMember(groupID, session.UserId)
	// don't reject immediately on ErrNoRows error because there's further authz logic below for non-groupmembers
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false
	}

	// each member of a group is implicitly considered to have the 'custom_group_user' role in that group, so if the user is a member of the
	// group and custom_group_user on their system has the requested permission then return true
	if groupMember != nil && a.RolesGrantPermission([]string{model.CustomGroupUserRoleId}, permission.Id) {
		return true
	}

	// Not implemented: group-override schemes.

	// ...otherwise check their system roles to see if they have the requested permission system-wide
	return a.SessionHasPermissionTo(session, permission)
}

func (a *App) SessionHasPermissionToChannelByPost(rctx request.CTX, session model.Session, postID string, permission *model.Permission) bool {
	if postID == "" {
		return false
	}

	hasPermission, channel := a.sessionHasPermissionToChannelByPostRBAC(session, postID, permission)
	if !hasPermission || !isChannelWritePermission(permission) {
		return hasPermission
	}

	if channel == nil {
		var err error
		channel, err = a.Srv().Store().Channel().GetForPost(postID)
		if err != nil {
			// No channel to evaluate against, so granting on a system-wide permission
			// would bypass the policy.
			return !a.ChannelAccessEnforcementActive()
		}
	}

	return a.EnforceChannelWriteAccess(rctx, session.UserId, channel)
}

// sessionHasPermissionToChannelByPostRBAC also returns the channel it looked up along the
// way, if any, so the write-access enforcement in SessionHasPermissionToChannelByPost can
// reuse it instead of loading the same channel a second time.
func (a *App) sessionHasPermissionToChannelByPostRBAC(session model.Session, postID string, permission *model.Permission) (bool, *model.Channel) {
	if channelMember, err := a.Srv().Store().Channel().GetMemberForPost(postID, session.UserId); err == nil {
		if a.RolesGrantPermission(channelMember.GetRoles(), permission.Id) {
			return true, nil
		}
	}

	channel, err := a.Srv().Store().Channel().GetForPost(postID)
	if err != nil {
		return a.SessionHasPermissionTo(session, permission), nil
	}

	if channel.TeamId != "" {
		return a.SessionHasPermissionToTeam(session, channel.TeamId, permission), channel
	}

	return a.SessionHasPermissionTo(session, permission), channel
}

func (a *App) SessionHasPermissionToReadPost(rctx request.CTX, session model.Session, postID string) (hasPErmission bool, isMember bool) {
	if postID == "" {
		return false, false
	}

	channel, err := a.Srv().Store().Channel().GetForPost(postID)
	if err != nil {
		if a.ChannelAccessEnforcementActive() {
			// The fallback below has no channel to evaluate against, so granting on
			// a system-wide permission would bypass the policy.
			return false, false
		}
		// Original implementation (SessionHasPermissionToChannelByPost) still checks for
		// general permissions even if the channel is not found, and some tests rely on this behavior.
		return a.SessionHasPermissionTo(session, model.PermissionReadChannelContent), false
	}

	return a.SessionHasPermissionToReadChannel(rctx, session, channel)
}

func (a *App) SessionHasPermissionToCategory(rctx request.CTX, session model.Session, userID, teamID, categoryId string) bool {
	if a.SessionHasPermissionTo(session, model.PermissionEditOtherUsers) {
		return true
	}
	category, err := a.GetSidebarCategory(rctx, categoryId)
	return err == nil && category != nil && category.UserId == session.UserId && category.UserId == userID && category.TeamId == teamID
}

func (a *App) SessionHasPermissionToUser(rctx request.CTX, session model.Session, userID string) bool {
	if userID == "" {
		return false
	}
	if session.IsUnrestricted() || a.SessionHasPermissionTo(session, model.PermissionManageSystem) {
		return true
	}

	if session.UserId == userID {
		return true
	}

	if !a.SessionHasPermissionTo(session, model.PermissionEditOtherUsers) {
		return false
	}

	user, err := a.GetUser(rctx, userID)
	if err != nil {
		return false
	}

	if user.IsSystemAdmin() {
		return false
	}

	return true
}

func (a *App) SessionHasPermissionToUserOrBot(rctx request.CTX, session model.Session, userID string) bool {
	if session.IsUnrestricted() {
		return true
	}

	err := a.SessionHasPermissionToManageBot(rctx, session, userID)
	if err == nil {
		return true
	}
	if err.Id == "store.sql_bot.get.missing.app_error" && err.Where == "SqlBotStore.Get" {
		if a.SessionHasPermissionToUser(rctx, session, userID) {
			return true
		}
	}
	return false
}

// HasPermissionTo, HasPermissionToTeam, and HasPermissionToChannel operate on a user ID
// without a Session (used by PluginAPI.HasPermissionTo* and background jobs). When a
// permission is registered in model.AccessControlActions, we build the user's Subject via
// BuildAccessControlSubject (user and channel attributes, empty session map) instead of
// blanket-denying every stored policy: policies on user or channel attributes evaluate
// normally, while policies requiring user.session.* fail closed because session values
// are absent.
func (a *App) HasPermissionTo(rctx request.CTX, askingUserId string, permission *model.Permission) bool {
	if askingUserId == "" {
		return false
	}
	user, err := a.GetUser(rctx, askingUserId)
	if err != nil {
		return false
	}

	if entry, registered := model.ActionForPermission(permission.Id); registered && permission.Id != model.PermissionManageSystem.Id {
		rbacAllowed, rbacErr := a.rolesGrantPermissionWithError(user.GetRoles(), permission.Id)
		return a.evaluateUserAccess(rctx, user, model.Resource{}, entry, rbacAllowed, rbacErr)
	}

	return a.RolesGrantPermission(user.GetRoles(), permission.Id)
}

func (a *App) HasPermissionToTeam(rctx request.CTX, askingUserId string, teamID string, permission *model.Permission) bool {
	if teamID == "" || askingUserId == "" {
		return false
	}

	if entry, registered := model.ActionForPermission(permission.Id); registered && permission.Id != model.PermissionManageSystem.Id {
		user, err := a.GetUser(rctx, askingUserId)
		if err != nil {
			return false
		}
		rbacAllowed, rbacErr := a.hasPermissionToTeamWithError(rctx, user, teamID, permission.Id)
		return a.evaluateUserAccess(rctx, user, model.Resource{Type: model.AccessControlPolicyTypeTeam, ID: teamID}, entry, rbacAllowed, rbacErr)
	}

	teamMember, _ := a.GetTeamMember(rctx, teamID, askingUserId)
	if teamMember != nil && teamMember.DeleteAt == 0 {
		if a.RolesGrantPermission(teamMember.GetRoles(), permission.Id) {
			return true
		}
	}
	return a.HasPermissionTo(rctx, askingUserId, permission)
}

func (a *App) hasPermissionToTeamWithError(rctx request.CTX, user *model.User, teamID string, permissionID string) (bool, *model.AppError) {
	teamMember, teamErr := a.GetTeamMember(rctx, teamID, user.Id)
	if teamErr != nil && teamErr.StatusCode != http.StatusNotFound {
		return false, teamErr
	}
	if teamMember != nil && teamMember.DeleteAt == 0 {
		granted, roleErr := a.rolesGrantPermissionWithError(teamMember.GetRoles(), permissionID)
		if roleErr != nil {
			return false, roleErr
		}
		if granted {
			return true, nil
		}
	}
	return a.rolesGrantPermissionWithError(user.GetRoles(), permissionID)
}

// HasPermissionToChannel determines if the specified user has the given permission on the provided channel.
//
// Channel-level read/write/management access policies are deliberately NOT evaluated here;
// see requireChannelReadAccess / requireChannelWriteAccess / requireChannelManagementAccess
// in channels/api4/channel.go. Permissions explicitly registered in model.AccessControlActions
// evaluate user and channel attributes with an empty session map (see HasPermissionTo).
//
// Returns:
//
//	(hasPermission, isMember)
//
// hasPermission: true if the user has the specified permission for the channel, otherwise false.
// isMember: used for auditing access without membership. True if the user is a member of the channel, otherwise false.
func (a *App) HasPermissionToChannel(rctx request.CTX, askingUserId string, channelID string, permission *model.Permission) (hasPermission bool, isMember bool) {
	if channelID == "" || askingUserId == "" {
		return false, false
	}

	if entry, registered := model.ActionForPermission(permission.Id); registered && permission.Id != model.PermissionManageSystem.Id {
		channel, chErr := a.channelForPermissionCheck(rctx, channelID)
		if chErr != nil {
			return false, false
		}
		user, userErr := a.GetUser(rctx, askingUserId)
		if userErr != nil {
			return false, false
		}
		rbacAllowed, isMember, rbacErr := a.hasPermissionToChannelWithError(rctx, user, channel, permission.Id)
		allowed := a.evaluateUserAccess(rctx, user, model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: channelID}, entry, rbacAllowed, rbacErr)
		return allowed, isMember
	}

	isMember = false

	// We call GetAllChannelMembersForUser instead of just getting
	// a single member from the DB, because it's cache backed
	// and this is a very frequent call.
	ids, err := a.Srv().Store().Channel().GetAllChannelMembersForUser(rctx, askingUserId, true, true)
	var channelRoles []string
	if err == nil {
		if roles, ok := ids[channelID]; ok {
			isMember = true
			channelRoles = strings.Fields(roles)
			if a.RolesGrantPermission(channelRoles, permission.Id) {
				return true, isMember
			}
		}
	}

	channel, appErr := a.GetChannel(rctx, channelID)
	if appErr == nil && channel.TeamId != "" {
		return a.HasPermissionToTeam(rctx, askingUserId, channel.TeamId, permission), isMember
	}

	return a.HasPermissionTo(rctx, askingUserId, permission), isMember
}

func (a *App) hasPermissionToChannelWithError(rctx request.CTX, user *model.User, channel *model.Channel, permissionID string) (bool, bool, *model.AppError) {
	isMember := false
	ids, err := a.Srv().Store().Channel().GetAllChannelMembersForUser(rctx, user.Id, true, true)
	if err != nil {
		return false, false, model.NewAppError("hasPermissionToChannelWithError", "app.channel.get_all_channels.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if roles, ok := ids[channel.Id]; ok {
		isMember = true
		granted, roleErr := a.rolesGrantPermissionWithError(strings.Fields(roles), permissionID)
		if roleErr != nil {
			return false, isMember, roleErr
		}
		if granted {
			return true, isMember, nil
		}
	}

	if channel.TeamId != "" {
		granted, teamErr := a.hasPermissionToTeamWithError(rctx, user, channel.TeamId, permissionID)
		return granted, isMember, teamErr
	}

	granted, sysErr := a.rolesGrantPermissionWithError(user.GetRoles(), permissionID)
	return granted, isMember, sysErr
}

func (a *App) evaluateUserAccess(rctx request.CTX, user *model.User, resource model.Resource, entry model.ActionEntry, rbacAllowed bool, rbacErr *model.AppError) bool {
	if rbacErr != nil {
		return false
	}
	if !rbacAllowed && !entry.Grantable {
		return false
	}
	if resource.Type == "" {
		resource.Type = entry.ResourceType
	}

	if !a.AttributeBasedAccessControlActive() {
		governed, err := a.hasStoredPolicy(rctx, entry.Name, resource)
		if err != nil || governed {
			return false
		}
		return rbacAllowed
	}

	channelID := ""
	if resource.Type == model.AccessControlPolicyTypeChannel {
		channelID = resource.ID
	}
	subject, appErr := a.BuildAccessControlSubject(rctx, user.Id, user.Roles, channelID)
	if appErr != nil {
		return false
	}

	abac, appErr := a.Srv().Channels().AccessControl.AccessEvaluation(rctx, model.AccessRequest{
		Subject:  *subject,
		Resource: resource,
		Action:   entry.Name,
	})
	if appErr != nil || abac.IsError() {
		return false
	}
	if abac.Decision && abac.IsNoPolicy() {
		return rbacAllowed
	}
	return abac.Decision
}

func (a *App) HasPermissionToUser(rctx request.CTX, askingUserId string, userID string) bool {
	if askingUserId == userID {
		return true
	}

	if a.HasPermissionTo(rctx, askingUserId, model.PermissionEditOtherUsers) {
		return true
	}

	return false
}

func (a *App) RolesGrantPermission(roleNames []string, permissionId string) bool {
	ok, _ := a.rolesGrantPermissionWithError(roleNames, permissionId)
	return ok
}

func (a *App) rolesGrantPermissionWithError(roleNames []string, permissionId string) (bool, *model.AppError) {
	roles, err := a.GetRolesByNames(roleNames)
	if err != nil {
		// This should only happen if something is very broken. We can't realistically
		// recover the situation, so deny permission and log an error.
		mlog.Error("Failed to get roles from database with role names: "+strings.Join(roleNames, ",")+" ", mlog.Err(err))
		return false, err
	}

	for _, role := range roles {
		if role.DeleteAt != 0 {
			continue
		}

		permissions := role.Permissions
		if slices.Contains(permissions, permissionId) {
			return true, nil
		}
	}

	return false, nil
}

// evaluateRBAC runs the role-based permission check for req. When RBAC does not
// grant the permission, actions registered with Grantable: true return a
// no_policy decision so ABAC can grant access; all other actions return a firm
// deny. Store or resource validation errors return an error decision so callers
// fail closed instead of treating an outage as a missing role grant.
func (a *App) evaluateRBAC(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
	s := *rctx.Session()
	var (
		hasPermission bool
		isMember      bool
		hasMemberCtx  bool
		appErr        *model.AppError
	)

	switch req.Resource.Type {
	case model.AccessControlPolicyTypeChannel:
		hasMemberCtx = true
		hasPermission, isMember, appErr = a.sessionHasPermissionToChannelWithError(rctx, s, req.Resource.ID, req.Action)
	case model.AccessControlPolicyTypeTeam:
		hasPermission, appErr = a.sessionHasPermissionToTeamWithError(s, req.Resource.ID, req.Action)
	default:
		hasPermission, appErr = a.sessionHasPermissionToWithError(s, req.Action)
	}

	if appErr != nil {
		d := model.NewErrorAccessDecision(appErr)
		if hasMemberCtx {
			d.Context[model.AccessDecisionContextKeyIsMember] = isMember
		}
		return d, appErr
	}

	var ctx map[string]any
	if hasMemberCtx {
		ctx = map[string]any{model.AccessDecisionContextKeyIsMember: isMember}
	}

	if hasPermission {
		return model.AccessDecision{Decision: true, Context: ctx}, nil
	}

	if entry, ok := model.ActionForPermission(req.Action); ok && entry.Grantable && req.Action != model.PermissionManageSystem.Id {
		d := model.NewNoPolicyAccessDecision()
		if hasMemberCtx {
			d.Context[model.AccessDecisionContextKeyIsMember] = isMember
		}
		return d, nil
	}

	return model.AccessDecision{Decision: false, Context: ctx}, nil
}

func withDecisionMembership(d model.AccessDecision, rbac model.AccessDecision) model.AccessDecision {
	isMember, ok := rbac.IsMember()
	if !ok {
		return d
	}
	ctx := make(map[string]any, len(d.Context)+1)
	maps.Copy(ctx, d.Context)
	ctx[model.AccessDecisionContextKeyIsMember] = isMember
	d.Context = ctx
	return d
}

// AccessEvaluation combines role-based permissions and attribute-based policies
// into a single access decision for the session on rctx.
func (a *App) AccessEvaluation(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
	s := *rctx.Session()
	if !s.IsUnrestricted() && req.Subject.ID != "" && req.Subject.ID != s.UserId {
		return model.AccessDecision{Decision: false}, nil
	}

	entry, registered := model.ActionForPermission(req.Action)
	if req.Action == model.PermissionManageSystem.Id {
		registered = false
	}
	if registered && req.Resource.Type == "" {
		req.Resource.Type = entry.ResourceType
	}

	rbac, appErr := a.evaluateRBAC(rctx, req)
	if appErr != nil {
		return rbac, appErr
	}
	if s.IsUnrestricted() || !rbac.Decision || !registered {
		return rbac, nil
	}

	if !a.AttributeBasedAccessControlActive() {
		governed, policyErr := a.hasStoredPolicy(rctx, entry.Name, req.Resource)
		if policyErr != nil {
			return withDecisionMembership(model.NewErrorAccessDecision(policyErr), rbac), policyErr
		}
		if governed {
			return withDecisionMembership(model.AccessDecision{Decision: false}, rbac), nil
		}
		return withDecisionMembership(model.AccessDecision{Decision: !rbac.IsNoPolicy()}, rbac), nil
	}

	ctxSubject := rctx.Subject()
	if ctxSubject == nil {
		missingErr := model.NewAppError("AccessEvaluation", "app.access_control.missing_subject.app_error", nil, "", http.StatusForbidden)
		return withDecisionMembership(model.NewErrorAccessDecision(missingErr), rbac), missingErr
	}
	if ctxSubject.ID != s.UserId {
		return withDecisionMembership(model.AccessDecision{Decision: false}, rbac), nil
	}

	req.Subject = ctxSubject.WithResourceScope(req.Subject.ResourceScopedRoles())
	req.Action = entry.Name

	abac, appErr := a.Srv().Channels().AccessControl.AccessEvaluation(rctx, req)
	if appErr != nil {
		return withDecisionMembership(model.NewErrorAccessDecision(appErr), rbac), appErr
	}
	if !(abac.Decision && abac.IsNoPolicy()) {
		return withDecisionMembership(abac, rbac), nil
	}

	return withDecisionMembership(model.AccessDecision{Decision: !rbac.IsNoPolicy()}, rbac), nil
}

// SessionHasPermissionToManageBot returns nil if the session has access to manage the given bot.
// This function deviates from other authorization checks in returning an error instead of just
// a boolean, allowing the permission failure to be exposed with more granularity.
func (a *App) SessionHasPermissionToManageBot(rctx request.CTX, session model.Session, botUserId string) *model.AppError {
	existingBot, err := a.GetBot(rctx, botUserId, true)
	if err != nil {
		return err
	}
	if session.IsUnrestricted() {
		return nil
	}

	if existingBot.OwnerId == session.UserId {
		if !a.SessionHasPermissionTo(session, model.PermissionManageBots) {
			if !a.SessionHasPermissionTo(session, model.PermissionReadBots) {
				// If the user doesn't have permission to read bots, pretend as if
				// the bot doesn't exist at all.
				return model.MakeBotNotFoundError("permissions", botUserId)
			}
			return model.MakePermissionError(&session, []*model.Permission{model.PermissionManageBots})
		}
	} else {
		if !a.SessionHasPermissionTo(session, model.PermissionManageOthersBots) {
			if !a.SessionHasPermissionTo(session, model.PermissionReadOthersBots) {
				// If the user doesn't have permission to read others' bots,
				// pretend as if the bot doesn't exist at all.
				return model.MakeBotNotFoundError("permissions", botUserId)
			}
			return model.MakePermissionError(&session, []*model.Permission{model.PermissionManageOthersBots})
		}
	}

	return nil
}

// SessionHasPermissionToReadChannel checks whether the given session has permission
// to read the specified channel.
//
// Returns:
//
//	(hasPermission, isMember)
//
// hasPermission: true if the user has permission to read the channel, false otherwise
// isMember: used for auditing access without membership. True if the user is a member of the channel, false otherwise
func (a *App) SessionHasPermissionToReadChannel(rctx request.CTX, session model.Session, channel *model.Channel) (hasPermission bool, isMember bool) {
	hasPermission, isMember = a.SessionHasPermissionToReadChannelRBACOnly(rctx, session, channel)
	return hasPermission && a.EnforceChannelReadAccess(rctx, session.UserId, channel), isMember
}

func (a *App) SessionHasPermissionToReadChannelRBACOnly(rctx request.CTX, session model.Session, channel *model.Channel) (hasPermission bool, isMember bool) {
	if session.IsUnrestricted() {
		return true, false
	}

	return a.HasPermissionToReadChannelRBACOnly(rctx, session.UserId, channel)
}

// HasPermissionToReadChannel determines if the specified user has permission to read the given channel.
//
// Returns:
//
//	(hasPermission, isMember)
//
// hasPermission: true if the user has permission to read the channel, false otherwise
// isMember: used for auditing access without membership. True if the user is a member of the channel, false otherwise
func (a *App) HasPermissionToReadChannel(rctx request.CTX, userID string, channel *model.Channel) (hasPermission bool, isMember bool) {
	hasPermission, isMember = a.HasPermissionToReadChannelRBACOnly(rctx, userID, channel)
	// Suppression helper: deliberately non-recording, see EnforceChannelReadAccess.
	return hasPermission && a.HasChannelReadAccess(rctx, userID, channel), isMember
}

func (a *App) HasPermissionToReadChannelRBACOnly(rctx request.CTX, userID string, channel *model.Channel) (hasPermission bool, isMember bool) {
	if ok, member := a.HasPermissionToChannel(rctx, userID, channel.Id, model.PermissionReadChannelContent); ok {
		return true, member
	}

	if (channel.Type == model.ChannelTypeOpen || channel.Type == model.ChannelTypeOpenBoard) && !*a.Config().ComplianceSettings.Enable {
		return a.HasPermissionToTeam(rctx, userID, channel.TeamId, model.PermissionReadPublicChannel), false
	}

	return false, false
}

// HasPermissionToResolveChannelMention determines whether the specified user may have a
// ~channel mention resolved to its display name and link.
//
// Unlike HasPermissionToReadChannel, this exposes only the public channel NAME and link —
// never post/file content — so it is intentionally INDEPENDENT of ComplianceSettings.
// A public channel name is already discoverable within its team via browse/search/autocomplete,
// and following the link still requires joining the channel (which creates the compliance trail).
//
// Private/DM/GM channels resolve only for members (via the content-read check). Public channels
// on a team the user does not belong to stay unresolved, preventing cross-team disclosure.
func (a *App) HasPermissionToResolveChannelMention(rctx request.CTX, userID string, channel *model.Channel) bool {
	// Suppression helper: deliberately non-recording, see EnforceChannelReadAccess.
	return a.hasPermissionToResolveChannelMentionRBAC(rctx, userID, channel) &&
		a.HasChannelReadAccess(rctx, userID, channel)
}

func (a *App) hasPermissionToResolveChannelMentionRBAC(rctx request.CTX, userID string, channel *model.Channel) bool {
	if ok, _ := a.HasPermissionToChannel(rctx, userID, channel.Id, model.PermissionReadChannelContent); ok {
		return true
	}

	if channel.Type == model.ChannelTypeOpen || channel.Type == model.ChannelTypeOpenBoard {
		return a.HasPermissionToTeam(rctx, userID, channel.TeamId, model.PermissionReadPublicChannel)
	}

	return false
}

func (a *App) HasPermissionToChannelMemberCount(rctx request.CTX, userID string, channel *model.Channel) bool {
	return a.hasPermissionToChannelMemberCountRBAC(rctx, userID, channel) &&
		a.EnforceChannelReadAccess(rctx, userID, channel)
}

func (a *App) hasPermissionToChannelMemberCountRBAC(rctx request.CTX, userID string, channel *model.Channel) bool {
	if ok, _ := a.HasPermissionToChannel(rctx, userID, channel.Id, model.PermissionReadChannelContent); ok {
		return true
	}

	if channel.Type == model.ChannelTypeOpen || channel.Type == model.ChannelTypeOpenBoard {
		return a.HasPermissionToTeam(rctx, userID, channel.TeamId, model.PermissionListTeamChannels)
	}

	return false
}

// SessionHasPermissionToEditPropertyField checks if the session has permission to edit the field definition.
// Returns false if the field is nil, protected on an unmigrated field, or if the field carries no permission
// configuration at all (an unmigrated field with neither Permissions nor PermissionField set).
func (a *App) SessionHasPermissionToEditPropertyField(rctx request.CTX, session model.Session, field *model.PropertyField) bool {
	return a.SessionPropertyFieldEditBasis(rctx, session, field).Allowed
}

// SessionPropertyFieldEditBasis decides the same question as
// SessionHasPermissionToEditPropertyField, returning the full basis so a
// caller that also audits the write can record it directly instead of
// re-deriving it afterwards.
func (a *App) SessionPropertyFieldEditBasis(rctx request.CTX, session model.Session, field *model.PropertyField) PropertyPermissionBasis {
	basis := PropertyPermissionBasis{
		Action:     model.PropertyActionFieldWrite,
		CallerType: model.PropertyOwnerTypeUser,
		CallerID:   session.UserId,
	}
	if field == nil {
		return basis
	}
	// Protected denies unconditionally only on an unmigrated field: once
	// converted, the cutover mapping has already encoded an equivalent
	// restriction, and Protected's bool value on that field is inert.
	if field.Protected && field.Permissions == nil {
		return basis
	}
	if field.Permissions == nil && field.PermissionField == nil {
		return basis
	}
	if session.IsUnrestricted() {
		// Bypasses the decision itself: a local-mode session has no user
		// identity to resolve a tier or grant against.
		basis.Unrestricted = true
		basis.Allowed = true
		return basis
	}
	return a.decidePropertyFieldPermission(rctx, session.UserId, field, model.PropertyActionFieldWrite, "")
}

// SessionHasPermissionToSetPropertyFieldValues checks if the session has
// permission to set the given value on the field. The valueTargetID is the
// specific object the value is attached to (the channel/post/user/team ID
// for that ObjectType); admin and member levels are evaluated against it.
// Returns false if the field is nil or if the field carries no permission
// configuration at all (an unmigrated field with neither Permissions nor
// PermissionValues set).
func (a *App) SessionHasPermissionToSetPropertyFieldValues(rctx request.CTX, session model.Session, field *model.PropertyField, valueTargetID string) bool {
	if field == nil {
		return false
	}
	if field.Permissions == nil && field.PermissionValues == nil {
		return false
	}
	if session.IsUnrestricted() {
		return true
	}
	return a.decidePropertyFieldPermission(rctx, session.UserId, field, model.PropertyActionValueWrite, valueTargetID).Allowed
}

// SessionHasPermissionToManagePropertyFieldOptions checks if the session has permission to manage field options.
// Returns false if the field is nil or if the field carries no permission configuration at all (an unmigrated
// field with neither Permissions nor PermissionOptions set).
func (a *App) SessionHasPermissionToManagePropertyFieldOptions(rctx request.CTX, session model.Session, field *model.PropertyField) bool {
	return a.SessionPropertyFieldOptionsBasis(rctx, session, field).Allowed
}

// SessionPropertyFieldOptionsBasis decides the same question as
// SessionHasPermissionToManagePropertyFieldOptions, returning the full basis
// so a caller that also audits the write can record it directly instead of
// re-deriving it afterwards.
func (a *App) SessionPropertyFieldOptionsBasis(rctx request.CTX, session model.Session, field *model.PropertyField) PropertyPermissionBasis {
	basis := PropertyPermissionBasis{
		Action:     model.PropertyActionOptionWrite,
		CallerType: model.PropertyOwnerTypeUser,
		CallerID:   session.UserId,
	}
	if field == nil {
		return basis
	}
	if field.Permissions == nil && field.PermissionOptions == nil {
		return basis
	}
	if session.IsUnrestricted() {
		basis.Unrestricted = true
		basis.Allowed = true
		return basis
	}
	return a.decidePropertyFieldPermission(rctx, session.UserId, field, model.PropertyActionOptionWrite, "")
}

// HasPermissionToEditPropertyField checks if the user has permission to edit the field definition.
// Returns false if the field is nil or userID is empty.
func (a *App) HasPermissionToEditPropertyField(rctx request.CTX, userID string, field *model.PropertyField) bool {
	if field == nil || userID == "" {
		return false
	}
	return a.decidePropertyFieldPermission(rctx, userID, field, model.PropertyActionFieldWrite, "").Allowed
}

// HasPermissionToSetPropertyFieldValues checks if the user has permission to
// set the given value on the field. The valueTargetID is the specific object
// the value is attached to (the channel/post/user/team ID for that
// ObjectType); admin and member levels are evaluated against it.
// Returns false if the field is nil or userID is empty.
func (a *App) HasPermissionToSetPropertyFieldValues(rctx request.CTX, userID string, field *model.PropertyField, valueTargetID string) bool {
	if field == nil || userID == "" {
		return false
	}
	return a.decidePropertyFieldPermission(rctx, userID, field, model.PropertyActionValueWrite, valueTargetID).Allowed
}

// HasPermissionToManagePropertyFieldOptions checks if the user has permission to manage field options.
// Returns false if the field is nil or userID is empty.
func (a *App) HasPermissionToManagePropertyFieldOptions(rctx request.CTX, userID string, field *model.PropertyField) bool {
	if field == nil || userID == "" {
		return false
	}
	return a.decidePropertyFieldPermission(rctx, userID, field, model.PropertyActionOptionWrite, "").Allowed
}

// SessionHasPermissionToAdministerPropertyFieldScope reports whether the session
// administers the scope the field is attached to: manage_system for system
// targets, manage_team for team targets, and channel-property admin for channel
// targets — see hasChannelPropertyAdmin, which resolves DMs and group channels
// to non-guest membership.
//
// This is the same resolution as PermissionLevelAdmin, and delegates to it
// rather than restating the cascade, so "who may configure a field's permission
// levels" and "who the admin level grants" cannot drift apart.
//
// Returns false for a nil or protected field.
func (a *App) SessionHasPermissionToAdministerPropertyFieldScope(rctx request.CTX, session model.Session, field *model.PropertyField) bool {
	if field == nil || field.Protected {
		return false
	}
	return a.hasPropertyFieldPermissionLevel(rctx, session.UserId, field, model.PermissionLevelAdmin)
}

// hasChannelPropertyAdmin reports whether the user administers a channel for
// property purposes: manage_channel_roles normally, or non-guest membership on
// a DM/GM. A DM/GM has no channel-admin tier and cannot acquire one — its
// member rows are only ever SchemeUser/SchemeGuest, and with no TeamId there is
// no team scheme to inherit from — so its participants are its administrators,
// matching how header edits and channel bookmarks are gated there.
//
// Guests are excluded. Administering a field is a write capability — it gates
// editing and deleting the field and managing its options. Guests keep read
// access through the member level.
func (a *App) hasChannelPropertyAdmin(rctx request.CTX, userID, channelID string) bool {
	if hasPermission, _ := a.HasPermissionToChannel(rctx, userID, channelID, model.PermissionManageChannelRoles); hasPermission {
		return true
	}

	channel, appErr := a.GetChannel(rctx, channelID)
	if appErr != nil {
		return false
	}
	if channel.Type != model.ChannelTypeDirect && channel.Type != model.ChannelTypeGroup {
		return false
	}

	if _, isMember := a.HasPermissionToChannel(rctx, userID, channelID, model.PermissionReadChannel); !isMember {
		return false
	}

	user, appErr := a.GetUser(rctx, userID)
	if appErr != nil {
		return false
	}
	return !user.IsGuest()
}

// hasPropertyFieldPermissionLevel checks if the user has the specified permission level for the field.
// "admin" resolves against the field's target: manage_system on system targets,
// manage_team on team targets, and channel-property admin on channel targets —
// manage_channel_roles, or non-guest membership on a DM/GM, see hasChannelPropertyAdmin.
// That is the permission the corresponding built-in admin role grants. Note this
// is a stricter check than hasTargetAccess (which uses manage_*_channel_properties
// for channel writes): hasTargetAccess is the outer "may write anything here"
// gate, and PermissionLevelAdmin is the inner "is a channel admin" tier above it.
func (a *App) hasPropertyFieldPermissionLevel(rctx request.CTX, userID string, field *model.PropertyField, level model.PermissionLevel) bool {
	switch level {
	case model.PermissionLevelNone:
		return false
	case model.PermissionLevelEveryone:
		return true
	case model.PermissionLevelSysadmin:
		return a.HasPermissionTo(rctx, userID, model.PermissionManageSystem)
	case model.PermissionLevelMember:
		return a.hasPropertyFieldScopeAccess(rctx, userID, field)
	case model.PermissionLevelAdmin:
		switch field.TargetType {
		case string(model.PropertyFieldTargetLevelSystem):
			return a.HasPermissionTo(rctx, userID, model.PermissionManageSystem)
		case string(model.PropertyFieldTargetLevelTeam):
			return a.HasPermissionToTeam(rctx, userID, field.TargetID, model.PermissionManageTeam)
		case string(model.PropertyFieldTargetLevelChannel):
			return a.hasChannelPropertyAdmin(rctx, userID, field.TargetID)
		}
	case model.PermissionLevelCreator:
		// The entity gated here is the field definition itself, so its creator
		// is CreatedBy — not the creator of whatever the field is scoped to.
		//
		// Creating a field earns no standing to keep editing it after losing
		// access to the scope it lives in, so the creator arm narrows the member
		// arm rather than sitting beside it.
		if field.CreatedBy != "" && field.CreatedBy == userID &&
			a.hasPropertyFieldScopeAccess(rctx, userID, field) {
			return true
		}
		// Falls back to the admin arm above rather than restating the
		// per-TargetType cascade. Terminates: the admin case never recurses.
		return a.hasPropertyFieldPermissionLevel(rctx, userID, field, model.PermissionLevelAdmin)
	}
	return false
}

// hasPropertyFieldValuePermissionLevel evaluates a permission level against
// the value's specific target rather than the field's target. The "admin"
// and "member" levels dispatch on field.ObjectType against valueTargetID —
// so a value on a channel-object field is gated by the user's role on that
// channel, regardless of how the field itself is scoped. "sysadmin" and
// "none" behave identically to the field-level dispatch.
//
// An empty valueTargetID on a channel or post field asks about every object
// the field's values hang off at once, as deleting all of a field's values
// does. There is no single object to measure admin, creator or member
// against, so those levels admit only a sysadmin, who passes each of them on
// any channel or post; anyone else is refused. A non-empty valueTargetID is
// always judged against that object.
func (a *App) hasPropertyFieldValuePermissionLevel(rctx request.CTX, userID string, field *model.PropertyField, valueTargetID string, level model.PermissionLevel) bool {
	if valueTargetID == "" &&
		(field.ObjectType == model.PropertyFieldObjectTypeChannel || field.ObjectType == model.PropertyFieldObjectTypePost) {
		switch level {
		case model.PermissionLevelAdmin, model.PermissionLevelCreator, model.PermissionLevelMember:
			return a.HasPermissionTo(rctx, userID, model.PermissionManageSystem)
		}
	}

	switch level {
	case model.PermissionLevelSysadmin:
		return a.HasPermissionTo(rctx, userID, model.PermissionManageSystem)
	case model.PermissionLevelAdmin:
		return a.hasPropertyFieldValueAdmin(rctx, userID, field, valueTargetID)
	case model.PermissionLevelCreator:
		return a.hasPropertyFieldValueCreator(rctx, userID, field, valueTargetID)
	case model.PermissionLevelMember:
		return a.hasPropertyFieldValueScopeAccess(rctx, userID, field, valueTargetID)
	case model.PermissionLevelEveryone:
		return true
	case model.PermissionLevelNone:
		return false
	}
	return false
}

// hasPropertyFieldValueAdmin reports whether the user administers the
// value's target. For channel/post-object fields, this is channel-property
// admin on the value's channel (or the post's channel) — manage_channel_roles,
// or non-guest membership on a DM/GM, see hasChannelPropertyAdmin.
// For user/system/template fields the value's target has no admin concept,
// so the check defers to the field's TargetType (sysadmin / team admin /
// channel admin) via the field-level dispatch.
func (a *App) hasPropertyFieldValueAdmin(rctx request.CTX, userID string, field *model.PropertyField, valueTargetID string) bool {
	switch field.ObjectType {
	case model.PropertyFieldObjectTypeChannel:
		return a.hasChannelPropertyAdmin(rctx, userID, valueTargetID)
	case model.PropertyFieldObjectTypePost:
		post, err := a.Srv().Store().Post().GetSingle(rctx, valueTargetID, false)
		if err != nil {
			rctx.Logger().Warn("Failed to look up post for property value admin check",
				mlog.String("post_id", valueTargetID),
				mlog.String("user_id", userID),
				mlog.String("field_id", field.ID),
				mlog.Err(err),
			)
			return false
		}
		return a.hasChannelPropertyAdmin(rctx, userID, post.ChannelId)
	case model.PropertyFieldObjectTypeUser,
		model.PropertyFieldObjectTypeSystem,
		model.PropertyFieldObjectTypeTemplate:
		return a.hasPropertyFieldPermissionLevel(rctx, userID, field, model.PermissionLevelAdmin)
	}
	return false
}

// hasPropertyFieldValueCreator reports whether the user created the value's
// target object, or otherwise administers it. Only post- and channel-object
// fields reach here; model validation rejects PermissionLevelCreator on every
// other object type. The creator arm is checked first so an author tagging
// their own post resolves with a single store read and no role evaluation.
func (a *App) hasPropertyFieldValueCreator(rctx request.CTX, userID string, field *model.PropertyField, valueTargetID string) bool {
	// Each arm ends itself rather than falling out of the switch. A lookup
	// failure returns false instead of deferring to the admin arm: if the
	// target cannot be read here, the admin arm cannot resolve it either, so
	// continuing would only buy a second failed lookup and a second warning.
	// Every arm that does not match the creator must end in the admin call —
	// a new object type that omits it is creator-only, not creator-or-admin.
	switch field.ObjectType {
	case model.PropertyFieldObjectTypePost:
		post, err := a.Srv().Store().Post().GetSingle(rctx, valueTargetID, false)
		if err != nil {
			rctx.Logger().Warn("Failed to look up post for property value creator check",
				mlog.String("post_id", valueTargetID),
				mlog.String("user_id", userID),
				mlog.String("field_id", field.ID),
				mlog.Err(err),
			)
			return false
		}
		if post.UserId != "" && post.UserId == userID {
			return true
		}
		return a.hasPropertyFieldValueAdmin(rctx, userID, field, valueTargetID)
	case model.PropertyFieldObjectTypeChannel:
		channel, appErr := a.GetChannel(rctx, valueTargetID)
		if appErr != nil {
			rctx.Logger().Warn("Failed to look up channel for property value creator check",
				mlog.String("channel_id", valueTargetID),
				mlog.String("user_id", userID),
				mlog.String("field_id", field.ID),
				mlog.Err(appErr),
			)
			return false
		}
		// Group channels carry no CreatorId, so an empty userID must never
		// match it. Direct channels DO have one: the store stamps the
		// initiating user.
		if channel.CreatorId != "" && channel.CreatorId == userID {
			return true
		}
		return a.hasPropertyFieldValueAdmin(rctx, userID, field, valueTargetID)
	default:
		// Unreachable via validated fields. Deny rather than deferring to the
		// admin arm, so a future object type must opt in consciously.
		return false
	}
}

// hasPropertyFieldValueScopeAccess reports whether the user can write the
// value's target as a regular member. For channel-object fields this is
// membership in the value's channel — including a DM or GM, where
// participation is the membership. For post-object fields this is
// membership in the post's channel — any channel member can set values on
// any post in that channel. Both are checked via HasPermissionToChannel so
// sysadmins and team admins cascade through. User/system/template fields
// have no per-object membership and defer to the field's TargetType-based scope.
//
// This is the generic default. Restrictions that apply to one property group
// only — such as the access_control group refusing hand-written values on a
// DM or GM — live in that group's PropertyHook, not here.
func (a *App) hasPropertyFieldValueScopeAccess(rctx request.CTX, userID string, field *model.PropertyField, valueTargetID string) bool {
	switch field.ObjectType {
	case model.PropertyFieldObjectTypeChannel:
		ok, _ := a.HasPermissionToChannel(rctx, userID, valueTargetID, model.PermissionReadChannel)
		return ok
	case model.PropertyFieldObjectTypePost:
		post, err := a.Srv().Store().Post().GetSingle(rctx, valueTargetID, false)
		if err != nil {
			rctx.Logger().Warn("Failed to look up post for property value scope check",
				mlog.String("post_id", valueTargetID),
				mlog.String("user_id", userID),
				mlog.String("field_id", field.ID),
				mlog.Err(err),
			)
			return false
		}
		ok, _ := a.HasPermissionToChannel(rctx, userID, post.ChannelId, model.PermissionReadChannel)
		return ok
	case model.PropertyFieldObjectTypeUser,
		model.PropertyFieldObjectTypeSystem,
		model.PropertyFieldObjectTypeTemplate:
		return a.hasPropertyFieldScopeAccess(rctx, userID, field)
	}
	return false
}

// hasPropertyFieldScopeAccess checks if the user has access to the property
// field's scope. System-level properties are open to any authenticated user.
// Team- and channel-level properties go through HasPermissionToTeam /
// HasPermissionToChannel so sysadmins (and team-admins for channel scopes)
// cascade through — matching the value-level scope check.
func (a *App) hasPropertyFieldScopeAccess(rctx request.CTX, userID string, field *model.PropertyField) bool {
	switch field.TargetType {
	case string(model.PropertyFieldTargetLevelSystem):
		return true
	case string(model.PropertyFieldTargetLevelTeam):
		return a.HasPermissionToTeam(rctx, userID, field.TargetID, model.PermissionViewTeam)
	case string(model.PropertyFieldTargetLevelChannel):
		ok, _ := a.HasPermissionToChannel(rctx, userID, field.TargetID, model.PermissionReadChannel)
		return ok
	}
	return false
}

// HasPermissionToChannelAction evaluates whether the user is allowed to perform
// the given permission action against a channel, based on ABAC policies. The
// action is passed through to the PDP untouched, so this serves every action
// evaluated with a channel resource — the file actions, create_burn_on_read_post,
// and any added later.
// Returns true if allowed (or if ABAC is not active), false if denied.
func (a *App) HasPermissionToChannelAction(rctx request.CTX, userID string, roles string, channelID string, action string) bool {
	acs := a.Srv().Channels().AccessControl
	if acs == nil {
		return true
	}

	if !*a.Config().AccessControlSettings.EnableAttributeBasedAccessControl {
		return true
	}

	if !a.Config().FeatureFlags.PermissionPolicies {
		return true
	}

	var subject *model.Subject
	var appErr *model.AppError
	if rctx.Session().UserId == userID {
		subject, appErr = a.BuildAccessControlSubjectForSession(rctx, channelID)
	} else {
		subject, appErr = a.BuildAccessControlSubject(rctx, userID, roles, channelID)
	}
	if appErr != nil {
		rctx.Logger().Info("Failed to build ABAC subject for channel action evaluation",
			mlog.String("user_id", userID),
			mlog.String("action", action),
			mlog.Err(appErr),
		)
		return false
	}

	decision, evalErr := acs.AccessEvaluation(rctx, model.AccessRequest{
		Subject: *subject,
		Resource: model.Resource{
			Type: model.AccessControlPolicyTypeChannel,
			ID:   channelID,
		},
		Action: action,
	})
	if evalErr != nil {
		rctx.Logger().Debug("ABAC channel action evaluation failed, denying by default",
			mlog.String("user_id", userID),
			mlog.String("action", action),
			mlog.String("channel_id", channelID),
			mlog.Err(evalErr),
		)
		return false
	}

	return decision.Decision
}
