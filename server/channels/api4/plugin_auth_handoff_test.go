// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/config"
)

func postPluginAuthHandoff(t *testing.T, baseURL string, body map[string]any, headers map[string]string, cookies []*http.Cookie) (*http.Response, []byte) {
	t.Helper()
	rawBody, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/api/v4/users/me/plugin_auth_handoff", bytes.NewReader(rawBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var buf bytes.Buffer
	_, err = buf.ReadFrom(resp.Body)
	require.NoError(t, err)
	return resp, buf.Bytes()
}

func TestCreatePluginAuthHandoff(t *testing.T) {
	th := Setup(t).InitBasic(t)

	auditPath := filepath.Join(t.TempDir(), "audit.log")
	auditCfg, err := config.MloggerConfigFromAuditConfig(model.ExperimentalAuditSettings{
		FileEnabled: model.NewPointer(true),
		FileName:    model.NewPointer(auditPath),
	}, nil)
	require.NoError(t, err)
	require.NoError(t, th.Server.Audit.Configure(auditCfg))

	t.Run("unauthenticated request rejected", func(t *testing.T) {
		resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start",
		}, nil, nil)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("cookie auth requires valid X-CSRF-Token", func(t *testing.T) {
		cookieSession := &model.Session{
			UserId: th.BasicUser.Id,
			Roles:  th.BasicUser.GetRawRoles(),
			Props:  map[string]string{},
		}
		csrf := cookieSession.GenerateCSRF()
		cookieSession, appErr := th.App.CreateSession(th.Context, cookieSession)
		require.Nil(t, appErr)

		cookies := []*http.Cookie{
			{Name: model.SessionCookieToken, Value: cookieSession.Token},
			{Name: model.SessionCookieCsrf, Value: csrf},
			{Name: model.SessionCookieUser, Value: th.BasicUser.Id},
		}

		// Missing CSRF header fails.
		resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start",
		}, nil, cookies)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		// X-Requested-With alone is not sufficient for cookie-authenticated handoff minting.
		resp, _ = postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start",
		}, map[string]string{
			model.HeaderRequestedWith: model.HeaderRequestedWithXML,
		}, cookies)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		// Valid X-CSRF-Token succeeds and mints a token.
		resp, raw := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start?foo=bar",
		}, map[string]string{
			model.HeaderCsrfToken: csrf,
		}, cookies)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))

		var payload pluginAuthHandoffResponse
		require.NoError(t, json.Unmarshal(raw, &payload))
		assert.Len(t, payload.Token, model.TokenSize)
		assert.Len(t, payload.Code, 6)

		// Verify audit record was emitted with actor, success, path-only target_path,
		// and NEVER the token or query parameters.
		require.NoError(t, th.Server.Audit.Flush())
		auditBytes, readErr := os.ReadFile(auditPath)
		require.NoError(t, readErr)
		auditContent := string(auditBytes)
		assert.NotContains(t, auditContent, payload.Token, "audit log must never contain handoff token")
		assert.NotContains(t, auditContent, "foo=bar", "audit log must strip query parameters from target_path")

		var found map[string]any
		for line := range strings.SplitSeq(strings.TrimSpace(auditContent), "\n") {
			if line == "" {
				continue
			}
			var rec map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &rec))
			if rec[model.AuditKeyEventName] == model.AuditEventCreatePluginAuthHandoff && rec[model.AuditKeyStatus] == model.AuditStatusSuccess {
				found = rec
			}
		}
		require.NotNil(t, found, "expected successful createPluginAuthHandoff audit record")
		actor := found[model.AuditKeyActor].(map[string]any)
		assert.Equal(t, th.BasicUser.Id, actor["user_id"])
		event := found[model.AuditKeyEvent].(map[string]any)
		params := event["parameters"].(map[string]any)
		assert.Equal(t, "/plugins/myplugin/oauth/start", params["target_path"])
	})

	t.Run("bot caller rejected", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableBotAccountCreation = true
		})
		bot, _, err := th.SystemAdminClient.CreateBot(context.Background(), &model.Bot{
			Username:    "handoffbot" + model.NewId(),
			DisplayName: "Handoff Bot",
		})
		require.NoError(t, err)
		botToken, _, err := th.SystemAdminClient.CreateUserAccessToken(context.Background(), bot.UserId, "bot token", 0)
		require.NoError(t, err)

		resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start",
		}, map[string]string{
			model.HeaderAuth: model.HeaderBearer + " " + botToken.Token,
		}, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("personal access token caller rejected", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableUserAccessTokens = true
		})

		pat, _, err := th.SystemAdminClient.CreateUserAccessToken(context.Background(), th.SystemAdminUser.Id, "test pat", 0)
		require.NoError(t, err)

		resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start",
		}, map[string]string{
			model.HeaderAuth: model.HeaderBearer + " " + pat.Token,
		}, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("rejects invalid target_path inputs", func(t *testing.T) {
		badTargets := []string{
			"",
			"/api/v4/users/me",
			"https://evil.com/plugins/myplugin/oauth",
			"//evil.com/plugins/myplugin/oauth",
			`/\evil.com/plugins/myplugin/oauth`,
			"/plugins/../api/v4/users/me",
			"/plugins/%2e%2e/api/v4/users/me",
			"/%2f/evil.com/plugins/myplugin/oauth",
			"/plugins/myplugin/oauth%2fnext",
			"/plugins/",
		}

		// Rotate users every 4 calls so validation assertions stay below the per-user rate limit burst.
		var authToken string
		for i, target := range badTargets {
			if i%4 == 0 {
				u := th.CreateUser(t)
				c := th.CreateClient()
				_, _, err := c.Login(context.Background(), u.Username, u.Password)
				require.NoError(t, err)
				authToken = c.AuthToken
			}
			resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
				"target_path": target,
			}, map[string]string{
				model.HeaderAuth: model.HeaderBearer + " " + authToken,
			}, nil)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "target_path=%q should be rejected", target)
		}
	})

	t.Run("rate-limited per user", func(t *testing.T) {
		userA := th.CreateUser(t)
		clientA := th.CreateClient()
		_, _, err := clientA.Login(context.Background(), userA.Username, userA.Password)
		require.NoError(t, err)

		userB := th.CreateUser(t)
		clientB := th.CreateClient()
		_, _, err = clientB.Login(context.Background(), userB.Username, userB.Password)
		require.NoError(t, err)

		var gotRateLimited bool
		var okCount int
		for range pluginAuthHandoffRateLimitMaxBurst + 3 {
			resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
				"target_path": "/plugins/myplugin/oauth/start",
			}, map[string]string{
				model.HeaderAuth: model.HeaderBearer + " " + clientA.AuthToken,
			}, nil)
			if resp.StatusCode == http.StatusTooManyRequests {
				gotRateLimited = true
				assert.NotEmpty(t, resp.Header.Get("Retry-After"))
				break
			}
			require.Equal(t, http.StatusOK, resp.StatusCode)
			okCount++
		}
		assert.True(t, gotRateLimited, "expected per-user rate limit to trigger")
		assert.Equal(t, pluginAuthHandoffRateLimitMaxBurst, okCount, "expected exact burst size before rate limiting")

		// A different user must not be affected by userA's rate limit.
		respB, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
			"target_path": "/plugins/myplugin/oauth/start",
		}, map[string]string{
			model.HeaderAuth: model.HeaderBearer + " " + clientB.AuthToken,
		}, nil)
		assert.Equal(t, http.StatusOK, respB.StatusCode)
	})
}

func TestCreatePluginAuthHandoffFeatureDisabled(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginAuthHandoff = false
	}).InitBasic(t)

	resp, _ := postPluginAuthHandoff(t, th.Client.URL, map[string]any{
		"target_path": "/plugins/myplugin/oauth/start",
	}, map[string]string{
		model.HeaderAuth: model.HeaderBearer + " " + th.Client.AuthToken,
	}, nil)
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)
}
