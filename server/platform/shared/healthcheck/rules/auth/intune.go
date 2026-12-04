// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package auth

import (
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

func init() {
	healthcheck.Register(intuneSamlNoIDAttribute, intuneSamlIDNotObjectID, intuneLdapIDNotAADObjectID)
}

const intuneDocsURL = "https://docs.mattermost.com/deployment-guide/mobile/configure-microsoft-intune-mam.html"

var (
	// Substrings of the claim names that carry the Entra ID object ID, such as .../identity/claims/objectidentifier.
	intuneObjectIDClaims = []string{"objectid", "oid"}
	// The Entra ID Domain Services attributes that store the object ID; objectGUID holds a different value.
	intuneAADObjectIDAttributes = []string{"msds-aadobjectid", "msds-azureadobjectid"}
)

var intuneSamlNoIDAttribute = healthcheck.Rule{
	Code:           "INTUNE_SAML_NO_ID_ATTRIBUTE",
	Area:           model.AreaAuth,
	Severity:       healthcheck.SeverityCritical,
	TitleID:        healthcheck.TranslationId("health.rule.intune_saml_no_id_attribute.title"),
	RemediationID:  healthcheck.TranslationId("health.rule.intune_saml_no_id_attribute.remediation"),
	DocsURL:        intuneDocsURL,
	ConsolePath:    samlConsolePath,
	Surface:        healthcheck.SurfaceProduct,
	Volatility:     healthcheck.VolatilityStable,
	AppliesToCloud: true,
	Subject:        samlIDSubject,
	Eval:           intuneSamlRule(evalIntuneSamlNoIDAttribute),
}

var intuneSamlIDNotObjectID = healthcheck.Rule{
	Code:           "INTUNE_SAML_ID_NOT_OBJECT_ID",
	Area:           model.AreaAuth,
	Severity:       healthcheck.SeverityWarning,
	TitleID:        healthcheck.TranslationId("health.rule.intune_saml_id_not_object_id.title"),
	RemediationID:  healthcheck.TranslationId("health.rule.intune_saml_id_not_object_id.remediation"),
	DocsURL:        intuneDocsURL,
	ConsolePath:    samlConsolePath,
	Surface:        healthcheck.SurfaceProduct,
	Volatility:     healthcheck.VolatilityStable,
	AppliesToCloud: true,
	Subject:        samlIDSubject,
	Eval:           intuneSamlRule(evalIntuneSamlIDNotObjectID),
}

var intuneLdapIDNotAADObjectID = healthcheck.Rule{
	Code:           "INTUNE_LDAP_ID_NOT_AAD_OBJECT_ID",
	Area:           model.AreaAuth,
	Severity:       healthcheck.SeverityWarning,
	TitleID:        healthcheck.TranslationId("health.rule.intune_ldap_id_not_aad_object_id.title"),
	RemediationID:  healthcheck.TranslationId("health.rule.intune_ldap_id_not_aad_object_id.remediation"),
	DocsURL:        intuneDocsURL,
	ConsolePath:    ldapConsolePath,
	Surface:        healthcheck.SurfaceProduct,
	Volatility:     healthcheck.VolatilityStable,
	AppliesToCloud: true,
	Subject:        "LdapSettings.IdAttribute",
	Eval:           intuneSamlRule(evalIntuneLdapIDNotAADObjectID),
}

// intuneSamlRule runs check only while Intune MAM signs in through SAML, as IntuneInterface.IsConfigured
// requires. The license tier is read after the config so a server without Intune stays resolved in packets
// without license data.
func intuneSamlRule(check func(*healthcheck.Snapshot) healthcheck.Result) func(*healthcheck.Snapshot) []healthcheck.Result {
	return samlRule(func(s *healthcheck.Snapshot) healthcheck.Result {
		enabled, ok := intuneSamlEnabled(s)
		switch {
		case !ok:
			return unknownConfig()
		case !enabled:
			return healthcheck.Resolved()
		}

		license, ok := s.License()
		switch {
		case !ok:
			return healthcheck.Unknown(healthcheck.ReasonLicenseUnavailable)
		case !license.MinimumEnterpriseAdvanced():
			return healthcheck.Resolved()
		default:
			return check(s)
		}
	})
}

func intuneSamlEnabled(s *healthcheck.Snapshot) (bool, bool) {
	enable, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.IntuneSettings.Enable })
	if !ok || !enable {
		return false, ok
	}

	authService, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.IntuneSettings.AuthService })
	return authService == model.UserAuthServiceSaml, ok
}

func evalIntuneSamlNoIDAttribute(s *healthcheck.Snapshot) healthcheck.Result {
	attribute, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.SamlSettings.IdAttribute })
	switch {
	case !ok:
		return unknownConfig()
	case attribute == "":
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.intune_saml_no_id_attribute.message"))
	default:
		return healthcheck.Resolved()
	}
}

// An empty IdAttribute is INTUNE_SAML_NO_ID_ATTRIBUTE's finding.
func evalIntuneSamlIDNotObjectID(s *healthcheck.Snapshot) healthcheck.Result {
	attribute, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.SamlSettings.IdAttribute })
	switch {
	case !ok:
		return unknownConfig()
	case attribute == "" || slices.ContainsFunc(intuneObjectIDClaims, func(claim string) bool {
		return strings.Contains(strings.ToLower(attribute), claim)
	}):
		return healthcheck.Resolved()
	default:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.intune_saml_id_not_object_id.message")).WithDetail("attribute", attribute)
	}
}

// SAML only reads LdapSettings.IdAttribute while it syncs with LDAP.
func evalIntuneLdapIDNotAADObjectID(s *healthcheck.Snapshot) healthcheck.Result {
	sync, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.SamlSettings.EnableSyncWithLdap })
	if !ok {
		return unknownConfig()
	}
	if !sync {
		return healthcheck.Resolved()
	}

	attribute, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.LdapSettings.IdAttribute })
	switch {
	case !ok:
		return unknownConfig()
	case attribute == "" || slices.Contains(intuneAADObjectIDAttributes, strings.ToLower(attribute)):
		return healthcheck.Resolved()
	default:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.intune_ldap_id_not_aad_object_id.message")).WithDetail("attribute", attribute)
	}
}
