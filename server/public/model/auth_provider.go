// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Who signs in with a provider.
const (
	AuthProviderUsedByUsers  = "users"
	AuthProviderUsedByGuests = "guests"
)

// BuiltInAuthProviderIds are the providers every server has. Each is the only
// built-in provider of its type, and its ID is the type's name.
var BuiltInAuthProviderIds = []string{
	SignInProviderEmail, SignInProviderLdap, SignInProviderSaml, SignInProviderOpenId,
	SignInProviderGitLab, SignInProviderGoogle, SignInProviderOffice365, SignInProviderMagicLink,
	SignInProviderPasskey,
}

// notAuthProviderIds create sessions without being providers.
var notAuthProviderIds = []string{
	SignInProviderIntune, SignInProviderCloud, SignInProviderPlugin, SignInProviderAccessToken, SignInProviderOAuthApp,
}

var (
	authProviderIdRegex = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
	// encryptedSecretRegex is the stored form the providersecrets package
	// writes: version, key ID and base64.
	encryptedSecretRegex = regexp.MustCompile(`^v[0-9]+:[0-9a-f]+:[A-Za-z0-9+/]+={0,2}$`)
)

func IsBuiltInAuthProviderId(id string) bool {
	return slices.Contains(BuiltInAuthProviderIds, id)
}

// IsValidAuthProviderId accepts a built-in ID, or up to 32 lowercase letters
// and digits, which is what OAuth routes and Sessions.ProviderId can hold.
func IsValidAuthProviderId(id string) bool {
	if slices.Contains(notAuthProviderIds, id) {
		return false
	}
	return IsBuiltInAuthProviderId(id) || authProviderIdRegex.MatchString(id)
}

// ProtectedSecrets maps a setting name to its encrypted value. It prints as
// the setting names only.
type ProtectedSecrets map[string]string

// Names returns the settings that have a secret, sorted.
func (s ProtectedSecrets) Names() []string {
	names := make([]string, 0, len(s))
	for name := range s {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (s ProtectedSecrets) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "["+strings.Join(s.Names(), " ")+"]")
}

// AuthProvider is one sign-in provider. Settings never holds a secret: those
// are encrypted in ProtectedSecrets, which never leaves the server.
type AuthProvider struct {
	Id               string             `json:"id"`
	Type             string             `json:"type"`
	Name             string             `json:"name"`
	Enabled          bool               `json:"enabled"`
	BuiltIn          bool               `json:"built_in"`
	EmailDomains     []string           `json:"email_domains"`
	MfaMapping       ProviderMfaMapping `json:"mfa_mapping"`
	Settings         json.RawMessage    `json:"settings"`
	ProtectedSecrets ProtectedSecrets   `json:"-"`
	UsedBy           string             `json:"used_by"`
	OnSignInPage     bool               `json:"on_sign_in_page"`
	DisplayOrder     int                `json:"display_order"`
	ButtonColor      string             `json:"button_color"`
	CreateAccounts   bool               `json:"create_accounts"`
	SessionPolicyId  string             `json:"session_policy_id"`
	CreateAt         int64              `json:"create_at"`
	UpdateAt         int64              `json:"update_at"`
}

// SetDefaults fills what is unset, so that empty lists are written and read as
// [] and not null.
func (p *AuthProvider) SetDefaults() {
	for _, list := range []*[]string{&p.EmailDomains, &p.MfaMapping.Acr, &p.MfaMapping.Amr, &p.MfaMapping.AuthnContext} {
		if *list == nil {
			*list = []string{}
		}
	}
	if len(p.Settings) == 0 {
		p.Settings = json.RawMessage("{}")
	}
	if p.ProtectedSecrets == nil {
		p.ProtectedSecrets = ProtectedSecrets{}
	}
	if p.UsedBy == "" {
		p.UsedBy = AuthProviderUsedByUsers
	}
}

// IsValid checks what holds for every stored provider. It does not limit the
// name or button color: values copied from config have no limit.
func (p *AuthProvider) IsValid() *AppError {
	if !IsValidAuthProviderId(p.Id) {
		return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.id.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !IsBuiltInAuthProviderId(p.Type) {
		return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.type.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if p.BuiltIn != IsBuiltInAuthProviderId(p.Id) || (p.BuiltIn && p.Id != p.Type) {
		return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.built_in.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	for i, domain := range p.EmailDomains {
		if !isDomainName(domain) || domain != strings.ToLower(domain) || strings.HasSuffix(domain, ".") || slices.Contains(p.EmailDomains[:i], domain) {
			return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.email_domains.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(p.Settings, &settings); err != nil || settings == nil {
		return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.settings.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	for name, value := range p.ProtectedSecrets {
		if _, inSettings := settings[name]; name == "" || inSettings || !encryptedSecretRegex.MatchString(value) {
			return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.protected_secrets.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	}
	if p.UsedBy != AuthProviderUsedByUsers && p.UsedBy != AuthProviderUsedByGuests {
		return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.used_by.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if p.SessionPolicyId != "" && !IsValidId(p.SessionPolicyId) {
		return NewAppError("AuthProvider.IsValid", "model.auth_provider.is_valid.session_policy_id.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	return nil
}

func (p *AuthProvider) Clone() *AuthProvider {
	c := *p
	c.EmailDomains = slices.Clone(p.EmailDomains)
	c.MfaMapping = ProviderMfaMapping{
		Acr:          slices.Clone(p.MfaMapping.Acr),
		Amr:          slices.Clone(p.MfaMapping.Amr),
		AuthnContext: slices.Clone(p.MfaMapping.AuthnContext),
	}
	c.Settings = slices.Clone(p.Settings)
	c.ProtectedSecrets = maps.Clone(p.ProtectedSecrets)
	return &c
}

// Auditable names the secrets that are set, without their values.
func (p *AuthProvider) Auditable() map[string]any {
	return map[string]any{
		"id":                p.Id,
		"type":              p.Type,
		"name":              p.Name,
		"enabled":           p.Enabled,
		"built_in":          p.BuiltIn,
		"email_domains":     p.EmailDomains,
		"mfa_mapping":       p.MfaMapping,
		"settings":          p.Settings,
		"protected_secrets": p.ProtectedSecrets.Names(),
		"used_by":           p.UsedBy,
		"on_sign_in_page":   p.OnSignInPage,
		"display_order":     p.DisplayOrder,
		"button_color":      p.ButtonColor,
		"create_accounts":   p.CreateAccounts,
		"session_policy_id": p.SessionPolicyId,
		"create_at":         p.CreateAt,
		"update_at":         p.UpdateAt,
	}
}
