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

func TestPostStoreErrorClassificationCreateUpdateDelete(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	mockStore := &storemocks.Store{}
	postMock := &storemocks.PostStore{}
	channelMock := &storemocks.ChannelStore{}
	systemMock := &storemocks.SystemStore{}
	userMock := &storemocks.UserStore{}
	tempPostMock := &storemocks.TemporaryPostStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Post").Return(postMock)
	mockStore.On("Channel").Return(channelMock)
	mockStore.On("System").Return(systemMock)
	mockStore.On("User").Return(userMock)
	mockStore.On("TemporaryPost").Return(tempPostMock)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("Post", model.NewId()))
	invalid := fmt.Errorf("query: %w", store.NewErrInvalidInput("Post", "Id", "x"))
	plain := errors.New("db down")

	reset := func() {
		postMock.ExpectedCalls = nil
		channelMock.ExpectedCalls = nil
		systemMock.ExpectedCalls = nil
		userMock.ExpectedCalls = nil
		tempPostMock.ExpectedCalls = nil
	}

	type tc struct {
		err    error
		id     string
		status int
	}

	check := func(t *testing.T, c tc, got *model.AppError) {
		require.NotNil(t, got)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.status, got.StatusCode)
	}

	t.Run("CreatePost user lookup", func(t *testing.T) {
		for i, c := range []tc{
			{notFound, MissingAccountError, http.StatusNotFound},
			{plain, "app.user.get.app_error", http.StatusInternalServerError},
		} {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				reset()
				channelMock.On("Get", mock.Anything, mock.Anything).Return(&model.Channel{Id: model.NewId(), Type: model.ChannelTypeOpen}, nil)
				userMock.On("Get", mock.Anything, mock.Anything).Return(nil, c.err)
				_, _, appErr := th.App.CreatePostMissingChannelWithFlags(th.Context, &model.Post{ChannelId: model.NewId(), UserId: model.NewId()}, model.CreatePostFlags{})
				check(t, c, appErr)
			})
		}
	})

	t.Run("UpdatePost lookup", func(t *testing.T) {
		for i, c := range []tc{
			{invalid, "app.post.get.app_error", http.StatusBadRequest},
			{notFound, "app.post.get.app_error", http.StatusNotFound},
			{plain, "app.post.get.app_error", http.StatusInternalServerError},
		} {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				reset()
				postMock.On("GetSingle", mock.Anything, mock.Anything, false).Return(nil, c.err)
				_, _, appErr := th.App.UpdatePost(th.Context, &model.Post{Id: model.NewId()}, nil)
				check(t, c, appErr)
			})
		}
	})

	t.Run("DeletePost delete", func(t *testing.T) {
		for i, c := range []tc{
			{notFound, "app.post.delete.app_error", http.StatusNotFound},
			{plain, "app.post.delete.app_error", http.StatusInternalServerError},
		} {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				reset()
				post := &model.Post{Id: model.NewId(), ChannelId: model.NewId()}
				postMock.On("GetSingle", mock.Anything, post.Id, false).Return(post, nil)
				postMock.On("Delete", mock.Anything, post.Id, mock.Anything, mock.Anything).Return(c.err)
				channelMock.On("Get", post.ChannelId, mock.Anything).Return(&model.Channel{Id: post.ChannelId, Type: model.ChannelTypeOpen}, nil)
				_, appErr := th.App.DeletePost(th.Context, post.Id, model.NewId())
				check(t, c, appErr)
			})
		}
	})

	t.Run("ComputeLastAccessiblePostTime", func(t *testing.T) {
		reset()
		systemMock.On("GetByName", model.SystemLastAccessiblePostTime).Return(nil, notFound)
		require.NoError(t, th.App.ComputeLastAccessiblePostTime())

		reset()
		systemMock.On("GetByName", model.SystemLastAccessiblePostTime).Return(nil, plain)
		err := th.App.ComputeLastAccessiblePostTime()
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.system.get_by_name.app_error", appErr.Id)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	})

	t.Run("searchPostsForUserPage", func(t *testing.T) {
		reset()
		inner := model.NewAppError("Search", "app.post.search.inner", nil, "", http.StatusTeapot)
		postMock.On("SearchPostsForUser", mock.Anything, mock.Anything, mock.Anything, mock.Anything, 0, 10).Return(nil, inner).Once()
		_, _, _, err := th.App.searchPostsForUserPage(th.Context, nil, model.NewId(), "", 0, 10)
		assert.Same(t, inner, err)

		postMock.On("SearchPostsForUser", mock.Anything, mock.Anything, mock.Anything, mock.Anything, 0, 10).Return(nil, plain).Once()
		_, _, _, err = th.App.searchPostsForUserPage(th.Context, nil, model.NewId(), "", 0, 10)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.post.search.app_error", appErr.Id)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	})

	t.Run("processBroadcastHookForBurnOnRead", func(t *testing.T) {
		post := &model.Post{Id: model.NewId()}
		deleted := model.NewWebSocketEvent(model.WebsocketEventPostDeleted, "", "", "", nil, "")
		edited := model.NewWebSocketEvent(model.WebsocketEventPostEdited, "", "", "", nil, "")

		reset()
		tempPostMock.On("Get", mock.Anything, post.Id, true).Return(nil, notFound)
		assert.NoError(t, th.App.processBroadcastHookForBurnOnRead(th.Context, "", post, deleted))
		err := th.App.processBroadcastHookForBurnOnRead(th.Context, "", post, edited)
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.post.get_post.app_error", appErr.Id)

		reset()
		tempPostMock.On("Get", mock.Anything, post.Id, true).Return(nil, plain)
		err = th.App.processBroadcastHookForBurnOnRead(th.Context, "", post, deleted)
		require.Error(t, err)
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.post.get_post.app_error", appErr.Id)
	})
}
