// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestActionRegistry(t *testing.T) {
	t.Run("production registry starts empty", func(t *testing.T) {
		require.Empty(t, RegisteredActions(""))
		_, ok := ActionForPermission(PermissionManageSystem.Id)
		require.False(t, ok)
	})

	t.Run("register, lookup, filter, clone protection, and cleanup", func(t *testing.T) {
		t.Run("registered within subtest", func(t *testing.T) {
			RegisterActionsForTest(t,
				ActionEntry{
					Name:         "compliance_export",
					ResourceType: AccessControlPolicyTypePermission,
					Grantable:    true,
					Permissions: []string{
						PermissionSysconsoleReadComplianceComplianceExport.Id,
						PermissionSysconsoleWriteComplianceComplianceExport.Id,
					},
				},
				ActionEntry{
					Name:         AccessControlPolicyActionUploadFileAttachment,
					ResourceType: AccessControlPolicyTypeChannel,
					Grantable:    false,
					Permissions:  []string{PermissionUploadFile.Id},
				},
			)

			entry, ok := ActionForPermission(PermissionSysconsoleWriteComplianceComplianceExport.Id)
			require.True(t, ok)
			require.Equal(t, "compliance_export", entry.Name)
			require.True(t, entry.Grantable)

			// Mutating returned slice must not affect the registry.
			entry.Permissions[0] = "mutated"
			again, ok := ActionForPermission(PermissionSysconsoleWriteComplianceComplianceExport.Id)
			require.True(t, ok)
			require.Equal(t, PermissionSysconsoleReadComplianceComplianceExport.Id, again.Permissions[0])

			require.Len(t, RegisteredActions(""), 2)
			sysActions := RegisteredActions(AccessControlPolicyTypePermission)
			require.Len(t, sysActions, 1)
			require.Equal(t, "compliance_export", sysActions[0].Name)
			sysActions[0].Permissions[0] = "mutated"
			require.Equal(t, PermissionSysconsoleReadComplianceComplianceExport.Id, RegisteredActions(AccessControlPolicyTypePermission)[0].Permissions[0])

			require.True(t, allowedActionsV0_3["compliance_export"])
		})

		// Subtest cleanup restores the outer empty registry and base allowedActionsV0_3.
		require.Empty(t, RegisteredActions(""))
		require.False(t, allowedActionsV0_3["compliance_export"])
		require.True(t, allowedActionsV0_3[AccessControlPolicyActionUploadFileAttachment])
		_, ok := ActionForPermission(PermissionSysconsoleWriteComplianceComplianceExport.Id)
		require.False(t, ok)
	})

	t.Run("validation panics on malformed entries", func(t *testing.T) {
		require.Panics(t, func() {
			setRegisteredActions([]ActionEntry{{
				Name:         "Invalid-Action!",
				ResourceType: AccessControlPolicyTypePermission,
				Permissions:  []string{PermissionManageSystem.Id},
			}})
		})

		require.Panics(t, func() {
			setRegisteredActions([]ActionEntry{{
				Name:        "valid_action",
				Permissions: []string{PermissionManageSystem.Id},
			}})
		})

		require.Panics(t, func() {
			setRegisteredActions([]ActionEntry{{
				Name:         "valid_action",
				ResourceType: AccessControlPolicyTypePermission,
			}})
		})

		require.Panics(t, func() {
			setRegisteredActions([]ActionEntry{{
				Name:         "valid_action",
				ResourceType: AccessControlPolicyTypePermission,
				Permissions:  []string{""},
			}})
		})

		require.Panics(t, func() {
			setRegisteredActions([]ActionEntry{
				{Name: "dup_action", ResourceType: AccessControlPolicyTypePermission, Permissions: []string{"perm_a"}},
				{Name: "dup_action", ResourceType: AccessControlPolicyTypePermission, Permissions: []string{"perm_b"}},
			})
		})

		require.Panics(t, func() {
			setRegisteredActions([]ActionEntry{
				{Name: "action_a", ResourceType: AccessControlPolicyTypePermission, Permissions: []string{"shared_perm"}},
				{Name: "action_b", ResourceType: AccessControlPolicyTypePermission, Permissions: []string{"shared_perm"}},
			})
		})
	})
}
