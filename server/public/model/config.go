// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/mattermost/ldap"
	"github.com/pkg/errors"
	"golang.org/x/net/http/httpguts"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/utils"
)

const (
	ConnSecurityNone     = ""
	ConnSecurityPlain    = "PLAIN"
	ConnSecurityTLS      = "TLS"
	ConnSecurityStarttls = "STARTTLS"

	ImageDriverLocal = "local"
	ImageDriverS3    = "amazons3"
	ImageDriverAzure = "azureblob"

	AzureAuthModeSharedKey         = "shared_key"
	AzureAuthModeDefaultCredential = "default_credential"

	// AzureCloudCommercial / AzureCloudGovernment select hardcoded Azure
	// service endpoints so admins do not have to spell out the suffix
	// for the well-known clouds. AzureCloudCustom hands control to the
	// admin: FileSettings.AzureEndpoint becomes the full service URL,
	// scheme and storage account included, and Mattermost passes it to
	// the SDK unchanged. Use this for Azurite, reverse proxies, or any
	// other non-default deployment topology.
	AzureCloudCommercial = "commercial"
	AzureCloudGovernment = "government"
	AzureCloudCustom     = "custom"

	DatabaseDriverPostgres = "postgres"

	// MinimumPostgresMajorVersion is the oldest PostgreSQL major version the server supports.
	// When changing it, add an entry for the release to postgresMinimums in
	// platform/shared/healthcheck/rules/database/server.go.
	MinimumPostgresMajorVersion = 15

	SearchengineElasticsearch = "elasticsearch"

	MinioAccessKey = "minioaccesskey"
	MinioSecretKey = "miniosecretkey"
	MinioBucket    = "mattermost-test"

	PasswordMaximumLength     = 72
	PasswordMinimumLength     = 5
	PasswordFIPSMinimumLength = 14

	ServiceGitlab = "gitlab"

	ServiceGoogle    = "google"
	ServiceOffice365 = "office365"
	ServiceOpenid    = "openid"

	GenericNoChannelNotification = "generic_no_channel"
	GenericNotification          = "generic"
	GenericNotificationServer    = "https://push-test.mattermost.com"
	MmSupportAdvisorAddress      = "support-advisor@mattermost.com"
	FullNotification             = "full"
	IdLoadedNotification         = "id_loaded"

	DirectMessageAny  = "any"
	DirectMessageTeam = "team"

	ShowUsername         = "username"
	ShowNicknameFullName = "nickname_full_name"
	ShowFullName         = "full_name"

	PermissionsAll          = "all"
	PermissionsChannelAdmin = "channel_admin"
	PermissionsTeamAdmin    = "team_admin"
	PermissionsSystemAdmin  = "system_admin"

	FakeSetting = "********************************"

	// SanitizedPassword is the placeholder used for redacting passwords in data sources
	SanitizedPassword = "****"

	RestrictEmojiCreationAll         = "all"
	RestrictEmojiCreationAdmin       = "admin"
	RestrictEmojiCreationSystemAdmin = "system_admin"

	PermissionsDeletePostAll         = "all"
	PermissionsDeletePostTeamAdmin   = "team_admin"
	PermissionsDeletePostSystemAdmin = "system_admin"

	GroupUnreadChannelsDisabled   = "disabled"
	GroupUnreadChannelsDefaultOn  = "default_on"
	GroupUnreadChannelsDefaultOff = "default_off"

	CollapsedThreadsDisabled   = "disabled"
	CollapsedThreadsDefaultOn  = "default_on"
	CollapsedThreadsDefaultOff = "default_off"
	CollapsedThreadsAlwaysOn   = "always_on"

	DefaultMessageEditorMarkdown = "markdown"
	DefaultMessageEditorRichText = "rich_text"

	PasskeyEnrollmentPromptAfterLogin = "after_login"
	PasskeyEnrollmentPromptNever      = "never"

	EmailBatchingBufferSize = 256
	EmailBatchingInterval   = 30

	EmailNotificationContentsFull    = "full"
	EmailNotificationContentsGeneric = "generic"

	CacheTypeLRU   = "lru"
	CacheTypeRedis = "redis"

	SitenameMaxLength = 30

	ServiceSettingsDefaultSiteURL                = "http://localhost:8065"
	ServiceSettingsDefaultTLSCertFile            = ""
	ServiceSettingsDefaultTLSKeyFile             = ""
	ServiceSettingsDefaultReadTimeout            = 300
	ServiceSettingsDefaultWriteTimeout           = 300
	ServiceSettingsDefaultIdleTimeout            = 60
	ServiceSettingsDefaultShutdownDelaySeconds   = 5
	ServiceSettingsDefaultWebSocketDrainSeconds  = 10
	ServiceSettingsDefaultShutdownTimeoutSeconds = 10
	ServiceSettingsDefaultMaxLoginAttempts       = 10
	ServiceSettingsDefaultAllowCorsFrom          = ""
	ServiceSettingsDefaultListenAndAddress       = ":8065"
	ServiceSettingsDefaultGiphySdkKeyTest        = "s0glxvzVg9azvPipKxcPLpXV0q1x1fVP"
	ServiceSettingsDefaultDeveloperFlags         = ""
	ServiceSettingsDefaultUniqueReactionsPerPost = 50
	ServiceSettingsDefaultMaxURLLength           = 2048
	ServiceSettingsMaxUniqueReactionsPerPost     = 500

	ServiceSettingsDefaultMaxEmailInvitationsPerUserPerHour    = 20
	ServiceSettingsMaxEmailInvitationsPerUserPerHourUpperLimit = 1000

	TeamSettingsDefaultSiteName              = "Mattermost"
	TeamSettingsDefaultMaxUsersPerTeam       = 0
	TeamSettingsDefaultMaxChannelsPerTeam    = 0
	TeamSettingsDefaultCustomBrandText       = ""
	TeamSettingsDefaultCustomDescriptionText = ""
	TeamSettingsDefaultUserStatusAwayTimeout = 300

	TeamSettingsLockProfileFieldsNone            = "none"
	TeamSettingsLockProfileFieldsNameAndUsername = "name_and_username"
	TeamSettingsLockProfileFieldsAll             = "all"

	SqlSettingsDefaultDataSource = "postgres://mmuser:mostest_password@localhost/mattermost_test?sslmode=disable&connect_timeout=10&binary_parameters=yes"

	FileSettingsDefaultDirectory                   = "./data/"
	FileSettingsDefaultS3UploadPartSizeBytes       = 5 * 1024 * 1024   // 5MB
	FileSettingsDefaultS3ExportUploadPartSizeBytes = 100 * 1024 * 1024 // 100MB

	// maxAzureRequestTimeoutMilliseconds caps the per-request timeout so a
	// hung Azure call cannot keep a goroutine open indefinitely. Ten minutes
	// is well beyond any realistic single-request workload and matches the
	// upper end of Azure SDK retry guidance.
	maxAzureRequestTimeoutMilliseconds = 10 * 60 * 1000

	ImportSettingsDefaultDirectory     = "./import"
	ImportSettingsDefaultRetentionDays = 30

	ExportSettingsDefaultDirectory     = "./export"
	ExportSettingsDefaultRetentionDays = 30

	EmailSettingsDefaultFeedbackOrganization = ""

	SupportSettingsDefaultTermsOfServiceLink = "https://mattermost.com/pl/terms-of-use/"
	SupportSettingsDefaultPrivacyPolicyLink  = "https://mattermost.com/pl/privacy-policy/"
	SupportSettingsDefaultAboutLink          = "https://mattermost.com/pl/about-mattermost"
	SupportSettingsDefaultHelpLink           = "https://mattermost.com/pl/help/"
	SupportSettingsDefaultReportAProblemLink = "https://mattermost.com/pl/report-a-bug"
	SupportSettingsDefaultSupportEmail       = ""
	SupportSettingsDefaultReAcceptancePeriod = 365

	SupportSettingsReportAProblemTypeLink    = "link"
	SupportSettingsReportAProblemTypeMail    = "email"
	SupportSettingsReportAProblemTypeHidden  = "hidden"
	SupportSettingsReportAProblemTypeDefault = "default"
	SupportSettingsDefaultReportAProblemType = SupportSettingsReportAProblemTypeDefault

	LdapSettingsDefaultFirstNameAttribute        = ""
	LdapSettingsDefaultLastNameAttribute         = ""
	LdapSettingsDefaultEmailAttribute            = ""
	LdapSettingsDefaultUsernameAttribute         = ""
	LdapSettingsDefaultNicknameAttribute         = ""
	LdapSettingsDefaultIdAttribute               = ""
	LdapSettingsDefaultPositionAttribute         = ""
	LdapSettingsDefaultLoginFieldName            = ""
	LdapSettingsDefaultGroupDisplayNameAttribute = ""
	LdapSettingsDefaultGroupIdAttribute          = ""
	LdapSettingsDefaultPictureAttribute          = ""
	LdapSettingsDefaultMaximumLoginAttempts      = 10

	SamlSettingsDefaultIdAttribute        = ""
	SamlSettingsDefaultGuestAttribute     = ""
	SamlSettingsDefaultAdminAttribute     = ""
	SamlSettingsDefaultFirstNameAttribute = ""
	SamlSettingsDefaultLastNameAttribute  = ""
	SamlSettingsDefaultEmailAttribute     = ""
	SamlSettingsDefaultUsernameAttribute  = ""
	SamlSettingsDefaultNicknameAttribute  = ""
	SamlSettingsDefaultLocaleAttribute    = ""
	SamlSettingsDefaultPositionAttribute  = ""

	SamlSettingsSignatureAlgorithmSha1    = "RSAwithSHA1"
	SamlSettingsSignatureAlgorithmSha256  = "RSAwithSHA256"
	SamlSettingsSignatureAlgorithmSha512  = "RSAwithSHA512"
	SamlSettingsDefaultSignatureAlgorithm = SamlSettingsSignatureAlgorithmSha256

	SamlSettingsCanonicalAlgorithmC14n    = "Canonical1.0"
	SamlSettingsCanonicalAlgorithmC14n11  = "Canonical1.1"
	SamlSettingsDefaultCanonicalAlgorithm = SamlSettingsCanonicalAlgorithmC14n

	NativeappSettingsDefaultAppDownloadLink        = "https://mattermost.com/pl/download-apps"
	NativeappSettingsDefaultAndroidAppDownloadLink = "https://mattermost.com/pl/android-app/"
	NativeappSettingsDefaultIosAppDownloadLink     = "https://mattermost.com/pl/ios-app/"

	ExperimentalSettingsDefaultLinkMetadataTimeoutMilliseconds                       = 5000
	ExperimentalSettingsDefaultUsersStatusAndProfileFetchingPollIntervalMilliseconds = 3000

	AnalyticsSettingsDefaultMaxUsersForStatistics = 2500

	AnnouncementSettingsDefaultBannerColor                  = "#f2a93b"
	AnnouncementSettingsDefaultBannerTextColor              = "#333333"
	AnnouncementSettingsDefaultNoticesJsonURL               = "https://notices.mattermost.com/"
	AnnouncementSettingsDefaultNoticesFetchFrequencySeconds = 3600

	AutoTranslationDefaultWorkers = 6

	TeamSettingsDefaultTeamText = "default"

	ElasticsearchSettingsDefaultConnectionURL               = "http://localhost:9200"
	ElasticsearchSettingsDefaultUsername                    = "elastic"
	ElasticsearchSettingsDefaultPassword                    = "changeme"
	ElasticsearchSettingsDefaultPostIndexReplicas           = 1
	ElasticsearchSettingsDefaultPostIndexShards             = 1
	ElasticsearchSettingsDefaultChannelIndexReplicas        = 1
	ElasticsearchSettingsDefaultChannelIndexShards          = 1
	ElasticsearchSettingsDefaultUserIndexReplicas           = 1
	ElasticsearchSettingsDefaultUserIndexShards             = 1
	ElasticsearchSettingsDefaultAggregatePostsAfterDays     = 365
	ElasticsearchSettingsDefaultPostsAggregatorJobStartTime = "03:00"
	ElasticsearchSettingsDefaultIndexPrefix                 = ""
	ElasticsearchSettingsDefaultLiveIndexingBatchSize       = 10
	ElasticsearchSettingsDefaultRequestTimeoutSeconds       = 30
	ElasticsearchSettingsDefaultBatchSize                   = 10000
	ElasticsearchSettingsESBackend                          = "elasticsearch"
	ElasticsearchSettingsOSBackend                          = "opensearch"

	DataRetentionSettingsDefaultMessageRetentionDays           = 365
	DataRetentionSettingsDefaultMessageRetentionHours          = 0
	DataRetentionSettingsDefaultFileRetentionDays              = 365
	DataRetentionSettingsDefaultFileRetentionHours             = 0
	DataRetentionSettingsDefaultDeletionJobStartTime           = "02:00"
	DataRetentionSettingsDefaultBatchSize                      = 3000
	DataRetentionSettingsDefaultTimeBetweenBatchesMilliseconds = 100
	DataRetentionSettingsDefaultRetentionIdsBatchSize          = 100

	OutgoingIntegrationRequestsDefaultTimeout = 30

	PluginSettingsDefaultDirectory          = "./plugins"
	PluginSettingsDefaultClientDirectory    = "./client/plugins"
	PluginSettingsDefaultEnableMarketplace  = true
	PluginSettingsDefaultMarketplaceURL     = "https://api.integrations.mattermost.com"
	PluginSettingsOldMarketplaceURL         = "https://marketplace.integrations.mattermost.com"
	PluginSettingsDefaultHookTimeoutSeconds = 30

	PluginSettingsDefaultEventBusMaxQueueSize = 1000
	PluginSettingsDefaultEventBusMaxWorkers   = 8
	PluginSettingsDefaultEventBusRootRate     = 10
	PluginSettingsDefaultEventBusRootBurst    = 50

	EventBusActOnBehalfAllPlugins = "*"

	ComplianceExportDirectoryFormat                = "compliance-export-2006-01-02-15h04m"
	ComplianceExportPath                           = "export"
	ComplianceExportPathCLI                        = "cli"
	ComplianceExportTypeCsv                        = "csv"
	ComplianceExportTypeActiance                   = "actiance"
	ComplianceExportTypeGlobalrelay                = "globalrelay"
	ComplianceExportTypeGlobalrelayZip             = "globalrelay-zip"
	ComplianceExportChannelBatchSizeDefault        = 100
	ComplianceExportChannelHistoryBatchSizeDefault = 10

	GlobalrelayCustomerTypeA9     = "A9"
	GlobalrelayCustomerTypeA10    = "A10"
	GlobalrelayCustomerTypeCustom = "CUSTOM"

	GlobalRelayMsgTypeHeader     = "X-GlobalRelay-MsgType"
	GlobalRelayChannelNameHeader = "X-Mattermost-ChannelName"
	GlobalRelayChannelIDHeader   = "X-Mattermost-ChannelID"
	GlobalRelayChannelTypeHeader = "X-Mattermost-ChannelType"

	ImageProxyTypeLocal           = "local"
	ImageProxyTypeLegacyAtmosCamo = "atmos/camo"

	GoogleSettingsDefaultScope           = "profile email"
	GoogleSettingsDefaultAuthEndpoint    = "https://accounts.google.com/o/oauth2/v2/auth"
	GoogleSettingsDefaultTokenEndpoint   = "https://www.googleapis.com/oauth2/v4/token"
	GoogleSettingsDefaultUserAPIEndpoint = "https://people.googleapis.com/v1/people/me?personFields=names,emailAddresses,nicknames,metadata"

	Office365SettingsDefaultScope           = "User.Read"
	Office365SettingsDefaultAuthEndpoint    = "https://login.microsoftonline.com/common/oauth2/v2.0/authorize"
	Office365SettingsDefaultTokenEndpoint   = "https://login.microsoftonline.com/common/oauth2/v2.0/token"
	Office365SettingsDefaultUserAPIEndpoint = "https://graph.microsoft.com/v1.0/me"

	CloudSettingsDefaultCwsURL        = "https://customers.mattermost.com"
	CloudSettingsDefaultCwsAPIURL     = "https://portal.internal.prod.cloud.mattermost.com"
	CloudSettingsDefaultCwsURLTest    = "https://portal.test.cloud.mattermost.com"
	CloudSettingsDefaultCwsAPIURLTest = "https://api.internal.test.cloud.mattermost.com"

	OpenidSettingsDefaultScope = "profile openid email"

	LocalModeSocketPath = "/var/tmp/mattermost_local.socket"

	ConnectedWorkspacesSettingsDefaultMaxPostsPerSync     = 50 // a bit more than 4 typical screenfulls of posts
	ConnectedWorkspacesSettingsDefaultMemberSyncBatchSize = 20 // optimal batch size for syncing channel members

	// These storage classes are the valid values for the x-amz-storage-class header. More documentation here https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html#AmazonS3-PutObject-request-header-StorageClass
	StorageClassStandard           = "STANDARD"
	StorageClassReducedRedundancy  = "REDUCED_REDUNDANCY"
	StorageClassStandardIA         = "STANDARD_IA"
	StorageClassOnezoneIA          = "ONEZONE_IA"
	StorageClassIntelligentTiering = "INTELLIGENT_TIERING"
	StorageClassGlacier            = "GLACIER"
	StorageClassDeepArchive        = "DEEP_ARCHIVE"
	StorageClassOutposts           = "OUTPOSTS"
	StorageClassGlacierIR          = "GLACIER_IR"
	StorageClassSnow               = "SNOW"
	StorageClassExpressOnezone     = "EXPRESS_ONEZONE"

	// MaxPersonalAccessTokenLifetimeDays is the upper bound accepted for
	// ServiceSettings.MaximumPersonalAccessTokenLifetimeDays. 100 years is well
	// past any realistic operational use and leaves ample headroom against
	// int64 overflow when computing token expiry millis.
	MaxPersonalAccessTokenLifetimeDays = 36500
)

func GetDefaultAppCustomURLSchemes() []string {
	return []string{"mmauth://", "mmauthbeta://"}
}

// globalRelayReservedHeaders are the headers the Global Relay EML export writes itself.
// A custom header may not reuse any of them: delivery re-parses From out of the generated
// EML to set the SMTP envelope sender, Global Relay routes on X-GlobalRelay-MsgType, and a
// duplicate Content-Type or Mime-Version makes the message unparseable.
var globalRelayReservedHeaders = map[string]struct{}{
	"from":                      {},
	"to":                        {},
	"subject":                   {},
	"content-transfer-encoding": {},
	"auto-submitted":            {},
	"precedence":                {},
	strings.ToLower(GlobalRelayMsgTypeHeader):     {},
	strings.ToLower(GlobalRelayChannelNameHeader): {},
	strings.ToLower(GlobalRelayChannelIDHeader):   {},
	strings.ToLower(GlobalRelayChannelTypeHeader): {},
	"date":         {},
	"mime-version": {},
	"content-type": {},
}

func IsGlobalRelayReservedHeader(name string) bool {
	_, ok := globalRelayReservedHeaders[strings.ToLower(name)]
	return ok
}

var ServerTLSSupportedCiphers = map[string]uint16{
	"TLS_RSA_WITH_RC4_128_SHA":                tls.TLS_RSA_WITH_RC4_128_SHA,
	"TLS_RSA_WITH_3DES_EDE_CBC_SHA":           tls.TLS_RSA_WITH_3DES_EDE_CBC_SHA,
	"TLS_RSA_WITH_AES_128_CBC_SHA":            tls.TLS_RSA_WITH_AES_128_CBC_SHA,
	"TLS_RSA_WITH_AES_256_CBC_SHA":            tls.TLS_RSA_WITH_AES_256_CBC_SHA,
	"TLS_RSA_WITH_AES_128_CBC_SHA256":         tls.TLS_RSA_WITH_AES_128_CBC_SHA256,
	"TLS_RSA_WITH_AES_128_GCM_SHA256":         tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
	"TLS_RSA_WITH_AES_256_GCM_SHA384":         tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
	"TLS_ECDHE_ECDSA_WITH_RC4_128_SHA":        tls.TLS_ECDHE_ECDSA_WITH_RC4_128_SHA,
	"TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA":    tls.TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA,
	"TLS_ECDHE_ECDSA_WITH_AES_256_CBC_SHA":    tls.TLS_ECDHE_ECDSA_WITH_AES_256_CBC_SHA,
	"TLS_ECDHE_RSA_WITH_RC4_128_SHA":          tls.TLS_ECDHE_RSA_WITH_RC4_128_SHA,
	"TLS_ECDHE_RSA_WITH_3DES_EDE_CBC_SHA":     tls.TLS_ECDHE_RSA_WITH_3DES_EDE_CBC_SHA,
	"TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA":      tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA,
	"TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA":      tls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA,
	"TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA256": tls.TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA256,
	"TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA256":   tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA256,
	"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256":   tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
	"TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256": tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
	"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384":   tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
	"TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384": tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
	"TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305":    tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
	"TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305":  tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305,
}

type ServiceSettings struct {
	SiteURL             *string `access:"environment_web_server,authentication_saml,write_restrictable,manage_system_write"`
	WebsocketURL        *string `access:"write_restrictable,cloud_restrictable"`
	LicenseFileLocation *string `access:"write_restrictable,cloud_restrictable"`                        // telemetry: none
	ListenAddress       *string `access:"environment_web_server,write_restrictable,cloud_restrictable"` // telemetry: none
	ProbeListenAddress  *string `access:"environment_web_server,write_restrictable,cloud_restrictable"` // telemetry: none
	ConnectionSecurity  *string `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	TLSCertFile         *string `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	TLSKeyFile          *string `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	TLSMinVer           *string `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	TLSStrictTransport  *bool   `access:"write_restrictable,cloud_restrictable"`
	// In seconds.
	TLSStrictTransportMaxAge               *int64   `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	TLSOverwriteCiphers                    []string `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	UseLetsEncrypt                         *bool    `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	LetsEncryptCertificateCacheFile        *string  `access:"environment_web_server,write_restrictable,cloud_restrictable"` // telemetry: none
	Forward80To443                         *bool    `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	TrustedProxyIPHeader                   []string `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	ReadTimeout                            *int     `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	WriteTimeout                           *int     `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	IdleTimeout                            *int     `access:"write_restrictable,cloud_restrictable"`
	ShutdownDelaySeconds                   *int     `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	WebSocketDrainSeconds                  *int     `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	ShutdownTimeoutSeconds                 *int     `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	MaximumLoginAttempts                   *int     `access:"authentication_password,write_restrictable,cloud_restrictable"`
	GoroutineHealthThreshold               *int     `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	EnableOAuthServiceProvider             *bool    `access:"integrations_integration_management"`
	EnableDynamicClientRegistration        *bool    `access:"integrations_integration_management"`
	DCRRedirectURIAllowlist                []string `access:"integrations_integration_management"`
	EnableIncomingWebhooks                 *bool    `access:"integrations_integration_management"`
	EnableOutgoingWebhooks                 *bool    `access:"integrations_integration_management"`
	EnableOutgoingOAuthConnections         *bool    `access:"integrations_integration_management"`
	EnableCommands                         *bool    `access:"integrations_integration_management"`
	OutgoingIntegrationRequestsTimeout     *int64   `access:"integrations_integration_management"` // In seconds.
	EnablePostUsernameOverride             *bool    `access:"integrations_integration_management"`
	EnablePostIconOverride                 *bool    `access:"integrations_integration_management"`
	GoogleDeveloperKey                     *string  `access:"site_posts,write_restrictable,cloud_restrictable"`
	EnableLinkPreviews                     *bool    `access:"site_posts"`
	EnablePermalinkPreviews                *bool    `access:"site_posts"`
	RestrictLinkPreviews                   *string  `access:"site_posts"`
	EnableTesting                          *bool    `access:"environment_developer,write_restrictable,cloud_restrictable,manage_system_write"`
	EnableDeveloper                        *bool    `access:"environment_developer,write_restrictable,cloud_restrictable"`
	DeveloperFlags                         *string  `access:"environment_developer,cloud_restrictable"`
	EnableClientPerformanceDebugging       *bool    `access:"environment_developer,write_restrictable,cloud_restrictable"`
	EnableSecurityFixAlert                 *bool    `access:"site_notices,write_restrictable,cloud_restrictable"`
	EnableInsecureOutgoingConnections      *bool    `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	AllowedUntrustedInternalConnections    *string  `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	EnableMultifactorAuthentication        *bool    `access:"authentication_mfa"`
	EnforceMultifactorAuthentication       *bool    `access:"authentication_mfa"`
	EnablePasskeyEnrollment                *bool    `access:"authentication_passkeys"`
	PasskeyEnrollmentPrompt                *string  `access:"authentication_passkeys"`
	EnablePasskeyLogin                     *bool    `access:"authentication_passkeys"`
	EnableUserAccessTokens                 *bool    `access:"integrations_integration_management"`
	MaximumPersonalAccessTokenLifetimeDays *int     `access:"integrations_integration_management"`
	AllowCorsFrom                          *string  `access:"integrations_cors,write_restrictable,cloud_restrictable"`
	CorsExposedHeaders                     *string  `access:"integrations_cors,write_restrictable,cloud_restrictable"`
	CorsAllowCredentials                   *bool    `access:"integrations_cors,write_restrictable,cloud_restrictable"`
	CorsDebug                              *bool    `access:"integrations_cors,write_restrictable,cloud_restrictable"`
	AllowCookiesForSubdomains              *bool    `access:"write_restrictable,cloud_restrictable"`
	ExtendSessionLengthWithActivity        *bool    `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`
	TerminateSessionsOnPasswordChange      *bool    `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`

	// Deprecated
	SessionLengthWebInDays  *int `access:"environment_session_lengths,write_restrictable,cloud_restrictable"` // telemetry: none
	SessionLengthWebInHours *int `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`
	// Deprecated
	SessionLengthMobileInDays  *int `access:"environment_session_lengths,write_restrictable,cloud_restrictable"` // telemetry: none
	SessionLengthMobileInHours *int `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`
	// Deprecated
	SessionLengthSSOInDays  *int `access:"environment_session_lengths,write_restrictable,cloud_restrictable"` // telemetry: none
	SessionLengthSSOInHours *int `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`

	SessionCacheInMinutes                             *int    `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`
	SessionIdleTimeoutInMinutes                       *int    `access:"environment_session_lengths,write_restrictable,cloud_restrictable"`
	WebsocketSecurePort                               *int    `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	WebsocketPort                                     *int    `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	WebserverMode                                     *string `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	EnableGifPicker                                   *bool   `access:"integrations_gif"`
	GiphySdkKey                                       *string `access:"integrations_gif"`
	EnableCustomEmoji                                 *bool   `access:"site_emoji"`
	EnableEmojiPicker                                 *bool   `access:"site_emoji"`
	PostEditTimeLimit                                 *int    `access:"user_management_permissions"`
	TimeBetweenUserTypingUpdatesMilliseconds          *int64  `access:"site_posts,write_restrictable,cloud_restrictable"`
	EnableCrossTeamSearch                             *bool   `access:"write_restrictable,cloud_restrictable"`
	EnablePostSearch                                  *bool   `access:"write_restrictable,cloud_restrictable"`
	EnableFileSearch                                  *bool   `access:"site_file_sharing_and_downloads,write_restrictable"`
	MinimumHashtagLength                              *int    `access:"environment_database,write_restrictable,cloud_restrictable"`
	EnableUserTypingMessages                          *bool   `access:"site_posts,write_restrictable,cloud_restrictable"`
	EnableChannelViewedMessages                       *bool   `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	EnableUserStatuses                                *bool   `access:"write_restrictable,cloud_restrictable"`
	ExperimentalEnableAuthenticationTransfer          *bool   `access:"experimental_features"`
	ClusterLogTimeoutMilliseconds                     *int    `access:"write_restrictable,cloud_restrictable"`
	EnableTutorial                                    *bool   `access:"site_customization"`
	EnableOnboardingFlow                              *bool   `access:"site_customization"`
	ExperimentalEnableDefaultChannelLeaveJoinMessages *bool   `access:"experimental_features"`
	ExperimentalGroupUnreadChannels                   *string `access:"experimental_features"`
	EnableAPITeamDeletion                             *bool
	EnableAPITriggerAdminNotifications                *bool
	EnableAPIUserDeletion                             *bool
	EnableAPIPostDeletion                             *bool
	EnableDesktopLandingPage                          *bool
	MinimumDesktopAppVersion                          *string `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	EnableHardenedMode                                *bool   `access:"environment_web_server"`
	ExperimentalEnableHardenedMode                    *bool   `json:",omitempty"` // Deprecated: use `EnableHardenedMode`.
	ExperimentalStrictCSRFEnforcement                 *bool   `access:"experimental_features,write_restrictable,cloud_restrictable"`
	EnableEmailInvitations                            *bool   `access:"authentication_signup"`
	MaxEmailInvitationsPerUserPerHour                 *int    `access:"authentication_signup,cloud_restrictable"`
	DisableBotsWhenOwnerIsDeactivated                 *bool   `access:"integrations_bot_accounts"`
	EnableBotAccountCreation                          *bool   `access:"integrations_bot_accounts"`
	EnableSVGs                                        *bool   `access:"site_posts"`
	EnableLatex                                       *bool   `access:"site_posts"`
	EnableInlineLatex                                 *bool   `access:"site_posts"`
	PostPriority                                      *bool   `access:"site_posts"`
	AllowPersistentNotifications                      *bool   `access:"site_posts"`
	AllowPersistentNotificationsForGuests             *bool   `access:"site_posts"`
	PersistentNotificationIntervalMinutes             *int    `access:"site_posts"`
	PersistentNotificationMaxCount                    *int    `access:"site_posts"`
	PersistentNotificationMaxRecipients               *int    `access:"site_posts"`
	EnableBurnOnRead                                  *bool   `access:"site_posts"`
	BurnOnReadDurationSeconds                         *int    `access:"site_posts"`
	BurnOnReadMaximumTimeToLiveSeconds                *int    `access:"site_posts"`
	BurnOnReadSchedulerFrequencySeconds               *int    `access:"site_posts,cloud_restrictable"`
	EnableAPIChannelDeletion                          *bool
	EnableLocalMode                                   *bool   `access:"cloud_restrictable"`
	LocalModeSocketLocation                           *string `access:"cloud_restrictable"` // telemetry: none
	EnableAWSMetering                                 *bool   // telemetry: none
	AWSMeteringTimeoutSeconds                         *int    `access:"write_restrictable,cloud_restrictable"`         // telemetry: none
	SplitKey                                          *string `access:"experimental_feature_flags,write_restrictable"` // telemetry: none
	FeatureFlagSyncIntervalSeconds                    *int    `access:"experimental_feature_flags,write_restrictable"` // telemetry: none
	DebugSplit                                        *bool   `access:"experimental_feature_flags,write_restrictable"` // telemetry: none
	ThreadAutoFollow                                  *bool   `access:"experimental_features"`
	CollapsedThreads                                  *string `access:"experimental_features"`
	ManagedResourcePaths                              *string `access:"environment_web_server,write_restrictable,cloud_restrictable"`
	EnableCustomGroups                                *bool   `access:"site_users_and_teams"`
	AllowSyncedDrafts                                 *bool   `access:"site_posts"`
	DefaultMessageEditor                              *string `access:"site_posts"`
	UniqueEmojiReactionLimitPerPost                   *int    `access:"site_posts"`
	RefreshPostStatsRunTime                           *string `access:"site_users_and_teams"`
	MaximumPayloadSizeBytes                           *int64  `access:"environment_file_storage,write_restrictable,cloud_restrictable"`
	MaximumURLLength                                  *int    `access:"environment_file_storage,write_restrictable,cloud_restrictable"`
	ScheduledPosts                                    *bool   `access:"site_posts"`
	EnableWebHubChannelIteration                      *bool   `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	FrameAncestors                                    *string `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	DeleteAccountLink                                 *string `access:"site_users_and_teams,write_restrictable,cloud_restrictable"`
}

var MattermostGiphySdkKey string

func (s *ServiceSettings) CompressResponses() bool {
	return *s.WebserverMode == "gzip"
}

// CompressResponsesWithBrotli reports whether API responses should negotiate
// Brotli compression with clients that advertise support for it, falling back
// to gzip otherwise. Requires both gzip compression and the EnableBrotliCompression
// feature flag.
func (s *ServiceSettings) CompressResponsesWithBrotli(enableBrotliCompression bool) bool {
	return s.CompressResponses() && enableBrotliCompression
}

func (s *ServiceSettings) SetDefaults(isUpdate bool) {
	if s.EnableEmailInvitations == nil {
		// If the site URL is also not present then assume this is a clean install
		if s.SiteURL == nil {
			s.EnableEmailInvitations = new(false)
		} else {
			s.EnableEmailInvitations = new(true)
		}
	}

	if s.MaxEmailInvitationsPerUserPerHour == nil {
		s.MaxEmailInvitationsPerUserPerHour = new(ServiceSettingsDefaultMaxEmailInvitationsPerUserPerHour)
	}

	if s.SiteURL == nil {
		if s.EnableDeveloper != nil && *s.EnableDeveloper {
			s.SiteURL = new(ServiceSettingsDefaultSiteURL)
		} else {
			s.SiteURL = new("")
		}
	}

	if s.WebsocketURL == nil {
		s.WebsocketURL = new("")
	}

	if s.LicenseFileLocation == nil {
		s.LicenseFileLocation = new("")
	}

	if s.ListenAddress == nil {
		s.ListenAddress = new(ServiceSettingsDefaultListenAndAddress)
	}

	if s.ProbeListenAddress == nil {
		s.ProbeListenAddress = new("")
	}

	if s.EnableLinkPreviews == nil {
		s.EnableLinkPreviews = new(true)
	}

	if s.EnablePermalinkPreviews == nil {
		s.EnablePermalinkPreviews = new(true)
	}

	if s.RestrictLinkPreviews == nil {
		s.RestrictLinkPreviews = new("")
	}

	if s.EnableTesting == nil {
		s.EnableTesting = new(false)
	}

	if s.EnableDeveloper == nil {
		s.EnableDeveloper = new(false)
	}

	if s.DeveloperFlags == nil {
		s.DeveloperFlags = new("")
	}

	if s.EnableClientPerformanceDebugging == nil {
		s.EnableClientPerformanceDebugging = new(false)
	}

	if s.EnableSecurityFixAlert == nil {
		s.EnableSecurityFixAlert = new(true)
	}

	if s.EnableInsecureOutgoingConnections == nil {
		s.EnableInsecureOutgoingConnections = new(false)
	}

	if s.AllowedUntrustedInternalConnections == nil {
		s.AllowedUntrustedInternalConnections = new("")
	}

	if s.EnableMultifactorAuthentication == nil {
		s.EnableMultifactorAuthentication = new(false)
	}

	if s.EnforceMultifactorAuthentication == nil {
		s.EnforceMultifactorAuthentication = new(false)
	}

	if s.EnablePasskeyEnrollment == nil {
		s.EnablePasskeyEnrollment = new(false)
	}

	if s.PasskeyEnrollmentPrompt == nil {
		s.PasskeyEnrollmentPrompt = new(PasskeyEnrollmentPromptAfterLogin)
	}

	if s.EnablePasskeyLogin == nil {
		s.EnablePasskeyLogin = new(false)
	}

	if s.EnableUserAccessTokens == nil {
		s.EnableUserAccessTokens = new(false)
	}

	if s.MaximumPersonalAccessTokenLifetimeDays == nil {
		s.MaximumPersonalAccessTokenLifetimeDays = new(0)
	}

	if s.GoroutineHealthThreshold == nil {
		s.GoroutineHealthThreshold = new(-1)
	}

	if s.GoogleDeveloperKey == nil {
		s.GoogleDeveloperKey = new("")
	}

	if s.EnableOAuthServiceProvider == nil {
		s.EnableOAuthServiceProvider = new(true)
	}

	if s.EnableDynamicClientRegistration == nil {
		s.EnableDynamicClientRegistration = new(false)
	}

	if s.DCRRedirectURIAllowlist == nil {
		s.DCRRedirectURIAllowlist = []string{}
	}

	if s.EnableIncomingWebhooks == nil {
		s.EnableIncomingWebhooks = new(true)
	}

	if s.EnableOutgoingWebhooks == nil {
		s.EnableOutgoingWebhooks = new(true)
	}

	if s.EnableOutgoingOAuthConnections == nil {
		s.EnableOutgoingOAuthConnections = new(false)
	}

	if s.OutgoingIntegrationRequestsTimeout == nil {
		s.OutgoingIntegrationRequestsTimeout = new(int64(OutgoingIntegrationRequestsDefaultTimeout))
	}

	if s.ConnectionSecurity == nil {
		s.ConnectionSecurity = new("")
	}

	if s.TLSKeyFile == nil {
		s.TLSKeyFile = new(ServiceSettingsDefaultTLSKeyFile)
	}

	if s.TLSCertFile == nil {
		s.TLSCertFile = new(ServiceSettingsDefaultTLSCertFile)
	}

	if s.TLSMinVer == nil {
		s.TLSMinVer = new("1.2")
	}

	if s.TLSStrictTransport == nil {
		s.TLSStrictTransport = new(false)
	}

	if s.TLSStrictTransportMaxAge == nil {
		s.TLSStrictTransportMaxAge = new(int64(63072000))
	}

	if s.TLSOverwriteCiphers == nil {
		s.TLSOverwriteCiphers = []string{}
	}

	if s.UseLetsEncrypt == nil {
		s.UseLetsEncrypt = new(false)
	}

	if s.LetsEncryptCertificateCacheFile == nil {
		s.LetsEncryptCertificateCacheFile = new("./config/letsencrypt.cache")
	}

	if s.ReadTimeout == nil {
		s.ReadTimeout = new(ServiceSettingsDefaultReadTimeout)
	}

	if s.WriteTimeout == nil {
		s.WriteTimeout = new(ServiceSettingsDefaultWriteTimeout)
	}

	if s.IdleTimeout == nil {
		s.IdleTimeout = new(ServiceSettingsDefaultIdleTimeout)
	}

	if s.ShutdownDelaySeconds == nil {
		s.ShutdownDelaySeconds = new(ServiceSettingsDefaultShutdownDelaySeconds)
	}

	if s.WebSocketDrainSeconds == nil {
		s.WebSocketDrainSeconds = new(ServiceSettingsDefaultWebSocketDrainSeconds)
	}

	if s.ShutdownTimeoutSeconds == nil {
		s.ShutdownTimeoutSeconds = new(ServiceSettingsDefaultShutdownTimeoutSeconds)
	}

	if s.MaximumLoginAttempts == nil {
		s.MaximumLoginAttempts = new(ServiceSettingsDefaultMaxLoginAttempts)
	}

	if s.Forward80To443 == nil {
		s.Forward80To443 = new(false)
	}

	if s.TrustedProxyIPHeader == nil {
		s.TrustedProxyIPHeader = []string{}
	}

	if s.TimeBetweenUserTypingUpdatesMilliseconds == nil {
		s.TimeBetweenUserTypingUpdatesMilliseconds = new(int64(5000))
	}

	if s.EnableCrossTeamSearch == nil {
		s.EnableCrossTeamSearch = new(true)
	}

	if s.EnablePostSearch == nil {
		s.EnablePostSearch = new(true)
	}

	if s.EnableFileSearch == nil {
		s.EnableFileSearch = new(true)
	}

	if s.MinimumHashtagLength == nil {
		s.MinimumHashtagLength = new(3)
	}

	if s.EnableUserTypingMessages == nil {
		s.EnableUserTypingMessages = new(true)
	}

	if s.EnableChannelViewedMessages == nil {
		s.EnableChannelViewedMessages = new(true)
	}

	if s.EnableUserStatuses == nil {
		s.EnableUserStatuses = new(true)
	}

	if s.ClusterLogTimeoutMilliseconds == nil {
		s.ClusterLogTimeoutMilliseconds = new(2000)
	}

	if s.EnableTutorial == nil {
		s.EnableTutorial = new(true)
	}

	if s.EnableOnboardingFlow == nil {
		s.EnableOnboardingFlow = new(true)
	}

	// Must be manually enabled for existing installations.
	if s.ExtendSessionLengthWithActivity == nil {
		s.ExtendSessionLengthWithActivity = new(!isUpdate)
	}

	// Must be manually enabled for existing installations.
	if s.TerminateSessionsOnPasswordChange == nil {
		s.TerminateSessionsOnPasswordChange = new(!isUpdate)
	}

	if s.SessionLengthWebInDays == nil {
		if isUpdate {
			s.SessionLengthWebInDays = new(180)
		} else {
			s.SessionLengthWebInDays = new(30)
		}
	}

	if s.SessionLengthWebInHours == nil {
		var webTTLDays int
		if s.SessionLengthWebInDays == nil {
			if isUpdate {
				webTTLDays = 180
			} else {
				webTTLDays = 30
			}
		} else {
			webTTLDays = *s.SessionLengthWebInDays
		}
		s.SessionLengthWebInHours = new(webTTLDays * 24)
	}

	if s.SessionLengthMobileInDays == nil {
		if isUpdate {
			s.SessionLengthMobileInDays = new(180)
		} else {
			s.SessionLengthMobileInDays = new(30)
		}
	}

	if s.SessionLengthMobileInHours == nil {
		var mobileTTLDays int
		if s.SessionLengthMobileInDays == nil {
			if isUpdate {
				mobileTTLDays = 180
			} else {
				mobileTTLDays = 30
			}
		} else {
			mobileTTLDays = *s.SessionLengthMobileInDays
		}
		s.SessionLengthMobileInHours = new(mobileTTLDays * 24)
	}

	if s.SessionLengthSSOInDays == nil {
		s.SessionLengthSSOInDays = new(30)
	}

	if s.SessionLengthSSOInHours == nil {
		var ssoTTLDays int
		if s.SessionLengthSSOInDays == nil {
			ssoTTLDays = 30
		} else {
			ssoTTLDays = *s.SessionLengthSSOInDays
		}
		s.SessionLengthSSOInHours = new(ssoTTLDays * 24)
	}

	if s.SessionCacheInMinutes == nil {
		s.SessionCacheInMinutes = new(10)
	}

	if s.SessionIdleTimeoutInMinutes == nil {
		s.SessionIdleTimeoutInMinutes = new(43200)
	}

	if s.EnableCommands == nil {
		s.EnableCommands = new(true)
	}

	if s.EnablePostUsernameOverride == nil {
		s.EnablePostUsernameOverride = new(false)
	}

	if s.EnablePostIconOverride == nil {
		s.EnablePostIconOverride = new(false)
	}

	if s.WebsocketPort == nil {
		s.WebsocketPort = new(80)
	}

	if s.WebsocketSecurePort == nil {
		s.WebsocketSecurePort = new(443)
	}

	if s.AllowCorsFrom == nil {
		s.AllowCorsFrom = new(ServiceSettingsDefaultAllowCorsFrom)
	}

	if s.CorsExposedHeaders == nil {
		s.CorsExposedHeaders = new("")
	}

	if s.CorsAllowCredentials == nil {
		s.CorsAllowCredentials = new(false)
	}

	if s.CorsDebug == nil {
		s.CorsDebug = new(false)
	}

	if s.AllowCookiesForSubdomains == nil {
		s.AllowCookiesForSubdomains = new(false)
	}

	if s.WebserverMode == nil {
		s.WebserverMode = new("gzip")
	} else if *s.WebserverMode == "regular" {
		*s.WebserverMode = "gzip"
	}

	if s.EnableCustomEmoji == nil {
		s.EnableCustomEmoji = new(true)
	}

	if s.EnableEmojiPicker == nil {
		s.EnableEmojiPicker = new(true)
	}

	if s.EnableGifPicker == nil {
		s.EnableGifPicker = new(true)
	}

	if s.GiphySdkKey == nil || *s.GiphySdkKey == "" {
		s.GiphySdkKey = new("")
	}

	if s.ExperimentalEnableAuthenticationTransfer == nil {
		s.ExperimentalEnableAuthenticationTransfer = new(true)
	}

	if s.PostEditTimeLimit == nil {
		s.PostEditTimeLimit = new(-1)
	}

	if s.ExperimentalEnableDefaultChannelLeaveJoinMessages == nil {
		s.ExperimentalEnableDefaultChannelLeaveJoinMessages = new(true)
	}

	if s.ExperimentalGroupUnreadChannels == nil {
		s.ExperimentalGroupUnreadChannels = new(GroupUnreadChannelsDisabled)
	} else if *s.ExperimentalGroupUnreadChannels == "0" {
		s.ExperimentalGroupUnreadChannels = new(GroupUnreadChannelsDisabled)
	} else if *s.ExperimentalGroupUnreadChannels == "1" {
		s.ExperimentalGroupUnreadChannels = new(GroupUnreadChannelsDefaultOn)
	}

	if s.EnableAPITeamDeletion == nil {
		s.EnableAPITeamDeletion = new(false)
	}

	if s.EnableAPITriggerAdminNotifications == nil {
		s.EnableAPITriggerAdminNotifications = new(false)
	}

	if s.EnableAPIUserDeletion == nil {
		s.EnableAPIUserDeletion = new(false)
	}

	if s.EnableAPIPostDeletion == nil {
		s.EnableAPIPostDeletion = new(false)
	}

	if s.EnableAPIChannelDeletion == nil {
		s.EnableAPIChannelDeletion = new(false)
	}

	if s.ExperimentalEnableHardenedMode == nil {
		s.ExperimentalEnableHardenedMode = new(false)
	}
	if s.EnableHardenedMode == nil {
		s.EnableHardenedMode = new(*s.ExperimentalEnableHardenedMode)
	}

	if s.ExperimentalStrictCSRFEnforcement == nil {
		s.ExperimentalStrictCSRFEnforcement = new(false)
	}

	if s.DisableBotsWhenOwnerIsDeactivated == nil {
		s.DisableBotsWhenOwnerIsDeactivated = new(true)
	}

	if s.EnableBotAccountCreation == nil {
		s.EnableBotAccountCreation = new(false)
	}

	if s.EnableDesktopLandingPage == nil {
		s.EnableDesktopLandingPage = new(true)
	}

	if s.MinimumDesktopAppVersion == nil {
		s.MinimumDesktopAppVersion = new("")
	}

	if s.EnableSVGs == nil {
		if isUpdate {
			s.EnableSVGs = new(true)
		} else {
			s.EnableSVGs = new(false)
		}
	}

	if s.EnableLatex == nil {
		if isUpdate {
			s.EnableLatex = new(true)
		} else {
			s.EnableLatex = new(false)
		}
	}

	if s.EnableInlineLatex == nil {
		s.EnableInlineLatex = new(true)
	}

	if s.EnableLocalMode == nil {
		s.EnableLocalMode = new(false)
	}

	if s.LocalModeSocketLocation == nil {
		s.LocalModeSocketLocation = new(LocalModeSocketPath)
	}

	if s.EnableAWSMetering == nil {
		s.EnableAWSMetering = new(false)
	}

	if s.AWSMeteringTimeoutSeconds == nil {
		s.AWSMeteringTimeoutSeconds = new(30)
	}

	if s.SplitKey == nil {
		s.SplitKey = new("")
	}

	if s.FeatureFlagSyncIntervalSeconds == nil {
		s.FeatureFlagSyncIntervalSeconds = new(30)
	}

	if s.DebugSplit == nil {
		s.DebugSplit = new(false)
	}

	if s.ThreadAutoFollow == nil {
		s.ThreadAutoFollow = new(true)
	}

	if s.CollapsedThreads == nil {
		s.CollapsedThreads = new(CollapsedThreadsAlwaysOn)
	}

	if s.ManagedResourcePaths == nil {
		s.ManagedResourcePaths = new("")
	}

	if s.EnableCustomGroups == nil {
		s.EnableCustomGroups = new(true)
	}

	if s.PostPriority == nil {
		s.PostPriority = new(true)
	}

	if s.AllowPersistentNotifications == nil {
		s.AllowPersistentNotifications = new(true)
	}

	if s.AllowPersistentNotificationsForGuests == nil {
		s.AllowPersistentNotificationsForGuests = new(false)
	}

	if s.PersistentNotificationIntervalMinutes == nil {
		s.PersistentNotificationIntervalMinutes = new(5)
	}

	if s.PersistentNotificationMaxCount == nil {
		s.PersistentNotificationMaxCount = new(6)
	}

	if s.PersistentNotificationMaxRecipients == nil {
		s.PersistentNotificationMaxRecipients = new(5)
	}

	if s.AllowSyncedDrafts == nil {
		s.AllowSyncedDrafts = new(true)
	}

	if s.DefaultMessageEditor == nil {
		s.DefaultMessageEditor = new(DefaultMessageEditorRichText)
	}

	if s.UniqueEmojiReactionLimitPerPost == nil {
		s.UniqueEmojiReactionLimitPerPost = new(ServiceSettingsDefaultUniqueReactionsPerPost)
	}

	if *s.UniqueEmojiReactionLimitPerPost > ServiceSettingsMaxUniqueReactionsPerPost {
		s.UniqueEmojiReactionLimitPerPost = new(ServiceSettingsMaxUniqueReactionsPerPost)
	}

	if s.RefreshPostStatsRunTime == nil {
		s.RefreshPostStatsRunTime = new("00:00")
	}

	if s.EnableBurnOnRead == nil {
		s.EnableBurnOnRead = new(true)
	}

	if s.BurnOnReadDurationSeconds == nil {
		s.BurnOnReadDurationSeconds = new(600) // 10 minutes in seconds
	}

	if s.BurnOnReadMaximumTimeToLiveSeconds == nil {
		s.BurnOnReadMaximumTimeToLiveSeconds = new(604800) // 7 days in seconds
	}

	if s.BurnOnReadSchedulerFrequencySeconds == nil {
		s.BurnOnReadSchedulerFrequencySeconds = new(600) // 10 minutes in seconds
	}

	if s.MaximumPayloadSizeBytes == nil {
		s.MaximumPayloadSizeBytes = new(int64(300000))
	}

	if s.MaximumURLLength == nil {
		s.MaximumURLLength = new(ServiceSettingsDefaultMaxURLLength)
	}

	if s.ScheduledPosts == nil {
		s.ScheduledPosts = new(true)
	}

	if s.EnableWebHubChannelIteration == nil {
		s.EnableWebHubChannelIteration = new(false)
	}

	if s.FrameAncestors == nil {
		s.FrameAncestors = new("")
	}

	if !isSafeLink(s.DeleteAccountLink) {
		*s.DeleteAccountLink = ""
	}

	if s.DeleteAccountLink == nil {
		s.DeleteAccountLink = new("")
	}
}

type CacheSettings struct {
	CacheType          *string `access:",write_restrictable,cloud_restrictable"`
	RedisAddress       *string `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisPassword      *string `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisDB            *int    `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisCachePrefix   *string `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisEnableTLS     *bool   `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisTLSSkipVerify *bool   `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisTLSCA         *string `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisTLSClientCert *string `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	RedisTLSClientKey  *string `access:",write_restrictable,cloud_restrictable"` // telemetry: none
	DisableClientCache *bool   `access:",write_restrictable,cloud_restrictable"` // telemetry: none
}

func (s *CacheSettings) SetDefaults() {
	if s.CacheType == nil {
		s.CacheType = new(CacheTypeLRU)
	}

	if s.RedisAddress == nil {
		s.RedisAddress = new("")
	}

	if s.RedisPassword == nil {
		s.RedisPassword = new("")
	}

	if s.RedisDB == nil {
		s.RedisDB = new(-1)
	}

	if s.RedisCachePrefix == nil {
		s.RedisCachePrefix = new("")
	}

	if s.RedisEnableTLS == nil {
		s.RedisEnableTLS = new(false)
	}

	if s.RedisTLSSkipVerify == nil {
		s.RedisTLSSkipVerify = new(false)
	}

	if s.RedisTLSCA == nil {
		s.RedisTLSCA = new("")
	}

	if s.RedisTLSClientCert == nil {
		s.RedisTLSClientCert = new("")
	}

	if s.RedisTLSClientKey == nil {
		s.RedisTLSClientKey = new("")
	}

	if s.DisableClientCache == nil {
		s.DisableClientCache = new(false)
	}
}

func (s *CacheSettings) isValid() *AppError {
	if *s.CacheType != CacheTypeLRU && *s.CacheType != CacheTypeRedis {
		return NewAppError("Config.IsValid", "model.config.is_valid.cache_type.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.CacheType == CacheTypeRedis && *s.RedisAddress == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.empty_redis_address.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.CacheType == CacheTypeRedis && *s.RedisDB < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.invalid_redis_db.app_error", nil, "", http.StatusBadRequest)
	}

	// Keys are namespaced as "<prefix>:<cache>:<key>" and purged with SCAN MATCH "<prefix>:<cache>:*",
	// so a separator or glob character in the prefix would let one server match another's keys.
	if *s.CacheType == CacheTypeRedis && strings.ContainsAny(*s.RedisCachePrefix, `:*?[]\`) {
		return NewAppError("Config.IsValid", "model.config.is_valid.invalid_redis_cache_prefix.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.CacheType == CacheTypeRedis && *s.RedisEnableTLS && (*s.RedisTLSClientCert == "") != (*s.RedisTLSClientKey == "") {
		return NewAppError("Config.IsValid", "model.config.is_valid.redis_tls_client_cert_key.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

type ClusterSettings struct {
	Enable                  *bool   `access:"environment_high_availability,write_restrictable"`
	ClusterName             *string `access:"environment_high_availability,write_restrictable,cloud_restrictable"` // telemetry: none
	OverrideHostname        *string `access:"environment_high_availability,write_restrictable,cloud_restrictable"` // telemetry: none
	NetworkInterface        *string `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	BindAddress             *string `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	AdvertiseAddress        *string `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	UseIPAddress            *bool   `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	EnableGossipCompression *bool   `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	EnableGossipEncryption  *bool   `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	ReadOnlyConfig          *bool   `access:"environment_high_availability,write_restrictable,cloud_restrictable"`
	GossipPort              *int    `access:"environment_high_availability,write_restrictable,cloud_restrictable"` // telemetry: none
}

func (s *ClusterSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.ClusterName == nil {
		s.ClusterName = new("")
	}

	if s.OverrideHostname == nil {
		s.OverrideHostname = new("")
	}

	if s.NetworkInterface == nil {
		s.NetworkInterface = new("")
	}

	if s.BindAddress == nil {
		s.BindAddress = new("")
	}

	if s.AdvertiseAddress == nil {
		s.AdvertiseAddress = new("")
	}

	if s.UseIPAddress == nil {
		s.UseIPAddress = new(true)
	}

	if s.EnableGossipEncryption == nil {
		s.EnableGossipEncryption = new(true)
	}

	if s.EnableGossipCompression == nil {
		s.EnableGossipCompression = new(true)
	}

	if s.ReadOnlyConfig == nil {
		s.ReadOnlyConfig = new(true)
	}

	if s.GossipPort == nil {
		s.GossipPort = new(8074)
	}
}

func (s *ClusterSettings) isValid() *AppError {
	if !isValidPortNumber(*s.GossipPort, false) {
		return NewAppError("Config.IsValid", "model.config.is_valid.cluster_gossip_port.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

type MetricsSettings struct {
	Enable                    *bool    `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"`
	BlockProfileRate          *int     `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"`
	ListenAddress             *string  `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"` // telemetry: none
	EnableClientMetrics       *bool    `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"`
	EnableNotificationMetrics *bool    `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"`
	ClientSideUserIds         []string `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"` // telemetry: none
}

func (s *MetricsSettings) SetDefaults() {
	if s.ListenAddress == nil {
		s.ListenAddress = new(":8067")
	}

	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.BlockProfileRate == nil {
		s.BlockProfileRate = new(0)
	}

	if s.EnableClientMetrics == nil {
		s.EnableClientMetrics = new(true)
	}

	if s.EnableNotificationMetrics == nil {
		s.EnableNotificationMetrics = new(true)
	}

	if s.ClientSideUserIds == nil {
		s.ClientSideUserIds = []string{}
	}
}

func (s *MetricsSettings) isValid() *AppError {
	const maxLength = 5
	if len(s.ClientSideUserIds) > maxLength {
		return NewAppError("MetricsSettings.IsValid", "model.config.is_valid.metrics_client_side_user_ids.app_error", map[string]any{"MaxLength": maxLength, "CurrentLength": len(s.ClientSideUserIds)}, "", http.StatusBadRequest)
	}
	for _, id := range s.ClientSideUserIds {
		if !IsValidId(id) {
			return NewAppError("MetricsSettings.IsValid", "model.config.is_valid.metrics_client_side_user_id.app_error", map[string]any{"Id": id}, "", http.StatusBadRequest)
		}
	}
	return nil
}

const TracingSettingsDefaultServiceName = "mattermost"

// TracingSettings configures OpenTelemetry trace export. Changes need a restart, except to
// SamplingRatio, TrustIncomingTraceContext and IncludeUserAndSessionIDs. Only system admins can write
// them, except SamplingRatio, because the endpoint receives the credentials in OTLPHeaders.
type TracingSettings struct {
	Enable *bool `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"`
	// OTLPEndpoint is the host:port of an OTLP gRPC collector.
	OTLPEndpoint *string `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	// Insecure sends traces without TLS.
	Insecure *bool `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"`
	// OTLPHeaders are sent with every export, as comma-separated key=value pairs with percent-encoded values.
	OTLPHeaders *string `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	// SamplingRatio is the fraction of new traces to record, from 0 to 1.
	SamplingRatio *float64 `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable"`
	ServiceName   *string  `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	// TrustIncomingTraceContext continues traces from the traceparent header of incoming requests.
	TrustIncomingTraceContext *bool `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"`
	// IncludeUserAndSessionIDs records the IDs of a request's user and session in its span.
	IncludeUserAndSessionIDs *bool `access:"environment_performance_monitoring,write_restrictable,cloud_restrictable,manage_system_write"`
}

func (s *TracingSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.OTLPEndpoint == nil {
		s.OTLPEndpoint = new("")
	}

	if s.Insecure == nil {
		s.Insecure = new(false)
	}

	if s.OTLPHeaders == nil {
		s.OTLPHeaders = new("")
	}

	if s.SamplingRatio == nil {
		s.SamplingRatio = new(0.01)
	}

	if s.ServiceName == nil {
		s.ServiceName = new(TracingSettingsDefaultServiceName)
	}

	if s.TrustIncomingTraceContext == nil {
		s.TrustIncomingTraceContext = new(false)
	}

	if s.IncludeUserAndSessionIDs == nil {
		s.IncludeUserAndSessionIDs = new(true)
	}
}

func (s *TracingSettings) isValid() *AppError {
	// Written so that NaN is rejected too.
	if !(*s.SamplingRatio >= 0 && *s.SamplingRatio <= 1) {
		return NewAppError("TracingSettings.IsValid", "model.config.is_valid.tracing_sampling_ratio.app_error", nil, "", http.StatusBadRequest)
	}

	if !*s.Enable {
		return nil
	}

	// The errors leave out the values, which can hold credentials.
	if !isValidOTLPEndpoint(*s.OTLPEndpoint) {
		return NewAppError("TracingSettings.IsValid", "model.config.is_valid.tracing_otlp_endpoint.app_error", nil, "", http.StatusBadRequest)
	}

	if _, err := s.ParseOTLPHeaders(); err != nil {
		return NewAppError("TracingSettings.IsValid", "model.config.is_valid.tracing_otlp_headers.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	return nil
}

func isValidOTLPEndpoint(endpoint string) bool {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil || host == "" {
		return false
	}

	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return false
	}

	// Parsing as a URL rejects invalid host characters, and splits off credentials, a path or a query.
	u, err := url.Parse("//" + endpoint)
	return err == nil && u.Host == endpoint
}

// ParseOTLPHeaders decodes OTLPHeaders. Its errors never contain a key or value, since either can
// be a misplaced credential.
func (s *TracingSettings) ParseOTLPHeaders() (map[string]string, error) {
	headers := map[string]string{}
	position := 0
	for pair := range strings.SplitSeq(*s.OTLPHeaders, ",") {
		position++
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}

		key, encoded, ok := strings.Cut(pair, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if !ok || !isValidOTLPHeaderKey(key) {
			return nil, errors.Errorf("invalid OTLP header at position %d: expected key=value", position)
		}

		value, err := url.PathUnescape(strings.TrimSpace(encoded))
		if err != nil {
			return nil, errors.Errorf("invalid OTLP header at position %d: bad percent-encoding", position)
		}
		if strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' }) {
			return nil, errors.Errorf("invalid OTLP header at position %d: value must be printable ASCII", position)
		}
		headers[key] = value
	}

	return headers, nil
}

// isValidOTLPHeaderKey reports whether gRPC accepts a lowercase key as request metadata.
func isValidOTLPHeaderKey(key string) bool {
	return key != "" && !strings.HasPrefix(key, "grpc-") && !strings.ContainsFunc(key, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.')
	})
}

type ExperimentalSettings struct {
	LinkMetadataTimeoutMilliseconds                       *int64 `access:"experimental_features,write_restrictable,cloud_restrictable"`
	RestrictSystemAdmin                                   *bool  `access:"*_read,write_restrictable"`
	EnableSharedChannels                                  *bool  `access:"experimental_features"` // Deprecated: use `ConnectedWorkspacesSettings.EnableSharedChannels`
	EnableRemoteClusterService                            *bool  `access:"experimental_features"` // Deprecated: use `ConnectedWorkspacesSettings.EnableRemoteClusterService`
	DisableAppBar                                         *bool  `access:"experimental_features"`
	DisableRefetchingOnBrowserFocus                       *bool  `access:"experimental_features"`
	DelayChannelAutocomplete                              *bool  `access:"experimental_features"`
	DisableWakeUpReconnectHandler                         *bool  `access:"experimental_features"`
	UsersStatusAndProfileFetchingPollIntervalMilliseconds *int64 `access:"experimental_features"`
	YoutubeReferrerPolicy                                 *bool  `access:"experimental_features"`
	EnableWatermark                                       *bool  `access:"experimental_features"`
}

func (s *ExperimentalSettings) SetDefaults() {
	if s.LinkMetadataTimeoutMilliseconds == nil {
		s.LinkMetadataTimeoutMilliseconds = new(int64(ExperimentalSettingsDefaultLinkMetadataTimeoutMilliseconds))
	}

	if s.RestrictSystemAdmin == nil {
		s.RestrictSystemAdmin = new(false)
	}

	if s.EnableSharedChannels == nil {
		s.EnableSharedChannels = new(false)
	}

	if s.EnableRemoteClusterService == nil {
		s.EnableRemoteClusterService = new(false)
	}

	if s.DisableAppBar == nil {
		s.DisableAppBar = new(false)
	}

	if s.DisableRefetchingOnBrowserFocus == nil {
		s.DisableRefetchingOnBrowserFocus = new(false)
	}

	if s.DelayChannelAutocomplete == nil {
		s.DelayChannelAutocomplete = new(false)
	}

	if s.DisableWakeUpReconnectHandler == nil {
		s.DisableWakeUpReconnectHandler = new(false)
	}

	if s.UsersStatusAndProfileFetchingPollIntervalMilliseconds == nil {
		s.UsersStatusAndProfileFetchingPollIntervalMilliseconds = new(int64(ExperimentalSettingsDefaultUsersStatusAndProfileFetchingPollIntervalMilliseconds))
	}

	if s.YoutubeReferrerPolicy == nil {
		s.YoutubeReferrerPolicy = new(false)
	}

	if s.EnableWatermark == nil {
		s.EnableWatermark = new(false)
	}
}

type AnalyticsSettings struct {
	MaxUsersForStatistics *int `access:"write_restrictable,cloud_restrictable"`
}

func (s *AnalyticsSettings) SetDefaults() {
	if s.MaxUsersForStatistics == nil {
		s.MaxUsersForStatistics = new(AnalyticsSettingsDefaultMaxUsersForStatistics)
	}
}

type SSOSettings struct {
	Enable               *bool   `access:"authentication_openid"`
	Secret               *string `access:"authentication_openid"` // telemetry: none
	Id                   *string `access:"authentication_openid"` // telemetry: none
	Scope                *string `access:"authentication_openid"` // telemetry: none
	AuthEndpoint         *string `access:"authentication_openid"` // telemetry: none
	TokenEndpoint        *string `access:"authentication_openid"` // telemetry: none
	UserAPIEndpoint      *string `access:"authentication_openid"` // telemetry: none
	DiscoveryEndpoint    *string `access:"authentication_openid"` // telemetry: none
	ButtonText           *string `access:"authentication_openid"` // telemetry: none
	ButtonColor          *string `access:"authentication_openid"` // telemetry: none
	UsePreferredUsername *bool   `access:"authentication_openid"` // telemetry: none
	// AdditionalScopes are requested on top of Scope, space-separated, so that a
	// provider releases claims it only sends for those scopes. Applied to OpenID
	// Connect only.
	AdditionalScopes *string `access:"authentication_openid"` // telemetry: none
}

func (s *SSOSettings) setDefaults(scope, authEndpoint, tokenEndpoint, userAPIEndpoint, buttonColor string) {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.Secret == nil {
		s.Secret = new("")
	}

	if s.Id == nil {
		s.Id = new("")
	}

	if s.Scope == nil {
		s.Scope = new(scope)
	}

	if s.DiscoveryEndpoint == nil {
		s.DiscoveryEndpoint = new("")
	}

	if s.AuthEndpoint == nil {
		s.AuthEndpoint = new(authEndpoint)
	}

	if s.TokenEndpoint == nil {
		s.TokenEndpoint = new(tokenEndpoint)
	}

	if s.UserAPIEndpoint == nil {
		s.UserAPIEndpoint = new(userAPIEndpoint)
	}

	if s.ButtonText == nil {
		s.ButtonText = new("")
	}

	if s.ButtonColor == nil {
		s.ButtonColor = new(buttonColor)
	}

	// Note: Preferred username is not supported for Google.
	if s.UsePreferredUsername == nil {
		s.UsePreferredUsername = new(false)
	}

	if s.AdditionalScopes == nil {
		s.AdditionalScopes = new("")
	}
}

// SSOSettingsAdditionalScopesMaxLength bounds SSOSettings.AdditionalScopes.
const SSOSettingsAdditionalScopesMaxLength = 1024

func (s *SSOSettings) isValid() *AppError {
	if s.AdditionalScopes != nil {
		if len(*s.AdditionalScopes) > SSOSettingsAdditionalScopesMaxLength || !isValidOAuthScopeList(*s.AdditionalScopes) {
			return NewAppError("Config.IsValid", "model.config.is_valid.sso_additional_scopes.app_error", map[string]any{"MaxLength": SSOSettingsAdditionalScopesMaxLength}, "", http.StatusBadRequest)
		}
	}
	return nil
}

// isValidOAuthScopeList reports whether scopes is a space-separated list of
// scope tokens as defined by RFC 6749 section 3.3. An empty list is valid.
func isValidOAuthScopeList(scopes string) bool {
	for scope := range strings.SplitSeq(scopes, " ") {
		for _, c := range scope {
			if c != 0x21 && (c < 0x23 || c > 0x5B) && (c < 0x5D || c > 0x7E) {
				return false
			}
		}
	}
	return true
}

// JoinOAuthScopes returns the space-separated union of the given scope lists,
// in order of first appearance.
func JoinOAuthScopes(scopeLists ...string) string {
	var scopes []string
	for _, list := range scopeLists {
		for scope := range strings.FieldsSeq(list) {
			if !slices.Contains(scopes, scope) {
				scopes = append(scopes, scope)
			}
		}
	}
	return strings.Join(scopes, " ")
}

type Office365Settings struct {
	Enable               *bool   `access:"authentication_openid"`
	Secret               *string `access:"authentication_openid"` // telemetry: none
	Id                   *string `access:"authentication_openid"` // telemetry: none
	Scope                *string `access:"authentication_openid"`
	AuthEndpoint         *string `access:"authentication_openid"` // telemetry: none
	TokenEndpoint        *string `access:"authentication_openid"` // telemetry: none
	UserAPIEndpoint      *string `access:"authentication_openid"` // telemetry: none
	DiscoveryEndpoint    *string `access:"authentication_openid"` // telemetry: none
	DirectoryId          *string `access:"authentication_openid"` // telemetry: none
	UsePreferredUsername *bool   `access:"authentication_openid"` // telemetry: none
}

func (s *Office365Settings) setDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.Id == nil {
		s.Id = new("")
	}

	if s.Secret == nil {
		s.Secret = new("")
	}

	if s.Scope == nil {
		s.Scope = new(Office365SettingsDefaultScope)
	}

	if s.DiscoveryEndpoint == nil {
		s.DiscoveryEndpoint = new("")
	}

	if s.AuthEndpoint == nil {
		s.AuthEndpoint = new(Office365SettingsDefaultAuthEndpoint)
	}

	if s.TokenEndpoint == nil {
		s.TokenEndpoint = new(Office365SettingsDefaultTokenEndpoint)
	}

	if s.UserAPIEndpoint == nil {
		s.UserAPIEndpoint = new(Office365SettingsDefaultUserAPIEndpoint)
	}

	if s.DirectoryId == nil {
		s.DirectoryId = new("")
	}

	if s.UsePreferredUsername == nil {
		s.UsePreferredUsername = new(false)
	}
}

func (s *Office365Settings) SSOSettings() *SSOSettings {
	ssoSettings := SSOSettings{}
	ssoSettings.Enable = s.Enable
	ssoSettings.Secret = s.Secret
	ssoSettings.Id = s.Id
	ssoSettings.Scope = s.Scope
	ssoSettings.DiscoveryEndpoint = s.DiscoveryEndpoint
	ssoSettings.AuthEndpoint = s.AuthEndpoint
	ssoSettings.TokenEndpoint = s.TokenEndpoint
	ssoSettings.UserAPIEndpoint = s.UserAPIEndpoint
	ssoSettings.UsePreferredUsername = s.UsePreferredUsername
	return &ssoSettings
}

type IntuneSettings struct {
	Enable      *bool   `access:"environment_mobile_security"`
	TenantId    *string `access:"environment_mobile_security"` // telemetry: none
	ClientId    *string `access:"environment_mobile_security"` // telemetry: none
	AuthService *string `access:"environment_mobile_security"` // "office365" or "saml"
}

func (s *IntuneSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.TenantId == nil {
		s.TenantId = new("")
	}

	if s.ClientId == nil {
		s.ClientId = new("")
	}

	// AuthService has no default - must be explicitly set
	if s.AuthService == nil {
		s.AuthService = new("")
	}
}

var intuneUUIDRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (s *IntuneSettings) IsValid() *AppError {
	if s.Enable == nil || !*s.Enable {
		return nil // Disabled, no validation needed
	}

	// Must have TenantId
	if s.TenantId == nil || *s.TenantId == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.intune_tenant_id.app_error", nil, "", http.StatusBadRequest)
	}

	// Validate TenantId format (UUID)
	if !intuneUUIDRegex.MatchString(*s.TenantId) {
		return NewAppError("Config.IsValid", "model.config.is_valid.intune_tenant_id_format.app_error", nil, "", http.StatusBadRequest)
	}

	// Must have ClientId
	if s.ClientId == nil || *s.ClientId == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.intune_client_id.app_error", nil, "", http.StatusBadRequest)
	}

	// Validate ClientId format (UUID)
	if !intuneUUIDRegex.MatchString(*s.ClientId) {
		return NewAppError("Config.IsValid", "model.config.is_valid.intune_client_id_format.app_error", nil, "", http.StatusBadRequest)
	}

	// Must have valid AuthService
	if s.AuthService == nil || *s.AuthService == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.intune_auth_service.app_error", nil, "AuthService is required", http.StatusBadRequest)
	}
	if *s.AuthService != UserAuthServiceSaml && *s.AuthService != ServiceOffice365 {
		return NewAppError("Config.IsValid", "model.config.is_valid.intune_auth_service_invalid.app_error", nil, "AuthService must be 'office365' or 'saml'", http.StatusBadRequest)
	}

	return nil
}

type ReplicaLagSettings struct {
	DataSource       *string `access:"environment,write_restrictable,cloud_restrictable"` // telemetry: none
	QueryAbsoluteLag *string `access:"environment,write_restrictable,cloud_restrictable"` // telemetry: none
	QueryTimeLag     *string `access:"environment,write_restrictable,cloud_restrictable"` // telemetry: none
}

type SqlSettings struct {
	DriverName                        *string               `access:"environment_database,write_restrictable,cloud_restrictable,manage_system_write"`
	DataSource                        *string               `access:"environment_database,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	DataSourceReplicas                []string              `access:"environment_database,write_restrictable,cloud_restrictable,manage_system_write"`
	DataSourceSearchReplicas          []string              `access:"environment_database,write_restrictable,cloud_restrictable,manage_system_write"`
	MaxIdleConns                      *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	ConnMaxLifetimeMilliseconds       *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	ConnMaxIdleTimeMilliseconds       *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	MaxOpenConns                      *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	Trace                             *bool                 `access:"environment_database,write_restrictable,cloud_restrictable"`
	QueryTimeout                      *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	AnalyticsQueryTimeout             *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	DisableDatabaseSearch             *bool                 `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	MigrationsStatementTimeoutSeconds *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
	ReplicaLagSettings                []*ReplicaLagSettings `access:"environment_database,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	ReplicaMonitorIntervalSeconds     *int                  `access:"environment_database,write_restrictable,cloud_restrictable"`
}

func (s *SqlSettings) SetDefaults(isUpdate bool) {
	if s.DriverName == nil {
		s.DriverName = new(DatabaseDriverPostgres)
	}

	if s.DataSource == nil {
		s.DataSource = new(SqlSettingsDefaultDataSource)
	}

	if s.DataSourceReplicas == nil {
		s.DataSourceReplicas = []string{}
	}

	if s.DataSourceSearchReplicas == nil {
		s.DataSourceSearchReplicas = []string{}
	}

	if s.MaxIdleConns == nil {
		s.MaxIdleConns = new(50)
	}

	if s.MaxOpenConns == nil {
		s.MaxOpenConns = new(100)
	}

	if s.ConnMaxLifetimeMilliseconds == nil {
		s.ConnMaxLifetimeMilliseconds = new(3600000)
	}

	if s.ConnMaxIdleTimeMilliseconds == nil {
		s.ConnMaxIdleTimeMilliseconds = new(300000)
	}

	if s.Trace == nil {
		s.Trace = new(false)
	}

	if s.QueryTimeout == nil {
		s.QueryTimeout = new(30)
	}

	if s.AnalyticsQueryTimeout == nil {
		s.AnalyticsQueryTimeout = new(300)
	}

	if s.DisableDatabaseSearch == nil {
		s.DisableDatabaseSearch = new(false)
	}

	if s.MigrationsStatementTimeoutSeconds == nil {
		s.MigrationsStatementTimeoutSeconds = new(100000)
	}

	if s.ReplicaLagSettings == nil {
		s.ReplicaLagSettings = []*ReplicaLagSettings{}
	}

	if s.ReplicaMonitorIntervalSeconds == nil {
		s.ReplicaMonitorIntervalSeconds = new(5)
	}
}

type LogSettings struct {
	EnableConsole          *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"`
	ConsoleLevel           *string         `access:"environment_logging,write_restrictable,cloud_restrictable"`
	ConsoleJson            *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"`
	EnableColor            *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"` // telemetry: none
	EnableFile             *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"`
	FileLevel              *string         `access:"environment_logging,write_restrictable,cloud_restrictable"`
	FileJson               *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"`
	FileLocation           *string         `access:"environment_logging,write_restrictable,cloud_restrictable"`
	EnableWebhookDebugging *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"`
	EnableDiagnostics      *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"` // telemetry: none
	EnableSentry           *bool           `access:"environment_logging,write_restrictable,cloud_restrictable"` // telemetry: none
	AdvancedLoggingJSON    json.RawMessage `access:"environment_logging,write_restrictable,cloud_restrictable"`
	MaxFieldSize           *int            `access:"environment_logging,write_restrictable,cloud_restrictable"`
}

func NewLogSettings() *LogSettings {
	settings := &LogSettings{}
	settings.SetDefaults()
	return settings
}

func (s *LogSettings) isValid() *AppError {
	if *s.EnableConsole && !isValidLogLevelName(*s.ConsoleLevel) {
		return NewAppError("LogSettings.isValid", "model.config.is_valid.log_level.app_error", map[string]any{"Setting": "LogSettings.ConsoleLevel", "Value": *s.ConsoleLevel}, "", http.StatusBadRequest)
	}

	if *s.EnableFile && !isValidLogLevelName(*s.FileLevel) {
		return NewAppError("LogSettings.isValid", "model.config.is_valid.log_level.app_error", map[string]any{"Setting": "LogSettings.FileLevel", "Value": *s.FileLevel}, "", http.StatusBadRequest)
	}

	if *s.MaxFieldSize < 0 {
		return NewAppError("LogSettings.isValid", "model.config.is_valid.non_negative_number.app_error", map[string]any{"Setting": "LogSettings.MaxFieldSize"}, "", http.StatusBadRequest)
	}

	cfg := make(mlog.LoggerConfiguration)
	err := json.Unmarshal(s.AdvancedLoggingJSON, &cfg)
	if err != nil {
		return NewAppError("LogSettings.isValid", "model.config.is_valid.log.advanced_logging.json", map[string]any{"Error": err}, "", http.StatusBadRequest).Wrap(err)
	}

	err = cfg.IsValid(mlog.MlvlAll)
	if err != nil {
		return NewAppError("LogSettings.isValid", "model.config.is_valid.log.advanced_logging.parse", map[string]any{"Error": err}, "", http.StatusBadRequest).Wrap(err)
	}

	return nil
}

func isValidLogLevelName(level string) bool {
	level = strings.ToLower(level)
	for _, l := range mlog.StdAll {
		if l.Name == level {
			return true
		}
	}
	return false
}

func (s *LogSettings) SetDefaults() {
	if s.EnableConsole == nil {
		s.EnableConsole = new(true)
	}

	if s.ConsoleLevel == nil {
		s.ConsoleLevel = new("DEBUG")
	}

	if s.EnableColor == nil {
		s.EnableColor = new(false)
	}

	if s.EnableFile == nil {
		s.EnableFile = new(true)
	}

	if s.FileLevel == nil {
		s.FileLevel = new("INFO")
	}

	if s.FileLocation == nil {
		s.FileLocation = new("")
	}

	if s.EnableWebhookDebugging == nil {
		s.EnableWebhookDebugging = new(false)
	}

	if s.EnableDiagnostics == nil {
		s.EnableDiagnostics = new(true)
	}

	if s.EnableSentry == nil {
		s.EnableSentry = new(*s.EnableDiagnostics)
	}

	if s.ConsoleJson == nil {
		s.ConsoleJson = new(true)
	}

	if s.FileJson == nil {
		s.FileJson = new(true)
	}

	if utils.IsEmptyJSON(s.AdvancedLoggingJSON) {
		s.AdvancedLoggingJSON = []byte("{}")
	}

	if s.MaxFieldSize == nil {
		s.MaxFieldSize = new(2048)
	}
}

// GetAdvancedLoggingConfig returns the advanced logging config as a []byte.
func (s *LogSettings) GetAdvancedLoggingConfig() []byte {
	if !utils.IsEmptyJSON(s.AdvancedLoggingJSON) {
		return s.AdvancedLoggingJSON
	}

	return []byte("{}")
}

type ExperimentalAuditSettings struct {
	FileEnabled         *bool           `access:"experimental_features,write_restrictable,cloud_restrictable"`
	FileName            *string         `access:"experimental_features,write_restrictable,cloud_restrictable"` // telemetry: none
	AdvancedLoggingJSON json.RawMessage `access:"experimental_features"`
	Certificate         *string         `access:"experimental_features"` // telemetry: none
}

func (s *ExperimentalAuditSettings) isValid() *AppError {
	if *s.FileEnabled {
		if *s.FileName == "" {
			return NewAppError("ExperimentalAuditSettings.isValid", "model.config.is_valid.experimental_audit_settings.file_name_empty", nil, "", http.StatusBadRequest)
		}

		if strings.HasSuffix(*s.FileName, `\`) {
			return NewAppError("ExperimentalAuditSettings.isValid", "model.config.is_valid.experimental_audit_settings.file_name_is_directory", nil, "", http.StatusBadRequest)
		}
	}

	cfg := make(mlog.LoggerConfiguration)
	err := json.Unmarshal(s.AdvancedLoggingJSON, &cfg)
	if err != nil {
		return NewAppError("ExperimentalAuditSettings.isValid", "model.config.is_valid.log.advanced_logging.json", map[string]any{"Error": err}, "", http.StatusBadRequest).Wrap(err)
	}

	err = cfg.IsValid(mlog.MLvlAuditAll)
	if err != nil {
		return NewAppError("ExperimentalAuditSettings.isValid", "model.config.is_valid.log.advanced_logging.parse", map[string]any{"Error": err}, "", http.StatusBadRequest).Wrap(err)
	}

	return nil
}

func (s *ExperimentalAuditSettings) SetDefaults() {
	if s.FileEnabled == nil {
		s.FileEnabled = new(false)
	}

	if s.FileName == nil {
		s.FileName = new("")
	}

	if utils.IsEmptyJSON(s.AdvancedLoggingJSON) {
		s.AdvancedLoggingJSON = []byte("{}")
	}

	if s.Certificate == nil {
		s.Certificate = new("")
	}
}

// GetAdvancedLoggingConfig returns the advanced logging config as a []byte.
func (s *ExperimentalAuditSettings) GetAdvancedLoggingConfig() []byte {
	if !utils.IsEmptyJSON(s.AdvancedLoggingJSON) {
		return s.AdvancedLoggingJSON
	}

	return []byte("{}")
}

type PasswordSettings struct {
	MinimumLength    *int  `access:"authentication_password"`
	Lowercase        *bool `access:"authentication_password"`
	Number           *bool `access:"authentication_password"`
	Uppercase        *bool `access:"authentication_password"`
	Symbol           *bool `access:"authentication_password"`
	EnableForgotLink *bool `access:"authentication_password"`
}

func (s *PasswordSettings) SetDefaults() {
	if s.MinimumLength == nil {
		if FIPSEnabled {
			s.MinimumLength = new(PasswordFIPSMinimumLength)
		} else {
			s.MinimumLength = new(8)
		}
	}

	if s.Lowercase == nil {
		s.Lowercase = new(false)
	}

	if s.Number == nil {
		s.Number = new(false)
	}

	if s.Uppercase == nil {
		s.Uppercase = new(false)
	}

	if s.Symbol == nil {
		s.Symbol = new(false)
	}

	if s.EnableForgotLink == nil {
		s.EnableForgotLink = new(true)
	}
}

type FileSettings struct {
	EnableFileAttachments              *bool   `access:"site_file_sharing_and_downloads"`
	EnableMobileUpload                 *bool   `access:"site_file_sharing_and_downloads"`
	EnableMobileDownload               *bool   `access:"site_file_sharing_and_downloads"`
	MaxFileSize                        *int64  `access:"environment_file_storage,cloud_restrictable"`
	MaxImageResolution                 *int64  `access:"environment_file_storage,cloud_restrictable"`
	MaxImageDecoderConcurrency         *int64  `access:"environment_file_storage,cloud_restrictable"`
	DriverName                         *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	Directory                          *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	EnablePublicLink                   *bool   `access:"site_public_links,cloud_restrictable"`
	ExtractContent                     *bool   `access:"environment_file_storage,write_restrictable"`
	ExtractContentTimeout              *int    `access:"environment_file_storage,write_restrictable"`                                        // In seconds. 0 disables the timeout.
	PublicLinkSalt                     *string `access:"site_public_links,cloud_restrictable"`                                               // telemetry: none
	InitialFont                        *string `access:"environment_file_storage,cloud_restrictable"`                                        // telemetry: none
	AmazonS3AccessKeyId                *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AmazonS3SecretAccessKey            *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AmazonS3Bucket                     *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AmazonS3PathPrefix                 *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AmazonS3Region                     *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AmazonS3Endpoint                   *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AmazonS3SSL                        *bool   `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	AmazonS3SignV2                     *bool   `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	AmazonS3SSE                        *bool   `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	AmazonS3Trace                      *bool   `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	AmazonS3RequestTimeoutMilliseconds *int64  `access:"environment_file_storage,write_restrictable,cloud_restrictable"`                     // telemetry: none
	AmazonS3UploadPartSizeBytes        *int64  `access:"environment_file_storage,write_restrictable,cloud_restrictable"`                     // telemetry: none
	AmazonS3StorageClass               *string `access:"environment_file_storage,write_restrictable,cloud_restrictable"`                     // telemetry: none
	AzureStorageAccount                *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AzureAuthMode                      *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AzureAccessKey                     *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AzureContainer                     *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AzurePathPrefix                    *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AzureCloud                         *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	AzureEndpoint                      *string `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	AzureSSL                           *bool   `access:"environment_file_storage,write_restrictable,cloud_restrictable,manage_system_write"`
	AzureRequestTimeoutMilliseconds    *int64  `access:"environment_file_storage,write_restrictable,cloud_restrictable"` // telemetry: none
	// Export store settings
	DedicatedExportStore                     *bool   `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportDriverName                         *string `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportDirectory                          *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3AccessKeyId                *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3SecretAccessKey            *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3Bucket                     *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3PathPrefix                 *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3Region                     *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3Endpoint                   *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAmazonS3SSL                        *bool   `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportAmazonS3SignV2                     *bool   `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportAmazonS3SSE                        *bool   `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportAmazonS3Trace                      *bool   `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportAmazonS3RequestTimeoutMilliseconds *int64  `access:"environment_file_storage,write_restrictable"`                     // telemetry: none
	ExportAmazonS3PresignExpiresSeconds      *int64  `access:"environment_file_storage,write_restrictable"`                     // telemetry: none
	ExportAmazonS3UploadPartSizeBytes        *int64  `access:"environment_file_storage,write_restrictable"`                     // telemetry: none
	ExportAmazonS3StorageClass               *string `access:"environment_file_storage,write_restrictable"`                     // telemetry: none
	ExportAzureStorageAccount                *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAzureAuthMode                      *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAzureAccessKey                     *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAzureContainer                     *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAzurePathPrefix                    *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAzureCloud                         *string `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportAzureEndpoint                      *string `access:"environment_file_storage,write_restrictable,manage_system_write"` // telemetry: none
	ExportAzureSSL                           *bool   `access:"environment_file_storage,write_restrictable,manage_system_write"`
	ExportAzureRequestTimeoutMilliseconds    *int64  `access:"environment_file_storage,write_restrictable"` // telemetry: none
	ExportAzurePresignExpiresSeconds         *int64  `access:"environment_file_storage,write_restrictable"` // telemetry: none
}

func (s *FileSettings) SetDefaults(isUpdate bool) {
	if s.EnableFileAttachments == nil {
		s.EnableFileAttachments = new(true)
	}

	if s.EnableMobileUpload == nil {
		s.EnableMobileUpload = new(true)
	}

	if s.EnableMobileDownload == nil {
		s.EnableMobileDownload = new(true)
	}

	if s.MaxFileSize == nil {
		s.MaxFileSize = new(int64(100 * 1024 * 1024)) // 100MB (IEC)
	}

	if s.MaxImageResolution == nil {
		s.MaxImageResolution = new(int64(7680 * 4320)) // 8K, ~33MPX
	}

	if s.MaxImageDecoderConcurrency == nil {
		s.MaxImageDecoderConcurrency = new(int64(-1)) // Default to NumCPU
	}

	if s.DriverName == nil {
		s.DriverName = new(ImageDriverLocal)
	}

	if s.Directory == nil || *s.Directory == "" {
		s.Directory = new(FileSettingsDefaultDirectory)
	}

	if s.EnablePublicLink == nil {
		s.EnablePublicLink = new(false)
	}

	if s.ExtractContent == nil {
		s.ExtractContent = new(true)
	}

	if s.ExtractContentTimeout == nil {
		s.ExtractContentTimeout = new(10)
	}

	if isUpdate {
		// When updating an existing configuration, ensure link salt has been specified.
		if s.PublicLinkSalt == nil || *s.PublicLinkSalt == "" {
			s.PublicLinkSalt = new(NewRandomString(32))
		}
	} else {
		// When generating a blank configuration, leave link salt empty to be generated on server start.
		s.PublicLinkSalt = new("")
	}

	if s.InitialFont == nil {
		// Defaults to "nunito-bold.ttf"
		s.InitialFont = new("nunito-bold.ttf")
	}

	if s.AmazonS3AccessKeyId == nil {
		s.AmazonS3AccessKeyId = new("")
	}

	if s.AmazonS3SecretAccessKey == nil {
		s.AmazonS3SecretAccessKey = new("")
	}

	if s.AmazonS3Bucket == nil {
		s.AmazonS3Bucket = new("")
	}

	if s.AmazonS3PathPrefix == nil {
		s.AmazonS3PathPrefix = new("")
	}

	if s.AmazonS3Region == nil {
		s.AmazonS3Region = new("")
	}

	if s.AmazonS3Endpoint == nil || *s.AmazonS3Endpoint == "" {
		// Defaults to "s3.amazonaws.com"
		s.AmazonS3Endpoint = new("s3.amazonaws.com")
	}

	if s.AmazonS3SSL == nil {
		s.AmazonS3SSL = new(true) // Secure by default.
	}

	if s.AmazonS3SignV2 == nil {
		s.AmazonS3SignV2 = new(bool)
		// Signature v2 is not enabled by default.
	}

	if s.AmazonS3SSE == nil {
		s.AmazonS3SSE = new(false) // Not Encrypted by default.
	}

	if s.AmazonS3Trace == nil {
		s.AmazonS3Trace = new(false)
	}

	if s.AmazonS3RequestTimeoutMilliseconds == nil {
		s.AmazonS3RequestTimeoutMilliseconds = new(int64(30000))
	}

	if s.AmazonS3UploadPartSizeBytes == nil {
		s.AmazonS3UploadPartSizeBytes = new(int64(FileSettingsDefaultS3UploadPartSizeBytes))
	}

	if s.AmazonS3StorageClass == nil {
		s.AmazonS3StorageClass = new("")
	}

	if s.AzureStorageAccount == nil {
		s.AzureStorageAccount = NewPointer("")
	}

	if s.AzureAuthMode == nil {
		s.AzureAuthMode = NewPointer(AzureAuthModeSharedKey)
	}

	if s.AzureAccessKey == nil {
		s.AzureAccessKey = NewPointer("")
	}

	if s.AzureContainer == nil {
		s.AzureContainer = NewPointer("")
	}

	if s.AzurePathPrefix == nil {
		s.AzurePathPrefix = NewPointer("")
	}

	if s.AzureCloud == nil {
		s.AzureCloud = NewPointer(AzureCloudCommercial)
	}

	if s.AzureEndpoint == nil {
		s.AzureEndpoint = NewPointer("")
	}

	if s.AzureSSL == nil {
		s.AzureSSL = NewPointer(true)
	}

	if s.AzureRequestTimeoutMilliseconds == nil {
		s.AzureRequestTimeoutMilliseconds = NewPointer(int64(30000))
	}

	if s.DedicatedExportStore == nil {
		s.DedicatedExportStore = new(false)
	}

	if s.ExportDriverName == nil {
		s.ExportDriverName = new(ImageDriverLocal)
	}

	if s.ExportDirectory == nil || *s.ExportDirectory == "" {
		s.ExportDirectory = new(FileSettingsDefaultDirectory)
	}

	if s.ExportAmazonS3AccessKeyId == nil {
		s.ExportAmazonS3AccessKeyId = new("")
	}

	if s.ExportAmazonS3SecretAccessKey == nil {
		s.ExportAmazonS3SecretAccessKey = new("")
	}

	if s.ExportAmazonS3Bucket == nil {
		s.ExportAmazonS3Bucket = new("")
	}

	if s.ExportAmazonS3PathPrefix == nil {
		s.ExportAmazonS3PathPrefix = new("")
	}

	if s.ExportAmazonS3Region == nil {
		s.ExportAmazonS3Region = new("")
	}

	if s.ExportAmazonS3Endpoint == nil || *s.ExportAmazonS3Endpoint == "" {
		// Defaults to "s3.amazonaws.com"
		s.ExportAmazonS3Endpoint = new("s3.amazonaws.com")
	}

	if s.ExportAmazonS3SSL == nil {
		s.ExportAmazonS3SSL = new(true) // Secure by default.
	}

	if s.ExportAmazonS3SignV2 == nil {
		s.ExportAmazonS3SignV2 = new(bool)
		// Signature v2 is not enabled by default.
	}

	if s.ExportAmazonS3SSE == nil {
		s.ExportAmazonS3SSE = new(false) // Not Encrypted by default.
	}

	if s.ExportAmazonS3Trace == nil {
		s.ExportAmazonS3Trace = new(false)
	}

	if s.ExportAmazonS3RequestTimeoutMilliseconds == nil {
		s.ExportAmazonS3RequestTimeoutMilliseconds = new(int64(30000))
	}

	if s.ExportAmazonS3PresignExpiresSeconds == nil {
		s.ExportAmazonS3PresignExpiresSeconds = new(int64(21600)) // 6h
	}

	if s.ExportAmazonS3UploadPartSizeBytes == nil {
		s.ExportAmazonS3UploadPartSizeBytes = new(int64(FileSettingsDefaultS3ExportUploadPartSizeBytes))
	}

	if s.ExportAmazonS3StorageClass == nil {
		s.ExportAmazonS3StorageClass = new("")
	}

	if s.ExportAzureStorageAccount == nil {
		s.ExportAzureStorageAccount = NewPointer("")
	}

	if s.ExportAzureAuthMode == nil {
		s.ExportAzureAuthMode = NewPointer(AzureAuthModeSharedKey)
	}

	if s.ExportAzureAccessKey == nil {
		s.ExportAzureAccessKey = NewPointer("")
	}

	if s.ExportAzureContainer == nil {
		s.ExportAzureContainer = NewPointer("")
	}

	if s.ExportAzurePathPrefix == nil {
		s.ExportAzurePathPrefix = NewPointer("")
	}

	if s.ExportAzureCloud == nil {
		s.ExportAzureCloud = NewPointer(AzureCloudCommercial)
	}

	if s.ExportAzureEndpoint == nil {
		s.ExportAzureEndpoint = NewPointer("")
	}

	if s.ExportAzureSSL == nil {
		s.ExportAzureSSL = NewPointer(true)
	}

	if s.ExportAzureRequestTimeoutMilliseconds == nil {
		s.ExportAzureRequestTimeoutMilliseconds = NewPointer(int64(30000))
	}

	if s.ExportAzurePresignExpiresSeconds == nil {
		s.ExportAzurePresignExpiresSeconds = NewPointer(int64(21600)) // 6h
	}
}

type EmailSettings struct {
	EnableSignUpWithEmail             *bool   `access:"authentication_email"`
	EnableSignInWithEmail             *bool   `access:"authentication_email"`
	EnableSignInWithUsername          *bool   `access:"authentication_email"`
	SendEmailNotifications            *bool   `access:"site_notifications"`
	UseChannelInEmailNotifications    *bool   `access:"site_notifications"`
	RequireEmailVerification          *bool   `access:"authentication_email"`
	FeedbackName                      *string `access:"site_notifications"`
	FeedbackEmail                     *string `access:"site_notifications,cloud_restrictable"`
	ReplyToAddress                    *string `access:"site_notifications,cloud_restrictable"`
	FeedbackOrganization              *string `access:"site_notifications"`
	EnableSMTPAuth                    *bool   `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"`
	SMTPUsername                      *string `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	SMTPPassword                      *string `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	SMTPServer                        *string `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	SMTPPort                          *string `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"` // telemetry: none
	SMTPServerTimeout                 *int    `access:"cloud_restrictable"`
	ConnectionSecurity                *string `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"`
	SendPushNotifications             *bool   `access:"environment_push_notification_server"`
	PushNotificationServer            *string `access:"environment_push_notification_server"` // telemetry: none
	PushNotificationContents          *string `access:"site_notifications"`
	PushNotificationBuffer            *int    // telemetry: none
	EnableEmailBatching               *bool   `access:"site_notifications"`
	EmailBatchingBufferSize           *int    `access:"site_notifications"`
	EmailBatchingInterval             *int    `access:"site_notifications"`
	EnablePreviewModeBanner           *bool   `access:"site_notifications"`
	SkipServerCertificateVerification *bool   `access:"environment_smtp,write_restrictable,cloud_restrictable,manage_system_write"`
	EmailNotificationContentsType     *string `access:"site_notifications"`
}

func (s *EmailSettings) SetDefaults(isUpdate bool) {
	if s.EnableSignUpWithEmail == nil {
		s.EnableSignUpWithEmail = new(true)
	}

	if s.EnableSignInWithEmail == nil {
		s.EnableSignInWithEmail = new(*s.EnableSignUpWithEmail)
	}

	if s.EnableSignInWithUsername == nil {
		s.EnableSignInWithUsername = new(true)
	}

	if s.SendEmailNotifications == nil {
		s.SendEmailNotifications = new(true)
	}

	if s.UseChannelInEmailNotifications == nil {
		s.UseChannelInEmailNotifications = new(false)
	}

	if s.RequireEmailVerification == nil {
		s.RequireEmailVerification = new(false)
	}

	if s.FeedbackName == nil {
		s.FeedbackName = new("")
	}

	if s.FeedbackEmail == nil {
		s.FeedbackEmail = new("test@example.com")
	}

	if s.ReplyToAddress == nil {
		s.ReplyToAddress = new("test@example.com")
	}

	if s.FeedbackOrganization == nil {
		s.FeedbackOrganization = new(EmailSettingsDefaultFeedbackOrganization)
	}

	if s.EnableSMTPAuth == nil {
		if s.ConnectionSecurity == nil || *s.ConnectionSecurity == ConnSecurityNone {
			s.EnableSMTPAuth = new(false)
		} else {
			s.EnableSMTPAuth = new(true)
		}
	}

	if s.SMTPUsername == nil {
		s.SMTPUsername = new("")
	}

	if s.SMTPPassword == nil {
		s.SMTPPassword = new("")
	}

	if s.SMTPServer == nil {
		s.SMTPServer = new("")
	}

	if s.SMTPPort == nil {
		s.SMTPPort = new("")
	}

	if s.SMTPServerTimeout == nil || *s.SMTPServerTimeout == 0 {
		s.SMTPServerTimeout = new(10)
	}

	if s.ConnectionSecurity == nil || *s.ConnectionSecurity == ConnSecurityPlain {
		s.ConnectionSecurity = new(ConnSecurityNone)
	}

	if s.SendPushNotifications == nil {
		s.SendPushNotifications = new(!isUpdate)
	}

	if s.PushNotificationServer == nil {
		if isUpdate {
			s.PushNotificationServer = new("")
		} else {
			s.PushNotificationServer = new(GenericNotificationServer)
		}
	}

	if s.PushNotificationContents == nil {
		s.PushNotificationContents = new(FullNotification)
	}

	if s.PushNotificationBuffer == nil {
		s.PushNotificationBuffer = new(1000)
	}

	if s.EnableEmailBatching == nil {
		s.EnableEmailBatching = new(false)
	}

	if s.EmailBatchingBufferSize == nil {
		s.EmailBatchingBufferSize = new(EmailBatchingBufferSize)
	}

	if s.EmailBatchingInterval == nil {
		s.EmailBatchingInterval = new(EmailBatchingInterval)
	}

	if s.EnablePreviewModeBanner == nil {
		s.EnablePreviewModeBanner = new(true)
	}

	if *s.ConnectionSecurity == ConnSecurityPlain {
		*s.ConnectionSecurity = ConnSecurityNone
	}

	if s.SkipServerCertificateVerification == nil {
		s.SkipServerCertificateVerification = new(false)
	}

	if s.EmailNotificationContentsType == nil {
		s.EmailNotificationContentsType = new(EmailNotificationContentsFull)
	}
}

// The SMTP server and port SetDefaults used to fill in, still saved in the config of older servers.
const (
	oldDefaultSMTPServer = "localhost"
	oldDefaultSMTPPort   = "10025"
)

// IsSMTPConfigured reports whether an SMTP server was set up. An empty server or port, or one still at exactly
// the old default localhost:10025, counts as never configured; localhost on any other port is a real local relay.
func (s *EmailSettings) IsSMTPConfigured() bool {
	server, port := SafeDereference(s.SMTPServer), SafeDereference(s.SMTPPort)
	if server == "" || port == "" {
		return false
	}
	return server != oldDefaultSMTPServer || port != oldDefaultSMTPPort
}

type RateLimitSettings struct {
	Enable           *bool  `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
	PerSec           *int   `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
	MaxBurst         *int   `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
	MemoryStoreSize  *int   `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
	VaryByRemoteAddr *bool  `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
	VaryByUser       *bool  `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
	VaryByHeader     string `access:"environment_rate_limiting,write_restrictable,cloud_restrictable"`
}

func (s *RateLimitSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.PerSec == nil {
		s.PerSec = new(10)
	}

	if s.MaxBurst == nil {
		s.MaxBurst = new(100)
	}

	if s.MemoryStoreSize == nil {
		s.MemoryStoreSize = new(10000)
	}

	if s.VaryByRemoteAddr == nil {
		s.VaryByRemoteAddr = new(true)
	}

	if s.VaryByUser == nil {
		s.VaryByUser = new(false)
	}
}

type PrivacySettings struct {
	ShowEmailAddress *bool `access:"site_users_and_teams"`
	ShowFullName     *bool `access:"site_users_and_teams"`
	UseAnonymousURLs *bool `access:"site_users_and_teams"`
}

func (s *PrivacySettings) setDefaults() {
	if s.ShowEmailAddress == nil {
		s.ShowEmailAddress = new(true)
	}

	if s.ShowFullName == nil {
		s.ShowFullName = new(true)
	}

	if s.UseAnonymousURLs == nil {
		s.UseAnonymousURLs = new(false)
	}
}

type SupportSettings struct {
	TermsOfServiceLink                     *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	PrivacyPolicyLink                      *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	AboutLink                              *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	HelpLink                               *string `access:"site_customization"`
	ReportAProblemLink                     *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	ReportAProblemType                     *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	ReportAProblemMail                     *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	AllowDownloadLogs                      *bool   `access:"site_customization,write_restrictable,cloud_restrictable"`
	ForgotPasswordLink                     *string `access:"site_customization,write_restrictable,cloud_restrictable"`
	SupportEmail                           *string `access:"site_notifications"`
	CustomTermsOfServiceEnabled            *bool   `access:"compliance_custom_terms_of_service"`
	CustomTermsOfServiceReAcceptancePeriod *int    `access:"compliance_custom_terms_of_service"`
	EnableAskCommunityLink                 *bool   `access:"site_customization"`
}

func (s *SupportSettings) SetDefaults() {
	if !isSafeLink(s.TermsOfServiceLink) {
		*s.TermsOfServiceLink = SupportSettingsDefaultTermsOfServiceLink
	}

	if s.TermsOfServiceLink == nil {
		s.TermsOfServiceLink = new(SupportSettingsDefaultTermsOfServiceLink)
	}

	if !isSafeLink(s.PrivacyPolicyLink) {
		*s.PrivacyPolicyLink = ""
	}

	if s.PrivacyPolicyLink == nil {
		s.PrivacyPolicyLink = new(SupportSettingsDefaultPrivacyPolicyLink)
	}

	if !isSafeLink(s.AboutLink) {
		*s.AboutLink = ""
	}

	if s.AboutLink == nil {
		s.AboutLink = new(SupportSettingsDefaultAboutLink)
	}

	if !isSafeLink(s.HelpLink) {
		*s.HelpLink = ""
	}

	if s.HelpLink == nil {
		s.HelpLink = new(SupportSettingsDefaultHelpLink)
	}

	if !isSafeLink(s.ReportAProblemLink) {
		*s.ReportAProblemLink = ""
	}

	if s.ReportAProblemLink == nil {
		s.ReportAProblemLink = new(SupportSettingsDefaultReportAProblemLink)
	}

	if s.ReportAProblemType == nil {
		s.ReportAProblemType = new(SupportSettingsDefaultReportAProblemType)
	}

	if s.ReportAProblemMail == nil {
		s.ReportAProblemMail = new("")
	}

	if s.AllowDownloadLogs == nil {
		s.AllowDownloadLogs = new(true)
	}

	if !isSafeLink(s.ForgotPasswordLink) {
		*s.ForgotPasswordLink = ""
	}

	if s.ForgotPasswordLink == nil {
		s.ForgotPasswordLink = new("")
	}

	if s.SupportEmail == nil {
		s.SupportEmail = new(SupportSettingsDefaultSupportEmail)
	}

	if s.CustomTermsOfServiceEnabled == nil {
		s.CustomTermsOfServiceEnabled = new(false)
	}

	if s.CustomTermsOfServiceReAcceptancePeriod == nil {
		s.CustomTermsOfServiceReAcceptancePeriod = new(SupportSettingsDefaultReAcceptancePeriod)
	}

	if s.EnableAskCommunityLink == nil {
		s.EnableAskCommunityLink = new(true)
	}
}

func (s *SupportSettings) isValid() *AppError {
	if *s.SupportEmail != "" && !IsValidEmail(strings.ToLower(*s.SupportEmail)) {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_address.app_error", map[string]any{"Setting": "SupportSettings.SupportEmail"}, "", http.StatusBadRequest)
	}

	if appErr := validateNonNegativeNumber(*s.CustomTermsOfServiceReAcceptancePeriod, "SupportSettings.CustomTermsOfServiceReAcceptancePeriod"); appErr != nil {
		return appErr
	}

	if s.ReportAProblemType != nil {
		if *s.ReportAProblemType == SupportSettingsReportAProblemTypeMail {
			if s.ReportAProblemMail == nil {
				return NewAppError("Config.IsValid", "model.config.is_valid.report_a_problem_mail.missing.app_error", nil, "", http.StatusBadRequest)
			}
			if !IsValidEmail(strings.ToLower(*s.ReportAProblemMail)) {
				return NewAppError("Config.IsValid", "model.config.is_valid.report_a_problem_mail.invalid.app_error", nil, "", http.StatusBadRequest)
			}
		}
		if *s.ReportAProblemType == SupportSettingsReportAProblemTypeLink {
			if s.ReportAProblemLink == nil {
				return NewAppError("Config.IsValid", "model.config.is_valid.report_a_problem_link.missing.app_error", nil, "", http.StatusBadRequest)
			}

			if !IsValidHTTPURL(*s.ReportAProblemLink) {
				return NewAppError("Config.IsValid", "model.config.is_valid.report_a_problem_link.invalid.app_error", nil, "", http.StatusBadRequest)
			}
		}
	}

	return nil
}

type AnnouncementSettings struct {
	EnableBanner          *bool   `access:"site_announcement_banner"`
	BannerText            *string `access:"site_announcement_banner"` // telemetry: none
	BannerColor           *string `access:"site_announcement_banner"`
	BannerTextColor       *string `access:"site_announcement_banner"`
	AllowBannerDismissal  *bool   `access:"site_announcement_banner"`
	AdminNoticesEnabled   *bool   `access:"site_notices"`
	UserNoticesEnabled    *bool   `access:"site_notices"`
	NoticesURL            *string `access:"site_notices,write_restrictable"` // telemetry: none
	NoticesFetchFrequency *int    `access:"site_notices,write_restrictable"` // telemetry: none
	NoticesSkipCache      *bool   `access:"site_notices,write_restrictable"` // telemetry: none
}

func (s *AnnouncementSettings) SetDefaults() {
	if s.EnableBanner == nil {
		s.EnableBanner = new(false)
	}

	if s.BannerText == nil {
		s.BannerText = new("")
	}

	if s.BannerColor == nil {
		s.BannerColor = new(AnnouncementSettingsDefaultBannerColor)
	}

	if s.BannerTextColor == nil {
		s.BannerTextColor = new(AnnouncementSettingsDefaultBannerTextColor)
	}

	if s.AllowBannerDismissal == nil {
		s.AllowBannerDismissal = new(true)
	}

	if s.AdminNoticesEnabled == nil {
		s.AdminNoticesEnabled = new(true)
	}

	if s.UserNoticesEnabled == nil {
		s.UserNoticesEnabled = new(true)
	}
	if s.NoticesURL == nil {
		s.NoticesURL = new(AnnouncementSettingsDefaultNoticesJsonURL)
	}
	if s.NoticesSkipCache == nil {
		s.NoticesSkipCache = new(false)
	}
	if s.NoticesFetchFrequency == nil {
		s.NoticesFetchFrequency = new(AnnouncementSettingsDefaultNoticesFetchFrequencySeconds)
	}
}

func (s *AnnouncementSettings) isValid() *AppError {
	if appErr := validatePositiveNumber(*s.NoticesFetchFrequency, "AnnouncementSettings.NoticesFetchFrequency"); appErr != nil {
		return appErr
	}

	return nil
}

// DefaultFollowOSAppearance decides whether new accounts start synced with the OS appearance.
// DefaultLightTheme and DefaultDarkTheme apply to users who sync their theme with the OS. When empty,
// clients use DefaultTheme if it has the matching scheme, or else Denim (light) or Onyx (dark).
type ThemeSettings struct {
	EnableThemeSelection      *bool    `access:"site_customization"`
	DefaultTheme              *string  `access:"site_customization"`
	DefaultFollowOSAppearance *bool    `access:"site_customization"`
	DefaultLightTheme         *string  `access:"site_customization"`
	DefaultDarkTheme          *string  `access:"site_customization"`
	AllowCustomThemes         *bool    `access:"site_customization"`
	AllowedThemes             []string `access:"site_customization"`
}

func (s *ThemeSettings) SetDefaults() {
	if s.EnableThemeSelection == nil {
		s.EnableThemeSelection = new(true)
	}

	if s.DefaultTheme == nil {
		s.DefaultTheme = new(TeamSettingsDefaultTeamText)
	}

	if s.DefaultFollowOSAppearance == nil {
		s.DefaultFollowOSAppearance = new(true)
	}

	if s.DefaultLightTheme == nil {
		s.DefaultLightTheme = new("")
	}

	if s.DefaultDarkTheme == nil {
		s.DefaultDarkTheme = new("")
	}

	if s.AllowCustomThemes == nil {
		s.AllowCustomThemes = new(true)
	}

	if s.AllowedThemes == nil {
		s.AllowedThemes = []string{}
	}
}

// LightThemePresets and DarkThemePresets are the built-in themes of each scheme.
var (
	LightThemePresets = []string{"denim", "sapphire", "quartz"}
	DarkThemePresets  = []string{"indigo", "onyx"}
)

func (s *ThemeSettings) isValid() *AppError {
	if !isSchemeThemeOrEmpty(s.DefaultLightTheme, LightThemePresets) {
		return NewAppError("Config.IsValid", "model.config.is_valid.theme_settings.default_light_theme.app_error", nil, "", http.StatusBadRequest)
	}
	if !isSchemeThemeOrEmpty(s.DefaultDarkTheme, DarkThemePresets) {
		return NewAppError("Config.IsValid", "model.config.is_valid.theme_settings.default_dark_theme.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

func isSchemeThemeOrEmpty(theme *string, presets []string) bool {
	if theme == nil {
		return true
	}
	key := strings.ToLower(strings.TrimSpace(*theme))
	return key == "" || slices.Contains(presets, key)
}

type TeamSettings struct {
	SiteName                        *string `access:"site_customization"`
	MaxUsersPerTeam                 *int    `access:"site_users_and_teams"` // 0 means no limit
	EnableJoinLeaveMessageByDefault *bool   `access:"site_users_and_teams"`
	EnableUserCreation              *bool   `access:"authentication_signup"`
	EnableOpenServer                *bool   `access:"authentication_signup"`
	EnableUserDeactivation          *bool   `access:"site_users_and_teams"`
	RestrictCreationToDomains       *string `access:"authentication_signup"` // telemetry: none
	EnableCustomUserStatuses        *bool   `access:"site_users_and_teams"`
	EnableCustomBrand               *bool   `access:"site_customization"`
	CustomBrandText                 *string `access:"site_customization"`
	CustomDescriptionText           *string `access:"site_customization"`
	RestrictDirectMessage           *string `access:"site_users_and_teams"`
	EnableLastActiveTime            *bool   `access:"site_users_and_teams"`
	// In seconds.
	UserStatusAwayTimeout               *int64   `access:"site_users_and_teams"`
	MaxChannelsPerTeam                  *int64   `access:"site_users_and_teams"` // 0 means no limit
	EnableChannelCategorySorting        *bool    `access:"site_users_and_teams"`
	MaxNotificationsPerChannel          *int64   `access:"environment_push_notification_server"`
	EnableConfirmNotificationsToChannel *bool    `access:"site_notifications"`
	TeammateNameDisplay                 *string  `access:"site_users_and_teams"`
	ExperimentalEnableAutomaticReplies  *bool    `access:"experimental_features"`
	LockTeammateNameDisplay             *bool    `access:"site_users_and_teams"`
	LockProfileFieldsForEmailUsers      *string  `access:"site_users_and_teams"`
	ExperimentalPrimaryTeam             *string  `access:"experimental_features"`
	ExperimentalDefaultChannels         []string `access:"experimental_features"`
}

func (s *TeamSettings) SetDefaults() {
	if s.SiteName == nil || *s.SiteName == "" {
		s.SiteName = new(TeamSettingsDefaultSiteName)
	}

	if s.MaxUsersPerTeam == nil {
		s.MaxUsersPerTeam = new(TeamSettingsDefaultMaxUsersPerTeam)
	}

	if s.EnableJoinLeaveMessageByDefault == nil {
		s.EnableJoinLeaveMessageByDefault = new(true)
	}

	if s.EnableUserCreation == nil {
		s.EnableUserCreation = new(true)
	}

	if s.EnableOpenServer == nil {
		s.EnableOpenServer = new(false)
	}

	if s.RestrictCreationToDomains == nil {
		s.RestrictCreationToDomains = new("")
	}

	if s.EnableCustomUserStatuses == nil {
		s.EnableCustomUserStatuses = new(true)
	}

	if s.EnableLastActiveTime == nil {
		s.EnableLastActiveTime = new(true)
	}

	if s.EnableCustomBrand == nil {
		s.EnableCustomBrand = new(false)
	}

	if s.EnableUserDeactivation == nil {
		s.EnableUserDeactivation = new(false)
	}

	if s.CustomBrandText == nil {
		s.CustomBrandText = new(TeamSettingsDefaultCustomBrandText)
	}

	if s.CustomDescriptionText == nil {
		s.CustomDescriptionText = new(TeamSettingsDefaultCustomDescriptionText)
	}

	if s.RestrictDirectMessage == nil {
		s.RestrictDirectMessage = new(DirectMessageAny)
	}

	if s.UserStatusAwayTimeout == nil {
		s.UserStatusAwayTimeout = new(int64(TeamSettingsDefaultUserStatusAwayTimeout))
	}

	if s.MaxChannelsPerTeam == nil {
		s.MaxChannelsPerTeam = new(int64(TeamSettingsDefaultMaxChannelsPerTeam))
	}

	if s.EnableChannelCategorySorting == nil {
		s.EnableChannelCategorySorting = new(true)
	}

	if s.MaxNotificationsPerChannel == nil {
		s.MaxNotificationsPerChannel = new(int64(1000))
	}

	if s.EnableConfirmNotificationsToChannel == nil {
		s.EnableConfirmNotificationsToChannel = new(true)
	}

	if s.ExperimentalEnableAutomaticReplies == nil {
		s.ExperimentalEnableAutomaticReplies = new(false)
	}

	if s.ExperimentalPrimaryTeam == nil {
		s.ExperimentalPrimaryTeam = new("")
	}

	if s.ExperimentalDefaultChannels == nil {
		s.ExperimentalDefaultChannels = []string{}
	}

	if s.EnableUserCreation == nil {
		s.EnableUserCreation = new(true)
	}

	if s.LockTeammateNameDisplay == nil {
		s.LockTeammateNameDisplay = new(false)
	}

	if s.LockProfileFieldsForEmailUsers == nil {
		s.LockProfileFieldsForEmailUsers = new(TeamSettingsLockProfileFieldsNone)
	}
}

type ClientRequirements struct {
	AndroidLatestVersion string `access:"write_restrictable,cloud_restrictable"`
	AndroidMinVersion    string `access:"write_restrictable,cloud_restrictable"`
	IosLatestVersion     string `access:"write_restrictable,cloud_restrictable"`
	IosMinVersion        string `access:"write_restrictable,cloud_restrictable"`
}

type LdapSettings struct {
	// Basic
	Enable               *bool   `access:"authentication_ldap"`
	EnableSync           *bool   `access:"authentication_ldap"`
	LdapServer           *string `access:"authentication_ldap"` // telemetry: none
	LdapPort             *int    `access:"authentication_ldap"` // telemetry: none
	ConnectionSecurity   *string `access:"authentication_ldap"`
	BaseDN               *string `access:"authentication_ldap"` // telemetry: none
	BindUsername         *string `access:"authentication_ldap"` // telemetry: none
	BindPassword         *string `access:"authentication_ldap"` // telemetry: none
	MaximumLoginAttempts *int    `access:"authentication_ldap"` // telemetry: none

	// Filtering
	UserFilter        *string `access:"authentication_ldap"` // telemetry: none
	GroupFilter       *string `access:"authentication_ldap"`
	GuestFilter       *string `access:"authentication_ldap"`
	EnableAdminFilter *bool
	AdminFilter       *string

	// Group Mapping
	GroupDisplayNameAttribute *string `access:"authentication_ldap"`
	GroupIdAttribute          *string `access:"authentication_ldap"`

	// User Mapping
	FirstNameAttribute *string `access:"authentication_ldap"`
	LastNameAttribute  *string `access:"authentication_ldap"`
	EmailAttribute     *string `access:"authentication_ldap"`
	UsernameAttribute  *string `access:"authentication_ldap"`
	NicknameAttribute  *string `access:"authentication_ldap"`
	IdAttribute        *string `access:"authentication_ldap"`
	PositionAttribute  *string `access:"authentication_ldap"`
	LoginIdAttribute   *string `access:"authentication_ldap"`
	PictureAttribute   *string `access:"authentication_ldap"`

	// Synchronization
	SyncIntervalMinutes *int  `access:"authentication_ldap"`
	ReAddRemovedMembers *bool `access:"authentication_ldap"`

	// Advanced
	SkipCertificateVerification *bool   `access:"authentication_ldap"`
	PublicCertificateFile       *string `access:"authentication_ldap"`
	PrivateKeyFile              *string `access:"authentication_ldap"`
	QueryTimeout                *int    `access:"authentication_ldap"`
	MaxPageSize                 *int    `access:"authentication_ldap"`

	// Customization
	LoginFieldName *string `access:"authentication_ldap"`
}

func (s *LdapSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	// When unset should default to LDAP Enabled
	if s.EnableSync == nil {
		s.EnableSync = new(*s.Enable)
	}

	if s.EnableAdminFilter == nil {
		s.EnableAdminFilter = new(false)
	}

	if s.LdapServer == nil {
		s.LdapServer = new("")
	}

	if s.LdapPort == nil {
		s.LdapPort = new(389)
	}

	if s.ConnectionSecurity == nil {
		s.ConnectionSecurity = new("")
	}

	if s.PublicCertificateFile == nil {
		s.PublicCertificateFile = new("")
	}

	if s.PrivateKeyFile == nil {
		s.PrivateKeyFile = new("")
	}

	if s.BaseDN == nil {
		s.BaseDN = new("")
	}

	if s.BindUsername == nil {
		s.BindUsername = new("")
	}

	if s.BindPassword == nil {
		s.BindPassword = new("")
	}

	if s.MaximumLoginAttempts == nil {
		s.MaximumLoginAttempts = new(LdapSettingsDefaultMaximumLoginAttempts)
	}

	if s.UserFilter == nil {
		s.UserFilter = new("")
	}

	if s.GuestFilter == nil {
		s.GuestFilter = new("")
	}

	if s.AdminFilter == nil {
		s.AdminFilter = new("")
	}

	if s.GroupFilter == nil {
		s.GroupFilter = new("")
	}

	if s.GroupDisplayNameAttribute == nil {
		s.GroupDisplayNameAttribute = new(LdapSettingsDefaultGroupDisplayNameAttribute)
	}

	if s.GroupIdAttribute == nil {
		s.GroupIdAttribute = new(LdapSettingsDefaultGroupIdAttribute)
	}

	if s.FirstNameAttribute == nil {
		s.FirstNameAttribute = new(LdapSettingsDefaultFirstNameAttribute)
	}

	if s.LastNameAttribute == nil {
		s.LastNameAttribute = new(LdapSettingsDefaultLastNameAttribute)
	}

	if s.EmailAttribute == nil {
		s.EmailAttribute = new(LdapSettingsDefaultEmailAttribute)
	}

	if s.UsernameAttribute == nil {
		s.UsernameAttribute = new(LdapSettingsDefaultUsernameAttribute)
	}

	if s.NicknameAttribute == nil {
		s.NicknameAttribute = new(LdapSettingsDefaultNicknameAttribute)
	}

	if s.IdAttribute == nil {
		s.IdAttribute = new(LdapSettingsDefaultIdAttribute)
	}

	if s.PositionAttribute == nil {
		s.PositionAttribute = new(LdapSettingsDefaultPositionAttribute)
	}

	if s.PictureAttribute == nil {
		s.PictureAttribute = new(LdapSettingsDefaultPictureAttribute)
	}

	// For those upgrading to the version when LoginIdAttribute was added
	// they need IdAttribute == LoginIdAttribute not to break
	if s.LoginIdAttribute == nil {
		s.LoginIdAttribute = s.IdAttribute
	}

	if s.SyncIntervalMinutes == nil {
		s.SyncIntervalMinutes = new(60)
	}

	if s.ReAddRemovedMembers == nil {
		s.ReAddRemovedMembers = new(false)
	}

	if s.SkipCertificateVerification == nil {
		s.SkipCertificateVerification = new(false)
	}

	if s.QueryTimeout == nil {
		s.QueryTimeout = new(60)
	}

	if s.MaxPageSize == nil {
		s.MaxPageSize = new(0)
	}

	if s.LoginFieldName == nil {
		s.LoginFieldName = new(LdapSettingsDefaultLoginFieldName)
	}
}

type ComplianceSettings struct {
	Enable      *bool   `access:"compliance_compliance_monitoring"`
	Directory   *string `access:"compliance_compliance_monitoring"` // telemetry: none
	EnableDaily *bool   `access:"compliance_compliance_monitoring"`
	BatchSize   *int    `access:"compliance_compliance_monitoring"` // telemetry: none
}

func (s *ComplianceSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.Directory == nil {
		s.Directory = new("./data/")
	}

	if s.EnableDaily == nil {
		s.EnableDaily = new(false)
	}

	if s.BatchSize == nil {
		s.BatchSize = new(30000)
	}
}

type LocalizationSettings struct {
	DefaultServerLocale *string `access:"site_localization"`
	DefaultClientLocale *string `access:"site_localization"`
	AvailableLocales    *string `access:"site_localization"`
}

func (s *LocalizationSettings) SetDefaults() {
	if s.DefaultServerLocale == nil {
		s.DefaultServerLocale = new(DefaultLocale)
	}

	if s.DefaultClientLocale == nil {
		s.DefaultClientLocale = new(DefaultLocale)
	}

	if s.AvailableLocales == nil {
		s.AvailableLocales = new("")
	}
}

type AutoTranslationSettings struct {
	Enable          *bool                           `access:"site_localization,cloud_restrictable"`
	RestrictDMAndGM *bool                           `access:"site_localization,cloud_restrictable"`
	Provider        *string                         `access:"site_localization,cloud_restrictable"`
	TargetLanguages *[]string                       `access:"site_localization,cloud_restrictable"`
	Workers         *int                            `access:"site_localization,cloud_restrictable"`
	TimeoutMs       *int                            `access:"site_localization,cloud_restrictable"`
	LibreTranslate  *LibreTranslateProviderSettings `access:"site_localization,cloud_restrictable"`
	Agents          *AgentsProviderSettings         `access:"site_localization,cloud_restrictable"`
}

// LibreTranslateProviderSettings configures the LibreTranslate translation provider.
type LibreTranslateProviderSettings struct {
	URL    *string `access:"site_localization,cloud_restrictable"` // LibreTranslate server URL
	APIKey *string `access:"site_localization,cloud_restrictable"` // Optional API key for authenticated requests
}

type AgentsProviderSettings struct {
	LLMServiceID *string `access:"site_localization,cloud_restrictable"`
}

func (s *AutoTranslationSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.Provider == nil {
		s.Provider = new("")
	}

	if s.TargetLanguages == nil {
		s.TargetLanguages = &[]string{"en"}
	}

	if s.Workers == nil {
		s.Workers = new(AutoTranslationDefaultWorkers)
	}

	if s.TimeoutMs == nil {
		s.TimeoutMs = new(5000)
	}

	if s.LibreTranslate == nil {
		s.LibreTranslate = &LibreTranslateProviderSettings{}
	}
	s.LibreTranslate.SetDefaults()

	if s.Agents == nil {
		s.Agents = &AgentsProviderSettings{}
	}
	s.Agents.SetDefaults()

	if s.RestrictDMAndGM == nil {
		s.RestrictDMAndGM = new(false)
	}
}

func (s *LibreTranslateProviderSettings) SetDefaults() {
	if s.URL == nil {
		s.URL = new("")
	}

	if s.APIKey == nil {
		s.APIKey = new("")
	}
}

func (s *AgentsProviderSettings) SetDefaults() {
	if s.LLMServiceID == nil {
		s.LLMServiceID = new("")
	}
}

type SamlSettings struct {
	// Basic
	Enable                        *bool `access:"authentication_saml"`
	EnableSyncWithLdap            *bool `access:"authentication_saml"`
	EnableSyncWithLdapIncludeAuth *bool `access:"authentication_saml"`
	IgnoreGuestsLdapSync          *bool `access:"authentication_saml"`

	Verify         *bool `access:"authentication_saml"`
	VerifyAudience *bool `access:"authentication_saml"`
	Encrypt        *bool `access:"authentication_saml"`
	SignRequest    *bool `access:"authentication_saml"`

	IdpURL                      *string `access:"authentication_saml"` // telemetry: none
	IdpDescriptorURL            *string `access:"authentication_saml"` // telemetry: none
	IdpMetadataURL              *string `access:"authentication_saml"` // telemetry: none
	ServiceProviderIdentifier   *string `access:"authentication_saml"` // telemetry: none
	AssertionConsumerServiceURL *string `access:"authentication_saml"` // telemetry: none

	SignatureAlgorithm *string `access:"authentication_saml"`
	CanonicalAlgorithm *string `access:"authentication_saml"`

	ScopingIDPProviderId *string `access:"authentication_saml"`
	ScopingIDPName       *string `access:"authentication_saml"`

	IdpCertificateFile    *string `access:"authentication_saml"` // telemetry: none
	PublicCertificateFile *string `access:"authentication_saml"` // telemetry: none
	PrivateKeyFile        *string `access:"authentication_saml"` // telemetry: none

	// User Mapping
	IdAttribute          *string `access:"authentication_saml"`
	GuestAttribute       *string `access:"authentication_saml"`
	EnableAdminAttribute *bool
	AdminAttribute       *string
	FirstNameAttribute   *string `access:"authentication_saml"`
	LastNameAttribute    *string `access:"authentication_saml"`
	EmailAttribute       *string `access:"authentication_saml"`
	UsernameAttribute    *string `access:"authentication_saml"`
	NicknameAttribute    *string `access:"authentication_saml"`
	LocaleAttribute      *string `access:"authentication_saml"`
	PositionAttribute    *string `access:"authentication_saml"`

	LoginButtonText *string `access:"authentication_saml"`
}

func (s *SamlSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.EnableSyncWithLdap == nil {
		s.EnableSyncWithLdap = new(false)
	}

	if s.EnableSyncWithLdapIncludeAuth == nil {
		s.EnableSyncWithLdapIncludeAuth = new(false)
	}

	if s.IgnoreGuestsLdapSync == nil {
		s.IgnoreGuestsLdapSync = new(false)
	}

	if s.EnableAdminAttribute == nil {
		s.EnableAdminAttribute = new(false)
	}

	if s.Verify == nil {
		s.Verify = new(true)
	}

	// Must be manually enabled for existing installations with SAML already enabled.
	if s.VerifyAudience == nil {
		s.VerifyAudience = new(!*s.Enable)
	}

	if s.Encrypt == nil {
		s.Encrypt = new(true)
	}

	if s.SignRequest == nil {
		s.SignRequest = new(false)
	}

	if s.SignatureAlgorithm == nil {
		s.SignatureAlgorithm = new(SamlSettingsDefaultSignatureAlgorithm)
	}

	if s.CanonicalAlgorithm == nil {
		s.CanonicalAlgorithm = new(SamlSettingsDefaultCanonicalAlgorithm)
	}

	if s.IdpURL == nil {
		s.IdpURL = new("")
	}

	if s.IdpDescriptorURL == nil {
		s.IdpDescriptorURL = new("")
	}

	if s.ServiceProviderIdentifier == nil {
		if s.IdpDescriptorURL != nil {
			s.ServiceProviderIdentifier = new(*s.IdpDescriptorURL)
		} else {
			s.ServiceProviderIdentifier = new("")
		}
	}

	if s.IdpMetadataURL == nil {
		s.IdpMetadataURL = new("")
	}

	if s.IdpCertificateFile == nil {
		s.IdpCertificateFile = new("")
	}

	if s.PublicCertificateFile == nil {
		s.PublicCertificateFile = new("")
	}

	if s.PrivateKeyFile == nil {
		s.PrivateKeyFile = new("")
	}

	if s.AssertionConsumerServiceURL == nil {
		s.AssertionConsumerServiceURL = new("")
	}

	if s.ScopingIDPProviderId == nil {
		s.ScopingIDPProviderId = new("")
	}

	if s.ScopingIDPName == nil {
		s.ScopingIDPName = new("")
	}

	if s.LoginButtonText == nil || *s.LoginButtonText == "" {
		s.LoginButtonText = new(UserAuthServiceSamlText)
	}

	if s.IdAttribute == nil {
		s.IdAttribute = new(SamlSettingsDefaultIdAttribute)
	}

	if s.GuestAttribute == nil {
		s.GuestAttribute = new(SamlSettingsDefaultGuestAttribute)
	}
	if s.AdminAttribute == nil {
		s.AdminAttribute = new(SamlSettingsDefaultAdminAttribute)
	}
	if s.FirstNameAttribute == nil {
		s.FirstNameAttribute = new(SamlSettingsDefaultFirstNameAttribute)
	}

	if s.LastNameAttribute == nil {
		s.LastNameAttribute = new(SamlSettingsDefaultLastNameAttribute)
	}

	if s.EmailAttribute == nil {
		s.EmailAttribute = new(SamlSettingsDefaultEmailAttribute)
	}

	if s.UsernameAttribute == nil {
		s.UsernameAttribute = new(SamlSettingsDefaultUsernameAttribute)
	}

	if s.NicknameAttribute == nil {
		s.NicknameAttribute = new(SamlSettingsDefaultNicknameAttribute)
	}

	if s.PositionAttribute == nil {
		s.PositionAttribute = new(SamlSettingsDefaultPositionAttribute)
	}

	if s.LocaleAttribute == nil {
		s.LocaleAttribute = new(SamlSettingsDefaultLocaleAttribute)
	}
}

type NativeAppSettings struct {
	AppCustomURLSchemes           []string `access:"site_customization,write_restrictable,cloud_restrictable"` // telemetry: none
	AppDownloadLink               *string  `access:"site_customization,write_restrictable,cloud_restrictable"`
	AndroidAppDownloadLink        *string  `access:"site_customization,write_restrictable,cloud_restrictable"`
	IosAppDownloadLink            *string  `access:"site_customization,write_restrictable,cloud_restrictable"`
	MobileExternalBrowser         *bool    `access:"site_customization,write_restrictable,cloud_restrictable"`
	MobileEnableBiometrics        *bool    `access:"site_customization,write_restrictable"`
	MobilePreventScreenCapture    *bool    `access:"site_customization,write_restrictable"`
	MobileJailbreakProtection     *bool    `access:"site_customization,write_restrictable"`
	MobileEnableSecureFilePreview *bool    `access:"site_customization,write_restrictable"`
	MobileAllowPdfLinkNavigation  *bool    `access:"site_customization,write_restrictable"`
}

func (s *NativeAppSettings) SetDefaults() {
	if s.AppDownloadLink == nil {
		s.AppDownloadLink = new(NativeappSettingsDefaultAppDownloadLink)
	}

	if s.AndroidAppDownloadLink == nil {
		s.AndroidAppDownloadLink = new(NativeappSettingsDefaultAndroidAppDownloadLink)
	}

	if s.IosAppDownloadLink == nil {
		s.IosAppDownloadLink = new(NativeappSettingsDefaultIosAppDownloadLink)
	}

	if s.AppCustomURLSchemes == nil {
		s.AppCustomURLSchemes = GetDefaultAppCustomURLSchemes()
	}

	if s.MobileExternalBrowser == nil {
		s.MobileExternalBrowser = new(false)
	}

	if s.MobileEnableBiometrics == nil {
		s.MobileEnableBiometrics = new(false)
	}

	if s.MobilePreventScreenCapture == nil {
		s.MobilePreventScreenCapture = new(false)
	}

	if s.MobileJailbreakProtection == nil {
		s.MobileJailbreakProtection = new(false)
	}

	if s.MobileEnableSecureFilePreview == nil {
		s.MobileEnableSecureFilePreview = new(false)
	}

	if s.MobileAllowPdfLinkNavigation == nil {
		s.MobileAllowPdfLinkNavigation = new(false)
	}
}

func (s *NativeAppSettings) AreDownloadLinksValid() *AppError {
	for _, link := range []*string{s.AppDownloadLink, s.AndroidAppDownloadLink, s.IosAppDownloadLink} {
		if link == nil || *link == "" {
			continue
		}
		u, err := url.ParseRequestURI(*link)
		if err != nil || u.Scheme == "" || u.Hostname() == "" {
			return NewAppError("NativeAppSettings.AreDownloadLinksValid", "model.config.is_valid.native_app_settings.download_link.app_error", nil, "", http.StatusBadRequest)
		}
	}
	return nil
}

type ElasticsearchSettings struct {
	ConnectionURL                               *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	Backend                                     *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	Username                                    *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	Password                                    *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	EnableIndexing                              *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	EnableSearching                             *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	EnableCJKAnalyzers                          *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	EnableAutocomplete                          *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	Sniff                                       *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	PostIndexReplicas                           *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	PostIndexShards                             *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	ChannelIndexReplicas                        *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	ChannelIndexShards                          *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	UserIndexReplicas                           *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	UserIndexShards                             *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	AggregatePostsAfterDays                     *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"` // telemetry: none
	PostsAggregatorJobStartTime                 *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"` // telemetry: none
	IndexPrefix                                 *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	GlobalSearchPrefix                          *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	LiveIndexingBatchSize                       *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	BatchSize                                   *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	RequestTimeoutSeconds                       *int    `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	SkipTLSVerification                         *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	CA                                          *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	ClientCert                                  *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	ClientKey                                   *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable,manage_system_write"`
	Trace                                       *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	IgnoredPurgeIndexes                         *string `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"` // telemetry: none
	EnableSearchPublicChannelsWithoutMembership *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
	EnableFileIndexing                          *bool   `access:"environment_elasticsearch,write_restrictable,cloud_restrictable"`
}

func (s *ElasticsearchSettings) SetDefaults() {
	if s.ConnectionURL == nil {
		s.ConnectionURL = new(ElasticsearchSettingsDefaultConnectionURL)
	}

	if s.Backend == nil {
		s.Backend = new(ElasticsearchSettingsESBackend)
	}

	if s.Username == nil {
		s.Username = new(ElasticsearchSettingsDefaultUsername)
	}

	if s.Password == nil {
		s.Password = new(ElasticsearchSettingsDefaultPassword)
	}

	if s.CA == nil {
		s.CA = new("")
	}

	if s.ClientCert == nil {
		s.ClientCert = new("")
	}

	if s.ClientKey == nil {
		s.ClientKey = new("")
	}

	if s.EnableIndexing == nil {
		s.EnableIndexing = new(false)
	}

	if s.EnableSearching == nil {
		s.EnableSearching = new(false)
	}

	if s.EnableCJKAnalyzers == nil {
		s.EnableCJKAnalyzers = new(false)
	}

	if s.EnableAutocomplete == nil {
		s.EnableAutocomplete = new(false)
	}

	if s.Sniff == nil {
		s.Sniff = new(true)
	}

	if s.PostIndexReplicas == nil {
		s.PostIndexReplicas = new(ElasticsearchSettingsDefaultPostIndexReplicas)
	}

	if s.PostIndexShards == nil {
		s.PostIndexShards = new(ElasticsearchSettingsDefaultPostIndexShards)
	}

	if s.ChannelIndexReplicas == nil {
		s.ChannelIndexReplicas = new(ElasticsearchSettingsDefaultChannelIndexReplicas)
	}

	if s.ChannelIndexShards == nil {
		s.ChannelIndexShards = new(ElasticsearchSettingsDefaultChannelIndexShards)
	}

	if s.UserIndexReplicas == nil {
		s.UserIndexReplicas = new(ElasticsearchSettingsDefaultUserIndexReplicas)
	}

	if s.UserIndexShards == nil {
		s.UserIndexShards = new(ElasticsearchSettingsDefaultUserIndexShards)
	}

	if s.AggregatePostsAfterDays == nil {
		s.AggregatePostsAfterDays = new(ElasticsearchSettingsDefaultAggregatePostsAfterDays)
	}

	if s.PostsAggregatorJobStartTime == nil {
		s.PostsAggregatorJobStartTime = new(ElasticsearchSettingsDefaultPostsAggregatorJobStartTime)
	}

	if s.IndexPrefix == nil {
		s.IndexPrefix = new(ElasticsearchSettingsDefaultIndexPrefix)
	}

	if s.GlobalSearchPrefix == nil {
		s.GlobalSearchPrefix = new("")
	}

	if s.LiveIndexingBatchSize == nil {
		s.LiveIndexingBatchSize = new(ElasticsearchSettingsDefaultLiveIndexingBatchSize)
	}

	if s.BatchSize == nil {
		s.BatchSize = new(ElasticsearchSettingsDefaultBatchSize)
	}

	if s.RequestTimeoutSeconds == nil {
		s.RequestTimeoutSeconds = new(ElasticsearchSettingsDefaultRequestTimeoutSeconds)
	}

	if s.SkipTLSVerification == nil {
		s.SkipTLSVerification = new(false)
	}

	if s.Trace == nil {
		s.Trace = new("")
	}

	if s.IgnoredPurgeIndexes == nil {
		s.IgnoredPurgeIndexes = new("")
	}

	if s.EnableSearchPublicChannelsWithoutMembership == nil {
		s.EnableSearchPublicChannelsWithoutMembership = new(true)
	}

	if s.EnableFileIndexing == nil {
		s.EnableFileIndexing = new(true)
	}
}

type DataRetentionSettings struct {
	EnableMessageDeletion          *bool   `access:"compliance_data_retention_policy"`
	EnableFileDeletion             *bool   `access:"compliance_data_retention_policy"`
	MessageRetentionDays           *int    `access:"compliance_data_retention_policy"` // Deprecated: use `MessageRetentionHours`
	MessageRetentionHours          *int    `access:"compliance_data_retention_policy"`
	FileRetentionDays              *int    `access:"compliance_data_retention_policy"` // Deprecated: use `FileRetentionHours`
	FileRetentionHours             *int    `access:"compliance_data_retention_policy"`
	DeletionJobStartTime           *string `access:"compliance_data_retention_policy"`
	BatchSize                      *int    `access:"compliance_data_retention_policy"`
	TimeBetweenBatchesMilliseconds *int    `access:"compliance_data_retention_policy"`
	RetentionIdsBatchSize          *int    `access:"compliance_data_retention_policy"`
	PreservePinnedPosts            *bool   `access:"compliance_data_retention_policy"`
}

func (s *DataRetentionSettings) SetDefaults() {
	if s.EnableMessageDeletion == nil {
		s.EnableMessageDeletion = new(false)
	}

	if s.EnableFileDeletion == nil {
		s.EnableFileDeletion = new(false)
	}

	if s.MessageRetentionDays == nil {
		s.MessageRetentionDays = new(DataRetentionSettingsDefaultMessageRetentionDays)
	}

	if s.MessageRetentionHours == nil {
		s.MessageRetentionHours = new(DataRetentionSettingsDefaultMessageRetentionHours)
	}

	if s.FileRetentionDays == nil {
		s.FileRetentionDays = new(DataRetentionSettingsDefaultFileRetentionDays)
	}

	if s.FileRetentionHours == nil {
		s.FileRetentionHours = new(DataRetentionSettingsDefaultFileRetentionHours)
	}

	if s.DeletionJobStartTime == nil {
		s.DeletionJobStartTime = new(DataRetentionSettingsDefaultDeletionJobStartTime)
	}

	if s.BatchSize == nil {
		s.BatchSize = new(DataRetentionSettingsDefaultBatchSize)
	}

	if s.TimeBetweenBatchesMilliseconds == nil {
		s.TimeBetweenBatchesMilliseconds = new(DataRetentionSettingsDefaultTimeBetweenBatchesMilliseconds)
	}
	if s.RetentionIdsBatchSize == nil {
		s.RetentionIdsBatchSize = new(DataRetentionSettingsDefaultRetentionIdsBatchSize)
	}

	if s.PreservePinnedPosts == nil {
		s.PreservePinnedPosts = new(false)
	}
}

// GetMessageRetentionHours returns the message retention time as an int.
// MessageRetentionHours takes precedence over the deprecated MessageRetentionDays.
func (s *DataRetentionSettings) GetMessageRetentionHours() int {
	if s.MessageRetentionHours != nil && *s.MessageRetentionHours > 0 {
		return *s.MessageRetentionHours
	}
	if s.MessageRetentionDays != nil && *s.MessageRetentionDays > 0 {
		return *s.MessageRetentionDays * 24
	}
	return DataRetentionSettingsDefaultMessageRetentionDays * 24
}

// GetFileRetentionHours returns the message retention time as an int.
// FileRetentionHours takes precedence over the deprecated FileRetentionDays.
func (s *DataRetentionSettings) GetFileRetentionHours() int {
	if s.FileRetentionHours != nil && *s.FileRetentionHours > 0 {
		return *s.FileRetentionHours
	}
	if s.FileRetentionDays != nil && *s.FileRetentionDays > 0 {
		return *s.FileRetentionDays * 24
	}
	return DataRetentionSettingsDefaultFileRetentionDays * 24
}

const (
	MobileEphemeralModeDefaultDisconnectionTimeoutSeconds  = 60
	MobileEphemeralModeDefaultOfflinePersistenceTimerHours = 24
	MobileEphemeralModeDefaultAutoCacheCleanupDays         = 7

	MobileEphemeralModeMaxDisconnectionTimeoutSeconds  = 600
	MobileEphemeralModeMaxOfflinePersistenceTimerHours = 72
	MobileEphemeralModeMaxAutoCacheCleanupDays         = 60
)

type MobileEphemeralModeSettings struct {
	Enable                       *bool `access:"environment_mobile_security"`
	DisconnectionTimeoutSeconds  *int  `access:"environment_mobile_security"`
	OfflinePersistenceTimerHours *int  `access:"environment_mobile_security"`
	AutoCacheCleanupDays         *int  `access:"environment_mobile_security"`
}

func (s *MobileEphemeralModeSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = NewPointer(false)
	}
	if s.DisconnectionTimeoutSeconds == nil {
		s.DisconnectionTimeoutSeconds = NewPointer(MobileEphemeralModeDefaultDisconnectionTimeoutSeconds)
	}
	if s.OfflinePersistenceTimerHours == nil {
		s.OfflinePersistenceTimerHours = NewPointer(MobileEphemeralModeDefaultOfflinePersistenceTimerHours)
	}
	if s.AutoCacheCleanupDays == nil {
		s.AutoCacheCleanupDays = NewPointer(MobileEphemeralModeDefaultAutoCacheCleanupDays)
	}
}

func (s *MobileEphemeralModeSettings) isValid() *AppError {
	if s.Enable == nil || !*s.Enable {
		return nil
	}

	if s.DisconnectionTimeoutSeconds == nil || *s.DisconnectionTimeoutSeconds < 0 || *s.DisconnectionTimeoutSeconds > MobileEphemeralModeMaxDisconnectionTimeoutSeconds {
		return NewAppError("Config.IsValid", "model.config.is_valid.mobile_ephemeral_mode.disconnection_timeout.app_error",
			map[string]any{"Min": 0, "Max": MobileEphemeralModeMaxDisconnectionTimeoutSeconds}, "", http.StatusBadRequest)
	}

	if s.OfflinePersistenceTimerHours == nil || *s.OfflinePersistenceTimerHours < 0 || *s.OfflinePersistenceTimerHours > MobileEphemeralModeMaxOfflinePersistenceTimerHours {
		return NewAppError("Config.IsValid", "model.config.is_valid.mobile_ephemeral_mode.offline_persistence.app_error",
			map[string]any{"Min": 0, "Max": MobileEphemeralModeMaxOfflinePersistenceTimerHours}, "", http.StatusBadRequest)
	}

	if s.AutoCacheCleanupDays == nil || *s.AutoCacheCleanupDays < 0 || *s.AutoCacheCleanupDays > MobileEphemeralModeMaxAutoCacheCleanupDays {
		return NewAppError("Config.IsValid", "model.config.is_valid.mobile_ephemeral_mode.auto_cache_cleanup.app_error",
			map[string]any{"Min": 0, "Max": MobileEphemeralModeMaxAutoCacheCleanupDays}, "", http.StatusBadRequest)
	}

	return nil
}

type JobSettings struct {
	RunJobs                    *bool `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	RunScheduler               *bool `access:"write_restrictable,cloud_restrictable"` // telemetry: none
	CleanupJobsThresholdDays   *int  `access:"write_restrictable,cloud_restrictable"`
	CleanupConfigThresholdDays *int  `access:"write_restrictable,cloud_restrictable"`
}

func (s *JobSettings) SetDefaults() {
	if s.RunJobs == nil {
		s.RunJobs = new(true)
	}

	if s.RunScheduler == nil {
		s.RunScheduler = new(true)
	}

	if s.CleanupJobsThresholdDays == nil {
		s.CleanupJobsThresholdDays = new(-1)
	}

	if s.CleanupConfigThresholdDays == nil {
		s.CleanupConfigThresholdDays = new(-1)
	}
}

type SiteHealthSettings struct {
	// EnableAutomaticChecks gates only the hourly scheduler. On-demand runs keep working when it is off.
	EnableAutomaticChecks *bool `access:"reporting_site_statistics,manage_system_write,write_restrictable,cloud_restrictable"`
}

func (s *SiteHealthSettings) SetDefaults() {
	if s.EnableAutomaticChecks == nil {
		s.EnableAutomaticChecks = new(true)
	}
}

type CloudSettings struct {
	CWSURL                *string `access:"write_restrictable"`
	CWSAPIURL             *string `access:"write_restrictable"`
	Disable               *bool   `access:"write_restrictable,cloud_restrictable"`
	PreviewModalBucketURL *string `access:"write_restrictable"`
	PreviewLandingPath    *string `access:"write_restrictable"`
}

func (s *CloudSettings) SetDefaults() {
	serviceEnvironment := GetServiceEnvironment()
	if s.CWSURL == nil || serviceEnvironment == ServiceEnvironmentProduction {
		switch serviceEnvironment {
		case ServiceEnvironmentProduction:
			s.CWSURL = new(CloudSettingsDefaultCwsURL)
		case ServiceEnvironmentTest, ServiceEnvironmentDev:
			s.CWSURL = new(CloudSettingsDefaultCwsURLTest)
		}
	}

	if s.CWSAPIURL == nil {
		switch serviceEnvironment {
		case ServiceEnvironmentProduction:
			s.CWSAPIURL = new(CloudSettingsDefaultCwsAPIURL)
		case ServiceEnvironmentTest, ServiceEnvironmentDev:
			s.CWSAPIURL = new(CloudSettingsDefaultCwsAPIURLTest)
		}
	}
	if s.Disable == nil {
		s.Disable = new(false)
	}

	if s.PreviewModalBucketURL == nil {
		s.PreviewModalBucketURL = new("")
	}

	if s.PreviewLandingPath == nil {
		s.PreviewLandingPath = new("")
	}
}

type PluginState struct {
	Enable bool
}

type PluginSettings struct {
	Enable                      *bool                     `access:"plugins,write_restrictable"`
	EnableUploads               *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	AllowInsecureDownloadURL    *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	EnableHealthCheck           *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	Directory                   *string                   `access:"plugins,write_restrictable,cloud_restrictable"` // telemetry: none
	ClientDirectory             *string                   `access:"plugins,write_restrictable,cloud_restrictable"` // telemetry: none
	Plugins                     map[string]map[string]any `access:"plugins"`                                       // telemetry: none
	PluginStates                map[string]*PluginState   `access:"plugins"`                                       // telemetry: none
	EnableMarketplace           *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	EnableRemoteMarketplace     *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	AutomaticPrepackagedPlugins *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	RequirePluginSignature      *bool                     `access:"plugins,write_restrictable,cloud_restrictable"`
	MarketplaceURL              *string                   `access:"plugins,write_restrictable,cloud_restrictable"`
	SignaturePublicKeyFiles     []string                  `access:"plugins,write_restrictable,cloud_restrictable"`
	// RestrictUnauthenticatedWebappPlugins limits the webapp plugins exposed to clients without a
	// session to those whose manifest sets webapp.pre_auth.
	RestrictUnauthenticatedWebappPlugins *bool `access:"plugins,write_restrictable,cloud_restrictable"`
	// EventBusActOnBehalfPluginIds lists the plugins allowed to start event bus chains on behalf of
	// a user, whose identity the chain's action calls may then use, and to call actions as any
	// active user. EventBusActOnBehalfAllPlugins grants this to every plugin, including ones
	// installed later.
	EventBusActOnBehalfPluginIds []string `access:"plugins,write_restrictable,cloud_restrictable"` // telemetry: none
	// EventBusMaxQueueSize and EventBusMaxWorkers cap what a plugin may request for its event queue.
	EventBusMaxQueueSize *int `access:"plugins,write_restrictable,cloud_restrictable"`
	EventBusMaxWorkers   *int `access:"plugins,write_restrictable,cloud_restrictable"`
	// EventBusRootRate and EventBusRootBurst limit how many new chains per second each plugin may
	// start, by emitting or calling an action without a cause.
	EventBusRootRate  *int `access:"plugins,write_restrictable,cloud_restrictable"`
	EventBusRootBurst *int `access:"plugins,write_restrictable,cloud_restrictable"`
}

func (s *PluginSettings) SetDefaults(ls LogSettings, ms MetricsSettings) {
	if s.Enable == nil {
		s.Enable = new(true)
	}

	if s.EnableUploads == nil {
		s.EnableUploads = new(false)
	}

	if s.AllowInsecureDownloadURL == nil {
		s.AllowInsecureDownloadURL = new(false)
	}

	if s.EnableHealthCheck == nil {
		s.EnableHealthCheck = new(true)
	}

	if s.Directory == nil || *s.Directory == "" {
		s.Directory = new(PluginSettingsDefaultDirectory)
	}

	if s.ClientDirectory == nil || *s.ClientDirectory == "" {
		s.ClientDirectory = new(PluginSettingsDefaultClientDirectory)
	}

	if s.Plugins == nil {
		s.Plugins = make(map[string]map[string]any)
	}

	if s.PluginStates == nil {
		s.PluginStates = make(map[string]*PluginState)
	}

	maps.DeleteFunc(s.PluginStates, func(_ string, state *PluginState) bool {
		return state == nil
	})

	if s.PluginStates[PluginIdNPS] == nil {
		// Enable the NPS plugin by default if diagnostics are enabled
		s.PluginStates[PluginIdNPS] = &PluginState{Enable: ls.EnableDiagnostics == nil || *ls.EnableDiagnostics}
	}

	if s.PluginStates[PluginIdCalls] == nil {
		// Enable the calls plugin by default
		s.PluginStates[PluginIdCalls] = &PluginState{Enable: true}
	}

	if s.PluginStates[PluginIdPlaybooks] == nil {
		// Enable the playbooks plugin by default
		s.PluginStates[PluginIdPlaybooks] = &PluginState{Enable: true}
	}

	if s.PluginStates[PluginIdAI] == nil {
		// Enable the AI plugin by default
		s.PluginStates[PluginIdAI] = &PluginState{Enable: true}
	}

	if s.PluginStates[PluginIdMetrics] == nil && ms.Enable != nil && *ms.Enable {
		// Left unset otherwise, so the plugin gets enabled once performance monitoring is turned on
		s.PluginStates[PluginIdMetrics] = &PluginState{Enable: true}
	}

	if s.EnableMarketplace == nil {
		s.EnableMarketplace = new(PluginSettingsDefaultEnableMarketplace)
	}

	if s.EnableRemoteMarketplace == nil {
		s.EnableRemoteMarketplace = new(true)
	}

	if s.AutomaticPrepackagedPlugins == nil {
		s.AutomaticPrepackagedPlugins = new(true)
	}

	if s.MarketplaceURL == nil || *s.MarketplaceURL == "" || *s.MarketplaceURL == PluginSettingsOldMarketplaceURL {
		s.MarketplaceURL = new(PluginSettingsDefaultMarketplaceURL)
	}

	if s.RequirePluginSignature == nil {
		s.RequirePluginSignature = new(false)
	}

	if s.SignaturePublicKeyFiles == nil {
		s.SignaturePublicKeyFiles = []string{}
	}

	// Existing installations are reset to false by an app migration on upgrade.
	if s.RestrictUnauthenticatedWebappPlugins == nil {
		s.RestrictUnauthenticatedWebappPlugins = new(true)
	}

	if s.EventBusActOnBehalfPluginIds == nil {
		s.EventBusActOnBehalfPluginIds = []string{}
	}

	if s.EventBusMaxQueueSize == nil {
		s.EventBusMaxQueueSize = new(PluginSettingsDefaultEventBusMaxQueueSize)
	}

	if s.EventBusMaxWorkers == nil {
		s.EventBusMaxWorkers = new(PluginSettingsDefaultEventBusMaxWorkers)
	}

	if s.EventBusRootRate == nil {
		s.EventBusRootRate = new(PluginSettingsDefaultEventBusRootRate)
	}

	if s.EventBusRootBurst == nil {
		s.EventBusRootBurst = new(PluginSettingsDefaultEventBusRootBurst)
	}
}

func (s *PluginSettings) isValid() *AppError {
	if *s.EventBusMaxQueueSize < 1 || *s.EventBusMaxQueueSize > SubscriptionQueueSizeMax {
		return NewAppError("Config.IsValid", "model.config.is_valid.plugin_event_bus_max_queue_size.app_error", map[string]any{"Max": SubscriptionQueueSizeMax}, "", http.StatusBadRequest)
	}

	if *s.EventBusMaxWorkers < 1 || *s.EventBusMaxWorkers > SubscriptionWorkersMax {
		return NewAppError("Config.IsValid", "model.config.is_valid.plugin_event_bus_max_workers.app_error", map[string]any{"Max": SubscriptionWorkersMax}, "", http.StatusBadRequest)
	}

	if *s.EventBusRootRate < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.plugin_event_bus_root_rate.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.EventBusRootBurst < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.plugin_event_bus_root_burst.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

// Sanitize cleans up the plugin settings by removing any sensitive information.
// It does so by checking if the setting is marked as secret in the plugin manifest.
// If it is, the setting is replaced with a fake value.
// If a plugin is no longer installed, no stored settings for that plugin are returned.
// If the list of manifests in nil, i.e. plugins are disabled, all settings are sanitized.
func (s *PluginSettings) Sanitize(pluginManifests []*Manifest) {
	manifestMap := make(map[string]*Manifest, len(pluginManifests))

	for _, manifest := range pluginManifests {
		manifestMap[manifest.Id] = manifest
	}

	for id, settings := range s.Plugins {
		manifest := manifestMap[id]

		for key := range settings {
			if manifest == nil {
				// Don't return plugin settings for plugins that are not installed
				delete(s.Plugins, id)
				break
			}
			if manifest.SettingsSchema == nil {
				// If the plugin doesn't define any settings, none of them can be secrets.
				break
			}

			for _, definedSetting := range manifest.SettingsSchema.Settings {
				if definedSetting.Secret && strings.EqualFold(definedSetting.Key, key) {
					settings[key] = FakeSetting
					break
				}
			}

			for _, section := range manifest.SettingsSchema.Sections {
				for _, definedSetting := range section.Settings {
					if definedSetting.Secret && strings.EqualFold(definedSetting.Key, key) {
						settings[key] = FakeSetting
						break
					}
				}
			}
		}
	}
}

type ConnectedWorkspacesSettings struct {
	EnableSharedChannels            *bool
	EnableRemoteClusterService      *bool
	DisableSharedChannelsStatusSync *bool
	SyncUsersOnConnectionOpen       *bool
	GlobalUserSyncBatchSize         *int
	MaxPostsPerSync                 *int
	MemberSyncBatchSize             *int // Maximum number of members to process in a single batch during shared channel synchronization
}

func (c *ConnectedWorkspacesSettings) SetDefaults(isUpdate bool, e ExperimentalSettings) {
	if c.EnableSharedChannels == nil {
		if isUpdate && e.EnableSharedChannels != nil {
			c.EnableSharedChannels = e.EnableSharedChannels
		} else {
			c.EnableSharedChannels = new(false)
		}
	}

	if c.EnableRemoteClusterService == nil {
		if isUpdate && e.EnableRemoteClusterService != nil {
			c.EnableRemoteClusterService = e.EnableRemoteClusterService
		} else {
			c.EnableRemoteClusterService = new(false)
		}
	}

	if c.DisableSharedChannelsStatusSync == nil {
		c.DisableSharedChannelsStatusSync = new(false)
	}

	if c.SyncUsersOnConnectionOpen == nil {
		c.SyncUsersOnConnectionOpen = new(false)
	}

	if c.GlobalUserSyncBatchSize == nil {
		c.GlobalUserSyncBatchSize = new(25) // Default to MaxUsersPerSync
	}

	if c.MaxPostsPerSync == nil {
		c.MaxPostsPerSync = new(ConnectedWorkspacesSettingsDefaultMaxPostsPerSync)
	}

	if c.MemberSyncBatchSize == nil {
		c.MemberSyncBatchSize = new(ConnectedWorkspacesSettingsDefaultMemberSyncBatchSize)
	}
}

func (c *ConnectedWorkspacesSettings) isValid() *AppError {
	if *c.GlobalUserSyncBatchSize <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.connected_workspaces.batch_size.app_error", map[string]any{"Setting": "ConnectedWorkspacesSettings.GlobalUserSyncBatchSize"}, "", http.StatusBadRequest)
	}

	if *c.MaxPostsPerSync <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.connected_workspaces.batch_size.app_error", map[string]any{"Setting": "ConnectedWorkspacesSettings.MaxPostsPerSync"}, "", http.StatusBadRequest)
	}

	if *c.MemberSyncBatchSize <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.connected_workspaces.batch_size.app_error", map[string]any{"Setting": "ConnectedWorkspacesSettings.MemberSyncBatchSize"}, "", http.StatusBadRequest)
	}

	return nil
}

type GlobalRelayMessageExportSettings struct {
	CustomerType         *string `access:"compliance_compliance_export"` // must be either A9, A10 or CUSTOM, dictates SMTP server url
	SMTPUsername         *string `access:"compliance_compliance_export"`
	SMTPPassword         *string `access:"compliance_compliance_export"`
	EmailAddress         *string `access:"compliance_compliance_export"` // the address to send messages to
	SMTPServerTimeout    *int    `access:"compliance_compliance_export"`
	CustomSMTPServerName *string `access:"compliance_compliance_export"`
	CustomSMTPPort       *string `access:"compliance_compliance_export"`
	CustomHeaderName     *string `access:"compliance_compliance_export"` // optional custom header name added to each exported EML
	CustomHeaderValue    *string `access:"compliance_compliance_export"` // value sent with the custom header
	SenderAddress        *string `access:"compliance_compliance_export"` // optional fixed From / SMTP envelope sender; empty keeps participant-derived From
}

func (s *GlobalRelayMessageExportSettings) SetDefaults() {
	if s.CustomerType == nil {
		s.CustomerType = new(GlobalrelayCustomerTypeA9)
	}
	if s.SMTPUsername == nil {
		s.SMTPUsername = new("")
	}
	if s.SMTPPassword == nil {
		s.SMTPPassword = new("")
	}
	if s.EmailAddress == nil {
		s.EmailAddress = new("")
	}
	if s.SMTPServerTimeout == nil || *s.SMTPServerTimeout == 0 {
		s.SMTPServerTimeout = new(1800)
	}
	if s.CustomSMTPServerName == nil {
		s.CustomSMTPServerName = new("")
	}
	if s.CustomSMTPPort == nil {
		s.CustomSMTPPort = new("25")
	}
	if s.CustomHeaderName == nil {
		s.CustomHeaderName = new("")
	}
	if s.CustomHeaderValue == nil {
		s.CustomHeaderValue = new("")
	}
	if s.SenderAddress == nil {
		s.SenderAddress = new("")
	}
}

// The custom header name is written verbatim into the exported EML, so it must be a
// valid header field name; the value must be free of control characters that could
// inject additional headers.
func (s *GlobalRelayMessageExportSettings) isValidCustomHeader() *AppError {
	name := SafeDereference(s.CustomHeaderName)
	value := strings.TrimSpace(SafeDereference(s.CustomHeaderValue))

	// No custom header configured.
	if name == "" && value == "" {
		return nil
	}
	if name == "" || value == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.custom_header_incomplete.app_error", nil, "", http.StatusBadRequest)
	}
	if !httpguts.ValidHeaderFieldName(name) {
		return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.custom_header_name.app_error", nil, "", http.StatusBadRequest)
	}
	if IsGlobalRelayReservedHeader(name) {
		return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error", nil, "", http.StatusBadRequest)
	}
	if !httpguts.ValidHeaderFieldValue(value) {
		return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.custom_header_value.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

type MessageExportSettings struct {
	EnableExport            *bool   `access:"compliance_compliance_export"`
	ExportFormat            *string `access:"compliance_compliance_export"`
	DailyRunTime            *string `access:"compliance_compliance_export"`
	ExportFromTimestamp     *int64  `access:"compliance_compliance_export"`
	BatchSize               *int    `access:"compliance_compliance_export"`
	DownloadExportResults   *bool   `access:"compliance_compliance_export"`
	ChannelBatchSize        *int    `access:"compliance_compliance_export"`
	ChannelHistoryBatchSize *int    `access:"compliance_compliance_export"`

	// formatter-specific settings - these are only expected to be non-nil if ExportFormat is set to the associated format
	GlobalRelaySettings *GlobalRelayMessageExportSettings `access:"compliance_compliance_export"`
}

func (s *MessageExportSettings) SetDefaults() {
	if s.EnableExport == nil {
		s.EnableExport = new(false)
	}

	if s.DownloadExportResults == nil {
		s.DownloadExportResults = new(false)
	}

	if s.ExportFormat == nil {
		s.ExportFormat = new(ComplianceExportTypeActiance)
	}

	if s.DailyRunTime == nil {
		s.DailyRunTime = new("01:00")
	}

	if s.ExportFromTimestamp == nil {
		s.ExportFromTimestamp = new(int64(0))
	}

	if s.BatchSize == nil {
		s.BatchSize = new(10000)
	}

	if s.ChannelBatchSize == nil || *s.ChannelBatchSize == 0 {
		s.ChannelBatchSize = new(ComplianceExportChannelBatchSizeDefault)
	}

	if s.ChannelHistoryBatchSize == nil || *s.ChannelHistoryBatchSize == 0 {
		s.ChannelHistoryBatchSize = new(ComplianceExportChannelHistoryBatchSizeDefault)
	}

	if s.GlobalRelaySettings == nil {
		s.GlobalRelaySettings = &GlobalRelayMessageExportSettings{}
	}
	s.GlobalRelaySettings.SetDefaults()
}

type DisplaySettings struct {
	CustomURLSchemes []string `access:"site_posts"`
	MaxMarkdownNodes *int     `access:"site_posts"`
}

func (s *DisplaySettings) SetDefaults() {
	if s.CustomURLSchemes == nil {
		customURLSchemes := []string{}
		s.CustomURLSchemes = customURLSchemes
	}

	if s.MaxMarkdownNodes == nil {
		s.MaxMarkdownNodes = new(0)
	}
}

type GuestAccountsSettings struct {
	Enable                           *bool   `access:"authentication_guest_access"`
	HideTags                         *bool   `access:"authentication_guest_access"`
	EnforceMultifactorAuthentication *bool   `access:"authentication_guest_access"`
	RestrictCreationToDomains        *string `access:"authentication_guest_access"`
	EnableGuestMagicLink             *bool   `access:"authentication_guest_access"`
}

func (s *GuestAccountsSettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.HideTags == nil {
		s.HideTags = new(false)
	}

	if s.EnforceMultifactorAuthentication == nil {
		s.EnforceMultifactorAuthentication = new(false)
	}

	if s.RestrictCreationToDomains == nil {
		s.RestrictCreationToDomains = new("")
	}

	if s.EnableGuestMagicLink == nil {
		s.EnableGuestMagicLink = new(false)
	}
}

func (s *GuestAccountsSettings) IsValid() *AppError {
	if s.EnableGuestMagicLink != nil && *s.EnableGuestMagicLink {
		if s.EnforceMultifactorAuthentication != nil && *s.EnforceMultifactorAuthentication {
			return NewAppError("GuestAccountsSettings.IsValid", "model.config.is_valid.guest_accounts.cannot_enforce_multifactor_authentication_when_guest_magic_link_is_enabled.app_error", nil, "", http.StatusBadRequest)
		}
	}

	return nil
}

type ImageProxySettings struct {
	Enable         *bool   `access:"environment_image_proxy"`
	ImageProxyType *string `access:"environment_image_proxy"`
}

func (s *ImageProxySettings) SetDefaults() {
	if s.Enable == nil {
		s.Enable = new(false)
	}

	if s.ImageProxyType == nil {
		s.ImageProxyType = new(ImageProxyTypeLocal)
	}
}

// ImportSettings defines configuration settings for file imports.
type ImportSettings struct {
	// The directory where to store the imported files.
	Directory *string `access:"cloud_restrictable"`
	// The number of days to retain the imported files before deleting them.
	RetentionDays *int
}

func (s *ImportSettings) isValid() *AppError {
	if *s.Directory == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.import.directory.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.RetentionDays <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.import.retention_days_too_low.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

// SetDefaults applies the default settings to the struct.
func (s *ImportSettings) SetDefaults() {
	if s.Directory == nil || *s.Directory == "" {
		s.Directory = new(ImportSettingsDefaultDirectory)
	}

	if s.RetentionDays == nil {
		s.RetentionDays = new(ImportSettingsDefaultRetentionDays)
	}
}

// ExportSettings defines configuration settings for file exports.
type ExportSettings struct {
	// The directory where to store the exported files.
	Directory *string `access:"cloud_restrictable"` // telemetry: none
	// The number of days to retain the exported files before deleting them.
	RetentionDays *int
}

func (s *ExportSettings) isValid() *AppError {
	if *s.Directory == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.export.directory.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.RetentionDays <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.export.retention_days_too_low.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

// SetDefaults applies the default settings to the struct.
func (s *ExportSettings) SetDefaults() {
	if s.Directory == nil || *s.Directory == "" {
		s.Directory = new(ExportSettingsDefaultDirectory)
	}

	if s.RetentionDays == nil {
		s.RetentionDays = new(ExportSettingsDefaultRetentionDays)
	}
}

type AccessControlSettings struct {
	EnableAttributeBasedAccessControl *bool
	EnableUserManagedAttributes       *bool `access:"write_restrictable"`
	EnableChannelPolicyIndicators     *bool `access:"write_restrictable"`
	TrustProxyDeviceIdentityHeader    *bool `access:"write_restrictable,cloud_restrictable"`
	EnforceDeviceIDConsistency        *bool `access:"write_restrictable,cloud_restrictable"`
	EnableAccessControlAuditLogging   *bool `access:"write_restrictable,cloud_restrictable"`
	// Shared interval for both the channel and team membership sync schedulers;
	// applied at scheduler construction (needs a restart to take effect).
	SyncJobIntervalSeconds          *int `access:"write_restrictable,cloud_restrictable"`
	AttributeRefreshIntervalSeconds *int `access:"write_restrictable,cloud_restrictable"`
}

func (s *AccessControlSettings) SetDefaults() {
	if s.EnableAttributeBasedAccessControl == nil {
		s.EnableAttributeBasedAccessControl = new(false)
	}

	if s.EnableUserManagedAttributes == nil {
		s.EnableUserManagedAttributes = new(false)
	}

	// Channel policy indicators are shown by default to preserve existing
	// behavior; admins may disable them to avoid leaking policy details.
	if s.EnableChannelPolicyIndicators == nil {
		s.EnableChannelPolicyIndicators = new(true)
	}

	if s.TrustProxyDeviceIdentityHeader == nil {
		s.TrustProxyDeviceIdentityHeader = new(false)
	}

	if s.EnforceDeviceIDConsistency == nil {
		s.EnforceDeviceIDConsistency = new(false)
	}

	if s.EnableAccessControlAuditLogging == nil {
		s.EnableAccessControlAuditLogging = new(false)
	}

	if s.SyncJobIntervalSeconds == nil {
		s.SyncJobIntervalSeconds = new(3600)
	}

	if s.AttributeRefreshIntervalSeconds == nil {
		s.AttributeRefreshIntervalSeconds = new(30)
	}
}

func (s *AccessControlSettings) isValid() *AppError {
	// The sync schedulers run at most once per minute; a sub-minute interval
	// would hammer the store to no effect, so reject it outright.
	if *s.SyncJobIntervalSeconds < 60 {
		return NewAppError("Config.IsValid", "model.config.is_valid.access_control_sync_interval.app_error", nil, "", http.StatusBadRequest)
	}
	// Refresh interval is designed to avoid spamming a refresh of the attribute materialized views in the database.
	// Minimum is set to 0, so an operator can effectively disable this protection if desired.
	if *s.AttributeRefreshIntervalSeconds < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.access_control_attribute_refresh_interval.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

type ConfigFunc func() *Config

const (
	ConfigAccessTagType              = "access"
	ConfigAccessTagWriteRestrictable = "write_restrictable"
	ConfigAccessTagCloudRestrictable = "cloud_restrictable"
	ConfigAccessTagManageSystemWrite = "manage_system_write"
)

// Allows read access if any PermissionSysconsoleRead* is allowed
const ConfigAccessTagAnySysConsoleRead = "*_read"

// Config fields support the 'access' tag with the following values corresponding to the suffix of the associated
// PermissionSysconsole* permission Id: 'about', 'reporting', 'user_management_users',
// 'user_management_groups', 'user_management_teams', 'user_management_channels',
// 'user_management_permissions', 'environment_web_server', 'environment_database', 'environment_elasticsearch',
// 'environment_file_storage', 'environment_image_proxy', 'environment_smtp', 'environment_push_notification_server',
// 'environment_high_availability', 'environment_rate_limiting', 'environment_logging', 'environment_session_lengths',
// 'environment_performance_monitoring', 'environment_developer', 'site', 'authentication', 'plugins',
// 'integrations', 'compliance', 'plugins', and 'experimental'. They grant read and/or write access to the config field
// to roles without PermissionManageSystem.
//
// The 'access' tag '*_read' checks for any Sysconsole read permission and grants access if any read permission is allowed.
//
// By default config values can be written with PermissionManageSystem, but if ExperimentalSettings.RestrictSystemAdmin is true
// and the access tag contains the value 'write_restrictable', then even PermissionManageSystem, does not grant write access
// unless the request is made using local mode.
//
// Config values with the access tag 'manage_system_write' can only be written with PermissionManageSystem or using
// local mode, regardless of any PermissionSysconsoleWrite* granted by the other access tag values. Read access is unaffected.
//
// PermissionManageSystem always grants read access.
//
// Config values with the access tag 'cloud_restrictable' mean that are marked to be filtered when it's used in a cloud licensed
// environment with ExperimentalSettings.RestrictedSystemAdmin set to true.
//
// Example:
//
//	type HairSettings struct {
//	    // Colour is writeable with either PermissionSysconsoleWriteReporting or PermissionSysconsoleWriteUserManagementGroups.
//	    // It is readable by PermissionSysconsoleReadReporting and PermissionSysconsoleReadUserManagementGroups permissions.
//	    // PermissionManageSystem grants read and write access.
//	    Colour string `access:"reporting,user_management_groups"`
//
//	    // Length is only readable and writable via PermissionManageSystem.
//	    Length string
//
//	    // Product is only writeable by PermissionManageSystem if ExperimentalSettings.RestrictSystemAdmin is false.
//	    // PermissionManageSystem can always read the value.
//	    Product bool `access:write_restrictable`
//	}
type Config struct {
	ServiceSettings             ServiceSettings
	TeamSettings                TeamSettings
	ClientRequirements          ClientRequirements
	SqlSettings                 SqlSettings
	LogSettings                 LogSettings
	ExperimentalAuditSettings   ExperimentalAuditSettings
	PasswordSettings            PasswordSettings
	FileSettings                FileSettings
	EmailSettings               EmailSettings
	RateLimitSettings           RateLimitSettings
	PrivacySettings             PrivacySettings
	SupportSettings             SupportSettings
	AnnouncementSettings        AnnouncementSettings
	ThemeSettings               ThemeSettings
	GitLabSettings              SSOSettings
	GoogleSettings              SSOSettings
	Office365Settings           Office365Settings
	OpenIdSettings              SSOSettings
	LdapSettings                LdapSettings
	ComplianceSettings          ComplianceSettings
	LocalizationSettings        LocalizationSettings
	SamlSettings                SamlSettings
	NativeAppSettings           NativeAppSettings
	IntuneSettings              IntuneSettings
	CacheSettings               CacheSettings
	ClusterSettings             ClusterSettings
	MetricsSettings             MetricsSettings
	TracingSettings             TracingSettings
	ExperimentalSettings        ExperimentalSettings
	AnalyticsSettings           AnalyticsSettings
	ElasticsearchSettings       ElasticsearchSettings
	DataRetentionSettings       DataRetentionSettings
	MobileEphemeralModeSettings MobileEphemeralModeSettings
	MessageExportSettings       MessageExportSettings
	JobSettings                 JobSettings
	SiteHealthSettings          SiteHealthSettings
	PluginSettings              PluginSettings
	DisplaySettings             DisplaySettings
	GuestAccountsSettings       GuestAccountsSettings
	ImageProxySettings          ImageProxySettings
	CloudSettings               CloudSettings  // telemetry: none
	FeatureFlags                *FeatureFlags  `access:"*_read" json:",omitempty"`
	ImportSettings              ImportSettings // telemetry: none
	ExportSettings              ExportSettings
	ConnectedWorkspacesSettings ConnectedWorkspacesSettings
	AccessControlSettings       AccessControlSettings
	ContentFlaggingSettings     ContentFlaggingSettings
	DeliveryTrackingSettings    DeliveryTrackingSettings
	AutoTranslationSettings     AutoTranslationSettings
	AIRecapSettings             AIRecapSettings
}

func (o *Config) Auditable() map[string]any {
	return map[string]any{
		// TODO
	}
}

func (o *Config) Clone() *Config {
	buf, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	var ret Config
	err = json.Unmarshal(buf, &ret)
	if err != nil {
		panic(err)
	}
	return &ret
}

func (o *Config) ToJSONFiltered(tagType, tagValue string) ([]byte, error) {
	filteredConfigMap := configToMapFilteredByTag(*o, tagType, tagValue)
	for key, value := range filteredConfigMap {
		v, ok := value.(map[string]any)
		if ok && len(v) == 0 {
			delete(filteredConfigMap, key)
		}
	}
	return json.Marshal(filteredConfigMap)
}

func (o *Config) GetSSOService(service string) *SSOSettings {
	switch service {
	case ServiceGitlab:
		return &o.GitLabSettings
	case ServiceGoogle:
		return &o.GoogleSettings
	case ServiceOffice365:
		return o.Office365Settings.SSOSettings()
	case ServiceOpenid:
		return &o.OpenIdSettings
	}

	return nil
}

func ConfigFromJSON(data io.Reader) *Config {
	var o *Config
	json.NewDecoder(data).Decode(&o)
	return o
}

// isUpdate detects a pre-existing config based on whether SiteURL has been changed
func (o *Config) isUpdate() bool {
	return o.ServiceSettings.SiteURL != nil
}

func (o *Config) SetDefaults() {
	isUpdate := o.isUpdate()

	o.LdapSettings.SetDefaults()
	o.SamlSettings.SetDefaults()

	if o.TeamSettings.TeammateNameDisplay == nil {
		o.TeamSettings.TeammateNameDisplay = new(ShowUsername)

		if *o.SamlSettings.Enable || *o.LdapSettings.Enable {
			*o.TeamSettings.TeammateNameDisplay = ShowFullName
		}
	}

	o.SqlSettings.SetDefaults(isUpdate)
	o.FileSettings.SetDefaults(isUpdate)
	o.EmailSettings.SetDefaults(isUpdate)
	o.PrivacySettings.setDefaults()
	o.Office365Settings.setDefaults()
	o.GitLabSettings.setDefaults("", "", "", "", "")
	o.GoogleSettings.setDefaults(GoogleSettingsDefaultScope, GoogleSettingsDefaultAuthEndpoint, GoogleSettingsDefaultTokenEndpoint, GoogleSettingsDefaultUserAPIEndpoint, "")
	o.OpenIdSettings.setDefaults(OpenidSettingsDefaultScope, "", "", "", "#145DBF")
	o.ServiceSettings.SetDefaults(isUpdate)
	o.PasswordSettings.SetDefaults()
	o.TeamSettings.SetDefaults()
	o.MetricsSettings.SetDefaults()
	o.TracingSettings.SetDefaults()
	o.ExperimentalSettings.SetDefaults()
	o.SupportSettings.SetDefaults()
	o.AnnouncementSettings.SetDefaults()
	o.ThemeSettings.SetDefaults()
	o.CacheSettings.SetDefaults()
	o.ClusterSettings.SetDefaults()
	o.LogSettings.SetDefaults()
	o.PluginSettings.SetDefaults(o.LogSettings, o.MetricsSettings)
	o.AnalyticsSettings.SetDefaults()
	o.ComplianceSettings.SetDefaults()
	o.LocalizationSettings.SetDefaults()
	o.AutoTranslationSettings.SetDefaults()
	o.ElasticsearchSettings.SetDefaults()
	o.NativeAppSettings.SetDefaults()
	o.IntuneSettings.SetDefaults()
	o.DataRetentionSettings.SetDefaults()
	o.MobileEphemeralModeSettings.SetDefaults()
	o.RateLimitSettings.SetDefaults()
	o.ExperimentalAuditSettings.SetDefaults()
	o.JobSettings.SetDefaults()
	o.SiteHealthSettings.SetDefaults()
	o.MessageExportSettings.SetDefaults()
	o.DisplaySettings.SetDefaults()
	o.GuestAccountsSettings.SetDefaults()
	o.ImageProxySettings.SetDefaults()
	o.CloudSettings.SetDefaults()
	if o.FeatureFlags == nil {
		o.FeatureFlags = &FeatureFlags{}
		o.FeatureFlags.SetDefaults()
	}
	o.ImportSettings.SetDefaults()
	o.ExportSettings.SetDefaults()
	o.ConnectedWorkspacesSettings.SetDefaults(isUpdate, o.ExperimentalSettings)
	o.AccessControlSettings.SetDefaults()
	o.ContentFlaggingSettings.SetDefaults()
	o.DeliveryTrackingSettings.SetDefaults()
	o.AIRecapSettings.SetDefaults()
}

func (o *Config) IsValid() *AppError {
	if *o.ServiceSettings.SiteURL == "" && *o.EmailSettings.EnableEmailBatching {
		return NewAppError("Config.IsValid", "model.config.is_valid.site_url_email_batching.app_error", nil, "", http.StatusBadRequest)
	}

	if *o.ClusterSettings.Enable && *o.EmailSettings.EnableEmailBatching {
		return NewAppError("Config.IsValid", "model.config.is_valid.cluster_email_batching.app_error", nil, "", http.StatusBadRequest)
	}

	if *o.MetricsSettings.Enable && listenAddressesCollide(*o.ServiceSettings.ProbeListenAddress, *o.MetricsSettings.ListenAddress) {
		return NewAppError("Config.IsValid", "model.config.is_valid.listen_address.app_error", nil, "", http.StatusBadRequest)
	}

	if appErr := o.MetricsSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.TracingSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.PluginSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ClusterSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.CacheSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.TeamSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ExperimentalSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.SupportSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.AnnouncementSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ThemeSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.SqlSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.FileSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.EmailSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.LdapSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.SamlSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.OpenIdSettings.isValid(); appErr != nil {
		return appErr
	}

	// Validate IntuneSettings
	if appErr := o.IntuneSettings.IsValid(); appErr != nil {
		return appErr
	}

	if appErr := o.NativeAppSettings.AreDownloadLinksValid(); appErr != nil {
		return appErr
	}

	// Cross-reference validation: IntuneSettings requires either Office365 or SAML to be enabled
	if o.IntuneSettings.Enable != nil && *o.IntuneSettings.Enable {
		if o.IntuneSettings.AuthService != nil && *o.IntuneSettings.AuthService != "" {
			switch *o.IntuneSettings.AuthService {
			case ServiceOffice365:
				if o.Office365Settings.Enable == nil || !*o.Office365Settings.Enable {
					return NewAppError("Config.IsValid", "model.config.is_valid.intune_requires_office365.app_error", nil, "", http.StatusBadRequest)
				}
			case UserAuthServiceSaml:
				if o.SamlSettings.Enable == nil || !*o.SamlSettings.Enable {
					return NewAppError("Config.IsValid", "model.config.is_valid.intune_requires_saml.app_error", nil, "", http.StatusBadRequest)
				}
			}
		}
	}

	minPasswordLength := PasswordMinimumLength
	if FIPSEnabled {
		minPasswordLength = PasswordFIPSMinimumLength
	}
	if *o.PasswordSettings.MinimumLength < minPasswordLength || *o.PasswordSettings.MinimumLength > PasswordMaximumLength {
		return NewAppError("Config.IsValid", "model.config.is_valid.password_length.app_error", map[string]any{"MinLength": minPasswordLength, "MaxLength": PasswordMaximumLength}, "", http.StatusBadRequest)
	}

	if appErr := o.RateLimitSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ServiceSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ElasticsearchSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.DataRetentionSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.LogSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ExperimentalAuditSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.LocalizationSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.AutoTranslationSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.MessageExportSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.DisplaySettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ImageProxySettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ImportSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ExportSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ConnectedWorkspacesSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.ContentFlaggingSettings.IsValid(); appErr != nil {
		return appErr
	}

	if appErr := o.DeliveryTrackingSettings.IsValid(); appErr != nil {
		return appErr
	}

	if appErr := o.AIRecapSettings.IsValid(); appErr != nil {
		return appErr
	}

	if appErr := o.MobileEphemeralModeSettings.isValid(); appErr != nil {
		return appErr
	}

	if appErr := o.GuestAccountsSettings.IsValid(); appErr != nil {
		return appErr
	}

	if appErr := o.AccessControlSettings.isValid(); appErr != nil {
		return appErr
	}

	if o.FeatureFlags != nil {
		if appErr := o.FeatureFlags.isValid(); appErr != nil {
			return appErr
		}
	}

	return nil
}

func (s *TeamSettings) isValid() *AppError {
	if *s.MaxUsersPerTeam < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_users.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaxChannelsPerTeam < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_channels.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.UserStatusAwayTimeout <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.user_status_away_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaxNotificationsPerChannel <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_notify_per_channel.app_error", nil, "", http.StatusBadRequest)
	}

	if !(*s.RestrictDirectMessage == DirectMessageAny || *s.RestrictDirectMessage == DirectMessageTeam) {
		return NewAppError("Config.IsValid", "model.config.is_valid.restrict_direct_message.app_error", nil, "", http.StatusBadRequest)
	}

	if !(*s.TeammateNameDisplay == ShowFullName || *s.TeammateNameDisplay == ShowNicknameFullName || *s.TeammateNameDisplay == ShowUsername) {
		return NewAppError("Config.IsValid", "model.config.is_valid.teammate_name_display.app_error", nil, "", http.StatusBadRequest)
	}

	if len(*s.SiteName) > SitenameMaxLength {
		return NewAppError("Config.IsValid", "model.config.is_valid.sitename_length.app_error", map[string]any{"MaxLength": SitenameMaxLength}, "", http.StatusBadRequest)
	}

	if !(*s.LockProfileFieldsForEmailUsers == TeamSettingsLockProfileFieldsNone || *s.LockProfileFieldsForEmailUsers == TeamSettingsLockProfileFieldsNameAndUsername || *s.LockProfileFieldsForEmailUsers == TeamSettingsLockProfileFieldsAll) {
		return NewAppError("Config.IsValid", "model.config.is_valid.lock_profile_fields.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

func (s *ExperimentalSettings) isValid() *AppError {
	if *s.LinkMetadataTimeoutMilliseconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.link_metadata_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

func (s *SqlSettings) isValid() *AppError {
	if *s.DriverName != DatabaseDriverPostgres {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_driver.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaxIdleConns <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_idle.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.ConnMaxLifetimeMilliseconds < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_conn_max_lifetime_milliseconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.ConnMaxIdleTimeMilliseconds < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_conn_max_idle_time_milliseconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.QueryTimeout <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_query_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.AnalyticsQueryTimeout <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_analytics_query_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MigrationsStatementTimeoutSeconds < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_migrations_statement_timeout_seconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.ReplicaMonitorIntervalSeconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_replica_monitor_interval_seconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.DataSource == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_data_src.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaxOpenConns <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.sql_max_conn.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

// See https://learn.microsoft.com/en-us/azure/storage/common/storage-account-overview#storage-account-name
var azureStorageAccountNameRegex = regexp.MustCompile(`^[a-z0-9]{3,24}$`)

// IsValidAzureStorageAccountName reports whether name matches Azure's storage
// account name format: 3 to 24 lowercase letters and digits.
func IsValidAzureStorageAccountName(name string) bool {
	return azureStorageAccountNameRegex.MatchString(name)
}

func (s *FileSettings) isValid() *AppError {
	if *s.MaxFileSize <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_file_size.app_error", nil, "", http.StatusBadRequest)
	}

	if appErr := validatePositiveNumber(*s.MaxImageResolution, "FileSettings.MaxImageResolution"); appErr != nil {
		return appErr
	}

	if *s.ExtractContentTimeout < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.extract_content_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.AmazonS3UploadPartSizeBytes < FileSettingsDefaultS3UploadPartSizeBytes {
		return NewAppError("Config.IsValid", "model.config.is_valid.s3_upload_part_size.app_error", map[string]any{"Setting": "FileSettings.AmazonS3UploadPartSizeBytes", "Min": FileSettingsDefaultS3UploadPartSizeBytes}, "", http.StatusBadRequest)
	}

	if *s.ExportAmazonS3UploadPartSizeBytes < FileSettingsDefaultS3UploadPartSizeBytes {
		return NewAppError("Config.IsValid", "model.config.is_valid.s3_upload_part_size.app_error", map[string]any{"Setting": "FileSettings.ExportAmazonS3UploadPartSizeBytes", "Min": FileSettingsDefaultS3UploadPartSizeBytes}, "", http.StatusBadRequest)
	}

	if !(*s.DriverName == ImageDriverLocal || *s.DriverName == ImageDriverS3 || *s.DriverName == ImageDriverAzure) {
		return NewAppError("Config.IsValid", "model.config.is_valid.file_driver.app_error", nil, "", http.StatusBadRequest)
	}

	if !(*s.ExportDriverName == ImageDriverLocal || *s.ExportDriverName == ImageDriverS3 || *s.ExportDriverName == ImageDriverAzure) {
		return NewAppError("Config.IsValid", "model.config.is_valid.export_file_driver.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.PublicLinkSalt != "" && len(*s.PublicLinkSalt) < 32 {
		return NewAppError("Config.IsValid", "model.config.is_valid.file_salt.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.Directory == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory.app_error", nil, "", http.StatusBadRequest)
	}

	// Check for leading/trailing whitespace in directory path
	if strings.TrimSpace(*s.Directory) != *s.Directory {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_whitespace.app_error", map[string]any{"Setting": "FileSettings.Directory", "Value": *s.Directory}, "", http.StatusBadRequest)
	}

	if *s.MaxImageDecoderConcurrency < -1 || *s.MaxImageDecoderConcurrency == 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.image_decoder_concurrency.app_error", map[string]any{"Value": *s.MaxImageDecoderConcurrency}, "", http.StatusBadRequest)
	}

	if *s.AmazonS3RequestTimeoutMilliseconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.amazons3_timeout.app_error", map[string]any{"Value": *s.MaxImageDecoderConcurrency}, "", http.StatusBadRequest)
	}

	if *s.AzureRequestTimeoutMilliseconds <= 0 || *s.AzureRequestTimeoutMilliseconds > maxAzureRequestTimeoutMilliseconds {
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_timeout.app_error", map[string]any{"Value": *s.AzureRequestTimeoutMilliseconds}, "", http.StatusBadRequest)
	}

	if !(*s.AzureAuthMode == AzureAuthModeSharedKey || *s.AzureAuthMode == AzureAuthModeDefaultCredential) {
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_auth_mode.app_error", map[string]any{"Value": *s.AzureAuthMode}, "", http.StatusBadRequest)
	}

	// Empty cloud is treated as commercial for configs that pre-date the field,
	// matching buildAzureServiceURL.
	switch *s.AzureCloud {
	case AzureCloudCommercial, AzureCloudGovernment, AzureCloudCustom, "":
	default:
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_cloud.app_error", map[string]any{"Setting": "FileSettings.AzureCloud", "Value": *s.AzureCloud}, "", http.StatusBadRequest)
	}

	if *s.AzureCloud == AzureCloudCustom && *s.AzureEndpoint == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_custom_endpoint.app_error", map[string]any{"Setting": "FileSettings.AzureEndpoint"}, "", http.StatusBadRequest)
	}

	// For managed clouds the account name forms the service hostname and must
	// match Azure's format; custom mode uses AzureEndpoint instead.
	if *s.DriverName == ImageDriverAzure && *s.AzureCloud != AzureCloudCustom && !IsValidAzureStorageAccountName(*s.AzureStorageAccount) {
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_storage_account.app_error", map[string]any{"Setting": "FileSettings.AzureStorageAccount", "Value": *s.AzureStorageAccount}, "", http.StatusBadRequest)
	}

	if *s.AmazonS3StorageClass != "" && !slices.Contains([]string{StorageClassStandard, StorageClassReducedRedundancy, StorageClassStandardIA, StorageClassOnezoneIA, StorageClassIntelligentTiering, StorageClassGlacier, StorageClassDeepArchive, StorageClassOutposts, StorageClassGlacierIR, StorageClassSnow, StorageClassExpressOnezone}, *s.AmazonS3StorageClass) {
		return NewAppError("Config.IsValid", "model.config.is_valid.storage_class.app_error", map[string]any{"Value": *s.AmazonS3StorageClass}, "", http.StatusBadRequest)
	}

	if strings.TrimSpace(*s.AmazonS3PathPrefix) != *s.AmazonS3PathPrefix {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_whitespace.app_error", map[string]any{"Setting": "FileSettings.AmazonS3PathPrefix", "Value": *s.AmazonS3PathPrefix}, "", http.StatusBadRequest)
	}

	if strings.TrimSpace(*s.AzurePathPrefix) != *s.AzurePathPrefix {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_whitespace.app_error", map[string]any{"Setting": "FileSettings.AzurePathPrefix", "Value": *s.AzurePathPrefix}, "", http.StatusBadRequest)
	}

	if strings.Contains(*s.AzurePathPrefix, "..") {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_traversal.app_error", map[string]any{"Setting": "FileSettings.AzurePathPrefix", "Value": *s.AzurePathPrefix}, "", http.StatusBadRequest)
	}

	if *s.ExportAmazonS3StorageClass != "" && !slices.Contains([]string{StorageClassStandard, StorageClassReducedRedundancy, StorageClassStandardIA, StorageClassOnezoneIA, StorageClassIntelligentTiering, StorageClassGlacier, StorageClassDeepArchive, StorageClassOutposts, StorageClassGlacierIR, StorageClassSnow, StorageClassExpressOnezone}, *s.ExportAmazonS3StorageClass) {
		return NewAppError("Config.IsValid", "model.config.is_valid.storage_class.app_error", map[string]any{"Value": *s.ExportAmazonS3StorageClass}, "", http.StatusBadRequest)
	}

	if *s.ExportAzureRequestTimeoutMilliseconds <= 0 || *s.ExportAzureRequestTimeoutMilliseconds > maxAzureRequestTimeoutMilliseconds {
		return NewAppError("Config.IsValid", "model.config.is_valid.export_azure_timeout.app_error", map[string]any{"Value": *s.ExportAzureRequestTimeoutMilliseconds}, "", http.StatusBadRequest)
	}

	if !(*s.ExportAzureAuthMode == AzureAuthModeSharedKey || *s.ExportAzureAuthMode == AzureAuthModeDefaultCredential) {
		return NewAppError("Config.IsValid", "model.config.is_valid.export_azure_auth_mode.app_error", map[string]any{"Value": *s.ExportAzureAuthMode}, "", http.StatusBadRequest)
	}

	switch *s.ExportAzureCloud {
	case AzureCloudCommercial, AzureCloudGovernment, AzureCloudCustom, "":
	default:
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_cloud.app_error", map[string]any{"Setting": "FileSettings.ExportAzureCloud", "Value": *s.ExportAzureCloud}, "", http.StatusBadRequest)
	}

	if *s.ExportAzureCloud == AzureCloudCustom && *s.ExportAzureEndpoint == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_custom_endpoint.app_error", map[string]any{"Setting": "FileSettings.ExportAzureEndpoint"}, "", http.StatusBadRequest)
	}

	if *s.ExportDriverName == ImageDriverAzure && *s.ExportAzureCloud != AzureCloudCustom && !IsValidAzureStorageAccountName(*s.ExportAzureStorageAccount) {
		return NewAppError("Config.IsValid", "model.config.is_valid.azure_storage_account.app_error", map[string]any{"Setting": "FileSettings.ExportAzureStorageAccount", "Value": *s.ExportAzureStorageAccount}, "", http.StatusBadRequest)
	}

	if strings.TrimSpace(*s.ExportAmazonS3PathPrefix) != *s.ExportAmazonS3PathPrefix {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_whitespace.app_error", map[string]any{"Setting": "FileSettings.ExportAmazonS3PathPrefix", "Value": *s.ExportAmazonS3PathPrefix}, "", http.StatusBadRequest)
	}

	if strings.TrimSpace(*s.ExportAzurePathPrefix) != *s.ExportAzurePathPrefix {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_whitespace.app_error", map[string]any{"Setting": "FileSettings.ExportAzurePathPrefix", "Value": *s.ExportAzurePathPrefix}, "", http.StatusBadRequest)
	}

	if strings.Contains(*s.ExportAzurePathPrefix, "..") {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_traversal.app_error", map[string]any{"Setting": "FileSettings.ExportAzurePathPrefix", "Value": *s.ExportAzurePathPrefix}, "", http.StatusBadRequest)
	}

	if strings.TrimSpace(*s.ExportDirectory) != *s.ExportDirectory {
		return NewAppError("Config.IsValid", "model.config.is_valid.directory_whitespace.app_error", map[string]any{"Setting": "FileSettings.ExportDirectory", "Value": *s.ExportDirectory}, "", http.StatusBadRequest)
	}

	return nil
}

func (s *EmailSettings) isValid() *AppError {
	if !(*s.ConnectionSecurity == ConnSecurityNone || *s.ConnectionSecurity == ConnSecurityTLS || *s.ConnectionSecurity == ConnSecurityStarttls || *s.ConnectionSecurity == ConnSecurityPlain) {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_security.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.FeedbackEmail != "" && !IsValidEmail(strings.ToLower(*s.FeedbackEmail)) {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_address.app_error", map[string]any{"Setting": "EmailSettings.FeedbackEmail"}, "", http.StatusBadRequest)
	}

	if *s.ReplyToAddress != "" && !IsValidEmail(strings.ToLower(*s.ReplyToAddress)) {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_address.app_error", map[string]any{"Setting": "EmailSettings.ReplyToAddress"}, "", http.StatusBadRequest)
	}

	// An empty port is valid: email is then not configured, and the send path reports it.
	if *s.SMTPPort != "" {
		if appErr := validatePortString(*s.SMTPPort, false, "EmailSettings.SMTPPort"); appErr != nil {
			return appErr
		}
	}

	if *s.EmailBatchingBufferSize <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_batching_buffer_size.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.EmailBatchingInterval < 30 {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_batching_interval.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.PushNotificationBuffer <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_push_notification_buffer.app_error", nil, "", http.StatusBadRequest)
	}

	if !(*s.EmailNotificationContentsType == EmailNotificationContentsFull || *s.EmailNotificationContentsType == EmailNotificationContentsGeneric) {
		return NewAppError("Config.IsValid", "model.config.is_valid.email_notification_contents_type.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

func (s *RateLimitSettings) isValid() *AppError {
	if *s.MemoryStoreSize <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.rate_mem.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.PerSec <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.rate_sec.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaxBurst <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_burst.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

func (s *LdapSettings) isValid() *AppError {
	if !(*s.ConnectionSecurity == ConnSecurityNone || *s.ConnectionSecurity == ConnSecurityTLS || *s.ConnectionSecurity == ConnSecurityStarttls) {
		return NewAppError("Config.IsValid", "model.config.is_valid.ldap_security.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.Enable || *s.EnableSync {
		if appErr := validatePort(*s.LdapPort, false, "LdapSettings.LdapPort"); appErr != nil {
			return appErr
		}

		if appErr := validatePositiveNumber(*s.QueryTimeout, "LdapSettings.QueryTimeout"); appErr != nil {
			return appErr
		}
	}

	if *s.SyncIntervalMinutes <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.ldap_sync_interval.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaxPageSize < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.ldap_max_page_size.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.Enable {
		if *s.LdapServer == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_server", nil, "", http.StatusBadRequest)
		}

		if *s.MaximumLoginAttempts <= 0 {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_max_login_attempts.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.BaseDN == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_basedn", nil, "", http.StatusBadRequest)
		}

		if *s.EmailAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_email", nil, "", http.StatusBadRequest)
		}

		if *s.UsernameAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_username", nil, "", http.StatusBadRequest)
		}

		if *s.IdAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_id", nil, "", http.StatusBadRequest)
		}

		if *s.LoginIdAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.ldap_login_id", nil, "", http.StatusBadRequest)
		}

		if *s.UserFilter != "" {
			if _, err := ldap.CompileFilter(*s.UserFilter); err != nil {
				return NewAppError("ValidateFilter", "ent.ldap.validate_filter.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			}
		}

		if *s.GuestFilter != "" {
			if _, err := ldap.CompileFilter(*s.GuestFilter); err != nil {
				return NewAppError("LdapSettings.isValid", "ent.ldap.validate_guest_filter.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			}
		}

		if *s.AdminFilter != "" {
			if _, err := ldap.CompileFilter(*s.AdminFilter); err != nil {
				return NewAppError("LdapSettings.isValid", "ent.ldap.validate_admin_filter.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			}
		}

		if *s.GroupFilter != "" {
			if _, err := ldap.CompileFilter(*s.GroupFilter); err != nil {
				return NewAppError("LdapSettings.isValid", "ent.ldap.validate_group_filter.app_error", nil, "", http.StatusBadRequest).Wrap(err)
			}
		}
	}

	return nil
}

func (s *SamlSettings) isValid() *AppError {
	if *s.Enable {
		if *s.IdpURL == "" || !IsValidHTTPURL(*s.IdpURL) {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_idp_url.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.IdpDescriptorURL == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_idp_descriptor_url.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.IdpCertificateFile == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_idp_cert.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.EmailAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_email_attribute.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.UsernameAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_username_attribute.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.ServiceProviderIdentifier == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_spidentifier_attribute.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.Verify {
			if *s.AssertionConsumerServiceURL == "" || !IsValidHTTPURL(*s.AssertionConsumerServiceURL) {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_assertion_consumer_service_url.app_error", nil, "", http.StatusBadRequest)
			}
		}

		if *s.Encrypt {
			if *s.PrivateKeyFile == "" {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_private_key.app_error", nil, "", http.StatusBadRequest)
			}

			if *s.PublicCertificateFile == "" {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_public_cert.app_error", nil, "", http.StatusBadRequest)
			}
		}

		if *s.EmailAttribute == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_email_attribute.app_error", nil, "", http.StatusBadRequest)
		}

		if !(*s.SignatureAlgorithm == SamlSettingsSignatureAlgorithmSha1 || *s.SignatureAlgorithm == SamlSettingsSignatureAlgorithmSha256 || *s.SignatureAlgorithm == SamlSettingsSignatureAlgorithmSha512) {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_signature_algorithm.app_error", nil, "", http.StatusBadRequest)
		}
		if !(*s.CanonicalAlgorithm == SamlSettingsCanonicalAlgorithmC14n || *s.CanonicalAlgorithm == SamlSettingsCanonicalAlgorithmC14n11) {
			return NewAppError("Config.IsValid", "model.config.is_valid.saml_canonical_algorithm.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.GuestAttribute != "" {
			if !(strings.Contains(*s.GuestAttribute, "=")) {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_guest_attribute.app_error", nil, "", http.StatusBadRequest)
			}
			if len(strings.Split(*s.GuestAttribute, "=")) != 2 {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_guest_attribute.app_error", nil, "", http.StatusBadRequest)
			}
		}

		if *s.AdminAttribute != "" {
			if !(strings.Contains(*s.AdminAttribute, "=")) {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_admin_attribute.app_error", nil, "", http.StatusBadRequest)
			}
			if len(strings.Split(*s.AdminAttribute, "=")) != 2 {
				return NewAppError("Config.IsValid", "model.config.is_valid.saml_admin_attribute.app_error", nil, "", http.StatusBadRequest)
			}
		}
	}

	return nil
}

// isValidListenAddress reports whether addr is a host:port the server can bind.
// An empty host (":8088") or an IP or domain host is valid. allowEmpty treats an
// empty address as valid, which is how the optional probe listener stays off.
// Leading or trailing whitespace is rejected so validation matches net.Listen.
func isValidListenAddress(addr string, allowEmpty bool) bool {
	if addr == "" {
		return allowEmpty
	}
	if strings.TrimSpace(addr) != addr {
		return false
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}

	isValidHost := host == "" || net.ParseIP(host) != nil || isDomainName(host)
	return isValidHost && isValidPortString(port, true)
}

// listenAddressesCollide reports whether two host:port addresses would bind the
// same concrete port on overlapping interfaces. Port 0 (ephemeral) never collides.
func listenAddressesCollide(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	hostA, portA, errA := net.SplitHostPort(a)
	hostB, portB, errB := net.SplitHostPort(b)
	if errA != nil || errB != nil {
		return false
	}
	numA, errNumA := strconv.Atoi(portA)
	numB, errNumB := strconv.Atoi(portB)
	if errNumA != nil || errNumB != nil || numA == 0 || numA != numB {
		return false
	}
	isWildcard := func(h string) bool {
		return h == "" || h == "0.0.0.0" || h == "::"
	}
	return isWildcard(hostA) || isWildcard(hostB) || strings.EqualFold(hostA, hostB)
}

func (s *ServiceSettings) isValid() *AppError {
	if *s.MaxEmailInvitationsPerUserPerHour <= 0 || *s.MaxEmailInvitationsPerUserPerHour > ServiceSettingsMaxEmailInvitationsPerUserPerHourUpperLimit {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_email_invitations_per_user_per_hour.app_error", map[string]any{"Max": ServiceSettingsMaxEmailInvitationsPerUserPerHourUpperLimit}, "", http.StatusBadRequest)
	}

	if *s.SiteURL == "" && *s.AllowCookiesForSubdomains {
		return NewAppError("Config.IsValid", "model.config.is_valid.allow_cookies_for_subdomains.app_error", nil, "", http.StatusBadRequest)
	}

	if !(*s.ConnectionSecurity == ConnSecurityNone || *s.ConnectionSecurity == ConnSecurityTLS) {
		return NewAppError("Config.IsValid", "model.config.is_valid.webserver_security.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.ConnectionSecurity == ConnSecurityTLS && !*s.UseLetsEncrypt {
		appErr := NewAppError("Config.IsValid", "model.config.is_valid.tls_cert_file_missing.app_error", nil, "", http.StatusBadRequest)

		if *s.TLSCertFile == "" {
			return appErr
		} else if _, err := os.Stat(*s.TLSCertFile); os.IsNotExist(err) {
			return appErr
		}

		appErr = NewAppError("Config.IsValid", "model.config.is_valid.tls_key_file_missing.app_error", nil, "", http.StatusBadRequest)

		if *s.TLSKeyFile == "" {
			return appErr
		} else if _, err := os.Stat(*s.TLSKeyFile); os.IsNotExist(err) {
			return appErr
		}
	}

	if len(s.TLSOverwriteCiphers) > 0 {
		for _, cipher := range s.TLSOverwriteCiphers {
			if _, ok := ServerTLSSupportedCiphers[cipher]; !ok {
				return NewAppError("Config.IsValid", "model.config.is_valid.tls_overwrite_cipher.app_error", map[string]any{"name": cipher}, "", http.StatusBadRequest)
			}
		}
	}

	if !(*s.TLSMinVer == "1.0" || *s.TLSMinVer == "1.1" || *s.TLSMinVer == "1.2" || *s.TLSMinVer == "1.3") {
		return NewAppError("Config.IsValid", "model.config.is_valid.tls_min_ver.app_error", map[string]any{"Value": *s.TLSMinVer}, "", http.StatusBadRequest)
	}

	if appErr := validateNonNegativeNumber(*s.TLSStrictTransportMaxAge, "ServiceSettings.TLSStrictTransportMaxAge"); appErr != nil {
		return appErr
	}

	if !(*s.WebserverMode == "gzip" || *s.WebserverMode == "uncompressed" || *s.WebserverMode == "disabled") {
		return NewAppError("Config.IsValid", "model.config.is_valid.webserver_mode.app_error", map[string]any{"Value": *s.WebserverMode}, "", http.StatusBadRequest)
	}

	if appErr := validatePort(*s.WebsocketPort, true, "ServiceSettings.WebsocketPort"); appErr != nil {
		return appErr
	}

	if appErr := validatePort(*s.WebsocketSecurePort, true, "ServiceSettings.WebsocketSecurePort"); appErr != nil {
		return appErr
	}

	if *s.MaximumPayloadSizeBytes <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_payload_size.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaximumURLLength <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_url_length.app_error", nil, "", http.StatusBadRequest)
	}

	if appErr := validatePositiveNumber(*s.IdleTimeout, "ServiceSettings.IdleTimeout"); appErr != nil {
		return appErr
	}

	if appErr := validateNonNegativeNumber(*s.ShutdownDelaySeconds, "ServiceSettings.ShutdownDelaySeconds"); appErr != nil {
		return appErr
	}

	if appErr := validateNonNegativeNumber(*s.WebSocketDrainSeconds, "ServiceSettings.WebSocketDrainSeconds"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.ShutdownTimeoutSeconds, "ServiceSettings.ShutdownTimeoutSeconds"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.SessionLengthMobileInDays, "ServiceSettings.SessionLengthMobileInDays"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.SessionLengthMobileInHours, "ServiceSettings.SessionLengthMobileInHours"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.SessionLengthSSOInDays, "ServiceSettings.SessionLengthSSOInDays"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.SessionLengthSSOInHours, "ServiceSettings.SessionLengthSSOInHours"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.SessionCacheInMinutes, "ServiceSettings.SessionCacheInMinutes"); appErr != nil {
		return appErr
	}

	if appErr := validateNonNegativeNumber(*s.SessionIdleTimeoutInMinutes, "ServiceSettings.SessionIdleTimeoutInMinutes"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.MinimumHashtagLength, "ServiceSettings.MinimumHashtagLength"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.ClusterLogTimeoutMilliseconds, "ServiceSettings.ClusterLogTimeoutMilliseconds"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.AWSMeteringTimeoutSeconds, "ServiceSettings.AWSMeteringTimeoutSeconds"); appErr != nil {
		return appErr
	}

	if *s.FeatureFlagSyncIntervalSeconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.service_settings.feature_flag_sync_interval.app_error", nil, "", http.StatusBadRequest)
	}

	if _, err := time.Parse("15:04", *s.RefreshPostStatsRunTime); err != nil {
		return NewAppError("Config.IsValid", "model.config.is_valid.service_settings.refresh_post_stats_run_time.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	if *s.BurnOnReadDurationSeconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.service_settings.burn_on_read_duration_seconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.BurnOnReadMaximumTimeToLiveSeconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.service_settings.burn_on_read_maximum_time_to_live_seconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.BurnOnReadSchedulerFrequencySeconds <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.service_settings.burn_on_read_scheduler_frequency_seconds.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.ReadTimeout <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.read_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.WriteTimeout <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.write_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.TimeBetweenUserTypingUpdatesMilliseconds < 1000 {
		return NewAppError("Config.IsValid", "model.config.is_valid.time_between_user_typing.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MaximumLoginAttempts <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.login_attempts.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.SiteURL != "" {
		if _, err := url.ParseRequestURI(*s.SiteURL); err != nil {
			return NewAppError("Config.IsValid", "model.config.is_valid.site_url.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
	}

	if *s.WebsocketURL != "" {
		if _, err := url.ParseRequestURI(*s.WebsocketURL); err != nil {
			return NewAppError("Config.IsValid", "model.config.is_valid.websocket_url.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
	}

	if *s.MinimumDesktopAppVersion != "" {
		if _, err := semver.StrictNewVersion(*s.MinimumDesktopAppVersion); err != nil {
			return NewAppError("Config.IsValid", "model.config.is_valid.minimum_desktop_app_version.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
	}

	if !isValidListenAddress(*s.ListenAddress, false) || !isValidListenAddress(*s.ProbeListenAddress, true) || listenAddressesCollide(*s.ListenAddress, *s.ProbeListenAddress) {
		return NewAppError("Config.IsValid", "model.config.is_valid.listen_address.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.OutgoingIntegrationRequestsTimeout <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.outgoing_integrations_request_timeout.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.ExperimentalGroupUnreadChannels != GroupUnreadChannelsDisabled &&
		*s.ExperimentalGroupUnreadChannels != GroupUnreadChannelsDefaultOn &&
		*s.ExperimentalGroupUnreadChannels != GroupUnreadChannelsDefaultOff {
		return NewAppError("Config.IsValid", "model.config.is_valid.group_unread_channels.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.CollapsedThreads != CollapsedThreadsDisabled && !*s.ThreadAutoFollow {
		return NewAppError("Config.IsValid", "model.config.is_valid.collapsed_threads.autofollow.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.CollapsedThreads != CollapsedThreadsDisabled &&
		*s.CollapsedThreads != CollapsedThreadsDefaultOn &&
		*s.CollapsedThreads != CollapsedThreadsAlwaysOn &&
		*s.CollapsedThreads != CollapsedThreadsDefaultOff {
		return NewAppError("Config.IsValid", "model.config.is_valid.collapsed_threads.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.DefaultMessageEditor != DefaultMessageEditorMarkdown && *s.DefaultMessageEditor != DefaultMessageEditorRichText {
		return NewAppError("Config.IsValid", "model.config.is_valid.default_message_editor.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.PasskeyEnrollmentPrompt != PasskeyEnrollmentPromptAfterLogin && *s.PasskeyEnrollmentPrompt != PasskeyEnrollmentPromptNever {
		return NewAppError("Config.IsValid", "model.config.is_valid.passkey_enrollment_prompt.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.PersistentNotificationIntervalMinutes < 2 {
		return NewAppError("Config.IsValid", "model.config.is_valid.persistent_notifications_interval.app_error", nil, "", http.StatusBadRequest)
	}
	if *s.PersistentNotificationMaxCount <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.persistent_notifications_count.app_error", nil, "", http.StatusBadRequest)
	}
	if *s.PersistentNotificationMaxRecipients <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.persistent_notifications_recipients.app_error", nil, "", http.StatusBadRequest)
	}

	for _, pattern := range s.DCRRedirectURIAllowlist {
		trimmed := strings.TrimSpace(pattern)
		if trimmed == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", nil, "", http.StatusBadRequest)
		}
		if !IsValidDCRRedirectURIPattern(trimmed) {
			return NewAppError("Config.IsValid", "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", nil, "", http.StatusBadRequest)
		}
	}

	// we check if file has a valid parent, the server will try to create the socket
	// file if it doesn't exist, but we need to be sure if the directory exist or not
	if *s.EnableLocalMode {
		parent := filepath.Dir(*s.LocalModeSocketLocation)
		_, err := os.Stat(parent)
		if err != nil {
			return NewAppError("Config.IsValid", "model.config.is_valid.local_mode_socket.app_error", nil, err.Error(), http.StatusBadRequest).Wrap(err)
		}
	}

	// MaximumPersonalAccessTokenLifetimeDays: 0 means unlimited; negative is
	// nonsensical; an upper bound of MaxPersonalAccessTokenLifetimeDays guards
	// against int64 overflow when computing now + days*86_400_000 millis at
	// token-creation time.
	if *s.MaximumPersonalAccessTokenLifetimeDays < 0 || *s.MaximumPersonalAccessTokenLifetimeDays > MaxPersonalAccessTokenLifetimeDays {
		return NewAppError("Config.IsValid", "model.config.is_valid.max_personal_access_token_lifetime_days.app_error", map[string]any{"Max": MaxPersonalAccessTokenLifetimeDays}, "", http.StatusBadRequest)
	}

	return nil
}

func (s *ElasticsearchSettings) isValid() *AppError {
	if *s.EnableIndexing {
		if *s.ConnectionURL == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.connection_url.app_error", nil, "", http.StatusBadRequest)
		}
	}

	if *s.EnableSearching && !*s.EnableIndexing {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.enable_searching.app_error", map[string]any{
			"Searching":      "ElasticsearchSettings.EnableSearching",
			"EnableIndexing": "ElasticsearchSettings.EnableIndexing",
		}, "", http.StatusBadRequest)
	}

	if *s.EnableCJKAnalyzers && !*s.EnableSearching {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.enable_cjk_analyzers.app_error", map[string]any{
			"EnableCJKAnalyzers": "ElasticsearchSettings.EnableCJKAnalyzers",
			"Searching":          "ElasticsearchSettings.EnableSearching",
		}, "", http.StatusBadRequest)
	}

	if *s.EnableAutocomplete && !*s.EnableIndexing {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.enable_autocomplete.app_error", map[string]any{
			"Autocomplete":   "ElasticsearchSettings.EnableAutocomplete",
			"EnableIndexing": "ElasticsearchSettings.EnableIndexing",
		}, "", http.StatusBadRequest)
	}

	if *s.AggregatePostsAfterDays < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.aggregate_posts_after_days.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.PostIndexShards < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.index_shards.app_error", map[string]any{"Setting": "ElasticsearchSettings.PostIndexShards"}, "", http.StatusBadRequest)
	}

	if *s.ChannelIndexShards < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.index_shards.app_error", map[string]any{"Setting": "ElasticsearchSettings.ChannelIndexShards"}, "", http.StatusBadRequest)
	}

	if *s.UserIndexShards < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.index_shards.app_error", map[string]any{"Setting": "ElasticsearchSettings.UserIndexShards"}, "", http.StatusBadRequest)
	}

	if *s.PostIndexReplicas < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.index_replicas.app_error", map[string]any{"Setting": "ElasticsearchSettings.PostIndexReplicas"}, "", http.StatusBadRequest)
	}

	if *s.ChannelIndexReplicas < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.index_replicas.app_error", map[string]any{"Setting": "ElasticsearchSettings.ChannelIndexReplicas"}, "", http.StatusBadRequest)
	}

	if *s.UserIndexReplicas < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.index_replicas.app_error", map[string]any{"Setting": "ElasticsearchSettings.UserIndexReplicas"}, "", http.StatusBadRequest)
	}

	if _, err := time.Parse("15:04", *s.PostsAggregatorJobStartTime); err != nil {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.posts_aggregator_job_start_time.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	if *s.LiveIndexingBatchSize < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.live_indexing_batch_size.app_error", nil, "", http.StatusBadRequest)
	}

	minBatchSize := 1
	if *s.BatchSize < minBatchSize {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.bulk_indexing_batch_size.app_error", map[string]any{"BatchSize": minBatchSize}, "", http.StatusBadRequest)
	}

	if *s.RequestTimeoutSeconds < 1 {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.request_timeout_seconds.app_error", nil, "", http.StatusBadRequest)
	}

	if ign := *s.IgnoredPurgeIndexes; ign != "" {
		s := strings.SplitSeq(ign, ",")
		for ix := range s {
			if strings.HasPrefix(ix, "-") {
				return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.ignored_indexes_dash_prefix.app_error", nil, "", http.StatusBadRequest)
			}
		}
	}

	if *s.Backend != ElasticsearchSettingsOSBackend && *s.Backend != ElasticsearchSettingsESBackend {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.invalid_backend.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.GlobalSearchPrefix != "" && *s.IndexPrefix == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.empty_index_prefix.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.GlobalSearchPrefix != "" && *s.IndexPrefix != "" {
		if !strings.HasPrefix(*s.IndexPrefix, *s.GlobalSearchPrefix) {
			return NewAppError("Config.IsValid", "model.config.is_valid.elastic_search.incorrect_search_prefix.app_error", map[string]any{"IndexPrefix": *s.IndexPrefix, "GlobalSearchPrefix": *s.GlobalSearchPrefix}, "", http.StatusBadRequest)
		}
	}

	return nil
}

func (s *DataRetentionSettings) isValid() *AppError {
	if s.MessageRetentionDays == nil || *s.MessageRetentionDays < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.message_retention_days_too_low.app_error", nil, "", http.StatusBadRequest)
	}

	if s.MessageRetentionHours == nil || *s.MessageRetentionHours < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.message_retention_hours_too_low.app_error", nil, "", http.StatusBadRequest)
	}

	if s.FileRetentionDays == nil || *s.FileRetentionDays < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.file_retention_days_too_low.app_error", nil, "", http.StatusBadRequest)
	}

	if s.FileRetentionHours == nil || *s.FileRetentionHours < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.file_retention_hours_too_low.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MessageRetentionDays > 0 && *s.MessageRetentionHours > 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.message_retention_misconfiguration.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.FileRetentionDays > 0 && *s.FileRetentionHours > 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.file_retention_misconfiguration.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.MessageRetentionDays == 0 && *s.MessageRetentionHours == 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.message_retention_both_zero.app_error", nil, "", http.StatusBadRequest)
	}

	if *s.FileRetentionDays == 0 && *s.FileRetentionHours == 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.file_retention_both_zero.app_error", nil, "", http.StatusBadRequest)
	}

	if _, err := time.Parse("15:04", *s.DeletionJobStartTime); err != nil {
		return NewAppError("Config.IsValid", "model.config.is_valid.data_retention.deletion_job_start_time.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	if appErr := validatePositiveNumber(*s.BatchSize, "DataRetentionSettings.BatchSize"); appErr != nil {
		return appErr
	}

	if appErr := validateNonNegativeNumber(*s.TimeBetweenBatchesMilliseconds, "DataRetentionSettings.TimeBetweenBatchesMilliseconds"); appErr != nil {
		return appErr
	}

	if appErr := validatePositiveNumber(*s.RetentionIdsBatchSize, "DataRetentionSettings.RetentionIdsBatchSize"); appErr != nil {
		return appErr
	}

	return nil
}

func (s *AutoTranslationSettings) isValid() *AppError {
	if s.Enable == nil || !*s.Enable {
		return nil
	}

	if *s.Provider == "" {
		return NewAppError("Config.IsValid", "model.config.is_valid.autotranslation.provider.app_error", nil, "", http.StatusBadRequest)
	}

	switch *s.Provider {
	case "libretranslate":
		if s.LibreTranslate == nil || s.LibreTranslate.URL == nil || *s.LibreTranslate.URL == "" || !IsValidHTTPURL(*s.LibreTranslate.URL) {
			return NewAppError("Config.IsValid", "model.config.is_valid.autotranslation.libretranslate.url.app_error", nil, "", http.StatusBadRequest)
		}
	case "agents":
		if s.Agents == nil || s.Agents.LLMServiceID == nil || *s.Agents.LLMServiceID == "" {
			return NewAppError("Config.IsValid", "model.config.is_valid.autotranslation.agents.llm_service_id.app_error", nil, "", http.StatusBadRequest)
		}
	default:
		return NewAppError("Config.IsValid", "model.config.is_valid.autotranslation.provider.unsupported.app_error", nil, "", http.StatusBadRequest)
	}

	// Validate timeout if set (must be positive)
	if s.TimeoutMs != nil && *s.TimeoutMs <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.autotranslation.timeout.app_error", nil, "", http.StatusBadRequest)
	}

	// Validate workers if set (must be between 1 and 64)
	if s.Workers != nil && (*s.Workers < 1 || *s.Workers > 64) {
		return NewAppError("Config.IsValid", "model.config.is_valid.autotranslation.workers.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

func (s *LocalizationSettings) isValid() *AppError {
	if *s.AvailableLocales != "" {
		if !strings.Contains(*s.AvailableLocales, *s.DefaultClientLocale) {
			return NewAppError("Config.IsValid", "model.config.is_valid.localization.available_locales.app_error", nil, "", http.StatusBadRequest)
		}
	}

	return nil
}

func (s *MessageExportSettings) isValid() *AppError {
	if s.EnableExport == nil {
		return NewAppError("Config.IsValid", "model.config.is_valid.message_export.enable.app_error", nil, "", http.StatusBadRequest)
	}
	if *s.EnableExport {
		if s.ExportFromTimestamp == nil || *s.ExportFromTimestamp < 0 || *s.ExportFromTimestamp > GetMillis() {
			return NewAppError("Config.IsValid", "model.config.is_valid.message_export.export_from.app_error", nil, "", http.StatusBadRequest)
		} else if s.DailyRunTime == nil {
			return NewAppError("Config.IsValid", "model.config.is_valid.message_export.daily_runtime.app_error", nil, "", http.StatusBadRequest)
		} else if _, err := time.Parse("15:04", *s.DailyRunTime); err != nil {
			return NewAppError("Config.IsValid", "model.config.is_valid.message_export.daily_runtime.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		} else if s.BatchSize == nil || *s.BatchSize < 0 {
			return NewAppError("Config.IsValid", "model.config.is_valid.message_export.batch_size.app_error", nil, "", http.StatusBadRequest)
		} else if s.ExportFormat == nil || (*s.ExportFormat != ComplianceExportTypeActiance && *s.ExportFormat != ComplianceExportTypeGlobalrelay && *s.ExportFormat != ComplianceExportTypeCsv && *s.ExportFormat != ComplianceExportTypeGlobalrelayZip) {
			return NewAppError("Config.IsValid", "model.config.is_valid.message_export.export_type.app_error", nil, "", http.StatusBadRequest)
		}

		if *s.ExportFormat == ComplianceExportTypeGlobalrelay {
			if s.GlobalRelaySettings == nil {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.config_missing.app_error", nil, "", http.StatusBadRequest)
			} else if s.GlobalRelaySettings.CustomerType == nil || (*s.GlobalRelaySettings.CustomerType != GlobalrelayCustomerTypeA9 && *s.GlobalRelaySettings.CustomerType != GlobalrelayCustomerTypeA10 && *s.GlobalRelaySettings.CustomerType != GlobalrelayCustomerTypeCustom) {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.customer_type.app_error", nil, "", http.StatusBadRequest)
			} else if *s.GlobalRelaySettings.CustomerType == GlobalrelayCustomerTypeCustom && ((s.GlobalRelaySettings.CustomSMTPServerName == nil || *s.GlobalRelaySettings.CustomSMTPServerName == "") || (s.GlobalRelaySettings.CustomSMTPPort == nil || *s.GlobalRelaySettings.CustomSMTPPort == "")) {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.customer_type_custom.app_error", nil, "", http.StatusBadRequest)
			} else if *s.GlobalRelaySettings.CustomerType == GlobalrelayCustomerTypeCustom && !isValidPortString(*s.GlobalRelaySettings.CustomSMTPPort, false) {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.custom_smtp_port.app_error", nil, "", http.StatusBadRequest)
			} else if s.GlobalRelaySettings.EmailAddress == nil || !IsValidEmail(strings.ToLower(*s.GlobalRelaySettings.EmailAddress)) {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.email_address.app_error", nil, "", http.StatusBadRequest)
			} else if s.GlobalRelaySettings.SMTPUsername == nil || *s.GlobalRelaySettings.SMTPUsername == "" {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.smtp_username.app_error", nil, "", http.StatusBadRequest)
			} else if s.GlobalRelaySettings.SMTPPassword == nil || *s.GlobalRelaySettings.SMTPPassword == "" {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.smtp_password.app_error", nil, "", http.StatusBadRequest)
			}
		}

		if (*s.ExportFormat == ComplianceExportTypeGlobalrelay || *s.ExportFormat == ComplianceExportTypeGlobalrelayZip) &&
			s.GlobalRelaySettings != nil {
			if SafeDereference(s.GlobalRelaySettings.CustomerType) == GlobalrelayCustomerTypeCustom {
				if appErr := s.GlobalRelaySettings.isValidCustomHeader(); appErr != nil {
					return appErr
				}
			}
			if sender := SafeDereference(s.GlobalRelaySettings.SenderAddress); sender != "" && !IsValidEmail(sender) {
				return NewAppError("Config.IsValid", "model.config.is_valid.message_export.global_relay.sender_address.app_error", nil, "", http.StatusBadRequest)
			}
		}
	}
	return nil
}

var validCustomURLSchemeRegex = regexp.MustCompile(`(?i)^\s*[A-Za-z][A-Za-z0-9.+-]*\s*$`)

func (s *DisplaySettings) isValid() *AppError {
	if len(s.CustomURLSchemes) != 0 {
		for _, scheme := range s.CustomURLSchemes {
			if !validCustomURLSchemeRegex.MatchString(scheme) {
				return NewAppError(
					"Config.IsValid",
					"model.config.is_valid.display.custom_url_schemes.app_error",
					map[string]any{"Scheme": scheme},
					"",
					http.StatusBadRequest,
				)
			}
		}
	}

	return nil
}

func (s *ImageProxySettings) isValid() *AppError {
	if *s.Enable {
		switch *s.ImageProxyType {
		case ImageProxyTypeLocal:
			// No other settings to validate
		case ImageProxyTypeLegacyAtmosCamo:
			return NewAppError("Config.IsValid", "model.config.is_valid.atmos_camo_image_proxy_removed.app_error", nil, "", http.StatusBadRequest)
		default:
			return NewAppError("Config.IsValid", "model.config.is_valid.image_proxy_type.app_error", nil, "", http.StatusBadRequest)
		}
	}

	return nil
}

// SanitizeOptions specifies options for the [Config.Sanitize] method.
type SanitizeOptions struct {
	// PartiallyRedactDataSources, when true, only redacts usernames and passwords
	// from data sources, keeping other connection parameters visible.
	// When false, replaces the entire data source with FakeSetting.
	PartiallyRedactDataSources bool
}

func (o *Config) GetSanitizeOptions() map[string]bool {
	options := map[string]bool{}
	options["fullname"] = *o.PrivacySettings.ShowFullName
	options["email"] = *o.PrivacySettings.ShowEmailAddress

	return options
}

// Sanitize removes sensitive information from the configuration object.
// It replaces sensitive fields with [FakeSetting] or sanitizes them.
//
// Parameters:
//   - pluginManifests: Plugin manifests for sanitizing plugin settings.
//   - opts: Options for controlling sanitization behavior. If nil, defaults are used. See [SanitizeOptions].
func (o *Config) Sanitize(pluginManifests []*Manifest, opts *SanitizeOptions) {
	if opts == nil {
		opts = &SanitizeOptions{}
	}

	var driverName string
	if o.SqlSettings.DriverName != nil {
		driverName = *o.SqlSettings.DriverName
	}
	sanitizeDataSourceField := func(dataSource string, fieldName string) string {
		if opts.PartiallyRedactDataSources && driverName != "" {
			sanitized, err := SanitizeDataSource(driverName, dataSource)
			if err != nil {
				mlog.Warn("Failed to sanitize "+fieldName+". Falling back to fully sanitizing the setting.", mlog.Err(err))
				return FakeSetting
			}
			return sanitized
		}
		return FakeSetting
	}
	if o.LdapSettings.BindPassword != nil && *o.LdapSettings.BindPassword != "" {
		*o.LdapSettings.BindPassword = FakeSetting
	}

	if o.FileSettings.PublicLinkSalt != nil {
		*o.FileSettings.PublicLinkSalt = FakeSetting
	}

	if o.FileSettings.AmazonS3SecretAccessKey != nil && *o.FileSettings.AmazonS3SecretAccessKey != "" {
		*o.FileSettings.AmazonS3SecretAccessKey = FakeSetting
	}

	if o.FileSettings.ExportAmazonS3SecretAccessKey != nil && *o.FileSettings.ExportAmazonS3SecretAccessKey != "" {
		*o.FileSettings.ExportAmazonS3SecretAccessKey = FakeSetting
	}

	if o.FileSettings.AzureAccessKey != nil && *o.FileSettings.AzureAccessKey != "" {
		*o.FileSettings.AzureAccessKey = FakeSetting
	}

	if o.FileSettings.ExportAzureAccessKey != nil && *o.FileSettings.ExportAzureAccessKey != "" {
		*o.FileSettings.ExportAzureAccessKey = FakeSetting
	}

	if o.EmailSettings.SMTPPassword != nil && *o.EmailSettings.SMTPPassword != "" {
		*o.EmailSettings.SMTPPassword = FakeSetting
	}

	if o.GitLabSettings.Secret != nil && *o.GitLabSettings.Secret != "" {
		*o.GitLabSettings.Secret = FakeSetting
	}

	if o.GoogleSettings.Secret != nil && *o.GoogleSettings.Secret != "" {
		*o.GoogleSettings.Secret = FakeSetting
	}

	if o.Office365Settings.Secret != nil && *o.Office365Settings.Secret != "" {
		*o.Office365Settings.Secret = FakeSetting
	}

	if o.OpenIdSettings.Secret != nil && *o.OpenIdSettings.Secret != "" {
		*o.OpenIdSettings.Secret = FakeSetting
	}

	if o.SqlSettings.DataSource != nil {
		*o.SqlSettings.DataSource = sanitizeDataSourceField(*o.SqlSettings.DataSource, "SqlSettings.DataSource")
	}

	if o.ElasticsearchSettings.Password != nil && *o.ElasticsearchSettings.Password != "" {
		*o.ElasticsearchSettings.Password = FakeSetting
	}

	for i := range o.SqlSettings.DataSourceReplicas {
		o.SqlSettings.DataSourceReplicas[i] = sanitizeDataSourceField(o.SqlSettings.DataSourceReplicas[i], "SqlSettings.DataSourceReplicas")
	}

	for i := range o.SqlSettings.DataSourceSearchReplicas {
		o.SqlSettings.DataSourceSearchReplicas[i] = sanitizeDataSourceField(o.SqlSettings.DataSourceSearchReplicas[i], "SqlSettings.DataSourceSearchReplicas")
	}

	for i := range o.SqlSettings.ReplicaLagSettings {
		if o.SqlSettings.ReplicaLagSettings[i].DataSource != nil {
			sanitized := sanitizeDataSourceField(*o.SqlSettings.ReplicaLagSettings[i].DataSource, "SqlSettings.ReplicaLagSettings")
			o.SqlSettings.ReplicaLagSettings[i].DataSource = new(sanitized)
		}
	}

	if o.MessageExportSettings.GlobalRelaySettings != nil &&
		o.MessageExportSettings.GlobalRelaySettings.SMTPPassword != nil &&
		*o.MessageExportSettings.GlobalRelaySettings.SMTPPassword != "" {
		*o.MessageExportSettings.GlobalRelaySettings.SMTPPassword = FakeSetting
	}

	if o.ServiceSettings.SplitKey != nil && *o.ServiceSettings.SplitKey != "" {
		*o.ServiceSettings.SplitKey = FakeSetting
	}

	if o.ServiceSettings.GoogleDeveloperKey != nil && *o.ServiceSettings.GoogleDeveloperKey != "" {
		*o.ServiceSettings.GoogleDeveloperKey = FakeSetting
	}

	if o.ServiceSettings.GiphySdkKey != nil && *o.ServiceSettings.GiphySdkKey != "" {
		*o.ServiceSettings.GiphySdkKey = FakeSetting
	}

	if o.CacheSettings.RedisPassword != nil && *o.CacheSettings.RedisPassword != "" {
		*o.CacheSettings.RedisPassword = FakeSetting
	}

	if o.TracingSettings.OTLPHeaders != nil && *o.TracingSettings.OTLPHeaders != "" {
		*o.TracingSettings.OTLPHeaders = FakeSetting
	}

	if o.AutoTranslationSettings.LibreTranslate != nil &&
		o.AutoTranslationSettings.LibreTranslate.APIKey != nil &&
		*o.AutoTranslationSettings.LibreTranslate.APIKey != "" {
		*o.AutoTranslationSettings.LibreTranslate.APIKey = FakeSetting
	}

	o.PluginSettings.Sanitize(pluginManifests)
}

// SanitizeDataSource redacts the username and password of a PostgreSQL connection URL
// while preserving the other connection parameters.
//
// Only the URL form of a connection string is supported, that is one prefixed with
// postgres:// or postgresql://. Any other value, including a keyword/value connection
// string, returns an empty string and an error, leaving it to the caller to decide what
// to report in its place. An empty dataSource returns an empty string and no error.
//
// Example:
//
//	"postgres://user:pass@host:5432/db" -> "postgres://****:****@host:5432/db"
func SanitizeDataSource(driverName, dataSource string) (string, error) {
	if dataSource == "" {
		return "", nil
	}

	if driverName != DatabaseDriverPostgres {
		return "", errors.New("invalid drivername: only postgres is supported")
	}

	// These are the prefixes the PostgreSQL driver itself uses to tell a connection
	// URL from a keyword/value connection string.
	if !strings.HasPrefix(dataSource, "postgres://") && !strings.HasPrefix(dataSource, "postgresql://") {
		return "", errors.New("invalid data source: only postgres connection URLs are supported")
	}

	// A password holding an unescaped '/', '?' or '#' ends the authority at that
	// character, so the '@' that separates the credentials from the host lands in
	// the path, query, or fragment. url.Parse keeps those parts, so the credentials
	// would survive redaction. The authority runs up to the first '/', '?' or '#';
	// if the '@' only appears past it, the credentials are not isolated and the
	// connection string cannot be partially redacted.
	rest := dataSource[strings.Index(dataSource, "://")+len("://"):]
	authority := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority = rest[:end]
	}
	if !strings.Contains(authority, "@") && strings.Contains(rest, "@") {
		return "", errors.New("invalid data source")
	}

	u, err := url.Parse(dataSource)
	if err != nil {
		return "", dataSourceParseError(err)
	}
	u.User = url.UserPassword(SanitizedPassword, SanitizedPassword)

	// Remove username and password from query string
	params := u.Query()
	params.Del("user")
	params.Del("password")
	u.RawQuery = params.Encode()

	// Unescape the URL to make it human-readable
	out, err := url.QueryUnescape(u.String())
	if err != nil {
		return "", dataSourceParseError(err)
	}
	return out, nil
}

// dataSourceParseError reports that a connection string could not be read as a URL
// without retaining any part of it. The description reported by [url.Parse] can quote
// the malformed input, credentials included, so it is never surfaced.
func dataSourceParseError(error) error {
	return errors.New("invalid data source")
}

type FilterTag struct {
	TagType string
	TagName string
}

type ConfigFilterOptions struct {
	GetConfigOptions
	TagFilters []FilterTag
}

type GetConfigOptions struct {
	RemoveMasked   bool
	RemoveDefaults bool
}

// FilterConfig returns a map[string]any representation of the configuration.
// Also, the function can filter the configuration by the options passed
// in the argument. The options are used to remove the default values, the masked
// values and to filter the configuration by the tags passed in the TagFilters.
func FilterConfig(cfg *Config, opts ConfigFilterOptions) (map[string]any, error) {
	if cfg == nil {
		return nil, nil
	}

	defaultCfg := &Config{}
	defaultCfg.SetDefaults()

	filteredCfg, err := cfg.StringMap()
	if err != nil {
		return nil, err
	}

	filteredDefaultCfg, err := defaultCfg.StringMap()
	if err != nil {
		return nil, err
	}

	for i := range opts.TagFilters {
		filteredCfg = configToMapFilteredByTag(filteredCfg, opts.TagFilters[i].TagType, opts.TagFilters[i].TagName)
		filteredDefaultCfg = configToMapFilteredByTag(filteredDefaultCfg, opts.TagFilters[i].TagType, opts.TagFilters[i].TagName)
	}

	if opts.RemoveDefaults {
		filteredCfg = stringMapDiff(filteredCfg, filteredDefaultCfg)
	}

	if opts.RemoveMasked {
		removeFakeSettings(filteredCfg)
	}

	// only apply this if we applied some filters
	// the alternative is to remove empty maps and slices during the filters
	// but having this in a separate step makes it easier to understand
	if opts.RemoveDefaults || opts.RemoveMasked || len(opts.TagFilters) > 0 {
		removeEmptyMapsAndSlices(filteredCfg)
	}

	return filteredCfg, nil
}

// configToMapFilteredByTag converts a struct into a map removing those fields that has the tag passed
// as argument
// t shall be either a Config struct value or a map[string]any
func configToMapFilteredByTag(t any, typeOfTag, filterTag string) map[string]any {
	switch t.(type) {
	case map[string]any:
		var tc *Config
		b, err := json.Marshal(t)
		if err != nil {
			// since this is an internal function, we can panic here
			// because it should never happen
			panic(err)
		}
		json.Unmarshal(b, &tc)
		t = *tc
	}

	return structToMapFilteredByTag(t, typeOfTag, filterTag)
}

func structToMapFilteredByTag(t any, typeOfTag, filterTag string) map[string]any {
	defer func() {
		if r := recover(); r != nil {
			mlog.Warn("Panicked in structToMapFilteredByTag. This should never happen.", mlog.Any("recover", r))
		}
	}()

	val := reflect.ValueOf(t)
	elemField := reflect.TypeOf(t)

	if val.Kind() != reflect.Struct {
		return nil
	}

	out := map[string]any{}

	for i := range val.NumField() {
		field := val.Field(i)

		structField := elemField.Field(i)
		tagPermissions := strings.Split(structField.Tag.Get(typeOfTag), ",")
		if isTagPresent(filterTag, tagPermissions) {
			continue
		}

		var value any

		switch field.Kind() {
		case reflect.Struct:
			value = structToMapFilteredByTag(field.Interface(), typeOfTag, filterTag)
		case reflect.Pointer:
			indirectType := field.Elem()
			if indirectType.Kind() == reflect.Struct {
				value = structToMapFilteredByTag(indirectType.Interface(), typeOfTag, filterTag)
			} else if indirectType.Kind() != reflect.Invalid {
				value = indirectType.Interface()
			}
		default:
			value = field.Interface()
		}

		out[val.Type().Field(i).Name] = value
	}

	return out
}

// removeEmptyMapsAndSlices removes all the empty maps and slices from a map
func removeEmptyMapsAndSlices(m map[string]any) {
	for k, v := range m {
		if v == nil {
			delete(m, k)
			continue
		}

		switch vt := v.(type) {
		case map[string]any:
			removeEmptyMapsAndSlices(vt)
			if len(vt) == 0 {
				delete(m, k)
			}
		case []any:
			if len(vt) == 0 {
				delete(m, k)
			}
		}
	}
}

// StringMap returns a map[string]any representation of the Config struct
func (o *Config) StringMap() (map[string]any, error) {
	b, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	err = json.Unmarshal(b, &result)
	if err != nil {
		return nil, err
	}

	return result, nil
}

// stringMapDiff returns the difference between two maps with string keys
func stringMapDiff(m1, m2 map[string]any) map[string]any {
	result := make(map[string]any)

	for k, v := range m1 {
		if _, ok := m2[k]; !ok {
			result[k] = v // ideally this should be never reached
		}

		if reflect.DeepEqual(v, m2[k]) {
			continue
		}

		switch v.(type) {
		case map[string]any:
			// this happens during the serialization of the struct to map
			// so we can safely assume that the type is not matching, there
			// is a difference in the values
			casted, ok := m2[k].(map[string]any)
			if !ok {
				result[k] = v
				continue
			}
			res := stringMapDiff(v.(map[string]any), casted)
			if len(res) > 0 {
				result[k] = res
			}
		default:
			result[k] = v
		}
	}

	return result
}

// removeFakeSettings removes all the fields that have the value of FakeSetting
// it's necessary to remove the fields that have been masked to be able to
// export the configuration (and make it importable)
func removeFakeSettings(m map[string]any) {
	for k, v := range m {
		switch vt := v.(type) {
		case map[string]any:
			removeFakeSettings(vt)
		case string:
			if v == FakeSetting {
				delete(m, k)
			}
		}
	}
}

func isTagPresent(tag string, tags []string) bool {
	for _, val := range tags {
		tagValue := strings.TrimSpace(val)
		if tagValue != "" && tagValue == tag {
			return true
		}
	}

	return false
}

func validatePositiveNumber[T ~int | ~int64](value T, setting string) *AppError {
	if value <= 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.positive_number.app_error", map[string]any{"Setting": setting}, "", http.StatusBadRequest)
	}
	return nil
}

func validateNonNegativeNumber[T ~int | ~int64](value T, setting string) *AppError {
	if value < 0 {
		return NewAppError("Config.IsValid", "model.config.is_valid.non_negative_number.app_error", map[string]any{"Setting": setting}, "", http.StatusBadRequest)
	}
	return nil
}

func isValidPortNumber(port int, allowZero bool) bool {
	if allowZero {
		return port >= 0 && port <= math.MaxUint16
	}
	return port > 0 && port <= math.MaxUint16
}

func isValidPortString(port string, allowZero bool) bool {
	portInt, err := strconv.Atoi(port)
	if err != nil {
		return false
	}
	return isValidPortNumber(portInt, allowZero)
}

func validatePort(port int, allowZero bool, setting string) *AppError {
	if !isValidPortNumber(port, allowZero) {
		return NewAppError("Config.IsValid", "model.config.is_valid.port.app_error", map[string]any{"Setting": setting}, "", http.StatusBadRequest)
	}
	return nil
}

func validatePortString(port string, allowZero bool, setting string) *AppError {
	if !isValidPortString(port, allowZero) {
		return NewAppError("Config.IsValid", "model.config.is_valid.port.app_error", map[string]any{"Setting": setting}, "", http.StatusBadRequest)
	}
	return nil
}

// Copied from https://golang.org/src/net/dnsclient.go#L119
func isDomainName(s string) bool {
	// See RFC 1035, RFC 3696.
	// Presentation format has dots before every label except the first, and the
	// terminal empty label is optional here because we assume fully-qualified
	// (absolute) input. We must therefore reserve space for the first and last
	// labels' length octets in wire format, where they are necessary and the
	// maximum total length is 255.
	// So our _effective_ maximum is 253, but 254 is not rejected if the last
	// character is a dot.
	l := len(s)
	if l == 0 || l > 254 || l == 254 && s[l-1] != '.' {
		return false
	}

	last := byte('.')
	ok := false // Ok once we've seen a letter.
	partlen := 0
	for i := range len(s) {
		c := s[i]
		switch {
		default:
			return false
		case 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_':
			ok = true
			partlen++
		case '0' <= c && c <= '9':
			// fine
			partlen++
		case c == '-':
			// Byte before dash cannot be dot.
			if last == '.' {
				return false
			}
			partlen++
		case c == '.':
			// Byte before dot cannot be dot, dash.
			if last == '.' || last == '-' {
				return false
			}
			if partlen > 63 || partlen == 0 {
				return false
			}
			partlen = 0
		}
		last = c
	}
	if last == '-' || partlen > 63 {
		return false
	}

	return ok
}

func isSafeLink(link *string) bool {
	if link != nil {
		if IsValidHTTPURL(*link) {
			return true
		} else if strings.HasPrefix(*link, "/") {
			return true
		}
		return false
	}

	return true
}
