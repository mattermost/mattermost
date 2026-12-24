// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccessControlActions(t *testing.T) {
	seenNames := make(map[string]bool, len(AccessControlActions))
	seenPermissions := make(map[string]string)

	for _, entry := range AccessControlActions {
		require.NoError(t, entry.IsValid())
		require.False(t, seenNames[entry.Name], "duplicate action name %q", entry.Name)
		seenNames[entry.Name] = true
		require.True(t, allowedActionsV0_3[entry.Name], "action %q missing from allowedActionsV0_3", entry.Name)

		for _, permID := range entry.Permissions {
			prev, dup := seenPermissions[permID]
			require.False(t, dup, "permission %q listed under both %q and %q", permID, prev, entry.Name)
			seenPermissions[permID] = entry.Name
		}
	}
}

func TestActionEntryIsValid(t *testing.T) {
	for name, tc := range map[string]struct {
		entry   ActionEntry
		wantErr bool
	}{
		"valid entry": {
			entry: ActionEntry{
				Name:         "compliance_export",
				ResourceType: AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions: []string{
					PermissionSysconsoleReadComplianceComplianceExport.Id,
					PermissionSysconsoleWriteComplianceComplianceExport.Id,
				},
			},
		},
		"invalid action name": {
			entry: ActionEntry{
				Name:         "Invalid-Action!",
				ResourceType: AccessControlPolicyTypePermission,
				Permissions:  []string{PermissionManageSystem.Id},
			},
			wantErr: true,
		},
		"empty resource type": {
			entry: ActionEntry{
				Name:        "valid_action",
				Permissions: []string{PermissionManageSystem.Id},
			},
			wantErr: true,
		},
		"empty permissions": {
			entry: ActionEntry{
				Name:         "valid_action",
				ResourceType: AccessControlPolicyTypePermission,
			},
			wantErr: true,
		},
		"blank permission ID": {
			entry: ActionEntry{
				Name:         "valid_action",
				ResourceType: AccessControlPolicyTypePermission,
				Permissions:  []string{""},
			},
			wantErr: true,
		},
		"channel permission action": {
			entry: ActionEntry{
				Name:         AccessControlPolicyActionChannelWriteAccess,
				ResourceType: AccessControlPolicyTypeChannel,
				Permissions:  []string{PermissionCreatePost.Id},
			},
			wantErr: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := tc.entry.IsValid()
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestActionForPermission(t *testing.T) {
	compliancePermissions := []string{
		PermissionSysconsoleReadComplianceComplianceExport.Id,
		PermissionSysconsoleWriteComplianceComplianceExport.Id,
		PermissionCreateComplianceExportJob.Id,
		PermissionReadComplianceExportJob.Id,
		PermissionManageComplianceExportJob.Id,
		PermissionDownloadComplianceExportResult.Id,
	}
	for _, permID := range compliancePermissions {
		entry, ok := ActionForPermission(permID)
		require.True(t, ok, permID)
		require.Equal(t, AccessControlPolicyActionComplianceExport, entry.Name)
		require.Equal(t, AccessControlPolicyTypePermission, entry.ResourceType)
		require.True(t, entry.Grantable)
		require.True(t, entry.Admin)
	}

	_, ok := ActionForPermission(PermissionManageSystem.Id)
	require.False(t, ok)
}
