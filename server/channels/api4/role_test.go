// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestGetAllRoles(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	roles, err := th.App.Srv().Store().Role().GetAll()
	require.NoError(t, err)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		received, resp, err := client.GetAllRoles(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		assert.EqualValues(t, received, roles)
	})

	t.Run("NormalClient", func(t *testing.T) {
		_, resp, err := th.Client.GetAllRoles(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestGetRole(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	role := &model.Role{
		Name:          model.NewId(),
		DisplayName:   model.NewId(),
		Description:   model.NewId(),
		Permissions:   []string{"create_direct_channel", "create_public_channel"},
		SchemeManaged: true,
	}

	role, err := th.App.Srv().Store().Role().Save(role)
	require.NoError(t, err)
	defer func() {
		_, err := th.App.Srv().Store().Job().Delete(role.Id)
		require.NoError(t, err)
	}()

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		received, _, err := client.GetRole(context.Background(), role.Id)
		require.NoError(t, err)

		assert.Equal(t, received.Id, role.Id)
		assert.Equal(t, received.Name, role.Name)
		assert.Equal(t, received.DisplayName, role.DisplayName)
		assert.Equal(t, received.Description, role.Description)
		assert.EqualValues(t, received.Permissions, role.Permissions)
		assert.Equal(t, received.SchemeManaged, role.SchemeManaged)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.GetRole(context.Background(), "1234")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		_, resp, err = client.GetRole(context.Background(), model.NewId())
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})
}

func TestGetRoleByName(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	role := &model.Role{
		Name:          model.NewId(),
		DisplayName:   model.NewId(),
		Description:   model.NewId(),
		Permissions:   []string{"create_direct_channel", "create_public_channel"},
		SchemeManaged: true,
	}

	role, err := th.App.Srv().Store().Role().Save(role)
	assert.NoError(t, err)
	defer func() {
		_, err := th.App.Srv().Store().Job().Delete(role.Id)
		require.NoError(t, err)
	}()

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		received, _, err := client.GetRoleByName(context.Background(), role.Name)
		require.NoError(t, err)

		assert.Equal(t, received.Id, role.Id)
		assert.Equal(t, received.Name, role.Name)
		assert.Equal(t, received.DisplayName, role.DisplayName)
		assert.Equal(t, received.Description, role.Description)
		assert.EqualValues(t, received.Permissions, role.Permissions)
		assert.Equal(t, received.SchemeManaged, role.SchemeManaged)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.GetRoleByName(context.Background(), strings.Repeat("abcdefghij", 10))
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		_, resp, err = client.GetRoleByName(context.Background(), model.NewId())
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})
}

func TestGetRolesByNames(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	role1 := &model.Role{
		Name:          model.NewId(),
		DisplayName:   model.NewId(),
		Description:   model.NewId(),
		Permissions:   []string{"create_direct_channel", "create_public_channel"},
		SchemeManaged: true,
	}
	role2 := &model.Role{
		Name:          model.NewId(),
		DisplayName:   model.NewId(),
		Description:   model.NewId(),
		Permissions:   []string{"create_direct_channel", "delete_private_channel"},
		SchemeManaged: true,
	}
	role3 := &model.Role{
		Name:          model.NewId(),
		DisplayName:   model.NewId(),
		Description:   model.NewId(),
		Permissions:   []string{"create_direct_channel", "manage_public_channel_properties"},
		SchemeManaged: true,
	}

	role1, err := th.App.Srv().Store().Role().Save(role1)
	assert.NoError(t, err)
	defer func() {
		_, err = th.App.Srv().Store().Job().Delete(role1.Id)
		require.NoError(t, err)
	}()

	role2, err = th.App.Srv().Store().Role().Save(role2)
	assert.NoError(t, err)
	defer func() {
		_, err = th.App.Srv().Store().Job().Delete(role2.Id)
		require.NoError(t, err)
	}()

	role3, err = th.App.Srv().Store().Role().Save(role3)
	assert.NoError(t, err)
	defer func() {
		_, err = th.App.Srv().Store().Job().Delete(role3.Id)
		require.NoError(t, err)
	}()

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		// Check all three roles can be found.
		received, _, err := client.GetRolesByNames(context.Background(), []string{role1.Name, role2.Name, role3.Name})
		require.NoError(t, err)

		assert.Contains(t, received, role1)
		assert.Contains(t, received, role2)
		assert.Contains(t, received, role3)

		// Check a list of non-existent roles.
		_, _, err = client.GetRolesByNames(context.Background(), []string{model.NewId(), model.NewId()})
		require.NoError(t, err)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		// Empty list should error.
		_, resp, err := client.GetRolesByNames(context.Background(), []string{})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		// Invalid role name should error.
		_, resp, err := client.GetRolesByNames(context.Background(), []string{model.NewId(), model.NewId(), "!!!!!!"})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		// Empty/whitespace rolenames should be ignored.
		_, _, err = client.GetRolesByNames(context.Background(), []string{model.NewId(), model.NewId(), "", "    "})
		require.NoError(t, err)
	})

	th.TestForAllClients(t, func(t *testing.T, client *model.Client4) {
		// too many roles should error with bad request
		roles := []string{}
		for i := range GetRolesByNamesMax + 10 {
			roles = append(roles, fmt.Sprintf("role1.Name%v", i))
		}

		_, resp, err := client.GetRolesByNames(context.Background(), roles)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})
}

func TestPatchReadOnlyRole(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	readOnlyRole, appErr := th.App.GetRoleByName(th.Context, model.ChannelReadOnlyRoleId)
	require.Nil(t, appErr)
	originalPermissions := append([]string{}, readOnlyRole.Permissions...)

	patch := &model.RolePatch{
		Permissions: &[]string{model.PermissionReadChannel.Id, model.PermissionReadChannelContent.Id, model.PermissionCreatePost.Id},
	}

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.PatchRole(context.Background(), readOnlyRole.Id, patch)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = client.PatchRole(context.Background(), readOnlyRole.Id, &model.RolePatch{Permissions: &originalPermissions})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	_, resp, err := th.Client.PatchRole(context.Background(), readOnlyRole.Id, patch)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	reloaded, appErr := th.App.GetRoleByName(th.Context, model.ChannelReadOnlyRoleId)
	require.Nil(t, appErr)
	require.ElementsMatch(t, originalPermissions, reloaded.Permissions)
}

func TestPatchRole(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	role := &model.Role{
		Name:          model.NewId(),
		DisplayName:   model.NewId(),
		Description:   model.NewId(),
		Permissions:   []string{"create_direct_channel", "create_public_channel", "manage_slash_commands"},
		SchemeManaged: true,
	}

	role, err2 := th.App.Srv().Store().Role().Save(role)
	assert.NoError(t, err2)
	defer func() {
		_, err := th.App.Srv().Store().Job().Delete(role.Id)
		require.NoError(t, err)
	}()

	patch := &model.RolePatch{
		Permissions: &[]string{"create_direct_channel", "create_public_channel", "manage_incoming_webhooks", "manage_outgoing_webhooks"},
	}

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		// Cannot edit a system admin
		adminRole, err := th.App.Srv().Store().Role().GetByName(th.Context, "system_admin")
		assert.NoError(t, err)
		defer func() {
			_, err = th.App.Srv().Store().Job().Delete(adminRole.Id)
			require.NoError(t, err)
		}()

		_, resp, err := client.PatchRole(context.Background(), adminRole.Id, patch)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		// Cannot give other roles read / write to system roles or manage roles because only system admin can do these actions
		systemManager, err := th.App.Srv().Store().Role().GetByName(th.Context, "system_manager")
		assert.NoError(t, err)
		defer func() {
			_, err = th.App.Srv().Store().Job().Delete(systemManager.Id)
			require.NoError(t, err)
		}()

		patchWriteSystemRoles := &model.RolePatch{
			Permissions: &[]string{model.PermissionSysconsoleWriteUserManagementSystemRoles.Id},
		}

		_, resp, err = client.PatchRole(context.Background(), systemManager.Id, patchWriteSystemRoles)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		patchReadSystemRoles := &model.RolePatch{
			Permissions: &[]string{model.PermissionSysconsoleReadUserManagementSystemRoles.Id},
		}

		_, resp, err = client.PatchRole(context.Background(), systemManager.Id, patchReadSystemRoles)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		patchManageRoles := &model.RolePatch{
			Permissions: &[]string{model.PermissionManageRoles.Id},
		}

		_, resp, err = client.PatchRole(context.Background(), systemManager.Id, patchManageRoles)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		patchManageSystem := &model.RolePatch{
			Permissions: &[]string{model.PermissionManageSystem.Id},
		}

		_, resp, err = client.PatchRole(context.Background(), systemManager.Id, patchManageSystem)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		received, _, err := client.PatchRole(context.Background(), role.Id, patch)
		require.NoError(t, err)

		assert.Equal(t, received.Id, role.Id)
		assert.Equal(t, received.Name, role.Name)
		assert.Equal(t, received.DisplayName, role.DisplayName)
		assert.Equal(t, received.Description, role.Description)
		expectedPermissions := []string{"create_direct_channel", "create_public_channel", "manage_incoming_webhooks", "manage_outgoing_webhooks"}
		assert.ElementsMatch(t, expectedPermissions, received.Permissions)
		assert.Equal(t, received.SchemeManaged, role.SchemeManaged)

		// Check a no-op patch succeeds.
		_, _, err = client.PatchRole(context.Background(), role.Id, patch)
		require.NoError(t, err)

		_, resp, err := client.PatchRole(context.Background(), "junk", patch)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	_, resp, err := th.Client.PatchRole(context.Background(), model.NewId(), patch)
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)

	_, resp, err = th.Client.PatchRole(context.Background(), role.Id, patch)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	patch = &model.RolePatch{
		Permissions: &[]string{"create_direct_channel", "manage_incoming_webhooks", "manage_outgoing_webhooks"},
	}

	t.Run("system manager cannot patch system_user", func(t *testing.T) {
		systemUserRole, appErr := th.App.GetRoleByName(th.Context, model.SystemUserRoleId)
		require.Nil(t, appErr)

		originalPermissions := append([]string{}, systemUserRole.Permissions...)
		require.NotContains(t, originalPermissions, model.PermissionEditOtherUsers.Id)

		patchedPermissions := append([]string{}, originalPermissions...)
		patchedPermissions = append(patchedPermissions, model.PermissionEditOtherUsers.Id)

		th.LoginSystemManager(t)

		_, systemUserResp, err := th.SystemManagerClient.PatchRole(context.Background(), systemUserRole.Id, &model.RolePatch{
			Permissions: &patchedPermissions,
		})
		if assert.Error(t, err, "system_manager must not be able to patch system_user") {
			CheckForbiddenStatus(t, systemUserResp)
		}

		systemUserRole, appErr = th.App.GetRoleByName(th.Context, model.SystemUserRoleId)
		require.Nil(t, appErr)
		assert.ElementsMatch(t, originalPermissions, systemUserRole.Permissions)
		assert.NotContains(t, systemUserRole.Permissions, model.PermissionEditOtherUsers.Id, "system_manager must not be able to inject privileged permissions into system_user")
	})

	t.Run("system manager cannot patch system_guest", func(t *testing.T) {
		license := model.NewTestLicense()
		license.Features.GuestAccountsPermissions = new(true)
		th.App.Srv().SetLicense(license)
		t.Cleanup(func() {
			th.App.Srv().SetLicense(nil)
		})

		systemGuestRole, appErr := th.App.GetRoleByName(th.Context, model.SystemGuestRoleId)
		require.Nil(t, appErr)

		originalPermissions := append([]string{}, systemGuestRole.Permissions...)
		require.NotContains(t, originalPermissions, model.PermissionEditOtherUsers.Id)

		patchedPermissions := append([]string{}, originalPermissions...)
		patchedPermissions = append(patchedPermissions, model.PermissionEditOtherUsers.Id)

		th.LoginSystemManager(t)

		_, systemGuestResp, err := th.SystemManagerClient.PatchRole(context.Background(), systemGuestRole.Id, &model.RolePatch{
			Permissions: &patchedPermissions,
		})
		if assert.Error(t, err, "system_manager must not be able to patch system_guest") {
			CheckForbiddenStatus(t, systemGuestResp)
		}

		systemGuestRole, appErr = th.App.GetRoleByName(th.Context, model.SystemGuestRoleId)
		require.Nil(t, appErr)
		assert.ElementsMatch(t, originalPermissions, systemGuestRole.Permissions)
		assert.NotContains(t, systemGuestRole.Permissions, model.PermissionEditOtherUsers.Id, "system_manager must not be able to inject privileged permissions into system_guest")
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		received, _, err := client.PatchRole(context.Background(), role.Id, patch)
		require.NoError(t, err)

		assert.Equal(t, received.Id, role.Id)
		assert.Equal(t, received.Name, role.Name)
		assert.Equal(t, received.DisplayName, role.DisplayName)
		assert.Equal(t, received.Description, role.Description)
		expectedPermissions := []string{"create_direct_channel", "manage_incoming_webhooks", "manage_outgoing_webhooks"}
		assert.ElementsMatch(t, expectedPermissions, received.Permissions)
		assert.Equal(t, received.SchemeManaged, role.SchemeManaged)

		t.Run("Check guest permissions editing without E20 license", func(t *testing.T) {
			license := model.NewTestLicense()
			license.Features.GuestAccountsPermissions = new(false)
			th.App.Srv().SetLicense(license)

			guestRole, err := th.App.Srv().Store().Role().GetByName(th.Context, "system_guest")
			require.NoError(t, err)
			received, resp, err = client.PatchRole(context.Background(), guestRole.Id, patch)
			require.Error(t, err)
			CheckNotImplementedStatus(t, resp)
		})

		t.Run("Check guest permissions editing with E20 license", func(t *testing.T) {
			license := model.NewTestLicense()
			license.Features.GuestAccountsPermissions = new(true)
			th.App.Srv().SetLicense(license)
			guestRole, err := th.App.Srv().Store().Role().GetByName(th.Context, "system_guest")
			require.NoError(t, err)
			_, _, err = client.PatchRole(context.Background(), guestRole.Id, patch)
			require.NoError(t, err)
		})
	})
}
