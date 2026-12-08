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
	Eval:           healthcheck.Licensed(healthcheck.FeatureLDAP, intuneSamlRule(evalIntuneLdapIDNotAADObjectID)),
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

// Packets from servers that predate Intune carry no IntuneSettings, so a missing Enable means Intune is off.
func intuneSamlEnabled(s *healthcheck.Snapshot) (bool, bool) {
	if enable, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.IntuneSettings.Enable }); !ok || !enable {
		return false, true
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
	case attribute == "" || intuneIsObjectIDClaim(attribute):
		return healthcheck.Resolved()
	default:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.intune_saml_id_not_object_id.message")).WithDetail("attribute", attribute)
	}
}

// intuneIsObjectIDClaim reports whether a claim name carries the Entra ID object ID, such as oid or
// .../identity/claims/objectidentifier. Only the last segment counts: every urn:oid:... name contains "oid".
func intuneIsObjectIDClaim(attribute string) bool {
	name := strings.ToLower(attribute[strings.LastIndexAny(attribute, "/:")+1:])
	return name == "oid" || strings.Contains(name, "objectid")
}

// LDAP sync replaces a SAML user's AuthData with the LdapSettings.IdAttribute value only while the sync job
// runs and EnableSyncWithLdapIncludeAuth is on; otherwise it falls back to matching users by email.
// With an empty SAML IdAttribute the server keeps Intune off and sync writes email as AuthData, so
// INTUNE_SAML_NO_ID_ATTRIBUTE is the only finding.
func evalIntuneLdapIDNotAADObjectID(s *healthcheck.Snapshot) healthcheck.Result {
	samlAttribute, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.SamlSettings.IdAttribute })
	switch {
	case !ok:
		return unknownConfig()
	case samlAttribute == "":
		return healthcheck.Resolved()
	}

	for _, get := range []func(cfg *model.Config) *bool{
		func(cfg *model.Config) *bool { return cfg.LdapSettings.EnableSync },
		func(cfg *model.Config) *bool { return cfg.SamlSettings.EnableSyncWithLdap },
		func(cfg *model.Config) *bool { return cfg.SamlSettings.EnableSyncWithLdapIncludeAuth },
	} {
		enabled, found := s.ConfigBool(get)
		if !found {
			return unknownConfig()
		}
		if !enabled {
			return healthcheck.Resolved()
		}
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
