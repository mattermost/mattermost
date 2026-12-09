// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestEmergencySetupLinkStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("SaveReplacesUnredeemed", func(t *testing.T) { testEmergencySetupLinkSaveReplacesUnredeemed(t, ss) })
	t.Run("SaveInvalid", func(t *testing.T) { testEmergencySetupLinkSaveInvalid(t, ss) })
	t.Run("RedeemOnce", func(t *testing.T) { testEmergencySetupLinkRedeemOnce(t, ss) })
	t.Run("ConcurrentRedeem", func(t *testing.T) { testEmergencySetupLinkConcurrentRedeem(t, ss) })
	t.Run("Expiry", func(t *testing.T) { testEmergencySetupLinkExpiry(t, ss) })
	t.Run("Complete", func(t *testing.T) { testEmergencySetupLinkComplete(t, ss) })
	t.Run("DeleteExpired", func(t *testing.T) { testEmergencySetupLinkDeleteExpired(t, ss) })
	t.Run("Errors", func(t *testing.T) { testEmergencySetupLinkErrors(t, ss) })
}

func newTestEmergencySetupLink(userID string, createAt int64) *model.EmergencySetupLink {
	return &model.EmergencySetupLink{
		Id:        model.PendingSignInDigest(model.NewRandomString(32)),
		UserId:    userID,
		IssuedBy:  model.NewId(),
		CreateAt:  createAt,
		ExpiresAt: createAt + model.EmergencySetupLinkLifetime.Milliseconds(),
	}
}

func redeemTestEmergencySetupLink(ss store.Store, link *model.EmergencySetupLink, now int64) (*model.EmergencySetupLink, string, error) {
	confirm := model.PendingSignInDigest(model.NewRandomString(32))
	redeemed, err := ss.EmergencySetupLink().Redeem(link.Id, now, confirm, now+model.EmergencySetupConfirmLifetime.Milliseconds())
	return redeemed, confirm, err
}

func testEmergencySetupLinkSaveReplacesUnredeemed(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	userID := model.NewId()
	redeemed := newTestEmergencySetupLink(userID, now)
	require.NoError(t, ss.EmergencySetupLink().Save(redeemed))
	_, _, err := redeemTestEmergencySetupLink(ss, redeemed, now)
	require.NoError(t, err)

	first := newTestEmergencySetupLink(userID, now)
	require.NoError(t, ss.EmergencySetupLink().Save(first))
	other := newTestEmergencySetupLink(model.NewId(), now)
	require.NoError(t, ss.EmergencySetupLink().Save(other))
	second := newTestEmergencySetupLink(userID, now)
	require.NoError(t, ss.EmergencySetupLink().Save(second))

	var nfErr *store.ErrNotFound
	_, _, err = redeemTestEmergencySetupLink(ss, first, now)
	require.ErrorAs(t, err, &nfErr, "a new link replaces the one not redeemed")
	_, _, err = redeemTestEmergencySetupLink(ss, other, now)
	require.NoError(t, err, "another account's link stays")
	got, confirm, err := redeemTestEmergencySetupLink(ss, second, now+1)
	require.NoError(t, err)
	assert.Equal(t, second.UserId, got.UserId)
	assert.Equal(t, second.IssuedBy, got.IssuedBy)
	assert.Equal(t, now+1, got.UsedAt)
	assert.Equal(t, confirm, got.ConfirmDigest)
}

func testEmergencySetupLinkSaveInvalid(t *testing.T, ss store.Store) {
	link := newTestEmergencySetupLink(model.NewId(), model.GetMillis())
	link.Id = "short"
	require.Error(t, ss.EmergencySetupLink().Save(link))

	link = newTestEmergencySetupLink("not-an-id", model.GetMillis())
	require.Error(t, ss.EmergencySetupLink().Save(link))

	link = newTestEmergencySetupLink(model.NewId(), model.GetMillis())
	link.ExpiresAt = link.CreateAt + model.EmergencySetupLinkLifetime.Milliseconds() + 1
	require.Error(t, ss.EmergencySetupLink().Save(link), "a link never lasts longer than its lifetime")
}

func testEmergencySetupLinkRedeemOnce(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	link := newTestEmergencySetupLink(model.NewId(), now)
	require.NoError(t, ss.EmergencySetupLink().Save(link))

	_, _, err := redeemTestEmergencySetupLink(ss, link, now)
	require.NoError(t, err)
	_, _, err = redeemTestEmergencySetupLink(ss, link, now)
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, err, &nfErr, "a link works once")
}

func testEmergencySetupLinkConcurrentRedeem(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	link := newTestEmergencySetupLink(model.NewId(), now)
	require.NoError(t, ss.EmergencySetupLink().Save(link))

	const workers = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	redeemed := 0
	for range workers {
		wg.Go(func() {
			if _, _, err := redeemTestEmergencySetupLink(ss, link, now); err == nil {
				mu.Lock()
				redeemed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	assert.Equal(t, 1, redeemed)
}

func testEmergencySetupLinkExpiry(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	link := newTestEmergencySetupLink(model.NewId(), now)
	require.NoError(t, ss.EmergencySetupLink().Save(link))

	_, _, err := redeemTestEmergencySetupLink(ss, link, link.ExpiresAt)
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, err, &nfErr, "an expired link is not found")

	redeemed, confirm, err := redeemTestEmergencySetupLink(ss, link, now)
	require.NoError(t, err)
	_, err = ss.EmergencySetupLink().GetByConfirmDigest(confirm, redeemed.ConfirmExpiresAt)
	require.ErrorAs(t, err, &nfErr, "an expired confirmation is not found")
	got, err := ss.EmergencySetupLink().GetByConfirmDigest(confirm, now)
	require.NoError(t, err)
	assert.Equal(t, link.Id, got.Id)
	_, err = ss.EmergencySetupLink().GetByConfirmDigest("", now)
	require.ErrorAs(t, err, &nfErr)
}

func testEmergencySetupLinkComplete(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	link := newTestEmergencySetupLink(model.NewId(), now)
	require.NoError(t, ss.EmergencySetupLink().Save(link))
	_, confirm, err := redeemTestEmergencySetupLink(ss, link, now)
	require.NoError(t, err)

	var nfErr *store.ErrNotFound
	require.ErrorAs(t, ss.EmergencySetupLink().Complete(link.Id, "other"), &nfErr)
	require.NoError(t, ss.EmergencySetupLink().Complete(link.Id, confirm))
	require.ErrorAs(t, ss.EmergencySetupLink().Complete(link.Id, confirm), &nfErr, "a confirmation works once")
	require.ErrorAs(t, ss.EmergencySetupLink().Complete(link.Id, ""), &nfErr)
	_, err = ss.EmergencySetupLink().GetByConfirmDigest(confirm, now)
	require.ErrorAs(t, err, &nfErr)
}

func testEmergencySetupLinkDeleteExpired(t *testing.T, ss store.Store) {
	now := model.GetMillis()
	old := now - 2*model.EmergencySetupLinkLifetime.Milliseconds()
	expired := make([]*model.EmergencySetupLink, 3)
	for i := range expired {
		expired[i] = newTestEmergencySetupLink(model.NewId(), old)
		require.NoError(t, ss.EmergencySetupLink().Save(expired[i]))
	}
	confirming := newTestEmergencySetupLink(model.NewId(), old)
	require.NoError(t, ss.EmergencySetupLink().Save(confirming))
	_, confirm, err := redeemTestEmergencySetupLink(ss, confirming, now-1)
	require.Error(t, err, "the link expired before it was redeemed")
	redeemedAt := old + 1
	_, err = ss.EmergencySetupLink().Redeem(confirming.Id, redeemedAt, confirm, now+model.EmergencySetupConfirmLifetime.Milliseconds())
	require.NoError(t, err)
	live := newTestEmergencySetupLink(model.NewId(), now)
	require.NoError(t, ss.EmergencySetupLink().Save(live))

	var total int64
	for {
		deleted, deleteErr := ss.EmergencySetupLink().DeleteExpired(now, 2)
		require.NoError(t, deleteErr)
		require.LessOrEqual(t, deleted, int64(2))
		if deleted == 0 {
			break
		}
		total += deleted
	}
	assert.GreaterOrEqual(t, total, int64(len(expired)))

	var nfErr *store.ErrNotFound
	for _, link := range expired {
		_, _, err = redeemTestEmergencySetupLink(ss, link, link.CreateAt)
		require.ErrorAs(t, err, &nfErr)
	}
	_, err = ss.EmergencySetupLink().GetByConfirmDigest(confirm, now)
	require.NoError(t, err, "a confirmation still running is kept")
	_, _, err = redeemTestEmergencySetupLink(ss, live, now)
	require.NoError(t, err)
}

func testEmergencySetupLinkErrors(t *testing.T, ss store.Store) {
	link := newTestEmergencySetupLink(model.NewId(), model.GetMillis())
	link.Id = model.PendingSignInDigest("x")[:63] + "\x00"
	require.Error(t, ss.EmergencySetupLink().Save(link))

	_, err := ss.EmergencySetupLink().Redeem("bad\x00id", 0, "", 0)
	require.Error(t, err)
	_, err = ss.EmergencySetupLink().GetByConfirmDigest("bad\x00digest", 0)
	require.Error(t, err)
	require.Error(t, ss.EmergencySetupLink().Complete("bad\x00id", "digest"))
	_, err = ss.EmergencySetupLink().DeleteExpired(1, -1)
	require.Error(t, err)
}
