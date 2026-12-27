// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func makeNoticeIDs(n int) []string {
	ids := make([]string, n)
	for i := range n {
		ids[i] = fmt.Sprintf("n%d", i)
	}
	return ids
}

func TestUpdateViewedProductNoticesLimits(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	loginNewUser := func(t *testing.T) (*model.Client4, *model.User) {
		t.Helper()
		client := th.CreateClient()
		user := th.CreateUser(t)
		_, _, err := client.Login(context.Background(), user.Email, user.Password)
		require.NoError(t, err)
		return client, user
	}

	viewedIDs := func(t *testing.T, userID string) []string {
		t.Helper()
		views, err := th.App.Srv().Store().ProductNotices().GetViews(userID)
		require.NoError(t, err)
		ids := make([]string, 0, len(views))
		for _, v := range views {
			ids = append(ids, v.NoticeId)
		}
		return ids
	}

	t.Run("small list is accepted and recorded", func(t *testing.T) {
		client, user := loginNewUser(t)

		resp, err := client.DoAPIPutJSON(context.Background(), "/system/notices/view", []string{"notice1", "notice2"})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		require.ElementsMatch(t, []string{"notice1", "notice2"}, viewedIDs(t, user.Id))
	})

	t.Run("moderate list is accepted", func(t *testing.T) {
		client, _ := loginNewUser(t)

		resp, err := client.DoAPIPutJSON(context.Background(), "/system/notices/view", makeNoticeIDs(100))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	for _, size := range []int{1001, 5000, 27000} {
		t.Run(fmt.Sprintf("list of %d ids is rejected", size), func(t *testing.T) {
			client, user := loginNewUser(t)

			resp, err := client.DoAPIPutJSON(context.Background(), "/system/notices/view", makeNoticeIDs(size))
			require.NotNil(t, resp)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
			assert.Error(t, err)

			assert.Equal(t, 0, len(viewedIDs(t, user.Id)), "no notice views should be stored for a rejected request")
		})
	}
}
