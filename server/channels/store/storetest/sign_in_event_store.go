// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestSignInEventStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("SaveAndSearch", func(t *testing.T) { testSignInEventSaveAndSearch(t, ss) })
	t.Run("SaveInvalid", func(t *testing.T) { testSignInEventSaveInvalid(t, ss) })
	t.Run("SearchFilters", func(t *testing.T) { testSignInEventSearchFilters(t, ss) })
	t.Run("SearchPages", func(t *testing.T) { testSignInEventSearchPages(t, ss) })
	t.Run("CountRepeat", func(t *testing.T) { testSignInEventCountRepeat(t, ss) })
	t.Run("PermanentDeleteByUser", func(t *testing.T) { testSignInEventPermanentDeleteByUser(t, ss) })
	t.Run("DeleteOlderThan", func(t *testing.T) { testSignInEventDeleteOlderThan(t, ss) })
	t.Run("Errors", func(t *testing.T) { testSignInEventErrors(t, ss, s) })
}

func newTestSignInEvent(userID, result string, createAt int64) *model.SignInEvent {
	return &model.SignInEvent{
		CreateAt:       createAt,
		EventType:      model.SignInEventTypeSignIn,
		Result:         result,
		UserId:         userID,
		CredentialType: model.SignInCredentialPassword,
		ClientType:     model.SignInClientWeb,
		UserAgent:      "Mozilla/5.0",
		IpAddress:      "192.0.2.1",
	}
}

func searchSignInEvents(t *testing.T, ss store.Store, filter model.SignInEventFilter) []*model.SignInEvent {
	t.Helper()
	events, err := ss.SignInEvent().Search(&filter)
	require.NoError(t, err)
	return events
}

func testSignInEventSaveAndSearch(t *testing.T, ss store.Store) {
	userID := model.NewId()
	event := newTestSignInEvent(userID, model.SignInResultSuccess, 0)
	event.SessionId = model.NewId()
	event.ProviderId = "provider"
	event.MfaMethod = model.SignInMfaTOTP
	event.IdTokenCheck = model.IdTokenCheckVerified
	event.PolicyId = model.NewId()
	event.ReportOnly = []model.SignInReportOnlyEntry{{PolicyId: model.NewId(), Result: model.SignInResultRefused, Reason: "mfa_required"}}

	saved, err := ss.SignInEvent().Save(event)
	require.NoError(t, err)
	require.True(t, model.IsValidId(saved.Id))
	require.NotZero(t, saved.CreateAt)
	assert.Equal(t, saved.CreateAt, saved.LastAt)
	assert.Equal(t, 1, saved.Count)

	events := searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID})
	require.Len(t, events, 1)
	assert.Equal(t, saved, events[0])

	plain := newTestSignInEvent(userID, model.SignInResultSuccess, saved.CreateAt+1)
	_, err = ss.SignInEvent().Save(plain)
	require.NoError(t, err)
	events = searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID})
	require.Len(t, events, 2)
	assert.Equal(t, plain.Id, events[0].Id, "newest first")
	assert.Nil(t, events[0].ReportOnly)
}

func testSignInEventSaveInvalid(t *testing.T, ss store.Store) {
	event := newTestSignInEvent("not-an-id", model.SignInResultSuccess, 0)
	_, err := ss.SignInEvent().Save(event)
	require.Error(t, err)
}

func testSignInEventSearchFilters(t *testing.T, ss store.Store) {
	userID := model.NewId()
	policyID := model.NewId()
	base := model.GetMillis()

	success := newTestSignInEvent(userID, model.SignInResultSuccess, base)
	success.ProviderId = "gitlab"
	success.IdTokenCheck = model.IdTokenCheckFailed
	refused := newTestSignInEvent(userID, model.SignInResultRefused, base+10)
	refused.PolicyId = policyID
	for _, event := range []*model.SignInEvent{success, refused} {
		_, err := ss.SignInEvent().Save(event)
		require.NoError(t, err)
	}

	for name, tc := range map[string]struct {
		filter model.SignInEventFilter
		want   []string
	}{
		"user":           {model.SignInEventFilter{UserId: userID}, []string{refused.Id, success.Id}},
		"result":         {model.SignInEventFilter{UserId: userID, Result: model.SignInResultRefused}, []string{refused.Id}},
		"event type":     {model.SignInEventFilter{UserId: userID, EventType: model.SignInEventTypeSignIn}, []string{refused.Id, success.Id}},
		"policy":         {model.SignInEventFilter{PolicyId: policyID}, []string{refused.Id}},
		"provider":       {model.SignInEventFilter{UserId: userID, ProviderId: "gitlab"}, []string{success.Id}},
		"id token check": {model.SignInEventFilter{UserId: userID, IdTokenCheck: model.IdTokenCheckFailed}, []string{success.Id}},
		"since":          {model.SignInEventFilter{UserId: userID, Since: base + 10}, []string{refused.Id}},
		"until":          {model.SignInEventFilter{UserId: userID, Until: base + 10}, []string{success.Id}},
		"no match":       {model.SignInEventFilter{UserId: model.NewId()}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			ids := []string{}
			for _, event := range searchSignInEvents(t, ss, tc.filter) {
				ids = append(ids, event.Id)
			}
			assert.Equal(t, tc.want, ids)
		})
	}
}

func testSignInEventSearchPages(t *testing.T, ss store.Store) {
	userID := model.NewId()
	base := model.GetMillis()
	for i := range 5 {
		_, err := ss.SignInEvent().Save(newTestSignInEvent(userID, model.SignInResultSuccess, base+int64(i)))
		require.NoError(t, err)
	}

	first := searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID, PerPage: 2})
	second := searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID, Page: 1, PerPage: 2})
	last := searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID, Page: 2, PerPage: 2})
	require.Len(t, first, 2)
	require.Len(t, second, 2)
	require.Len(t, last, 1)
	assert.Equal(t, base+4, first[0].CreateAt)
	assert.Equal(t, base+2, second[0].CreateAt)
	assert.Equal(t, base, last[0].CreateAt)

	assert.Len(t, searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID, PerPage: model.SignInEventsPerPageMax + 1}), 5)
	assert.Len(t, searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID, Page: -1}), 5)
}

func testSignInEventCountRepeat(t *testing.T, ss store.Store) {
	ip := "198.51.100." + model.NewId()[:3]
	base := model.GetMillis()

	counted, err := ss.SignInEvent().CountRepeat(model.SignInEventUnknownAccount, ip, "bad_password", base, base)
	require.NoError(t, err)
	assert.False(t, counted, "no row to count into")

	older := newTestSignInEvent(model.SignInEventUnknownAccount, model.SignInResultRefused, base-1000)
	older.IpAddress = ip
	older.Reason = "bad_password"
	userID := model.NewId()
	newer := newTestSignInEvent(userID, model.SignInResultRefused, base)
	newer.IpAddress = ip
	newer.Reason = "bad_password"
	success := newTestSignInEvent(userID, model.SignInResultSuccess, base+5)
	success.IpAddress = ip
	success.Reason = "bad_password"
	for _, event := range []*model.SignInEvent{older, newer, success} {
		_, err = ss.SignInEvent().Save(event)
		require.NoError(t, err)
	}

	counted, err = ss.SignInEvent().CountRepeat(userID, ip, "bad_password", base-2000, base+50)
	require.NoError(t, err)
	require.True(t, counted)
	counted, err = ss.SignInEvent().CountRepeat(userID, ip, "bad_password", base-2000, base+20)
	require.NoError(t, err)
	require.True(t, counted)

	byID := map[string]*model.SignInEvent{}
	for _, event := range searchSignInEvents(t, ss, model.SignInEventFilter{Since: base - 1000}) {
		byID[event.Id] = event
	}
	require.Contains(t, byID, newer.Id)
	assert.Equal(t, 3, byID[newer.Id].Count, "the newest refused row takes the repeats")
	assert.Equal(t, base+50, byID[newer.Id].LastAt, "LastAt never moves back")
	assert.Equal(t, 1, byID[older.Id].Count)
	assert.Equal(t, 1, byID[success.Id].Count)

	for name, tc := range map[string]struct {
		userID, ip, reason string
		since              int64
	}{
		"other account": {model.NewId(), ip, "bad_password", base - 2000},
		"other address": {userID, "203.0.113.9", "bad_password", base - 2000},
		"other reason":  {userID, ip, "locked", base - 2000},
		"window passed": {userID, ip, "bad_password", base + 100},
	} {
		t.Run(name, func(t *testing.T) {
			counted, err := ss.SignInEvent().CountRepeat(tc.userID, tc.ip, tc.reason, tc.since, base+200)
			require.NoError(t, err)
			assert.False(t, counted)
		})
	}
}

func testSignInEventPermanentDeleteByUser(t *testing.T, ss store.Store) {
	userID := model.NewId()
	otherID := model.NewId()
	for _, id := range []string{userID, userID, otherID} {
		_, err := ss.SignInEvent().Save(newTestSignInEvent(id, model.SignInResultSuccess, 0))
		require.NoError(t, err)
	}

	deleted, err := ss.SignInEvent().PermanentDeleteByUser(userID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted)
	assert.Empty(t, searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID}))
	assert.Len(t, searchSignInEvents(t, ss, model.SignInEventFilter{UserId: otherID}), 1)
}

func testSignInEventDeleteOlderThan(t *testing.T, ss store.Store) {
	userID := model.NewId()
	for _, createAt := range []int64{1000, 2000, 3000, 4000} {
		_, err := ss.SignInEvent().Save(newTestSignInEvent(userID, model.SignInResultSuccess, createAt))
		require.NoError(t, err)
	}

	deleted, err := ss.SignInEvent().DeleteOlderThan(3500, 2)
	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted, "a batch stops at the limit")
	deleted, err = ss.SignInEvent().DeleteOlderThan(3500, 2)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)

	left := searchSignInEvents(t, ss, model.SignInEventFilter{UserId: userID})
	require.Len(t, left, 1)
	assert.Equal(t, int64(4000), left[0].CreateAt)
}

// Postgres refuses NUL bytes in text and a negative LIMIT, which reaches every
// database error path.
func testSignInEventErrors(t *testing.T, ss store.Store, s SqlStore) {
	event := newTestSignInEvent(model.NewId(), model.SignInResultSuccess, 0)
	event.UserAgent = "bad\x00agent"
	_, err := ss.SignInEvent().Save(event)
	require.Error(t, err)

	_, err = ss.SignInEvent().CountRepeat("user", "bad\x00address", "reason", 0, 1)
	require.Error(t, err)

	_, err = ss.SignInEvent().Search(&model.SignInEventFilter{UserId: "bad\x00id"})
	require.Error(t, err)

	_, err = ss.SignInEvent().PermanentDeleteByUser("bad\x00id")
	require.Error(t, err)

	_, err = ss.SignInEvent().DeleteOlderThan(1, -1)
	require.Error(t, err)

	userID := model.NewId()
	_, err = s.GetMaster().Exec(`INSERT INTO SignInEvents (Id, CreateAt, LastAt, EventType, Result, UserId, ReportOnly)
		VALUES ($1, 1, 1, 'sign_in', 'success', $2, '{"not": "a list"}')`, model.NewId(), userID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanupErr := ss.SignInEvent().PermanentDeleteByUser(userID)
		require.NoError(t, cleanupErr)
	})
	_, err = ss.SignInEvent().Search(&model.SignInEventFilter{UserId: userID})
	require.Error(t, err)
}
