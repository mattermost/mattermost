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

func TestChannelMemberStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	mockStore := &storemocks.Store{}
	channelMock := &storemocks.ChannelStore{}
	userMock := &storemocks.UserStore{}
	threadMock := &storemocks.ThreadStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Channel").Return(channelMock)
	mockStore.On("User").Return(userMock)
	mockStore.On("Thread").Return(threadMock)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	rctx := th.Context
	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("ChannelMember", model.NewId()))
	invalid := fmt.Errorf("query: %w", store.NewErrInvalidInput("ChannelMember", "id", "bad"))
	plain := errors.New("db down")
	appErr := model.NewAppError("store", "app.store.custom", nil, "", http.StatusTeapot)

	type tc struct {
		err    error
		id     string
		status int
	}

	user := &model.User{Id: model.NewId(), NotifyProps: model.StringMap{}}
	userMock.On("Get", mock.Anything, mock.Anything).Return(user, nil)
	threadMock.On("MarkAllAsReadByChannels", mock.Anything, mock.Anything).Return(nil)
	channelMock.On("GetTeamChannelsWithUnreadAndMentions", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return([]string{"c1"}, []string{}, map[string]int64{"c1": 1}, nil)
	channelMock.On("GetDirectMessagesWithUnreadAndMentions", mock.Anything, mock.Anything, mock.Anything).
		Return([]string{"c1"}, []string{}, map[string]int64{"c1": 1}, nil)
	channelMock.On("GetChannelsWithUnreadsAndWithMentions", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return([]string{"c1"}, []string{}, map[string]int64{"c1": 1}, nil)
	channelMock.On("GetMembersByChannelIds", mock.Anything, mock.Anything).
		Return(func([]string, string) model.ChannelMembers {
			return model.ChannelMembers{{ChannelId: "c1", UserId: user.Id, NotifyProps: model.GetDefaultChannelNotifyProps()}}
		}, nil)

	notFoundResult := tc{notFound, MissingChannelMemberError, http.StatusNotFound}
	appResult := tc{appErr, "app.store.custom", http.StatusTeapot}

	cases := []struct {
		name        string
		storeMethod string
		nArgs       int
		call        func() *model.AppError
		results     []tc
	}{
		{"UpdateChannelMemberNotifyProps", "UpdateMemberNotifyProps", 3, func() *model.AppError {
			_, err := th.App.UpdateChannelMemberNotifyProps(rctx, map[string]string{}, "c1", user.Id)
			return err
		}, []tc{
			appResult,
			{invalid, "app.channel.update_member.notify_props_limit_exceeded.app_error", http.StatusBadRequest},
			notFoundResult,
			{plain, "app.channel.update_member.app_error", http.StatusInternalServerError},
		}},
		{"PatchChannelMembersNotifyProps", "PatchMultipleMembersNotifyProps", 2, func() *model.AppError {
			_, err := th.App.PatchChannelMembersNotifyProps(rctx, nil, nil)
			return err
		}, []tc{
			appResult,
			{plain, "app.channel.patch_channel_members_notify_props.app_error", http.StatusInternalServerError},
		}},
		{"updateChannelMember", "UpdateMember", 2, func() *model.AppError {
			_, err := th.App.updateChannelMember(rctx, &model.ChannelMember{ChannelId: "c1", UserId: user.Id})
			return err
		}, []tc{
			appResult,
			notFoundResult,
			{plain, "app.channel.get_member.app_error", http.StatusInternalServerError},
		}},
		{"setChannelsMuted", "UpdateMultipleMembers", 1, func() *model.AppError {
			_, err := th.App.setChannelsMuted(rctx, []string{"c1"}, user.Id, true)
			return err
		}, []tc{
			appResult,
			notFoundResult,
			{plain, "app.channel.get_member.app_error", http.StatusInternalServerError},
		}},
		{"MarkTeamChannelsAndThreadsViewed", "UpdateLastViewedAt", 2, func() *model.AppError {
			_, err := th.App.MarkTeamChannelsAndThreadsViewed(rctx, model.NewId(), user.Id, "", false)
			return err
		}, []tc{
			{invalid, "app.channel.update_last_viewed_at.app_error", http.StatusBadRequest},
			{plain, "app.channel.update_last_viewed_at.app_error", http.StatusInternalServerError},
		}},
		{"MarkAllDirectAndGroupMessagesViewed", "UpdateLastViewedAt", 2, func() *model.AppError {
			_, err := th.App.MarkAllDirectAndGroupMessagesViewed(rctx, user.Id, "", false)
			return err
		}, []tc{
			{invalid, "app.channel.update_last_viewed_at.app_error", http.StatusBadRequest},
			{plain, "app.channel.update_last_viewed_at.app_error", http.StatusInternalServerError},
		}},
		{"MarkChannelsAsViewed", "UpdateLastViewedAt", 2, func() *model.AppError {
			_, err := th.App.MarkChannelsAsViewed(rctx, []string{"c1"}, user.Id, "", false, false)
			return err
		}, []tc{
			{invalid, "app.channel.update_last_viewed_at.app_error", http.StatusBadRequest},
			{plain, "app.channel.update_last_viewed_at.app_error", http.StatusInternalServerError},
		}},
	}

	for _, c := range cases {
		for _, r := range c.results {
			t.Run(fmt.Sprintf("%s/%s", c.name, r.id), func(t *testing.T) {
				args := make([]any, c.nArgs)
				for i := range args {
					args[i] = mock.Anything
				}
				call := channelMock.On(c.storeMethod, args...)
				call.Return(nil, r.err)
				t.Cleanup(func() { call.Unset() })

				err := c.call()
				require.NotNil(t, err)
				assert.Equal(t, r.id, err.Id)
				assert.Equal(t, r.status, err.StatusCode)
			})
		}
	}

	toggleCases := []tc{
		appResult,
		notFoundResult,
		{plain, "app.channel.get_member.app_error", http.StatusInternalServerError},
	}
	for _, r := range toggleCases {
		t.Run("ToggleMuteChannel/"+r.id, func(t *testing.T) {
			call := channelMock.On("GetMember", mock.Anything, mock.Anything, mock.Anything).Return(nil, r.err)
			t.Cleanup(func() { call.Unset() })

			_, err := th.App.ToggleMuteChannel(rctx, "c1", user.Id)
			require.NotNil(t, err)
			assert.Equal(t, r.id, err.Id)
			assert.Equal(t, r.status, err.StatusCode)
		})
	}
}
