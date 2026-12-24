// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testEncryptedSecret = "v1:00ff00ff00ff00ff:c2VjcmV0"

func testAuthProvider() *AuthProvider {
	p := &AuthProvider{
		Id:               NewId(),
		Type:             SignInProviderOpenId,
		Name:             "Partner",
		EmailDomains:     []string{"example.com", "partner.example.com"},
		MfaMapping:       ProviderMfaMapping{Amr: []string{"mfa"}},
		Settings:         json.RawMessage(`{"Id":"client"}`),
		ProtectedSecrets: ProtectedSecrets{"Secret": testEncryptedSecret},
		SessionPolicyId:  NewId(),
	}
	p.SetDefaults()
	return p
}

func TestIsValidAuthProviderId(t *testing.T) {
	for _, id := range BuiltInAuthProviderIds {
		assert.True(t, IsValidAuthProviderId(id), id)
	}
	for id, want := range map[string]bool{
		NewId():                   true,
		"a":                       true,
		strings.Repeat("a", 32):   true,
		strings.Repeat("a", 33):   false,
		"":                        false,
		"contract_a":              false,
		"saml-2":                  false,
		"SAML":                    false,
		"saml\n":                  false,
		SignInProviderIntune:      false,
		SignInProviderCloud:       false,
		SignInProviderPlugin:      false,
		SignInProviderAccessToken: false,
		SignInProviderOAuthApp:    false,
	} {
		assert.Equal(t, want, IsValidAuthProviderId(id), "%q", id)
	}
}

func TestAuthProviderIsValid(t *testing.T) {
	builtIn := func(p *AuthProvider) { p.Id, p.Type, p.BuiltIn = SignInProviderSaml, SignInProviderSaml, true }
	for name, tc := range map[string]struct {
		change func(*AuthProvider)
		want   string
	}{
		"additional provider":            {change: func(*AuthProvider) {}},
		"built-in provider":              {change: builtIn},
		"a copied name has no limit":     {change: func(p *AuthProvider) { p.Name, p.ButtonColor = strings.Repeat("n", 5000), "any color" }},
		"for guests":                     {change: func(p *AuthProvider) { p.UsedBy = AuthProviderUsedByGuests }},
		"no session policy":              {change: func(p *AuthProvider) { p.SessionPolicyId = "" }},
		"invalid ID":                     {func(p *AuthProvider) { p.Id = "contract_a" }, "id"},
		"unknown type":                   {func(p *AuthProvider) { p.Type = "kerberos" }, "type"},
		"no type":                        {func(p *AuthProvider) { p.Type = "" }, "type"},
		"built-in ID, not built in":      {func(p *AuthProvider) { builtIn(p); p.BuiltIn = false }, "built_in"},
		"built in, not a built-in ID":    {func(p *AuthProvider) { p.BuiltIn = true }, "built_in"},
		"built in with another type":     {func(p *AuthProvider) { builtIn(p); p.Type = SignInProviderOpenId }, "built_in"},
		"email domain with an address":   {func(p *AuthProvider) { p.EmailDomains = []string{"a@example.com"} }, "email_domains"},
		"email domain in upper case":     {func(p *AuthProvider) { p.EmailDomains = []string{"Example.com"} }, "email_domains"},
		"email domain with a final dot":  {func(p *AuthProvider) { p.EmailDomains = []string{"example.com."} }, "email_domains"},
		"empty email domain":             {func(p *AuthProvider) { p.EmailDomains = []string{""} }, "email_domains"},
		"repeated email domain":          {func(p *AuthProvider) { p.EmailDomains = []string{"example.com", "example.com"} }, "email_domains"},
		"settings are a list":            {func(p *AuthProvider) { p.Settings = json.RawMessage(`[]`) }, "settings"},
		"settings are null":              {func(p *AuthProvider) { p.Settings = json.RawMessage(`null`) }, "settings"},
		"settings are not JSON":          {func(p *AuthProvider) { p.Settings = json.RawMessage(`{`) }, "settings"},
		"secret in plain text":           {func(p *AuthProvider) { p.ProtectedSecrets["Secret"] = "s3cret" }, "protected_secrets"},
		"secret without a name":          {func(p *AuthProvider) { p.ProtectedSecrets[""] = testEncryptedSecret }, "protected_secrets"},
		"secret also in settings":        {func(p *AuthProvider) { p.Settings = json.RawMessage(`{"Secret":"s3cret"}`) }, "protected_secrets"},
		"used by nobody known":           {func(p *AuthProvider) { p.UsedBy = "workloads" }, "used_by"},
		"session policy with invalid ID": {func(p *AuthProvider) { p.SessionPolicyId = "default" }, "session_policy_id"},
	} {
		t.Run(name, func(t *testing.T) {
			p := testAuthProvider()
			tc.change(p)
			appErr := p.IsValid()
			if tc.want == "" {
				require.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, "model.auth_provider.is_valid."+tc.want+".app_error", appErr.Id)
			assert.NotContains(t, appErr.Error(), "s3cret")
		})
	}
}

func TestAuthProviderSetDefaults(t *testing.T) {
	p := &AuthProvider{Id: SignInProviderEmail, Type: SignInProviderEmail, BuiltIn: true}
	p.SetDefaults()
	require.Nil(t, p.IsValid())
	assert.Equal(t, AuthProviderUsedByUsers, p.UsedBy)

	b, err := json.Marshal(p)
	require.NoError(t, err)
	assert.NotContains(t, string(b), "null")
	assert.Contains(t, string(b), `"email_domains":[]`)
	assert.Contains(t, string(b), `"settings":{}`)

	set := testAuthProvider()
	want := set.Clone()
	set.SetDefaults()
	assert.Equal(t, want, set, "what is set stays")
}

func TestAuthProviderClone(t *testing.T) {
	p := testAuthProvider()
	c := p.Clone()
	require.Equal(t, p, c)
	c.EmailDomains[0], c.MfaMapping.Amr[0], c.Settings[0], c.ProtectedSecrets["Secret"] = "x", "x", 'x', "x"
	assert.Equal(t, "example.com", p.EmailDomains[0])
	assert.Equal(t, "mfa", p.MfaMapping.Amr[0])
	assert.JSONEq(t, `{"Id":"client"}`, string(p.Settings))
	assert.Equal(t, testEncryptedSecret, p.ProtectedSecrets["Secret"])
}

func TestAuthProviderDoesNotShowSecrets(t *testing.T) {
	p := testAuthProvider()
	p.ProtectedSecrets["Certificate"] = testEncryptedSecret

	asJSON, err := json.Marshal(p)
	require.NoError(t, err)
	audit, err := json.Marshal(p.Auditable())
	require.NoError(t, err)
	assert.Contains(t, string(audit), `"protected_secrets":["Certificate","Secret"]`)

	outputs := []string{string(asJSON), string(audit)}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		outputs = append(outputs, fmt.Sprintf(verb, p), fmt.Sprintf(verb, *p), fmt.Sprintf(verb, p.ProtectedSecrets))
	}
	for _, output := range outputs {
		assert.NotContains(t, output, testEncryptedSecret)
	}
	assert.Equal(t, "[Certificate Secret]", fmt.Sprintf("%+v", p.ProtectedSecrets))
}
