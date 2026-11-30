// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

func TestPluginAuthHandoff(t *testing.T) {
	th := Setup(t).InitBasic(t)

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"net/http"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type TestPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *TestPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(r.Header.Get("Mattermost-User-Id")))
		}

		func main() {
			plugin.ClientMain(&TestPlugin{})
		}
	`}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.Len(t, pluginIDs, 1)
	require.NoError(t, activationErrors[0])
	pluginID := pluginIDs[0]

	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.Nil(t, appErr)
	rctx := th.Context.WithSession(session)

	t.Run("creates, exchanges once, and validates plugin-scoped cookie", func(t *testing.T) {
		target := "/plugins/" + pluginID + "/oauth/connect?private=true"
		handoffToken, err := th.App.CreatePluginAuthHandoff(rctx, target)
		require.Nil(t, err)
		require.NotEmpty(t, handoffToken)

		cookieToken, data, err := th.App.ExchangePluginAuthHandoff(th.Context, handoffToken)
		require.Nil(t, err)
		require.NotEmpty(t, cookieToken)
		assert.Equal(t, th.BasicUser.Id, data.UserID)
		assert.Equal(t, session.Id, data.SessionID)
		assert.Equal(t, pluginID, data.PluginID)
		assert.Equal(t, target, data.TargetPath)

		_, _, err = th.App.ExchangePluginAuthHandoff(th.Context, handoffToken)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusUnauthorized, err.StatusCode)

		resolved, err := th.App.ValidatePluginAuthCookie(th.Context, cookieToken, pluginID)
		require.Nil(t, err)
		assert.Equal(t, th.BasicUser.Id, resolved.UserId)
		assert.Equal(t, session.Id, resolved.Id)

		_, err = th.App.ValidatePluginAuthCookie(th.Context, cookieToken, "other-plugin")
		require.NotNil(t, err)
		assert.Equal(t, http.StatusUnauthorized, err.StatusCode)
	})

	t.Run("rejects invalid target paths and unknown plugins", func(t *testing.T) {
		invalidPaths := []string{
			"",
			"https://evil.example/plugins/" + pluginID + "/oauth/connect",
			"//evil.example/plugins/" + pluginID + "/oauth/connect",
			"/api/v4/users/me",
			"/plugins/" + pluginID + "/../../api/v4/users/me",
			"/plugins/nonexistent-plugin/oauth/connect",
			"/plugins/" + pluginID + "/oauth\r\nSet-Cookie: bad=1",
		}
		for _, bad := range invalidPaths {
			_, err := th.App.CreatePluginAuthHandoff(rctx, bad)
			assert.NotNil(t, err, "expected error for target %q", bad)
		}
	})

	t.Run("rejects revoked originating session and handles ServePluginRequest", func(t *testing.T) {
		handoffToken, err := th.App.CreatePluginAuthHandoff(rctx, "/plugins/"+pluginID+"/oauth/connect")
		require.Nil(t, err)

		ephemeralSession, err := th.App.CreateSession(th.Context, &model.Session{
			UserId: th.BasicUser.Id,
		})
		require.Nil(t, err)
		ephemeralToken, err := th.App.CreatePluginAuthHandoff(th.Context.WithSession(ephemeralSession), "/plugins/"+pluginID+"/oauth/connect")
		require.Nil(t, err)
		require.Nil(t, th.App.RevokeSession(th.Context, ephemeralSession))

		_, _, err = th.App.ExchangePluginAuthHandoff(th.Context, ephemeralToken)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusUnauthorized, err.StatusCode)

		cookieToken, _, err := th.App.ExchangePluginAuthHandoff(th.Context, handoffToken)
		require.Nil(t, err)

		otherSession, err := th.App.CreateSession(th.Context, &model.Session{
			UserId: th.BasicUser2.Id,
		})
		require.Nil(t, err)

		req := httptest.NewRequest(http.MethodGet, "/plugins/"+pluginID+"/oauth/complete?code=123", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": pluginID})
		req.AddCookie(&http.Cookie{Name: model.SessionCookiePluginAuth, Value: cookieToken})
		req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: otherSession.Token})
		rr := httptest.NewRecorder()

		called := false
		th.App.ch.servePluginRequest(rr, req, func(ctx *plugin.Context, _ http.ResponseWriter, r *http.Request) {
			called = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
			for _, c := range r.Cookies() {
				assert.NotEqual(t, model.SessionCookiePluginAuth, c.Name)
				assert.NotEqual(t, model.SessionCookieToken, c.Name)
			}
		})
		require.True(t, called)

		postReq := httptest.NewRequest(http.MethodPost, "/plugins/"+pluginID+"/action", nil)
		postReq = mux.SetURLVars(postReq, map[string]string{"plugin_id": pluginID})
		postReq.AddCookie(&http.Cookie{Name: model.SessionCookiePluginAuth, Value: cookieToken})
		postRR := httptest.NewRecorder()

		called = false
		th.App.ch.servePluginRequest(postRR, postReq, func(ctx *plugin.Context, _ http.ResponseWriter, r *http.Request) {
			called = true
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
			assert.Empty(t, ctx.SessionId)
		})
		require.True(t, called)

		fallbackReq := httptest.NewRequest(http.MethodGet, "/plugins/"+pluginID+"/oauth/connect", nil)
		fallbackReq = mux.SetURLVars(fallbackReq, map[string]string{"plugin_id": pluginID})
		fallbackReq.AddCookie(&http.Cookie{Name: model.SessionCookiePluginAuth, Value: "invalid-token"})
		fallbackReq.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: otherSession.Token})
		fallbackRR := httptest.NewRecorder()

		called = false
		th.App.ch.servePluginRequest(fallbackRR, fallbackReq, func(ctx *plugin.Context, _ http.ResponseWriter, r *http.Request) {
			called = true
			assert.Equal(t, th.BasicUser2.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, otherSession.Id, ctx.SessionId)
		})
		require.True(t, called)
	})
}
