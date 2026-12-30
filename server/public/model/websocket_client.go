// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
)

const (
	SocketMaxMessageSizeKb   = 8 * 1024 // 8KB
	PingTimeoutBufferSeconds = 5
)

type msgType int

const (
	msgTypeJSON msgType = iota + 1
	msgTypePong
	msgTypeBinary
)

type writeMessage struct {
	msgType msgType
	data    any
}

const avgReadMsgSizeBytes = 1024

// closeWriteTimeout is how long Close waits for a write that is already in progress.
const closeWriteTimeout = time.Second

// WebSocketClient stores the necessary information required to
// communicate with a WebSocket endpoint.
// A client must read from PingTimeoutChannel, EventChannel and ResponseChannel to prevent
// deadlocks from occurring in the program.
type WebSocketClient struct {
	URL                string                  // The location of the server like "ws://localhost:8065"
	APIURL             string                  // The API location of the server like "ws://localhost:8065/api/v3"
	ConnectURL         string                  // The WebSocket URL to connect to like "ws://localhost:8065/api/v3/path/to/websocket"
	Conn               *websocket.Conn         // The WebSocket connection
	AuthToken          string                  // The token used to open the WebSocket connection
	Sequence           int64                   // The ever-incrementing sequence attached to each WebSocket action
	PingTimeoutChannel chan bool               // The channel used to signal ping timeouts
	EventChannel       chan *WebSocketEvent    // The channel used to receive various events pushed from the server. For example: typing, posted
	ResponseChannel    chan *WebSocketResponse // The channel used to receive responses for requests made to the server
	ListenError        *AppError               // A field that is set if there was an abnormal closure of the WebSocket connection

	// writeChan and resetTimerChan are never closed, because there can be concurrent senders.
	// Every send on them must also select on quitChan.
	writeChan      chan writeMessage
	resetTimerChan chan struct{}
	quitChan       chan struct{} // Closed by Close to stop the senders, the writer and the ping watchdog
	writerDone     chan struct{} // Closed when the writer has stopped
	closed         int32
}

// NewWebSocketClient constructs a new WebSocket client with convenience
// methods for talking to the server.
func NewWebSocketClient(url, authToken string) (*WebSocketClient, error) {
	return NewWebSocketClientWithDialer(websocket.DefaultDialer, url, authToken)
}

func NewReliableWebSocketClientWithDialer(dialer *websocket.Dialer, url, authToken, connID string, seqNo int, withAuthHeader bool) (*WebSocketClient, error) {
	connectURL := url + APIURLSuffix + "/websocket" + fmt.Sprintf("?connection_id=%s&sequence_number=%d", connID, seqNo)
	var header http.Header
	if withAuthHeader {
		header = http.Header{
			"Authorization": []string{"Bearer " + authToken},
		}
	}

	return makeClient(dialer, url, connectURL, authToken, header)
}

// NewWebSocketClientWithDialer constructs a new WebSocket client with convenience
// methods for talking to the server using a custom dialer.
func NewWebSocketClientWithDialer(dialer *websocket.Dialer, url, authToken string) (*WebSocketClient, error) {
	return makeClient(dialer, url, url+APIURLSuffix+"/websocket", authToken, nil)
}

func makeClient(dialer *websocket.Dialer, url, connectURL, authToken string, header http.Header) (*WebSocketClient, error) {
	conn, _, err := dialer.Dial(connectURL, header)
	if err != nil {
		return nil, NewAppError("NewWebSocketClient", "model.websocket_client.connect_fail.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	client := &WebSocketClient{
		URL:                url,
		APIURL:             url + APIURLSuffix,
		ConnectURL:         connectURL,
		AuthToken:          authToken,
		Sequence:           1,
		PingTimeoutChannel: make(chan bool, 1),
	}

	client.start(conn)

	client.SendMessage(string(WebsocketAuthenticationChallenge), map[string]any{"token": authToken})

	return client, nil
}

// start sets up the channels and goroutines for a new connection. The goroutines get their
// channels passed, so that they never use those of a later connection.
func (wsc *WebSocketClient) start(conn *websocket.Conn) {
	wsc.Conn = conn
	wsc.EventChannel = make(chan *WebSocketEvent, 100)
	wsc.ResponseChannel = make(chan *WebSocketResponse, 100)
	wsc.writeChan = make(chan writeMessage)
	wsc.resetTimerChan = make(chan struct{})
	wsc.quitChan = make(chan struct{})
	wsc.writerDone = make(chan struct{})
	atomic.StoreInt32(&wsc.closed, 0)

	conn.SetPingHandler(wsc.pingHandler)
	go wsc.pingWatchdog(wsc.resetTimerChan, wsc.quitChan)
	go wsc.writer(conn, wsc.writeChan, wsc.quitChan, wsc.writerDone)
}

// NewWebSocketClient4 constructs a new WebSocket client with convenience
// methods for talking to the server. Uses the v4 endpoint.
func NewWebSocketClient4(url, authToken string) (*WebSocketClient, error) {
	return NewWebSocketClient4WithDialer(websocket.DefaultDialer, url, authToken)
}

// NewWebSocketClient4WithDialer constructs a new WebSocket client with convenience
// methods for talking to the server using a custom dialer. Uses the v4 endpoint.
func NewWebSocketClient4WithDialer(dialer *websocket.Dialer, url, authToken string) (*WebSocketClient, error) {
	return NewWebSocketClientWithDialer(dialer, url, authToken)
}

// Connect creates a websocket connection with the given ConnectURL.
// This is racy and error-prone should not be used. Use any of the New* functions to create a websocket.
func (wsc *WebSocketClient) Connect() *AppError {
	return wsc.ConnectWithDialer(websocket.DefaultDialer)
}

// ConnectWithDialer creates a websocket connection with the given ConnectURL using the dialer.
// This is racy and error-prone and should not be used. Use any of the New* functions to create a websocket.
func (wsc *WebSocketClient) ConnectWithDialer(dialer *websocket.Dialer) *AppError {
	conn, _, err := dialer.Dial(wsc.ConnectURL, nil)
	if err != nil {
		return NewAppError("Connect", "model.websocket_client.connect_fail.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	// Super racy and should not be done anyways.
	// All of this needs to be redesigned for v6.
	// If it has not been closed before, we stop the goroutines of the old connection.
	wsc.Close()
	if wsc.PingTimeoutChannel == nil {
		wsc.PingTimeoutChannel = make(chan bool, 1)
	}
	wsc.start(conn)

	wsc.SendMessage(string(WebsocketAuthenticationChallenge), map[string]any{"token": wsc.AuthToken})

	return nil
}

// Close closes the websocket client. It is recommended that a closed client should not be
// reused again. Rather a new client should be created anew.
// It is safe to call Close more than once, and concurrently with the methods that send messages.
func (wsc *WebSocketClient) Close() {
	conn, quitChan, writerDone := wsc.Conn, wsc.quitChan, wsc.writerDone
	// CAS to 1 and proceed. Return if already 1, or if there never was a connection.
	if quitChan == nil || !atomic.CompareAndSwapInt32(&wsc.closed, 0, 1) {
		return
	}
	close(quitChan)
	// Let the writer finish the message it has already taken, but do not wait
	// forever if the network is stuck. Closing the connection aborts the write.
	select {
	case <-writerDone:
	case <-time.After(closeWriteTimeout):
	}
	// We close the connection, which breaks the reader loop.
	// Then we let the defer block in the reader do further cleanup.
	conn.Close()
}

// isClosed also returns true if there never was a connection.
func (wsc *WebSocketClient) isClosed() bool {
	return wsc.quitChan == nil || atomic.LoadInt32(&wsc.closed) == 1
}

// TODO: un-export the Conn so that Write methods go through the writer
func (wsc *WebSocketClient) writer(conn *websocket.Conn, writeChan <-chan writeMessage, quitChan <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	for {
		select {
		case msg := <-writeChan:
			switch msg.msgType {
			case msgTypeJSON:
				conn.WriteJSON(msg.data)
			case msgTypeBinary:
				if data, ok := msg.data.([]byte); ok {
					conn.WriteMessage(websocket.BinaryMessage, data)
				}
			case msgTypePong:
				conn.WriteMessage(websocket.PongMessage, []byte{})
			}
		case <-quitChan:
			return
		}
	}
}

// send hands the message over to the writer. It returns false if the client is closed.
func (wsc *WebSocketClient) send(msg writeMessage) bool {
	if wsc.isClosed() {
		return false
	}
	select {
	case wsc.writeChan <- msg:
		return true
	case <-wsc.quitChan:
		return false
	}
}

// Listen starts the read loop of the websocket client.
func (wsc *WebSocketClient) Listen() {
	// This loop can exit in 2 conditions:
	// 1. Either the connection breaks naturally.
	// 2. Close was explicitly called, which closes the connection manually.
	//
	// Due to the way the API is written, there is a requirement that a client may NOT
	// call Listen at all and can still call Close and Connect.
	// Therefore, we let the cleanup of the reader stuff rely on closing the connection
	// and then we do the cleanup in the defer block.
	//
	// If (1) happens, we first close the client, and only then the channels. So the
	// client is already closed when the caller notices that the channels are.
	conn, quitChan := wsc.Conn, wsc.quitChan
	eventChan, responseChan := wsc.EventChannel, wsc.ResponseChannel
	go func() {
		defer func() {
			conn.Close() // Aborts a write in progress, so that wsc.Close does not wait for it.
			select {
			case <-quitChan:
				// Already closed. The client may even have a new connection by now.
			default:
				wsc.Close()
			}
			close(eventChan)
			close(responseChan)
		}()

		var buf bytes.Buffer
		buf.Grow(avgReadMsgSizeBytes)

		for {
			// Reset buffer.
			buf.Reset()
			_, r, err := conn.NextReader()
			if err != nil {
				if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseNoStatusReceived) {
					wsc.ListenError = NewAppError("NewWebSocketClient", "model.websocket_client.connect_fail.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
				}
				return
			}
			// Use pre-allocated buffer.
			_, err = buf.ReadFrom(r)
			if err != nil {
				// This should use a different error ID, but en.json is not imported anyways.
				// It's a different bug altogether but we let it be for now.
				// See MM-24520.
				wsc.ListenError = NewAppError("NewWebSocketClient", "model.websocket_client.connect_fail.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
				return
			}

			event, jsonErr := WebSocketEventFromJSON(bytes.NewReader(buf.Bytes()))
			if jsonErr != nil {
				mlog.Warn("Failed to decode from JSON", mlog.Err(jsonErr))
				continue
			}
			if event.IsValid() {
				eventChan <- event
				continue
			}

			var response WebSocketResponse
			if err := json.Unmarshal(buf.Bytes(), &response); err == nil && response.IsValid() {
				responseChan <- &response
				continue
			}
		}
	}()
}

// SendMessage sends a message to the server. The message is dropped silently if the client
// is closed, either by Close or because Listen noticed that the connection is lost. In both
// cases Listen closes EventChannel and ResponseChannel.
func (wsc *WebSocketClient) SendMessage(action string, data map[string]any) {
	req := &WebSocketRequest{}
	req.Seq = wsc.Sequence
	req.Action = action
	req.Data = data

	wsc.Sequence++
	wsc.send(writeMessage{
		msgType: msgTypeJSON,
		data:    req,
	})
}

// SendBinaryMessage sends a message to the server in binary format. It returns an error that
// wraps net.ErrClosed if the client is closed. A nil error does not mean that the message has
// reached the server.
func (wsc *WebSocketClient) SendBinaryMessage(action string, data map[string]any) error {
	req := &WebSocketRequest{}
	req.Seq = wsc.Sequence
	req.Action = action
	req.Data = data

	binaryData, err := msgpack.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request to msgpack: %w", err)
	}

	wsc.Sequence++
	if !wsc.send(writeMessage{
		msgType: msgTypeBinary,
		data:    binaryData,
	}) {
		return fmt.Errorf("failed to send message, websocket client is closed: %w", net.ErrClosed)
	}

	return nil
}

// UserTyping will push a user_typing event out to all connected users
// who are in the specified channel
func (wsc *WebSocketClient) UserTyping(channelId, parentId string) {
	data := map[string]any{
		"channel_id": channelId,
		"parent_id":  parentId,
	}

	wsc.SendMessage("user_typing", data)
}

// GetStatuses will return a map of string statuses using user id as the key
func (wsc *WebSocketClient) GetStatuses() {
	wsc.SendMessage("get_statuses", nil)
}

// GetStatusesByIds will fetch certain user statuses based on ids and return
// a map of string statuses using user id as the key
func (wsc *WebSocketClient) GetStatusesByIds(userIds []string) {
	data := map[string]any{
		"user_ids": userIds,
	}
	wsc.SendMessage("get_statuses_by_ids", data)
}

// UpdateActiveChannel sets the current channel that the user is viewing.
func (wsc *WebSocketClient) UpdateActiveChannel(channelID string) {
	data := map[string]any{
		"channel_id": channelID,
	}
	wsc.SendMessage(string(WebsocketPresenceIndicator), data)
}

// UpdateActiveTeam sets the current team that the user is in.
func (wsc *WebSocketClient) UpdateActiveTeam(teamID string) {
	data := map[string]any{
		"team_id": teamID,
	}
	wsc.SendMessage(string(WebsocketPresenceIndicator), data)
}

// UpdateActiveThread sets the channel id of the current thread that the user is in.
func (wsc *WebSocketClient) UpdateActiveThread(isThreadView bool, channelID string) {
	data := map[string]any{
		"thread_channel_id": channelID,
		"is_thread_view":    isThreadView,
	}
	wsc.SendMessage(string(WebsocketPresenceIndicator), data)
}

func (wsc *WebSocketClient) pingHandler(appData string) error {
	if wsc.isClosed() {
		return nil
	}
	select {
	case wsc.resetTimerChan <- struct{}{}:
	case <-wsc.quitChan:
		return nil
	}
	wsc.send(writeMessage{
		msgType: msgTypePong,
	})
	return nil
}

// pingWatchdog is used to send values to the PingTimeoutChannel whenever a timeout occurs.
// We use the resetTimerChan from the pingHandler to pass the signal, and then reset the timer
// after draining it. And if the timer naturally expires, we also extend it to prevent it from
// being deadlocked when the resetTimerChan case runs. Because timer.Stop would return false,
// and the code would be forever stuck trying to read from C.
func (wsc *WebSocketClient) pingWatchdog(resetTimerChan, quitChan <-chan struct{}) {
	timer := time.NewTimer(time.Second * (60 + PingTimeoutBufferSeconds))
	for {
		select {
		case <-resetTimerChan:
			if !timer.Stop() {
				<-timer.C
			}
			timer.Reset(time.Second * (60 + PingTimeoutBufferSeconds))

		case <-timer.C:
			select {
			case wsc.PingTimeoutChannel <- true:
			case <-quitChan:
				return
			}
			timer.Reset(time.Second * (60 + PingTimeoutBufferSeconds))
		case <-quitChan:
			return
		}
	}
}
