// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"fmt"
	"slices"
)

// ActionEntry maps an ABAC policy action on a resource type to the RBAC
// permission IDs it governs.
type ActionEntry struct {
	Name         string
	ResourceType string
	Grantable    bool
	Permissions  []string
}

func (e ActionEntry) IsValid() error {
	if !IsValidPolicyAction(e.Name) {
		return fmt.Errorf("invalid action name %q", e.Name)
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
// permissions each one covers. Populated in initializeAccessControlActions
// after Permission* globals are initialized in permission.go.
var AccessControlActions []ActionEntry

func initializeAccessControlActions() {
	AccessControlActions = []ActionEntry{}

	for _, entry := range AccessControlActions {
		allowedActionsV0_3[entry.Name] = true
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
