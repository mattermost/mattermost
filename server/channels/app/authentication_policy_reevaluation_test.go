// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
)

// policySession saves a live session the policy decided at an email sign-in.
func policySession(t *testing.T, th *TestHelper, userID, policyID, mfaMethod string, props model.StringMap) *model.Session {
	t.Helper()
	session := &model.Session{UserId: userID, Roles: model.SystemUserRoleId, Props: model.StringMap{}}
	session.SetSignInRecord(model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: mfaMethod})
	session.AuthPolicyId = policyID
	maps.Copy(session.Props, props)
	session.ExpiresAt = model.GetMillis() + time.Hour.Milliseconds()
	saved, err := th.App.Srv().Store().Session().Save(th.Context, session)
	require.NoError(t, err)
	return saved
}

// liveSession reads the session from the database, or nil once it is ended.
func liveSession(t *testing.T, th *TestHelper, id string) *model.Session {
	t.Helper()
	session, err := th.App.Srv().Store().Session().Get(RequestContextWithMaster(th.Context), id)
	if err != nil {
		return nil
	}
	return session
}

func reevaluate(th *TestHelper, userIDs ...string) error {
	return th.App.ReevaluateAuthenticationSessions(th.Context, model.StringMap{reevaluationUserIDs: strings.Join(userIDs, ",")})
}

func reevaluationJobs(t *testing.T, th *TestHelper) []*model.Job {
	t.Helper()
	jobs, err := th.App.Srv().Store().Job().GetAllByType(th.Context, model.JobTypeAuthSessionReevaluation)
	require.NoError(t, err)
	return jobs
}

func TestReevaluateAuthenticationSessions(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	admins := createAppTestPolicy(t, th, "Admins")
	staff := createAppTestPolicy(t, th, "Staff")
	defaultID := defaultPolicyID(t, th)
	totp := func(o *model.AuthenticationPolicyOutcome) {
		requireTotp(o)
		o.SessionPolicyId = "sessionpolicy"
	}

	t.Run("a session the policies now refuse is ended", func(t *testing.T) {
		user := th.CreateUser(t)
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaTOTP, nil)
		checker.decide(decidedBy(admins.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.Refusal = model.AuthenticationPolicyRefusalProviderNotAllowed
		}), nil)

		require.NoError(t, reevaluate(th, user.Id))
		assert.Nil(t, liveSession(t, th, session.Id))
	})

	t.Run("a session short of the MFA its policy now requires is ended", func(t *testing.T) {
		user := th.CreateUser(t)
		without := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, nil)
		with := policySession(t, th, user.Id, admins.Id, model.SignInMfaTOTP, nil)
		checker.decide(decidedBy(admins.Id, totp), nil)

		require.NoError(t, reevaluate(th, user.Id))
		assert.Nil(t, liveSession(t, th, without.Id))
		kept := liveSession(t, th, with.Id)
		require.NotNil(t, kept)
		assert.Equal(t, admins.Id, kept.AuthPolicyId)
		assert.Equal(t, "sessionpolicy", kept.SessionPolicyId)
	})

	t.Run("a session still setting up the authenticator app is kept while set-up is allowed", func(t *testing.T) {
		tests := []struct {
			name       string
			ifNoMethod string
			mfaActive  bool
			kept       bool
		}{
			{name: "set-up allowed", ifNoMethod: model.AuthenticationPolicyIfNoMethodSetUp, kept: true},
			{name: "refused without a method, but the app is set up now", ifNoMethod: model.AuthenticationPolicyIfNoMethodRefuse, mfaActive: true, kept: true},
			{name: "refused without a method", ifNoMethod: model.AuthenticationPolicyIfNoMethodRefuse},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				user := th.CreateUser(t)
				if tc.mfaActive {
					user, _ = withAuthenticatorApp(t, th, user)
				}
				session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, model.StringMap{model.SessionPropMfaSetUpOwed: "true"})
				checker.decide(decidedBy(admins.Id, func(o *model.AuthenticationPolicyOutcome) {
					requireTotp(o)
					o.IfNoMethod = tc.ifNoMethod
				}), nil)

				require.NoError(t, reevaluate(th, user.Id))
				kept := liveSession(t, th, session.Id)
				if !tc.kept {
					assert.Nil(t, kept)
					return
				}
				require.NotNil(t, kept)
				assert.Equal(t, "true", kept.Props[model.SessionPropMfaSetUpOwed])
			})
		}
	})

	t.Run("a session another policy now decides is moved to it", func(t *testing.T) {
		user := th.CreateUser(t)
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, nil)
		checker.decide(decidedBy(staff.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = "staffsessions" }), nil)

		require.NoError(t, reevaluate(th, user.Id))
		moved := liveSession(t, th, session.Id)
		require.NotNil(t, moved)
		assert.Equal(t, staff.Id, moved.AuthPolicyId)
		assert.Equal(t, "staffsessions", moved.SessionPolicyId)
	})

	t.Run("a session Default now decides is kept, MFA left to the request-time check", func(t *testing.T) {
		user := th.CreateUser(t)
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, model.StringMap{model.SessionPropMfaSetUpOwed: "true"})
		checker.decide(decidedBy(defaultID, requireTotp), nil)

		require.NoError(t, reevaluate(th, user.Id))
		kept := liveSession(t, th, session.Id)
		require.NotNil(t, kept)
		assert.Equal(t, defaultID, kept.AuthPolicyId)
		assert.Equal(t, builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault).Id, kept.SessionPolicyId, "the built-in policy of its sign-in")
		assert.NotContains(t, kept.Props, model.SessionPropMfaSetUpOwed, "the custom policy's set-up no longer holds the session")
	})

	t.Run("a session whose policy no longer asks for MFA drops the set-up it owed", func(t *testing.T) {
		user := th.CreateUser(t)
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, model.StringMap{model.SessionPropMfaSetUpOwed: "true"})
		checker.decide(decidedBy(admins.Id, nil), nil)

		require.NoError(t, reevaluate(th, user.Id))
		kept := liveSession(t, th, session.Id)
		require.NotNil(t, kept)
		assert.NotContains(t, kept.Props, model.SessionPropMfaSetUpOwed)
	})

	t.Run("sessions re-evaluation cannot change are left alone", func(t *testing.T) {
		user := th.CreateUser(t)
		emergency := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, model.StringMap{model.SessionPropEmergencyAccess: "true"})
		token := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, model.StringMap{model.SessionPropType: model.SessionTypeUserAccessToken})
		oauth := &model.Session{UserId: user.Id, IsOAuth: true, AuthPolicyId: admins.Id, Props: model.StringMap{}}
		oauth.SetSignInRecord(model.SignInRecord{ProviderId: model.SignInProviderEmail})
		oauth.ExpiresAt = model.GetMillis() + time.Hour.Milliseconds()
		oauth, err := th.App.Srv().Store().Session().Save(th.Context, oauth)
		require.NoError(t, err)
		legacy, err := th.App.Srv().Store().Session().Save(th.Context, &model.Session{UserId: user.Id, Props: model.StringMap{}, ExpiresAt: model.GetMillis() + time.Hour.Milliseconds()})
		require.NoError(t, err)
		exempt := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, nil)
		checker.decide(decidedBy(admins.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.Refusal = model.AuthenticationPolicyRefusalProviderNotAllowed
		}), nil)
		before := len(checker.evaluations())

		require.NoError(t, th.App.ReevaluateAuthenticationSessions(th.Context, model.StringMap{
			reevaluationUserIDs:       user.Id,
			reevaluationExemptSession: exempt.Id,
		}))
		for name, s := range map[string]*model.Session{"emergency access": emergency, "token": token, "OAuth": oauth, "no sign-in record": legacy, "exempt": exempt} {
			assert.NotNil(t, liveSession(t, th, s.Id), name)
		}
		assert.Len(t, checker.evaluations(), before, "none of them was evaluated")
	})

	t.Run("a session of a named emergency account is kept", func(t *testing.T) {
		user := th.CreateUser(t)
		emergencyPolicy := enableEmergencyAccess(t, th, user.Id)
		t.Cleanup(func() {
			_, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{Mode: model.AuthenticationPolicyModeOff})
			require.NoError(t, err)
		})
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, nil)
		checker.decide(decidedBy(emergencyPolicy.Id, totp), nil)

		require.NoError(t, reevaluate(th, user.Id))
		kept := liveSession(t, th, session.Id)
		require.NotNil(t, kept)
		assert.Equal(t, admins.Id, kept.AuthPolicyId)
	})

	t.Run("a session that cannot be evaluated is left as it is and the job fails", func(t *testing.T) {
		user := th.CreateUser(t)
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, nil)
		checker.decide(nil, errors.New("evaluator unavailable"))

		require.Error(t, reevaluate(th, user.Id))
		assert.NotNil(t, liveSession(t, th, session.Id))
	})

	t.Run("conditions are checked against the sign-in the session recorded", func(t *testing.T) {
		user := th.CreateUser(t)
		policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, model.StringMap{
			model.SessionPropSignInIPAddress: "192.0.2.7",
			model.SessionPropSignInClient:    model.SignInClientDesktop,
			model.SessionPropSignInBrowser:   "Firefox",
		})
		checker.decide(decidedBy(admins.Id, nil), nil)

		require.NoError(t, reevaluate(th, user.Id))
		evaluations := checker.evaluations()
		last := evaluations[len(evaluations)-1]
		assert.Equal(t, user.Id, last.Subject.ID)
		assert.Equal(t, model.AuthenticationPolicySignIn{
			ProviderId: model.SignInProviderEmail,
			IPAddress:  "192.0.2.7",
			Client:     model.SignInClientDesktop,
			Browser:    "Firefox",
		}, last.SignIn)
	})

	t.Run("a job naming no one re-evaluates everyone, and skips deleted accounts", func(t *testing.T) {
		first, second, gone := th.CreateUser(t), th.CreateUser(t), th.CreateUser(t)
		firstSession := policySession(t, th, first.Id, admins.Id, model.SignInMfaNone, nil)
		secondSession := policySession(t, th, second.Id, admins.Id, model.SignInMfaNone, nil)
		goneSession := policySession(t, th, gone.Id, admins.Id, model.SignInMfaNone, nil)
		_, err := th.GetSqlStore().GetMaster().Exec("UPDATE Users SET DeleteAt = $1 WHERE Id = $2", model.GetMillis(), gone.Id)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(gone.Id)
		checker.decide(decidedBy(staff.Id, nil), nil)

		require.NoError(t, th.App.ReevaluateAuthenticationSessions(th.Context, model.StringMap{}))
		for _, s := range []*model.Session{firstSession, secondSession} {
			moved := liveSession(t, th, s.Id)
			require.NotNil(t, moved)
			assert.Equal(t, staff.Id, moved.AuthPolicyId)
		}
		untouched := liveSession(t, th, goneSession.Id)
		require.NotNil(t, untouched)
		assert.Equal(t, admins.Id, untouched.AuthPolicyId)
	})

	t.Run("nothing is re-evaluated with the flag off", func(t *testing.T) {
		user := th.CreateUser(t)
		session := policySession(t, th, user.Id, admins.Id, model.SignInMfaNone, nil)
		checker.decide(decidedBy(admins.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.Refusal = model.AuthenticationPolicyRefusalProviderNotAllowed
		}), nil)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().platform.SetMultiAuthPolicyEnabled(true) })

		require.NoError(t, reevaluate(th, user.Id))
		assert.NotNil(t, liveSession(t, th, session.Id))
	})
}

func TestRequestSessionReevaluation(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	checker.decide(decidedBy(defaultPolicyID(t, th), nil), nil)
	th.App.Srv().sessionReevaluations.delay = 10 * time.Millisecond
	t.Cleanup(func() { th.App.Srv().sessionReevaluations.delay = 0 })
	admin := th.Context.WithSession(&model.Session{Id: model.NewId(), UserId: th.SystemAdminUser.Id})

	jobFor := func(t *testing.T, userID string) *model.Job {
		t.Helper()
		var found *model.Job
		require.Eventually(t, func() bool {
			for _, job := range reevaluationJobs(t, th) {
				if strings.Contains(job.Data[reevaluationUserIDs], userID) {
					found = job
					return true
				}
			}
			return false
		}, 5*time.Second, 20*time.Millisecond)
		return found
	}

	t.Run("a change to the policies re-evaluates everyone but the admin who made it", func(t *testing.T) {
		deleteReevaluationJobs(t, th)
		_, err := th.App.CreateAuthenticationPolicy(admin, newAppTestPolicy("Admins"))
		require.NoError(t, err)

		jobs := reevaluationJobs(t, th)
		require.Len(t, jobs, 1)
		assert.Empty(t, jobs[0].Data[reevaluationUserIDs])
		assert.Equal(t, admin.Session().Id, jobs[0].Data[reevaluationExemptSession])
	})

	t.Run("a change to what a policy's who reads re-evaluates that person", func(t *testing.T) {
		group := th.CreateGroup(t)
		tests := []struct {
			name   string
			change func(t *testing.T, user *model.User)
		}{
			{name: "roles", change: func(t *testing.T, user *model.User) {
				_, appErr := th.App.UpdateUserRoles(admin, user.Id, model.SystemUserRoleId+" "+model.SystemUserManagerRoleId, false)
				require.Nil(t, appErr)
			}},
			{name: "demoted to guest", change: func(t *testing.T, user *model.User) {
				require.Nil(t, th.App.DemoteUserToGuest(admin, user))
			}},
			{name: "promoted from guest", change: func(t *testing.T, user *model.User) {
				require.Nil(t, th.App.DemoteUserToGuest(th.Context, user))
				deleteReevaluationJobs(t, th)
				guest, appErr := th.App.GetUser(th.Context, user.Id)
				require.Nil(t, appErr)
				require.Nil(t, th.App.PromoteGuestToUser(admin, guest, th.SystemAdminUser.Id))
			}},
			{name: "email", change: func(t *testing.T, user *model.User) {
				user.Email = "changed-" + model.NewId() + "@example.com"
				_, appErr := th.App.UpdateUser(admin, user, false)
				require.Nil(t, appErr)
			}},
			{name: "verified email", change: func(t *testing.T, user *model.User) {
				require.Nil(t, th.App.VerifyUserEmail(admin, user.Id, user.Email))
			}},
			{name: "joined a group", change: func(t *testing.T, user *model.User) {
				_, appErr := th.App.UpsertGroupMember(group.Id, user.Id)
				require.Nil(t, appErr)
			}},
			{name: "left a group", change: func(t *testing.T, user *model.User) {
				_, appErr := th.App.UpsertGroupMembers(group.Id, []string{user.Id})
				require.Nil(t, appErr)
				_, appErr = th.App.DeleteGroupMembers(group.Id, []string{user.Id})
				require.Nil(t, appErr)
				_, appErr = th.App.UpsertGroupMember(group.Id, user.Id)
				require.Nil(t, appErr)
				deleteReevaluationJobs(t, th)
				_, appErr = th.App.DeleteGroupMember(group.Id, user.Id)
				require.Nil(t, appErr)
			}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				user := th.CreateUser(t)
				require.Eventually(t, func() bool { return len(th.App.Srv().sessionReevaluations.take()) == 0 }, time.Second, 10*time.Millisecond)
				deleteReevaluationJobs(t, th)
				tc.change(t, user)
				job := jobFor(t, user.Id)
				assert.NotEqual(t, "", job.Id)
			})
		}
	})

	t.Run("a change to a person's attributes re-evaluates them; a field deleted for everyone re-evaluates everyone", func(t *testing.T) {
		user := th.CreateUser(t)
		deleteReevaluationJobs(t, th)
		th.App.cpaValueChanged(admin, properties.ValueAuditEvent{Action: properties.ValueAuditActionBoundsRefused, TargetType: model.PropertyFieldObjectTypeUser, TargetID: user.Id})
		th.App.cpaValueChanged(admin, properties.ValueAuditEvent{Action: properties.ValueAuditActionUpsert, TargetType: model.PropertyFieldObjectTypeUser, TargetID: user.Id})
		job := jobFor(t, user.Id)
		assert.Equal(t, user.Id, job.Data[reevaluationUserIDs], "a refused write changes nothing")

		deleteReevaluationJobs(t, th)
		th.App.cpaValueChanged(admin, properties.ValueAuditEvent{Action: properties.ValueAuditActionDeleteForField, FieldID: model.NewId()})
		jobs := reevaluationJobs(t, th)
		require.Len(t, jobs, 1)
		assert.Empty(t, jobs[0].Data[reevaluationUserIDs])
	})

	t.Run("changes close together are gathered into jobs of up to a hundred people", func(t *testing.T) {
		deleteReevaluationJobs(t, th)
		th.App.Srv().sessionReevaluations.delay = 200 * time.Millisecond
		t.Cleanup(func() { th.App.Srv().sessionReevaluations.delay = 10 * time.Millisecond })
		ids := make([]string, 150)
		for i := range ids {
			ids[i] = model.NewId()
			th.App.requestUserSessionReevaluation(th.Context, ids[i])
		}
		th.App.requestUserSessionReevaluation(th.Context, ids[0])
		th.App.requestUserSessionReevaluation(th.Context, "")

		var jobs []*model.Job
		require.Eventually(t, func() bool {
			jobs = reevaluationJobs(t, th)
			return len(jobs) == 2
		}, 5*time.Second, 20*time.Millisecond)
		var named []string
		for _, job := range jobs {
			named = append(named, strings.Split(job.Data[reevaluationUserIDs], ",")...)
		}
		assert.ElementsMatch(t, ids, named)
	})

	t.Run("nothing is asked for with the flag off or without the evaluator", func(t *testing.T) {
		deleteReevaluationJobs(t, th)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		th.App.requestSessionReevaluation(admin, nil)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		th.App.Srv().AuthenticationPolicy = nil
		th.App.requestSessionReevaluation(admin, nil)
		th.App.Srv().AuthenticationPolicy = checker
		assert.Empty(t, reevaluationJobs(t, th))
	})

	t.Run("what is still gathered at shutdown is dropped", func(t *testing.T) {
		queue := &reevaluationQueue{delay: time.Hour}
		flushed := false
		queue.add("", []string{model.NewId()}, func() { flushed = true })
		queue.stop()
		queue.add("", []string{model.NewId()}, func() { flushed = true })
		assert.Empty(t, queue.take())
		assert.False(t, flushed)
	})
}

func TestLegacySessionKeepsTodaysMfaCheck(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableMultifactorAuthentication = true
		*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
	})
	t.Cleanup(func() {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })
	})
	setupAuthenticationPolicies(t, th)
	th.App.Srv().SetLicense(model.NewTestLicense("mfa"))

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnforceMultifactorAuthentication = true })
	require.True(t, *th.App.Config().ServiceSettings.EnforceMultifactorAuthentication)
	require.False(t, *th.App.Srv().platform.StoredConfig().ServiceSettings.EnforceMultifactorAuthentication, "the MFA page saved to the database copy")

	user := th.CreateUser(t)
	legacy := &model.Session{Id: model.NewId(), UserId: user.Id, Props: model.StringMap{}}
	rctx := th.Context.WithSession(legacy).WithPath("/api/v4/channels")
	appErr := th.App.MFARequired(rctx, http.MethodGet)
	require.NotNil(t, appErr, "a session from before Release 1A is held to the MFA page as saved")
	assert.Equal(t, "api.context.mfa_required.app_error", appErr.Id)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnforceMultifactorAuthentication = false })
	assert.Nil(t, th.App.MFARequired(rctx, http.MethodGet))
}

func TestStampRecordsSignInFacts(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	custom := createAppTestPolicy(t, th, "Admins")
	checker.decide(decidedBy(custom.Id, nil), nil)
	user, _ := passwordUser(t, th)

	r := signInTestRequest(firefoxUserAgent, "192.0.2.7")
	session, appErr := th.App.DoLogin(signInRequestContext(th), httptest.NewRecorder(), r, user, model.LoginOptions{SignIn: PasswordSignInRecord(user, false)})
	require.Nil(t, appErr)

	assert.Equal(t, "192.0.2.7", session.Props[model.SessionPropSignInIPAddress])
	assert.Equal(t, model.SignInClientWeb, session.Props[model.SessionPropSignInClient])
	assert.Equal(t, "Firefox", session.Props[model.SessionPropSignInBrowser])
}
