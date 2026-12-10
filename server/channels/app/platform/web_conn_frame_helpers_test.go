// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// recordingWebSocketHandler hands every request it is given back to the test.
type recordingWebSocketHandler struct {
	requests chan *model.WebSocketRequest
}

func (h *recordingWebSocketHandler) ServeWebSocket(_ *WebConn, req *model.WebSocketRequest) {
	h.requests <- req
}

// authenticatedWebConnServer serves each incoming websocket connection with a
// readPump running on a WebConn that carries the given session.
type authenticatedWebConnServer struct {
	*httptest.Server

	conns        chan *WebConn
	readPumpDone chan struct{}
}

func newAuthenticatedWebConnServer(tb testing.TB, th *TestHelper, session model.Session, capacity int) *authenticatedWebConnServer {
	s := &authenticatedWebConnServer{
		conns:        make(chan *WebConn, capacity),
		readPumpDone: make(chan struct{}, capacity),
	}

	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := &websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		wc := th.Service.NewWebConn(&WebConnConfig{
			WebSocket: conn,
			Session:   session,
		}, th.Suite, &hookRunner{})
		s.conns <- wc

		go func() {
			wc.readPump()
			s.readPumpDone <- struct{}{}
		}()
	}))
	tb.Cleanup(s.Close)

	return s
}

// dial opens a client connection and returns it together with the server side
// WebConn serving it.
func (s *authenticatedWebConnServer) dial(tb testing.TB) (*websocket.Conn, *WebConn) {
	d := websocket.Dialer{}
	clientConn, _, err := d.Dial("ws://"+s.Listener.Addr().String()+"/ws", nil)
	require.NoError(tb, err)
	tb.Cleanup(func() {
		clientConn.Close()
	})

	select {
	case wc := <-s.conns:
		return clientConn, wc
	case <-time.After(5 * time.Second):
		require.FailNow(tb, "server did not accept the websocket connection")
		return nil, nil
	}
}

func (s *authenticatedWebConnServer) waitForReadPumps(tb testing.TB, count int) {
	for range count {
		select {
		case <-s.readPumpDone:
		case <-time.After(10 * time.Second):
			require.FailNow(tb, "readPump did not return for every connection")
		}
	}
}

// binaryFrameOfSize returns the msgpack encoding of a request for action,
// padded so the encoding is exactly size bytes.
func binaryFrameOfSize(tb testing.TB, action string, size int) []byte {
	padding := size
	for range 10 {
		encoded, err := msgpack.Marshal(&model.WebSocketRequest{
			Seq:    1,
			Action: action,
			Data:   map[string]any{"padding": strings.Repeat("x", padding)},
		})
		require.NoError(tb, err)
		if len(encoded) == size {
			return encoded
		}
		padding += size - len(encoded)
		require.Positive(tb, padding)
	}

	require.FailNow(tb, "could not encode a request of the requested size")
	return nil
}

type sessionLookupSuite struct {
	*mockSuite
	ps *PlatformService
}

func (s *sessionLookupSuite) GetSession(token string) (*model.Session, *model.AppError) {
	session, err := s.ps.GetSession(request.EmptyContext(s.ps.Log()), token)
	if err != nil {
		return nil, model.NewAppError("GetSession", "api.context.invalid_token.error", nil, "", http.StatusUnauthorized)
	}
	return session, nil
}

func setupChallengeHelper(t *testing.T) *TestHelper {
	t.Helper()

	th := Setup(t).InitBasic()
	th.Suite = &sessionLookupSuite{mockSuite: &mockSuite{}, ps: th.Service}
	preWarmStatusOnline(th, th.BasicUser.Id)
	preWarmStatusOnline(th, th.BasicUser2.Id)
	return th
}

func createUserSession(t *testing.T, th *TestHelper, userID string) *model.Session {
	t.Helper()

	session, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userID})
	require.NoError(t, err)
	return session
}
