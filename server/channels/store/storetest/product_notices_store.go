// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestProductNoticesStore(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("TestAddViewed", func(t *testing.T) { testAddViewed(t, rctx, ss) })
	t.Run("TestUpdateViewed", func(t *testing.T) { testUpdateViewed(t, rctx, ss) })
	t.Run("TestClearOld", func(t *testing.T) { testClearOld(t, rctx, ss) })
	t.Run("TestConcurrentViewSameUser", func(t *testing.T) { testConcurrentViewSameUser(t, rctx, ss) })
}

func testAddViewed(t *testing.T, rctx request.CTX, ss store.Store) {
	notices := []string{"noticeA", "noticeB"}
	defer ss.ProductNotices().Clear(notices)

	err := ss.ProductNotices().View("testuser", notices)
	require.NoError(t, err)
	err = ss.ProductNotices().View("testuser2", notices)
	require.NoError(t, err)

	res, err := ss.ProductNotices().GetViews("testuser")
	require.NoError(t, err)
	require.Len(t, res, 2)
}

func testUpdateViewed(t *testing.T, rctx request.CTX, ss store.Store) {
	noticesA := []string{"noticeA", "noticeB"}
	noticesB := []string{"noticeB", "noticeC"}
	defer ss.ProductNotices().Clear(noticesA)
	defer ss.ProductNotices().Clear(noticesB)
	// mark two notices
	err := ss.ProductNotices().View("testuser", noticesA)
	require.NoError(t, err)
	// mark one old and one new
	err = ss.ProductNotices().View("testuser", noticesB)
	require.NoError(t, err)

	res, err := ss.ProductNotices().GetViews("testuser")
	require.NoError(t, err)
	require.Len(t, res, 3)

	// make sure that one B has two views
	require.Equal(t, res[0].Viewed, int32(1))
	require.Equal(t, res[1].Viewed, int32(2))
	require.Equal(t, res[2].Viewed, int32(1))

	// make sure that B's timestamp was updated
	require.GreaterOrEqual(t, res[1].Timestamp, res[0].Timestamp)
}

func testClearOld(t *testing.T, rctx request.CTX, ss store.Store) {
	noticesA := []string{"noticeA", "noticeB"}
	defer ss.ProductNotices().Clear(noticesA)
	// mark two notices
	err := ss.ProductNotices().View("testuser", noticesA)
	require.NoError(t, err)

	err = ss.ProductNotices().ClearOldNotices(model.ProductNotices{
		{
			ID: "noticeA",
		},
		{
			ID: "noticeC",
		},
	})
	require.NoError(t, err)
	res, err := ss.ProductNotices().GetViews("testuser")
	require.NoError(t, err)
	require.Len(t, res, 1)
}

func testConcurrentViewSameUser(t *testing.T, rctx request.CTX, ss store.Store) {
	const numNotices = 500
	const numWorkers = 8

	userId := model.NewId()
	defer func() {
		require.NoError(t, ss.ProductNotices().PermanentDeleteByUser(userId))
	}()

	notices := make([]string, numNotices)
	for i := range notices {
		notices[i] = model.NewId()
	}

	var wg sync.WaitGroup
	errs := make([]error, numWorkers)
	for i := range numWorkers {
		shuffled := make([]string, len(notices))
		copy(shuffled, notices)
		rand.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })

		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = ss.ProductNotices().View(userId, shuffled)
		}()
	}
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	views, err := ss.ProductNotices().GetViews(userId)
	require.NoError(t, err)
	require.Len(t, views, numNotices)
	for _, view := range views {
		require.Equal(t, int32(numWorkers), view.Viewed, "notice %s", view.NoticeId)
	}
}
