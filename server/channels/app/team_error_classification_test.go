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

func TestTeamStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	mockStore := &storemocks.Store{}
	teamMock := &storemocks.TeamStore{}
	notificationMock := &storemocks.PostPersistentNotificationStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Team").Return(teamMock)
	mockStore.On("PostPersistentNotification").Return(notificationMock)
	notificationMock.On("DeleteByTeam", mock.Anything).Return(nil)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	teamID := th.BasicTeam.Id
	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("Team", model.NewId()))
	invalid := fmt.Errorf("query: %w", store.NewErrInvalidInput("Team", "Id", "x"))
	plain := errors.New("db down")
	appErr := model.NewAppError("Update", "app.custom.error", nil, "", http.StatusTeapot)
	wrappedAppErr := fmt.Errorf("wrap: %w", appErr)

	type tc struct {
		err    error
		id     string
		status int
	}

	updateCases := []tc{
		{invalid, "app.team.update.find.app_error", http.StatusBadRequest},
		{wrappedAppErr, "app.custom.error", http.StatusTeapot},
		{plain, "app.team.update.updating.app_error", http.StatusInternalServerError},
	}

	check := func(t *testing.T, c tc, got *model.AppError) {
		t.Helper()
		require.NotNil(t, got)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.status, got.StatusCode)
	}

	t.Run("team updates", func(t *testing.T) {
		calls := map[string]func() *model.AppError{
			"UpdateTeamScheme": func() *model.AppError {
				_, err := th.App.UpdateTeamScheme(&model.Team{Id: teamID})
				return err
			},
			"UpdateTeamPrivacy": func() *model.AppError {
				return th.App.UpdateTeamPrivacy(teamID, model.TeamOpen, true)
			},
			"RegenerateTeamInviteId": func() *model.AppError {
				_, err := th.App.RegenerateTeamInviteId(teamID)
				return err
			},
			"PermanentDeleteTeam": func() *model.AppError {
				return th.App.PermanentDeleteTeam(th.Context, &model.Team{Id: teamID})
			},
			"SoftDeleteTeam": func() *model.AppError {
				return th.App.SoftDeleteTeam(teamID)
			},
			"RestoreTeam": func() *model.AppError {
				return th.App.RestoreTeam(teamID)
			},
		}
		for name, call := range calls {
			t.Run(name, func(t *testing.T) {
				for _, c := range updateCases {
					teamMock.On("Update", mock.Anything).Return(nil, c.err).Once()
					check(t, c, call())
				}
			})
		}
	})

	t.Run("GetTeamByName", func(t *testing.T) {
		for _, c := range []tc{
			{notFound, "app.team.get_by_name.missing.app_error", http.StatusNotFound},
			{plain, "app.team.get_by_name.app_error", http.StatusNotFound},
		} {
			teamMock.On("GetByName", "name").Return(nil, c.err).Once()
			_, err := th.App.GetTeamByName("name")
			check(t, c, err)
		}
	})

	t.Run("GetTeamByInviteId", func(t *testing.T) {
		for _, c := range []tc{
			{notFound, "app.team.get_by_invite_id.finding.app_error", http.StatusNotFound},
			{plain, "app.team.get_by_invite_id.finding.app_error", http.StatusInternalServerError},
		} {
			teamMock.On("GetByInviteId", "invite").Return(nil, c.err).Once()
			_, err := th.App.GetTeamByInviteId("invite")
			check(t, c, err)
		}
	})

	t.Run("GetTeamMember", func(t *testing.T) {
		for _, c := range []tc{
			{notFound, "app.team.get_member.missing.app_error", http.StatusNotFound},
			{plain, "app.team.get_member.app_error", http.StatusInternalServerError},
		} {
			teamMock.On("GetMember", mock.Anything, "t", "u").Return(nil, c.err).Once()
			_, err := th.App.GetTeamMember(th.Context, "t", "u")
			check(t, c, err)
		}
	})
}

func TestTeamMembershipStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	mockStore := &storemocks.Store{}
	teamMock := &storemocks.TeamStore{}
	userMock := &storemocks.UserStore{}
	roleMock := &storemocks.RoleStore{}
	systemMock := &storemocks.SystemStore{}
	mockStore.On("Close").Return(nil)
	mockStore.On("Team").Return(teamMock)
	mockStore.On("User").Return(userMock)
	mockStore.On("Role").Return(roleMock)
	mockStore.On("System").Return(systemMock)
	roleMock.On("ChannelHigherScopedPermissions", mock.Anything).Return(map[string]*model.RolePermissions{}, nil)
	systemMock.On("GetByName", mock.Anything).Return(&model.System{}, nil)
	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(mockStore)
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	teamID := th.BasicTeam.Id
	userID := th.BasicUser.Id
	notFound := fmt.Errorf("query: %w", store.NewErrNotFound("Entity", model.NewId()))
	plain := errors.New("db down")
	appErr := model.NewAppError("Update", "app.custom.error", nil, "", http.StatusTeapot)
	wrappedAppErr := fmt.Errorf("wrap: %w", appErr)
	validTeam := &model.Team{Id: teamID}
	validUser := &model.User{Id: userID}

	type tc struct {
		err    error
		id     string
		status int
	}

	check := func(t *testing.T, c tc, got *model.AppError) {
		t.Helper()
		require.NotNil(t, got)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.status, got.StatusCode)
	}

	teamLookupCases := func() []tc {
		return []tc{
			{notFound, "app.team.get.find.app_error", http.StatusNotFound},
			{plain, "app.team.get.finding.app_error", http.StatusInternalServerError},
		}
	}
	userLookupCases := []tc{
		{notFound, MissingAccountError, http.StatusNotFound},
		{plain, "app.user.get.app_error", http.StatusInternalServerError},
	}

	t.Run("AddUserToTeam", func(t *testing.T) {
		for _, c := range teamLookupCases() {
			teamMock.On("Get", teamID).Return(nil, c.err).Once()
			uid := model.NewId()
			userMock.On("Get", mock.Anything, uid).Return(validUser, nil).Once()
			_, _, err := th.App.AddUserToTeam(th.Context, teamID, uid, "")
			check(t, c, err)
		}
		for _, c := range userLookupCases {
			teamMock.On("Get", teamID).Return(validTeam, nil).Once()
			uid := model.NewId()
			userMock.On("Get", mock.Anything, uid).Return(nil, c.err).Once()
			_, _, err := th.App.AddUserToTeam(th.Context, teamID, uid, "")
			check(t, c, err)
		}
	})

	t.Run("AddUserToTeamByTeamId", func(t *testing.T) {
		for _, c := range teamLookupCases() {
			teamMock.On("Get", teamID).Return(nil, c.err).Once()
			check(t, c, th.App.AddUserToTeamByTeamId(th.Context, teamID, validUser))
		}
	})

	t.Run("AddUserToTeamWithToken", func(t *testing.T) {
		token := model.NewToken(model.TokenTypeTeamInvitation, model.MapToJSON(map[string]string{"teamId": teamID}))
		for _, c := range teamLookupCases() {
			teamMock.On("Get", teamID).Return(nil, c.err).Once()
			uid := model.NewId()
			userMock.On("Get", mock.Anything, uid).Return(validUser, nil).Once()
			_, _, err := th.App.AddUserToTeamWithToken(th.Context, uid, token)
			check(t, c, err)
		}
		for _, c := range userLookupCases {
			teamMock.On("Get", teamID).Return(validTeam, nil).Once()
			uid := model.NewId()
			userMock.On("Get", mock.Anything, uid).Return(nil, c.err).Once()
			_, _, err := th.App.AddUserToTeamWithToken(th.Context, uid, token)
			check(t, c, err)
		}
	})

	t.Run("AddUserToTeamByInviteId", func(t *testing.T) {
		for _, c := range []tc{
			{notFound, "app.team.get_by_invite_id.finding.app_error", http.StatusNotFound},
			{plain, "app.team.get_by_invite_id.finding.app_error", http.StatusInternalServerError},
		} {
			teamMock.On("GetByInviteId", "invite").Return(nil, c.err).Once()
			uid := model.NewId()
			userMock.On("Get", mock.Anything, uid).Return(validUser, nil).Once()
			_, _, err := th.App.AddUserToTeamByInviteId(th.Context, "invite", uid)
			check(t, c, err)
		}
		for _, c := range userLookupCases {
			teamMock.On("GetByInviteId", "invite").Return(validTeam, nil).Once()
			uid := model.NewId()
			userMock.On("Get", mock.Anything, uid).Return(nil, c.err).Once()
			_, _, err := th.App.AddUserToTeamByInviteId(th.Context, "invite", uid)
			check(t, c, err)
		}
	})

	t.Run("postProcessTeamMemberLeave", func(t *testing.T) {
		for _, c := range userLookupCases {
			userMock.On("Get", mock.Anything, userID).Return(nil, c.err).Once()
			check(t, c, th.App.postProcessTeamMemberLeave(th.Context, &model.TeamMember{TeamId: teamID, UserId: userID}, ""))
		}
	})

	t.Run("member role updates", func(t *testing.T) {
		newMember := func() *model.TeamMember {
			return &model.TeamMember{TeamId: teamID, UserId: userID, SchemeUser: true}
		}
		teamMock.On("Get", teamID).Return(validTeam, nil)
		roleMock.On("GetByName", mock.Anything, model.TeamUserRoleId).Return(&model.Role{Name: model.TeamUserRoleId, SchemeManaged: true}, nil)

		for _, c := range []tc{
			{notFound, "app.team.get_member.missing.app_error", http.StatusNotFound},
			{plain, "app.team.get_member.app_error", http.StatusInternalServerError},
		} {
			teamMock.On("GetMember", mock.Anything, teamID, userID).Return(nil, c.err).Once()
			_, err := th.App.UpdateTeamMemberRoles(th.Context, teamID, userID, model.TeamUserRoleId)
			check(t, c, err)
		}

		for name, call := range map[string]func() *model.AppError{
			"UpdateTeamMemberRoles": func() *model.AppError {
				_, err := th.App.UpdateTeamMemberRoles(th.Context, teamID, userID, model.TeamUserRoleId)
				return err
			},
			"UpdateTeamMemberSchemeRoles": func() *model.AppError {
				_, err := th.App.UpdateTeamMemberSchemeRoles(th.Context, teamID, userID, false, true, false)
				return err
			},
		} {
			t.Run(name, func(t *testing.T) {
				for _, c := range []tc{
					{wrappedAppErr, "app.custom.error", http.StatusTeapot},
					{plain, "app.team.save_member.save.app_error", http.StatusInternalServerError},
				} {
					teamMock.On("GetMember", mock.Anything, teamID, userID).Return(newMember(), nil).Once()
					teamMock.On("UpdateMember", mock.Anything, mock.Anything).Return(nil, c.err).Once()
					check(t, c, call())
				}
			})
		}
	})
}
