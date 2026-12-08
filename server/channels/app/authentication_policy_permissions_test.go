// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// authPolicyAccess is what a session may do across the authentication policy
// pages, one field per helper.
type authPolicyAccess struct {
	readPolicies, writePolicies       bool
	readDefaultMfa, writeDefaultMfa   bool
	readBuiltInSession, readSession   bool
	writeBuiltInSession, writeSession bool
	writeSessionPolicies              bool
	readSignInLog                     bool
	manageEmergencyAccess             bool
}

func authPolicyAccessOf(a *App, session model.Session) authPolicyAccess {
	builtIn := &model.SessionPolicy{Id: model.NewId(), Name: "Default", BuiltIn: model.SessionPolicyBuiltInDefault}
	custom := &model.SessionPolicy{Id: model.NewId(), Name: "Contractors"}
	return authPolicyAccess{
		readPolicies:          a.SessionCanReadAuthenticationPolicies(session),
		writePolicies:         a.SessionCanWriteAuthenticationPolicies(session),
		readDefaultMfa:        a.SessionCanReadDefaultPolicyMfa(session),
		writeDefaultMfa:       a.SessionCanWriteDefaultPolicyMfa(session),
		readBuiltInSession:    a.SessionCanReadSessionPolicy(session, builtIn),
		readSession:           a.SessionCanReadSessionPolicy(session, custom),
		writeBuiltInSession:   a.SessionCanWriteSessionPolicy(session, builtIn),
		writeSession:          a.SessionCanWriteSessionPolicy(session, custom),
		writeSessionPolicies:  a.SessionCanWriteSessionPolicies(session),
		readSignInLog:         a.SessionCanReadSignInLog(session),
		manageEmergencyAccess: a.SessionCanManageEmergencyAccess(session),
	}
}

func TestAuthenticationPolicyPermissionsHeldAlone(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	everything := authPolicyAccess{true, true, true, true, true, true, true, true, true, true, true}

	tests := []struct {
		permission *model.Permission
		want       authPolicyAccess
	}{
		{model.PermissionSysconsoleReadAuthenticationPolicies, authPolicyAccess{readPolicies: true, readDefaultMfa: true}},
		{model.PermissionSysconsoleWriteAuthenticationPolicies, authPolicyAccess{writePolicies: true}},
		{model.PermissionSysconsoleReadAuthenticationSessionPolicies, authPolicyAccess{readBuiltInSession: true, readSession: true}},
		{model.PermissionSysconsoleWriteAuthenticationSessionPolicies, authPolicyAccess{writeBuiltInSession: true, writeSession: true, writeSessionPolicies: true}},
		{model.PermissionSysconsoleReadAuthenticationSignInLog, authPolicyAccess{readSignInLog: true}},
		{model.PermissionSysconsoleReadAuthenticationMfa, authPolicyAccess{readDefaultMfa: true}},
		{model.PermissionSysconsoleWriteAuthenticationMfa, authPolicyAccess{writeDefaultMfa: true}},
		{model.PermissionSysconsoleReadEnvironmentSessionLengths, authPolicyAccess{readBuiltInSession: true}},
		{model.PermissionSysconsoleWriteEnvironmentSessionLengths, authPolicyAccess{writeBuiltInSession: true}},
		{model.PermissionManageSystem, authPolicyAccess{manageEmergencyAccess: true}},
		{model.PermissionSysconsoleWriteUserManagementPermissions, authPolicyAccess{}},
	}

	for _, test := range tests {
		t.Run(test.permission.Id, func(t *testing.T) {
			role, appErr := th.App.CreateRole(&model.Role{
				Name:        "auth_" + model.NewId()[:20],
				DisplayName: "Holds " + test.permission.Id,
				Permissions: []string{test.permission.Id},
			})
			require.Nil(t, appErr)

			got := authPolicyAccessOf(th.App, model.Session{UserId: model.NewId(), Roles: role.Name})
			assert.Equal(t, test.want, got)
		})
	}

	t.Run("system admin", func(t *testing.T) {
		got := authPolicyAccessOf(th.App, model.Session{UserId: model.NewId(), Roles: model.SystemUserRoleId + " " + model.SystemAdminRoleId})
		assert.Equal(t, everything, got)
	})

	t.Run("local mode", func(t *testing.T) {
		got := authPolicyAccessOf(th.App, model.Session{Local: true})
		assert.Equal(t, everything, got)
	})

	t.Run("delegated admin roles", func(t *testing.T) {
		manager := authPolicyAccessOf(th.App, model.Session{UserId: model.NewId(), Roles: model.SystemUserRoleId + " " + model.SystemManagerRoleId})
		assert.Equal(t, authPolicyAccess{readDefaultMfa: true, readBuiltInSession: true, writeBuiltInSession: true}, manager)

		readOnly := authPolicyAccessOf(th.App, model.Session{UserId: model.NewId(), Roles: model.SystemUserRoleId + " " + model.SystemReadOnlyAdminRoleId})
		assert.Equal(t, authPolicyAccess{readDefaultMfa: true, readBuiltInSession: true}, readOnly)

		member := authPolicyAccessOf(th.App, model.Session{UserId: model.NewId(), Roles: model.SystemUserRoleId})
		assert.Equal(t, authPolicyAccess{}, member)
	})

	t.Run("no policy is not a built-in one", func(t *testing.T) {
		role, appErr := th.App.CreateRole(&model.Role{
			Name:        "auth_" + model.NewId()[:20],
			DisplayName: "Session lengths",
			Permissions: []string{model.PermissionSysconsoleWriteEnvironmentSessionLengths.Id, model.PermissionSysconsoleReadEnvironmentSessionLengths.Id},
		})
		require.Nil(t, appErr)
		session := model.Session{UserId: model.NewId(), Roles: role.Name}
		assert.False(t, th.App.SessionCanReadSessionPolicy(session, nil))
		assert.False(t, th.App.SessionCanWriteSessionPolicy(session, nil))
	})
}

var authenticationPolicyPermissionIDs = []string{
	model.PermissionSysconsoleReadAuthenticationPolicies.Id,
	model.PermissionSysconsoleWriteAuthenticationPolicies.Id,
	model.PermissionSysconsoleReadAuthenticationSessionPolicies.Id,
	model.PermissionSysconsoleWriteAuthenticationSessionPolicies.Id,
	model.PermissionSysconsoleReadAuthenticationSignInLog.Id,
}

func TestAuthenticationPolicyPermissionsMigration(t *testing.T) {
	th := Setup(t)
	ss := th.App.Srv().Store()

	stripped := map[string][]string{}
	for _, name := range []string{model.SystemAdminRoleId, model.SystemManagerRoleId, model.SystemReadOnlyAdminRoleId, model.SystemUserManagerRoleId} {
		role, err := ss.Role().GetByName(th.Context, name)
		require.NoError(t, err)
		role.Permissions = slices.DeleteFunc(role.Permissions, func(p string) bool {
			return slices.Contains(authenticationPolicyPermissionIDs, p)
		})
		_, err = ss.Role().Save(role)
		require.NoError(t, err)
		stripped[name] = role.Permissions
	}
	_, err := ss.System().PermanentDeleteByName(model.MigrationKeyAddAuthenticationPolicyPermissions)
	require.NoError(t, err)

	require.NoError(t, th.App.DoPermissionsMigrations())

	admin, err := ss.Role().GetByName(th.Context, model.SystemAdminRoleId)
	require.NoError(t, err)
	assert.Subset(t, admin.Permissions, authenticationPolicyPermissionIDs)
	for _, name := range []string{model.SystemManagerRoleId, model.SystemReadOnlyAdminRoleId, model.SystemUserManagerRoleId} {
		role, getErr := ss.Role().GetByName(th.Context, name)
		require.NoError(t, getErr)
		assert.ElementsMatch(t, stripped[name], role.Permissions, name)
	}

	done, err := ss.System().GetByName(model.MigrationKeyAddAuthenticationPolicyPermissions)
	require.NoError(t, err)
	assert.Equal(t, "true", done.Value)

	t.Run("runs once", func(t *testing.T) {
		admin.Permissions = slices.DeleteFunc(admin.Permissions, func(p string) bool { return p == model.PermissionSysconsoleReadAuthenticationSignInLog.Id })
		_, err = ss.Role().Save(admin)
		require.NoError(t, err)

		require.NoError(t, th.App.DoPermissionsMigrations())
		again, getErr := ss.Role().GetByName(th.Context, model.SystemAdminRoleId)
		require.NoError(t, getErr)
		assert.NotContains(t, again.Permissions, model.PermissionSysconsoleReadAuthenticationSignInLog.Id)
	})
}

func TestNewInstallGrantsAuthenticationPolicyPermissionsToSystemAdminOnly(t *testing.T) {
	roles := model.MakeDefaultRoles()
	assert.Subset(t, roles[model.SystemAdminRoleId].Permissions, authenticationPolicyPermissionIDs)
	for name, role := range roles {
		if name == model.SystemAdminRoleId {
			continue
		}
		for _, p := range authenticationPolicyPermissionIDs {
			assert.NotContains(t, role.Permissions, p, name)
		}
	}
}
