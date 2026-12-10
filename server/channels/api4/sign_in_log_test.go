// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestSignInLogAPI(t *testing.T) {
	th := Setup(t).InitBasic(t)

	doGet := func(t *testing.T, client *model.Client4, path string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, client.URL+model.APIURLSuffix+path, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+client.AuthToken)
		resp, err := client.HTTPClient.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}

	t.Run("flag off returns 404", func(t *testing.T) {
		require.False(t, th.App.Srv().Platform().MultiAuthPolicyEnabled())
		assert.Equal(t, http.StatusNotFound, doGet(t, th.SystemAdminClient, "/auth/signin_log").StatusCode)
		assert.Equal(t, http.StatusNotFound, doGet(t, th.SystemAdminClient, "/users/"+th.BasicUser.Id+"/signin_log").StatusCode)
		assert.Equal(t, http.StatusNotFound, doGet(t, th.SystemAdminClient, "/auth/openid/id_token_warnings").StatusCode)
	})

	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })

	t.Run("permissions are enforced", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, doGet(t, th.Client, "/auth/signin_log").StatusCode)
		assert.Equal(t, http.StatusForbidden, doGet(t, th.Client, "/users/"+th.BasicUser.Id+"/signin_log").StatusCode)
		assert.Equal(t, http.StatusForbidden, doGet(t, th.Client, "/auth/openid/id_token_warnings").StatusCode)
	})

	policyID := model.NewId()
	e1 := &model.SignInEvent{
		EventType:    model.SignInEventTypeSignIn,
		Result:       model.SignInResultSuccess,
		UserId:       th.BasicUser.Id,
		ProviderId:   model.ServiceOpenid,
		IdTokenCheck: model.IdTokenCheckFailed,
		PolicyId:     policyID,
		IpAddress:    "192.0.2.10",
	}
	e1.PreSave()
	_, err := th.App.Srv().Store().SignInEvent().Save(e1)
	require.NoError(t, err)

	e2 := &model.SignInEvent{
		EventType:  model.SignInEventTypeSignIn,
		Result:     model.SignInResultRefused,
		Reason:     "api.user.login.session_limit_reached.app_error",
		UserId:     th.BasicUser2.Id,
		ProviderId: model.SignInProviderEmail,
		PolicyId:   policyID,
		IpAddress:  "192.0.2.11",
	}
	e2.PreSave()
	_, err = th.App.Srv().Store().SignInEvent().Save(e2)
	require.NoError(t, err)

	t.Run("list, filter, and per-user endpoints", func(t *testing.T) {
		resp := doGet(t, th.SystemAdminClient, "/auth/signin_log?provider_id=openid&id_token_check=failed")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got []*model.SignInEvent
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		require.Len(t, got, 1)
		assert.Equal(t, e1.Id, got[0].Id)

		resp = doGet(t, th.SystemAdminClient, "/users/"+th.BasicUser2.Id+"/signin_log?result=refused")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		got = nil
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		require.Len(t, got, 1)
		assert.Equal(t, e2.Id, got[0].Id)
		assert.Equal(t, "api.user.login.session_limit_reached.app_error", got[0].Reason)
	})

	t.Run("CSV export", func(t *testing.T) {
		resp := doGet(t, th.SystemAdminClient, "/auth/signin_log?format=csv&policy_id="+policyID)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.True(t, strings.HasPrefix(resp.Header.Get("Content-Type"), "text/csv"))
		rows, err := csv.NewReader(resp.Body).ReadAll()
		require.NoError(t, err)
		require.Len(t, rows, 3, "header + 2 events")
		assert.Equal(t, "id", rows[0][0])
	})

	t.Run("OIDC ID-token warning summary", func(t *testing.T) {
		stats := &model.IdTokenCheckStats{}
		stats.Add(model.IdTokenCheckFailed, "bad_signature", model.GetMillis())
		b, err := json.Marshal(stats)
		require.NoError(t, err)
		require.NoError(t, th.App.Srv().Store().System().SaveOrUpdate(&model.System{
			Name:  "IdTokenCheckStats:" + model.ServiceOpenid,
			Value: string(b),
		}))

		resp := doGet(t, th.SystemAdminClient, "/auth/openid/id_token_warnings")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var got model.IdTokenCheckStats
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, int64(1), got.Failed)
		assert.Equal(t, "bad_signature", got.LastFailedReason)
	})
}
