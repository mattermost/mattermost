// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"
	"strings"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/sessionpolicy"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// ErrSessionPolicyUnavailable is returned when the session policy a session
// or sign-in names cannot be read. A sign-in that needs it is refused.
var ErrSessionPolicyUnavailable = errors.New("the session policy has not been read")

// sessionPolicies returns the session policies this node enforces: the last
// list read. The list is shared; callers must not change it.
func (s *Server) sessionPolicies() ([]*model.SessionPolicy, error) {
	if policies := s.authPolicies.getSessionPolicies(); policies != nil {
		return policies, nil
	}
	if err := s.loadAuthenticationPolicies(); err != nil {
		return nil, errors.Wrap(ErrSessionPolicyUnavailable, err.Error())
	}
	return s.authPolicies.getSessionPolicies(), nil
}

// SessionPoliciesHideBuiltInLimits reports whether the built-in session
// policies' limits, which Cloud keeps from its admins as it keeps Session
// Lengths, are hidden from session.
func (a *App) SessionPoliciesHideBuiltInLimits(session model.Session) bool {
	return !session.IsUnrestricted() && a.Srv().License().IsCloud()
}

// SessionPoliciesKeepBuiltInLimits reports whether session may not change the
// built-in session policies, as it may not change Session Lengths on Cloud or
// with RestrictSystemAdmin.
func (a *App) SessionPoliciesKeepBuiltInLimits(session model.Session) bool {
	return !session.IsUnrestricted() &&
		(a.Srv().License().IsCloud() || *a.Config().ExperimentalSettings.RestrictSystemAdmin)
}

// GetSessionPolicies returns every session policy, read from the database,
// with config's values for the built-in ones.
func (a *App) GetSessionPolicies() ([]*model.SessionPolicy, error) {
	const where = "GetSessionPolicies"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	policies, err := a.Srv().Store().AuthenticationPolicy().GetAllSessionPolicies()
	if err != nil {
		return nil, model.NewAppError(where, "app.session_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return sessionpolicy.AllWithConfigValues(policies, a.Config(), a.Srv().platform.GetEnvironmentOverrides()), nil
}

func (a *App) GetSessionPolicy(id string) (*model.SessionPolicy, error) {
	const where = "GetSessionPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	policy, err := a.getSessionPolicy(where, id)
	if err != nil {
		return nil, err
	}
	return sessionpolicy.WithConfigValues(policy, a.Config(), a.Srv().platform.GetEnvironmentOverrides()), nil
}

func (a *App) getSessionPolicy(where, id string) (*model.SessionPolicy, error) {
	policy, err := a.Srv().Store().AuthenticationPolicy().GetSessionPolicy(id)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, model.NewAppError(where, "app.session_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.session_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return policy, nil
}

func checkSessionPoliciesLicensed(where string, license *model.License) error {
	if !model.AuthenticationPoliciesLicensed(license) {
		return model.NewAppError(where, "app.session_policy.license.app_error", nil, "", http.StatusForbidden)
	}
	return nil
}

// CreateSessionPolicy adds a session policy. It needs the license that
// authentication policies need.
func (a *App) CreateSessionPolicy(rctx request.CTX, policy *model.SessionPolicy) (*model.SessionPolicy, error) {
	const where = "CreateSessionPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	if policy.BuiltIn != "" {
		return nil, model.NewAppError(where, "app.session_policy.built_in.app_error", nil, "", http.StatusBadRequest)
	}
	if err := checkSessionPoliciesLicensed(where, a.Srv().License()); err != nil {
		return nil, err
	}
	policy = policy.Clone()
	policy.Id = model.NewId()
	policy.EnvironmentOverrides = nil
	policy.CreateAt = model.GetMillis()
	policy.UpdateAt = policy.CreateAt
	if appErr := policy.IsValid(); appErr != nil {
		return nil, appErr
	}
	saved, err := a.Srv().Store().AuthenticationPolicy().SaveSessionPolicy(policy)
	if err != nil {
		return nil, model.NewAppError(where, "app.session_policy.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.sessionPoliciesChanged(rctx)
	return saved, nil
}

// UpdateSessionPolicy changes a session policy. The built-in ones can be
// changed on every license, as Session Lengths could; the others need the
// license that authentication policies need. A limit an environment variable
// sets cannot be changed here.
func (a *App) UpdateSessionPolicy(rctx request.CTX, policy *model.SessionPolicy) (*model.SessionPolicy, error) {
	const where = "UpdateSessionPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	old, err := a.getSessionPolicy(where, policy.Id)
	if err != nil {
		return nil, err
	}
	if old.BuiltIn == "" {
		if licenseErr := checkSessionPoliciesLicensed(where, a.Srv().License()); licenseErr != nil {
			return nil, licenseErr
		}
	}
	policy = policy.Clone()
	policy.BuiltIn = old.BuiltIn
	policy.CreateAt = old.CreateAt
	policy.UpdateAt = model.GetMillis()
	policy.EnvironmentOverrides = nil
	if policy.BuiltIn == model.SessionPolicyBuiltInSSO {
		policy.MaxLengthDesktopHours = policy.MaxLengthWebHours
	}
	if appErr := policy.IsValid(); appErr != nil {
		return nil, appErr
	}
	effective := sessionpolicy.WithConfigValues(old, a.Config(), a.Srv().platform.GetEnvironmentOverrides())
	if overridden := sessionpolicy.ChangedEnvironmentOverrides(effective, policy); len(overridden) > 0 {
		return nil, model.NewAppError(where, "app.session_policy.environment_override.app_error",
			map[string]any{"Settings": strings.Join(overridden, ", ")}, "", http.StatusBadRequest)
	}
	sessionpolicy.KeepStoredValues(policy, old, effective.EnvironmentOverrides)
	updated, err := a.Srv().Store().AuthenticationPolicy().UpdateSessionPolicy(policy)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, model.NewAppError(where, "app.session_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.session_policy.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.sessionPoliciesChanged(rctx)
	a.Srv().Platform().RevalidateWebConnsForSessionPolicy(updated.Id)
	return sessionpolicy.WithConfigValues(updated, a.Config(), a.Srv().platform.GetEnvironmentOverrides()), nil
}

// DeleteSessionPolicy removes a session policy an admin created. It needs no
// license, so an expired or lower license still allows it. One that an
// authentication policy attaches is not removed.
func (a *App) DeleteSessionPolicy(rctx request.CTX, id string) error {
	const where = "DeleteSessionPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return err
	}
	err := a.Srv().Store().AuthenticationPolicy().DeleteSessionPolicy(id)
	switch {
	case err == nil:
	case isStoreErr[*store.ErrNotFound](err):
		return model.NewAppError(where, "app.session_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
	case isStoreErr[*store.ErrInvalidInput](err):
		return model.NewAppError(where, "app.session_policy.built_in.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	case isStoreErr[*store.ErrConflict](err):
		return model.NewAppError(where, "app.session_policy.attached.app_error", nil, "", http.StatusConflict).Wrap(err)
	default:
		return model.NewAppError(where, "app.session_policy.delete.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.sessionPoliciesChanged(rctx)
	a.Srv().Platform().RevalidateWebConnsForSessionPolicy(id)
	return nil
}

// sessionPoliciesChanged lays the built-in policies over config again, reads
// the policies again on this node and tells the other nodes to do the same.
// The change is saved, so a failed read here is left to the timer.
func (a *App) sessionPoliciesChanged(rctx request.CTX) {
	if err := a.ReloadAuthSettings(); err != nil {
		rctx.Logger().Error("Failed to reload the session policies after a change; the timer reads them again", mlog.Err(err))
	}
}

// CheckSessionPolicy says what saving policy would do that its editor should
// know first: end the editor's own session, keep system admins from signing
// in with a web browser, or refuse everyone's second sign-in. The policy is
// checked as a save would check it.
func (a *App) CheckSessionPolicy(rctx request.CTX, policy *model.SessionPolicy) (*model.SessionPolicyCheck, error) {
	const where = "CheckSessionPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	draft := policy.Clone()
	draft.EnvironmentOverrides = nil
	if draft.Id == "" {
		draft.Id = model.NewId()
		draft.CreateAt = model.GetMillis()
	} else {
		old, err := a.getSessionPolicy(where, draft.Id)
		if err != nil {
			return nil, err
		}
		draft.BuiltIn = old.BuiltIn
		draft.CreateAt = old.CreateAt
	}
	if draft.BuiltIn == model.SessionPolicyBuiltInSSO {
		draft.MaxLengthDesktopHours = draft.MaxLengthWebHours
	}
	if appErr := draft.IsValid(); appErr != nil {
		return nil, appErr
	}

	saved, err := a.Srv().Store().AuthenticationPolicy().GetAllSessionPolicies()
	if err != nil {
		return nil, model.NewAppError(where, "app.session_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	policies := sessionpolicy.AllWithConfigValues(slices.DeleteFunc(saved, func(p *model.SessionPolicy) bool { return p.Id == draft.Id }),
		a.Config(), a.Srv().platform.GetEnvironmentOverrides())
	effective := sessionpolicy.Effective(append(policies, draft))

	check := &model.SessionPolicyCheck{Warnings: []string{}}
	if session := rctx.Session(); session != nil && session.SessionPolicyId != "" {
		if governing, ok := effective[session.SessionPolicyId]; ok && sessionpolicy.EndsUnder(session, governing, model.GetMillis()) {
			check.Warnings = append(check.Warnings, model.SessionPolicyWarningEndsOwnSession)
		}
	}
	if effective[draft.Id].LengthHours(model.SignInClientWeb) == 0 {
		admins, err := a.systemAdminsGetSessionPolicy(rctx, draft.Id)
		if err != nil {
			return nil, model.NewAppError(where, "app.session_policy.check.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		if admins {
			check.Warnings = append(check.Warnings, model.SessionPolicyWarningAdminsWebNotAllowed)
		}
	}
	if e := effective[draft.Id]; e.ConcurrentSessionLimit() == 1 && e.RefusesNewSignInAtLimit() {
		check.Warnings = append(check.Warnings, model.SessionPolicyWarningRefuseAtOneSession)
	}
	return check, nil
}

// systemAdminsGetSessionPolicy reports whether the authentication policies
// give any active system admin the session policy id.
func (a *App) systemAdminsGetSessionPolicy(rctx request.CTX, id string) (bool, error) {
	checker := a.Srv().AuthenticationPolicy
	if checker == nil {
		return false, nil
	}
	policies, err := a.Srv().authenticationPolicies()
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(policies, func(p *model.AuthenticationPolicy) bool { return p.SessionPolicyId == id }) {
		return false, nil
	}
	admins, err := a.Srv().Store().User().GetSystemAdminProfiles()
	if err != nil {
		return false, errors.Wrap(err, "failed to read the system admins")
	}
	ids := make([]string, 0, len(admins))
	for _, admin := range admins {
		if !admin.IsBot && admin.DeleteAt == 0 {
			ids = append(ids, admin.Id)
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	users, _, err := a.authenticationPolicySimulationUsers(rctx, ids)
	if err != nil {
		return false, err
	}
	sim, err := checker.Simulate(a.policiesForEvaluation(policies), users, nil, a.Srv().License())
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(sim.Users, func(u model.AuthenticationPolicySimulationResult) bool {
		return u.Verdict != nil && u.Verdict.SessionPolicyId == id
	}), nil
}
