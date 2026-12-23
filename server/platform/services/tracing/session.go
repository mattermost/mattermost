// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"go.opentelemetry.io/otel/attribute"

	"github.com/mattermost/mattermost/server/public/model"
)

// Login types, as recorded in the mattermost.login_type attribute.
const (
	loginNone                = "none"
	loginSession             = "session"
	loginPersonalAccessToken = "personal_access_token"
	loginOAuth               = "oauth"
	loginBot                 = "bot"
	loginLocal               = "local"
	loginCloudKey            = "cloud_key"
	loginRemoteCluster       = "remote_cluster"
)

// SetSession records how the request was authenticated. It also records the IDs of the user and the
// session, unless the settings leave them out. The session can be nil or empty.
func (s *Service) SetSession(span *Span, session *model.Session) {
	if !span.Sampled() {
		return
	}
	span.SetAttributes(Attribute{attribute.String("mattermost.login_type", loginType(session))})
	if session == nil || !s.includeIDs.Load() {
		return
	}
	if session.UserId != "" {
		span.SetAttributes(Attribute{attribute.String("user_id", session.UserId)})
	}
	if session.Id != "" {
		span.SetAttributes(Attribute{attribute.String("session_id", session.Id)})
	}
}

func loginType(session *model.Session) string {
	switch {
	case session == nil:
		return loginNone
	case session.Local:
		return loginLocal
	case session.Props[model.SessionPropType] == model.SessionTypeCloudKey:
		return loginCloudKey
	case session.Props[model.SessionPropType] == model.SessionTypeRemoteclusterToken:
		return loginRemoteCluster
	case session.UserId == "":
		return loginNone
	case session.IsBotUser():
		// Before the token check, because bots log in with personal access tokens.
		return loginBot
	case session.IsUserAccessToken():
		return loginPersonalAccessToken
	case session.IsOAuth:
		return loginOAuth
	default:
		return loginSession
	}
}
