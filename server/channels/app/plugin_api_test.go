// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func getDefaultPluginSettingsSchema() string {
	ret, _ := json.Marshal(model.PluginSettingsSchema{
		Settings: []*model.PluginSetting{
			{Key: "BasicChannelName", Type: "text"},
			{Key: "BasicChannelId", Type: "text"},
			{Key: "BasicTeamDisplayName", Type: "text"},
			{Key: "BasicTeamName", Type: "text"},
			{Key: "BasicTeamId", Type: "text"},
			{Key: "BasicUserEmail", Type: "text"},
			{Key: "BasicUserId", Type: "text"},
			{Key: "BasicUser2Email", Type: "text"},
			{Key: "BasicUser2Id", Type: "text"},
			{Key: "BasicPostMessage", Type: "text"},
		},
	})
	return string(ret)
}

func setDefaultPluginConfig(th *TestHelper, pluginID string) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[pluginID] = map[string]any{
			"BasicChannelName":     th.BasicChannel.Name,
			"BasicChannelId":       th.BasicChannel.Id,
			"BasicTeamName":        th.BasicTeam.Name,
			"BasicTeamId":          th.BasicTeam.Id,
			"BasicTeamDisplayName": th.BasicTeam.DisplayName,
			"BasicUserEmail":       th.BasicUser.Email,
			"BasicUserId":          th.BasicUser.Id,
			"BasicUser2Email":      th.BasicUser2.Email,
			"BasicUser2Id":         th.BasicUser2.Id,
			"BasicPostMessage":     th.BasicPost.Message,
		}
	})
}

func setupMultiPluginAPITest(t *testing.T, pluginCodes []string, pluginManifests []string, pluginIDs []string, asMain bool, app *App, rctx request.CTX) string {
	pluginDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		err = os.RemoveAll(pluginDir)
		if err != nil {
			t.Logf("Failed to cleanup pluginDir %s", err.Error())
		}
	})

	webappPluginDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		err = os.RemoveAll(webappPluginDir)
		if err != nil {
			t.Logf("Failed to cleanup webappPluginDir %s", err.Error())
		}
	})

	newPluginAPI := func(manifest *model.Manifest) plugin.API {
		return app.NewPluginAPI(rctx, manifest)
	}

	env, err := plugin.NewEnvironment(newPluginAPI, NewDriverImpl(app.Srv()), pluginDir, webappPluginDir, app.Log(), nil)
	require.NoError(t, err)

	require.Equal(t, len(pluginCodes), len(pluginIDs))
	require.Equal(t, len(pluginManifests), len(pluginIDs))

	for i, pluginID := range pluginIDs {
		backend := filepath.Join(pluginDir, pluginID, "backend.exe")
		if asMain {
			utils.CompileGo(t, pluginCodes[i], backend)
		} else {
			utils.CompileGoTest(t, pluginCodes[i], backend)
		}

		err := os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), []byte(pluginManifests[i]), 0600)
		require.NoError(t, err)
		manifest, activated, reterr := env.Activate(pluginID)
		require.NoError(t, reterr)
		require.NotNil(t, manifest)
		require.True(t, activated)

		app.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.PluginStates[pluginID] = &model.PluginState{
				Enable: true,
			}
		})
	}

	app.ch.SetPluginsEnvironment(env)

	return pluginDir
}

func setupPluginAPITest(t *testing.T, pluginCode string, pluginManifest string, pluginID string, app *App, rctx request.CTX) string {
	asMain := pluginID != "test_db_driver"
	return setupMultiPluginAPITest(t,
		[]string{pluginCode}, []string{pluginManifest}, []string{pluginID},
		asMain, app, rctx)
}

func TestPublicFilesPathConfiguration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	pluginID := "com.mattermost.sample"

	pluginDir := setupPluginAPITest(t,
		`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`,
		`{"id": "com.mattermost.sample", "server": {"executable": "backend.exe"}, "settings_schema": {"settings": []}}`, pluginID, th.App, th.Context)

	publicFilesFolderInTest := filepath.Join(pluginDir, pluginID, "public")
	publicFilesPath, err := th.App.GetPluginsEnvironment().PublicFilesPath(pluginID)
	assert.NoError(t, err)
	assert.Equal(t, publicFilesPath, publicFilesFolderInTest)
}

func TestPluginAPIGetUserPreference(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should return preferences when called", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		err := api.UpdatePreferencesForUser(th.BasicUser.Id, []model.Preference{
			{
				UserId:   th.BasicUser.Id,
				Category: model.PreferenceCategoryDisplaySettings,
				Name:     model.PreferenceNameUseMilitaryTime,
				Value:    "true",
			},
			{
				UserId:   th.BasicUser.Id,
				Category: "test_category",
				Name:     "test_key",
				Value:    "test_value",
			},
		})
		require.Nil(t, err)

		preference, err := api.GetPreferenceForUser(th.BasicUser.Id, model.PreferenceCategoryDisplaySettings, model.PreferenceNameUseMilitaryTime)

		require.Nil(t, err)
		assert.Equal(t, model.PreferenceCategoryDisplaySettings, preference.Category)
		assert.Equal(t, model.PreferenceNameUseMilitaryTime, preference.Name)
		assert.Equal(t, "true", preference.Value)

		preference, err = api.GetPreferenceForUser(th.BasicUser.Id, "test_category", "test_key")

		require.Nil(t, err)
		assert.Equal(t, "test_category", preference.Category)
		assert.Equal(t, "test_key", preference.Name)
		assert.Equal(t, "test_value", preference.Value)
	})

	t.Run("should return an error when a user doesn't have a preference set", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		_, err := api.GetPreferenceForUser(th.BasicUser.Id, "something", "that doesn't exist")
		assert.NotNil(t, err)
	})
}

func TestPluginAPIGetUserPreferences(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user1" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	preferences, err := api.GetPreferencesForUser(user1.Id)
	require.Nil(t, err)
	require.Len(t, preferences, 4)

	prefByCategory := make(map[string]model.Preference, len(preferences))
	for _, p := range preferences {
		prefByCategory[p.Category] = p
	}
	require.Len(t, prefByCategory, 4, "default user preferences should use distinct categories")

	nextSteps, ok := prefByCategory[model.PreferenceRecommendedNextSteps]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceRecommendedNextSteps)
	assert.Equal(t, user1.Id, nextSteps.UserId)
	assert.Equal(t, "hide", nextSteps.Name)
	assert.Equal(t, "false", nextSteps.Value)

	_, ok = prefByCategory[model.PreferenceCategorySystemNotice]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceCategorySystemNotice)

	tutorial, ok := prefByCategory[model.PreferenceCategoryTutorialSteps]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceCategoryTutorialSteps)
	assert.Equal(t, user1.Id, tutorial.UserId)
	assert.Equal(t, user1.Id, tutorial.Name)
	assert.Equal(t, "0", tutorial.Value)

	editor, ok := prefByCategory[model.PreferenceCategoryDisplaySettings]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceCategoryDisplaySettings)
	assert.Equal(t, model.PreferenceNameWysiwygEditor, editor.Name)
	assert.Equal(t, "true", editor.Value)
}

func TestPluginAPIDeleteUserPreferences(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user1" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	preferences, err := api.GetPreferencesForUser(user1.Id)
	require.Nil(t, err)
	assert.Equal(t, 4, len(preferences))

	err = api.DeletePreferencesForUser(user1.Id, preferences)
	require.Nil(t, err)
	preferences, err = api.GetPreferencesForUser(user1.Id)
	require.Nil(t, err)
	assert.Equal(t, 0, len(preferences))

	user2, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user2" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user2)
		require.Nil(t, appErr)
	}()

	preference := model.Preference{
		Name:     user2.Id,
		UserId:   user2.Id,
		Category: model.PreferenceCategoryTheme,
		Value:    `{"color": "#ff0000", "color2": "#faf"}`,
	}
	err = api.UpdatePreferencesForUser(user2.Id, []model.Preference{preference})
	require.Nil(t, err)

	preferences, err = api.GetPreferencesForUser(user2.Id)
	require.Nil(t, err)
	assert.Equal(t, 5, len(preferences))

	err = api.DeletePreferencesForUser(user2.Id, []model.Preference{preference})
	require.Nil(t, err)
	preferences, err = api.GetPreferencesForUser(user2.Id)
	require.Nil(t, err)
	categories := make([]string, 0, len(preferences))
	for _, p := range preferences {
		categories = append(categories, p.Category)
	}
	assert.ElementsMatch(t,
		[]string{model.PreferenceRecommendedNextSteps, model.PreferenceCategoryTutorialSteps, model.PreferenceCategorySystemNotice, model.PreferenceCategoryDisplaySettings},
		categories,
	)
}

func TestPluginAPIUpdateUserPreferences(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user1" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	preferences, err := api.GetPreferencesForUser(user1.Id)
	require.Nil(t, err)
	require.Len(t, preferences, 4)

	prefByCategory := make(map[string]model.Preference, len(preferences))
	for _, p := range preferences {
		prefByCategory[p.Category] = p
	}
	require.Len(t, prefByCategory, 4, "default user preferences should use distinct categories")

	nextSteps, ok := prefByCategory[model.PreferenceRecommendedNextSteps]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceRecommendedNextSteps)
	assert.Equal(t, user1.Id, nextSteps.UserId)
	assert.Equal(t, "hide", nextSteps.Name)
	assert.Equal(t, "false", nextSteps.Value)

	_, ok = prefByCategory[model.PreferenceCategorySystemNotice]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceCategorySystemNotice)

	tutorial, ok := prefByCategory[model.PreferenceCategoryTutorialSteps]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceCategoryTutorialSteps)
	assert.Equal(t, user1.Id, tutorial.UserId)
	assert.Equal(t, user1.Id, tutorial.Name)
	assert.Equal(t, "0", tutorial.Value)

	_, ok = prefByCategory[model.PreferenceCategoryDisplaySettings]
	require.True(t, ok, "expected default preference for category %q", model.PreferenceCategoryDisplaySettings)

	preference := model.Preference{
		Name:     user1.Id,
		UserId:   user1.Id,
		Category: model.PreferenceCategoryTheme,
		Value:    `{"color": "#ff0000", "color2": "#faf"}`,
	}

	err = api.UpdatePreferencesForUser(user1.Id, []model.Preference{preference})
	require.Nil(t, err)

	preferences, err = api.GetPreferencesForUser(user1.Id)
	require.Nil(t, err)

	assert.Equal(t, 5, len(preferences))
	expectedCategories := []string{model.PreferenceCategoryTutorialSteps, model.PreferenceCategoryTheme, model.PreferenceRecommendedNextSteps, model.PreferenceCategorySystemNotice, model.PreferenceCategoryDisplaySettings}
	for _, pref := range preferences {
		assert.Contains(t, expectedCategories, pref.Category)
		assert.Equal(t, user1.Id, pref.UserId)
	}
}

func TestPluginAPIGetUsers(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).DeleteBots(t)

	api := th.SetupPluginAPI()

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user1" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	user2, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user2" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user2)
		require.Nil(t, appErr)
	}()

	user3, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user3" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user3)
		require.Nil(t, appErr)
	}()

	user4, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user4" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user4)
		require.Nil(t, appErr)
	}()

	testCases := []struct {
		Description   string
		Page          int
		PerPage       int
		ExpectedUsers []*model.User
	}{
		{
			"page 0, perPage 0",
			0,
			0,
			[]*model.User{},
		},
		{
			"page 0, perPage 10",
			0,
			10,
			[]*model.User{user1, user2, user3, user4},
		},
		{
			"page 0, perPage 2",
			0,
			2,
			[]*model.User{user1, user2},
		},
		{
			"page 1, perPage 2",
			1,
			2,
			[]*model.User{user3, user4},
		},
		{
			"page 10, perPage 10",
			10,
			10,
			[]*model.User{},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			users, err := api.GetUsers(&model.UserGetOptions{
				Page:    testCase.Page,
				PerPage: testCase.PerPage,
			})
			assert.Nil(t, err)
			assert.Equal(t, testCase.ExpectedUsers, users)
		})
	}
}

func TestPluginAPIGetUsersByIds(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).DeleteBots(t)

	api := th.SetupPluginAPI()

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user1" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	user2, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user2" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user2)
		require.Nil(t, appErr)
	}()

	user3, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user3" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user3)
		require.Nil(t, appErr)
	}()

	testCases := []struct {
		Description  string
		requestedIDs []string
	}{
		{
			"no users",
			[]string{},
		},
		{
			"getting 1 and 3",
			[]string{user1.Id, user3.Id},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			users, err := api.GetUsersByIds(testCase.requestedIDs)
			assert.Nil(t, err)
			assert.Equal(t, len(testCase.requestedIDs), len(users))
			for _, user := range users {
				assert.Contains(t, testCase.requestedIDs, user.Id)
			}
		})
	}
}

func TestPluginAPIGetUsersInTeam(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	team1 := th.CreateTeam(t)
	team2 := th.CreateTeam(t)

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user1" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	user2, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user2" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user2)
		require.Nil(t, appErr)
	}()

	user3, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user3" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user3)
		require.Nil(t, appErr)
	}()

	user4, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Password: model.NewTestPassword(),
		Username: "user4" + model.NewId(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user4)
		require.Nil(t, appErr)
	}()

	// Add all users to team 1
	_, appErr := th.App.JoinUserToTeam(th.Context, team1, user1, "")
	require.Nil(t, appErr)
	_, appErr = th.App.JoinUserToTeam(th.Context, team1, user2, "")
	require.Nil(t, appErr)
	_, appErr = th.App.JoinUserToTeam(th.Context, team1, user3, "")
	require.Nil(t, appErr)
	_, appErr = th.App.JoinUserToTeam(th.Context, team1, user4, "")
	require.Nil(t, appErr)

	// Add only user3 and user4 to team 2
	_, appErr = th.App.JoinUserToTeam(th.Context, team2, user3, "")
	require.Nil(t, appErr)
	_, appErr = th.App.JoinUserToTeam(th.Context, team2, user4, "")
	require.Nil(t, appErr)

	testCases := []struct {
		Description   string
		TeamId        string
		Page          int
		PerPage       int
		ExpectedUsers []*model.User
	}{
		{
			"unknown team",
			model.NewId(),
			0,
			0,
			[]*model.User{},
		},
		{
			"team 1, page 0, perPage 10",
			team1.Id,
			0,
			10,
			[]*model.User{user1, user2, user3, user4},
		},
		{
			"team 1, page 0, perPage 2",
			team1.Id,
			0,
			2,
			[]*model.User{user1, user2},
		},
		{
			"team 1, page 1, perPage 2",
			team1.Id,
			1,
			2,
			[]*model.User{user3, user4},
		},
		{
			"team 2, page 0, perPage 10",
			team2.Id,
			0,
			10,
			[]*model.User{user3, user4},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			users, err := api.GetUsersInTeam(testCase.TeamId, testCase.Page, testCase.PerPage)
			assert.Nil(t, err)
			usersMap := make(map[string]bool)
			for _, user := range testCase.ExpectedUsers {
				usersMap[user.Id] = true
			}
			for _, user := range users {
				delete(usersMap, user.Id)
			}
			assert.Empty(t, usersMap)
		})
	}
}

func TestPluginAPIUserCustomStatus(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	user1, err := th.App.CreateUser(th.Context, &model.User{
		Email:    strings.ToLower(model.NewId()) + "success+test@example.com",
		Username: "user_" + model.NewId(),
		Password: model.NewTestPassword(),
	})
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, user1)
		require.Nil(t, appErr)
	}()

	custom := &model.CustomStatus{
		Emoji: "tada",
		Text:  "honk",
	}

	err = api.UpdateUserCustomStatus(user1.Id, custom)
	assert.Nil(t, err)
	userCs, err := th.App.GetCustomStatus(th.Context, user1.Id)
	assert.Nil(t, err)
	assert.Equal(t, custom, userCs)

	custom.Text = ""
	err = api.UpdateUserCustomStatus(user1.Id, custom)
	assert.Nil(t, err)
	userCs, err = th.App.GetCustomStatus(th.Context, user1.Id)
	assert.Nil(t, err)
	assert.Equal(t, custom, userCs)

	custom.Text = "honk"
	custom.Emoji = ""
	err = api.UpdateUserCustomStatus(user1.Id, custom)
	assert.Nil(t, err)
	userCs, err = th.App.GetCustomStatus(th.Context, user1.Id)
	assert.Nil(t, err)
	assert.Equal(t, custom, userCs)

	custom.Text = ""
	err = api.UpdateUserCustomStatus(user1.Id, custom)
	assert.NotNil(t, err)
	assert.Equal(t, err.Error(), "SetCustomStatus: Failed to update the custom status. Please add either emoji or custom text status or both.")

	// Remove custom status
	err = api.RemoveUserCustomStatus(user1.Id)
	assert.Nil(t, err)
	var csClear *model.CustomStatus
	userCs, err = th.App.GetCustomStatus(th.Context, user1.Id)
	assert.Nil(t, err)
	assert.Equal(t, csClear, userCs)
}

func TestPluginAPIGetFile(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	// check a valid file first
	uploadTime := time.Date(2007, 2, 4, 1, 2, 3, 4, time.Local)
	filename := "testGetFile"
	fileData := []byte("Hello World")
	info, err := th.App.DoUploadFile(th.Context, uploadTime, th.BasicTeam.Id, th.BasicChannel.Id, th.BasicUser.Id, filename, fileData, true)
	require.Nil(t, err)
	defer func() {
		err := th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, info.Id)
		require.NoError(t, err)
		appErr := th.App.RemoveFile(info.Path)
		require.Nil(t, appErr)
	}()

	data, err1 := api.GetFile(info.Id)
	require.Nil(t, err1)
	assert.Equal(t, data, fileData)

	// then checking invalid file
	data, err = api.GetFile("../fake/testingApi")
	require.NotNil(t, err)
	require.Nil(t, data)
}

func TestPluginAPIHasPermissionToFileAction(t *testing.T) {
	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	fileActionAPI, ok := any(api).(interface {
		HasPermissionToFileAction(sessionID, fileID, action string) bool
	})
	if !t.Run("method exposure", func(t *testing.T) {
		require.True(t, ok, "PluginAPI must expose HasPermissionToFileAction(sessionID, fileID, action string) bool")
	}) {
		return
	}

	enableSessionAttributesCollection(t, th)
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		cfg.FeatureFlags.PermissionPolicies = true
	})
	th.ConfigStore.SetReadOnlyFF(true)

	activeSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		ExpiresAt: model.GetMillis() + 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)

	expiredSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		ExpiresAt: model.GetMillis() - 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)

	fileInfo := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, fileInfo.Id))
	})

	mockAccessControl := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockAccessControl
	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.ID == th.BasicChannel.Id &&
			req.Action == model.AccessControlPolicyActionDownloadFileAttachment
	})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Once()
	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.ID == th.BasicChannel.Id &&
			req.Action == model.AccessControlPolicyActionUploadFileAttachment &&
			req.Subject.Session == nil
	})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Once()

	tests := []struct {
		name      string
		sessionID string
		fileID    string
		action    string
		expected  bool
	}{
		{
			name:     "missing session",
			fileID:   fileInfo.Id,
			action:   model.AccessControlPolicyActionDownloadFileAttachment,
			expected: false,
		},
		{
			name:      "invalid session",
			sessionID: model.NewId(),
			fileID:    fileInfo.Id,
			action:    model.AccessControlPolicyActionDownloadFileAttachment,
			expected:  false,
		},
		{
			name:      "expired session",
			sessionID: expiredSession.Id,
			fileID:    fileInfo.Id,
			action:    model.AccessControlPolicyActionDownloadFileAttachment,
			expected:  false,
		},
		{
			name:      "unknown file",
			sessionID: activeSession.Id,
			fileID:    model.NewId(),
			action:    model.AccessControlPolicyActionDownloadFileAttachment,
			expected:  false,
		},
		{
			name:      "invalid action",
			sessionID: activeSession.Id,
			fileID:    fileInfo.Id,
			action:    "invalid-action",
			expected:  false,
		},
		{
			name:      "policy deny",
			sessionID: activeSession.Id,
			fileID:    fileInfo.Id,
			action:    model.AccessControlPolicyActionDownloadFileAttachment,
			expected:  false,
		},
		{
			name:      "policy allow without request-scoped session attributes",
			sessionID: activeSession.Id,
			fileID:    fileInfo.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, fileActionAPI.HasPermissionToFileAction(tt.sessionID, tt.fileID, tt.action))
		})
	}
	mockAccessControl.AssertExpectations(t)
}

func TestPluginAPIHasPermissionToChannelAction(t *testing.T) {
	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	channelActionAPI, ok := any(api).(interface {
		HasPermissionToChannelAction(sessionID, channelID, action string) bool
	})
	if !t.Run("method exposure", func(t *testing.T) {
		require.True(t, ok, "PluginAPI must expose HasPermissionToChannelAction(sessionID, channelID, action string) bool")
		var iface plugin.API = api
		require.NotNil(t, iface)
	}) {
		return
	}

	enableSessionAttributesCollection(t, th)
	enableSessionAttributeFields(t, th,
		model.SessionAttributesPropertyFieldNetworkInterfaceType,
		model.SessionAttributesPropertyFieldTLSDDeviceID,
	)
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = false
	})
	th.ConfigStore.SetReadOnlyFF(true)

	activeSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		Roles:     th.BasicUser.Roles,
		ExpiresAt: model.GetMillis() + 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)

	expiredSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		Roles:     th.BasicUser.Roles,
		ExpiresAt: model.GetMillis() - 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)

	revokedSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		Roles:     th.BasicUser.Roles,
		ExpiresAt: model.GetMillis() + 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)
	require.Nil(t, th.App.RevokeSessionById(th.Context, revokedSession.Id))

	dmChannel := th.CreateDmChannel(t, th.BasicUser2)
	gmUser3 := th.CreateUser(t)
	gmChannel := th.CreateGroupChannel(t, th.BasicUser2, gmUser3)
	archivedChannel := th.CreateChannel(t, th.BasicTeam)
	require.Nil(t, th.App.DeleteChannel(th.Context, archivedChannel, th.BasicUser.Id))

	guestUser := th.CreateGuest(t)
	guestSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    guestUser.Id,
		Roles:     guestUser.Roles,
		ExpiresAt: model.GetMillis() + 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)

	deactivatedUser := th.CreateUser(t)
	_, appErr = th.App.UpdateActive(th.Context, deactivatedUser, false)
	require.Nil(t, appErr)
	// Create a surviving unexpired session row after deactivation to verify resolveValidSession
	// rejects deactivated users even if session revocation raced or lagged.
	deactivatedSession, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    deactivatedUser.Id,
		Roles:     deactivatedUser.Roles,
		ExpiresAt: model.GetMillis() + 100000,
		Props:     model.StringMap{},
	})
	require.Nil(t, appErr)

	basicFile := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, basicFile.Id))
	})

	softDeletedPost := th.CreatePost(t, th.BasicChannel)
	softDeletedFile := th.CreateFileInfo(t, th.BasicUser.Id, softDeletedPost.Id, th.BasicChannel.Id)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, softDeletedFile.Id))
	})
	_, storeErr := th.App.Srv().Store().FileInfo().DeleteForPost(th.Context, softDeletedPost.Id)
	require.NoError(t, storeErr)

	// Populate both a client-provided session attribute (which should propagate)
	// and a cached tls_device_id (which must NOT propagate because it is request-scoped).
	require.NoError(t, th.App.Srv().Store().SessionAttribute().Refresh(activeSession.Id, map[string]any{
		model.SessionAttributesPropertyFieldNetworkInterfaceType: "wifi",
		model.SessionAttributesPropertyFieldTLSDDeviceID:         "cached-device-id",
	}, model.GetMillis()))

	mockAccessControl := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockAccessControl

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == th.BasicChannel.Id &&
			req.Subject.ID == th.BasicUser.Id &&
			req.Action == model.AccessControlPolicyActionUploadFileAttachment &&
			req.Subject.Session[model.SessionAttributesPropertyFieldNetworkInterfaceType] == "wifi" &&
			req.Subject.Session[model.SessionAttributesPropertyFieldTLSDDeviceID] == nil &&
			req.Subject.Session[model.SessionAttributesPropertyFieldIPAddress] == nil
	})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Once()

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == th.BasicChannel.Id &&
			req.Action == model.AccessControlPolicyActionDownloadFileAttachment
	})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Once()

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == th.BasicChannel.Id &&
			req.Action == model.AccessControlPolicyActionCreateBurnOnReadPost
	})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Once()

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == dmChannel.Id &&
			req.Action == model.AccessControlPolicyActionUploadFileAttachment
	})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Once()

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == gmChannel.Id &&
			req.Action == model.AccessControlPolicyActionUploadFileAttachment
	})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Once()

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == archivedChannel.Id &&
			req.Action == model.AccessControlPolicyActionDownloadFileAttachment
	})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Once()

	mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
			req.Resource.ID == th.BasicChannel.Id &&
			req.Subject.ID == guestUser.Id &&
			req.Action == model.AccessControlPolicyActionUploadFileAttachment
	})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Once()

	tests := []struct {
		name      string
		sessionID string
		channelID string
		action    string
		expected  bool
	}{
		{
			name:      "empty session",
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "malformed session",
			sessionID: "not-a-valid-id",
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "unknown session",
			sessionID: model.NewId(),
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "session token passed instead of session ID",
			sessionID: activeSession.Token,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "expired session",
			sessionID: expiredSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "revoked session",
			sessionID: revokedSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "deactivated user surviving session",
			sessionID: deactivatedSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "empty channel",
			sessionID: activeSession.Id,
			channelID: "",
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "malformed channel",
			sessionID: activeSession.Id,
			channelID: "not-a-valid-id",
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "unknown channel",
			sessionID: activeSession.Id,
			channelID: model.NewId(),
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "empty action",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    "",
			expected:  false,
		},
		{
			name:      "invalid action",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    "invalid-action",
			expected:  false,
		},
		{
			name:      "membership action disallowed",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionMembership,
			expected:  false,
		},
		{
			name:      "wildcard action disallowed",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    "*",
			expected:  false,
		},
		{
			name:      "upload policy allow with cached client session attribute only",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  true,
		},
		{
			name:      "download policy deny",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionDownloadFileAttachment,
			expected:  false,
		},
		{
			name:      "burn-on-read policy allow",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionCreateBurnOnReadPost,
			expected:  true,
		},
		{
			name:      "DM channel upload policy deny (not exempt)",
			sessionID: activeSession.Id,
			channelID: dmChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "GM channel upload policy deny (not exempt)",
			sessionID: activeSession.Id,
			channelID: gmChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "archived channel download policy allow",
			sessionID: activeSession.Id,
			channelID: archivedChannel.Id,
			action:    model.AccessControlPolicyActionDownloadFileAttachment,
			expected:  true,
		},
		{
			name:      "guest session evaluated against upload policy",
			sessionID: guestSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionUploadFileAttachment,
			expected:  false,
		},
		{
			name:      "channel_read_access allowed when ChannelPermissionActions flag is off",
			sessionID: activeSession.Id,
			channelID: th.BasicChannel.Id,
			action:    model.AccessControlPolicyActionChannelReadAccess,
			expected:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, channelActionAPI.HasPermissionToChannelAction(tt.sessionID, tt.channelID, tt.action))
		})
	}
	mockAccessControl.AssertExpectations(t)

	t.Run("HasPermissionToFileAction rejects deactivated user and soft-deleted file and respects flag-off channel actions", func(t *testing.T) {
		assert.False(t, api.HasPermissionToFileAction(deactivatedSession.Id, basicFile.Id, model.AccessControlPolicyActionDownloadFileAttachment))
		assert.False(t, api.HasPermissionToFileAction(activeSession.Id, softDeletedFile.Id, model.AccessControlPolicyActionDownloadFileAttachment))
		assert.True(t, api.HasPermissionToFileAction(activeSession.Id, basicFile.Id, model.AccessControlPolicyActionChannelReadAccess))
	})

	t.Run("fails closed on ABAC evaluation error", func(t *testing.T) {
		mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.Type == model.AccessControlPolicyTypeChannel &&
				req.Resource.ID == th.BasicChannel.Id &&
				req.Action == model.AccessControlPolicyActionUploadFileAttachment
		})).Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.access_evaluation.app_error", nil, "", http.StatusInternalServerError)).Once()

		assert.False(t, channelActionAPI.HasPermissionToChannelAction(activeSession.Id, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))
		mockAccessControl.AssertExpectations(t)
	})

	t.Run("idle timed out session fails closed while PAT and OAuth sessions remain exempt", func(t *testing.T) {
		staleLastActivity := model.GetMillis() - 10*60*1000

		idleSession, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId:    th.BasicUser.Id,
			Roles:     th.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 100000,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(idleSession.Id, staleLastActivity))

		patSession, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId:    th.BasicUser.Id,
			Roles:     th.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 100000,
			Props: model.StringMap{
				model.SessionPropType: model.SessionTypeUserAccessToken,
			},
		})
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(patSession.Id, staleLastActivity))

		oauthSession, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId:    th.BasicUser.Id,
			Roles:     th.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 100000,
			IsOAuth:   true,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(oauthSession.Id, staleLastActivity))

		th.App.Srv().Platform().ClearUserSessionCache(th.BasicUser.Id)

		prevIdleTimeout := *th.App.Config().ServiceSettings.SessionIdleTimeoutInMinutes
		prevExtendWithActivity := *th.App.Config().ServiceSettings.ExtendSessionLengthWithActivity
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.SessionIdleTimeoutInMinutes = new(5)
			cfg.ServiceSettings.ExtendSessionLengthWithActivity = new(false)
		})
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.ServiceSettings.SessionIdleTimeoutInMinutes = new(prevIdleTimeout)
				cfg.ServiceSettings.ExtendSessionLengthWithActivity = new(prevExtendWithActivity)
			})
		})

		assert.False(t, channelActionAPI.HasPermissionToChannelAction(idleSession.Id, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))

		mockAccessControl.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == th.BasicChannel.Id &&
				req.Subject.ID == th.BasicUser.Id &&
				req.Action == model.AccessControlPolicyActionUploadFileAttachment
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Twice()

		assert.True(t, channelActionAPI.HasPermissionToChannelAction(patSession.Id, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))
		assert.True(t, channelActionAPI.HasPermissionToChannelAction(oauthSession.Id, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))
		mockAccessControl.AssertExpectations(t)
	})

	t.Run("channel permission actions follow core channel-access enforcement", func(t *testing.T) {
		thCh := Setup(t).InitBasic(t)
		chAPI := thCh.SetupPluginAPI()
		chMock := &mocks.AccessControlServiceInterface{}
		thCh.App.Srv().ch.AccessControl = chMock

		thCh.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		thCh.ConfigStore.SetReadOnlyFF(false)
		thCh.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.ChannelPermissionActions = true
		})
		thCh.ConfigStore.SetReadOnlyFF(true)

		userSession, appErr := thCh.App.CreateSession(thCh.Context, &model.Session{
			UserId:    thCh.BasicUser.Id,
			Roles:     thCh.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 100000,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)

		adminSession, appErr := thCh.App.CreateSession(thCh.Context, &model.Session{
			UserId:    thCh.SystemAdminUser.Id,
			Roles:     thCh.SystemAdminUser.Roles,
			ExpiresAt: model.GetMillis() + 100000,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)

		chDM := thCh.CreateDmChannel(t, thCh.BasicUser2)
		chGMUser := thCh.CreateUser(t)
		chGM := thCh.CreateGroupChannel(t, thCh.BasicUser2, chGMUser)

		dmFile := thCh.CreateFileInfo(t, thCh.BasicUser.Id, "", chDM.Id)
		t.Cleanup(func() {
			require.NoError(t, thCh.App.Srv().Store().FileInfo().PermanentDelete(thCh.Context, dmFile.Id))
		})
		chFile := thCh.CreateFileInfo(t, thCh.BasicUser.Id, "", thCh.BasicChannel.Id)
		t.Cleanup(func() {
			require.NoError(t, thCh.App.Srv().Store().FileInfo().PermanentDelete(thCh.Context, chFile.Id))
		})

		// DM and GM channels are exempt from channel_read_access / channel_write_access / channel_management_access
		// for both HasPermissionToChannelAction and HasPermissionToFileAction.
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, chDM.Id, model.AccessControlPolicyActionChannelReadAccess))
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, chDM.Id, model.AccessControlPolicyActionChannelWriteAccess))
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, chDM.Id, model.AccessControlPolicyActionChannelManagementAccess))
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, chGM.Id, model.AccessControlPolicyActionChannelReadAccess))
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, chGM.Id, model.AccessControlPolicyActionChannelWriteAccess))
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, chGM.Id, model.AccessControlPolicyActionChannelManagementAccess))
		assert.True(t, chAPI.HasPermissionToFileAction(userSession.Id, dmFile.Id, model.AccessControlPolicyActionChannelReadAccess))
		assert.True(t, chAPI.HasPermissionToFileAction(userSession.Id, dmFile.Id, model.AccessControlPolicyActionChannelWriteAccess))
		assert.True(t, chAPI.HasPermissionToFileAction(userSession.Id, dmFile.Id, model.AccessControlPolicyActionChannelManagementAccess))

		// Governed channel_read_access denies when PDP denies (both channel and file APIs).
		chMock.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).
			Return(true, (*model.AppError)(nil)).Twice()
		chMock.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == thCh.BasicChannel.Id &&
				req.Action == model.AccessControlPolicyActionChannelReadAccess &&
				req.Subject.ID == thCh.BasicUser.Id
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Twice()
		assert.False(t, chAPI.HasPermissionToChannelAction(userSession.Id, thCh.BasicChannel.Id, model.AccessControlPolicyActionChannelReadAccess))
		assert.False(t, chAPI.HasPermissionToFileAction(userSession.Id, chFile.Id, model.AccessControlPolicyActionChannelReadAccess))

		// Governed channel_write_access allows when PDP allows.
		chMock.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelWriteAccess).
			Return(true, (*model.AppError)(nil)).Once()
		chMock.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == thCh.BasicChannel.Id &&
				req.Action == model.AccessControlPolicyActionChannelWriteAccess &&
				req.Subject.ID == thCh.BasicUser.Id
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Once()
		assert.True(t, chAPI.HasPermissionToChannelAction(userSession.Id, thCh.BasicChannel.Id, model.AccessControlPolicyActionChannelWriteAccess))

		// Governed channel_management_access denies regular user, exempts system admin (both channel and file APIs).
		chMock.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelManagementAccess).
			Return(true, (*model.AppError)(nil)).Times(3)
		chMock.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == thCh.BasicChannel.Id &&
				req.Action == model.AccessControlPolicyActionChannelManagementAccess &&
				req.Subject.ID == thCh.BasicUser.Id
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil)).Once()
		assert.False(t, chAPI.HasPermissionToChannelAction(userSession.Id, thCh.BasicChannel.Id, model.AccessControlPolicyActionChannelManagementAccess))
		assert.True(t, chAPI.HasPermissionToChannelAction(adminSession.Id, thCh.BasicChannel.Id, model.AccessControlPolicyActionChannelManagementAccess))
		assert.True(t, chAPI.HasPermissionToFileAction(adminSession.Id, chFile.Id, model.AccessControlPolicyActionChannelManagementAccess))

		// Governed channel_read_access fails closed on evaluation error.
		chMock.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).
			Return(true, (*model.AppError)(nil)).Once()
		chMock.On("AccessEvaluation", mock.Anything, mock.Anything).
			Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.access_evaluation.app_error", nil, "", http.StatusInternalServerError)).Once()
		assert.False(t, chAPI.HasPermissionToChannelAction(userSession.Id, thCh.BasicChannel.Id, model.AccessControlPolicyActionChannelReadAccess))

		chMock.AssertExpectations(t)
	})

	t.Run("ABAC disabled allows valid inputs and still rejects invalid inputs", func(t *testing.T) {
		thOff := Setup(t).InitBasic(t)
		offAPI := thOff.SetupPluginAPI()
		thOff.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(false)
		})

		offSession, appErr := thOff.App.CreateSession(thOff.Context, &model.Session{
			UserId:    thOff.BasicUser.Id,
			Roles:     thOff.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 100000,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)

		assert.True(t, offAPI.HasPermissionToChannelAction(offSession.Id, thOff.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))
		assert.False(t, offAPI.HasPermissionToChannelAction(offSession.Id, model.NewId(), model.AccessControlPolicyActionUploadFileAttachment))
		assert.False(t, offAPI.HasPermissionToChannelAction(model.NewId(), thOff.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))
		assert.False(t, offAPI.HasPermissionToChannelAction(offSession.Id, thOff.BasicChannel.Id, "invalid-action"))
	})
}

func TestPluginAPIGetFileInfos(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	fileInfo1, err := th.App.DoUploadFile(th.Context,
		time.Date(2020, 1, 1, 1, 1, 1, 1, time.UTC),
		th.BasicTeam.Id,
		th.BasicChannel.Id,
		th.BasicUser.Id,
		"testFile1",
		[]byte("testfile1 Content"),
		true,
	)
	require.Nil(t, err)
	defer func() {
		err := th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, fileInfo1.Id)
		require.NoError(t, err)
		appErr := th.App.RemoveFile(fileInfo1.Path)
		require.Nil(t, appErr)
	}()

	fileInfo2, err := th.App.DoUploadFile(th.Context,
		time.Date(2020, 1, 2, 1, 1, 1, 1, time.UTC),
		th.BasicTeam.Id,
		th.BasicChannel.Id,
		th.BasicUser2.Id,
		"testFile2",
		[]byte("testfile2 Content"),
		true,
	)
	require.Nil(t, err)
	defer func() {
		err := th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, fileInfo2.Id)
		require.NoError(t, err)
		appErr := th.App.RemoveFile(fileInfo2.Path)
		require.Nil(t, appErr)
	}()

	fileInfo3, err := th.App.DoUploadFile(th.Context,
		time.Date(2020, 1, 3, 1, 1, 1, 1, time.UTC),
		th.BasicTeam.Id,
		th.BasicChannel.Id,
		th.BasicUser.Id,
		"testFile3",
		[]byte("testfile3 Content"),
		true,
	)
	require.Nil(t, err)
	defer func() {
		err := th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, fileInfo3.Id)
		require.NoError(t, err)
		appErr := th.App.RemoveFile(fileInfo3.Path)
		require.Nil(t, appErr)
	}()

	_, err = api.CreatePost(&model.Post{
		Message:   "testFile1",
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		FileIds:   model.StringArray{fileInfo1.Id},
	})
	require.Nil(t, err)

	_, err = api.CreatePost(&model.Post{
		Message:   "testFile2",
		UserId:    th.BasicUser2.Id,
		ChannelId: th.BasicChannel.Id,
		FileIds:   model.StringArray{fileInfo2.Id},
	})
	require.Nil(t, err)

	t.Run("get file infos with no options 2nd page of 1 per page", func(t *testing.T) {
		fileInfos, err := api.GetFileInfos(1, 1, nil)
		require.Nil(t, err)
		require.Len(t, fileInfos, 1)
	})
	t.Run("get file infos filtered by user", func(t *testing.T) {
		fileInfos, err := api.GetFileInfos(0, 5, &model.GetFileInfosOptions{
			UserIds: []string{th.BasicUser.Id},
		})
		require.Nil(t, err)
		require.Len(t, fileInfos, 2)
	})
	t.Run("get file infos filtered by channel ordered by created at descending", func(t *testing.T) {
		fileInfos, err := api.GetFileInfos(0, 5, &model.GetFileInfosOptions{
			ChannelIds:     []string{th.BasicChannel.Id},
			SortBy:         model.FileinfoSortByCreated,
			SortDescending: true,
		})
		require.Nil(t, err)
		require.Len(t, fileInfos, 2)
		require.Equal(t, fileInfos[0].Id, fileInfo2.Id)
		require.Equal(t, fileInfos[1].Id, fileInfo1.Id)
	})
}

func TestPluginAPISavePluginConfig(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	manifest := &model.Manifest{
		Id: "pluginid",
		SettingsSchema: &model.PluginSettingsSchema{
			Settings: []*model.PluginSetting{
				{Key: "MyStringSetting", Type: "text"},
				{Key: "MyIntSetting", Type: "text"},
				{Key: "MyBoolSetting", Type: "bool"},
			},
		},
	}

	api := NewPluginAPI(th.App, th.Context, manifest)

	pluginConfigJsonString := `{"mystringsetting": "str", "MyIntSetting": 32, "myboolsetting": true}`

	var pluginConfig map[string]any
	err := json.Unmarshal([]byte(pluginConfigJsonString), &pluginConfig)
	require.NoError(t, err)

	appErr := api.SavePluginConfig(pluginConfig)
	require.Nil(t, appErr)

	type Configuration struct {
		MyStringSetting string
		MyIntSetting    int
		MyBoolSetting   bool
	}

	savedConfiguration := new(Configuration)
	err = api.LoadPluginConfiguration(savedConfiguration)
	require.NoError(t, err)

	expectedConfiguration := new(Configuration)
	err = json.Unmarshal([]byte(pluginConfigJsonString), &expectedConfiguration)
	require.NoError(t, err)

	assert.Equal(t, expectedConfiguration, savedConfiguration)
}

func TestPluginAPISavePluginConfigPreservesOtherPlugins(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	otherPluginConfig := map[string]any{
		"setting1": "value1",
		"setting2": "value2",
	}
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins["otherplugin"] = otherPluginConfig
	})

	manifest := &model.Manifest{
		Id: "pluginid",
		SettingsSchema: &model.PluginSettingsSchema{
			Settings: []*model.PluginSetting{
				{Key: "MyStringSetting", Type: "text"},
			},
		},
	}

	api := NewPluginAPI(th.App, th.Context, manifest)

	pluginConfig := map[string]any{"mystringsetting": "str"}
	appErr := api.SavePluginConfig(pluginConfig)
	require.Nil(t, appErr)

	cfg := th.App.Config()
	assert.Contains(t, cfg.PluginSettings.Plugins, "otherplugin")
	assert.Equal(t, otherPluginConfig, cfg.PluginSettings.Plugins["otherplugin"])
}

func TestPluginAPILoadPluginConfiguration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	var pluginJson map[string]any
	err := json.Unmarshal([]byte(`{"mystringsetting": "str", "MyIntSetting": 32, "myBoolsetting": true}`), &pluginJson)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins["testloadpluginconfig"] = pluginJson
	})

	fullPath := filepath.Join(server.GetPackagePath(), "channels", "app", "plugin_api_tests", "manual.test_load_configuration_plugin", "main.go")

	err = pluginAPIHookTest(t, th, fullPath, "testloadpluginconfig", `{
		"settings": [
			{
				"key": "MyStringSetting",
				"type": "text"
			},
			{
				"key": "MyIntSetting",
				"type": "text"
			},
			{
				"key": "MyBoolSetting",
				"type": "bool"
			}
		]
	}`)
	require.NoError(t, err)
}

func TestPluginAPILoadPluginConfigurationDefaults(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	var pluginJson map[string]any
	err := json.Unmarshal([]byte(`{"mystringsetting": "override"}`), &pluginJson)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins["testloadpluginconfig"] = pluginJson
	})

	fullPath := filepath.Join(server.GetPackagePath(), "channels", "app", "plugin_api_tests", "manual.test_load_configuration_defaults_plugin", "main.go")

	err = pluginAPIHookTest(t, th, fullPath, "testloadpluginconfig", `{
		"settings": [
			{
				"key": "MyStringSetting",
				"type": "text",
				"default": "notthis"
			},
			{
				"key": "MyIntSetting",
				"type": "text",
				"default": 35
			},
			{
				"key": "MyBoolSetting",
				"type": "bool",
				"default": true
			}
		]
	}`)

	require.NoError(t, err)
}

func TestPluginAPILoadPluginConfigurationDefaultsFromSections(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	var pluginJson map[string]any
	err := json.Unmarshal([]byte(`{"mysectionstringsetting": "override"}`), &pluginJson)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins["testsectiondefaults"] = pluginJson
	})

	manifest := &model.Manifest{
		Id: "testsectiondefaults",
		SettingsSchema: &model.PluginSettingsSchema{
			Sections: []*model.PluginSettingsSection{
				{
					Key: "section1",
					Settings: []*model.PluginSetting{
						{Key: "MySectionStringSetting", Type: "text", Default: "notthis"},
						{Key: "MySectionIntSetting", Type: "text", Default: float64(42)},
						{Key: "MySectionBoolSetting", Type: "bool", Default: true},
					},
				},
			},
		},
	}

	api := NewPluginAPI(th.App, th.Context, manifest)

	var dest struct {
		MySectionStringSetting string
		MySectionIntSetting    int
		MySectionBoolSetting   bool
	}
	err = api.LoadPluginConfiguration(&dest)
	require.NoError(t, err)

	assert.Equal(t, "override", dest.MySectionStringSetting) // saved config overrides default
	assert.Equal(t, 42, dest.MySectionIntSetting)            // default applied from section
	assert.True(t, dest.MySectionBoolSetting)                // default applied from section
}

func TestPluginAPILoadPluginConfigurationDefaultsMixed(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	var pluginJson map[string]any
	err := json.Unmarshal([]byte(`{"toplevelsetting": "saved_value"}`), &pluginJson)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins["testmixeddefaults"] = pluginJson
	})

	manifest := &model.Manifest{
		Id: "testmixeddefaults",
		SettingsSchema: &model.PluginSettingsSchema{
			Settings: []*model.PluginSetting{
				{Key: "TopLevelSetting", Type: "text", Default: "top_default"},
				{Key: "TopLevelBool", Type: "bool", Default: true},
			},
			Sections: []*model.PluginSettingsSection{
				{
					Key: "section1",
					Settings: []*model.PluginSetting{
						{Key: "SectionSetting", Type: "text", Default: "section_default"},
						{Key: "SectionInt", Type: "text", Default: float64(99)},
					},
				},
			},
		},
	}

	api := NewPluginAPI(th.App, th.Context, manifest)

	var dest struct {
		TopLevelSetting string
		TopLevelBool    bool
		SectionSetting  string
		SectionInt      int
	}
	err = api.LoadPluginConfiguration(&dest)
	require.NoError(t, err)

	// Top-level: saved config overrides default
	assert.Equal(t, "saved_value", dest.TopLevelSetting)
	// Top-level: default applied
	assert.True(t, dest.TopLevelBool)
	// Section: default applied
	assert.Equal(t, "section_default", dest.SectionSetting)
	// Section: default applied
	assert.Equal(t, 99, dest.SectionInt)
}

func TestPluginAPIGetPlugins(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	pluginCode := `
    package main

    import (
      "github.com/mattermost/mattermost/server/public/plugin"
    )

    type MyPlugin struct {
      plugin.MattermostPlugin
    }

    func main() {
      plugin.ClientMain(&MyPlugin{})
    }
  `

	pluginDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	webappPluginDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	defer os.RemoveAll(pluginDir)
	defer os.RemoveAll(webappPluginDir)

	env, err := plugin.NewEnvironment(th.NewPluginAPI, NewDriverImpl(th.Server), pluginDir, webappPluginDir, th.App.Log(), nil)
	require.NoError(t, err)

	pluginIDs := []string{"pluginid1", "pluginid2", "pluginid3"}
	var pluginManifests []*model.Manifest
	for _, pluginID := range pluginIDs {
		backend := filepath.Join(pluginDir, pluginID, "backend.exe")
		utils.CompileGo(t, pluginCode, backend)

		err := os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), fmt.Appendf(nil, `{"id": "%s", "server": {"executable": "backend.exe"}}`, pluginID), 0600)
		require.NoError(t, err)
		manifest, activated, reterr := env.Activate(pluginID)

		require.NoError(t, reterr)
		require.NotNil(t, manifest)
		require.True(t, activated)
		pluginManifests = append(pluginManifests, manifest)
	}
	th.App.ch.SetPluginsEnvironment(env)

	// Deactivate the last one for testing
	success := env.Deactivate(pluginIDs[len(pluginIDs)-1])
	require.True(t, success)

	// check existing user first
	plugins, appErr := api.GetPlugins()
	assert.Nil(t, appErr)
	assert.NotEmpty(t, plugins)
	assert.Equal(t, pluginManifests, plugins)
}

func TestPluginAPIInstallPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	tarData, err := os.ReadFile(filepath.Join(server.GetPackagePath(), "tests", "testplugin.tar.gz"))
	require.NoError(t, err)

	_, appErr := api.InstallPlugin(bytes.NewReader(tarData), true)
	assert.NotNil(t, appErr, "should not allow upload if upload disabled")
	assert.Equal(t, appErr.Error(), "installPlugin: Plugins and/or plugin uploads have been disabled.")

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.EnableUploads = true
	})

	reservedBundle := makeInMemoryGzipTarFile(t, []testFile{
		{"plugin.json", `{"id":"com.mattermost.server","version":"1.0.0","webapp":{"bundle_path":"main.js"}}`},
		{"main.js", "// reserved fixture"},
	})
	reservedManifest, appErr := api.InstallPlugin(reservedBundle, true)
	require.NotNil(t, appErr)
	require.Equal(t, "app.plugin.reserved_id.app_error", appErr.Id)
	require.Nil(t, reservedManifest)
	stored, appErr := th.App.FileExists(getBundleStorePath(model.CoreServerPluginID))
	require.Nil(t, appErr)
	require.False(t, stored)

	manifest, appErr := api.InstallPlugin(bytes.NewReader(tarData), true)
	defer os.RemoveAll("plugins/testplugin")
	require.Nil(t, appErr)
	assert.Equal(t, "testplugin", manifest.Id)

	// Successfully installed
	pluginsResp, appErr := api.GetPlugins()
	require.Nil(t, appErr)

	found := false
	for _, m := range pluginsResp {
		if m.Id == manifest.Id {
			found = true
		}
	}

	assert.True(t, found)
}

func TestInstallPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	// TODO(ilgooz): remove this setup func to use existent setupPluginAPITest().
	// following setupTest() func is a modified version of setupPluginAPITest().
	// we need a modified version of setupPluginAPITest() because it wasn't possible to use it directly here
	// since it removes plugin dirs right after it returns, does not update App configs with the plugin
	// dirs and this behavior tends to break this test as a result.
	setupTest := func(t *testing.T, pluginCode string, pluginManifest string, pluginID string, app *App, rctx request.CTX) (func(), string) {
		pluginDir, err := os.MkdirTemp("", "")
		require.NoError(t, err)
		webappPluginDir, err := os.MkdirTemp("", "")
		require.NoError(t, err)

		app.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Directory = pluginDir
			*cfg.PluginSettings.ClientDirectory = webappPluginDir
		})

		newPluginAPI := func(manifest *model.Manifest) plugin.API {
			return app.NewPluginAPI(rctx, manifest)
		}

		env, err := plugin.NewEnvironment(newPluginAPI, NewDriverImpl(app.Srv()), pluginDir, webappPluginDir, app.Log(), nil)
		require.NoError(t, err)

		app.ch.SetPluginsEnvironment(env)

		backend := filepath.Join(pluginDir, pluginID, "backend.exe")
		utils.CompileGo(t, pluginCode, backend)

		err = os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), []byte(pluginManifest), 0600)
		require.NoError(t, err)
		manifest, activated, reterr := env.Activate(pluginID)
		require.NoError(t, reterr)
		require.NotNil(t, manifest)
		require.True(t, activated)

		return func() {
			os.RemoveAll(pluginDir)
			os.RemoveAll(webappPluginDir)
		}, pluginDir
	}

	th := Setup(t)

	// start an http server to serve plugin's tarball to the test.
	ts := httptest.NewServer(http.FileServer(http.Dir(filepath.Join(server.GetPackagePath(), "tests"))))
	defer ts.Close()

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.EnableUploads = true
		cfg.PluginSettings.Plugins["testinstallplugin"] = map[string]any{
			"DownloadURL": ts.URL + "/testplugin.tar.gz",
		}
	})

	tearDown, _ := setupTest(t,
		`
		package main

		import (
			"net/http"

			"github.com/pkg/errors"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type configuration struct {
			DownloadURL string
		}

		type Plugin struct {
			plugin.MattermostPlugin

			configuration configuration
		}

		func (p *Plugin) OnConfigurationChange() error {
			if err := p.API.LoadPluginConfiguration(&p.configuration); err != nil {
				return err
			}
			return nil
		}

		func (p *Plugin) OnActivate() error {
			resp, err := http.Get(p.configuration.DownloadURL)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			_, aerr := p.API.InstallPlugin(resp.Body, true)
			if aerr != nil {
				return errors.Wrap(aerr, "cannot install plugin")
			}
			return nil
		}

		func main() {
			plugin.ClientMain(&Plugin{})
		}

	`,
		`{"id": "testinstallplugin", "server": {"executable": "backend.exe"}, "settings_schema": {
		"settings": [
			{
				"key": "DownloadURL",
				"type": "text"
			}
		]
	}}`, "testinstallplugin", th.App, th.Context)
	defer tearDown()

	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("testinstallplugin")
	require.NoError(t, err)

	err = hooks.OnActivate()
	require.NoError(t, err)

	plugins, aerr := th.App.GetPlugins()
	require.Nil(t, aerr)
	require.Len(t, plugins.Inactive, 1)
	require.Equal(t, "testplugin", plugins.Inactive[0].Id)
}

func TestPluginAPIGetTeamIcon(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	// Create an 128 x 128 image
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	// Draw a red dot at (2, 3)
	img.Set(2, 3, color.RGBA{255, 0, 0, 255})
	buf := new(bytes.Buffer)
	err := png.Encode(buf, img)
	require.NoError(t, err)
	dataBytes := buf.Bytes()
	fileReader := bytes.NewReader(dataBytes)

	// Set the Team Icon
	appErr := th.App.SetTeamIconFromFile(th.Context, th.BasicTeam, fileReader)
	require.Nil(t, appErr)

	// Get the team icon to check
	teamIcon, appErr := api.GetTeamIcon(th.BasicTeam.Id)
	require.Nil(t, appErr)
	require.NotEmpty(t, teamIcon)

	colorful := color.NRGBA{255, 0, 0, 255}
	byteReader := bytes.NewReader(teamIcon)
	img2, _, err2 := image.Decode(byteReader)
	require.NoError(t, err2)
	require.Equal(t, img2.At(2, 3), colorful)
}

func TestPluginAPISetTeamIcon(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	// Create an 128 x 128 image
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	// Draw a red dot at (2, 3)
	img.Set(2, 3, color.RGBA{255, 0, 0, 255})
	buf := new(bytes.Buffer)
	err := png.Encode(buf, img)
	require.NoError(t, err)
	dataBytes := buf.Bytes()

	// Set the user profile image
	appErr := api.SetTeamIcon(th.BasicTeam.Id, dataBytes)
	require.Nil(t, appErr)

	// Get the user profile image to check
	teamIcon, appErr := api.GetTeamIcon(th.BasicTeam.Id)
	require.Nil(t, appErr)
	require.NotEmpty(t, teamIcon)

	colorful := color.NRGBA{255, 0, 0, 255}
	byteReader := bytes.NewReader(teamIcon)
	img2, _, err2 := image.Decode(byteReader)
	require.NoError(t, err2)
	require.Equal(t, img2.At(2, 3), colorful)
}

func TestPluginAPIRemoveTeamIcon(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	// Create an 128 x 128 image
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))

	// Draw a red dot at (2, 3)
	img.Set(2, 3, color.RGBA{255, 0, 0, 255})
	buf := new(bytes.Buffer)
	err1 := png.Encode(buf, img)
	require.NoError(t, err1)
	dataBytes := buf.Bytes()
	fileReader := bytes.NewReader(dataBytes)

	// Set the Team Icon
	err := th.App.SetTeamIconFromFile(th.Context, th.BasicTeam, fileReader)
	require.Nil(t, err)
	err = api.RemoveTeamIcon(th.BasicTeam.Id)
	require.Nil(t, err)
}

func pluginAPIHookTest(t *testing.T, th *TestHelper, fileName string, id string, settingsSchema string) error {
	data, err := os.ReadFile(fileName)
	if err != nil {
		return err
	}
	code := string(data)
	schema := `{"settings": [ ]	}`
	if settingsSchema != "" {
		schema = settingsSchema
	}
	th.App.ch.srv.platform.SetSqlStore(th.GetSqlStore()) // TODO: platform: check if necessary
	setupPluginAPITest(t, code,
		fmt.Sprintf(`{"id": "%v", "server": {"executable": "backend.exe"}, "settings_schema": %v}`, id, schema),
		id, th.App, th.Context)
	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin(id)
	require.NoError(t, err)
	require.NotNil(t, hooks)

	runHook := func() error {
		_, ret := hooks.MessageWillBePosted(nil, nil)
		if ret != "OK" {
			return errors.New(ret)
		}
		return nil
	}

	// SendMail + Inbucket delivery is async; under CI load the plugin's internal
	// RetryInbucket window can expire before the message is visible.
	if id == "test_send_mail_plugin" {
		require.Eventually(t, func() bool {
			return runHook() == nil
		}, 90*time.Second, 2*time.Second)
		return nil
	}

	return runHook()
}

// This is a meta-test function. It does the following:
// 1. Scans "tests/plugin_tests" folder
// 2. For each folder - compiles the main.go inside and executes it, validating it's result
// 3. If folder starts with "manual." it is skipped ("manual." tests executed in other part of this file)
// 4. Before compiling the main.go file is passed through templating and the following values are available in the template: BasicUser, BasicUser2, BasicChannel, BasicTeam, BasicPost
// 5. Successfully running test should return nil, "OK". Any other returned string is considered and error

func TestBasicAPIPlugins(t *testing.T) {
	mainHelper.Parallel(t)
	defaultSchema := getDefaultPluginSettingsSchema()
	testFolder := filepath.Join(server.GetPackagePath(), "channels", "app", "plugin_api_tests")
	dirs, err := os.ReadDir(testFolder)
	require.NoError(t, err, "Cannot read test folder %v", testFolder)
	for _, dir := range dirs {
		d := dir.Name()
		if dir.IsDir() && !strings.HasPrefix(d, "manual.") {
			t.Run(d, func(t *testing.T) {
				mainHelper.Parallel(t)

				mainPath := filepath.Join(testFolder, d, "main.go")
				_, err := os.Stat(mainPath)
				require.NoError(t, err, "Cannot find plugin main file at %v", mainPath)
				th := Setup(t).InitBasic(t).DeleteBots(t)

				setDefaultPluginConfig(th, dir.Name())
				err = pluginAPIHookTest(t, th, mainPath, dir.Name(), defaultSchema)
				require.NoError(t, err)
			})
		}
	}
}

func TestPluginAPIKVCompareAndSet(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	testCases := []struct {
		Description   string
		ExpectedValue []byte
	}{
		{
			Description:   "Testing non-nil, non-empty value",
			ExpectedValue: []byte("value1"),
		},
		{
			Description:   "Testing empty value",
			ExpectedValue: []byte(""),
		},
	}

	for i, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			expectedKey := fmt.Sprintf("Key%d", i)
			expectedValueEmpty := []byte("")
			expectedValue1 := testCase.ExpectedValue
			expectedValue2 := []byte("value2")
			expectedValue3 := []byte("value3")

			// Attempt update using an incorrect old value
			updated, err := api.KVCompareAndSet(expectedKey, expectedValue2, expectedValue1)
			require.Nil(t, err)
			require.False(t, updated)

			// Make sure no key is already created
			value, err := api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Nil(t, value)

			// Insert using nil old value
			updated, err = api.KVCompareAndSet(expectedKey, nil, expectedValue1)
			require.Nil(t, err)
			require.True(t, updated)

			// Get inserted value
			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue1, value)

			// Attempt to insert again using nil old value
			updated, err = api.KVCompareAndSet(expectedKey, nil, expectedValue2)
			require.Nil(t, err)
			require.False(t, updated)

			// Get old value to assert nothing has changed
			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue1, value)

			// Update using correct old value
			updated, err = api.KVCompareAndSet(expectedKey, expectedValue1, expectedValue2)
			require.Nil(t, err)
			require.True(t, updated)

			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue2, value)

			// Update using incorrect old value
			updated, err = api.KVCompareAndSet(expectedKey, []byte("incorrect"), expectedValue3)
			require.Nil(t, err)
			require.False(t, updated)

			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue2, value)

			// Update using nil old value
			updated, err = api.KVCompareAndSet(expectedKey, nil, expectedValue3)
			require.Nil(t, err)
			require.False(t, updated)

			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue2, value)

			// Update using empty old value
			updated, err = api.KVCompareAndSet(expectedKey, expectedValueEmpty, expectedValue3)
			require.Nil(t, err)
			require.False(t, updated)

			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue2, value)
		})
	}
}

func TestPluginAPIKVCompareAndDelete(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	testCases := []struct {
		Description   string
		ExpectedValue []byte
	}{
		{
			Description:   "Testing non-nil, non-empty value",
			ExpectedValue: []byte("value1"),
		},
		{
			Description:   "Testing empty value",
			ExpectedValue: []byte(""),
		},
	}

	for i, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			expectedKey := fmt.Sprintf("Key%d", i)
			expectedValue1 := testCase.ExpectedValue
			expectedValue2 := []byte("value2")

			// Set the value
			err := api.KVSet(expectedKey, expectedValue1)
			require.Nil(t, err)

			// Attempt delete using an incorrect old value
			deleted, err := api.KVCompareAndDelete(expectedKey, expectedValue2)
			require.Nil(t, err)
			require.False(t, deleted)

			// Make sure the value is still there
			value, err := api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Equal(t, expectedValue1, value)

			// Attempt delete using the proper value
			deleted, err = api.KVCompareAndDelete(expectedKey, expectedValue1)
			require.Nil(t, err)
			require.True(t, deleted)

			// Verify it's deleted
			value, err = api.KVGet(expectedKey)
			require.Nil(t, err)
			require.Nil(t, value)
		})
	}
}

func TestPluginCreateBot(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	bot, err := api.CreateBot(&model.Bot{
		Username:    "a" + model.NewRandomString(10),
		DisplayName: "bot",
		Description: "bot",
	})
	require.Nil(t, err)

	_, err = api.CreateBot(&model.Bot{
		Username:    "a" + model.NewRandomString(10),
		OwnerId:     bot.UserId,
		DisplayName: "bot2",
		Description: "bot2",
	})
	require.NotNil(t, err)
}

func TestPluginCreatePostWithUploadedFile(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	data := []byte("Hello World")
	channelID := th.BasicChannel.Id
	filename := "testGetFile"
	fileInfo, err := api.UploadFile(data, channelID, filename)
	require.Nil(t, err)
	defer func() {
		err := th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, fileInfo.Id)
		require.NoError(t, err)
		appErr := th.App.RemoveFile(fileInfo.Path)
		require.Nil(t, appErr)
	}()

	actualData, err := api.GetFile(fileInfo.Id)
	require.Nil(t, err)
	assert.Equal(t, data, actualData)

	userID := th.BasicUser.Id
	post, err := api.CreatePost(&model.Post{
		Message:   "test",
		UserId:    userID,
		ChannelId: channelID,
		FileIds:   model.StringArray{fileInfo.Id},
	})
	require.Nil(t, err)
	assert.Equal(t, model.StringArray{fileInfo.Id}, post.FileIds)

	actualPost, err := api.GetPost(post.Id)
	require.Nil(t, err)
	assert.Equal(t, model.StringArray{fileInfo.Id}, actualPost.FileIds)
}

func TestPluginCreatePostAddsFromPluginProp(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	channelID := th.BasicChannel.Id
	userID := th.BasicUser.Id
	post, err := api.CreatePost(&model.Post{
		Message:   "test",
		ChannelId: channelID,
		UserId:    userID,
	})
	require.Nil(t, err)

	actualPost, err := api.GetPost(post.Id)
	require.Nil(t, err)
	assert.Equal(t, "true", actualPost.GetProp(model.PostPropsFromPlugin))
}

func TestPluginCreatePostAlwaysStripsUsernameIconOverride(t *testing.T) {
	// Plugin-authored override_* is always stripped, regardless of
	// EnablePostUsernameOverride/EnablePostIconOverride: no render path
	// (GetSenderName, user_profile.tsx, post_profile_picture.tsx, avatar.tsx,
	// commented_on.tsx) honors from_plugin the way it honors from_webhook, so
	// CreatePost's re-injection is scoped to FromIncomingWebhook only. The
	// config toggle must not be able to reactivate a capability plugins never
	// have.
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	t.Run("stripped with overrides disabled (default)", func(t *testing.T) {
		post, err := api.CreatePost(&model.Post{
			Message:   "test",
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername:  "PluginBot",
				model.PostPropsOverrideIconURL:   "http://plugin/icon.png",
				model.PostPropsOverrideIconEmoji: ":plugin:",
			},
		})
		require.Nil(t, err)

		actualPost, err := api.GetPost(post.Id)
		require.Nil(t, err)
		assert.Nil(t, actualPost.GetProp(model.PostPropsOverrideUsername))
		assert.Nil(t, actualPost.GetProp(model.PostPropsOverrideIconURL))
		assert.Nil(t, actualPost.GetProp(model.PostPropsOverrideIconEmoji))
	})

	t.Run("still stripped with overrides enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnablePostUsernameOverride = true
			*cfg.ServiceSettings.EnablePostIconOverride = true
		})
		defer th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnablePostUsernameOverride = false
			*cfg.ServiceSettings.EnablePostIconOverride = false
		})

		post, err := api.CreatePost(&model.Post{
			Message:   "test",
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername:  "PluginBot",
				model.PostPropsOverrideIconURL:   "http://plugin/icon.png",
				model.PostPropsOverrideIconEmoji: ":plugin:",
			},
		})
		require.Nil(t, err)

		actualPost, err := api.GetPost(post.Id)
		require.Nil(t, err)
		assert.Nil(t, actualPost.GetProp(model.PostPropsOverrideUsername), "config toggle must not reactivate plugin override display")
		assert.Nil(t, actualPost.GetProp(model.PostPropsOverrideIconURL))
		assert.Nil(t, actualPost.GetProp(model.PostPropsOverrideIconEmoji))
	})
}

func TestPluginUpdatePostAlwaysStripsUsernameIconOverride(t *testing.T) {
	// Same as CreatePost: PluginAPI.UpdatePost is not granted
	// AllowIdentityPropsUpdate, so a plugin's edit gets the default
	// strip-and-preserve-from-old behavior like any other non-federated
	// caller, regardless of the config toggle.
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnablePostUsernameOverride = true
		*cfg.ServiceSettings.EnablePostIconOverride = true
	})

	api := th.SetupPluginAPI()

	created, err := api.CreatePost(&model.Post{
		Message:   "test",
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
	})
	require.Nil(t, err)
	require.Nil(t, created.GetProp(model.PostPropsOverrideUsername), "sanity: no override on the original post")

	edit := created.Clone()
	edit.Message = "test edited"
	edit.AddProp(model.PostPropsOverrideUsername, "NewName")
	edit.AddProp(model.PostPropsOverrideIconURL, "http://plugin/new-icon.png")

	updated, err := api.UpdatePost(edit)
	require.Nil(t, err)

	assert.Equal(t, "test edited", updated.Message)
	assert.Nil(t, updated.GetProp(model.PostPropsOverrideUsername), "plugin edit must not be able to inject a new override, even with the config enabled")
	assert.Nil(t, updated.GetProp(model.PostPropsOverrideIconURL))
}

func TestPluginUpdatePostWithOptions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	createPost := func(t *testing.T, userID, message string) *model.Post {
		t.Helper()
		post, appErr := api.CreatePost(&model.Post{
			Message:   message,
			ChannelId: th.BasicChannel.Id,
			UserId:    userID,
		})
		require.Nil(t, appErr)
		return post
	}

	requireUnchanged := func(t *testing.T, post *model.Post) {
		t.Helper()
		stored, appErr := api.GetPost(post.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Message, stored.Message)
		assert.Equal(t, post.UpdateAt, stored.UpdateAt)
		assert.Equal(t, post.FileIds, stored.FileIds)
	}

	t.Run("attaches a file uploaded by the file creator", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "card")
		file := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		edit := post.Clone()
		edit.FileIds = model.StringArray{file.Id}
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
		require.Nil(t, appErr)
		assert.Equal(t, model.StringArray{file.Id}, updated.FileIds)

		infos, appErr := th.App.GetFileInfosForPost(th.Context, updated, true, false)
		require.Nil(t, appErr)
		require.Len(t, infos, 1)
		assert.Equal(t, file.Id, infos[0].Id)
		assert.Equal(t, post.Id, infos[0].PostId)

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, stored.PostId)
	})

	t.Run("attaches the file creator's file to another user's post", func(t *testing.T) {
		post := createPost(t, th.BasicUser2.Id, "someone else's card")
		file := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		edit := post.Clone()
		edit.FileIds = model.StringArray{file.Id}
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
		require.Nil(t, appErr)
		assert.Equal(t, model.StringArray{file.Id}, updated.FileIds)
		assert.Equal(t, th.BasicUser2.Id, updated.UserId)

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, stored.PostId)
	})

	t.Run("plugin UpdatePost drops a file uploaded by a user", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "card")
		file := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		edit := post.Clone()
		edit.Message = "edited without a session user"
		edit.FileIds = model.StringArray{file.Id}
		updated, appErr := api.UpdatePost(edit)
		require.Nil(t, appErr)
		assert.Equal(t, "edited without a session user", updated.Message)
		assert.Empty(t, updated.FileIds)

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Empty(t, stored.PostId)
	})

	t.Run("does not attach another user's file", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "card")
		file := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		edit := post.Clone()
		edit.Message = "edited"
		edit.FileIds = model.StringArray{file.Id}
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
		require.Nil(t, appErr)
		assert.Equal(t, "edited", updated.Message)
		assert.Empty(t, updated.FileIds)

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Empty(t, stored.PostId)
	})

	t.Run("removes files", func(t *testing.T) {
		file := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
		post, appErr := api.CreatePost(&model.Post{
			Message:   "with file",
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			FileIds:   model.StringArray{file.Id},
		})
		require.Nil(t, appErr)
		require.Equal(t, model.StringArray{file.Id}, post.FileIds)

		edit := post.Clone()
		edit.FileIds = model.StringArray{}
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
		require.Nil(t, appErr)
		assert.Empty(t, updated.FileIds)

		infos, appErr := th.App.GetFileInfosForPost(th.Context, updated, true, false)
		require.Nil(t, appErr)
		assert.Empty(t, infos)
	})

	t.Run("rejects an invalid user id", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "stay")
		edit := post.Clone()
		edit.Message = "should not land"
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: "not-a-valid-id"})
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "plugin.api.update_post_with_options.invalid_file_creator.app_error", appErr.Id)
		requireUnchanged(t, post)
	})

	t.Run("rejects an unknown user", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "stay")
		edit := post.Clone()
		edit.Message = "should not land"
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: model.NewId()})
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
		requireUnchanged(t, post)
	})

	t.Run("attaches a file uploaded by a deactivated user", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "card")
		user := th.CreateUser(t)
		file := th.CreateFileInfo(t, user.Id, "", th.BasicChannel.Id)
		deactivated, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)
		require.NotZero(t, deactivated.DeleteAt)

		edit := post.Clone()
		edit.Message = "edited"
		edit.FileIds = model.StringArray{file.Id}
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: deactivated.Id})
		require.Nil(t, appErr)
		assert.Equal(t, "edited", updated.Message)
		assert.Equal(t, model.StringArray{file.Id}, updated.FileIds)

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, stored.PostId)
	})

	t.Run("attaches a file uploaded with no user", func(t *testing.T) {
		post := createPost(t, th.BasicUser2.Id, "card")
		file := th.CreateFileInfo(t, model.UploadNoUserID, "", th.BasicChannel.Id)

		edit := post.Clone()
		edit.FileIds = model.StringArray{file.Id}
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
		require.Nil(t, appErr)
		assert.Equal(t, model.StringArray{file.Id}, updated.FileIds)

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, stored.PostId)
		assert.Equal(t, model.UploadNoUserID, stored.CreatorId)
	})

	t.Run("updates message and props like UpdatePost", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "original")
		edit := post.Clone()
		edit.Message = "edited message"
		edit.AddProp("card_id", "card-1")
		edit.AddProp(model.PostPropsOverrideUsername, "spoofed")

		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
		require.Nil(t, appErr)
		assert.Equal(t, "edited message", updated.Message)
		assert.Equal(t, "card-1", updated.GetProp("card_id"))
		assert.Nil(t, updated.GetProp(model.PostPropsOverrideUsername))
		assert.NotZero(t, updated.EditAt)

		stored, appErr := api.GetPost(post.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "edited message", stored.Message)
		assert.Equal(t, "card-1", stored.GetProp("card_id"))
		assert.Nil(t, stored.GetProp(model.PostPropsOverrideUsername))
	})

	t.Run("rejects invalid mm_blocks_actions", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "stay")
		edit := post.Clone()
		edit.Message = "should not land"
		edit.AddProp(model.PostPropsMmBlocksActions, "nope")

		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{
			FileCreatorID:              th.BasicUser.Id,
			AllowMmBlocksActionsUpdate: true,
		})
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "plugin.api.update_post.mm_blocks_actions.app_error", appErr.Id)
		requireUnchanged(t, post)
	})

	t.Run("safe update changes the message and leaves files", func(t *testing.T) {
		post := createPost(t, th.BasicUser.Id, "original")
		file := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		edit := post.Clone()
		edit.Message = "edited safely"
		edit.FileIds = model.StringArray{file.Id}
		edit.AddProp("card_id", "should-not-land")
		updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{
			SafeUpdate:    true,
			FileCreatorID: th.BasicUser.Id,
		})
		require.Nil(t, appErr)
		assert.Equal(t, "edited safely", updated.Message)
		assert.Empty(t, updated.FileIds)
		assert.Nil(t, updated.GetProp("card_id"))

		stored, appErr := th.App.GetFileInfo(th.Context, file.Id)
		require.Nil(t, appErr)
		assert.Empty(t, stored.PostId)
	})
}

func TestPluginUpdatePostWithOptionsRunsMessageWillBeUpdated(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	tearDown, _, activationErrs := SetAppEnvironmentWithPlugins(t, []string{
		`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
			newPost.Message = newPost.Message + "|session=" + c.SessionId
			return newPost, ""
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`,
	}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.NoError(t, activationErrs[0])

	api := th.SetupPluginAPI()
	created, appErr := api.CreatePost(&model.Post{
		Message:   "message_",
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
	})
	require.Nil(t, appErr)

	edit := created.Clone()
	edit.Message = "edited_"
	updated, appErr := api.UpdatePostWithOptions(edit, &model.UpdatePostOptions{FileCreatorID: th.BasicUser.Id})
	require.Nil(t, appErr)
	assert.Equal(t, "edited_|session=", updated.Message)
}

func TestPluginCreatePostSilentNotification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	post, err := api.CreatePost(&model.Post{
		Message:   "silent plugin post",
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Props: model.StringInterface{
			model.PostPropsSilentNotification: true,
		},
	})
	require.Nil(t, err)

	actualPost, err := api.GetPost(post.Id)
	require.Nil(t, err)
	require.True(t, actualPost.HasSilentNotification())
}

func TestPluginDeliverPostNotifications(t *testing.T) {
	mainHelper.Parallel(t)
	dt := setupDeferredNotificationsTest(t)
	th := dt.th

	// The plugin defers a placeholder, finalizes it, notifies one user early, then releases it.
	pluginCode := `
	package main

	import (
		"strings"

		"github.com/mattermost/mattermost/server/public/model"
		"github.com/mattermost/mattermost/server/public/plugin"
	)

	type TestPlugin struct {
		plugin.MattermostPlugin
	}

	func (p *TestPlugin) ExecuteCommand(c *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
		scopedUserID, finalMessage, _ := strings.Cut(args.Command, "|")

		post, appErr := p.API.CreatePost(&model.Post{
			UserId:    args.UserId,
			ChannelId: args.ChannelId,
			Message:   "thinking...",
			Props:     model.StringInterface{model.PostPropsDeferredNotification: true},
		})
		if appErr != nil {
			return nil, appErr
		}
		if !post.HasDeferredNotification() || !post.HasSilentNotification() {
			return nil, model.NewAppError("ExecuteCommand", "created post is not deferred", nil, "", 500)
		}

		post.Message = finalMessage
		if _, appErr = p.API.UpdatePost(post); appErr != nil {
			return nil, appErr
		}

		if appErr = p.API.DeliverPostNotifications(post.Id, &model.DeliverPostNotificationsOptions{UserIDs: []string{scopedUserID}}); appErr != nil {
			return nil, appErr
		}
		if post, appErr = p.API.GetPost(post.Id); appErr != nil {
			return nil, appErr
		}
		if !post.HasDeferredNotification() {
			return nil, model.NewAppError("ExecuteCommand", "scoped delivery released the post", nil, "", 500)
		}

		if appErr = p.API.DeliverPostNotifications(post.Id, nil); appErr != nil {
			return nil, appErr
		}
		if post, appErr = p.API.GetPost(post.Id); appErr != nil {
			return nil, appErr
		}
		if post.HasDeferredNotification() || post.HasSilentNotification() {
			return nil, model.NewAppError("ExecuteCommand", "delivery did not release the post", nil, "", 500)
		}

		if appErr = p.API.DeliverPostNotifications(model.NewId(), nil); appErr == nil || appErr.StatusCode != 404 {
			return nil, model.NewAppError("ExecuteCommand", "expected not found for a missing post", nil, "", 500)
		}

		return &model.CommandResponse{Text: post.Id}, nil
	}

	func main() {
		plugin.ClientMain(&TestPlugin{})
	}
	`
	pluginID := "testplugindeliverpostnotifications"
	setupPluginAPITest(t, pluginCode, `{"id": "testplugindeliverpostnotifications", "server": {"executable": "backend.exe"}}`, pluginID, th.App, th.Context)
	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin(pluginID)
	require.NoError(t, err)

	totalBefore := dt.totalMsgCount(t, th.BasicChannel.Id)
	finalMessage := "done, @" + th.BasicUser2.Username
	resp, appErr := hooks.ExecuteCommand(&plugin.Context{}, &model.CommandArgs{
		UserId:    dt.bot.Id,
		ChannelId: th.BasicChannel.Id,
		TeamId:    th.BasicTeam.Id,
		Command:   th.BasicUser.Id + "|" + finalMessage,
	})
	require.Nil(t, appErr)
	postID := resp.Text

	scopedPushes := dt.requirePushes(t, postID, th.BasicUser.Id, 1)
	assert.Equal(t, "@"+dt.bot.Username+": "+finalMessage, scopedPushes[0].Message)
	releasedPushes := dt.requirePushes(t, postID, th.BasicUser2.Id, 1)
	assert.Equal(t, "@"+dt.bot.Username+": "+finalMessage, releasedPushes[0].Message)

	assert.Equal(t, totalBefore+1, dt.totalMsgCount(t, th.BasicChannel.Id))
	stored := dt.getPost(t, postID)
	assert.Equal(t, finalMessage, stored.Message)
	assert.False(t, stored.HasDeferredNotification())
	assert.False(t, stored.HasSilentNotification())
}

func TestPluginAPIGetConfig(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	config := api.GetConfig()
	if config.LdapSettings.BindPassword != nil && *config.LdapSettings.BindPassword != "" {
		assert.Equal(t, *config.LdapSettings.BindPassword, model.FakeSetting)
	}

	assert.Equal(t, *config.FileSettings.PublicLinkSalt, model.FakeSetting)

	if *config.FileSettings.AmazonS3SecretAccessKey != "" {
		assert.Equal(t, *config.FileSettings.AmazonS3SecretAccessKey, model.FakeSetting)
	}

	if config.EmailSettings.SMTPPassword != nil && *config.EmailSettings.SMTPPassword != "" {
		assert.Equal(t, *config.EmailSettings.SMTPPassword, model.FakeSetting)
	}

	if *config.GitLabSettings.Secret != "" {
		assert.Equal(t, *config.GitLabSettings.Secret, model.FakeSetting)
	}

	assert.Equal(t, *config.SqlSettings.DataSource, model.FakeSetting)

	if *config.ElasticsearchSettings.Password != "" {
		assert.Equal(t, *config.ElasticsearchSettings.Password, model.FakeSetting)
	}

	for i := range config.SqlSettings.DataSourceReplicas {
		assert.Equal(t, config.SqlSettings.DataSourceReplicas[i], model.FakeSetting)
	}

	for i := range config.SqlSettings.DataSourceSearchReplicas {
		assert.Equal(t, config.SqlSettings.DataSourceSearchReplicas[i], model.FakeSetting)
	}
}

func TestPluginAPIGetUnsanitizedConfig(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	api := th.SetupPluginAPI()

	config := api.GetUnsanitizedConfig()
	if config.LdapSettings.BindPassword != nil && *config.LdapSettings.BindPassword != "" {
		assert.NotEqual(t, *config.LdapSettings.BindPassword, model.FakeSetting)
	}

	assert.NotEqual(t, *config.FileSettings.PublicLinkSalt, model.FakeSetting)

	if *config.FileSettings.AmazonS3SecretAccessKey != "" {
		assert.NotEqual(t, *config.FileSettings.AmazonS3SecretAccessKey, model.FakeSetting)
	}

	if config.EmailSettings.SMTPPassword != nil && *config.EmailSettings.SMTPPassword != "" {
		assert.NotEqual(t, *config.EmailSettings.SMTPPassword, model.FakeSetting)
	}

	if *config.GitLabSettings.Secret != "" {
		assert.NotEqual(t, *config.GitLabSettings.Secret, model.FakeSetting)
	}

	assert.NotEqual(t, *config.SqlSettings.DataSource, model.FakeSetting)
	assert.NotEqual(t, *config.ElasticsearchSettings.Password, model.FakeSetting)

	for i := range config.SqlSettings.DataSourceReplicas {
		assert.NotEqual(t, config.SqlSettings.DataSourceReplicas[i], model.FakeSetting)
	}

	for i := range config.SqlSettings.DataSourceSearchReplicas {
		assert.NotEqual(t, config.SqlSettings.DataSourceSearchReplicas[i], model.FakeSetting)
	}
}

func TestPluginAddUserToChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	member, err := api.AddUserToChannel(th.BasicChannel.Id, th.BasicUser.Id, th.BasicUser2.Id)
	require.Nil(t, err)
	require.NotNil(t, member)
	require.Equal(t, th.BasicChannel.Id, member.ChannelId)
	require.Equal(t, th.BasicUser.Id, member.UserId)
}

func TestInterpluginPluginHTTP(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	setupMultiPluginAPITest(t,
		[]string{
			`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
			"bytes"
			"net/http"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/test":
				if r.URL.Query().Get("abc") != "xyz" {
					return
				}

				if r.Header.Get("Mattermost-Plugin-ID") != "testplugininterclient" {
					return
				}

				buf := bytes.Buffer{}
				buf.ReadFrom(r.Body)
				resp := "we got:" + buf.String()
				w.WriteHeader(598)
				w.Write([]byte(resp))
				if r.URL.Path != "/api/v2/test" {
					return
				}
			case "/identity":
				w.Write([]byte(r.Header.Get("Mattermost-Plugin-ID")))
			case "/nobody":
				w.WriteHeader(599)
			}
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`,
			`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
			"github.com/mattermost/mattermost/server/public/model"
			"bytes"
			"net/http"
			"io"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
			buf := bytes.Buffer{}
			buf.WriteString("This is the request")
			req, err := http.NewRequest("GET", "/testplugininterserver/api/v2/test?abc=xyz", &buf)
			if err != nil {
				return nil, err.Error()
			}
			req.Header.Add("Mattermost-User-Id", "userid")
			req.Header.Add("Mattermost-Plugin-ID", "com.mattermost.server")
			resp := p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "Nil resp"
			}
			if resp.Body == nil {
				return nil, "Nil body"
			}
			respbody, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, err.Error()
			}
			if resp.StatusCode != 598 {
				return nil, "wrong status " + string(respbody)
			}

			if string(respbody) !=  "we got:This is the request" {
				return nil, "wrong response " + string(respbody)
			}

			req, err = http.NewRequest("GET", "/testplugininterserver/nobody", nil)
			if err != nil {
				return nil, err.Error()
			}

			resp = p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "Nil resp"
			}

			if resp.StatusCode != 599 {
				return nil, "wrong status " + string(respbody)
			}

			return nil, "ok"
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`,
		},
		[]string{
			`{"id": "testplugininterserver", "server": {"executable": "backend.exe"}}`,
			`{"id": "testplugininterclient", "server": {"executable": "backend.exe"}}`,
		},
		[]string{
			"testplugininterserver",
			"testplugininterclient",
		},
		true,
		th.App,
		th.Context,
	)

	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("testplugininterclient")
	require.NoError(t, err)
	_, ret := hooks.MessageWillBePosted(nil, nil)
	assert.Equal(t, "ok", ret)

	req := httptest.NewRequest(http.MethodGet, "/identity", nil)
	req.Header.Set("Mattermost-Plugin-ID", "forged-plugin")
	response := httptest.NewRecorder()
	th.App.ServeInternalPluginRequest("", response, req, "", "testplugininterserver")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, model.CoreServerPluginID, response.Body.String())
}

type flushObservingRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
	once    sync.Once
}

func (w *flushObservingRecorder) Flush() {
	w.ResponseRecorder.Flush()
	w.once.Do(func() { close(w.flushed) })
}

func TestInterpluginPluginHTTPContext(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	const testTimeout = 10 * time.Second

	setupMultiPluginAPITest(t,
		[]string{
			// The destination plugin exposes blocking handlers and reports what its request context observes.
			`
		package main

		import (
			"context"
			"fmt"
			"io"
			"net/http"
			"time"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
			events chan string
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/core-identity":
				_, _ = w.Write([]byte(r.Header.Get("Mattermost-Plugin-ID")))
			case "/core-wait":
				defer func() { p.events <- "core-wait:exited" }()
				p.events <- "core-wait:started"
				<-r.Context().Done()
				p.events <- "core-wait:" + r.Context().Err().Error()
			case "/core-stream":
				defer func() { p.events <- "core-stream:exited" }()
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("start"))
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				p.events <- "core-stream:" + r.Context().Err().Error()
			case "/deadline-expire":
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 5*time.Second {
					p.events <- "deadline:missing"
					return
				}
				<-r.Context().Done()
				p.events <- "deadline:" + r.Context().Err().Error()
			case "/wait":
				p.events <- "wait:started"
				<-r.Context().Done()
				p.events <- "wait:" + r.Context().Err().Error()
			case "/stream":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("start"))
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				p.events <- "stream:" + r.Context().Err().Error()
				_, _ = w.Write([]byte("late"))
			case "/headers-only":
				w.WriteHeader(http.StatusAccepted)
				<-r.Context().Done()
			case "/body-close":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("start"))
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				_, err := w.Write([]byte("late"))
				p.events <- fmt.Sprintf("body-close:context-canceled=%t,write-failed=%t", r.Context().Err() == context.Canceled, err != nil)
			case "/upload":
				p.events <- "upload:started"
				_, _ = io.ReadAll(r.Body)
				<-r.Context().Done()
				p.events <- "upload:" + r.Context().Err().Error()
				_, _ = w.Write([]byte("uploaded"))
			case "/direct":
				p.events <- "direct:started"
				_, _ = io.ReadAll(r.Body)
				<-r.Context().Done()
				p.events <- "direct:" + r.Context().Err().Error()
			case "/ok":
				w.WriteHeader(http.StatusCreated)
				body, _ := io.ReadAll(r.Body)
				_, _ = w.Write(body)
			case "/event":
				select {
				case event := <-p.events:
					_, _ = w.Write([]byte(event))
				case <-r.Context().Done():
				}
			}
		}

		func main() {
			plugin.ClientMain(&MyPlugin{events: make(chan string, 8)})
		}
		`,
			// The caller plugin exercises PluginHTTP from the other side of the RPC boundary.
			`
		package main

		import (
			"context"
			"errors"
			"fmt"
			"io"
			"net/http"
			"strings"
			"sync"
			"time"

			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		const testTimeout = 10 * time.Second

		type blockingBody struct {
			closed chan struct{}
			once sync.Once
		}

		func (b *blockingBody) Read(p []byte) (int, error) {
			<-b.closed
			return 0, io.EOF
		}

		func (b *blockingBody) Close() error {
			b.once.Do(func() { close(b.closed) })
			return nil
		}

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		type readEntry struct {
			io.ReadCloser
			entered chan struct{}
		}

		func (r *readEntry) Read(p []byte) (int, error) {
			close(r.entered)
			return r.ReadCloser.Read(p)
		}

		func (p *MyPlugin) expectServerEvent(expected string) error {
			ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "/contextserver/event", nil)
			if err != nil {
				return err
			}
			response := p.API.PluginHTTP(request)
			if response == nil {
				return fmt.Errorf("event %q returned no response", expected)
			}
			body, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil {
				return fmt.Errorf("event %q failed: %w", expected, err)
			}
			if string(body) != expected {
				return fmt.Errorf("event: got %q, expected %q", body, expected)
			}
			return nil
		}

		func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
			// A response becomes available when headers are written, not when the handler returns.
			headersCtx, headersCancel := context.WithCancel(context.Background())
			req, err := http.NewRequestWithContext(headersCtx, http.MethodGet, "/contextserver/headers-only", nil)
			if err != nil {
				return nil, err.Error()
			}
			headersResponse := make(chan *http.Response, 1)
			go func(headersRequest *http.Request) {
				headersResponse <- p.API.PluginHTTP(headersRequest)
			}(req)
			var resp *http.Response
			select {
			case resp = <-headersResponse:
				if resp == nil || resp.StatusCode != http.StatusAccepted {
					headersCancel()
					return nil, "headers-only response was not ready before its body"
				}
			case <-time.After(testTimeout):
				headersCancel()
				return nil, "headers-only response timed out"
			}
			headersCancel()
			_ = resp.Body.Close()

			expiryCtx, expiryCancel := context.WithTimeout(context.Background(), time.Second)
			defer expiryCancel()
			req, _ = http.NewRequestWithContext(expiryCtx, http.MethodGet, "/contextserver/deadline-expire", nil)
			resp = p.API.PluginHTTP(req)
			<-expiryCtx.Done()
			if expiryCtx.Err() != context.DeadlineExceeded {
				return nil, fmt.Sprintf("deadline context error: %v", expiryCtx.Err())
			}
			// The independently reconstructed deadline may let the remote handler finish first.
			if resp != nil {
				_ = resp.Body.Close()
			}
			if err = p.expectServerEvent("deadline:" + context.DeadlineExceeded.Error()); err != nil {
				return nil, err.Error()
			}

			// Cancellation before headers returns no response.
			cancelCtx, cancel := context.WithCancel(context.Background())
			req, _ = http.NewRequestWithContext(cancelCtx, http.MethodGet, "/contextserver/wait", nil)
			waitResponse := make(chan *http.Response, 1)
			go func(waitRequest *http.Request) {
				waitResponse <- p.API.PluginHTTP(waitRequest)
			}(req)
			if err = p.expectServerEvent("wait:started"); err != nil {
				cancel()
				return nil, err.Error()
			}
			cancel()
			select {
			case resp = <-waitResponse:
			case <-time.After(testTimeout):
				return nil, "cancellation before headers timed out"
			}
			if resp != nil {
				return nil, "cancellation before headers failed"
			}
			if err = p.expectServerEvent("wait:" + context.Canceled.Error()); err != nil {
				return nil, err.Error()
			}

			// After headers, cancellation reaches both the response body and the remote handler.
			streamCtx, streamCancel := context.WithCancel(context.Background())
			defer streamCancel()
			req, _ = http.NewRequestWithContext(streamCtx, http.MethodGet, "/contextserver/stream", nil)
			resp = p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "stream response is nil"
			}
			defer resp.Body.Close()
			firstChunk := make([]byte, len("start"))
			if _, err = io.ReadFull(resp.Body, firstChunk); err != nil || string(firstChunk) != "start" {
				return nil, fmt.Sprintf("initial stream read: %q, %v", firstChunk, err)
			}
			streamProbe := &readEntry{ReadCloser: resp.Body, entered: make(chan struct{})}
			resp.Body = streamProbe
			readErrCh := make(chan error, 1)
			go func() {
				_, readErr := resp.Body.Read(make([]byte, 1))
				readErrCh <- readErr
			}()
			select {
			case <-streamProbe.entered:
			case <-time.After(testTimeout):
				streamCancel()
				_ = resp.Body.Close()
				return nil, "stream read did not start"
			}
			select {
			case readErr := <-readErrCh:
				streamCancel()
				_ = resp.Body.Close()
				return nil, fmt.Sprintf("stream read ended before cancellation: %v", readErr)
			case <-time.After(50 * time.Millisecond):
			}
			streamCancel()
			select {
			case err = <-readErrCh:
				if !errors.Is(err, context.Canceled) {
					return nil, fmt.Sprintf("stream cancellation error: %v", err)
				}
			case <-time.After(testTimeout):
				return nil, "stream cancellation timed out"
			}
			_ = resp.Body.Close()
			if err = p.expectServerEvent("stream:" + context.Canceled.Error()); err != nil {
				return nil, err.Error()
			}

			streamDeadlineCtx, streamDeadlineCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer streamDeadlineCancel()
			req, _ = http.NewRequestWithContext(streamDeadlineCtx, http.MethodGet, "/contextserver/stream", nil)
			resp = p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "deadline stream response is nil"
			}
			defer resp.Body.Close()
			if _, err = io.ReadFull(resp.Body, firstChunk); err != nil || string(firstChunk) != "start" {
				return nil, fmt.Sprintf("deadline stream initial read: %q, %v", firstChunk, err)
			}
			deadlineProbe := &readEntry{ReadCloser: resp.Body, entered: make(chan struct{})}
			resp.Body = deadlineProbe
			readErrCh = make(chan error, 1)
			go func() {
				_, readErr := resp.Body.Read(make([]byte, 1))
				readErrCh <- readErr
			}()
			select {
			case <-deadlineProbe.entered:
			case <-time.After(testTimeout):
				streamDeadlineCancel()
				_ = resp.Body.Close()
				return nil, "deadline stream read did not start"
			}
			if streamDeadlineCtx.Err() != nil {
				return nil, fmt.Sprintf("deadline stream read started after expiry: %v", streamDeadlineCtx.Err())
			}
			select {
			case readErr := <-readErrCh:
				return nil, fmt.Sprintf("deadline stream read ended before expiry: %v", readErr)
			case <-time.After(50 * time.Millisecond):
			}
			select {
			case err = <-readErrCh:
				// The remote deadline can close the stream before the caller
				// observes its own deadline; both contexts are checked below.
				if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, io.EOF) {
					return nil, fmt.Sprintf("stream deadline error: %v", err)
				}
			case <-time.After(testTimeout):
				return nil, "stream deadline timed out"
			}
			<-streamDeadlineCtx.Done()
			if streamDeadlineCtx.Err() != context.DeadlineExceeded {
				return nil, fmt.Sprintf("stream context error: %v", streamDeadlineCtx.Err())
			}
			_ = resp.Body.Close()
			if err = p.expectServerEvent("stream:" + context.DeadlineExceeded.Error()); err != nil {
				return nil, err.Error()
			}

			// Closing a response body cancels the remote handler.
			bodyCloseCtx, bodyCloseCancel := context.WithCancel(context.Background())
			defer bodyCloseCancel()
			req, _ = http.NewRequestWithContext(bodyCloseCtx, http.MethodGet, "/contextserver/body-close", nil)
			resp = p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "body-close response is nil"
			}
			if _, err = io.ReadFull(resp.Body, firstChunk); err != nil {
				return nil, fmt.Sprintf("body-close initial read: %v", err)
			}
			_ = resp.Body.Close()
			if err = p.expectServerEvent("body-close:context-canceled=true,write-failed=true"); err != nil {
				return nil, err.Error()
			}

			// Cancellation must unblock a handler reading the request body.
			uploadCtx, uploadCancel := context.WithCancel(context.Background())
			uploadBody := &blockingBody{closed: make(chan struct{})}
			req, _ = http.NewRequestWithContext(uploadCtx, http.MethodPost, "/contextserver/upload", uploadBody)
			uploadResponse := make(chan *http.Response, 1)
			go func(uploadRequest *http.Request) {
				uploadResponse <- p.API.PluginHTTP(uploadRequest)
			}(req)
			if err = p.expectServerEvent("upload:started"); err != nil {
				uploadCancel()
				return nil, err.Error()
			}
			uploadCancel()
			select {
			case resp = <-uploadResponse:
			case <-time.After(testTimeout):
				return nil, "upload cancellation timed out"
			}
			if resp != nil {
				return nil, "upload cancellation returned a response"
			}
			select {
			case <-uploadBody.closed:
			case <-time.After(testTimeout):
				return nil, "upload body was not closed"
			}
			if err = p.expectServerEvent("upload:" + context.Canceled.Error()); err != nil {
				return nil, err.Error()
			}

			// A canceled request must not poison the shared RPC connection.
			okCtx, okCancel := context.WithTimeout(context.Background(), testTimeout)
			defer okCancel()
			req, _ = http.NewRequestWithContext(okCtx, http.MethodPost, "/contextserver/ok", strings.NewReader("body"))
			resp = p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "request after cancellation is nil"
			}
			body, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil || resp.StatusCode != http.StatusCreated || string(body) != "body" {
				return nil, fmt.Sprintf("request after cancellation: %d, %q, %v", resp.StatusCode, body, err)
			}

			return nil, "ok"
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`,
		},
		[]string{
			`{"id": "contextserver", "server": {"executable": "backend.exe"}}`,
			`{"id": "contextclient", "server": {"executable": "backend.exe"}}`,
		},
		[]string{"contextserver", "contextclient"},
		true,
		th.App,
		th.Context,
	)

	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("contextclient")
	require.NoError(t, err)
	_, result := hooks.MessageWillBePosted(nil, nil)
	require.Equal(t, "ok", result)

	requestCtx, cancelRequest := context.WithCancel(context.Background())
	t.Cleanup(cancelRequest)

	// Leave the pipe unwritten so cancellation, rather than EOF, releases the remote read.
	bodyReader, bodyWriter := io.Pipe()
	t.Cleanup(func() {
		_ = bodyReader.Close()
		_ = bodyWriter.Close()
	})
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, "/direct", bodyReader)
	require.NoError(t, err)
	requestDone := make(chan struct{})
	go func() {
		th.App.ServeInternalPluginRequest("", httptest.NewRecorder(), req, "", "contextserver")
		close(requestDone)
	}()
	requireServerEvent := func(t *testing.T, expected string) {
		eventCtx, eventCancel := context.WithTimeout(context.Background(), testTimeout)
		defer eventCancel()
		eventRequest, eventErr := http.NewRequestWithContext(eventCtx, http.MethodGet, "/event", nil)
		require.NoError(t, eventErr)
		eventRecorder := httptest.NewRecorder()
		th.App.ServeInternalPluginRequest("", eventRecorder, eventRequest, "", "contextserver")
		require.Equal(t, expected, eventRecorder.Body.String())
	}

	requireServerEvent(t, "direct:started")
	cancelRequest()
	select {
	case <-requestDone:
	case <-time.After(testTimeout):
		require.FailNow(t, "direct server-to-plugin cancellation timed out")
	}

	requireServerEvent(t, "direct:"+context.Canceled.Error())
	_, writeErr := bodyWriter.Write([]byte("late"))
	require.ErrorIs(t, writeErr, io.ErrClosedPipe)

	identityRequest, err := http.NewRequest(http.MethodGet, "/core-identity", nil)
	require.NoError(t, err)
	identityRequest.Header.Set("Mattermost-Plugin-ID", "forged-plugin")
	identityRecorder := httptest.NewRecorder()
	th.App.ServeInternalPluginRequest("", identityRecorder, identityRequest, "", "contextserver")
	require.Equal(t, "com.mattermost.server", identityRecorder.Body.String())

	for _, test := range []struct {
		name     string
		path     string
		deadline bool
		stream   bool
	}{
		{"cancel-before-headers", "/core-wait", false, false},
		{"deadline-before-headers", "/core-wait", true, false},
		{"cancel-during-stream", "/core-stream", false, true},
		{"deadline-during-stream", "/core-stream", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc
			if test.deadline {
				ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}
			defer cancel()
			request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, test.path, nil)
			require.NoError(t, requestErr)
			writer := &flushObservingRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{})}
			done := make(chan struct{})
			go func() {
				th.App.ServeInternalPluginRequest("", writer, request, "", "contextserver")
				close(done)
			}()

			if test.stream {
				select {
				case <-writer.flushed:
				case <-time.After(testTimeout):
					require.FailNow(t, "core stream did not flush its first chunk")
				}
				require.Equal(t, "start", writer.Body.String())
			} else {
				requireServerEvent(t, "core-wait:started")
			}
			require.NoError(t, ctx.Err(), "stage must be reached before cancellation or deadline")
			if test.deadline {
				select {
				case <-ctx.Done():
				case <-time.After(testTimeout):
					require.FailNow(t, "core deadline did not expire")
				}
				require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			} else {
				cancel()
			}
			select {
			case <-done:
			case <-time.After(testTimeout):
				require.FailNow(t, "core dispatch did not finish after cancellation")
			}
			stage := "core-wait"
			if test.stream {
				stage = "core-stream"
			}
			reason := context.Canceled
			if test.deadline {
				reason = context.DeadlineExceeded
			}
			requireServerEvent(t, stage+":"+reason.Error())
			requireServerEvent(t, stage+":exited")
		})
	}

	// Cancellation and stream closure leave the receiver usable.
	okRequest, err := http.NewRequest(http.MethodPost, "/ok", strings.NewReader("reuse"))
	require.NoError(t, err)
	okRecorder := httptest.NewRecorder()
	th.App.ServeInternalPluginRequest("", okRecorder, okRequest, "", "contextserver")
	require.Equal(t, http.StatusCreated, okRecorder.Code)
	require.Equal(t, "reuse", okRecorder.Body.String())
}

func TestInterpluginPluginHTTPCancellationWithLegacyDestination(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	markerPath := filepath.Join(t.TempDir(), "legacy-serve-http-started")

	legacyPluginCode := fmt.Sprintf(`
		package main

		import (
			"net/rpc"
			"os"

			hplugin "github.com/hashicorp/go-plugin"
			mmplugin "github.com/mattermost/mattermost/server/public/plugin"
		)

			const markerPath = %q

		type legacyHooksPlugin struct{}

		func (p *legacyHooksPlugin) Server(b *hplugin.MuxBroker) (any, error) {
			return &legacyHooksServer{muxBroker: b}, nil
		}

		func (p *legacyHooksPlugin) Client(b *hplugin.MuxBroker, client *rpc.Client) (any, error) {
			return nil, nil
		}

		type legacyHooksServer struct {
			muxBroker *hplugin.MuxBroker
		}

		type LegacyOnActivateArgs struct {
			APIMuxId    uint32
			DriverMuxId uint32
		}

		type LegacyOnActivateReturns struct {
			A error
		}

		type LegacyServeHTTPArgs struct {
			ResponseWriterStream uint32
			Request              *mmplugin.HTTPRequestSubset
			Context              *mmplugin.Context
			RequestBodyStream    uint32
		}

		func (s *legacyHooksServer) Implemented(args struct{}, reply *[]string) error {
			*reply = []string{"ServeHTTP"}
			return nil
		}

		func (s *legacyHooksServer) OnActivate(args *LegacyOnActivateArgs, returns *LegacyOnActivateReturns) error {
			apiConnection, err := s.muxBroker.Dial(args.APIMuxId)
			if err != nil {
				return err
			}
			driverConnection, err := s.muxBroker.Dial(args.DriverMuxId)
			if err != nil {
				_ = apiConnection.Close()
				return err
			}
			_ = apiConnection.Close()
			_ = driverConnection.Close()
			return nil
		}

		func (s *legacyHooksServer) ServeHTTP(args *LegacyServeHTTPArgs, returns *struct{}) error {
			if err := os.WriteFile(markerPath, []byte("started"), 0600); err != nil {
				return err
			}
			select {}
		}

		func main() {
			hplugin.Serve(&hplugin.ServeConfig{
				HandshakeConfig: hplugin.HandshakeConfig{
					ProtocolVersion:  1,
					MagicCookieKey:   "MATTERMOST_PLUGIN",
					MagicCookieValue: "Securely message teams, anywhere.",
				},
				Plugins: map[string]hplugin.Plugin{"hooks": &legacyHooksPlugin{}},
			})
		}
	`, markerPath)

	callerPluginCode := fmt.Sprintf(`
		package main

		import (
			"context"
			"net/http"
			"os"
			"time"

			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		const markerPath = %q
		const testTimeout = 10 * time.Second

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
			ctx, cancel := context.WithCancel(context.Background())
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "/legacycontextserver/wait", nil)
			if err != nil {
				return nil, err.Error()
			}
			responseCh := make(chan *http.Response, 1)
			go func() {
				responseCh <- p.API.PluginHTTP(request)
			}()

			started := false
			for waitStarted := time.Now(); time.Since(waitStarted) < testTimeout; time.Sleep(20 * time.Millisecond) {
				if _, statErr := os.Stat(markerPath); statErr == nil {
					started = true
					break
				}
			}
			if !started {
				cancel()
				return nil, "legacy destination did not start"
			}

			cancel()
			select {
			case response := <-responseCh:
				if response != nil {
					return nil, "legacy destination cancellation returned a response"
				}
			case <-time.After(testTimeout):
				return nil, "legacy destination kept caller blocked after cancellation"
			}
			if p.API.GetServerVersion() == "" {
				return nil, "caller API connection was unusable after cancellation"
			}
			return nil, "ok"
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`, markerPath)

	setupMultiPluginAPITest(t,
		[]string{legacyPluginCode, callerPluginCode},
		[]string{
			`{"id": "legacycontextserver", "server": {"executable": "backend.exe"}}`,
			`{"id": "legacycontextclient", "server": {"executable": "backend.exe"}}`,
		},
		[]string{"legacycontextserver", "legacycontextclient"},
		true,
		th.App,
		th.Context,
	)

	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("legacycontextclient")
	require.NoError(t, err)
	_, result := hooks.MessageWillBePosted(nil, nil)
	require.Equal(t, "ok", result)
}

func TestInterpluginPluginHTTPWithBodyAfterWriteHeader(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	setupMultiPluginAPITest(t,
		[]string{
			`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
			"bytes"
			"net/http"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v2/test" {
				if r.URL.Query().Get("abc") != "xyz" {
					return
				}

				if r.Header.Get("Mattermost-Plugin-ID") != "testpluginbodyafter" {
					return
				}

				w.WriteHeader(598)
				buf := bytes.Buffer{}
				buf.ReadFrom(r.Body)
				resp := "we got:" + buf.String()
				w.Write([]byte(resp))
			}
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`,
			`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
			"github.com/mattermost/mattermost/server/public/model"
			"bytes"
			"net/http"
			"io"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
			buf := bytes.Buffer{}
			buf.WriteString("This is the request body")
			req, err := http.NewRequest("POST", "/testpluginbodyafterserver/api/v2/test?abc=xyz", &buf)
			if err != nil {
				return nil, err.Error()
			}
			req.Header.Add("Mattermost-User-Id", "userid")
			resp := p.API.PluginHTTP(req)
			if resp == nil {
				return nil, "Nil resp"
			}
			if resp.Body == nil {
				return nil, "Nil body"
			}
			respbody, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, err.Error()
			}
			if resp.StatusCode != 598 {
				return nil, "wrong status " + string(respbody)
			}

			if string(respbody) !=  "we got:This is the request body" {
				return nil, "wrong response: " + string(respbody)
			}

			return nil, "ok"
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`,
		},
		[]string{
			`{"id": "testpluginbodyafterserver", "server": {"executable": "backend.exe"}}`,
			`{"id": "testpluginbodyafter", "server": {"executable": "backend.exe"}}`,
		},
		[]string{
			"testpluginbodyafterserver",
			"testpluginbodyafter",
		},
		true,
		th.App,
		th.Context,
	)

	hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("testpluginbodyafter")
	require.NoError(t, err)
	_, ret := hooks.MessageWillBePosted(nil, nil)
	assert.Equal(t, "ok", ret)
}

func TestInterpluginPluginHTTPStreaming(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("large payload streaming", func(t *testing.T) {
		th := Setup(t)

		setupMultiPluginAPITest(t,
			[]string{
				`
			package main

			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"bytes"
				"net/http"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/largepayload":
					// Generate 1MB payload in 64KB chunks
					chunkSize := 64 * 1024
					totalChunks := 16

					w.WriteHeader(http.StatusOK)

					for range totalChunks {
						chunk := bytes.Repeat([]byte("X"), chunkSize)
						w.Write(chunk)

						if f, ok := w.(http.Flusher); ok {
							f.Flush()
						}
					}
				}
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
			`,
				`
			package main

			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
				"net/http"
				"io"
				"fmt"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
				req, err := http.NewRequest("GET", "/testpluginlargepayloadserver/api/v2/largepayload", nil)
				if err != nil {
					return nil, err.Error()
				}

				resp := p.API.PluginHTTP(req)
				if resp == nil {
					return nil, "Nil resp"
				}

				if resp.Body == nil {
					return nil, "Nil body"
				}

				// Read response incrementally
				totalRead := 0
				buf := make([]byte, 32*1024)

				for {
					n, err := resp.Body.Read(buf)
					totalRead += n

					if err == io.EOF {
						break
					}
					if err != nil {
						return nil, fmt.Sprintf("Read error: %v", err)
					}
				}

				expectedSize := 1024 * 1024
				if totalRead != expectedSize {
					return nil, fmt.Sprintf("Expected %d bytes, got %d", expectedSize, totalRead)
				}

				return nil, "ok"
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
			`,
			},
			[]string{
				`{"id": "testpluginlargepayloadserver", "server": {"executable": "backend.exe"}}`,
				`{"id": "testpluginlargepayloadclient", "server": {"executable": "backend.exe"}}`,
			},
			[]string{
				"testpluginlargepayloadserver",
				"testpluginlargepayloadclient",
			},
			true,
			th.App,
			th.Context,
		)

		hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("testpluginlargepayloadclient")
		require.NoError(t, err)
		_, ret := hooks.MessageWillBePosted(nil, nil)
		assert.Equal(t, "ok", ret)
	})

	t.Run("incremental delivery", func(t *testing.T) {
		th := Setup(t)

		setupMultiPluginAPITest(t,
			[]string{
				`
			package main

			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"net/http"
				"time"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/incremental":
					w.WriteHeader(http.StatusOK)

					chunks := []string{
						"chunk1|",
						"chunk2|",
						"chunk3|",
						"chunk4|",
						"chunk5|",
					}

					for i, chunk := range chunks {
						w.Write([]byte(chunk))

						if f, ok := w.(http.Flusher); ok {
							f.Flush()
						}

						// Delay between chunks (except last)
						if i < len(chunks)-1 {
							time.Sleep(100 * time.Millisecond)
						}
					}
				}
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
			`,
				`
			package main

			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
				"net/http"
				"io"
				"fmt"
				"time"
				"strings"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
				req, err := http.NewRequest("GET", "/testpluginincrementalserver/api/v2/incremental", nil)
				if err != nil {
					return nil, err.Error()
				}

				start := time.Now()
				resp := p.API.PluginHTTP(req)
				if resp == nil {
					return nil, "Nil resp"
				}

				if resp.Body == nil {
					return nil, "Nil body"
				}

				// Track when chunks arrive
				chunkTimes := []time.Duration{}
				receivedChunks := []string{}
				buf := make([]byte, 7)

				for {
					n, err := resp.Body.Read(buf)
					if n > 0 {
						chunkTimes = append(chunkTimes, time.Since(start))
						receivedChunks = append(receivedChunks, string(buf[:n]))
					}

					if err == io.EOF {
						break
					}
					if err != nil {
						return nil, fmt.Sprintf("Read error: %v", err)
					}
				}

				// Verify all chunks received
				expected := "chunk1|chunk2|chunk3|chunk4|chunk5|"
				received := strings.Join(receivedChunks, "")
				if received != expected {
					return nil, fmt.Sprintf("Expected %q, got %q", expected, received)
				}

				// Verify incremental delivery
				if len(chunkTimes) < 2 {
					return nil, "Not enough chunks for timing verification"
				}

				// Check that chunks didn't all arrive at once
				timeDiff := chunkTimes[len(chunkTimes)-1] - chunkTimes[0]
				if timeDiff < 200*time.Millisecond {
					return nil, fmt.Sprintf("Chunks arrived too quickly: %v (expected >200ms)", timeDiff)
				}

				return nil, "ok"
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
			`,
			},
			[]string{
				`{"id": "testpluginincrementalserver", "server": {"executable": "backend.exe"}}`,
				`{"id": "testpluginincrementalclient", "server": {"executable": "backend.exe"}}`,
			},
			[]string{
				"testpluginincrementalserver",
				"testpluginincrementalclient",
			},
			true,
			th.App,
			th.Context,
		)

		hooks, err := th.App.GetPluginsEnvironment().HooksForPlugin("testpluginincrementalclient")
		require.NoError(t, err)
		_, ret := hooks.MessageWillBePosted(nil, nil)
		assert.Equal(t, "ok", ret)
	})
}

func TestAPIMetrics(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	t.Run("", func(t *testing.T) {
		metricsMock := &mocks.MetricsInterface{}

		pluginDir, err := os.MkdirTemp("", "")
		require.NoError(t, err)
		webappPluginDir, err := os.MkdirTemp("", "")
		require.NoError(t, err)
		defer os.RemoveAll(pluginDir)
		defer os.RemoveAll(webappPluginDir)

		env, err := plugin.NewEnvironment(th.NewPluginAPI, NewDriverImpl(th.Server), pluginDir, webappPluginDir, th.App.Log(), metricsMock)
		require.NoError(t, err)

		th.App.ch.SetPluginsEnvironment(env)

		pluginID := model.NewId()
		backend := filepath.Join(pluginDir, pluginID, "backend.exe")
		code := `
	package main

	import (
		"github.com/mattermost/mattermost/server/public/model"
		"github.com/mattermost/mattermost/server/public/plugin"
	)

	type MyPlugin struct {
		plugin.MattermostPlugin
	}

	func (p *MyPlugin) UserHasBeenCreated(c *plugin.Context, user *model.User) {
		user.Nickname = "plugin-callback-success"
		p.API.UpdateUser(user)
	}

	func main() {
		plugin.ClientMain(&MyPlugin{})
	}
`
		utils.CompileGo(t, code, backend)
		err = os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), []byte(`{"id": "`+pluginID+`", "server": {"executable": "backend.exe"}}`), 0600)
		require.NoError(t, err)

		// Don't care about these mocks
		metricsMock.On("ObservePluginHookDuration", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return()
		metricsMock.On("ObservePluginMultiHookIterationDuration", mock.Anything, mock.Anything, mock.Anything).Return()
		metricsMock.On("ObservePluginMultiHookDuration", mock.Anything).Return()

		// Setup mocks
		metricsMock.On("ObservePluginAPIDuration", pluginID, "UpdateUser", true, mock.Anything).Return()

		_, _, activationErr := env.Activate(pluginID)
		require.NoError(t, activationErr)

		require.True(t, th.App.GetPluginsEnvironment().IsActive(pluginID))

		user1 := &model.User{
			Email:       model.NewId() + "success+test@example.com",
			Nickname:    "Darth Vader1",
			Username:    "vader" + model.NewId(),
			Password:    model.NewTestPassword(),
			AuthService: "",
		}
		_, appErr := th.App.CreateUser(th.Context, user1)
		require.Nil(t, appErr)
		time.Sleep(1 * time.Second)
		user1, appErr = th.App.GetUser(th.Context, user1.Id)
		require.Nil(t, appErr)
		require.Equal(t, "plugin-callback-success", user1.Nickname)

		// Disable plugin
		require.True(t, th.App.GetPluginsEnvironment().Deactivate(pluginID))
		require.False(t, th.App.GetPluginsEnvironment().IsActive(pluginID))

		metricsMock.AssertExpectations(t)
	})
}

func TestPluginAPIGetPostsForChannel(t *testing.T) {
	mainHelper.Parallel(t)
	require := require.New(t)

	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	numPosts := 10

	// GetPostsForChannel returns posts ordered with the most recent first, so we
	// need to invert the expected slice, the oldest post being BasicPost
	expectedPosts := make([]*model.Post, numPosts)
	expectedPosts[numPosts-1] = th.BasicPost
	for i := numPosts - 2; i >= 0; i-- {
		expectedPosts[i] = th.CreatePost(t, th.BasicChannel)
	}
	// CreatePost does not add Metadata, but initializes the structure. GetPostsForChannel
	// returns nil for an empty Metadata, so we need to match that behaviour
	for _, post := range expectedPosts {
		post.Metadata = nil
	}

	postList, err := api.GetPostsForChannel(th.BasicChannel.Id, 0, 0)
	require.Nil(err)
	require.Nil(postList.ToSlice())

	postList, err = api.GetPostsForChannel(th.BasicChannel.Id, 0, numPosts/2)
	require.Nil(err)
	require.Equal(expectedPosts[:numPosts/2], postList.ToSlice())

	postList, err = api.GetPostsForChannel(th.BasicChannel.Id, 1, numPosts/2)
	require.Nil(err)
	require.Equal(expectedPosts[numPosts/2:], postList.ToSlice())

	postList, err = api.GetPostsForChannel(th.BasicChannel.Id, 2, numPosts/2)
	require.Nil(err)
	require.Nil(postList.ToSlice())

	postList, err = api.GetPostsForChannel(th.BasicChannel.Id, 0, numPosts+1)
	require.Nil(err)
	require.Equal(expectedPosts, postList.ToSlice())
}

func TestPluginHTTPConnHijack(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	fullPath := filepath.Join(server.GetPackagePath(), "channels", "app", "plugin_api_tests", "manual.test_http_hijack_plugin", "main.go")

	pluginCode, err := os.ReadFile(fullPath)
	require.NoError(t, err)
	require.NotEmpty(t, pluginCode)

	tearDown, ids, errors := SetAppEnvironmentWithPlugins(t, []string{string(pluginCode)}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.NoError(t, errors[0])
	require.Len(t, ids, 1)

	pluginID := ids[0]
	require.NotEmpty(t, pluginID)

	reqURL := fmt.Sprintf("http://localhost:%d/plugins/%s", th.Server.ListenAddr.Port, pluginID)
	req, err := http.NewRequest("GET", reqURL, nil)
	require.NoError(t, err)

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "OK", string(body))
}

func makePluginHTTPRequest(t *testing.T, pluginID string, port int, token string) string {
	t.Helper()
	client := &http.Client{}
	reqURL := fmt.Sprintf("http://localhost:%d/plugins/%s", port, pluginID)
	req, err := http.NewRequest("GET", reqURL, nil)
	require.NoError(t, err)
	req.Header.Set(model.HeaderAuth, model.HeaderToken+" "+token)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(body)
}

func TestPluginMFAEnforcement(t *testing.T) {
	th := Setup(t).InitBasic(t)

	th.App.Srv().SetLicense(model.NewTestLicense("mfa"))

	pluginCode := `
	package main

	import (
		"net/http"
		"github.com/mattermost/mattermost/server/public/plugin"
	)

	type MyPlugin struct {
		plugin.MattermostPlugin
	}

	func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
		// Simply return the value of Mattermost-User-Id header
		userID := r.Header.Get("Mattermost-User-Id")
		w.Write([]byte(userID))
	}

	func main() {
		plugin.ClientMain(&MyPlugin{})
	}
	`

	// Create and setup plugin
	tearDown, ids, errs := SetAppEnvironmentWithPlugins(t, []string{pluginCode}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.NoError(t, errs[0])
	require.Len(t, ids, 1)

	pluginID := ids[0]

	// Create user that requires MFA
	user := th.CreateUser(t)

	// Create session
	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId: user.Id,
	})
	require.Nil(t, appErr)

	t.Run("MFA not enforced", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMultifactorAuthentication = true
			*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
		})

		// Should return user ID since MFA is not enforced
		userID := makePluginHTTPRequest(t, pluginID, th.Server.ListenAddr.Port, session.Token)
		assert.Equal(t, user.Id, userID)
	})

	t.Run("MFA enforced", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMultifactorAuthentication = true
			*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
		})

		// Should return empty string since MFA is enforced but not active
		userID := makePluginHTTPRequest(t, pluginID, th.Server.ListenAddr.Port, session.Token)
		assert.Empty(t, userID)
	})
}

func TestPluginHTTPUpgradeWebSocket(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	fullPath := filepath.Join(server.GetPackagePath(), "channels", "app", "plugin_api_tests", "manual.test_http_upgrade_websocket_plugin", "main.go")

	pluginCode, err := os.ReadFile(fullPath)
	require.NoError(t, err)
	require.NotEmpty(t, pluginCode)

	tearDown, ids, errors := SetAppEnvironmentWithPlugins(t, []string{string(pluginCode)}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.NoError(t, errors[0])
	require.Len(t, ids, 1)

	pluginID := ids[0]
	require.NotEmpty(t, pluginID)

	reqURL := fmt.Sprintf("ws://localhost:%d/plugins/%s", th.Server.ListenAddr.Port, pluginID)
	wsc, err := model.NewWebSocketClient(reqURL, "")
	require.NoError(t, err)
	require.NotNil(t, wsc)

	wsc.Listen()
	defer wsc.Close()

	resp := <-wsc.ResponseChannel
	require.Equal(t, resp.Status, model.StatusOk)

	for i := range 10 {
		wsc.SendMessage("custom_action", map[string]any{"value": i})
		var resp *model.WebSocketResponse
		select {
		case resp = <-wsc.ResponseChannel:
		case <-time.After(2 * time.Second):
		}
		require.NotNil(t, resp)
		require.Equal(t, resp.Status, model.StatusOk)
		require.Equal(t, "custom_action", resp.Data["action"])
		require.Equal(t, float64(i), resp.Data["value"])
	}
}

type MockSlashCommandProvider struct {
	Args    *model.CommandArgs
	Message string
}

func (*MockSlashCommandProvider) GetTrigger() string {
	return "mock"
}

func (*MockSlashCommandProvider) GetCommand(a *App, T i18n.TranslateFunc) *model.Command {
	return &model.Command{
		Trigger:          "mock",
		AutoComplete:     true,
		AutoCompleteDesc: "mock",
		AutoCompleteHint: "mock",
		DisplayName:      "mock",
	}
}

func (mscp *MockSlashCommandProvider) DoCommand(a *App, rctx request.CTX, args *model.CommandArgs, message string) *model.CommandResponse {
	mscp.Args = args
	mscp.Message = message
	return &model.CommandResponse{
		Text:         "mock",
		ResponseType: model.CommandResponseTypeEphemeral,
	}
}

func TestPluginExecuteSlashCommand(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	slashCommandMock := &MockSlashCommandProvider{}
	RegisterCommandProvider(slashCommandMock)

	newUser := th.CreateUser(t)
	th.LinkUserToTeam(t, newUser, th.BasicTeam)

	t.Run("run invite command", func(t *testing.T) {
		args := &model.CommandArgs{
			Command:   "/mock @" + newUser.Username,
			TeamId:    th.BasicTeam.Id,
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
		}
		_, err := api.ExecuteSlashCommand(args)
		require.NoError(t, err)
		require.Equal(t, args, slashCommandMock.Args)
		require.Equal(t, "@"+newUser.Username, slashCommandMock.Message)
	})
}

func TestPluginAPISearchPostsInTeamByUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	basicPostText := &th.BasicPost.Message
	unknownTerm := "Unknown Message"

	testCases := []struct {
		description      string
		teamID           string
		userID           string
		params           model.SearchParameter
		expectedPostsLen int
	}{
		{
			"empty params",
			th.BasicTeam.Id,
			th.BasicUser.Id,
			model.SearchParameter{},
			0,
		},
		{
			"doesn't match any posts",
			th.BasicTeam.Id,
			th.BasicUser.Id,
			model.SearchParameter{Terms: &unknownTerm},
			0,
		},
		{
			"matched posts",
			th.BasicTeam.Id,
			th.BasicUser.Id,
			model.SearchParameter{Terms: basicPostText},
			1,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.description, func(t *testing.T) {
			searchResults, err := api.SearchPostsInTeamForUser(testCase.teamID, testCase.userID, testCase.params)
			assert.Nil(t, err)
			assert.Equal(t, testCase.expectedPostsLen, len(searchResults.Posts))
		})
	}
}

func TestPluginAPICreateCommandAndListCommands(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	foundCommand := func(listXCommand func(teamID string) ([]*model.Command, error)) bool {
		cmds, appErr := listXCommand(th.BasicTeam.Id)
		require.NoError(t, appErr)

		for _, cmd := range cmds {
			if cmd.Trigger == "testcmd" {
				return true
			}
		}
		return false
	}

	require.False(t, foundCommand(api.ListCommands))

	cmd := &model.Command{
		TeamId:  th.BasicTeam.Id,
		Trigger: "testcmd",
		Method:  "G",
		URL:     "http://test.com/testcmd",
	}

	cmd, appErr := api.CreateCommand(cmd)
	require.NoError(t, appErr)

	newCmd, appErr := api.GetCommand(cmd.Id)
	require.NoError(t, appErr)
	require.Equal(t, "pluginid", newCmd.PluginId)
	require.Equal(t, "", newCmd.CreatorId)
	require.True(t, foundCommand(api.ListCommands))
	require.True(t, foundCommand(api.ListCustomCommands))
	require.False(t, foundCommand(api.ListPluginCommands))
}

func TestPluginAPIUpdateCommand(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	cmd := &model.Command{
		TeamId:  th.BasicTeam.Id,
		Trigger: "testcmd",
		Method:  "G",
		URL:     "http://test.com/testcmd",
	}

	cmd, appErr := api.CreateCommand(cmd)
	require.NoError(t, appErr)

	newCmd, appErr := api.GetCommand(cmd.Id)
	require.NoError(t, appErr)
	require.Equal(t, "pluginid", newCmd.PluginId)
	require.Equal(t, "", newCmd.CreatorId)

	newCmd.Trigger = "NewTrigger"
	newCmd.PluginId = "CannotChangeMe"
	newCmd2, appErr := api.UpdateCommand(newCmd.Id, newCmd)
	require.NoError(t, appErr)
	require.Equal(t, "pluginid", newCmd2.PluginId)
	require.Equal(t, "newtrigger", newCmd2.Trigger)

	team1 := th.CreateTeam(t)

	newCmd2.PluginId = "CannotChangeMe"
	newCmd2.Trigger = "anotherNewTrigger"
	newCmd2.TeamId = team1.Id
	newCmd3, appErr := api.UpdateCommand(newCmd2.Id, newCmd2)
	require.NoError(t, appErr)
	require.Equal(t, "pluginid", newCmd3.PluginId)
	require.Equal(t, "anothernewtrigger", newCmd3.Trigger)
	require.Equal(t, team1.Id, newCmd3.TeamId)

	newCmd3.Trigger = "anotherNewTriggerAgain"
	newCmd3.TeamId = ""
	newCmd4, appErr := api.UpdateCommand(newCmd2.Id, newCmd2)
	require.NoError(t, appErr)
	require.Equal(t, "anothernewtriggeragain", newCmd4.Trigger)
	require.Equal(t, team1.Id, newCmd4.TeamId)

	// Updating a command's trigger to one that already exists should fail.
	cmd2 := &model.Command{
		TeamId:  team1.Id,
		Trigger: "uniquetrigger",
		Method:  "G",
		URL:     "http://test.com/uniquetrigger",
	}
	cmd2, appErr = api.CreateCommand(cmd2)
	require.NoError(t, appErr)

	cmd2.Trigger = "anotherNewTriggerAgain"
	_, appErr = api.UpdateCommand(cmd2.Id, cmd2)
	require.Error(t, appErr)
	var appError *model.AppError
	require.ErrorAs(t, appErr, &appError)
	require.Equal(t, "api.command.duplicate_trigger.app_error", appError.Id)
}

func TestPluginAPIIsEnterpriseReady(t *testing.T) {
	oldValue := model.BuildEnterpriseReady
	defer func() { model.BuildEnterpriseReady = oldValue }()

	model.BuildEnterpriseReady = "true"
	th := Setup(t)

	api := th.SetupPluginAPI()

	assert.Equal(t, true, api.IsEnterpriseReady())
}

func TestPluginUploadsAPI(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	pluginCode := fmt.Sprintf(`
    package main

    import (
		  "fmt"
			"bytes"

      "github.com/mattermost/mattermost/server/public/model"
      "github.com/mattermost/mattermost/server/public/plugin"
    )

    type TestPlugin struct {
      plugin.MattermostPlugin
    }

	  func (p *TestPlugin) OnActivate() error {
		  data := []byte("some content to upload")
			us, err := p.API.CreateUploadSession(&model.UploadSession{
			  Id: "%s",
				UserId: "%s",
				ChannelId: "%s",
				Type: model.UploadTypeAttachment,
			  FileSize: int64(len(data)),
				Filename: "upload.test",
			})
			if err != nil {
			  return fmt.Errorf("failed to create upload session: %%w", err)
			}

			us2, err := p.API.GetUploadSession(us.Id)
			if err != nil {
			  return fmt.Errorf("failed to get upload session: %%w", err)
			}

			if us.Id != us2.Id {
			  return fmt.Errorf("upload sessions should match")
			}

			fi, err := p.API.UploadData(us, bytes.NewBuffer(data))
			if err != nil {
			  return fmt.Errorf("failed to upload data: %%w", err)
			}

			if fi == nil || fi.Id == "" {
			  return fmt.Errorf("fileinfo should be set")
			}

			fileData, appErr := p.API.GetFile(fi.Id)
			if appErr != nil {
			  return fmt.Errorf("failed to get file data: %%w", err)
			}

			if !bytes.Equal(data, fileData) {
			  return fmt.Errorf("file data should match")
			}

		  return nil
	  }

    func main() {
      plugin.ClientMain(&TestPlugin{})
    }
  `, model.NewId(), th.BasicUser.Id, th.BasicChannel.Id)

	pluginDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	webappPluginDir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	defer os.RemoveAll(pluginDir)
	defer os.RemoveAll(webappPluginDir)

	newPluginAPI := func(manifest *model.Manifest) plugin.API {
		return th.App.NewPluginAPI(th.Context, manifest)
	}
	env, err := plugin.NewEnvironment(newPluginAPI, NewDriverImpl(th.App.Srv()), pluginDir, webappPluginDir, th.App.Log(), nil)
	require.NoError(t, err)

	th.App.ch.SetPluginsEnvironment(env)

	pluginID := "testplugin"
	pluginManifest := `{"id": "testplugin", "server": {"executable": "backend.exe"}}`
	backend := filepath.Join(pluginDir, pluginID, "backend.exe")
	utils.CompileGo(t, pluginCode, backend)

	err = os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), []byte(pluginManifest), 0600)
	require.NoError(t, err)
	manifest, activated, reterr := env.Activate(pluginID)
	require.NoError(t, reterr)
	require.NotNil(t, manifest)
	require.True(t, activated)
}

//go:embed plugin_api_tests/manual.test_configuration_will_be_saved_hook/main.tmpl
var configurationWillBeSavedHookTemplate string

func TestConfigurationWillBeSavedHook(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	getPluginCode := func(hookCode string) string {
		return fmt.Sprintf(configurationWillBeSavedHookTemplate, hookCode)
	}

	runPlugin := func(t *testing.T, code string) {
		pluginDir, err := os.MkdirTemp("", "")
		require.NoError(t, err)
		webappPluginDir, err := os.MkdirTemp("", "")
		require.NoError(t, err)
		defer os.RemoveAll(pluginDir)
		defer os.RemoveAll(webappPluginDir)

		newPluginAPI := func(manifest *model.Manifest) plugin.API {
			return th.App.NewPluginAPI(th.Context, manifest)
		}
		env, err := plugin.NewEnvironment(newPluginAPI, NewDriverImpl(th.App.Srv()), pluginDir, webappPluginDir, th.App.Log(), nil)
		require.NoError(t, err)

		th.App.ch.SetPluginsEnvironment(env)

		pluginID := "testplugin"
		pluginManifest := `{"id": "testplugin", "server": {"executable": "backend.exe"}}`
		backend := filepath.Join(pluginDir, pluginID, "backend.exe")
		utils.CompileGo(t, code, backend)

		err = os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), []byte(pluginManifest), 0600)
		require.NoError(t, err)
		manifest, activated, reterr := env.Activate(pluginID)
		require.NoError(t, reterr)
		require.NotNil(t, manifest)
		require.True(t, activated)
	}

	t.Run("error", func(t *testing.T) {
		hookCode := `
    return nil, fmt.Errorf("plugin hook failed")
    `

		runPlugin(t, getPluginCode(hookCode))

		cfg := th.App.Config()
		_, _, appErr := th.App.SaveConfig(cfg, false)
		require.NotNil(t, appErr)
		require.Equal(t, "saveConfig: An error occurred running the plugin hook on configuration save., plugin hook failed", appErr.Error())

		require.Equal(t, cfg, th.App.Config())
	})

	t.Run("AppError", func(t *testing.T) {
		hookCode := `
    return nil, model.NewAppError("saveConfig", "custom_error", nil, "", 400)
    `

		runPlugin(t, getPluginCode(hookCode))

		cfg := th.App.Config()
		_, _, appErr := th.App.SaveConfig(cfg, false)
		require.NotNil(t, appErr)
		require.Equal(t, "custom_error", appErr.Id)

		require.Equal(t, cfg, th.App.Config())
	})

	t.Run("no error, no config change", func(t *testing.T) {
		hookCode := `
    return nil, nil
    `

		runPlugin(t, getPluginCode(hookCode))

		cfg := th.App.Config()
		_, newCfg, appErr := th.App.SaveConfig(cfg, false)
		require.Nil(t, appErr)
		require.Equal(t, cfg, newCfg)
	})

	t.Run("config change", func(t *testing.T) {
		hookCode := `
    cfg := newCfg.Clone()
		cfg.PluginSettings.Plugins["custom_plugin"] = map[string]any{
		  "custom_key": "custom_val",
		}
    return cfg, nil
    `

		runPlugin(t, getPluginCode(hookCode))

		cfg := th.App.Config()
		_, newCfg, appErr := th.App.SaveConfig(cfg, false)
		require.Nil(t, appErr)
		require.NotEqual(t, cfg, newCfg)
		require.Equal(t, map[string]any{
			"custom_key": "custom_val",
		}, newCfg.PluginSettings.Plugins["custom_plugin"])
	})
}

func TestSendPushNotification(t *testing.T) {
	mainHelper.Parallel(t)
	if testing.Short() {
		t.Skip("skipping TestSendPushNotification test in short mode")
	}

	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	// Create 3 users, each having 2 sessions.
	type userSession struct {
		user    *model.User
		session *model.Session
	}
	var userSessions []userSession
	for range 3 {
		u := th.CreateUser(t)
		sess, err := th.App.CreateSession(th.Context, &model.Session{
			UserId:    u.Id,
			DeviceId:  "deviceID" + u.Id,
			ExpiresAt: model.GetMillis() + 100000,
		})
		require.Nil(t, err)
		// We don't need to track the 2nd session.
		_, err = th.App.CreateSession(th.Context, &model.Session{
			UserId:    u.Id,
			DeviceId:  "deviceID" + u.Id,
			ExpiresAt: model.GetMillis() + 100000,
		})
		require.Nil(t, err)
		_, err = th.App.AddTeamMember(th.Context, th.BasicTeam.Id, u.Id)
		require.Nil(t, err)
		th.AddUserToChannel(t, u, th.BasicChannel)
		userSessions = append(userSessions, userSession{
			user:    u,
			session: sess,
		})
	}

	handler := &testPushNotificationHandler{
		t:        t,
		behavior: "simple",
	}
	pushServer := httptest.NewServer(
		http.HandlerFunc(handler.handleReq),
	)
	defer pushServer.Close()

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.EmailSettings.PushNotificationContents = model.FullNotification
		*cfg.EmailSettings.PushNotificationServer = pushServer.URL
	})

	var wg sync.WaitGroup
	for _, data := range userSessions {
		wg.Add(1)
		go func(user model.User) {
			defer wg.Done()
			post := th.CreatePost(t, th.BasicChannel)
			post.Message = "started a conversation"
			notification := &model.PushNotification{
				Category:    model.CategoryCanReply,
				Version:     model.PushMessageV2,
				Type:        model.PushTypeMessage,
				TeamId:      th.BasicChannel.TeamId,
				ChannelId:   th.BasicChannel.Id,
				PostId:      post.Id,
				RootId:      post.RootId,
				SenderId:    post.UserId,
				SenderName:  "Sender Name",
				PostType:    post.Type,
				ChannelType: th.BasicChannel.Type,
				Message:     "Custom message",
			}
			appErr := api.SendPushNotification(notification, user.Id)
			require.Nil(t, appErr)
		}(*data.user)
	}
	wg.Wait()

	// Hack to let the worker goroutines complete.
	time.Sleep(1 * time.Second)
	// Server side verification.
	var numMessages int
	for _, n := range handler.notifications() {
		switch n.Type {
		case model.PushTypeMessage:
			numMessages++
			assert.Equal(t, th.BasicChannel.Id, n.ChannelId)
			assert.Equal(t, "Custom message", n.Message)
		default:
			assert.Fail(t, "should not receive any other push notification types")
		}
	}
	assert.Equal(t, 6, numMessages)
}

func TestPluginServeMetrics(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t, StartMetrics)

	var prevEnable *bool
	var prevAddress *string
	th.App.UpdateConfig(func(cfg *model.Config) {
		prevEnable = cfg.MetricsSettings.Enable
		prevAddress = cfg.MetricsSettings.ListenAddress
		cfg.MetricsSettings.Enable = new(true)
		cfg.MetricsSettings.ListenAddress = new(":30067")
	})
	defer th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.MetricsSettings.Enable = prevEnable
		cfg.MetricsSettings.ListenAddress = prevAddress
	})

	fullPath := filepath.Join(server.GetPackagePath(), "channels", "app", "plugin_api_tests", "manual.test_serve_metrics_plugin", "main.go")

	pluginCode, err := os.ReadFile(fullPath)
	require.NoError(t, err)
	require.NotEmpty(t, pluginCode)

	tearDown, ids, errors := SetAppEnvironmentWithPlugins(t, []string{string(pluginCode)}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.NoError(t, errors[0])
	require.Len(t, ids, 1)

	pluginID := ids[0]
	require.NotEmpty(t, pluginID)

	reqURL := fmt.Sprintf("http://localhost%s/plugins/%s/metrics", *th.App.Config().MetricsSettings.ListenAddress, pluginID)
	req, err := http.NewRequest("GET", reqURL, nil)
	require.NoError(t, err)

	client := &http.Client{}
	resp, err := client.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "METRICS", string(body))

	reqURL = fmt.Sprintf("http://localhost%s/plugins/%s/metrics/subpath", *th.App.Config().MetricsSettings.ListenAddress, pluginID)
	req, err = http.NewRequest("GET", reqURL, nil)
	require.NoError(t, err)

	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "METRICS SUBPATH", string(body))
}

func TestPluginGetChannelsForTeamForUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	user := th.CreateUser(t)

	team1 := th.CreateTeam(t)
	th.LinkUserToTeam(t, user, team1)
	team2 := th.CreateTeam(t)
	th.LinkUserToTeam(t, user, team2)

	channel1 := th.CreateChannel(t, team1)
	th.AddUserToChannel(t, user, channel1)
	channel2 := th.CreateChannel(t, team2)
	th.AddUserToChannel(t, user, channel2)

	dmChannel := th.CreateDmChannel(t, user)

	pluginCode := `
	package main
	import (
		"github.com/mattermost/mattermost/server/public/model"
		"github.com/mattermost/mattermost/server/public/plugin"
		"github.com/pkg/errors"
	)

	const (
		userID = "` + user.Id + `"
		teamID1 = "` + team1.Id + `"
		teamID2 = "` + team2.Id + `"
		channelID1 = "` + channel1.Id + `"
		channelID2 = "` + channel2.Id + `"
		dmChannelID = "` + dmChannel.Id + `"
	)

	type TestPlugin struct {
		plugin.MattermostPlugin
	}

	func checkForChannels(channels []*model.Channel, expectedLength int, channel1Expected, channel2Expected, dmChannelExpected bool) string {
		if len(channels) != expectedLength {
			return "Returned the wrong number of channels"
		}

		var channel1Found, channel2Found, dmChannelFound bool
		for _, channel := range channels {
			if channel.Id == channelID1 {
				channel1Found = true
			} else if channel.Id == channelID2 {
				channel2Found = true
			} else if channel.Id == dmChannelID {
				dmChannelFound = true
			}
		}

		if channel1Found && !channel1Expected {
			return "Channel 1 found"
		} else if !channel1Found && channel1Expected {
			return "Channel 1 not found"
		} else if channel2Found && !channel2Expected {
			return "Channel 2 found"
		} else if !channel2Found && channel2Expected {
			return "Channel 2 not found"
		} else if dmChannelFound && !dmChannelExpected {
			return "DM Channel found"
		} else if !dmChannelFound && dmChannelExpected {
			return "DM Channel not found"
		} else {
			return ""
		}
	}

	func (p *TestPlugin) OnActivate() error {
		if channels, appErr := p.API.GetChannelsForTeamForUser(teamID1, userID, true); appErr != nil {
			return appErr
		} else if msg := checkForChannels(channels, 4, true, false, true); msg != "" {
			return errors.New(msg + " when called with team ID 1")
		}

		if channels, appErr := p.API.GetChannelsForTeamForUser(teamID2, userID, true); appErr != nil {
			return appErr
		} else if msg := checkForChannels(channels, 4, false, true, true); msg != "" {
			return errors.New(msg + " when called with team ID 2")
		}

		if channels, appErr := p.API.GetChannelsForTeamForUser("", userID, true); appErr != nil {
			return appErr
		} else if msg := checkForChannels(channels, 7, true, true, true); msg != "" {
			return errors.New(msg + " when called with empty team ID")
		}

		return nil
	}

	func main() {
		plugin.ClientMain(&TestPlugin{})
	}`
	pluginID := "testplugin"
	pluginManifest := `{"id": "testplugin", "server": {"executable": "backend.exe"}}`

	setupPluginAPITest(t, pluginCode, pluginManifest, pluginID, th.App, th.Context)
}

func TestPluginPatchChannelMembersNotifications(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should be able to set fields for multiple members", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, th.BasicUser, channel)
		th.AddUserToChannel(t, th.BasicUser2, channel)

		member1, err := th.App.GetChannelMember(th.Context, channel.Id, th.BasicUser.Id)
		require.Nil(t, err)
		require.Equal(t, "", member1.NotifyProps["test_field"])
		require.Equal(t, model.IgnoreChannelMentionsDefault, member1.NotifyProps[model.IgnoreChannelMentionsNotifyProp])
		member2, err := th.App.GetChannelMember(th.Context, channel.Id, th.BasicUser2.Id)
		require.Nil(t, err)
		require.Equal(t, "", member2.NotifyProps["test_field"])
		require.Equal(t, model.IgnoreChannelMentionsDefault, member2.NotifyProps[model.IgnoreChannelMentionsNotifyProp])

		pluginCode := `
			package main
			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
			)

			const (
				channelID = "` + channel.Id + `"
				userID1 = "` + th.BasicUser.Id + `"
				userID2 = "` + th.BasicUser2.Id + `"
			)

			type TestPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *TestPlugin) OnActivate() error {
				return p.API.PatchChannelMembersNotifications(
					[]*model.ChannelMemberIdentifier{
						{ChannelId: channelID, UserId: userID1},
						{ChannelId: channelID, UserId: userID2},
					},
					map[string]string{
						"test_field":                          "test_value",
						model.IgnoreChannelMentionsNotifyProp: model.IgnoreChannelMentionsOn,
					},
				)
			}

			func main() {
				plugin.ClientMain(&TestPlugin{})
			}`
		pluginID := "testplugin"
		pluginManifest := `{"id": "testplugin", "server": {"executable": "backend.exe"}}`

		setupPluginAPITest(t, pluginCode, pluginManifest, pluginID, th.App, th.Context)

		updated1, err := th.App.GetChannelMember(th.Context, member1.ChannelId, member1.UserId)
		require.Nil(t, err)
		updated2, err := th.App.GetChannelMember(th.Context, member2.ChannelId, member2.UserId)
		require.Nil(t, err)

		assert.Equal(t, member1.NotifyProps[model.MarkUnreadNotifyProp], updated1.NotifyProps[model.MarkUnreadNotifyProp])
		assert.Equal(t, "test_value", updated1.NotifyProps["test_field"])
		assert.Equal(t, model.IgnoreChannelMentionsOn, updated1.NotifyProps[model.IgnoreChannelMentionsNotifyProp])
		assert.Equal(t, member2.NotifyProps[model.MarkUnreadNotifyProp], updated2.NotifyProps[model.MarkUnreadNotifyProp])
		assert.Equal(t, "test_value", updated2.NotifyProps["test_field"])
		assert.Equal(t, model.IgnoreChannelMentionsOn, updated2.NotifyProps[model.IgnoreChannelMentionsNotifyProp])
	})

	t.Run("should be able to clear a field", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, th.BasicUser, channel)

		member, err := th.App.GetChannelMember(th.Context, channel.Id, th.BasicUser.Id)
		require.Nil(t, err)

		member.NotifyProps["test_field"] = "test_value"
		_, err = th.App.updateChannelMember(th.Context, member)
		require.Nil(t, err)

		member, err = th.App.GetChannelMember(th.Context, channel.Id, th.BasicUser.Id)
		require.Nil(t, err)
		require.Equal(t, "test_value", member.NotifyProps["test_field"])

		pluginCode := `
			package main
			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
			)

			const (
				channelID = "` + channel.Id + `"
				userID = "` + th.BasicUser.Id + `"
			)

			type TestPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *TestPlugin) OnActivate() error {
				return p.API.PatchChannelMembersNotifications(
					[]*model.ChannelMemberIdentifier{
						{ChannelId: channelID, UserId: userID},
					},
					map[string]string{
						"test_field": "",
					},
				)
			}

			func main() {
				plugin.ClientMain(&TestPlugin{})
			}`
		pluginID := "testplugin"
		pluginManifest := `{"id": "testplugin", "server": {"executable": "backend.exe"}}`

		setupPluginAPITest(t, pluginCode, pluginManifest, pluginID, th.App, th.Context)

		updated, err := th.App.GetChannelMember(th.Context, member.ChannelId, member.UserId)
		require.Nil(t, err)

		assert.Equal(t, "", updated.NotifyProps["test_field"])
	})
}

func TestPluginServeHTTPCompatibility(t *testing.T) {
	th := Setup(t).InitBasic(t)

	pluginCode := `
	package main

	import (
		"net/http"
		"github.com/mattermost/mattermost/server/public/plugin"
	)

	type MyPlugin struct {
		plugin.MattermostPlugin
	}

	func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("plugin response"))
	}

	func main() {
		plugin.ClientMain(&MyPlugin{})
	}
	`

	for goVersion := range strings.FieldsSeq(os.Getenv("GO_COMPATIBILITY_TEST_VERSIONS")) {
		t.Run(goVersion, func(t *testing.T) {
			tearDown, ids, errs := SetAppEnvironmentWithPluginsGoVersion(t, []string{pluginCode}, th.App, th.NewPluginAPI, goVersion)
			defer tearDown()
			require.NoError(t, errs[0])
			require.Len(t, ids, 1)
			pluginID := ids[0]

			res := makePluginHTTPRequest(t, pluginID, th.Server.ListenAddr.Port, "")
			assert.Equal(t, "plugin response", res)
		})
	}
}

func TestPluginAPICreatePropertyField(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("should allow creation after deleting fields", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		// Register a property group first so the version check can look it up
		group, err := api.RegisterPropertyGroup("testgroup" + model.NewId())
		require.NoError(t, err)

		// Create 20 property fields
		var createdFields []*model.PropertyField
		for i := 1; i <= 20; i++ {
			field := &model.PropertyField{
				GroupID:  group.ID,
				Name:     fmt.Sprintf("field_%d", i),
				Type:     model.PropertyFieldTypeText,
				CreateAt: model.GetMillis(),
				UpdateAt: model.GetMillis(),
			}

			var created *model.PropertyField
			created, err = api.CreatePropertyField(field)
			require.NoError(t, err)
			createdFields = append(createdFields, created)
		}

		// Delete one field
		err = api.DeletePropertyField(group.ID, createdFields[0].ID)
		require.NoError(t, err)

		// Should now be able to create another field
		newField := &model.PropertyField{
			GroupID:  group.ID,
			Name:     "new_field",
			Type:     model.PropertyFieldTypeText,
			CreateAt: model.GetMillis(),
			UpdateAt: model.GetMillis(),
		}

		created, err := api.CreatePropertyField(newField)
		require.NoError(t, err)
		assert.Equal(t, newField.Name, created.Name)
	})

	t.Run("should not count deleted fields", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		// Register a property group first so the version check can look it up
		group, err := api.RegisterPropertyGroup("testgroup" + model.NewId())
		require.NoError(t, err)

		// Create and delete 5 fields
		for i := 1; i <= 5; i++ {
			field := &model.PropertyField{
				GroupID:  group.ID,
				Name:     fmt.Sprintf("deleted_field_%d", i),
				Type:     model.PropertyFieldTypeText,
				CreateAt: model.GetMillis(),
				UpdateAt: model.GetMillis(),
			}

			created, err := api.CreatePropertyField(field)
			require.NoError(t, err)

			err = api.DeletePropertyField(group.ID, created.ID)
			require.NoError(t, err)
		}

		// Should be able to create multiple active fields
		for i := 1; i <= 20; i++ {
			field := &model.PropertyField{
				GroupID:  group.ID,
				Name:     fmt.Sprintf("active_field_%d", i),
				Type:     model.PropertyFieldTypeText,
				CreateAt: model.GetMillis(),
				UpdateAt: model.GetMillis(),
			}

			created, err := api.CreatePropertyField(field)
			require.NoError(t, err)
			assert.Equal(t, field.Name, created.Name)
		}
	})

	t.Run("should reject empty or invalid group ID", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		// Test with empty group ID - should fail validation
		field := &model.PropertyField{
			GroupID:  "",
			Name:     "test_field",
			Type:     model.PropertyFieldTypeText,
			CreateAt: model.GetMillis(),
			UpdateAt: model.GetMillis(),
		}

		created, err := api.CreatePropertyField(field)
		require.Error(t, err) // Should fail due to invalid GroupID
		assert.Nil(t, created)

		// Test with nil field - should fail gracefully
		created, err = api.CreatePropertyField(nil)
		require.Error(t, err) // Should fail when given nil input
		assert.Nil(t, created)
		assert.Contains(t, err.Error(), "property field is required")
	})
}

// TestPluginAPIGetPropertyFieldProjectsLegacyPermissions asserts that a
// plugin -- a v2 caller with no version negotiation -- reads Protected,
// PermissionField/Values/Options and owners computed from a field's
// permissions object, on every read method, even for a field whose legacy
// columns were never written directly.
func TestPluginAPIGetPropertyFieldProjectsLegacyPermissions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	// api.RegisterPropertyGroup hardcodes v1, which never holds a permissions
	// object, so register the v2 group directly through the app layer.
	group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{
		Name:    "plugin_projection_" + model.NewId(),
		Version: model.PropertyGroupVersionV2,
	})
	require.Nil(t, appErr)

	ownerID := model.NewId()
	field, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "projected field",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Permissions: &model.Permissions{
			Restrictions: &model.Restrictions{
				Field:  model.WriteOnly{Write: model.PermissionLevelNone},
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelMember},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelAdmin},
			},
			Grants: []model.Grant{
				{Identity: model.Identity{Type: model.PropertyOwnerTypeUser, ID: ownerID}, Allow: []string{model.PropertyActionValueWrite}},
			},
		},
	})
	require.NoError(t, sErr)

	assertProjected := func(t *testing.T, got *model.PropertyField) {
		t.Helper()
		require.NotNil(t, got)
		assert.True(t, got.Protected)
		require.NotNil(t, got.PermissionField)
		assert.Equal(t, model.PermissionLevelNone, *got.PermissionField)
		require.NotNil(t, got.PermissionValues)
		assert.Equal(t, model.PermissionLevelMember, *got.PermissionValues)
		require.NotNil(t, got.PermissionOptions)
		assert.Equal(t, model.PermissionLevelAdmin, *got.PermissionOptions)
		owners := model.GetPropertyFieldOwners(got)
		require.Len(t, owners, 1)
		assert.Equal(t, ownerID, owners[0].ID)
	}

	t.Run("GetPropertyField", func(t *testing.T) {
		got, err := api.GetPropertyField(group.ID, field.ID)
		require.NoError(t, err)
		assertProjected(t, got)
	})

	t.Run("GetPropertyFields", func(t *testing.T) {
		got, err := api.GetPropertyFields(group.ID, []string{field.ID})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assertProjected(t, got[0])
	})

	t.Run("SearchPropertyFields", func(t *testing.T) {
		got, err := api.SearchPropertyFields(group.ID, model.PropertyFieldSearchOpts{GroupID: group.ID, PerPage: 10})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assertProjected(t, got[0])
	})

	t.Run("GetPropertyFieldByName", func(t *testing.T) {
		got, err := api.GetPropertyFieldByName(group.ID, "", field.Name)
		require.NoError(t, err)
		assertProjected(t, got)
	})

	// Store hydration overrides the stored Protected/Permission* columns with the
	// values projected from Permissions, so a load-modify-save does not look like a
	// legacy-column change. Attrs (owners, access_mode) are still projected only on
	// the plugin/v2 copy via ProjectLegacyPermissions.
	stored, appErr := th.App.GetPropertyField(th.Context, group.ID, field.ID)
	require.Nil(t, appErr)
	require.NotNil(t, stored)
	assert.True(t, stored.Protected)
	require.NotNil(t, stored.PermissionField)
	assert.Equal(t, model.PermissionLevelNone, *stored.PermissionField)
	require.NotNil(t, stored.PermissionValues)
	assert.Equal(t, model.PermissionLevelMember, *stored.PermissionValues)
	require.NotNil(t, stored.PermissionOptions)
	assert.Equal(t, model.PermissionLevelAdmin, *stored.PermissionOptions)
}

func TestPluginAPIPropertyFieldReadsFollowLinkedTemplate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	api := th.SetupPluginAPI()

	group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{
		Name:    "plugin_linked_projection_" + model.NewId(),
		Version: model.PropertyGroupVersionV2,
	})
	require.Nil(t, appErr)

	restrictions := func() *model.Restrictions {
		return &model.Restrictions{
			Field:  model.WriteOnly{Write: model.PermissionLevelNone},
			Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
			Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
		}
	}
	template, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:     group.ID,
		Name:        "masked_template",
		Type:        model.PropertyFieldTypeText,
		ObjectType:  model.PropertyFieldObjectTypeTemplate,
		TargetType:  string(model.PropertyFieldTargetLevelSystem),
		Permissions: &model.Permissions{Restrictions: restrictions(), Masking: &model.Masking{}},
	})
	require.NoError(t, sErr)
	linked, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:       group.ID,
		Name:          "linked_field",
		Type:          model.PropertyFieldTypeText,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &template.ID,
		Permissions:   &model.Permissions{Restrictions: restrictions()},
	})
	require.NoError(t, sErr)
	require.NotContains(t, linked.Attrs, model.PropertyAttrsAccessMode)

	assertFollowsTemplate := func(t *testing.T, got *model.PropertyField) {
		t.Helper()
		require.NotNil(t, got)
		assert.Equal(t, model.PropertyAccessModeSharedOnly, got.Attrs[model.PropertyAttrsAccessMode])
		assert.Equal(t, true, got.Attrs[model.PropertyAttrsProtected])
		assert.True(t, got.Protected)
	}
	findLinked := func(t *testing.T, fields []*model.PropertyField) *model.PropertyField {
		t.Helper()
		for _, f := range fields {
			if f.ID == linked.ID {
				return f
			}
		}
		require.Fail(t, "linked field not returned")
		return nil
	}

	t.Run("GetPropertyField", func(t *testing.T) {
		got, err := api.GetPropertyField(group.ID, linked.ID)
		require.NoError(t, err)
		assertFollowsTemplate(t, got)
	})

	t.Run("GetPropertyFields", func(t *testing.T) {
		got, err := api.GetPropertyFields(group.ID, []string{linked.ID})
		require.NoError(t, err)
		assertFollowsTemplate(t, findLinked(t, got))
	})

	t.Run("SearchPropertyFields", func(t *testing.T) {
		got, err := api.SearchPropertyFields(group.ID, model.PropertyFieldSearchOpts{GroupID: group.ID, PerPage: 10})
		require.NoError(t, err)
		assertFollowsTemplate(t, findLinked(t, got))
	})

	t.Run("GetPropertyFieldByName", func(t *testing.T) {
		got, err := api.GetPropertyFieldByName(group.ID, "", linked.Name)
		require.NoError(t, err)
		assertFollowsTemplate(t, got)
	})
}

func TestPluginAPIPropertyValueWithOptions(t *testing.T) {
	mainHelper.Parallel(t)

	setup := func(t *testing.T) (*PluginAPI, *model.PropertyGroup, *model.PropertyField) {
		th := Setup(t).InitBasic(t)
		api := th.SetupPluginAPI()

		group, err := api.RegisterPropertyGroup("optsgroup" + model.NewId())
		require.NoError(t, err)

		field, err := api.CreatePropertyField(&model.PropertyField{
			GroupID: group.ID,
			Name:    "opt_field",
			Type:    model.PropertyFieldTypeText,
		})
		require.NoError(t, err)
		return api, group, field
	}

	opts := model.PropertyRequestOptions{ActingAsScope: "entra"}

	t.Run("UpsertPropertyValueWithOptions creates and reads back a value", func(t *testing.T) {
		api, group, field := setup(t)

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetType: "user",
			TargetID:   model.NewId(),
			Value:      json.RawMessage(`"hello"`),
		}

		upserted, err := api.UpsertPropertyValueWithOptions(value, opts)
		require.NoError(t, err)
		require.NotNil(t, upserted)

		got, err := api.GetPropertyValue(group.ID, upserted.ID)
		require.NoError(t, err)
		assert.JSONEq(t, `"hello"`, string(got.Value))
	})

	t.Run("UpsertPropertyValuesWithOptions upserts multiple values", func(t *testing.T) {
		api, group, field := setup(t)

		targetID := model.NewId()
		values := []*model.PropertyValue{
			{GroupID: group.ID, FieldID: field.ID, TargetType: "user", TargetID: targetID, Value: json.RawMessage(`"a"`)},
		}

		upserted, err := api.UpsertPropertyValuesWithOptions(values, opts)
		require.NoError(t, err)
		require.Len(t, upserted, 1)
	})

	t.Run("DeletePropertyValueWithOptions deletes a value", func(t *testing.T) {
		api, group, field := setup(t)

		upserted, err := api.UpsertPropertyValueWithOptions(&model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetType: "user",
			TargetID:   model.NewId(),
			Value:      json.RawMessage(`"x"`),
		}, opts)
		require.NoError(t, err)

		require.NoError(t, api.DeletePropertyValueWithOptions(group.ID, upserted.ID, opts))
	})

	t.Run("DeletePropertyValuesForTargetWithOptions deprovisions a target", func(t *testing.T) {
		api, group, field := setup(t)

		targetID := model.NewId()
		_, err := api.UpsertPropertyValueWithOptions(&model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetType: "user",
			TargetID:   targetID,
			Value:      json.RawMessage(`"y"`),
		}, opts)
		require.NoError(t, err)

		require.NoError(t, api.DeletePropertyValuesForTargetWithOptions(group.ID, "user", targetID, opts))

		remaining, err := api.SearchPropertyValues(group.ID, model.PropertyValueSearchOpts{
			GroupID:    group.ID,
			TargetType: "user",
			TargetIDs:  []string{targetID},
			PerPage:    10,
		})
		require.NoError(t, err)
		assert.Empty(t, remaining)
	})

	t.Run("DeletePropertyValuesForFieldWithOptions deletes all values for a field", func(t *testing.T) {
		api, group, field := setup(t)

		_, err := api.UpsertPropertyValueWithOptions(&model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetType: "user",
			TargetID:   model.NewId(),
			Value:      json.RawMessage(`"z"`),
		}, opts)
		require.NoError(t, err)

		require.NoError(t, api.DeletePropertyValuesForFieldWithOptions(group.ID, field.ID, opts))
	})
}

func TestPluginAPICountPropertyFields(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("should count active property fields only", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		group, groupErr := api.RegisterPropertyGroup(model.NewId())
		require.NoError(t, groupErr)

		// Create 5 fields
		var createdFields []*model.PropertyField
		for i := 1; i <= 5; i++ {
			field := &model.PropertyField{
				GroupID:  group.ID,
				Name:     fmt.Sprintf("field_%d", i),
				Type:     model.PropertyFieldTypeText,
				CreateAt: model.GetMillis(),
				UpdateAt: model.GetMillis(),
			}

			created, err := api.CreatePropertyField(field)
			require.NoError(t, err)
			createdFields = append(createdFields, created)
		}

		// Count active fields
		count, err := api.CountPropertyFields(group.ID, false)
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)

		// Delete 2 fields
		err = api.DeletePropertyField(group.ID, createdFields[0].ID)
		require.NoError(t, err)
		err = api.DeletePropertyField(group.ID, createdFields[1].ID)
		require.NoError(t, err)

		// Count should now be 3
		count, err = api.CountPropertyFields(group.ID, false)
		require.NoError(t, err)
		assert.Equal(t, int64(3), count)
	})

	t.Run("should count all property fields including deleted", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		group, groupErr := api.RegisterPropertyGroup(model.NewId())
		require.NoError(t, groupErr)

		// Create 5 fields
		var createdFields []*model.PropertyField
		for i := 1; i <= 5; i++ {
			field := &model.PropertyField{
				GroupID:  group.ID,
				Name:     fmt.Sprintf("field_%d", i),
				Type:     model.PropertyFieldTypeText,
				CreateAt: model.GetMillis(),
				UpdateAt: model.GetMillis(),
			}

			created, err := api.CreatePropertyField(field)
			require.NoError(t, err)
			createdFields = append(createdFields, created)
		}

		// Count all fields
		count, err := api.CountPropertyFields(group.ID, true)
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)

		// Delete 2 fields
		err = api.DeletePropertyField(group.ID, createdFields[0].ID)
		require.NoError(t, err)
		err = api.DeletePropertyField(group.ID, createdFields[1].ID)
		require.NoError(t, err)

		// Count all should still be 5
		count, err = api.CountPropertyFields(group.ID, true)
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)

		// Count active should be 3
		count, err = api.CountPropertyFields(group.ID, false)
		require.NoError(t, err)
		assert.Equal(t, int64(3), count)
	})

	t.Run("should return 0 for empty group", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		count, err := api.CountPropertyFields("non-existent-group", false)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)

		count, err = api.CountPropertyFields("non-existent-group", true)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
	})
}

func TestPluginAPICreateTeamAnonymousURLs(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t)
	api := th.SetupPluginAPI()

	t.Run("should override team name when UseAnonymousURLs is enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "original-team-name"
		team := &model.Team{
			DisplayName: "Anonymous URL Team",
			Name:        originalName,
			Type:        model.TeamOpen,
		}

		createdTeam, appErr := api.CreateTeam(team)
		require.Nil(t, appErr)
		require.NotNil(t, createdTeam)

		assert.NotEqual(t, originalName, createdTeam.Name, "team name should be overridden by server")
		assert.True(t, model.IsValidId(createdTeam.Name), "team name should be a valid server-generated ID")
		assert.Equal(t, "Anonymous URL Team", createdTeam.DisplayName, "display name should remain unchanged")
	})

	t.Run("should preserve team name when UseAnonymousURLs is disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "preserved-team-name"
		team := &model.Team{
			DisplayName: "Normal Team",
			Name:        originalName,
			Type:        model.TeamOpen,
		}

		createdTeam, appErr := api.CreateTeam(team)
		require.Nil(t, appErr)
		require.NotNil(t, createdTeam)

		assert.Equal(t, originalName, createdTeam.Name, "team name should not be overridden")
	})

	t.Run("should not override team name without Enterprise Advanced license", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "original-team-name"
		team := &model.Team{
			DisplayName: "Enterprise Team",
			Name:        originalName,
			Type:        model.TeamOpen,
		}

		createdTeam, appErr := api.CreateTeam(team)
		require.Nil(t, appErr)
		require.NotNil(t, createdTeam)

		assert.Equal(t, originalName, createdTeam.Name, "team name should not be overridden")
	})
}

func TestPluginAPICreateChannelManagedCategory(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	t.Cleanup(func() {
		th.ConfigStore.SetReadOnlyFF(true)
	})
	// The untagged context a real plugin gets, so the managed category write
	// only succeeds if CreateChannel tags the plugin as the caller itself.
	api := th.SetupPluginAPIWithPluginContext(t)

	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	defer func() {
		appErr := th.App.Srv().RemoveLicense()
		require.Nil(t, appErr)
	}()
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.ManagedChannelCategories = true })
	defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.ManagedChannelCategories = false })

	categoryName := "Operations"
	channel := &model.Channel{
		DisplayName:         "Plugin channel with managed category",
		Name:                "plugin-managed-cat-" + model.NewId(),
		Type:                model.ChannelTypeOpen,
		TeamId:              th.BasicTeam.Id,
		ManagedCategoryName: categoryName,
	}

	createdChannel, appErr := api.CreateChannel(channel)
	require.Nil(t, appErr)
	require.NotNil(t, createdChannel)
	defer func() {
		_ = th.App.ClearChannelManagedCategory(th.Context, createdChannel.Id)
	}()

	th.AddUserToChannel(t, th.BasicUser, createdChannel)

	session := &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}}
	rctx := th.Context.WithSession(session)
	mappings, err := th.App.GetVisibleManagedCategoryMappings(rctx, th.BasicTeam.Id)
	require.Nil(t, err)
	assert.Equal(t, categoryName, mappings[createdChannel.Id])
}

func TestPluginAPICreateSpaceRequiresEnableDocs(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	t.Cleanup(func() { th.ConfigStore.SetReadOnlyFF(true) })
	api := th.SetupPluginAPI()

	newSpace := func() *model.Channel {
		return &model.Channel{
			TeamId:      th.BasicTeam.Id,
			DisplayName: "Space",
			Name:        "space-" + model.NewId(),
			Type:        model.ChannelTypeSpace,
			CreatorId:   th.BasicUser.Id,
		}
	}

	t.Run("EnableDocs off: CreateChannel rejects space type", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = false })

		_, appErr := api.CreateChannel(newSpace())
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	t.Run("EnableDocs on: CreateChannel allows space type", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = false })

		space, appErr := api.CreateChannel(newSpace())
		require.Nil(t, appErr)
		require.Equal(t, model.ChannelTypeSpace, space.Type)
		t.Cleanup(func() {
			require.NoError(t, th.App.Srv().Store().Channel().PermanentDelete(th.Context, space.Id))
		})
	})
}

func TestPluginAPICreateSpaceAndAddMember(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	t.Cleanup(func() {
		th.ConfigStore.SetReadOnlyFF(true)
	})
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = true })
	defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = false })

	api := th.SetupPluginAPI()

	// Reproduces the docs plugin's CreateSpace flow: create the space backing channel,
	// then add the creator as a member. Both must succeed through the plugin API.
	space := &model.Channel{
		TeamId:      th.BasicTeam.Id,
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeSpace,
		CreatorId:   th.BasicUser.Id,
	}
	created, appErr := api.CreateChannel(space)
	require.Nil(t, appErr)
	require.Equal(t, model.ChannelTypeSpace, created.Type)

	member, appErr := api.AddChannelMember(created.Id, th.BasicUser.Id)
	require.Nil(t, appErr)
	require.Equal(t, created.Id, member.ChannelId)
	require.Equal(t, th.BasicUser.Id, member.UserId)

	// AddUserToChannel skips the sidebar default-category assignment for a space backing channel,
	// so the space must not appear in the member's sidebar categories.
	categories, appErr := th.App.GetSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
	require.Nil(t, appErr)
	for _, category := range categories.Categories {
		require.NotContains(t, category.Channels, created.Id, "space backing channel must not appear in the sidebar")
	}

	// AddUserToChannel resolves the space backing channel through the same 404 fallback.
	added, appErr := api.AddUserToChannel(created.Id, th.BasicUser2.Id, th.BasicUser.Id)
	require.Nil(t, appErr)
	require.Equal(t, created.Id, added.ChannelId)
	require.Equal(t, th.BasicUser2.Id, added.UserId)

	// DeleteChannelMember resolves the space backing channel and removes the member.
	appErr = api.DeleteChannelMember(created.Id, th.BasicUser2.Id)
	require.Nil(t, appErr)

	_, appErr = api.GetChannelMember(created.Id, th.BasicUser2.Id)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusNotFound, appErr.StatusCode)
}

func TestPluginAPIChannelMemberNotificationsRejectSpace(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	space := &model.Channel{
		TeamId:      th.BasicTeam.Id,
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeSpace,
	}
	space, nErr := th.App.Srv().Store().Channel().Save(th.Context, space, -1)
	require.NoError(t, nErr)
	_, nErr = th.App.Srv().Store().Channel().SaveMember(th.Context, &model.ChannelMember{
		ChannelId:   space.Id,
		UserId:      th.BasicUser.Id,
		NotifyProps: model.GetDefaultChannelNotifyProps(),
		SchemeUser:  true,
	})
	require.NoError(t, nErr)

	notifications := map[string]string{model.MarkUnreadNotifyProp: model.ChannelMarkUnreadMention}

	// Notify-prop mutations carry chat semantics (a channel_member_updated event) that do not
	// belong on an internal space backing channel, so the plugin API rejects them like /channels.
	_, appErr := api.UpdateChannelMemberNotifications(space.Id, th.BasicUser.Id, notifications)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

	appErr = api.PatchChannelMembersNotifications(
		[]*model.ChannelMemberIdentifier{{ChannelId: space.Id, UserId: th.BasicUser.Id}},
		notifications,
	)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

	// A regular channel is unaffected.
	_, appErr = api.UpdateChannelMemberNotifications(th.BasicChannel.Id, th.BasicUser.Id, notifications)
	require.Nil(t, appErr)
}

func TestPluginAPIUpdateSpaceBackingChannel(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	t.Cleanup(func() {
		th.ConfigStore.SetReadOnlyFF(true)
	})
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = true })
	defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = false })

	api := th.SetupPluginAPI()

	space := &model.Channel{
		TeamId:      th.BasicTeam.Id,
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeSpace,
		CreatorId:   th.BasicUser.Id,
	}
	created, appErr := api.CreateChannel(space)
	require.Nil(t, appErr)

	// Reproduces the docs plugin's rename/metadata sync: fetch the backing channel, edit its
	// user-visible fields, and Update it. UpdateChannel must resolve the space through the
	// dedicated path instead of 404ing on the space-excluding generic Get.
	created.DisplayName = "Renamed Space"
	created.Header = "New header"
	updated, appErr := api.UpdateChannel(created)
	require.Nil(t, appErr)
	require.Equal(t, "Renamed Space", updated.DisplayName)
	require.Equal(t, "New header", updated.Header)

	got, appErr := api.GetChannelOfType(created.Id, model.ChannelTypeSpace)
	require.Nil(t, appErr)
	require.Equal(t, "Renamed Space", got.DisplayName)
	require.Equal(t, "New header", got.Header)
}

func TestPluginAPISpaceLifecycleSkipsChatSideEffects(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	t.Cleanup(func() {
		th.ConfigStore.SetReadOnlyFF(true)
	})
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = true })
	defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableDocs = false })

	api := th.SetupPluginAPI()

	space := &model.Channel{
		TeamId:      th.BasicTeam.Id,
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeSpace,
		CreatorId:   th.BasicUser.Id,
	}
	created, appErr := api.CreateChannel(space)
	require.Nil(t, appErr)

	_, appErr = api.AddChannelMember(created.Id, th.BasicUser.Id)
	require.Nil(t, appErr)

	appErr = api.DeleteChannel(created.Id)
	require.Nil(t, appErr)

	appErr = api.RestoreChannel(created.Id)
	require.Nil(t, appErr)

	// Internal backing channels get none of the chat-UI side effects: no join system post on
	// member add, no archive post on delete, no unarchive post on restore.
	posts, appErr := th.App.GetPosts(th.Context, created.Id, 0, 60)
	require.Nil(t, appErr)
	assert.Empty(t, posts.Order, "space backing channel should carry no join/archive/restore system posts")
}

func TestPluginAPIDeleteAndRestoreChannelAllowSpace(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	space := &model.Channel{
		TeamId:      th.BasicTeam.Id,
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeSpace,
	}
	space, nErr := th.App.Srv().Store().Channel().Save(th.Context, space, -1)
	require.NoError(t, nErr)

	// The docs plugin manages the space backing channel lifecycle through these plugin APIs,
	// so archive and restore must succeed on a space channel.
	appErr := api.DeleteChannel(space.Id)
	require.Nil(t, appErr)

	appErr = api.RestoreChannel(space.Id)
	require.Nil(t, appErr)
}

func TestPluginAPIGetChannelOfType(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	space := &model.Channel{
		TeamId:      th.BasicTeam.Id,
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeSpace,
	}
	space, nErr := th.App.Srv().Store().Channel().Save(th.Context, space, -1)
	require.NoError(t, nErr)

	// Resolves an opaque backing channel type (space) that generic GetChannel excludes.
	got, appErr := api.GetChannelOfType(space.Id, model.ChannelTypeSpace)
	require.Nil(t, appErr)
	require.Equal(t, space.Id, got.Id)
	require.Equal(t, model.ChannelTypeSpace, got.Type)

	// Also resolves a non-opaque type by ID + type.
	got, appErr = api.GetChannelOfType(th.BasicChannel.Id, model.ChannelTypeOpen)
	require.Nil(t, appErr)
	require.Equal(t, th.BasicChannel.Id, got.Id)

	// A type mismatch (space ID asked for as an open channel) returns not-found.
	_, appErr = api.GetChannelOfType(space.Id, model.ChannelTypeOpen)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusNotFound, appErr.StatusCode)

	// A regular channel ID is not a space, so this returns not-found.
	_, appErr = api.GetChannelOfType(th.BasicChannel.Id, model.ChannelTypeSpace)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusNotFound, appErr.StatusCode)
}

func TestPluginAPIGetPublicChannelsByIdsForTeamForUser(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	otherTeam := th.CreateTeam(t)
	otherTeamChannel := th.CreateChannel(t, otherTeam)
	privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
	archivedChannel := th.CreateChannel(t, th.BasicTeam)
	require.Nil(t, th.App.DeleteChannel(th.Context, archivedChannel, th.BasicUser.Id))
	secondChannel := th.CreateChannel(t, th.BasicTeam)

	ids := func(channels []*model.Channel) []string {
		result := make([]string, 0, len(channels))
		for _, channel := range channels {
			result = append(result, channel.Id)
		}
		return result
	}

	t.Run("returns the team's active public channels", func(t *testing.T) {
		channels, appErr := api.GetPublicChannelsByIdsForTeamForUser(th.BasicTeam.Id, th.BasicUser.Id, []string{th.BasicChannel.Id, secondChannel.Id})
		require.Nil(t, appErr)
		require.ElementsMatch(t, []string{th.BasicChannel.Id, secondChannel.Id}, ids(channels))
	})

	t.Run("does not require the user to be a team or channel member", func(t *testing.T) {
		outsider := th.CreateUser(t)

		channels, appErr := api.GetPublicChannelsByIdsForTeamForUser(th.BasicTeam.Id, outsider.Id, []string{th.BasicChannel.Id})
		require.Nil(t, appErr)
		require.Equal(t, []string{th.BasicChannel.Id}, ids(channels))
	})

	t.Run("excludes private, archived and other team channels", func(t *testing.T) {
		channels, appErr := api.GetPublicChannelsByIdsForTeamForUser(th.BasicTeam.Id, th.BasicUser.Id, []string{
			th.BasicChannel.Id, privateChannel.Id, archivedChannel.Id, otherTeamChannel.Id,
		})
		require.Nil(t, appErr)
		require.Equal(t, []string{th.BasicChannel.Id}, ids(channels))
	})

	t.Run("returns an empty list when nothing matches", func(t *testing.T) {
		for name, channelIDs := range map[string][]string{
			"nil":             nil,
			"empty":           {},
			"unknown":         {model.NewId()},
			"private":         {privateChannel.Id},
			"archived":        {archivedChannel.Id},
			"other team only": {otherTeamChannel.Id},
		} {
			t.Run(name, func(t *testing.T) {
				channels, appErr := api.GetPublicChannelsByIdsForTeamForUser(th.BasicTeam.Id, th.BasicUser.Id, channelIDs)
				require.Nil(t, appErr)
				require.NotNil(t, channels)
				require.Empty(t, channels)
			})
		}
	})

	t.Run("rejects invalid ids", func(t *testing.T) {
		for name, args := range map[string]struct {
			teamID, userID string
			channelIDs     []string
			param          string
		}{
			"team":              {"junk", th.BasicUser.Id, []string{th.BasicChannel.Id}, "team_id"},
			"empty team":        {"", th.BasicUser.Id, []string{th.BasicChannel.Id}, "team_id"},
			"user":              {th.BasicTeam.Id, "junk", []string{th.BasicChannel.Id}, "user_id"},
			"empty user":        {th.BasicTeam.Id, "", []string{th.BasicChannel.Id}, "user_id"},
			"channel":           {th.BasicTeam.Id, th.BasicUser.Id, []string{th.BasicChannel.Id, "junk"}, "channel_id"},
			"empty channel":     {th.BasicTeam.Id, th.BasicUser.Id, []string{""}, "channel_id"},
			"invalid with none": {"junk", th.BasicUser.Id, nil, "team_id"},
		} {
			t.Run(name, func(t *testing.T) {
				channels, appErr := api.GetPublicChannelsByIdsForTeamForUser(args.teamID, args.userID, args.channelIDs)
				require.NotNil(t, appErr)
				require.Nil(t, channels)
				require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
				require.Equal(t, "api.context.invalid_param.app_error", appErr.Id)
				require.Equal(t, args.param, appErr.SystemMessage(func(_ string, params ...any) string {
					return params[0].(map[string]any)["Name"].(string)
				}))
			})
		}
	})
}

func TestPluginAPIGetPublicChannelsByIdsForTeamForUserReadAccess(t *testing.T) {
	h := setupChannelReadAccessTest(t)
	mockACS := h.mockACS(t)
	governed(mockACS)
	mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Subject.ID == h.th.BasicUser.Id
	})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

	api := h.th.SetupPluginAPI()
	ids := []string{h.th.BasicChannel.Id}

	channels, appErr := api.GetPublicChannelsByIdsForTeamForUser(h.th.BasicTeam.Id, h.th.BasicUser.Id, ids)
	require.Nil(t, appErr)
	require.Len(t, channels, 1)
	require.Equal(t, h.th.BasicChannel.Id, channels[0].Id)

	channels, appErr = api.GetPublicChannelsByIdsForTeamForUser(h.th.BasicTeam.Id, h.th.BasicUser2.Id, ids)
	require.Nil(t, appErr)
	require.NotNil(t, channels)
	require.Empty(t, channels, "channels the user cannot read under access control are dropped, not reported as an error")
}

func TestPluginAPIResolveSpaceChannelNotFound(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	nonExistentID := model.NewId()

	// A genuinely non-existent ID (neither regular channel nor space) should return a not-found error.
	appErr := api.DeleteChannel(nonExistentID)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusNotFound, appErr.StatusCode)

	appErr = api.RestoreChannel(nonExistentID)
	require.NotNil(t, appErr)
	require.Equal(t, http.StatusNotFound, appErr.StatusCode)
}

func TestResolveChannelByID(t *testing.T) {
	// resolveChannelByID has three branches that must be covered:
	//  1. GetChannel succeeds → return that channel (no space lookup).
	//  2. GetChannel returns 404 AND GetChannelOfType succeeds → return the space.
	//  3. GetChannel returns a non-404 error → return that error immediately, skip the space lookup.
	// Branches 1 and 2 are exercised by the integration tests above.
	// Branch 3 cannot be triggered through a live DB (a SELECT by ID either finds the row or
	// returns ErrNotFound), so it is covered here by calling the extracted function directly
	// with controlled stubs.

	th := Setup(t)
	ctx := th.Context

	t.Run("non-404 from GetChannel is propagated without attempting space lookup", func(t *testing.T) {
		dbErr := model.NewAppError("store.Get", "store.sql_channel.get.app_error", nil, "", http.StatusInternalServerError)

		spaceWasCalled := false
		getChannel := func(_ request.CTX, _ string) (*model.Channel, *model.AppError) {
			return nil, dbErr
		}
		getChannelOfType := func(_ request.CTX, _ string, _ model.ChannelType) (*model.Channel, *model.AppError) {
			spaceWasCalled = true
			return nil, model.NewAppError("store.GetChannelOfType", "not_found", nil, "", http.StatusNotFound)
		}

		got, appErr := resolveChannelByID(ctx, model.NewId(), getChannel, getChannelOfType)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		require.Nil(t, got)
		require.False(t, spaceWasCalled, "space lookup must not be attempted when GetChannel returns a non-404 error")
	})

	t.Run("non-404 from GetChannelOfType is propagated", func(t *testing.T) {
		notFoundErr := model.NewAppError("store.Get", "not_found", nil, "", http.StatusNotFound)
		spaceErr := model.NewAppError("store.GetChannelOfType", "store.sql_channel.get.app_error", nil, "", http.StatusInternalServerError)

		getChannel := func(_ request.CTX, _ string) (*model.Channel, *model.AppError) {
			return nil, notFoundErr
		}
		getChannelOfType := func(_ request.CTX, _ string, _ model.ChannelType) (*model.Channel, *model.AppError) {
			return nil, spaceErr
		}

		got, appErr := resolveChannelByID(ctx, model.NewId(), getChannel, getChannelOfType)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		require.Nil(t, got)
	})

	t.Run("404 from both returns the original GetChannel 404", func(t *testing.T) {
		notFoundErr := model.NewAppError("store.Get", "not_found", nil, "", http.StatusNotFound)
		spaceNotFoundErr := model.NewAppError("store.GetChannelOfType", "not_found", nil, "", http.StatusNotFound)

		getChannel := func(_ request.CTX, _ string) (*model.Channel, *model.AppError) {
			return nil, notFoundErr
		}
		getChannelOfType := func(_ request.CTX, _ string, _ model.ChannelType) (*model.Channel, *model.AppError) {
			return nil, spaceNotFoundErr
		}

		got, appErr := resolveChannelByID(ctx, model.NewId(), getChannel, getChannelOfType)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusNotFound, appErr.StatusCode)
		require.Equal(t, notFoundErr, appErr, "should return the original GetChannel error, not the space error")
		require.Nil(t, got)
	})
}

func TestPluginAPICreateChannelAnonymousURLs(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	t.Run("should override open channel name when UseAnonymousURLs is enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "original-channel-name"
		channel := &model.Channel{
			DisplayName: "Anonymous URL Channel",
			Name:        originalName,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}

		createdChannel, appErr := api.CreateChannel(channel)
		require.Nil(t, appErr)
		require.NotNil(t, createdChannel)

		assert.NotEqual(t, originalName, createdChannel.Name, "open channel name should be overridden")
		assert.True(t, model.IsValidId(createdChannel.Name), "channel name should be a valid server-generated ID")
		assert.Equal(t, "Anonymous URL Channel", createdChannel.DisplayName, "display name should remain unchanged")
	})

	t.Run("should override private channel name when UseAnonymousURLs is enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "private-channel-name"
		channel := &model.Channel{
			DisplayName: "Anonymous Private Channel",
			Name:        originalName,
			Type:        model.ChannelTypePrivate,
			TeamId:      th.BasicTeam.Id,
		}

		createdChannel, appErr := api.CreateChannel(channel)
		require.Nil(t, appErr)
		require.NotNil(t, createdChannel)

		assert.NotEqual(t, originalName, createdChannel.Name, "private channel name should be overridden")
		assert.True(t, model.IsValidId(createdChannel.Name), "channel name should be a valid server-generated ID")
	})

	t.Run("should preserve space backing channel name when UseAnonymousURLs is enabled", func(t *testing.T) {
		th.ConfigStore.SetReadOnlyFF(false)
		defer th.ConfigStore.SetReadOnlyFF(true)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PrivacySettings.UseAnonymousURLs = true
			cfg.FeatureFlags.EnableDocs = true
		})
		defer th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PrivacySettings.UseAnonymousURLs = false
			cfg.FeatureFlags.EnableDocs = false
		})

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "space-" + model.NewId()
		channel := &model.Channel{
			DisplayName: "Space",
			Name:        originalName,
			Type:        model.ChannelTypeSpace,
			TeamId:      th.BasicTeam.Id,
		}

		createdChannel, appErr := api.CreateChannel(channel)
		require.Nil(t, appErr)
		require.NotNil(t, createdChannel)

		assert.Equal(t, originalName, createdChannel.Name, "space backing channel name should not be rewritten")
	})

	t.Run("should preserve channel name when UseAnonymousURLs is disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "preserved-channel"
		channel := &model.Channel{
			DisplayName: "Normal Channel",
			Name:        originalName,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}

		createdChannel, appErr := api.CreateChannel(channel)
		require.Nil(t, appErr)
		require.NotNil(t, createdChannel)

		assert.Equal(t, originalName, createdChannel.Name, "channel name should not be overridden")
	})

	t.Run("should not override channel name without Enterprise Advanced license", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.UseAnonymousURLs = false })

		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		originalName := "original-channel-name"
		channel := &model.Channel{
			DisplayName: "Normal Channel",
			Name:        originalName,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}

		createdChannel, appErr := api.CreateChannel(channel)
		require.Nil(t, appErr)
		require.NotNil(t, createdChannel)

		assert.Equal(t, originalName, createdChannel.Name, "channel name should not be overridden")
	})
}

func TestPluginAPIPropertyGroupDeprecatedName(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("RegisterPropertyGroup rejects deprecated name", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		// Register using the deprecated name must fail
		_, err := api.RegisterPropertyGroup(model.DeprecatedCPAPropertyGroupName)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deprecated")

		// Register using the canonical name should still work
		group, err := api.RegisterPropertyGroup(model.AccessControlPropertyGroupName)
		require.NoError(t, err)
		require.NotNil(t, group)
		assert.Equal(t, model.AccessControlPropertyGroupName, group.Name)
	})

	t.Run("GetPropertyGroup rejects deprecated name", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		// Looking up by the deprecated name must fail with an actionable error
		_, err := api.GetPropertyGroup(model.DeprecatedCPAPropertyGroupName)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deprecated")

		// Looking up by the canonical name should still work
		canonical, err := api.GetPropertyGroup(model.AccessControlPropertyGroupName)
		require.NoError(t, err)
		require.NotNil(t, canonical)
		assert.Equal(t, model.AccessControlPropertyGroupName, canonical.Name)
	})

	t.Run("other group names are not affected by the mapping", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		// Register a different group — no mapping should occur
		group, err := api.RegisterPropertyGroup("my_plugin_group")
		require.NoError(t, err)
		require.NotNil(t, group)
		assert.Equal(t, "my_plugin_group", group.Name)

		// Look it up
		fetched, err := api.GetPropertyGroup("my_plugin_group")
		require.NoError(t, err)
		assert.Equal(t, group.ID, fetched.ID)
	})

	t.Run("GetPropertyGroup with nonexistent name returns error", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		api := th.SetupPluginAPI()

		_, err := api.GetPropertyGroup("no_such_group")
		require.Error(t, err)
	})
}

// clusterWithNodes is a fake cluster that reports a node ID and node list, and
// whether this node has joined.
type clusterWithNodes struct {
	testlib.FakeClusterInterface
	id     string
	nodes  []*model.ClusterInfo
	joined atomic.Bool
}

func (c *clusterWithNodes) GetClusterId() string { return c.id }

func (c *clusterWithNodes) GetMyClusterInfo() *model.ClusterInfo {
	if !c.joined.Load() {
		return nil
	}
	return &model.ClusterInfo{Id: c.id}
}

func (c *clusterWithNodes) GetClusterInfos() ([]*model.ClusterInfo, error) { return c.nodes, nil }

func TestPluginAPICluster(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("no cluster implementation", func(t *testing.T) {
		th := Setup(t)
		api := th.SetupPluginAPI()

		assert.Empty(t, api.GetClusterNodeID())
		nodes, err := api.GetClusterNodes()
		require.NoError(t, err)
		assert.Empty(t, nodes)
	})

	cluster := &clusterWithNodes{
		id: "node1",
		nodes: []*model.ClusterInfo{
			{Id: "node1", Hostname: "10.0.0.1", IPAddress: "10.0.0.1:8074"},
			{Id: "node2", Hostname: "10.0.0.2", IPAddress: "10.0.0.2:8074"},
			{Id: "registration", Hostname: "10.0.0.3"}, // registered, not connected
		},
	}
	th := SetupWithClusterMock(t, cluster)
	api := th.SetupPluginAPI()

	// Enterprise builds always register a cluster implementation, even when
	// clustering is disabled or hasn't started.
	t.Run("not joined", func(t *testing.T) {
		assert.Empty(t, api.GetClusterNodeID())
		nodes, err := api.GetClusterNodes()
		require.NoError(t, err)
		assert.Empty(t, nodes)
	})

	t.Run("joined", func(t *testing.T) {
		cluster.joined.Store(true)
		defer cluster.joined.Store(false)

		assert.Equal(t, "node1", api.GetClusterNodeID())
		nodes, err := api.GetClusterNodes()
		require.NoError(t, err)
		assert.Equal(t, cluster.nodes[:2], nodes, "only connected nodes")
	})

	t.Run("published events carry the source node", func(t *testing.T) {
		cluster.ClearMessages()
		err := api.PublishPluginClusterEvent(
			model.PluginClusterEvent{Id: "event", Data: []byte("data")},
			model.PluginClusterEventSendOptions{SendType: model.PluginClusterEventSendTypeReliable, TargetId: "node2"},
		)
		require.NoError(t, err)

		msgs := cluster.SelectMessages(func(msg *model.ClusterMessage) bool {
			return msg.Event == model.ClusterEventPluginEvent
		})
		require.Len(t, msgs, 1)
		assert.Equal(t, "pluginid", msgs[0].Props["PluginID"])
		assert.Equal(t, "event", msgs[0].Props["EventID"])
		assert.Equal(t, "node1", msgs[0].Props["SourceID"])
	})
}

func TestPluginThreadFollowing(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPI()

	root, appErr := api.CreatePost(&model.Post{
		Message:   "a root post",
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
	})
	require.Nil(t, appErr)

	t.Run("a new thread has no followers", func(t *testing.T) {
		followers, appErr := api.GetThreadFollowers(root.Id)
		require.Nil(t, appErr)
		assert.Empty(t, followers)
	})

	t.Run("following and unfollowing a root post", func(t *testing.T) {
		require.Nil(t, api.SetThreadFollowing(th.BasicUser2.Id, root.Id, true))
		followers, appErr := api.GetThreadFollowers(root.Id)
		require.Nil(t, appErr)
		assert.Equal(t, []string{th.BasicUser2.Id}, followers)

		require.Nil(t, api.SetThreadFollowing(th.BasicUser2.Id, root.Id, false))
		followers, appErr = api.GetThreadFollowers(root.Id)
		require.Nil(t, appErr)
		assert.Empty(t, followers)
	})

	t.Run("rejects a reply", func(t *testing.T) {
		reply, appErr := api.CreatePost(&model.Post{
			Message:   "a reply",
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			RootId:    root.Id,
		})
		require.Nil(t, appErr)

		appErr = api.SetThreadFollowing(th.BasicUser2.Id, reply.Id, true)
		require.NotNil(t, appErr)
		assert.Equal(t, "plugin.api.thread.not_root_post.app_error", appErr.Id)
	})

	t.Run("rejects invalid ids", func(t *testing.T) {
		appErr := api.SetThreadFollowing("not-an-id", root.Id, true)
		require.NotNil(t, appErr)
		assert.Equal(t, "plugin.api.thread.invalid_user_id.app_error", appErr.Id)

		appErr = api.SetThreadFollowing(th.BasicUser2.Id, "not-an-id", true)
		require.NotNil(t, appErr)
		assert.Equal(t, "plugin.api.thread.invalid_thread_id.app_error", appErr.Id)

		_, appErr = api.GetThreadFollowers("not-an-id")
		require.NotNil(t, appErr)
		assert.Equal(t, "plugin.api.thread.invalid_thread_id.app_error", appErr.Id)
	})

	t.Run("rejects a user that does not exist", func(t *testing.T) {
		unknownID := model.NewId()
		appErr := api.SetThreadFollowing(unknownID, root.Id, true)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)

		followers, appErr := api.GetThreadFollowers(root.Id)
		require.Nil(t, appErr)
		assert.NotContains(t, followers, unknownID)
	})

	t.Run("leaves out a deactivated follower", func(t *testing.T) {
		user := th.CreateUser(t)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		require.Nil(t, api.SetThreadFollowing(user.Id, root.Id, true))
		require.Nil(t, api.SetThreadFollowing(th.BasicUser2.Id, root.Id, true))

		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)

		followers, appErr := api.GetThreadFollowers(root.Id)
		require.Nil(t, appErr)
		assert.Contains(t, followers, th.BasicUser2.Id)
		assert.NotContains(t, followers, user.Id)
	})
}

func TestPluginAPICreatePostWithPropertyValues(t *testing.T) {
	mainHelper.Parallel(t)

	const pluginID = "com.example.p"

	setup := func(t *testing.T, flagEnabled bool) (*propertyValuesTestHelper, *PluginAPI) {
		t.Helper()
		th := setupPropertyValuesCreateTest(t, flagEnabled)
		// The property hook treats the caller as a plugin only when the plugin is installed.
		registerTestPlugin(t, th.TestHelper, pluginID)
		return th, NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})
	}

	// grantedField creates a system post field whose only way to a value write is a plugin
	// grant naming grantee: no human tier allows one.
	grantedField := func(t *testing.T, th *propertyValuesTestHelper, grantee string) *model.PropertyField {
		t.Helper()
		field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    th.groupID,
			Name:       "f_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypePost,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Value: model.ReadWrite{Write: model.PermissionLevelNone},
				},
				Grants: []model.Grant{
					{
						Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: grantee},
						Allow:    []string{model.PropertyActionValueWrite},
					},
				},
			},
		}, false, "")
		require.Nil(t, appErr)
		return field
	}

	postWithValue := func(th *propertyValuesTestHelper, field *model.PropertyField) *model.Post {
		return &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "from a plugin " + model.NewId(),
			Metadata: &model.PostMetadata{
				PropertyValues: []*model.PropertyValue{{FieldID: field.ID, Value: json.RawMessage(`"set by plugin"`)}},
			},
		}
	}

	storedValues := func(t *testing.T, th *propertyValuesTestHelper, postID string) []*model.PropertyValue {
		t.Helper()
		values, appErr := th.App.SearchPropertyValues(th.Context, th.groupID, model.PropertyValueSearchOpts{
			TargetType: model.PropertyValueTargetTypePost,
			TargetIDs:  []string{postID},
			PerPage:    model.PostAttributesMaxFields + 1,
		})
		require.Nil(t, appErr)
		return values
	}

	t.Run("flag on", func(t *testing.T) {
		th, api := setup(t, true)

		t.Run("a field granting the plugin a value write takes the value", func(t *testing.T) {
			field := grantedField(t, th, pluginID)
			posts := th.watchPostStore(t, nil)

			created, appErr := api.CreatePost(postWithValue(th, field))
			require.Nil(t, appErr)
			require.NotNil(t, created)

			stored := storedValues(t, th, created.Id)
			require.Len(t, stored, 1)
			assert.Equal(t, field.ID, stored[0].FieldID)
			assert.JSONEq(t, `"set by plugin"`, string(stored[0].Value))
			// The plugin acts, but the value is the post author's.
			assert.Equal(t, th.BasicUser.Id, stored[0].CreatedBy)
			assert.Equal(t, th.BasicUser.Id, stored[0].UpdatedBy)

			// CreatePost ran with the plugin's caller tag, which is what the hook judged.
			assert.Equal(t, []string{pluginID}, posts.saveCallerIDs)
			assert.Empty(t, posts.deletedIDs)
		})

		t.Run("a field granting another plugin refuses the value and the post is removed", func(t *testing.T) {
			field := grantedField(t, th, "com.example.other")
			posts := th.watchPostStore(t, nil)

			created, appErr := api.CreatePost(postWithValue(th, field))
			require.NotNil(t, appErr)
			assert.Equal(t, "app.property.access_denied.app_error", appErr.Id)
			assert.Nil(t, created)

			// Validation passed, so the post was saved, and the hook's denial removed it again.
			require.Len(t, posts.savedIDs, 1)
			assert.Equal(t, posts.savedIDs, posts.deletedIDs)
			_, getErr := th.App.GetSinglePost(th.Context, posts.savedIDs[0], true)
			require.NotNil(t, getErr)
			assert.Equal(t, http.StatusNotFound, getErr.StatusCode)
			assert.Empty(t, storedValues(t, th, posts.savedIDs[0]))
		})

		t.Run("a field from another group is refused before the post is saved", func(t *testing.T) {
			field := th.createOtherGroupField(t)
			posts := th.watchPostStore(t, nil)

			created, appErr := api.CreatePost(postWithValue(th, field))
			require.NotNil(t, appErr)
			assert.Equal(t, "api.post.create_post.invalid_attribute.app_error", appErr.Id)
			assert.Nil(t, created)
			assert.Empty(t, posts.savedIDs)
		})

		t.Run("a post without values runs with the plugin API's own context", func(t *testing.T) {
			grantedField(t, th, pluginID)
			posts := th.watchPostStore(t, nil)

			created, appErr := api.CreatePost(&model.Post{
				ChannelId: th.BasicChannel.Id,
				UserId:    th.BasicUser.Id,
				Message:   "no values " + model.NewId(),
			})
			require.Nil(t, appErr)
			require.NotNil(t, created)
			assert.Empty(t, storedValues(t, th, created.Id))

			// th.Context, which the API was built with, already carries a caller ID of its own.
			// The save seeing exactly that one, and not the plugin's, shows CreatePost ran with
			// the API's context untouched.
			apiCallerID, _ := CallerIDFromRequestContext(th.Context)
			require.Len(t, posts.saveCallerIDs, 1)
			assert.Equal(t, apiCallerID, posts.saveCallerIDs[0])
			assert.NotEqual(t, pluginID, posts.saveCallerIDs[0])
		})
	})

	t.Run("flag off refuses values before the post is saved", func(t *testing.T) {
		th, api := setup(t, false)
		field := grantedField(t, th, pluginID)
		posts := th.watchPostStore(t, nil)

		created, appErr := api.CreatePost(postWithValue(th, field))
		require.NotNil(t, appErr)
		assert.Equal(t, "api.post.create_post.attributes_feature_disabled.app_error", appErr.Id)
		assert.Nil(t, created)
		assert.Empty(t, posts.savedIDs)
	})
}
