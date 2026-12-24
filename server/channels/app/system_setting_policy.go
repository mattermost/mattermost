// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

func systemSettingPoliciesEnabled(cfg *model.Config) bool {
	return cfg.FeatureFlags != nil &&
		cfg.FeatureFlags.SystemSettingPolicies &&
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl != nil &&
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl
}

func (a *App) systemSettingPoliciesEvaluated() bool {
	return systemSettingPoliciesEnabled(a.Config()) &&
		model.MinimumEnterpriseAdvancedLicense(a.License()) &&
		a.Srv().Channels().AccessControl != nil
}

func systemSettingRoleChain(role string, isBot bool) []string {
	if isBot || role == "" {
		return nil
	}
	switch role {
	case model.SystemAdminRoleId:
		return []string{model.SystemAdminRoleId, model.SystemUserRoleId}
	case model.SystemUserRoleId, model.SystemGuestRoleId:
		return []string{role}
	default:
		return nil
	}
}

// EvaluateClientConfigOverrides returns the ClientConfig overrides for the session attached to rctx.
func (a *App) EvaluateClientConfigOverrides(rctx request.CTX) (map[string]string, error) {
	overrides, _, err := a.evaluateClientConfigOverrides(rctx)
	return overrides, err
}

// The bool reports whether any policy targets the session's role chain.
func (a *App) evaluateClientConfigOverrides(rctx request.CTX) (map[string]string, bool, error) {
	if !a.systemSettingPoliciesEvaluated() {
		return map[string]string{}, false, nil
	}
	acs := a.Srv().Channels().AccessControl

	session := rctx.Session()
	if session == nil || session.UserId == "" {
		return map[string]string{}, false, nil
	}

	systemRole := ResolveSystemRole(session.Roles)
	hasPolicies, appErr := acs.RoleHasSystemSettingPolicies(rctx, systemRole, session.IsBotUser())
	if appErr != nil {
		return nil, false, appErr
	}
	if !hasPolicies {
		return map[string]string{}, false, nil
	}

	subject, appErr := a.BuildAccessControlSubjectForSession(rctx, "")
	if appErr != nil {
		return nil, true, appErr
	}

	overrides, appErr := acs.EvaluateSystemSettingPolicies(rctx, *subject)
	if appErr != nil {
		return nil, true, appErr
	}

	return overrides, true, nil
}

func (a *App) publishSystemSettingPolicyUpdate(targetRoles []string) {
	messageWs := model.NewWebSocketEvent(model.WebsocketEventConfigChanged, "", "", "", nil, "")
	messageWs.Add("config", a.Srv().Platform().ClientConfigWithComputed())
	useSystemSettingPolicyHook(messageWs, targetRoles)
	a.Publish(messageWs)
}
