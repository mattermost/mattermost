// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"fmt"
	"slices"
	"sync"
	"testing"
)

// ActionEntry registers an ABAC-governed capability on a resource type and
// maps the RBAC permission IDs it covers onto that action.
type ActionEntry struct {
	Name         string
	ResourceType string
	Grantable    bool
	Permissions  []string
}

var registeredActions = []ActionEntry{}

var (
	actionRegistryMu        sync.RWMutex
	activeRegisteredActions []ActionEntry
	actionByPermission      map[string]ActionEntry
	actionByName            map[string]ActionEntry
)

func init() {
	setRegisteredActions(registeredActions)
}

func setRegisteredActions(entries []ActionEntry) {
	byPerm := make(map[string]ActionEntry)
	byName := make(map[string]ActionEntry, len(entries))
	normalized := make([]ActionEntry, 0, len(entries))

	for _, entry := range entries {
		if !IsValidPolicyAction(entry.Name) {
			panic(fmt.Sprintf("invalid registered action name %q", entry.Name))
		}
		if entry.ResourceType == "" {
			panic(fmt.Sprintf("registered action %q must specify a resource type", entry.Name))
		}
		if len(entry.Permissions) == 0 {
			panic(fmt.Sprintf("registered action %q must list at least one permission", entry.Name))
		}
		if _, dup := byName[entry.Name]; dup {
			panic(fmt.Sprintf("duplicate registered action %q", entry.Name))
		}

		cloned := entry
		cloned.Permissions = slices.Clone(entry.Permissions)
		for _, permID := range cloned.Permissions {
			if permID == "" {
				panic(fmt.Sprintf("registered action %q contains an empty permission ID", entry.Name))
			}
			if prev, dup := byPerm[permID]; dup {
				panic(fmt.Sprintf("permission %q registered under both %q and %q", permID, prev.Name, entry.Name))
			}
			byPerm[permID] = cloned
		}

		byName[cloned.Name] = cloned
		normalized = append(normalized, cloned)
	}

	actionRegistryMu.Lock()
	activeRegisteredActions = normalized
	actionByPermission = byPerm
	actionByName = byName
	actionRegistryMu.Unlock()
}

// ActionForPermission returns the registered action governing permissionID, if any.
func ActionForPermission(permissionID string) (ActionEntry, bool) {
	actionRegistryMu.RLock()
	entry, ok := actionByPermission[permissionID]
	actionRegistryMu.RUnlock()
	if !ok {
		return ActionEntry{}, false
	}
	entry.Permissions = slices.Clone(entry.Permissions)
	return entry, true
}

// RegisteredActions returns registered actions matching resourceType, or all
// registered actions when resourceType is empty.
func RegisteredActions(resourceType string) []ActionEntry {
	actionRegistryMu.RLock()
	defer actionRegistryMu.RUnlock()

	out := make([]ActionEntry, 0, len(activeRegisteredActions))
	for _, entry := range activeRegisteredActions {
		if resourceType == "" || entry.ResourceType == resourceType {
			cloned := entry
			cloned.Permissions = slices.Clone(entry.Permissions)
			out = append(out, cloned)
		}
	}
	return out
}

func isRegisteredSystemAction(action string) bool {
	actionRegistryMu.RLock()
	entry, ok := actionByName[action]
	actionRegistryMu.RUnlock()
	return ok && entry.ResourceType == AccessControlPolicyTypePermission
}

// RegisterActionsForTest temporarily replaces the registered action table for
// the duration of tb. Panics if called outside a test binary.
func RegisterActionsForTest(tb testing.TB, entries ...ActionEntry) {
	if !testing.Testing() {
		panic("RegisterActionsForTest may only be called in tests")
	}
	tb.Helper()

	prev := RegisteredActions("")
	setRegisteredActions(entries)
	tb.Cleanup(func() {
		setRegisteredActions(prev)
	})
}
