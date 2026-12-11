// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/mattermost/mattermost/server/public/model"
)

// nestedTextFrame returns {"seq":1,"action":action,"data":{"a":<depth nested arrays>}}.
func nestedTextFrame(action string, depth int) []byte {
	return fmt.Appendf(nil, `{"seq":1,"action":%q,"data":{"a":%s%s}}`,
		action, strings.Repeat("[", depth), strings.Repeat("]", depth))
}

// flatTextFrame returns {"seq":1,"action":action,"data":{"a":[1,1,...]}} with
// the given number of array elements.
func flatTextFrame(action string, elements int) []byte {
	return fmt.Appendf(nil, `{"seq":1,"action":%q,"data":{"a":[%s]}}`,
		action, strings.TrimSuffix(strings.Repeat("1,", elements), ","))
}

// textFrameOfSize returns the JSON encoding of a request for action, padded
// with a single string so the encoding is exactly size bytes.
func textFrameOfSize(tb testing.TB, action string, size int) []byte {
	base, err := json.Marshal(&model.WebSocketRequest{
		Seq:    1,
		Action: action,
		Data:   map[string]any{"padding": ""},
	})
	require.NoError(tb, err)
	require.Less(tb, len(base), size)

	encoded, err := json.Marshal(&model.WebSocketRequest{
		Seq:    1,
		Action: action,
		Data:   map[string]any{"padding": strings.Repeat("x", size-len(base))},
	})
	require.NoError(tb, err)
	require.Len(tb, encoded, size)
	return encoded
}

// binaryFrameWithData returns the msgpack encoding of
// {"seq":1,"action":action,"data":{"a":<value>}}, where value is already
// msgpack encoded.
func binaryFrameWithData(tb testing.TB, action string, value []byte) []byte {
	require.Less(tb, len(action), 32, "only fixstr lengths are built here")

	b := []byte{0x83} // three entry map
	b = append(b, 0xA3)
	b = append(b, "seq"...)
	b = append(b, 0x01)
	b = append(b, 0xA6)
	b = append(b, "action"...)
	b = append(b, 0xA0|byte(len(action)))
	b = append(b, action...)
	b = append(b, 0xA4)
	b = append(b, "data"...)
	b = append(b, 0x81, 0xA1, 'a') // one entry map with key "a"
	return append(b, value...)
}

// nestedMsgpackArrays returns depth one element arrays nested in each other,
// ending in an empty array.
func nestedMsgpackArrays(depth int) []byte {
	b := make([]byte, 0, depth)
	for range depth - 1 {
		b = append(b, 0x91)
	}
	return append(b, 0x90)
}

// nestedMsgpackMaps returns depth one entry maps keyed "k" nested in each
// other, ending in an empty map.
func nestedMsgpackMaps(depth int) []byte {
	b := make([]byte, 0, depth*3)
	for range depth - 1 {
		b = append(b, 0x81, 0xA1, 'k')
	}
	return append(b, 0x80)
}

// flatMsgpackArray returns an array of the given number of small integers.
func flatMsgpackArray(elements int) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0xDC}, uint16(elements))
	for range elements {
		b = append(b, 0x01)
	}
	return b
}

// statusesByIDsRequest returns a request shaped like get_statuses_by_ids for
// the given number of user IDs.
func statusesByIDsRequest(action string, count int) *model.WebSocketRequest {
	ids := make([]any, 0, count)
	for range count {
		ids = append(ids, model.NewId())
	}
	return &model.WebSocketRequest{
		Seq:    1,
		Action: action,
		Data:   map[string]any{"user_ids": ids},
	}
}

// nestedMapsRequest returns a request whose data nests depth maps.
func nestedMapsRequest(action string, depth int) *model.WebSocketRequest {
	var value any = "leaf"
	for range depth {
		value = map[string]any{"k": value}
	}
	return &model.WebSocketRequest{
		Seq:    1,
		Action: action,
		Data:   map[string]any{"nested": value},
	}
}

func encodeFrame(tb testing.TB, messageType int, req *model.WebSocketRequest) []byte {
	var frame []byte
	var err error
	if messageType == websocket.BinaryMessage {
		frame, err = msgpack.Marshal(req)
	} else {
		frame, err = json.Marshal(req)
	}
	require.NoError(tb, err)
	return frame
}

func TestWebConnLimitsFrameStructure(t *testing.T) {
	th := Setup(t)
	defer th.TearDown()

	user := th.CreateUserOrGuest(false)
	session := model.Session{
		UserId:    user.Id,
		Token:     model.NewId(),
		ExpiresAt: model.GetMillis() + 100000,
	}

	const action = "test_frame_structure_action"
	routed := make(chan *model.WebSocketRequest, 1)
	th.Service.WebSocketRouter.Handle(action, &recordingWebSocketHandler{requests: routed})

	testCases := []struct {
		name           string
		messageType    int
		frame          []byte
		wantDispatched bool
	}{
		{
			name:           "deeply nested text frame is rejected",
			messageType:    websocket.TextMessage,
			frame:          nestedTextFrame(action, 4000),
			wantDispatched: false,
		},
		{
			name:           "text frame nested past the depth limit is rejected",
			messageType:    websocket.TextMessage,
			frame:          nestedTextFrame(action, 64),
			wantDispatched: false,
		},
		{
			name:           "text frame exceeding the token limit is rejected",
			messageType:    websocket.TextMessage,
			frame:          flatTextFrame(action, 3000),
			wantDispatched: false,
		},
		{
			name:           "binary frame of deeply nested arrays is rejected",
			messageType:    websocket.BinaryMessage,
			frame:          binaryFrameWithData(t, action, nestedMsgpackArrays(1000)),
			wantDispatched: false,
		},
		{
			name:           "binary frame of arrays nested past the depth limit is rejected",
			messageType:    websocket.BinaryMessage,
			frame:          binaryFrameWithData(t, action, nestedMsgpackArrays(64)),
			wantDispatched: false,
		},
		{
			name:           "binary frame of maps nested past the depth limit is rejected",
			messageType:    websocket.BinaryMessage,
			frame:          binaryFrameWithData(t, action, nestedMsgpackMaps(64)),
			wantDispatched: false,
		},
		{
			name:           "binary frame exceeding the token limit is rejected",
			messageType:    websocket.BinaryMessage,
			frame:          binaryFrameWithData(t, action, flatMsgpackArray(2000)),
			wantDispatched: false,
		},
		{
			name:           "authentication challenge shaped text frame is dispatched",
			messageType:    websocket.TextMessage,
			frame:          fmt.Appendf(nil, `{"seq":1,"action":%q,"data":{"token":%q}}`, action, model.NewId()),
			wantDispatched: true,
		},
		{
			name:           "authentication challenge shaped binary frame is dispatched",
			messageType:    websocket.BinaryMessage,
			frame:          encodeFrame(t, websocket.BinaryMessage, &model.WebSocketRequest{Seq: 1, Action: action, Data: map[string]any{"token": model.NewId()}}),
			wantDispatched: true,
		},
		{
			name:           "text frame listing many user IDs is dispatched",
			messageType:    websocket.TextMessage,
			frame:          encodeFrame(t, websocket.TextMessage, statusesByIDsRequest(action, 250)),
			wantDispatched: true,
		},
		{
			name:           "binary frame listing many user IDs is dispatched",
			messageType:    websocket.BinaryMessage,
			frame:          encodeFrame(t, websocket.BinaryMessage, statusesByIDsRequest(action, 250)),
			wantDispatched: true,
		},
		{
			name:           "text frame with moderate nesting is dispatched",
			messageType:    websocket.TextMessage,
			frame:          encodeFrame(t, websocket.TextMessage, nestedMapsRequest(action, 10)),
			wantDispatched: true,
		},
		{
			name:           "binary frame with moderate nesting is dispatched",
			messageType:    websocket.BinaryMessage,
			frame:          encodeFrame(t, websocket.BinaryMessage, nestedMapsRequest(action, 10)),
			wantDispatched: true,
		},
		{
			name:           "text frame at the read limit is dispatched",
			messageType:    websocket.TextMessage,
			frame:          textFrameOfSize(t, action, model.SocketMaxMessageSizeKb),
			wantDispatched: true,
		},
		{
			name:           "binary frame at the read limit is dispatched",
			messageType:    websocket.BinaryMessage,
			frame:          binaryFrameOfSize(t, action, model.SocketMaxMessageSizeKb),
			wantDispatched: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.LessOrEqual(t, len(tc.frame), model.SocketMaxMessageSizeKb, "frames are built within the read limit")

			s := newAuthenticatedWebConnServer(t, th, session, 1)

			clientConn, wc := s.dial(t)
			require.True(t, wc.IsAuthenticated())

			require.NoError(t, clientConn.WriteMessage(tc.messageType, tc.frame))

			select {
			case got := <-routed:
				require.Truef(t, tc.wantDispatched,
					"a %d byte frame was dispatched to its handler", len(tc.frame))
				assert.Equal(t, action, got.Action)

				clientConn.Close()
				s.waitForReadPumps(t, 1)
			case <-s.readPumpDone:
				require.Falsef(t, tc.wantDispatched,
					"readPump returned without dispatching a %d byte frame", len(tc.frame))

				clientConn.Close()
			case <-time.After(5 * time.Second):
				require.FailNow(t, "the connection neither dispatched the frame nor closed")
			}
		})
	}
}

func TestWebConnLimitsFrameStructureUnauthenticated(t *testing.T) {
	th := setupChallengeHelper(t)
	defer th.TearDown()

	challengeFrame := func(data string) []byte {
		return fmt.Appendf(nil, `{"seq":1,"action":%q,"data":%s}`, model.WebsocketAuthenticationChallenge, data)
	}

	testCases := []struct {
		name              string
		frame             func(token string) []byte
		wantAuthenticated bool
	}{
		{
			name: "authentication challenge authenticates the connection",
			frame: func(token string) []byte {
				return challengeFrame(fmt.Sprintf(`{"token":%q}`, token))
			},
			wantAuthenticated: true,
		},
		{
			name: "deeply nested authentication challenge is rejected",
			frame: func(token string) []byte {
				return challengeFrame(fmt.Sprintf(`{"token":%q,"a":%s%s}`, token, strings.Repeat("[", 4000), strings.Repeat("]", 4000)))
			},
			wantAuthenticated: false,
		},
		{
			name: "authentication challenge exceeding the token limit is rejected",
			frame: func(token string) []byte {
				return challengeFrame(fmt.Sprintf(`{"token":%q,"a":[%s]}`, token, strings.TrimSuffix(strings.Repeat("1,", 3000), ",")))
			},
			wantAuthenticated: false,
		},
		{
			name: "deeply nested frame for another action is rejected",
			frame: func(string) []byte {
				return nestedTextFrame("test_unauthenticated_action", 4000)
			},
			wantAuthenticated: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			userSession := createUserSession(t, th, th.BasicUser.Id)
			frame := tc.frame(userSession.Token)
			require.LessOrEqual(t, len(frame), model.SocketMaxMessageSizeKb, "frames are built within the read limit")

			s := newAuthenticatedWebConnServer(t, th, model.Session{}, 1)

			clientConn, wc := s.dial(t)
			require.False(t, wc.IsAuthenticated())

			require.NoError(t, clientConn.WriteMessage(websocket.TextMessage, frame))

			if tc.wantAuthenticated {
				assert.Eventually(t, func() bool {
					return wc.GetSessionToken() == userSession.Token
				}, 5*time.Second, 10*time.Millisecond, "the authentication challenge was not handled")

				clientConn.Close()
				s.waitForReadPumps(t, 1)
			} else {
				select {
				case <-s.readPumpDone:
				case <-time.After(5 * time.Second):
					assert.Failf(t, "readPump kept the connection open",
						"a %d byte frame from an unauthenticated connection was accepted", len(frame))
					clientConn.Close()
					s.waitForReadPumps(t, 1)
				}
				assert.Empty(t, wc.GetSessionToken(), "the connection was authenticated by a rejected frame")
			}

			// A handled challenge registers the connection with its hub, which
			// waits for the connection's pump to finish when it stops.
			if wc.UserId != "" {
				go wc.Pump()
				<-wc.pumpFinished
			}
		})
	}
}

func TestWebConnSkipsPluginForwardingWithoutImplementingPlugins(t *testing.T) {
	th := Setup(t)
	defer th.TearDown()

	user := th.CreateUserOrGuest(false)
	session := model.Session{
		UserId:    user.Id,
		Token:     model.NewId(),
		ExpiresAt: model.GetMillis() + 100000,
	}

	const action = "test_plugin_forwarding_action"
	routed := make(chan *model.WebSocketRequest, 1)
	th.Service.WebSocketRouter.Handle(action, &recordingWebSocketHandler{requests: routed})

	testCases := []struct {
		name        string
		messageType int
	}{
		{name: "text frame", messageType: websocket.TextMessage},
		{name: "binary frame", messageType: websocket.BinaryMessage},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// The hookRunner the server uses reports no plugins environment,
			// so no plugin implements WebSocketMessageHasBeenPosted.
			s := newAuthenticatedWebConnServer(t, th, session, 1)

			clientConn, wc := s.dial(t)
			require.True(t, wc.IsAuthenticated())
			require.Nil(t, wc.HookRunner.GetPluginsEnvironment())

			frame := encodeFrame(t, tc.messageType, &model.WebSocketRequest{
				Seq:    1,
				Action: action,
				Data:   map[string]any{"channel_id": model.NewId()},
			})
			require.NoError(t, clientConn.WriteMessage(tc.messageType, frame))

			select {
			case <-routed:
			case <-time.After(5 * time.Second):
				require.FailNow(t, "the request was not dispatched to its handler")
			}

			clientConn.Close()
			s.waitForReadPumps(t, 1)

			assert.Zero(t, len(wc.pluginPosted), "the request was forwarded to the plugin hooks although no plugin implements them")
		})
	}
}

func TestCheckFrameStructureBoundaries(t *testing.T) {
	nestedJSONArrays := func(depth int) []byte {
		return []byte(strings.Repeat("[", depth) + strings.Repeat("]", depth))
	}
	// An array of n-1 values is n tokens.
	flatJSONArray := func(tokens int) []byte {
		return []byte("[" + strings.TrimSuffix(strings.Repeat("1,", tokens-1), ",") + "]")
	}
	checkJSON := func(frame []byte, limits *frameLimits) error {
		return checkJSONStructure(frame, limits)
	}
	checkMsgpack := func(frame []byte, limits *frameLimits) error {
		r := bytes.NewReader(frame)
		tokens := 0
		return checkMsgpackValue(msgpack.NewDecoder(r), r, 1, &tokens, limits)
	}

	encodings := []struct {
		name   string
		nested func(depth int) []byte
		flat   func(tokens int) []byte
		check  func(frame []byte, limits *frameLimits) error
	}{
		{name: "json", nested: nestedJSONArrays, flat: flatJSONArray, check: checkJSON},
		{name: "msgpack", nested: nestedMsgpackArrays, flat: func(tokens int) []byte { return flatMsgpackArray(tokens - 1) }, check: checkMsgpack},
	}
	limitSets := []struct {
		name   string
		limits *frameLimits
	}{
		{name: "unauthenticated", limits: &unauthenticatedFrameLimits},
		{name: "authenticated", limits: &authenticatedFrameLimits},
	}

	for _, enc := range encodings {
		for _, ls := range limitSets {
			t.Run(enc.name+"/"+ls.name, func(t *testing.T) {
				assert.NoError(t, enc.check(enc.nested(ls.limits.depth), ls.limits))
				assert.ErrorIs(t, enc.check(enc.nested(ls.limits.depth+1), ls.limits), errFrameTooDeep)
				assert.NoError(t, enc.check(enc.flat(ls.limits.tokens), ls.limits))
				assert.ErrorIs(t, enc.check(enc.flat(ls.limits.tokens+1), ls.limits), errFrameTooManyTokens)
			})
		}
	}

	t.Run("truncated input", func(t *testing.T) {
		assert.Error(t, checkJSON([]byte(`{"seq":1,"data":[1,2`), &authenticatedFrameLimits))
		assert.ErrorIs(t, checkMsgpack([]byte{0x93, 0x01}, &authenticatedFrameLimits), io.ErrUnexpectedEOF)
		assert.ErrorIs(t, checkMsgpack([]byte{0xDD, 0x7F, 0xFF, 0xFF, 0xFF}, &authenticatedFrameLimits), io.ErrUnexpectedEOF)
		assert.ErrorIs(t, checkMsgpack([]byte{0xDA, 0xFF, 0xFF, 'a'}, &authenticatedFrameLimits), io.ErrUnexpectedEOF)
	})

	t.Run("msgpack extension values are rejected", func(t *testing.T) {
		timestamp, err := msgpack.Marshal(time.Unix(1, 0))
		require.NoError(t, err)
		assert.ErrorIs(t, checkMsgpack(timestamp, &authenticatedFrameLimits), errFrameExtension)
	})
}

func TestWebConnRejectsFramesPastUnauthenticatedLimits(t *testing.T) {
	th := setupChallengeHelper(t)
	defer th.TearDown()

	userSession := createUserSession(t, th, th.BasicUser.Id)
	extra := strings.TrimSuffix(strings.Repeat("1,", unauthenticatedFrameLimits.tokens), ",")
	frame := fmt.Appendf(nil, `{"seq":1,"action":%q,"data":{"token":%q,"a":[%s]}}`,
		model.WebsocketAuthenticationChallenge, userSession.Token, extra)

	require.NoError(t, checkJSONStructure(frame, &authenticatedFrameLimits), "the frame is within the authenticated limits")

	s := newAuthenticatedWebConnServer(t, th, model.Session{}, 1)
	clientConn, wc := s.dial(t)
	require.False(t, wc.IsAuthenticated())

	require.NoError(t, clientConn.WriteMessage(websocket.TextMessage, frame))

	select {
	case <-s.readPumpDone:
	case <-time.After(5 * time.Second):
		clientConn.Close()
		s.waitForReadPumps(t, 1)
		require.FailNow(t, "readPump accepted a frame past the unauthenticated limits")
	}
	assert.Empty(t, wc.GetSessionToken())
}

func TestWebConnFrameLimitsFeatureFlagOff(t *testing.T) {
	th := Setup(t)
	defer th.TearDown()
	th.Service.configStore.SetReadOnlyFF(false)
	th.Service.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.WebSocketFrameLimits = false
	})
	require.False(t, th.Service.Config().FeatureFlags.WebSocketFrameLimits)

	user := th.CreateUserOrGuest(false)
	session := model.Session{
		UserId:    user.Id,
		Token:     model.NewId(),
		ExpiresAt: model.GetMillis() + 100000,
	}

	const action = "test_flag_off_action"
	routed := make(chan *model.WebSocketRequest, 1)
	th.Service.WebSocketRouter.Handle(action, &recordingWebSocketHandler{requests: routed})

	testCases := []struct {
		name        string
		messageType int
		frame       []byte
	}{
		{name: "deeply nested text frame", messageType: websocket.TextMessage, frame: nestedTextFrame(action, 64)},
		{name: "text frame past the token limit", messageType: websocket.TextMessage, frame: flatTextFrame(action, 3000)},
		{name: "deeply nested binary frame", messageType: websocket.BinaryMessage, frame: binaryFrameWithData(t, action, nestedMsgpackArrays(64))},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := newAuthenticatedWebConnServer(t, th, session, 1)
			clientConn, wc := s.dial(t)
			require.True(t, wc.IsAuthenticated())

			require.NoError(t, clientConn.WriteMessage(tc.messageType, tc.frame))

			select {
			case got := <-routed:
				assert.Equal(t, action, got.Action)
			case <-s.readPumpDone:
				require.FailNow(t, "readPump rejected the frame with the feature flag off")
			case <-time.After(5 * time.Second):
				require.FailNow(t, "the frame was not dispatched to its handler")
			}

			select {
			case posted := <-wc.pluginPosted:
				assert.Equal(t, action, posted.req.Action)
				assert.Contains(t, posted.req.Data, model.WebSocketRemoteAddr)
			case <-time.After(5 * time.Second):
				require.FailNow(t, "the request was not forwarded to the plugin hooks")
			}

			clientConn.Close()
			s.waitForReadPumps(t, 1)
		})
	}
}
