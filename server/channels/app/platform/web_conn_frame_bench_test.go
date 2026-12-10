// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// BenchmarkReadWebSocketRequest measures the work readPump does for one frame,
// decoding it and, where readPump would, cloning it for the plugin hook, with
// the WebSocketFrameLimits feature flag off and on.
func BenchmarkReadWebSocketRequest(b *testing.B) {
	sdp := bytes.Repeat([]byte{0x5a}, 3*1024)

	frames := []struct {
		name        string
		messageType int
		frame       []byte
	}{
		{
			name:        "authentication_challenge",
			messageType: websocket.TextMessage,
			frame: encodeFrame(b, websocket.TextMessage, &model.WebSocketRequest{
				Seq: 1, Action: string(model.WebsocketAuthenticationChallenge), Data: map[string]any{"token": model.NewId()},
			}),
		},
		{
			name:        "user_typing",
			messageType: websocket.TextMessage,
			frame: encodeFrame(b, websocket.TextMessage, &model.WebSocketRequest{
				Seq: 2, Action: "user_typing", Data: map[string]any{"channel_id": model.NewId(), "parent_id": ""},
			}),
		},
		{
			name:        "get_statuses_by_ids_250",
			messageType: websocket.TextMessage,
			frame:       encodeFrame(b, websocket.TextMessage, statusesByIDsRequest("get_statuses_by_ids", 250)),
		},
		{
			name:        "text_at_read_limit",
			messageType: websocket.TextMessage,
			frame:       textFrameOfSize(b, "test_action", model.SocketMaxMessageSizeKb),
		},
		{
			name:        "calls_sdp_binary",
			messageType: websocket.BinaryMessage,
			frame: encodeFrame(b, websocket.BinaryMessage, &model.WebSocketRequest{
				Seq: 3, Action: "custom_com.mattermost.calls_sdp", Data: map[string]any{"data": sdp},
			}),
		},
		{
			name:        "get_statuses_by_ids_250_binary",
			messageType: websocket.BinaryMessage,
			frame:       encodeFrame(b, websocket.BinaryMessage, statusesByIDsRequest("get_statuses_by_ids", 250)),
		},
		{
			name:        "attack_nested_arrays",
			messageType: websocket.TextMessage,
			frame:       nestedTextFrame("x", 4000),
		},
		{
			name:        "attack_empty_maps",
			messageType: websocket.TextMessage,
			frame:       fmt.Appendf(nil, `{"seq":1,"action":"x","data":{"a":[%s]}}`, strings.TrimSuffix(strings.Repeat("{},", 1015), ",")),
		},
		{
			name:        "attack_empty_maps_within_limits",
			messageType: websocket.TextMessage,
			frame:       fmt.Appendf(nil, `{"seq":1,"action":"x","data":{"a":[%s]}}`, strings.TrimSuffix(strings.Repeat("{},", 500), ",")),
		},
	}

	modes := []struct {
		name          string
		limits        *frameLimits
		authenticated bool
		forwarded     bool
	}{
		// On master every request is cloned for the plugin hook.
		{name: "flag_off", authenticated: true, forwarded: true},
		// A plugin implementing the hook, such as Calls, keeps the clone.
		{name: "flag_on_with_hook", limits: &authenticatedFrameLimits, authenticated: true, forwarded: true},
		{name: "flag_on_without_hook", limits: &authenticatedFrameLimits, authenticated: true},
		{name: "flag_on_unauthenticated", limits: &unauthenticatedFrameLimits},
		{name: "flag_off_unauthenticated", forwarded: true},
	}

	for _, f := range frames {
		require.LessOrEqual(b, len(f.frame), model.SocketMaxMessageSizeKb)

		for _, m := range modes {
			// Binary frames from unauthenticated connections are rejected
			// before they are read, with or without the flag.
			if f.messageType == websocket.BinaryMessage && !m.authenticated {
				continue
			}

			b.Run("frame="+f.name+"/mode="+m.name, func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(f.frame)))
				for b.Loop() {
					var req model.WebSocketRequest
					var err error
					if f.messageType == websocket.TextMessage {
						err = decodeTextRequest(bytes.NewReader(f.frame), &req, m.limits)
					} else {
						err = decodeBinaryRequest(bytes.NewReader(f.frame), &req, m.limits)
					}
					if err != nil || !m.forwarded {
						continue
					}
					if _, err := req.Clone(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
