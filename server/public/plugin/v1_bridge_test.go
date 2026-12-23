// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestNewNoopHooks_ZeroGoroutinesAndSafeCalls(t *testing.T) {
	before := runtime.NumGoroutine()

	for range 500 {
		h := NewNoopHooks()
		impl, err := h.Implemented()
		require.NoError(t, err)
		require.Empty(t, impl)
		require.NoError(t, h.OnActivate())
		require.NoError(t, h.OnDeactivate())
		require.NoError(t, h.OnConfigurationChange())

		post := &model.Post{Message: "hello"}
		gotPost, reject := h.MessageWillBePosted(&Context{}, post)
		require.Equal(t, post, gotPost)
		require.Empty(t, reject)

		rec := httptest.NewRecorder()
		h.ServeHTTP(&Context{}, rec, httptest.NewRequest(http.MethodGet, "/", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
	}

	runtime.GC()
	require.LessOrEqual(t, runtime.NumGoroutine()-before, 4)
}

func TestNewRPCClientHooks_ClosesOwnedFallbackLogger(t *testing.T) {
	runtime.GC()
	before := runtime.NumGoroutine()

	for range 100 {
		_, _, closer := NewRPCClientHooks(func(_ context.Context, _ string, _ []byte) ([]byte, error) {
			return nil, errors.New("noop")
		}, nil, []string{})
		require.NoError(t, closer.Close())
	}

	require.Eventually(t, func() bool {
		runtime.GC()
		return runtime.NumGoroutine()-before <= 4
	}, 3*time.Second, 20*time.Millisecond, "NewRPCClientHooks leaked goroutines after Close")
}

func TestLegacyAPIDispatcherRefusesStreamingMethods(t *testing.T) {
	// The embedded nil API panics if a refused method reaches it.
	dispatch := NewLegacyAPIDispatcher(struct{ API }{})

	encode := func(args any) []byte {
		var buf bytes.Buffer
		require.NoError(t, gob.NewEncoder(&buf).Encode(args))
		return buf.Bytes()
	}
	for method, args := range map[string]any{
		"InstallPlugin":                         &Z_InstallPluginArgs{PluginStreamID: 1},
		"PluginHTTPStream":                      &Z_PluginHTTPStreamArgs{ResponseBodyStream: 1, Request: &HTTPRequestSubset{}},
		"ReceiveSharedChannelAttachmentSyncMsg": &Z_ReceiveSharedChannelAttachmentSyncMsgArgs{DataStreamID: 1},
		"UploadData":                            &Z_UploadDataArgs{PluginStreamID: 1},
	} {
		t.Run(method, func(t *testing.T) {
			for name, payload := range map[string][]byte{"no arguments": nil, "a stream": encode(args)} {
				require.NotPanics(t, func() {
					_, err := dispatch(context.Background(), method, payload)
					require.ErrorContains(t, err, errNoStreams.Error(), name)
				})
			}
		})
	}
	t.Run("a request context stream", func(t *testing.T) {
		_, err := dispatch(context.Background(), "PluginHTTPStream", encode(&Z_PluginHTTPStreamArgs{RequestContextStream: 1, ResponseBodyStream: 1}))
		require.ErrorContains(t, err, errNoStreams.Error())
	})
}
