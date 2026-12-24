// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type failingSignInEventStore struct {
	store.SignInEventStore
	err error
}

func (s *failingSignInEventStore) Save(*model.SignInEvent) (*model.SignInEvent, error) {
	return nil, s.err
}

func (s *failingSignInEventStore) CountRepeat(string, string, string, int64, int64) (bool, error) {
	return false, s.err
}

type signInEventFailingStore struct {
	store.Store
	failing store.SignInEventStore
}

func (s *signInEventFailingStore) SignInEvent() store.SignInEventStore { return s.failing }

func signInTestRequest(userAgent, ip string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/v4/users/login", nil)
	r.Header.Set("User-Agent", userAgent)
	r.Header.Set(model.HeaderForwarded, ip)
	return r
}

func signInEventsOf(t *testing.T, th *TestHelper, filter model.SignInEventFilter) []*model.SignInEvent {
	t.Helper()
	events, err := th.App.Srv().Store().SignInEvent().Search(&filter)
	require.NoError(t, err)
	return events
}

func TestRecordSignInEvent(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.ServiceSettings.TrustedProxyIPHeader = []string{model.HeaderForwarded} })

	t.Run("flag off writes no row", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		th.App.RecordSignInEvent(th.Context, signInTestRequest("Mozilla/5.0", "192.0.2.10"), false, model.SignInEvent{
			Result: model.SignInResultSuccess,
			UserId: th.BasicUser.Id,
		})
		assert.Empty(t, signInEventsOf(t, th, model.SignInEventFilter{UserId: th.BasicUser.Id}))
	})

	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })

	t.Run("a success keeps the request's client and address", func(t *testing.T) {
		for name, tc := range map[string]struct {
			userAgent string
			isMobile  bool
			want      string
		}{
			"web":     {"Mozilla/5.0 (X11; Linux x86_64) Chrome/120.0", false, model.SignInClientWeb},
			"desktop": {"Mozilla/5.0 Mattermost/5.9.0 Chrome/120.0 Electron/28.0.0", false, model.SignInClientDesktop},
			"mobile":  {"Mattermost Mobile/2.20.0", true, model.SignInClientMobile},
		} {
			t.Run(name, func(t *testing.T) {
				user := th.CreateUser(t)
				sessionID := model.NewId()
				th.App.RecordSignInEvent(th.Context, signInTestRequest(tc.userAgent, "192.0.2.11"), tc.isMobile, model.SignInEvent{
					Result:         model.SignInResultSuccess,
					UserId:         user.Id,
					SessionId:      sessionID,
					ProviderId:     model.SignInProviderEmail,
					CredentialType: model.SignInCredentialPassword,
					MfaMethod:      model.SignInMfaNone,
				})
				events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
				require.Len(t, events, 1)
				assert.Equal(t, model.SignInEventTypeSignIn, events[0].EventType)
				assert.Equal(t, tc.want, events[0].ClientType)
				assert.Equal(t, tc.userAgent, events[0].UserAgent)
				assert.Equal(t, "192.0.2.11", events[0].IpAddress)
				assert.Equal(t, sessionID, events[0].SessionId)
			})
		}
	})

	t.Run("repeated refusals of one account from one address share a row", func(t *testing.T) {
		ip := "198.51.100.20"
		first := th.CreateUser(t)
		for _, userID := range []string{first.Id, first.Id, th.BasicUser.Id, model.SignInEventUnknownAccount, model.SignInEventUnknownAccount} {
			th.App.RecordSignInEvent(th.Context, signInTestRequest("Mozilla/5.0", ip), false, model.SignInEvent{
				Result: model.SignInResultRefused,
				Reason: "api.user.login.invalid_credentials",
				UserId: userID,
			})
		}
		th.App.RecordSignInEvent(th.Context, signInTestRequest("Mozilla/5.0", ip), false, model.SignInEvent{
			Result: model.SignInResultRefused,
			Reason: "api.user.login.inactive.app_error",
			UserId: first.Id,
		})

		var fromIP []*model.SignInEvent
		for _, event := range signInEventsOf(t, th, model.SignInEventFilter{Result: model.SignInResultRefused}) {
			if event.IpAddress == ip {
				fromIP = append(fromIP, event)
			}
		}
		counts := map[string]int{}
		for _, event := range fromIP {
			counts[event.UserId+" "+event.Reason] += event.Count
		}
		assert.Len(t, fromIP, 4, "one row per account and reason")
		assert.Equal(t, map[string]int{
			first.Id + " api.user.login.invalid_credentials":                        2,
			first.Id + " api.user.login.inactive.app_error":                         1,
			th.BasicUser.Id + " api.user.login.invalid_credentials":                 1,
			model.SignInEventUnknownAccount + " api.user.login.invalid_credentials": 2,
		}, counts)
	})

	t.Run("successes are never collapsed", func(t *testing.T) {
		user := th.CreateUser(t)
		for range 2 {
			th.App.RecordSignInEvent(th.Context, signInTestRequest("Mozilla/5.0", "198.51.100.21"), false, model.SignInEvent{
				Result: model.SignInResultSuccess,
				UserId: user.Id,
			})
		}
		assert.Len(t, signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id}), 2)
	})
}

func TestRecordSignInEventWriteFailure(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })
	audit := attachAccessControlAuditCapture(t, th)

	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(&signInEventFailingStore{
		Store:   originalStore,
		failing: &failingSignInEventStore{SignInEventStore: originalStore.SignInEvent(), err: assert.AnError},
	})
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	for name, result := range map[string]string{"success": model.SignInResultSuccess, "refusal": model.SignInResultRefused} {
		t.Run(name, func(t *testing.T) {
			require.NotPanics(t, func() {
				th.App.RecordSignInEvent(th.Context, signInTestRequest("Mozilla/5.0", "192.0.2.30"), false, model.SignInEvent{
					Result:     result,
					Reason:     "reason-" + name,
					UserId:     th.BasicUser.Id,
					ProviderId: model.SignInProviderEmail,
				})
			})
		})
	}

	var records []map[string]any
	for _, rec := range audit() {
		if rec["event_name"] == model.AuditEventSignInEvent {
			records = append(records, rec)
		}
	}
	require.Len(t, records, 2)
	statuses := map[string]string{}
	for _, rec := range records {
		data, err := json.Marshal(rec)
		require.NoError(t, err)
		assert.Contains(t, string(data), th.BasicUser.Id)
		assert.NotContains(t, string(data), assert.AnError.Error(), "the store error stays in the server log")
		for _, reason := range []string{"reason-success", "reason-refusal"} {
			if strings.Contains(string(data), reason) {
				statuses[reason], _ = rec["status"].(string)
			}
		}
	}
	assert.Equal(t, map[string]string{"reason-success": model.AuditStatusSuccess, "reason-refusal": model.AuditStatusFail}, statuses)
}

func TestRecordSignInRefusal(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })

	ldapUser := th.CreateUser(t)
	_, err := th.App.Srv().Store().User().UpdateAuthData(ldapUser.Id, model.UserAuthServiceLdap, model.NewPointer(model.NewId()), "", false)
	require.NoError(t, err)

	verified := &model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP}

	for name, tc := range map[string]struct {
		refusal      SignInRefusal
		wantUserID   string
		wantProvider string
		wantMfa      string
	}{
		"by login name": {
			refusal:      SignInRefusal{LoginId: th.BasicUser.Email, CredentialType: model.SignInCredentialPassword},
			wantUserID:   th.BasicUser.Id,
			wantProvider: model.SignInProviderEmail,
		},
		"by user id": {
			refusal:      SignInRefusal{Id: th.BasicUser.Id, CredentialType: model.SignInCredentialPassword},
			wantUserID:   th.BasicUser.Id,
			wantProvider: model.SignInProviderEmail,
		},
		"an AD/LDAP account": {
			refusal:      SignInRefusal{LoginId: ldapUser.Username, CredentialType: model.SignInCredentialPassword},
			wantUserID:   ldapUser.Id,
			wantProvider: model.SignInProviderLdap,
		},
		"unknown login name": {
			refusal:    SignInRefusal{LoginId: "hunter2-typed-as-a-name", CredentialType: model.SignInCredentialPassword},
			wantUserID: model.SignInEventUnknownAccount,
		},
		"unknown user id": {
			refusal:    SignInRefusal{Id: model.NewId(), CredentialType: model.SignInCredentialPassword},
			wantUserID: model.SignInEventUnknownAccount,
		},
		"malformed user id": {
			refusal:    SignInRefusal{Id: "hunter2", CredentialType: model.SignInCredentialPassword},
			wantUserID: model.SignInEventUnknownAccount,
		},
		"nothing typed": {
			refusal:    SignInRefusal{CredentialType: model.SignInCredentialPassword},
			wantUserID: model.SignInEventUnknownAccount,
		},
		"verified credentials": {
			refusal:      SignInRefusal{User: th.BasicUser, SignIn: verified},
			wantUserID:   th.BasicUser.Id,
			wantProvider: model.SignInProviderEmail,
			wantMfa:      model.SignInMfaTOTP,
		},
		"magic link": {
			refusal:      SignInRefusal{ProviderId: model.SignInProviderMagicLink, CredentialType: model.SignInCredentialMagicLink},
			wantUserID:   model.SignInEventUnknownAccount,
			wantProvider: model.SignInProviderMagicLink,
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc.refusal.Reason = "reason." + model.NewId()
			th.App.RecordSignInRefusal(th.Context, signInTestRequest("Mozilla/5.0", "203.0.113.40"), tc.refusal)

			var found *model.SignInEvent
			for _, event := range signInEventsOf(t, th, model.SignInEventFilter{Result: model.SignInResultRefused}) {
				if event.Reason == tc.refusal.Reason {
					found = event
				}
			}
			require.NotNil(t, found)
			assert.Equal(t, tc.wantUserID, found.UserId)
			assert.Equal(t, tc.wantProvider, found.ProviderId)
			assert.Equal(t, tc.wantMfa, found.MfaMethod)

			data, err := json.Marshal(found)
			require.NoError(t, err)
			for _, typed := range []string{"hunter2", th.BasicUser.Email, ldapUser.Username} {
				assert.NotContains(t, string(data), typed, "what was typed is never stored")
			}
		})
	}

	t.Run("flag off writes no row", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true) })
		user := th.CreateUser(t)
		th.App.RecordSignInRefusal(th.Context, signInTestRequest("Mozilla/5.0", "203.0.113.41"), SignInRefusal{
			Reason: "api.user.login.invalid_credentials",
			User:   user,
		})
		assert.Empty(t, signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id}))
	})
}

func TestDoLoginRecordsSignIn(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	login := func(t *testing.T, user *model.User) *model.Session {
		t.Helper()
		r := signInTestRequest("Mozilla/5.0", "192.0.2.50")
		session, err := th.App.DoLogin(th.Context, httptest.NewRecorder(), r, user, model.LoginOptions{SignIn: PasswordSignInRecord(user, false)})
		require.Nil(t, err)
		return session
	}

	t.Run("flag off", func(t *testing.T) {
		user := th.CreateUser(t)
		login(t, user)
		assert.Empty(t, signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id}))
	})

	t.Run("flag on", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })
		user := th.CreateUser(t)
		session := login(t, user)

		events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
		require.Len(t, events, 1)
		assert.Equal(t, model.SignInResultSuccess, events[0].Result)
		assert.Equal(t, session.Id, events[0].SessionId)
		assert.Equal(t, model.SignInProviderEmail, events[0].ProviderId)
		assert.Equal(t, model.SignInCredentialPassword, events[0].CredentialType)
		assert.Equal(t, model.SignInMfaNone, events[0].MfaMethod)
	})
}

func TestPermanentDeleteUserRemovesSignInEvents(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	user := th.CreateUser(t)
	for _, result := range []string{model.SignInResultSuccess, model.SignInResultRefused} {
		_, err := th.App.Srv().Store().SignInEvent().Save(&model.SignInEvent{EventType: model.SignInEventTypeSignIn, Result: result, UserId: user.Id})
		require.NoError(t, err)
	}

	// With the flag off: rows written while it was on must still go.
	require.False(t, th.App.MultiAuthPolicyEnabled())
	require.Nil(t, th.App.PermanentDeleteUser(th.Context, user))
	assert.Empty(t, signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id}))
}
