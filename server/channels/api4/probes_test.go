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
		th.Server.StopDBReadinessCheckerForTest()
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
		assert.Equal(t, model.StatusUnhealthy, body["status"])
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
		assert.Equal(t, model.StatusUnhealthy, body["status"])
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

func TestHealthProbeSeparateListener(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.ProbeListenAddress = "127.0.0.1:0"
		*cfg.ServiceSettings.WebserverMode = "disabled"
	})

	require.NotNil(t, th.Server.ProbeListenAddr)
	probeBaseURL := "http://" + th.Server.ProbeListenAddr.String()
	mainBaseURL := "http://" + th.Server.ListenAddr.String()

	t.Run("probes served on dedicated listener and return 404 on main listener even with SPA catch-all", func(t *testing.T) {
		// Simulate web.InitStatic's SPA catch-all route on the main router.
		th.Server.Router.HandleFunc("/{anything:.*}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>spa</html>"))
		}).Methods(http.MethodGet, http.MethodHead)

		for _, path := range []string{"/livez", "/readyz", "/startupz"} {
			probeResp, err := http.Get(probeBaseURL + path)
			require.NoError(t, err)
			var body map[string]string
			require.NoError(t, json.NewDecoder(probeResp.Body).Decode(&body))
			probeResp.Body.Close()
			assert.Equal(t, http.StatusOK, probeResp.StatusCode, "expected 200 on probe listener for %s", path)
			assert.Equal(t, model.StatusOk, body["status"])

			mainResp, err := http.Get(mainBaseURL + path)
			require.NoError(t, err)
			mainResp.Body.Close()
			assert.Equal(t, http.StatusNotFound, mainResp.StatusCode, "expected 404 on main listener for %s", path)
		}

		// Confirm the catch-all itself is active on non-probe paths.
		spaResp, err := http.Get(mainBaseURL + "/channels/town-square")
		require.NoError(t, err)
		spaResp.Body.Close()
		assert.Equal(t, http.StatusOK, spaResp.StatusCode)
	})

	t.Run("non-GET returns 405 and unknown path returns 404 on probe listener", func(t *testing.T) {
		postResp, err := http.Post(probeBaseURL+"/livez", "application/json", nil)
		require.NoError(t, err)
		postResp.Body.Close()
		assert.Equal(t, http.StatusMethodNotAllowed, postResp.StatusCode)

		otherResp, err := http.Get(probeBaseURL + "/api/v4/system/ping")
		require.NoError(t, err)
		otherResp.Body.Close()
		assert.Equal(t, http.StatusNotFound, otherResp.StatusCode)
	})

	t.Run("draining reflected on dedicated probe listener", func(t *testing.T) {
		th.Server.SetDraining(true)
		t.Cleanup(func() {
			th.Server.SetDraining(false)
		})

		resp, err := http.Get(probeBaseURL + "/readyz")
		require.NoError(t, err)
		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		resp.Body.Close()
		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		assert.Equal(t, model.StatusUnhealthy, body["status"])
		assert.Equal(t, "draining", body["reason"])
	})
}
