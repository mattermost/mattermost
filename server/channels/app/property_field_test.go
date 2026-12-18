// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// registerTestPropertyGroup creates a fresh, unmanaged PSAv2 property group
// for tests that exercise generic PropertyField CRUD.
func registerTestPropertyGroup(tb testing.TB, th *TestHelper) string {
	tb.Helper()
	group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{
		Name:    "test_" + model.NewId(),
		Version: model.PropertyGroupVersionV2,
	})
	require.Nil(tb, appErr)
	return group.ID
}

func TestCreatePropertyField(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should create a non-protected field without bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Non-Protected Field",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		assert.NotEmpty(t, created.ID)
		assert.Equal(t, "Non-Protected Field", created.Name)
		assert.False(t, created.Protected)
	})

	t.Run("should reject creating protected field without bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Field No Bypass",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
		assert.Equal(t, "app.property_field.create.protected.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("should allow creating protected field with bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Field With Bypass",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.Nil(t, appErr)
		assert.NotEmpty(t, created.ID)
		assert.Equal(t, "Protected Field With Bypass", created.Name)
		assert.True(t, created.Protected)
	})

	t.Run("legacy keys round trip via projection with no store columns behind them", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Legacy Stored Untouched",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.Nil(t, appErr)
		require.NotEmpty(t, created.ID)

		fetched, appErr := th.App.GetPropertyField(th.Context, groupID, created.ID)
		require.Nil(t, appErr)
		shaped := th.App.ShapePropertyFieldsForCaller(th.Context, model.Session{}, []*model.PropertyField{fetched}, false)
		require.Len(t, shaped, 1)
		assert.True(t, shaped[0].Protected)
		require.NotNil(t, shaped[0].PermissionField)
		assert.Equal(t, model.PermissionLevelNone, *shaped[0].PermissionField)
		require.NotNil(t, shaped[0].PermissionValues)
		assert.Equal(t, model.PermissionLevelMember, *shaped[0].PermissionValues)
		require.NotNil(t, shaped[0].PermissionOptions)
		assert.Equal(t, model.PermissionLevelSysadmin, *shaped[0].PermissionOptions)
	})

	t.Run("should reject creating an invalid protected field even with bypass", func(t *testing.T) {
		// Protected field without permissions (validation requires permissions.field = "none")
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Invalid Protected Field",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Protected:  true,
			// Missing Permissions - validation should fail
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
	})

	t.Run("should reject creating protected field with wrong permission level even with bypass", func(t *testing.T) {
		// Protected field with permissions.field != "none" (validation should fail)
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Invalid Protected Field Permissions",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelSysadmin), // Should be "none" for protected fields
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
	})
}

func TestUpdatePropertyField(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should update a non-protected field without bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Field to Update",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		created.Name = "Updated Field Name"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, "Updated Field Name", updated.Name)
	})

	t.Run("should reject updating protected field without bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Field to Update",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.Nil(t, appErr)

		created.Name = "Attempted Update"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.protected.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	t.Run("should allow updating protected field with bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Field Bypass Update",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.Nil(t, appErr)

		created.Name = "Successfully Updated Protected"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, true, "")
		require.Nil(t, appErr)
		assert.Equal(t, "Successfully Updated Protected", updated.Name)
	})

	t.Run("should reject an invalid update", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Field for Invalid Update",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		// Try to update with empty name (invalid)
		created.Name = ""
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
	})
}

func TestUpdatePropertyFields(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should update multiple non-protected fields without bypass", func(t *testing.T) {
		field1 := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Batch Field 1",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		field2 := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Batch Field 2",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		created1, appErr := th.App.CreatePropertyField(th.Context, field1, false, "")
		require.Nil(t, appErr)
		created2, appErr := th.App.CreatePropertyField(th.Context, field2, false, "")
		require.Nil(t, appErr)

		created1.Name = "Updated Batch 1"
		created2.Name = "Updated Batch 2"

		updated, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{created1, created2}, false, "")
		require.Nil(t, appErr)
		require.Len(t, updated, 2)
	})

	t.Run("should reject batch update if any field is protected without bypass", func(t *testing.T) {
		nonProtected := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Non-Protected in Batch",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		protected := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected in Batch",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}

		createdNonProtected, appErr := th.App.CreatePropertyField(th.Context, nonProtected, false, "")
		require.Nil(t, appErr)
		createdProtected, appErr := th.App.CreatePropertyField(th.Context, protected, true, "")
		require.Nil(t, appErr)

		createdNonProtected.Name = "Updated Non-Protected"
		createdProtected.Name = "Updated Protected"

		updated, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{createdNonProtected, createdProtected}, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.protected.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

		// Verify neither field was updated
		fetchedNonProtected, appErr := th.App.GetPropertyField(th.Context, groupID, createdNonProtected.ID)
		require.Nil(t, appErr)
		assert.Equal(t, "Non-Protected in Batch", fetchedNonProtected.Name)

		fetchedProtected, appErr := th.App.GetPropertyField(th.Context, groupID, createdProtected.ID)
		require.Nil(t, appErr)
		assert.Equal(t, "Protected in Batch", fetchedProtected.Name)
	})

	t.Run("should allow batch update with protected fields when bypass is true", func(t *testing.T) {
		nonProtected := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Non-Protected Bypass Batch",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		protected := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Bypass Batch",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}

		createdNonProtected, appErr := th.App.CreatePropertyField(th.Context, nonProtected, false, "")
		require.Nil(t, appErr)
		createdProtected, appErr := th.App.CreatePropertyField(th.Context, protected, true, "")
		require.Nil(t, appErr)

		createdNonProtected.Name = "Bypass Updated Non-Protected"
		createdProtected.Name = "Bypass Updated Protected"

		updated, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{createdNonProtected, createdProtected}, true, "")
		require.Nil(t, appErr)
		require.Len(t, updated, 2)
	})

	t.Run("should fail to update if any field comes from a different property group", func(t *testing.T) {
		// Create a field in a different group
		otherGroup, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "test_other_group", Version: model.PropertyGroupVersionV1})
		require.Nil(t, appErr)

		fieldInOtherGroup := &model.PropertyField{
			GroupID: otherGroup.ID,
			Name:    "Field in Other Group",
			Type:    model.PropertyFieldTypeText,
		}
		createdOther, appErr := th.App.CreatePropertyField(th.Context, fieldInOtherGroup, false, "")
		require.Nil(t, appErr)

		// Create a field in the main group
		fieldInMainGroup := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Field in Main Group",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		createdMain, appErr := th.App.CreatePropertyField(th.Context, fieldInMainGroup, false, "")
		require.Nil(t, appErr)

		// Try to update both fields using the main groupID - should fail for the other group's field
		createdMain.Name = "Updated Main"
		createdOther.Name = "Updated Other"

		_, _, appErr = th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{createdMain, createdOther}, false, "")
		require.NotNil(t, appErr)

		// Verify neither field was updated
		fetchedMain, appErr := th.App.GetPropertyField(th.Context, groupID, createdMain.ID)
		require.Nil(t, appErr)
		assert.Equal(t, "Field in Main Group", fetchedMain.Name)

		fetchedOther, appErr := th.App.GetPropertyField(th.Context, otherGroup.ID, createdOther.ID)
		require.Nil(t, appErr)
		assert.Equal(t, "Field in Other Group", fetchedOther.Name)
	})
}

func TestCreatePropertyFieldVersionEnforcement(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("should reject creating a v2 field on a v1 group", func(t *testing.T) {
		group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v1_group_reject_v2_field", Version: model.PropertyGroupVersionV1})
		require.Nil(t, appErr)

		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "V2 Field on V1 Group",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("should reject creating a v1 field on a v2 group", func(t *testing.T) {
		group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v2_group_reject_v1_field", Version: model.PropertyGroupVersionV2})
		require.Nil(t, appErr)

		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "V1 Field on V2 Group",
			Type:       model.PropertyFieldTypeText,
			TargetType: "user",
			// No ObjectType → PSAv1 field
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("should allow creating a v1 field on a v1 group", func(t *testing.T) {
		group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v1_group_allow_v1_field", Version: model.PropertyGroupVersionV1})
		require.Nil(t, appErr)

		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "V1 Field on V1 Group",
			Type:       model.PropertyFieldTypeText,
			TargetType: "user",
			// No ObjectType → PSAv1 field
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		assert.NotEmpty(t, created.ID)
	})

	t.Run("should allow creating a v2 field on a v2 group", func(t *testing.T) {
		group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v2_group_allow_v2_field", Version: model.PropertyGroupVersionV2})
		require.Nil(t, appErr)

		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "V2 Field on V2 Group",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		assert.NotEmpty(t, created.ID)
	})
}

func TestUpdatePropertyFieldVersionEnforcement(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("should reject updating a v2 field on a v1 group", func(t *testing.T) {
		v1Group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v1_group_update_reject_v2", Version: model.PropertyGroupVersionV1})
		require.Nil(t, appErr)

		// Create a v1 field on the v1 group (allowed)
		field := &model.PropertyField{
			GroupID:    v1Group.ID,
			Name:       "V1 Field for Update Test",
			Type:       model.PropertyFieldTypeText,
			TargetType: "user",
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		// Attempt to update it as a v2 field (add ObjectType to make it v2)
		created.ObjectType = model.PropertyFieldObjectTypeUser
		created.TargetType = string(model.PropertyFieldTargetLevelSystem)
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, v1Group.ID, created, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("should reject updating a v1 field on a v2 group", func(t *testing.T) {
		v2Group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v2_group_update_reject_v1", Version: model.PropertyGroupVersionV2})
		require.Nil(t, appErr)

		// Create a v2 field on the v2 group (allowed)
		field := &model.PropertyField{
			GroupID:    v2Group.ID,
			Name:       "V2 Field for Update Test",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		// Attempt to update it as a v1 field (remove ObjectType to make it v1)
		created.ObjectType = ""
		created.TargetType = "user"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, v2Group.ID, created, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("should allow updating a v1 field on a v1 group", func(t *testing.T) {
		v1Group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v1_group_update_allow_v1", Version: model.PropertyGroupVersionV1})
		require.Nil(t, appErr)

		field := &model.PropertyField{
			GroupID:    v1Group.ID,
			Name:       "V1 Field Update Allowed",
			Type:       model.PropertyFieldTypeText,
			TargetType: "user",
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		created.Name = "V1 Field Updated"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, v1Group.ID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, "V1 Field Updated", updated.Name)
	})

	t.Run("should allow updating a v2 field on a v2 group", func(t *testing.T) {
		v2Group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "v2_group_update_allow_v2", Version: model.PropertyGroupVersionV2})
		require.Nil(t, appErr)

		field := &model.PropertyField{
			GroupID:    v2Group.ID,
			Name:       "V2 Field Update Allowed",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		created.Name = "V2 Field Updated"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, v2Group.ID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, "V2 Field Updated", updated.Name)
	})
}

func TestDeletePropertyField(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should delete a non-protected field without bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Field to Delete",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		appErr = th.App.DeletePropertyField(th.Context, groupID, created.ID, false, "")
		require.Nil(t, appErr)

		// Verify soft deletion (DeleteAt > 0)
		deleted, appErr := th.App.GetPropertyField(th.Context, groupID, created.ID)
		require.Nil(t, appErr)
		assert.NotZero(t, deleted.DeleteAt)
	})

	t.Run("should reject deleting protected field without bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Field to Delete",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.Nil(t, appErr)

		appErr = th.App.DeletePropertyField(th.Context, groupID, created.ID, false, "")
		require.NotNil(t, appErr)
		assert.Equal(t, "app.property_field.delete.protected.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

		// Verify field still exists
		existing, appErr := th.App.GetPropertyField(th.Context, groupID, created.ID)
		require.Nil(t, appErr)
		assert.NotNil(t, existing)
		assert.Zero(t, existing.DeleteAt)
	})

	t.Run("should allow deleting protected field with bypass", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "Protected Field Bypass Delete",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeChannel,
			TargetType:        string(model.PropertyFieldTargetLevelSystem),
			Protected:         true,
			PermissionField:   model.NewPointer(model.PermissionLevelNone),
			PermissionValues:  model.NewPointer(model.PermissionLevelMember),
			PermissionOptions: model.NewPointer(model.PermissionLevelSysadmin),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, true, "")
		require.Nil(t, appErr)

		appErr = th.App.DeletePropertyField(th.Context, groupID, created.ID, true, "")
		require.Nil(t, appErr)

		// Verify soft deletion (DeleteAt > 0)
		deleted, appErr := th.App.GetPropertyField(th.Context, groupID, created.ID)
		require.Nil(t, appErr)
		assert.NotZero(t, deleted.DeleteAt)
	})

	t.Run("should delete a user-targeted field without triggering broadcast", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "User Targeted Field",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		appErr = th.App.DeletePropertyField(th.Context, groupID, created.ID, false, "")
		require.Nil(t, appErr)

		// Verify soft deletion (DeleteAt > 0)
		deleted, appErr := th.App.GetPropertyField(th.Context, groupID, created.ID)
		require.Nil(t, appErr)
		assert.NotZero(t, deleted.DeleteAt)
	})
}

func TestPropertyFieldCacheInvalidation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	newField := func(groupID, name string) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
	}

	t.Run("create invalidates the cached group listing", func(t *testing.T) {
		groupID := registerTestPropertyGroup(t, th)

		_, appErr := th.App.CreatePropertyField(th.Context, newField(groupID, "First Field"), false, "")
		require.Nil(t, appErr)

		// Populate the cache for this group.
		fields, appErr := th.App.GetPropertyFieldsForGroup(th.Context, groupID)
		require.Nil(t, appErr)
		require.Len(t, fields, 1)

		_, appErr = th.App.CreatePropertyField(th.Context, newField(groupID, "Second Field"), false, "")
		require.Nil(t, appErr)

		// A stale cache would still return a single field here.
		fields, appErr = th.App.GetPropertyFieldsForGroup(th.Context, groupID)
		require.Nil(t, appErr)
		assert.Len(t, fields, 2)
	})

	t.Run("update invalidates the cached group listing", func(t *testing.T) {
		groupID := registerTestPropertyGroup(t, th)

		created, appErr := th.App.CreatePropertyField(th.Context, newField(groupID, "Original Name"), false, "")
		require.Nil(t, appErr)

		fields, appErr := th.App.GetPropertyFieldsForGroup(th.Context, groupID)
		require.Nil(t, appErr)
		require.Len(t, fields, 1)
		require.Equal(t, "Original Name", fields[0].Name)

		created.Name = "Updated Name"
		_, _, appErr = th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)

		// A stale cache would still return the original name here.
		fields, appErr = th.App.GetPropertyFieldsForGroup(th.Context, groupID)
		require.Nil(t, appErr)
		require.Len(t, fields, 1)
		assert.Equal(t, "Updated Name", fields[0].Name)
	})

	t.Run("delete invalidates the cached group listing", func(t *testing.T) {
		groupID := registerTestPropertyGroup(t, th)

		created, appErr := th.App.CreatePropertyField(th.Context, newField(groupID, "Field to Delete"), false, "")
		require.Nil(t, appErr)

		fields, appErr := th.App.GetPropertyFieldsForGroup(th.Context, groupID)
		require.Nil(t, appErr)
		require.Len(t, fields, 1)

		appErr = th.App.DeletePropertyField(th.Context, groupID, created.ID, false, "")
		require.Nil(t, appErr)

		// A stale cache would still return the deleted field here.
		fields, appErr = th.App.GetPropertyFieldsForGroup(th.Context, groupID)
		require.Nil(t, appErr)
		assert.Empty(t, fields)
	})
}

func TestPropertyFieldBroadcastParams(t *testing.T) {
	rctx := request.TestContext(t)

	t.Run("team target type returns team ID", func(t *testing.T) {
		field := &model.PropertyField{TargetType: "team", TargetID: "team123"}
		teamID, channelID, ok := propertyFieldBroadcastParams(rctx, field)
		assert.True(t, ok)
		assert.Equal(t, "team123", teamID)
		assert.Empty(t, channelID)
	})

	t.Run("channel target type returns channel ID", func(t *testing.T) {
		field := &model.PropertyField{TargetType: "channel", TargetID: "chan123"}
		teamID, channelID, ok := propertyFieldBroadcastParams(rctx, field)
		assert.True(t, ok)
		assert.Empty(t, teamID)
		assert.Equal(t, "chan123", channelID)
	})

	t.Run("system target type returns empty strings", func(t *testing.T) {
		field := &model.PropertyField{TargetType: "system"}
		teamID, channelID, ok := propertyFieldBroadcastParams(rctx, field)
		assert.True(t, ok)
		assert.Empty(t, teamID)
		assert.Empty(t, channelID)
	})

	t.Run("empty target type returns ok=false", func(t *testing.T) {
		field := &model.PropertyField{TargetType: ""}
		_, _, ok := propertyFieldBroadcastParams(rctx, field)
		assert.False(t, ok)
	})

	t.Run("unrecognized target type returns ok=false", func(t *testing.T) {
		field := &model.PropertyField{TargetType: "organization", TargetID: "org123"}
		_, _, ok := propertyFieldBroadcastParams(rctx, field)
		assert.False(t, ok)
	})
}

// TestPublishPropertyFieldEvent_OptionsWithheld covers the option list a field
// broadcast carries. A broadcast has no single reader to filter options for, so
// it carries the list only when everyone may read it, and withholds it when the
// option.read tier is narrower than everyone or the linked field's template is
// masked.
func TestPublishPropertyFieldEvent_OptionsWithheld(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	groupID := registerTestPropertyGroup(t, th)

	newSelectField := func(t *testing.T, objectType string, linkedFieldID *string) *model.PropertyField {
		t.Helper()
		field := &model.PropertyField{
			GroupID:       groupID,
			Name:          "broadcast_" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			ObjectType:    objectType,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: linkedFieldID,
		}
		if linkedFieldID == nil {
			field.Attrs = model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Alpha"}},
			}
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		require.NotNil(t, created.Permissions)
		return created
	}
	// Store writes rather than the API, which keeps each setup to the one
	// permission it is about.
	storeUpdate := func(t *testing.T, field *model.PropertyField) *model.PropertyField {
		t.Helper()
		updated, err := th.Store.PropertyField().Update(groupID, []*model.PropertyField{field}, nil)
		require.NoError(t, err)
		return updated[0]
	}

	broadcastAttrs := func(t *testing.T, field *model.PropertyField) model.StringInterface {
		t.Helper()
		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPropertyFieldUpdated})
		defer closeWS()

		th.App.publishPropertyFieldEvent(th.Context, model.WebsocketEventPropertyFieldUpdated, field, "")

		select {
		case event := <-messages:
			raw, ok := event.GetData()["property_field"].(string)
			require.True(t, ok, "event carries no property_field payload")
			var broadcast model.PropertyField
			require.NoError(t, json.Unmarshal([]byte(raw), &broadcast))
			require.Equal(t, field.ID, broadcast.ID)
			return broadcast.Attrs
		case <-time.After(5 * time.Second):
			require.Fail(t, "the property_field_updated event was not published")
			return nil
		}
	}

	t.Run("an option list everyone may read is broadcast", func(t *testing.T) {
		field := newSelectField(t, model.PropertyFieldObjectTypeUser, nil)
		attrs := broadcastAttrs(t, field)
		assert.NotEmpty(t, attrs[model.PropertyFieldAttributeOptions])
		assert.False(t, model.PropertyFieldOptionsOmitted(attrs))
	})

	t.Run("a sysadmin option.read withholds the option list", func(t *testing.T) {
		field := newSelectField(t, model.PropertyFieldObjectTypeUser, nil)
		field.Permissions.Restrictions.Option.Read = model.PermissionLevelSysadmin
		field = storeUpdate(t, field)

		attrs := broadcastAttrs(t, field)
		assert.Empty(t, attrs[model.PropertyFieldAttributeOptions])
		assert.True(t, model.PropertyFieldOptionsOmitted(attrs))
	})

	t.Run("a linked field whose template is masked withholds the option list", func(t *testing.T) {
		template := newSelectField(t, model.PropertyFieldObjectTypeTemplate, nil)
		linked := newSelectField(t, model.PropertyFieldObjectTypeUser, &template.ID)
		require.Nil(t, linked.Permissions.Masking, "a linked field carries no masking of its own")
		template.Permissions.Masking = &model.Masking{}
		storeUpdate(t, template)

		attrs := broadcastAttrs(t, linked)
		assert.Empty(t, attrs[model.PropertyFieldAttributeOptions])
		assert.True(t, model.PropertyFieldOptionsOmitted(attrs))
	})
}

// TestPublishPropertyFieldEvent_BoundsWithheld covers the bounds and mutability
// a field broadcast carries: neither, because the event reaches every connected
// client, v2 included, and has no caller to shape the payload for.
func TestPublishPropertyFieldEvent_BoundsWithheld(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	groupID := registerTestPropertyGroup(t, th)

	field := &model.PropertyField{
		ID:         model.NewId(),
		GroupID:    groupID,
		Name:       "broadcast_" + model.NewId(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Bounds:     model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}},
		Mutability: model.PropertyFieldMutabilityWriteOnce,
	}

	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPropertyFieldUpdated})
	defer closeWS()

	th.App.publishPropertyFieldEvent(th.Context, model.WebsocketEventPropertyFieldUpdated, field, "")

	select {
	case event := <-messages:
		raw, ok := event.GetData()["property_field"].(string)
		require.True(t, ok, "event carries no property_field payload")
		var payload map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &payload))
		require.Equal(t, field.ID, payload["id"])
		assert.NotContains(t, payload, "bounds")
		assert.NotContains(t, payload, "mutability")
	case <-time.After(5 * time.Second):
		require.Fail(t, "the property_field_updated event was not published")
	}

	assert.NotNil(t, field.Bounds, "publishing must not mutate the field passed in")
	assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, field.Mutability)
}

func TestGetPropertyField(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should get an existing field", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Field to Get",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		fetched, appErr := th.App.GetPropertyField(th.Context, groupID, created.ID)
		require.Nil(t, appErr)
		assert.Equal(t, created.ID, fetched.ID)
		assert.Equal(t, "Field to Get", fetched.Name)
	})

	t.Run("should return error for non-existent field", func(t *testing.T) {
		_, appErr := th.App.GetPropertyField(th.Context, groupID, model.NewId())
		require.NotNil(t, appErr)
	})
}

func TestGetPropertyFields(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should get multiple fields", func(t *testing.T) {
		field1 := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Multi Get Field 1",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		field2 := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Multi Get Field 2",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		created1, appErr := th.App.CreatePropertyField(th.Context, field1, false, "")
		require.Nil(t, appErr)
		created2, appErr := th.App.CreatePropertyField(th.Context, field2, false, "")
		require.Nil(t, appErr)

		fetched, appErr := th.App.GetPropertyFields(th.Context, groupID, []string{created1.ID, created2.ID})
		require.Nil(t, appErr)
		assert.Len(t, fetched, 2)
	})
}

func TestSearchPropertyFields(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("should search for fields", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Searchable Field",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		_, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		opts := model.PropertyFieldSearchOpts{
			GroupID: groupID,
			PerPage: 100,
		}
		results, appErr := th.App.SearchPropertyFields(th.Context, groupID, opts)
		require.Nil(t, appErr)
		assert.NotEmpty(t, results)
	})
}

func TestCreatePropertyField_SystemCanonicalization(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("system object: TargetType+TargetID and Permission* are canonicalized", func(t *testing.T) {
		member := model.PermissionLevelMember
		field := &model.PropertyField{
			GroupID:           groupID,
			Name:              "System Canonicalize",
			Type:              model.PropertyFieldTypeText,
			ObjectType:        model.PropertyFieldObjectTypeSystem,
			TargetType:        "channel",
			TargetID:          model.NewId(),
			PermissionField:   &member,
			PermissionValues:  &member,
			PermissionOptions: &member,
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, string(model.PropertyFieldTargetLevelSystem), created.TargetType)
		assert.Empty(t, created.TargetID)
		require.NotNil(t, created.PermissionField)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionField)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionValues)
		require.NotNil(t, created.PermissionOptions)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionOptions)
	})
}

func TestCreatePropertyField_TrimName(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("trims whitespace around name", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "  trim-me  ",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}

		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, "trim-me", created.Name)
	})
}

func TestUpdatePropertyField_TrimNameOnUpdate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("trims whitespace on update", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "Trim Update",
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)

		created.Name = "  trimmed-on-update  "
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, "trimmed-on-update", updated.Name)
	})
}

func TestUpdatePropertyField_LinkedFieldInvariants(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	makeLinkedPair := func(t *testing.T) (template, linked *model.PropertyField) {
		t.Helper()
		tmpl := &model.PropertyField{
			GroupID:    groupID,
			Name:       "tmpl-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []map[string]any{
					{"id": model.NewId(), "name": "opt1"},
				},
			},
		}
		createdTmpl, appErr := th.App.CreatePropertyField(th.Context, tmpl, false, "")
		require.Nil(t, appErr)

		linkedID := createdTmpl.ID
		linkedField := &model.PropertyField{
			GroupID:       groupID,
			Name:          "linked-" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
		}
		createdLinked, appErr := th.App.CreatePropertyField(th.Context, linkedField, false, "")
		require.Nil(t, appErr)
		return createdTmpl, createdLinked
	}

	t.Run("type immutable on linked field", func(t *testing.T) {
		_, linked := makeLinkedPair(t)
		linked.Type = model.PropertyFieldTypeText
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, linked, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.linked_type_change.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("options immutable on linked field", func(t *testing.T) {
		_, linked := makeLinkedPair(t)
		linked.Attrs = model.StringInterface{
			model.PropertyFieldAttributeOptions: []map[string]any{
				{"id": model.NewId(), "name": "different"},
			},
		}
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, linked, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.linked_options_change.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("link target immutable: cannot change to different target", func(t *testing.T) {
		altTmpl, linked := makeLinkedPair(t)
		// Create another template to point to
		_ = altTmpl
		newTmpl := &model.PropertyField{
			GroupID:    groupID,
			Name:       "tmpl-alt-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []map[string]any{
					{"id": model.NewId(), "name": "x"},
				},
			},
		}
		createdNew, appErr := th.App.CreatePropertyField(th.Context, newTmpl, false, "")
		require.Nil(t, appErr)

		newID := createdNew.ID
		linked.LinkedFieldID = &newID
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, linked, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.cannot_change_link_target.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("cannot link a previously-unlinked field", func(t *testing.T) {
		unlinked := &model.PropertyField{
			GroupID:    groupID,
			Name:       "unlinked-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		createdUnlinked, appErr := th.App.CreatePropertyField(th.Context, unlinked, false, "")
		require.Nil(t, appErr)

		// Create a template to link to
		tmpl := &model.PropertyField{
			GroupID:    groupID,
			Name:       "tmpl-late-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		createdTmpl, appErr := th.App.CreatePropertyField(th.Context, tmpl, false, "")
		require.Nil(t, appErr)
		tID := createdTmpl.ID

		createdUnlinked.LinkedFieldID = &tID
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, createdUnlinked, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.cannot_link_existing.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})
}

func TestUpdatePropertyField_LinkedFieldNoOpPatchOK(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("setting Type to current value on a linked field passes", func(t *testing.T) {
		// Build template + linked
		tmpl := &model.PropertyField{
			GroupID:    groupID,
			Name:       "tmpl-noop-" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []map[string]any{
					{"id": model.NewId(), "name": "n"},
				},
			},
		}
		createdTmpl, appErr := th.App.CreatePropertyField(th.Context, tmpl, false, "")
		require.Nil(t, appErr)
		linkedID := createdTmpl.ID

		linked := &model.PropertyField{
			GroupID:       groupID,
			Name:          "linked-noop-" + model.NewId(),
			Type:          model.PropertyFieldTypeSelect,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
		}
		createdLinked, appErr := th.App.CreatePropertyField(th.Context, linked, false, "")
		require.Nil(t, appErr)

		// No-op update: Type unchanged.
		createdLinked.Name = "linked-renamed"
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, createdLinked, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, "linked-renamed", updated.Name)
	})
}

func TestUpdatePropertyField_LinkedFieldUnlinkAllowed(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	t.Run("plugin path: setting LinkedFieldID = nil on a linked field unlinks it", func(t *testing.T) {
		tmpl := &model.PropertyField{
			GroupID:    groupID,
			Name:       "tmpl-unlink-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		createdTmpl, appErr := th.App.CreatePropertyField(th.Context, tmpl, false, "")
		require.Nil(t, appErr)
		linkedID := createdTmpl.ID

		linked := &model.PropertyField{
			GroupID:       groupID,
			Name:          "linked-unlink-" + model.NewId(),
			Type:          model.PropertyFieldTypeText,
			ObjectType:    model.PropertyFieldObjectTypeUser,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
		}
		createdLinked, appErr := th.App.CreatePropertyField(th.Context, linked, false, "")
		require.Nil(t, appErr)

		createdLinked.LinkedFieldID = nil
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, createdLinked, false, "")
		require.Nil(t, appErr)
		assert.Nil(t, updated.LinkedFieldID)
	})
}

// TestPropertyFieldAccessControlSignalling verifies that mutating a property
// field notifies the access control service via OnPropertyFieldOptionsChanged
// so it can drop cached per-field metadata (e.g. the rank-by-name lookup) and
// invalidate compiled-policy cache entries. The call is guarded by a nil check
// because the AccessControl service is enterprise-only.
func TestPropertyFieldAccessControlSignalling(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	// Rank fields are gated behind the PropertyFieldRank feature flag.
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PropertyFieldRank = true
	})

	groupID := registerTestPropertyGroup(t, th)

	newRankField := func(t *testing.T) *model.PropertyField {
		t.Helper()
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "rank_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "LOW", "rank": 1},
					map[string]any{"name": "HIGH", "rank": 2},
				},
			},
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		return created
	}

	t.Run("UpdatePropertyFields signals for each updated field", func(t *testing.T) {
		f1 := newRankField(t)
		f2 := newRankField(t)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, f1.ID).Return().Once()
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, f2.ID).Return().Once()

		f1.Name = "renamed_" + model.NewId()
		f2.Name = "renamed_" + model.NewId()
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{f1, f2}, false, "")
		require.Nil(t, appErr)

		mockACS.AssertExpectations(t)
	})

	t.Run("DeletePropertyField signals for the deleted field", func(t *testing.T) {
		f := newRankField(t)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, f.ID).Return().Once()

		appErr := th.App.DeletePropertyField(th.Context, groupID, f.ID, false, "")
		require.Nil(t, appErr)

		mockACS.AssertExpectations(t)
	})

	t.Run("an option change signals for the changed field and for every field linking to it", func(t *testing.T) {
		// A field linking to a template serves the template's options without
		// holding a copy of them, so an option change on the template leaves the
		// dependent's row untouched -- nothing else drops the policies compiled
		// against the dependent, which are cached under its own ID.
		memberLevel := model.PermissionLevelMember
		tmpl, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:           groupID,
			Name:              "template_" + model.NewId(),
			Type:              model.PropertyFieldTypeMultiselect,
			TargetType:        "system",
			ObjectType:        model.PropertyFieldObjectTypeTemplate,
			PermissionOptions: &memberLevel,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Air"}},
			},
		}, false, "")
		require.Nil(t, appErr)

		linked, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       groupID,
			Name:          "linked_" + model.NewId(),
			TargetType:    "system",
			ObjectType:    model.PropertyFieldObjectTypeUser,
			LinkedFieldID: &tmpl.ID,
		}, false, "")
		require.Nil(t, appErr)

		options, ok := tmpl.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.True(t, ok)
		optionID := options[0].(map[string]any)["id"].(string)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, tmpl.ID).Return().Once()
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, linked.ID).Return().Once()

		_, _, appErr = th.App.UpdatePropertyFieldOptions(th.Context, tmpl.GroupID, tmpl.ID, []*model.PropertyFieldOption{
			{ID: optionID, Name: "Aerial"},
		}, "")
		require.Nil(t, appErr)

		mockACS.AssertExpectations(t)
	})

	t.Run("every verb that changes options signals, including a change to nothing but the parent links", func(t *testing.T) {
		// A graph field is the only shape where the hierarchy can change without
		// any option changing, and it has no mutation path of its own: a parent
		// link is added and dropped by writing the option that sits under it. So
		// the three option verbs are the whole of what has to announce a change,
		// and this pins each of them to it -- an option change and an edge change
		// alike, and for the field linking to the template as well as the
		// template itself.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PropertyFieldGraph = true
		})
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.FeatureFlags.PropertyFieldGraph = false
			})
		})

		memberLevel := model.PermissionLevelMember
		tmpl, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:           groupID,
			Name:              "graph_template_" + model.NewId(),
			Type:              model.PropertyFieldTypeGraph,
			TargetType:        "system",
			ObjectType:        model.PropertyFieldObjectTypeTemplate,
			PermissionOptions: &memberLevel,
		}, false, "")
		require.Nil(t, appErr)

		linked, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       groupID,
			Name:          "graph_linked_" + model.NewId(),
			TargetType:    "system",
			ObjectType:    model.PropertyFieldObjectTypeUser,
			LinkedFieldID: &tmpl.ID,
		}, false, "")
		require.Nil(t, appErr)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, tmpl.ID).Return()
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, linked.ID).Return()

		created, appErr := th.App.CreatePropertyFieldOptions(th.Context, tmpl.GroupID, tmpl.ID, []*model.PropertyFieldOption{
			{Name: "Air"}, {Name: "Fighter"},
		}, "")
		require.Nil(t, appErr)
		require.Len(t, created, 2)
		mockACS.AssertNumberOfCalls(t, "OnPropertyFieldOptionsChanged", 2)

		// Nothing about either option changes here except where Fighter sits, and
		// its parent is named rather than identified because that is what the
		// option payload carries.
		fighter := created[1]
		_, _, appErr = th.App.UpdatePropertyFieldOptions(th.Context, tmpl.GroupID, tmpl.ID, []*model.PropertyFieldOption{
			{ID: fighter.ID, Name: fighter.Name, Parents: &[]string{"Air"}},
		}, "")
		require.Nil(t, appErr)
		mockACS.AssertNumberOfCalls(t, "OnPropertyFieldOptionsChanged", 4)

		_, appErr = th.App.DeletePropertyFieldOptions(th.Context, tmpl.GroupID, tmpl.ID, []string{fighter.ID}, "")
		require.Nil(t, appErr)
		mockACS.AssertNumberOfCalls(t, "OnPropertyFieldOptionsChanged", 6)

		mockACS.AssertExpectations(t)
	})

	t.Run("a failure to read the changed field's dependents purges every policy cache instead", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

		mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Once()

		th.App.propertyFieldOptionsChanged(th.Context, groupID, model.NewId(), "", false)

		mockACS.AssertExpectations(t)
		mockACS.AssertNotCalled(t, "OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything)
	})

	t.Run("mutations succeed (no panic) when access control is unavailable", func(t *testing.T) {
		// The signalling is guarded by `if acs != nil`; with no enterprise
		// service installed the field CRUD must still succeed.
		th.App.Srv().ch.AccessControl = nil

		f := newRankField(t)

		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{f}, false, "")
		require.Nil(t, appErr)

		appErr = th.App.DeletePropertyField(th.Context, groupID, f.ID, false, "")
		require.Nil(t, appErr)
	})
}

// TestPropertyFieldRankGate verifies the consolidated PropertyFieldRank feature
// flag gate in CreatePropertyField / UpdatePropertyFields: when the flag is off
// (the default), the app layer must reject both creating a rank field and
// converting an existing field to rank, while leaving non-rank fields alone.
func TestPropertyFieldRankGate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	// Feature flags are read-only at runtime by default; allow this test to
	// toggle PropertyFieldRank on and off.
	th.ConfigStore.SetReadOnlyFF(false)

	setRankFlag := func(t *testing.T, enabled bool) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PropertyFieldRank = enabled
		})
	}

	rankField := func() *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       "rank_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "LOW", "rank": 1},
					map[string]any{"name": "HIGH", "rank": 2},
				},
			},
		}
	}

	textField := func() *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
	}

	// classificationRankField models how the classification-markings feature
	// uses the rank type: a non-user object type (template/system/channel). The
	// gate is scoped to user-object fields, so these must remain creatable and
	// editable even with the flag off — otherwise the classification admin
	// panel breaks in the default configuration.
	classificationRankField := func() *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       "classification_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			ObjectType: model.PropertyFieldObjectTypeChannel,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "UNCLASSIFIED", "rank": 1},
					map[string]any{"name": "SECRET", "rank": 2},
				},
			},
		}
	}

	t.Run("rejects creating a rank field when the flag is off", func(t *testing.T) {
		setRankFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, rankField(), false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
		assert.Equal(t, "app.property_field.rank_disabled.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("rejects converting an existing field to rank when the flag is off", func(t *testing.T) {
		setRankFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, textField(), false, "")
		require.Nil(t, appErr)

		created.Type = model.PropertyFieldTypeRank
		created.Attrs = model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"name": "LOW", "rank": 1},
			},
		}
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.rank_disabled.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("allows non-rank field create and update when the flag is off", func(t *testing.T) {
		setRankFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, textField(), false, "")
		require.Nil(t, appErr)

		created.Name = "renamed_" + model.NewId()
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeText, updated.Type)
	})

	t.Run("allows creating a non-user (classification) rank field when the flag is off", func(t *testing.T) {
		setRankFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, classificationRankField(), false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeRank, created.Type)
		assert.Equal(t, model.PropertyFieldObjectTypeChannel, created.ObjectType)
	})

	t.Run("allows converting a non-user field to rank when the flag is off", func(t *testing.T) {
		setRankFlag(t, false)

		channelText := textField()
		channelText.ObjectType = model.PropertyFieldObjectTypeChannel
		created, appErr := th.App.CreatePropertyField(th.Context, channelText, false, "")
		require.Nil(t, appErr)

		created.Type = model.PropertyFieldTypeRank
		created.Attrs = model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"name": "UNCLASSIFIED", "rank": 1},
			},
		}
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeRank, updated.Type)
	})

	t.Run("allows creating a rank field when the flag is on", func(t *testing.T) {
		setRankFlag(t, true)

		created, appErr := th.App.CreatePropertyField(th.Context, rankField(), false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeRank, created.Type)
	})

	t.Run("allows converting an existing field to rank when the flag is on", func(t *testing.T) {
		setRankFlag(t, true)

		created, appErr := th.App.CreatePropertyField(th.Context, textField(), false, "")
		require.Nil(t, appErr)

		created.Type = model.PropertyFieldTypeRank
		created.Attrs = model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"name": "LOW", "rank": 1},
			},
		}
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeRank, updated.Type)
	})

	t.Run("allows editing an existing rank field when the flag is off", func(t *testing.T) {
		setRankFlag(t, true)
		created, appErr := th.App.CreatePropertyField(th.Context, rankField(), false, "")
		require.Nil(t, appErr)

		setRankFlag(t, false)
		created.Attrs[model.PropertyFieldAttrSortOrder] = float64(3)
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.EqualValues(t, float64(3), updated.Attrs[model.PropertyFieldAttrSortOrder])
	})
}

// TestPropertyFieldGraphGate covers the PropertyFieldGraph feature flag gate in
// CreatePropertyField / UpdatePropertyFields. The flag blocks creating a graph
// field and converting a field to graph; it must not restrict a graph field that
// already exists, which is what the "options stay editable with the flag off"
// case pins down.
func TestPropertyFieldGraphGate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	// Feature flags are read-only at runtime by default; allow this test to
	// toggle PropertyFieldGraph on and off.
	th.ConfigStore.SetReadOnlyFF(false)

	setGraphFlag := func(t *testing.T, enabled bool) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PropertyFieldGraph = enabled
		})
	}

	// The hierarchy lives on a template field in the intended shape, so that is
	// what the gate is exercised against; a user-object graph field is covered
	// too, since the gate is not scoped by object type.
	graphField := func(objectType string) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       "programs_" + model.NewId(),
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: objectType,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air Program"},
					map[string]any{"name": "Fighter Jet Program"},
				},
			},
		}
	}

	textField := func() *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
	}

	t.Run("rejects creating a graph field when the flag is off", func(t *testing.T) {
		setGraphFlag(t, false)

		for _, objectType := range []string{
			model.PropertyFieldObjectTypeTemplate,
			model.PropertyFieldObjectTypeUser,
			model.PropertyFieldObjectTypeChannel,
		} {
			created, appErr := th.App.CreatePropertyField(th.Context, graphField(objectType), false, "")
			require.NotNil(t, appErr, "object type %q", objectType)
			assert.Nil(t, created)
			assert.Equal(t, "app.property_field.graph_disabled.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		}
	})

	t.Run("rejects converting an existing field to graph when the flag is off", func(t *testing.T) {
		setGraphFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, textField(), false, "")
		require.Nil(t, appErr)

		created.Type = model.PropertyFieldTypeGraph
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, updated)
		assert.Equal(t, "app.property_field.update.graph_type_change.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("allows non-graph field create and update when the flag is off", func(t *testing.T) {
		setGraphFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, textField(), false, "")
		require.Nil(t, appErr)

		created.Name = "renamed_" + model.NewId()
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeText, updated.Type)
	})

	t.Run("allows creating a graph field when the flag is on", func(t *testing.T) {
		setGraphFlag(t, true)

		created, appErr := th.App.CreatePropertyField(th.Context, graphField(model.PropertyFieldObjectTypeTemplate), false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeGraph, created.Type)
	})

	// linkedTo builds a user field that inherits its type from a template, which
	// is how the intended shape reaches a user or channel: one template holds the
	// hierarchy and the object-scoped fields link to it.
	linkedTo := func(templateID string) *model.PropertyField {
		field := textField()
		field.LinkedFieldID = &templateID
		return field
	}

	t.Run("rejects linking a new field to a graph template when the flag is off", func(t *testing.T) {
		setGraphFlag(t, true)

		template, appErr := th.App.CreatePropertyField(th.Context, graphField(model.PropertyFieldObjectTypeTemplate), false, "")
		require.Nil(t, appErr)

		// The request says "text"; the service would copy the template's type
		// over it, so the gate has to look at the template.
		setGraphFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, linkedTo(template.ID), false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
		assert.Equal(t, "app.property_field.graph_disabled.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("allows linking a new field to a graph template when the flag is on", func(t *testing.T) {
		setGraphFlag(t, true)

		template, appErr := th.App.CreatePropertyField(th.Context, graphField(model.PropertyFieldObjectTypeTemplate), false, "")
		require.Nil(t, appErr)

		created, appErr := th.App.CreatePropertyField(th.Context, linkedTo(template.ID), false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeGraph, created.Type, "the linked field inherits the template's type")
	})

	t.Run("leaves a link to a non-graph template alone when the flag is off", func(t *testing.T) {
		setGraphFlag(t, false)

		templateField := textField()
		templateField.ObjectType = model.PropertyFieldObjectTypeTemplate
		template, appErr := th.App.CreatePropertyField(th.Context, templateField, false, "")
		require.Nil(t, appErr)

		created, appErr := th.App.CreatePropertyField(th.Context, linkedTo(template.ID), false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeText, created.Type)
	})

	t.Run("a link to a missing template still reports the link error", func(t *testing.T) {
		setGraphFlag(t, false)

		created, appErr := th.App.CreatePropertyField(th.Context, linkedTo(model.NewId()), false, "")
		require.NotNil(t, appErr)
		assert.Nil(t, created)
		assert.Equal(t, "app.property_field.create.linked_source_not_found.app_error", appErr.Id)
	})

	t.Run("an existing graph field stays editable when the flag is off", func(t *testing.T) {
		setGraphFlag(t, true)

		created, appErr := th.App.CreatePropertyField(th.Context, graphField(model.PropertyFieldObjectTypeTemplate), false, "")
		require.Nil(t, appErr)

		// The flag goes off underneath a field that already exists, as it would
		// on a rollback. Its definition and its options must both still be
		// editable — a flag flip that stranded a half-built hierarchy would be
		// worse than the type having no flag at all.
		setGraphFlag(t, false)

		created.Name = "renamed_" + model.NewId()
		created.Attrs = model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"name": "Air Program"},
				map[string]any{"name": "Fighter Jet Program"},
				map[string]any{"name": "F-18 Program"},
			},
		}
		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, created, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeGraph, updated.Type)

		options, ok := updated.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.True(t, ok, "expected an inline option list, got %#v", updated.Attrs[model.PropertyFieldAttributeOptions])
		assert.Len(t, options, 3, "a third option must be addable with the flag off")
	})
}

// TestPropertyFieldGraphConversion covers the rule that the graph type is not
// interchangeable with any other: no field converts into it and no graph field
// converts out of it, whatever the feature flag says. Other types keep their
// existing freedom to convert between each other.
func TestPropertyFieldGraphConversion(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	// Creating the graph fields below needs the gate open. The conversion rule
	// itself is independent of the flag.
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PropertyFieldGraph = true
	})

	newField := func(t *testing.T, fieldType model.PropertyFieldType) *model.PropertyField {
		t.Helper()
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       string(fieldType) + "_" + model.NewId(),
			Type:       fieldType,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		if fieldType.SupportsOptions() {
			options := []any{map[string]any{"name": "Air Program"}}
			if fieldType == model.PropertyFieldTypeRank {
				options = []any{map[string]any{"name": "Air Program", "rank": 1}}
			}
			field.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: options}
		}
		created, appErr := th.App.CreatePropertyField(th.Context, field, false, "")
		require.Nil(t, appErr)
		return created
	}

	otherTypes := []model.PropertyFieldType{
		model.PropertyFieldTypeText,
		model.PropertyFieldTypeSelect,
		model.PropertyFieldTypeMultiselect,
		model.PropertyFieldTypeDate,
		model.PropertyFieldTypeUser,
		model.PropertyFieldTypeMultiuser,
		model.PropertyFieldTypeRank,
	}

	for _, other := range otherTypes {
		t.Run("rejects "+string(other)+" converted to graph", func(t *testing.T) {
			field := newField(t, other)
			field.Type = model.PropertyFieldTypeGraph
			field.Attrs = model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Air Program"}},
			}

			updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, field, false, "")
			require.NotNil(t, appErr)
			assert.Nil(t, updated)
			assert.Equal(t, "app.property_field.update.graph_type_change.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		})

		t.Run("rejects graph converted to "+string(other), func(t *testing.T) {
			field := newField(t, model.PropertyFieldTypeGraph)
			field.Type = other

			updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, field, false, "")
			require.NotNil(t, appErr)
			assert.Nil(t, updated)
			assert.Equal(t, "app.property_field.update.graph_type_change.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		})
	}

	t.Run("allows a graph field to be updated without a type change", func(t *testing.T) {
		field := newField(t, model.PropertyFieldTypeGraph)
		field.Name = "renamed_" + model.NewId()

		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, field, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeGraph, updated.Type)
	})

	t.Run("leaves conversions between other types alone", func(t *testing.T) {
		field := newField(t, model.PropertyFieldTypeSelect)
		field.Type = model.PropertyFieldTypeMultiselect

		updated, _, appErr := th.App.UpdatePropertyField(th.Context, groupID, field, false, "")
		require.Nil(t, appErr)
		assert.Equal(t, model.PropertyFieldTypeMultiselect, updated.Type)
	})
}

// The post cap in the access_control group is configured in server.go through the same
// PerObjectType map as the user cap, so this goes through the app layer with the real group
// and the real constants. Post fields are system-scoped, as the access_control validation hook
// requires.
func TestCreatePropertyField_AccessControlPostFieldLimit(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	makeField := func(objectType string, targetType model.PropertyFieldTargetLevel, targetID string) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    group.ID,
			Name:       "attr_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: objectType,
			TargetType: string(targetType),
			TargetID:   targetID,
		}
	}
	makePostField := func() *model.PropertyField {
		return makeField(model.PropertyFieldObjectTypePost, model.PropertyFieldTargetLevelSystem, "")
	}

	var postFields []*model.PropertyField
	for i := range model.PostAttributesMaxFields {
		created, createErr := th.App.CreatePropertyField(th.Context, makePostField(), false, "")
		require.Nil(t, createErr, "post field %d of %d should be allowed", i+1, model.PostAttributesMaxFields)
		postFields = append(postFields, created)
	}

	t.Run("rejects the post field past the cap", func(t *testing.T) {
		_, createErr := th.App.CreatePropertyField(th.Context, makePostField(), false, "")
		require.NotNil(t, createErr)
		assert.Equal(t, "app.property_field.create.limit_reached.app_error", createErr.Id)
		assert.Equal(t, http.StatusUnprocessableEntity, createErr.StatusCode)
	})

	t.Run("user and channel fields can still be created at the post cap", func(t *testing.T) {
		for i := range 20 {
			_, createErr := th.App.CreatePropertyField(th.Context, makeField(model.PropertyFieldObjectTypeUser, model.PropertyFieldTargetLevelSystem, ""), false, "")
			require.Nil(t, createErr, "user field %d of 20 should be allowed", i+1)
		}

		_, createErr := th.App.CreatePropertyField(th.Context, makeField(model.PropertyFieldObjectTypeChannel, model.PropertyFieldTargetLevelSystem, ""), false, "")
		require.Nil(t, createErr)

		// The user cap is still its own: 20 user fields, the 21st is refused.
		_, createErr = th.App.CreatePropertyField(th.Context, makeField(model.PropertyFieldObjectTypeUser, model.PropertyFieldTargetLevelSystem, ""), false, "")
		require.NotNil(t, createErr)
		assert.Equal(t, "app.property_field.create.limit_reached.app_error", createErr.Id)
	})

	t.Run("a deleted post field frees up allowance", func(t *testing.T) {
		_, createErr := th.App.CreatePropertyField(th.Context, makePostField(), false, "")
		require.NotNil(t, createErr)

		require.Nil(t, th.App.DeletePropertyField(th.Context, group.ID, postFields[0].ID, false, ""))

		_, createErr = th.App.CreatePropertyField(th.Context, makePostField(), false, "")
		require.Nil(t, createErr)
	})
}

// Post fields count toward the group-wide ceiling that the unpaged access_control readers
// rely on, so once the group holds AccessControlGroupFieldLimit fields, including post
// fields, a create of any object type is refused.
func TestCreatePropertyField_AccessControlGroupFieldLimitCountsPostFields(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	seed := func(objectType string) {
		_, err := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:    group.ID,
			Name:       "seed-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: objectType,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		})
		require.NoError(t, err)
	}

	// Fill the group straight through the store, which skips the hooks. Post fields stay under
	// their own cap, so a post create below is refused by the group limit and not the post cap:
	// the post fields seeded here are what push the group over.
	const seededPostFields = 10
	for range seededPostFields {
		seed(model.PropertyFieldObjectTypePost)
	}
	for range model.AccessControlGroupFieldLimit - seededPostFields {
		seed(model.PropertyFieldObjectTypeChannel)
	}

	for _, objectType := range []string{model.PropertyFieldObjectTypeUser, model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypePost} {
		t.Run("refuses a "+objectType+" field at the group limit", func(t *testing.T) {
			_, createErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
				GroupID:    group.ID,
				Name:       "attr_" + model.NewId(),
				Type:       model.PropertyFieldTypeText,
				ObjectType: objectType,
				TargetType: string(model.PropertyFieldTargetLevelSystem),
			}, false, "")
			require.NotNil(t, createErr)
			assert.Equal(t, "app.property_field.create.group_limit_reached.app_error", createErr.Id)
		})
	}
}

func TestGetPropertyFieldUnconvertedRankOptions(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	created, err := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "clearance_" + model.NewId()[:8],
		Type:       model.PropertyFieldTypeRank,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": model.NewId(), "name": "Public", "rank": 1},
				map[string]any{"id": model.NewId(), "name": "Secret", "rank": 2},
			},
		},
	})
	require.NoError(t, err)
	require.Nil(t, created.Permissions)

	asAdmin, appErr := th.App.GetPropertyField(th.Context, group.ID, created.ID)
	require.Nil(t, appErr)
	require.ElementsMatch(t, []string{"Public", "Secret"}, rankOptionNames(t, asAdmin))

	asUser, appErr := th.App.GetPropertyField(RequestContextWithCallerID(th.Context, th.BasicUser.Id), group.ID, created.ID)
	require.Nil(t, appErr)
	assert.Empty(t, rankOptionNames(t, asUser), "ordinary callers still fail closed on an unconverted field")
}

func rankOptionNames(t *testing.T, field *model.PropertyField) []string {
	t.Helper()
	raw, ok := field.Attrs[model.PropertyFieldAttributeOptions].([]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		opt, ok := item.(map[string]any)
		require.True(t, ok)
		name, _ := opt["name"].(string)
		names = append(names, name)
	}
	return names
}

func TestDeletePropertyFieldSAMLMapped(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	cpa := &model.CPAField{
		PropertyField: model.PropertyField{
			GroupID:    group.ID,
			Name:       "dept_" + model.NewId()[:8],
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		},
		Attrs: model.CPAAttrs{SAML: "department"},
	}
	created, appErr := th.App.CreatePropertyField(th.Context, cpa.ToPropertyField(), false, "")
	require.Nil(t, appErr)

	syncCtx := RequestContextWithCallerID(th.Context, model.CallerIDSAMLSync)
	require.Nil(t, th.App.DeletePropertyField(syncCtx, group.ID, created.ID, false, ""))
}

// TestRemovingOptionsRefreshesAttributeViews pins that every write soft-deleting options of a field
// the attribute views read refreshes them before returning (MM-71837). The views project a held
// option by name until refreshed, so without this a removed option keeps granting until the next
// periodic refresh. Each subtest reads the store directly, with no throttle in between.
func TestRemovingOptionsRefreshesAttributeViews(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	// The user attribute cache in front of the view is only dropped while ABAC is on.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	})

	groupID := registerTestPropertyGroup(t, th)

	newSelectField := func(t *testing.T, objectType string) (*model.PropertyField, []string) {
		t.Helper()
		created, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    groupID,
			Name:       "select_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			ObjectType: objectType,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "kept"},
					map[string]any{"name": "removed"},
				},
			},
		}, false, "")
		require.Nil(t, appErr)
		ids, ok := optionIDs(created)
		require.True(t, ok)
		require.Len(t, ids, 2)
		return created, ids
	}

	hold := func(t *testing.T, field *model.PropertyField, targetID, optionID string) {
		t.Helper()
		value, err := json.Marshal(optionID)
		require.NoError(t, err)
		_, err = th.App.Srv().Store().PropertyValue().Create(&model.PropertyValue{
			TargetID:   targetID,
			TargetType: field.ObjectType,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      value,
		})
		require.NoError(t, err)
		require.NoError(t, th.App.Srv().Store().Attributes().RefreshAttributes())
		th.App.Srv().Store().Attributes().ClearUserAttributesCache()
	}

	projected := func(t *testing.T, field *model.PropertyField, targetID string) (any, bool) {
		t.Helper()
		subject, err := th.App.Srv().Store().Attributes().GetSubject(th.Context, targetID, groupID, field.ObjectType)
		if _, notFound := errors.AsType[*store.ErrNotFound](err); notFound {
			return nil, false
		}
		require.NoError(t, err)
		value, ok := subject.Attributes[field.Name]
		return value, ok
	}

	t.Run("deleting a held option", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeUser)
		hold(t, field, th.BasicUser.Id, ids[1])
		value, ok := projected(t, field, th.BasicUser.Id)
		require.True(t, ok)
		require.Equal(t, "removed", value)

		_, appErr := th.App.DeletePropertyFieldOptions(th.Context, groupID, field.ID, []string{ids[1]}, "")
		require.Nil(t, appErr)

		_, ok = projected(t, field, th.BasicUser.Id)
		assert.False(t, ok, "the attribute holding the deleted option should be gone from the user view")
	})

	t.Run("a field write whose option list leaves the held option out", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeUser)
		hold(t, field, th.BasicUser2.Id, ids[1])

		field.Attrs[model.PropertyFieldAttributeOptions] = []any{map[string]any{"id": ids[0], "name": "kept"}}
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
		require.Nil(t, appErr)

		_, ok := projected(t, field, th.BasicUser2.Id)
		assert.False(t, ok, "the attribute holding the dropped option should be gone from the user view")
	})

	t.Run("a caller who may change the options but not read them keeps them by echoing the view and removes the held one with a replacement list", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeUser)
		field.Permissions = &model.Permissions{Restrictions: &model.Restrictions{
			Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
			Option: model.ReadWrite{Read: model.PermissionLevelSysadmin, Write: model.PermissionLevelMember},
			Value:  model.ReadWrite{Read: model.PermissionLevelSysadmin, Write: model.PermissionLevelSysadmin},
		}}
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
		require.Nil(t, appErr)
		user := th.CreateUser(t)
		hold(t, field, user.Id, ids[1])

		caller := th.emptyContextWithCallerID(th.BasicUser.Id)
		read, appErr := th.App.GetPropertyField(caller, groupID, field.ID)
		require.Nil(t, appErr)
		readIDs, ok := optionIDs(read)
		require.True(t, ok)
		require.Empty(t, readIDs, "the caller should be shown the field without its options")

		_, _, appErr = th.App.UpdatePropertyFields(caller, groupID, []*model.PropertyField{read}, false, "")
		require.NotNil(t, appErr, "an echo of the view changes nothing, so it needs field write")
		require.Equal(t, http.StatusForbidden, appErr.StatusCode)

		stored, err := th.App.Srv().Store().PropertyField().Get(th.Context, groupID, field.ID)
		require.NoError(t, err)
		storedIDs, ok := optionIDs(stored)
		require.True(t, ok)
		require.ElementsMatch(t, ids, storedIDs, "writing back the empty view should have kept the options")
		value, ok := projected(t, field, user.Id)
		require.True(t, ok)
		require.Equal(t, "removed", value)

		read.Attrs[model.PropertyFieldAttributeOptions] = []any{map[string]any{"name": "replacement"}}
		_, _, appErr = th.App.UpdatePropertyFields(caller, groupID, []*model.PropertyField{read}, false, "")
		require.Nil(t, appErr)

		stored, err = th.App.Srv().Store().PropertyField().Get(th.Context, groupID, field.ID)
		require.NoError(t, err)
		storedIDs, ok = optionIDs(stored)
		require.True(t, ok)
		require.NotContains(t, storedIDs, ids[1], "the replacement list should have removed the held option")

		_, ok = projected(t, field, user.Id)
		assert.False(t, ok, "the attribute holding the removed option should be gone from the user view")
	})

	t.Run("a type change to text that clears the held value", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeUser)
		user := th.CreateUser(t)
		hold(t, field, user.Id, ids[1])
		value, ok := projected(t, field, user.Id)
		require.True(t, ok)
		require.Equal(t, "removed", value)

		field.Type = model.PropertyFieldTypeText
		delete(field.Attrs, model.PropertyFieldAttributeOptions)
		_, cleared, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
		require.Nil(t, appErr)
		require.Equal(t, []string{field.ID}, cleared)

		_, ok = projected(t, field, user.Id)
		assert.False(t, ok, "the cleared attribute should be gone from the user view")
	})

	t.Run("a type change that keeps the options but clears the held value", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeChannel)
		channel := th.CreateChannel(t, th.BasicTeam)
		hold(t, field, channel.Id, ids[1])

		field.Type = model.PropertyFieldTypeMultiselect
		_, cleared, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
		require.Nil(t, appErr)
		require.Equal(t, []string{field.ID}, cleared)

		_, ok := projected(t, field, channel.Id)
		assert.False(t, ok, "the cleared attribute should be gone from the channel view")
	})

	t.Run("deleting a held option of a channel field", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeChannel)
		hold(t, field, th.BasicChannel.Id, ids[1])

		_, appErr := th.App.DeletePropertyFieldOptions(th.Context, groupID, field.ID, []string{ids[1]}, "")
		require.Nil(t, appErr)

		_, ok := projected(t, field, th.BasicChannel.Id)
		assert.False(t, ok, "the attribute holding the deleted option should be gone from the channel view")
	})

	t.Run("deleting the field", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeChannel)
		channel := th.CreateChannel(t, th.BasicTeam)
		hold(t, field, channel.Id, ids[0])

		require.Nil(t, th.App.DeletePropertyField(th.Context, groupID, field.ID, false, ""))

		_, ok := projected(t, field, channel.Id)
		assert.False(t, ok, "the deleted field should be gone from the channel view")
	})

	t.Run("deleting the field while a replica still reads it as text", func(t *testing.T) {
		field, ids := newSelectField(t, model.PropertyFieldObjectTypeChannel)
		channel := th.CreateChannel(t, th.BasicTeam)
		hold(t, field, channel.Id, ids[0])
		th.App.Srv().PropertyService().AddHook(&replicaBeforeOptionsHook{fieldID: field.ID})

		require.Nil(t, th.App.DeletePropertyField(th.Context, groupID, field.ID, false, ""))

		_, ok := projected(t, field, channel.Id)
		assert.False(t, ok, "the deleted field should be gone from the channel view")
	})
}

// replicaBeforeOptionsHook answers a read of the field that is not pinned to the primary with the
// field typed as text, as a replica that has not yet seen its change to select would.
type replicaBeforeOptionsHook struct {
	properties.BasePropertyHook
	fieldID string
}

func (h *replicaBeforeOptionsHook) PostGetPropertyField(rctx request.CTX, field *model.PropertyField) (*model.PropertyField, error) {
	if field == nil || field.ID != h.fieldID || store.HasMaster(rctx.Context()) {
		return field, nil
	}
	stale := *field
	stale.Type = model.PropertyFieldTypeText
	return &stale, nil
}

// optionAddingHook runs add once, the first time the field is updated. Pre-update hooks run after
// App.UpdatePropertyFields has read the field and before the property service reads it again,
// which is where a concurrent option change lands.
type optionAddingHook struct {
	properties.BasePropertyHook
	fieldID string
	add     func()
	once    sync.Once
}

func (h *optionAddingHook) PreUpdatePropertyFields(_ request.CTX, _ string, fields []*model.PropertyField) ([]*model.PropertyField, error) {
	for _, field := range fields {
		if field.ID == h.fieldID {
			h.once.Do(h.add)
		}
	}
	return fields, nil
}

// TestUpdatePropertyFieldsConflictsWithAnOptionAddedSinceItsRead pins the race in the option
// comparison of UpdatePropertyFields (MM-71837). An option added after the app read the field and
// dropped by the write is missing from the before-state the comparison sees, so the refresh would
// be skipped and the views would keep projecting the dropped option.
func TestUpdatePropertyFieldsConflictsWithAnOptionAddedSinceItsRead(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	// The user attribute cache in front of the view is only dropped while ABAC is on.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	})

	groupID := registerTestPropertyGroup(t, th)
	ss := th.App.Srv().Store()

	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    groupID,
		Name:       "select_" + model.NewId(),
		Type:       model.PropertyFieldTypeSelect,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		ObjectType: model.PropertyFieldObjectTypeUser,
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "kept"}},
		},
	}, false, "")
	require.Nil(t, appErr)
	keptIDs, ok := optionIDs(field)
	require.True(t, ok)
	require.Len(t, keptIDs, 1)

	added := &model.PropertyFieldOption{ID: model.NewId(), Name: "added"}
	th.App.Srv().PropertyService().AddHook(&optionAddingHook{fieldID: field.ID, add: func() {
		require.NoError(t, ss.PropertyField().MutateOptions(groupID, field.ID, 0, []*model.PropertyFieldOption{added}, nil, nil))
		value, err := json.Marshal(added.ID)
		require.NoError(t, err)
		_, err = ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   th.BasicUser.Id,
			TargetType: field.ObjectType,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      value,
		})
		require.NoError(t, err)
		require.NoError(t, ss.Attributes().RefreshAttributes())
		ss.Attributes().ClearUserAttributesCache()
	}})

	projected := func(t *testing.T) (any, bool) {
		t.Helper()
		subject, err := ss.Attributes().GetSubject(th.Context, th.BasicUser.Id, groupID, field.ObjectType)
		if _, notFound := errors.AsType[*store.ErrNotFound](err); notFound {
			return nil, false
		}
		require.NoError(t, err)
		value, held := subject.Attributes[field.Name]
		return value, held
	}

	keepOnly := func(field *model.PropertyField) {
		field.Attrs[model.PropertyFieldAttributeOptions] = []any{map[string]any{"id": keptIDs[0], "name": "kept"}}
	}

	keepOnly(field)
	_, _, appErr = th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
	require.NotNil(t, appErr, "a write judged on a read that predates the added option must not replace it")
	assert.Equal(t, http.StatusConflict, appErr.StatusCode)

	current, appErr := th.App.GetPropertyField(th.Context, groupID, field.ID)
	require.Nil(t, appErr)
	currentIDs, ok := optionIDs(current)
	require.True(t, ok)
	assert.ElementsMatch(t, []string{keptIDs[0], added.ID}, currentIDs, "the conflicting write should have left the options alone")
	value, ok := projected(t)
	require.True(t, ok)
	assert.Equal(t, "added", value)

	// A retry reads the added option, so dropping it is seen and refreshes the view.
	keepOnly(current)
	_, _, appErr = th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{current}, false, "")
	require.Nil(t, appErr)
	_, ok = projected(t)
	assert.False(t, ok, "the attribute holding the dropped option should be gone from the user view")
}

func TestDropsOptions(t *testing.T) {
	withOptions := func(ids ...string) *model.PropertyField {
		options := make([]any, 0, len(ids))
		for _, id := range ids {
			options = append(options, map[string]any{"id": id, "name": id})
		}
		return &model.PropertyField{
			Type:  model.PropertyFieldTypeSelect,
			Attrs: model.StringInterface{model.PropertyFieldAttributeOptions: options},
		}
	}
	withheld := &model.PropertyField{
		Type:  model.PropertyFieldTypeSelect,
		Attrs: model.StringInterface{model.PropertyFieldAttributeOptionsOmitted: true},
	}
	text := &model.PropertyField{Type: model.PropertyFieldTypeText}

	for _, tc := range []struct {
		name                    string
		incoming, before, after *model.PropertyField
		want                    bool
	}{
		{"an option left out of the list", withOptions("a"), withOptions("a", "b"), withOptions("a"), true},
		{"every option kept, one added", withOptions("a", "b", "c"), withOptions("a", "b"), withOptions("a", "b", "c"), false},
		{"a write carrying no option list", withheld, withOptions("a", "b"), withOptions("a", "b"), false},
		{"a write to a type without options", text, withOptions("a", "b"), text, false},
		{"a withheld list before the write cannot be compared", withOptions("a"), withheld, withOptions("a"), true},
		{"a field that was not read before the write", withOptions("a"), nil, withOptions("a"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, dropsOptions(tc.incoming, tc.before, tc.after))
		})
	}
}

func TestCheckRequiredAttributeTransitionStaleRequiredRead(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ChannelAttributes = true
		cfg.FeatureFlags.ChannelAttributesRequired = true
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		Name:       "a" + model.NewId(),
		Type:       model.PropertyFieldTypeText,
		GroupID:    group.ID,
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{},
	}, false, "")
	require.Nil(t, appErr)

	// What a lagging replica would hand back after Required was turned off.
	withRequired := func() *model.PropertyField {
		copied := *field
		copied.Attrs = model.StringInterface{model.PropertyFieldAttrRequired: true}
		return &copied
	}

	err := th.App.checkRequiredAttributeTransition(th.Context, "test", group.ID, withRequired(), withRequired())
	var conflict *model.AppError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, "api.property_field.required.channels_missing_values.app_error", conflict.Id)
}

// TestUpdatePropertyField_MaskedCallerEcho covers a caller whose view of a
// masked field lists only some of its options. Sending that view back with an
// edit is not a change to the option list, so the options the caller cannot see
// survive; anything else in the list is a change, and is refused.
func TestUpdatePropertyField_MaskedCallerEcho(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PropertyFieldRank = true
	})

	group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{
		Name:    "test_masked_echo_" + model.NewId(),
		Version: model.PropertyGroupVersionV3,
	})
	require.Nil(t, appErr)
	groupID := group.ID

	callerCtx := RequestContextWithCallerID(th.Context, th.SystemAdminUser.Id)
	adminCtx := RequestContextWithCallerID(th.Context, model.CallerIDLocalAdmin)

	maskedPermissions := func() *model.Permissions {
		return &model.Permissions{
			Restrictions: &model.Restrictions{
				Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
				Value:  model.ReadWrite{Read: model.PermissionLevelMember, Write: model.PermissionLevelSysadmin},
				Option: model.ReadWrite{Read: model.PermissionLevelMember, Write: model.PermissionLevelSysadmin},
			},
			Masking: &model.Masking{},
		}
	}

	// newField stores a masked field with options Alpha and Beta. When holdsAlpha
	// is set the system admin holds Alpha, so their view of the field lists it
	// alone; otherwise their view lists nothing.
	newField := func(t *testing.T, fieldType model.PropertyFieldType, holdsAlpha bool) (*model.PropertyField, string) {
		t.Helper()
		options := []any{map[string]any{"name": "Alpha"}, map[string]any{"name": "Beta"}}
		if fieldType == model.PropertyFieldTypeRank {
			options = []any{map[string]any{"name": "Alpha", "rank": 1}, map[string]any{"name": "Beta", "rank": 2}}
		}
		created, appErr := th.App.CreatePropertyField(adminCtx, &model.PropertyField{
			GroupID:     groupID,
			Name:        "masked_" + model.NewId(),
			Type:        fieldType,
			ObjectType:  model.PropertyFieldObjectTypeUser,
			TargetType:  "system",
			Attrs:       model.StringInterface{model.PropertyFieldAttributeOptions: options},
			Permissions: maskedPermissions(),
		}, false, "")
		require.Nil(t, appErr)

		stored, err := th.Store.PropertyField().Get(th.Context, groupID, created.ID)
		require.NoError(t, err)
		alphaID := optionIDByName(t, stored, "Alpha")
		if holdsAlpha {
			_, err = th.Store.PropertyValue().Create(&model.PropertyValue{
				GroupID:    groupID,
				FieldID:    stored.ID,
				TargetType: "user",
				TargetID:   th.SystemAdminUser.Id,
				Value:      json.RawMessage(`"` + alphaID + `"`),
			})
			require.NoError(t, err)
		}
		return stored, alphaID
	}
	// servedView is the field as the caller reads it, round-tripped through JSON
	// the way a request body arrives.
	servedView := func(t *testing.T, id string) *model.PropertyField {
		t.Helper()
		served, appErr := th.App.GetPropertyField(callerCtx, groupID, id)
		require.Nil(t, appErr)
		var decoded model.PropertyField
		body, err := json.Marshal(served)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &decoded))
		return &decoded
	}
	requireStoredOptions := func(t *testing.T, id string, names ...string) {
		t.Helper()
		stored, err := th.Store.PropertyField().Get(th.Context, groupID, id)
		require.NoError(t, err)
		var got []string
		for _, option := range stored.Attrs[model.PropertyFieldAttributeOptions].([]any) {
			got = append(got, option.(map[string]any)["name"].(string))
		}
		require.ElementsMatch(t, names, got)
	}

	for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeSelect, model.PropertyFieldTypeRank} {
		t.Run(string(fieldType)+": renaming with the served options keeps the hidden ones", func(t *testing.T) {
			stored, _ := newField(t, fieldType, true)
			update := servedView(t, stored.ID)
			require.Len(t, update.Attrs[model.PropertyFieldAttributeOptions], 1)
			update.Name = "renamed_" + model.NewId()

			updated, _, appErr := th.App.UpdatePropertyField(callerCtx, groupID, update, false, "")
			require.Nil(t, appErr)
			require.Equal(t, update.Name, updated.Name)
			requireStoredOptions(t, stored.ID, "Alpha", "Beta")
		})
	}

	t.Run("a caller holding nothing renames with an empty list", func(t *testing.T) {
		stored, _ := newField(t, model.PropertyFieldTypeSelect, false)
		update := servedView(t, stored.ID)
		require.Empty(t, update.Attrs[model.PropertyFieldAttributeOptions])
		update.Name = "renamed_" + model.NewId()

		_, _, appErr := th.App.UpdatePropertyField(callerCtx, groupID, update, false, "")
		require.Nil(t, appErr)
		requireStoredOptions(t, stored.ID, "Alpha", "Beta")
	})

	t.Run("a new option alongside the served ones is refused", func(t *testing.T) {
		stored, _ := newField(t, model.PropertyFieldTypeSelect, true)
		update := servedView(t, stored.ID)
		update.Attrs[model.PropertyFieldAttributeOptions] = append(update.Attrs[model.PropertyFieldAttributeOptions].([]any), map[string]any{"name": "Gamma"})

		_, _, appErr := th.App.UpdatePropertyField(callerCtx, groupID, update, false, "")
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusForbidden, appErr.StatusCode)
		requireStoredOptions(t, stored.ID, "Alpha", "Beta")
	})

	t.Run("relabelling a served option is refused", func(t *testing.T) {
		stored, _ := newField(t, model.PropertyFieldTypeSelect, true)
		update := servedView(t, stored.ID)
		update.Attrs[model.PropertyFieldAttributeOptions].([]any)[0].(map[string]any)["name"] = "Relabelled"

		_, _, appErr := th.App.UpdatePropertyField(callerCtx, groupID, update, false, "")
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusForbidden, appErr.StatusCode)
		requireStoredOptions(t, stored.ID, "Alpha", "Beta")
	})

	t.Run("a batch judges each field on its own", func(t *testing.T) {
		echoed, _ := newField(t, model.PropertyFieldTypeSelect, true)
		changed, _ := newField(t, model.PropertyFieldTypeSelect, true)
		echoUpdate := servedView(t, echoed.ID)
		echoUpdate.Name = "renamed_" + model.NewId()
		changeUpdate := servedView(t, changed.ID)
		changeUpdate.Attrs[model.PropertyFieldAttributeOptions] = []any{}

		_, _, appErr := th.App.UpdatePropertyFields(callerCtx, groupID, []*model.PropertyField{echoUpdate, changeUpdate}, false, "")
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusForbidden, appErr.StatusCode)
		requireStoredOptions(t, changed.ID, "Alpha", "Beta")

		_, _, appErr = th.App.UpdatePropertyFields(callerCtx, groupID, []*model.PropertyField{echoUpdate}, false, "")
		require.Nil(t, appErr)
		requireStoredOptions(t, echoed.ID, "Alpha", "Beta")
	})

	t.Run("a linked field on a masked template renames with or without the served list", func(t *testing.T) {
		template, appErr := th.App.CreatePropertyField(adminCtx, &model.PropertyField{
			GroupID:     groupID,
			Name:        "tmpl_" + model.NewId(),
			Type:        model.PropertyFieldTypeSelect,
			ObjectType:  model.PropertyFieldObjectTypeTemplate,
			TargetType:  "system",
			Attrs:       model.StringInterface{model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Alpha"}, map[string]any{"name": "Beta"}}},
			Permissions: maskedPermissions(),
		}, false, "")
		require.Nil(t, appErr)
		templateID := template.ID
		newLinked := func(t *testing.T, holdsAlpha bool) *model.PropertyField {
			t.Helper()
			linked, linkedErr := th.App.CreatePropertyField(adminCtx, &model.PropertyField{
				GroupID:       groupID,
				Name:          "linked_" + model.NewId(),
				Type:          model.PropertyFieldTypeSelect,
				ObjectType:    model.PropertyFieldObjectTypeUser,
				TargetType:    "system",
				LinkedFieldID: &templateID,
			}, false, "")
			require.Nil(t, linkedErr)
			if holdsAlpha {
				stored, err := th.Store.PropertyField().Get(th.Context, groupID, linked.ID)
				require.NoError(t, err)
				_, err = th.Store.PropertyValue().Create(&model.PropertyValue{
					GroupID:    groupID,
					FieldID:    linked.ID,
					TargetType: "user",
					TargetID:   th.SystemAdminUser.Id,
					Value:      json.RawMessage(`"` + optionIDByName(t, stored, "Alpha") + `"`),
				})
				require.NoError(t, err)
			}
			return linked
		}

		holder := newLinked(t, true)
		withList := servedView(t, holder.ID)
		require.Len(t, withList.Attrs[model.PropertyFieldAttributeOptions], 1)
		withList.Name = "renamed_" + model.NewId()
		_, _, appErr = th.App.UpdatePropertyField(callerCtx, groupID, withList, false, "")
		require.Nil(t, appErr)
		requireStoredOptions(t, holder.ID, "Alpha", "Beta")

		changed := servedView(t, holder.ID)
		changed.Attrs[model.PropertyFieldAttributeOptions] = []any{map[string]any{"name": "Gamma"}}
		_, _, appErr = th.App.UpdatePropertyField(callerCtx, groupID, changed, false, "")
		require.NotNil(t, appErr)
		requireStoredOptions(t, holder.ID, "Alpha", "Beta")

		empty := newLinked(t, false)
		withoutList := servedView(t, empty.ID)
		delete(withoutList.Attrs, model.PropertyFieldAttributeOptions)
		withoutList.Name = "renamed_" + model.NewId()
		_, _, appErr = th.App.UpdatePropertyField(callerCtx, groupID, withoutList, false, "")
		require.Nil(t, appErr)
		requireStoredOptions(t, empty.ID, "Alpha", "Beta")
	})

	t.Run("the echo restore reads the stored options from the primary", func(t *testing.T) {
		stored, _ := newField(t, model.PropertyFieldTypeSelect, true)
		update := servedView(t, stored.ID)
		update.Name = "renamed_" + model.NewId()

		originalStore := th.App.Srv().Store()
		th.App.Srv().SetStore(&replicaLagFieldStoreWrapper{Store: originalStore})
		t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

		_, _, appErr := th.App.UpdatePropertyField(callerCtx, groupID, update, false, "")
		require.Nil(t, appErr, "a replica still showing only Alpha must not be what the echo restores")
		requireStoredOptions(t, stored.ID, "Alpha", "Beta")
	})
}

// replicaLagFieldStoreWrapper decorates a Store so that a field read not pinned
// to the primary shows only the field's first option, as a replica that has not
// yet received the other options would.
type replicaLagFieldStoreWrapper struct {
	store.Store
}

func (w *replicaLagFieldStoreWrapper) PropertyField() store.PropertyFieldStore {
	return &replicaLagFieldStore{PropertyFieldStore: w.Store.PropertyField()}
}

type replicaLagFieldStore struct {
	store.PropertyFieldStore
}

func (s *replicaLagFieldStore) GetMany(rctx request.CTX, groupID string, ids []string) ([]*model.PropertyField, error) {
	fields, err := s.PropertyFieldStore.GetMany(rctx, groupID, ids)
	if err != nil || store.HasMaster(rctx.Context()) {
		return fields, err
	}
	stale := make([]*model.PropertyField, len(fields))
	for i, field := range fields {
		c := *field
		c.Attrs = maps.Clone(field.Attrs)
		c.Attrs[model.PropertyFieldAttributeOptions] = field.Attrs[model.PropertyFieldAttributeOptions].([]any)[:1]
		stale[i] = &c
	}
	return stale, nil
}

func optionIDByName(t *testing.T, field *model.PropertyField, name string) string {
	t.Helper()
	for _, option := range field.Attrs[model.PropertyFieldAttributeOptions].([]any) {
		if entry := option.(map[string]any); entry["name"] == name {
			return entry["id"].(string)
		}
	}
	require.FailNow(t, "option not found", name)
	return ""
}

// The per-target cap for post attributes is configured in server.go, and nothing in the
// properties package covers that wiring: a limit registered against the wrong group, or
// added to the hook after AddHook, would leave every test there passing. This exercises the
// real group and the real constant through the app layer.
func TestCreatePropertyField_PostAttributesPerTargetLimit(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	group, appErr := th.App.GetPropertyGroup(th.Context, model.PostAttributesPropertyGroupName)
	require.Nil(t, appErr)

	makeField := func(targetID string) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    group.ID,
			Name:       "attr-" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypePost,
			TargetType: string(model.PropertyFieldTargetLevelChannel),
			TargetID:   targetID,
		}
	}

	channelID := model.NewId()
	for i := range model.PostAttributesMaxFieldsPerTarget {
		_, appErr = th.App.CreatePropertyField(th.Context, makeField(channelID), false, "")
		require.Nil(t, appErr, "field %d of %d should be allowed", i+1, model.PostAttributesMaxFieldsPerTarget)
	}

	t.Run("rejects the field past the cap", func(t *testing.T) {
		_, appErr := th.App.CreatePropertyField(th.Context, makeField(channelID), false, "")
		require.NotNil(t, appErr)
		assert.Equal(t, "app.property_field.create.target_limit_reached.app_error", appErr.Id)
		// Not 500: the caller asked for something the server can explain, so the sentinel
		// must be mapped in mapPropertyServiceError.
		assert.Equal(t, http.StatusUnprocessableEntity, appErr.StatusCode)
	})

	t.Run("a full channel does not consume another channel's allowance", func(t *testing.T) {
		_, appErr := th.App.CreatePropertyField(th.Context, makeField(model.NewId()), false, "")
		require.Nil(t, appErr)
	})
}

func TestUpdatePropertyFieldsInvalidation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	newSelectField := func(t *testing.T) *model.PropertyField {
		t.Helper()
		created, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    groupID,
			Name:       "select_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Air"}, map[string]any{"name": "Sea"}},
			},
		}, false, "")
		require.Nil(t, appErr)

		stored, err := th.Store.PropertyField().Get(th.Context, groupID, created.ID)
		require.NoError(t, err)
		return stored
	}

	markViewsFresh := func() {
		ch := th.App.Srv().Channels()
		ch.attributeViewRefreshMut.Lock()
		ch.attributeViewRefreshLast = time.Now()
		ch.attributeViewRefreshMut.Unlock()
	}
	viewsStillFresh := func() bool {
		ch := th.App.Srv().Channels()
		ch.attributeViewRefreshMut.Lock()
		defer ch.attributeViewRefreshMut.Unlock()
		return !ch.attributeViewRefreshLast.IsZero()
	}

	setupMock := func(t *testing.T) *mocks.AccessControlServiceInterface {
		t.Helper()
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })
		return mockACS
	}

	t.Run("a sort_order-only update drops no access control cache and still sends the event", func(t *testing.T) {
		field := newSelectField(t)
		mockACS := setupMock(t)
		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPropertyFieldUpdated})
		defer closeWS()
		markViewsFresh()

		field.Attrs[model.PropertyFieldAttrSortOrder] = float64(4)
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
		require.Nil(t, appErr)

		mockACS.AssertNotCalled(t, "OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything)
		assert.True(t, viewsStillFresh(), "the attribute views must not be marked stale")

		select {
		case event := <-messages:
			assert.Equal(t, model.WebsocketEventPropertyFieldUpdated, event.EventType())
		case <-time.After(5 * time.Second):
			require.Fail(t, "the property_field_updated event was not published")
		}
	})

	t.Run("a display name change drops the caches as before", func(t *testing.T) {
		field := newSelectField(t)
		mockACS := setupMock(t)
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, field.ID).Return().Once()
		markViewsFresh()

		field.Attrs[model.PropertyFieldAttrDisplayName] = "Programs"
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "")
		require.Nil(t, appErr)

		mockACS.AssertExpectations(t)
		assert.False(t, viewsStillFresh(), "the attribute views must be marked stale")
	})

	t.Run("a batch with one affecting field drops the caches for every field in it", func(t *testing.T) {
		inert := newSelectField(t)
		affecting := newSelectField(t)
		mockACS := setupMock(t)
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, inert.ID).Return().Once()
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, affecting.ID).Return().Once()
		markViewsFresh()

		inert.Attrs[model.PropertyFieldAttrSortOrder] = float64(2)
		affecting.Name = "renamed_" + model.NewId()
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{inert, affecting}, false, "")
		require.Nil(t, appErr)

		mockACS.AssertExpectations(t)
		assert.False(t, viewsStillFresh())
	})

	t.Run("a batch of only sort_order changes drops nothing", func(t *testing.T) {
		first := newSelectField(t)
		second := newSelectField(t)
		mockACS := setupMock(t)
		markViewsFresh()

		first.Attrs[model.PropertyFieldAttrSortOrder] = float64(1)
		second.Attrs[model.PropertyFieldAttrSortOrder] = float64(0)
		_, _, appErr := th.App.UpdatePropertyFields(th.Context, groupID, []*model.PropertyField{first, second}, false, "")
		require.Nil(t, appErr)

		mockACS.AssertNotCalled(t, "OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything)
		assert.True(t, viewsStillFresh())
	})
}

func TestUpdatePropertyFieldsExpectedUpdateAt(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	groupID := registerTestPropertyGroup(t, th)

	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    groupID,
		Name:       "expected_" + model.NewId(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)

	t.Run("an UpdateAt that no longer matches is a conflict and writes nothing", func(t *testing.T) {
		stale := *field
		stale.Attrs = model.StringInterface{model.PropertyFieldAttrSortOrder: float64(8)}

		_, _, err := th.App.updatePropertyFields(th.Context, groupID, []*model.PropertyField{&stale}, false, "", map[string]int64{field.ID: field.UpdateAt - 1})
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)

		stored, getErr := th.Store.PropertyField().Get(th.Context, groupID, field.ID)
		require.NoError(t, getErr)
		assert.NotContains(t, stored.Attrs, model.PropertyFieldAttrSortOrder)
	})

	t.Run("a field missing from the expected set is a conflict", func(t *testing.T) {
		_, _, err := th.App.updatePropertyFields(th.Context, groupID, []*model.PropertyField{field}, false, "", map[string]int64{})
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, http.StatusConflict, appErr.StatusCode)
	})

	t.Run("a matching UpdateAt writes", func(t *testing.T) {
		updated := *field
		updated.Attrs = model.StringInterface{model.PropertyFieldAttrSortOrder: float64(8)}

		written, _, err := th.App.updatePropertyFields(th.Context, groupID, []*model.PropertyField{&updated}, false, "", map[string]int64{field.ID: field.UpdateAt})
		require.NoError(t, err)
		require.Len(t, written, 1)
		assert.EqualValues(t, float64(8), written[0].Attrs[model.PropertyFieldAttrSortOrder])
	})
}
