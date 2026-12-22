// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestPendingSignInStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("SaveAndGet", func(t *testing.T) { testPendingSignInSaveAndGet(t, ss) })
	t.Run("SaveInvalid", func(t *testing.T) { testPendingSignInSaveInvalid(t, ss) })
	t.Run("Expiry", func(t *testing.T) { testPendingSignInExpiry(t, ss) })
	t.Run("ConsumeOnce", func(t *testing.T) { testPendingSignInConsumeOnce(t, ss) })
	t.Run("ConcurrentConsume", func(t *testing.T) { testPendingSignInConcurrentConsume(t, ss) })
	t.Run("CountAttempt", func(t *testing.T) { testPendingSignInCountAttempt(t, ss) })
	t.Run("DeleteExpired", func(t *testing.T) { testPendingSignInDeleteExpired(t, ss) })
	t.Run("Errors", func(t *testing.T) { testPendingSignInErrors(t, ss, s) })
}

func newTestPendingSignIn(createAt int64) *model.PendingSignIn {
	return &model.PendingSignIn{
		Id:     model.PendingSignInDigest(model.NewRandomString(32)),
		UserId: model.NewId(),
		SignInRecord: model.SignInRecord{
			ProviderId:     model.SignInProviderSaml,
			CredentialType: model.SignInCredentialSSO,
			MfaMethod:      model.SignInMfaNone,
		},
		Purpose:   model.PendingSignInPurposeSecondStep,
		Resume:    model.PendingSignInResume{Flow: model.PendingSignInFlowWeb, RedirectURL: "http://localhost:8065/team", IsSaml: true},
		CreateAt:  createAt,
		ExpiresAt: createAt + model.PendingSignInLifetime.Milliseconds(),
	}
}

func testPendingSignInSaveAndGet(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	pending := newTestPendingSignIn(now)
	pending.Resume = model.PendingSignInResume{
		Flow:              model.PendingSignInFlowDesktop,
		DesktopRedirectTo: "/team/channels/town-square",
		IsDesktopDev:      true,
	}
	pending.Binding = model.PendingSignInDigest("client-token")
	pending.SignInRecord.ProviderSessionId = "session-index"
	require.NoError(t, ss.PendingSignIn().Save(pending))

	got, err := ss.PendingSignIn().Get(pending.Id, now)
	require.NoError(t, err)
	assert.Equal(t, pending, got)

	err = ss.PendingSignIn().Save(pending)
	require.Error(t, err, "an id is used once")
}

func testPendingSignInSaveInvalid(t *testing.T, ss store.Store) {
	for name, change := range map[string]func(*model.PendingSignIn){
		"raw token as id":         func(p *model.PendingSignIn) { p.Id = model.NewRandomString(32) },
		"bad user id":             func(p *model.PendingSignIn) { p.UserId = "user" },
		"unknown purpose":         func(p *model.PendingSignIn) { p.Purpose = "anything" },
		"no sign-in record":       func(p *model.PendingSignIn) { p.SignInRecord = model.SignInRecord{} },
		"unknown flow":            func(p *model.PendingSignIn) { p.Resume.Flow = "other" },
		"desktop without binding": func(p *model.PendingSignIn) { p.Resume.Flow = model.PendingSignInFlowDesktop },
		"binding without desktop": func(p *model.PendingSignIn) { p.Binding = model.PendingSignInDigest("token") },
		"raw binding": func(p *model.PendingSignIn) {
			p.Resume.Flow = model.PendingSignInFlowDesktop
			p.Binding = "client-token"
		},
		"no expiry": func(p *model.PendingSignIn) { p.ExpiresAt = p.CreateAt },
	} {
		t.Run(name, func(t *testing.T) {
			pending := newTestPendingSignIn(model.GetMillis())
			change(pending)
			err := ss.PendingSignIn().Save(pending)
			require.Error(t, err)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
		})
	}
}

func testPendingSignInExpiry(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	pending := newTestPendingSignIn(now)
	require.NoError(t, ss.PendingSignIn().Save(pending))

	_, err := ss.PendingSignIn().Get(pending.Id, pending.ExpiresAt)
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, err, &nfErr)

	_, err = ss.PendingSignIn().Consume(pending.Id, pending.ExpiresAt)
	require.ErrorAs(t, err, &nfErr)

	got, err := ss.PendingSignIn().Get(pending.Id, pending.ExpiresAt-1)
	require.NoError(t, err)
	assert.Equal(t, pending.Id, got.Id)
}

func testPendingSignInConsumeOnce(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	pending := newTestPendingSignIn(now)
	require.NoError(t, ss.PendingSignIn().Save(pending))

	got, err := ss.PendingSignIn().Consume(pending.Id, now)
	require.NoError(t, err)
	assert.Equal(t, pending, got)

	var nfErr *store.ErrNotFound
	_, err = ss.PendingSignIn().Consume(pending.Id, now)
	require.ErrorAs(t, err, &nfErr)
	_, err = ss.PendingSignIn().Get(pending.Id, now)
	require.ErrorAs(t, err, &nfErr)
}

func testPendingSignInConcurrentConsume(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	pending := newTestPendingSignIn(now)
	require.NoError(t, ss.PendingSignIn().Save(pending))

	const callers = 8
	var wg sync.WaitGroup
	results := make([]error, callers)
	for i := range callers {
		wg.Go(func() {
			_, results[i] = ss.PendingSignIn().Consume(pending.Id, now)
		})
	}
	wg.Wait()

	consumed := 0
	for _, err := range results {
		if err == nil {
			consumed++
			continue
		}
		var nfErr *store.ErrNotFound
		assert.ErrorAs(t, err, &nfErr)
	}
	assert.Equal(t, 1, consumed)
}

func testPendingSignInCountAttempt(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	pending := newTestPendingSignIn(now)
	require.NoError(t, ss.PendingSignIn().Save(pending))

	for attempt := 1; attempt <= model.PendingSignInMaxAttempts; attempt++ {
		counted, err := ss.PendingSignIn().CountAttempt(pending.Id, model.PendingSignInMaxAttempts)
		require.NoError(t, err)
		require.True(t, counted)
		got, err := ss.PendingSignIn().Get(pending.Id, now)
		require.NoError(t, err)
		require.Equal(t, attempt, got.Attempts)
	}

	counted, err := ss.PendingSignIn().CountAttempt(pending.Id, model.PendingSignInMaxAttempts)
	require.NoError(t, err)
	assert.False(t, counted, "no attempt is left")
	counted, err = ss.PendingSignIn().CountAttempt("missing", model.PendingSignInMaxAttempts)
	require.NoError(t, err)
	assert.False(t, counted)

	concurrent := newTestPendingSignIn(now)
	require.NoError(t, ss.PendingSignIn().Save(concurrent))
	var wg sync.WaitGroup
	var claimed atomic.Int32
	for range 4 * model.PendingSignInMaxAttempts {
		wg.Go(func() {
			ok, countErr := ss.PendingSignIn().CountAttempt(concurrent.Id, model.PendingSignInMaxAttempts)
			assert.NoError(t, countErr)
			if ok {
				claimed.Add(1)
			}
		})
	}
	wg.Wait()
	assert.EqualValues(t, model.PendingSignInMaxAttempts, claimed.Load())
}

func testPendingSignInDeleteExpired(t *testing.T, ss store.Store) {
	// Far in the future, so rows other tests left behind do not count.
	now := model.GetMillis() + 1000*model.PendingSignInLifetime.Milliseconds()
	expired := make([]*model.PendingSignIn, 3)
	for i := range expired {
		expired[i] = newTestPendingSignIn(now - 2*model.PendingSignInLifetime.Milliseconds())
		require.NoError(t, ss.PendingSignIn().Save(expired[i]))
	}
	live := newTestPendingSignIn(now)
	require.NoError(t, ss.PendingSignIn().Save(live))

	var total int64
	for {
		deleted, err := ss.PendingSignIn().DeleteExpired(now, 2)
		require.NoError(t, err)
		require.LessOrEqual(t, deleted, int64(2))
		if deleted == 0 {
			break
		}
		total += deleted
	}
	assert.GreaterOrEqual(t, total, int64(len(expired)))

	var nfErr *store.ErrNotFound
	for _, p := range expired {
		_, err := ss.PendingSignIn().Get(p.Id, p.CreateAt)
		require.ErrorAs(t, err, &nfErr)
	}
	_, err := ss.PendingSignIn().Get(live.Id, now)
	require.NoError(t, err)
}

func testPendingSignInErrors(t *testing.T, ss store.Store, s SqlStore) {
	pending := newTestPendingSignIn(model.GetMillis())
	pending.Resume.RedirectURL = "bad\x00url"
	require.Error(t, ss.PendingSignIn().Save(pending))

	_, err := ss.PendingSignIn().Get("bad\x00id", 0)
	require.Error(t, err)
	_, err = ss.PendingSignIn().Consume("bad\x00id", 0)
	require.Error(t, err)
	_, err = ss.PendingSignIn().CountAttempt("bad\x00id", 1)
	require.Error(t, err)
	_, err = ss.PendingSignIn().DeleteExpired(1, -1)
	require.Error(t, err)

	id := model.PendingSignInDigest(model.NewRandomString(32))
	_, err = s.GetMaster().Exec(`INSERT INTO PendingSignIns (Id, UserId, SignInRecord, Purpose, Resume, CreateAt, ExpiresAt)
		VALUES ($1, $2, '["not", "a record"]', 'second_step', '{}', 1, $3)`, id, model.NewId(), model.GetMillis()+60000)
	require.NoError(t, err)
	_, err = ss.PendingSignIn().Get(id, model.GetMillis())
	require.Error(t, err)
	_, err = ss.PendingSignIn().Consume(id, model.GetMillis())
	require.Error(t, err)

	id = model.PendingSignInDigest(model.NewRandomString(32))
	_, err = s.GetMaster().Exec(`INSERT INTO PendingSignIns (Id, UserId, SignInRecord, Purpose, Resume, CreateAt, ExpiresAt)
		VALUES ($1, $2, '{}', 'second_step', '[]', 1, $3)`, id, model.NewId(), model.GetMillis()+60000)
	require.NoError(t, err)
	_, err = ss.PendingSignIn().Get(id, model.GetMillis())
	require.Error(t, err)
}
