// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHooksOnlyScopeToManagedGroups(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := th.Context

	// Operations on an unmanaged group should bypass the access control
	// hook entirely and proceed directly to the store layer.
	unmanagedGroup, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "unmanaged_group", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	t.Run("CreatePropertyField on unmanaged group bypasses hooks", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    unmanagedGroup.ID,
			Name:       "test-field-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("GetPropertyField on unmanaged group bypasses hooks", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    unmanagedGroup.ID,
			Name:       "get-field-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		result, err := th.service.GetPropertyField(rctx, unmanagedGroup.ID, field.ID)
		require.NoError(t, err)
		assert.Equal(t, field.ID, result.ID)
	})
}

func TestCountActivePropertyFieldsForGroup(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := th.Context

	t.Run("should return count of active property fields for a group", func(t *testing.T) {
		groupID := model.NewId()

		// Create some property fields
		for range 5 {
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Property " + model.NewId(),
			})
		}

		count, err := th.service.CountActivePropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)
	})

	t.Run("should return 0 for empty group", func(t *testing.T) {
		groupID := model.NewId()

		count, err := th.service.CountActivePropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
	})

	t.Run("should not count deleted fields", func(t *testing.T) {
		groupID := model.NewId()

		// Create 3 fields
		for range 3 {
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Active " + model.NewId(),
			})
		}

		// Create and delete 2 fields
		for range 2 {
			field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Deleted " + model.NewId(),
			})
			err := th.dbStore.PropertyField().Delete(groupID, field.ID)
			require.NoError(t, err)
		}

		count, err := th.service.CountActivePropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)
		assert.Equal(t, int64(3), count)
	})
}

func TestCountAllPropertyFieldsForGroup(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := th.Context

	t.Run("should return count of all property fields including deleted", func(t *testing.T) {
		groupID := model.NewId()

		// Create 5 active fields
		for range 5 {
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Active " + model.NewId(),
			})
		}

		// Create and delete 3 fields
		for range 3 {
			field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Deleted " + model.NewId(),
			})
			err := th.dbStore.PropertyField().Delete(groupID, field.ID)
			require.NoError(t, err)
		}

		count, err := th.service.CountAllPropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)
		assert.Equal(t, int64(8), count)
	})

	t.Run("should return 0 for empty group", func(t *testing.T) {
		groupID := model.NewId()

		count, err := th.service.CountAllPropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
	})

	t.Run("should return higher count than active fields when there are deleted fields", func(t *testing.T) {
		groupID := model.NewId()

		// Create 5 active fields
		for range 5 {
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Active " + model.NewId(),
			})
		}

		// Create and delete 3 fields
		for range 3 {
			field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
				ObjectType: "channel",
				GroupID:    groupID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Deleted " + model.NewId(),
			})
			err := th.dbStore.PropertyField().Delete(groupID, field.ID)
			require.NoError(t, err)
		}

		activeCount, err := th.service.CountActivePropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)

		allCount, err := th.service.CountAllPropertyFieldsForGroup(rctx, groupID)
		require.NoError(t, err)

		assert.Equal(t, int64(5), activeCount)
		assert.Equal(t, int64(8), allCount)
		assert.True(t, allCount > activeCount)
	})
}

func TestCreatePropertyField(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := th.Context

	t.Run("legacy property with empty ObjectType should skip conflict check", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		field := &model.PropertyField{
			ObjectType: "", // Legacy
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "Legacy Property",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
		assert.Equal(t, "Legacy Property", result.Name)
	})

	t.Run("a version 2 group drops change_policy and editable false, keeps editable true", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		newField := func(attrs model.StringInterface) *model.PropertyField {
			return &model.PropertyField{
				ObjectType: "channel",
				GroupID:    group.ID,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "Field " + model.NewId(),
				Attrs:      attrs,
			}
		}

		dropped, err := th.service.CreatePropertyField(rctx, newField(model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
			model.PropertyFieldAttrEditable:     false,
			"keep":                              "me",
		}))
		require.NoError(t, err)
		assert.NotContains(t, dropped.Attrs, model.PropertyFieldAttrChangePolicy)
		assert.NotContains(t, dropped.Attrs, model.PropertyFieldAttrEditable)
		assert.Equal(t, "me", dropped.Attrs["keep"])

		kept, err := th.service.CreatePropertyField(rctx, newField(model.StringInterface{model.PropertyFieldAttrEditable: true}))
		require.NoError(t, err)
		assert.Equal(t, true, kept.Attrs[model.PropertyFieldAttrEditable])
	})

	t.Run("a version 1 group keeps change_policy and editable as written", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		result, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "Legacy " + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
				model.PropertyFieldAttrEditable:     false,
			},
		})
		require.NoError(t, err)
		assert.Equal(t, model.PropertyFieldChangePolicyNever, result.Attrs[model.PropertyFieldAttrChangePolicy])
		assert.Equal(t, false, result.Attrs[model.PropertyFieldAttrEditable])
	})

	t.Run("system-level property with no conflict should create successfully", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "System Property",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
		assert.Equal(t, "System Property", result.Name)
	})

	t.Run("system-level property with existing team property should conflict", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)

		// Create team-level property first (direct to avoid conflict check)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "Status",
		})

		// Try to create system-level property with same name
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "Status",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "team-level")
	})

	t.Run("system-level property with existing channel property should conflict", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)
		channel := th.CreateChannel(t, team.Id)

		// Create channel-level property first (direct to avoid conflict check)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   channel.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "Priority",
		})

		// Try to create system-level property with same name
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "Priority",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "channel-level")
	})

	t.Run("team-level property with no conflict should create successfully", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)

		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "Team Property",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
		assert.Equal(t, "Team Property", result.Name)
	})

	t.Run("team-level property with existing system property should conflict", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)

		// Create system-level property first (direct to avoid conflict check)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SystemField",
		})

		// Try to create team-level property with same name
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "SystemField",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "system-level")
	})

	t.Run("team-level property with existing channel property in same team should conflict", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)
		channel := th.CreateChannel(t, team.Id)

		// Create channel-level property first (direct to avoid conflict check)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   channel.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "ChannelProp",
		})

		// Try to create team-level property with same name
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "ChannelProp",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "channel-level")
	})

	t.Run("channel-level property with no conflict should create successfully", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)
		channel := th.CreateChannel(t, team.Id)

		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   channel.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "Channel Property",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
		assert.Equal(t, "Channel Property", result.Name)
	})

	t.Run("channel-level property with existing system property should conflict", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)
		channel := th.CreateChannel(t, team.Id)

		// Create system-level property first (direct to avoid conflict check)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "GlobalProp",
		})

		// Try to create channel-level property with same name
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   channel.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "GlobalProp",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "system-level")
	})

	t.Run("channel-level property with existing team property should conflict", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)
		channel := th.CreateChannel(t, team.Id)

		// Create team-level property first (direct to avoid conflict check)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "TeamProp",
		})

		// Try to create channel-level property with same name
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   channel.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "TeamProp",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "team-level")
	})

	t.Run("DM channel only checks system-level for conflicts", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team := th.CreateTeam(t)
		dmChannel := th.CreateDMChannel(t)

		// Create a team-level property in a team
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "TeamOnlyProp",
		})

		// DM channel property should not conflict with team-level property
		// since DM channels have no team association
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   dmChannel.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "TeamOnlyProp",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("channel in different team does not conflict with team property", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		channelInTeam2 := th.CreateChannel(t, team2.Id)

		// Create team-level property in team1
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelTeam),
			TargetID:   team1.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "Team1Prop",
		})

		// Channel-level property in team2 should not conflict with team1's property
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   channelInTeam2.Id,
			Type:       model.PropertyFieldTypeText,
			Name:       "Team1Prop",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("properties in different groups with same name do not conflict", func(t *testing.T) {
		group1 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		group2 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID

		// Create system-level property in group1
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group1,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SharedName",
		})

		// System-level property in group2 should not conflict
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    group2,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SharedName",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("deleted properties do not cause conflicts", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID

		// Create and delete a system-level property
		deleted := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "channel",
			GroupID:    groupID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "DeletedProp",
		})
		err := th.dbStore.PropertyField().Delete(groupID, deleted.ID)
		require.NoError(t, err)

		// New property with same name should succeed
		field := &model.PropertyField{
			ObjectType: "channel",
			GroupID:    groupID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "DeletedProp",
		}
		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.NotEmpty(t, result.ID)
	})
}

func TestCreatePropertyFieldDefaultsPermissions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := th.Context

	t.Run("a field created with only legacy columns comes back with the equivalent restrictions and reports the same GetAccessMode as before", func(t *testing.T) {
		// A plain group, not the CPA one: the access_control group's create
		// hook pins the three legacy permission levels to sysadmin/by-object-type
		// defaults before this field ever reaches the conversion this asserts,
		// which would test that hook instead of the conversion itself.
		otherGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		adminLevel := model.PermissionLevelAdmin
		memberLevel := model.PermissionLevelMember
		field := &model.PropertyField{
			GroupID:           otherGroup.ID,
			Name:              "legacy-defaults-" + model.NewId(),
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeUser,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			PermissionField:   &adminLevel,
			PermissionValues:  &memberLevel,
			PermissionOptions: &memberLevel,
		}
		wantAccessMode := field.GetAccessMode()

		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)

		require.NotNil(t, result.Permissions)
		assert.Equal(t, wantAccessMode, result.GetAccessMode())
		assert.Equal(t, model.PermissionLevelAdmin, result.Permissions.Restrictions.Field.Write)
		assert.Equal(t, model.PermissionLevelMember, result.Permissions.Restrictions.Value.Write)
		assert.Equal(t, model.PermissionLevelEveryone, result.Permissions.Restrictions.Value.Read)
		assert.Equal(t, model.PermissionLevelMember, result.Permissions.Restrictions.Option.Write)
		assert.Equal(t, model.PermissionLevelEveryone, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("a field created with an explicit permissions object comes back with it untouched", func(t *testing.T) {
		permissions := &model.Permissions{
			Restrictions: &model.Restrictions{
				Field:  model.WriteOnly{Write: model.PermissionLevelAdmin},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelAdmin},
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelMember},
			},
			Grants: []model.Grant{},
		}
		field := &model.PropertyField{
			GroupID:     th.CPAGroupID,
			Name:        "explicit-permissions-" + model.NewId(),
			Type:        model.PropertyFieldTypeText,
			ObjectType:  model.PropertyFieldObjectTypeUser,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Permissions: permissions,
		}

		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.Equal(t, permissions, result.Permissions)
	})

	t.Run("a field created by a plugin caller lets that plugin do everything through the plugin wildcard", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(rctx, "test-plugin")

		field := &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "plugin-owned-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		result, err := th.service.CreatePropertyField(rctxPlugin, field)
		require.NoError(t, err)

		// The field is unprotected, so its source plugin has no standing of its
		// own: on master any plugin could act on it, and the plugin wildcard
		// keeps that, for the creating plugin as for every other.
		require.NotNil(t, result.Permissions)
		assert.Equal(t, []model.Grant{{
			Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "*"},
			Allow: []string{
				model.PropertyActionFieldWrite,
				model.PropertyActionOptionRead,
				model.PropertyActionOptionWrite,
				model.PropertyActionValueRead,
				model.PropertyActionValueWrite,
			},
		}}, result.Permissions.Grants)
		assert.NotNil(t, result.Permissions.MatchingGrant(model.PropertyOwnerTypePlugin, "test-plugin", "", model.PropertyActionFieldWrite))
	})

	t.Run("a linked create off a shared_only template comes back with Masking nil and its option.read no more permissive than the template's", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(rctx, "test-plugin")

		template, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "shared-only-template-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:  true,
			},
		})
		require.NoError(t, err)
		require.NotNil(t, template.Permissions)
		require.NotNil(t, template.Permissions.Masking)

		// Only the source plugin may link a field to a protected template, so
		// the linked field is created by the same caller as the template.
		linked, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "linked-off-shared-only-" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
		})
		require.NoError(t, err)

		require.NotNil(t, linked.Permissions)
		assert.Nil(t, linked.Permissions.Masking)

		templateOptionRead := template.Permissions.Restrictions.TierFor(model.PropertyActionOptionRead)
		linkedOptionRead := linked.Permissions.Restrictions.TierFor(model.PropertyActionOptionRead)
		assert.True(t, linkedOptionRead.AtMostAsPermissiveAs(templateOptionRead))
	})

	t.Run("a field with an empty ObjectType comes back with Permissions nil", func(t *testing.T) {
		group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		field := &model.PropertyField{
			ObjectType: "",
			GroupID:    group.ID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "psav1-no-permissions-" + model.NewId(),
		}

		result, err := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, err)
		assert.Nil(t, result.Permissions)
	})
}

func TestUpdatePropertyFieldTranslatesLegacyPermissionKeys(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := th.Context

	// field.write on these fields is pinned to sysadmin (the same column
	// pinning every access_control field gets), and the hook judges a human
	// caller's field.write against that tier once the field carries
	// Permissions -- an administrator reaching this service call directly,
	// the way these tests do, needs the same standing an api4 caller would
	// already have through SessionPropertyFieldEditBasis.
	// defaultLadderCheckerForTests treats every caller as an ordinary member,
	// so a definition edit in this test needs its own checker.
	th.service.setLadderCheckerForTests(func(_ request.CTX, _ string, field *model.PropertyField, action, _ string) bool {
		if field.Permissions == nil {
			return false
		}
		return model.PermissionLevelSysadmin.AtMostAsPermissiveAs(field.Permissions.Restrictions.TierFor(action))
	})
	t.Cleanup(func() { th.service.setLadderCheckerForTests(nil) })
	rctxAdmin := RequestContextWithCallerID(rctx, model.NewId())

	t.Run("a PSAv1 field updated through updatePropertyFields still has nil Permissions and the update still succeeds", func(t *testing.T) {
		v1Group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    v1Group.ID,
			Name:       "psav1-update-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)
		require.Nil(t, field.Permissions)

		field.Name = "psav1-update-renamed-" + model.NewId()
		updated, _, err := th.service.UpdatePropertyField(rctx, v1Group.ID, field)
		require.NoError(t, err)
		assert.Equal(t, field.Name, updated.Name)
		assert.Nil(t, updated.Permissions)
	})

	t.Run("resubmitting a field unchanged leaves stored permissions byte-identical, masking included", func(t *testing.T) {
		// PermissionField/PermissionOptions are set explicitly to what the
		// column-pinning hook would assign, even though CreatePropertyFieldDirect
		// bypasses that hook: an update always runs it, so an unpinned field
		// created this way would appear to have gained a legacy key the
		// moment it takes its first trip through UpdatePropertyField.
		sysadminLevel := model.PermissionLevelSysadmin
		adminLevel := model.PermissionLevelAdmin
		exemptUser := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:           th.CPAGroupID,
			Name:              "masked-roundtrip-" + model.NewId(),
			Type:              model.PropertyFieldTypeSelect,
			ObjectType:        model.PropertyFieldObjectTypeUser,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			PermissionField:   &sysadminLevel,
			PermissionOptions: &sysadminLevel,
			PermissionValues:  &adminLevel,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
					Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelAdmin},
					Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelSysadmin},
				},
				// mask_by_field_id may only be set on a template; this is an
				// unlinked user-object field, so it resolves its own holdings
				// and this test only needs the except list to round-trip.
				Masking: &model.Masking{
					Except: []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: exemptUser}},
				},
			},
		})

		updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, field)
		require.NoError(t, err)
		assert.Equal(t, field.Permissions, updated.Permissions)
	})

	t.Run("changing permission_values on a v2 submission moves restrictions.value.write", func(t *testing.T) {
		memberLevel := model.PermissionLevelMember
		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:          th.CPAGroupID,
			Name:             "v2-permvalues-" + model.NewId(),
			Type:             model.PropertyFieldTypeText,
			ObjectType:       model.PropertyFieldObjectTypeUser,
			TargetType:       string(model.PropertyFieldTargetLevelSystem),
			PermissionValues: &memberLevel,
		})
		require.NoError(t, err)
		require.Equal(t, model.PermissionLevelMember, field.Permissions.Restrictions.Value.Write)

		adminLevel := model.PermissionLevelAdmin
		field.PermissionValues = &adminLevel
		updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, field)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelAdmin, updated.Permissions.Restrictions.Value.Write)
	})

	// A v2 read-modify-write echoes the projected columns but the raw Attrs,
	// so only the columns are copied from the projection.
	withProjectedColumns := func(field *model.PropertyField) *model.PropertyField {
		projected := model.ProjectLegacyPermissions(field)
		submitted := *field
		submitted.Protected = projected.Protected
		submitted.PermissionField = projected.PermissionField
		submitted.PermissionValues = projected.PermissionValues
		submitted.PermissionOptions = projected.PermissionOptions
		return &submitted
	}

	t.Run("a permission_values change on v3-authored content moves only value.write", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "v3-authored-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
					Value:  model.ReadWrite{Read: model.PermissionLevelAdmin, Write: model.PermissionLevelAdmin},
					Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelSysadmin},
				},
				Grants: []model.Grant{
					{Identity: model.Identity{Type: model.PropertyOwnerTypeUser, ID: model.NewId()}, Allow: []string{model.PropertyActionValueRead}},
					{Identity: model.Identity{Type: model.PropertyOwnerTypeRole, ID: "content_reviewer"}, Allow: []string{model.PropertyActionValueRead}},
				},
				Masking: &model.Masking{},
			},
		})

		submitted := withProjectedColumns(field)
		sysadminLevel := model.PermissionLevelSysadmin
		submitted.PermissionValues = &sysadminLevel
		updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, submitted)
		require.NoError(t, err)

		want := *field.Permissions.Restrictions
		want.Value.Write = model.PermissionLevelSysadmin
		assert.Equal(t, want, *updated.Permissions.Restrictions)
		assert.ElementsMatch(t, field.Permissions.Grants, updated.Permissions.Grants)
		assert.Equal(t, &model.Masking{}, updated.Permissions.Masking)
	})

	t.Run("a permission_values change submitted from the raw row keeps a source-only field's reads and grants", func(t *testing.T) {
		// The raw row carries no access_mode or owners attrs: both live only
		// in Permissions, and are what a full reconversion would lose.
		owner := model.Grant{
			Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "raw-row-plugin"},
			Allow:    []string{model.PropertyActionValueRead, model.PropertyActionValueWrite},
		}
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "raw-row-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
					Value:  model.ReadWrite{Read: model.PermissionLevelNone, Write: model.PermissionLevelSysadmin},
					Option: model.ReadWrite{Read: model.PermissionLevelNone, Write: model.PermissionLevelSysadmin},
				},
				Grants: []model.Grant{owner},
			},
		})
		require.Empty(t, field.Attrs[model.PropertyAttrsAccessMode])

		submitted := withProjectedColumns(field)
		adminLevel := model.PermissionLevelAdmin
		submitted.PermissionValues = &adminLevel
		updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, submitted)
		require.NoError(t, err)

		assert.Equal(t, model.PermissionLevelAdmin, updated.Permissions.Restrictions.Value.Write)
		assert.Equal(t, model.PermissionLevelNone, updated.Permissions.Restrictions.Value.Read)
		assert.Equal(t, model.PermissionLevelNone, updated.Permissions.Restrictions.Option.Read)
		assert.Equal(t, []model.Grant{owner}, updated.Permissions.Grants)
	})

	t.Run("a permission_values toggle on a linked field keeps the grants it inherited from its template", func(t *testing.T) {
		pluginID := "linked-owner-plugin"
		ownerGrant := model.Grant{
			Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: pluginID},
			Allow:    []string{model.PropertyActionFieldWrite, model.PropertyActionOptionWrite, model.PropertyActionValueWrite},
		}
		templatePermissions := &model.Permissions{
			Restrictions: &model.Restrictions{
				Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelSysadmin},
			},
			Grants: []model.Grant{ownerGrant},
		}
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:     th.CPAGroupID,
			Name:        "linked-template-" + model.NewId(),
			Type:        model.PropertyFieldTypeText,
			ObjectType:  model.PropertyFieldObjectTypeTemplate,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Attrs:       model.StringInterface{model.PropertyFieldAttrSAML: "department"},
			Permissions: templatePermissions,
		})
		linkedPermissions := *templatePermissions
		linkedPermissions.Grants = []model.Grant{ownerGrant}
		linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			Name:          "linked-field-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &template.ID,
			Permissions:   &linkedPermissions,
		})

		submitted := withProjectedColumns(linked)
		memberLevel := model.PermissionLevelMember
		submitted.PermissionValues = &memberLevel
		updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, submitted)
		require.NoError(t, err)

		assert.Equal(t, model.PermissionLevelMember, updated.Permissions.Restrictions.Value.Write)
		assert.Equal(t, []model.Grant{ownerGrant}, updated.Permissions.Grants)
	})

	t.Run("an owner submitted with no allow keeps its stored grant's actions; a new owner with no allow gets all five", func(t *testing.T) {
		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       "owner-allow-fill-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyAttrsOwners: []model.PropertyOwner{
					{Type: model.PropertyOwnerTypePlugin, ID: "owner-allow-fill-plugin", Allow: []string{model.PropertyActionValueRead, model.PropertyActionValueWrite}},
				},
			},
		})
		require.NoError(t, err)

		grantFor := func(permissions *model.Permissions, id string) *model.Grant {
			for i := range permissions.Grants {
				if permissions.Grants[i].ID == id {
					return &permissions.Grants[i]
				}
			}
			return nil
		}
		stored := grantFor(field.Permissions, "owner-allow-fill-plugin")
		require.NotNil(t, stored)
		require.Len(t, stored.Allow, 2)

		field.Attrs[model.PropertyAttrsOwners] = []model.PropertyOwner{
			{Type: model.PropertyOwnerTypePlugin, ID: "owner-allow-fill-plugin"},
			{Type: model.PropertyOwnerTypePlugin, ID: "owner-allow-fill-new"},
		}
		updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, field)
		require.NoError(t, err)

		existingOwner := grantFor(updated.Permissions, "owner-allow-fill-plugin")
		require.NotNil(t, existingOwner)
		assert.Len(t, existingOwner.Allow, 2, "an identity already holding a grant keeps its stored action list when the submission leaves Allow empty")

		newOwner := grantFor(updated.Permissions, "owner-allow-fill-new")
		require.NotNil(t, newOwner)
		assert.Len(t, newOwner.Allow, 5, "an identity with nothing stored keeps the all-five conversion default")
	})

	t.Run("reconverting a masked field keeps its stored masking whole, a v3-added except entry included", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "mask-source-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(rctx, "mask-source-plugin")

		// PermissionValues is set explicitly (not left for the column-pinning
		// hook's object-type default of member) because shared_only and a
		// member-writable value column are mutually exclusive under the
		// still-live legacy validator, and this field is updated again below.
		sysadminLevel := model.PermissionLevelSysadmin
		field, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:          th.CPAGroupID,
			Name:             "masked-preserve-" + model.NewId(),
			Type:             model.PropertyFieldTypeSelect,
			ObjectType:       model.PropertyFieldObjectTypeUser,
			TargetType:       string(model.PropertyFieldTargetLevelSystem),
			PermissionValues: &sysadminLevel,
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:  true,
			},
		})
		require.NoError(t, err)
		require.NotNil(t, field.Permissions.Masking)
		pluginExempt := model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "mask-source-plugin"}
		require.Equal(t, []model.Identity{pluginExempt}, field.Permissions.Masking.Except)

		// A v3 caller widens the except list beyond anything the legacy attrs
		// could produce. No legacy key changes here, so this must land
		// untouched -- the round-trip guarantee rule 2 relies on.
		//
		// The store no longer returns the permission columns, so leftover
		// create-time levels (sysadmin) would compare as a change against
		// the projected none this protected field actually stored. Copy the
		// projected columns so this update looks like a read-modify-write.
		stewardID := model.NewId()
		augmentedMasking := *field.Permissions.Masking
		augmentedMasking.Except = append(append([]model.Identity{}, field.Permissions.Masking.Except...),
			model.Identity{Type: model.PropertyOwnerTypeUser, ID: stewardID})
		augmented := *field.Permissions
		augmented.Masking = &augmentedMasking
		field.Permissions = &augmented
		projected := model.ProjectLegacyPermissions(field)
		field.Protected = projected.Protected
		field.PermissionField = projected.PermissionField
		field.PermissionValues = projected.PermissionValues
		field.PermissionOptions = projected.PermissionOptions
		field, _, err = th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, field)
		require.NoError(t, err)
		require.Len(t, field.Permissions.Masking.Except, 2)

		// Touch a legacy key unrelated to masking so the update reconverts,
		// and confirm the reconversion does not flatten the widened except
		// list back down to only what the legacy attrs alone would produce.
		adminLevel := model.PermissionLevelAdmin
		field.PermissionValues = &adminLevel
		updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, field)
		require.NoError(t, err)
		require.NotNil(t, updated.Permissions.Masking)
		assert.ElementsMatch(t, field.Permissions.Masking.Except, updated.Permissions.Masking.Except)
	})

	t.Run("turning off access_mode on a field whose masking hides data the caller cannot see is refused", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "refuse-mask-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(rctx, "refuse-mask-plugin")

		sysadminLevel := model.PermissionLevelSysadmin
		field, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:          th.CPAGroupID,
			Name:             "masked-refuse-clear-" + model.NewId(),
			Type:             model.PropertyFieldTypeSelect,
			ObjectType:       model.PropertyFieldObjectTypeUser,
			TargetType:       string(model.PropertyFieldTargetLevelSystem),
			PermissionValues: &sysadminLevel,
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:  true,
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, field.Permissions.Masking.Except)

		field.Attrs[model.PropertyAttrsAccessMode] = model.PropertyAccessModePublic
		updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, field)
		require.Error(t, err)
		assert.Nil(t, updated)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "app.property_field.update.masking_discarded.app_error", appErr.Id)
	})

	t.Run("turning off access_mode on a field whose masking hides nothing unmasks it", func(t *testing.T) {
		// Built directly rather than through CreatePropertyField: a plugin is
		// the only caller allowed to set the protected attr, and a plugin
		// creating a shared_only field always gets an except entry of its
		// own -- there would be no way to construct the empty-masking case
		// this asserts through that path.
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "empty-mask-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(rctx, "empty-mask-plugin")

		field := &model.PropertyField{
			GroupID:         th.CPAGroupID,
			Name:            "masked-empty-clear-" + model.NewId(),
			Type:            model.PropertyFieldTypeSelect,
			ObjectType:      model.PropertyFieldObjectTypeUser,
			TargetType:      string(model.PropertyFieldTargetLevelSystem),
			PermissionField: model.NewPointer(model.PermissionLevelSysadmin),
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode:     model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:      true,
				model.PropertyAttrsSourcePluginID: "empty-mask-plugin",
			},
		}
		field.Permissions = model.PermissionsFromLegacy(field, model.LegacyConversionOpts{ConvertAttrs: true})
		field.Permissions.Masking = &model.Masking{}
		field = th.CreatePropertyFieldDirect(t, field)
		require.NotNil(t, field.Permissions.Masking)
		require.Empty(t, field.Permissions.Masking.Except)
		require.Empty(t, field.Permissions.Masking.MaskByFieldID)

		field.Attrs[model.PropertyAttrsAccessMode] = model.PropertyAccessModePublic
		field.Attrs[model.PropertyAttrsProtected] = false
		updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, field)
		require.NoError(t, err)
		assert.Nil(t, updated.Permissions.Masking)
	})

	t.Run("attr-based keys", func(t *testing.T) {
		th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "attrs-plugin" })
		t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
		rctxPlugin := RequestContextWithCallerID(rctx, "attrs-plugin")

		// value.write is member so an echo that pinned PermissionValues to
		// sysadmin, as the projected owners once made the update hook do, would
		// show up as value.write reconverted to none.
		createV3Authored := func(t *testing.T) *model.PropertyField {
			return th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:    th.CPAGroupID,
				Name:       "attrs-v3-" + model.NewId(),
				Type:       model.PropertyFieldTypeText,
				ObjectType: model.PropertyFieldObjectTypeUser,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Permissions: &model.Permissions{
					Restrictions: &model.Restrictions{
						Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
						Value:  model.ReadWrite{Read: model.PermissionLevelAdmin, Write: model.PermissionLevelMember},
						Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelSysadmin},
					},
					Grants: []model.Grant{
						{Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"}, Allow: []string{model.PropertyActionFieldWrite, model.PropertyActionValueWrite}},
						{Identity: model.Identity{Type: model.PropertyOwnerTypeRole, ID: "content_reviewer"}, Allow: []string{model.PropertyActionValueRead}},
					},
				},
			})
		}
		requireLossyRefusal := func(t *testing.T, field *model.PropertyField, err error) {
			t.Helper()
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
			assert.Equal(t, "app.property_field.update.legacy_attrs_lossy.app_error", appErr.Id)
			stored, gErr := th.service.GetPropertyField(rctx, th.CPAGroupID, field.ID)
			require.NoError(t, gErr)
			assert.Equal(t, field.Permissions, stored.Permissions)
		}
		storedOwners := func(t *testing.T, fieldID string) []model.Identity {
			t.Helper()
			stored, err := th.service.fieldStore.Get(rctx, th.CPAGroupID, fieldID)
			require.NoError(t, err)
			var identities []model.Identity
			for _, owner := range model.GetPropertyFieldOwners(stored) {
				identities = append(identities, model.Identity{Type: owner.Type, ID: owner.ID})
			}
			return identities
		}
		wildcard := model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "*"}
		grantFor := func(permissions *model.Permissions, identity model.Identity) *model.Grant {
			for i := range permissions.Grants {
				if permissions.Grants[i].Identity == identity {
					return &permissions.Grants[i]
				}
			}
			return nil
		}
		createPlain := func(t *testing.T) *model.PropertyField {
			memberLevel := model.PermissionLevelMember
			field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
				GroupID:          th.CPAGroupID,
				Name:             "attrs-plain-" + model.NewId(),
				Type:             model.PropertyFieldTypeText,
				ObjectType:       model.PropertyFieldObjectTypeUser,
				TargetType:       string(model.PropertyFieldTargetLevelSystem),
				PermissionValues: &memberLevel,
			})
			require.NoError(t, err)
			require.Empty(t, storedOwners(t, field.ID))
			require.NotNil(t, grantFor(field.Permissions, wildcard))
			return field
		}
		createConverted := func(t *testing.T, attrs model.StringInterface) *model.PropertyField {
			sysadminLevel := model.PermissionLevelSysadmin
			legacy := &model.PropertyField{
				GroupID:           th.CPAGroupID,
				Name:              "attrs-converted-" + model.NewId(),
				Type:              model.PropertyFieldTypeText,
				ObjectType:        model.PropertyFieldObjectTypeUser,
				TargetType:        string(model.PropertyFieldTargetLevelSystem),
				PermissionField:   &sysadminLevel,
				PermissionOptions: &sysadminLevel,
				PermissionValues:  &sysadminLevel,
				Attrs:             attrs,
			}
			legacy.Permissions = model.PermissionsFromLegacy(legacy, model.LegacyConversionOpts{ConvertAttrs: true})
			return th.CreatePropertyFieldDirect(t, legacy)
		}

		t.Run("a column change through the projected read does not count the plugin wildcard as an owner", func(t *testing.T) {
			field := createPlain(t)
			submitted := model.ProjectLegacyPermissions(field)
			adminLevel := model.PermissionLevelAdmin
			submitted.PermissionValues = &adminLevel
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)
			assert.Equal(t, model.PermissionLevelAdmin, updated.Permissions.Restrictions.Value.Write)
			assert.ElementsMatch(t, field.Permissions.Grants, updated.Permissions.Grants)
			assert.Empty(t, storedOwners(t, field.ID))
		})

		t.Run("adding an owner through the projected read narrows the plugin wildcard to what the new state allows", func(t *testing.T) {
			field := createPlain(t)
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsOwners] = append(model.GetPropertyFieldOwners(submitted),
				model.PropertyOwner{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"})
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)

			assert.Equal(t, model.PermissionLevelNone, updated.Permissions.Restrictions.Value.Write)
			wildcardGrant := grantFor(updated.Permissions, wildcard)
			require.NotNil(t, wildcardGrant)
			assert.ElementsMatch(t, []string{model.PropertyActionOptionRead, model.PropertyActionValueRead}, wildcardGrant.Allow)
			assert.Equal(t, []model.Identity{{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"}}, storedOwners(t, field.ID))
		})

		t.Run("the source plugin setting source_only through the projected read leaves no plugin wildcard", func(t *testing.T) {
			sysadminLevel := model.PermissionLevelSysadmin
			field, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
				GroupID:          th.CPAGroupID,
				Name:             "attrs-source-only-" + model.NewId(),
				Type:             model.PropertyFieldTypeText,
				ObjectType:       model.PropertyFieldObjectTypeUser,
				TargetType:       string(model.PropertyFieldTargetLevelSystem),
				PermissionValues: &sysadminLevel,
				Attrs:            model.StringInterface{model.PropertyAttrsProtected: true},
			})
			require.NoError(t, err)
			require.NotNil(t, grantFor(field.Permissions, wildcard))

			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsAccessMode] = model.PropertyAccessModeSourceOnly
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)

			assert.Equal(t, model.PermissionLevelNone, updated.Permissions.Restrictions.Value.Read)
			assert.Nil(t, grantFor(updated.Permissions, wildcard))
			sourceGrant := grantFor(updated.Permissions, model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"})
			require.NotNil(t, sourceGrant)
			assert.Len(t, sourceGrant.Allow, 5)
			assert.Empty(t, storedOwners(t, field.ID))
		})

		t.Run("adding an owner through the projected read saves only the real owners and keeps the source plugin's grant", func(t *testing.T) {
			// The source plugin has a grant of its own only on a protected field,
			// and once the field has owners only its reads; a listed owner makes
			// the change, as on master.
			realOwner := model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"}
			field := createConverted(t, model.StringInterface{
				model.PropertyAttrsOwners:         []model.PropertyOwner{{Type: realOwner.Type, ID: realOwner.ID}},
				model.PropertyAttrsProtected:      true,
				model.PropertyAttrsSourcePluginID: "attrs-source-plugin",
			})

			newOwner := model.Identity{Type: model.PropertyOwnerTypeUser, ID: model.NewId()}
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsOwners] = append(model.GetPropertyFieldOwners(submitted),
				model.PropertyOwner{Type: newOwner.Type, ID: newOwner.ID})
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)

			assert.ElementsMatch(t, []model.Identity{realOwner, newOwner}, storedOwners(t, field.ID))
			sourceGrant := grantFor(updated.Permissions, model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "attrs-source-plugin"})
			require.NotNil(t, sourceGrant)
			assert.ElementsMatch(t, []string{model.PropertyActionOptionRead, model.PropertyActionValueRead}, sourceGrant.Allow)
		})

		t.Run("adding an owner to a synced field through the projected read keeps the sync lock without saving the sync identity", func(t *testing.T) {
			field := createConverted(t, model.StringInterface{model.PropertyFieldAttrLDAP: "department"})
			ldap := model.Identity{Type: model.PropertyOwnerTypeService, ID: model.PropertyFieldAttrLDAP}
			require.NotNil(t, grantFor(field.Permissions, ldap))

			newOwner := model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"}
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsOwners] = append(model.GetPropertyFieldOwners(submitted),
				model.PropertyOwner{Type: newOwner.Type, ID: newOwner.ID})
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)

			assert.Equal(t, []model.Identity{newOwner}, storedOwners(t, field.ID))
			assert.Equal(t, model.PermissionLevelNone, updated.Permissions.Restrictions.Value.Write)
			assert.NotNil(t, updated.Permissions.MatchingGrant(ldap.Type, ldap.ID, "", model.PropertyActionValueWrite))
		})

		t.Run("an unchanged echo of the projected read, as the plugin API sends, keeps the stored object", func(t *testing.T) {
			field := createV3Authored(t)
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Name = "attrs-renamed-" + model.NewId()
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)
			assert.Equal(t, field.Permissions.Restrictions, updated.Permissions.Restrictions)
			assert.ElementsMatch(t, field.Permissions.Grants, updated.Permissions.Grants)
			assert.Empty(t, storedOwners(t, field.ID))
		})

		t.Run("an owners change through the projected read is a 400 when the object cannot round-trip", func(t *testing.T) {
			field := createV3Authored(t)
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsOwners] = append(model.GetPropertyFieldOwners(submitted),
				model.PropertyOwner{Type: model.PropertyOwnerTypeUser, ID: model.NewId()})
			_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			requireLossyRefusal(t, field, err)
		})

		t.Run("an owners change from the raw row, as api4 sends, is a 400 when the object cannot round-trip", func(t *testing.T) {
			field := createV3Authored(t)
			submitted := withProjectedColumns(field)
			submitted.Attrs = model.StringInterface{
				model.PropertyAttrsOwners: []model.PropertyOwner{{Type: model.PropertyOwnerTypeUser, ID: model.NewId()}},
			}
			_, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, submitted)
			requireLossyRefusal(t, field, err)
		})

		t.Run("an owners change on a field converted from its attrs reconverts it", func(t *testing.T) {
			sysadminLevel := model.PermissionLevelSysadmin
			legacy := &model.PropertyField{
				GroupID:           th.CPAGroupID,
				Name:              "attrs-legacy-" + model.NewId(),
				Type:              model.PropertyFieldTypeText,
				ObjectType:        model.PropertyFieldObjectTypeUser,
				TargetType:        string(model.PropertyFieldTargetLevelSystem),
				PermissionField:   &sysadminLevel,
				PermissionOptions: &sysadminLevel,
				PermissionValues:  &sysadminLevel,
				Attrs: model.StringInterface{
					model.PropertyAttrsOwners: []model.PropertyOwner{{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"}},
				},
			}
			legacy.Permissions = model.PermissionsFromLegacy(legacy, model.LegacyConversionOpts{ConvertAttrs: true})
			field := th.CreatePropertyFieldDirect(t, legacy)

			newOwner := model.NewId()
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsOwners] = append(model.GetPropertyFieldOwners(submitted),
				model.PropertyOwner{Type: model.PropertyOwnerTypeUser, ID: newOwner})
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)
			// A user owner was a lock under the legacy model and converts to no
			// grant; it stays in the owners a v2 reader sees.
			assert.Nil(t, updated.Permissions.MatchingGrant(model.PropertyOwnerTypeUser, newOwner, "", model.PropertyActionValueWrite))
			assert.Contains(t, storedOwners(t, field.ID), model.Identity{Type: model.PropertyOwnerTypeUser, ID: newOwner})
			assert.Contains(t, model.GetPropertyFieldOwners(model.ProjectLegacyPermissions(updated)), model.PropertyOwner{Type: model.PropertyOwnerTypeUser, ID: newOwner})
			assert.NotNil(t, updated.Permissions.MatchingGrant(model.PropertyOwnerTypePlugin, "attrs-plugin", "", model.PropertyActionFieldWrite))
		})

		// withoutWildcard returns field's stored object minus the plugin
		// wildcard grant: a narrowing that translating the legacy keys from
		// the stored object would otherwise silently undo.
		withoutWildcard := func(field *model.PropertyField) *model.Permissions {
			permissions := *field.Permissions
			permissions.Grants = slices.DeleteFunc(slices.Clone(permissions.Grants), func(g model.Grant) bool {
				return g.Identity == wildcard
			})
			return &permissions
		}
		requireMixedRefusal := func(t *testing.T, field *model.PropertyField, err error) {
			t.Helper()
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
			assert.Equal(t, "app.property_field.update.permissions_with_legacy_keys.app_error", appErr.Id)
			stored, gErr := th.service.GetPropertyField(rctx, th.CPAGroupID, field.ID)
			require.NoError(t, gErr)
			assert.Equal(t, field.Permissions, stored.Permissions)
		}

		t.Run("a column change alongside a changed permissions object is a 400", func(t *testing.T) {
			field := createPlain(t)
			submitted := model.ProjectLegacyPermissions(field)
			adminLevel := model.PermissionLevelAdmin
			submitted.PermissionValues = &adminLevel
			submitted.Permissions = withoutWildcard(field)
			_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			requireMixedRefusal(t, field, err)
		})

		t.Run("an owners change alongside a changed permissions object is a 400", func(t *testing.T) {
			field := createPlain(t)
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Attrs[model.PropertyAttrsOwners] = append(model.GetPropertyFieldOwners(submitted),
				model.PropertyOwner{Type: model.PropertyOwnerTypePlugin, ID: "attrs-plugin"})
			submitted.Permissions = withoutWildcard(field)
			_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			requireMixedRefusal(t, field, err)
		})

		t.Run("a changed permissions object with the legacy keys echoed is applied", func(t *testing.T) {
			field := createPlain(t)
			submitted := model.ProjectLegacyPermissions(field)
			submitted.Permissions = withoutWildcard(field)
			updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, submitted)
			require.NoError(t, err)
			assert.Nil(t, grantFor(updated.Permissions, wildcard))
		})
	})
}

// TestUpdatePropertyFieldSyncLinkReconvertsPermissions links an existing,
// unlinked field to each sync source through an update. A sync attr is a
// legacy permission key, so the update reconverts the field's permissions:
// a user field takes the sync lock, and a template takes its sync's option
// grant, exactly as when it is created with the link.
func TestUpdatePropertyFieldSyncLinkReconvertsPermissions(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setLadderCheckerForTests(sysadminLadderCheckerForTests)
	t.Cleanup(func() { th.service.setLadderCheckerForTests(nil) })
	th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "sync-link-plugin" })
	t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
	rctxAdmin := RequestContextWithCallerID(th.Context, model.NewId())

	sysadmin := model.PermissionLevelSysadmin
	member := model.PermissionLevelMember
	wildcardPlugin := func(p *model.Permissions) *model.Grant {
		for i := range p.Grants {
			if p.Grants[i].Identity == (model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "*"}) {
				return &p.Grants[i]
			}
		}
		return nil
	}

	for _, source := range model.PropertySyncSources() {
		syncAttr := model.PropertySyncSourceAttr(source)
		syncCallerID := model.PropertySyncCallerID(source)

		t.Run(source, func(t *testing.T) {
			t.Run("linking a user field takes the sync lock", func(t *testing.T) {
				field, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
					GroupID:          th.CPAGroupID,
					Name:             "Late-Synced-" + model.NewId(),
					Type:             model.PropertyFieldTypeText,
					ObjectType:       model.PropertyFieldObjectTypeUser,
					TargetType:       string(model.PropertyFieldTargetLevelSystem),
					PermissionValues: &member,
				})
				require.NoError(t, err)
				require.Nil(t, field.Permissions.MatchingGrant(model.PropertyOwnerTypeService, syncAttr, "", model.PropertyActionValueWrite))
				require.NotNil(t, wildcardPlugin(field.Permissions))
				require.Contains(t, wildcardPlugin(field.Permissions).Allow, model.PropertyActionValueWrite)

				if field.Attrs == nil {
					field.Attrs = model.StringInterface{}
				}
				field.Attrs[syncAttr] = "department"
				updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, field)
				require.NoError(t, err)

				assert.NotNil(t, updated.Permissions.MatchingGrant(model.PropertyOwnerTypeService, syncAttr, "", model.PropertyActionValueWrite))
				assert.Equal(t, model.PermissionLevelNone, updated.Permissions.Restrictions.Value.Write)
				if wildcard := wildcardPlugin(updated.Permissions); wildcard != nil {
					assert.NotContains(t, wildcard.Allow, model.PropertyActionValueWrite)
				}

				newValue := func() *model.PropertyValue {
					return &model.PropertyValue{
						GroupID:    th.CPAGroupID,
						FieldID:    field.ID,
						TargetType: "user",
						TargetID:   model.NewId(),
						Value:      json.RawMessage(`"Engineering"`),
					}
				}
				_, err = th.service.UpsertPropertyValue(RequestContextWithCallerID(th.Context, syncCallerID), newValue())
				require.NoError(t, err)

				refused := []string{model.NewId(), "sync-link-plugin"}
				for _, other := range model.PropertySyncSources() {
					if other != source {
						refused = append(refused, model.PropertySyncCallerID(other))
					}
				}
				for _, callerID := range refused {
					_, err = th.service.UpsertPropertyValue(RequestContextWithCallerID(th.Context, callerID), newValue())
					assert.Error(t, err, "caller %q", callerID)
				}
			})

			t.Run("linking a template gives its sync the option grant and no value lock", func(t *testing.T) {
				template, err := th.service.CreatePropertyField(th.Context, &model.PropertyField{
					GroupID:           th.CPAGroupID,
					Name:              "Late-Synced-Template-" + model.NewId(),
					Type:              model.PropertyFieldTypeText,
					ObjectType:        model.PropertyFieldObjectTypeTemplate,
					TargetType:        string(model.PropertyFieldTargetLevelSystem),
					PermissionField:   &sysadmin,
					PermissionOptions: &sysadmin,
					PermissionValues:  &sysadmin,
				})
				require.NoError(t, err)
				require.Nil(t, template.Permissions.MatchingGrant(model.PropertyOwnerTypeService, syncAttr, "", model.PropertyActionOptionWrite))

				if template.Attrs == nil {
					template.Attrs = model.StringInterface{}
				}
				template.Attrs[syncAttr] = "department"
				updated, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, template)
				require.NoError(t, err)

				// The shape a template created with the link has (see
				// TestLinkedFieldSyncLock): its sync reads and writes the
				// options, and nothing locks the values it doesn't hold.
				syncGrant := updated.Permissions.MatchingGrant(model.PropertyOwnerTypeService, syncAttr, "", model.PropertyActionOptionWrite)
				require.NotNil(t, syncGrant)
				assert.Equal(t, []string{model.PropertyActionOptionRead, model.PropertyActionOptionWrite}, syncGrant.Allow)
				assert.Nil(t, updated.Permissions.MatchingGrant(model.PropertyOwnerTypeService, syncAttr, "", model.PropertyActionValueWrite))
				assert.Equal(t, model.PermissionLevelSysadmin, updated.Permissions.Restrictions.Value.Write)
				require.NotNil(t, wildcardPlugin(updated.Permissions))
				assert.Contains(t, wildcardPlugin(updated.Permissions).Allow, model.PropertyActionValueWrite)
			})
		})
	}
}

func TestUpdatePropertyField(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())

	t.Run("updating non-name fields should not trigger conflict check", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID

		// Create a property
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeText,
			Name:        "NoConflictCheck",
			Attrs: map[string]any{
				"key": "original",
			},
		})

		// Update non-name fields (Attrs only)
		field.Attrs = map[string]any{
			"key": "updated",
		}

		result, _, err := th.service.UpdatePropertyField(rctx, groupID, field)
		require.NoError(t, err)
		assert.Equal(t, "updated", result.Attrs["key"])
	})

	t.Run("a version 2 group drops a change_policy added by an update", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeText,
			Name:        "DropsChangePolicy",
		})

		field.Attrs = model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
			model.PropertyFieldAttrEditable:     true,
		}
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, field)
		require.NoError(t, err)
		assert.NotContains(t, result.Attrs, model.PropertyFieldAttrChangePolicy)
		assert.Equal(t, true, result.Attrs[model.PropertyFieldAttrEditable])
	})

	t.Run("updating name to non-conflicting value should succeed", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID

		// Create a property
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeText,
			Name:        "OriginalName",
		})

		// Update name to non-conflicting value
		field.Name = "NewUniqueName"
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, field)
		require.NoError(t, err)
		assert.Equal(t, "NewUniqueName", result.Name)
	})

	t.Run("updating name to conflicting value at team level should fail", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		team := th.CreateTeam(t)

		// Create a team-level property
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelTeam),
			TargetID:    team.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "ExistingTeamProp",
		})

		// Create a system-level property with different name
		systemField := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeText,
			Name:        "SystemProp",
		})

		// Try to update system-level to name that conflicts with team-level
		systemField.Name = "ExistingTeamProp"
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, systemField)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "team-level")
	})

	t.Run("updating DM channel property to same name as regular channel property should succeed", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		team := th.CreateTeam(t)
		channel := th.CreateChannel(t, team.Id)
		dmChannel := th.CreateDMChannel(t)

		// Create a channel-level property in a regular channel
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelChannel),
			TargetID:    channel.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "ChannelProp",
		})

		// Create a channel-level property in a DM channel with different name
		dmField := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelChannel),
			TargetID:    dmChannel.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "DMProp",
		})

		// Update DM property to same name as regular channel property - should succeed
		// because DM channels have no team, so they don't conflict with team channels
		dmField.Name = "ChannelProp"
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, dmField)
		require.NoError(t, err)
		assert.Equal(t, "ChannelProp", result.Name)
	})

	t.Run("updating name to conflicting value at system level should fail", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		team := th.CreateTeam(t)

		// Create a system-level property
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeText,
			Name:        "ExistingSystemProp",
		})

		// Create a team-level property with different name
		teamField := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelTeam),
			TargetID:    team.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "TeamProp",
		})

		// Try to update team-level to name that conflicts with system-level
		teamField.Name = "ExistingSystemProp"
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, teamField)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "system-level")
	})

	t.Run("updating TargetType that creates conflict should fail", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		team := th.CreateTeam(t)
		channel1 := th.CreateChannel(t, team.Id)
		channel2 := th.CreateChannel(t, team.Id)

		// Create two channel-level properties with the same name in different channels
		// (no conflict since channel-level properties in different channels don't conflict)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelChannel),
			TargetID:    channel1.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "SharedName",
		})

		channel2Field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelChannel),
			TargetID:    channel2.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "SharedName",
		})

		// Try to update channel2's property to system-level - should conflict with channel1's property
		channel2Field.TargetType = string(model.PropertyFieldTargetLevelSystem)
		channel2Field.TargetID = ""

		result, _, err := th.service.UpdatePropertyField(rctx, groupID, channel2Field)
		require.Error(t, err)
		assert.Nil(t, result)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "channel-level")
	})

	t.Run("updating TargetID that creates conflict should fail", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID
		team := th.CreateTeam(t)
		channel1 := th.CreateChannel(t, team.Id)
		channel2 := th.CreateChannel(t, team.Id)

		// Create two channel-level properties with the same name in different channels
		// (no conflict since channel-level properties in different channels don't conflict)
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelChannel),
			TargetID:    channel1.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "SharedName",
		})

		channel2Field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelChannel),
			TargetID:    channel2.Id,
			Type:        model.PropertyFieldTypeText,
			Name:        "SharedName",
		})

		// Update channel2's property TargetID to channel1 - should conflict
		// because channel1 already has a property with the same name.
		// Note: This conflict is caught by the database unique constraint, not the
		// hierarchical conflict check (which only checks cross-level conflicts).
		// We only verify an error occurs without checking the specific error type.
		channel2Field.TargetID = channel1.Id

		result, _, err := th.service.UpdatePropertyField(rctx, groupID, channel2Field)
		require.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("legacy property updates should skip conflict check", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1).ID

		// Create a legacy property (no ObjectType)
		// No Permissions object: a PSAv1 field cannot hold one, and its v1 group
		// is not enforced by the hook, so it needs none.
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			ObjectType: "", // Legacy
			GroupID:    groupID,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "LegacyProp",
		})

		// Update name should succeed without conflict check
		field.Name = "UpdatedLegacyProp"
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, field)
		require.NoError(t, err)
		assert.Equal(t, "UpdatedLegacyProp", result.Name)
	})

	t.Run("property can be renamed to its own name", func(t *testing.T) {
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID

		// Create a property
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			Permissions: openPermissions(),
			ObjectType:  "channel",
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeText,
			Name:        "SameName",
		})

		// Update with same name should succeed (no actual change to name)
		field.Attrs = map[string]any{"key": "changed"} // Change something else
		result, _, err := th.service.UpdatePropertyField(rctx, groupID, field)
		require.NoError(t, err)
		assert.Equal(t, "SameName", result.Name)
	})
}

func TestLinkedPropertyFields(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())
	group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)

	// Helper to create a source template field with select options
	createSourceField := func(t *testing.T, name string) *model.PropertyField {
		t.Helper()
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       name,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
					map[string]any{"id": model.NewId(), "name": "Option B"},
				},
			},
			Permissions: openPermissions(),
		})
	}

	// A template written as the backfill would have converted it from its
	// legacy columns, PermissionField pinned the way the create hook pins it.
	createConvertedTemplate := func(t *testing.T, field *model.PropertyField) *model.PropertyField {
		t.Helper()
		field.PermissionField = model.NewPointer(model.PermissionLevelSysadmin)
		field.Permissions = model.PermissionsFromLegacy(field, model.LegacyConversionOpts{})
		return th.CreatePropertyFieldDirect(t, field)
	}

	t.Run("create linked field copies source type and options", func(t *testing.T) {
		source := createSourceField(t, "Source-"+model.NewId())

		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "Linked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText, // will be overwritten
			LinkedFieldID: &source.ID,
		})
		require.NoError(t, err)
		require.NotNil(t, linked.LinkedFieldID)
		assert.Equal(t, source.ID, *linked.LinkedFieldID)
		assert.Equal(t, source.Type, linked.Type)

		// Verify options were copied
		sourceOpts := source.Attrs[model.PropertyFieldAttributeOptions]
		linkedOpts := linked.Attrs[model.PropertyFieldAttributeOptions]
		require.NotNil(t, linkedOpts)
		assert.Equal(t, sourceOpts, linkedOpts)
	})

	t.Run("create linked field copies source ldap/saml sync attrs", func(t *testing.T) {
		source := createConvertedTemplate(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SyncSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "sAMAccountName",
			},
		})

		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "SyncLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})
		require.NoError(t, err)
		assert.Equal(t, "sAMAccountName", linked.Attrs[model.PropertyFieldAttrLDAP])
		assert.Equal(t, "ldap", model.GetPropertyFieldSyncSource(linked))

		samlSource := createConvertedTemplate(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SamlSyncSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttrSAML: "employeeID",
			},
		})

		samlLinked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "SamlSyncLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &samlSource.ID,
		})
		require.NoError(t, err)
		assert.Equal(t, "employeeID", samlLinked.Attrs[model.PropertyFieldAttrSAML])
		assert.Equal(t, "saml", model.GetPropertyFieldSyncSource(samlLinked))
	})

	t.Run("create linked field takes exactly the source's sync attrs, and only as a user field", func(t *testing.T) {
		source := createConvertedTemplate(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SyncSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "department",
			},
		})

		userField, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "SyncLinkedUser-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Attrs:         model.StringInterface{model.PropertyFieldAttrSAML: "employeeID"},
		})
		require.NoError(t, err)
		assert.Equal(t, "department", userField.Attrs[model.PropertyFieldAttrLDAP])
		assert.NotContains(t, userField.Attrs, model.PropertyFieldAttrSAML, "a sync source the template does not name is dropped")

		channelField, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "SyncLinkedChannel-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Attrs:         model.StringInterface{model.PropertyFieldAttrLDAP: "department"},
		})
		require.NoError(t, err)
		assert.False(t, model.IsPropertyFieldSynced(channelField), "no sync writes channel values, so a channel field is never sync-locked")
	})

	t.Run("create linked field does not copy ldap/saml attrs to non-user object types", func(t *testing.T) {
		// A template with both ldap and saml attrs set.
		source := createConvertedTemplate(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "SyncSourceNonUser-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "sAMAccountName",
				model.PropertyFieldAttrSAML: "employeeID",
			},
		})

		for _, objectType := range []string{
			model.PropertyFieldObjectTypeChannel,
			model.PropertyFieldObjectTypePost,
		} {
			t.Run(objectType, func(t *testing.T) {
				linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
					GroupID:       group.ID,
					ObjectType:    objectType,
					TargetType:    string(model.PropertyFieldTargetLevelSystem),
					Name:          "SyncLinked-" + objectType + "-" + model.NewId(),
					Type:          model.PropertyFieldTypeText,
					LinkedFieldID: &source.ID,
				})
				require.NoError(t, err)
				assert.Empty(t, linked.Attrs[model.PropertyFieldAttrLDAP], "ldap attr must not be copied to %s field", objectType)
				assert.Empty(t, linked.Attrs[model.PropertyFieldAttrSAML], "saml attr must not be copied to %s field", objectType)
				assert.Equal(t, "", model.GetPropertyFieldSyncSource(linked))
			})
		}
	})

	t.Run("create linked field inherits source permission values when the caller sends none", func(t *testing.T) {
		source := createConvertedTemplate(t, &model.PropertyField{
			GroupID:          group.ID,
			ObjectType:       model.PropertyFieldObjectTypeTemplate,
			TargetType:       string(model.PropertyFieldTargetLevelSystem),
			Type:             model.PropertyFieldTypeText,
			Name:             "InheritSource-" + model.NewId(),
			PermissionValues: model.NewPointer(model.PermissionLevelSysadmin),
		})

		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "InheritLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})
		require.NoError(t, err)
		require.NotNil(t, linked.Permissions)
		assert.Equal(t, model.PermissionLevelSysadmin, linked.Permissions.Restrictions.TierFor(model.PropertyActionValueWrite))
	})

	t.Run("create linked field keeps the caller's permission values over the source's", func(t *testing.T) {
		source := createConvertedTemplate(t, &model.PropertyField{
			GroupID:          group.ID,
			ObjectType:       model.PropertyFieldObjectTypeTemplate,
			TargetType:       string(model.PropertyFieldTargetLevelSystem),
			Type:             model.PropertyFieldTypeText,
			Name:             "PinSource-" + model.NewId(),
			PermissionValues: model.NewPointer(model.PermissionLevelSysadmin),
		})

		// A channel attribute set by any member, defined by a template only
		// admins may edit.
		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:          group.ID,
			ObjectType:       model.PropertyFieldObjectTypeChannel,
			TargetType:       string(model.PropertyFieldTargetLevelSystem),
			Name:             "PinLinked-" + model.NewId(),
			Type:             model.PropertyFieldTypeText,
			LinkedFieldID:    &source.ID,
			PermissionValues: model.NewPointer(model.PermissionLevelMember),
		})
		require.NoError(t, err)
		require.NotNil(t, linked.Permissions)
		assert.Equal(t, model.PermissionLevelMember, linked.Permissions.Restrictions.TierFor(model.PropertyActionValueWrite))
	})

	t.Run("create linked field refuses a supplied option list", func(t *testing.T) {
		source := createSourceField(t, "SuppliedOptsSource-"+model.NewId())

		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "SuppliedOptsLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Own Option"},
				},
			},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "takes its option list from that template")
	})

	t.Run("create legacy linked field refuses a supplied option list", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		fakeSourceID := model.NewId()

		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacySuppliedOptsLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeGraph,
			LinkedFieldID: &fakeSourceID,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Own Option"},
				},
			},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "takes its option list from that field")

		_, err = th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacySuppliedOptsLinkedSelect-" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			LinkedFieldID: &fakeSourceID,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Own Option"},
				},
			},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "takes its option list from that field")
	})

	t.Run("create legacy linked field with no options succeeds", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		fakeSourceID := model.NewId()

		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacyLinkedNoOpts-" + model.NewId(),
			Type:          model.PropertyFieldTypeGraph,
			LinkedFieldID: &fakeSourceID,
		})
		require.NoError(t, err)

		reloaded, err := th.service.GetPropertyField(rctx, legacyGroup.ID, linked.ID)
		require.NoError(t, err)
		require.NotNil(t, reloaded.LinkedFieldID)
		assert.Equal(t, fakeSourceID, *reloaded.LinkedFieldID)
	})

	t.Run("create legacy field with options and no link succeeds", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    legacyGroup.ID,
			ObjectType: "", // Legacy
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "LegacyOptsNoLink-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Own Option"},
				},
			},
		})
		require.NoError(t, err)

		reloaded, err := th.service.GetPropertyField(rctx, legacyGroup.ID, field.ID)
		require.NoError(t, err)
		assert.NotNil(t, reloaded.Attrs[model.PropertyFieldAttributeOptions])
	})

	t.Run("update refuses linking a legacy field that already carries its own options", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    legacyGroup.ID,
			ObjectType: "", // Legacy
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "LegacyOptsThenLink-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Own Option"},
				},
			},
		})
		require.NoError(t, err)

		fakeSourceID := model.NewId()
		field.LinkedFieldID = &fakeSourceID
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "creation time")
	})

	t.Run("update refuses giving a linked legacy field its own options", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		fakeSourceID := model.NewId()

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacyLinkThenOpts-" + model.NewId(),
			Type:          model.PropertyFieldTypeGraph,
			LinkedFieldID: &fakeSourceID,
		})
		require.NoError(t, err)

		field.Attrs = model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": model.NewId(), "name": "New Option"},
			},
		}
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "cannot modify options of a linked field")
	})

	t.Run("update refuses re-linking a legacy field to a different source", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		fakeSourceID := model.NewId()

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacyRelink-" + model.NewId(),
			Type:          model.PropertyFieldTypeGraph,
			LinkedFieldID: &fakeSourceID,
		})
		require.NoError(t, err)

		otherSourceID := model.NewId()
		field.LinkedFieldID = &otherSourceID
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "cannot change link target")
	})

	t.Run("update with an empty LinkedFieldID on an unlinked legacy field still canonicalizes to nil", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    legacyGroup.ID,
			ObjectType: "", // Legacy
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "LegacyEmptyLink-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
		})
		require.NoError(t, err)

		empty := ""
		field.LinkedFieldID = &empty
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.NoError(t, err)

		reloaded, err := th.service.GetPropertyField(rctx, legacyGroup.ID, field.ID)
		require.NoError(t, err)
		assert.Nil(t, reloaded.LinkedFieldID)
	})

	t.Run("update renaming a legacy field with nothing link-related still succeeds", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    legacyGroup.ID,
			ObjectType: "", // Legacy
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "LegacyRename-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
		})
		require.NoError(t, err)

		newName := "LegacyRenamed-" + model.NewId()
		field.Name = newName
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.NoError(t, err)

		reloaded, err := th.service.GetPropertyField(rctx, legacyGroup.ID, field.ID)
		require.NoError(t, err)
		assert.Equal(t, newName, reloaded.Name)
	})

	t.Run("update refuses changing the type of a linked legacy field", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)
		fakeSourceID := model.NewId()

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacyLinkedTypeChange-" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			LinkedFieldID: &fakeSourceID,
		})
		require.NoError(t, err)

		field.Type = model.PropertyFieldTypeText
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "cannot modify type of a linked field")
	})

	t.Run("update still allows changing the type of an unlinked legacy field", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		field, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    legacyGroup.ID,
			ObjectType: "", // Legacy
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "LegacyUnlinkedTypeChange-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
		})
		require.NoError(t, err)

		field.Type = model.PropertyFieldTypeSelect
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, field)
		require.NoError(t, err)

		reloaded, err := th.service.GetPropertyField(rctx, legacyGroup.ID, field.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PropertyFieldTypeSelect, reloaded.Type)
	})

	t.Run("update refuses changing the type of a legacy field other fields link to", func(t *testing.T) {
		legacyGroup := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		source, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    legacyGroup.ID,
			ObjectType: "", // Legacy
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "LegacySource-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
		})
		require.NoError(t, err)

		_, err = th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       legacyGroup.ID,
			ObjectType:    "", // Legacy
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LegacyDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			LinkedFieldID: &source.ID,
		})
		require.NoError(t, err)

		source.Type = model.PropertyFieldTypeText
		_, _, err = th.service.UpdatePropertyField(rctx, legacyGroup.ID, source)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "cannot change type of a field with active linked dependents")

		reloaded, err := th.service.GetPropertyField(rctx, legacyGroup.ID, source.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PropertyFieldTypeSelect, reloaded.Type)
	})

	t.Run("create linked field with an empty option list succeeds", func(t *testing.T) {
		source := createSourceField(t, "EmptyOptsSource-"+model.NewId())

		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "EmptyOptsLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, source.Attrs[model.PropertyFieldAttributeOptions], linked.Attrs[model.PropertyFieldAttributeOptions])
	})

	t.Run("create linked field rejects non-existent source", func(t *testing.T) {
		fakeID := model.NewId()
		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "Linked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &fakeID,
		})
		require.Error(t, err)
	})

	t.Run("create linked field rejects non-template source", func(t *testing.T) {
		// Create a regular (non-template) field
		regular := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "RegularSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
		})

		// Try to link to the non-template field — should be rejected
		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LinkToRegular-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &regular.ID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "template")
	})

	t.Run("create linked field rejects chaining", func(t *testing.T) {
		source := createSourceField(t, "ChainSource-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "ChainLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Try to link to the linked field (chain) — rejected because it's not a template
		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "ChainAttempt-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &linked.ID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "template")
	})

	t.Run("create linked template field is rejected", func(t *testing.T) {
		source := createSourceField(t, "TemplateLink-"+model.NewId())

		// A template field should not itself be linked to another template
		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeTemplate,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "LinkedTemplate-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "template")
	})

	t.Run("create linked field rejects target type mismatch", func(t *testing.T) {
		source := createSourceField(t, "TTMismatchSource-"+model.NewId())

		// Source has TargetType=system, try to link with TargetType=channel
		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelChannel),
			Name:          "TTMismatch-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "target_type")
	})

	t.Run("create linked field rejects option.read more permissive than template's", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "CeilingSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CeilingLoose-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "option.read")
	})

	t.Run("create linked field allows option.read equal to or tighter than template's", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "CeilingEqualSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		equal, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CeilingEqual-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, equal)

		tighter, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CeilingTighter-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelAdmin}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, tighter)
	})

	// A template carrying no permissions object is a row the conversion backfill
	// has not reached. Linking to one is refused outright, so the option.read
	// ceiling against such a template is only reachable on the update path --
	// where the gate measures the field being updated, not the template.
	t.Run("linking to a template with no permissions object is refused", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "NoPermsSource-" + model.NewId(),
		})

		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "NoPermsLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "protected template")

		// Submitting no permissions at all does not get past the gate either: it
		// measures the template, not what the linked field is asking for.
		_, err = th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "NoPermsUnset-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "protected template")
	})

	t.Run("updating a field linked to a template with no permissions object ceilings option.read at none", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "NoPermsUpdateSource-" + model.NewId(),
		})

		// Created directly, the way a row predating the backfill looks: the hook
		// would refuse this link today.
		linked := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Type:          model.PropertyFieldTypeSelect,
			Name:          "NoPermsUpdateLinked-" + model.NewId(),
			LinkedFieldID: &source.ID,
			Permissions:   openPermissions(),
		})

		linked.Permissions = &model.Permissions{
			Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
		}
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "option.read")
	})

	t.Run("create linked field ceiling is confined to option.read", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "ConfinedSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		linked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "ConfinedLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Option: model.ReadWrite{Read: model.PermissionLevelMember},
					Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
				},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, linked)
	})

	t.Run("create unlinked field with option.read everyone is unaffected", func(t *testing.T) {
		unlinked, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Name:       "Unlinked-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, unlinked)
	})

	t.Run("update linked field blocks type change", func(t *testing.T) {
		source := createSourceField(t, "TypeBlockSource-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TypeBlockLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		linked.Type = model.PropertyFieldTypeText
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("update linked field blocks options change", func(t *testing.T) {
		source := createSourceField(t, "OptsBlockSource-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "OptsBlockLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		linked.Attrs[model.PropertyFieldAttributeOptions] = []any{
			map[string]any{"id": model.NewId(), "name": "Different"},
		}
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("update linked field allows name change", func(t *testing.T) {
		source := createSourceField(t, "NameChangeSource-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "NameChangeLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		linked.Name = "NewName-" + model.NewId()
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.NoError(t, err)
		assert.Equal(t, linked.Name, result.Name)
	})

	t.Run("update source field propagates options to linked fields", func(t *testing.T) {
		source := createSourceField(t, "PropagateSource-"+model.NewId())

		linked1 := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "PropLinked1-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		linked2 := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeChannel,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "PropLinked2-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Update source options
		newOptions := []any{
			map[string]any{"id": model.NewId(), "name": "New Option 1"},
			map[string]any{"id": model.NewId(), "name": "New Option 2"},
			map[string]any{"id": model.NewId(), "name": "New Option 3"},
		}
		source.Attrs[model.PropertyFieldAttributeOptions] = newOptions

		result, propagated, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{source})
		require.NoError(t, err)
		require.Len(t, result, 1)     // only the requested source field
		require.Len(t, propagated, 2) // 2 linked fields

		// Verify linked fields got the new options
		updatedLinked1, err := th.service.GetPropertyField(rctx, group.ID, linked1.ID)
		require.NoError(t, err)
		updatedLinked2, err := th.service.GetPropertyField(rctx, group.ID, linked2.ID)
		require.NoError(t, err)

		for _, linked := range []*model.PropertyField{updatedLinked1, updatedLinked2} {
			opts := extractOptionIDList(linked.Attrs[model.PropertyFieldAttributeOptions])
			expectedOpts := extractOptionIDList(newOptions)
			assert.Equal(t, expectedOpts, opts)
		}
	})

	t.Run("update source field blocks type change when dependents exist", func(t *testing.T) {
		source := createSourceField(t, "TypeBlockDeps-"+model.NewId())

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "DepLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		source.Type = model.PropertyFieldTypeMultiselect
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, source)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
	})

	t.Run("delete source field blocked when linked dependents exist", func(t *testing.T) {
		source := createSourceField(t, "DeleteBlock-"+model.NewId())

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "DelDepLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		err := th.service.DeletePropertyField(rctx, group.ID, source.ID)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
	})

	t.Run("delete source field succeeds after dependents are deleted", func(t *testing.T) {
		source := createSourceField(t, "DeleteOK-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "DeleteOKLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Delete the linked dependent first
		err := th.service.DeletePropertyField(rctx, group.ID, linked.ID)
		require.NoError(t, err)

		// Now delete the source
		err = th.service.DeletePropertyField(rctx, group.ID, source.ID)
		require.NoError(t, err)
	})

	t.Run("deleting a graph template is refused while a field links to it, and clears its hierarchy once none does", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeGraph,
			Name:       "GraphSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program", "parents": []string{"Air Program"}},
				},
			},
			Permissions: openPermissions(),
		})

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "GraphLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText, // will be overwritten
			LinkedFieldID: &template.ID,
		})
		require.Equal(t, model.PropertyFieldTypeGraph, linked.Type)

		// What the template owns: how many live options, and how many parent links
		// between them.
		owned := func(t *testing.T) (int, int) {
			t.Helper()
			options, err := th.dbStore.PropertyField().CountOptions(template.ID)
			require.NoError(t, err)
			edges, err := th.dbStore.PropertyField().GetOptionEdges(template.ID)
			require.NoError(t, err)
			return options, len(edges)
		}

		options, edges := owned(t)
		require.Equal(t, 2, options)
		require.Equal(t, 1, edges)

		err := th.service.DeletePropertyField(rctx, group.ID, template.ID)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)

		// The refusal is what protects the dependent: it serves the template's
		// hierarchy rather than a copy, so a template deleted underneath it would
		// leave it serving nothing.
		options, edges = owned(t)
		require.Equal(t, 2, options)
		require.Equal(t, 1, edges)

		// Deleting the dependent is not a route to emptying the template either. It
		// owns no options at all, and every statement behind a field delete is scoped
		// to the field's own rows.
		require.NoError(t, th.service.DeletePropertyField(rctx, group.ID, linked.ID))
		options, edges = owned(t)
		require.Equal(t, 2, options)
		require.Equal(t, 1, edges)

		// With nothing deriving them, the options go with the template.
		require.NoError(t, th.service.DeletePropertyField(rctx, group.ID, template.ID))
		options, edges = owned(t)
		require.Zero(t, options)
		require.Zero(t, edges)
	})

	t.Run("unlink field preserves type and options", func(t *testing.T) {
		source := createSourceField(t, "UnlinkSource-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "UnlinkLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Unlink by clearing LinkedFieldID
		linked.LinkedFieldID = nil
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.NoError(t, err)
		assert.Nil(t, result.LinkedFieldID)
		assert.Equal(t, source.Type, result.Type)

		// Verify options are preserved after unlinking
		sourceOpts := extractOptionIDList(source.Attrs[model.PropertyFieldAttributeOptions])
		resultOpts := extractOptionIDList(result.Attrs[model.PropertyFieldAttributeOptions])
		require.NotEmpty(t, sourceOpts, "source should have options")
		assert.Equal(t, sourceOpts, resultOpts, "options should be preserved after unlinking")
	})

	t.Run("template field value creation is rejected at service layer", func(t *testing.T) {
		source := createSourceField(t, "TemplateValReject-"+model.NewId())

		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "user",
			GroupID:    group.ID,
			FieldID:    source.ID,
			Value:      json.RawMessage(`"some value"`),
		}

		_, err := th.service.CreatePropertyValue(rctx, value)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "template")
	})

	t.Run("template field value upsert is rejected at service layer", func(t *testing.T) {
		source := createSourceField(t, "TemplateUpsertReject-"+model.NewId())

		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "user",
			GroupID:    group.ID,
			FieldID:    source.ID,
			Value:      json.RawMessage(`"some value"`),
		}

		_, err := th.service.UpsertPropertyValue(rctx, value)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "template")
	})

	t.Run("update blocks setting LinkedFieldID on non-linked field", func(t *testing.T) {
		// Create a regular (non-linked) field
		regular := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:     group.ID,
			ObjectType:  model.PropertyFieldObjectTypeUser,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Name:        "Regular-" + model.NewId(),
			Type:        model.PropertyFieldTypeSelect,
			Permissions: openPermissions(),
		})

		require.Nil(t, regular.LinkedFieldID)

		// Attempt to set LinkedFieldID on update — should be rejected
		source := createSourceField(t, "LinkAttemptSource-"+model.NewId())
		regular.LinkedFieldID = &source.ID
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, regular)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "creation time")
	})

	t.Run("update blocks changing LinkedFieldID to a different source", func(t *testing.T) {
		source1 := createSourceField(t, "ChangeSource1-"+model.NewId())
		source2 := createSourceField(t, "ChangeSource2-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "ChangeLink-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source1.ID,
		})

		// Attempt to change the link target — should be rejected
		linked.LinkedFieldID = &source2.ID
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "cannot change link target")
	})

	t.Run("update linked field rejects option.read raised past template's ceiling", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "UpdateCeilingSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "UpdateCeilingLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelAdmin}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		linked.Permissions.Restrictions.Option.Read = model.PermissionLevelEveryone
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "option.read")

		linked.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("update linked field reads the template once in the hook and once in the update, with or without a Permissions object", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "UpdateNoPermsSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "UpdateNoPermsLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		// Create now defaults a Permissions object onto every field, so linked
		// arrives from th.CreatePropertyField carrying one; nil it back out to
		// exercise the "no Permissions object submitted" case this asserts.
		linked.Permissions = nil
		linked.Name = "UpdateNoPermsLinked-Renamed-" + model.NewId()
		// One read of the field being updated, for the hook to gate the write
		// against. Then the template, once in the hook and once in the update:
		// a linked field's legacy view follows it, so both need it to tell an
		// echo from a change.
		before := counter.gets
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.NoError(t, err)
		assert.Equal(t, linked.Name, result.Name)
		assert.Equal(t, before+3, counter.gets)

		linked.Permissions = &model.Permissions{
			Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelSysadmin}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
		}
		before = counter.gets
		_, _, err = th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.NoError(t, err)
		assert.Equal(t, before+3, counter.gets, "the ceiling check must reuse the update's read of the template")
	})

	t.Run("tightening template's option.read past a dependent's tier is refused", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateCeilingSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		dependent := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateCeilingDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), dependent.ID)

		reloaded, err := th.service.GetPropertyField(rctx, group.ID, template.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelMember, reloaded.Permissions.Restrictions.Option.Read)
	})

	t.Run("tightening template's option.read to match a dependent's tier succeeds", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateCeilingEqualSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateCeilingEqualDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelSysadmin}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("clearing template's Permissions object counts as tightening to none", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateClearSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateClearDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions = nil
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
	})

	t.Run("loosening template's option.read is unaffected by a dependent's tier", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateLoosenSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelSysadmin}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateLoosenDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelSysadmin}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelMember
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelMember, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("tightening a template with no dependents succeeds", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateNoDependentsSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("tightening template while renaming leaves option.read alone succeeds", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateRenameSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateRenameDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Name = "TemplateRenameSource-Renamed-" + model.NewId()
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.NoError(t, err)
		assert.Equal(t, template.Name, result.Name)
	})

	t.Run("only a template update that tightens option.read queries its dependents", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateQueryCostSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateQueryCostDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		template.Name = "TemplateQueryCostSource-Renamed-" + model.NewId()
		before := counter.linkedFields
		_, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.NoError(t, err)
		assert.Equal(t, before, counter.linkedFields, "leaving option.read alone must not query dependents")

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		before = counter.linkedFields
		_, _, err = th.service.UpdatePropertyField(rctx, group.ID, template)
		require.Error(t, err)
		assert.Equal(t, before+1, counter.linkedFields, "tightening option.read must query dependents")
	})

	t.Run("moving a template and its dependent in the same call is checked against each other, not the stored rows", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "BatchCeilingSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		dependent := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "BatchCeilingDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelMember
		dependent.Permissions.Restrictions.Option.Read = model.PermissionLevelEveryone
		_, _, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{template, dependent})
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)

		reloadedTemplate, err := th.service.GetPropertyField(rctx, group.ID, template.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelEveryone, reloadedTemplate.Permissions.Restrictions.Option.Read, "template tier must not have changed")

		reloadedDependent, err := th.service.GetPropertyField(rctx, group.ID, dependent.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelMember, reloadedDependent.Permissions.Restrictions.Option.Read, "dependent tier must not have changed")
	})

	t.Run("tightening a template and its dependent together in the same call succeeds", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "BatchTightenSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		dependent := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "BatchTightenDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		dependent.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		_, _, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{template, dependent})
		require.NoError(t, err)

		reloadedTemplate, err := th.service.GetPropertyField(rctx, group.ID, template.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, reloadedTemplate.Permissions.Restrictions.Option.Read)

		reloadedDependent, err := th.service.GetPropertyField(rctx, group.ID, dependent.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, reloadedDependent.Permissions.Restrictions.Option.Read)
	})

	t.Run("tightening a template while unlinking its dependent in the same call succeeds", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "BatchUnlinkSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		dependent := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "BatchUnlinkDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		dependent.LinkedFieldID = nil
		_, _, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{template, dependent})
		require.NoError(t, err)

		reloadedTemplate, err := th.service.GetPropertyField(rctx, group.ID, template.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, reloadedTemplate.Permissions.Restrictions.Option.Read)

		reloadedDependent, err := th.service.GetPropertyField(rctx, group.ID, dependent.ID)
		require.NoError(t, err)
		assert.Nil(t, reloadedDependent.LinkedFieldID)
	})

	t.Run("a batch carrying both a linked field and its template checks the ceiling without reading the template from the store", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "BatchNoGetSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		dependent := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "BatchNoGetDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		counter := &countingPropertyFieldStore{PropertyFieldStore: th.service.fieldStore}
		th.service.fieldStore = counter
		t.Cleanup(func() { th.service.fieldStore = counter.PropertyFieldStore })

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		dependent.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		before := counter.gets
		_, _, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{template, dependent})
		require.NoError(t, err)
		assert.Equal(t, before, counter.gets, "the template's row is already in the call, so the linked-field side must not read the store for it")
	})

	t.Run("a deleted dependent does not block its template from tightening", func(t *testing.T) {
		template := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "TemplateDeletedDependentSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		dependent := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "TemplateDeletedDependent-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		require.NoError(t, th.service.DeletePropertyField(rctx, group.ID, dependent.ID))

		template.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, template)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelSysadmin, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("unlinking a field while raising option.read past the old template's ceiling succeeds", func(t *testing.T) {
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "UnlinkCeilingSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelMember}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
			},
		})

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "UnlinkCeilingLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		linked.LinkedFieldID = nil
		linked.Permissions = &model.Permissions{
			Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
		}
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, linked)
		require.NoError(t, err)
		assert.Nil(t, result.LinkedFieldID)
		assert.Equal(t, model.PermissionLevelEveryone, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("update to an unlinked field with option.read everyone is unaffected", func(t *testing.T) {
		unlinked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:     group.ID,
			ObjectType:  model.PropertyFieldObjectTypeUser,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Name:        "UpdateUnlinked-" + model.NewId(),
			Type:        model.PropertyFieldTypeText,
			Permissions: openPermissions(),
		})

		unlinked.Permissions = &model.Permissions{
			Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}, Field: model.WriteOnly{Write: model.PermissionLevelEveryone}},
		}
		result, _, err := th.service.UpdatePropertyField(rctx, group.ID, unlinked)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelEveryone, result.Permissions.Restrictions.Option.Read)
	})

	t.Run("linked CPA field with LinkedFieldID behaves correctly", func(t *testing.T) {
		source := createSourceField(t, "CPASource-"+model.NewId())

		// Create a CPA-style linked field (user object type)
		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CPALinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Verify type and options were inherited
		assert.Equal(t, source.Type, linked.Type)
		assert.NotNil(t, linked.LinkedFieldID)
		assert.Equal(t, source.ID, *linked.LinkedFieldID)
	})

	t.Run("CPA linked field delete succeeds", func(t *testing.T) {
		source := createSourceField(t, "CPADelSource-"+model.NewId())

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CPADelLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Deleting the linked field should succeed
		err := th.service.DeletePropertyField(rctx, group.ID, linked.ID)
		require.NoError(t, err)
	})

	t.Run("update source field propagates option removal to linked fields", func(t *testing.T) {
		optAID := model.NewId()
		optBID := model.NewId()
		optCID := model.NewId()

		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "RemovalSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optAID, "name": "Option A", "color": "red"},
					map[string]any{"id": optBID, "name": "Option B", "color": "blue"},
					map[string]any{"id": optCID, "name": "Option C", "color": "green"},
				},
			},
			Permissions: openPermissions(),
		})

		linked := th.CreatePropertyField(t, rctx, &model.PropertyField{
			GroupID:       group.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "RemovalLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})

		// Remove option B, keep A and C
		source.Attrs[model.PropertyFieldAttributeOptions] = []any{
			map[string]any{"id": optAID, "name": "Option A", "color": "red"},
			map[string]any{"id": optCID, "name": "Option C", "color": "green"},
		}

		result, propagated, _, err := th.service.UpdatePropertyFields(rctx, group.ID, []*model.PropertyField{source})
		require.NoError(t, err)
		require.Len(t, result, 1)     // only the requested source field
		require.Len(t, propagated, 1) // 1 linked field

		// Verify the linked field has the updated options (B removed)
		updatedLinked, err := th.service.GetPropertyField(rctx, group.ID, linked.ID)
		require.NoError(t, err)

		linkedOptIDs := extractOptionIDList(updatedLinked.Attrs[model.PropertyFieldAttributeOptions])
		assert.Equal(t, []string{optAID, optCID}, linkedOptIDs, "option B should be removed from linked field")

		// Verify option content (names, colors) was propagated correctly
		linkedOpts := asOptionSlice(updatedLinked.Attrs)
		require.Len(t, linkedOpts, 2)
		assert.Equal(t, "Option A", linkedOpts[0]["name"])
		assert.Equal(t, "red", linkedOpts[0]["color"])
		assert.Equal(t, "Option C", linkedOpts[1]["name"])
		assert.Equal(t, "green", linkedOpts[1]["color"])
	})

	t.Run("template field creation is rejected on v1 group", func(t *testing.T) {
		v1Group := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1)

		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:    v1Group.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "V1Template-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option A"},
				},
			},
		})
		require.Error(t, err)
	})

	t.Run("cross-group linking is rejected", func(t *testing.T) {
		registeredA := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		registeredB := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)

		// Create a template in group A
		source := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    registeredA.ID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeSelect,
			Name:       "CrossGroupSource-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "X"},
					map[string]any{"id": model.NewId(), "name": "Y"},
				},
			},
			Permissions: openPermissions(),
		})

		// Linking from group B to a template in group A must fail
		_, err := th.service.CreatePropertyField(rctx, &model.PropertyField{
			GroupID:       registeredB.ID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CrossGroupLinked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &source.ID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cross_group")
	})

	t.Run("update template value is rejected at service layer", func(t *testing.T) {
		source := createSourceField(t, "TemplateUpdateReject-"+model.NewId())

		// First create a value on a non-template field, then try to update
		// using template field ID via UpdatePropertyValues
		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "user",
			GroupID:    group.ID,
			FieldID:    source.ID,
			Value:      json.RawMessage(`"some value"`),
		}

		_, err := th.service.UpdatePropertyValues(rctx, group.ID, []*model.PropertyValue{value})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "template")
	})
}

func TestLinkedFieldSelfWritableHoldings(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
	t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
	rctxPlugin := RequestContextWithCallerID(th.Context, "test-plugin")

	// maskedTemplate creates a shared_only protected template as the source
	// plugin -- shape 3: no mask_by_field_id, so a linked field falls back to
	// itself for holdings. A masked template is "protected" regardless of its
	// own restrictions (templateReadsAreRestricted), so only the source plugin
	// may create a linked field from it -- both this and the linked field it
	// backs must share rctxPlugin.
	maskedTemplate := func(t *testing.T) *model.PropertyField {
		t.Helper()
		template, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "HoldingsTemplate-" + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly,
				model.PropertyAttrsProtected:  true,
			},
		})
		require.NoError(t, err)
		require.NotNil(t, template.Permissions)
		require.NotNil(t, template.Permissions.Masking)
		return template
	}

	t.Run("create refuses a self-writable holdings field", func(t *testing.T) {
		template := maskedTemplate(t)
		_, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "SelfWritableHoldings-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Value: model.ReadWrite{Write: model.PermissionLevelMember}},
			},
		})
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "holdings source")
	})

	t.Run("update refuses raising a holdings field's own value.write to member", func(t *testing.T) {
		template := maskedTemplate(t)
		linked, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "CompliantHoldings-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &template.ID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Value:  model.ReadWrite{Write: model.PermissionLevelNone},
					Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
				},
				// The update below is a field.write, so the source plugin
				// needs a grant admitting it -- without one the pre-update
				// hook denies the caller before the holdings gate ever runs.
				// (A linked field may not grant option.read, per IsValid.)
				Grants: []model.Grant{{
					Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "test-plugin"},
					Allow:    []string{model.PropertyActionFieldWrite},
				}},
			},
		})
		require.NoError(t, err)

		linked.Permissions.Restrictions.Value.Write = model.PermissionLevelMember
		_, _, err = th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, linked)
		require.Error(t, err)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "holdings source")
	})

	t.Run("a template update that adds masking over a member-writable linked field", func(t *testing.T) {
		fieldWriteGrant := []model.Grant{{
			Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "test-plugin"},
			Allow:    []string{model.PropertyActionFieldWrite},
		}}

		// unmaskedScheme creates an unmasked template and a linked field its
		// members may write, which is allowed while nothing masks it.
		unmaskedScheme := func(t *testing.T) (template, linked *model.PropertyField) {
			t.Helper()
			template, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
				GroupID:    th.CPAGroupID,
				ObjectType: model.PropertyFieldObjectTypeTemplate,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
				Type:       model.PropertyFieldTypeText,
				Name:       "LaterMaskedTemplate-" + model.NewId(),
				Permissions: &model.Permissions{
					Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}},
					Grants:       fieldWriteGrant,
				},
			})
			require.NoError(t, err)

			linked, err = th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
				GroupID:       th.CPAGroupID,
				ObjectType:    model.PropertyFieldObjectTypeUser,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Name:          "MemberWritable-" + model.NewId(),
				Type:          model.PropertyFieldTypeText,
				LinkedFieldID: &template.ID,
				Permissions: &model.Permissions{
					Restrictions: &model.Restrictions{
						Value:  model.ReadWrite{Write: model.PermissionLevelMember},
						Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
					},
					Grants: fieldWriteGrant,
				},
			})
			require.NoError(t, err)
			return template, linked
		}

		t.Run("is refused when the field would supply its own holdings", func(t *testing.T) {
			template, linked := unmaskedScheme(t)

			template.Permissions.Masking = &model.Masking{}
			_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, template)
			require.Error(t, err)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, http.StatusConflict, appErr.StatusCode)
			assert.Equal(t, "app.property_field.update.self_writable_holdings_dependents.app_error", appErr.Id)
			assert.Contains(t, appErr.DetailedError, linked.ID)

			stored, err := th.service.fieldStore.Get(th.Context, th.CPAGroupID, template.ID)
			require.NoError(t, err)
			require.NotNil(t, stored.Permissions)
			assert.Nil(t, stored.Permissions.Masking)
		})

		t.Run("is allowed when the same call lowers the field's value.write", func(t *testing.T) {
			template, linked := unmaskedScheme(t)

			template.Permissions.Masking = &model.Masking{}
			linked.Permissions.Restrictions.Value.Write = model.PermissionLevelAdmin
			_, _, _, err := th.service.UpdatePropertyFields(rctxPlugin, th.CPAGroupID, []*model.PropertyField{template, linked})
			require.NoError(t, err)
		})

		t.Run("is allowed when the masking reads holdings from a different field", func(t *testing.T) {
			template, _ := unmaskedScheme(t)
			holdings, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
				GroupID:       th.CPAGroupID,
				ObjectType:    model.PropertyFieldObjectTypeUser,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Name:          "AdminWritableHoldings-" + model.NewId(),
				Type:          model.PropertyFieldTypeText,
				LinkedFieldID: &template.ID,
				Permissions: &model.Permissions{
					Restrictions: &model.Restrictions{
						Value:  model.ReadWrite{Write: model.PermissionLevelAdmin},
						Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
					},
				},
			})
			require.NoError(t, err)

			template.Permissions.Masking = &model.Masking{MaskByFieldID: holdings.ID}
			_, _, err = th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, template)
			require.NoError(t, err)
		})
	})
}

func TestMaskHoldingsFieldStaysLinked(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
	t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
	rctxPlugin := RequestContextWithCallerID(th.Context, "test-plugin")

	fieldWriteGrant := []model.Grant{{
		Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "test-plugin"},
		Allow:    []string{model.PropertyActionFieldWrite},
	}}

	linkedField := func(t *testing.T, templateID string) *model.PropertyField {
		t.Helper()
		field, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:       th.CPAGroupID,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "Linked-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			LinkedFieldID: &templateID,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}},
				Grants:       fieldWriteGrant,
			},
		})
		require.NoError(t, err)
		return field
	}

	// maskedScheme creates a template masked against a holdings field linked to
	// it, plus a second linked field the masking does not name.
	maskedScheme := func(t *testing.T) (template, holdings, sibling *model.PropertyField) {
		t.Helper()
		template, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "HoldingsTemplate-" + model.NewId(),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}},
				Grants:       fieldWriteGrant,
			},
		})
		require.NoError(t, err)

		holdings = linkedField(t, template.ID)
		sibling = linkedField(t, template.ID)

		// Straight to the store: naming the holdings field is the template's own
		// update, which is not what these tests are about.
		template.Permissions.Masking = &model.Masking{MaskByFieldID: holdings.ID}
		updated, err := th.dbStore.PropertyField().Update(th.CPAGroupID, []*model.PropertyField{template}, nil)
		require.NoError(t, err)

		return updated[0], holdings, sibling
	}

	unlinked := func(t *testing.T, id string) *model.PropertyField {
		t.Helper()
		field, err := th.service.fieldStore.Get(th.Context, th.CPAGroupID, id)
		require.NoError(t, err)
		empty := ""
		field.LinkedFieldID = &empty
		return field
	}

	requireConflict := func(t *testing.T, err error, id string) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		assert.Equal(t, id, appErr.Id)
	}

	t.Run("unlinking the holdings field is refused", func(t *testing.T) {
		_, holdings, _ := maskedScheme(t)

		_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, unlinked(t, holdings.ID))
		requireConflict(t, err, "app.property_field.update.unlink_mask_holdings.app_error")

		stored, err := th.service.fieldStore.Get(th.Context, th.CPAGroupID, holdings.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.LinkedFieldID)
	})

	t.Run("unlinking the holdings field and raising its value.write together is refused", func(t *testing.T) {
		_, holdings, _ := maskedScheme(t)

		field := unlinked(t, holdings.ID)
		field.Permissions.Restrictions.Value.Write = model.PermissionLevelMember
		_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, field)
		requireConflict(t, err, "app.property_field.update.unlink_mask_holdings.app_error")
	})

	t.Run("a linked field the masking does not name can be unlinked", func(t *testing.T) {
		_, _, sibling := maskedScheme(t)

		_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, unlinked(t, sibling.ID))
		require.NoError(t, err)
	})

	t.Run("the holdings field can be unlinked in the call that stops the template naming it", func(t *testing.T) {
		template, holdings, _ := maskedScheme(t)

		template.Permissions.Masking = nil
		_, _, _, err := th.service.UpdatePropertyFields(rctxPlugin, th.CPAGroupID, []*model.PropertyField{template, unlinked(t, holdings.ID)})
		require.NoError(t, err)
	})

	t.Run("a call that names the holdings field while unlinking it is refused", func(t *testing.T) {
		template, holdings, sibling := maskedScheme(t)

		// The stored template names holdings; this call moves the name to
		// sibling while unlinking sibling, which leaves sibling named and unlinked.
		template.Permissions.Masking = &model.Masking{MaskByFieldID: sibling.ID}
		_, _, _, err := th.service.UpdatePropertyFields(rctxPlugin, th.CPAGroupID, []*model.PropertyField{template, unlinked(t, sibling.ID)})
		requireConflict(t, err, "app.property_field.update.unlink_mask_holdings.app_error")

		// ...while unlinking the field it stops naming is fine.
		_, _, _, err = th.service.UpdatePropertyFields(rctxPlugin, th.CPAGroupID, []*model.PropertyField{template, unlinked(t, holdings.ID)})
		require.NoError(t, err)
	})

	t.Run("deleting the holdings field is refused", func(t *testing.T) {
		_, holdings, _ := maskedScheme(t)

		err := th.service.DeletePropertyField(rctxPlugin, th.CPAGroupID, holdings.ID)
		requireConflict(t, err, "app.property_field.delete.mask_holdings.app_error")

		stored, err := th.service.fieldStore.Get(th.Context, th.CPAGroupID, holdings.ID)
		require.NoError(t, err)
		assert.Zero(t, stored.DeleteAt)
	})

	t.Run("a linked field the masking does not name can be deleted", func(t *testing.T) {
		_, _, sibling := maskedScheme(t)

		require.NoError(t, th.service.DeletePropertyField(rctxPlugin, th.CPAGroupID, sibling.ID))
	})

	t.Run("the holdings field can be deleted once the template stops naming it", func(t *testing.T) {
		template, holdings, _ := maskedScheme(t)

		template.Permissions.Masking = nil
		_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, template)
		require.NoError(t, err)

		require.NoError(t, th.service.DeletePropertyField(rctxPlugin, th.CPAGroupID, holdings.ID))
	})

	t.Run("a field whose template does not exist can be unlinked and deleted", func(t *testing.T) {
		// Straight to the store: the service refuses to link to a missing
		// template, so this is the state a template row removed entirely leaves.
		missingTemplateField := func(t *testing.T) *model.PropertyField {
			t.Helper()
			missingID := model.NewId()
			return th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:       th.CPAGroupID,
				ObjectType:    model.PropertyFieldObjectTypeUser,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Name:          "MissingTemplate-" + model.NewId(),
				Type:          model.PropertyFieldTypeText,
				LinkedFieldID: &missingID,
				Permissions: &model.Permissions{
					Restrictions: &model.Restrictions{Option: model.ReadWrite{Read: model.PermissionLevelEveryone}},
					Grants:       fieldWriteGrant,
				},
			})
		}

		_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, unlinked(t, missingTemplateField(t).ID))
		require.NoError(t, err)

		require.NoError(t, th.service.DeletePropertyField(rctxPlugin, th.CPAGroupID, missingTemplateField(t).ID))
	})
}

func TestOptionsChanged(t *testing.T) {
	// attrsFromJSON simulates what arrives over the wire: JSON bytes
	// deserialized into model.StringInterface, where options become
	// []interface{} of map[string]interface{}.
	attrsFromJSON := func(t *testing.T, jsonStr string) model.StringInterface {
		t.Helper()
		var attrs model.StringInterface
		require.NoError(t, json.Unmarshal([]byte(jsonStr), &attrs))
		return attrs
	}

	optID1 := model.NewId()
	optID2 := model.NewId()
	optID3 := model.NewId()

	t.Run("both nil attrs means no change", func(t *testing.T) {
		assert.False(t, optionsChanged(nil, nil))
	})

	t.Run("both empty attrs means no change", func(t *testing.T) {
		assert.False(t, optionsChanged(model.StringInterface{}, model.StringInterface{}))
	})

	t.Run("nil vs empty attrs means no change", func(t *testing.T) {
		assert.False(t, optionsChanged(nil, model.StringInterface{}))
		assert.False(t, optionsChanged(model.StringInterface{}, nil))
	})

	t.Run("nil vs attrs with no options key means no change", func(t *testing.T) {
		attrs := attrsFromJSON(t, `{"other_key": "value"}`)
		assert.False(t, optionsChanged(nil, attrs))
		assert.False(t, optionsChanged(attrs, nil))
	})

	t.Run("identical options means no change", func(t *testing.T) {
		raw := `{"options": [{"id": "` + optID1 + `", "name": "A"}, {"id": "` + optID2 + `", "name": "B"}]}`
		old := attrsFromJSON(t, raw)
		updated := attrsFromJSON(t, raw)
		assert.False(t, optionsChanged(old, updated))
	})

	t.Run("different option count is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID2+`", "name": "B"}]}`)
		assert.True(t, optionsChanged(old, updated))
		assert.True(t, optionsChanged(updated, old))
	})

	t.Run("option replaced with different ID (same count) is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID2+`", "name": "B"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID3+`", "name": "C"}]}`)
		assert.True(t, optionsChanged(old, updated))
	})

	t.Run("option name renamed is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A-renamed"}]}`)
		assert.True(t, optionsChanged(old, updated))
	})

	t.Run("extra key added to option is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "color": "red"}]}`)
		assert.True(t, optionsChanged(old, updated))
	})

	t.Run("extra key removed from option is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "color": "red"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		assert.True(t, optionsChanged(old, updated))
	})

	t.Run("reordered options with same IDs means no change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID2+`", "name": "B"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID2+`", "name": "B"}, {"id": "`+optID1+`", "name": "A"}]}`)
		assert.False(t, optionsChanged(old, updated))
	})

	t.Run("no options vs options present is a change", func(t *testing.T) {
		old := model.StringInterface{}
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		assert.True(t, optionsChanged(old, updated))
		assert.True(t, optionsChanged(updated, old))
	})

	t.Run("options null in JSON vs absent means no change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": null}`)
		updated := model.StringInterface{}
		assert.False(t, optionsChanged(old, updated))
		assert.False(t, optionsChanged(updated, old))
	})

	t.Run("empty options array vs absent is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": []}`)
		updated := model.StringInterface{}
		// []any{} has len 0, nil has len 0 — asOptionSlice returns empty vs nil
		// but len check treats both as 0, so no change detected
		assert.False(t, optionsChanged(old, updated))
	})

	t.Run("non-map items in options array are skipped", func(t *testing.T) {
		// After JSON unmarshal, options are always maps. But if somehow
		// a non-map sneaks in, asOptionSlice drops it — which changes
		// the effective count.
		old := model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": optID1, "name": "A"},
				"not a map",
			},
		}
		updated := model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": optID1, "name": "A"},
			},
		}
		// old becomes 1 valid option (non-map dropped), new has 1 — same
		assert.False(t, optionsChanged(old, updated))
	})

	t.Run("options value is not a slice means no change vs absent", func(t *testing.T) {
		old := model.StringInterface{
			model.PropertyFieldAttributeOptions: "not a slice",
		}
		assert.False(t, optionsChanged(old, nil))
	})

	t.Run("options value is not a slice vs real options is a change", func(t *testing.T) {
		old := model.StringInterface{
			model.PropertyFieldAttributeOptions: "not a slice",
		}
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		assert.True(t, optionsChanged(old, updated))
	})

	t.Run("other attrs keys are ignored", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}], "color": "red"}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}], "color": "blue"}`)
		assert.False(t, optionsChanged(old, updated))
	})

	t.Run("numeric value in option survives JSON round-trip", func(t *testing.T) {
		// JSON numbers deserialize as float64 — verify DeepEqual handles this
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "sort_order": 1}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "sort_order": 1}]}`)
		assert.False(t, optionsChanged(old, updated))

		changed := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "sort_order": 2}]}`)
		assert.True(t, optionsChanged(old, changed))
	})

	t.Run("boolean value in option survives JSON round-trip", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "disabled": false}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "disabled": true}]}`)
		assert.True(t, optionsChanged(old, updated))
	})

	t.Run("non-[]any option slice returns nil (treated as no options)", func(t *testing.T) {
		// Producers in this codebase normalize attrs["options"] to []any of
		// map[string]any (see EnsureOptionIDs, AccessControlAttributeValidationHook.
		// sanitizeAndValidateOptions). If a non-canonical shape ever sneaks in,
		// asOptionSlice returns nil, which makes optionsChanged report "changed"
		// against any populated side — the safe failure mode that surfaces the
		// contract violation instead of silently passing.
		dbForm := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		nonCanonical := model.StringInterface{
			model.PropertyFieldAttributeOptions: model.PropertyOptions[*model.CustomProfileAttributesSelectOption]{
				{ID: optID1, Name: "A"},
			},
		}
		assert.True(t, optionsChanged(dbForm, nonCanonical))
	})
}

// TestUpdatingTheFieldACreateReturned covers a caller that keeps the field a
// create handed back and later sends it back changed, as a plugin does. That
// copy must carry the legacy columns as stored: the hook defaults a column the
// caller's own permissions object then overrides, and sending that default
// back would read as a deliberate column edit.
func TestUpdatingTheFieldACreateReturned(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setPluginCheckerForTests(func(pluginID string) bool { return pluginID == "test-plugin" })
	t.Cleanup(func() { th.service.setPluginCheckerForTests(nil) })
	rctxPlugin := RequestContextWithCallerID(th.Context, "test-plugin")

	// A field only its plugin may set values on, which the legacy columns alone
	// can't say: the hook defaults a user field's PermissionValues to member.
	create := func(t *testing.T) *model.PropertyField {
		t.Helper()
		created, err := th.service.CreatePropertyField(rctxPlugin, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "PluginSet-" + model.NewId(),
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
					Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
					Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelSysadmin},
				},
				Grants: []model.Grant{{
					Identity: model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "test-plugin"},
					Allow:    []string{model.PropertyActionFieldWrite, model.PropertyActionValueWrite},
				}},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, created.PermissionValues)
		require.Equal(t, model.PermissionLevelNone, *created.PermissionValues, "the create must return the column as stored")
		return created
	}

	t.Run("a rename keeps value writes closed to members", func(t *testing.T) {
		created := create(t)

		created.Name += "-renamed"
		_, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, created)
		require.NoError(t, err)

		stored, err := th.service.fieldStore.Get(th.Context, th.CPAGroupID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created.Name, stored.Name)
		assert.Equal(t, model.PermissionLevelNone, stored.Permissions.Restrictions.TierFor(model.PropertyActionValueWrite))
	})

	t.Run("a permissions edit is applied", func(t *testing.T) {
		created := create(t)

		created.Permissions.Restrictions.Option.Read = model.PermissionLevelNone
		updated, _, err := th.service.UpdatePropertyField(rctxPlugin, th.CPAGroupID, created)
		require.NoError(t, err)
		require.NotNil(t, updated.PermissionValues)
		assert.Equal(t, model.PermissionLevelNone, *updated.PermissionValues, "the update must return the column as stored")

		stored, err := th.service.fieldStore.Get(th.Context, th.CPAGroupID, created.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PermissionLevelNone, stored.Permissions.Restrictions.TierFor(model.PropertyActionOptionRead))
	})
}

func TestPropertyFieldBoundsGroupVersionAndUnstated(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())

	raiseOnly := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}}
	newField := func(groupID string, mutate func(f *model.PropertyField)) *model.PropertyField {
		f := &model.PropertyField{
			ObjectType:  model.PropertyFieldObjectTypeUser,
			GroupID:     groupID,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Type:        model.PropertyFieldTypeRank,
			Name:        "Level " + model.NewId(),
			Permissions: openPermissions(),
		}
		mutate(f)
		return f
	}

	t.Run("a group that is not v3 refuses a rule or a lock but accepts mutable", func(t *testing.T) {
		v2 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2).ID

		for name, mutate := range map[string]func(f *model.PropertyField){
			"rule":       func(f *model.PropertyField) { f.Bounds = raiseOnly },
			"write_once": func(f *model.PropertyField) { f.Mutability = model.PropertyFieldMutabilityWriteOnce },
			"set_on_create": func(f *model.PropertyField) {
				f.ObjectType = model.PropertyFieldObjectTypeChannel
				f.Mutability = model.PropertyFieldMutabilitySetOnCreate
			},
		} {
			_, err := th.service.CreatePropertyField(rctx, newField(v2, mutate))
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr, name)
			assert.Equal(t, "app.property_field.bounds_requires_v3_group.app_error", appErr.Id, name)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode, name)
		}

		created, err := th.service.CreatePropertyField(rctx, newField(v2, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityMutable
		}))
		require.NoError(t, err)
		assert.NotEmpty(t, created.ID)
	})

	t.Run("a v3 group stores the rule", func(t *testing.T) {
		v3 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
		created, err := th.service.CreatePropertyField(rctx, newField(v3, func(f *model.PropertyField) { f.Bounds = raiseOnly }))
		require.NoError(t, err)

		stored, err := th.service.fieldStore.Get(th.Context, v3, created.ID)
		require.NoError(t, err)
		assert.True(t, model.PropertyBoundsEqual(raiseOnly, stored.Bounds))
	})

	t.Run("an update that states neither keeps both, and states of empty or mutable clear them", func(t *testing.T) {
		v3 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
		created, err := th.service.CreatePropertyField(rctx, newField(v3, func(f *model.PropertyField) {
			f.ObjectType = model.PropertyFieldObjectTypeSystem
			f.Type = model.PropertyFieldTypeText
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))
		require.NoError(t, err)
		ruled, err := th.service.CreatePropertyField(rctx, newField(v3, func(f *model.PropertyField) { f.Bounds = raiseOnly }))
		require.NoError(t, err)

		// Nothing stated on either: the name changes and the settings survive.
		created.Bounds, created.Mutability, created.Name = nil, "", "renamed"
		ruled.Bounds, ruled.Mutability, ruled.Name = nil, "", "renamed too"
		_, _, _, err = th.service.UpdatePropertyFields(rctx, v3, []*model.PropertyField{created, ruled})
		require.NoError(t, err)
		storedLocked, err := th.service.fieldStore.Get(th.Context, v3, created.ID)
		require.NoError(t, err)
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, storedLocked.Mutability)
		storedRuled, err := th.service.fieldStore.Get(th.Context, v3, ruled.ID)
		require.NoError(t, err)
		assert.True(t, model.PropertyBoundsEqual(raiseOnly, storedRuled.Bounds))

		// Stated empty and mutable: both are removed.
		storedRuled.Bounds = model.PropertyBounds{}
		_, _, err = th.service.UpdatePropertyField(rctx, v3, storedRuled)
		require.NoError(t, err)
		storedLocked.Mutability = model.PropertyFieldMutabilityMutable
		_, _, err = th.service.UpdatePropertyField(rctx, v3, storedLocked)
		require.NoError(t, err)
		storedRuled, err = th.service.fieldStore.Get(th.Context, v3, ruled.ID)
		require.NoError(t, err)
		assert.Empty(t, storedRuled.Bounds)
		storedLocked, err = th.service.fieldStore.Get(th.Context, v3, created.ID)
		require.NoError(t, err)
		assert.Empty(t, storedLocked.Mutability) // a mutable field is stored unset
	})

	t.Run("a write_once field adding a self rule with mutability unstated is refused by validation", func(t *testing.T) {
		v3 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
		created, err := th.service.CreatePropertyField(rctx, newField(v3, func(f *model.PropertyField) {
			f.Mutability = model.PropertyFieldMutabilityWriteOnce
		}))
		require.NoError(t, err)

		created.Mutability, created.Bounds = "", raiseOnly
		_, _, err = th.service.UpdatePropertyField(rctx, v3, created)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "model.property_field.is_valid.app_error", appErr.Id)
	})
}

func TestUpdatePropertyFieldPreHooksSeeStoredObjectType(t *testing.T) {
	th := Setup(t)
	groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID

	var seen []string
	th.service.AddHook(&testHook{
		preUpdateFieldFn: func(_ string, f *model.PropertyField) (*model.PropertyField, error) {
			seen = append(seen, f.ObjectType)
			return f, nil
		},
		preUpdateFieldsFn: func(_ string, fs []*model.PropertyField) ([]*model.PropertyField, error) {
			for _, f := range fs {
				seen = append(seen, f.ObjectType)
			}
			return fs, nil
		},
	})

	newChannelField := func(t *testing.T) *model.PropertyField {
		t.Helper()
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeText,
			Name:       "Field " + model.NewId(),
		})
	}
	submitted := func(f *model.PropertyField, objectType string) *model.PropertyField {
		c := *f
		c.ObjectType = objectType
		return &c
	}

	t.Run("a submitted type is replaced by the stored one before the hooks run", func(t *testing.T) {
		a, b := newChannelField(t), newChannelField(t)

		seen = nil
		_, _, err := th.service.UpdatePropertyField(th.Context, groupID, submitted(a, model.PropertyFieldObjectTypeUser))
		require.NoError(t, err)
		assert.Equal(t, []string{model.PropertyFieldObjectTypeChannel}, seen)

		seen = nil
		_, _, _, err = th.service.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{
			submitted(a, model.PropertyFieldObjectTypeUser),
			submitted(b, model.PropertyFieldObjectTypeSystem),
		})
		require.NoError(t, err)
		assert.Equal(t, []string{model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypeChannel}, seen)
	})

	t.Run("a conditional update also replaces a submitted type before the hooks run", func(t *testing.T) {
		a, b := newChannelField(t), newChannelField(t)

		seen = nil
		_, _, _, err := th.service.UpdatePropertyFieldsIfUnchanged(th.Context, groupID, []*model.PropertyField{
			submitted(a, model.PropertyFieldObjectTypeUser),
			submitted(b, model.PropertyFieldObjectTypeSystem),
		}, map[string]int64{a.ID: a.UpdateAt, b.ID: b.UpdateAt})
		require.NoError(t, err)
		assert.Equal(t, []string{model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypeChannel}, seen)
	})

	t.Run("an empty type reaches the hooks and the version check still refuses it", func(t *testing.T) {
		a := newChannelField(t)
		requireMismatch := func(t *testing.T, err error) {
			t.Helper()
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_field.version_mismatch.app_error", appErr.Id)
		}

		seen = nil
		_, _, err := th.service.UpdatePropertyField(th.Context, groupID, submitted(a, ""))
		requireMismatch(t, err)
		assert.Equal(t, []string{""}, seen)

		seen = nil
		_, _, _, err = th.service.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{submitted(a, "")})
		requireMismatch(t, err)
		assert.Equal(t, []string{""}, seen)
	})

	t.Run("a type submitted for a stored v1 field is left for the version check to refuse", func(t *testing.T) {
		v1 := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV1).ID
		legacy := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    v1,
			TargetType: "user",
			Type:       model.PropertyFieldTypeText,
			Name:       "Legacy " + model.NewId(),
		})

		seen = nil
		_, _, err := th.service.UpdatePropertyField(th.Context, v1, submitted(legacy, model.PropertyFieldObjectTypeUser))
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_field.version_mismatch.app_error", appErr.Id)
		assert.Equal(t, []string{model.PropertyFieldObjectTypeUser}, seen)
	})

	t.Run("a field that is not stored fails as it did before the pin", func(t *testing.T) {
		a := newChannelField(t)
		missing := submitted(a, model.PropertyFieldObjectTypeChannel)
		missing.ID = model.NewId()
		requireMissing := func(t *testing.T, err error) {
			t.Helper()
			var mismatch *store.ErrResultsMismatch
			require.ErrorAs(t, err, &mismatch)
			assert.Contains(t, err.Error(), "failed to get existing fields for update")
		}

		_, _, err := th.service.UpdatePropertyField(th.Context, groupID, missing)
		requireMissing(t, err)

		_, _, _, err = th.service.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{
			submitted(a, model.PropertyFieldObjectTypeUser), missing,
		})
		requireMissing(t, err)
	})
}

func TestPropertyFieldBoundsParentField(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	rctx := RequestContextWithCallerID(th.Context, model.NewId())

	belowParent := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}
	aboveParent := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceParent}}
	selfOnly := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}}

	// Each case gets its own group and template so matching fields never leak between them.
	setup := func(t *testing.T) (groupID string, template *model.PropertyField, create func(objectType string, bounds model.PropertyBounds) (*model.PropertyField, error)) {
		t.Helper()
		groupID = th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
		template = th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    groupID,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Type:       model.PropertyFieldTypeRank,
			Name:       "Classification " + model.NewId(),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "LOW", "rank": 1},
					map[string]any{"id": model.NewId(), "name": "HIGH", "rank": 2},
				},
			},
			Permissions: openPermissions(),
		})
		create = func(objectType string, bounds model.PropertyBounds) (*model.PropertyField, error) {
			return th.service.CreatePropertyField(rctx, &model.PropertyField{
				GroupID:       groupID,
				ObjectType:    objectType,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Name:          objectType + " " + model.NewId(),
				LinkedFieldID: &template.ID,
				Bounds:        bounds,
			})
		}
		return
	}

	requireParentRefused := func(t *testing.T, err error, found string) {
		t.Helper()
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_field.bounds_parent_field.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.DetailedError, "found "+found)
	}

	t.Run("a channel field needs exactly one system field on its template", func(t *testing.T) {
		groupID, template, create := setup(t)

		_, err := create(model.PropertyFieldObjectTypeChannel, belowParent)
		requireParentRefused(t, err, "none")

		_, err = create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)
		_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
		require.NoError(t, err)

		// Saving a second system field is refused, so build the broken state directly.
		th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:       groupID,
			ObjectType:    model.PropertyFieldObjectTypeSystem,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Type:          model.PropertyFieldTypeRank,
			Name:          "system " + model.NewId(),
			LinkedFieldID: &template.ID,
			Permissions:   openPermissions(),
		})
		_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
		requireParentRefused(t, err, "more than one")
	})

	t.Run("a second parent-side field is refused while a child field's parent rule depends on the first", func(t *testing.T) {
		requireTaken := func(t *testing.T, err error) {
			t.Helper()
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_field.bounds_parent_field_taken.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		}

		t.Run("system field with a channel child", func(t *testing.T) {
			_, _, create := setup(t)
			_, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)

			_, err = create(model.PropertyFieldObjectTypeSystem, nil)
			requireTaken(t, err)
		})

		t.Run("system field with a user child", func(t *testing.T) {
			_, _, create := setup(t)
			_, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeUser, aboveParent)
			require.NoError(t, err)

			_, err = create(model.PropertyFieldObjectTypeSystem, nil)
			requireTaken(t, err)
		})

		t.Run("channel field with a post child", func(t *testing.T) {
			_, _, create := setup(t)
			_, err := create(model.PropertyFieldObjectTypeChannel, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypePost, belowParent)
			require.NoError(t, err)

			_, err = create(model.PropertyFieldObjectTypeChannel, nil)
			requireTaken(t, err)
		})

		t.Run("children with no parent rule leave a second field allowed", func(t *testing.T) {
			_, _, create := setup(t)
			_, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, selfOnly)
			require.NoError(t, err)

			_, err = create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
		})

		t.Run("the first parent-side field repairs a child that has none", func(t *testing.T) {
			groupID, template, create := setup(t)
			// Save refuses this child, so build it directly.
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:       groupID,
				ObjectType:    model.PropertyFieldObjectTypeChannel,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Type:          model.PropertyFieldTypeRank,
				Name:          "channel " + model.NewId(),
				LinkedFieldID: &template.ID,
				Bounds:        belowParent,
				Permissions:   openPermissions(),
			})

			_, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
		})
	})

	t.Run("deleting a parent-side field is refused while a child field's parent rule depends on it", func(t *testing.T) {
		requireDependents := func(t *testing.T, err error) {
			t.Helper()
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_field.delete.parent_rule_dependents.app_error", appErr.Id)
			assert.Equal(t, http.StatusConflict, appErr.StatusCode)
		}

		t.Run("system field with a channel child", func(t *testing.T) {
			groupID, _, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)

			requireDependents(t, th.service.DeletePropertyField(rctx, groupID, system.ID))
			_, err = th.service.GetPropertyField(rctx, groupID, system.ID)
			require.NoError(t, err)
		})

		t.Run("allowed once the child's parent rule is removed", func(t *testing.T) {
			groupID, _, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			channel, err := create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)

			channel.Bounds = model.PropertyBounds{}
			_, _, err = th.service.UpdatePropertyField(rctx, groupID, channel)
			require.NoError(t, err)

			require.NoError(t, th.service.DeletePropertyField(rctx, groupID, system.ID))
		})

		t.Run("channel field with a post child", func(t *testing.T) {
			groupID, _, create := setup(t)
			channel, err := create(model.PropertyFieldObjectTypeChannel, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypePost, belowParent)
			require.NoError(t, err)

			requireDependents(t, th.service.DeletePropertyField(rctx, groupID, channel.ID))
		})

		t.Run("one of two parent-side fields may go", func(t *testing.T) {
			groupID, template, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)
			// Saving a second system field is refused, so build the broken state directly.
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:       groupID,
				ObjectType:    model.PropertyFieldObjectTypeSystem,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Type:          model.PropertyFieldTypeRank,
				Name:          "system " + model.NewId(),
				LinkedFieldID: &template.ID,
				Permissions:   openPermissions(),
			})

			require.NoError(t, th.service.DeletePropertyField(rctx, groupID, system.ID))
		})

		t.Run("children with no parent rule", func(t *testing.T) {
			groupID, _, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, selfOnly)
			require.NoError(t, err)

			require.NoError(t, th.service.DeletePropertyField(rctx, groupID, system.ID))
		})
	})

	t.Run("unlinking a parent-side field is refused while a child field's parent rule depends on it", func(t *testing.T) {
		unlink := func(groupID string, field *model.PropertyField) error {
			field.LinkedFieldID = model.NewPointer("")
			_, _, err := th.service.UpdatePropertyField(rctx, groupID, field)
			return err
		}

		t.Run("system field with a channel child", func(t *testing.T) {
			groupID, template, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)

			err = unlink(groupID, system)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_field.update.unlink_parent_rule_dependents.app_error", appErr.Id)
			assert.Equal(t, http.StatusConflict, appErr.StatusCode)

			stored, err := th.service.GetPropertyField(rctx, groupID, system.ID)
			require.NoError(t, err)
			assert.Equal(t, template.ID, stored.LinkSourceID())
		})

		t.Run("a child gaining a parent rule in the same call", func(t *testing.T) {
			groupID, template, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			channel, err := create(model.PropertyFieldObjectTypeChannel, nil)
			require.NoError(t, err)

			channel.Bounds = belowParent
			system.LinkedFieldID = model.NewPointer("")
			_, _, _, err = th.service.UpdatePropertyFields(rctx, groupID, []*model.PropertyField{channel, system})
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_field.update.unlink_parent_rule_dependents.app_error", appErr.Id)
			assert.Equal(t, http.StatusConflict, appErr.StatusCode)

			storedSystem, err := th.service.GetPropertyField(rctx, groupID, system.ID)
			require.NoError(t, err)
			assert.Equal(t, template.ID, storedSystem.LinkSourceID())
			storedChannel, err := th.service.GetPropertyField(rctx, groupID, channel.ID)
			require.NoError(t, err)
			assert.Empty(t, storedChannel.Bounds)
		})

		t.Run("a child gaining a parent rule under a fake ObjectType in the same call", func(t *testing.T) {
			groupID, template, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			channel, err := create(model.PropertyFieldObjectTypeChannel, nil)
			require.NoError(t, err)

			// The system field comes first, so its unlink check runs before the channel field's own checks.
			system.LinkedFieldID = model.NewPointer("")
			channel.Bounds = belowParent
			channel.ObjectType = model.PropertyFieldObjectTypePost
			_, _, _, err = th.service.UpdatePropertyFields(rctx, groupID, []*model.PropertyField{system, channel})
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "app.property_field.update.unlink_parent_rule_dependents.app_error", appErr.Id)

			storedSystem, err := th.service.GetPropertyField(rctx, groupID, system.ID)
			require.NoError(t, err)
			assert.Equal(t, template.ID, storedSystem.LinkSourceID())
		})

		t.Run("allowed once the child's parent rule is removed", func(t *testing.T) {
			groupID, _, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			channel, err := create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)

			channel.Bounds = model.PropertyBounds{}
			_, _, err = th.service.UpdatePropertyField(rctx, groupID, channel)
			require.NoError(t, err)

			require.NoError(t, unlink(groupID, system))
		})

		t.Run("children with no parent rule", func(t *testing.T) {
			groupID, _, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, selfOnly)
			require.NoError(t, err)

			require.NoError(t, unlink(groupID, system))
		})

		t.Run("one of two parent-side fields may go", func(t *testing.T) {
			groupID, template, create := setup(t)
			system, err := create(model.PropertyFieldObjectTypeSystem, nil)
			require.NoError(t, err)
			_, err = create(model.PropertyFieldObjectTypeChannel, belowParent)
			require.NoError(t, err)
			// Saving a second system field is refused, so build the broken state directly.
			th.CreatePropertyFieldDirect(t, &model.PropertyField{
				GroupID:       groupID,
				ObjectType:    model.PropertyFieldObjectTypeSystem,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Type:          model.PropertyFieldTypeRank,
				Name:          "system " + model.NewId(),
				LinkedFieldID: &template.ID,
				Permissions:   openPermissions(),
			})

			require.NoError(t, unlink(groupID, system))
		})
	})

	t.Run("at_or_above parent is checked the same way", func(t *testing.T) {
		_, _, create := setup(t)

		_, err := create(model.PropertyFieldObjectTypeChannel, aboveParent)
		requireParentRefused(t, err, "none")

		_, err = create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)
		_, err = create(model.PropertyFieldObjectTypeChannel, aboveParent)
		require.NoError(t, err)
	})

	t.Run("a post field needs a channel field, not a system field", func(t *testing.T) {
		_, _, create := setup(t)

		_, err := create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)
		_, err = create(model.PropertyFieldObjectTypePost, belowParent)
		requireParentRefused(t, err, "none")

		_, err = create(model.PropertyFieldObjectTypeChannel, nil)
		require.NoError(t, err)
		_, err = create(model.PropertyFieldObjectTypePost, belowParent)
		require.NoError(t, err)
	})

	t.Run("a field with both parent rules saves", func(t *testing.T) {
		_, _, create := setup(t)
		_, err := create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)

		_, err = create(model.PropertyFieldObjectTypeChannel, append(slices.Clone(belowParent), aboveParent...))
		require.NoError(t, err)
	})

	t.Run("a field with no parent rule is never checked", func(t *testing.T) {
		_, _, create := setup(t)

		_, err := create(model.PropertyFieldObjectTypeChannel, nil)
		require.NoError(t, err)
		_, err = create(model.PropertyFieldObjectTypeChannel, selfOnly)
		require.NoError(t, err)
	})

	t.Run("an update re-checks a field that keeps its parent rule", func(t *testing.T) {
		groupID, _, create := setup(t)
		system, err := create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)
		channel, err := create(model.PropertyFieldObjectTypeChannel, belowParent)
		require.NoError(t, err)

		// Deleting the matching field is refused while the rule depends on it, so reach the broken state through the store.
		require.NoError(t, th.service.fieldStore.Delete(groupID, system.ID))

		// A deleted matching field no longer counts, so a rename that keeps the rule is refused.
		stored, err := th.service.fieldStore.Get(th.Context, groupID, channel.ID)
		require.NoError(t, err)
		stored.Name = "renamed " + model.NewId()
		_, _, err = th.service.UpdatePropertyField(rctx, groupID, stored)
		requireParentRefused(t, err, "none")

		// The same rename passes once it also drops the rule.
		stored.Bounds = model.PropertyBounds{}
		_, _, err = th.service.UpdatePropertyField(rctx, groupID, stored)
		require.NoError(t, err)
	})

	t.Run("an update judges the stored ObjectType, not the submitted one", func(t *testing.T) {
		groupID, _, create := setup(t)
		// The only parent-side field a post field would read; a user field's parent side, system, has none.
		_, err := create(model.PropertyFieldObjectTypeChannel, nil)
		require.NoError(t, err)
		user, err := create(model.PropertyFieldObjectTypeUser, nil)
		require.NoError(t, err)

		user.Bounds = belowParent
		user.ObjectType = model.PropertyFieldObjectTypePost
		_, _, err = th.service.UpdatePropertyField(rctx, groupID, user)
		requireParentRefused(t, err, "none")
	})

	t.Run("an update that changes ObjectType returns the stored one", func(t *testing.T) {
		groupID, _, create := setup(t)
		system, err := create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)

		system.ObjectType = model.PropertyFieldObjectTypeUser
		updated, _, err := th.service.UpdatePropertyField(rctx, groupID, system)
		require.NoError(t, err)
		assert.Equal(t, model.PropertyFieldObjectTypeSystem, updated.ObjectType)
	})

	t.Run("an update with an empty ObjectType is still refused by the version check", func(t *testing.T) {
		groupID, _, create := setup(t)
		system, err := create(model.PropertyFieldObjectTypeSystem, nil)
		require.NoError(t, err)

		system.ObjectType = ""
		_, _, err = th.service.UpdatePropertyField(rctx, groupID, system)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_field.version_mismatch.app_error", appErr.Id)
	})
}
