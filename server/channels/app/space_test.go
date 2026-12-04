// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func setSpacesFlag(th *TestHelper, enabled bool) {
	th.ConfigStore.SetReadOnlyFF(false)
	defer th.ConfigStore.SetReadOnlyFF(true)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.Spaces = enabled
	})
}

func enableSpaces(th *TestHelper) {
	setSpacesFlag(th, true)
}

// forgetChannelTypeField makes the server behave as if it had just started: it no longer knows the
// channel type attribute and its set of space channels is not cached.
func forgetChannelTypeField(th *TestHelper) {
	th.Server.Channels().channelTypeField.Store(nil)
	th.Server.invalidateLocalSpaceChannelIDs()
}

func isSpaceChannel(t *testing.T, th *TestHelper, channelID string) bool {
	t.Helper()
	isSpace, err := th.App.IsSpaceChannel(th.Context, channelID)
	require.NoError(t, err)
	return isSpace
}

func accessControlGroupID(t *testing.T, th *TestHelper) string {
	t.Helper()
	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	return group.ID
}

func findChannelTypeFieldRow(t *testing.T, th *TestHelper) *model.PropertyField {
	t.Helper()
	fields, err := th.Store.PropertyField().SearchPropertyFields(th.Context, model.PropertyFieldSearchOpts{
		GroupID:    accessControlGroupID(t, th),
		ObjectType: model.PropertyFieldObjectTypeChannel,
		PerPage:    100,
	})
	require.NoError(t, err)
	for _, field := range fields {
		if field.Name == model.ChannelTypeFieldName {
			return field
		}
	}
	return nil
}

func channelTypeOptions(t *testing.T, field *model.PropertyField) map[string]string {
	t.Helper()
	raw, ok := field.Attrs[model.PropertyFieldAttributeOptions]
	require.True(t, ok, "the field should carry its options")

	encoded, err := json.Marshal(raw)
	require.NoError(t, err)
	var options []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(encoded, &options))

	byName := make(map[string]string, len(options))
	for _, option := range options {
		byName[option.Name] = option.ID
	}
	return byName
}

// newBoardsChannelTypeField builds the field the way the Boards plugin creates it before Spaces
// exist: only the board option, locked, with Boards' grants.
func newBoardsChannelTypeField(groupID string) *model.PropertyField {
	return &model.PropertyField{
		GroupID:    groupID,
		Name:       "type",
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttrDisplayName: "Type",
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": model.NewId(), "name": "board", "color": "default"},
			},
			model.PropertyAttrsProtected: true,
		},
		Permissions: &model.Permissions{
			Restrictions: &model.Restrictions{
				Field:  model.WriteOnly{Write: model.PermissionLevelNone},
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
			},
			Grants: []model.Grant{
				{
					Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "com.mattermost.boardsv2"},
					Allow: []string{
						model.PropertyActionFieldWrite,
						model.PropertyActionOptionRead,
						model.PropertyActionOptionWrite,
						model.PropertyActionValueWrite,
					},
				},
				{
					Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "*"},
					Allow:    []string{model.PropertyActionOptionRead, model.PropertyActionOptionWrite},
				},
			},
		},
	}
}

// boardsHasChannelTypeGrants and boardsIsChannelTypeFieldLocked restate the checks the Boards plugin
// runs on the field it finds, so that a change here that Boards would try to undo is caught.
func boardsHasChannelTypeGrants(field *model.PropertyField) bool {
	if field.Permissions == nil {
		return false
	}
	hasGrant := func(id string, actions ...string) bool {
		for _, grant := range field.Permissions.Grants {
			if grant.Identity.Type != model.PropertyOwnerTypePlugin || grant.Identity.ID != id {
				continue
			}
			if len(actions) == 0 {
				return true
			}
			covered := true
			for _, action := range actions {
				if !slices.Contains(grant.Allow, action) {
					covered = false
				}
			}
			if covered {
				return true
			}
		}
		return false
	}
	return hasGrant("com.mattermost.boardsv2",
		model.PropertyActionFieldWrite, model.PropertyActionOptionRead, model.PropertyActionOptionWrite, model.PropertyActionValueWrite) &&
		hasGrant("*", model.PropertyActionOptionRead, model.PropertyActionOptionWrite)
}

func boardsIsChannelTypeFieldLocked(field *model.PropertyField) bool {
	if field.Permissions == nil || field.Permissions.Restrictions == nil {
		return false
	}
	r := field.Permissions.Restrictions
	return r.Field.Write == model.PermissionLevelNone &&
		r.Value.Write == model.PermissionLevelNone &&
		r.Value.Read == model.PermissionLevelEveryone &&
		r.Option.Write == model.PermissionLevelNone &&
		r.Option.Read == model.PermissionLevelEveryone
}

func boardsWouldRepair(field *model.PropertyField, options map[string]string) bool {
	_, hasBoard := options["board"]
	displayName, _ := field.Attrs[model.PropertyFieldAttrDisplayName].(string)
	return !hasBoard || displayName != "Type" || !boardsHasChannelTypeGrants(field) || !boardsIsChannelTypeFieldLocked(field)
}

func TestDoSetupChannelTypeField(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("a fresh install gets the field in the shape Boards expects", func(t *testing.T) {
		th := Setup(t)
		enableSpaces(th)
		forgetChannelTypeField(th)

		require.NoError(t, th.Server.doSetupChannelTypeField())

		field := findChannelTypeFieldRow(t, th)
		require.NotNil(t, field)
		assert.Equal(t, model.PropertyFieldTypeSelect, field.Type)
		assert.Equal(t, string(model.PropertyFieldTargetLevelSystem), field.TargetType)
		assert.Equal(t, true, field.Attrs[model.PropertyAttrsProtected])

		options := channelTypeOptions(t, field)
		require.Contains(t, options, "board")
		require.Contains(t, options, "space")

		assert.False(t, boardsWouldRepair(field, options), "Boards must find nothing to repair on a field that core created")

		cached := th.App.Channels().channelTypeField.Load()
		require.NotNil(t, cached)
		assert.Equal(t, field.ID, cached.FieldID)
		assert.Equal(t, accessControlGroupID(t, th), cached.GroupID)
		assert.Equal(t, options["space"], cached.SpaceOptionID)
	})

	t.Run("an existing field made by Boards keeps everything and gains the space option", func(t *testing.T) {
		th := Setup(t)
		enableSpaces(th)
		forgetChannelTypeField(th)

		boardsField, err := th.Store.PropertyField().Create(newBoardsChannelTypeField(accessControlGroupID(t, th)))
		require.NoError(t, err)
		boardOptionID := channelTypeOptions(t, boardsField)["board"]
		require.NotEmpty(t, boardOptionID)
		grantsBefore := boardsField.Permissions.Grants
		restrictionsBefore := boardsField.Permissions.Restrictions

		require.NoError(t, th.Server.doSetupChannelTypeField())

		field := findChannelTypeFieldRow(t, th)
		require.NotNil(t, field)
		assert.Equal(t, boardsField.ID, field.ID, "the field must not be recreated")

		options := channelTypeOptions(t, field)
		assert.Equal(t, boardOptionID, options["board"], "the board option keeps its ID")
		assert.Contains(t, options, "space")

		assert.Equal(t, grantsBefore, field.Permissions.Grants)
		assert.Equal(t, restrictionsBefore, field.Permissions.Restrictions)
		assert.Equal(t, true, field.Attrs[model.PropertyAttrsProtected])
		assert.False(t, boardsWouldRepair(field, options), "Boards must find nothing to repair after core added its option")

		cached := th.App.Channels().channelTypeField.Load()
		require.NotNil(t, cached)
		assert.Equal(t, boardsField.ID, cached.FieldID)
		assert.Equal(t, options["space"], cached.SpaceOptionID)
	})

	t.Run("running the setup again changes nothing", func(t *testing.T) {
		th := Setup(t)
		enableSpaces(th)
		forgetChannelTypeField(th)

		require.NoError(t, th.Server.doSetupChannelTypeField())
		first := findChannelTypeFieldRow(t, th)
		require.NotNil(t, first)
		firstCached := *th.App.Channels().channelTypeField.Load()

		forgetChannelTypeField(th)
		require.NoError(t, th.Server.doSetupChannelTypeField())
		second := findChannelTypeFieldRow(t, th)
		require.NotNil(t, second)

		assert.Equal(t, first.ID, second.ID)
		assert.Equal(t, first.UpdateAt, second.UpdateAt, "an idempotent run does not write the field")
		assert.Equal(t, channelTypeOptions(t, first), channelTypeOptions(t, second))
		assert.Equal(t, firstCached, *th.App.Channels().channelTypeField.Load())
	})

	t.Run("with Spaces off the field is neither created nor changed", func(t *testing.T) {
		th := Setup(t)
		forgetChannelTypeField(th)

		require.NoError(t, th.Server.doSetupChannelTypeField())
		assert.Nil(t, findChannelTypeFieldRow(t, th))
		assert.Nil(t, th.App.Channels().channelTypeField.Load())

		boardsField, err := th.Store.PropertyField().Create(newBoardsChannelTypeField(accessControlGroupID(t, th)))
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupChannelTypeField())
		unchanged := findChannelTypeFieldRow(t, th)
		require.NotNil(t, unchanged)
		assert.Equal(t, boardsField.UpdateAt, unchanged.UpdateAt)
		assert.NotContains(t, channelTypeOptions(t, unchanged), "space")
		assert.Nil(t, th.App.Channels().channelTypeField.Load())
	})

	t.Run("a field that is not a select field is left alone", func(t *testing.T) {
		th := Setup(t)
		enableSpaces(th)
		forgetChannelTypeField(th)

		textField, err := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:    accessControlGroupID(t, th),
			Name:       "type",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)

		require.NoError(t, th.Server.doSetupChannelTypeField(), "an unusable field must not stop the server")

		after := findChannelTypeFieldRow(t, th)
		require.NotNil(t, after)
		assert.Equal(t, model.PropertyFieldTypeText, after.Type)
		assert.Equal(t, textField.UpdateAt, after.UpdateAt)
		assert.Nil(t, th.App.Channels().channelTypeField.Load())

		_, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space",
			Name:        "space-" + model.NewId(),
			Type:        model.ChannelTypeOpen,
			TeamId:      th.CreateTeam(t).Id,
		}, th.CreateUser(t).Id)
		require.Error(t, appErr)
		assert.Equal(t, "app.space.field_unavailable.app_error", model.AsAppError(appErr).Id)
	})
}

func TestChannelTypeFieldModelMatchesBoardsExpectations(t *testing.T) {
	field := model.NewChannelTypeField(model.NewId())
	options := map[string]string{}
	for _, option := range field.Attrs[model.PropertyFieldAttributeOptions].([]any) {
		entry := option.(map[string]any)
		options[entry["name"].(string)] = entry["id"].(string)
	}
	assert.Contains(t, options, "board")
	assert.Contains(t, options, "space")
	assert.False(t, boardsWouldRepair(field, options))
	field.PreSave()
	assert.NoError(t, field.IsValid())
}

func TestCreateSpace(t *testing.T) {
	mainHelper.Parallel(t)

	newChannel := func(th *TestHelper, channelType model.ChannelType) *model.Channel {
		id := model.NewId()
		return &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        channelType,
			TeamId:      th.BasicTeam.Id,
		}
	}

	t.Run("refused when Spaces is off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, appErr := th.App.CreateSpace(th.Context, newChannel(th, model.ChannelTypeOpen), th.BasicUser.Id)
		require.Error(t, appErr)
		assert.Equal(t, "app.space.not_enabled.app_error", model.AsAppError(appErr).Id)
	})

	t.Run("refused for channels that cannot be spaces", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		tests := []struct {
			name      string
			channel   func() *model.Channel
			errorID   string
			errStatus int
		}{
			{
				name:      "direct channel",
				channel:   func() *model.Channel { return newChannel(th, model.ChannelTypeDirect) },
				errorID:   "app.space.create.invalid_type.app_error",
				errStatus: 400,
			},
			{
				name: "channel that already has a space",
				channel: func() *model.Channel {
					c := newChannel(th, model.ChannelTypeOpen)
					c.SpaceId = model.NewId()
					return c
				},
				errorID:   "app.space.nested.app_error",
				errStatus: 400,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				_, appErr := th.App.CreateSpace(th.Context, tc.channel(), th.BasicUser.Id)
				require.Error(t, appErr)
				assert.Equal(t, tc.errorID, model.AsAppError(appErr).Id)
				assert.Equal(t, tc.errStatus, model.AsAppError(appErr).StatusCode)
			})
		}
	})

	t.Run("creates and marks an open or a private space", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		for _, channelType := range []model.ChannelType{model.ChannelTypeOpen, model.ChannelTypePrivate} {
			t.Run(string(channelType), func(t *testing.T) {
				space, appErr := th.App.CreateSpace(th.Context, newChannel(th, channelType), th.BasicUser.Id)
				require.NoError(t, appErr)
				require.NotNil(t, space)
				assert.Equal(t, channelType, space.Type)
				assert.Empty(t, space.SpaceId)

				isSpace := isSpaceChannel(t, th, space.Id)
				assert.True(t, isSpace)

				member, err := th.Store.Channel().GetMember(th.Context, space.Id, th.BasicUser.Id)
				require.NoError(t, err)
				assert.NotNil(t, member, "the creator is a member of the space")

				field := th.App.Channels().channelTypeField.Load()
				require.NotNil(t, field)
				values, err := th.Store.PropertyValue().SearchPropertyValues(th.Context, model.PropertyValueSearchOpts{
					GroupID:   field.GroupID,
					FieldID:   field.FieldID,
					TargetIDs: []string{space.Id},
					PerPage:   10,
				})
				require.NoError(t, err)
				require.Len(t, values, 1)
				assert.JSONEq(t, `"`+field.SpaceOptionID+`"`, string(values[0].Value))

				ordinary := th.CreateChannel(t, th.BasicTeam)
				ids, appErr := th.App.GetSpaceIDs(th.Context, []string{space.Id, ordinary.Id})
				require.NoError(t, appErr)
				assert.Equal(t, map[string]bool{space.Id: true}, ids)
			})
		}
	})

	t.Run("a channel that cannot be marked is deleted again", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		field, appErr := th.App.spaceChannelTypeField(th.Context, true)
		require.NoError(t, appErr)
		broken := *field
		broken.FieldID = "not-a-field-id"
		th.App.Channels().channelTypeField.Store(&broken)

		channel := newChannel(th, model.ChannelTypeOpen)
		_, appErr = th.App.CreateSpace(th.Context, channel, th.BasicUser.Id)
		require.Error(t, appErr)
		assert.Equal(t, "app.space.create.mark.app_error", model.AsAppError(appErr).Id)

		_, err := th.Store.Channel().GetByName(th.BasicTeam.Id, channel.Name, true)
		var notFound *store.ErrNotFound
		require.ErrorAs(t, err, &notFound, "the channel must not be left behind")
	})
}

func TestValidateSpaceChild(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	createSpace := func() *model.Channel {
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}

	space := createSpace()
	otherSpace := createSpace()
	ordinary := th.CreateChannel(t, th.BasicTeam)
	private := th.CreatePrivateChannel(t, th.BasicTeam)

	archivedSpace := createSpace()
	require.Nil(t, th.App.DeleteChannel(th.Context, archivedSpace, th.BasicUser.Id))
	archivedSpace, err := th.Store.Channel().Get(archivedSpace.Id, false)
	require.NoError(t, err)

	archivedChild := th.CreateChannel(t, th.BasicTeam)
	require.Nil(t, th.App.DeleteChannel(th.Context, archivedChild, th.BasicUser.Id))
	archivedChild, err = th.Store.Channel().Get(archivedChild.Id, false)
	require.NoError(t, err)

	otherTeam := th.CreateTeam(t)
	otherTeamChannel := th.CreateChannel(t, otherTeam)

	direct := &model.Channel{Id: model.NewId(), Type: model.ChannelTypeDirect, TeamId: ""}

	tests := []struct {
		name    string
		space   *model.Channel
		child   *model.Channel
		errorID string
	}{
		{"open channel", space, ordinary, ""},
		{"private channel", space, private, ""},
		{"missing space", nil, ordinary, "app.space.validate_child.missing.app_error"},
		{"missing child", space, nil, "app.space.validate_child.missing.app_error"},
		{"space is not a space", ordinary, private, "app.space.validate_child.not_a_space.app_error"},
		{"space is archived", archivedSpace, ordinary, "app.space.validate_child.space_archived.app_error"},
		{"space as its own child", space, space, "app.space.validate_child.same_channel.app_error"},
		{"archived child", space, archivedChild, "app.space.validate_child.child_archived.app_error"},
		{"direct channel", space, direct, "app.space.validate_child.child_type.app_error"},
		{"channel of another team", space, otherTeamChannel, "app.space.validate_child.different_team.app_error"},
		{"another space", space, otherSpace, "app.space.validate_child.child_is_space.app_error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			appErr := th.App.ValidateSpaceChild(th.Context, tc.space, tc.child)
			if tc.errorID == "" {
				require.NoError(t, appErr)
				return
			}
			require.Error(t, appErr)
			assert.Equal(t, tc.errorID, model.AsAppError(appErr).Id)
			assert.Equal(t, 400, model.AsAppError(appErr).StatusCode)
		})
	}
}

func TestSetChannelsSpaceAndRemoveChannelFromSpace(t *testing.T) {
	mainHelper.Parallel(t)

	createSpace := func(th *TestHelper) *model.Channel {
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}

	t.Run("refused when Spaces is off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, appErr := th.App.SetChannelsSpace(th.Context, model.NewId(), []string{th.BasicChannel.Id})
		require.Error(t, appErr)
		assert.Equal(t, "app.space.not_enabled.app_error", model.AsAppError(appErr).Id)
	})

	t.Run("invalid space ID", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		_, appErr := th.App.SetChannelsSpace(th.Context, "nope", []string{th.BasicChannel.Id})
		require.Error(t, appErr)
		assert.Equal(t, "app.space.invalid_id.app_error", model.AsAppError(appErr).Id)
	})

	t.Run("adds and removes children, and tells clients", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		space := createSpace(th)
		first := th.CreateChannel(t, th.BasicTeam)
		second := th.CreatePrivateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, th.BasicUser2, first)

		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{
			model.WebsocketEventChannelUpdated,
			model.WebsocketEventSpaceUpdated,
		})
		defer closeWS()

		_, setErr := th.App.SetChannelsSpace(th.Context, space.Id, []string{first.Id, second.Id})
		require.NoError(t, setErr)

		children, err := th.Store.Channel().GetChildrenOfSpace(space.Id)
		require.NoError(t, err)
		childIDs := make([]string, 0, len(children))
		for _, child := range children {
			childIDs = append(childIDs, child.Id)
		}
		assert.ElementsMatch(t, []string{first.Id, second.Id}, childIDs)

		got, appErr := th.App.GetChannel(th.Context, first.Id)
		require.Nil(t, appErr)
		assert.Equal(t, space.Id, got.SpaceId, "channel caches must not serve the old space")

		var sawChannelUpdated, sawSpaceUpdated bool
		deadline := time.After(10 * time.Second)
		for !sawChannelUpdated || !sawSpaceUpdated {
			select {
			case msg := <-messages:
				switch msg.EventType() {
				case model.WebsocketEventChannelUpdated:
					sawChannelUpdated = true
				case model.WebsocketEventSpaceUpdated:
					assert.Equal(t, space.Id, msg.GetData()["space_id"])
					assert.Equal(t, th.BasicTeam.Id, msg.GetBroadcast().TeamId)
					sawSpaceUpdated = true
				}
			case <-deadline:
				require.FailNow(t, "timed out waiting for the channel_updated and space_updated events")
			}
		}

		removed, removeErr := th.App.RemoveChannelFromSpace(th.Context, first.Id, space.Id)
		require.NoError(t, removeErr)
		assert.True(t, removed)
		got, appErr = th.App.GetChannel(th.Context, first.Id)
		require.Nil(t, appErr)
		assert.Empty(t, got.SpaceId)

		children, err = th.Store.Channel().GetChildrenOfSpace(space.Id)
		require.NoError(t, err)
		require.Len(t, children, 1)
		assert.Equal(t, second.Id, children[0].Id)

		removed, removeErr = th.App.RemoveChannelFromSpace(th.Context, first.Id, space.Id)
		require.NoError(t, removeErr)
		assert.False(t, removed, "removing a channel that is no longer in the space changes nothing")
	})
}

func TestChangeChannelSpaceGuards(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	createSpace := func(team *model.Team) *model.Channel {
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      team.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}

	space := createSpace(th.BasicTeam)

	t.Run("a space cannot be put inside a space", func(t *testing.T) {
		other := createSpace(th.BasicTeam)
		err := th.App.ChangeChannelSpace(th.Context, other, space.Id)
		require.Error(t, err)
		assert.Equal(t, "app.space.validate_child.child_is_space.app_error", model.AsAppError(err).Id)
	})

	t.Run("a channel cannot join a space of another team", func(t *testing.T) {
		foreign := createSpace(th.CreateTeam(t))
		channel := th.CreateChannel(t, th.BasicTeam)
		err := th.App.ChangeChannelSpace(th.Context, channel, foreign.Id)
		require.Error(t, err)
		assert.Equal(t, "app.space.validate_child.different_team.app_error", model.AsAppError(err).Id)
	})

	t.Run("a channel cannot point at something that is not a space", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		err := th.App.ChangeChannelSpace(th.Context, channel, th.BasicChannel.Id)
		require.Error(t, err)
		assert.Equal(t, "app.space.validate_child.not_a_space.app_error", model.AsAppError(err).Id)
	})

	t.Run("a valid space is accepted and kept by later updates", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		require.NoError(t, th.App.ChangeChannelSpace(th.Context, channel, space.Id))

		updated, appErr := th.App.GetChannel(th.Context, channel.Id)
		require.Nil(t, appErr)
		assert.Equal(t, space.Id, updated.SpaceId)

		updated.Header = "new header"
		again, appErr := th.App.UpdateChannel(th.Context, updated)
		require.Nil(t, appErr)
		assert.Equal(t, space.Id, again.SpaceId)
	})

	t.Run("with Spaces off a channel cannot be given a space", func(t *testing.T) {
		setSpacesFlag(th, false)
		defer enableSpaces(th)

		channel := th.CreateChannel(t, th.BasicTeam)
		err := th.App.ChangeChannelSpace(th.Context, channel, space.Id)
		require.Error(t, err)
		assert.Equal(t, "app.space.not_enabled.app_error", model.AsAppError(err).Id)
	})

	t.Run("a change is refused with the archived error when the space was archived since it was checked", func(t *testing.T) {
		archived := createSpace(th.BasicTeam)
		channel := th.CreateChannel(t, th.BasicTeam)

		// The space is archived behind the app's back, as a request that raced the caller would do.
		require.NoError(t, th.Store.Channel().Delete(archived.Id, model.GetMillis()))

		changed, err := th.Store.Channel().SetSpaceIdIfCurrent([]string{channel.Id}, "", archived.Id)
		require.NoError(t, err)
		assert.Empty(t, changed)

		_, setErr := th.App.SetChannelsSpace(th.Context, archived.Id, []string{channel.Id})
		require.Error(t, setErr)
		assert.Equal(t, "app.space.validate_child.space_archived.app_error", model.AsAppError(setErr).Id)

		got, appErr := th.App.GetChannel(th.Context, channel.Id)
		require.Nil(t, appErr)
		assert.Empty(t, got.SpaceId)
	})
}

func TestUpdateChannelDoesNotChangeSpace(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	createSpace := func() *model.Channel {
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}
	space := createSpace()
	otherSpace := createSpace()

	t.Run("a copy read before the channel was put in a space does not take it out again", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		stale := channel.DeepCopy()
		require.NoError(t, th.App.ChangeChannelSpace(th.Context, channel, space.Id))

		stale.Header = "renamed"
		updated, appErr := th.App.UpdateChannel(th.Context, stale)
		require.Nil(t, appErr)
		assert.Equal(t, space.Id, updated.SpaceId)

		got, appErr := th.App.GetChannel(th.Context, channel.Id)
		require.Nil(t, appErr)
		assert.Equal(t, "renamed", got.Header)
		assert.Equal(t, space.Id, got.SpaceId)
	})

	t.Run("a space written into the channel is not stored", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		channel.SpaceId = otherSpace.Id
		_, appErr := th.App.UpdateChannel(th.Context, channel)
		require.Nil(t, appErr)

		got, appErr := th.App.GetChannel(th.Context, channel.Id)
		require.Nil(t, appErr)
		assert.Empty(t, got.SpaceId)
	})
}

func TestSpaceLifecycle(t *testing.T) {
	mainHelper.Parallel(t)

	createSpace := func(th *TestHelper, team *model.Team) *model.Channel {
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      team.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}

	t.Run("archiving keeps the children, permanent deletion releases them", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		space := createSpace(th, th.BasicTeam)
		child := th.CreateChannel(t, th.BasicTeam)
		_, setErr := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
		require.NoError(t, setErr)

		require.Nil(t, th.App.DeleteChannel(th.Context, space, th.BasicUser.Id))
		got, appErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)
		assert.Equal(t, space.Id, got.SpaceId, "archiving a space leaves its children alone")

		isSpace := isSpaceChannel(t, th, space.Id)
		assert.True(t, isSpace, "an archived space is still a space")

		archived, err := th.Store.Channel().Get(space.Id, false)
		require.NoError(t, err)
		require.Nil(t, th.App.PermanentDeleteChannel(th.Context, archived))

		got, appErr = th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)
		assert.Empty(t, got.SpaceId)

		isSpace = isSpaceChannel(t, th, space.Id)
		assert.False(t, isSpace)

		field := th.App.Channels().channelTypeField.Load()
		require.NotNil(t, field)
		ids, err := th.Server.propertyService.ChannelIDsWithChannelType(th.Context, field, field.SpaceOptionID)
		require.NoError(t, err)
		assert.NotContains(t, ids, space.Id)
	})

	t.Run("moving a channel to another team takes it out of its space", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		space := createSpace(th, th.BasicTeam)
		child := th.CreateChannel(t, th.BasicTeam)
		_, setErr := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
		require.NoError(t, setErr)

		target := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, target)
		require.Nil(t, th.App.MoveChannel(th.Context, target, child, th.BasicUser))

		got, appErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)
		assert.Equal(t, target.Id, got.TeamId)
		assert.Empty(t, got.SpaceId)
	})

	t.Run("moving a channel to another team tells the team of its former space", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{
			model.WebsocketEventSpaceUpdated,
		})
		defer closeWS()

		waitForFormerTeamEvent := func(spaceID, failMsg string) {
			deadline := time.After(10 * time.Second)
			for {
				select {
				case msg := <-messages:
					if msg.GetBroadcast().TeamId == th.BasicTeam.Id && msg.GetData()["space_id"] == spaceID {
						return
					}
				case <-deadline:
					require.FailNow(t, failMsg)
				}
			}
		}

		space := createSpace(th, th.BasicTeam)
		child := th.CreateChannel(t, th.BasicTeam)
		_, setErr := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
		require.NoError(t, setErr)

		// The hub delivers in order, so once the sentinel arrives no setup event is left to satisfy the
		// wait for the move's event.
		sentinel := model.NewId()
		th.App.publishSpaceUpdated(th.BasicTeam.Id, sentinel)
		waitForFormerTeamEvent(sentinel, "timed out waiting for the sentinel event")

		target := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, target)
		require.Nil(t, th.App.MoveChannel(th.Context, target, child, th.BasicUser))

		waitForFormerTeamEvent(space.Id, "timed out waiting for the space_updated event for the former space's team")
	})

	t.Run("a failed move of a channel keeps it in its space", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		space := createSpace(th, th.BasicTeam)
		child := th.CreateChannel(t, th.BasicTeam)
		_, setErr := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
		require.NoError(t, setErr)

		target := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, target)
		_, createErr := th.App.CreateChannel(th.Context, &model.Channel{
			TeamId:      target.Id,
			DisplayName: "Same name",
			Name:        child.Name,
			Type:        model.ChannelTypeOpen,
		}, false)
		require.Nil(t, createErr)

		appErr := th.App.MoveChannel(th.Context, target, child.DeepCopy(), th.BasicUser)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		got, getErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, getErr)
		assert.Equal(t, th.BasicTeam.Id, got.TeamId)
		assert.Equal(t, space.Id, got.SpaceId, "a failed move leaves the space as it was")
	})

	t.Run("moving a space to another team releases its children", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		space := createSpace(th, th.BasicTeam)
		child := th.CreateChannel(t, th.BasicTeam)
		_, setErr := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
		require.NoError(t, setErr)

		target := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, target)
		require.Nil(t, th.App.MoveChannel(th.Context, target, space, th.BasicUser))

		got, appErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)
		assert.Equal(t, th.BasicTeam.Id, got.TeamId)
		assert.Empty(t, got.SpaceId)

		movedSpace, appErr := th.App.GetChannel(th.Context, space.Id)
		require.Nil(t, appErr)
		assert.Empty(t, movedSpace.SpaceId)
		isSpace := isSpaceChannel(t, th, space.Id)
		assert.True(t, isSpace)
	})
}

func TestSpaceChannelIDsCache(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
		DisplayName: "Cached",
		Name:        "cached-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, th.BasicUser.Id)
	require.NoError(t, appErr)

	isSpace := isSpaceChannel(t, th, space.Id)
	require.True(t, isSpace)

	// Unmark the channel behind the app's back: the cached set still answers until it is invalidated.
	field := th.App.Channels().channelTypeField.Load()
	require.NotNil(t, field)
	require.NoError(t, th.Server.propertyService.ClearChannelTypeValue(th.Context, field, space.Id))

	isSpace = isSpaceChannel(t, th, space.Id)
	assert.True(t, isSpace, "the set of spaces is served from the cache")

	th.App.invalidateSpaceChannelIDs()

	isSpace = isSpaceChannel(t, th, space.Id)
	assert.False(t, isSpace, "an invalidation makes the next read go to the property store")
}

func TestGetSpaceSummariesForUser(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	createSpace := func(name string, channelType model.ChannelType, creator *model.User, team *model.Team) *model.Channel {
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: name,
			Name:        "space-" + model.NewId(),
			Type:        channelType,
			TeamId:      team.Id,
			Purpose:     name + " purpose",
		}, creator.Id)
		require.NoError(t, appErr)
		return space
	}

	member := th.BasicUser
	other := th.BasicUser2

	openSpace := createSpace("B open space", model.ChannelTypeOpen, other, th.BasicTeam)
	memberPrivate := createSpace("A member private space", model.ChannelTypePrivate, member, th.BasicTeam)
	referencedPrivate := createSpace("C referenced private space", model.ChannelTypePrivate, other, th.BasicTeam)
	unreferencedPrivate := createSpace("D unreferenced private space", model.ChannelTypePrivate, other, th.BasicTeam)
	archived := createSpace("E archived space", model.ChannelTypeOpen, other, th.BasicTeam)
	otherTeamSpace := createSpace("F other team space", model.ChannelTypeOpen, other, th.CreateTeam(t))

	child := th.CreateChannel(t, th.BasicTeam)
	th.AddUserToChannel(t, member, child)
	_, setErr := th.App.SetChannelsSpace(th.Context, referencedPrivate.Id, []string{child.Id})
	require.NoError(t, setErr)

	archivedChild := th.CreateChannel(t, th.BasicTeam)
	th.AddUserToChannel(t, member, archivedChild)
	_, setErr = th.App.SetChannelsSpace(th.Context, archived.Id, []string{archivedChild.Id})
	require.NoError(t, setErr)
	require.Nil(t, th.App.DeleteChannel(th.Context, archived, other.Id))

	summaries, appErr := th.App.GetSpaceSummariesForUser(th.Context, th.BasicTeam.Id, member.Id)
	require.NoError(t, appErr)

	byID := make(map[string]*model.SpaceSummary)
	for _, summary := range summaries {
		byID[summary.Id] = summary
	}

	require.Contains(t, byID, openSpace.Id)
	assert.False(t, byID[openSpace.Id].IsMember)
	assert.Equal(t, "B open space purpose", byID[openSpace.Id].Purpose)

	require.Contains(t, byID, memberPrivate.Id)
	assert.True(t, byID[memberPrivate.Id].IsMember)
	assert.Equal(t, "A member private space purpose", byID[memberPrivate.Id].Purpose)

	require.Contains(t, byID, referencedPrivate.Id, "a private space that one of the user's channels belongs to is returned")
	assert.False(t, byID[referencedPrivate.Id].IsMember)
	assert.Empty(t, byID[referencedPrivate.Id].Purpose, "a private space the user is not in does not leak its purpose")
	assert.Equal(t, th.BasicTeam.Id, byID[referencedPrivate.Id].TeamId)

	assert.NotContains(t, byID, unreferencedPrivate.Id, "a private space the user knows nothing about stays hidden")
	assert.NotContains(t, byID, archived.Id, "archived spaces are left out")
	assert.NotContains(t, byID, otherTeamSpace.Id, "spaces of other teams are left out")
	assert.Len(t, summaries, 3)

	names := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		names = append(names, summary.DisplayName)
	}
	assert.True(t, slices.IsSorted(names), "summaries are sorted by name: %v", names)

	t.Run("empty when Spaces is off", func(t *testing.T) {
		setSpacesFlag(th, false)
		defer enableSpaces(th)

		summaries, appErr := th.App.GetSpaceSummariesForUser(th.Context, th.BasicTeam.Id, member.Id)
		require.NoError(t, appErr)
		assert.NotNil(t, summaries)
		assert.Empty(t, summaries)
	})
}

func TestChannelTypeValueCannotBeWrittenByUsers(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)
	// With a license the property hooks run, so a refusal below is a permission decision and not a
	// missing license.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
		DisplayName: "Space",
		Name:        "space-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, th.BasicUser.Id)
	require.NoError(t, appErr)

	field := th.App.Channels().channelTypeField.Load()
	require.NotNil(t, field)

	callers := map[string]string{
		"regular user":     th.BasicUser.Id,
		"system admin":     th.SystemAdminUser.Id,
		"local mode admin": model.CallerIDLocalAdmin,
		"other member":     th.BasicUser2.Id,
	}

	for name, callerID := range callers {
		t.Run(name+" cannot mark a channel as a space", func(t *testing.T) {
			ordinary := th.CreateChannel(t, th.BasicTeam)
			rctx := RequestContextWithCallerID(th.Context, callerID)

			_, appErr := th.App.UpsertPropertyValues(rctx, []*model.PropertyValue{{
				GroupID:    field.GroupID,
				FieldID:    field.FieldID,
				TargetType: "channel",
				TargetID:   ordinary.Id,
				Value:      json.RawMessage(`"` + field.SpaceOptionID + `"`),
			}}, "channel", ordinary.Id, "")
			require.NotNil(t, appErr)
			assert.Equal(t, http.StatusForbidden, model.AsAppError(appErr).StatusCode, "expected a permission refusal, got %s", model.AsAppError(appErr).Id)

			isSpace := isSpaceChannel(t, th, ordinary.Id)
			assert.False(t, isSpace)
		})

		t.Run(name+" cannot unmark a space", func(t *testing.T) {
			rctx := RequestContextWithCallerID(th.Context, callerID)

			_, appErr := th.App.UpsertPropertyValues(rctx, []*model.PropertyValue{{
				GroupID:    field.GroupID,
				FieldID:    field.FieldID,
				TargetType: "channel",
				TargetID:   space.Id,
				Value:      json.RawMessage(`null`),
			}}, "channel", space.Id, "")
			require.NotNil(t, appErr)
			assert.Equal(t, http.StatusForbidden, model.AsAppError(appErr).StatusCode, "expected a permission refusal, got %s", model.AsAppError(appErr).Id)

			th.App.invalidateSpaceChannelIDs()
			isSpace := isSpaceChannel(t, th, space.Id)
			assert.True(t, isSpace)
		})
	}

	t.Run("a space can be created on a server without a license", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)
		th.App.Srv().SetLicense(nil)

		_, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Unlicensed",
			Name:        "unlicensed-" + model.NewId(),
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
	})
}
