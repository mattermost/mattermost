// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// EvaluateClientConfigOverrides returns the ClientConfig overrides for the session attached to rctx.
func (a *App) EvaluateClientConfigOverrides(rctx request.CTX) (map[string]string, error) {
	acs := a.Srv().Channels().AccessControl
	cfg := a.Config()
	if acs == nil ||
		cfg.FeatureFlags == nil ||
		!cfg.FeatureFlags.SystemSettingPolicies ||
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl == nil ||
		!*cfg.AccessControlSettings.EnableAttributeBasedAccessControl ||
		!model.MinimumEnterpriseAdvancedLicense(a.License()) {
		return map[string]string{}, nil
	}

	session := rctx.Session()
	if session == nil || session.UserId == "" {
		return map[string]string{}, nil
	}

	systemRole := ResolveSystemRole(session.Roles)
	hasPolicies, appErr := acs.RoleHasSystemSettingPolicies(rctx, systemRole, session.IsBotUser())
	if appErr != nil {
		return nil, appErr
	}
	if !hasPolicies {
		return map[string]string{}, nil
	}

	subject, appErr := a.BuildAccessControlSubjectForSession(rctx, "")
	if appErr != nil {
		return nil, appErr
	}

	overrides, appErr := acs.EvaluateSystemSettingPolicies(rctx, *subject)
	if appErr != nil {
		return nil, appErr
	}

	return overrides, nil
}
