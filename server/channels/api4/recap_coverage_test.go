// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func setRecapGates(th *TestHelper, flag, setting bool) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.EnableAIRecaps = flag
		cfg.AIRecapSettings.Enable = model.NewPointer(setting)
	})
}

func doRecapStatus(t *testing.T, th *TestHelper, method, path string) int {
	t.Helper()
	var resp *http.Response
	var err error
	switch method {
	case http.MethodGet:
		resp, err = th.Client.DoAPIGet(context.Background(), path, "")
	default:
		resp, err = th.Client.DoAPIPost(context.Background(), path, "{}")
	}
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode
	}
	return resp.StatusCode
}

func TestHC_RecapEndpointsRejectWhenFeatureFlagOff(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "false")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, false, true)

	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodPost, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/"+model.NewId()))
}

func TestHC_RecapEndpointsRejectWhenSettingDisabled(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, true, false)

	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps"))
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodPost, "/recaps/mark_viewed"))
}

func TestHC_RecapEndpointsRejectWhenBothGatesOff(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "false")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, false, false)

	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
}

func TestHC_RecapEndpointsAllowedWhenBothGatesOn(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, true, true)

	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps/limit_status", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// A missing recap passes the gate and reaches the handler (not 501).
	status := doRecapStatus(t, th, http.MethodGet, "/recaps/"+model.NewId())
	assert.Equal(t, http.StatusNotFound, status)

	// Toggling the gate off flips the same endpoint to 501.
	setRecapGates(th, true, false)
	assert.Equal(t, http.StatusNotImplemented, doRecapStatus(t, th, http.MethodGet, "/recaps/limit_status"))
}

func doRecapCreate(t *testing.T, th *TestHelper, body string) (int, string) {
	t.Helper()
	resp, err := th.Client.DoAPIPost(context.Background(), "/recaps", body)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		require.NotNil(t, resp)
		return resp.StatusCode, ""
	}
	data, rerr := io.ReadAll(resp.Body)
	require.NoError(t, rerr)
	return resp.StatusCode, string(data)
}

func setupRecapCreate(t *testing.T) *TestHelper {
	t.Setenv("MM_FEATUREFLAGS_ENABLEAIRECAPS", "true")
	th := Setup(t).InitBasic(t)
	setRecapGates(th, true, true)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AIRecapSettings.DefaultLimits.CooldownMinutes = model.NewPointer(0)
		cfg.AIRecapSettings.DefaultLimits.MaxRecapsPerDay = model.NewPointer(100)
	})
	return th
}

func listRecapsForClient(t *testing.T, th *TestHelper) []model.Recap {
	t.Helper()
	resp, err := th.Client.DoAPIGet(context.Background(), "/recaps", "")
	require.NoError(t, err)
	defer resp.Body.Close()
	var recaps []model.Recap
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&recaps))
	return recaps
}

func TestHC_RecapCreateRejectsBadBodies(t *testing.T) {
	th := setupRecapCreate(t)
	ch := `["` + th.BasicChannel.Id + `"]`

	status, _ := doRecapCreate(t, th, "not json")
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"title":"t","agent_id":"a"}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"title":"t","agent_id":"a","channel_ids":[]}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"agent_id":"a","channel_ids":`+ch+`}`)
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = doRecapCreate(t, th, `{"title":"t","channel_ids":`+ch+`}`)
	assert.Equal(t, http.StatusBadRequest, status)

	assert.Empty(t, listRecapsForClient(t, th))
}

func TestHC_RecapCreateSucceedsAndPersists(t *testing.T) {
	th := setupRecapCreate(t)
	body := `{"title":"My recap","agent_id":"agent1","channel_ids":["` + th.BasicChannel.Id + `"]}`

	status, data := doRecapCreate(t, th, body)
	require.Equal(t, http.StatusCreated, status)

	var recap model.Recap
	require.NoError(t, json.Unmarshal([]byte(data), &recap))
	assert.NotEmpty(t, recap.Id)
	assert.Equal(t, "My recap", recap.Title)
	assert.Equal(t, th.BasicUser.Id, recap.UserId)
	assert.Equal(t, "agent1", recap.BotID)
	assert.Equal(t, model.RecapStatusPending, recap.Status)

	listed := listRecapsForClient(t, th)
	require.Len(t, listed, 1)
	assert.Equal(t, recap.Id, listed[0].Id)
	assert.Equal(t, "My recap", listed[0].Title)
	assert.Equal(t, th.BasicUser.Id, listed[0].UserId)
}

func TestHC_RecapCreatePropagatesAppErrors(t *testing.T) {
	th := setupRecapCreate(t)

	// Private channel the basic user is not a member of.
	priv := th.CreatePrivateChannel(t)
	_ = th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, th.SystemAdminUser.Id, priv)
	status, _ := doRecapCreate(t, th, `{"title":"t","agent_id":"a","channel_ids":["`+priv.Id+`"]}`)
	assert.GreaterOrEqual(t, status, 400)
	assert.NotEqual(t, http.StatusBadRequest, status)

	assert.Empty(t, listRecapsForClient(t, th))
}
