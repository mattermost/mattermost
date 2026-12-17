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

func TestChannelGetterStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	mockStore := &storemocks.Store{}
	channelMock := &storemocks.ChannelStore{}
	teamMock := &storemocks.TeamStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Channel").Return(channelMock)
	mockStore.On("Team").Return(teamMock)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	rctx := th.Context
	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("Channel", model.NewId()))
	plain := errors.New("db down")

	type tc struct {
		err    error
		id     string
		status int
	}

	// Each call has a not-found arm and a default arm; storeMethod is the mocked
	// store call whose error the app function classifies.
	cases := []struct {
		name        string
		mock        *mock.Mock
		storeMethod string
		nArgs       int
		zero        []any
		call        func() *model.AppError
		results     [2]tc
	}{
		{"GetChannel", &channelMock.Mock, "Get", 2, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannel(rctx, "id")
			return err
		}, [2]tc{{notFound, "app.channel.get.existing.app_error", http.StatusNotFound}, {plain, "app.channel.get.find.app_error", http.StatusInternalServerError}}},
		{"GetChannelOfType", &channelMock.Mock, "GetChannelOfType", 3, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelOfType(rctx, "id", model.ChannelTypeOpen)
			return err
		}, [2]tc{{notFound, "app.channel.get.existing.app_error", http.StatusNotFound}, {plain, "app.channel.get.find.app_error", http.StatusInternalServerError}}},
		{"GetChannels", &channelMock.Mock, "GetMany", 2, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannels(rctx, []string{"id"})
			return err
		}, [2]tc{{notFound, "app.channel.get.existing.app_error", http.StatusNotFound}, {plain, "app.channel.get.find.app_error", http.StatusInternalServerError}}},
		{"GetChannelsMemberCount", &channelMock.Mock, "GetChannelsMemberCount", 1, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelsMemberCount(rctx, []string{"id"})
			return err
		}, [2]tc{{notFound, "app.channel.get_channels_member_count.existing.app_error", http.StatusNotFound}, {plain, "app.channel.get_channels_member_count.find.app_error", http.StatusInternalServerError}}},
		{"GetChannelByName", &channelMock.Mock, "GetByName", 3, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelByName(rctx, "name", "team", false)
			return err
		}, [2]tc{{notFound, "app.channel.get_by_name.missing.app_error", http.StatusNotFound}, {plain, "app.channel.get_by_name.existing.app_error", http.StatusInternalServerError}}},
		{"GetChannelByNameForTeamName channel", &channelMock.Mock, "GetByName", 3, []any{nil}, func() *model.AppError {
			teamMock.On("GetByName", "teamname").Return(&model.Team{Id: model.NewId()}, nil).Once()
			_, err := th.App.GetChannelByNameForTeamName(rctx, "name", "teamname", false)
			return err
		}, [2]tc{{notFound, "app.channel.get_by_name.missing.app_error", http.StatusNotFound}, {plain, "app.channel.get_by_name.existing.app_error", http.StatusInternalServerError}}},
		{"GetChannelByNameForTeamName team", &teamMock.Mock, "GetByName", 1, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelByNameForTeamName(rctx, "name", "teamname", false)
			return err
		}, [2]tc{{notFound, "app.team.get_by_name.missing.app_error", http.StatusNotFound}, {plain, "app.team.get_by_name.app_error", http.StatusNotFound}}},
		{"GetChannelsForTeamForUser", &channelMock.Mock, "GetChannels", 3, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelsForTeamForUser(rctx, "team", "user", &model.ChannelSearchOpts{})
			return err
		}, [2]tc{{notFound, "app.channel.get_channels.not_found.app_error", http.StatusNotFound}, {plain, "app.channel.get_channels.get.app_error", http.StatusInternalServerError}}},
		{"GetChannelsForUser", &channelMock.Mock, "GetChannelsByUser", 5, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelsForUser(rctx, "user", false, 0, 10, "")
			return err
		}, [2]tc{{notFound, "app.channel.get_channels.not_found.app_error", http.StatusNotFound}, {plain, "app.channel.get_channels.get.app_error", http.StatusInternalServerError}}},
		{"GetDeletedChannels", &channelMock.Mock, "GetDeleted", 5, []any{nil}, func() *model.AppError {
			_, err := th.App.GetDeletedChannels(rctx, "team", 0, 10, "user", false)
			return err
		}, [2]tc{{notFound, "app.channel.get_deleted.missing.app_error", http.StatusNotFound}, {plain, "app.channel.get_deleted.existing.app_error", http.StatusInternalServerError}}},
		{"GetPublicChannelsByIdsForTeamForUser", &channelMock.Mock, "GetPublicChannelsByIdsForTeam", 2, []any{nil}, func() *model.AppError {
			_, err := th.App.GetPublicChannelsByIdsForTeamForUser(rctx, "team", "user", []string{"id"})
			return model.AsAppError(err)
		}, [2]tc{{notFound, "app.channel.get_channels_by_ids.not_found.app_error", http.StatusNotFound}, {plain, "app.channel.get_channels_by_ids.get.app_error", http.StatusInternalServerError}}},
		{"GetChannelMember", &channelMock.Mock, "GetMember", 3, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelMember(rctx, "channel", "user")
			return err
		}, [2]tc{{notFound, MissingChannelMemberError, http.StatusNotFound}, {plain, "app.channel.get_member.app_error", http.StatusInternalServerError}}},
		{"getChannelMemberLastViewedAt", &channelMock.Mock, "GetMemberLastViewedAt", 3, []any{int64(0)}, func() *model.AppError {
			_, err := th.App.Srv().getChannelMemberLastViewedAt(rctx, "channel", "user")
			return err
		}, [2]tc{{notFound, MissingChannelMemberError, http.StatusNotFound}, {plain, "app.channel.get_member.app_error", http.StatusInternalServerError}}},
		{"GetChannelMembersWithTeamDataForUserWithPagination", &channelMock.Mock, "GetMembersForUserWithPagination", 3, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelMembersWithTeamDataForUserWithPagination(rctx, "user", &model.ChannelMemberCursor{Page: 0, PerPage: 10})
			return err
		}, [2]tc{{notFound, MissingChannelMemberError, http.StatusNotFound}, {plain, "app.channel.get_members.app_error", http.StatusInternalServerError}}},
		{"GetChannelUnread", &channelMock.Mock, "GetChannelUnread", 2, []any{nil}, func() *model.AppError {
			_, err := th.App.GetChannelUnread(rctx, "channel", "user")
			return err
		}, [2]tc{{notFound, "app.channel.get_unread.app_error", http.StatusNotFound}, {plain, "app.channel.get_unread.app_error", http.StatusInternalServerError}}},
		{"GetNumberOfChannelsOnTeam", &channelMock.Mock, "GetTeamChannels", 1, []any{nil}, func() *model.AppError {
			_, err := th.App.GetNumberOfChannelsOnTeam(rctx, "team")
			return err
		}, [2]tc{{notFound, "app.channel.get_channels.not_found.app_error", http.StatusNotFound}, {plain, "app.channel.get_channels.get.app_error", http.StatusInternalServerError}}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			args := make([]any, c.nArgs)
			for i := range args {
				args[i] = mock.Anything
			}
			for _, r := range c.results {
				c.mock.On(c.storeMethod, args...).Return(append(append([]any{}, c.zero...), r.err)...).Once()
				got := c.call()
				require.NotNil(t, got)
				assert.Equal(t, r.id, got.Id)
				assert.Equal(t, r.status, got.StatusCode)
			}
		})
	}
}
