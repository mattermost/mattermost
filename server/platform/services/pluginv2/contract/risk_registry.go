// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"slices"
	"strings"
)

// ScopeRisk classifies Gateway API scopes by consent risk tier. Any scope not listed
// defaults to TierElevated.
var ScopeRisk = map[string]RiskTier{
	"lifecycle:register": TierStandard,
	"config:own":         TierStandard,
	"kv:own":             TierStandard,
	"cache:own":          TierStandard,
	"leases:own":         TierStandard,
	"config:site":        TierStandard,
	"permissions:read":   TierStandard,
	"audit:write":        TierStandard,
	"audit:delivery":     TierStandard,
	"dialogs:write":      TierStandard,
	"channels:read":      TierStandard,
	"channels:write":     TierStandard,
	"teams:read":         TierStandard,
	"users:read":         TierStandard,
	"reactions:read":     TierStandard,
	"reactions:write":    TierStandard,
	"bots:write":         TierStandard,
	"properties:read":    TierStandard,
	"files:read":         TierStandard,
	"files:write":        TierStandard,
	"commands:write":     TierStandard, // declared triggers only
	"websocket:write":    TierStandard,
	"cluster:read":       TierStandard,
	"cluster:broadcast":  TierStandard,
	"plugins:read":       TierStandard,
	"plugins:write":      TierStandard,

	"posts:read":                TierElevated,
	"posts:write":               TierElevated,
	"posts:delete":              TierElevated,
	"users:write":               TierElevated,
	"properties:write":          TierElevated,
	"files:write_prefix":        TierElevated, // Privileged when any prefix is outside plugins/<plugin_id>/
	"hooks:filter":              TierElevated,
	"commands:register_dynamic": TierElevated,

	"files:read_all_bypass_membership": TierPrivileged,
}

// ScopeTier returns the risk tier for a single scope. Unlisted scopes default to TierElevated.
func ScopeTier(scope string) RiskTier {
	if tier, ok := ScopeRisk[scope]; ok {
		return tier
	}
	return TierElevated
}

// hookScopes maps each hook to the scope that covers what Core passes to it.
var hookScopes = hooksByScope(map[string][]string{
	"posts:read": {
		"MessageWillBePosted", "MessageWillBeUpdated", "MessageHasBeenPosted", "MessageHasBeenUpdated", "MessageHasBeenDeleted",
		"MessagesWillBeConsumed", "MessagesWillBeConsumedWithContext", "ValidateMessage",
		"ScheduledPostWillBeCreated", "DraftWillBeUpserted", "NotificationWillBePushed", "EmailNotificationWillBeSent",
		"OnSharedChannelsSyncMsg", "OnSharedChannelsAttachmentSyncMsg",
	},
	"files:read": {"FileWillBeUploaded", "FileWillBeDownloaded"},
	"users:read": {
		"UserHasBeenCreated", "UserWillLogIn", "UserHasLoggedIn", "UserHasBeenDeactivated", "OnSAMLLogin",
		"PreferencesHaveChanged", "OnSharedChannelsProfileImageSyncMsg",
	},
	"channels:read": {
		"ChannelHasBeenCreated", "ChannelWillBeArchived", "ChannelWillBeRestored", "ChannelWillBeUpdated",
		"ChannelMemberWillBeAdded", "UserHasJoinedChannel", "UserHasLeftChannel",
	},
	"teams:read":      {"TeamMemberWillBeAdded", "UserHasJoinedTeam", "UserHasLeftTeam"},
	"reactions:read":  {"ReactionHasBeenAdded", "ReactionHasBeenRemoved"},
	"properties:read": {"PropertyValuesHaveBeenUpdated"},
})

func hooksByScope(scopes map[string][]string) map[string]string {
	byHook := make(map[string]string)
	for scope, hooks := range scopes {
		for _, hook := range hooks {
			byHook[hook] = scope
		}
	}
	return byHook
}

// HookScope returns the scope a v2 plugin needs before Core calls hook, or "" if it needs none.
func HookScope(hook string) string {
	return hookScopes[hook]
}

func maxTier(a, b RiskTier) RiskTier {
	if tierRank(b) > tierRank(a) {
		return b
	}
	return a
}

// ClassifyRiskTier maps a plugin's permissions to Standard, Elevated, or Privileged using ScopeRisk
// and the non-scope capability rules.
func ClassifyRiskTier(m ManifestPermissions) RiskTier {
	tier := TierStandard

	// Any other database_access value is refused elsewhere, but must not look harmless here.
	if m.LegacyFull || m.IsolationLevel == IsolationShared || m.DatabaseAccess != "" {
		return TierPrivileged
	}

	// The metrics port also serves memory dumps, which can contain secrets.
	if m.CoreMetrics {
		return TierPrivileged
	}
	if len(m.EgressHosts) > 0 {
		tier = TierElevated
	}

	for _, hook := range m.StaticHooks {
		switch hook {
		case "UserWillLogIn", "OnSAMLLogin", "ConfigurationWillBeSaved":
			return TierPrivileged
		case "FileWillBeUploaded": // sees every upload, also in channels the plugin is not in
			tier = maxTier(tier, TierElevated)
		}
	}

	if m.FailClosed {
		tier = maxTier(tier, TierElevated)
	}

	for _, sc := range m.Scopes {
		tier = maxTier(tier, ScopeTier(sc))
	}

	// Writing outside the plugin's own filestore directory is Privileged.
	if slices.Contains(m.Scopes, "files:write_prefix") {
		ownPrefix := "plugins/" + strings.TrimSpace(m.PluginID) + "/"
		for _, p := range m.AllowedFilestorePrefixes {
			clean := strings.TrimPrefix(strings.TrimSpace(p), "/")
			if m.PluginID == "" || !strings.HasPrefix(clean, ownPrefix) {
				return TierPrivileged
			}
		}
	}

	return tier
}
