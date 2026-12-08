// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"github.com/mattermost/mattermost/server/public/model"
)

// The Authentication Policies, Session Policies and Sign-in Log pages have their
// own permissions. Delegated admins keep what the legacy page permissions gave
// them: Session Lengths covers the two built-in session policies, and MFA covers
// the Default authentication policy's MFA section.

// SessionCanReadAuthenticationPolicies reports whether session may read the
// ordered authentication policies, the Emergency access policy included.
func (a *App) SessionCanReadAuthenticationPolicies(session model.Session) bool {
	return a.SessionHasPermissionTo(session, model.PermissionSysconsoleReadAuthenticationPolicies)
}

// SessionCanWriteAuthenticationPolicies reports whether session may create,
// change, reorder and delete authentication policies. It never covers the
// Emergency access policy (SessionCanManageEmergencyAccess) or the Default
// policy's MFA section (SessionCanWriteDefaultPolicyMfa).
func (a *App) SessionCanWriteAuthenticationPolicies(session model.Session) bool {
	return a.SessionHasPermissionTo(session, model.PermissionSysconsoleWriteAuthenticationPolicies)
}

// SessionCanReadDefaultPolicyMfa reports whether session may read the MFA
// section of the Default authentication policy, shown on the MFA page.
func (a *App) SessionCanReadDefaultPolicyMfa(session model.Session) bool {
	return a.SessionHasPermissionToAny(session, []*model.Permission{
		model.PermissionSysconsoleReadAuthenticationMfa,
		model.PermissionSysconsoleReadAuthenticationPolicies,
	})
}

// SessionCanWriteDefaultPolicyMfa reports whether session may change the MFA
// section of the Default authentication policy. Only the MFA page edits it.
func (a *App) SessionCanWriteDefaultPolicyMfa(session model.Session) bool {
	return a.SessionHasPermissionTo(session, model.PermissionSysconsoleWriteAuthenticationMfa)
}

// SessionCanReadSessionPolicy reports whether session may read policy: any
// policy with the Session Policies permission, a built-in one also with the
// legacy Session Lengths permission.
func (a *App) SessionCanReadSessionPolicy(session model.Session, policy *model.SessionPolicy) bool {
	if a.SessionHasPermissionTo(session, model.PermissionSysconsoleReadAuthenticationSessionPolicies) {
		return true
	}
	return policy != nil && policy.BuiltIn != "" &&
		a.SessionHasPermissionTo(session, model.PermissionSysconsoleReadEnvironmentSessionLengths)
}

// SessionCanWriteSessionPolicy reports whether session may change policy, with
// the same split as SessionCanReadSessionPolicy. Creating or deleting a policy
// needs SessionCanWriteSessionPolicies.
func (a *App) SessionCanWriteSessionPolicy(session model.Session, policy *model.SessionPolicy) bool {
	if a.SessionCanWriteSessionPolicies(session) {
		return true
	}
	return policy != nil && policy.BuiltIn != "" &&
		a.SessionHasPermissionTo(session, model.PermissionSysconsoleWriteEnvironmentSessionLengths)
}

// SessionCanWriteSessionPolicies reports whether session may create and delete
// session policies and attach them to authentication policies.
func (a *App) SessionCanWriteSessionPolicies(session model.Session) bool {
	return a.SessionHasPermissionTo(session, model.PermissionSysconsoleWriteAuthenticationSessionPolicies)
}

// SessionCanReadSignInLog reports whether session may read the Sign-in Log,
// any user's sign-in history and its export.
func (a *App) SessionCanReadSignInLog(session model.Session) bool {
	return a.SessionHasPermissionTo(session, model.PermissionSysconsoleReadAuthenticationSignInLog)
}

// SessionCanManageEmergencyAccess reports whether session may change the
// Emergency access policy, its accounts and their readiness, and issue setup
// links. It needs the system admin role (manage_system), whatever page
// permissions the session holds (AUTH-003); local mode has it.
func (a *App) SessionCanManageEmergencyAccess(session model.Session) bool {
	return a.SessionHasPermissionTo(session, model.PermissionManageSystem)
}
