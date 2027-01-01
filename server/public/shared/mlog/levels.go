// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package mlog

import (
	"slices"

	"github.com/mattermost/logr/v2"
)

// Standard levels.
var (
	LvlPanic = logr.Panic // ID = 0
	LvlFatal = logr.Fatal // ID = 1
	LvlError = logr.Error // ID = 2
	LvlWarn  = logr.Warn  // ID = 3
	LvlInfo  = logr.Info  // ID = 4
	LvlDebug = logr.Debug // ID = 5
	LvlTrace = logr.Trace // ID = 6
	// non-standard "critical" level
	LvlCritical = Level{ID: 7, Name: "critical"}
	// used by redirected standard logger
	LvlStdLog = Level{ID: 10, Name: "stdlog"}
	// used only by the logger
	LvlLogError = Level{ID: 11, Name: "logerror", Stacktrace: true}

	StdAll = []Level{LvlPanic, LvlFatal, LvlError, LvlWarn, LvlInfo, LvlDebug, LvlTrace, LvlStdLog}
)

// Register custom (discrete) levels here.
// !!!!! Custom ID's must be between 20 and 32,768 !!!!!!

var (
	/* Audit system */

	// LvlAuditAPI is used for auditing REST API endpoint access. This is the most commonly used
	// audit level and should be applied whenever a REST API endpoint is accessed. It provides
	// a record of API usage patterns and access.
	//
	// Example usage: Logging when a user accesses the /api/v4/posts endpoint.
	LvlAuditAPI = Level{ID: 100, Name: "audit-api"}

	// LvlAuditContent is used for auditing content-generating operations such as creating posts,
	// adding reactions, or other actions that create new content in the system. Note that this
	// level can generate a large volume of logs and is typically disabled by default in production
	// environments.
	//
	// Example usage: Logging when a user creates a new post or adds a reaction.
	LvlAuditContent = Level{ID: 101, Name: "audit-content"}

	// LvlAuditPerms is used for auditing permissions checks. This level is automatically applied
	// when permission-related errors occur, helping to track authorization failures and access
	// control issues.
	//
	// Example usage: Logging when a user attempts to access a resource they don't have permission for.
	LvlAuditPerms = Level{ID: 102, Name: "audit-permissions"}

	// LvlAuditCLI is intended for auditing command-line interface operations. This level was
	// originally designed for the legacy CLI. It's mostly unused now.
	LvlAuditCLI = Level{ID: 103, Name: "audit-cli"}

	// LvlAuditDelivery is used for auditing the delivery of post content to users and
	// integrations. This level can generate an extremely large volume of records — one per
	// post per recipient — so it is deliberately not bound to the basic
	// ExperimentalAuditSettings file target. An admin opts in by configuring an advanced
	// audit logging target for it.
	//
	// Example usage: Logging that a post was included in a page of posts returned to a user.
	LvlAuditDelivery = Level{ID: 104, Name: "audit-delivery"}

	// MLvlAuditGeneral is the audit levels that make up general audit logging: every audit
	// level except the opt-in LvlAuditDelivery. A target bound to any of them means audit
	// logging is on.
	MLvlAuditGeneral = []Level{
		LvlAuditAPI,
		LvlAuditContent,
		LvlAuditPerms,
		LvlAuditCLI,
	}

	MLvlAuditAll = []Level{
		LvlAuditAPI,
		LvlAuditContent,
		LvlAuditPerms,
		LvlAuditCLI,
		LvlAuditDelivery,
	}

	LvlRemoteClusterServiceDebug = Level{ID: 130, Name: "RemoteClusterServiceDebug"}
	LvlRemoteClusterServiceError = Level{ID: 131, Name: "RemoteClusterServiceError"}
	LvlRemoteClusterServiceWarn  = Level{ID: 132, Name: "RemoteClusterServiceWarn"}
	MLvlRemoteClusterServiceAll  = []Level{
		LvlRemoteClusterServiceDebug,
		LvlRemoteClusterServiceError,
		LvlRemoteClusterServiceWarn,
	}

	/* LDAP sync job */

	LvlLDAPError = Level{ID: 140, Name: "LDAPError"}
	LvlLDAPWarn  = Level{ID: 141, Name: "LDAPWarn"}
	LvlLDAPInfo  = Level{ID: 142, Name: "LDAPInfo"}
	LvlLDAPDebug = Level{ID: 143, Name: "LDAPDebug"}
	LvlLDAPTrace = Level{ID: 144, Name: "LDAPTrace"}
	MLvlLDAPAll  = []Level{LvlLDAPError, LvlLDAPWarn, LvlLDAPInfo, LvlLDAPDebug, LvlLDAPTrace}

	/* Shared Channel Sync Service */

	LvlSharedChannelServiceDebug            = Level{ID: 200, Name: "SharedChannelServiceDebug"}
	LvlSharedChannelServiceError            = Level{ID: 201, Name: "SharedChannelServiceError"}
	LvlSharedChannelServiceWarn             = Level{ID: 202, Name: "SharedChannelServiceWarn"}
	LvlSharedChannelServiceMessagesInbound  = Level{ID: 203, Name: "SharedChannelServiceMsgInbound"}
	LvlSharedChannelServiceMessagesOutbound = Level{ID: 204, Name: "SharedChannelServiceMsgOutbound"}
	MlvlSharedChannelServiceAll             = []Level{
		LvlSharedChannelServiceDebug,
		LvlSharedChannelServiceError,
		LvlSharedChannelServiceWarn,
		LvlSharedChannelServiceMessagesInbound,
		LvlSharedChannelServiceMessagesOutbound,
	}

	/* Notification Service */

	LvlNotificationError = Level{ID: 300, Name: "NotificationError"}
	LvlNotificationWarn  = Level{ID: 301, Name: "NotificationWarn"}
	LvlNotificationInfo  = Level{ID: 302, Name: "NotificationInfo"}
	LvlNotificationDebug = Level{ID: 303, Name: "NotificationDebug"}
	LvlNotificationTrace = Level{ID: 304, Name: "NotificationTrace"}
	MlvlNotificationAll  = []Level{
		LvlNotificationError,
		LvlNotificationWarn,
		LvlNotificationInfo,
		LvlNotificationDebug,
		LvlNotificationTrace,
	}

	/* Plugin event bus */

	LvlPluginEventBusError = Level{ID: 400, Name: "PluginEventBusError"}
	LvlPluginEventBusWarn  = Level{ID: 401, Name: "PluginEventBusWarn"}
	LvlPluginEventBusInfo  = Level{ID: 402, Name: "PluginEventBusInfo"}
	LvlPluginEventBusDebug = Level{ID: 403, Name: "PluginEventBusDebug"}
	// LvlPluginEventBusTrace logs every emit, delivery and action call with its trace ID, hop and
	// path. It is verbose and meant for debugging chains of plugins.
	LvlPluginEventBusTrace = Level{ID: 404, Name: "PluginEventBusTrace"}
	MlvlPluginEventBusAll  = []Level{
		LvlPluginEventBusError,
		LvlPluginEventBusWarn,
		LvlPluginEventBusInfo,
		LvlPluginEventBusDebug,
		LvlPluginEventBusTrace,
	}
)

// Combinations for LogM (log multi).
var (
	MlvlRemoteClusterServiceError = []Level{LvlError, LvlRemoteClusterServiceError}
	MlvlRemoteClusterServiceWarn  = []Level{LvlWarn, LvlRemoteClusterServiceWarn}

	MlvlSharedChannelServiceError = []Level{LvlError, LvlSharedChannelServiceError}
	MlvlSharedChannelServiceWarn  = []Level{LvlWarn, LvlSharedChannelServiceWarn}

	MlvlLDAPError = []Level{LvlError, LvlLDAPError}
	MlvlLDAPWarn  = []Level{LvlWarn, LvlLDAPWarn}
	MlvlLDAPInfo  = []Level{LvlInfo, LvlLDAPInfo}
	MlvlLDAPDebug = []Level{LvlDebug, LvlLDAPDebug}
	MlvlLDAPTrace = []Level{LvlTrace, LvlLDAPTrace}

	MlvlNotificationError = []Level{LvlError, LvlNotificationError}
	MlvlNotificationWarn  = []Level{LvlWarn, LvlNotificationWarn}
	MlvlNotificationInfo  = []Level{LvlInfo, LvlNotificationInfo}
	MlvlNotificationDebug = []Level{LvlDebug, LvlNotificationDebug}
	MlvlNotificationTrace = []Level{LvlTrace, LvlNotificationTrace}

	MlvlPluginEventBusError = []Level{LvlError, LvlPluginEventBusError}
	MlvlPluginEventBusWarn  = []Level{LvlWarn, LvlPluginEventBusWarn}
	MlvlPluginEventBusInfo  = []Level{LvlInfo, LvlPluginEventBusInfo}
	MlvlPluginEventBusDebug = []Level{LvlDebug, LvlPluginEventBusDebug}
	MlvlPluginEventBusTrace = []Level{LvlTrace, LvlPluginEventBusTrace}
)

var (
	// MlvlAll contains all log levels except the audit ones
	MlvlAll = slices.Concat(
		StdAll,
		MLvlRemoteClusterServiceAll,
		MLvlLDAPAll,
		MlvlSharedChannelServiceAll,
		MlvlNotificationAll,
		MlvlPluginEventBusAll,
	)
)
