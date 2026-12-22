// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestJobserverHealthFlagDefault(t *testing.T) {
	flag := JobserverCmd.Flags().Lookup("health-address")
	require.NotNil(t, flag)
	assert.Equal(t, "", flag.DefValue)
	assert.Contains(t, flag.Usage, ":8068")
	assert.NotContains(t, flag.Usage, ":8067")
}

func TestStartJobserverHealthServer(t *testing.T) {
	srv, addr, err := startJobserverHealthServer("127.0.0.1:0", nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	baseURL := "http://" + addr.String()

	t.Run("GET /livez returns 200 OK", func(t *testing.T) {
		resp, err := http.Get(baseURL + "/livez")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Equal(t, model.StatusOk, body["status"])
	})

	t.Run("POST /livez returns 405", func(t *testing.T) {
		resp, err := http.Post(baseURL+"/livez", "application/json", nil)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	})

	t.Run("unknown path returns 404", func(t *testing.T) {
		resp, err := http.Get(baseURL + "/readyz")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestStartJobserverHealthServerInvalidAddress(t *testing.T) {
	srv, addr, err := startJobserverHealthServer("invalid:address:port", nil)
	assert.Error(t, err)
	assert.Nil(t, srv)
	assert.Nil(t, addr)
}

func TestJobserverPoolOptions(t *testing.T) {
	assert.Len(t, jobserverPoolOptions(map[string]string{"MM_SQLSETTINGS_DATASOURCE": "postgres://"}), 1)
	assert.Empty(t, jobserverPoolOptions(map[string]string{"MM_SQLSETTINGS_MAXOPENCONNS": "100"}))
	assert.Empty(t, jobserverPoolOptions(map[string]string{"MM_SQLSETTINGS_MAXIDLECONNS": "50"}))
}
