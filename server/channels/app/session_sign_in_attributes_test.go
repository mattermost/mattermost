// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
)

func createSessionWithSignInRecord(t *testing.T, th *TestHelper, rec *model.SignInRecord) *model.Session {
	t.Helper()
	session := &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}}
	if rec != nil {
		session.SetSignInRecord(*rec)
	}
	session, appErr := th.App.CreateSession(th.Context, session)
	require.Nil(t, appErr)
	return session
}

func TestBuildAccessControlSubjectSignInAttributes(t *testing.T) {
	totp := &model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP, SignedInAt: 1000}

	t.Run("leaves them out with the flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		session := createSessionWithSignInRecord(t, th, totp)

		subject, appErr := th.App.BuildAccessControlSubjectForSession(th.Context.WithSession(session), "")
		require.Nil(t, appErr)
		assert.Empty(t, subject.Session)
	})

	t.Run("adds them from the sign-in record without the session attributes feature", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		session := createSessionWithSignInRecord(t, th, totp)

		subject, appErr := th.App.BuildAccessControlSubjectForSession(th.Context.WithSession(session), "")
		require.Nil(t, appErr)
		assert.Equal(t, map[string]any{
			model.SessionSignInAttributeProvider:       model.SignInProviderEmail,
			model.SessionSignInAttributeCredentialType: model.SignInCredentialPassword,
			model.SessionSignInAttributeMfaUsed:        "true",
			model.SessionSignInAttributeMfaMethod:      model.SignInMfaTOTP,
			model.SessionSignInAttributeSignedInAt:     int64(1000),
		}, subject.Session)
	})

	t.Run("reports no MFA for a session from before the flag", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		session := createSessionWithSignInRecord(t, th, nil)

		subject, appErr := th.App.BuildAccessControlSubjectForSession(th.Context.WithSession(session), "")
		require.Nil(t, appErr)
		assert.Equal(t, map[string]any{
			model.SessionSignInAttributeMfaUsed:   "false",
			model.SessionSignInAttributeMfaMethod: model.SignInMfaNone,
		}, subject.Session)
	})

	t.Run("reports no MFA for a personal access token session", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })

		token, appErr := th.App.CreateUserAccessToken(th.Context, &model.UserAccessToken{UserId: th.BasicUser.Id, Description: "sign-in attributes"})
		require.Nil(t, appErr)
		session, appErr := th.App.GetSession(token.Token)
		require.Nil(t, appErr)

		subject, appErr := th.App.BuildAccessControlSubjectForSession(th.Context.WithSession(session), "")
		require.Nil(t, appErr)
		assert.Equal(t, model.SignInProviderAccessToken, subject.Session[model.SessionSignInAttributeProvider])
		assert.Equal(t, model.SignInCredentialAccessToken, subject.Session[model.SessionSignInAttributeCredentialType])
		assert.Equal(t, "false", subject.Session[model.SessionSignInAttributeMfaUsed])
		assert.Equal(t, model.SignInMfaNone, subject.Session[model.SessionSignInAttributeMfaMethod])
	})

	t.Run("can't be set by a client header, the attribute cache or request attributes", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		enableSessionAttributesCollection(t, th)
		enableSessionAttributeFields(t, th, model.SessionAttributesPropertyFieldOSPlatform)
		session := createSessionWithSignInRecord(t, th, &model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword})
		rctx := th.Context.WithSession(session)

		forged := map[string]any{
			model.SessionSignInAttributeMfaUsed:   "true",
			model.SessionSignInAttributeMfaMethod: model.SignInMfaTOTP,
			model.SessionSignInAttributeProvider:  model.SignInProviderSaml,
		}
		r := newSessionAttributesRequest(t, testUserAgentDesktop, "192.0.2.10:1234")
		headerAttrs := map[string]any{model.SessionAttributesPropertyFieldOSPlatform: "linux"}
		maps.Copy(headerAttrs, forged)
		r.Header.Set(model.SessionAttributeHeaderClientAttributes, encodeClientSessionAttributesHeader(t, headerAttrs))
		rctx = th.App.ProcessSessionAttributesRequest(rctx, r)
		require.NoError(t, th.App.Srv().Store().SessionAttribute().Refresh(session.Id, forged, model.GetMillis()))
		rctx = WithRequestSessionAttributes(rctx, &platform.RequestSessionAttributes{
			Platform:      model.SessionAttributePlatformDesktop,
			ServerDerived: forged,
		})

		subject, appErr := th.App.BuildAccessControlSubjectForSession(rctx, "")
		require.Nil(t, appErr)
		assert.Equal(t, "false", subject.Session[model.SessionSignInAttributeMfaUsed])
		assert.Equal(t, model.SignInMfaNone, subject.Session[model.SessionSignInAttributeMfaMethod])
		assert.Equal(t, model.SignInProviderEmail, subject.Session[model.SessionSignInAttributeProvider])
	})
}

func TestABACEtagFollowsSignInAttributes(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true })

	withoutMfa := createSessionWithSignInRecord(t, th, &model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, SignedInAt: 1})
	withMfa := createSessionWithSignInRecord(t, th, &model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP, SignedInAt: 1})

	etag := func(session *model.Session) string {
		return th.App.AppendABACEtag(th.Context.WithSession(session), "base", th.BasicChannel.Id)
	}
	assert.NotEqual(t, sessionEtagPart(etag(withoutMfa)), sessionEtagPart(etag(withMfa)))

	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
	assert.Equal(t, sessionEtagPart(etag(withoutMfa)), sessionEtagPart(etag(withMfa)))
}

func sessionEtagPart(etag string) string {
	parts := strings.Split(etag, ".")
	return parts[len(parts)-1]
}

func TestChannelAccessStrongerSignInDenial(t *testing.T) {
	strongerSignIn := func(t *testing.T, h *channelReadAccessHarness) {
		mockACS := h.mockACS(t)
		governed(mockACS)
		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
			Return(model.NewStrongerSignInAccessDecision(), nil)
	}

	t.Run("records the reason with the enforcement denial", func(t *testing.T) {
		h := setupChannelReadAccessTest(t)
		strongerSignIn(t, h)

		require.False(t, h.th.App.EnforceChannelReadAccess(h.rctx, h.th.BasicUser.Id, h.th.BasicChannel))
		assert.Equal(t, h.th.BasicChannel.Id, channelAccessDenialChannelID(h.rctx))
		assert.True(t, ChannelAccessDenialNeedsStrongerSignIn(h.rctx))
	})

	t.Run("keeps a plain denial plain", func(t *testing.T) {
		h := setupChannelReadAccessTest(t)
		mockACS := h.mockACS(t)
		governed(mockACS)
		decides(mockACS, false)

		require.False(t, h.th.App.EnforceChannelReadAccess(h.rctx, h.th.BasicUser.Id, h.th.BasicChannel))
		assert.Equal(t, h.th.BasicChannel.Id, channelAccessDenialChannelID(h.rctx))
		assert.False(t, ChannelAccessDenialNeedsStrongerSignIn(h.rctx))
	})

	t.Run("reports nothing without a request memo", func(t *testing.T) {
		h := setupChannelReadAccessTest(t)
		strongerSignIn(t, h)
		rctx := h.th.Context.WithSession(h.rctx.Session())

		require.False(t, h.th.App.EnforceChannelReadAccess(rctx, h.th.BasicUser.Id, h.th.BasicChannel))
		assert.False(t, ChannelAccessDenialNeedsStrongerSignIn(rctx))
	})

	t.Run("tells the client in the render decision", func(t *testing.T) {
		h := setupChannelReadAccessTest(t)
		strongerSignIn(t, h)

		resp, appErr := h.th.App.SearchAllowedActionsForCurrentUser(h.rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: h.th.BasicChannel.Id},
			Actions:  []string{model.AccessControlPolicyActionChannelReadAccess},
		})
		require.Nil(t, appErr)
		rendered := resp.Decisions[model.AccessControlPolicyActionChannelReadAccess]
		assert.False(t, rendered.Allowed)
		assert.Equal(t, model.RenderDecisionReasonStrongerSignIn, rendered.Reason)
	})
}
