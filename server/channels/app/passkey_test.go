// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	emailmocks "github.com/mattermost/mattermost/server/v8/channels/app/email/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

func savePasskey(t *testing.T, th *TestHelper, userID, name string, createAt int64) *model.Passkey {
	t.Helper()

	saved, err := th.App.Srv().Store().Passkey().SaveIfUnderLimit(&model.Passkey{
		UserId:       userID,
		Name:         name,
		CreateAt:     createAt,
		UserHandle:   []byte("handle-" + userID),
		CredentialId: []byte("cred-" + model.NewId()),
		PublicKey:    []byte("key"),
		AAGUID:       []byte{},
	}, model.PasskeyMaxPerUser)
	require.NoError(t, err)
	return saved
}

// recentSession returns a session that just signed in with a password, which is what
// passkey registration requires.
func recentSession(userID string) *model.Session {
	return &model.Session{
		Id:       model.NewId(),
		UserId:   userID,
		CreateAt: model.GetMillis(),
		Props:    model.StringMap{model.SessionPropLoginMethod: model.SessionLoginMethodStandard},
	}
}

func TestGetPasskeysForUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("no passkeys gives an empty non-nil slice", func(t *testing.T) {
		passkeys, appErr := th.App.GetPasskeysForUser(th.BasicUser.Id)
		require.NoError(t, appErr)
		require.NotNil(t, passkeys)
		require.Empty(t, passkeys)
	})

	t.Run("returns only the user's passkeys, oldest first", func(t *testing.T) {
		now := model.GetMillis()
		newer := savePasskey(t, th, th.BasicUser2.Id, "newer", now)
		older := savePasskey(t, th, th.BasicUser2.Id, "older", now-1000)
		savePasskey(t, th, th.BasicUser.Id, "someone else's", now)

		passkeys, appErr := th.App.GetPasskeysForUser(th.BasicUser2.Id)
		require.NoError(t, appErr)
		require.Len(t, passkeys, 2)
		require.Equal(t, older.Id, passkeys[0].Id)
		require.Equal(t, newer.Id, passkeys[1].Id)
	})
}

func TestDeletePasskey(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = true })

	t.Run("deletes the user's own passkey", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser.Id, "mine", model.GetMillis())

		_, _, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, passkey.Id)
		require.NoError(t, err)

		passkeys, appErr := th.App.GetPasskeysForUser(th.BasicUser.Id)
		require.NoError(t, appErr)
		require.Empty(t, passkeys)
	})

	t.Run("another user's passkey is a 404 and survives", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser2.Id, "theirs", model.GetMillis())

		_, _, appErr := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, passkey.Id)
		require.Error(t, appErr)
		require.Equal(t, http.StatusNotFound, model.AsAppError(appErr).StatusCode)
		require.Equal(t, "app.passkey.not_found.app_error", model.AsAppError(appErr).Id)

		passkeys, appErr := th.App.GetPasskeysForUser(th.BasicUser2.Id)
		require.NoError(t, appErr)
		require.Len(t, passkeys, 1)
	})

	t.Run("unknown id is a 404", func(t *testing.T) {
		_, _, appErr := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, model.NewId())
		require.Error(t, appErr)
		require.Equal(t, http.StatusNotFound, model.AsAppError(appErr).StatusCode)
		require.Equal(t, "app.passkey.not_found.app_error", model.AsAppError(appErr).Id)
	})

	mockEmail := func(t *testing.T) *emailmocks.ServiceInterface {
		t.Helper()
		mockSvc := &emailmocks.ServiceInterface{}
		orig := th.App.Srv().EmailService
		th.App.Srv().EmailService = mockSvc
		t.Cleanup(func() { th.App.Srv().EmailService = orig })
		return mockSvc
	}

	t.Run("a delete by someone other than the owner sends the administrator's wording", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser.Id, "Their laptop", model.GetMillis())
		mockSvc := mockEmail(t)
		mockSvc.On("SendPasskeyRemovedEmail", th.BasicUser.Email, th.BasicUser.Locale, th.App.GetSiteURL(), "Their laptop", false).Return(nil).Once()

		_, _, err := th.App.DeletePasskey(th.Context, th.SystemAdminUser.Id, th.BasicUser.Id, passkey.Id)
		require.NoError(t, err)
		mockSvc.AssertExpectations(t)
	})

	t.Run("sends the passkey removed email once, naming the passkey", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser.Id, "My laptop", model.GetMillis())
		mockSvc := mockEmail(t)
		mockSvc.On("SendPasskeyRemovedEmail", th.BasicUser.Email, th.BasicUser.Locale, th.App.GetSiteURL(), "My laptop", true).Return(nil).Once()

		_, _, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, passkey.Id)
		require.NoError(t, err)
		mockSvc.AssertNumberOfCalls(t, "SendPasskeyRemovedEmail", 1)
		mockSvc.AssertExpectations(t)
	})

	t.Run("an email failure does not fail the delete", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser.Id, "flaky mail", model.GetMillis())
		mockSvc := mockEmail(t)
		mockSvc.On("SendPasskeyRemovedEmail", th.BasicUser.Email, th.BasicUser.Locale, th.App.GetSiteURL(), "flaky mail", true).Return(errors.New("smtp down")).Once()

		_, _, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, passkey.Id)
		require.NoError(t, err)
		mockSvc.AssertExpectations(t)

		passkeys, appErr := th.App.GetPasskeysForUser(th.BasicUser.Id)
		require.NoError(t, appErr)
		for _, p := range passkeys {
			require.NotEqual(t, passkey.Id, p.Id)
		}
	})

	t.Run("no email for an unknown or another user's passkey", func(t *testing.T) {
		theirs := savePasskey(t, th, th.BasicUser2.Id, "theirs", model.GetMillis())
		mockSvc := mockEmail(t)

		_, _, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, model.NewId())
		require.Error(t, err)
		_, _, err = th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, theirs.Id)
		require.Error(t, err)
		mockSvc.AssertNotCalled(t, "SendPasskeyRemovedEmail")
	})

	createSession := func(t *testing.T, userID, method, passkeyID string, isOAuth bool) *model.Session {
		t.Helper()
		props := model.StringMap{model.SessionPropLoginMethod: method}
		if passkeyID != "" {
			props[model.SessionPropPasskeyId] = passkeyID
		}
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: userID, Props: props, IsOAuth: isOAuth})
		require.Nil(t, appErr)
		// Warm the session cache so the test proves revocation clears it, not only the row.
		_, appErr = th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		return session
	}
	sessionEnded := func(t *testing.T, s *model.Session) bool {
		t.Helper()
		_, appErr := th.App.GetSession(s.Token)
		return appErr != nil
	}

	t.Run("ends only the sessions that passkey started", func(t *testing.T) {
		a := savePasskey(t, th, th.BasicUser.Id, "a", model.GetMillis())
		b := savePasskey(t, th, th.BasicUser.Id, "b", model.GetMillis())

		a1 := createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, a.Id, false)
		a2 := createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, a.Id, false)
		fromB := createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, b.Id, false)
		standard := createSession(t, th.BasicUser.Id, model.SessionLoginMethodStandard, "", false)
		noPasskeyID := createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, "", false)
		othersWithAId := createSession(t, th.BasicUser2.Id, model.SessionLoginMethodPasskey, a.Id, false)

		deleted, ended, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, a.Id)
		require.NoError(t, err)
		require.Equal(t, a.Id, deleted.Id)
		require.Equal(t, "a", deleted.Name)
		require.ElementsMatch(t, []string{a1.Id, a2.Id}, ended)

		require.True(t, sessionEnded(t, a1))
		require.True(t, sessionEnded(t, a2))
		require.False(t, sessionEnded(t, fromB))
		require.False(t, sessionEnded(t, standard))
		require.False(t, sessionEnded(t, noPasskeyID))
		require.False(t, sessionEnded(t, othersWithAId))
	})

	t.Run("the email is sent after the passkey's sessions have ended", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser.Id, "ordered", model.GetMillis())
		session := createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, pk.Id, false)
		mockSvc := mockEmail(t)
		mockSvc.On("SendPasskeyRemovedEmail", th.BasicUser.Email, th.BasicUser.Locale, th.App.GetSiteURL(), "ordered", true).
			Run(func(mock.Arguments) {
				require.True(t, sessionEnded(t, session), "email sent while the session was still alive")
			}).
			Return(nil).Once()

		_, _, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, pk.Id)
		require.NoError(t, err)
		mockSvc.AssertExpectations(t)
	})

	t.Run("a session that fails to end is a 500, the passkey stays deleted and the rest still end", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser.Id, "failing", model.GetMillis())
		// An OAuth session with no access data behind it cannot be revoked.
		createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, pk.Id, true)
		ordinary := createSession(t, th.BasicUser.Id, model.SessionLoginMethodPasskey, pk.Id, false)

		deleted, ended, appErr := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, pk.Id)
		require.Error(t, appErr)
		require.Equal(t, http.StatusInternalServerError, model.AsAppError(appErr).StatusCode)
		require.Equal(t, "app.passkey.revoke_sessions.app_error", model.AsAppError(appErr).Id)
		require.Equal(t, pk.Id, deleted.Id)
		require.Equal(t, []string{ordinary.Id}, ended)

		passkeys, getErr := th.App.GetPasskeysForUser(th.BasicUser.Id)
		require.NoError(t, getErr)
		for _, p := range passkeys {
			require.NotEqual(t, pk.Id, p.Id)
		}
		require.True(t, sessionEnded(t, ordinary))
	})

	t.Run("another user's passkey revokes nothing", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser2.Id, "theirs", model.GetMillis())
		theirs := createSession(t, th.BasicUser2.Id, model.SessionLoginMethodPasskey, pk.Id, false)

		_, _, err := th.App.DeletePasskey(th.Context, th.BasicUser.Id, th.BasicUser.Id, pk.Id)
		require.Error(t, err)
		require.False(t, sessionEnded(t, theirs))
	})
}

func TestRenamePasskey(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	nameOf := func(t *testing.T, userID, passkeyID string) string {
		t.Helper()
		passkeys, err := th.App.GetPasskeysForUser(userID)
		require.NoError(t, err)
		for _, p := range passkeys {
			if p.Id == passkeyID {
				return p.Name
			}
		}
		require.FailNow(t, "passkey not found")
		return ""
	}

	t.Run("trims the name, stores it and returns the passkey before and after, sending no email", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser.Id, "Chrome on macOS", model.GetMillis())
		// Any email call fails the test: the mock has no expectations.
		mockSvc := &emailmocks.ServiceInterface{}
		orig := th.App.Srv().EmailService
		th.App.Srv().EmailService = mockSvc
		t.Cleanup(func() { th.App.Srv().EmailService = orig })

		old, renamed, err := th.App.RenamePasskey(th.BasicUser.Id, passkey.Id, "  Work laptop  ")
		require.NoError(t, err)

		require.Equal(t, "Chrome on macOS", old.Name)
		require.Equal(t, "Work laptop", renamed.Name)
		require.Equal(t, passkey.Id, renamed.Id)
		require.Equal(t, "Work laptop", nameOf(t, th.BasicUser.Id, passkey.Id))
		mockSvc.AssertExpectations(t)
	})

	t.Run("two passkeys may share a name", func(t *testing.T) {
		a := savePasskey(t, th, th.BasicUser.Id, "a", model.GetMillis())
		b := savePasskey(t, th, th.BasicUser.Id, "b", model.GetMillis())

		_, _, err := th.App.RenamePasskey(th.BasicUser.Id, a.Id, "Phone")
		require.NoError(t, err)
		_, _, err = th.App.RenamePasskey(th.BasicUser.Id, b.Id, "Phone")
		require.NoError(t, err)

		require.Equal(t, "Phone", nameOf(t, th.BasicUser.Id, a.Id))
		require.Equal(t, "Phone", nameOf(t, th.BasicUser.Id, b.Id))
	})

	t.Run("accepts 64 characters, counted as characters not bytes", func(t *testing.T) {
		passkey := savePasskey(t, th, th.BasicUser.Id, "short", model.GetMillis())
		name := strings.Repeat("é", model.PasskeyNameMaxRunes)

		_, _, err := th.App.RenamePasskey(th.BasicUser.Id, passkey.Id, name)
		require.NoError(t, err)
		require.Equal(t, name, nameOf(t, th.BasicUser.Id, passkey.Id))
	})

	for name, value := range map[string]string{
		"empty":         "",
		"only spaces":   "   ",
		"65 characters": strings.Repeat("a", model.PasskeyNameMaxRunes+1),
	} {
		t.Run("refuses a name that is "+name+" and keeps the old one", func(t *testing.T) {
			passkey := savePasskey(t, th, th.BasicUser.Id, "kept", model.GetMillis())

			_, _, err := th.App.RenamePasskey(th.BasicUser.Id, passkey.Id, value)
			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, model.AsAppError(err).StatusCode)
			require.Equal(t, "model.passkey.is_valid.name.app_error", model.AsAppError(err).Id)
			require.Equal(t, "kept", nameOf(t, th.BasicUser.Id, passkey.Id))
		})
	}

	t.Run("another user's passkey is a 404 and keeps its name", func(t *testing.T) {
		theirs := savePasskey(t, th, th.BasicUser2.Id, "theirs", model.GetMillis())

		_, _, err := th.App.RenamePasskey(th.BasicUser.Id, theirs.Id, "mine now")
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, model.AsAppError(err).StatusCode)
		require.Equal(t, "app.passkey.not_found.app_error", model.AsAppError(err).Id)
		require.Equal(t, "theirs", nameOf(t, th.BasicUser2.Id, theirs.Id))
	})

	t.Run("unknown id is a 404", func(t *testing.T) {
		_, _, err := th.App.RenamePasskey(th.BasicUser.Id, model.NewId(), "nothing")
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, model.AsAppError(err).StatusCode)
		require.Equal(t, "app.passkey.not_found.app_error", model.AsAppError(err).Id)
	})
}

func TestConfirmPasskeySession(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = true })

	sessionFor := func(t *testing.T, pk *model.Passkey) *model.Session {
		t.Helper()
		session, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId: pk.UserId,
			Props:  model.StringMap{model.SessionPropLoginMethod: model.SessionLoginMethodPasskey, model.SessionPropPasskeyId: pk.Id},
		})
		require.Nil(t, appErr)
		return session
	}
	sessionEnded := func(t *testing.T, s *model.Session) bool {
		t.Helper()
		_, appErr := th.App.GetSession(s.Token)
		return appErr != nil
	}

	t.Run("a passkey that is still there keeps the session", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser.Id, "here", model.GetMillis())
		session := sessionFor(t, pk)

		require.NoError(t, th.App.ConfirmPasskeySession(th.Context, session, pk))
		require.False(t, sessionEnded(t, session))
	})

	t.Run("a passkey deleted since the sign-in looked it up ends the session", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser.Id, "gone", model.GetMillis())
		session := sessionFor(t, pk)
		require.NoError(t, th.App.Srv().Store().Passkey().Delete(pk.UserId, pk.Id))

		appErr := th.App.ConfirmPasskeySession(th.Context, session, pk)
		require.Error(t, appErr)
		require.Equal(t, http.StatusUnauthorized, model.AsAppError(appErr).StatusCode)
		require.Equal(t, "app.passkey.unknown_credential.app_error", model.AsAppError(appErr).Id)
		require.True(t, sessionEnded(t, session))
	})

	t.Run("deleting another passkey of the user changes nothing", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser.Id, "kept", model.GetMillis())
		other := savePasskey(t, th, th.BasicUser.Id, "other", model.GetMillis())
		session := sessionFor(t, pk)
		require.NoError(t, th.App.Srv().Store().Passkey().Delete(other.UserId, other.Id))

		require.NoError(t, th.App.ConfirmPasskeySession(th.Context, session, pk))
		require.False(t, sessionEnded(t, session))
	})

	t.Run("a failed re-read is a server error and still ends the session", func(t *testing.T) {
		pk := savePasskey(t, th, th.BasicUser.Id, "unreadable", model.GetMillis())
		session := sessionFor(t, pk)
		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&passkeyStoreWrapper{Store: original, passkeys: failingGetByCredentialIdPasskeyStore{original.Passkey()}})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		appErr := th.App.ConfirmPasskeySession(th.Context, session, pk)
		require.Error(t, appErr)
		require.Equal(t, http.StatusInternalServerError, model.AsAppError(appErr).StatusCode)
		require.Equal(t, "app.passkey.finish_login.app_error", model.AsAppError(appErr).Id)
		require.True(t, sessionEnded(t, session))
	})
}

func TestPasskeyRelyingParty(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	tests := []struct {
		name    string
		siteURL string
		rpID    string
		origins []string
		wantErr bool
	}{
		{"https host", "https://chat.example.com", "chat.example.com", []string{"https://chat.example.com"}, false},
		{"mixed case, port and path", "https://Chat.Example.com:8443/mm", "chat.example.com", []string{"https://chat.example.com:8443"}, false},
		{"localhost over http", "http://localhost:8065", "localhost", []string{"http://localhost:8065"}, false},
		{"internationalized host is ASCII", "https://bücher.example", "xn--bcher-kva.example", []string{"https://xn--bcher-kva.example"}, false},
		{"http non-localhost", "http://chat.example.com", "", nil, true},
		{"IP address", "https://10.0.0.5", "", nil, true},
		{"empty", "", "", nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.UpdateConfig(t, func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = tc.siteURL
				*cfg.TeamSettings.SiteName = "Chat"
			})

			rp, appErr := th.App.passkeyRelyingParty()
			if tc.wantErr {
				require.Error(t, appErr)
				require.Nil(t, rp)
				require.Equal(t, "app.passkey.unavailable.app_error", model.AsAppError(appErr).Id)
				require.Equal(t, http.StatusNotImplemented, model.AsAppError(appErr).StatusCode)
				return
			}
			require.NoError(t, appErr)
			require.NotNil(t, rp)

			cfg := rp.Config
			require.Equal(t, tc.rpID, cfg.RPID)
			require.Equal(t, tc.origins, cfg.RPOrigins)
			require.Equal(t, "Chat", cfg.RPDisplayName)
			require.Equal(t, protocol.PreferNoAttestation, cfg.AttestationPreference)
			require.Equal(t, protocol.VerificationRequired, cfg.AuthenticatorSelection.UserVerification)
			require.Equal(t, protocol.ResidentKeyRequirementRequired, cfg.AuthenticatorSelection.ResidentKey)
			require.NotNil(t, cfg.AuthenticatorSelection.RequireResidentKey)
			require.True(t, *cfg.AuthenticatorSelection.RequireResidentKey)
			require.True(t, cfg.Timeouts.Registration.Enforce)
			require.Equal(t, 5*time.Minute, cfg.Timeouts.Registration.Timeout)
			require.True(t, cfg.Timeouts.Login.Enforce)
			require.Equal(t, 5*time.Minute, cfg.Timeouts.Login.Timeout)
		})
	}
}

func TestBeginPasskeyRegistration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})

	// creation mirrors the parts of the library's creation options the tests inspect.
	type creation struct {
		PublicKey struct {
			RP struct {
				ID string `json:"id"`
			} `json:"rp"`
			User struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				DisplayName string `json:"displayName"`
			} `json:"user"`
			AuthenticatorSelection struct {
				ResidentKey      string `json:"residentKey"`
				UserVerification string `json:"userVerification"`
			} `json:"authenticatorSelection"`
			ExcludeCredentials []struct {
				ID string `json:"id"`
			} `json:"excludeCredentials"`
		} `json:"publicKey"`
	}
	begin := func(t *testing.T, session *model.Session) (*model.PasskeyRegistrationOptions, creation) {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyRegistration(th.Context, session)
		require.NoError(t, appErr)
		require.NotNil(t, opts)
		var c creation
		require.NoError(t, json.Unmarshal(opts.Options, &c))
		return opts, c
	}
	requireFails := func(t *testing.T, session *model.Session, status int, id string) {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyRegistration(th.Context, session)
		require.Nil(t, opts)
		require.Error(t, appErr)
		require.Equal(t, status, model.AsAppError(appErr).StatusCode)
		require.Equal(t, id, model.AsAppError(appErr).Id)
	}

	t.Run("fresh standard session gets options and a stored ceremony", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)

		opts, c := begin(t, session)

		require.Equal(t, "localhost", c.PublicKey.RP.ID)
		require.Equal(t, "required", c.PublicKey.AuthenticatorSelection.UserVerification)
		require.Equal(t, "required", c.PublicKey.AuthenticatorSelection.ResidentKey)
		require.Equal(t, user.Username, c.PublicKey.User.Name)
		handle, err := base64.RawURLEncoding.DecodeString(c.PublicKey.User.ID)
		require.NoError(t, err)
		require.Len(t, handle, model.PasskeyUserHandleSize)
		require.Empty(t, c.PublicKey.ExcludeCredentials)

		token, err := th.App.Srv().Store().Token().GetByToken(opts.CeremonyId)
		require.NoError(t, err)
		require.Equal(t, model.TokenTypePasskeyRegistration, token.Type)
		var ceremony passkeyCeremony
		require.NoError(t, json.Unmarshal([]byte(token.Extra), &ceremony))
		require.Equal(t, user.Id, ceremony.UserID)
		require.Equal(t, session.Id, ceremony.SessionID)
		require.NotNil(t, ceremony.SessionData)
	})

	t.Run("existing passkey is excluded and its handle reused", func(t *testing.T) {
		user := th.CreateUser(t)
		existing := savePasskey(t, th, user.Id, "existing", model.GetMillis())

		_, c := begin(t, recentSession(user.Id))

		require.Len(t, c.PublicKey.ExcludeCredentials, 1)
		require.Equal(t, base64.RawURLEncoding.EncodeToString(existing.CredentialId), c.PublicKey.ExcludeCredentials[0].ID)
		require.Equal(t, base64.RawURLEncoding.EncodeToString(existing.UserHandle), c.PublicKey.User.ID)
	})

	t.Run("display name is the full name, else the username", func(t *testing.T) {
		user := th.CreateUser(t)
		_, c := begin(t, recentSession(user.Id))
		require.Equal(t, user.Username, c.PublicKey.User.DisplayName)

		named := th.CreateUser(t)
		named.FirstName, named.LastName = "Ada", "Lovelace"
		_, appErr := th.App.UpdateUser(th.Context, named, false)
		require.Nil(t, appErr)
		_, c = begin(t, recentSession(named.Id))
		require.Equal(t, "Ada Lovelace", c.PublicKey.User.DisplayName)
	})

	t.Run("session older than the window is refused", func(t *testing.T) {
		session := recentSession(th.CreateUser(t).Id)
		session.CreateAt = model.GetMillis() - 11*60*1000
		requireFails(t, session, http.StatusForbidden, "app.passkey.recent_login_required.app_error")
	})

	t.Run("session without a login method is refused", func(t *testing.T) {
		session := recentSession(th.CreateUser(t).Id)
		session.Props = nil
		requireFails(t, session, http.StatusForbidden, "app.passkey.recent_login_required.app_error")
	})

	t.Run("passkey login method is refused", func(t *testing.T) {
		session := recentSession(th.CreateUser(t).Id)
		session.Props[model.SessionPropLoginMethod] = "passkey"
		requireFails(t, session, http.StatusForbidden, "app.passkey.recent_login_required.app_error")
	})

	t.Run("bot is refused", func(t *testing.T) {
		bot := th.CreateBot(t)
		requireFails(t, recentSession(bot.UserId), http.StatusForbidden, "app.passkey.user_not_allowed.app_error")
	})

	t.Run("remote user is refused", func(t *testing.T) {
		user := th.CreateUser(t)
		_, err := th.SQLStore.GetMaster().Exec(`UPDATE Users SET RemoteId = ? WHERE Id = ?`, model.NewId(), user.Id)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(user.Id)
		requireFails(t, recentSession(user.Id), http.StatusForbidden, "app.passkey.user_not_allowed.app_error")
	})

	t.Run("user at the passkey limit is refused", func(t *testing.T) {
		user := th.CreateUser(t)
		for i := range model.PasskeyMaxPerUser {
			savePasskey(t, th, user.Id, fmt.Sprintf("key %d", i), model.GetMillis())
		}
		requireFails(t, recentSession(user.Id), http.StatusBadRequest, "app.passkey.limit_reached.app_error")
	})

	t.Run("internationalized Site URL gives an ASCII relying party ID", func(t *testing.T) {
		th.UpdateConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "https://bücher.example"
		})
		_, c := begin(t, recentSession(th.CreateUser(t).Id))
		require.Equal(t, "xn--bcher-kva.example", c.PublicKey.RP.ID)
	})

	t.Run("unusable Site URL passes the relying party error through", func(t *testing.T) {
		th.UpdateConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = ""
		})
		requireFails(t, recentSession(th.CreateUser(t).Id), http.StatusNotImplemented, "app.passkey.unavailable.app_error")
	})
}

func TestBeginPasskeyLogin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})

	// assertion mirrors the parts of the library's assertion options the tests inspect.
	type assertion struct {
		PublicKey struct {
			Challenge        string `json:"challenge"`
			RPID             string `json:"rpId"`
			UserVerification string `json:"userVerification"`
			AllowCredentials []struct {
				ID string `json:"id"`
			} `json:"allowCredentials"`
		} `json:"publicKey"`
	}
	begin := func(t *testing.T) (*model.PasskeyLoginOptions, assertion) {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyLogin(th.Context)
		require.NoError(t, appErr)
		require.NotNil(t, opts)
		var a assertion
		require.NoError(t, json.Unmarshal(opts.Options, &a))
		return opts, a
	}

	t.Run("options are usernameless and a ceremony is stored", func(t *testing.T) {
		opts, a := begin(t)

		require.Equal(t, "localhost", a.PublicKey.RPID)
		require.Equal(t, "required", a.PublicKey.UserVerification)
		require.NotEmpty(t, a.PublicKey.Challenge)
		require.Empty(t, a.PublicKey.AllowCredentials)

		token, err := th.App.Srv().Store().Token().GetByToken(opts.CeremonyId)
		require.NoError(t, err)
		require.Equal(t, model.TokenTypePasskeyLogin, token.Type)
		var ceremony passkeyCeremony
		require.NoError(t, json.Unmarshal([]byte(token.Extra), &ceremony))
		require.NotNil(t, ceremony.SessionData)
		require.Equal(t, a.PublicKey.Challenge, ceremony.SessionData.Challenge)
		require.Empty(t, ceremony.SessionData.UserID)
		require.Empty(t, ceremony.UserID)
		require.Empty(t, ceremony.SessionID)
	})

	t.Run("each call gets its own ceremony and challenge", func(t *testing.T) {
		first, a1 := begin(t)
		second, a2 := begin(t)
		require.NotEqual(t, first.CeremonyId, second.CeremonyId)
		require.NotEqual(t, a1.PublicKey.Challenge, a2.PublicKey.Challenge)
	})

	t.Run("token expires after the ceremony window", func(t *testing.T) {
		now := model.GetMillis()
		stale := &model.Token{Type: model.TokenTypePasskeyLogin, CreateAt: now - 6*60*1000}
		fresh := &model.Token{Type: model.TokenTypePasskeyLogin, CreateAt: now - 4*60*1000}
		require.True(t, stale.IsExpired())
		require.False(t, fresh.IsExpired())
	})

	t.Run("unusable Site URL passes the relying party error through", func(t *testing.T) {
		th.UpdateConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://chat.example.com"
		})
		opts, appErr := th.App.BeginPasskeyLogin(th.Context)
		require.Nil(t, opts)
		require.Error(t, appErr)
		require.Equal(t, http.StatusNotImplemented, model.AsAppError(appErr).StatusCode)
		require.Equal(t, "app.passkey.unavailable.app_error", model.AsAppError(appErr).Id)
	})
}

func TestFinishPasskeyRegistration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})
	const origin = "http://localhost:8065"
	const chromeOnMac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	begin := func(t *testing.T, session *model.Session) *model.PasskeyRegistrationOptions {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyRegistration(th.Context, session)
		require.NoError(t, appErr)
		return opts
	}
	newAuthenticator := func(t *testing.T) *testlib.SoftAuthenticator {
		t.Helper()
		auth, err := testlib.NewSoftAuthenticator()
		require.NoError(t, err)
		return auth
	}
	respond := func(t *testing.T, auth *testlib.SoftAuthenticator, opts *model.PasskeyRegistrationOptions, origin string, authOpts ...testlib.SoftAuthenticatorOption) []byte {
		t.Helper()
		resp, err := auth.CreateResponse(opts.Options, origin, authOpts...)
		require.NoError(t, err)
		return resp
	}
	requireFails := func(t *testing.T, pk *model.Passkey, err error, status int, id string) {
		t.Helper()
		require.Nil(t, pk)
		require.Error(t, err)
		appErr := model.AsAppError(err)
		require.Equal(t, status, appErr.StatusCode)
		require.Equal(t, id, appErr.Id)
	}
	stored := func(t *testing.T, userID string) []*model.Passkey {
		t.Helper()
		passkeys, appErr := th.App.GetPasskeysForUser(userID)
		require.NoError(t, appErr)
		return passkeys
	}

	t.Run("begin then finish stores the passkey with the begin handle", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		auth := newAuthenticator(t)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, " My laptop ", chromeOnMac, respond(t, auth, opts, origin))
		require.NoError(t, appErr)
		require.NotNil(t, pk)
		require.Equal(t, "My laptop", pk.Name)

		passkeys := stored(t, user.Id)
		require.Len(t, passkeys, 1)
		require.Equal(t, pk.Id, passkeys[0].Id)
		require.Equal(t, user.Id, passkeys[0].UserId)
		require.Equal(t, auth.CredentialID, passkeys[0].CredentialId)
		require.Equal(t, auth.AAGUID, passkeys[0].AAGUID)
		require.NotEmpty(t, passkeys[0].PublicKey)
		require.Equal(t, "internal", passkeys[0].Transports)
		require.Zero(t, passkeys[0].LastUsedAt)

		var c struct {
			PublicKey struct {
				User struct {
					ID string `json:"id"`
				} `json:"user"`
			} `json:"publicKey"`
		}
		require.NoError(t, json.Unmarshal(opts.Options, &c))
		handle, err := base64.RawURLEncoding.DecodeString(c.PublicKey.User.ID)
		require.NoError(t, err)
		require.Equal(t, handle, passkeys[0].UserHandle)
	})

	t.Run("empty name defaults to the browser and OS of the request", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "  ", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		require.NoError(t, appErr)
		require.Equal(t, "Chrome on Mac OS", pk.Name)
	})

	t.Run("empty name with an unknown browser is Passkey", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "", "", respond(t, newAuthenticator(t), opts, origin))
		require.NoError(t, appErr)
		require.Equal(t, "Passkey", pk.Name)
	})

	t.Run("too long name is refused without using up the ceremony", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		resp := respond(t, newAuthenticator(t), opts, origin)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, strings.Repeat("é", model.PasskeyNameMaxRunes+1), chromeOnMac, resp)
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.name_too_long.app_error")

		pk, appErr = th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, strings.Repeat("é", model.PasskeyNameMaxRunes), chromeOnMac, resp)
		require.NoError(t, appErr)
		require.NotNil(t, pk)
	})

	t.Run("a ceremony can only be finished once", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		resp := respond(t, newAuthenticator(t), opts, origin)

		_, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, resp)
		require.NoError(t, appErr)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, resp)
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
		require.Len(t, stored(t, user.Id), 1)
	})

	t.Run("unknown ceremony is refused", func(t *testing.T) {
		session := recentSession(th.CreateUser(t).Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, model.NewId(), "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
	})

	t.Run("a ceremony begun in another session of the same user is refused", func(t *testing.T) {
		user := th.CreateUser(t)
		began := recentSession(user.Id)
		opts := begin(t, began)
		other := recentSession(user.Id)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, other, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
		require.Empty(t, stored(t, user.Id))
	})

	t.Run("a ceremony begun by another user is refused", func(t *testing.T) {
		began := recentSession(th.CreateUser(t).Id)
		opts := begin(t, began)
		attacker := recentSession(th.CreateUser(t).Id)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, attacker, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
	})

	t.Run("expired ceremony is refused", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		_, err := th.SQLStore.GetMaster().Exec(`UPDATE Tokens SET CreateAt = ? WHERE Token = ?`, model.GetMillis()-6*60*1000, opts.CeremonyId)
		require.NoError(t, err)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
		require.Empty(t, stored(t, user.Id))
	})

	t.Run("the session that began the ceremony must still be a recent sign-in", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		aged := *session
		aged.CreateAt = model.GetMillis() - 11*60*1000

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, &aged, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		requireFails(t, pk, appErr, http.StatusForbidden, "app.passkey.recent_login_required.app_error")
		require.Empty(t, stored(t, user.Id))
	})

	t.Run("garbage credential is refused", func(t *testing.T) {
		session := recentSession(th.CreateUser(t).Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, []byte(`{"id":`))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.invalid_credential.app_error")
	})

	t.Run("authenticator that did not verify the user is refused", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin, testlib.WithoutUserVerification()))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.invalid_credential.app_error")
		require.Empty(t, stored(t, user.Id))
	})

	t.Run("wrong origin is refused", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, "http://evil.example"))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.invalid_credential.app_error")
		require.Empty(t, stored(t, user.Id))
	})

	mockEmail := func(t *testing.T) *emailmocks.ServiceInterface {
		t.Helper()
		mockSvc := &emailmocks.ServiceInterface{}
		orig := th.App.Srv().EmailService
		th.App.Srv().EmailService = mockSvc
		t.Cleanup(func() { th.App.Srv().EmailService = orig })
		return mockSvc
	}

	t.Run("sends the passkey added email once after a successful registration", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		mockSvc := mockEmail(t)
		mockSvc.On("SendPasskeyAddedEmail", user.Email, user.Locale, th.App.GetSiteURL(), "My laptop").
			Run(func(mock.Arguments) { require.Len(t, stored(t, user.Id), 1) }).
			Return(nil).Once()

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "My laptop", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		require.NoError(t, appErr)
		require.NotNil(t, pk)
		mockSvc.AssertNumberOfCalls(t, "SendPasskeyAddedEmail", 1)
		mockSvc.AssertExpectations(t)
	})

	t.Run("an email failure does not fail the registration", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		opts := begin(t, session)
		mockSvc := mockEmail(t)
		mockSvc.On("SendPasskeyAddedEmail", user.Email, user.Locale, th.App.GetSiteURL(), "a").Return(errors.New("smtp down")).Once()

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		require.NoError(t, appErr)
		require.NotNil(t, pk)
		require.Len(t, stored(t, user.Id), 1)
		mockSvc.AssertExpectations(t)
	})

	t.Run("no email is sent for a refused registration", func(t *testing.T) {
		session := recentSession(th.CreateUser(t).Id)
		opts := begin(t, session)
		mockSvc := mockEmail(t)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, model.NewId(), "a", chromeOnMac, respond(t, newAuthenticator(t), opts, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
		mockSvc.AssertNotCalled(t, "SendPasskeyAddedEmail")
	})

	t.Run("the same authenticator cannot be registered twice", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		auth := newAuthenticator(t)

		opts := begin(t, session)
		_, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, respond(t, auth, opts, origin))
		require.NoError(t, appErr)

		// The soft authenticator ignores excludeCredentials, as a misbehaving client might.
		opts = begin(t, session)
		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "b", chromeOnMac, respond(t, auth, opts, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.already_registered.app_error")
		require.Len(t, stored(t, user.Id), 1)
	})

	t.Run("the limit holds against two ceremonies begun below it", func(t *testing.T) {
		user := th.CreateUser(t)
		for i := range model.PasskeyMaxPerUser - 1 {
			savePasskey(t, th, user.Id, fmt.Sprintf("key %d", i), model.GetMillis())
		}
		session := recentSession(user.Id)
		first, second := begin(t, session), begin(t, session)

		_, appErr := th.App.FinishPasskeyRegistration(th.Context, session, first.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), first, origin))
		require.NoError(t, appErr)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, second.CeremonyId, "b", chromeOnMac, respond(t, newAuthenticator(t), second, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.limit_reached.app_error")
		require.Len(t, stored(t, user.Id), model.PasskeyMaxPerUser)
	})

	t.Run("a first registration begun twice keeps only the handle that finished first", func(t *testing.T) {
		user := th.CreateUser(t)
		session := recentSession(user.Id)
		first, second := begin(t, session), begin(t, session)

		_, appErr := th.App.FinishPasskeyRegistration(th.Context, session, first.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), first, origin))
		require.NoError(t, appErr)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, second.CeremonyId, "b", chromeOnMac, respond(t, newAuthenticator(t), second, origin))
		requireFails(t, pk, appErr, http.StatusBadRequest, "app.passkey.ceremony_stale.app_error")
		require.Len(t, stored(t, user.Id), 1)
	})

	t.Run("internationalized Site URL registers against the punycode origin", func(t *testing.T) {
		th.UpdateConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "https://bücher.example"
		})
		session := recentSession(th.CreateUser(t).Id)
		opts := begin(t, session)

		pk, appErr := th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", chromeOnMac, respond(t, newAuthenticator(t), opts, "https://xn--bcher-kva.example"))
		require.NoError(t, appErr)
		require.NotNil(t, pk)
	})
}

func TestPasskeyVerification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})
	const origin = "http://localhost:8065"
	const ceremonyInvalid = "app.passkey.ceremony_invalid.app_error"
	const invalidCredential = "app.passkey.invalid_credential.app_error"
	const counterRegressed = "app.passkey.counter_regressed.app_error"

	// assertion mirrors the parts of the library's assertion options the tests inspect.
	type assertion struct {
		PublicKey struct {
			UserVerification string `json:"userVerification"`
			AllowCredentials []struct {
				ID string `json:"id"`
			} `json:"allowCredentials"`
		} `json:"publicKey"`
	}

	newAuthenticator := func(t *testing.T) *testlib.SoftAuthenticator {
		t.Helper()
		auth, err := testlib.NewSoftAuthenticator()
		require.NoError(t, err)
		return auth
	}
	addPasskey := func(t *testing.T, user *model.User, auth *testlib.SoftAuthenticator) {
		t.Helper()
		session := recentSession(user.Id)
		opts, appErr := th.App.BeginPasskeyRegistration(th.Context, session)
		require.NoError(t, appErr)
		resp, err := auth.CreateResponse(opts.Options, origin)
		require.NoError(t, err)
		_, appErr = th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", "", resp)
		require.NoError(t, appErr)
	}
	registered := func(t *testing.T) (*model.User, *testlib.SoftAuthenticator, *model.Session) {
		t.Helper()
		user, auth := th.CreateUser(t), newAuthenticator(t)
		addPasskey(t, user, auth)
		return user, auth, recentSession(user.Id)
	}
	begin := func(t *testing.T, session *model.Session) *model.PasskeyLoginOptions {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyVerification(th.Context, session)
		require.NoError(t, appErr)
		require.NotNil(t, opts)
		return opts
	}
	assert := func(t *testing.T, auth *testlib.SoftAuthenticator, opts *model.PasskeyLoginOptions, authOpts ...testlib.SoftAuthenticatorOption) []byte {
		t.Helper()
		resp, err := auth.GetAssertion(opts.Options, origin, authOpts...)
		require.NoError(t, err)
		return resp
	}
	finish := func(session *model.Session, ceremonyID string, resp []byte) error {
		_, err := th.App.FinishPasskeyVerification(th.Context, session, ceremonyID, resp)
		return err
	}
	verify := func(t *testing.T, session *model.Session, auth *testlib.SoftAuthenticator, authOpts ...testlib.SoftAuthenticatorOption) error {
		t.Helper()
		opts := begin(t, session)
		return finish(session, opts.CeremonyId, assert(t, auth, opts, authOpts...))
	}
	requireFails := func(t *testing.T, err error, status int, id string) {
		t.Helper()
		require.Error(t, err)
		appErr := model.AsAppError(err)
		require.Equal(t, status, appErr.StatusCode)
		require.Equal(t, id, appErr.Id)
	}
	requireBeginFails := func(t *testing.T, session *model.Session, status int, id string) {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyVerification(th.Context, session)
		require.Nil(t, opts)
		requireFails(t, appErr, status, id)
	}
	stored := func(t *testing.T, userID string) []*model.Passkey {
		t.Helper()
		passkeys, appErr := th.App.GetPasskeysForUser(userID)
		require.NoError(t, appErr)
		return passkeys
	}
	sessionCount := func(t *testing.T, userID string) int {
		t.Helper()
		sessions, appErr := th.App.GetSessions(th.Context, userID)
		require.Nil(t, appErr)
		return len(sessions)
	}
	saveCeremony := func(t *testing.T, extra string, createAt int64) string {
		t.Helper()
		token := model.NewToken(model.TokenTypePasskeyVerification, extra)
		token.CreateAt = createAt
		require.NoError(t, th.App.Srv().Store().Token().Save(token))
		return token.Token
	}
	withPasskeyStore := func(t *testing.T, passkeys store.PasskeyStore) {
		t.Helper()
		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&passkeyStoreWrapper{Store: original, passkeys: passkeys})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })
	}
	withTokenStore := func(t *testing.T, tokens store.TokenStore) {
		t.Helper()
		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&passkeyStoreWrapper{Store: original, passkeys: original.Passkey(), tokens: tokens})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })
	}

	t.Run("verifies the passkey, records its use and creates no session", func(t *testing.T) {
		user, auth, session := registered(t)
		require.NoError(t, th.App.Srv().Store().User().UpdateFailedPasswordAttempts(user.Id, 2))
		th.App.InvalidateCacheForUser(user.Id)
		sessions := sessionCount(t, user.Id)

		opts := begin(t, session)
		var a assertion
		require.NoError(t, json.Unmarshal(opts.Options, &a))
		require.Equal(t, "required", a.PublicKey.UserVerification)
		require.Len(t, a.PublicKey.AllowCredentials, 1)
		require.Equal(t, base64.RawURLEncoding.EncodeToString(auth.CredentialID), a.PublicKey.AllowCredentials[0].ID)

		token, err := th.App.Srv().Store().Token().GetByToken(opts.CeremonyId)
		require.NoError(t, err)
		require.Equal(t, model.TokenTypePasskeyVerification, token.Type)
		var ceremony passkeyCeremony
		require.NoError(t, json.Unmarshal([]byte(token.Extra), &ceremony))
		require.Equal(t, user.Id, ceremony.UserID)
		require.Equal(t, session.Id, ceremony.SessionID)
		require.Empty(t, ceremony.SessionData.AllowedCredentialIDs)

		require.Zero(t, stored(t, user.Id)[0].LastUsedAt)
		require.NoError(t, finish(session, opts.CeremonyId, assert(t, auth, opts)))
		require.Positive(t, stored(t, user.Id)[0].LastUsedAt)
		require.Equal(t, sessions, sessionCount(t, user.Id))

		refreshed, err := th.App.Srv().Store().User().Get(th.Context, user.Id)
		require.NoError(t, err)
		require.Equal(t, 2, refreshed.FailedAttempts)
	})

	t.Run("verification tokens expire after the ceremony window", func(t *testing.T) {
		now := model.GetMillis()
		require.True(t, (&model.Token{Type: model.TokenTypePasskeyVerification, CreateAt: now - 6*60*1000}).IsExpired())
		require.False(t, (&model.Token{Type: model.TokenTypePasskeyVerification, CreateAt: now - 4*60*1000}).IsExpired())
	})

	t.Run("a user without passkeys is refused", func(t *testing.T) {
		requireBeginFails(t, recentSession(th.CreateUser(t).Id), http.StatusBadRequest, "app.passkey.none_registered.app_error")
	})

	t.Run("ten passkeys with the longest credential ids still begin", func(t *testing.T) {
		user := th.CreateUser(t)
		for i := range model.PasskeyMaxPerUser {
			id := make([]byte, model.PasskeyCredentialIdMaxSize)
			copy(id, fmt.Sprintf("%04d", i))
			_, err := th.App.Srv().Store().Passkey().SaveIfUnderLimit(&model.Passkey{
				UserId:       user.Id,
				Name:         fmt.Sprintf("key %d", i),
				UserHandle:   []byte("handle-" + user.Id),
				CredentialId: id,
				PublicKey:    []byte("key"),
				AAGUID:       []byte{},
			}, model.PasskeyMaxPerUser)
			require.NoError(t, err)
		}
		opts := begin(t, recentSession(user.Id))
		var a assertion
		require.NoError(t, json.Unmarshal(opts.Options, &a))
		require.Len(t, a.PublicKey.AllowCredentials, model.PasskeyMaxPerUser)
	})

	t.Run("another user's passkey is refused", func(t *testing.T) {
		user, auth, session := registered(t)
		other, otherAuth, _ := registered(t)

		requireFails(t, verify(t, session, otherAuth), http.StatusUnauthorized, invalidCredential)
		require.Zero(t, stored(t, user.Id)[0].LastUsedAt)
		require.Zero(t, stored(t, other.Id)[0].LastUsedAt)

		require.NoError(t, verify(t, session, auth))
	})

	t.Run("a passkey deleted after begin is refused", func(t *testing.T) {
		user, auth, session := registered(t)
		addPasskey(t, user, newAuthenticator(t))
		opts := begin(t, session)
		for _, p := range stored(t, user.Id) {
			if string(p.CredentialId) == string(auth.CredentialID) {
				_, _, err := th.App.DeletePasskey(th.Context, user.Id, user.Id, p.Id)
				require.NoError(t, err)
			}
		}

		requireFails(t, finish(session, opts.CeremonyId, assert(t, auth, opts)), http.StatusUnauthorized, invalidCredential)
	})

	t.Run("an assertion without user verification is refused", func(t *testing.T) {
		_, auth, session := registered(t)

		requireFails(t, verify(t, session, auth, testlib.WithoutUserVerification()), http.StatusUnauthorized, invalidCredential)
		require.NoError(t, verify(t, session, auth))
	})

	t.Run("a garbage credential is refused", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)

		requireFails(t, finish(session, opts.CeremonyId, []byte(`{"id":`)), http.StatusBadRequest, invalidCredential)
		require.NoError(t, verify(t, session, auth))
	})

	t.Run("the counter must increase", func(t *testing.T) {
		user, auth, session := registered(t)

		auth.SignCount = 5
		require.NoError(t, verify(t, session, auth))
		require.EqualValues(t, 5, stored(t, user.Id)[0].SignCount)

		requireFails(t, verify(t, session, auth), http.StatusUnauthorized, counterRegressed)
		require.EqualValues(t, 5, stored(t, user.Id)[0].SignCount)

		auth.SignCount = 6
		require.NoError(t, verify(t, session, auth))
		require.EqualValues(t, 6, stored(t, user.Id)[0].SignCount)
	})

	t.Run("a counter that stays at zero is accepted", func(t *testing.T) {
		_, auth, session := registered(t)

		require.NoError(t, verify(t, session, auth))
		require.NoError(t, verify(t, session, auth))
	})

	t.Run("a failure to record the use is a server error", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		original := th.App.Srv().Store()
		withPasskeyStore(t, &racingPasskeyStore{
			PasskeyStore: original.Passkey(),
			updateUsage: func(func() error, string, int64, int64, int64) error {
				return errors.New("db down")
			},
		})

		requireFails(t, finish(session, opts.CeremonyId, resp), http.StatusInternalServerError, "app.passkey.update_usage.app_error")
	})

	t.Run("a verification that loses the race to record its use is refused", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		original := th.App.Srv().Store()
		withPasskeyStore(t, &racingPasskeyStore{
			PasskeyStore: original.Passkey(),
			updateUsage: func(next func() error, id string, prev, _, at int64) error {
				require.NoError(t, original.Passkey().UpdateUsage(id, prev, prev+1, at))
				return next()
			},
		})

		requireFails(t, finish(session, opts.CeremonyId, resp), http.StatusUnauthorized, counterRegressed)
	})

	t.Run("a ceremony can only be finished once", func(t *testing.T) {
		user, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		require.NoError(t, finish(session, opts.CeremonyId, resp))
		lastUsed := stored(t, user.Id)[0].LastUsedAt

		requireFails(t, finish(session, opts.CeremonyId, resp), http.StatusBadRequest, ceremonyInvalid)
		require.Equal(t, lastUsed, stored(t, user.Id)[0].LastUsedAt)
	})

	t.Run("a ceremony begun in another session of the same user is refused", func(t *testing.T) {
		user, auth, session := registered(t)
		opts := begin(t, session)

		requireFails(t, finish(recentSession(user.Id), opts.CeremonyId, assert(t, auth, opts)), http.StatusBadRequest, ceremonyInvalid)
		require.Zero(t, stored(t, user.Id)[0].LastUsedAt)
	})

	t.Run("a ceremony begun by another user is refused", func(t *testing.T) {
		user, auth, session := registered(t)
		_, _, otherSession := registered(t)
		opts := begin(t, session)

		requireFails(t, finish(otherSession, opts.CeremonyId, assert(t, auth, opts)), http.StatusBadRequest, ceremonyInvalid)
		require.Zero(t, stored(t, user.Id)[0].LastUsedAt)
	})

	t.Run("a session older than the recent sign-in window still verifies", func(t *testing.T) {
		_, auth, session := registered(t)
		session.CreateAt = model.GetMillis() - model.PasskeyRecentLoginWindow - 1000

		require.NoError(t, verify(t, session, auth))
	})

	t.Run("a failure to read the passkeys is a server error at begin and at finish", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		withPasskeyStore(t, &failingGetForUserPasskeyStore{PasskeyStore: th.App.Srv().Store().Passkey()})

		requireBeginFails(t, session, http.StatusInternalServerError, "app.passkey.get.app_error")
		requireFails(t, finish(session, opts.CeremonyId, resp), http.StatusInternalServerError, "app.passkey.get.app_error")
	})

	t.Run("a failure to save the ceremony is a server error", func(t *testing.T) {
		_, _, session := registered(t)
		withTokenStore(t, failingSaveTokenStore{th.App.Srv().Store().Token()})

		requireBeginFails(t, session, http.StatusInternalServerError, "app.passkey.begin_verification.app_error")
	})

	t.Run("a failure to consume the ceremony is a server error", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		withTokenStore(t, failingConsumeTokenStore{th.App.Srv().Store().Token()})

		requireFails(t, finish(session, opts.CeremonyId, resp), http.StatusInternalServerError, "app.passkey.finish_verification.app_error")
	})

	t.Run("a session whose user no longer exists is refused", func(t *testing.T) {
		user, _, session := registered(t)
		_, err := th.SQLStore.GetMaster().Exec(`DELETE FROM Users WHERE Id = ?`, user.Id)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(user.Id)

		opts, appErr := th.App.BeginPasskeyVerification(th.Context, session)
		require.Nil(t, opts)
		require.Error(t, appErr)
		require.Equal(t, http.StatusNotFound, model.AsAppError(appErr).StatusCode)
	})

	t.Run("an unusable Site URL is a 501 at begin and at finish", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		th.UpdateConfig(t, func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "http://chat.example.com" })
		t.Cleanup(func() {
			th.UpdateConfig(t, func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = origin })
		})

		requireBeginFails(t, session, http.StatusNotImplemented, "app.passkey.unavailable.app_error")
		requireFails(t, finish(session, opts.CeremonyId, resp), http.StatusNotImplemented, "app.passkey.unavailable.app_error")
	})

	t.Run("an unknown ceremony is refused", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)

		requireFails(t, finish(session, model.NewId(), assert(t, auth, opts)), http.StatusBadRequest, ceremonyInvalid)
	})

	t.Run("an unusable stored ceremony is refused", func(t *testing.T) {
		_, auth, session := registered(t)
		opts := begin(t, session)
		resp := assert(t, auth, opts)
		now := model.GetMillis()
		ceremony := func(c passkeyCeremony) string {
			extra, err := json.Marshal(c)
			require.NoError(t, err)
			return string(extra)
		}
		bound := passkeyCeremony{UserID: session.UserId, SessionID: session.Id, SessionData: &webauthn.SessionData{}}
		noData := bound
		noData.SessionData = nil
		otherUser := bound
		otherUser.UserID = th.BasicUser.Id
		otherSession := bound
		otherSession.SessionID = model.NewId()

		for name, id := range map[string]string{
			"not json":      saveCeremony(t, "not json", now),
			"expired":       saveCeremony(t, ceremony(bound), now-6*60*1000),
			"no state":      saveCeremony(t, ceremony(noData), now),
			"another user":  saveCeremony(t, ceremony(otherUser), now),
			"other session": saveCeremony(t, ceremony(otherSession), now),
		} {
			t.Run(name, func(t *testing.T) {
				requireFails(t, finish(session, id, resp), http.StatusBadRequest, ceremonyInvalid)
			})
		}
	})

	t.Run("a sign-in ceremony is refused by verification and a verification ceremony by sign-in", func(t *testing.T) {
		user, auth, session := registered(t)

		login, appErr := th.App.BeginPasskeyLogin(th.Context)
		require.NoError(t, appErr)
		requireFails(t, finish(session, login.CeremonyId, assert(t, auth, login)), http.StatusBadRequest, ceremonyInvalid)

		opts := begin(t, session)
		got, _, appErr := th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, assert(t, auth, opts))
		require.Nil(t, got)
		requireFails(t, appErr, http.StatusBadRequest, ceremonyInvalid)
		require.Zero(t, stored(t, user.Id)[0].LastUsedAt)
	})
}

func TestFinishPasskeyLogin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.UpdateConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})
	const origin = "http://localhost:8065"

	register := func(t *testing.T, user *model.User, auth *testlib.SoftAuthenticator, authOpts ...testlib.SoftAuthenticatorOption) {
		t.Helper()
		session := recentSession(user.Id)
		opts, appErr := th.App.BeginPasskeyRegistration(th.Context, session)
		require.NoError(t, appErr)
		resp, err := auth.CreateResponse(opts.Options, origin, authOpts...)
		require.NoError(t, err)
		_, appErr = th.App.FinishPasskeyRegistration(th.Context, session, opts.CeremonyId, "a", "", resp)
		require.NoError(t, appErr)
	}
	newAuthenticator := func(t *testing.T) *testlib.SoftAuthenticator {
		t.Helper()
		auth, err := testlib.NewSoftAuthenticator()
		require.NoError(t, err)
		return auth
	}
	registered := func(t *testing.T, authOpts ...testlib.SoftAuthenticatorOption) (*model.User, *testlib.SoftAuthenticator) {
		t.Helper()
		user, auth := th.CreateUser(t), newAuthenticator(t)
		register(t, user, auth, authOpts...)
		return user, auth
	}
	begin := func(t *testing.T) *model.PasskeyLoginOptions {
		t.Helper()
		opts, appErr := th.App.BeginPasskeyLogin(th.Context)
		require.NoError(t, appErr)
		return opts
	}
	finish := func(t *testing.T, auth *testlib.SoftAuthenticator, origin string, authOpts ...testlib.SoftAuthenticatorOption) (*model.User, error) {
		t.Helper()
		opts := begin(t)
		resp, err := auth.GetAssertion(opts.Options, origin, authOpts...)
		require.NoError(t, err)
		user, _, appErr := th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		return user, appErr
	}
	requireFails := func(t *testing.T, user *model.User, err error, status int, id string) {
		t.Helper()
		require.Nil(t, user)
		require.Error(t, err)
		appErr := model.AsAppError(err)
		require.Equal(t, status, appErr.StatusCode)
		require.Equal(t, id, appErr.Id)
	}
	// A refusal after the assertion is verified still names the passkey's user.
	requireRefused := func(t *testing.T, want *model.User, got *model.User, err error, status int, id string) {
		t.Helper()
		require.NotNil(t, got)
		require.Equal(t, want.Id, got.Id)
		require.Error(t, err)
		appErr := model.AsAppError(err)
		require.Equal(t, status, appErr.StatusCode)
		require.Equal(t, id, appErr.Id)
	}
	requireSucceeds := func(t *testing.T, want *model.User, got *model.User, err error) {
		t.Helper()
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Equal(t, want.Id, got.Id)
	}
	storedPasskey := func(t *testing.T, userID string) *model.Passkey {
		t.Helper()
		passkeys, appErr := th.App.GetPasskeysForUser(userID)
		require.NoError(t, appErr)
		require.Len(t, passkeys, 1)
		return passkeys[0]
	}
	setFailedAttempts := func(t *testing.T, userID string, n int) {
		t.Helper()
		require.NoError(t, th.App.Srv().Store().User().UpdateFailedPasswordAttempts(userID, n))
		th.App.InvalidateCacheForUser(userID)
	}
	failedAttempts := func(t *testing.T, userID string) int {
		t.Helper()
		user, err := th.App.Srv().Store().User().Get(th.Context, userID)
		require.NoError(t, err)
		return user.FailedAttempts
	}

	t.Run("signs in the passkey's user and records the use", func(t *testing.T) {
		user, auth := registered(t)
		require.Zero(t, storedPasskey(t, user.Id).LastUsedAt)

		got, appErr := finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)
		require.Positive(t, storedPasskey(t, user.Id).LastUsedAt)
	})

	t.Run("returns the passkey that signed in, and none on failure", func(t *testing.T) {
		user, auth := registered(t)

		opts := begin(t)
		resp, err := auth.GetAssertion(opts.Options, origin)
		require.NoError(t, err)
		got, passkey, appErr := th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		requireSucceeds(t, user, got, appErr)
		require.NotNil(t, passkey)
		require.Equal(t, storedPasskey(t, user.Id).Id, passkey.Id)

		opts = begin(t)
		resp, err = auth.GetAssertion(opts.Options, "http://evil.example")
		require.NoError(t, err)
		got, passkey, appErr = th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.invalid_credential.app_error")
		require.Nil(t, passkey)
	})

	t.Run("a refusal after the passkey is identified returns the user and passkey with the error", func(t *testing.T) {
		user, auth := registered(t)
		auth.SignCount = 5
		got, appErr := finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)

		opts := begin(t)
		resp, err := auth.GetAssertion(opts.Options, origin)
		require.NoError(t, err)
		got, passkey, appErr := th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "app.passkey.counter_regressed.app_error")
		require.NotNil(t, passkey)
		require.Equal(t, storedPasskey(t, user.Id).Id, passkey.Id)
	})

	t.Run("the counter must increase", func(t *testing.T) {
		user, auth := registered(t)

		auth.SignCount = 5
		got, appErr := finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)
		require.EqualValues(t, 5, storedPasskey(t, user.Id).SignCount)

		auth.SignCount = 3
		got, appErr = finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "app.passkey.counter_regressed.app_error")
		require.EqualValues(t, 5, storedPasskey(t, user.Id).SignCount)

		auth.SignCount = 5
		got, appErr = finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "app.passkey.counter_regressed.app_error")
		require.EqualValues(t, 5, storedPasskey(t, user.Id).SignCount)

		auth.SignCount = 0
		got, appErr = finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "app.passkey.counter_regressed.app_error")

		auth.SignCount = 6
		got, appErr = finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)
		require.EqualValues(t, 6, storedPasskey(t, user.Id).SignCount)
	})

	t.Run("a counter that stays at zero is accepted", func(t *testing.T) {
		user, auth := registered(t)

		for range 2 {
			got, appErr := finish(t, auth, origin)
			requireSucceeds(t, user, got, appErr)
		}
		require.Zero(t, storedPasskey(t, user.Id).SignCount)
	})

	t.Run("a synced passkey signs in", func(t *testing.T) {
		user, auth := registered(t, testlib.WithBackupEligible())

		got, appErr := finish(t, auth, origin, testlib.WithBackupEligible())
		requireSucceeds(t, user, got, appErr)
	})

	t.Run("a passkey the server does not know is refused as unknown", func(t *testing.T) {
		registered(t)
		stranger := newAuthenticator(t)
		// A real authenticator always answers with a user handle; the library refuses a blank one first.
		stranger.UserHandle = []byte("some other server's handle")

		got, appErr := finish(t, stranger, origin)
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.unknown_credential.app_error")
	})

	t.Run("a deleted passkey is refused as unknown", func(t *testing.T) {
		user, auth := registered(t)
		_, _, err := th.App.DeletePasskey(th.Context, user.Id, user.Id, storedPasskey(t, user.Id).Id)
		require.NoError(t, err)

		got, appErr := finish(t, auth, origin)
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.unknown_credential.app_error")
	})

	t.Run("a user handle that is not the passkey's is refused", func(t *testing.T) {
		user, auth := registered(t)
		auth.UserHandle = append([]byte{}, auth.UserHandle...)
		auth.UserHandle[0] ^= 0xff

		got, appErr := finish(t, auth, origin)
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.invalid_credential.app_error")
		require.Zero(t, storedPasskey(t, user.Id).LastUsedAt)
	})

	t.Run("wrong origin is refused", func(t *testing.T) {
		_, auth := registered(t)

		got, appErr := finish(t, auth, "http://evil.example")
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.invalid_credential.app_error")
	})

	t.Run("an assertion without user verification is refused", func(t *testing.T) {
		_, auth := registered(t)

		got, appErr := finish(t, auth, origin, testlib.WithoutUserVerification())
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.invalid_credential.app_error")
	})

	t.Run("garbage credential is refused", func(t *testing.T) {
		got, _, appErr := th.App.FinishPasskeyLogin(th.Context, begin(t).CeremonyId, []byte(`{"id":`))
		requireFails(t, got, appErr, http.StatusBadRequest, "app.passkey.invalid_credential.app_error")
	})

	t.Run("a ceremony can only be finished once", func(t *testing.T) {
		user, auth := registered(t)
		opts := begin(t)
		resp, err := auth.GetAssertion(opts.Options, origin)
		require.NoError(t, err)

		got, _, appErr := th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		requireSucceeds(t, user, got, appErr)

		got, _, appErr = th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		requireFails(t, got, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
	})

	t.Run("unknown ceremony is refused", func(t *testing.T) {
		_, auth := registered(t)
		resp, err := auth.GetAssertion(begin(t).Options, origin)
		require.NoError(t, err)

		got, _, appErr := th.App.FinishPasskeyLogin(th.Context, model.NewId(), resp)
		requireFails(t, got, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
	})

	t.Run("expired ceremony is refused", func(t *testing.T) {
		_, auth := registered(t)
		opts := begin(t)
		resp, err := auth.GetAssertion(opts.Options, origin)
		require.NoError(t, err)
		_, err = th.SQLStore.GetMaster().Exec(`UPDATE Tokens SET CreateAt = ? WHERE Token = ?`, model.GetMillis()-6*60*1000, opts.CeremonyId)
		require.NoError(t, err)

		got, _, appErr := th.App.FinishPasskeyLogin(th.Context, opts.CeremonyId, resp)
		requireFails(t, got, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
	})

	t.Run("a registration ceremony cannot finish a sign-in", func(t *testing.T) {
		_, auth := registered(t)
		reg, appErr := th.App.BeginPasskeyRegistration(th.Context, recentSession(th.CreateUser(t).Id))
		require.NoError(t, appErr)
		resp, err := auth.GetAssertion(begin(t).Options, origin)
		require.NoError(t, err)

		got, _, appErr := th.App.FinishPasskeyLogin(th.Context, reg.CeremonyId, resp)
		requireFails(t, got, appErr, http.StatusBadRequest, "app.passkey.ceremony_invalid.app_error")
	})

	t.Run("a deactivated user is refused as inactive", func(t *testing.T) {
		user, auth := registered(t)
		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)

		got, err := finish(t, auth, origin)
		requireRefused(t, user, got, err, http.StatusUnauthorized, "api.user.login.inactive.app_error")
		require.Zero(t, storedPasskey(t, user.Id).LastUsedAt)
	})

	t.Run("a user converted to a bot is refused", func(t *testing.T) {
		user, auth := registered(t)
		_, appErr := th.App.ConvertUserToBot(th.Context, user)
		require.Nil(t, appErr)

		got, err := finish(t, auth, origin)
		requireRefused(t, user, got, err, http.StatusUnauthorized, "api.user.login.bot_login_forbidden.app_error")
	})

	t.Run("a user locked out by failed password attempts is refused", func(t *testing.T) {
		user, auth := registered(t)
		setFailedAttempts(t, user.Id, *th.App.Config().ServiceSettings.MaximumLoginAttempts)

		got, appErr := finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "api.user.check_user_login_attempts.too_many.app_error")
	})

	t.Run("an LDAP user is locked out at the LDAP threshold", func(t *testing.T) {
		th.UpdateConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.MaximumLoginAttempts = 10
			*cfg.LdapSettings.MaximumLoginAttempts = 3
		})
		t.Cleanup(func() {
			th.UpdateConfig(t, func(cfg *model.Config) { *cfg.LdapSettings.MaximumLoginAttempts = 10 })
		})
		ldapUser, ldapAuth := registered(t)
		_, err := th.SQLStore.GetMaster().Exec(`UPDATE Users SET AuthService = ?, AuthData = ?, Password = '' WHERE Id = ?`, model.UserAuthServiceLdap, model.NewId(), ldapUser.Id)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(ldapUser.Id)
		setFailedAttempts(t, ldapUser.Id, 5)
		emailUser, emailAuth := registered(t)
		setFailedAttempts(t, emailUser.Id, 5)

		got, appErr := finish(t, ldapAuth, origin)
		requireRefused(t, ldapUser, got, appErr, http.StatusUnauthorized, "api.user.check_user_login_attempts.too_many_ldap.app_error")

		got, appErr = finish(t, emailAuth, origin)
		requireSucceeds(t, emailUser, got, appErr)
	})

	t.Run("an unverified email is refused when verification is required", func(t *testing.T) {
		user, auth := registered(t)
		_, err := th.SQLStore.GetMaster().Exec(`UPDATE Users SET EmailVerified = false WHERE Id = ?`, user.Id)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(user.Id)

		got, appErr := finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)

		th.UpdateConfig(t, func(cfg *model.Config) { *cfg.EmailSettings.RequireEmailVerification = true })
		t.Cleanup(func() {
			th.UpdateConfig(t, func(cfg *model.Config) { *cfg.EmailSettings.RequireEmailVerification = false })
		})
		got, appErr = finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "api.user.login.not_verified.app_error")
	})

	t.Run("a user with MFA active signs in without a code", func(t *testing.T) {
		user, auth := registered(t)
		_, err := th.SQLStore.GetMaster().Exec(`UPDATE Users SET MfaActive = true WHERE Id = ?`, user.Id)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(user.Id)

		got, appErr := finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)
	})

	t.Run("failed password attempts are left alone by a failure and by a success", func(t *testing.T) {
		user, auth := registered(t)
		setFailedAttempts(t, user.Id, 2)

		got, appErr := finish(t, auth, "http://evil.example")
		requireFails(t, got, appErr, http.StatusUnauthorized, "app.passkey.invalid_credential.app_error")
		require.Equal(t, 2, failedAttempts(t, user.Id))

		got, appErr = finish(t, auth, origin)
		requireSucceeds(t, user, got, appErr)
		require.Equal(t, 2, failedAttempts(t, user.Id))
	})

	// The sequential counter tests above never reach UpdateUsage's compare-and-set failing,
	// because the library's clone check refuses first. Swapping the store is the only way to
	// make two sign-ins race deterministically.
	t.Run("a sign-in that loses the race to record its use is refused", func(t *testing.T) {
		user, auth := registered(t)
		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&passkeyStoreWrapper{Store: original, passkeys: &racingPasskeyStore{
			PasskeyStore: original.Passkey(),
			updateUsage: func(next func() error, id string, prev, _, at int64) error {
				// Another sign-in records its use between this one's verification and update.
				require.NoError(t, original.Passkey().UpdateUsage(id, prev, prev+1, at))
				return next()
			},
		}})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		got, appErr := finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "app.passkey.counter_regressed.app_error")
	})

	t.Run("a passkey deleted before its use is recorded is unknown, not a cloned authenticator", func(t *testing.T) {
		user, auth := registered(t)
		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&passkeyStoreWrapper{Store: original, passkeys: &racingPasskeyStore{
			PasskeyStore: original.Passkey(),
			updateUsage: func(next func() error, id string, _, _, _ int64) error {
				require.NoError(t, original.Passkey().Delete(user.Id, id))
				return next()
			},
		}})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		got, appErr := finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusUnauthorized, "app.passkey.unknown_credential.app_error")
	})

	t.Run("a failure to record the use is a server error", func(t *testing.T) {
		user, auth := registered(t)
		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&passkeyStoreWrapper{Store: original, passkeys: &racingPasskeyStore{
			PasskeyStore: original.Passkey(),
			updateUsage: func(func() error, string, int64, int64, int64) error {
				return errors.New("db down")
			},
		}})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		got, appErr := finish(t, auth, origin)
		requireRefused(t, user, got, appErr, http.StatusInternalServerError, "app.passkey.update_usage.app_error")
	})
}

type passkeyStoreWrapper struct {
	store.Store
	passkeys store.PasskeyStore
	tokens   store.TokenStore // nil passes through to the real store
}

func (w *passkeyStoreWrapper) Passkey() store.PasskeyStore { return w.passkeys }

func (w *passkeyStoreWrapper) Token() store.TokenStore {
	if w.tokens != nil {
		return w.tokens
	}
	return w.Store.Token()
}

// Every other call passes through to the real store.
type failingSaveTokenStore struct {
	store.TokenStore
}

func (failingSaveTokenStore) Save(*model.Token) error { return errors.New("db down") }

// racingPasskeyStore lets a test run code around, or instead of, UpdateUsage. Every other
// call passes through to the real store.
type racingPasskeyStore struct {
	store.PasskeyStore
	updateUsage func(next func() error, id string, prevSignCount, signCount, lastUsedAt int64) error
}

func (s *racingPasskeyStore) UpdateUsage(id string, prevSignCount, signCount, lastUsedAt int64) error {
	return s.updateUsage(func() error {
		return s.PasskeyStore.UpdateUsage(id, prevSignCount, signCount, lastUsedAt)
	}, id, prevSignCount, signCount, lastUsedAt)
}

// Every other call passes through to the real store.
type failingConsumeTokenStore struct {
	store.TokenStore
}

func (failingConsumeTokenStore) ConsumeOnce(string, string) (*model.Token, error) {
	return nil, errors.New("db down")
}

// Every other call passes through to the real store.
type failingGetForUserPasskeyStore struct {
	store.PasskeyStore
}

func (failingGetForUserPasskeyStore) GetForUser(string) ([]*model.Passkey, error) {
	return nil, errors.New("db down")
}

// Every other call passes through to the real store.
type failingGetByCredentialIdPasskeyStore struct {
	store.PasskeyStore
}

func (failingGetByCredentialIdPasskeyStore) GetByCredentialId([]byte) (*model.Passkey, error) {
	return nil, errors.New("db down")
}
