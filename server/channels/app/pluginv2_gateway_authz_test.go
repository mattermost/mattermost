// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

const authzPluginID = "com.example.authz"

func ownedBot(t *testing.T, th *TestHelper, ownerID string) *model.Bot {
	t.Helper()
	bot, appErr := th.App.CreateBot(th.Context, &model.Bot{Username: "bot" + model.NewId(), OwnerId: ownerID})
	require.Nil(t, appErr)
	return bot
}

func TestPluginV2ActsOnlyAsItsBotOrItsActor(t *testing.T) {
	th := Setup(t).InitBasic(t)
	b := NewPluginV2GatewayBackend(th.App, nil, nil, nil)
	ownBot, otherBot := ownedBot(t, th, authzPluginID), ownedBot(t, th, "com.example.other")
	user, victim := th.BasicUser, th.BasicUser2

	noToken := t.Context()
	userToken := gateway.ContextWithActorClaims(noToken, &contract.ActorClaims{PluginID: authzPluginID, ActingUserID: user.Id})
	foreignToken := gateway.ContextWithActorClaims(noToken, &contract.ActorClaims{PluginID: "com.example.other", ActingUserID: user.Id})

	img := &bytes.Buffer{}
	require.NoError(t, png.Encode(img, image.NewRGBA(image.Rect(0, 0, 8, 8))))

	for _, tc := range []struct {
		name    string
		token   bool
		foreign bool
		userID  string
		want    error
	}{
		{name: "own bot without a token", userID: ownBot.UserId},
		{name: "own bot with the token of a user", token: true, userID: ownBot.UserId},
		{name: "user of the token", token: true, userID: user.Id},
		{name: "user without a token", userID: victim.Id, want: contract.ErrActorTokenRequired},
		{name: "bot of another plugin", userID: otherBot.UserId, want: contract.ErrActorTokenRequired},
		{name: "other user than in the token", token: true, userID: victim.Id, want: contract.ErrScopeDenied},
		{name: "token of another plugin", foreign: true, userID: user.Id, want: contract.ErrActorTokenPluginMatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := noToken
			if tc.token {
				ctx = userToken
			} else if tc.foreign {
				ctx = foreignToken
			}
			check := func(err error) {
				t.Helper()
				if tc.want == nil {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, tc.want)
				}
			}

			created, err := b.CreatePost(ctx, authzPluginID, &gateway.V2CreatePostRequest{ChannelID: th.BasicChannel.Id, UserID: tc.userID, Message: "hi"})
			check(err)
			if tc.want == nil {
				require.Equal(t, tc.userID, created.UserID)
			}

			post, _, appErr := th.App.CreatePost(th.Context, &model.Post{ChannelId: th.BasicChannel.Id, UserId: tc.userID, Message: "before"}, th.BasicChannel, model.CreatePostFlags{})
			require.Nil(t, appErr)
			// Claiming to be the plugin's bot does not help.
			for _, claimed := range []string{tc.userID, ownBot.UserId} {
				_, err = b.UpdatePost(ctx, authzPluginID, &gateway.V2UpdatePostRequest{ID: post.Id, ChannelID: post.ChannelId, UserID: claimed, Message: "after"})
				check(err)
			}
			stored, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
			require.Nil(t, appErr)
			require.Equal(t, tc.userID, stored.UserId)
			require.Equal(t, tc.want == nil, stored.Message == "after")

			check(b.SetProfileImage(ctx, authzPluginID, &gateway.V2SetProfileImageRequest{UserID: tc.userID, ImageData: img.Bytes()}))

			_, err = b.UpdateUser(ctx, authzPluginID, &gateway.V2UpdateUserRequest{User: &gateway.V2User{ID: tc.userID, Email: model.NewId() + "@example.com"}})
			check(err)
			_, err = b.UpdateUser(ctx, authzPluginID, &gateway.V2UpdateUserRequest{User: &gateway.V2User{ID: tc.userID, Username: "u" + model.NewId()}})
			check(err)
		})
	}

	t.Run("an empty user means the user of the token", func(t *testing.T) {
		created, err := b.CreatePost(userToken, authzPluginID, &gateway.V2CreatePostRequest{ChannelID: th.BasicChannel.Id, Message: "hi"})
		require.NoError(t, err)
		require.Equal(t, user.Id, created.UserID)

		_, err = b.CreatePost(noToken, authzPluginID, &gateway.V2CreatePostRequest{ChannelID: th.BasicChannel.Id, Message: "hi"})
		require.ErrorIs(t, err, contract.ErrActorTokenRequired)
	})

	t.Run("a disabled bot is not usable", func(t *testing.T) {
		bot := ownedBot(t, th, authzPluginID)
		_, appErr := th.App.UpdateBotActive(th.Context, bot.UserId, false)
		require.Nil(t, appErr)
		_, err := b.CreatePost(noToken, authzPluginID, &gateway.V2CreatePostRequest{ChannelID: th.BasicChannel.Id, UserID: bot.UserId, Message: "hi"})
		require.ErrorIs(t, err, contract.ErrActorTokenRequired)
	})
}

func TestPluginV2UpdateUserKeepsEmptyFields(t *testing.T) {
	th := Setup(t).InitBasic(t)
	b := NewPluginV2GatewayBackend(th.App, nil, nil, nil)
	before := th.BasicUser2.DeepCopy()
	before.FirstName, before.LastName, before.Nickname = "First", "Last", "Nick"
	before, appErr := th.App.UpdateUser(th.Context, before, false)
	require.Nil(t, appErr)

	_, err := b.UpdateUser(t.Context(), authzPluginID, &gateway.V2UpdateUserRequest{User: &gateway.V2User{
		ID: before.Id, Username: before.Username, Email: before.Email, Nickname: "New",
	}})
	require.NoError(t, err)

	after, appErr := th.App.GetUser(th.Context, before.Id)
	require.Nil(t, appErr)
	require.Equal(t, []string{before.Username, before.Email, "First", "Last", "New"},
		[]string{after.Username, after.Email, after.FirstName, after.LastName, after.Nickname})
}

func TestGetOwnPluginConfigReturnsDeclaredSecrets(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[authzPluginID] = map[string]any{"apitoken": "real-value", "othersecret": "x", "color": "red"}
	})
	b := NewPluginV2GatewayBackend(th.App, nil, nil, nil)
	b.SetManifest(&model.Manifest{Id: authzPluginID, SettingsSchema: &model.PluginSettingsSchema{
		Settings: []*model.PluginSetting{{Key: "ApiToken", Type: "text", Secret: true}, {Key: "Color", Type: "text"}},
	}})

	resp, err := b.GetOwnPluginConfig(t.Context(), authzPluginID, nil)
	require.NoError(t, err)
	require.Equal(t, map[string]any{"apitoken": "real-value", "color": "red"}, resp.Config)

	_, err = b.GetOwnPluginConfig(t.Context(), "com.example.other", &gateway.V2GetOwnPluginConfigRequest{PluginID: authzPluginID})
	require.ErrorIs(t, err, contract.ErrCrossPluginDeny)
}

func TestGetOwnPluginConfigReturnsDefaults(t *testing.T) {
	th := Setup(t)
	manifest := &model.Manifest{Id: authzPluginID, SettingsSchema: &model.PluginSettingsSchema{
		Settings: []*model.PluginSetting{
			{Key: "EnableAutocomplete", Type: "bool", Default: true},
			{Key: "Color", Type: "text", Default: "blue"},
			{Key: "Empty", Type: "text", Default: "not empty"},
			{Key: "Off", Type: "bool", Default: true},
			{Key: "WebhookSecret", Type: "text", Default: "from the manifest"},
			{Key: "NoDefault", Type: "text"},
		},
		Sections: []*model.PluginSettingsSection{{Key: "more", Settings: []*model.PluginSetting{{Key: "Limit", Type: "number", Default: 5}}}},
	}}
	b := NewPluginV2GatewayBackend(th.App, nil, nil, nil)
	b.SetManifest(manifest)
	config := func() map[string]any {
		t.Helper()
		resp, err := b.GetOwnPluginConfig(t.Context(), authzPluginID, nil)
		require.NoError(t, err)
		return resp.Config
	}
	require.Equal(t, map[string]any{
		"enableautocomplete": true, "color": "blue", "empty": "not empty", "off": true, "webhooksecret": "from the manifest", "limit": 5,
	}, config(), "nothing is stored")

	// A stored value wins, also with other upper and lower case letters. An undeclared secret stays
	// left out: its default would look like the stored value.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[authzPluginID] = map[string]any{"Color": "red", "empty": "", "off": false, "webhooksecret": "x"}
	})
	require.Equal(t, map[string]any{"enableautocomplete": true, "Color": "red", "empty": "", "off": false, "limit": 5}, config())
	require.Equal(t, "blue", manifest.SettingsSchema.Settings[1].Default)
}

func TestPluginV2CannotUseAccessControlProperties(t *testing.T) {
	th := Setup(t).InitBasic(t)
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	b := NewPluginV2GatewayBackend(th.App, nil, nil, nil)
	ctx := t.Context()

	v1 := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: authzPluginID})
	protected, err := v1.GetPropertyGroup(model.AccessControlPropertyGroupName)
	require.NoError(t, err)
	own, err := v1.RegisterPropertyGroup("authz_" + model.NewId())
	require.NoError(t, err)

	newField := func(groupID, objectType string) *model.PropertyField {
		return &model.PropertyField{
			GroupID: groupID, Name: "f" + model.NewId(), Type: model.PropertyFieldTypeText,
			ObjectType: objectType, TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
	}
	secret, err := v1.CreatePropertyField(newField(protected.ID, model.PropertyFieldObjectTypeUser)) // v1 plugins keep this access
	require.NoError(t, err)
	field, err := v1.CreatePropertyField(newField(own.ID, ""))
	require.NoError(t, err)

	value := func(groupID, fieldID string) *gateway.V2PropertyValue {
		return &gateway.V2PropertyValue{GroupID: groupID, FieldID: fieldID, TargetID: th.BasicUser.Id, TargetType: "user", ValueJSON: json.RawMessage(`"x"`)}
	}
	secretV2, fieldV2 := modelPropertyFieldToV2(secret), modelPropertyFieldToV2(field)
	disguised := modelPropertyFieldToV2(secret)
	disguised.GroupID = own.ID

	for name, call := range map[string]func() error{
		"GetPropertyGroup": func() error {
			_, err := b.GetPropertyGroup(ctx, authzPluginID, &gateway.V2GetPropertyGroupRequest{Name: model.AccessControlPropertyGroupName})
			return err
		},
		"GetPropertyField": func() error {
			_, err := b.GetPropertyField(ctx, authzPluginID, &gateway.V2GetPropertyFieldRequest{GroupID: protected.ID, FieldID: secret.ID})
			return err
		},
		"GetPropertyField without a group": func() error {
			_, err := b.GetPropertyField(ctx, authzPluginID, &gateway.V2GetPropertyFieldRequest{FieldID: secret.ID})
			return err
		},
		"CreatePropertyField": func() error {
			_, err := b.CreatePropertyField(ctx, authzPluginID, modelPropertyFieldToV2(newField(protected.ID, model.PropertyFieldObjectTypeUser)))
			return err
		},
		"UpdatePropertyField": func() error { _, err := b.UpdatePropertyField(ctx, authzPluginID, secretV2); return err },
		"UpdatePropertyField with another group": func() error {
			_, err := b.UpdatePropertyField(ctx, authzPluginID, disguised)
			return err
		},
		"DeletePropertyField": func() error {
			return b.DeletePropertyField(ctx, authzPluginID, &gateway.V2DeletePropertyFieldRequest{GroupID: protected.ID, FieldID: secret.ID})
		},
		"DeletePropertyField without a group": func() error {
			return b.DeletePropertyField(ctx, authzPluginID, &gateway.V2DeletePropertyFieldRequest{FieldID: secret.ID})
		},
		"SearchPropertyFields": func() error {
			_, err := b.SearchPropertyFields(ctx, authzPluginID, &gateway.V2SearchPropertyFieldsRequest{GroupID: protected.ID, PerPage: 10})
			return err
		},
		"GetPropertyFieldOptions": func() error {
			_, err := b.GetPropertyFieldOptions(ctx, authzPluginID, &gateway.V2GetPropertyFieldOptionsRequest{FieldID: secret.ID})
			return err
		},
		"SearchPropertyValues": func() error {
			_, err := b.SearchPropertyValues(ctx, authzPluginID, &gateway.V2SearchPropertyValuesRequest{GroupID: protected.ID, PerPage: 10})
			return err
		},
		"SearchPropertyValues of a field": func() error {
			_, err := b.SearchPropertyValues(ctx, authzPluginID, &gateway.V2SearchPropertyValuesRequest{FieldID: secret.ID, PerPage: 10})
			return err
		},
		"UpsertPropertyValue": func() error {
			_, err := b.UpsertPropertyValue(ctx, authzPluginID, value(protected.ID, secret.ID))
			return err
		},
		"UpsertPropertyValue with another group": func() error {
			_, err := b.UpsertPropertyValue(ctx, authzPluginID, value(own.ID, secret.ID))
			return err
		},
		"UpsertPropertyValues": func() error {
			_, err := b.UpsertPropertyValues(ctx, authzPluginID, &gateway.V2UpsertPropertyValuesRequest{Values: []*gateway.V2PropertyValue{value(own.ID, field.ID), value(own.ID, secret.ID)}})
			return err
		},
		"DeletePropertyValue": func() error {
			return b.DeletePropertyValue(ctx, authzPluginID, &gateway.V2DeletePropertyValueRequest{GroupID: protected.ID, ValueID: model.NewId()})
		},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, call(), contract.ErrScopeDenied)
		})
	}

	t.Run("a group is required where no field names one", func(t *testing.T) {
		_, err := b.SearchPropertyFields(ctx, authzPluginID, &gateway.V2SearchPropertyFieldsRequest{PerPage: 10})
		require.ErrorContains(t, err, "group_id is required")
		_, err = b.SearchPropertyValues(ctx, authzPluginID, &gateway.V2SearchPropertyValuesRequest{PerPage: 10})
		require.ErrorContains(t, err, "group_id is required")
		require.ErrorContains(t, b.DeletePropertyValue(ctx, authzPluginID, &gateway.V2DeletePropertyValueRequest{ValueID: model.NewId()}), "group_id is required")
	})

	t.Run("other groups still work", func(t *testing.T) {
		got, err := b.GetPropertyField(ctx, authzPluginID, &gateway.V2GetPropertyFieldRequest{GroupID: own.ID, FieldID: field.ID})
		require.NoError(t, err)
		require.Equal(t, fieldV2.Name, got.Name)
		saved, err := b.UpsertPropertyValue(ctx, authzPluginID, value(own.ID, field.ID))
		require.NoError(t, err)
		require.NoError(t, b.DeletePropertyValue(ctx, authzPluginID, &gateway.V2DeletePropertyValueRequest{GroupID: own.ID, ValueID: saved.ID}))
	})
}
