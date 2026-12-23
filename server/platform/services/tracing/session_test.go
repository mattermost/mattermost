// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func TestSetSession(t *testing.T) {
	settings := model.TracingSettings{SamplingRatio: new(1.0)}
	settings.SetDefaults()
	service, recorder, err := NewForTest(settings, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Shutdown(context.Background()) })

	record := func(session *model.Session) map[string]any {
		_, span := service.StartSpan(context.Background(), siteTest, "test")
		service.SetSession(span, session)
		span.End()
		spans := recorder.Spans()
		return spans[len(spans)-1].Attributes
	}

	for name, tc := range map[string]struct {
		session   *model.Session
		loginType string
	}{
		"no session":     {loginType: "none"},
		"empty session":  {session: &model.Session{}, loginType: "none"},
		"login":          {session: &model.Session{Id: "s", UserId: "u"}, loginType: "session"},
		"access token":   {session: &model.Session{Id: "s", UserId: "u", Props: model.StringMap{"type": "UserAccessToken"}}, loginType: "personal_access_token"},
		"bot":            {session: &model.Session{Id: "s", UserId: "u", Props: model.StringMap{"type": "UserAccessToken", "is_bot": "true"}}, loginType: "bot"},
		"OAuth app":      {session: &model.Session{Id: "s", UserId: "u", IsOAuth: true}, loginType: "oauth"},
		"unknown type":   {session: &model.Session{Id: "s", UserId: "u", Props: model.StringMap{"type": "secret"}}, loginType: "session"},
		"local mode":     {session: &model.Session{Local: true}, loginType: "local"},
		"cloud key":      {session: &model.Session{Token: "secret", Props: model.StringMap{"type": "CloudKey"}}, loginType: "cloud_key"},
		"remote cluster": {session: &model.Session{Token: "secret", Props: model.StringMap{"type": "RemoteClusterToken"}}, loginType: "remote_cluster"},
	} {
		t.Run(name, func(t *testing.T) {
			expected := map[string]any{"mattermost.login_type": tc.loginType}
			off := settings
			off.IncludeUserAndSessionIDs = new(false)
			service.UpdateSettings(off)
			assert.Equal(t, expected, record(tc.session))

			if tc.session != nil && tc.session.UserId != "" {
				expected["user_id"] = "u"
				expected["session_id"] = "s"
			}
			service.UpdateSettings(settings)
			assert.Equal(t, expected, record(tc.session))
		})
	}

	assert.NotPanics(t, func() { service.SetSession(nil, &model.Session{UserId: "u"}) })
}
