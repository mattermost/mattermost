// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

type WorkloadIssuerTemplate string

const (
	WorkloadIssuerTemplateGenericOIDC   WorkloadIssuerTemplate = "generic_oidc"
	WorkloadIssuerTemplateGitHubActions WorkloadIssuerTemplate = "github_actions"
	WorkloadIssuerTemplateEntraID       WorkloadIssuerTemplate = "entra_id"
	WorkloadIssuerTemplateGitLabCI      WorkloadIssuerTemplate = "gitlab_ci"
	WorkloadIssuerTemplateKubernetes    WorkloadIssuerTemplate = "kubernetes"
)

type WorkloadKeySourceType string

const (
	WorkloadKeySourceDiscovery WorkloadKeySourceType = "discovery"
	WorkloadKeySourceJWKSURL   WorkloadKeySourceType = "jwks_url"
	WorkloadKeySourceUploaded  WorkloadKeySourceType = "uploaded"
)

type WorkloadIssuer struct {
	ID              string                   `json:"id" db:"id"`
	Name            string                   `json:"name" db:"name"`
	Template        WorkloadIssuerTemplate   `json:"template" db:"template"`
	IssuerURL       string                   `json:"issuer_url" db:"issuer_url"`
	KeySourceType   WorkloadKeySourceType    `json:"key_source_type" db:"key_source_type"`
	JWKSURL         string                   `json:"jwks_url,omitempty" db:"jwks_url"`
	UploadedJWKS    string                   `json:"uploaded_jwks,omitempty" db:"uploaded_jwks"`
	AllowedAlgs     []string                 `json:"allowed_algs" db:"-"`
	DefaultAudience string                   `json:"default_audience" db:"default_audience"`
	Constraints     []WorkloadClaimCondition `json:"constraints,omitempty" db:"-"`
	Enabled         bool                     `json:"enabled" db:"enabled"`
	LastTestedAt    int64                    `json:"last_tested_at" db:"last_tested_at"`
	LastTestError   string                   `json:"last_test_error,omitempty" db:"last_test_error"`
	CreatedBy       string                   `json:"created_by" db:"created_by"`
	CreatedAt       int64                    `json:"created_at" db:"created_at"`
	UpdatedAt       int64                    `json:"updated_at" db:"updated_at"`
}

type WorkloadIdentityStatus string

const (
	WorkloadIdentityStatusActive    WorkloadIdentityStatus = "active"
	WorkloadIdentityStatusDegraded  WorkloadIdentityStatus = "degraded"
	WorkloadIdentityStatusSuspended WorkloadIdentityStatus = "suspended"
	WorkloadIdentityStatusDisabled  WorkloadIdentityStatus = "disabled"
)

type WorkloadIdentity struct {
	ID                  string                 `json:"id" db:"id"`
	Name                string                 `json:"name" db:"name"`
	Description         string                 `json:"description" db:"description"`
	Status              WorkloadIdentityStatus `json:"status" db:"status"`
	StatusReason        string                 `json:"status_reason,omitempty" db:"status_reason"`
	DegradedSince       int64                  `json:"degraded_since,omitempty" db:"degraded_since"`
	SuspendedByAdmin    bool                   `json:"suspended_by_admin" db:"suspended_by_admin"`
	BotUserID           string                 `json:"bot_user_id,omitempty" db:"bot_user_id"`
	Labels              []string               `json:"labels" db:"-"`
	ExpiresAt           int64                  `json:"expires_at,omitempty" db:"expires_at"`
	TokensRevokedBefore int64                  `json:"tokens_revoked_before,omitempty" db:"tokens_revoked_before"`
	CreatedBy           string                 `json:"created_by" db:"created_by"`
	CreatedAt           int64                  `json:"created_at" db:"created_at"`
	UpdatedAt           int64                  `json:"updated_at" db:"updated_at"`
	LastAuthenticated   int64                  `json:"last_authenticated" db:"last_authenticated"`
}

type WorkloadOwner struct {
	IdentityID string `json:"identity_id" db:"identity_id"`
	UserID     string `json:"user_id" db:"user_id"`
	AddedBy    string `json:"added_by" db:"added_by"`
	AddedAt    int64  `json:"added_at" db:"added_at"`
}

type WorkloadAuthMethodType string

const (
	WorkloadAuthMethodOIDCFederation    WorkloadAuthMethodType = "oidc_federation"
	WorkloadAuthMethodClientCredentials WorkloadAuthMethodType = "client_credentials"
	WorkloadAuthMethodStaticToken       WorkloadAuthMethodType = "static_token"
	WorkloadAuthMethodWebhookSecret     WorkloadAuthMethodType = "webhook_secret"
)

type WorkloadSubjectMatchType string

const (
	WorkloadSubjectMatchExact   WorkloadSubjectMatchType = "exact"
	WorkloadSubjectMatchPattern WorkloadSubjectMatchType = "pattern"
)

type WorkloadAudienceMatchType string

const (
	WorkloadAudienceMatchExact   WorkloadAudienceMatchType = "exact"
	WorkloadAudienceMatchPattern WorkloadAudienceMatchType = "pattern"
)

type WorkloadClaimOperator string

const (
	WorkloadClaimOpEquals  WorkloadClaimOperator = "equals"
	WorkloadClaimOpIn      WorkloadClaimOperator = "in"
	WorkloadClaimOpMatches WorkloadClaimOperator = "matches"
)

type WorkloadClaimCondition struct {
	Claim    string                `json:"claim"`
	Operator WorkloadClaimOperator `json:"operator"`
	Values   []string              `json:"values"`
}

type WorkloadOIDCMethodConfig struct {
	IssuerID        string                    `json:"issuer_id"`
	SubjectMatch    WorkloadSubjectMatchType  `json:"subject_match"`
	SubjectValue    string                    `json:"subject_value"`
	Audience        string                    `json:"audience"`
	Audiences       []string                  `json:"audiences,omitempty"`
	AudienceMatch   WorkloadAudienceMatchType `json:"audience_match,omitempty"`
	ClaimConditions []WorkloadClaimCondition  `json:"claim_conditions,omitempty"`
	PinClaims       []string                  `json:"pin_claims,omitempty"`
	PinnedIDs       map[string]string         `json:"pinned_ids,omitempty"`
	TemplateParams  map[string]string         `json:"template_params,omitempty"`
}

// AllowedAudiences returns the configured audiences, falling back to the legacy single Audience field.
func (c *WorkloadOIDCMethodConfig) AllowedAudiences() []string {
	if c == nil {
		return nil
	}
	if len(c.Audiences) > 0 {
		return c.Audiences
	}
	if c.Audience != "" {
		return []string{c.Audience}
	}
	return nil
}

type WorkloadStaticTokenConfig struct {
	SourceKind string `json:"source_kind"` // "bot_token", "webhook", "weave_token"
	Reference  string `json:"reference"`
	TokenID    string `json:"token_id,omitempty"`
}

// WorkloadClientCredentialsConfig stores a client_id + hashed client_secret credential with optional overlap rotation.
// Secret hashes are intentionally excluded from API JSON serialization.
type WorkloadClientCredentialsConfig struct {
	ClientID                string `json:"client_id"`
	SecretPrefix            string `json:"secret_prefix,omitempty"`
	SecretHash              string `json:"-"`
	PreviousSecretHash      string `json:"-"`
	PreviousSecretExpiresAt int64  `json:"previous_secret_expires_at,omitempty"`
}

type WorkloadAuthMethod struct {
	ID                      string                           `json:"id" db:"id"`
	IdentityID              string                           `json:"identity_id" db:"identity_id"`
	Type                    WorkloadAuthMethodType           `json:"type" db:"type"`
	Name                    string                           `json:"name" db:"name"`
	Enabled                 bool                             `json:"enabled" db:"enabled"`
	ExpiresAt               int64                            `json:"expires_at,omitempty" db:"expires_at"`
	CreatedBy               string                           `json:"created_by" db:"created_by"`
	CreatedAt               int64                            `json:"created_at" db:"created_at"`
	UpdatedAt               int64                            `json:"updated_at" db:"updated_at"`
	LastUsedAt              int64                            `json:"last_used_at" db:"last_used_at"`
	LastAddress             string                           `json:"last_address,omitempty" db:"last_address"`
	LastError               string                           `json:"last_error,omitempty" db:"last_error"`
	UseCount                int64                            `json:"use_count" db:"use_count"`
	OIDCConfig              *WorkloadOIDCMethodConfig        `json:"oidc_config,omitempty" db:"-"`
	StaticConfig            *WorkloadStaticTokenConfig       `json:"static_config,omitempty" db:"-"`
	ClientCredentialsConfig *WorkloadClientCredentialsConfig `json:"client_credentials_config,omitempty" db:"-"`
}

type TargetKind string

const (
	TargetKindIncomingWebhook TargetKind = "incoming_webhook"
	TargetKindBotLogin        TargetKind = "bot_login"
	TargetKindPluginTrigger   TargetKind = "plugin_trigger"
)

type WorkloadTargetConstraints struct {
	AllowedMethodTypes   []WorkloadAuthMethodType `json:"allowed_method_types,omitempty"`
	MaxTokenLifetimeSecs int                      `json:"max_token_lifetime_secs,omitempty"`
	ActAsBot             bool                     `json:"act_as_bot,omitempty"`
	AllowedChannelIDs    []string                 `json:"allowed_channel_ids,omitempty"`
}

func (k TargetKind) Valid() bool {
	switch k {
	case TargetKindIncomingWebhook, TargetKindBotLogin, TargetKindPluginTrigger:
		return true
	}
	return false
}

// MaskTargetRef hides secret target references such as incoming webhook IDs in views and activity logs.
func MaskTargetRef(kind TargetKind, ref string) string {
	if kind != TargetKindIncomingWebhook {
		return ref
	}
	if len(ref) <= 8 {
		return "••••"
	}
	return ref[:4] + "…" + ref[len(ref)-4:]
}

type WorkloadTargetBinding struct {
	ID                  string                    `json:"id" db:"id"`
	IdentityID          string                    `json:"identity_id" db:"identity_id"`
	Kind                TargetKind                `json:"kind" db:"kind"`
	TargetRef           string                    `json:"target_ref" db:"target_ref"`
	PluginID            string                    `json:"plugin_id,omitempty" db:"plugin_id"`
	DisplayName         string                    `json:"display_name,omitempty" db:"display_name"`
	Constraints         WorkloadTargetConstraints `json:"constraints" db:"-"`
	Enabled             bool                      `json:"enabled" db:"enabled"`
	CreatedBy           string                    `json:"created_by" db:"created_by"`
	CreatedAt           int64                     `json:"created_at" db:"created_at"`
	UpdatedAt           int64                     `json:"updated_at" db:"updated_at"`
	LegacyLastUsedAt    int64                     `json:"legacy_last_used_at,omitempty" db:"legacy_last_used_at"`
	FederatedLastUsedAt int64                     `json:"federated_last_used_at,omitempty" db:"federated_last_used_at"`
	LegacyURLActive     bool                      `json:"legacy_url_active,omitempty" db:"-"`
}

// WorkloadIdentitySummary is an optional read-only summary attached to Bot and IncomingWebhook responses
// when the object is linked to a WorkloadIdentity.
type WorkloadIdentitySummary struct {
	IdentityID   string                   `json:"identity_id"`
	IdentityName string                   `json:"identity_name"`
	Status       WorkloadIdentityStatus   `json:"status"`
	AuthMethods  []WorkloadAuthMethodType `json:"auth_methods,omitempty"`
	BindingID    string                   `json:"binding_id,omitempty"`
	Enforced     bool                     `json:"enforced"`
}

type WorkloadPolicyMode string

const (
	WorkloadPolicyModeEnforce    WorkloadPolicyMode = "enforce"
	WorkloadPolicyModeReportOnly WorkloadPolicyMode = "report_only"
	WorkloadPolicyModeOff        WorkloadPolicyMode = "off"
)

type WorkloadPolicySelector struct {
	All         bool         `json:"all"`
	Labels      []string     `json:"labels,omitempty"`
	OwnerGroups []string     `json:"owner_groups,omitempty"`
	TargetKinds []TargetKind `json:"target_kinds,omitempty"`
}

type WorkloadStaticCredentialRules struct {
	MaxAgeDays     int  `json:"max_age_days,omitempty"`
	ExpiryRequired bool `json:"expiry_required"`
}

type WorkloadTokenRules struct {
	DefaultLifetimeSecs           int  `json:"default_lifetime_secs"`
	MaxLifetimeSecs               int  `json:"max_lifetime_secs"`
	MaxConcurrentTokens           int  `json:"max_concurrent_tokens,omitempty"`
	ExchangeRequired              bool `json:"exchange_required"`
	RequireSingleUseWebhookTokens bool `json:"require_single_use_webhook_tokens,omitempty"`
}

type WorkloadOwnerRules struct {
	MinOwners       int     `json:"min_owners"`
	GracePeriodDays float64 `json:"grace_period_days"`
}

type WorkloadPolicy struct {
	ID                 string                        `json:"id" db:"id"`
	Name               string                        `json:"name" db:"name"`
	Description        string                        `json:"description,omitempty" db:"description"`
	Position           int                           `json:"position" db:"position"`
	Mode               WorkloadPolicyMode            `json:"mode" db:"mode"`
	BuiltIn            bool                          `json:"built_in" db:"built_in"`
	AppliesTo          WorkloadPolicySelector        `json:"applies_to" db:"-"`
	AllowedMethodTypes []WorkloadAuthMethodType      `json:"allowed_method_types" db:"-"`
	AllowedIssuerIDs   []string                      `json:"allowed_issuer_ids,omitempty" db:"-"`
	AllowedCIDRs       []string                      `json:"allowed_cidrs,omitempty" db:"-"`
	StaticRules        WorkloadStaticCredentialRules `json:"static_rules" db:"-"`
	TokenRules         WorkloadTokenRules            `json:"token_rules" db:"-"`
	OwnerRules         WorkloadOwnerRules            `json:"owner_rules" db:"-"`
	AllowedTargetKinds []TargetKind                  `json:"allowed_target_kinds" db:"-"`
	CreatedBy          string                        `json:"created_by" db:"created_by"`
	CreatedAt          int64                         `json:"created_at" db:"created_at"`
	UpdatedAt          int64                         `json:"updated_at" db:"updated_at"`
}

type WorkloadIssuedToken struct {
	ID              string `json:"id" db:"id"`
	IdentityID      string `json:"identity_id" db:"identity_id"`
	MethodID        string `json:"method_id" db:"method_id"`
	TargetBindingID string `json:"target_binding_id" db:"target_binding_id"`
	ExternalTokenID string `json:"external_token_id" db:"external_token_id"`
	BotUserID       string `json:"bot_user_id" db:"bot_user_id"`
	IssuedAt        int64  `json:"issued_at" db:"issued_at"`
	ExpiresAt       int64  `json:"expires_at" db:"expires_at"`
	RevokedAt       int64  `json:"revoked_at,omitempty" db:"revoked_at"`
}

type WorkloadActivityResult string

const (
	WorkloadActivityResultAllowed WorkloadActivityResult = "allowed"
	WorkloadActivityResultRefused WorkloadActivityResult = "refused"
)

type WorkloadActivityEvent struct {
	ID               string                 `json:"id" db:"id"`
	Timestamp        int64                  `json:"timestamp" db:"timestamp"`
	IdentityID       string                 `json:"identity_id,omitempty" db:"identity_id"`
	IdentityName     string                 `json:"identity_name,omitempty" db:"identity_name"`
	MethodID         string                 `json:"method_id,omitempty" db:"method_id"`
	MethodName       string                 `json:"method_name,omitempty" db:"method_name"`
	IssuerID         string                 `json:"issuer_id,omitempty" db:"issuer_id"`
	IssuerName       string                 `json:"issuer_name,omitempty" db:"issuer_name"`
	SubjectTruncated string                 `json:"subject_truncated,omitempty" db:"subject_truncated"`
	TargetKind       TargetKind             `json:"target_kind,omitempty" db:"target_kind"`
	TargetRef        string                 `json:"target_ref,omitempty" db:"target_ref"`
	Result           WorkloadActivityResult `json:"result" db:"result"`
	Reason           string                 `json:"reason,omitempty" db:"reason"`
	PolicyID         string                 `json:"policy_id,omitempty" db:"policy_id"`
	PolicyName       string                 `json:"policy_name,omitempty" db:"policy_name"`
	Address          string                 `json:"address,omitempty" db:"address"`
	Count            int64                  `json:"count" db:"count"`
	ReportOnlyResult string                 `json:"report_only_result,omitempty" db:"report_only_result"`
	ReportOnlyReason string                 `json:"report_only_reason,omitempty" db:"report_only_reason"`
}

type WorkloadActivityFilter struct {
	IdentityID string
	IssuerID   string
	Result     WorkloadActivityResult
	ReportOnly bool
	Limit      int
	Offset     int
}

func TruncateWorkloadSubject(sub string) string {
	const maxLen = 64
	runes := []rune(sub)
	if len(runes) <= maxLen {
		return sub
	}
	return string(runes[:maxLen-1]) + "…"
}

// WorkloadMinTokenLifetimeSecs is the shortest lifetime, in seconds, a workload policy may set for issued tokens.
const WorkloadMinTokenLifetimeSecs = 15

// WorkloadOIDCCheck is one step of a dry-run trust evaluation.
type WorkloadOIDCCheck struct {
	Key      string   `json:"key,omitempty"`
	Name     string   `json:"name"`
	Result   string   `json:"result"`
	Detail   string   `json:"detail"`
	Expected []string `json:"expected,omitempty"`
	Actual   []string `json:"actual,omitempty"`
}
