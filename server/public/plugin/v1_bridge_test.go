// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"context"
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

	for i := 0; i < 500; i++ {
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

	for i := 0; i < 100; i++ {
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
