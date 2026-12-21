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

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestChannelLookupStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	mockStore := &storemocks.Store{}
	channelMock := &storemocks.ChannelStore{}
	teamMock := &storemocks.TeamStore{}
	userMock := &storemocks.UserStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Channel").Return(channelMock)
	mockStore.On("Team").Return(teamMock)
	mockStore.On("User").Return(userMock)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	rctx := th.Context
	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("Lookup", model.NewId()))
	plain := errors.New("db down")

	// Every case uses fresh ids because the concurrent lookups in JoinChannel
	// and LeaveChannel can still be running when the function returns.
	type result struct {
		err    error
		id     string
		status int
	}
	results := func(nf, def string) [2]result {
		return [2]result{{notFound, nf, http.StatusNotFound}, {plain, def, http.StatusInternalServerError}}
	}

	cases := []struct {
		name    string
		setup   func(err error) func() *model.AppError
		results [2]result
	}{
		{"UpdateChannel get", func(err error) func() *model.AppError {
			channel := &model.Channel{Id: model.NewId(), Type: model.ChannelTypeOpen}
			channelMock.On("Get", channel.Id, true).Return(nil, err).Once()
			return func() *model.AppError {
				_, appErr := th.App.UpdateChannel(rctx, channel)
				return appErr
			}
		}, results("app.channel.get.existing.app_error", "app.channel.get.find.app_error")},
		{"AddUserToChannel team member", func(err error) func() *model.AppError {
			user := &model.User{Id: model.NewId()}
			channel := &model.Channel{Id: model.NewId(), TeamId: model.NewId()}
			teamMock.On("GetMember", mock.Anything, channel.TeamId, user.Id).Return(nil, err).Once()
			return func() *model.AppError {
				_, appErr := th.App.AddUserToChannel(rctx, user, channel, false)
				return appErr
			}
		}, results("app.team.get_member.missing.app_error", "app.team.get_member.app_error")},
		{"JoinChannel user", func(err error) func() *model.AppError {
			userID := model.NewId()
			channel := &model.Channel{Id: model.NewId()}
			userMock.On("Get", mock.Anything, userID).Return(nil, err).Once()
			channelMock.On("GetMember", mock.Anything, channel.Id, userID).Return(nil, store.NewErrNotFound("ChannelMember", userID)).Maybe()
			return func() *model.AppError { return th.App.JoinChannel(rctx, channel, userID) }
		}, results(MissingAccountError, "app.user.get.app_error")},
		{"LeaveChannel channel", func(err error) func() *model.AppError {
			channelID, userID := model.NewId(), model.NewId()
			channelMock.On("Get", channelID, true).Return(nil, err).Once()
			userMock.On("Get", mock.Anything, userID).Return(&model.User{Id: userID}, nil).Maybe()
			return func() *model.AppError { return th.App.LeaveChannel(rctx, channelID, userID) }
		}, results("app.channel.get.existing.app_error", "app.channel.get.find.app_error")},
		{"LeaveChannel user", func(err error) func() *model.AppError {
			channelID, userID := model.NewId(), model.NewId()
			channelMock.On("Get", channelID, true).Return(&model.Channel{Id: channelID}, nil).Once()
			userMock.On("Get", mock.Anything, userID).Return(nil, err).Once()
			return func() *model.AppError { return th.App.LeaveChannel(rctx, channelID, userID) }
		}, results(MissingAccountError, "app.user.get.app_error")},
		{"removeUserFromChannel user", func(err error) func() *model.AppError {
			userID := model.NewId()
			channel := &model.Channel{Id: model.NewId()}
			userMock.On("Get", mock.Anything, userID).Return(nil, err).Once()
			return func() *model.AppError { return th.App.removeUserFromChannel(rctx, userID, userID, channel) }
		}, results(MissingAccountError, "app.user.get.app_error")},
	}

	for _, c := range cases {
		for _, r := range c.results {
			t.Run(fmt.Sprintf("%s/%d", c.name, r.status), func(t *testing.T) {
				appErr := c.setup(r.err)()
				if assert.NotNil(t, appErr) {
					assert.Equal(t, r.id, appErr.Id)
					assert.Equal(t, r.status, appErr.StatusCode)
				}
			})
		}
	}
}
