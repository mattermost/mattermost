// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestGetPropertyFieldValueCount(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "test_properties_value_count", Version: model.PropertyGroupVersionV2})
	require.Nil(t, appErr)

	t.Run("unauthenticated request should fail", func(t *testing.T) {
		client := model.NewAPIv4Client(th.Client.URL)
		_, resp, err := client.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, model.NewId())
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
	})

	t.Run("template object type is rejected before a field lookup", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypeTemplate, model.NewId())
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	created, resp, err := th.SystemAdminClient.CreatePropertyField(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, &model.PropertyField{
		Name:       model.NewId(),
		Type:       model.PropertyFieldTypeText,
		TargetType: "system",
	})
	require.NoError(t, err)
	CheckCreatedStatus(t, resp)

	t.Run("a member cannot count a system-scoped field", func(t *testing.T) {
		_, resp, err := th.Client.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, created.ID)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("object type mismatch is not found", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypePost, created.ID)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})

	t.Run("unknown field is not found", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, model.NewId())
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})

	t.Run("counts non-empty live values and ignores empties and soft-deletes", func(t *testing.T) {
		put := func(raw string) *model.PropertyValue {
			t.Helper()
			value, nErr := th.App.Srv().Store().PropertyValue().Create(&model.PropertyValue{
				TargetID:   model.NewId(),
				TargetType: model.PropertyFieldObjectTypeUser,
				GroupID:    group.ID,
				FieldID:    created.ID,
				Value:      json.RawMessage(raw),
			})
			require.NoError(t, nErr)
			return value
		}
		put(`"alpha"`)
		put(`"beta"`)
		put(`""`)
		put(`[]`)
		gone := put(`"gone"`)
		require.NoError(t, th.App.Srv().Store().PropertyValue().Delete(group.ID, gone.ID))

		count, resp, err := th.SystemAdminClient.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, created.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.EqualValues(t, 2, count.Count)
	})

	t.Run("a soft-deleted field is not found", func(t *testing.T) {
		resp, err := th.SystemAdminClient.DeletePropertyField(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, created.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		_, resp, err = th.SystemAdminClient.GetPropertyFieldValueCount(context.Background(), group.Name, model.PropertyFieldObjectTypeUser, created.ID)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})
}
