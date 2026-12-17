// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestGracefulDrainBehavior(t *testing.T) {
	th := Setup(t)

	baseHTTP := "http://" + th.Server.ListenAddr.String()
	baseWS := "ws://" + th.Server.ListenAddr.String()

	t.Run("while draining REST succeeds, readyz is 503, and new WebSocket upgrades get 503", func(t *testing.T) {
		th.Server.SetDraining(true)
		t.Cleanup(func() {
			th.Server.SetDraining(false)
		})

		// REST request still succeeds.
		status, resp, err := th.Client.GetPing(context.Background())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, model.StatusOk, status)

		// Readiness returns 503.
		readyResp, err := http.Get(baseHTTP + "/readyz")
		require.NoError(t, err)
		defer readyResp.Body.Close()
		assert.Equal(t, http.StatusServiceUnavailable, readyResp.StatusCode)

		// Liveness still returns 200.
		liveResp, err := http.Get(baseHTTP + "/livez")
		require.NoError(t, err)
		defer liveResp.Body.Close()
		assert.Equal(t, http.StatusOK, liveResp.StatusCode)

		// New WebSocket upgrade is rejected with 503.
		headers := http.Header{}
		headers.Set(model.HeaderAuth, model.HeaderBearer+" "+th.Client.AuthToken)
		conn, wsResp, dialErr := websocket.DefaultDialer.Dial(baseWS+"/api/v4/websocket", headers)
		if conn != nil {
			_ = conn.Close()
		}
		require.Error(t, dialErr)
		require.NotNil(t, wsResp)
		defer wsResp.Body.Close()
		assert.Equal(t, http.StatusServiceUnavailable, wsResp.StatusCode)
	})

	t.Run("HubDrain closes active WebSocket with close code 1001 Going Away", func(t *testing.T) {
		headers := http.Header{}
		headers.Set(model.HeaderAuth, model.HeaderBearer+" "+th.Client.AuthToken)
		conn, resp, err := websocket.DefaultDialer.Dial(baseWS+"/api/v4/websocket", headers)
		require.NoError(t, err)
		if resp != nil {
			defer resp.Body.Close()
		}
		defer conn.Close()

		// Read the initial hello event to confirm the connection is registered in the hub.
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
		_, _, err = conn.ReadMessage()
		require.NoError(t, err)

		// Drain the hubs and expect close code 1001 (CloseGoingAway).
		drainDone := make(chan struct{})
		go func() {
			defer close(drainDone)
			th.Server.Platform().HubDrain(context.Background(), 50*time.Millisecond)
		}()

		require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
		var readErr error
		for readErr == nil {
			_, _, readErr = conn.ReadMessage()
		}
		require.Error(t, readErr)

		var closeErr *websocket.CloseError
		require.ErrorAs(t, readErr, &closeErr)
		assert.Equal(t, websocket.CloseGoingAway, closeErr.Code)

		<-drainDone
	})
}
