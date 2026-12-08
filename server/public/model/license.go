// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	DayInSeconds      = 24 * 60 * 60
	DayInMilliseconds = DayInSeconds * 1000

	ExpiredLicenseError = "api.license.add_license.expired.app_error"
	InvalidLicenseError = "api.license.add_license.invalid.app_error"
	// WrongEnvironmentProductionLicenseError is returned when a production license is
	// uploaded to a server running in a test or development service environment.
	WrongEnvironmentProductionLicenseError = "api.license.add_license.wrong_environment_production.app_error"
	// WrongEnvironmentTestLicenseError is returned when a test or development license is
	// uploaded to a server running in a production service environment.
	WrongEnvironmentTestLicenseError = "api.license.add_license.wrong_environment_test.app_error"
	LicenseGracePeriod               = DayInMilliseconds * 10 //10 days
	LicenseRenewalLink               = "https://mattermost.com/renew/"

	LicenseShortSkuProfessional       = "professional"
	LicenseShortSkuEnterprise         = "enterprise"
	LicenseShortSkuEnterpriseAdvanced = "advanced"
	LicenseShortSkuMattermostEntry    = "entry"

	// Deprecated: Enterprise E10 is a retired SKU, replaced by Professional.
	LicenseShortSkuE10 = "E10"
	// Deprecated: Enterprise E20 is a retired SKU, replaced by Enterprise.
	LicenseShortSkuE20 = "E20"

	ProfessionalTier = 10
	EnterpriseTier   = 20

	EntryTier              = 30
	EnterpriseAdvancedTier = 30
)

var LicenseToLicenseTier = map[string]int{
	LicenseShortSkuProfessional:       ProfessionalTier,
	LicenseShortSkuEnterprise:         EnterpriseTier,
	LicenseShortSkuEnterpriseAdvanced: EnterpriseAdvancedTier,
	LicenseShortSkuMattermostEntry:    EntryTier,
}

// LicenseSkuDisplayName returns the product name of a license SKU as the webapp shows it, with
// " Gov" appended for a government license. An unknown SKU is returned as it is, and an empty
// one stays empty.
func LicenseSkuDisplayName(skuShortName string, isGovSku bool) string {
	name := skuShortName
	switch skuShortName {
	case LicenseShortSkuE20:
		name = "Enterprise E20"
	case LicenseShortSkuE10:
		name = "Enterprise E10"
	case LicenseShortSkuProfessional:
		name = "Professional"
	case "starter":
		name = "Starter"
	case LicenseShortSkuEnterprise:
		name = "Enterprise"
	case LicenseShortSkuMattermostEntry:
		name = "Entry"
	case LicenseShortSkuEnterpriseAdvanced:
		name = "Enterprise Advanced"
	}
	if isGovSku && name != "" {
		name += " Gov"
	}
	return name
}

const (
	LicenseUpForRenewalEmailSent = "LicenseUpForRenewalEmailSent"
)

var (
	trialDuration      = 30*(time.Hour*24) + (time.Hour * 8)                                            // 720 hours (30 days) + 8 hours is trial license duration
	adminTrialDuration = 30*(time.Hour*24) + (time.Hour * 23) + (time.Minute * 59) + (time.Second * 59) // 720 hours (30 days) + 23 hours, 59 mins and 59 seconds

	// a sanctioned trial's duration is either more than the upper bound,
	// or less than the lower bound
	sanctionedTrialDurationLowerBound = 31*(time.Hour*24) + (time.Hour * 23) + (time.Minute * 59) + (time.Second * 59) // 744 hours (31 days) + 23 hours, 59 mins and 59 seconds
	sanctionedTrialDurationUpperBound = 29*(time.Hour*24) + (time.Hour * 23) + (time.Minute * 59) + (time.Second * 59) // 696 hours (29 days) + 23 hours, 59 mins and 59 seconds
)

type LicenseRecord struct {
	Id       string `json:"id"`
	CreateAt int64  `json:"create_at"`
	Bytes    string `json:"-"`
}

type LicenseLimits struct {
	PostHistory         int64 `json:"post_history"`
	BoardCards          int64 `json:"board_cards"`
	PlaybookRuns        int64 `json:"playbook_runs"`
	CallDurationSeconds int64 `json:"call_duration"`
	AgentsPrompts       int64 `json:"agents_prompts"`
	PushNotifications   int64 `json:"push_notifications"`
}

type License struct {
	Id                  string    `json:"id"`
	IssuedAt            int64     `json:"issued_at"`
	StartsAt            int64     `json:"starts_at"`
	ExpiresAt           int64     `json:"expires_at"`
	Customer            *Customer `json:"customer"`
	Features            *Features `json:"features"`
	SkuName             string    `json:"sku_name"`
	SkuShortName        string    `json:"sku_short_name"`
	IsTrial             bool      `json:"is_trial"`
	IsGovSku            bool      `json:"is_gov_sku"`
	IsNonProduction     bool      `json:"is_non_production"`
	IsSeatCountEnforced bool      `json:"is_seat_count_enforced"`
	// ExtraUsers provides a grace mechanism that allows a configurable number of users
	// beyond the base license limit before restricting user creation. When nil, defaults to 0.
	// For example: 100 licensed users + 5 ExtraUsers = 105 total allowed users.
	ExtraUsers *int           `json:"extra_users"`
	SignupJWT  *string        `json:"signup_jwt"`
	Limits     *LicenseLimits `json:"limits"`
	// AddOns names products purchased alongside the license that are not part of
	// any SKU tier. Unrecognized names are ignored, so a license issued for a newer
	// add-on still validates here. Read it through HasAddOn.
	AddOns []string `json:"add_ons"`
}

func (l *License) IsMattermostEntry() bool {
	return l != nil && l.SkuShortName == LicenseShortSkuMattermostEntry
}

type Customer struct {
	Id      string `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Company string `json:"company"`
}

type TrialLicenseRequest struct {
	ServerID              string `json:"server_id"`
	Email                 string `json:"email"`
	Name                  string `json:"name"`
	SiteURL               string `json:"site_url"`
	SiteName              string `json:"site_name"`
	Users                 int    `json:"users"`
	TermsAccepted         bool   `json:"terms_accepted"`
	ReceiveEmailsAccepted bool   `json:"receive_emails_accepted"`
	ContactName           string `json:"contact_name"`
	ContactEmail          string `json:"contact_email"`
	CompanyName           string `json:"company_name"`
	CompanyCountry        string `json:"company_country"`
	CompanySize           string `json:"company_size"`
	ServerVersion         string `json:"server_version"`
}

// If any of the below fields are set, this is not a legacy request, and all fields should be validated
func (tlr *TrialLicenseRequest) IsLegacy() bool {
	return tlr.CompanyCountry == "" && tlr.CompanyName == "" && tlr.CompanySize == "" && tlr.ContactName == ""
}

func (tlr *TrialLicenseRequest) IsValid() bool {
	if !tlr.TermsAccepted {
		return false
	}

	if tlr.Email == "" {
		return false
	}

	if tlr.Users <= 0 {
		return false
	}

	if tlr.CompanyCountry == "" {
		return false
	}

	if tlr.CompanyName == "" {
		return false
	}

	if tlr.CompanySize == "" {
		return false
	}

	if tlr.ContactName == "" {
		return false
	}

	return true
}

type Features struct {
	Users                     *int  `json:"users" yaml:"users,omitempty"`
	LDAP                      *bool `json:"ldap" yaml:"ldap,omitempty"`
	LDAPGroups                *bool `json:"ldap_groups" yaml:"ldap_groups,omitempty"`
	MFA                       *bool `json:"mfa" yaml:"mfa,omitempty"`
	GoogleOAuth               *bool `json:"google_oauth" yaml:"google_oauth,omitempty"`
	Office365OAuth            *bool `json:"office365_oauth" yaml:"office365_oauth,omitempty"`
	OpenId                    *bool `json:"openid" yaml:"openid,omitempty"`
	Compliance                *bool `json:"compliance" yaml:"compliance,omitempty"`
	Cluster                   *bool `json:"cluster" yaml:"cluster,omitempty"`
	Metrics                   *bool `json:"metrics" yaml:"metrics,omitempty"`
	MHPNS                     *bool `json:"mhpns" yaml:"mhpns,omitempty"`
	SAML                      *bool `json:"saml" yaml:"saml,omitempty"`
	Elasticsearch             *bool `json:"elastic_search" yaml:"elastic_search,omitempty"`
	Announcement              *bool `json:"announcement" yaml:"announcement,omitempty"`
	ThemeManagement           *bool `json:"theme_management" yaml:"theme_management,omitempty"`
	EmailNotificationContents *bool `json:"email_notification_contents" yaml:"email_notification_contents,omitempty"`
	DataRetention             *bool `json:"data_retention" yaml:"data_retention,omitempty"`
	MessageExport             *bool `json:"message_export" yaml:"message_export,omitempty"`
	CustomPermissionsSchemes  *bool `json:"custom_permissions_schemes" yaml:"custom_permissions_schemes,omitempty"`
	CustomTermsOfService      *bool `json:"custom_terms_of_service" yaml:"custom_terms_of_service,omitempty"`
	GuestAccounts             *bool `json:"guest_accounts" yaml:"guest_accounts,omitempty"`
	GuestAccountsPermissions  *bool `json:"guest_accounts_permissions" yaml:"guest_accounts_permissions,omitempty"`
	IDLoadedPushNotifications *bool `json:"id_loaded" yaml:"id_loaded,omitempty"`
	LockTeammateNameDisplay   *bool `json:"lock_teammate_name_display" yaml:"lock_teammate_name_display,omitempty"`
	EnterprisePlugins         *bool `json:"enterprise_plugins" yaml:"enterprise_plugins,omitempty"`
	AdvancedLogging           *bool `json:"advanced_logging" yaml:"advanced_logging,omitempty"`
	Cloud                     *bool `json:"cloud" yaml:"cloud,omitempty"`
	SharedChannels            *bool `json:"shared_channels" yaml:"shared_channels,omitempty"`
	RemoteClusterService      *bool `json:"remote_cluster_service" yaml:"remote_cluster_service,omitempty"`
	OutgoingOAuthConnections  *bool `json:"outgoing_oauth_connections" yaml:"outgoing_oauth_connections,omitempty"`
	AutoTranslation           *bool `json:"auto_translation" yaml:"auto_translation,omitempty"`
	Entities                  *bool `json:"entities" yaml:"entities,omitempty"`

	// after we enabled more features we'll need to control them with this
	FutureFeatures *bool `json:"future_features" yaml:"future_features,omitempty"`
}

func (f *Features) ToMap() map[string]any {
	return map[string]any{
		"ldap":                        *f.LDAP,
		"ldap_groups":                 *f.LDAPGroups,
		"mfa":                         *f.MFA,
		"google":                      *f.GoogleOAuth,
		"office365":                   *f.Office365OAuth,
		"openid":                      *f.OpenId,
		"compliance":                  *f.Compliance,
		"cluster":                     *f.Cluster,
		"metrics":                     *f.Metrics,
		"mhpns":                       *f.MHPNS,
		"saml":                        *f.SAML,
		"elastic_search":              *f.Elasticsearch,
		"email_notification_contents": *f.EmailNotificationContents,
		"data_retention":              *f.DataRetention,
		"message_export":              *f.MessageExport,
		"custom_permissions_schemes":  *f.CustomPermissionsSchemes,
		"guest_accounts":              *f.GuestAccounts,
		"guest_accounts_permissions":  *f.GuestAccountsPermissions,
		"id_loaded":                   *f.IDLoadedPushNotifications,
		"lock_teammate_name_display":  *f.LockTeammateNameDisplay,
		"enterprise_plugins":          *f.EnterprisePlugins,
		"advanced_logging":            *f.AdvancedLogging,
		"cloud":                       *f.Cloud,
		"shared_channels":             *f.SharedChannels,
		"remote_cluster_service":      *f.RemoteClusterService,
		"future":                      *f.FutureFeatures,
		"outgoing_oauth_connections":  *f.OutgoingOAuthConnections,
		"entities":                    *f.Entities,
	}
}

func (f *Features) SetDefaults() {
	if f.FutureFeatures == nil {
		f.FutureFeatures = new(true)
	}

	if f.Users == nil {
		f.Users = new(0)
	}

	if f.LDAP == nil {
		f.LDAP = new(*f.FutureFeatures)
	}

	if f.LDAPGroups == nil {
		f.LDAPGroups = new(*f.FutureFeatures)
	}

	if f.MFA == nil {
		f.MFA = new(*f.FutureFeatures)
	}

	if f.GoogleOAuth == nil {
		f.GoogleOAuth = new(*f.FutureFeatures)
	}

	if f.Office365OAuth == nil {
		f.Office365OAuth = new(*f.FutureFeatures)
	}

	if f.OpenId == nil {
		f.OpenId = new(*f.FutureFeatures)
	}

	if f.Compliance == nil {
		f.Compliance = new(*f.FutureFeatures)
	}

	if f.Cluster == nil {
		f.Cluster = new(*f.FutureFeatures)
	}

	if f.Metrics == nil {
		f.Metrics = new(*f.FutureFeatures)
	}

	if f.MHPNS == nil {
		f.MHPNS = new(*f.FutureFeatures)
	}

	if f.SAML == nil {
		f.SAML = new(*f.FutureFeatures)
	}

	if f.Elasticsearch == nil {
		f.Elasticsearch = new(*f.FutureFeatures)
	}

	if f.Announcement == nil {
		f.Announcement = new(true)
	}

	if f.ThemeManagement == nil {
		f.ThemeManagement = new(true)
	}

	if f.EmailNotificationContents == nil {
		f.EmailNotificationContents = new(*f.FutureFeatures)
	}

	if f.DataRetention == nil {
		f.DataRetention = new(*f.FutureFeatures)
	}

	if f.MessageExport == nil {
		f.MessageExport = new(*f.FutureFeatures)
	}

	if f.CustomPermissionsSchemes == nil {
		f.CustomPermissionsSchemes = new(*f.FutureFeatures)
	}

	if f.GuestAccounts == nil {
		f.GuestAccounts = new(*f.FutureFeatures)
	}

	if f.GuestAccountsPermissions == nil {
		f.GuestAccountsPermissions = new(*f.FutureFeatures)
	}

	if f.CustomTermsOfService == nil {
		f.CustomTermsOfService = new(*f.FutureFeatures)
	}

	if f.IDLoadedPushNotifications == nil {
		f.IDLoadedPushNotifications = new(*f.FutureFeatures)
	}

	if f.LockTeammateNameDisplay == nil {
		f.LockTeammateNameDisplay = new(*f.FutureFeatures)
	}

	if f.EnterprisePlugins == nil {
		f.EnterprisePlugins = new(*f.FutureFeatures)
	}

	if f.AdvancedLogging == nil {
		f.AdvancedLogging = new(*f.FutureFeatures)
	}

	if f.Cloud == nil {
		f.Cloud = new(false)
	}

	if f.SharedChannels == nil {
		f.SharedChannels = new(*f.FutureFeatures)
	}

	if f.RemoteClusterService == nil {
		f.RemoteClusterService = new(*f.FutureFeatures)
	}

	if f.OutgoingOAuthConnections == nil {
		f.OutgoingOAuthConnections = new(*f.FutureFeatures)
	}

	if f.Entities == nil {
		f.Entities = new(*f.FutureFeatures)
	}
}

func (l *License) IsExpired() bool {
	return l.ExpiresAt < GetMillis()
}

func (l *License) IsPastGracePeriod() bool {
	timeDiff := GetMillis() - l.ExpiresAt
	return timeDiff > LicenseGracePeriod
}

func (l *License) IsWithinExpirationPeriod() bool {
	days := l.DaysToExpiration()
	return days <= 60 && days >= 58
}

func (l *License) DaysToExpiration() int {
	dif := l.ExpiresAt - GetMillis()
	d, _ := time.ParseDuration(fmt.Sprint(dif) + "ms")
	days := d.Hours() / 24
	return int(days)
}

func (l *License) IsStarted() bool {
	return l.StartsAt < GetMillis()
}

// Cloud preview is a cloud license, that is also a trial, and the difference between the start and end date is exactly 1 hour.
func (l *License) IsCloudPreview() bool {
	return l.IsCloud() && l.IsTrialLicense() && l.ExpiresAt-l.StartsAt == 1*time.Hour.Milliseconds()
}

func (l *License) IsCloud() bool {
	return l != nil && l.Features != nil && l.Features.Cloud != nil && *l.Features.Cloud
}

func (l *License) IsTrialLicense() bool {
	return l.IsTrial || (l.ExpiresAt-l.StartsAt) == trialDuration.Milliseconds() || (l.ExpiresAt-l.StartsAt) == adminTrialDuration.Milliseconds()
}

func (l *License) IsSanctionedTrial() bool {
	duration := l.ExpiresAt - l.StartsAt

	return l.IsTrialLicense() &&
		(duration >= sanctionedTrialDurationLowerBound.Milliseconds() || duration <= sanctionedTrialDurationUpperBound.Milliseconds())
}

func (l *License) HasEnterpriseMarketplacePlugins() bool {
	return *l.Features.EnterprisePlugins ||
		l.SkuShortName == LicenseShortSkuE20 ||
		MinimumProfessionalLicense(l)
}

func (l *License) HasRemoteClusterService() bool {
	if l == nil {
		return false
	}

	// If SharedChannels is enabled then RemoteClusterService must be enabled.
	if l.HasSharedChannels() {
		return true
	}

	return (l.Features != nil && l.Features.RemoteClusterService != nil && *l.Features.RemoteClusterService) ||
		MinimumProfessionalLicense(l)
}

func (l *License) HasSharedChannels() bool {
	if l == nil {
		return false
	}

	return (l.Features != nil && l.Features.SharedChannels != nil && *l.Features.SharedChannels) ||
		MinimumProfessionalLicense(l)
}

// HasMHPNS reports whether the license grants access to the Mattermost hosted push notification service.
func (l *License) HasMHPNS() bool {
	return l != nil && l.Features != nil && l.Features.MHPNS != nil && *l.Features.MHPNS
}

// HasAdvancedLogging reports whether the license allows advanced log and audit targets.
func (l *License) HasAdvancedLogging() bool {
	return l != nil && l.Features != nil && l.Features.AdvancedLogging != nil && *l.Features.AdvancedLogging
}

// HasAddOn reports whether the license grants the named add-on. Unlike the
// SKU-derived helpers above, this deliberately has no minimum-license fallback:
// an add-on is bought separately from the tier.
func (l *License) HasAddOn(addOn string) bool {
	if l == nil {
		return false
	}

	return slices.ContainsFunc(l.AddOns, func(a string) bool {
		return strings.EqualFold(a, addOn)
	})
}

// NewTestLicense returns a license that expires in the future and has the given features.
func NewTestLicense(features ...string) *License {
	ret := &License{
		ExpiresAt: GetMillis() + 90*DayInMilliseconds,
		Customer: &Customer{
			Id:      "some ID",
			Email:   "admin@example.com",
			Name:    "Main Contact Person",
			Company: "My awesome Company",
		},
		Features: &Features{},
	}
	ret.Features.SetDefaults()

	featureMap := map[string]bool{}
	for _, feature := range features {
		featureMap[feature] = true
	}
	featureJson, _ := json.Marshal(featureMap)
	json.Unmarshal(featureJson, &ret.Features)

	return ret
}

// NewTestLicense returns a license that expires in the future and set as false the given features.
func NewTestLicenseWithFalseDefaults(features ...string) *License {
	ret := &License{
		ExpiresAt: GetMillis() + 90*DayInMilliseconds,
		Customer:  &Customer{},
		Features:  &Features{},
	}
	ret.Features.SetDefaults()

	featureMap := map[string]bool{}
	for _, feature := range features {
		featureMap[feature] = false
	}
	featureJson, _ := json.Marshal(featureMap)
	json.Unmarshal(featureJson, &ret.Features)

	return ret
}

// NewTestLicenseWithAddOns returns a test license granting the given add-ons.
func NewTestLicenseWithAddOns(addOns ...string) *License {
	ret := NewTestLicense()
	ret.AddOns = addOns
	return ret
}

func NewTestLicenseSKU(skuShortName string, features ...string) *License {
	lic := NewTestLicense(features...)
	lic.SkuShortName = skuShortName
	return lic
}

func (lr *LicenseRecord) IsValid() *AppError {
	if !IsValidId(lr.Id) {
		return NewAppError("LicenseRecord.IsValid", "model.license_record.is_valid.id.app_error", nil, "", http.StatusBadRequest)
	}

	if lr.CreateAt == 0 {
		return NewAppError("LicenseRecord.IsValid", "model.license_record.is_valid.create_at.app_error", nil, "", http.StatusBadRequest)
	}

	if lr.Bytes == "" || len(lr.Bytes) > 10000 {
		return NewAppError("LicenseRecord.IsValid", "model.license_record.is_valid.bytes.app_error", nil, "", http.StatusBadRequest)
	}

	return nil
}

func (lr *LicenseRecord) PreSave() {
	lr.CreateAt = GetMillis()
}

// MinimumProfessionalLicense returns true if the provided license is at least a professional license.
// Higher tier licenses also satisfy the condition.
func MinimumProfessionalLicense(license *License) bool {
	return license != nil && LicenseToLicenseTier[license.SkuShortName] >= ProfessionalTier
}

// MinimumEnterpriseLicense returns true if the provided license is at least a enterprise license.
// Higher tier licenses also satisfy the condition.
func MinimumEnterpriseLicense(license *License) bool {
	return license != nil && LicenseToLicenseTier[license.SkuShortName] >= EnterpriseTier
}

// MinimumEnterpriseAdvancedLicense returns true if the provided license is at least an Enterprise Advanced license.
func MinimumEnterpriseAdvancedLicense(license *License) bool {
	return license != nil && LicenseToLicenseTier[license.SkuShortName] >= EnterpriseAdvancedTier
}

// IsEnterpriseAdvancedExcludingEntry returns true for an Enterprise Advanced
// license. Unlike MinimumEnterpriseAdvancedLicense it is false for Entry, which
// shares the Enterprise Advanced tier but provides only what Enterprise
// provides to authentication policies and every other new Enterprise Advanced
// check.
func IsEnterpriseAdvancedExcludingEntry(license *License) bool {
	return MinimumEnterpriseAdvancedLicense(license) && !license.IsMattermostEntry()
}

// AuthenticationPoliciesLicensed returns true when the license provides
// authentication policies and the Emergency access policy: Enterprise, Entry
// and Enterprise Advanced.
func AuthenticationPoliciesLicensed(license *License) bool {
	return MinimumEnterpriseLicense(license)
}
