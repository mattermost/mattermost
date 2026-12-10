// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestPostStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	originalLicense := th.App.Srv().License()
	limitedLicense := model.NewTestLicense()
	limitedLicense.Limits = &model.LicenseLimits{PostHistory: 100}
	th.App.Srv().SetLicense(limitedLicense)
	t.Cleanup(func() { th.App.Srv().SetLicense(originalLicense) })

	mockStore := &storemocks.Store{}
	postMock := &storemocks.PostStore{}
	channelMock := &storemocks.ChannelStore{}
	systemMock := &storemocks.SystemStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Post").Return(postMock)
	mockStore.On("Channel").Return(channelMock)
	mockStore.On("System").Return(systemMock)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("Post", model.NewId()))
	invalid := fmt.Errorf("query: %w", store.NewErrInvalidInput("Post", "Id", "x"))
	plain := errors.New("db down")

	type tc struct {
		err    error
		id     string
		status int
	}

	const getID = "app.post.get.app_error"
	getCases := []tc{
		{notFound, getID, http.StatusNotFound},
		{plain, getID, http.StatusInternalServerError},
	}
	getInvalidCases := []tc{
		{invalid, getID, http.StatusBadRequest},
		{notFound, getID, http.StatusNotFound},
		{plain, getID, http.StatusInternalServerError},
	}
	postsCases := func(invalidID, plainID string) []tc {
		return []tc{
			{invalid, invalidID, http.StatusBadRequest},
			{plain, plainID, http.StatusInternalServerError},
		}
	}
	const aroundID = "app.post.get_posts_around.get.app_error"

	reset := func() {
		postMock.ExpectedCalls = nil
		channelMock.ExpectedCalls = nil
		systemMock.ExpectedCalls = nil
	}

	run := func(t *testing.T, name string, cases []tc, setup func(err error), call func() *model.AppError) {
		for i, c := range cases {
			t.Run(fmt.Sprintf("%s/%d", name, i), func(t *testing.T) {
				reset()
				setup(c.err)
				got := call()
				require.NotNil(t, got)
				assert.Equal(t, c.id, got.Id)
				assert.Equal(t, c.status, got.StatusCode)
			})
		}
	}

	postID := model.NewId()
	opts := model.GetPostsOptions{}

	run(t, "CreatePostMissingChannelWithFlags", []tc{
		{notFound, "app.channel.get.existing.app_error", http.StatusNotFound},
		{plain, "app.channel.get.find.app_error", http.StatusInternalServerError},
	}, func(err error) {
		channelMock.On("Get", mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, _, appErr := th.App.CreatePostMissingChannelWithFlags(th.Context, &model.Post{ChannelId: model.NewId()}, model.CreatePostFlags{})
		return appErr
	})

	run(t, "GetPostsPage", postsCases("app.post.get_posts.app_error", "app.post.get_root_posts.app_error"), func(err error) {
		postMock.On("GetPosts", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPostsPage(th.Context, opts)
		return appErr
	})

	run(t, "GetPosts", postsCases("app.post.get_posts.app_error", "app.post.get_root_posts.app_error"), func(err error) {
		postMock.On("GetPosts", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPosts(th.Context, "", 0, 10)
		return appErr
	})

	run(t, "GetSinglePost", getCases, func(err error) {
		postMock.On("GetSingle", mock.Anything, postID, false).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetSinglePost(th.Context, postID, false)
		return appErr
	})

	run(t, "GetPostThread", getInvalidCases, func(err error) {
		postMock.On("Get", mock.Anything, postID, mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPostThread(th.Context, postID, opts, "")
		return appErr
	})

	run(t, "GetPermalinkPost", getInvalidCases, func(err error) {
		postMock.On("Get", mock.Anything, postID, mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPermalinkPost(th.Context, postID, "")
		return appErr
	})

	run(t, "GetPostsBeforePost", postsCases(aroundID, aroundID), func(err error) {
		postMock.On("GetPostsBefore", mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPostsBeforePost(th.Context, opts)
		return appErr
	})

	run(t, "GetPostsAfterPost", postsCases(aroundID, aroundID), func(err error) {
		postMock.On("GetPostsAfter", mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPostsAfterPost(th.Context, opts)
		return appErr
	})

	run(t, "GetPostsAroundPost", postsCases(aroundID, aroundID), func(err error) {
		postMock.On("GetPostsBefore", mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetPostsAroundPost(th.Context, true, opts)
		return appErr
	})

	run(t, "GetFileInfosForPostWithMigration", getCases, func(err error) {
		postMock.On("GetSingle", mock.Anything, postID, false).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.GetFileInfosForPostWithMigration(th.Context, postID, false)
		return appErr
	})

	run(t, "GetPostsByIds", getCases, func(err error) {
		postMock.On("GetPostsByIds", []string{postID}).Return(nil, err)
	}, func() *model.AppError {
		_, _, appErr := th.App.GetPostsByIds([]string{postID})
		return appErr
	})

	run(t, "GetEditHistoryForPost", getCases, func(err error) {
		postMock.On("GetEditHistoryForPost", postID).Return(nil, err)
	}, func() *model.AppError {
		_, appErr := th.App.getEditHistoryForPostUnrestricted(th.Context, postID)
		return appErr
	})

	t.Run("GetLastAccessiblePostTime not found means all posts accessible", func(t *testing.T) {
		reset()
		systemMock.On("GetByName", model.SystemLastAccessiblePostTime).Return(nil, notFound)
		got, appErr := th.App.GetLastAccessiblePostTime()
		require.Nil(t, appErr)
		assert.Zero(t, got)
	})

	t.Run("GetLastAccessiblePostTime other error", func(t *testing.T) {
		reset()
		systemMock.On("GetByName", model.SystemLastAccessiblePostTime).Return(nil, plain)
		_, appErr := th.App.GetLastAccessiblePostTime()
		require.NotNil(t, appErr)
		assert.Equal(t, "app.system.get_by_name.app_error", appErr.Id)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	})
}
