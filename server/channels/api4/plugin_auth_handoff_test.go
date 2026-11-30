// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
)

func TestPluginAuthHandoffFlow(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	pluginID := "com.mattermost.plugin_auth_handoff_test"
	pluginCode := `
		package main

		import (
			"net/http"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type HandoffTestPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *HandoffTestPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
			userID := r.Header.Get("Mattermost-User-Id")
			if userID == "" {
				http.Error(w, "Not authorized", http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("authed:" + userID + ":" + r.URL.Path))
		}

		func main() {
			plugin.ClientMain(&HandoffTestPlugin{})
		}
	`

	pluginDir, err := filepath.Abs(*th.App.Config().PluginSettings.Directory)
	require.NoError(t, err)
	backend := filepath.Join(pluginDir, pluginID, "backend.exe")
	utils.CompileGo(t, pluginCode, backend)
	require.NoError(t, os.WriteFile(
		filepath.Join(pluginDir, pluginID, "plugin.json"),
		[]byte(`{"id": "`+pluginID+`", "server": {"executable": "backend.exe"}}`),
		0600,
	))

	manifest, activated, err := th.App.GetPluginsEnvironment().Activate(pluginID)
	require.NoError(t, err)
	require.NotNil(t, manifest)
	require.True(t, activated)

	noRedirectClient := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	body, err := json.Marshal(map[string]string{
		"target_path": "/plugins/" + pluginID + "/oauth/connect?foo=bar",
	})
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, th.Client.APIURL+"/users/me/plugin_auth_handoff", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+th.Client.AuthToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := noRedirectClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))

	var handoffResp struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&handoffResp))
	require.NotEmpty(t, handoffResp.Token)

	otherReq, err := http.NewRequest(http.MethodPost, th.Client.APIURL+"/users/"+th.BasicUser.Id+"/plugin_auth_handoff", bytes.NewReader(body))
	require.NoError(t, err)
	otherReq.Header.Set("Authorization", "Bearer "+th.SystemAdminClient.AuthToken)
	otherReq.Header.Set("Content-Type", "application/json")
	otherResp, err := noRedirectClient.Do(otherReq)
	require.NoError(t, err)
	otherResp.Body.Close()
	assert.Equal(t, http.StatusForbidden, otherResp.StatusCode)

	handoffReq, err := http.NewRequest(http.MethodGet, th.Client.URL+"/auth/plugin_handoff?token="+handoffResp.Token, nil)
	require.NoError(t, err)
	exchangeResp, err := noRedirectClient.Do(handoffReq)
	require.NoError(t, err)
	defer exchangeResp.Body.Close()

	require.Equal(t, http.StatusFound, exchangeResp.StatusCode)
	assert.Equal(t, "/plugins/"+pluginID+"/oauth/connect?foo=bar", exchangeResp.Header.Get("Location"))
	assert.Equal(t, "no-store", exchangeResp.Header.Get("Cache-Control"))
	assert.Equal(t, "no-referrer", exchangeResp.Header.Get("Referrer-Policy"))

	var pluginAuthCookie *http.Cookie
	for _, c := range exchangeResp.Cookies() {
		if c.Name == model.SessionCookiePluginAuth {
			pluginAuthCookie = c
		}
	}
	require.NotNil(t, pluginAuthCookie)
	assert.Equal(t, "/plugins/"+pluginID, pluginAuthCookie.Path)
	assert.True(t, pluginAuthCookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, pluginAuthCookie.SameSite)

	for _, pluginPath := range []string{"/oauth/connect", "/oauth/complete"} {
		pReq, err := http.NewRequest(http.MethodGet, th.Client.URL+"/plugins/"+pluginID+pluginPath, nil)
		require.NoError(t, err)
		pReq.AddCookie(pluginAuthCookie)
		pResp, err := noRedirectClient.Do(pReq)
		require.NoError(t, err)
		pBody, err := io.ReadAll(pResp.Body)
		pResp.Body.Close()
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, pResp.StatusCode)
		assert.Equal(t, "authed:"+th.BasicUser.Id+":"+pluginPath, string(pBody))
	}

	apiReq, err := http.NewRequest(http.MethodGet, th.Client.APIURL+"/users/me", nil)
	require.NoError(t, err)
	apiReq.AddCookie(pluginAuthCookie)
	apiResp, err := noRedirectClient.Do(apiReq)
	require.NoError(t, err)
	apiResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, apiResp.StatusCode)
}
