// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestValidateAndNormalizePluginHandoffTargetPath(t *testing.T) {
	rootCfg := &model.Config{}
	rootCfg.SetDefaults()
	*rootCfg.ServiceSettings.SiteURL = "https://mattermost.example.com"

	subpathCfg := &model.Config{}
	subpathCfg.SetDefaults()
	*subpathCfg.ServiceSettings.SiteURL = "https://mattermost.example.com/subpath"

	t.Run("valid paths without subpath", func(t *testing.T) {
		cases := []struct {
			name     string
			input    string
			expected string
		}{
			{
				name:     "simple plugin path",
				input:    "/plugins/com.mattermost.agents/oauth/start",
				expected: "/plugins/com.mattermost.agents/oauth/start",
			},
			{
				name:     "plugin path with query containing encoded URL",
				input:    "/plugins/com.mattermost.agents/oauth/start?redirect_uri=https%3A%2F%2Fapp.example.com%2Fcb&state=abc",
				expected: "/plugins/com.mattermost.agents/oauth/start?redirect_uri=https%3A%2F%2Fapp.example.com%2Fcb&state=abc",
			},
			{
				name:     "plugin path with trailing slash",
				input:    "/plugins/myplugin/oauth/",
				expected: "/plugins/myplugin/oauth/",
			},
			{
				name:     "normalizes duplicate internal slashes",
				input:    "/plugins/myplugin//oauth///connect",
				expected: "/plugins/myplugin/oauth/connect",
			},
			{
				name:     "normalizes single dot segment",
				input:    "/plugins/myplugin/./oauth/connect",
				expected: "/plugins/myplugin/oauth/connect",
			},
			{
				name:     "preserves safe fragment",
				input:    "/plugins/myplugin/oauth/connect?foo=1#step2",
				expected: "/plugins/myplugin/oauth/connect?foo=1#step2",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := ValidateAndNormalizePluginHandoffTargetPath(rootCfg, tc.input)
				require.NoError(t, err)
				assert.Equal(t, tc.expected, got)
			})
		}
	})

	t.Run("valid paths with subpath", func(t *testing.T) {
		got, err := ValidateAndNormalizePluginHandoffTargetPath(subpathCfg, "/subpath/plugins/github/oauth/connect?private=true")
		require.NoError(t, err)
		assert.Equal(t, "/subpath/plugins/github/oauth/connect?private=true", got)
	})

	t.Run("rejects open redirects, traversal, encoded slashes, and invalid paths", func(t *testing.T) {
		invalidCases := []struct {
			name  string
			cfg   *model.Config
			input string
		}{
			{"empty", rootCfg, ""},
			{"bare plugins", rootCfg, "/plugins"},
			{"bare plugins slash", rootCfg, "/plugins/"},
			{"plugins prefix confusion", rootCfg, "/pluginsfoo/bar"},
			{"non-plugin relative path", rootCfg, "/api/v4/users/me"},
			{"login path", rootCfg, "/login"},
			{"missing subpath when configured", subpathCfg, "/plugins/github/oauth/connect"},
			{"wrong subpath", subpathCfg, "/other/plugins/github/oauth/connect"},
			{"absolute https URL", rootCfg, "https://evil.com/plugins/myplugin/oauth"},
			{"absolute http same host URL", rootCfg, "http://mattermost.example.com/plugins/myplugin/oauth"},
			{"javascript scheme", rootCfg, "javascript:alert(1)"},
			{"data scheme", rootCfg, "data:text/html,<script>alert(1)</script>"},
			{"scheme-relative double slash", rootCfg, "//evil.com/plugins/myplugin/oauth"},
			{"triple leading slash", rootCfg, "///evil.com/plugins/myplugin/oauth"},
			{"leading backslash", rootCfg, `\evil.com/plugins/myplugin/oauth`},
			{"slash backslash", rootCfg, `/\evil.com/plugins/myplugin/oauth`},
			{"backslash inside path", rootCfg, `/plugins/myplugin\..\..\admin`},
			{"raw dot-dot traversal out of plugins", rootCfg, "/plugins/../api/v4/users/me"},
			{"raw dot-dot traversal deep", rootCfg, "/plugins/myplugin/../../login"},
			{"raw dot-dot trailing", rootCfg, "/plugins/myplugin/.."},
			{"percent-encoded dot-dot lowercase", rootCfg, "/plugins/%2e%2e/api/v4/users/me"},
			{"percent-encoded dot-dot uppercase", rootCfg, "/plugins/%2E%2E/api/v4/users/me"},
			{"mixed dot-dot encoding", rootCfg, "/plugins/.%2e/api/v4/users/me"},
			{"double-encoded dot-dot", rootCfg, "/plugins/%252e%252e/api/v4/users/me"},
			{"percent-encoded slash at start", rootCfg, "/%2f/evil.com/plugins/myplugin/oauth"},
			{"percent-encoded slash uppercase", rootCfg, "/%2F/evil.com/plugins/myplugin/oauth"},
			{"percent-encoded slash inside path", rootCfg, "/plugins/myplugin/oauth%2fconnect"},
			{"double-encoded slash", rootCfg, "/%252f/evil.com/plugins/myplugin/oauth"},
			{"percent-encoded backslash", rootCfg, "/%5cevil.com/plugins/myplugin/oauth"},
			{"percent-encoded backslash uppercase", rootCfg, "/%5Cevil.com/plugins/myplugin/oauth"},
			{"double-encoded backslash", rootCfg, "/%255cevil.com/plugins/myplugin/oauth"},
			{"percent-encoded null byte", rootCfg, "/plugins/myplugin/oauth%00"},
			{"raw null byte", rootCfg, "/plugins/myplugin/oauth\x00"},
			{"CRLF injection in path", rootCfg, "/plugins/myplugin/oauth\r\nLocation: https://evil.com"},
			{"CRLF injection in query", rootCfg, "/plugins/myplugin/oauth?a=1\r\nSet-Cookie: x=1"},
			{"encoded CR in path", rootCfg, "/plugins/myplugin/oauth%0d%0a"},
			{"leading whitespace", rootCfg, " /plugins/myplugin/oauth"},
			{"trailing whitespace", rootCfg, "/plugins/myplugin/oauth "},
			{"malformed percent encoding", rootCfg, "/plugins/myplugin/%zz"},
			{"trailing percent", rootCfg, "/plugins/myplugin/%"},
			{"exceeds max length", rootCfg, "/plugins/myplugin/" + strings.Repeat("a", maxPluginHandoffTargetPathLength)},
			{"non-ASCII expansion exceeds max length", rootCfg, "/plugins/myplugin/" + strings.Repeat("é", 350)},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := ValidateAndNormalizePluginHandoffTargetPath(tc.cfg, tc.input)
				require.Error(t, err, "expected error for input %q", tc.input)
				assert.Equal(t, http.StatusBadRequest, model.AsAppError(err).StatusCode)
				assert.Empty(t, got)
			})
		}
	})
}

func TestPluginAuthHandoffTokenLifecycle(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("mint, peek without consuming, and single-use consume", func(t *testing.T) {
		token, normalizedPath, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, "/plugins/myplugin/oauth/start?foo=bar")
		require.NoError(t, appErr)
		require.NotNil(t, token)
		assert.Equal(t, "/plugins/myplugin/oauth/start?foo=bar", normalizedPath)
		assert.Len(t, token.Token, model.TokenSize)

		// Non-consuming lookup succeeds repeatedly.
		for range 2 {
			peeked, extra, peekErr := th.App.GetPluginAuthHandoffToken(th.Context, token.Token)
			require.NoError(t, peekErr)
			assert.Equal(t, token.Token, peeked.Token)
			assert.Equal(t, th.BasicUser.Id, extra.UserID)
			assert.Equal(t, normalizedPath, extra.TargetPath)
		}

		// Consume succeeds once.
		consumed, extra, consumeErr := th.App.ConsumePluginAuthHandoffToken(token.Token)
		require.NoError(t, consumeErr)
		assert.Equal(t, token.Token, consumed.Token)
		assert.Equal(t, th.BasicUser.Id, extra.UserID)
		assert.Equal(t, normalizedPath, extra.TargetPath)

		// Second consume fails.
		_, _, secondErr := th.App.ConsumePluginAuthHandoffToken(token.Token)
		require.Error(t, secondErr)
		assert.Equal(t, http.StatusUnauthorized, model.AsAppError(secondErr).StatusCode)
	})

	t.Run("single-use under concurrent consume", func(t *testing.T) {
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, "/plugins/myplugin/oauth/start")
		require.NoError(t, appErr)

		const workers = 16
		var succeeded atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})

		for range workers {
			wg.Go(func() {
				<-start
				_, _, err := th.App.ConsumePluginAuthHandoffToken(token.Token)
				if err == nil {
					succeeded.Add(1)
				}
			})
		}

		close(start)
		wg.Wait()

		assert.Equal(t, int32(1), succeeded.Load(), "exactly one concurrent consume must succeed")
	})

	t.Run("expired token rejected on get and consume", func(t *testing.T) {
		expired := model.NewToken(model.TokenTypePluginAuthHandoff, `{"user_id":"`+th.BasicUser.Id+`","target_path":"/plugins/myplugin/oauth"}`)
		expired.CreateAt = model.GetMillis() - model.PluginAuthHandoffExpiryTime - 1000
		require.NoError(t, th.App.Srv().Store().Token().Save(expired))

		_, _, getErr := th.App.GetPluginAuthHandoffToken(th.Context, expired.Token)
		require.Error(t, getErr)
		assert.Equal(t, http.StatusUnauthorized, model.AsAppError(getErr).StatusCode)

		expired2 := model.NewToken(model.TokenTypePluginAuthHandoff, `{"user_id":"`+th.BasicUser.Id+`","target_path":"/plugins/myplugin/oauth"}`)
		expired2.CreateAt = model.GetMillis() - model.PluginAuthHandoffExpiryTime - 1000
		require.NoError(t, th.App.Srv().Store().Token().Save(expired2))

		_, _, consumeErr := th.App.ConsumePluginAuthHandoffToken(expired2.Token)
		require.Error(t, consumeErr)
		assert.Equal(t, http.StatusUnauthorized, model.AsAppError(consumeErr).StatusCode)
	})

	t.Run("wrong token type rejected", func(t *testing.T) {
		otherToken := model.NewToken(model.TokenTypeOAuth, `{"user_id":"`+th.BasicUser.Id+`","target_path":"/plugins/myplugin/oauth"}`)
		require.NoError(t, th.App.Srv().Store().Token().Save(otherToken))

		_, _, getErr := th.App.GetPluginAuthHandoffToken(th.Context, otherToken.Token)
		require.Error(t, getErr)
		assert.Equal(t, http.StatusUnauthorized, model.AsAppError(getErr).StatusCode)

		_, _, consumeErr := th.App.ConsumePluginAuthHandoffToken(otherToken.Token)
		require.Error(t, consumeErr)
		assert.Equal(t, http.StatusUnauthorized, model.AsAppError(consumeErr).StatusCode)
	})

	t.Run("MFA enforcement check", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicense("mfa"))
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMultifactorAuthentication = true
			*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
		})

		// User without MFA active is blocked when MFA is enforced.
		err := th.App.CheckPluginAuthHandoffUser(th.Context, th.BasicUser)
		require.Error(t, err)
		assert.Equal(t, http.StatusForbidden, model.AsAppError(err).StatusCode)

		// User with MFA active is allowed.
		mfaUser := *th.BasicUser
		mfaUser.MfaActive = true
		err = th.App.CheckPluginAuthHandoffUser(th.Context, &mfaUser)
		require.NoError(t, err)
	})
}
