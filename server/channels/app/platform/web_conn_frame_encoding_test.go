// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// binaryFrameWithRawData returns the msgpack encoding of
// {"seq":1,"action":action,"data":<data>}, where data is already msgpack
// encoded.
func binaryFrameWithRawData(tb testing.TB, action string, data []byte) []byte {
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
	return append(b, data...)
}

// ext16 returns an ext16 value of type 5 carrying payload.
func ext16(payload []byte) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0xC8}, uint16(len(payload)))
	b = append(b, 0x05)
	return append(b, payload...)
}

// mapOfValue returns a one entry msgpack map {"a": <value>}.
func mapOfValue(value []byte) []byte {
	return append([]byte{0x81, 0xA1, 'a'}, value...)
}

func TestWebConnLimitsExtensionWrappedFrameStructure(t *testing.T) {
	th := Setup(t)
	defer th.TearDown()

	user := th.CreateUserOrGuest(false)
	session := model.Session{
		UserId:    user.Id,
		Token:     model.NewId(),
		ExpiresAt: model.GetMillis() + 100000,
	}

	const action = "test_ext_frame_structure_action"
	routed := make(chan *model.WebSocketRequest, 1)
	th.Service.WebSocketRouter.Handle(action, &recordingWebSocketHandler{requests: routed})

	testCases := []struct {
		name  string
		frame []byte
	}{
		{
			name:  "ext value carrying data nested past the depth limit",
			frame: binaryFrameWithRawData(t, action, ext16(mapOfValue(nestedMsgpackArrays(4000)))),
		},
		{
			name:  "ext value carrying data exceeding the token limit",
			frame: binaryFrameWithRawData(t, action, ext16(mapOfValue(flatMsgpackArray(4000)))),
		},
		{
			// fixext1 whose single payload byte is a map header; the map's
			// entries follow the ext value.
			name:  "fixext header ahead of data nested past the depth limit",
			frame: append(binaryFrameWithRawData(t, action, []byte{0xD4, 0x05, 0x81}), append([]byte{0xA1, 'a'}, nestedMsgpackArrays(4000)...)...),
		},
		{
			// ext8 of length one whose payload byte is a map header; the
			// map's entries follow the ext value.
			name:  "ext8 header ahead of data exceeding the token limit",
			frame: append(binaryFrameWithRawData(t, action, []byte{0xC7, 0x01, 0x05, 0x81}), append([]byte{0xA1, 'a'}, flatMsgpackArray(4000)...)...),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.LessOrEqual(t, len(tc.frame), model.SocketMaxMessageSizeKb, "frames are built within the read limit")

			s := newAuthenticatedWebConnServer(t, th, session, 1)

			clientConn, wc := s.dial(t)
			require.True(t, wc.IsAuthenticated())

			require.NoError(t, clientConn.WriteMessage(websocket.BinaryMessage, tc.frame))

			select {
			case got := <-routed:
				assert.Failf(t, "the frame was dispatched to its handler",
					"a %d byte frame was dispatched with data %d entries wide", len(tc.frame), len(got.Data))

				clientConn.Close()
				s.waitForReadPumps(t, 1)
			case <-s.readPumpDone:
				clientConn.Close()
			case <-time.After(5 * time.Second):
				require.FailNow(t, "the connection neither dispatched the frame nor closed")
			}
		})
	}
}

// bytesAllocatedPerCall returns the average number of bytes allocated by fn.
func bytesAllocatedPerCall(fn func()) uint64 {
	const runs = 50
	fn()

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range runs {
		fn()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / runs
}

func TestDecodeBinaryRequestAllocatesInProportionToFrame(t *testing.T) {
	const action = "test_declared_length_action"

	// Decoding a request never needs more than a small multiple of the read
	// limit, whatever lengths the frame declares.
	const maxBytesPerDecode = 16 * model.SocketMaxMessageSizeKb

	testCases := []struct {
		name      string
		frame     []byte
		wantError bool
	}{
		{
			name:  "frame at the read limit",
			frame: binaryFrameOfSize(t, action, model.SocketMaxMessageSizeKb),
		},
		{
			name:      "str32 declaring 1 MiB",
			frame:     binaryFrameWithData(t, action, []byte{0xDB, 0x00, 0x10, 0x00, 0x00}),
			wantError: true,
		},
		{
			name:      "str32 declaring the largest length",
			frame:     binaryFrameWithData(t, action, []byte{0xDB, 0xFF, 0xFF, 0xFF, 0xFF}),
			wantError: true,
		},
		{
			name:      "bin32 declaring 1 MiB",
			frame:     binaryFrameWithData(t, action, []byte{0xC6, 0x00, 0x10, 0x00, 0x00}),
			wantError: true,
		},
		{
			name:      "ext32 declaring 1 MiB",
			frame:     binaryFrameWithData(t, action, []byte{0xC9, 0x00, 0x10, 0x00, 0x00, 0x05}),
			wantError: true,
		},
		{
			name:      "map key str32 declaring 1 MiB",
			frame:     binaryFrameWithRawData(t, action, []byte{0x81, 0xDB, 0x00, 0x10, 0x00, 0x00}),
			wantError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			allocated := bytesAllocatedPerCall(func() {
				var req model.WebSocketRequest
				err = decodeBinaryRequest(bytes.NewReader(tc.frame), &req, &authenticatedFrameLimits)
			})

			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.LessOrEqualf(t, allocated, uint64(maxBytesPerDecode),
				"decoding a %d byte frame allocated %d bytes", len(tc.frame), allocated)
		})
	}
}
