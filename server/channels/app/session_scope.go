// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// SessionScopeTarget is the object a permission check is about. Set at most one
// of the fields; an empty target is a system-wide check.
type SessionScopeTarget struct {
	TeamID    string
	ChannelID string
	Channel   *model.Channel
	PostID    string
}

// EvaluateSessionScope is the single scope decision shared by every permission
// check. scoped is false for an unscoped session, in which case the caller
// applies its normal rules. For a scoped session allowed is final: roles,
// memberships and ABAC must not override a denial.
//
// A scoped session may use a permission only if the scope holds it, and only
// on a channel in the scope (see model.SessionScopeAllowsChannel), or for
// view_team/list_team_channels, on a team a public-channel grant covers (see
// model.SessionScopeGrantsTeamPublicChannels) or holding a channel the scope
// lists by ID. Write permissions follow scopeAllowsWrite. Everything else,
// including every system-wide check, is denied.
func (a *App) EvaluateSessionScope(rctx request.CTX, session *model.Session, permissionID string, target SessionScopeTarget) (scoped bool, allowed bool) {
	if session == nil {
		return false, false
	}
	scope, scoped := session.Scope()
	if !scoped {
		return false, false
	}
	if model.IsSessionScopeWritePermission(permissionID) {
		return true, a.scopeAllowsWrite(rctx, session, scope, permissionID, target)
	}
	if !slices.Contains(model.ScopeReadPermissions, permissionID) || !scope.HasPermission(permissionID) {
		return true, false
	}

	switch {
	case target.Channel != nil, target.ChannelID != "", target.PostID != "":
		channel := a.sessionScopeTargetChannel(rctx, target)
		return true, a.ScopeAllowsChannel(rctx, scope, channel) && a.HasChannelReadAccess(rctx, session.UserId, channel)
	case target.TeamID != "":
		if permissionID != model.PermissionViewTeam.Id && permissionID != model.PermissionListTeamChannels.Id {
			return true, false
		}
		team, appErr := a.GetTeam(target.TeamID)
		if appErr != nil {
			return true, false
		}
		if team.DeleteAt != 0 || team.PolicyEnforced {
			return true, false
		}
		return true, model.SessionScopeGrantsTeamPublicChannels(scope, team, a.sessionScopeLimits(rctx)) || a.scopeListsChannelOnTeam(rctx, scope, team.Id)
	}

	return true, false
}

// sessionScopeTargetChannel returns the channel a channel or post target is
// about, or nil if there is none or it can't be loaded.
func (a *App) sessionScopeTargetChannel(rctx request.CTX, target SessionScopeTarget) *model.Channel {
	switch {
	case target.Channel != nil:
		return target.Channel
	case target.ChannelID != "":
		channel, appErr := a.GetChannel(rctx, target.ChannelID)
		if appErr != nil {
			return nil
		}
		return channel
	case target.PostID != "":
		channel, err := a.Srv().Store().Channel().GetForPost(target.PostID)
		if err != nil {
			return nil
		}
		return channel
	}
	return nil
}

// scopeAllowsWrite allows a write permission only if the scope grants it, the
// target is a channel the scope lists for writes and can read, and the
// session's user holds the permission on that channel without the scope. The
// write grant narrows the user's own permissions and never adds to them.
func (a *App) scopeAllowsWrite(rctx request.CTX, session *model.Session, scope *model.SessionScope, permissionID string, target SessionScopeTarget) bool {
	if !scope.HasWritePermission(permissionID) {
		return false
	}
	channel := a.sessionScopeTargetChannel(rctx, target)
	if channel == nil || !scope.ListsWriteChannel(channel.Id) || !a.ScopeAllowsChannel(rctx, scope, channel) || !a.HasChannelReadAccess(rctx, session.UserId, channel) {
		return false
	}

	unscoped := session.DeepCopy()
	delete(unscoped.Props, model.SessionPropScope)
	unscoped.Local = false
	permission := &model.Permission{Id: permissionID}
	if ok, _ := a.sessionHasPermissionToChannelRBAC(rctx, *unscoped, channel, permission); !ok {
		return false
	}
	if isChannelWritePermission(permission) {
		return a.EnforceChannelWriteAccess(rctx, session.UserId, channel)
	}
	return a.EnforceChannelManagementAccess(rctx, session.UserId, channel)
}

// sessionScopeLimits returns the server settings that turn a scope's
// public-channel grants off. Failing to read the system user role turns the
// open-team grant off.
func (a *App) sessionScopeLimits(rctx request.CTX) model.SessionScopeLimits {
	limits := model.SessionScopeLimits{ComplianceMode: *a.Config().ComplianceSettings.Enable}
	if limits.ComplianceMode {
		return limits
	}
	role, err := a.Srv().Store().Role().GetByName(rctx, model.SystemUserRoleId)
	if err != nil {
		rctx.Logger().Warn("Failed to get the system user role for a session scope check", mlog.Err(err))
		limits.UsersCannotJoinOpenTeams = true
		return limits
	}
	limits.UsersCannotJoinOpenTeams = !slices.Contains(role.Permissions, model.PermissionJoinPublicTeams.Id)
	return limits
}

// scopeListedChannels returns the channels the scope lists by ID that are in
// scope.
func (a *App) scopeListedChannels(rctx request.CTX, scope *model.SessionScope) []*model.Channel {
	listed, err := a.getScopeListedChannels(rctx, scope)
	if err != nil {
		rctx.Logger().Warn("Failed to get the channels listed by a session scope", mlog.Err(err))
		return nil
	}
	return listed
}

// getScopeListedChannels is scopeListedChannels for callers that need to tell a
// failed lookup from an empty list. Channels that don't exist are not an error.
func (a *App) getScopeListedChannels(rctx request.CTX, scope *model.SessionScope) ([]*model.Channel, error) {
	if len(scope.Resources.ChannelIDs) == 0 {
		return nil, nil
	}
	channels, appErr := a.GetChannels(rctx, scope.Resources.ChannelIDs)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		return nil, appErr
	}
	teamsByID, err := a.teamsByIDForChannels(channels)
	if err != nil {
		return nil, err
	}
	listed := make([]*model.Channel, 0, len(channels))
	for _, channel := range channels {
		if model.SessionScopeAllowsChannel(scope, channel, teamsByID[channel.TeamId], model.SessionScopeLimits{}) {
			listed = append(listed, channel)
		}
	}
	return listed, nil
}

func (a *App) teamsByIDForChannels(channels []*model.Channel) (map[string]*model.Team, error) {
	teamIDs := make([]string, 0, len(channels))
	for _, ch := range channels {
		if ch.TeamId != "" && !slices.Contains(teamIDs, ch.TeamId) {
			teamIDs = append(teamIDs, ch.TeamId)
		}
	}
	if len(teamIDs) == 0 {
		return nil, nil
	}
	teams, err := a.Srv().Store().Team().GetMany(teamIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*model.Team, len(teams))
	for _, team := range teams {
		byID[team.Id] = team
	}
	return byID, nil
}

// scopeListsChannelOnTeam reports whether the scope lists, by ID, an in-scope
// channel on the team, which makes the team itself visible to the session.
func (a *App) scopeListsChannelOnTeam(rctx request.CTX, scope *model.SessionScope, teamID string) bool {
	return slices.ContainsFunc(a.scopeListedChannels(rctx, scope), func(channel *model.Channel) bool {
		return channel.TeamId == teamID
	})
}

// ScopeAllowsChannel reports whether channel is in scope, loading the channel's
// team (to enforce team deletion and policy checks) and loading server limits
// only when a public-channel grant needs them.
func (a *App) ScopeAllowsChannel(rctx request.CTX, scope *model.SessionScope, channel *model.Channel) bool {
	if scope == nil || channel == nil {
		return false
	}

	var team *model.Team
	if channel.TeamId != "" {
		var appErr *model.AppError
		team, appErr = a.GetTeam(channel.TeamId)
		if appErr != nil {
			rctx.Logger().Debug("Failed to get team for session scope check", mlog.String("team_id", channel.TeamId), mlog.Err(appErr))
			return false
		}
	}

	var limits model.SessionScopeLimits
	publicGrant := scope.Resources.OpenTeamPublicChannels || slices.Contains(scope.Resources.PublicChannelTeamIDs, channel.TeamId)
	if publicGrant && channel.Type == model.ChannelTypeOpen && !scope.ListsChannel(channel.Id) {
		limits = a.sessionScopeLimits(rctx)
	}

	return model.SessionScopeAllowsChannel(scope, channel, team, limits)
}

// sessionScopeDecision is EvaluateSessionScope for callers without a request
// context.
func (a *App) sessionScopeDecision(session *model.Session, permissionID string, target SessionScopeTarget) (scoped bool, allowed bool) {
	if !session.IsScoped() {
		return false, false
	}
	return a.EvaluateSessionScope(request.EmptyContext(a.Log()), session, permissionID, target)
}

// requestScopeDecision applies the request session's scope to a check made by
// user ID, when that user is the session's own user. This keeps user-based
// helpers called during a scoped request from reading past the scope.
func (a *App) requestScopeDecision(rctx request.CTX, userID string, permissionID string, target SessionScopeTarget) (scoped bool, allowed bool) {
	session := requestScopedSession(rctx, userID)
	if session == nil {
		return false, false
	}
	return a.EvaluateSessionScope(rctx, session, permissionID, target)
}

// requestScopedSession returns the request's session if it is scoped and
// belongs to userID, or nil otherwise.
func requestScopedSession(rctx request.CTX, userID string) *model.Session {
	if rctx == nil {
		return nil
	}
	session := rctx.Session()
	if session == nil || session.UserId == "" || session.UserId != userID || !session.IsScoped() {
		return nil
	}
	return session
}

// scopedViewUsersRestrictions limits the users a scoped session can see, when
// the user can't see everyone, to members of the teams it is on and can view
// under the scope, and members of the in-scope channels the scope lists. Its
// other memberships, such as DMs, don't count.
func (a *App) scopedViewUsersRestrictions(rctx request.CTX, session *model.Session, teamIDs []string) *model.ViewUsersRestrictions {
	restrictions := &model.ViewUsersRestrictions{Teams: []string{}, Channels: []string{}}
	for _, teamID := range teamIDs {
		if _, allowed := a.EvaluateSessionScope(rctx, session, model.PermissionViewTeam.Id, SessionScopeTarget{TeamID: teamID}); allowed {
			restrictions.Teams = append(restrictions.Teams, teamID)
		}
	}

	scope, _ := session.Scope()
	if scope.HasPermission(model.PermissionReadChannel.Id) {
		for _, channel := range a.scopeListedChannels(rctx, scope) {
			restrictions.Channels = append(restrictions.Channels, channel.Id)
		}
	}
	return restrictions
}

// CreateScopedSession creates a scoped session described by req on behalf of
// the plugin pluginID. It is the only way to create a scoped session.
// A nil req is rejected before auditing so plugins can probe server support
// without emitting spurious audit failures on every startup.
func (a *App) CreateScopedSession(rctx request.CTX, pluginID string, req *model.CreateScopedSessionRequest) (session *model.Session, err error) {
	if req == nil {
		return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.scope_missing.app_error", nil, "", http.StatusBadRequest)
	}

	userID, scope, expiresAt := req.UserID, req.Scope, req.ExpiresAt

	auditRec := a.MakeAuditRecord(rctx, model.AuditEventCreateScopedSession, model.AuditStatusFail)
	defer func() {
		a.LogAuditRec(rctx, auditRec, err)
	}()
	model.AddEventParameterToAuditRec(auditRec, "user_id", userID)
	model.AddEventParameterToAuditRec(auditRec, "expires_at", expiresAt)
	auditRec.AddMeta(model.AuditKeyCreatedByPluginID, pluginID)

	if scope == nil {
		return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.scope_missing.app_error", nil, "", http.StatusBadRequest)
	}

	scopeCopy := *scope
	scopeCopy.CreatedByPluginID = pluginID
	auditRec.AddMeta(model.AuditKeyOnBehalfOfUserID, scopeCopy.OnBehalfOfUserID)
	model.AddEventParameterToAuditRec(auditRec, "channel_ids", scopeCopy.Resources.ChannelIDs)
	model.AddEventParameterToAuditRec(auditRec, "open_team_public_channels", scopeCopy.Resources.OpenTeamPublicChannels)
	model.AddEventParameterToAuditRec(auditRec, "public_channel_team_ids", scopeCopy.Resources.PublicChannelTeamIDs)
	model.AddEventParameterToAuditRec(auditRec, "permissions", scopeCopy.Permissions)
	model.AddEventParameterToAuditRec(auditRec, "write_permissions", scopeCopy.WritePermissions)
	model.AddEventParameterToAuditRec(auditRec, "write_channel_ids", scopeCopy.Resources.WriteChannelIDs)

	if validErr := scopeCopy.IsValid(); validErr != nil {
		return nil, validErr
	}

	now := model.GetMillis()
	if expiresAt <= now || expiresAt > now+model.SessionScopeMaxLifetimeMillis {
		return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.expires_at.app_error", nil, "", http.StatusBadRequest)
	}

	user, appErr := a.GetUser(rctx, userID)
	if appErr != nil {
		return nil, appErr
	}
	if user.DeleteAt != 0 || user.IsRemote() {
		return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.user.app_error", nil, "user_id="+userID, http.StatusBadRequest)
	}

	if len(scopeCopy.Resources.ChannelIDs) > 0 {
		channels, chErr := a.GetChannels(rctx, scopeCopy.Resources.ChannelIDs)
		if chErr != nil {
			return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.channel.app_error", nil, "", http.StatusBadRequest).Wrap(chErr)
		}
		found := make(map[string]bool, len(channels))
		for _, channel := range channels {
			if channel.IsGroupOrDirect() {
				return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.channel.app_error", nil, "direct or group channel_id="+channel.Id, http.StatusBadRequest)
			}
			found[channel.Id] = true
		}
		for _, channelID := range scopeCopy.Resources.ChannelIDs {
			if !found[channelID] {
				return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.channel.app_error", nil, "channel_id="+channelID, http.StatusBadRequest)
			}
		}
	}

	if len(scopeCopy.Resources.PublicChannelTeamIDs) > 0 {
		teams, teamErr := a.Srv().Store().Team().GetMany(scopeCopy.Resources.PublicChannelTeamIDs)
		if teamErr != nil {
			return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.team.app_error", nil, "", http.StatusBadRequest).Wrap(teamErr)
		}
		for _, teamID := range scopeCopy.Resources.PublicChannelTeamIDs {
			if !slices.ContainsFunc(teams, func(team *model.Team) bool { return team.Id == teamID }) {
				return nil, model.NewAppError("CreateScopedSession", "app.session.create_scoped.team.app_error", nil, "team_id="+teamID, http.StatusBadRequest)
			}
		}
	}

	scopeJSON, jsonErr := json.Marshal(scopeCopy)
	if jsonErr != nil {
		return nil, model.NewAppError("CreateScopedSession", "app.session.save.app_error", nil, "", http.StatusInternalServerError).Wrap(jsonErr)
	}

	session = &model.Session{
		UserId:    user.Id,
		Roles:     user.GetRawRoles(),
		ExpiresAt: expiresAt,
	}
	session.AddProp(model.SessionPropScope, string(scopeJSON))
	if user.IsBot {
		session.AddProp(model.SessionPropIsBot, model.SessionPropIsBotValue)
	}
	if user.IsGuest() {
		session.AddProp(model.SessionPropIsGuest, "true")
	} else {
		session.AddProp(model.SessionPropIsGuest, "false")
	}

	session, err = a.createSession(rctx, session)
	if err != nil {
		return nil, err
	}

	auditRec.Success()
	auditRec.AddEventObjectType("session")
	model.AddEventParameterToAuditRec(auditRec, "session_id", session.Id)
	return session, nil
}

// RevokeScopedSessionsForPlugin revokes every live session minted by the plugin.
// It runs when the plugin is disabled; session expiry is the backstop.
func (a *App) RevokeScopedSessionsForPlugin(rctx request.CTX, pluginID string) error {
	return a.RevokeScopedSessionsForPlugins(rctx, []string{pluginID})
}

// RevokeScopedSessionsForPlugins revokes every live session minted by any of the
// plugins, with one session lookup however many plugins there are.
func (a *App) RevokeScopedSessionsForPlugins(rctx request.CTX, pluginIDs []string) error {
	return a.revokeScopedSessions(rctx.WithLogFields(mlog.Any("plugin_ids", pluginIDs)), func(scope *model.SessionScope) bool {
		return slices.Contains(pluginIDs, scope.CreatedByPluginID)
	})
}

// RevokeAllScopedSessions revokes every live scoped session. It runs when
// plugins are turned off server-wide.
func (a *App) RevokeAllScopedSessions(rctx request.CTX) error {
	return a.revokeScopedSessions(rctx, func(*model.SessionScope) bool { return true })
}

// revokeScopedSessions revokes the scoped sessions whose scope matches. It keeps
// going past a failed revocation and returns the failures together.
func (a *App) revokeScopedSessions(rctx request.CTX, match func(*model.SessionScope) bool) error {
	sessions, err := a.Srv().Store().Session().GetScopedSessions(rctx)
	if err != nil {
		return model.NewAppError("revokeScopedSessions", "app.session.get_sessions.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	var revoked int
	var errs []error
	for _, session := range sessions {
		scope, _ := session.Scope()
		if !match(scope) {
			continue
		}
		if appErr := a.RevokeSession(rctx, session); appErr != nil {
			errs = append(errs, appErr)
			continue
		}
		revoked++
	}

	if revoked > 0 {
		rctx.Logger().Info("Revoked scoped sessions", mlog.Int("count", revoked))
	}
	if len(errs) > 0 {
		return model.NewAppError("revokeScopedSessions", "app.session.revoke_scoped.app_error", map[string]any{"Count": len(errs)}, "", http.StatusInternalServerError).Wrap(errors.Join(errs...))
	}
	return nil
}

func (ch *Channels) revokeScopedSessionsForPlugin(pluginID string) {
	ch.revokeScopedSessionsForPlugins([]string{pluginID})
}

func (ch *Channels) revokeScopedSessionsForPlugins(pluginIDs []string) {
	rctx := request.EmptyContext(ch.srv.Log())
	if err := New(ServerConnector(ch)).RevokeScopedSessionsForPlugins(rctx, pluginIDs); err != nil {
		rctx.Logger().Error("Failed to revoke scoped sessions for plugins", mlog.Any("plugin_ids", pluginIDs), mlog.Err(err))
	}
}

func (ch *Channels) revokeAllScopedSessions() {
	rctx := request.EmptyContext(ch.srv.Log())
	if err := New(ServerConnector(ch)).RevokeAllScopedSessions(rctx); err != nil {
		rctx.Logger().Error("Failed to revoke scoped sessions", mlog.Err(err))
	}
}

// searchScopeForUser returns the channels a search by userID is limited to
// when the request runs on that user's scoped session.
func (a *App) searchScopeForUser(rctx request.CTX, userID string) (resources *model.SessionScopeResources, scoped bool) {
	session := requestScopedSession(rctx, userID)
	if session == nil {
		return nil, false
	}
	scope, _ := session.Scope()
	if !scope.HasPermission(model.PermissionReadChannelContent.Id) {
		return &model.SessionScopeResources{}, true
	}
	return a.sessionScopeResources(rctx, scope), true
}

// sessionScopeResources returns the channels the scope covers on this server,
// without the grants the server's limits turn off.
func (a *App) sessionScopeResources(rctx request.CTX, scope *model.SessionScope) *model.SessionScopeResources {
	resources := scope.Resources.WithLimits(a.sessionScopeLimits(rctx))
	return &resources
}

// GetPublicChannelsForTeamInSessionScope is GetPublicChannelsForTeam limited to
// the scope's channels, paged after the limit is applied.
func (a *App) GetPublicChannelsForTeamInSessionScope(rctx request.CTX, scope *model.SessionScope, teamID string, offset int, limit int) (model.ChannelList, error) {
	ids, err := a.Srv().Store().Channel().GetChannelIDsInSessionScope(teamID, a.sessionScopeResources(rctx, scope), true)
	if err != nil {
		return nil, model.NewAppError("GetPublicChannelsForTeamInSessionScope", "app.channel.get_public_channels.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if offset < 0 || offset >= len(ids) || limit <= 0 {
		return model.ChannelList{}, nil
	}
	ids = ids[offset:min(offset+limit, len(ids))]

	channels, appErr := a.GetChannels(rctx, ids)
	if appErr != nil {
		return nil, appErr
	}
	position := make(map[string]int, len(ids))
	for i, id := range ids {
		position[id] = i
	}
	slices.SortFunc(channels, func(x, y *model.Channel) int { return position[x.Id] - position[y.Id] })
	return channels, nil
}

// SearchChannelsInSessionScope is SearchChannels limited to the scope's
// channels.
func (a *App) SearchChannelsInSessionScope(rctx request.CTX, scope *model.SessionScope, teamID string, term string) (model.ChannelList, error) {
	channels, err := a.Srv().Store().Channel().SearchInTeamInSessionScope(teamID, strings.TrimSpace(term), a.sessionScopeResources(rctx, scope))
	if err != nil {
		return nil, model.NewAppError("SearchChannelsInSessionScope", "app.channel.search.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return channels, nil
}

// SearchAllChannelsInSessionScope searches the scope's channels across teams,
// or on teamID when it is set.
func (a *App) SearchAllChannelsInSessionScope(rctx request.CTX, scope *model.SessionScope, teamID string, term string, opts *model.ChannelSearchOpts) (model.ChannelListWithTeamData, error) {
	channels, err := a.Srv().Store().Channel().AutocompleteInSessionScope(teamID, strings.TrimSpace(term), a.sessionScopeResources(rctx, scope), opts)
	if err != nil {
		return nil, model.NewAppError("SearchAllChannelsInSessionScope", "app.channel.search.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return channels, nil
}

// SearchTeamsInSessionScope returns the teams matching the search that the scope
// can view. Of the search it uses the term and the open invite and group
// constraint filters; paging is left to the caller.
func (a *App) SearchTeamsInSessionScope(rctx request.CTX, scope *model.SessionScope, search *model.TeamSearch) ([]*model.Team, error) {
	if !scope.HasPermission(model.PermissionViewTeam.Id) {
		return []*model.Team{}, nil
	}
	teams, err := a.Srv().Store().Team().SearchAll(&model.TeamSearch{
		Term:                    search.Term,
		AllowOpenInvite:         search.AllowOpenInvite,
		GroupConstrained:        search.GroupConstrained,
		IncludeGroupConstrained: search.IncludeGroupConstrained,
	})
	if err != nil {
		return nil, model.NewAppError("SearchTeamsInSessionScope", "app.team.search_all_team.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	listed, err := a.getScopeListedChannels(rctx, scope)
	if err != nil {
		return nil, err
	}
	listedTeamIDs := map[string]bool{}
	for _, channel := range listed {
		listedTeamIDs[channel.TeamId] = true
	}
	limits := a.sessionScopeLimits(rctx)
	return slices.DeleteFunc(teams, func(team *model.Team) bool {
		if team.DeleteAt != 0 || team.PolicyEnforced {
			return true
		}
		return !listedTeamIDs[team.Id] && !model.SessionScopeGrantsTeamPublicChannels(scope, team, limits)
	}), nil
}
