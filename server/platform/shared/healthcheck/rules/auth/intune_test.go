// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package auth

import (
	"maps"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// intuneSnapshot returns an Enterprise Advanced snapshot where Intune MAM signs in through SAML with
// IDs that match the Entra ID object ID, so every Intune rule resolves until edit changes it.
func intuneSnapshot(edit func(cfg *model.Config)) *healthcheck.Snapshot {
	s := configSnapshot(func(cfg *model.Config) {
		cfg.IntuneSettings.Enable = new(true)
		cfg.IntuneSettings.AuthService = new(model.UserAuthServiceSaml)
		cfg.SamlSettings.Enable = new(true)
		cfg.SamlSettings.IdAttribute = new("http://schemas.microsoft.com/identity/claims/objectidentifier")
		cfg.SamlSettings.EnableSyncWithLdap = new(true)
		cfg.SamlSettings.EnableSyncWithLdapIncludeAuth = new(true)
		cfg.LdapSettings.EnableSync = new(true)
		cfg.LdapSettings.IdAttribute = new("msDS-aadObjectId")
		edit(cfg)
	})
	setSku(s, model.LicenseShortSkuEnterpriseAdvanced)
	return s
}

func setSku(s *healthcheck.Snapshot, sku string) {
	leader, _ := s.Leader()
	leader.Diagnostics.Diagnostics.License.SkuShortName = sku
}

func TestIntuneSamlRules(t *testing.T) {
	t.Parallel()

	const (
		noID        = "INTUNE_SAML_NO_ID_ATTRIBUTE"
		notObjectID = "INTUNE_SAML_ID_NOT_OBJECT_ID"
		ldapID      = "INTUNE_LDAP_ID_NOT_AAD_OBJECT_ID"
	)

	samlFiring := func(attribute string) want {
		return firing("health.rule.intune_saml_id_not_object_id.message", map[string]string{"attribute": attribute})
	}
	ldapFiring := func(attribute string) want {
		return firing("health.rule.intune_ldap_id_not_aad_object_id.message", map[string]string{"attribute": attribute})
	}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     map[string]want
	}{
		{
			name:     "object ID claim and msDS-aadObjectId",
			snapshot: intuneSnapshot(func(cfg *model.Config) {}),
			want:     map[string]want{noID: resolved, notObjectID: resolved, ldapID: resolved},
		},
		{
			name:     "empty IdAttribute",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("") }),
			want: map[string]want{
				noID:        firing("health.rule.intune_saml_no_id_attribute.message", nil),
				notObjectID: resolved,
			},
		},
		{
			name:     "IdAttribute objectGUID",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("objectGUID") }),
			want:     map[string]want{noID: resolved, notObjectID: samlFiring("objectGUID")},
		},
		{
			name:     "IdAttribute email",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("Email") }),
			want:     map[string]want{notObjectID: samlFiring("Email")},
		},
		{
			name:     "IdAttribute objectidentifier",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("ObjectIdentifier") }),
			want:     map[string]want{notObjectID: resolved},
		},
		{
			name:     "IdAttribute oid",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("oid") }),
			want:     map[string]want{notObjectID: resolved},
		},
		{
			name:     "IdAttribute objectId",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("objectId") }),
			want:     map[string]want{notObjectID: resolved},
		},
		{
			name:     "IdAttribute absent",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = nil }),
			want:     map[string]want{noID: configUnavailable, notObjectID: configUnavailable, ldapID: configUnavailable},
		},
		{
			name:     "LDAP IdAttribute objectGUID",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.LdapSettings.IdAttribute = new("objectGUID") }),
			want:     map[string]want{ldapID: ldapFiring("objectGUID")},
		},
		{
			name:     "LDAP IdAttribute msDS-AzureADObjectId",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.LdapSettings.IdAttribute = new("msDS-AzureADObjectId") }),
			want:     map[string]want{ldapID: resolved},
		},
		{
			name:     "LDAP IdAttribute in another case",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.LdapSettings.IdAttribute = new("MSDS-AADOBJECTID") }),
			want:     map[string]want{ldapID: resolved},
		},
		{
			name:     "LDAP IdAttribute empty",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.LdapSettings.IdAttribute = new("") }),
			want:     map[string]want{ldapID: resolved},
		},
		{
			name:     "LDAP IdAttribute absent",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.LdapSettings.IdAttribute = nil }),
			want:     map[string]want{ldapID: configUnavailable},
		},
		{
			name:     "IdAttribute urn:oid uid",
			snapshot: intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("urn:oid:0.9.2342.19200300.100.1.1") }),
			want:     map[string]want{notObjectID: samlFiring("urn:oid:0.9.2342.19200300.100.1.1")},
		},
		{
			name: "IdAttribute objectGUID claim URI",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.IdAttribute = new("http://schemas.example.com/claims/objectGUID")
			}),
			want: map[string]want{notObjectID: samlFiring("http://schemas.example.com/claims/objectGUID")},
		},
		{
			name: "empty SAML IdAttribute leaves the LDAP ID to the missing-ID finding",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.IdAttribute = new("")
				cfg.LdapSettings.IdAttribute = new("objectGUID")
			}),
			want: map[string]want{noID: firing("health.rule.intune_saml_no_id_attribute.message", nil), ldapID: resolved},
		},
		{
			name: "LDAP sync job off",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.LdapSettings.EnableSync = new(false)
				cfg.LdapSettings.IdAttribute = new("objectGUID")
			}),
			want: map[string]want{ldapID: resolved},
		},
		{
			name: "LDAP sync job absent",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.LdapSettings.EnableSync = nil
			}),
			want: map[string]want{ldapID: configUnavailable},
		},
		{
			name: "SAML without LDAP sync",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.EnableSyncWithLdap = new(false)
				cfg.LdapSettings.IdAttribute = new("objectGUID")
			}),
			want: map[string]want{ldapID: resolved},
		},
		{
			name: "LDAP sync absent",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.EnableSyncWithLdap = nil
			}),
			want: map[string]want{ldapID: configUnavailable},
		},
		{
			name: "LDAP sync keeps the SAML ID",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.EnableSyncWithLdapIncludeAuth = new(false)
				cfg.LdapSettings.IdAttribute = new("objectGUID")
			}),
			want: map[string]want{ldapID: resolved},
		},
		{
			name: "LDAP override absent",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.EnableSyncWithLdapIncludeAuth = nil
			}),
			want: map[string]want{ldapID: configUnavailable},
		},
		{
			name: "every finding at once",
			snapshot: intuneSnapshot(func(cfg *model.Config) {
				cfg.SamlSettings.IdAttribute = new("objectGUID")
				cfg.LdapSettings.IdAttribute = new("objectGUID")
			}),
			want: map[string]want{noID: resolved, notObjectID: samlFiring("objectGUID"), ldapID: ldapFiring("objectGUID")},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResults(t, tc.snapshot, tc.want)
		})
	}
}

// The Intune findings sit on SamlSettings.IdAttribute next to the SAML ID findings, which report a different consequence.
func TestIntuneSamlRulesFireAlongsideSamlIDRules(t *testing.T) {
	t.Parallel()

	assertResults(t, intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("") }), map[string]want{
		"INTUNE_SAML_NO_ID_ATTRIBUTE": firing("health.rule.intune_saml_no_id_attribute.message", nil),
		"SAML_ID_IS_EMAIL":            firing("health.rule.saml_id_is_email.message", map[string]string{"attribute": ""}),
	})
	assertResults(t, intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("uid") }), map[string]want{
		"INTUNE_SAML_ID_NOT_OBJECT_ID": firing("health.rule.intune_saml_id_not_object_id.message", map[string]string{"attribute": "uid"}),
		"SAML_ID_MUTABLE":              firing("health.rule.saml_id_mutable.message", map[string]string{"attribute": "uid"}),
	})
}

// intuneGateStates evaluates each Intune rule on a config that makes it fire once its gates open.
func intuneGateStates(t *testing.T, edit func(cfg *model.Config), editLeader func(leader *healthcheck.NodeSnapshot)) map[string]healthcheck.State {
	t.Helper()

	states := map[string]healthcheck.State{}
	for idAttribute, rules := range map[string][]healthcheck.Rule{
		"":           {intuneSamlNoIDAttribute},
		"objectGUID": {intuneSamlIDNotObjectID, intuneLdapIDNotAADObjectID},
	} {
		s := intuneSnapshot(func(cfg *model.Config) {
			cfg.SamlSettings.IdAttribute = new(idAttribute)
			cfg.LdapSettings.IdAttribute = new("objectGUID")
			edit(cfg)
		})
		leader, ok := s.Leader()
		require.True(t, ok)
		editLeader(leader)
		maps.Copy(states, stateOf(t, s, rules))
	}
	return states
}

func TestIntuneSamlGate(t *testing.T) {
	t.Parallel()

	intuneRules := []healthcheck.Rule{intuneSamlNoIDAttribute, intuneSamlIDNotObjectID, intuneLdapIDNotAADObjectID}
	noConfigEdit := func(cfg *model.Config) {}
	noLeaderEdit := func(leader *healthcheck.NodeSnapshot) {}
	sku := func(sku string) func(leader *healthcheck.NodeSnapshot) {
		return func(leader *healthcheck.NodeSnapshot) { leader.Diagnostics.Diagnostics.License.SkuShortName = sku }
	}
	licenseUnavailable := func(leader *healthcheck.NodeSnapshot) {
		leader.Diagnostics.Errors = model.SectionErrors{model.SectionLicense: assert.AnError}
	}

	testCases := []struct {
		name       string
		edit       func(cfg *model.Config)
		editLeader func(leader *healthcheck.NodeSnapshot)
		want       healthcheck.State
	}{
		{name: "Intune with SAML on Enterprise Advanced", edit: noConfigEdit, editLeader: noLeaderEdit, want: healthcheck.StateFiring},
		{name: "Entry license", edit: noConfigEdit, editLeader: sku(model.LicenseShortSkuMattermostEntry), want: healthcheck.StateFiring},
		{name: "Enterprise license", edit: noConfigEdit, editLeader: sku(model.LicenseShortSkuEnterprise), want: healthcheck.StateResolved},
		{name: "Professional license", edit: noConfigEdit, editLeader: sku(model.LicenseShortSkuProfessional), want: healthcheck.StateResolved},
		{
			name: "SAML not in license",
			edit: noConfigEdit,
			editLeader: func(leader *healthcheck.NodeSnapshot) {
				leader.Diagnostics.Diagnostics.License.Features.SAML = new(false)
			},
			want: healthcheck.StateResolved,
		},
		{name: "license unavailable", edit: noConfigEdit, editLeader: licenseUnavailable, want: healthcheck.StateUnknown},
		{name: "Intune off", edit: func(cfg *model.Config) { cfg.IntuneSettings.Enable = new(false) }, editLeader: noLeaderEdit, want: healthcheck.StateResolved},
		{name: "Intune off without license data", edit: func(cfg *model.Config) { cfg.IntuneSettings.Enable = new(false) }, editLeader: licenseUnavailable, want: healthcheck.StateResolved},
		{name: "Intune through Office 365", edit: func(cfg *model.Config) { cfg.IntuneSettings.AuthService = new(model.ServiceOffice365) }, editLeader: noLeaderEdit, want: healthcheck.StateResolved},
		{name: "SAML off", edit: func(cfg *model.Config) { cfg.SamlSettings.Enable = new(false) }, editLeader: noLeaderEdit, want: healthcheck.StateResolved},
		{name: "Intune enable absent", edit: func(cfg *model.Config) { cfg.IntuneSettings.Enable = nil }, editLeader: noLeaderEdit, want: healthcheck.StateResolved},
		{name: "packet that predates Intune", edit: func(cfg *model.Config) { cfg.IntuneSettings = model.IntuneSettings{} }, editLeader: licenseUnavailable, want: healthcheck.StateResolved},
		{name: "Intune auth service absent", edit: func(cfg *model.Config) { cfg.IntuneSettings.AuthService = nil }, editLeader: noLeaderEdit, want: healthcheck.StateUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, all(intuneRules, tc.want), intuneGateStates(t, tc.edit, tc.editLeader))
		})
	}

	t.Run("unknown reasons", func(t *testing.T) {
		t.Parallel()

		s := intuneSnapshot(func(cfg *model.Config) { cfg.SamlSettings.IdAttribute = new("") })
		leader, _ := s.Leader()
		licenseUnavailable(leader)
		assertResults(t, s, map[string]want{
			intuneSamlNoIDAttribute.Code: {state: healthcheck.StateUnknown, messageID: healthcheck.ReasonLicenseUnavailable},
		})

		assertResults(t, intuneSnapshot(func(cfg *model.Config) { cfg.IntuneSettings.AuthService = nil }), map[string]want{
			intuneSamlIDNotObjectID.Code: configUnavailable,
		})
	})
}

// Without the LDAP license feature the sync job never runs, so it cannot overwrite the SAML ID.
func TestIntuneLdapRuleNeedsLdapLicense(t *testing.T) {
	t.Parallel()

	s := intuneSnapshot(func(cfg *model.Config) { cfg.LdapSettings.IdAttribute = new("objectGUID") })
	leader, ok := s.Leader()
	require.True(t, ok)
	leader.Diagnostics.Diagnostics.License.Features.LDAP = new(false)
	assertResults(t, s, map[string]want{"INTUNE_LDAP_ID_NOT_AAD_OBJECT_ID": resolved})
}
