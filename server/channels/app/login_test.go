// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/password/hashers"
	"github.com/mattermost/mattermost/server/v8/channels/app/password/phcparser"
)

func TestCWSLogin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	license := model.NewTestLicense()
	license.Features.Cloud = new(true)
	th.App.Srv().SetLicense(license)

	t.Run("Should authenticate user when CWS login is enabled and tokens are equal", func(t *testing.T) {
		token := model.NewToken(model.TokenTypeCWSAccess, "")
		defer func() {
			appErr := th.App.DeleteToken(token)
			require.Nil(t, appErr)
		}()

		th.App.Srv().SetCWSTokenOverride(token.Token)
		th.App.Srv().SetCWSLoginIDOverride(th.BasicUser.Username)
		t.Cleanup(func() {
			th.App.Srv().SetCWSTokenOverride("")
			th.App.Srv().SetCWSLoginIDOverride("")
		})
		user, appErr := th.App.AuthenticateUserForLogin(th.Context, "", th.BasicUser.Username, "", "", token.Token, false)
		require.Nil(t, appErr)
		require.NotNil(t, user)
		require.Equal(t, th.BasicUser.Username, user.Username)
		_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
		require.NoError(t, err)
		appErr = th.App.DeleteToken(token)
		require.Nil(t, appErr)
	})

	t.Run("Should not authenticate the user when CWS token was used", func(t *testing.T) {
		token := model.NewToken(model.TokenTypeCWSAccess, "")
		th.App.Srv().SetCWSTokenOverride(token.Token)
		th.App.Srv().SetCWSLoginIDOverride(th.BasicUser.Username)
		t.Cleanup(func() {
			th.App.Srv().SetCWSTokenOverride("")
			th.App.Srv().SetCWSLoginIDOverride("")
		})
		require.NoError(t, th.App.Srv().Store().Token().Save(token))
		defer func() {
			appErr := th.App.DeleteToken(token)
			require.Nil(t, appErr)
		}()

		user, err := th.App.AuthenticateUserForLogin(th.Context, "", th.BasicUser.Username, "", "", token.Token, false)
		require.NotNil(t, err)
		require.Nil(t, user)
	})

	setCWSLicense := func(t *testing.T, cloud bool) {
		license := model.NewTestLicense()
		license.Features.Cloud = new(cloud)
		th.App.Srv().SetLicense(license)
		t.Cleanup(func() {
			cloudLicense := model.NewTestLicense()
			cloudLicense.Features.Cloud = new(true)
			th.App.Srv().SetLicense(cloudLicense)
		})
	}

	t.Run("Should bind the CWS token to the CWS login ID", func(t *testing.T) {
		testCases := []struct {
			name     string
			cloud    bool
			email    func(user *model.User) string
			bindTo   func(user, otherUser *model.User) string
			loginID  func(user, otherUser *model.User) string
			expectOK bool
		}{
			{
				name:     "self-hosted license with a matching login ID",
				bindTo:   func(user, _ *model.User) string { return user.Username },
				loginID:  func(user, _ *model.User) string { return user.Username },
				expectOK: true,
			},
			{
				name:     "self-hosted license with a login ID differing only in case",
				bindTo:   func(user, _ *model.User) string { return user.Username },
				loginID:  func(user, _ *model.User) string { return strings.ToUpper(user.Username) },
				expectOK: true,
			},
			{
				name:    "self-hosted license without the CWS login ID",
				bindTo:  func(_, _ *model.User) string { return "" },
				loginID: func(user, _ *model.User) string { return user.Username },
			},
			{
				name:    "self-hosted license with a mismatched login ID",
				bindTo:  func(_, otherUser *model.User) string { return otherUser.Username },
				loginID: func(user, _ *model.User) string { return user.Username },
			},
			{
				name:    "self-hosted license with the email of the bound username",
				bindTo:  func(user, _ *model.User) string { return user.Username },
				loginID: func(user, _ *model.User) string { return user.Email },
			},
			{
				name:    "self-hosted license with a login ID matching only under Unicode case folding",
				email:   func(user *model.User) string { return "σοσ" + user.Id + "@example.com" },
				bindTo:  func(user, _ *model.User) string { return strings.Replace(user.Email, "σοσ", "σος", 1) },
				loginID: func(user, _ *model.User) string { return user.Email },
			},
			{
				name:    "Cloud license without the CWS login ID",
				cloud:   true,
				bindTo:  func(_, _ *model.User) string { return "" },
				loginID: func(user, _ *model.User) string { return user.Email },
			},
			{
				name:     "Cloud license with a matching login ID",
				cloud:    true,
				bindTo:   func(user, _ *model.User) string { return user.Email },
				loginID:  func(user, _ *model.User) string { return user.Email },
				expectOK: true,
			},
			{
				name:    "Cloud license with a mismatched login ID",
				cloud:   true,
				bindTo:  func(_, otherUser *model.User) string { return otherUser.Username },
				loginID: func(user, _ *model.User) string { return user.Username },
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				setCWSLicense(t, tc.cloud)
				token := model.NewToken(model.TokenTypeCWSAccess, "")
				th.App.Srv().SetCWSTokenOverride(token.Token)
				user := th.CreateUser(t)
				otherUser := th.CreateUser(t)
				if tc.email != nil {
					user.Email = tc.email(user)
					_, err := th.App.Srv().Store().User().Update(th.Context, user, false)
					require.NoError(t, err)
				}
				th.App.Srv().SetCWSLoginIDOverride(tc.bindTo(user, otherUser))
				t.Cleanup(func() {
					th.App.Srv().SetCWSTokenOverride("")
					th.App.Srv().SetCWSLoginIDOverride("")
					_ = th.App.Srv().Store().Token().Delete(token.Token)
				})

				authenticatedUser, appErr := th.App.AuthenticateUserForLogin(th.Context, "", tc.loginID(user, otherUser), "", "", token.Token, false)
				_, tokenErr := th.App.Srv().Store().Token().GetByToken(token.Token)
				if !tc.expectOK {
					require.NotNil(t, appErr, "expected the CWS login to be rejected")
					require.Nil(t, authenticatedUser)
					require.Error(t, tokenErr, "a rejected login must not consume the token")
					return
				}
				require.Nil(t, appErr)
				require.Equal(t, user.Id, authenticatedUser.Id)
				require.NoError(t, tokenErr)
			})
		}
	})

	t.Run("Should not authenticate the user with the CWS token", func(t *testing.T) {
		testCases := []struct {
			name  string
			setup func(t *testing.T, token *model.Token, bind func(user *model.User)) *model.User
		}{
			{
				name: "when the token was used before the token cleanup window",
				setup: func(t *testing.T, token *model.Token, bind func(user *model.User)) *model.User {
					token.CreateAt = model.GetMillis() - model.MaxTokenExipryTime - time.Hour.Milliseconds()
					require.NoError(t, th.App.Srv().Store().Token().Save(token))
					doTokenCleanup(th.App.Srv())
					return th.CreateUser(t)
				},
			},
			{
				name: "when the user is deactivated",
				setup: func(t *testing.T, token *model.Token, bind func(user *model.User)) *model.User {
					user, appErr := th.App.UpdateActive(th.Context, th.CreateUser(t), false)
					require.Nil(t, appErr)
					return user
				},
			},
			{
				name: "when the user has logged in before",
				setup: func(t *testing.T, token *model.Token, bind func(user *model.User)) *model.User {
					user := th.CreateUser(t)
					require.NoError(t, th.App.Srv().Store().User().UpdateLastLogin(user.Id, model.GetMillis()))
					return user
				},
			},
			{
				name: "when the user has logged in with the CWS token before",
				setup: func(t *testing.T, token *model.Token, bind func(user *model.User)) *model.User {
					user := th.CreateUser(t)
					bind(user)
					authenticatedUser, appErr := th.App.AuthenticateUserForLogin(th.Context, "", user.Username, "", "", token.Token, false)
					require.Nil(t, appErr)
					_, appErr = th.App.DoLogin(th.Context, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), authenticatedUser, model.LoginOptions{SignIn: PasswordSignInRecord(authenticatedUser, false)})
					require.Nil(t, appErr)

					// Without the stored token, the user's login state alone decides the result.
					require.NoError(t, th.App.Srv().Store().Token().Delete(token.Token))
					return user
				},
			},
		}

		variants := []struct {
			name  string
			cloud bool
		}{
			{name: "on a Cloud license", cloud: true},
			{name: "on a self-hosted license"},
		}

		for _, variant := range variants {
			for _, tc := range testCases {
				t.Run(variant.name+" "+tc.name, func(t *testing.T) {
					setCWSLicense(t, variant.cloud)
					token := model.NewToken(model.TokenTypeCWSAccess, "")
					th.App.Srv().SetCWSTokenOverride(token.Token)
					t.Cleanup(func() {
						th.App.Srv().SetCWSTokenOverride("")
						th.App.Srv().SetCWSLoginIDOverride("")
						_ = th.App.Srv().Store().Token().Delete(token.Token)
					})
					bind := func(user *model.User) {
						th.App.Srv().SetCWSLoginIDOverride(user.Username)
					}

					user := tc.setup(t, token, bind)
					bind(user)

					authenticatedUser, appErr := th.App.AuthenticateUserForLogin(th.Context, "", user.Username, "", "", token.Token, false)
					require.NotNil(t, appErr, "expected the CWS login to be rejected")
					require.Nil(t, authenticatedUser)
				})
			}
		}
	})
}

func TestGetUserForLogin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("Should get user with username when sign in with username is enabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithUsername = new(true)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, "", th.BasicUser.Username)
		require.Nil(t, appErr)
		require.NotNil(t, user)
		require.Equal(t, th.BasicUser.Username, user.Username)
	})

	t.Run("Should not get user with username when sign in with username is disabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithUsername = new(false)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, "", th.BasicUser.Username)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		require.Nil(t, user)
	})

	t.Run("Should get user with email when sign in with email is enabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithEmail = new(true)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, "", th.BasicUser.Email)
		require.Nil(t, appErr)
		require.NotNil(t, user)
		require.Equal(t, th.BasicUser.Username, user.Username)
	})

	t.Run("Should not user with email when sign in with email is disabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithEmail = new(false)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, "", th.BasicUser.Email)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		require.Nil(t, user)
	})

	t.Run("Should get user with user ID when sign in with email is enabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithEmail = new(true)
			config.EmailSettings.EnableSignInWithUsername = new(false)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, th.BasicUser.Id, "")
		require.Nil(t, appErr)
		require.NotNil(t, user)
		require.Equal(t, th.BasicUser.Username, user.Username)
	})

	t.Run("Should get user with user ID when sign in with username is enabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithEmail = new(false)
			config.EmailSettings.EnableSignInWithUsername = new(true)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, th.BasicUser.Id, "")
		require.Nil(t, appErr)
		require.NotNil(t, user)
		require.Equal(t, th.BasicUser.Username, user.Username)
	})

	t.Run("Should not get user with user ID when both sign in with email and username are disabled", func(t *testing.T) {
		th.UpdateConfig(t, func(config *model.Config) {
			config.EmailSettings.EnableSignInWithEmail = new(false)
			config.EmailSettings.EnableSignInWithUsername = new(false)
		})

		user, appErr := th.App.GetUserForLogin(th.Context, th.BasicUser.Id, "")
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		require.Nil(t, user)
	})
}

func TestDoLoginMethodProp(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })

	for name, opts := range map[string]model.LoginOptions{
		"web":    {},
		"mobile": {IsMobile: true},
	} {
		t.Run(name+" sign-in is marked standard", func(t *testing.T) {
			session, err := th.App.DoLogin(th.Context, httptest.NewRecorder(), &http.Request{}, th.BasicUser, opts)
			require.Nil(t, err)

			stored, err := th.App.GetSession(session.Token)
			require.Nil(t, err)
			assert.Equal(t, model.SessionLoginMethodStandard, stored.Props[model.SessionPropLoginMethod])
		})
	}

	t.Run("passkey sign-in is marked passkey", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = true })
		session, err := th.App.DoLogin(th.Context, httptest.NewRecorder(), &http.Request{}, th.BasicUser, model.LoginOptions{IsPasskey: true})
		require.Nil(t, err)

		stored, err := th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, model.SessionLoginMethodPasskey, stored.Props[model.SessionPropLoginMethod])
	})

	t.Run("passkey sign-in records the passkey id", func(t *testing.T) {
		id := model.NewId()
		session, err := th.App.DoLogin(th.Context, httptest.NewRecorder(), &http.Request{}, th.BasicUser, model.LoginOptions{IsPasskey: true, PasskeyId: id})
		require.Nil(t, err)

		stored, err := th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, id, stored.Props[model.SessionPropPasskeyId])
	})

	t.Run("passkey sign-in without an id adds no passkey id", func(t *testing.T) {
		session, err := th.App.DoLogin(th.Context, httptest.NewRecorder(), &http.Request{}, th.BasicUser, model.LoginOptions{IsPasskey: true})
		require.Nil(t, err)

		stored, err := th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, model.SessionLoginMethodPasskey, stored.Props[model.SessionPropLoginMethod])
		assert.NotContains(t, stored.Props, model.SessionPropPasskeyId)
	})

	t.Run("standard sign-in ignores a passkey id", func(t *testing.T) {
		session, err := th.App.DoLogin(th.Context, httptest.NewRecorder(), &http.Request{}, th.BasicUser, model.LoginOptions{PasskeyId: model.NewId()})
		require.Nil(t, err)

		stored, err := th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.NotContains(t, stored.Props, model.SessionPropPasskeyId)
	})

	t.Run("personal access token session is not marked", func(t *testing.T) {
		token := createPersonalAccessToken(t, th, th.BasicUser.Id)
		session, err := th.App.createSessionForUserAccessToken(th.Context, token.Token)
		require.Nil(t, err)
		assert.NotContains(t, session.Props, model.SessionPropLoginMethod)
	})
}

func TestAttachSessionCookies(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	attach := func(t *testing.T, loginMethod string) map[string]*http.Cookie {
		t.Helper()
		session := &model.Session{Token: model.NewId(), UserId: th.BasicUser.Id}
		session.AddProp(model.SessionPropLoginMethod, loginMethod)
		rec := httptest.NewRecorder()
		th.App.AttachSessionCookies(th.Context.WithSession(session), rec, &http.Request{})

		cookies := map[string]*http.Cookie{}
		for _, c := range rec.Result().Cookies() {
			cookies[c.Name] = c
		}
		return cookies
	}

	t.Run("passkey session sets the login method cookie like the user id cookie", func(t *testing.T) {
		cookies := attach(t, model.SessionLoginMethodPasskey)

		c := cookies[model.SessionCookieLoginMethod]
		require.NotNil(t, c)
		assert.Equal(t, model.SessionLoginMethodPasskey, c.Value)
		assert.False(t, c.HttpOnly)
		assert.Equal(t, cookies[model.SessionCookieUser].Path, c.Path)
		assert.Equal(t, cookies[model.SessionCookieUser].MaxAge, c.MaxAge)
		assert.Greater(t, c.MaxAge, 0)
	})

	t.Run("standard session expires the login method cookie", func(t *testing.T) {
		cookies := attach(t, model.SessionLoginMethodStandard)

		c := cookies[model.SessionCookieLoginMethod]
		require.NotNil(t, c)
		assert.Less(t, c.MaxAge, 0)
		assert.Equal(t, cookies[model.SessionCookieUser].Path, c.Path)
	})
}

func TestDoLoginVoIPDeviceId(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	r := &http.Request{}
	w := httptest.NewRecorder()

	// sessionCount returns the number of live sessions for the user — used to
	// verify "no session created" on validation failures.
	sessionCount := func(t *testing.T) int {
		t.Helper()
		sessions, err := th.App.GetSessions(th.Context, th.BasicUser.Id)
		require.Nil(t, err)
		return len(sessions)
	}

	// Expiry is computed from time.Now() inside DoLogin, so assert duration
	// from now within a tolerance rather than against an absolute value.
	assertExpiryHours := func(t *testing.T, session *model.Session, hours int) {
		t.Helper()
		expected := model.GetMillis() + int64(hours)*60*60*1000
		assert.InDelta(t, expected, session.ExpiresAt, float64(10*1000))
	}

	mobileHours := 720
	webHours := 240
	th.UpdateConfig(t, func(cfg *model.Config) {
		cfg.ServiceSettings.SessionLengthMobileInHours = &mobileHours
		cfg.ServiceSettings.SessionLengthWebInHours = &webHours
	})

	t.Run("no device tokens produces a web-length session without IsMobile", func(t *testing.T) {
		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{SignIn: PasswordSignInRecord(th.BasicUser, false)})
		require.Nil(t, err)
		require.NotNil(t, session)

		assert.Empty(t, session.DeviceId)
		assert.Empty(t, session.VoIPDeviceId)
		assert.NotEqual(t, "true", session.Props[model.UserAuthServiceIsMobile],
			"absence of any device token must not flip IsMobile")
		assertExpiryHours(t, session, webHours)
	})

	t.Run("DeviceId-only login produces a mobile session with the standard token", func(t *testing.T) {
		token := "apple_rn:standardhappy"
		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:   PasswordSignInRecord(th.BasicUser, false),
			DeviceId: token,
		})
		require.Nil(t, err)
		require.NotNil(t, session)

		assert.Equal(t, token, session.DeviceId)
		assert.Empty(t, session.VoIPDeviceId)
		assert.Equal(t, "true", session.Props[model.UserAuthServiceIsMobile])
		assertExpiryHours(t, session, mobileHours)
	})

	t.Run("VoIPDeviceId-only login produces a mobile session with the VoIP token", func(t *testing.T) {
		token := "apple_rn:voiphappy"
		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			VoIPDeviceId: token,
		})
		require.Nil(t, err)
		require.NotNil(t, session)

		assert.Empty(t, session.DeviceId)
		assert.Equal(t, token, session.VoIPDeviceId)
		assert.Equal(t, "true", session.Props[model.UserAuthServiceIsMobile],
			"presence of VoIPDeviceId must imply IsMobile")
		assertExpiryHours(t, session, mobileHours)
	})

	t.Run("rejects malformed VoIP token without creating a session", func(t *testing.T) {
		before := sessionCount(t)

		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			VoIPDeviceId: "bogus",
		})

		require.NotNil(t, err)
		require.Nil(t, session)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.Equal(t, "api.user.attach_device_id.invalid_voip_device_id.app_error", err.Id)
		assert.Equal(t, before, sessionCount(t), "validation must reject before any session is built")
	})

	t.Run("rejects android_rn token in the VoIP slot (iOS-only allowlist)", func(t *testing.T) {
		// android_rn is valid for the standard allowlist but not VoIP. This
		// pins down that the two validators are genuinely distinct.
		before := sessionCount(t)

		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			VoIPDeviceId: "android_rn:abcdef0123",
		})

		require.NotNil(t, err)
		require.Nil(t, session)
		assert.Equal(t, "api.user.attach_device_id.invalid_voip_device_id.app_error", err.Id)
		assert.Equal(t, before, sessionCount(t))
	})

	t.Run("rejects malformed standard DeviceId even when VoIP token is valid", func(t *testing.T) {
		// Validation order must not short-circuit on the first valid field —
		// a bad standard token should fail the whole login.
		before := sessionCount(t)

		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			DeviceId:     "bogus",
			VoIPDeviceId: "apple_rn:abcdef0123",
		})

		require.NotNil(t, err)
		require.Nil(t, session)
		assert.Equal(t, "api.user.attach_device_id.invalid_device_id.app_error", err.Id)
		assert.Equal(t, before, sessionCount(t))
	})

	t.Run("revokes prior session that registered the same VoIP token", func(t *testing.T) {
		voIPToken := "apple_rn:revoke-by-voip"

		prior, appErr := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			VoIPDeviceId: voIPToken,
		})
		require.Nil(t, appErr)
		require.NotNil(t, prior)

		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			VoIPDeviceId: voIPToken,
		})
		require.Nil(t, err)
		require.NotNil(t, session)

		// Prior session matching the VoIP token must be gone; the new one stays.
		_, getErr := th.App.GetSessionById(th.Context, prior.Id)
		require.Error(t, getErr, "prior session with the same VoIP token must be revoked")

		fresh, getErr := th.App.GetSessionById(th.Context, session.Id)
		require.NoError(t, getErr)
		require.NotNil(t, fresh)
	})

	t.Run("dual-token login revokes by DeviceId and VoIPDeviceId independently", func(t *testing.T) {
		// Two prior sessions: one matched by standard DeviceId, one by VoIPDeviceId.
		// A dual-token login must revoke both.
		standardToken := "apple_rn:dual-standard"
		voIPToken := "apple_rn:dual-voip"

		priorStandard, appErr := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:   PasswordSignInRecord(th.BasicUser, false),
			DeviceId: standardToken,
		})
		require.Nil(t, appErr)

		priorVoIP, appErr := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			VoIPDeviceId: voIPToken,
		})
		require.Nil(t, appErr)

		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{
			SignIn:       PasswordSignInRecord(th.BasicUser, false),
			DeviceId:     standardToken,
			VoIPDeviceId: voIPToken,
		})
		require.Nil(t, err)
		require.NotNil(t, session)

		assert.Equal(t, standardToken, session.DeviceId)
		assert.Equal(t, voIPToken, session.VoIPDeviceId)

		_, getErr := th.App.GetSessionById(th.Context, priorStandard.Id)
		require.Error(t, getErr, "prior session matched by DeviceId must be revoked")
		_, getErr = th.App.GetSessionById(th.Context, priorVoIP.Id)
		require.Error(t, getErr, "prior session matched by VoIPDeviceId must be revoked")
	})
}

func TestDoLogin_RespectsUserDeleteAt(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
			"github.com/mattermost/mattermost/server/public/model"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) UserWillLogIn(c *plugin.Context, user *model.User) string {
			_ = p.API.KVSet(user.Id, []byte("called"))
			return ""
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.Len(t, pluginIDs, 1)
	require.NoError(t, activationErrors[0])
	pluginID := pluginIDs[0]

	r := &http.Request{}

	for _, tc := range []struct {
		name       string
		kind       string
		deactivate bool
		wantErrID  string
		wantStatus int
	}{
		{name: "DeleteAt zero", kind: "user"},
		{
			name:       "DeleteAt set",
			kind:       "user",
			deactivate: true,
			wantErrID:  "api.user.login.inactive.app_error",
			wantStatus: http.StatusUnauthorized,
		},
		{name: "guest DeleteAt zero", kind: "guest"},
		{
			name:       "guest DeleteAt set",
			kind:       "guest",
			deactivate: true,
			wantErrID:  "api.user.login.inactive.app_error",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "system admin DeleteAt set",
			kind:       "admin",
			deactivate: true,
			wantErrID:  "api.user.login.inactive.app_error",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "bot DeleteAt zero",
			kind:       "bot",
			wantErrID:  "api.user.login.bot_login_forbidden.app_error",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "bot DeleteAt set",
			kind:       "bot",
			deactivate: true,
			wantErrID:  "api.user.login.inactive.app_error",
			wantStatus: http.StatusUnauthorized,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			var user *model.User
			switch tc.kind {
			case "guest":
				user = th.CreateGuest(t)
			case "admin":
				user = th.CreateUser(t)
				_, appErr := th.App.UpdateUserRoles(th.Context, user.Id, model.SystemUserRoleId+" "+model.SystemAdminRoleId, false)
				require.Nil(t, appErr)
				var getErr *model.AppError
				user, getErr = th.App.GetUser(th.Context, user.Id)
				require.Nil(t, getErr)
			case "bot":
				bot := th.CreateBot(t)
				var getErr *model.AppError
				user, getErr = th.App.GetUser(th.Context, bot.UserId)
				require.Nil(t, getErr)
			default:
				user = th.CreateUser(t)
			}
			if tc.deactivate {
				var appErr *model.AppError
				user, appErr = th.App.UpdateActive(th.Context, user, false)
				require.Nil(t, appErr)
			}

			sessionsBefore, getErr := th.App.GetSessions(th.Context, user.Id)
			require.Nil(t, getErr)

			// Checks that DoLogin consults user DeleteAt and IsBot before creating a session.
			session, err := th.App.DoLogin(th.Context, w, r, user, model.LoginOptions{SignIn: PasswordSignInRecord(user, false)})
			hookValue, kvErr := th.App.GetPluginKey(pluginID, user.Id)
			require.NoError(t, kvErr)
			if tc.wantErrID == "" {
				require.Nil(t, err)
				require.NotNil(t, session)
				assert.Equal(t, user.Id, session.UserId)
				assert.Equal(t, "called", string(hookValue))
				return
			}

			require.NotNil(t, err)
			require.Nil(t, session)
			assert.Equal(t, tc.wantStatus, err.StatusCode)
			assert.Equal(t, tc.wantErrID, err.Id)
			assert.Nil(t, hookValue, "UserWillLogIn must not run for a rejected user")

			sessionsAfter, getErr := th.App.GetSessions(th.Context, user.Id)
			require.Nil(t, getErr)
			assert.Equal(t, len(sessionsBefore), len(sessionsAfter))
		})
	}
}

// countingCompareHasher counts CompareHashAndPassword calls for one password
// that actually ran the inner hasher's key derivation, so that parallel tests
// sharing the global test hasher do not affect the count.
type countingCompareHasher struct {
	inner    hashers.PasswordHasher
	password string
	compares atomic.Int64
}

func (h *countingCompareHasher) Hash(password string) (string, error) {
	return h.inner.Hash(password)
}

func (h *countingCompareHasher) IsPHCValid(phc phcparser.PHC) bool {
	return h.inner.IsPHCValid(phc)
}

func (h *countingCompareHasher) CompareHashAndPassword(phc phcparser.PHC, password string) error {
	err := h.inner.CompareHashAndPassword(phc, password)
	if password == h.password && (err == nil || errors.Is(err, hashers.ErrMismatchedHashAndPassword)) {
		h.compares.Add(1)
	}
	return err
}

func installCountingCompareHasher(t *testing.T, password string) *countingCompareHasher {
	t.Helper()
	previous := hashers.GetLatestHasher()
	h := &countingCompareHasher{inner: hashers.FastTestHasher(), password: password}
	hashers.SetTestHasher(h)
	t.Cleanup(func() { hashers.SetTestHasher(previous) })
	return h
}

func TestAuthenticateUserForLoginUnknownAccountHashes(t *testing.T) {
	th := Setup(t).InitBasic(t)

	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.EmailSettings.EnableSignInWithEmail = true
		*cfg.EmailSettings.EnableSignInWithUsername = true
		*cfg.ServiceSettings.MaximumLoginAttempts = 10
	})

	wrongPassword := "wrong-password-" + model.NewId()
	counter := installCountingCompareHasher(t, wrongPassword)

	user := th.CreateUser(t)

	testCases := []struct {
		name           string
		id             string
		loginID        string
		wantErrID      string
		wantStatusCode int
		wantCompare    bool
	}{
		{
			name:           "unknown username",
			loginID:        "unknown" + model.NewUsername(),
			wantErrID:      "store.sql_user.get_for_login.app_error",
			wantStatusCode: http.StatusBadRequest,
			wantCompare:    true,
		},
		{
			name:           "unknown email",
			loginID:        "unknown-" + model.NewId() + "@example.com",
			wantErrID:      "store.sql_user.get_for_login.app_error",
			wantStatusCode: http.StatusBadRequest,
			wantCompare:    true,
		},
		{
			name:           "unknown user id",
			id:             model.NewId(),
			wantErrID:      MissingAccountError,
			wantStatusCode: http.StatusBadRequest,
			wantCompare:    true,
		},
		{
			// checkUserPassword resolves the hasher from the stored PHC string and never
			// returns the installed test hasher, so the counter cannot observe this path.
			name:           "existing user with wrong password",
			loginID:        user.Username,
			wantErrID:      "api.user.check_user_password.invalid.app_error",
			wantStatusCode: http.StatusUnauthorized,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before := counter.compares.Load()

			authUser, appErr := th.App.AuthenticateUserForLogin(th.Context, tc.id, tc.loginID, wrongPassword, "", "", false)
			require.NotNil(t, appErr)
			require.Nil(t, authUser)
			assert.Equal(t, tc.wantErrID, appErr.Id)
			assert.Equal(t, tc.wantStatusCode, appErr.StatusCode)

			if tc.wantCompare {
				assert.GreaterOrEqual(t, counter.compares.Load()-before, int64(1), "expected a password hash comparison for an unknown account")
			}
		})
	}
}

func TestAuthenticateUserForLoginNonPasswordAccountHashes(t *testing.T) {
	th := Setup(t).InitBasic(t)

	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.EmailSettings.EnableSignInWithEmail = true
		*cfg.EmailSettings.EnableSignInWithUsername = true
		*cfg.ServiceSettings.MaximumLoginAttempts = 10
		*cfg.LdapSettings.Enable = false
	})

	wrongPassword := "wrong-password-" + model.NewId()
	counter := installCountingCompareHasher(t, wrongPassword)

	testCases := []struct {
		name        string
		authService string
		wantErrID   string
	}{
		{
			name:        "gitlab account",
			authService: model.UserAuthServiceGitlab,
			wantErrID:   "api.user.login.use_auth_service.app_error",
		},
		{
			name:        "saml account",
			authService: model.UserAuthServiceSaml,
			wantErrID:   "api.user.login.use_auth_service.app_error",
		},
		{
			name:        "openid account",
			authService: model.ServiceOpenid,
			wantErrID:   "api.user.login.use_auth_service.app_error",
		},
		{
			name:        "ldap account with ldap unavailable",
			authService: model.UserAuthServiceLdap,
			wantErrID:   "api.user.login_ldap.not_available.app_error",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			authData := model.NewId()
			user, appErr := th.App.CreateUser(th.Context, &model.User{
				Email:         model.NewTestEmail(),
				Username:      "un_" + model.NewId(),
				EmailVerified: true,
				AuthService:   tc.authService,
				AuthData:      &authData,
			})
			require.Nil(t, appErr)

			for _, login := range []struct{ id, loginID string }{{loginID: user.Username}, {loginID: user.Email}, {id: user.Id}} {
				before := counter.compares.Load()

				authUser, appErr := th.App.AuthenticateUserForLogin(th.Context, login.id, login.loginID, wrongPassword, "", "", false)
				require.NotNil(t, appErr)
				require.Nil(t, authUser)
				assert.Equal(t, tc.wantErrID, appErr.Id)

				assert.GreaterOrEqual(t, counter.compares.Load()-before, int64(1), "expected a password hash comparison for an account that cannot sign in with a password")
			}
		})
	}
}
