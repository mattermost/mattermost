// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestHealthProbeEndpoints(t *testing.T) {
	th := Setup(t)

	baseURL := "http://" + th.Server.ListenAddr.String()

	getProbe := func(path string) (int, map[string]string) {
		t.Helper()
		resp, err := http.Get(baseURL + path)
		require.NoError(t, err)
		defer resp.Body.Close()

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		return resp.StatusCode, body
	}

	t.Run("healthy after startup", func(t *testing.T) {
		for _, path := range []string{"/livez", "/readyz", "/startupz"} {
			code, body := getProbe(path)
			assert.Equal(t, http.StatusOK, code, "expected 200 for %s", path)
			assert.Equal(t, model.StatusOk, body["status"], "expected OK status for %s", path)
		}
	})

	t.Run("database failure marks only readyz unavailable", func(t *testing.T) {
		th.Server.SetDBReadinessPingForTest(func(_ context.Context) error {
			return errors.New("db down")
		})
		t.Cleanup(func() {
			th.Server.SetDBReadinessPingForTest(func(_ context.Context) error {
				return nil
			})
			th.Server.RunDBReadinessCheckForTest(context.Background())
		})

		// First two consecutive failures keep /readyz healthy.
		th.Server.RunDBReadinessCheckForTest(context.Background())
		th.Server.RunDBReadinessCheckForTest(context.Background())
		code, _ := getProbe("/readyz")
		assert.Equal(t, http.StatusOK, code)

		// Third consecutive failure flips /readyz to 503.
		th.Server.RunDBReadinessCheckForTest(context.Background())

		code, body := getProbe("/readyz")
		assert.Equal(t, http.StatusServiceUnavailable, code)
		assert.Equal(t, "database", body["reason"])

		code, _ = getProbe("/livez")
		assert.Equal(t, http.StatusOK, code)

		code, _ = getProbe("/startupz")
		assert.Equal(t, http.StatusOK, code)

		// Recovery brings /readyz back to 200.
		th.Server.SetDBReadinessPingForTest(func(_ context.Context) error {
			return nil
		})
		th.Server.RunDBReadinessCheckForTest(context.Background())

		code, body = getProbe("/readyz")
		assert.Equal(t, http.StatusOK, code)
		assert.Equal(t, model.StatusOk, body["status"])
	})

	t.Run("draining marks only readyz unavailable", func(t *testing.T) {
		th.Server.SetDraining(true)
		t.Cleanup(func() {
			th.Server.SetDraining(false)
		})

		code, body := getProbe("/readyz")
		assert.Equal(t, http.StatusServiceUnavailable, code)
		assert.Equal(t, "draining", body["reason"])

		code, _ = getProbe("/livez")
		assert.Equal(t, http.StatusOK, code)

		code, _ = getProbe("/startupz")
		assert.Equal(t, http.StatusOK, code)
	})

	t.Run("system ping remains unchanged", func(t *testing.T) {
		status, resp, err := th.Client.GetPing(context.Background())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, model.StatusOk, status)
	})
}
