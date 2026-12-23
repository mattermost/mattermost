// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrorID(t *testing.T) {
	for id, expected := range map[string]string{
		"api.context.session_expired.app_error":      "api.context.session_expired.app_error",
		"plugin.message_will_be_posted.dismiss_post": "plugin.message_will_be_posted.dismiss_post",
		"Post rejected by plugin. secret":            otherValue,
		"secret":                                     otherValue,
		"":                                           otherValue,
		"a.b\nc":                                     otherValue,
		"a." + strings.Repeat("b", 200):              otherValue,
	} {
		assert.Equal(t, expected, ErrorID(id).kv.Value.AsString(), id)
	}
}

func TestClientValues(t *testing.T) {
	assert.Equal(t, "GET", HTTPMethod("GET").kv.Value.AsString())
	assert.Equal(t, "_OTHER", HTTPMethod("SECRET").kv.Value.AsString())
	assert.Equal(t, "HTTP /route", HTTPSpanName("SECRET", "/route"))
	assert.Equal(t, "web", OriginClient("web").kv.Value.AsString())
	assert.Equal(t, otherValue, OriginClient("secret").kv.Value.AsString())
	assert.Equal(t, otherValue, PageLoadContext("secret").kv.Value.AsString())
	assert.Equal(t, "Chrome", ClientName("Chrome").kv.Value.AsString())
	assert.Equal(t, otherValue, ClientName("secret").kv.Value.AsString())
	assert.Equal(t, "Windows 10", ClientOS("Windows 10").kv.Value.AsString())
	assert.Equal(t, otherValue, ClientOS("secret").kv.Value.AsString())
}

func TestClientVersion(t *testing.T) {
	for version, expected := range map[string]string{
		"40.1":              "40.1",
		"5.10.0":            "5.10.0",
		"5.10.0-secret.1":   "5.10.0",
		"2.31.0+500":        "2.31.0",
		"203.0.113.77":      "203.0.113",
		"secret":            otherValue,
		"secret/5.10.0":     otherValue,
		"4915112345678.1.0": otherValue,
		"":                  otherValue,
	} {
		assert.Equal(t, expected, ClientVersion(version).kv.Value.AsString(), version)
	}
}

func TestRouteTemplate(t *testing.T) {
	for _, tc := range []struct{ template, subpath, expected string }{
		{"/api/v4/posts", "/", "/api/v4/posts"},
		{"/api/v4/users/{user_id:[A-Za-z0-9]+}/posts/{post_id:[a-z]{26}}", "/", "/api/v4/users/{user_id}/posts/{post_id}"},
		{"/chat/api/v4/{anything:.*}", "/chat", "/api/v4/{anything}"},
		{"/{plain}/time:zone", "/", "/{plain}/time:zone"},
	} {
		assert.Equal(t, tc.expected, RouteTemplate(tc.template, tc.subpath))
	}
}

func TestSitesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range Sites() {
		assert.False(t, seen[name], name)
		seen[name] = true
	}
}
