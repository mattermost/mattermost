// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"fmt"
	"slices"
)

// ActionEntry maps an ABAC policy action on a resource type to the RBAC
// permission IDs it governs. Admin marks capabilities surfaced for System
// Console access.
type ActionEntry struct {
	Name         string
	ResourceType string
	Grantable    bool
	Admin        bool
	Permissions  []string
}

func (e ActionEntry) IsValid() error {
	if !IsValidPolicyAction(e.Name) {
		return fmt.Errorf("invalid action name %q", e.Name)
	}
	if IsChannelPermissionAction(e.Name) {
		return fmt.Errorf("action %q: channel permission actions are enforced via channel access gates, not AccessControlActions", e.Name)
	}
	if e.ResourceType == "" {
		return fmt.Errorf("action %q: resource type must not be empty", e.Name)
	}
	if len(e.Permissions) == 0 {
		return fmt.Errorf("action %q: permissions must not be empty", e.Name)
	}
	if slices.Contains(e.Permissions, "") {
		return fmt.Errorf("action %q: permissions must not contain an empty ID", e.Name)
	}
	return nil
}

// AccessControlActions lists the server's ABAC-governed actions and the RBAC
// permissions each one covers. Populated by initializeAccessControlActions
// after initializePermissions sets the Permission variables.
var AccessControlActions []ActionEntry

func initializeAccessControlActions() {
	AccessControlActions = []ActionEntry{
		{
			Name:         AccessControlPolicyActionComplianceExport,
			ResourceType: AccessControlPolicyTypePermission,
			Grantable:    true,
			Admin:        true,
			Permissions: []string{
				PermissionSysconsoleReadComplianceComplianceExport.Id,
				PermissionSysconsoleWriteComplianceComplianceExport.Id,
				PermissionCreateComplianceExportJob.Id,
				PermissionReadComplianceExportJob.Id,
				PermissionManageComplianceExportJob.Id,
				PermissionDownloadComplianceExportResult.Id,
			},
		},
	}
}

// ActionForPermission returns the action entry governing permissionID, if any.
func ActionForPermission(permissionID string) (ActionEntry, bool) {
	for _, entry := range AccessControlActions {
		if slices.Contains(entry.Permissions, permissionID) {
			return entry, true
		}
	}
	return ActionEntry{}, false
}
