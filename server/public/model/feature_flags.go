// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"reflect"
	"strconv"
)

type FeatureFlags struct {
	// Exists only for unit and manual testing.
	// When set to a value, will be returned by the ping endpoint.
	TestFeature string
	// Exists only for testing bool functionality. Boolean feature flags interpret "on" or "true" as true and
	// all other values as false.
	TestBoolFeature bool

	// Enable the remote cluster service for shared channels.
	EnableRemoteClusterService bool

	// Enable DMs and GMs for shared channels.
	EnableSharedChannelsDMs bool

	// Enable plugins in shared channels.
	EnableSharedChannelsPlugins bool

	// Enable synchronization of channel members in shared channels
	EnableSharedChannelsMemberSync bool

	// Enable syncing all users for remote clusters in shared channels
	EnableSyncAllUsersForRemoteCluster bool

	// AppsEnabled toggles the Apps framework functionalities both in server and client side
	AppsEnabled bool

	PermalinkPreviews bool

	NormalizeLdapDNs bool

	// Enable WYSIWYG text editor
	WysiwygEditor bool

	OnboardingTourTips bool

	DeprecateCloudFree bool

	EnableExportDirectDownload bool

	MoveThreadsEnabled bool

	StreamlinedMarketplace bool

	CloudIPFiltering bool
	ConsumePostHook  bool

	CloudAnnualRenewals    bool
	CloudDedicatedExportUI bool

	ChannelBookmarks bool

	WebSocketEventScope bool

	NotificationMonitoring bool

	ExperimentalAuditSettingsSystemConsoleUI bool

	CustomProfileAttributes bool

	AttributeBasedAccessControl bool

	ContentFlagging bool

	// DEPRECATED: Mobile SSO SAML code-exchange flow - disabled by default
	// This feature is deprecated and will be removed in a future release.
	// Mobile clients should use the direct SSO callback flow with srv parameter verification.
	MobileSSOCodeExchange bool

	// FEATURE_FLAG_REMOVAL: EnforceLogPathRoot - remove this once every supported
	// release carries the flag and enforcement becomes unconditional (MM-70595).
	// When on, a log or audit file path resolving outside the logging root
	// (MM_LOG_PATH, or the default logs dir) aborts server startup and is rejected
	// on config save. When off, the same paths only produce an error log line.
	EnforceLogPathRoot bool

	// FEATURE_FLAG_REMOVAL: SamlResponseXMLLimits - Remove this kill switch once
	// the bound on SAML login responses is proven in production (MM-72158). When
	// on, a SAML response whose XML, including its decrypted assertions, has too
	// many elements or attributes, or too many encrypted assertions, is rejected
	// before it is parsed.
	SamlResponseXMLLimits bool

	// FEATURE_FLAG_REMOVAL: WebSocketFrameLimits - Remove this kill switch once
	// the bound on websocket request frames is proven in production (MM-72315).
	// When on, a websocket request whose nesting depth or value count exceeds the
	// limits for its connection is rejected before it is decoded, msgpack
	// extension values are rejected, and frames from unauthenticated connections
	// are not passed to plugins.
	WebSocketFrameLimits bool

	// FEATURE_FLAG_REMOVAL: ContentTypeHeaderLimit - Remove this kill switch once
	// the bound on the Content-Type header is proven in production (MM-72884).
	// When on, a request whose Content-Type header exceeds 8 KiB is rejected with
	// 431 before any handler parses it.
	ContentTypeHeaderLimit bool
}

func (f *FeatureFlags) SetDefaults() {
	f.TestFeature = "off"
	f.TestBoolFeature = false
	f.EnableRemoteClusterService = false
	f.EnableSharedChannelsDMs = false
	f.EnableSharedChannelsMemberSync = false
	f.EnableSyncAllUsersForRemoteCluster = false
	f.EnableSharedChannelsPlugins = true
	f.AppsEnabled = false
	f.NormalizeLdapDNs = false
	f.DeprecateCloudFree = false
	f.WysiwygEditor = false
	f.OnboardingTourTips = true
	f.EnableExportDirectDownload = false
	f.MoveThreadsEnabled = false
	f.StreamlinedMarketplace = true
	f.CloudIPFiltering = false
	f.ConsumePostHook = false
	f.CloudAnnualRenewals = false
	f.CloudDedicatedExportUI = false
	f.ChannelBookmarks = true
	f.WebSocketEventScope = true
	f.NotificationMonitoring = true
	f.ExperimentalAuditSettingsSystemConsoleUI = true
	f.CustomProfileAttributes = true
	f.AttributeBasedAccessControl = true
	f.ContentFlagging = false
	f.MobileSSOCodeExchange = false
	f.EnforceLogPathRoot = false

	f.SamlResponseXMLLimits = true

	f.WebSocketFrameLimits = true

	f.ContentTypeHeaderLimit = true
}

// ToMap returns the feature flags as a map[string]string
// Supports boolean and string feature flags.
func (f *FeatureFlags) ToMap() map[string]string {
	refStructVal := reflect.ValueOf(*f)
	refStructType := reflect.TypeOf(*f)
	ret := make(map[string]string)
	for i := 0; i < refStructVal.NumField(); i++ {
		refFieldVal := refStructVal.Field(i)
		if !refFieldVal.IsValid() {
			continue
		}
		refFieldType := refStructType.Field(i)
		switch refFieldType.Type.Kind() {
		case reflect.Bool:
			ret[refFieldType.Name] = strconv.FormatBool(refFieldVal.Bool())
		default:
			ret[refFieldType.Name] = refFieldVal.String()
		}
	}

	return ret
}
