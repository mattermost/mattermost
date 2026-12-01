// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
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
