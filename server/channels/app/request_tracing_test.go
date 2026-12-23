// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

func TestRequestAttributes(t *testing.T) {
	service, recorder, err := tracing.NewForTest(model.TracingSettings{SamplingRatio: new(1.0)}, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Shutdown(context.Background()) })

	record := func(r *http.Request) map[string]any {
		_, span := service.StartSpan(context.Background(), tracing.SiteAPI, "test")
		span.SetAttributes(RequestAttributes(r)...)
		span.End()
		spans := recorder.Spans()
		return spans[len(spans)-1].Attributes
	}

	t.Run("client", func(t *testing.T) {
		for _, tc := range testUserAgents {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Header.Set("User-Agent", tc.UserAgent)
			attributes := record(r)
			// The parser returns only names that are allowed.
			assert.NotEqual(t, "other", attributes["user_agent.name"], tc.Name)
			assert.NotEqual(t, "other", attributes["user_agent.version"], tc.Name)
			assert.NotEqual(t, "other", attributes["user_agent.os.name"], tc.Name)
			for _, value := range attributes {
				assert.NotEqual(t, tc.UserAgent, value)
			}
		}
	})

	t.Run("desktop app", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345"))
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.6998.205 Electron/35.7.5 Safari/537.36 Mattermost/5.13.0-private")
		assert.Equal(t, map[string]any{
			"http.request.method":      "POST",
			"http.request.body.size":   int64(5),
			"mattermost.origin_client": "desktop",
			"user_agent.name":          "Desktop App",
			"user_agent.version":       "5.13.0",
			"user_agent.os.name":       "Windows 10",
		}, record(r))
	})

	t.Run("unknown client and size", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.Header.Set("User-Agent", "private-agent/1.2.3")
		r.ContentLength = -1
		assert.Equal(t, map[string]any{
			"http.request.method":      "POST",
			"mattermost.origin_client": "web",
		}, record(r))
	})
}
