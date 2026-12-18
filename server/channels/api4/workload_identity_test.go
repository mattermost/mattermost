// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build enterprise

package api4

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/mattermost/enterprise/workload_identity"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/testlib/testissuer"
)

type wiTestHelper struct {
	t      *testing.T
	th     *TestHelper
	client *http.Client
}

func newWITestHelper(t *testing.T, flagEnabled bool) *wiTestHelper {
	t.Helper()
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.WorkloadIdentities = flagEnabled
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1 localhost"
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
		*cfg.ServiceSettings.EnableUserAccessTokens = true
		*cfg.ServiceSettings.EnableBotAccountCreation = true
	}).InitBasic(t)
	return &wiTestHelper{
		t:      t,
		th:     th,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (w *wiTestHelper) baseURL() string {
	return strings.TrimRight(w.th.SystemAdminClient.URL, "/")
}

func (w *wiTestHelper) wiURL(path string) string {
	return w.baseURL() + "/api/v4/workload_identities" + path
}

func (w *wiTestHelper) doJSON(authToken, method, path string, body any) (int, []byte) {
	w.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(w.t, err)
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, w.wiURL(path), rdr)
	require.NoError(w.t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}
	resp, err := w.client.Do(req)
	require.NoError(w.t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(w.t, err)
	return resp.StatusCode, out
}

func (w *wiTestHelper) admin(method, path string, body any) (int, []byte) {
	return w.doJSON(w.th.SystemAdminClient.AuthToken, method, path, body)
}

func (w *wiTestHelper) exchange(identityID, subjectToken string) (int, []byte) {
	w.t.Helper()
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:token-exchange")
	form.Set("subject_token", subjectToken)
	form.Set("subject_token_type", "urn:ietf:params:oauth:token-type:jwt")
	form.Set("client_id", identityID)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/token"), strings.NewReader(form.Encode()))
	require.NoError(w.t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := w.client.Do(req)
	require.NoError(w.t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(w.t, err)
	return resp.StatusCode, out
}

func (w *wiTestHelper) presentWebhook(bindingID, bearer, text string) (int, []byte) {
	w.t.Helper()
	payload := fmt.Sprintf(`{"text":%q}`, text)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/hooks/"+bindingID), strings.NewReader(payload))
	require.NoError(w.t, err)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := w.client.Do(req)
	require.NoError(w.t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(w.t, err)
	return resp.StatusCode, out
}

func (w *wiTestHelper) postLegacyHook(hookID, bearer, text string) (int, []byte) {
	w.t.Helper()
	payload := fmt.Sprintf(`{"text":%q}`, text)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.baseURL()+"/hooks/"+hookID, strings.NewReader(payload))
	require.NoError(w.t, err)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := w.client.Do(req)
	require.NoError(w.t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(w.t, err)
	return resp.StatusCode, out
}

func (w *wiTestHelper) latestActivity(identityID string) model.WorkloadActivityEvent {
	w.t.Helper()
	st, raw := w.admin(http.MethodGet, "/activity?identity_id="+identityID+"&limit=5", nil)
	require.Equal(w.t, http.StatusOK, st, string(raw))
	var events []model.WorkloadActivityEvent
	require.NoError(w.t, json.Unmarshal(raw, &events))
	require.NotEmpty(w.t, events, "expected at least one activity event for identity %s", identityID)
	return events[0]
}

func (w *wiTestHelper) policyBody(name, mode, label string, minOwners int, graceDays float64) map[string]any {
	return map[string]any{
		"name":                 name,
		"mode":                 mode,
		"applies_to":           map[string]any{"all": false, "labels": []string{label}},
		"allowed_method_types": []string{"oidc_federation", "static_token"},
		"allowed_target_kinds": []string{"incoming_webhook", "bot_login", "plugin_trigger"},
		"static_rules":         map[string]any{"expiry_required": false},
		"token_rules":          map[string]any{"default_lifetime_secs": 900, "max_lifetime_secs": 3600},
		"owner_rules":          map[string]any{"min_owners": minOwners, "grace_period_days": graceDays},
	}
}

func TestWorkloadIdentitiesFeatureFlagOff(t *testing.T) {
	w := newWITestHelper(t, false)

	routes := []struct {
		method string
		path   string
		token  string
	}{
		{http.MethodPost, "/token", ""},
		{http.MethodPost, "/hooks/abc123", ""},
		{http.MethodGet, "/templates", w.th.SystemAdminClient.AuthToken},
		{http.MethodGet, "/issuers", w.th.SystemAdminClient.AuthToken},
		{http.MethodPost, "/issuers", w.th.SystemAdminClient.AuthToken},
		{http.MethodGet, "/policies", w.th.SystemAdminClient.AuthToken},
		{http.MethodGet, "/identities", w.th.SystemAdminClient.AuthToken},
		{http.MethodGet, "/unmanaged", w.th.SystemAdminClient.AuthToken},
		{http.MethodGet, "/activity", w.th.SystemAdminClient.AuthToken},
		{http.MethodGet, "/managed", w.th.SystemAdminClient.AuthToken},
		{http.MethodPost, "/method-preview", w.th.SystemAdminClient.AuthToken},
		{http.MethodPost, "/method-test", w.th.SystemAdminClient.AuthToken},
	}

	for _, rt := range routes {
		st, _ := w.doJSON(rt.token, rt.method, rt.path, nil)
		assert.Equal(t, http.StatusNotFound, st, "%s %s should return 404 when feature flag is off", rt.method, rt.path)
	}
}

func TestWorkloadIdentitiesPermissions(t *testing.T) {
	w := newWITestHelper(t, true)

	// Regular user without workload/bot/webhook permissions gets 403.
	regularToken := w.th.Client.AuthToken
	st, _ := w.doJSON(regularToken, http.MethodGet, "/issuers", nil)
	assert.Equal(t, http.StatusForbidden, st)
	st, _ = w.doJSON(regularToken, http.MethodGet, "/identities", nil)
	assert.Equal(t, http.StatusForbidden, st)
	st, _ = w.doJSON(regularToken, http.MethodGet, "/policies", nil)
	assert.Equal(t, http.StatusForbidden, st)

	// Grant ONLY PermissionManageWorkloadIdentities (not system_admin) to BasicUser via a custom role.
	role, appErr := w.th.App.CreateRole(&model.Role{
		Name:        "wi_delegated_admin_" + model.NewId()[:6],
		DisplayName: "WI Delegated Admin",
		Permissions: []string{model.PermissionManageWorkloadIdentities.Id},
	})
	require.Nil(t, appErr)
	w.th.BasicUser.Roles = w.th.BasicUser.Roles + " " + role.Name
	_, appErr = w.th.App.UpdateUserRoles(w.th.Context, w.th.BasicUser.Id, w.th.BasicUser.Roles, false)
	require.Nil(t, appErr)
	_, _ = w.th.Client.Logout(context.Background())
	_, _, err := w.th.Client.Login(context.Background(), w.th.BasicUser.Email, w.th.BasicUser.Password)
	require.NoError(t, err)
	delegatedToken := w.th.Client.AuthToken

	// Delegated admin can list policies, activity, and create issuers without system_admin.
	st, body := w.doJSON(delegatedToken, http.MethodGet, "/policies", nil)
	assert.Equal(t, http.StatusOK, st, string(body))
	st, body = w.doJSON(delegatedToken, http.MethodGet, "/activity", nil)
	assert.Equal(t, http.StatusOK, st, string(body))
	st, body = w.doJSON(delegatedToken, http.MethodPost, "/issuers", map[string]any{
		"name":            "Delegated Issuer",
		"template":        model.WorkloadIssuerTemplateGenericOIDC,
		"issuer_url":      "https://issuer.example.com",
		"key_source_type": model.WorkloadKeySourceDiscovery,
		"allowed_algs":    []string{"RS256"},
	})
	assert.Equal(t, http.StatusCreated, st, string(body))

	// User with ONLY manage_bots + create_bot can create an identity with a bot, but cannot mutate issuers or policies.
	botRole, appErr := w.th.App.CreateRole(&model.Role{
		Name:        "wi_bot_mgr_" + model.NewId()[:6],
		DisplayName: "Bot Manager",
		Permissions: []string{model.PermissionCreateBot.Id, model.PermissionManageBots.Id},
	})
	require.Nil(t, appErr)
	botMgr := w.th.CreateUser(t)
	_, appErr = w.th.App.UpdateUserRoles(w.th.Context, botMgr.Id, botMgr.Roles+" "+botRole.Name, false)
	require.Nil(t, appErr)
	botMgrClient := model.NewAPIv4Client(w.baseURL())
	_, _, err = botMgrClient.Login(context.Background(), botMgr.Email, botMgr.Password)
	require.NoError(t, err)

	st, _ = w.doJSON(botMgrClient.AuthToken, http.MethodPost, "/issuers", map[string]any{
		"name":       "Should Fail",
		"issuer_url": "https://issuer.example.com",
	})
	assert.Equal(t, http.StatusForbidden, st)
	st, _ = w.doJSON(botMgrClient.AuthToken, http.MethodGet, "/policies", nil)
	assert.Equal(t, http.StatusForbidden, st)

	st, body = w.doJSON(botMgrClient.AuthToken, http.MethodPost, "/identities", map[string]any{
		"name": "Bot Manager Identity",
		"create_bot": map[string]any{
			"username":     "bm-inline-bot-" + model.NewId()[:6],
			"display_name": "BM Inline Bot",
		},
	})
	assert.Equal(t, http.StatusCreated, st, string(body))
}

func TestWorkloadIdentitiesMultiProviderAuth(t *testing.T) {
	w := newWITestHelper(t, true)
	aud := w.baseURL()
	owner2 := w.th.CreateUser(t)

	st, raw := w.admin(http.MethodPost, "/identities", map[string]any{
		"name":      "Multi-provider E2E",
		"owner_ids": []string{w.th.SystemAdminUser.Id, owner2.Id},
		"create_bot": map[string]any{
			"username":     "wi-multi-bot-" + model.NewId()[:6],
			"display_name": "Multi Provider Bot",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var identity struct {
		ID        string `json:"id"`
		BotUserID string `json:"bot_user_id"`
	}
	require.NoError(t, json.Unmarshal(raw, &identity))
	require.NotEmpty(t, identity.BotUserID)

	type providerCase struct {
		name         string
		template     model.WorkloadIssuerTemplate
		keySource    model.WorkloadKeySourceType
		useES256     bool
		params       map[string]string
		validClaims  jwt.MapClaims
		secondClaims jwt.MapClaims
		badClaims    jwt.MapClaims
	}

	cases := []providerCase{
		{
			name:      "GitHub Actions (discovery + repo/owner pinning)",
			template:  model.WorkloadIssuerTemplateGitHubActions,
			keySource: model.WorkloadKeySourceDiscovery,
			params:    map[string]string{"org": "mattermost", "repo": "deploy", "ref_kind": "environment", "ref_value": "production"},
			validClaims: jwt.MapClaims{
				"sub":                 "repo:mattermost/deploy:environment:production",
				"repository_id":       "10042",
				"repository_owner_id": "20001",
			},
			secondClaims: jwt.MapClaims{
				"sub":                 "repo:mattermost/deploy:environment:production",
				"repository_id":       "10042",
				"repository_owner_id": "20001",
			},
			badClaims: jwt.MapClaims{
				"sub":                 "repo:mattermost/deploy:environment:production",
				"repository_id":       "99999",
				"repository_owner_id": "20001",
			},
		},
		{
			name:      "GitLab CI (discovery + protected ref + project pinning)",
			template:  model.WorkloadIssuerTemplateGitLabCI,
			keySource: model.WorkloadKeySourceDiscovery,
			params:    map[string]string{"project_path": "group/app", "ref_kind": "branch", "ref_value": "main", "protected": "true"},
			validClaims: jwt.MapClaims{
				"sub":           "project_path:group/app:ref_type:branch:ref:main",
				"ref_protected": "true",
				"project_id":    "777",
			},
			badClaims: jwt.MapClaims{
				"sub":           "project_path:group/app:ref_type:branch:ref:main",
				"ref_protected": "false",
				"project_id":    "777",
			},
		},
		{
			name:      "Microsoft Entra ID (discovery + tid + oid pinning)",
			template:  model.WorkloadIssuerTemplateEntraID,
			keySource: model.WorkloadKeySourceDiscovery,
			params:    map[string]string{"tenant_id": "tenant-abc-123", "app_id": "app-xyz-456"},
			validClaims: jwt.MapClaims{
				"sub": "app-xyz-456",
				"tid": "tenant-abc-123",
				"oid": "obj-001",
			},
			badClaims: jwt.MapClaims{
				"sub": "app-xyz-456",
				"tid": "wrong-tenant",
				"oid": "obj-001",
			},
		},
		{
			name:      "Kubernetes service account (uploaded JWKS, ES256)",
			template:  model.WorkloadIssuerTemplateKubernetes,
			keySource: model.WorkloadKeySourceUploaded,
			useES256:  true,
			params:    map[string]string{"namespace": "prod", "service_account": "notifier"},
			validClaims: jwt.MapClaims{
				"sub": "system:serviceaccount:prod:notifier",
			},
			badClaims: jwt.MapClaims{
				"sub": "system:serviceaccount:staging:notifier",
			},
		},
		{
			name:      "Generic OIDC (JWKS URL, exact subject)",
			template:  model.WorkloadIssuerTemplateGenericOIDC,
			keySource: model.WorkloadKeySourceJWKSURL,
			params:    map[string]string{"subject": "spiffe://cluster.local/ns/prod/sa/alerts"},
			validClaims: jwt.MapClaims{
				"sub": "spiffe://cluster.local/ns/prod/sa/alerts",
			},
			badClaims: jwt.MapClaims{
				"sub": "spiffe://cluster.local/ns/dev/sa/alerts",
			},
		},
		{
			name:      "Generic OIDC (subject pattern match)",
			template:  model.WorkloadIssuerTemplateGenericOIDC,
			keySource: model.WorkloadKeySourceDiscovery,
			params:    map[string]string{"subject": "svc:billing:*", "subject_match": "pattern"},
			validClaims: jwt.MapClaims{
				"sub": "svc:billing:worker-1",
			},
			badClaims: jwt.MapClaims{
				"sub": "svc:payments:worker-1",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, err := testissuer.New()
			require.NoError(t, err)
			t.Cleanup(srv.Close)

			algs := []string{"RS256"}
			if tc.useES256 {
				_, err = srv.AddECDSAKey("ec-key-1")
				require.NoError(t, err)
				srv.SetActiveKID("ec-key-1")
				algs = []string{"ES256"}
			}

			issuerBody := map[string]any{
				"name":             "Core " + string(tc.template) + " " + model.NewId()[:6],
				"template":         tc.template,
				"issuer_url":       srv.IssuerURL(),
				"key_source_type":  tc.keySource,
				"allowed_algs":     algs,
				"default_audience": aud,
				"enabled":          true,
			}
			switch tc.keySource {
			case model.WorkloadKeySourceJWKSURL:
				issuerBody["jwks_url"] = srv.JWKSURL()
			case model.WorkloadKeySourceUploaded:
				jwksJSON, jErr := srv.JWKSJSON()
				require.NoError(t, jErr)
				issuerBody["uploaded_jwks"] = string(jwksJSON)
				// Shut down the test issuer HTTP server to prove uploaded JWKS makes zero outbound calls.
				srv.Close()
			}

			st, body := w.admin(http.MethodPost, "/issuers", issuerBody)
			require.Equal(t, http.StatusCreated, st, string(body))
			var issuerRec model.WorkloadIssuer
			require.NoError(t, json.Unmarshal(body, &issuerRec))

			// Test connection endpoint works for discovery, JWKS URL, and uploaded JWKS.
			st, testBody := w.admin(http.MethodPost, "/issuers/"+issuerRec.ID+"/test", nil)
			require.Equal(t, http.StatusOK, st, string(testBody))
			var testRes map[string]any
			require.NoError(t, json.Unmarshal(testBody, &testRes))
			assert.Equal(t, true, testRes["ok"], string(testBody))

			// Method preview & diagnose-token work before saving the method.
			st, prevBody := w.admin(http.MethodPost, "/method-preview", map[string]any{
				"issuer_id":       issuerRec.ID,
				"template_params": tc.params,
				"identity_id":     identity.ID,
			})
			require.Equal(t, http.StatusOK, st, string(prevBody))
			assert.Contains(t, string(prevBody), "/api/v4/workload_identities/token")

			mint := func(base jwt.MapClaims) string {
				c := jwt.MapClaims{
					"aud": aud,
					"exp": time.Now().Add(2 * time.Minute).Unix(),
					"jti": model.NewId(),
				}
				maps.Copy(c, base)
				tok, mErr := srv.MintToken(c)
				require.NoError(t, mErr)
				return tok
			}

			st, diagBody := w.admin(http.MethodPost, "/method-test", map[string]any{
				"issuer_id":       issuerRec.ID,
				"template_params": tc.params,
				"token":           mint(tc.validClaims),
			})
			require.Equal(t, http.StatusOK, st, string(diagBody))
			var diagRes map[string]any
			require.NoError(t, json.Unmarshal(diagBody, &diagRes))
			assert.Equal(t, true, diagRes["passed"], string(diagBody))

			st, body = w.admin(http.MethodPost, "/identities/"+identity.ID+"/methods", map[string]any{
				"name":            "Method " + string(tc.template),
				"type":            model.WorkloadAuthMethodOIDCFederation,
				"enabled":         true,
				"issuer_id":       issuerRec.ID,
				"template_params": tc.params,
			})
			require.Equal(t, http.StatusCreated, st, string(body))
			var methodRec model.WorkloadAuthMethod
			require.NoError(t, json.Unmarshal(body, &methodRec))
			t.Cleanup(func() { w.admin(http.MethodDelete, "/identities/"+identity.ID+"/methods/"+methodRec.ID, nil) })

			// 1. Valid exchange succeeds and bot token authenticates via GET /users/me.
			st, exBody := w.exchange(identity.ID, mint(tc.validClaims))
			require.Equal(t, http.StatusOK, st, string(exBody))
			var exResp struct {
				AccessToken string `json:"access_token"`
				ExpiresIn   int64  `json:"expires_in"`
			}
			require.NoError(t, json.Unmarshal(exBody, &exResp))
			require.NotEmpty(t, exResp.AccessToken)
			require.Positive(t, exResp.ExpiresIn)

			botAPI := model.NewAPIv4Client(w.baseURL())
			botAPI.SetToken(exResp.AccessToken)
			me, _, err := botAPI.GetMe(context.Background(), "")
			require.NoError(t, err)
			require.Equal(t, identity.BotUserID, me.Id)

			// 2. Optional second valid exchange confirms pinned claims still match.
			if tc.secondClaims != nil {
				st, body = w.exchange(identity.ID, mint(tc.secondClaims))
				require.Equal(t, http.StatusOK, st, string(body))
			}

			// 3. Bad / spoofed claims return opaque RFC 8693 400 invalid_grant.
			st, body = w.exchange(identity.ID, mint(tc.badClaims))
			require.Equal(t, http.StatusBadRequest, st, string(body))
			require.Contains(t, string(body), `"invalid_grant"`)
		})
	}
}

func TestWorkloadIdentitiesBotPostingReplayAdversarialAndSSRF(t *testing.T) {
	w := newWITestHelper(t, true)
	aud := w.baseURL()
	owner2 := w.th.CreateUser(t)

	ti, err := testissuer.New()
	require.NoError(t, err)
	t.Cleanup(ti.Close)

	st, raw := w.admin(http.MethodPost, "/issuers", map[string]any{
		"name":             "Scenario Issuer",
		"template":         model.WorkloadIssuerTemplateGitHubActions,
		"issuer_url":       ti.IssuerURL(),
		"key_source_type":  model.WorkloadKeySourceDiscovery,
		"allowed_algs":     []string{"RS256"},
		"default_audience": aud,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var issuer model.WorkloadIssuer
	require.NoError(t, json.Unmarshal(raw, &issuer))

	// SSRF allowlist check: when 127.0.0.1 is not allowlisted, issuer test fails; when allowlisted, it passes.
	w.th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
	})
	st, testRaw := w.admin(http.MethodPost, "/issuers/"+issuer.ID+"/test", nil)
	require.Equal(t, http.StatusOK, st)
	var testRes map[string]any
	require.NoError(t, json.Unmarshal(testRaw, &testRes))
	assert.Equal(t, false, testRes["ok"])

	w.th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1 localhost"
	})
	st, testRaw = w.admin(http.MethodPost, "/issuers/"+issuer.ID+"/test", nil)
	require.Equal(t, http.StatusOK, st)
	require.NoError(t, json.Unmarshal(testRaw, &testRes))
	assert.Equal(t, true, testRes["ok"], string(testRaw))

	// Create identity with inline bot (UseWorkloadIdentity=true, no static PAT).
	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":      "Scenario 1 Bot",
		"owner_ids": []string{w.th.SystemAdminUser.Id, owner2.Id},
		"create_bot": map[string]any{
			"username":     "wi-scenario1-" + model.NewId()[:6],
			"display_name": "Scenario 1 Bot",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var identity struct {
		ID                  string `json:"id"`
		BotUserID           string `json:"bot_user_id"`
		UseWorkloadIdentity bool   `json:"use_workload_identity"`
	}
	require.NoError(t, json.Unmarshal(raw, &identity))
	assert.True(t, identity.UseWorkloadIdentity)

	// Static PAT creation on UseWorkloadIdentity bot is refused with 403.
	_, resp, err := w.th.SystemAdminClient.CreateUserAccessToken(context.Background(), identity.BotUserID, "forbidden-pat", 0)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Add bot to team and channel so it can post.
	botUser, appErr := w.th.App.GetUser(w.th.Context, identity.BotUserID)
	require.Nil(t, appErr)
	w.th.LinkUserToTeam(t, botUser, w.th.BasicTeam)
	w.th.AddUserToChannel(t, botUser, w.th.BasicChannel)

	const sub = "repo:mattermost/deploy:ref:refs/heads/main"
	st, raw = w.admin(http.MethodPost, "/identities/"+identity.ID+"/methods", map[string]any{
		"name":            "GH Main",
		"type":            model.WorkloadAuthMethodOIDCFederation,
		"issuer_id":       issuer.ID,
		"template_params": map[string]string{"org": "mattermost", "repo": "deploy", "ref_kind": "branch", "ref_value": "main"},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))

	// Exchange valid JWT -> post as bot -> replay refused -> end-tokens revokes bot token.
	validJWT, err := ti.MintToken(jwt.MapClaims{
		"sub":                 sub,
		"aud":                 aud,
		"exp":                 time.Now().Add(2 * time.Minute).Unix(),
		"jti":                 model.NewId(),
		"repository_id":       "101",
		"repository_owner_id": "202",
	})
	require.NoError(t, err)

	st, raw = w.exchange(identity.ID, validJWT)
	require.Equal(t, http.StatusOK, st, string(raw))
	var ex struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	require.NoError(t, json.Unmarshal(raw, &ex))
	assert.Equal(t, "Bearer", ex.TokenType)
	assert.NotEmpty(t, ex.AccessToken)

	// Replay of same JWT is refused with opaque 400 and exact reason in Activity Log.
	st2, raw2 := w.exchange(identity.ID, validJWT)
	assert.Equal(t, http.StatusBadRequest, st2)
	assert.Contains(t, string(raw2), "invalid_grant")
	assert.NotContains(t, string(raw2), "already used")
	ev := w.latestActivity(identity.ID)
	assert.Equal(t, model.WorkloadActivityResultRefused, ev.Result)
	assert.Equal(t, "Token already used", ev.Reason)

	// Issued bot token authenticates via GET /users/me and POST /posts.
	botAPI := model.NewAPIv4Client(w.baseURL())
	botAPI.SetToken(ex.AccessToken)
	me, _, err := botAPI.GetMe(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, identity.BotUserID, me.Id)

	post, _, err := botAPI.CreatePost(context.Background(), &model.Post{
		ChannelId: w.th.BasicChannel.Id,
		Message:   "Workload identity core Scenario 1 post",
	})
	require.NoError(t, err)
	assert.Equal(t, identity.BotUserID, post.UserId)

	// End all tokens -> next call gets 401.
	st, raw = w.admin(http.MethodPost, "/identities/"+identity.ID+"/end-tokens", nil)
	require.Equal(t, http.StatusOK, st, string(raw))
	_, postResp, err := botAPI.CreatePost(context.Background(), &model.Post{
		ChannelId: w.th.BasicChannel.Id,
		Message:   "Should fail after end-tokens",
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusUnauthorized, postResp.StatusCode)

	// Adversarial tokens + wrong subject all return opaque 400 invalid_grant with exact reason only in Activity Log.
	advCases := []struct {
		name       string
		mint       func() (string, error)
		wantReason string
	}{
		{
			name: "wrong subject",
			mint: func() (string, error) {
				return ti.MintToken(jwt.MapClaims{"sub": "repo:attacker/evil:ref:refs/heads/main", "aud": aud, "iat": time.Now().Add(2 * time.Second).Unix(), "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
			},
			wantReason: "Subject does not match",
		},
		{
			name: "unpublished key",
			mint: func() (string, error) {
				return ti.MintUnpublishedKeyToken(jwt.MapClaims{"sub": sub, "aud": aud, "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
			},
			wantReason: "signature",
		},
		{
			name: "wrong audience",
			mint: func() (string, error) {
				return ti.MintToken(jwt.MapClaims{"sub": sub, "aud": "https://other.example.com", "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
			},
			wantReason: "Audience",
		},
		{
			name: "expired",
			mint: func() (string, error) {
				return ti.MintToken(jwt.MapClaims{"sub": sub, "aud": aud, "exp": time.Now().Add(-2 * time.Minute).Unix(), "jti": model.NewId()})
			},
			wantReason: "expired",
		},
		{
			name: "alg none",
			mint: func() (string, error) {
				return ti.MintNoneAlgToken(jwt.MapClaims{"sub": sub, "aud": aud, "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
			},
			wantReason: "not allowed",
		},
		{
			name: "HS256 with public key",
			mint: func() (string, error) {
				return ti.MintHS256WithPublicKeyToken(jwt.MapClaims{"sub": sub, "aud": aud, "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
			},
			wantReason: "not allowed",
		},
	}

	for _, tc := range advCases {
		t.Run(tc.name, func(t *testing.T) {
			tok, mErr := tc.mint()
			require.NoError(t, mErr)
			st, body := w.exchange(identity.ID, tok)
			assert.Equal(t, http.StatusBadRequest, st)
			assert.Contains(t, string(body), `"invalid_grant"`)
			assert.NotContains(t, string(body), tc.wantReason)
			act := w.latestActivity(identity.ID)
			assert.Equal(t, model.WorkloadActivityResultRefused, act.Result)
			assert.Contains(t, act.Reason, tc.wantReason)
		})
	}
}

func TestWorkloadIdentitiesReportOnlyAndEnforcePolicy(t *testing.T) {
	w := newWITestHelper(t, true)
	aud := w.baseURL()
	ti, err := testissuer.New()
	require.NoError(t, err)
	t.Cleanup(ti.Close)

	st, raw := w.admin(http.MethodPost, "/issuers", map[string]any{
		"name":             "Policy Issuer",
		"template":         model.WorkloadIssuerTemplateGenericOIDC,
		"issuer_url":       ti.IssuerURL(),
		"key_source_type":  model.WorkloadKeySourceDiscovery,
		"allowed_algs":     []string{"RS256"},
		"default_audience": aud,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var issuer model.WorkloadIssuer
	require.NoError(t, json.Unmarshal(raw, &issuer))

	const label = "api-report-only"
	polBody := w.policyBody("API report only", "report_only", label, 1, 14)
	polBody["allowed_method_types"] = []string{"static_token"}
	st, raw = w.admin(http.MethodPost, "/policies", polBody)
	require.Equal(t, http.StatusCreated, st, string(raw))
	var pol model.WorkloadPolicy
	require.NoError(t, json.Unmarshal(raw, &pol))

	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":   "Report-Only Bot",
		"labels": []string{label},
		"create_bot": map[string]any{
			"username":     "wi-ro-bot-" + model.NewId()[:6],
			"display_name": "RO Bot",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var ident struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(raw, &ident))

	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/methods", map[string]any{
		"name":            "Generic",
		"type":            model.WorkloadAuthMethodOIDCFederation,
		"issuer_id":       issuer.ID,
		"template_params": map[string]string{"subject": "svc:ro"},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))

	mint := func() string {
		tok, mErr := ti.MintToken(jwt.MapClaims{"sub": "svc:ro", "aud": aud, "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
		require.NoError(t, mErr)
		return tok
	}

	// Report-only allows the request and records would_refuse.
	st, raw = w.exchange(ident.ID, mint())
	require.Equal(t, http.StatusOK, st, string(raw))
	ev := w.latestActivity(ident.ID)
	assert.Equal(t, model.WorkloadActivityResultAllowed, ev.Result)
	assert.Equal(t, "would_refuse", ev.ReportOnlyResult)
	assert.Contains(t, ev.ReportOnlyReason, "Method type oidc_federation is not allowed")
	assert.Equal(t, pol.ID, ev.PolicyID)

	// Policy list reports the report_only_refusals count.
	st, raw = w.admin(http.MethodGet, "/policies", nil)
	require.Equal(t, http.StatusOK, st)
	var views []struct {
		ID                 string `json:"id"`
		ReportOnlyRefusals int64  `json:"report_only_refusals"`
	}
	require.NoError(t, json.Unmarshal(raw, &views))
	var found bool
	for _, v := range views {
		if v.ID == pol.ID {
			found = true
			assert.GreaterOrEqual(t, v.ReportOnlyRefusals, int64(1))
		}
	}
	assert.True(t, found)

	// POST /policies/test previews a draft policy.
	draft := w.policyBody("API report only", "enforce", label, 1, 14)
	draft["id"] = pol.ID
	st, raw = w.admin(http.MethodPost, "/policies/test", map[string]any{
		"policy":       draft,
		"identity_ids": []string{ident.ID},
	})
	require.Equal(t, http.StatusOK, st, string(raw))
	var rows []struct {
		PolicyID   string `json:"policy_id"`
		PolicyMode string `json:"policy_mode"`
		IsDraft    bool   `json:"is_draft"`
	}
	require.NoError(t, json.Unmarshal(raw, &rows))
	require.Len(t, rows, 1)
	assert.Equal(t, pol.ID, rows[0].PolicyID)
	assert.Equal(t, "enforce", rows[0].PolicyMode)
	assert.True(t, rows[0].IsDraft)

	// Switch to enforce -> refuses with opaque 400 and logs policy reason.
	enforceBody := w.policyBody("API report only", "enforce", label, 1, 14)
	enforceBody["allowed_method_types"] = []string{"static_token"}
	st, raw = w.admin(http.MethodPut, "/policies/"+pol.ID, enforceBody)
	require.Equal(t, http.StatusOK, st, string(raw))

	st, raw = w.exchange(ident.ID, mint())
	assert.Equal(t, http.StatusBadRequest, st)
	assert.Contains(t, string(raw), "invalid_grant")
	ev = w.latestActivity(ident.ID)
	assert.Equal(t, model.WorkloadActivityResultRefused, ev.Result)
	assert.Contains(t, ev.Reason, "Method type oidc_federation is not allowed")
}

func TestWorkloadIdentitiesOwnerLiveness(t *testing.T) {
	w := newWITestHelper(t, true)
	aud := w.baseURL()
	ti, err := testissuer.New()
	require.NoError(t, err)
	t.Cleanup(ti.Close)

	st, raw := w.admin(http.MethodPost, "/issuers", map[string]any{
		"name":             "Owner Issuer",
		"template":         model.WorkloadIssuerTemplateGenericOIDC,
		"issuer_url":       ti.IssuerURL(),
		"key_source_type":  model.WorkloadKeySourceDiscovery,
		"allowed_algs":     []string{"RS256"},
		"default_audience": aud,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var issuer model.WorkloadIssuer
	require.NoError(t, json.Unmarshal(raw, &issuer))

	const label = "api-owners"
	st, raw = w.admin(http.MethodPost, "/policies", w.policyBody("Owner Liveness", "enforce", label, 2, 0.00001)) // ~0.86s grace
	require.Equal(t, http.StatusCreated, st, string(raw))

	ownerA := w.th.CreateUser(t)
	ownerB := w.th.CreateUser(t)

	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":      "Owner Liveness Identity",
		"labels":    []string{label},
		"owner_ids": []string{ownerA.Id, ownerB.Id},
		"create_bot": map[string]any{
			"username":     "wi-owner-bot-" + model.NewId()[:6],
			"display_name": "Owner Bot",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var ident struct {
		ID     string                       `json:"id"`
		Status model.WorkloadIdentityStatus `json:"status"`
	}
	require.NoError(t, json.Unmarshal(raw, &ident))
	assert.Equal(t, model.WorkloadIdentityStatusActive, ident.Status)

	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/methods", map[string]any{
		"name":            "Generic",
		"type":            model.WorkloadAuthMethodOIDCFederation,
		"issuer_id":       issuer.ID,
		"template_params": map[string]string{"subject": "svc:owners"},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))

	mint := func() string {
		tok, mErr := ti.MintToken(jwt.MapClaims{"sub": "svc:owners", "aud": aud, "exp": time.Now().Add(2 * time.Minute).Unix(), "jti": model.NewId()})
		require.NoError(t, mErr)
		return tok
	}

	// Issue a bot token while active.
	st, raw = w.exchange(ident.ID, mint())
	require.Equal(t, http.StatusOK, st, string(raw))
	var ex struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal(raw, &ex))

	// Deactivate ownerA -> immediately transitions to degraded via app.UpdateActive hook.
	_, appErr := w.th.App.UpdateActive(w.th.Context, ownerA, false)
	require.Nil(t, appErr)
	st, raw = w.admin(http.MethodGet, "/identities/"+ident.ID, nil)
	require.Equal(t, http.StatusOK, st)
	require.NoError(t, json.Unmarshal(raw, &ident))
	assert.Equal(t, model.WorkloadIdentityStatusDegraded, ident.Status)

	// Wait past the ~0.86s grace period -> next exchange suspends identity and revokes previously issued tokens.
	time.Sleep(1500 * time.Millisecond)
	st, raw = w.exchange(ident.ID, mint())
	assert.Equal(t, http.StatusBadRequest, st, string(raw))
	st, raw = w.admin(http.MethodGet, "/identities/"+ident.ID, nil)
	require.Equal(t, http.StatusOK, st)
	require.NoError(t, json.Unmarshal(raw, &ident))
	assert.Equal(t, model.WorkloadIdentityStatusSuspended, ident.Status)

	botAPI := model.NewAPIv4Client(w.baseURL())
	botAPI.SetToken(ex.AccessToken)
	_, resp, err := botAPI.GetMe(context.Background(), "")
	require.Error(t, err)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// Creating under the min_owners=2 policy with only 1 owner is rejected.
	ownerC := w.th.CreateUser(t)
	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":      "Under-owned Identity",
		"labels":    []string{label},
		"owner_ids": []string{ownerC.Id},
	})
	require.Equal(t, http.StatusBadRequest, st, string(raw))

	// Losing the last active owner suspends immediately with "No active owner".
	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":      "Single Owner Identity",
		"owner_ids": []string{ownerC.Id},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var single struct {
		ID           string                       `json:"id"`
		Status       model.WorkloadIdentityStatus `json:"status"`
		StatusReason string                       `json:"status_reason"`
	}
	require.NoError(t, json.Unmarshal(raw, &single))
	assert.Equal(t, model.WorkloadIdentityStatusActive, single.Status)

	_, appErr = w.th.App.UpdateActive(w.th.Context, ownerC, false)
	require.Nil(t, appErr)
	st, raw = w.admin(http.MethodGet, "/identities/"+single.ID, nil)
	require.Equal(t, http.StatusOK, st)
	require.NoError(t, json.Unmarshal(raw, &single))
	assert.Equal(t, model.WorkloadIdentityStatusSuspended, single.Status)
	assert.Equal(t, "No active owner", single.StatusReason)
}

func TestWorkloadIdentitiesStaticTokenAdoptionAndRevocation(t *testing.T) {
	w := newWITestHelper(t, true)
	owner2 := w.th.CreateUser(t)

	// Create a regular existing bot (not yet enforced) so we can create static PATs and adopt them.
	bot, botErr := w.th.App.CreateBot(w.th.Context, &model.Bot{
		Username: "wi-static-bot-" + model.NewId()[:6],
		OwnerId:  w.th.SystemAdminUser.Id,
	})
	require.Nil(t, botErr)

	const label = "api-static-expiry"
	polBody := w.policyBody("Static expiry policy", "enforce", label, 1, 14)
	polBody["static_rules"] = map[string]any{"expiry_required": true, "max_age_days": 30}
	st, raw := w.admin(http.MethodPost, "/policies", polBody)
	require.Equal(t, http.StatusCreated, st, string(raw))

	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":        "Adopted Bot Identity",
		"bot_user_id": bot.UserId,
		"labels":      []string{label},
		"owner_ids":   []string{w.th.SystemAdminUser.Id, owner2.Id},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var ident struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(raw, &ident))

	// Static token without expiry is refused by enforce policy.
	noExpiry, appErr := w.th.App.CreateUserAccessToken(w.th.Context, &model.UserAccessToken{
		UserId:      bot.UserId,
		Description: "no-expiry-pat",
	})
	require.Nil(t, appErr)
	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/methods", map[string]any{
		"type":     model.WorkloadAuthMethodStaticToken,
		"name":     "No Expiry",
		"token_id": noExpiry.Id,
	})
	assert.Equal(t, http.StatusBadRequest, st, string(raw))
	assert.Contains(t, string(raw), "Static credentials need an expiry")

	// Static token with expiry is adopted by reference (raw token never returned).
	expiresAt := time.Now().Add(24 * time.Hour).UnixMilli()
	withExpiry, appErr := w.th.App.CreateUserAccessToken(w.th.Context, &model.UserAccessToken{
		UserId:      bot.UserId,
		Description: "valid-expiry-pat",
		ExpiresAt:   expiresAt,
	})
	require.Nil(t, appErr)
	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/methods", map[string]any{
		"type":     model.WorkloadAuthMethodStaticToken,
		"name":     "Adopted PAT",
		"token_id": withExpiry.Id,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	assert.NotContains(t, string(raw), withExpiry.Token)

	// Duplicate adoption returns 409.
	st, _ = w.admin(http.MethodPost, "/identities/"+ident.ID+"/methods", map[string]any{
		"type":     model.WorkloadAuthMethodStaticToken,
		"name":     "Dup PAT",
		"token_id": withExpiry.Id,
	})
	assert.Equal(t, http.StatusConflict, st)

	// Token works and appears in GET /identities/{id}/bot-tokens with last_used_at.
	botAPI := model.NewAPIv4Client(w.baseURL())
	botAPI.SetToken(withExpiry.Token)
	_, _, err := botAPI.GetMe(context.Background(), "")
	require.NoError(t, err)

	st, raw = w.admin(http.MethodGet, "/identities/"+ident.ID+"/bot-tokens", nil)
	require.Equal(t, http.StatusOK, st, string(raw))
	assert.NotContains(t, string(raw), withExpiry.Token)
	var toks []workloadBotTokenView
	require.NoError(t, json.Unmarshal(raw, &toks))
	var found bool
	for _, tk := range toks {
		if tk.ID == withExpiry.Id {
			found = true
			assert.True(t, tk.Adopted)
			assert.Greater(t, tk.CreateAt, int64(0))
			assert.Greater(t, tk.LastUsedAt, int64(0))
		}
	}
	assert.True(t, found)

	// Decision #3: End all tokens revokes the adopted static PAT immediately!
	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/end-tokens", nil)
	require.Equal(t, http.StatusOK, st, string(raw))
	_, resp, err := botAPI.GetMe(context.Background(), "")
	require.Error(t, err)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestWorkloadIdentitiesWebhookAdoptRotateAndPresentation(t *testing.T) {
	w := newWITestHelper(t, true)
	aud := w.baseURL()
	owner2 := w.th.CreateUser(t)
	ti, err := testissuer.New()
	require.NoError(t, err)
	t.Cleanup(ti.Close)

	st, raw := w.admin(http.MethodPost, "/issuers", map[string]any{
		"name":             "Webhook Issuer",
		"template":         model.WorkloadIssuerTemplateGenericOIDC,
		"issuer_url":       ti.IssuerURL(),
		"key_source_type":  model.WorkloadKeySourceDiscovery,
		"allowed_algs":     []string{"RS256"},
		"default_audience": aud,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var issuer model.WorkloadIssuer
	require.NoError(t, json.Unmarshal(raw, &issuer))

	// Create an unmanaged incoming webhook and a plugin-owned bot.
	legacyHook, _, err := w.th.SystemAdminClient.CreateIncomingWebhook(context.Background(), &model.IncomingWebhook{
		ChannelId:   w.th.BasicChannel.Id,
		DisplayName: "Legacy Hook " + model.NewId()[:6],
	})
	require.NoError(t, err)

	pluginBot, appErr := w.th.App.CreateBot(w.th.Context, &model.Bot{
		Username: "plugin-bot-" + model.NewId()[:6],
		OwnerId:  "com.example.someplugin",
	})
	require.Nil(t, appErr)

	// Unmanaged list hides raw webhook ID and marks plugin-owned bot as not adoptable.
	st, raw = w.admin(http.MethodGet, "/unmanaged", nil)
	require.Equal(t, http.StatusOK, st, string(raw))
	assert.NotContains(t, string(raw), legacyHook.Id)

	var unm struct {
		Bots     []workloadUnmanagedBot     `json:"bots"`
		Webhooks []workloadUnmanagedWebhook `json:"webhooks"`
	}
	require.NoError(t, json.Unmarshal(raw, &unm))
	var hookRef string
	for _, h := range unm.Webhooks {
		if h.DisplayName == legacyHook.DisplayName {
			hookRef = h.Ref
		}
	}
	require.NotEmpty(t, hookRef)
	var sawPluginBot bool
	for _, b := range unm.Bots {
		if b.UserID == pluginBot.UserId {
			sawPluginBot = true
			assert.False(t, b.Adoptable)
		}
	}
	assert.True(t, sawPluginBot)

	// Create webhook-only identity (no bot — Decision #9).
	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":      "Webhook-Only Identity",
		"owner_ids": []string{w.th.SystemAdminUser.Id, owner2.Id},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var ident struct {
		ID        string `json:"id"`
		BotUserID string `json:"bot_user_id"`
	}
	require.NoError(t, json.Unmarshal(raw, &ident))
	assert.Empty(t, ident.BotUserID)

	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/methods", map[string]any{
		"name":            "Generic WH",
		"type":            model.WorkloadAuthMethodOIDCFederation,
		"issuer_id":       issuer.ID,
		"template_params": map[string]string{"subject": "svc:alerts"},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))

	// Adopt unmanaged webhook by HMAC ref (Decision #2: legacy URL stays active until rotate).
	st, raw = w.admin(http.MethodPost, "/unmanaged/webhooks/"+hookRef+"/adopt", map[string]any{"identity_id": ident.ID})
	require.Equal(t, http.StatusCreated, st, string(raw))
	assert.NotContains(t, string(raw), legacyHook.Id)
	var binding model.WorkloadTargetBinding
	require.NoError(t, json.Unmarshal(raw, &binding))
	assert.True(t, binding.LegacyURLActive)

	// Second adopt fails with 404.
	st, _ = w.admin(http.MethodPost, "/unmanaged/webhooks/"+hookRef+"/adopt", map[string]any{"identity_id": ident.ID})
	assert.Equal(t, http.StatusNotFound, st)

	// Legacy /hooks/{id} still works while adopted (before rotate).
	st, raw = w.postLegacyHook(legacyHook.Id, "", "Legacy post before rotate")
	require.Equal(t, http.StatusOK, st, string(raw))

	// Caller URL accepts federated bearer token and allows reuse by default.
	mint := func(sub string) string {
		tok, mErr := ti.MintToken(jwt.MapClaims{
			"sub": sub,
			"aud": aud,
			"iat": time.Now().Unix(),
			"exp": time.Now().Add(2 * time.Minute).Unix(),
			"jti": model.NewId(),
		})
		require.NoError(t, mErr)
		return tok
	}
	tok1 := mint("svc:alerts")
	for i := range 2 {
		st, raw = w.presentWebhook(binding.ID, tok1, fmt.Sprintf("Caller URL post %d", i))
		require.Equal(t, http.StatusOK, st, string(raw))
	}

	// Refusals are identical opaque 401s and never leak webhook ID or reason.
	stMissing, bodyMissing := w.presentWebhook(binding.ID, "", "nope")
	stGarbage, bodyGarbage := w.presentWebhook(binding.ID, "not-a-jwt", "nope")
	stWrongSub, bodyWrongSub := w.presentWebhook(binding.ID, mint("svc:evil"), "nope")
	assert.Equal(t, http.StatusUnauthorized, stMissing)
	assert.Equal(t, http.StatusUnauthorized, stGarbage)
	assert.Equal(t, http.StatusUnauthorized, stWrongSub)
	assert.Equal(t, string(bodyMissing), string(bodyGarbage))
	assert.Equal(t, string(bodyMissing), string(bodyWrongSub))
	assert.NotContains(t, string(bodyWrongSub), legacyHook.Id)
	assert.NotContains(t, string(bodyWrongSub), "Subject")

	ev := w.latestActivity(ident.ID)
	assert.Equal(t, model.WorkloadActivityResultRefused, ev.Result)
	assert.Equal(t, "Subject does not match", ev.Reason)
	assert.Equal(t, model.MaskTargetRef(model.TargetKindIncomingWebhook, legacyHook.Id), ev.TargetRef)

	// Decision #3: Suspend revokes pre-existing webhook JWT (remains refused after Resume; fresh JWT works).
	st, _ = w.admin(http.MethodPost, "/identities/"+ident.ID+"/suspend", nil)
	require.Equal(t, http.StatusOK, st)
	st, _ = w.presentWebhook(binding.ID, tok1, "blocked while suspended")
	assert.Equal(t, http.StatusUnauthorized, st)

	st, _ = w.admin(http.MethodPost, "/identities/"+ident.ID+"/resume", nil)
	require.Equal(t, http.StatusOK, st)
	st, _ = w.presentWebhook(binding.ID, tok1, "old token stays revoked after resume")
	assert.Equal(t, http.StatusUnauthorized, st)

	time.Sleep(1100 * time.Millisecond)
	tok2 := mint("svc:alerts")
	st, raw = w.presentWebhook(binding.ID, tok2, "fresh token works after resume")
	require.Equal(t, http.StatusOK, st, string(raw))

	// Rotate webhook: disables legacy URL immediately, sets LegacyURLActive=false, Caller URL still works.
	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/bindings/"+binding.ID+"/rotate", nil)
	require.Equal(t, http.StatusOK, st, string(raw))
	assert.NotContains(t, string(raw), legacyHook.Id)
	var rotated model.WorkloadTargetBinding
	require.NoError(t, json.Unmarshal(raw, &rotated))
	assert.False(t, rotated.LegacyURLActive)

	st, _ = w.postLegacyHook(legacyHook.Id, "", "legacy URL must fail after rotate")
	assert.NotEqual(t, http.StatusOK, st)

	st, raw = w.presentWebhook(binding.ID, tok2, "caller URL works after rotate")
	require.Equal(t, http.StatusOK, st, string(raw))

	// Inline webhook creation sets UseWorkloadIdentity=true and never exposes raw secret.
	st, raw = w.admin(http.MethodPost, "/identities/"+ident.ID+"/bindings", map[string]any{
		"kind": model.TargetKindIncomingWebhook,
		"create_webhook": map[string]any{
			"channel_id":   w.th.BasicChannel.Id,
			"display_name": "Inline Managed Webhook",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var inlineBinding model.WorkloadTargetBinding
	require.NoError(t, json.Unmarshal(raw, &inlineBinding))
	assert.False(t, inlineBinding.LegacyURLActive)
	assert.Contains(t, inlineBinding.TargetRef, "…")

	st, raw = w.presentWebhook(inlineBinding.ID, tok2, "inline webhook caller URL post")
	require.Equal(t, http.StatusOK, st, string(raw))

	// Policy with require_single_use_webhook_tokens refuses replay of the same webhook JWT.
	const singleUseLabel = "api-single-use-wh"
	suPol := w.policyBody("Single-use webhook", "enforce", singleUseLabel, 1, 14)
	suPol["token_rules"] = map[string]any{
		"default_lifetime_secs":             900,
		"max_lifetime_secs":                 3600,
		"require_single_use_webhook_tokens": true,
	}
	st, raw = w.admin(http.MethodPost, "/policies", suPol)
	require.Equal(t, http.StatusCreated, st, string(raw))

	st, raw = w.admin(http.MethodPut, "/identities/"+ident.ID, map[string]any{
		"name":   "Webhook-Only Identity",
		"labels": []string{singleUseLabel},
	})
	require.Equal(t, http.StatusOK, st, string(raw))

	tokSingle := mint("svc:alerts")
	st, raw = w.presentWebhook(inlineBinding.ID, tokSingle, "first use succeeds")
	require.Equal(t, http.StatusOK, st, string(raw))
	st, _ = w.presentWebhook(inlineBinding.ID, tokSingle, "replay must fail")
	assert.Equal(t, http.StatusUnauthorized, st)
	ev = w.latestActivity(ident.ID)
	assert.Equal(t, "Token already used", ev.Reason)

	// Policy with exchange_required refuses direct webhook presentation.
	const exReqLabel = "api-exchange-req-wh"
	exPol := w.policyBody("Exchange required", "enforce", exReqLabel, 1, 14)
	exPol["token_rules"] = map[string]any{
		"default_lifetime_secs": 900,
		"max_lifetime_secs":     3600,
		"exchange_required":     true,
	}
	st, raw = w.admin(http.MethodPost, "/policies", exPol)
	require.Equal(t, http.StatusCreated, st, string(raw))
	st, raw = w.admin(http.MethodPut, "/identities/"+ident.ID, map[string]any{
		"name":   "Webhook-Only Identity",
		"labels": []string{exReqLabel},
	})
	require.Equal(t, http.StatusOK, st, string(raw))

	st, _ = w.presentWebhook(inlineBinding.ID, mint("svc:alerts"), "blocked by exchange_required")
	assert.Equal(t, http.StatusUnauthorized, st)
	ev = w.latestActivity(ident.ID)
	assert.Contains(t, ev.Reason, "requires a token exchange")
}

func TestWorkloadIdentitiesPhase0SecurityInvariants(t *testing.T) {
	w := newWITestHelper(t, true)

	// 1. Legacy webhook creation ignores client-supplied use_workload_identity=true.
	createdHook, _, err := w.th.SystemAdminClient.CreateIncomingWebhook(context.Background(), &model.IncomingWebhook{
		ChannelId:           w.th.BasicChannel.Id,
		DisplayName:         "Client-Flagged Hook",
		UseWorkloadIdentity: true,
	})
	require.NoError(t, err)
	assert.False(t, createdHook.UseWorkloadIdentity, "use_workload_identity must be server-managed")

	// 2. Duplicate webhook binding returns 409 Conflict.
	st, raw := w.admin(http.MethodPost, "/identities", map[string]any{
		"name": "Phase0 Identity A",
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var identA struct {
		ID     string                       `json:"id"`
		Status model.WorkloadIdentityStatus `json:"status"`
	}
	require.NoError(t, json.Unmarshal(raw, &identA))
	// Single-owner identity starts active under default policy (min_owners: 1).
	assert.Equal(t, model.WorkloadIdentityStatusActive, identA.Status)

	st, raw = w.admin(http.MethodPost, "/identities", map[string]any{
		"name": "Phase0 Identity B",
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var identB struct{ ID string }
	require.NoError(t, json.Unmarshal(raw, &identB))

	st, raw = w.admin(http.MethodPost, "/identities/"+identA.ID+"/bindings", map[string]any{
		"kind":       "incoming_webhook",
		"target_ref": createdHook.Id,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))

	st, _ = w.admin(http.MethodPost, "/identities/"+identB.ID+"/bindings", map[string]any{
		"kind":       "incoming_webhook",
		"target_ref": createdHook.Id,
	})
	assert.Equal(t, http.StatusConflict, st, "one webhook must not be bound to two identities")

	// 3. Inline webhook binding creates a workload-enforced webhook; unlinking without delete_webhook=true returns 409.
	st, raw = w.admin(http.MethodPost, "/identities/"+identA.ID+"/bindings", map[string]any{
		"kind": "incoming_webhook",
		"create_webhook": map[string]any{
			"channel_id":   w.th.BasicChannel.Id,
			"display_name": "Enforced Inline Hook",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var inlineBinding struct{ ID string }
	require.NoError(t, json.Unmarshal(raw, &inlineBinding))

	storedBinding, bErr := w.th.App.Srv().Store().WorkloadIdentity().GetBinding(w.th.Context, inlineBinding.ID)
	require.NoError(t, bErr)
	enforcedHookID := storedBinding.TargetRef

	// 4. Managed webhook fails closed (401) even if FeatureFlags.WorkloadIdentities is turned OFF.
	w.th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.WorkloadIdentities = false
	})
	st, _ = w.postLegacyHook(enforcedHookID, "", "should fail closed while flag is off")
	assert.Equal(t, http.StatusUnauthorized, st, "enforced webhook must fail closed when feature flag is off")

	w.th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.WorkloadIdentities = true
	})

	// 5. Deleting an enforced webhook binding without delete_webhook=true is refused; with delete_webhook=true deletes the webhook.
	st, _ = w.admin(http.MethodDelete, "/identities/"+identA.ID+"/bindings/"+inlineBinding.ID, nil)
	assert.Equal(t, http.StatusConflict, st)

	st, _ = w.admin(http.MethodDelete, "/identities/"+identA.ID+"/bindings/"+inlineBinding.ID+"?delete_webhook=true", nil)
	assert.Equal(t, http.StatusNoContent, st)
	_, hErr := w.th.App.GetIncomingWebhook(enforcedHookID)
	assert.NotNil(t, hErr, "enforced webhook should be deleted with its binding")

	// 6. Inline bot creation honors ServiceSettings.EnableBotAccountCreation.
	w.th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableBotAccountCreation = false
	})
	st, _ = w.admin(http.MethodPost, "/identities", map[string]any{
		"name": "Disabled Bot Creation",
		"create_bot": map[string]any{
			"username":     "wi-disabled-bot",
			"display_name": "Disabled Bot",
		},
	})
	assert.Equal(t, http.StatusForbidden, st)
	w.th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableBotAccountCreation = true
	})
}

func TestWorkloadIdentitiesUnifiedCredentialsAndPhase3Guardrails(t *testing.T) {
	w := newWITestHelper(t, true)

	// 1. Atomic unified creation: bot + webhook + initial client_credentials method.
	st, raw := w.admin(http.MethodPost, "/identities", map[string]any{
		"name": "Unified Service Identity",
		"create_bot": map[string]any{
			"username":     "wi-unified-bot",
			"display_name": "Unified Bot",
			"post_all":     true,
		},
		"create_webhooks": []map[string]any{
			{
				"channel_id":     w.th.BasicChannel.Id,
				"display_name":   "Unified Hook",
				"channel_locked": true,
				"act_as_bot":     true,
			},
		},
		"initial_method": map[string]any{
			"name": "Primary Client Secret",
			"type": "client_credentials",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var created struct {
		ID               string `json:"id"`
		BotUserID        string `json:"bot_user_id"`
		IssuedCredential *struct {
			MethodID     string `json:"method_id"`
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		} `json:"issued_credential"`
		Bindings []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"bindings"`
	}
	require.NoError(t, json.Unmarshal(raw, &created))
	require.NotNil(t, created.IssuedCredential)
	require.NotEmpty(t, created.IssuedCredential.ClientID)
	require.NotEmpty(t, created.IssuedCredential.ClientSecret)
	// Secret hash must never leak in GET response.
	_, getRaw := w.admin(http.MethodGet, "/identities/"+created.ID, nil)
	assert.NotContains(t, string(getRaw), created.IssuedCredential.ClientSecret)
	assert.NotContains(t, string(getRaw), "secret_hash")

	// 2. Exchange client_credentials for short-lived bot token via form body.
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {created.IssuedCredential.ClientID},
		"client_secret": {created.IssuedCredential.ClientSecret},
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/token"), strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := w.client.Do(req)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
	var ex struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	require.NoError(t, json.Unmarshal(body, &ex))
	require.NotEmpty(t, ex.AccessToken)

	// Exchanged bot token authenticates as the bot.
	botClient := model.NewAPIv4Client(w.baseURL())
	botClient.SetToken(ex.AccessToken)
	me, _, err := botClient.GetMe(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, created.BotUserID, me.Id)

	// 3. Rotate client_credentials secret with overlap: both old and new secrets work.
	st, raw = w.admin(http.MethodPost, "/identities/"+created.ID+"/methods/"+created.IssuedCredential.MethodID+"/rotate", map[string]any{
		"overlap_hours": 1,
	})
	require.Equal(t, http.StatusOK, st, string(raw))
	var rotated struct {
		ClientSecret string `json:"client_secret"`
	}
	require.NoError(t, json.Unmarshal(raw, &rotated))
	require.NotEmpty(t, rotated.ClientSecret)
	require.NotEqual(t, created.IssuedCredential.ClientSecret, rotated.ClientSecret)

	// Old secret still works via HTTP Basic Auth during overlap.
	reqBasic, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/token"), strings.NewReader("grant_type=client_credentials"))
	require.NoError(t, err)
	reqBasic.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBasic.SetBasicAuth(created.IssuedCredential.ClientID, created.IssuedCredential.ClientSecret)
	resp, err = w.client.Do(reqBasic)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Wrong secret returns opaque 400 invalid_grant.
	reqBad, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/token"), strings.NewReader("grant_type=client_credentials"))
	require.NoError(t, err)
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBad.SetBasicAuth(created.IssuedCredential.ClientID, "wrong-secret")
	resp, err = w.client.Do(reqBad)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	// 4. Disabling the method via PUT blocks exchange immediately.
	st, raw = w.admin(http.MethodPut, "/identities/"+created.ID+"/methods/"+created.IssuedCredential.MethodID, map[string]any{
		"enabled": false,
	})
	require.Equal(t, http.StatusOK, st, string(raw))
	reqDisabled, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/token"), strings.NewReader("grant_type=client_credentials"))
	require.NoError(t, err)
	reqDisabled.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqDisabled.SetBasicAuth(created.IssuedCredential.ClientID, rotated.ClientSecret)
	resp, err = w.client.Do(reqDisabled)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	// 5. Mint a governed static_token directly on the workload-managed bot; verify it works and revokes on suspend.
	st, raw = w.admin(http.MethodPost, "/identities/"+created.ID+"/methods", map[string]any{
		"name":         "Governed Static Key",
		"type":         "static_token",
		"create_token": true,
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var minted struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(raw, &minted))
	require.NotEmpty(t, minted.Token)

	staticClient := model.NewAPIv4Client(w.baseURL())
	staticClient.SetToken(minted.Token)
	me, _, err = staticClient.GetMe(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, created.BotUserID, me.Id)

	st, _ = w.admin(http.MethodPost, "/identities/"+created.ID+"/suspend", nil)
	require.Equal(t, http.StatusOK, st)
	_, httpResp, err := staticClient.GetMe(context.Background(), "")
	require.Error(t, err)
	assert.Equal(t, http.StatusUnauthorized, httpResp.StatusCode)

	// 6. Hydrated workload_identity summary appears on GET /api/v4/bots and GET /api/v4/hooks/incoming.
	botGot, _, err := w.th.SystemAdminClient.GetBot(context.Background(), created.BotUserID, "")
	require.NoError(t, err)
	require.NotNil(t, botGot.WorkloadIdentity)
	assert.Equal(t, created.ID, botGot.WorkloadIdentity.IdentityID)
	assert.Equal(t, "Unified Service Identity", botGot.WorkloadIdentity.IdentityName)
	assert.True(t, botGot.WorkloadIdentity.Enforced)

	hooks, _, err := w.th.SystemAdminClient.GetIncomingWebhooksForTeam(context.Background(), w.th.BasicTeam.Id, 0, 50, "")
	require.NoError(t, err)
	var foundSummary *model.WorkloadIdentitySummary
	for _, h := range hooks {
		if h.WorkloadIdentity != nil && h.WorkloadIdentity.IdentityID == created.ID {
			foundSummary = h.WorkloadIdentity
			break
		}
	}
	require.NotNil(t, foundSummary, "managed webhook must include hydrated workload_identity summary")
	assert.True(t, foundSummary.Enforced)

	// 7. Phase 3 policy guardrail: enforce policy disallowing webhook_secret blocks legacy POST /api/v4/hooks/incoming.
	pol := map[string]any{
		"name":                 "No Legacy Secret Webhooks",
		"position":             1,
		"mode":                 "enforce",
		"applies_to":           map[string]any{"all": true, "target_kinds": []string{"incoming_webhook"}},
		"allowed_method_types": []string{"oidc_federation", "client_credentials"},
		"allowed_target_kinds": []string{"incoming_webhook"},
		"token_rules":          map[string]any{"default_lifetime_secs": 900, "max_lifetime_secs": 3600},
		"owner_rules":          map[string]any{"min_owners": 1, "grace_period_days": 14},
	}
	st, raw = w.admin(http.MethodPost, "/policies", pol)
	require.Equal(t, http.StatusCreated, st, string(raw))

	_, hookResp, hookErr := w.th.SystemAdminClient.CreateIncomingWebhook(context.Background(), &model.IncomingWebhook{
		ChannelId:   w.th.BasicChannel.Id,
		DisplayName: "Blocked Legacy Hook",
	})
	require.Error(t, hookErr)
	assert.Equal(t, http.StatusForbidden, hookResp.StatusCode)
}

func TestWorkloadIdentityFableNeonRegressions(t *testing.T) {
	w := newWITestHelper(t, true)

	// 1. Mass-assignment regression: POST /users/{bot_id}/tokens with forged workload_identity_id is rejected on enforced bots.
	st, raw := w.admin(http.MethodPost, "/identities", map[string]any{
		"name":       "Enforced Bot Identity",
		"create_bot": map[string]any{"username": "enforced-" + model.NewId()[:6], "display_name": "Enforced"},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var created struct {
		ID        string `json:"id"`
		BotUserID string `json:"bot_user_id"`
	}
	require.NoError(t, json.Unmarshal(raw, &created))

	forgedBody, _ := json.Marshal(map[string]any{
		"description":          "forged pat",
		"workload_identity_id": created.ID,
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.baseURL()+"/api/v4/users/"+created.BotUserID+"/tokens", bytes.NewReader(forgedBody))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+w.th.SystemAdminClient.AuthToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// 2. Failed creation with invalid owner rolls back inline-created bot (no active orphan bot).
	orphanUsername := "orphan-" + model.NewId()[:6]
	st, _ = w.admin(http.MethodPost, "/identities", map[string]any{
		"name":       "Orphan Test",
		"owner_ids":  []string{"nonexistent-user-id-123456"},
		"create_bot": map[string]any{"username": orphanUsername, "display_name": "Orphan"},
	})
	assert.Equal(t, http.StatusBadRequest, st)
	if u, uErr := w.th.App.GetUserByUsername(orphanUsername); uErr == nil && u != nil {
		assert.NotZero(t, u.DeleteAt, "inline bot must be deactivated on rollback")
	}

	// 3. Policy reordering via PUT /policies/{id} persists new position.
	st, raw = w.admin(http.MethodPost, "/policies", map[string]any{
		"name":                 "Reorderable Policy",
		"mode":                 "report_only",
		"applies_to":           map[string]any{"labels": []string{"reorder"}},
		"allowed_method_types": []string{"oidc_federation"},
		"allowed_target_kinds": []string{"bot_login"},
		"token_rules":          map[string]any{"default_lifetime_secs": 900, "max_lifetime_secs": 3600},
		"owner_rules":          map[string]any{"min_owners": 1, "grace_period_days": 14},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var pol model.WorkloadPolicy
	require.NoError(t, json.Unmarshal(raw, &pol))
	pol.Position = 42
	st, raw = w.admin(http.MethodPut, "/policies/"+pol.ID, pol)
	require.Equal(t, http.StatusOK, st, string(raw))
	var updatedPol model.WorkloadPolicy
	require.NoError(t, json.Unmarshal(raw, &updatedPol))
	assert.Equal(t, 42, updatedPol.Position)

	// 4. Plaintext http:// JWKSURL is rejected on issuer validation.
	st, raw = w.admin(http.MethodPost, "/issuers", map[string]any{
		"name":            "Bad JWKS",
		"issuer_url":      "https://idp.example.com",
		"key_source_type": "jwks_url",
		"jwks_url":        "http://idp.example.com/jwks.json",
		"allowed_algs":    []string{"RS256"},
	})
	assert.Equal(t, http.StatusBadRequest, st, string(raw))
}

func TestWorkloadIdentityWebhookClientCredentialsAndAllowedChannels(t *testing.T) {
	w := newWITestHelper(t, true)
	ch1 := w.th.BasicChannel
	ch2 := w.th.CreatePublicChannel(t)
	ch3 := w.th.CreatePublicChannel(t)

	// Create a webhook-only identity (no bot) with client_credentials and two approved channels (ch1 + ch2).
	st, raw := w.admin(http.MethodPost, "/identities", map[string]any{
		"name": "Webhook Only Multi-Channel",
		"create_webhooks": []map[string]any{{
			"channel_id":          ch1.Id,
			"display_name":        "Alerts Hook",
			"allowed_channel_ids": []string{ch2.Id},
		}},
		"initial_method": map[string]any{
			"name": "Webhook Client Secret",
			"type": "client_credentials",
		},
	})
	require.Equal(t, http.StatusCreated, st, string(raw))
	var created struct {
		ID               string `json:"id"`
		BotUserID        string `json:"bot_user_id"`
		IssuedCredential struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		} `json:"issued_credential"`
		Bindings []struct {
			ID string `json:"id"`
		} `json:"bindings"`
	}
	require.NoError(t, json.Unmarshal(raw, &created))
	assert.Empty(t, created.BotUserID)
	require.NotEmpty(t, created.IssuedCredential.ClientID)
	require.NotEmpty(t, created.IssuedCredential.ClientSecret)
	require.Len(t, created.Bindings, 1)

	callHook := func(secret, channelName, text string) int {
		payload := map[string]any{"text": text}
		if channelName != "" {
			payload["channel"] = channelName
		}
		b, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.wiURL("/hooks/"+created.Bindings[0].ID), bytes.NewReader(b))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth(created.IssuedCredential.ClientID, secret)
		resp, err := w.client.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		return resp.StatusCode
	}

	// Default channel (ch1) and approved extra channel (ch2) succeed; unapproved channel (ch3) is refused (403); bad secret is 401.
	assert.Equal(t, http.StatusOK, callHook(created.IssuedCredential.ClientSecret, "", "hello default"))
	assert.Equal(t, http.StatusOK, callHook(created.IssuedCredential.ClientSecret, ch2.Name, "hello approved ch2"))
	assert.Equal(t, http.StatusForbidden, callHook(created.IssuedCredential.ClientSecret, ch3.Name, "blocked ch3"))
	assert.Equal(t, http.StatusUnauthorized, callHook("wrong-secret", "", "blocked bad secret"))
}
