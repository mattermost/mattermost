// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"net/http"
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

	// Enable DMs and GMs for shared channels.
	EnableSharedChannelsDMs bool

	// Enable syncing all users for remote clusters in shared channels
	EnableSyncAllUsersForRemoteCluster bool

	// AppsEnabled toggles the Apps framework functionalities both in server and client side
	AppsEnabled bool

	NormalizeLdapDNs bool

	NotificationMonitoring bool

	// Mask non-held attribute values in the policy editor for delegated admins.
	AttributeValueMasking bool

	// Enable permission policies (file upload/download ABAC policies).
	//
	// This is the umbrella flag: when off, both ChannelPermissionPolicies
	// and PolicySimulation are also off regardless of their individual
	// settings. Use the IsChannelPermissionPoliciesEnabled() and
	// IsPolicySimulationEnabled() helpers below rather than checking
	// PermissionPolicies + the sub-flag manually at every call site —
	// they encapsulate the dependency so a future renaming /
	// consolidation only has to update one place.
	PermissionPolicies bool

	// Enable permission-rule actions (upload_file_attachment,
	// download_file_attachment) on channel-scope policies — and, on the
	// frontend, the Channel Settings → Permissions Policy tab that lets
	// channel admins configure them. Requires PermissionPolicies. Read
	// via FeatureFlags.IsChannelPermissionPoliciesEnabled() so the
	// PermissionPolicies dependency is enforced at every call site.
	ChannelPermissionPolicies bool

	// Enable the "Simulate access" preview UX and its backing
	// /cel/simulate_users endpoint. Requires PermissionPolicies. Read
	// via FeatureFlags.IsPolicySimulationEnabled() so the
	// PermissionPolicies dependency is enforced at every call site.
	PolicySimulation bool

	// FEATURE_FLAG_REMOVAL: TeamPermissionPolicies - Remove this when the feature is GA.
	// Lets team admins add or change permission rules on their team's
	// policy. Requires PermissionPolicies. Read via
	// FeatureFlags.IsTeamPermissionPoliciesEnabled(). With it off, existing
	// team permission rules can still be removed.
	TeamPermissionPolicies bool

	// FEATURE_FLAG_REMOVAL: ChannelPermissionActions - Remove this when the feature is GA.
	// Gates the channel permission actions (channel_read_access,
	// channel_write_access, channel_management_access) on permission
	// and channel policies. When off, saving a policy that uses one is rejected,
	// the webapp doesn't offer them, and rules already stored aren't enforced.
	ChannelPermissionActions bool

	ContentFlagging bool

	EnableMattermostEntry bool

	// DEPRECATED: Mobile SSO SAML code-exchange flow - disabled by default
	// This feature is deprecated and will be removed in a future release.
	// Mobile clients should use the direct SSO callback flow with srv parameter verification.
	MobileSSOCodeExchange bool

	// Enable the SHIFT+ESC combo to mark _all_ chats, messages, and channels as read
	EnableShiftEscapeToMarkAllRead bool

	// FEATURE_FLAG_REMOVAL: AutoTranslation - Remove this when MVP is to be released
	// Enable auto-translation feature for messages in channels
	AutoTranslation bool

	// Enable the entities framework: detect enrichable tokens in posts.
	Entities bool

	// Enable classification markings for banners at the system and channel level
	ClassificationMarkings bool

	// Enable burn-on-read messages that automatically delete after viewing
	BurnOnRead bool

	// FEATURE_FLAG_REMOVAL: EnableAIPluginBridge
	EnableAIPluginBridge bool

	// FEATURE_FLAG_REMOVAL: EnableAIRecaps - Remove this when GA is released
	EnableAIRecaps bool

	// FEATURE_FLAG_REMOVAL: EnableDocs - Remove this when GA is released
	// Enable the Docs (spaces and pages) feature within Mattermost channels
	EnableDocs bool

	// FEATURE_FLAG_REMOVAL: ProductRail - Remove this when GA is released
	// Show a navigation rail beside the team sidebar for switching between Channels, Threads and products
	ProductRail bool

	// Enable LIKE-based CJK (Chinese, Japanese, Korean) search for PostgreSQL
	CJKSearch bool

	// Collect plugin metrics and serve them on the /metrics endpoint
	AggregatePluginMetrics bool

	// ManagedChannelCategories enables server-side managed sidebar category enforcement (Enterprise).
	ManagedChannelCategories bool

	// Enable collection of request-provided session attributes (user agent, IP address, etc.).
	SessionAttributes bool

	// Gates the Post Attributes feature (post fields in the access_control property group).
	PostAttributes bool

	// FEATURE_FLAG_REMOVAL: DiscoverableChannels - Remove this when the feature is GA.
	// Gates the per-channel Discoverable toggle and the channel-join-request flow that lets
	// non-members find a private channel in Browse Channels and request to join it.
	DiscoverableChannels bool

	// Enable Mobile Ephemeral Mode for controlling data persistence on mobile devices
	MobileEphemeralMode bool

	// FEATURE_FLAG_REMOVAL: PropertyFieldRank - Remove this when the feature is GA.
	// Gates the "rank" custom profile attribute type: when off, the app layer
	// rejects creating a rank property field or converting an existing field to
	// rank, and the admin console hides the rank type option.
	PropertyFieldRank bool

	// FEATURE_FLAG_REMOVAL: PropertyFieldGraph - Remove this when the feature is GA.
	// Gates the "graph" property field type: when off, the app layer rejects
	// creating a graph property field. Converting a field to or from graph is
	// refused whatever this flag says — see App.graphPropertyFieldGate for what
	// the flag does and does not restrict.
	PropertyFieldGraph bool

	// FEATURE_FLAG_REMOVAL: PropertyFieldPermissionsV3 - Remove this when the feature is GA.
	// Gates whether the server serves the v3 property field payload: the typed
	// `permissions` object, stripped per caller, and the write rules that go with
	// it. A v3 group with this off keeps serving the v2 columns-and-attrs shape.
	// It does not gate the conversion of stored settings, which runs regardless.
	PropertyFieldPermissionsV3 bool

	// Gates only adding a bounds rule or a write_once or set_on_create lock to a
	// property field.
	// Adding also needs PropertyFieldPermissionsV3 on; with it off, adding is
	// refused whatever this flag says.
	// Reading bounds, removing them and enforcing stored ones never depend on it,
	// so turning it off never removes a protection.
	PropertyFieldBounds bool

	TeamMembershipAccessControl bool

	// Enable channel attributes (Smart Labels, banners) powered by the Properties API.
	ChannelAttributes bool

	// ChannelAttributesRequired gates the "required attribute" enforcement
	// sub-behavior of ChannelAttributes. Must be true for enforcement to be
	// active. Default false = enforcement off until explicitly enabled, matching
	// standard Mattermost feature flag lifecycle.
	ChannelAttributesRequired bool

	// FEATURE_FLAG_REMOVAL: ResourceAttributesInPolicies - Remove this when the
	// feature is GA. Gates access rules that compare a user's attributes against
	// the accessed channel's (resource.attributes.*): when off, the autocomplete
	// endpoint omits channel-object-type fields, so no editor offers them, and
	// saving a policy that references one is rejected. It does NOT gate
	// evaluation — a rule stored while the flag was on keeps being enforced,
	// because such rules deny on a missing channel value and silently dropping
	// enforcement would empty every channel the policy governs.
	ResourceAttributesInPolicies bool

	// Enable the new mm_blocks Interactive Messages framework
	MmBlocksEnabled bool

	// ClusterGracefulDrain enables waiting for peer silence before closing the gossip
	// socket during shutdown. Otherwise, peers keep sending messages before the gossip
	// leave message finishes propagating and spam the logs with errors about the peer
	// being unreachable.
	ClusterGracefulDrain bool

	// Enable verifying plugin signatures against the MFI public key, in addition to the
	// existing hard-coded Mattermost public key and any admin-configured public keys.
	EnableMFIPluginSignaturePublicKey bool

	// FEATURE_FLAG_REMOVAL: RecurringScheduledPosts - Remove this when the feature is GA.
	RecurringScheduledPosts bool

	// Gates post delivery audit logging. Enabling it requires a server restart, since it
	// controls whether the /api/v4/delivery_tracking routes are registered.
	PostDeliveryTracking bool

	// FEATURE_FLAG_REMOVAL: EnforceLogPathRoot - remove this once every supported
	// release carries the flag and enforcement becomes unconditional (MM-70595).
	// When on, a log or audit file path resolving outside the logging root
	// (MM_LOG_PATH, or the default logs dir) aborts server startup and is rejected
	// on config save. When off, the same paths only produce an error log line.
	EnforceLogPathRoot bool

	// HealthDashboard replaces the Workspace Optimization dashboard with the rules-driven
	// Health Dashboard.
	HealthDashboard bool

	// EnableBrotliCompression negotiates Brotli compression for API responses with
	// clients that advertise support for it, falling back to gzip otherwise. Requires
	// WebserverMode to be "gzip".
	EnableBrotliCompression bool

	// Passkeys enables passkey (WebAuthn) enrollment and login settings.
	Passkeys bool

	// FEATURE_FLAG_REMOVAL: OpenIdAttributeSync - Remove this kill switch once
	// OpenID Connect attribute sync is proven in production. Gates syncing user
	// attributes from OpenID Connect claims at sign-in: when off, no claims are
	// read and no values are written, and new openid links are refused. Fields
	// already linked keep their link, and their values stay sync-locked and
	// untouched.
	OpenIdAttributeSync bool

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

	// FEATURE_FLAG_REMOVAL: PluginEventBus - Remove this when the plugin event bus is GA.
	// Gates the plugin event bus: registering events and actions, subscriptions, emits and
	// action calls between plugins. While off, every event bus API method returns
	// ErrEventBusDisabled and no event bus hook is invoked.
	PluginEventBus bool
}

func (f *FeatureFlags) SetDefaults() {
	f.TestFeature = "off"
	f.TestBoolFeature = false
	f.ClusterGracefulDrain = true
	f.EnableSharedChannelsDMs = false
	f.EnableSyncAllUsersForRemoteCluster = false
	f.AppsEnabled = false
	f.NormalizeLdapDNs = false
	f.NotificationMonitoring = true
	f.AttributeValueMasking = true
	f.PermissionPolicies = true
	f.TeamMembershipAccessControl = true
	f.ResourceAttributesInPolicies = true
	f.ChannelPermissionPolicies = true
	f.PolicySimulation = true
	f.TeamPermissionPolicies = false
	f.ChannelPermissionActions = true
	f.ContentFlagging = true
	f.EnableMattermostEntry = true

	// DEPRECATED: Disabled by default - mobile clients use direct SSO callback flow
	f.MobileSSOCodeExchange = false
	f.EnableShiftEscapeToMarkAllRead = false

	f.AutoTranslation = true

	f.Entities = false

	f.ClassificationMarkings = true

	f.BurnOnRead = true

	// FEATURE_FLAG_REMOVAL: EnableAIPluginBridge - Remove this default when MVP is to be released
	f.EnableAIPluginBridge = false

	f.EnableAIRecaps = false

	f.EnableDocs = false

	f.ProductRail = false

	f.CJKSearch = true

	f.AggregatePluginMetrics = false

	f.ManagedChannelCategories = false

	f.SessionAttributes = true

	f.PostAttributes = true

	f.DiscoverableChannels = false

	f.MobileEphemeralMode = false

	f.PropertyFieldRank = true

	f.PropertyFieldGraph = true

	f.PropertyFieldPermissionsV3 = true

	f.PropertyFieldBounds = false

	f.ChannelAttributes = true

	f.ChannelAttributesRequired = false

	f.MmBlocksEnabled = true

	f.EnableMFIPluginSignaturePublicKey = true

	f.RecurringScheduledPosts = false

	f.PostDeliveryTracking = false

	f.EnforceLogPathRoot = false

	f.HealthDashboard = true

	f.EnableBrotliCompression = false

	f.Passkeys = false

	f.OpenIdAttributeSync = true

	f.SamlResponseXMLLimits = true

	f.WebSocketFrameLimits = true

	f.ContentTypeHeaderLimit = true

	f.PluginEventBus = false
}

// isValid rejects feature flag combinations that are no longer supported.
func (f *FeatureFlags) isValid() *AppError {
	// The Apps framework is being retired, so the server refuses to start
	// while the AppsEnabled feature flag is enabled.
	if f.AppsEnabled {
		return NewAppError("FeatureFlags.IsValid", "model.config.is_valid.feature_flags.apps_enabled.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

// IsChannelPermissionPoliciesEnabled reports whether channel-scope
// policies may carry permission-rule actions (file upload/download)
// and whether the Channel Settings → Permissions Policy tab should
// be exposed. Both the sub-flag AND the PermissionPolicies umbrella
// must be on — turning the umbrella off implicitly disables the
// sub-feature even if its own flag is on. Centralizing the
// dependency check here keeps every call site honest.
func (f *FeatureFlags) IsChannelPermissionPoliciesEnabled() bool {
	return f.PermissionPolicies && f.ChannelPermissionPolicies
}

// IsTeamPermissionPoliciesEnabled reports whether team policies may carry
// permission rules. Both TeamPermissionPolicies and the PermissionPolicies
// umbrella must be on.
func (f *FeatureFlags) IsTeamPermissionPoliciesEnabled() bool {
	return f.PermissionPolicies && f.TeamPermissionPolicies
}

// IsPolicySimulationEnabled reports whether the "Simulate access"
// preview UX and its backing /cel/simulate_users endpoint are
// available. Both the sub-flag AND the PermissionPolicies umbrella
// must be on — turning the umbrella off implicitly disables the
// sub-feature even if its own flag is on. Centralizing the
// dependency check here keeps every call site honest.
func (f *FeatureFlags) IsPolicySimulationEnabled() bool {
	return f.PermissionPolicies && f.PolicySimulation
}

// IsChannelAttributesRequiredEnabled reports whether the server enforces
// PropertyField.Attrs["required"] for channel attributes — refusing channel
// creation without a value, refusing writes that clear a required value, and
// refusing deletes of a set required value. Both the ChannelAttributes umbrella
// and the ChannelAttributesRequired sub-flag must be true.
func (f *FeatureFlags) IsChannelAttributesRequiredEnabled() bool {
	return f.ChannelAttributes && f.ChannelAttributesRequired
}

// ToMap returns the feature flags as a map[string]string
// Supports boolean and string feature flags.
func (f *FeatureFlags) ToMap() map[string]string {
	refStructVal := reflect.ValueOf(*f)
	refStructType := reflect.TypeFor[FeatureFlags]()
	ret := make(map[string]string)
	for i := range refStructVal.NumField() {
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
