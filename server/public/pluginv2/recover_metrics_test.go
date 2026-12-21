// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRecoverInterceptorAndPluginIDMetrics(t *testing.T) {
	srv := NewServer(nil, WithServerPluginID("com.example.demo"))
	require.Equal(t, "com.example.demo", srv.Metrics().PluginID())

	// Unary panic is recovered and returned as codes.Internal without crashing.
	_, err := srv.unaryInterceptor(
		context.Background(),
		nil,
		&grpc.UnaryServerInfo{FullMethod: "/mattermost.plugin.v2.PluginHooksService/MessageWillBePosted"},
		func(ctx context.Context, req any) (any, error) {
			panic("boom-unary")
		},
	)
	require.Error(t, err)
	require.Equal(t, codes.Internal, status.Code(err))
	require.Contains(t, err.Error(), "boom-unary")
	require.Equal(t, int64(1), srv.Metrics().PanicCount("/mattermost.plugin.v2.PluginHooksService/MessageWillBePosted"))

	// Prometheus exposition carries plugin_id label on every metric series.
	var buf bytes.Buffer
	require.NoError(t, srv.Metrics().WritePrometheus(&buf))
	out := buf.String()
	require.Contains(t, out, `mattermost_pluginv2_sdk_hook_requests_total{plugin_id="com.example.demo"`)
	require.Contains(t, out, `mattermost_pluginv2_sdk_hook_duration_seconds_sum{plugin_id="com.example.demo"`)
	require.Contains(t, out, `mattermost_pluginv2_sdk_panics_total{plugin_id="com.example.demo"`)
}
