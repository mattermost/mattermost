// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
)

func dummyWebsocketHandler(t *testing.T, wg *sync.WaitGroup) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		defer wg.Done()
		upgrader := &websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
		}
		conn, err := upgrader.Upgrade(w, req, nil)
		require.NoError(t, err)
		var buf []byte
		for {
			err = conn.SetReadDeadline(time.Now().Add(time.Second))
			if err != nil {
				break
			}
			_, buf, err = conn.ReadMessage()
			if err != nil {
				break
			}
			t.Logf("%s\n", buf)
			err = conn.WriteMessage(websocket.PingMessage, []byte("ping"))
			if err != nil {
				break
			}
		}
	}
}

// TestWebSocketRace needs to be run with -race to verify that
// there is no race.
func TestWebSocketRace(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := httptest.NewServer(dummyWebsocketHandler(t, &wg))
	defer func() {
		s.Close()
		wg.Wait()
	}()

	url := strings.Replace(s.URL, "http://", "ws://", 1)
	cli, err := NewWebSocketClient4(url, "authToken")
	require.NoError(t, err)

	cli.Listen()

	for range 10 {
		time.Sleep(500 * time.Millisecond)
		cli.UserTyping("channel", "parentId")
	}
}

func TestWebSocketClose(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(2) // One connection for each subtest.
	s := httptest.NewServer(dummyWebsocketHandler(t, &wg))
	defer func() {
		s.Close()
		wg.Wait()
	}()

	url := strings.Replace(s.URL, "http://", "ws://", 1)

	// Check whether the Event and Response channels
	// have been closed or not.
	waitClose := func(doneChan chan struct{}) int {
		numClosed := 0
		timeout := time.After(websocketTestTimeout)
		for {
			select {
			case <-doneChan:
				numClosed++
				if numClosed == 2 {
					return numClosed
				}
			case <-timeout:
				require.Fail(t, "timed out waiting for channels to be closed")
				return numClosed
			}
		}
	}

	waitForResponses := func(doneChan chan struct{}, cli *WebSocketClient) {
		go func() {
			for range cli.EventChannel { //nolint:revive
			}
			doneChan <- struct{}{}
		}()
		go func() {
			for range cli.ResponseChannel { //nolint:revive
			}
			doneChan <- struct{}{}
		}()
	}

	t.Run("SuddenClose", func(t *testing.T) {
		cli, err := NewWebSocketClient4(url, "authToken")
		require.NoError(t, err)

		cli.Listen()

		doneChan := make(chan struct{}, 2)
		waitForResponses(doneChan, cli)

		cli.UserTyping("channelId", "parentId")
		cli.Conn.Close()

		numClosed := waitClose(doneChan)
		assert.Equal(t, 2, numClosed, "unexpected number of channels closed")

		// Check whether the client was closed or not.
		require.ErrorIs(t, cli.SendBinaryMessage("binaryAction", nil), net.ErrClosed)

		require.NotNil(t, cli.ListenError, "non-nil listen error")
		assert.Equal(t, "model.websocket_client.connect_fail.app_error", cli.ListenError.Id, "unexpected error id")
	})

	t.Run("ExplicitClose", func(t *testing.T) {
		cli, err := NewWebSocketClient4(url, "authToken")
		require.NoError(t, err)

		cli.Listen()

		doneChan := make(chan struct{}, 2)
		waitForResponses(doneChan, cli)

		cli.UserTyping("channelId", "parentId")
		cli.Close()

		numClosed := waitClose(doneChan)
		assert.Equal(t, 2, numClosed, "unexpected number of channels closed")

		// Check whether the client was closed or not.
		require.ErrorIs(t, cli.SendBinaryMessage("binaryAction", nil), net.ErrClosed)
	})
}

func binaryWebsocketHandler(t *testing.T, clientData map[string]any, doneCh chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		defer close(doneCh)
		upgrader := &websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
		}
		conn, err := upgrader.Upgrade(w, req, nil)
		require.NoError(t, err)
		defer conn.Close()

		for {
			msgType, buf, err := conn.ReadMessage()
			require.NoError(t, err)
			if msgType == websocket.BinaryMessage {
				require.Equal(t, msgType, websocket.BinaryMessage)
				wsReq := &WebSocketRequest{}
				err = msgpack.Unmarshal(buf, wsReq)
				require.NoError(t, err)
				require.Equal(t, clientData, wsReq.Data)
				break
			}
		}
	}
}

func TestWebSocketSendBinaryMessage(t *testing.T) {
	clientData := map[string]any{
		"data": []byte("some data to send as binary"),
	}

	doneCh := make(chan struct{})
	s := httptest.NewServer(binaryWebsocketHandler(t, clientData, doneCh))
	defer s.Close()

	url := strings.Replace(s.URL, "http://", "ws://", 1)
	cli, err := NewWebSocketClient4(url, "authToken")
	require.NoError(t, err)
	cli.Listen()
	defer cli.Close()

	err = cli.SendBinaryMessage("binaryAction", map[string]any{
		"unmarshable": func() {},
	})
	require.Error(t, err)

	err = cli.SendBinaryMessage("binaryAction", clientData)
	require.NoError(t, err)

	// This is to make sure the message is handled prior to exiting.
	<-doneCh
}

const websocketTestTimeout = 10 * time.Second

// newWebSocketTestServer starts a server that upgrades every request and hands the
// server side of the connection over to the test.
func newWebSocketTestServer(t *testing.T) (string, <-chan *websocket.Conn) {
	conns := make(chan *websocket.Conn, 10)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, req, nil)
		if assert.NoError(t, err) {
			conns <- conn
		}
	}))
	t.Cleanup(s.Close)

	return strings.Replace(s.URL, "http://", "ws://", 1), conns
}

// requireReturns fails the test if f panics or does not return.
func requireReturns(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		assert.NotPanics(t, f)
	}()
	requireClosed(t, done)
}

// requireClosed drains the channel, and fails the test if it does not get closed.
func requireClosed[T any](t *testing.T, ch <-chan T) {
	t.Helper()
	timeout := time.After(websocketTestTimeout)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-timeout:
			require.Fail(t, "timed out")
		}
	}
}

func requireNextAction(t *testing.T, conn *websocket.Conn, action string) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(websocketTestTimeout)))
	var req WebSocketRequest
	require.NoError(t, conn.ReadJSON(&req))
	require.Equal(t, action, req.Action)
}

// requireSendsDropped checks that nothing panics or blocks on a closed client. Every
// call is repeated, because a writer that is about to stop can still take a message.
func requireSendsDropped(t *testing.T, cli *WebSocketClient) {
	t.Helper()
	for name, send := range map[string]func(){
		"UserTyping":  func() { cli.UserTyping("channelId", "parentId") },
		"GetStatuses": func() { cli.GetStatuses() },
		"SendBinaryMessage": func() {
			assert.ErrorIs(t, cli.SendBinaryMessage("binaryAction", nil), net.ErrClosed)
		},
		"ping": func() { assert.NoError(t, cli.pingHandler("")) },
	} {
		t.Run(name, func(t *testing.T) {
			requireReturns(t, func() {
				for range 100 {
					send()
				}
			})
		})
	}
}

func TestWebSocketSendAfterConnectionLoss(t *testing.T) {
	url, conns := newWebSocketTestServer(t)
	cli, err := NewWebSocketClient4(url, "authToken")
	require.NoError(t, err)
	cli.Listen()

	require.NoError(t, (<-conns).Close())
	requireClosed(t, cli.EventChannel)
	requireSendsDropped(t, cli)
	requireClosed(t, cli.ResponseChannel)
	require.NotNil(t, cli.ListenError)

	requireReturns(t, cli.Close)
}

func TestWebSocketSendAfterClose(t *testing.T) {
	for name, listen := range map[string]bool{"Listen": true, "NoListen": false} {
		t.Run(name, func(t *testing.T) {
			url, conns := newWebSocketTestServer(t)
			cli, err := NewWebSocketClient4(url, "authToken")
			require.NoError(t, err)
			conn := <-conns
			defer conn.Close()
			if listen {
				cli.Listen()
			}

			// A message that was sent before Close still arrives.
			cli.UserTyping("channelId", "parentId")
			requireReturns(t, cli.Close)
			requireReturns(t, cli.Close)
			requireNextAction(t, conn, string(WebsocketAuthenticationChallenge))
			requireNextAction(t, conn, "user_typing")

			requireSendsDropped(t, cli)
			if listen {
				requireClosed(t, cli.EventChannel)
				requireClosed(t, cli.ResponseChannel)
			}
		})
	}
}

// Sequence is not safe for concurrent use, so only one goroutine calls the exported
// methods. The other senders are the ping handler and the pings from the server.
func TestWebSocketConcurrentSendersDuringClose(t *testing.T) {
	url, conns := newWebSocketTestServer(t)

	run := func(t *testing.T, stop func(cli *WebSocketClient, conn *websocket.Conn)) {
		for range 25 {
			cli, err := NewWebSocketClient4(url, "authToken")
			require.NoError(t, err)
			conn := <-conns
			cli.Listen()

			var wg sync.WaitGroup
			stopped := make(chan struct{})
			started := make(chan struct{}, 3)
			loop := func(f func()) {
				wg.Go(func() {
					assert.NotPanics(t, func() {
						f()
						started <- struct{}{}
						for {
							select {
							case <-stopped:
								f()
								return
							default:
								f()
							}
						}
					})
				})
			}
			loop(func() {
				cli.UserTyping("channelId", "parentId")
				cli.GetStatuses()
				_ = cli.SendBinaryMessage("binaryAction", nil)
			})
			loop(func() { _ = cli.pingHandler("") })
			loop(func() { _ = conn.WriteMessage(websocket.PingMessage, nil) })
			wg.Go(func() {
				// Keep reading, so that the client can keep writing.
				for {
					if _, _, err := conn.ReadMessage(); err != nil {
						return
					}
				}
			})
			for range 3 {
				<-started
			}

			stop(cli, conn)
			requireClosed(t, cli.EventChannel)
			requireClosed(t, cli.ResponseChannel)
			close(stopped)
			conn.Close()
			requireReturns(t, wg.Wait)
		}
	}

	t.Run("ConnectionLoss", func(t *testing.T) {
		run(t, func(_ *WebSocketClient, conn *websocket.Conn) { conn.Close() })
	})

	t.Run("Close", func(t *testing.T) {
		run(t, func(cli *WebSocketClient, _ *websocket.Conn) { requireReturns(t, cli.Close) })
	})

	t.Run("CloseAndConnectionLoss", func(t *testing.T) {
		run(t, func(cli *WebSocketClient, conn *websocket.Conn) {
			var wg sync.WaitGroup
			wg.Go(cli.Close)
			wg.Go(cli.Close)
			wg.Go(func() { conn.Close() })
			requireReturns(t, wg.Wait)
		})
	})
}

// stuckConn is a connection whose writes block until it is closed, once stuck is set.
type stuckConn struct {
	net.Conn
	stuck     atomic.Bool
	writing   chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func (c *stuckConn) Write(b []byte) (int, error) {
	if c.stuck.Load() {
		c.writing <- struct{}{}
		<-c.closed
		return 0, net.ErrClosed
	}
	return c.Conn.Write(b)
}

func (c *stuckConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func TestWebSocketCloseWithStuckWriter(t *testing.T) {
	url, conns := newWebSocketTestServer(t)
	var stuck *stuckConn
	dialer := &websocket.Dialer{
		NetDial: func(network, addr string) (net.Conn, error) {
			conn, err := net.Dial(network, addr)
			stuck = &stuckConn{Conn: conn, writing: make(chan struct{}, 10), closed: make(chan struct{})}
			return stuck, err
		},
	}
	cli, err := NewWebSocketClient4WithDialer(dialer, url, "authToken")
	require.NoError(t, err)
	conn := <-conns
	defer conn.Close()
	requireNextAction(t, conn, string(WebsocketAuthenticationChallenge))

	stuck.stuck.Store(true)
	cli.UserTyping("channelId", "parentId")
	<-stuck.writing

	// The writer is busy, so this sender can only return because of Close.
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		assert.NotPanics(t, cli.GetStatuses)
	}()

	requireReturns(t, cli.Close)
	requireClosed(t, sent)
}

func TestWebSocketCloseStopsGoroutines(t *testing.T) {
	// running returns the IDs of the writer and watchdog goroutines, except for those in
	// ignored. Clients of other tests may still be open, or about to stop.
	running := func(ignored []string) []string {
		buf := make([]byte, 1<<20)
		var ids []string
		for stack := range strings.SplitSeq(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
			if !strings.Contains(stack, "(*WebSocketClient).writer(") && !strings.Contains(stack, "(*WebSocketClient).pingWatchdog(") {
				continue
			}
			// The first line is like "goroutine 12 [select]:".
			if id := strings.Fields(stack)[1]; !slices.Contains(ignored, id) {
				ids = append(ids, id)
			}
		}
		return ids
	}

	for name, listen := range map[string]bool{"Listen": true, "NoListen": false} {
		t.Run(name, func(t *testing.T) {
			url, conns := newWebSocketTestServer(t)
			before := running(nil)
			cli, err := NewWebSocketClient4(url, "authToken")
			require.NoError(t, err)
			conn := <-conns
			defer conn.Close()
			if listen {
				cli.Listen()
			}
			// A goroutine that has not been scheduled yet is not found by its name.
			require.Eventually(t, func() bool { return len(running(before)) == 2 }, websocketTestTimeout, time.Millisecond)

			requireReturns(t, cli.Close)
			require.Eventually(t, func() bool { return len(running(before)) == 0 }, websocketTestTimeout, time.Millisecond)
		})
	}
}

func TestWebSocketConnectAgain(t *testing.T) {
	// check uses the new connection, and then loses it.
	check := func(t *testing.T, cli *WebSocketClient, conn *websocket.Conn) {
		requireNextAction(t, conn, string(WebsocketAuthenticationChallenge))
		requireReturns(t, func() { cli.UserTyping("channelId", "parentId") })
		requireNextAction(t, conn, "user_typing")

		cli.Listen()
		require.NoError(t, conn.Close())
		requireClosed(t, cli.EventChannel)
		requireClosed(t, cli.ResponseChannel)
		requireSendsDropped(t, cli)
	}

	for name, closeFirst := range map[string]bool{"Closed": true, "Open": false} {
		t.Run(name, func(t *testing.T) {
			url, conns := newWebSocketTestServer(t)
			cli, err := NewWebSocketClient4(url, "authToken")
			require.NoError(t, err)
			oldConn := <-conns
			defer oldConn.Close()
			cli.Listen()
			oldEvents := cli.EventChannel

			if closeFirst {
				requireReturns(t, cli.Close)
			}
			requireReturns(t, func() { assert.Nil(t, cli.Connect()) })
			// The end of the old connection must not touch the new one.
			requireClosed(t, oldEvents)
			check(t, cli, <-conns)
		})
	}

	t.Run("ZeroValue", func(t *testing.T) {
		url, conns := newWebSocketTestServer(t)
		cli := &WebSocketClient{}
		requireReturns(t, cli.Close)
		requireSendsDropped(t, cli)

		cli.ConnectURL = url
		requireReturns(t, func() { assert.Nil(t, cli.Connect()) })
		check(t, cli, <-conns)
	})
}
