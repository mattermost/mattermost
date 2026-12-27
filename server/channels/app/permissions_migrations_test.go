// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestRestoreManageOAuthPermissionMigration(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	migrationMap, err := th.App.getRestoreManageOAuthPermissionMigration()
	require.NoError(t, err)

	systemAdminRole := &model.Role{
		Name:        model.SystemAdminRoleId,
		Permissions: []string{model.PermissionManageSystemWideOAuth.Id},
	}
	systemUserRole := &model.Role{
		Name:        model.SystemUserRoleId,
		Permissions: []string{model.PermissionCreateDirectChannel.Id},
	}
	roles := []*model.Role{systemAdminRole, systemUserRole}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)

	systemStore.On("GetByName", model.MigrationKeyRestoreManageOAuthPermission).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404)).Once()
	systemStore.On("GetByName", model.MigrationKeyRestoreManageOAuthPermission).
		Return(&model.System{Name: model.MigrationKeyRestoreManageOAuthPermission, Value: "true"}, nil).Once()
	systemStore.On("SaveOrUpdate", mock.MatchedBy(func(system *model.System) bool {
		return system.Name == model.MigrationKeyRestoreManageOAuthPermission && system.Value == "true"
	})).Return(nil).Once()

	roleStore.On("SavePreservingUnknownPermissions", mock.AnythingOfType("*model.Role")).
		Return(func(role *model.Role) *model.Role { return role }, nil).Twice()

	appErr := th.App.Srv().doPermissionsMigration(model.MigrationKeyRestoreManageOAuthPermission, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionManageOAuth.Id)
	assert.NotContains(t, systemUserRole.Permissions, model.PermissionManageOAuth.Id)
	assert.Len(t, systemAdminRole.Permissions, 2)

	appErr = th.App.Srv().doPermissionsMigration(model.MigrationKeyRestoreManageOAuthPermission, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Len(t, systemAdminRole.Permissions, 2)

	roleStore.AssertNumberOfCalls(t, "SavePreservingUnknownPermissions", 2)
	systemStore.AssertNumberOfCalls(t, "SaveOrUpdate", 1)
}

func TestAddManageAgentPermissionsMigration(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	migrationMap, err := th.App.getAddManageAgentPermissionsMigration()
	require.NoError(t, err)

	systemAdminRole := &model.Role{
		Name:        model.SystemAdminRoleId,
		Permissions: []string{model.PermissionManageSystem.Id},
	}
	systemUserRole := &model.Role{
		Name:        model.SystemUserRoleId,
		Permissions: []string{model.PermissionCreateDirectChannel.Id},
	}
	roles := []*model.Role{systemAdminRole, systemUserRole}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)

	systemStore.On("GetByName", model.MigrationKeyAddManageAgentPermissions).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404)).Once()
	systemStore.On("GetByName", model.MigrationKeyAddManageAgentPermissions).
		Return(&model.System{Name: model.MigrationKeyAddManageAgentPermissions, Value: "true"}, nil).Once()
	systemStore.On("SaveOrUpdate", mock.MatchedBy(func(system *model.System) bool {
		return system.Name == model.MigrationKeyAddManageAgentPermissions && system.Value == "true"
	})).Return(nil).Once()

	roleStore.On("SavePreservingUnknownPermissions", mock.AnythingOfType("*model.Role")).
		Return(func(role *model.Role) *model.Role { return role }, nil).Twice()

	appErr := th.App.Srv().doPermissionsMigration(model.MigrationKeyAddManageAgentPermissions, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionManageOwnAgent.Id)
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionManageOthersAgent.Id)
	assert.Contains(t, systemUserRole.Permissions, model.PermissionManageOwnAgent.Id)
	assert.NotContains(t, systemUserRole.Permissions, model.PermissionManageOthersAgent.Id)
	assert.Len(t, systemAdminRole.Permissions, 3)
	assert.Len(t, systemUserRole.Permissions, 2)

	appErr = th.App.Srv().doPermissionsMigration(model.MigrationKeyAddManageAgentPermissions, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Len(t, systemAdminRole.Permissions, 3, "system_admin should still have 3 permissions after idempotent run")
	assert.Len(t, systemUserRole.Permissions, 2, "system_user should still have 2 permissions after idempotent run")

	roleStore.AssertNumberOfCalls(t, "SavePreservingUnknownPermissions", 2)
	systemStore.AssertNumberOfCalls(t, "SaveOrUpdate", 1)
}

func TestAddAIRecapsPermissionsMigration(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	migrationMap, err := th.App.getAddAIRecapsPermissionsMigration()
	require.NoError(t, err)

	systemAdminRole := &model.Role{
		Name:        model.SystemAdminRoleId,
		Permissions: []string{model.PermissionManageSystem.Id},
	}
	systemReadOnlyAdminRole := &model.Role{
		Name:        model.SystemReadOnlyAdminRoleId,
		Permissions: []string{model.PermissionSysconsoleReadSiteCustomization.Id},
	}
	systemUserRole := &model.Role{
		Name:        model.SystemUserRoleId,
		Permissions: []string{model.PermissionCreateDirectChannel.Id},
	}
	roles := []*model.Role{systemAdminRole, systemReadOnlyAdminRole, systemUserRole}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)

	systemStore.On("GetByName", model.MigrationKeyAddAIRecapsPermissions).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404)).Once()
	systemStore.On("GetByName", model.MigrationKeyAddAIRecapsPermissions).
		Return(&model.System{Name: model.MigrationKeyAddAIRecapsPermissions, Value: "true"}, nil).Once()
	systemStore.On("SaveOrUpdate", mock.MatchedBy(func(system *model.System) bool {
		return system.Name == model.MigrationKeyAddAIRecapsPermissions && system.Value == "true"
	})).Return(nil).Once()

	roleStore.On("SavePreservingUnknownPermissions", mock.AnythingOfType("*model.Role")).
		Return(func(role *model.Role) *model.Role { return role }, nil)

	appErr := th.App.Srv().doPermissionsMigration(model.MigrationKeyAddAIRecapsPermissions, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionSysconsoleReadAiRecaps.Id)
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionSysconsoleWriteAiRecaps.Id)
	assert.Len(t, systemAdminRole.Permissions, 3)

	// The permissions are not part of the default permissions of any other role,
	// so the migration must leave every other role untouched.
	assert.Equal(t, []string{model.PermissionSysconsoleReadSiteCustomization.Id}, systemReadOnlyAdminRole.Permissions)
	assert.Equal(t, []string{model.PermissionCreateDirectChannel.Id}, systemUserRole.Permissions)

	appErr = th.App.Srv().doPermissionsMigration(model.MigrationKeyAddAIRecapsPermissions, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Len(t, systemAdminRole.Permissions, 3, "system_admin should still have 3 permissions after idempotent run")

	roleStore.AssertNumberOfCalls(t, "SavePreservingUnknownPermissions", len(roles))
	systemStore.AssertNumberOfCalls(t, "SaveOrUpdate", 1)
}

// TestAIRecapsPermissionsMigrationIsRegistered guards against the MM-70274 root
// cause: sysconsole permissions added to the SysconsoleRead/WritePermissions
// slices are only applied to system_admin by the one-time
// add_system_console_permissions migration, so a new sysconsole permission needs
// its own registered migration to reach existing installs.
func TestAIRecapsPermissionsMigrationIsRegistered(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	systemAdminRole := &model.Role{
		Name:        model.SystemAdminRoleId,
		Permissions: []string{model.PermissionManageSystem.Id},
	}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}
	schemeStore := mocks.SchemeStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)
	mockStore.On("Scheme").Return(&schemeStore)

	schemeStore.On("GetAllPage", model.SchemeScopeTeam, mock.AnythingOfType("int"), mock.AnythingOfType("int")).
		Return([]*model.Scheme{}, nil)
	roleStore.On("GetAll").Return([]*model.Role{systemAdminRole}, nil)
	roleStore.On("SavePreservingUnknownPermissions", mock.AnythingOfType("*model.Role")).
		Return(func(role *model.Role) *model.Role { return role }, nil)
	systemStore.On("SaveOrUpdate", mock.AnythingOfType("*model.System")).Return(nil)

	// Every migration but the AI recaps one has already run on this install, which
	// is the state of any server upgrading onto the release that introduced the
	// AI recaps sysconsole permissions.
	systemStore.On("GetByName", mock.MatchedBy(func(name string) bool {
		return name != model.MigrationKeyAddAIRecapsPermissions
	})).Return(func(name string) *model.System {
		return &model.System{Name: name, Value: "true"}
	}, nil)
	systemStore.On("GetByName", model.MigrationKeyAddAIRecapsPermissions).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404))

	require.NoError(t, th.App.Srv().doPermissionsMigrations())
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionSysconsoleReadAiRecaps.Id)
	assert.Contains(t, systemAdminRole.Permissions, model.PermissionSysconsoleWriteAiRecaps.Id)
	// A key that collides with an already-completed migration would never run on a
	// real upgrade, so make sure the permissions came from this migration alone.
	assert.Len(t, systemAdminRole.Permissions, 3)
}

func TestAddSysconsolePasskeysPermissionsMigration(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	migrationMap, err := th.App.getAddSysconsolePasskeysPermissionsMigration()
	require.NoError(t, err)

	mfaRead := model.PermissionSysconsoleReadAuthenticationMfa.Id
	mfaWrite := model.PermissionSysconsoleWriteAuthenticationMfa.Id
	passkeysRead := model.PermissionSysconsoleReadAuthenticationPasskeys.Id
	passkeysWrite := model.PermissionSysconsoleWriteAuthenticationPasskeys.Id

	systemAdminRole := &model.Role{Name: model.SystemAdminRoleId, Permissions: []string{mfaRead, mfaWrite}}
	readOnlyRole := &model.Role{Name: model.SystemReadOnlyAdminRoleId, Permissions: []string{mfaRead}}
	systemManagerRole := &model.Role{Name: model.SystemManagerRoleId, Permissions: []string{mfaRead, mfaWrite}}
	userManagerRole := &model.Role{Name: model.SystemUserManagerRoleId, Permissions: []string{mfaRead}}
	customWriteRole := &model.Role{Name: "custom_mfa_writer", Permissions: []string{mfaWrite}}
	customReadRole := &model.Role{Name: "custom_mfa_reader", Permissions: []string{mfaRead}}
	systemUserRole := &model.Role{Name: model.SystemUserRoleId, Permissions: []string{model.PermissionCreateDirectChannel.Id}}
	roles := []*model.Role{systemAdminRole, readOnlyRole, systemManagerRole, userManagerRole, customWriteRole, customReadRole, systemUserRole}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)

	systemStore.On("GetByName", model.MigrationKeyAddSysconsolePasskeysPermissions).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404)).Once()
	systemStore.On("GetByName", model.MigrationKeyAddSysconsolePasskeysPermissions).
		Return(&model.System{Name: model.MigrationKeyAddSysconsolePasskeysPermissions, Value: "true"}, nil).Once()
	systemStore.On("SaveOrUpdate", mock.MatchedBy(func(system *model.System) bool {
		return system.Name == model.MigrationKeyAddSysconsolePasskeysPermissions && system.Value == "true"
	})).Return(nil).Once()

	roleStore.On("SavePreservingUnknownPermissions", mock.AnythingOfType("*model.Role")).
		Return(func(role *model.Role) *model.Role { return role }, nil)

	appErr := th.App.Srv().doPermissionsMigration(model.MigrationKeyAddSysconsolePasskeysPermissions, migrationMap, roles)
	require.Nil(t, appErr)
	assert.ElementsMatch(t, []string{mfaRead, mfaWrite, passkeysRead, passkeysWrite}, systemAdminRole.Permissions)
	assert.ElementsMatch(t, []string{mfaRead, passkeysRead}, readOnlyRole.Permissions)
	assert.ElementsMatch(t, []string{mfaRead, mfaWrite, passkeysRead}, systemManagerRole.Permissions)
	assert.ElementsMatch(t, []string{mfaRead, passkeysRead}, userManagerRole.Permissions)
	assert.ElementsMatch(t, []string{mfaWrite}, customWriteRole.Permissions)
	assert.ElementsMatch(t, []string{mfaRead}, customReadRole.Permissions)
	assert.Equal(t, []string{model.PermissionCreateDirectChannel.Id}, systemUserRole.Permissions)

	appErr = th.App.Srv().doPermissionsMigration(model.MigrationKeyAddSysconsolePasskeysPermissions, migrationMap, roles)
	require.Nil(t, appErr)
	assert.Len(t, systemAdminRole.Permissions, 4, "system_admin should still have 4 permissions after idempotent run")
	systemStore.AssertNumberOfCalls(t, "SaveOrUpdate", 1)
}

func TestSysconsolePasskeysPermissionsMigrationIsRegistered(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	readOnlyRole := &model.Role{
		Name:        model.SystemReadOnlyAdminRoleId,
		Permissions: []string{model.PermissionSysconsoleReadAuthenticationMfa.Id},
	}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}
	schemeStore := mocks.SchemeStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)
	mockStore.On("Scheme").Return(&schemeStore)

	schemeStore.On("GetAllPage", model.SchemeScopeTeam, mock.AnythingOfType("int"), mock.AnythingOfType("int")).
		Return([]*model.Scheme{}, nil)
	roleStore.On("GetAll").Return([]*model.Role{readOnlyRole}, nil)
	roleStore.On("SavePreservingUnknownPermissions", mock.AnythingOfType("*model.Role")).
		Return(func(role *model.Role) *model.Role { return role }, nil)
	systemStore.On("SaveOrUpdate", mock.AnythingOfType("*model.System")).Return(nil)

	systemStore.On("GetByName", mock.MatchedBy(func(name string) bool {
		return name != model.MigrationKeyAddSysconsolePasskeysPermissions
	})).Return(func(name string) *model.System {
		return &model.System{Name: name, Value: "true"}
	}, nil)
	systemStore.On("GetByName", model.MigrationKeyAddSysconsolePasskeysPermissions).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404))

	require.NoError(t, th.App.Srv().doPermissionsMigrations())
	assert.ElementsMatch(t, []string{
		model.PermissionSysconsoleReadAuthenticationMfa.Id,
		model.PermissionSysconsoleReadAuthenticationPasskeys.Id,
	}, readOnlyRole.Permissions)
}

// TestPermissionsMigrationPreservesUnknownPermissions is the regression test for
// MM-68830: a server downgraded from a newer release holds permissions the older
// binary does not recognize. The permissions migration must not fail fatally, and
// must preserve those unknown permissions rather than stripping them.
func TestPermissionsMigrationPreservesUnknownPermissions(t *testing.T) {
	mainHelper.Parallel(t)

	th := SetupWithStoreMock(t)

	migrationMap, err := th.App.getAddManageAgentPermissionsMigration()
	require.NoError(t, err)

	const unknownPermission = "manage_own_agent_from_the_future"
	systemAdminRole := &model.Role{
		Name:        model.SystemAdminRoleId,
		Permissions: []string{model.PermissionManageSystem.Id, unknownPermission},
	}
	roles := []*model.Role{systemAdminRole}

	mockStore := th.App.Srv().Store().(*mocks.Store)
	roleStore := mocks.RoleStore{}
	systemStore := mocks.SystemStore{}

	mockStore.On("Role").Return(&roleStore)
	mockStore.On("System").Return(&systemStore)

	systemStore.On("GetByName", model.MigrationKeyAddManageAgentPermissions).
		Return(nil, model.NewAppError("test", "missing", nil, "", 404)).Once()
	systemStore.On("SaveOrUpdate", mock.AnythingOfType("*model.System")).Return(nil).Once()

	// The migration must route through the tolerant save, and the unknown permission
	// must still be present on the role handed to the store (not stripped).
	roleStore.On("SavePreservingUnknownPermissions", mock.MatchedBy(func(role *model.Role) bool {
		return role.Name == model.SystemAdminRoleId && slices.Contains(role.Permissions, unknownPermission)
	})).Return(func(role *model.Role) *model.Role { return role }, nil).Once()

	appErr := th.App.Srv().doPermissionsMigration(model.MigrationKeyAddManageAgentPermissions, migrationMap, roles)
	require.Nil(t, appErr, "downgrade migration must not fail fatally on unknown permissions")
	assert.Contains(t, systemAdminRole.Permissions, unknownPermission, "unknown permission must be preserved across the migration")
	roleStore.AssertNumberOfCalls(t, "SavePreservingUnknownPermissions", 1)
}

func TestApplyPermissionsMap(t *testing.T) {
	mainHelper.Parallel(t)
	tt := []struct {
		Name           string
		RoleMap        map[string]map[string]bool
		TranslationMap permissionsMap
		ExpectedResult []string
	}{
		{
			"Split existing",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{On: permissionExists("test2"), Add: []string{"test4", "test5"}}},
			[]string{"test1", "test2", "test3", "test4", "test5"},
		},
		{
			"Remove existing",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{On: permissionExists("test2"), Remove: []string{"test2"}}},
			[]string{"test1", "test3"},
		},
		{
			"Rename existing",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{On: permissionExists("test2"), Add: []string{"test5"}, Remove: []string{"test2"}}},
			[]string{"test1", "test3", "test5"},
		},
		{
			"Remove when other not exists",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{On: permissionNotExists("test5"), Remove: []string{"test2"}}},
			[]string{"test1", "test3"},
		},
		{
			"Add when at least one exists",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  permissionOr(permissionExists("test5"), permissionExists("test3")),
				Add: []string{"test4"},
			}},
			[]string{"test1", "test2", "test3", "test4"},
		},
		{
			"Add when all exists",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  permissionAnd(permissionExists("test1"), permissionExists("test2")),
				Add: []string{"test4"},
			}},
			[]string{"test1", "test2", "test3", "test4"},
		},
		{
			"Not add when one in the and not exists",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  permissionAnd(permissionExists("test1"), permissionExists("test5")),
				Add: []string{"test4"},
			}},
			[]string{"test1", "test2", "test3"},
		},
		{
			"Not Add when none on the or exists",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  permissionOr(permissionExists("test7"), permissionExists("test9")),
				Add: []string{"test4"},
			}},
			[]string{"test1", "test2", "test3"},
		},
		{
			"When the role matches",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  isExactRole("system_admin"),
				Add: []string{"test4"},
			}},
			[]string{"test1", "test2", "test3", "test4"},
		},
		{
			"When the role doesn't match",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  isExactRole("system_user"),
				Add: []string{"test4"},
			}},
			[]string{"test1", "test2", "test3"},
		},
		{
			"Remove a permission conditional on another role having it, success case",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test3": true,
				},
				"other_role": {
					"test4": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:     onOtherRole("other_role", permissionExists("test4")),
				Remove: []string{"test1"},
			}},
			[]string{"test2", "test3"},
		},
		{
			"Remove a permission conditional on another role having it, failure case",
			map[string]map[string]bool{
				"system_admin": {
					"test1": true,
					"test2": true,
					"test4": true,
				},
				"other_role": {
					"test1": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:     onOtherRole("other_role", permissionExists("test4")),
				Remove: []string{"test1"},
			}},
			[]string{"test1", "test2", "test4"},
		},
	}

	for _, tc := range tt {
		t.Run(tc.Name, func(t *testing.T) {
			result := applyPermissionsMap(&model.Role{Name: "system_admin"}, tc.RoleMap, tc.TranslationMap)
			assert.ElementsMatch(t, tc.ExpectedResult, result)
		})
	}
}

func TestApplyPermissionsMapToSchemeRole(t *testing.T) {
	mainHelper.Parallel(t)
	schemeRoleName := model.NewId()
	tt := []struct {
		Name           string
		RoleMap        map[string]map[string]bool
		TranslationMap permissionsMap
		ExpectedResult []string
	}{
		{
			"Adds a permission to a scheme role with a matching common name",
			map[string]map[string]bool{
				schemeRoleName: {
					"test1": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  isRole(model.TeamAdminRoleId),
				Add: []string{"test2"},
			}},
			[]string{"test1", "test2"},
		},
		{
			"Doesn't add a permission to a scheme role with a different common name",
			map[string]map[string]bool{
				schemeRoleName: {
					"test1": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  isRole(model.ChannelAdminRoleId),
				Add: []string{"test2"},
			}},
			[]string{"test1"},
		},
		{
			"Doesn't add a permission to a role with a the same exact name",
			map[string]map[string]bool{
				schemeRoleName: {
					"test1": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  isNotRole(schemeRoleName),
				Add: []string{"test2"},
			}},
			[]string{"test1"},
		},
		{
			"Doesn't add a permission to a role with a different exact name but the same common name",
			map[string]map[string]bool{
				schemeRoleName: {
					"test1": true,
				},
			},
			permissionsMap{permissionTransformation{
				On:  isNotRole(model.TeamAdminRoleId),
				Add: []string{"test2"},
			}},
			[]string{"test1"},
		},
	}

	for _, tc := range tt {
		t.Run(tc.Name, func(t *testing.T) {
			result := applyPermissionsMap(&model.Role{Name: schemeRoleName, DisplayName: sqlstore.SchemeRoleDisplayNameTeamAdmin}, tc.RoleMap, tc.TranslationMap)
			assert.ElementsMatch(t, tc.ExpectedResult, result)
		})
	}
}
