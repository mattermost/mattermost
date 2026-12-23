// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	sq "github.com/mattermost/squirrel"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestPropertyValueStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("CreatePropertyValue", func(t *testing.T) { testCreatePropertyValue(t, rctx, ss) })
	t.Run("CreateManyPropertyValues", func(t *testing.T) { testCreateManyPropertyValues(t, rctx, ss) })
	t.Run("CreatePropertyValueWithArray", func(t *testing.T) { testCreatePropertyValueWithArray(t, rctx, ss) })
	t.Run("GetPropertyValue", func(t *testing.T) { testGetPropertyValue(t, rctx, ss, s) })
	t.Run("GetManyPropertyValues", func(t *testing.T) { testGetManyPropertyValues(t, rctx, ss, s) })
	t.Run("UpdatePropertyValue", func(t *testing.T) { testUpdatePropertyValue(t, rctx, ss) })
	t.Run("UpsertPropertyValue", func(t *testing.T) { testUpsertPropertyValue(t, rctx, ss, s) })
	t.Run("DeletePropertyValue", func(t *testing.T) { testDeletePropertyValue(t, rctx, ss) })
	t.Run("SearchPropertyValues", func(t *testing.T) { testSearchPropertyValues(t, rctx, ss, s) })
	t.Run("DeleteForField", func(t *testing.T) { testDeleteForField(t, rctx, ss) })
	t.Run("DeleteForTarget", func(t *testing.T) { testDeleteForTarget(t, rctx, ss) })
	t.Run("PermanentDeleteForTarget", func(t *testing.T) { testPermanentDeleteForTarget(t, rctx, ss) })
	t.Run("DeleteForTargetExceptFields", func(t *testing.T) { testDeleteForTargetExceptFields(t, rctx, ss) })
	t.Run("UpsertIfUnchanged", func(t *testing.T) { testUpsertIfUnchanged(t, rctx, ss) })
	t.Run("UpdateIfUnchanged", func(t *testing.T) { testUpdateIfUnchanged(t, rctx, ss) })
	t.Run("GetReferencedOptionIDs", func(t *testing.T) { testGetReferencedOptionIDs(t, rctx, ss) })
	t.Run("CountForField", func(t *testing.T) { testCountForField(t, rctx, ss) })
	t.Run("ListValuesOutsideOptions", func(t *testing.T) { testListValuesOutsideOptions(t, rctx, ss) })
	t.Run("CountValuesHoldingOptions", func(t *testing.T) { testCountValuesHoldingOptions(t, rctx, ss) })
	t.Run("SelectOptionIDsInUse", func(t *testing.T) { testSelectOptionIDsInUse(t, rctx, ss) })
}

func testCreatePropertyValue(t *testing.T, _ request.CTX, ss store.Store) {
	t.Run("should fail if the property value already has an ID set", func(t *testing.T) {
		newValue := &model.PropertyValue{ID: "sampleid"}
		value, err := ss.PropertyValue().Create(newValue)
		require.Zero(t, value)
		var eii *store.ErrInvalidInput
		require.ErrorAs(t, err, &eii)
	})

	t.Run("should fail if the property value is not valid", func(t *testing.T) {
		newValue := &model.PropertyValue{TargetID: ""}
		value, err := ss.PropertyValue().Create(newValue)
		require.Zero(t, value)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")

		newValue = &model.PropertyValue{TargetID: model.NewId(), TargetType: ""}
		value, err = ss.PropertyValue().Create(newValue)
		require.Zero(t, value)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")
	})

	creatorUserID := model.NewId()

	newValue := &model.PropertyValue{
		TargetID:   model.NewId(),
		TargetType: "test_type",
		GroupID:    model.NewId(),
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"test value"`),
		CreatedBy:  creatorUserID,
		UpdatedBy:  creatorUserID,
	}

	t.Run("should be able to create a property value", func(t *testing.T) {
		value, err := ss.PropertyValue().Create(newValue)
		require.NoError(t, err)
		require.NotZero(t, value.ID)
		require.NotZero(t, value.CreateAt)
		require.NotZero(t, value.UpdateAt)
		require.Zero(t, value.DeleteAt)
		require.Equal(t, creatorUserID, value.CreatedBy)
		require.Equal(t, creatorUserID, value.UpdatedBy)
	})

	t.Run("should enforce the value's uniqueness", func(t *testing.T) {
		newValue.ID = ""
		value, err := ss.PropertyValue().Create(newValue)
		require.Zero(t, value)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
	})

	t.Run("should allow empty CreatedBy and UpdatedBy", func(t *testing.T) {
		valueWithoutTracking := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value without tracking"`),
		}
		value, err := ss.PropertyValue().Create(valueWithoutTracking)
		require.NoError(t, err)
		require.Empty(t, value.CreatedBy)
		require.Empty(t, value.UpdatedBy)
	})
}

func testCreateManyPropertyValues(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("should return nil when given empty slice", func(t *testing.T) {
		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{})
		require.NoError(t, err)
		require.Nil(t, values)
	})

	t.Run("should fail if any property value is not valid", func(t *testing.T) {
		validValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"valid value"`),
		}

		invalidValue := &model.PropertyValue{
			TargetID:   "", // Invalid: empty target ID
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"invalid value"`),
		}

		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{validValue, invalidValue})
		require.Zero(t, values)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")

		// Verify no values were created
		results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
			TargetIDs: []string{validValue.TargetID},
			PerPage:   10,
		})
		require.NoError(t, err)
		require.Empty(t, results)
	})

	t.Run("should be able to create multiple property values", func(t *testing.T) {
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 1"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 2"`),
		}

		value3 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 3"`),
		}

		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{value1, value2, value3})
		require.NoError(t, err)
		require.Len(t, values, 3)

		// Verify all values have IDs and timestamps set
		for i, value := range values {
			require.NotZero(t, value.ID)
			require.NotZero(t, value.CreateAt)
			require.NotZero(t, value.UpdateAt)
			require.Zero(t, value.DeleteAt)
			require.Equal(t, json.RawMessage(fmt.Sprintf(`"value %d"`, i+1)), value.Value)
		}

		// Verify values can be retrieved from database
		retrievedValues, err := ss.PropertyValue().GetMany("", []string{value1.ID, value2.ID, value3.ID})
		require.NoError(t, err)
		require.Len(t, retrievedValues, 3)
	})

	t.Run("should handle array values", func(t *testing.T) {
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`["option1", "option2"]`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`["option3", "option4", "option5"]`),
		}

		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{value1, value2})
		require.NoError(t, err)
		require.Len(t, values, 2)

		// Verify array values are preserved
		var arrayValues1 []string
		require.NoError(t, json.Unmarshal(values[0].Value, &arrayValues1))
		require.Equal(t, []string{"option1", "option2"}, arrayValues1)

		var arrayValues2 []string
		require.NoError(t, json.Unmarshal(values[1].Value, &arrayValues2))
		require.Equal(t, []string{"option3", "option4", "option5"}, arrayValues2)
	})

	t.Run("should enforce uniqueness constraints", func(t *testing.T) {
		groupID := model.NewId()
		targetID := model.NewId()
		fieldID := model.NewId()

		// Create first value
		value1 := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"first value"`),
		}

		_, err := ss.PropertyValue().Create(value1)
		require.NoError(t, err)

		// Try to create duplicate value
		value2 := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"duplicate value"`),
		}

		value3 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"unique value"`),
		}

		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{value2, value3})
		require.Zero(t, values)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)

		// Verify the unique value was not created due to transaction rollback
		results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
			TargetIDs: []string{value3.TargetID},
			PerPage:   10,
		})
		require.NoError(t, err)
		require.Empty(t, results)
	})

	t.Run("should create values with same field but different targets", func(t *testing.T) {
		groupID := model.NewId()
		fieldID := model.NewId()

		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"target 1 value"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"target 2 value"`),
		}

		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{value1, value2})
		require.NoError(t, err)
		require.Len(t, values, 2)

		// Verify both values were created successfully
		for _, value := range values {
			require.NotZero(t, value.ID)
			require.Equal(t, groupID, value.GroupID)
			require.Equal(t, fieldID, value.FieldID)
		}
	})

	t.Run("should create values across different groups", func(t *testing.T) {
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"group 1 value"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"group 2 value"`),
		}

		values, err := ss.PropertyValue().CreateMany([]*model.PropertyValue{value1, value2})
		require.NoError(t, err)
		require.Len(t, values, 2)

		// Verify values are in different groups
		require.NotEqual(t, values[0].GroupID, values[1].GroupID)
		require.Contains(t, string(values[0].Value), "group 1")
		require.Contains(t, string(values[1].Value), "group 2")
	})
}

// insertPropertyValueWithNullColumns inserts a property value row that
// simulates a record created before the migrations that added CreatedBy
// and UpdatedBy columns. Those columns are left NULL so that the store's
// COALESCE logic is exercised.
// Returns groupID, targetID, fieldID, valueID.
func insertPropertyValueWithNullColumns(t *testing.T, ss store.Store, s SqlStore) (string, string, string, string) {
	t.Helper()

	valueID := model.NewId()
	groupID := model.NewId()
	targetID := model.NewId()
	fieldID := model.NewId()
	db := ss.GetInternalMasterDB()

	builder := sq.StatementBuilder.PlaceholderFormat(s.GetQueryPlaceholder()).
		Insert("PropertyValues").
		Columns("ID", "TargetID", "TargetType", "GroupID", "FieldID", "Value", "CreateAt", "UpdateAt", "DeleteAt").
		Values(valueID, targetID, "test_type", groupID, fieldID, `"null-columns-value"`, model.GetMillis(), model.GetMillis(), 0)

	query, args, err := builder.ToSql()
	require.NoError(t, err)

	_, err = db.Exec(query, args...)
	require.NoError(t, err)

	return groupID, targetID, fieldID, valueID
}

func testGetPropertyValue(t *testing.T, _ request.CTX, ss store.Store, s SqlStore) {
	t.Run("should fail on nonexisting value", func(t *testing.T) {
		value, err := ss.PropertyValue().Get("", model.NewId())
		require.Zero(t, value)
		var enf *store.ErrNotFound
		require.ErrorAs(t, err, &enf)
	})

	groupID := model.NewId()
	newValue := &model.PropertyValue{
		TargetID:   model.NewId(),
		TargetType: "test_type",
		GroupID:    groupID,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"test value"`),
	}
	_, err := ss.PropertyValue().Create(newValue)
	require.NoError(t, err)
	require.NotZero(t, newValue.ID)

	t.Run("should be able to retrieve an existing property value", func(t *testing.T) {
		value, err := ss.PropertyValue().Get(groupID, newValue.ID)
		require.NoError(t, err)
		require.Equal(t, newValue.ID, value.ID)
		require.Equal(t, newValue.Value, value.Value)

		// should work without specifying the group ID as well
		value, err = ss.PropertyValue().Get("", newValue.ID)
		require.NoError(t, err)
		require.Equal(t, newValue.ID, value.ID)
		require.Equal(t, newValue.Value, value.Value)
	})

	t.Run("should not be able to retrieve an existing value when specifying a different group ID", func(t *testing.T) {
		value, err := ss.PropertyValue().Get(model.NewId(), newValue.ID)
		require.Zero(t, value)
		var enf *store.ErrNotFound
		require.ErrorAs(t, err, &enf)
	})

	t.Run("should be able to retrieve an existing property value with matching groupID", func(t *testing.T) {
		groupID := model.NewId()
		newValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value with group"`),
		}
		_, err := ss.PropertyValue().Create(newValue)
		require.NoError(t, err)
		require.NotZero(t, newValue.ID)

		value, err := ss.PropertyValue().Get(groupID, newValue.ID)
		require.NoError(t, err)
		require.Equal(t, newValue.ID, value.ID)
		require.Equal(t, newValue.Value, value.Value)
	})

	t.Run("should fail when retrieving a value with non-matching groupID", func(t *testing.T) {
		newValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value with specific group"`),
		}
		_, err := ss.PropertyValue().Create(newValue)
		require.NoError(t, err)
		require.NotZero(t, newValue.ID)

		// Try to get the value with a different group ID
		value, err := ss.PropertyValue().Get(model.NewId(), newValue.ID)
		require.Zero(t, value)
		var enf *store.ErrNotFound
		require.ErrorAs(t, err, &enf)
	})

	t.Run("null columns, before createdBy and updatedBy migrations", func(t *testing.T) {
		groupID, _, _, valueID := insertPropertyValueWithNullColumns(t, ss, s)

		value, err := ss.PropertyValue().Get(groupID, valueID)
		require.NoError(t, err)
		require.Equal(t, valueID, value.ID)
		require.Empty(t, value.CreatedBy)
		require.Empty(t, value.UpdatedBy)
	})
}

func testGetManyPropertyValues(t *testing.T, _ request.CTX, ss store.Store, s SqlStore) {
	t.Run("should fail on nonexisting values", func(t *testing.T) {
		values, err := ss.PropertyValue().GetMany("", []string{model.NewId(), model.NewId()})
		require.Empty(t, values)
		var target *store.ErrResultsMismatch
		require.ErrorAs(t, err, &target)
	})

	groupID := model.NewId()
	newValues := []*model.PropertyValue{}
	for i := range 3 {
		newValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(fmt.Sprintf(`"test value %d"`, i)),
		}
		_, err := ss.PropertyValue().Create(newValue)
		require.NoError(t, err)
		require.NotZero(t, newValue.ID)

		newValues = append(newValues, newValue)
	}

	newValueOutsideGroup := &model.PropertyValue{
		TargetID:   model.NewId(),
		TargetType: "test_type",
		GroupID:    model.NewId(),
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value outside the groupID"`),
	}
	_, err := ss.PropertyValue().Create(newValueOutsideGroup)
	require.NoError(t, err)
	require.NotZero(t, newValueOutsideGroup.ID)

	t.Run("should fail if at least one of the ids is nonexistent", func(t *testing.T) {
		values, err := ss.PropertyValue().GetMany(groupID, []string{newValues[0].ID, newValues[1].ID, model.NewId()})
		require.Empty(t, values)
		var target *store.ErrResultsMismatch
		require.ErrorAs(t, err, &target)
	})

	t.Run("should be able to retrieve existing property values", func(t *testing.T) {
		values, err := ss.PropertyValue().GetMany(groupID, []string{newValues[0].ID, newValues[1].ID, newValues[2].ID})
		require.NoError(t, err)
		require.Len(t, values, 3)
		require.ElementsMatch(t, newValues, values)
	})

	t.Run("should fail if asked for valid IDs but outside the group", func(t *testing.T) {
		values, err := ss.PropertyValue().GetMany(groupID, []string{newValues[0].ID, newValueOutsideGroup.ID})
		require.Empty(t, values)
		var target *store.ErrResultsMismatch
		require.ErrorAs(t, err, &target)
	})

	t.Run("should be able to retrieve existing property values from multiple groups", func(t *testing.T) {
		fields, err := ss.PropertyValue().GetMany("", []string{newValues[0].ID, newValueOutsideGroup.ID})
		require.NoError(t, err)
		require.Len(t, fields, 2)
	})

	t.Run("null columns, before createdBy and updatedBy migrations", func(t *testing.T) {
		groupID, _, _, valueID := insertPropertyValueWithNullColumns(t, ss, s)

		values, err := ss.PropertyValue().GetMany(groupID, []string{valueID})
		require.NoError(t, err)
		require.Len(t, values, 1)
		require.Equal(t, valueID, values[0].ID)
		require.Empty(t, values[0].CreatedBy)
		require.Empty(t, values[0].UpdatedBy)
	})
}

func testUpdatePropertyValue(t *testing.T, _ request.CTX, ss store.Store) {
	t.Run("should fail on nonexisting value", func(t *testing.T) {
		value := &model.PropertyValue{
			ID:         model.NewId(),
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value"`),
			CreateAt:   model.GetMillis(),
		}
		updatedValue, err := ss.PropertyValue().Update("", []*model.PropertyValue{value})
		require.Zero(t, updatedValue)
		require.ErrorContains(t, err, "failed to update, some property values were not found, got 0 of 1")
	})

	t.Run("should fail if the property value is not valid", func(t *testing.T) {
		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value"`),
		}
		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
		require.NotZero(t, value.ID)

		value.TargetID = ""
		updatedValue, err := ss.PropertyValue().Update("", []*model.PropertyValue{value})
		require.Zero(t, updatedValue)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")

		value.TargetID = model.NewId()
		value.GroupID = ""
		updatedValue, err = ss.PropertyValue().Update("", []*model.PropertyValue{value})
		require.Zero(t, updatedValue)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")
	})

	t.Run("should be able to update multiple property values", func(t *testing.T) {
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 1"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 2"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
			require.NotZero(t, value.ID)
		}
		time.Sleep(10 * time.Millisecond)

		value1.Value = json.RawMessage(`"updated value 1"`)
		value2.Value = json.RawMessage(`"updated value 2"`)

		_, err := ss.PropertyValue().Update("", []*model.PropertyValue{value1, value2})
		require.NoError(t, err)

		// Verify first value
		updated1, err := ss.PropertyValue().Get("", value1.ID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"updated value 1"`), updated1.Value)
		require.Greater(t, updated1.UpdateAt, updated1.CreateAt)

		// Verify second value
		updated2, err := ss.PropertyValue().Get("", value2.ID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"updated value 2"`), updated2.Value)
		require.Greater(t, updated2.UpdateAt, updated2.CreateAt)
	})

	t.Run("should not update any values if one update is invalid", func(t *testing.T) {
		// Create two valid values
		groupID := model.NewId()
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Value 1"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Value 2"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		originalUpdateAt1 := value1.UpdateAt
		originalUpdateAt2 := value2.UpdateAt

		// Try to update both value, but make one invalid
		value1.Value = json.RawMessage(`"Valid update"`)
		value2.GroupID = "Invalid ID"

		_, err := ss.PropertyValue().Update("", []*model.PropertyValue{value1, value2})
		require.Error(t, err)
		require.Contains(t, err.Error(), "model.property_value.is_valid.app_error")

		// Check that values were not updated
		updated1, err := ss.PropertyValue().Get("", value1.ID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"Value 1"`), updated1.Value)
		require.Equal(t, originalUpdateAt1, updated1.UpdateAt)

		updated2, err := ss.PropertyValue().Get("", value2.ID)
		require.NoError(t, err)
		require.Equal(t, groupID, updated2.GroupID)
		require.Equal(t, originalUpdateAt2, updated2.UpdateAt)
	})

	t.Run("should not update any values if one update points to a nonexisting one", func(t *testing.T) {
		// Create a valid value
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Value 1"`),
		}

		_, err := ss.PropertyValue().Create(value1)
		require.NoError(t, err)

		originalUpdateAt := value1.UpdateAt

		// Try to update both the valid value and a nonexistent one
		value2 := &model.PropertyValue{
			ID:         model.NewId(),
			TargetID:   model.NewId(),
			CreateAt:   1,
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Value 2"`),
		}

		value1.Value = json.RawMessage(`"Updated Value 1"`)

		_, err = ss.PropertyValue().Update("", []*model.PropertyValue{value1, value2})
		require.Error(t, err)
		require.ErrorContains(t, err, "failed to update, some property values were not found")

		// Check that the valid value was not updated
		updated1, err := ss.PropertyValue().Get("", value1.ID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"Value 1"`), updated1.Value)
		require.Equal(t, originalUpdateAt, updated1.UpdateAt)
	})

	t.Run("should update values with matching groupID", func(t *testing.T) {
		// Create values with the same groupID
		groupID := model.NewId()
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Group Value 1"`),
		}
		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Group Value 2"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		// Update the values with the matching groupID
		value1.Value = json.RawMessage(`"Updated Group Value 1"`)
		value2.Value = json.RawMessage(`"Updated Group Value 2"`)

		updatedValues, err := ss.PropertyValue().Update(groupID, []*model.PropertyValue{value1, value2})
		require.NoError(t, err)
		require.Len(t, updatedValues, 2)

		// Verify the values were updated
		for _, value := range []*model.PropertyValue{value1, value2} {
			updated, err := ss.PropertyValue().Get("", value.ID)
			require.NoError(t, err)
			require.Contains(t, string(updated.Value), "Updated Group Value")
		}
	})

	t.Run("should not update values with non-matching groupID", func(t *testing.T) {
		// Create values with different groupIDs
		groupID1 := model.NewId()
		groupID2 := model.NewId()

		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID1,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Value in Group 1"`),
		}
		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID2,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"Value in Group 2"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		originalValue1 := string(value1.Value)
		originalValue2 := string(value2.Value)

		// Try to update both values but filter by groupID1
		value1.Value = json.RawMessage(`"Updated Value in Group 1"`)
		value2.Value = json.RawMessage(`"Updated Value in Group 2"`)

		_, err := ss.PropertyValue().Update(groupID1, []*model.PropertyValue{value1, value2})
		require.Error(t, err)
		require.ErrorContains(t, err, "failed to update, some property values were not found")

		// Verify neither value was updated due to transaction rollback
		updated1, err := ss.PropertyValue().Get("", value1.ID)
		require.NoError(t, err)
		require.Equal(t, originalValue1, string(updated1.Value))

		updated2, err := ss.PropertyValue().Get("", value2.ID)
		require.NoError(t, err)
		require.Equal(t, originalValue2, string(updated2.Value))
	})

	t.Run("should update UpdatedBy but not CreatedBy on update", func(t *testing.T) {
		creatorUserID := model.NewId()
		updaterUserID := model.NewId()

		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"original value"`),
			CreatedBy:  creatorUserID,
			UpdatedBy:  creatorUserID,
		}

		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)

		// Update the value with a different user
		value.Value = json.RawMessage(`"updated value"`)
		value.UpdatedBy = updaterUserID

		_, err = ss.PropertyValue().Update("", []*model.PropertyValue{value})
		require.NoError(t, err)

		// Verify CreatedBy stays the same but UpdatedBy changes
		fetched, err := ss.PropertyValue().Get("", value.ID)
		require.NoError(t, err)
		require.Equal(t, creatorUserID, fetched.CreatedBy, "CreatedBy should not change on update")
		require.Equal(t, updaterUserID, fetched.UpdatedBy, "UpdatedBy should change on update")
		require.Equal(t, `"updated value"`, string(fetched.Value))
	})

	t.Run("should handle bulk updates with different UpdatedBy values", func(t *testing.T) {
		creatorUserID := model.NewId()
		user1 := model.NewId()
		user2 := model.NewId()
		groupID := model.NewId()

		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 1"`),
			CreatedBy:  creatorUserID,
			UpdatedBy:  creatorUserID,
		}
		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 2"`),
			CreatedBy:  creatorUserID,
			UpdatedBy:  creatorUserID,
		}

		_, err := ss.PropertyValue().Create(value1)
		require.NoError(t, err)
		_, err = ss.PropertyValue().Create(value2)
		require.NoError(t, err)

		// Update with different users
		value1.Value = json.RawMessage(`"value 1 updated"`)
		value1.UpdatedBy = user1
		value2.Value = json.RawMessage(`"value 2 updated"`)
		value2.UpdatedBy = user2

		_, err = ss.PropertyValue().Update("", []*model.PropertyValue{value1, value2})
		require.NoError(t, err)

		// Verify both values have correct UpdatedBy
		fetched1, err := ss.PropertyValue().Get("", value1.ID)
		require.NoError(t, err)
		require.Equal(t, user1, fetched1.UpdatedBy)
		require.Equal(t, creatorUserID, fetched1.CreatedBy)

		fetched2, err := ss.PropertyValue().Get("", value2.ID)
		require.NoError(t, err)
		require.Equal(t, user2, fetched2.UpdatedBy)
		require.Equal(t, creatorUserID, fetched2.CreatedBy)
	})
}

func testUpsertPropertyValue(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("should fail if the property value is not valid", func(t *testing.T) {
		value := &model.PropertyValue{
			TargetID:   "",
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value"`),
		}
		updatedValue, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value})
		require.Zero(t, updatedValue)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")

		value.TargetID = model.NewId()
		value.GroupID = ""
		updatedValue, err = ss.PropertyValue().Upsert([]*model.PropertyValue{value})
		require.Zero(t, updatedValue)
		require.ErrorContains(t, err, "model.property_value.is_valid.app_error")
	})

	t.Run("should be able to insert new property values", func(t *testing.T) {
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 1"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value 2"`),
		}

		values, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value1, value2})
		require.NoError(t, err)
		require.Len(t, values, 2)
		require.NotEmpty(t, values[0].ID)
		require.NotEmpty(t, values[1].ID)
		require.NotZero(t, values[0].CreateAt)
		require.NotZero(t, values[1].CreateAt)

		valuesFromStore, err := ss.PropertyValue().GetMany("", []string{values[0].ID, values[1].ID})
		require.NoError(t, err)
		require.Len(t, valuesFromStore, 2)
	})

	t.Run("should be able to update existing property values", func(t *testing.T) {
		// Create initial value
		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"initial value"`),
		}
		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
		valueID := value.ID

		time.Sleep(10 * time.Millisecond)

		// Update via upsert
		value.ID = ""
		value.Value = json.RawMessage(`"updated value"`)
		values, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value})
		require.NoError(t, err)
		require.Len(t, values, 1)
		require.Equal(t, valueID, values[0].ID)
		require.Equal(t, json.RawMessage(`"updated value"`), values[0].Value)
		require.Greater(t, values[0].UpdateAt, values[0].CreateAt)

		// Verify in database
		updated, err := ss.PropertyValue().Get("", valueID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"updated value"`), updated.Value)
		require.Greater(t, updated.UpdateAt, updated.CreateAt)
	})

	t.Run("should handle mixed insert and update operations", func(t *testing.T) {
		// Create first value
		existingValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"existing value"`),
		}
		_, err := ss.PropertyValue().Create(existingValue)
		require.NoError(t, err)

		// Prepare new value
		newValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"new value"`),
		}

		// Update existing and insert new via upsert
		existingValue.Value = json.RawMessage(`"updated existing"`)
		values, err := ss.PropertyValue().Upsert([]*model.PropertyValue{existingValue, newValue})
		require.NoError(t, err)
		require.Len(t, values, 2)

		// Verify both values
		newValueUpserted, err := ss.PropertyValue().Get("", newValue.ID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"new value"`), newValueUpserted.Value)
		existingValueUpserted, err := ss.PropertyValue().Get("", existingValue.ID)
		require.NoError(t, err)
		require.Equal(t, json.RawMessage(`"updated existing"`), existingValueUpserted.Value)
	})

	t.Run("should not perform any operation if one of the fields is invalid", func(t *testing.T) {
		// Create initial valid value
		existingValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"existing value"`),
		}
		_, err := ss.PropertyValue().Create(existingValue)
		require.NoError(t, err)

		originalValue := *existingValue

		// Prepare an invalid value
		invalidValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    "", // Invalid: empty group ID
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"new value"`),
		}

		// Try to update existing and insert invalid via upsert
		existingValue.Value = json.RawMessage(`"should not update"`)
		_, err = ss.PropertyValue().Upsert([]*model.PropertyValue{existingValue, invalidValue})
		require.Error(t, err)
		require.Contains(t, err.Error(), "model.property_value.is_valid.app_error")

		// Verify the existing value was not changed
		retrieved, err := ss.PropertyValue().Get("", existingValue.ID)
		require.NoError(t, err)
		require.Equal(t, originalValue.Value, retrieved.Value)
		require.Equal(t, originalValue.UpdateAt, retrieved.UpdateAt)

		// Verify the invalid value was not inserted
		results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
			TargetIDs: []string{invalidValue.TargetID},
			PerPage:   10,
		})
		require.NoError(t, err)
		require.Empty(t, results)
	})

	t.Run("should track UpdatedBy in Upsert operations", func(t *testing.T) {
		creatorUserID := model.NewId()
		updaterUserID := model.NewId()
		groupID := model.NewId()
		targetID := model.NewId()
		fieldID := model.NewId()

		// First upsert (insert)
		value1 := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"initial value"`),
			CreatedBy:  creatorUserID,
			UpdatedBy:  creatorUserID,
		}

		upserted1, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value1})
		require.NoError(t, err)
		require.Len(t, upserted1, 1)
		require.Equal(t, creatorUserID, upserted1[0].CreatedBy)
		require.Equal(t, creatorUserID, upserted1[0].UpdatedBy)

		// Second upsert (update) - same target, group, and field
		value2 := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"updated via upsert"`),
			UpdatedBy:  updaterUserID,
		}

		upserted2, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value2})
		require.NoError(t, err)
		require.Len(t, upserted2, 1)

		// Verify UpdatedBy changed but CreatedBy remained
		fetched, err := ss.PropertyValue().Get("", upserted2[0].ID)
		require.NoError(t, err)
		require.Equal(t, creatorUserID, fetched.CreatedBy, "CreatedBy should remain from initial insert")
		require.Equal(t, updaterUserID, fetched.UpdatedBy, "UpdatedBy should change on upsert")
		require.Equal(t, `"updated via upsert"`, string(fetched.Value))
	})

	t.Run("should not allow to change created by in upsert operations", func(t *testing.T) {
		creatorUserID := model.NewId()
		differentUserID := model.NewId()
		updaterUserID := model.NewId()
		groupID := model.NewId()
		targetID := model.NewId()
		fieldID := model.NewId()

		// First upsert (insert) with original creator
		value1 := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"initial value"`),
			CreatedBy:  creatorUserID,
			UpdatedBy:  creatorUserID,
		}

		upserted1, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value1})
		require.NoError(t, err)
		require.Len(t, upserted1, 1)
		require.Equal(t, creatorUserID, upserted1[0].CreatedBy)

		// Second upsert (update) - try to change CreatedBy (should be ignored)
		value2 := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"updated via upsert"`),
			CreatedBy:  differentUserID, // Attempting to change CreatedBy
			UpdatedBy:  updaterUserID,
		}

		upserted2, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value2})
		require.NoError(t, err)
		require.Len(t, upserted2, 1)

		// Verify CreatedBy was NOT changed, even though we tried to change it
		fetched, err := ss.PropertyValue().Get("", upserted2[0].ID)
		require.NoError(t, err)
		require.Equal(t, creatorUserID, fetched.CreatedBy, "CreatedBy should remain unchanged even when attempting to modify it via upsert")
		require.Equal(t, updaterUserID, fetched.UpdatedBy, "UpdatedBy should change on upsert")
		require.Equal(t, `"updated via upsert"`, string(fetched.Value))
	})

	t.Run("null columns, upsert conflict path before createdBy and updatedBy migrations", func(t *testing.T) {
		groupID, targetID, fieldID, _ := insertPropertyValueWithNullColumns(t, ss, s)

		// Upsert with the same (GroupID, TargetID, FieldID) to trigger the conflict (update) path.
		// The existing row has NULL CreatedBy/UpdatedBy; the COALESCE in RETURNING must handle them.
		updaterID := model.NewId()
		value := &model.PropertyValue{
			TargetID:   targetID,
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"upserted value"`),
			UpdatedBy:  updaterID,
		}

		upserted, err := ss.PropertyValue().Upsert([]*model.PropertyValue{value})
		require.NoError(t, err)
		require.Len(t, upserted, 1)
		require.Empty(t, upserted[0].CreatedBy)
		require.Equal(t, updaterID, upserted[0].UpdatedBy)
	})
}

func testDeletePropertyValue(t *testing.T, _ request.CTX, ss store.Store) {
	t.Run("should fail on nonexisting value", func(t *testing.T) {
		err := ss.PropertyValue().Delete("", model.NewId())
		var enf *store.ErrNotFound
		require.ErrorAs(t, err, &enf)
	})

	t.Run("should be able to delete an existing property value", func(t *testing.T) {
		newValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value"`),
		}
		value, err := ss.PropertyValue().Create(newValue)
		require.NoError(t, err)
		require.NotEmpty(t, value.ID)

		err = ss.PropertyValue().Delete("", value.ID)
		require.NoError(t, err)

		// Verify the value was soft-deleted
		deletedValue, err := ss.PropertyValue().Get("", value.ID)
		require.NoError(t, err)
		require.NotZero(t, deletedValue.DeleteAt)
	})

	t.Run("should be able to create a new value with the same details as the deleted one", func(t *testing.T) {
		sameDetailsValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"test value"`),
		}
		value, err := ss.PropertyValue().Create(sameDetailsValue)
		require.NoError(t, err)
		require.NotEmpty(t, value.ID)
		require.Equal(t, sameDetailsValue.Value, value.Value)
	})

	t.Run("should be able to delete a value with matching groupID", func(t *testing.T) {
		groupID := model.NewId()
		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value with specific group"`),
		}
		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
		require.NotZero(t, value.ID)

		// Delete with matching groupID
		err = ss.PropertyValue().Delete(groupID, value.ID)
		require.NoError(t, err)

		// Verify the value was soft-deleted
		deletedValue, err := ss.PropertyValue().Get(groupID, value.ID)
		require.NoError(t, err)
		require.NotZero(t, deletedValue.DeleteAt)
	})

	t.Run("should fail when deleting with non-matching groupID", func(t *testing.T) {
		groupID := model.NewId()
		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"another value with specific group"`),
		}
		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
		require.NotZero(t, value.ID)

		// Try to delete with wrong groupID
		err = ss.PropertyValue().Delete(model.NewId(), value.ID)
		require.Error(t, err)
		var enf *store.ErrNotFound
		require.ErrorAs(t, err, &enf)

		// Verify the value was not deleted
		nonDeletedValue, err := ss.PropertyValue().Get(groupID, value.ID)
		require.NoError(t, err)
		require.Zero(t, nonDeletedValue.DeleteAt)
	})
}

func testSearchPropertyValues(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	groupID := model.NewId()
	targetID := model.NewId()
	fieldID := model.NewId()

	// Define test property values
	value1 := &model.PropertyValue{
		GroupID:    groupID,
		TargetID:   targetID,
		TargetType: "test_type",
		FieldID:    fieldID,
		Value:      json.RawMessage(`"value 1"`),
	}

	value2 := &model.PropertyValue{
		GroupID:    groupID,
		TargetID:   targetID,
		TargetType: "other_type",
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 2"`),
	}

	value3 := &model.PropertyValue{
		GroupID:    model.NewId(),
		TargetID:   model.NewId(),
		TargetType: "test_type",
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 3"`),
	}

	value4 := &model.PropertyValue{
		GroupID:    groupID,
		TargetID:   model.NewId(),
		TargetType: "test_type",
		FieldID:    fieldID,
		Value:      json.RawMessage(`"value 4"`),
	}

	for _, value := range []*model.PropertyValue{value1, value2, value3, value4} {
		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
		time.Sleep(10 * time.Millisecond)
	}

	// Delete one value for deletion tests
	require.NoError(t, ss.PropertyValue().Delete("", value4.ID))

	tests := []struct {
		name          string
		opts          model.PropertyValueSearchOpts
		expectedError bool
		expectedIDs   []string
	}{
		{
			name: "negative per_page",
			opts: model.PropertyValueSearchOpts{
				PerPage: -1,
			},
			expectedError: true,
		},
		{
			name: "filter by group_id",
			opts: model.PropertyValueSearchOpts{
				GroupID: groupID,
				PerPage: 10,
			},
			expectedIDs: []string{value1.ID, value2.ID},
		},
		{
			name: "filter by group_id and target_type",
			opts: model.PropertyValueSearchOpts{
				GroupID:    groupID,
				TargetType: "test_type",
				PerPage:    10,
			},
			expectedIDs: []string{value1.ID},
		},
		{
			name: "filter by ids",
			opts: model.PropertyValueSearchOpts{
				IDs:     []string{value1.ID, value3.ID},
				PerPage: 10,
			},
			expectedIDs: []string{value1.ID, value3.ID},
		},
		{
			name: "filter by ids within a group",
			opts: model.PropertyValueSearchOpts{
				GroupID: groupID,
				IDs:     []string{value1.ID, value3.ID},
				PerPage: 10,
			},
			expectedIDs: []string{value1.ID},
		},
		{
			name: "filter by group_id and target_type including deleted",
			opts: model.PropertyValueSearchOpts{
				GroupID:        groupID,
				TargetType:     "test_type",
				IncludeDeleted: true,
				PerPage:        10,
			},
			expectedIDs: []string{value1.ID, value4.ID},
		},
		{
			name: "filter by target_id",
			opts: model.PropertyValueSearchOpts{
				TargetIDs: []string{targetID},
				PerPage:   10,
			},
			expectedIDs: []string{value1.ID, value2.ID},
		},
		{
			name: "filter by group_id and target_id",
			opts: model.PropertyValueSearchOpts{
				GroupID:   groupID,
				TargetIDs: []string{targetID},
				PerPage:   10,
			},
			expectedIDs: []string{value1.ID, value2.ID},
		},
		{
			name: "filter by field_id",
			opts: model.PropertyValueSearchOpts{
				FieldID: fieldID,
				PerPage: 10,
			},
			expectedIDs: []string{value1.ID},
		},
		{
			name: "filter by field_id including deleted",
			opts: model.PropertyValueSearchOpts{
				FieldID:        fieldID,
				IncludeDeleted: true,
				PerPage:        10,
			},
			expectedIDs: []string{value1.ID, value4.ID},
		},
		{
			name: "pagination page 0",
			opts: model.PropertyValueSearchOpts{
				GroupID: groupID,
				PerPage: 1,
			},
			expectedIDs: []string{value1.ID},
		},
		{
			name: "pagination page 1",
			opts: model.PropertyValueSearchOpts{
				GroupID: groupID,
				Cursor: model.PropertyValueSearchCursor{
					CreateAt:        value1.CreateAt,
					PropertyValueID: value1.ID,
				},
				PerPage: 1,
			},
			expectedIDs: []string{value2.ID},
		},
		{
			name: "filter by multiple target_ids",
			opts: model.PropertyValueSearchOpts{
				TargetIDs: []string{targetID, value4.TargetID},
				PerPage:   10,
			},
			expectedIDs: []string{value1.ID, value2.ID},
		},
		{
			name: "filter by multiple target_ids with group filter",
			opts: model.PropertyValueSearchOpts{
				GroupID:   groupID,
				TargetIDs: []string{targetID, value4.TargetID},
				PerPage:   10,
			},
			expectedIDs: []string{value1.ID, value2.ID},
		},
		{
			// Delta mode auto-includes tombstones so the at-or-after-value3
			// cutoff surfaces value4 even after it has been soft-deleted.
			// With `>=` semantics value3 itself is also included.
			name: "filter by SinceUpdateAt timestamp - includes tombstones automatically",
			opts: model.PropertyValueSearchOpts{
				SinceUpdateAt: value3.UpdateAt,
				PerPage:       10,
			},
			expectedIDs: []string{value3.ID, value4.ID},
		},
		{
			// Using value1.UpdateAt+1 demonstrates the `>=` boundary excludes
			// anything strictly before it: value1 is dropped while later rows
			// (including soft-deleted value4) are surfaced.
			name: "filter by SinceUpdateAt timestamp - get values strictly after value1",
			opts: model.PropertyValueSearchOpts{
				SinceUpdateAt: value1.UpdateAt + 1,
				PerPage:       10,
			},
			expectedIDs: []string{value2.ID, value3.ID, value4.ID},
		},
		{
			name: "filter by SinceUpdateAt timestamp with group filter",
			opts: model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value1.UpdateAt + 1,
				PerPage:       10,
			},
			expectedIDs: []string{value2.ID, value4.ID},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			results, err := ss.PropertyValue().SearchPropertyValues(rctx, tc.opts)
			if tc.expectedError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			ids := make([]string, len(results))
			for i, value := range results {
				ids[i] = value.ID
			}
			require.ElementsMatch(t, tc.expectedIDs, ids)
		})
	}

	t.Run("null columns, before createdBy and updatedBy migrations", func(t *testing.T) {
		nullGroupID, _, _, nullValueID := insertPropertyValueWithNullColumns(t, ss, s)

		results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
			GroupID: nullGroupID,
			PerPage: 10,
		})
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, nullValueID, results[0].ID)
		require.Empty(t, results[0].CreatedBy)
		require.Empty(t, results[0].UpdatedBy)
	})

	t.Run("Since", func(t *testing.T) {
		// Controlled fixtures: value1 (untouched), value2 (Update bumps its
		// UpdateAt past value3's), value3 (untouched).
		groupID := model.NewId()

		value1, err := ss.PropertyValue().Create(&model.PropertyValue{
			GroupID:    groupID,
			TargetID:   model.NewId(),
			TargetType: "test_type",
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value1"`),
		})
		require.NoError(t, err)
		time.Sleep(10 * time.Millisecond)

		value2, err := ss.PropertyValue().Create(&model.PropertyValue{
			GroupID:    groupID,
			TargetID:   model.NewId(),
			TargetType: "test_type",
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value2"`),
		})
		require.NoError(t, err)
		time.Sleep(10 * time.Millisecond)

		value3, err := ss.PropertyValue().Create(&model.PropertyValue{
			GroupID:    groupID,
			TargetID:   model.NewId(),
			TargetType: "test_type",
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"value3"`),
		})
		require.NoError(t, err)

		time.Sleep(10 * time.Millisecond)
		value2.Value = json.RawMessage(`"value2_updated"`)
		updatedValues, err := ss.PropertyValue().Update("", []*model.PropertyValue{value2})
		require.NoError(t, err)
		require.Len(t, updatedValues, 1)
		updatedValue2 := updatedValues[0]

		t.Run("SinceUpdateAt filters correctly by UpdateAt", func(t *testing.T) {
			// `>=` semantics: value1 is included at the boundary,
			// plus value3 and the post-update value2.
			results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value1.UpdateAt,
				PerPage:       10,
			})
			require.NoError(t, err)
			require.Len(t, results, 3)

			resultIDs := make([]string, len(results))
			for i, result := range results {
				resultIDs[i] = result.ID
			}
			require.ElementsMatch(t, []string{value1.ID, value2.ID, value3.ID}, resultIDs)
		})

		t.Run("SinceUpdateAt with boundary condition", func(t *testing.T) {
			// `value3.UpdateAt - 1` keeps value3 in the window and value2's
			// post-Update timestamp is even later, so both are returned.
			results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value3.UpdateAt - 1,
				PerPage:       10,
			})
			require.NoError(t, err)
			require.Len(t, results, 2)

			resultIDs := make([]string, len(results))
			for i, result := range results {
				resultIDs[i] = result.ID
			}
			require.ElementsMatch(t, []string{value2.ID, value3.ID}, resultIDs)
		})

		t.Run("SinceUpdateAt at the most recent update returns just that row", func(t *testing.T) {
			// `>=` semantics: querying at the highest UpdateAt in the
			// group returns the row at exactly that timestamp.
			results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: updatedValue2.UpdateAt,
				PerPage:       10,
			})
			require.NoError(t, err)
			require.Len(t, results, 1)
			require.Equal(t, updatedValue2.ID, results[0].ID)
		})

		t.Run("SinceUpdateAt with very recent timestamp", func(t *testing.T) {
			results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: model.GetMillis(),
				PerPage:       10,
			})
			require.NoError(t, err)
			require.Len(t, results, 0)
		})

		t.Run("same-millisecond rows are paged correctly via (UpdateAt, Id) cursor", func(t *testing.T) {
			// Three rows share an UpdateAt (Update assigns one
			// GetMillis() to the whole batch) so the cursor must use
			// (UpdateAt, Id) to disambiguate.
			tieGroup := model.NewId()
			tieValues := make([]*model.PropertyValue, 0, 3)
			for i := range 3 {
				v, cerr := ss.PropertyValue().Create(&model.PropertyValue{
					GroupID:    tieGroup,
					TargetID:   model.NewId(),
					TargetType: "test_type",
					FieldID:    model.NewId(),
					Value:      json.RawMessage(`"v` + string(rune('0'+i)) + `"`),
				})
				require.NoError(t, cerr)
				tieValues = append(tieValues, v)
				time.Sleep(2 * time.Millisecond)
			}

			for _, v := range tieValues {
				v.Value = json.RawMessage(`"bumped"`)
			}
			updated, err := ss.PropertyValue().Update("", tieValues)
			require.NoError(t, err)
			require.Len(t, updated, 3)
			tieUpdateAt := updated[0].UpdateAt
			require.Equal(t, tieUpdateAt, updated[1].UpdateAt)
			require.Equal(t, tieUpdateAt, updated[2].UpdateAt)

			page1, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       tieGroup,
				SinceUpdateAt: tieUpdateAt,
				PerPage:       2,
			})
			require.NoError(t, err)
			require.Len(t, page1, 2, "boundary row + one more must come back on the first page")

			last := page1[len(page1)-1]
			page2, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       tieGroup,
				SinceUpdateAt: tieUpdateAt,
				Cursor: model.PropertyValueSearchCursor{
					PropertyValueID: last.ID,
					UpdateAt:        last.UpdateAt,
				},
				PerPage: 2,
			})
			require.NoError(t, err)
			require.Len(t, page2, 1)

			seen := map[string]bool{}
			for _, r := range append(page1, page2...) {
				seen[r.ID] = true
			}
			require.Len(t, seen, 3)
			for _, v := range tieValues {
				require.True(t, seen[v.ID], "all tied rows must be returned exactly once across pagination")
			}
		})
	})

	t.Run("DeltaMode", func(t *testing.T) {
		// Fresh fixtures so the tombstone subtest does not poison the Since
		// block above. value2 is later Update'd to push it past value3, then
		// value3 is soft-deleted to verify tombstone auto-inclusion.
		groupID := model.NewId()

		value1, err := ss.PropertyValue().Create(&model.PropertyValue{
			GroupID:    groupID,
			TargetID:   model.NewId(),
			TargetType: "test_type",
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"v1"`),
		})
		require.NoError(t, err)
		time.Sleep(10 * time.Millisecond)

		value2, err := ss.PropertyValue().Create(&model.PropertyValue{
			GroupID:    groupID,
			TargetID:   model.NewId(),
			TargetType: "test_type",
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"v2"`),
		})
		require.NoError(t, err)
		time.Sleep(10 * time.Millisecond)

		value3, err := ss.PropertyValue().Create(&model.PropertyValue{
			GroupID:    groupID,
			TargetID:   model.NewId(),
			TargetType: "test_type",
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`"v3"`),
		})
		require.NoError(t, err)

		time.Sleep(10 * time.Millisecond)
		value2.Value = json.RawMessage(`"v2-updated"`)
		updated, err := ss.PropertyValue().Update("", []*model.PropertyValue{value2})
		require.NoError(t, err)
		require.Len(t, updated, 1)
		value2 = updated[0]

		idsOf := func(values []*model.PropertyValue) []string {
			ids := make([]string, len(values))
			for i, v := range values {
				ids[i] = v.ID
			}
			return ids
		}

		t.Run("orders by UpdateAt ASC, Id ASC", func(t *testing.T) {
			results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value1.UpdateAt,
				PerPage:       10,
			})
			require.NoError(t, err)
			// `>=` semantics: value1 is included at the boundary, then
			// value3 (UpdateAt=t3), then value2 (UpdateAt=t4, bumped
			// by Update).
			require.Equal(t, []string{value1.ID, value3.ID, value2.ID}, idsOf(results))
		})

		t.Run("auto-includes tombstones", func(t *testing.T) {
			time.Sleep(10 * time.Millisecond)
			require.NoError(t, ss.PropertyValue().Delete("", value3.ID))

			results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value1.UpdateAt,
				PerPage:       10,
			})
			require.NoError(t, err)
			// value3 must remain visible after soft-delete — the client
			// needs the tombstone to apply locally. Delete moves
			// UpdateAt with DeleteAt, so value3 now follows value2.
			// `>=` adds value1 at the boundary.
			require.Equal(t, []string{value1.ID, value2.ID, value3.ID}, idsOf(results))
			for _, r := range results {
				if r.ID == value3.ID {
					require.NotZero(t, r.DeleteAt, "value3 should be returned with DeleteAt set")
				}
			}
		})

		t.Run("paginates with cursor UpdateAt", func(t *testing.T) {
			// The order depends on whether the tombstone subtest ran, so
			// pages are compared with an unpaginated read.
			all, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value1.UpdateAt,
				PerPage:       10,
			})
			require.NoError(t, err)
			require.Len(t, all, 3)
			require.Equal(t, value1.ID, all[0].ID, "`>=` includes the boundary row")

			var paged []string
			var cursor model.PropertyValueSearchCursor
			for range len(all) + 1 {
				page, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
					GroupID:       groupID,
					SinceUpdateAt: value1.UpdateAt,
					Cursor:        cursor,
					PerPage:       1,
				})
				require.NoError(t, err)
				if len(page) == 0 {
					break
				}
				require.Len(t, page, 1)
				paged = append(paged, page[0].ID)
				cursor = model.PropertyValueSearchCursor{PropertyValueID: page[0].ID, UpdateAt: page[0].UpdateAt}
			}
			require.Equal(t, idsOf(all), paged)
		})

		t.Run("directory mode rejects cursor_update_at", func(t *testing.T) {
			_, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID: groupID,
				Cursor: model.PropertyValueSearchCursor{
					PropertyValueID: value1.ID,
					UpdateAt:        value1.UpdateAt,
				},
				PerPage: 10,
			})
			require.Error(t, err)
		})

		t.Run("delta mode rejects cursor_create_at", func(t *testing.T) {
			_, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
				GroupID:       groupID,
				SinceUpdateAt: value1.UpdateAt,
				Cursor: model.PropertyValueSearchCursor{
					PropertyValueID: value1.ID,
					CreateAt:        value1.CreateAt,
				},
				PerPage: 10,
			})
			require.Error(t, err)
		})
	})
}

func testCreatePropertyValueWithArray(t *testing.T, _ request.CTX, ss store.Store) {
	t.Run("should create a property value with array", func(t *testing.T) {
		newValue := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`["option1", "option2", "option3"]`),
		}

		value, err := ss.PropertyValue().Create(newValue)
		require.NoError(t, err)
		require.NotZero(t, value.ID)
		require.NotZero(t, value.CreateAt)
		require.NotZero(t, value.UpdateAt)
		require.Zero(t, value.DeleteAt)

		// Verify array values
		var arrayValues []string
		require.NoError(t, json.Unmarshal(value.Value, &arrayValues))
		require.Equal(t, []string{"option1", "option2", "option3"}, arrayValues)
	})

	t.Run("should update array values", func(t *testing.T) {
		value := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    model.NewId(),
			FieldID:    model.NewId(),
			Value:      json.RawMessage(`["initial1", "initial2"]`),
		}

		created, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
		require.NotZero(t, created.ID)

		created.Value = json.RawMessage(`["updated1", "updated2", "updated3"]`)
		updated, err := ss.PropertyValue().Update("", []*model.PropertyValue{created})
		require.NoError(t, err)
		require.NotZero(t, updated)

		// Verify updated array values
		retrieved, err := ss.PropertyValue().Get("", created.ID)
		require.NoError(t, err)
		var arrayValues []string
		require.NoError(t, json.Unmarshal(retrieved.Value, &arrayValues))
		require.Equal(t, []string{"updated1", "updated2", "updated3"}, arrayValues)
	})
}

func testDeleteForField(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("should delete values with matching fieldID and groupID", func(t *testing.T) {
		fieldID := model.NewId()
		groupID := model.NewId()

		// Create test values
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"value 1"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"value 2"`),
		}

		value3 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID,
			FieldID:    model.NewId(), // Different field ID
			Value:      json.RawMessage(`"value 3"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2, value3} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		// Delete values for the field
		err := ss.PropertyValue().DeleteForField(groupID, fieldID)
		require.NoError(t, err)

		// Verify values were soft-deleted
		deletedValues, err := ss.PropertyValue().GetMany(groupID, []string{value1.ID, value2.ID})
		require.NoError(t, err)
		require.Len(t, deletedValues, 2)
		require.NotZero(t, deletedValues[0].DeleteAt)
		require.NotZero(t, deletedValues[1].DeleteAt)

		// Verify value with different field ID was not deleted
		nonDeletedValue, err := ss.PropertyValue().Get(groupID, value3.ID)
		require.NoError(t, err)
		require.Zero(t, nonDeletedValue.DeleteAt)
	})

	t.Run("should not delete values with non-matching groupID", func(t *testing.T) {
		fieldID := model.NewId()
		groupID1 := model.NewId()
		groupID2 := model.NewId()

		// Create values with same fieldID but different groupIDs
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID1,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"group1 value"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID2,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"group2 value"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		// Delete values for the field but only in groupID1
		err := ss.PropertyValue().DeleteForField(groupID1, fieldID)
		require.NoError(t, err)

		// Verify value1 was deleted
		deletedValue, err := ss.PropertyValue().Get(groupID1, value1.ID)
		require.NoError(t, err)
		require.NotZero(t, deletedValue.DeleteAt)

		// Verify value2 was not deleted (different group)
		nonDeletedValue, err := ss.PropertyValue().Get(groupID2, value2.ID)
		require.NoError(t, err)
		require.Zero(t, nonDeletedValue.DeleteAt)
	})

	t.Run("should delete values with empty groupID", func(t *testing.T) {
		fieldID := model.NewId()
		groupID1 := model.NewId()
		groupID2 := model.NewId()

		// Create values with same fieldID but different groupIDs
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID1,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"group1 value 2"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID2,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"group2 value 2"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		// Delete values for the field across all groups (empty groupID)
		err := ss.PropertyValue().DeleteForField("", fieldID)
		require.NoError(t, err)

		// Verify both values were deleted
		opts := model.PropertyValueSearchOpts{
			FieldID:        fieldID,
			IncludeDeleted: true,
			PerPage:        10,
		}

		values, err := ss.PropertyValue().SearchPropertyValues(rctx, opts)
		require.NoError(t, err)

		// Find our two values within the results
		var foundValues []*model.PropertyValue
		for _, v := range values {
			if v.ID == value1.ID || v.ID == value2.ID {
				foundValues = append(foundValues, v)
			}
		}

		require.Len(t, foundValues, 2)
		for _, v := range foundValues {
			require.NotZero(t, v.DeleteAt, "Value should be deleted")
		}
	})

	t.Run("should work with multiple calls targeting different groups", func(t *testing.T) {
		fieldID := model.NewId()
		groupID1 := model.NewId()
		groupID2 := model.NewId()
		groupID3 := model.NewId()

		// Create values with same fieldID across multiple groups
		value1 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID1,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"multi-group test 1"`),
		}

		value2 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID2,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"multi-group test 2"`),
		}

		value3 := &model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "test_type",
			GroupID:    groupID3,
			FieldID:    fieldID,
			Value:      json.RawMessage(`"multi-group test 3"`),
		}

		for _, value := range []*model.PropertyValue{value1, value2, value3} {
			_, err := ss.PropertyValue().Create(value)
			require.NoError(t, err)
		}

		// Delete values for the field but only in groupID1
		err := ss.PropertyValue().DeleteForField(groupID1, fieldID)
		require.NoError(t, err)

		// Delete values for the field but only in groupID2
		err = ss.PropertyValue().DeleteForField(groupID2, fieldID)
		require.NoError(t, err)

		// Verify value1 was deleted
		value1Result, err := ss.PropertyValue().Get(groupID1, value1.ID)
		require.NoError(t, err)
		require.NotZero(t, value1Result.DeleteAt)

		// Verify value2 was deleted
		value2Result, err := ss.PropertyValue().Get(groupID2, value2.ID)
		require.NoError(t, err)
		require.NotZero(t, value2Result.DeleteAt)

		// Verify value3 was not deleted
		value3Result, err := ss.PropertyValue().Get(groupID3, value3.ID)
		require.NoError(t, err)
		require.Zero(t, value3Result.DeleteAt)
	})
}

func testDeleteForTarget(t *testing.T, _ request.CTX, ss store.Store) {
	groupID1 := model.NewId()
	groupID2 := model.NewId()
	groupID3 := model.NewId()
	targetID1 := model.NewId()
	targetID2 := model.NewId()
	targetType := "test_type"

	// Create test values for first group and first target
	value1 := &model.PropertyValue{
		TargetID:   targetID1,
		TargetType: targetType,
		GroupID:    groupID1,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 1"`),
	}

	value2 := &model.PropertyValue{
		TargetID:   targetID1,
		TargetType: targetType,
		GroupID:    groupID1,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 2"`),
	}

	// Create test value for second group but same target
	value3 := &model.PropertyValue{
		TargetID:   targetID1,
		TargetType: targetType,
		GroupID:    groupID2,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 3"`),
	}

	// Create test value for first group but different target
	value4 := &model.PropertyValue{
		TargetID:   targetID2,
		TargetType: targetType,
		GroupID:    groupID1,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 4"`),
	}

	// Create test value with different target type
	value5 := &model.PropertyValue{
		TargetID:   targetID1,
		TargetType: "other_type",
		GroupID:    groupID1,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 5"`),
	}

	// Create test value for third group and first target
	value6 := &model.PropertyValue{
		TargetID:   targetID1,
		TargetType: targetType,
		GroupID:    groupID3,
		FieldID:    model.NewId(),
		Value:      json.RawMessage(`"value 6"`),
	}

	for _, value := range []*model.PropertyValue{value1, value2, value3, value4, value5, value6} {
		_, err := ss.PropertyValue().Create(value)
		require.NoError(t, err)
	}

	t.Run("should return error if targetType or targetID is empty", func(t *testing.T) {
		err := ss.PropertyValue().DeleteForTarget(groupID1, "", targetID1)
		require.Error(t, err)
		var eii *store.ErrInvalidInput
		require.ErrorAs(t, err, &eii)

		err = ss.PropertyValue().DeleteForTarget(groupID1, targetType, "")
		require.Error(t, err)
		require.ErrorAs(t, err, &eii)

		// Verify values were not deleted
		values, err := ss.PropertyValue().GetMany("", []string{value1.ID, value2.ID})
		require.NoError(t, err)
		require.NotZero(t, values)
		require.Len(t, values, 2)
	})

	t.Run("should delete only property values for a target within the specified group", func(t *testing.T) {
		// Delete values for the first target in first group
		err := ss.PropertyValue().DeleteForTarget(groupID1, targetType, targetID1)
		require.NoError(t, err)

		deletedValues, err := ss.PropertyValue().GetMany("", []string{value1.ID, value2.ID})
		require.NoError(t, err)
		for _, v := range deletedValues {
			require.NotZero(t, v.DeleteAt)
			require.Equal(t, v.DeleteAt, v.UpdateAt, "readers of changes by UpdateAt must see the deletion")
		}

		// Verify value from second group was not deleted
		nonDeletedGroupValue, err := ss.PropertyValue().Get("", value3.ID)
		require.NoError(t, err)
		require.NotNil(t, nonDeletedGroupValue)

		// Verify value from first group but different target was not deleted
		nonDeletedTargetValue, err := ss.PropertyValue().Get("", value4.ID)
		require.NoError(t, err)
		require.NotNil(t, nonDeletedTargetValue)

		// Verify value with different target type was not deleted
		nonDeletedTypeValue, err := ss.PropertyValue().Get("", value5.ID)
		require.NoError(t, err)
		require.NotNil(t, nonDeletedTypeValue)
	})

	t.Run("should delete all values for a target regardless of group", func(t *testing.T) {
		err := ss.PropertyValue().DeleteForTarget("", targetType, targetID1)
		require.NoError(t, err)

		deletedValues, err := ss.PropertyValue().GetMany("", []string{value3.ID, value6.ID})
		require.NoError(t, err)
		for _, v := range deletedValues {
			require.NotZero(t, v.DeleteAt)
		}

		// Verify value with different target ID was not deleted
		nonDeletedValue, err := ss.PropertyValue().Get("", value4.ID)
		require.NoError(t, err)
		require.NotNil(t, nonDeletedValue)

		// Verify value with different target type was not deleted
		nonDeletedTypeValue, err := ss.PropertyValue().Get("", value5.ID)
		require.NoError(t, err)
		require.NotNil(t, nonDeletedTypeValue)
	})

	t.Run("a soft-deleted value can be written again", func(t *testing.T) {
		_, err := ss.PropertyValue().Upsert([]*model.PropertyValue{{
			TargetID: targetID1, TargetType: targetType, GroupID: groupID1, FieldID: value1.FieldID, Value: json.RawMessage(`"again"`),
		}})
		require.NoError(t, err)
	})
}

func testPermanentDeleteForTarget(t *testing.T, _ request.CTX, ss store.Store) {
	targetID := model.NewId()
	create := func(target, groupID string) *model.PropertyValue {
		value, err := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID: target, TargetType: "test_type", GroupID: groupID, FieldID: model.NewId(), Value: json.RawMessage(`"v"`),
		})
		require.NoError(t, err)
		return value
	}
	softDeleted := create(targetID, model.NewId())
	live := create(targetID, model.NewId())
	scoped := create(targetID, model.NewId())
	other := create(model.NewId(), model.NewId())
	require.NoError(t, ss.PropertyValue().DeleteForTarget(softDeleted.GroupID, "test_type", targetID))

	exists := func(id string) bool {
		_, err := ss.PropertyValue().Get("", id)
		if err == nil {
			return true
		}
		var nfe *store.ErrNotFound
		require.ErrorAs(t, err, &nfe)
		return false
	}

	var eii *store.ErrInvalidInput
	require.ErrorAs(t, ss.PropertyValue().PermanentDeleteForTarget("", "", targetID), &eii)
	require.ErrorAs(t, ss.PropertyValue().PermanentDeleteForTarget("", "test_type", ""), &eii)

	require.NoError(t, ss.PropertyValue().PermanentDeleteForTarget(scoped.GroupID, "test_type", targetID))
	require.False(t, exists(scoped.ID))
	require.True(t, exists(live.ID), "a group ID limits the delete to that group")
	require.True(t, exists(softDeleted.ID), "a group ID limits the delete to that group")

	require.NoError(t, ss.PropertyValue().PermanentDeleteForTarget("", "test_type", targetID))
	require.False(t, exists(live.ID), "live rows are removed")
	require.False(t, exists(softDeleted.ID), "soft-deleted rows are removed")
	require.True(t, exists(other.ID))
}

func testGetReferencedOptionIDs(t *testing.T, _ request.CTX, ss store.Store) {
	groupID := model.NewId()
	fieldID := model.NewId()

	create := func(t *testing.T, gID, fID string, raw string) *model.PropertyValue {
		t.Helper()
		value, err := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "user",
			GroupID:    gID,
			FieldID:    fID,
			Value:      json.RawMessage(raw),
		})
		require.NoError(t, err)
		return value
	}

	t.Run("should fail without field IDs or with an empty one", func(t *testing.T) {
		for _, fieldIDs := range [][]string{nil, {fieldID, ""}} {
			_, err := ss.PropertyValue().GetReferencedOptionIDs(groupID, fieldIDs)
			var invalidErr *store.ErrInvalidInput
			require.ErrorAs(t, err, &invalidErr)
		}
	})

	t.Run("should return an empty slice when no values exist", func(t *testing.T) {
		ids, err := ss.PropertyValue().GetReferencedOptionIDs(groupID, []string{model.NewId()})
		require.NoError(t, err)
		require.Empty(t, ids)
		require.NotNil(t, ids)
	})

	otherFieldID := model.NewId()
	optA, optB, optC, optD, optE := model.NewId(), model.NewId(), model.NewId(), model.NewId(), model.NewId()
	create(t, groupID, fieldID, `["`+optA+`", "`+optB+`"]`)
	create(t, groupID, fieldID, `["`+optB+`"]`)
	scalar := create(t, groupID, fieldID, `"`+optC+`"`)
	deleted := create(t, groupID, fieldID, `["`+optD+`"]`)
	create(t, groupID, fieldID, `[]`)
	create(t, groupID, fieldID, `""`)
	create(t, groupID, fieldID, `null`)
	create(t, groupID, fieldID, `{"nested": "`+optD+`"}`)
	create(t, groupID, otherFieldID, `["`+optB+`", "`+optE+`"]`)
	create(t, groupID, model.NewId(), `["`+optD+`"]`)
	create(t, model.NewId(), fieldID, `["`+optD+`"]`)

	require.NoError(t, ss.PropertyValue().Delete(groupID, deleted.ID))

	t.Run("should return distinct option IDs from array and string values of the field only", func(t *testing.T) {
		ids, err := ss.PropertyValue().GetReferencedOptionIDs(groupID, []string{fieldID})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{optA, optB, optC}, ids)
	})

	t.Run("should combine the values of every field asked for", func(t *testing.T) {
		ids, err := ss.PropertyValue().GetReferencedOptionIDs(groupID, []string{fieldID, otherFieldID})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{optA, optB, optC, optE}, ids)
	})

	t.Run("should ignore soft-deleted values", func(t *testing.T) {
		require.NoError(t, ss.PropertyValue().Delete(groupID, scalar.ID))
		ids, err := ss.PropertyValue().GetReferencedOptionIDs(groupID, []string{fieldID})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{optA, optB}, ids)
	})

	t.Run("should match across groups when the group ID is empty", func(t *testing.T) {
		ids, err := ss.PropertyValue().GetReferencedOptionIDs("", []string{fieldID})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{optA, optB, optD}, ids)
	})
}

func testCountForField(t *testing.T, _ request.CTX, ss store.Store) {
	groupID := model.NewId()
	fieldID := model.NewId()

	put := func(t *testing.T, gID, fID, raw string) *model.PropertyValue {
		t.Helper()
		value, err := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: "user",
			GroupID:    gID,
			FieldID:    fID,
			Value:      json.RawMessage(raw),
		})
		require.NoError(t, err)
		return value
	}

	t.Run("should fail when the field id is empty", func(t *testing.T) {
		var invalidErr *store.ErrInvalidInput
		_, err := ss.PropertyValue().CountForField(groupID, "")
		require.ErrorAs(t, err, &invalidErr)
	})

	t.Run("should count non-empty live rows for the field and ignore empties, other fields, other groups and soft-deletes", func(t *testing.T) {
		n, err := ss.PropertyValue().CountForField(groupID, fieldID)
		require.NoError(t, err)
		require.EqualValues(t, 0, n)

		put(t, groupID, fieldID, `"hello"`)
		put(t, groupID, fieldID, `5`)
		put(t, groupID, fieldID, `null`)
		put(t, groupID, fieldID, `""`)
		put(t, groupID, fieldID, `[]`)
		deleted := put(t, groupID, fieldID, `"gone"`)
		require.NoError(t, ss.PropertyValue().Delete(groupID, deleted.ID))
		put(t, groupID, model.NewId(), `"other-field"`)
		put(t, model.NewId(), fieldID, `"other-group"`)

		n, err = ss.PropertyValue().CountForField(groupID, fieldID)
		require.NoError(t, err)
		require.EqualValues(t, 2, n)

		n, err = ss.PropertyValue().CountForField("", fieldID)
		require.NoError(t, err)
		require.EqualValues(t, 3, n)
	})
}

func testListValuesOutsideOptions(t *testing.T, rctx request.CTX, ss store.Store) {
	groupID := model.NewId()
	fieldID := model.NewId()
	optA, optB, optC := model.NewId(), model.NewId(), model.NewId()
	allowed := []string{optA, optB}

	put := func(t *testing.T, gID, fID, targetType, targetID, raw string) *model.PropertyValue {
		t.Helper()
		value, err := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   targetID,
			TargetType: targetType,
			GroupID:    gID,
			FieldID:    fID,
			Value:      json.RawMessage(raw),
		})
		require.NoError(t, err)
		return value
	}
	// list pages one field's values, as a single query, and returns how many match in all and the
	// page's target IDs.
	list := func(t *testing.T, q store.OutsideOptionsQuery, ranks map[string]int, offset, limit int) (int64, []string) {
		t.Helper()
		counts, values, err := ss.PropertyValue().ListValuesOutsideOptions([]store.OutsideOptionsQuery{q}, ranks, "", offset, limit)
		require.NoError(t, err)
		var n int64
		for _, c := range counts {
			n += c
		}
		targets := make([]string, len(values))
		for i, v := range values {
			targets[i] = v.TargetID
		}
		return n, targets
	}
	count := func(t *testing.T, optionIDs []string, scope *store.PostValueScope, examples int) (int64, []string) {
		t.Helper()
		return list(t, store.OutsideOptionsQuery{GroupID: groupID, FieldID: fieldID, OptionIDs: optionIDs, Scope: scope}, nil, 0, examples)
	}

	t.Run("should fail on input that cannot be counted", func(t *testing.T) {
		var invalidErr *store.ErrInvalidInput

		listOne := func(q store.OutsideOptionsQuery, offset, limit int) error {
			_, _, err := ss.PropertyValue().ListValuesOutsideOptions([]store.OutsideOptionsQuery{q}, nil, "", offset, limit)
			return err
		}

		require.ErrorAs(t, listOne(store.OutsideOptionsQuery{GroupID: groupID, OptionIDs: allowed}, 0, 1), &invalidErr)
		require.ErrorAs(t, listOne(store.OutsideOptionsQuery{GroupID: groupID, FieldID: fieldID, OptionIDs: allowed}, 0, -1), &invalidErr)
		require.ErrorAs(t, listOne(store.OutsideOptionsQuery{GroupID: groupID, FieldID: fieldID, OptionIDs: allowed}, -1, 1), &invalidErr)
		require.ErrorAs(t, listOne(store.OutsideOptionsQuery{GroupID: groupID, FieldID: fieldID, OptionIDs: allowed, Scope: &store.PostValueScope{ChannelValue: optA}}, 0, 1), &invalidErr)
	})

	t.Run("should match nothing without queries", func(t *testing.T) {
		counts, values, err := ss.PropertyValue().ListValuesOutsideOptions(nil, nil, "", 0, 10)
		require.NoError(t, err)
		require.Empty(t, counts)
		require.Empty(t, values)
	})

	t.Run("should count only non-empty values that name an option outside the set", func(t *testing.T) {
		raws := []string{`"` + optA + `"`, `"` + optB + `"`, `"` + optC + `"`, `["` + optA + `","` + optB + `"]`, `["` + optA + `","` + optC + `"]`, `null`, `""`, `[]`}
		targets := make([]string, len(raws))
		for i, raw := range raws {
			targets[i] = model.NewId()
			put(t, groupID, fieldID, "test_type", targets[i], raw)
		}

		n, examples := count(t, allowed, nil, 10)
		require.EqualValues(t, 2, n)
		require.ElementsMatch(t, []string{targets[2], targets[4]}, examples)
		require.True(t, slices.IsSorted(examples))

		n, examples = count(t, allowed, nil, 0)
		require.EqualValues(t, 2, n)
		require.Empty(t, examples)
	})

	t.Run("should count a number or an object and ignore other fields, groups and soft-deleted rows", func(t *testing.T) {
		before, _ := count(t, allowed, nil, 0)

		deleted := put(t, groupID, fieldID, "test_type", model.NewId(), `"`+optC+`"`)
		require.NoError(t, ss.PropertyValue().Delete(groupID, deleted.ID))
		put(t, groupID, model.NewId(), "test_type", model.NewId(), `"`+optC+`"`)
		put(t, model.NewId(), fieldID, "test_type", model.NewId(), `"`+optC+`"`)
		after, _ := count(t, allowed, nil, 0)
		require.Equal(t, before, after)

		put(t, groupID, fieldID, "test_type", model.NewId(), `{"x":1}`)
		put(t, groupID, fieldID, "test_type", model.NewId(), `5`)
		after, _ = count(t, allowed, nil, 0)
		require.Equal(t, before+2, after)
	})

	t.Run("should count every non-empty value when no option is allowed", func(t *testing.T) {
		n, _ := count(t, nil, nil, 0)
		inSet, _ := count(t, allowed, nil, 0)
		require.Greater(t, n, inSet)
		// the live non-empty values: "a", "b", "c", two arrays, {"x":1}, 5
		require.EqualValues(t, 7, n)
	})

	t.Run("should order by rank, highest first, then by target ID, and page", func(t *testing.T) {
		g, f := model.NewId(), model.NewId()
		optD := model.NewId()
		ranks := map[string]int{optA: 1, optC: 3, optD: 2}
		cIDs := []string{model.NewId(), model.NewId()}
		slices.Sort(cIDs)
		for _, id := range cIDs {
			put(t, g, f, "test_type", id, `"`+optC+`"`)
		}
		d := put(t, g, f, "test_type", model.NewId(), `"`+optD+`"`)
		unranked := put(t, g, f, "test_type", model.NewId(), `["`+optC+`"]`)
		q := store.OutsideOptionsQuery{GroupID: g, FieldID: f, OptionIDs: allowed}

		n, targets := list(t, q, ranks, 0, 10)
		require.EqualValues(t, 4, n)
		require.Equal(t, []string{cIDs[0], cIDs[1], d.TargetID, unranked.TargetID}, targets)

		n, targets = list(t, q, ranks, 1, 2)
		require.EqualValues(t, 4, n)
		require.Equal(t, []string{cIDs[1], d.TargetID}, targets)

		n, targets = list(t, q, ranks, 4, 2)
		require.EqualValues(t, 4, n)
		require.Empty(t, targets)

		n, targets = list(t, q, nil, 0, 1)
		require.EqualValues(t, 4, n)
		require.Equal(t, []string{slices.Min([]string{cIDs[0], d.TargetID, unranked.TargetID})}, targets)
	})

	t.Run("should list the values of every query together", func(t *testing.T) {
		g, f1, f2 := model.NewId(), model.NewId(), model.NewId()
		ranks := map[string]int{optA: 1, optB: 2, optC: 3}
		low := put(t, g, f1, "test_type", model.NewId(), `"`+optB+`"`)
		high := put(t, g, f2, "test_type", model.NewId(), `"`+optC+`"`)
		put(t, g, f2, "test_type", model.NewId(), `"`+optA+`"`)

		counts, values, err := ss.PropertyValue().ListValuesOutsideOptions([]store.OutsideOptionsQuery{
			{GroupID: g, FieldID: f1, OptionIDs: []string{optA}},
			{GroupID: g, FieldID: f2, OptionIDs: []string{optA, optB}},
		}, ranks, "", 0, 10)
		require.NoError(t, err)
		require.Equal(t, map[string]int64{"test_type": 2}, counts)
		require.Len(t, values, 2)
		require.Equal(t, high.ID, values[0].ID)
		require.Equal(t, f2, values[0].FieldID)
		require.JSONEq(t, `"`+optC+`"`, string(values[0].Value))
		require.Equal(t, low.ID, values[1].ID)
		require.Equal(t, f1, values[1].FieldID)
	})

	t.Run("should count each target type and page through one", func(t *testing.T) {
		g, channelField, postField := model.NewId(), model.NewId(), model.NewId()
		ranks := map[string]int{optA: 1, optB: 2, optC: 3}
		channels := []string{model.NewId(), model.NewId()}
		slices.Sort(channels)
		for _, id := range channels {
			put(t, g, channelField, model.PropertyValueTargetTypeChannel, id, `"`+optB+`"`)
		}
		post := put(t, g, postField, model.PropertyValueTargetTypePost, model.NewId(), `"`+optC+`"`)
		queries := []store.OutsideOptionsQuery{
			{GroupID: g, FieldID: channelField, OptionIDs: []string{optA}},
			{GroupID: g, FieldID: postField, OptionIDs: []string{optA}},
		}
		all := map[string]int64{model.PropertyValueTargetTypeChannel: 2, model.PropertyValueTargetTypePost: 1}

		counts, values, err := ss.PropertyValue().ListValuesOutsideOptions(queries, ranks, "", 0, 10)
		require.NoError(t, err)
		require.Equal(t, all, counts)
		require.Len(t, values, 3)

		counts, values, err = ss.PropertyValue().ListValuesOutsideOptions(queries, ranks, model.PropertyValueTargetTypeChannel, 1, 10)
		require.NoError(t, err)
		require.Equal(t, all, counts)
		require.Len(t, values, 1)
		require.Equal(t, channels[1], values[0].TargetID)

		counts, values, err = ss.PropertyValue().ListValuesOutsideOptions(queries, ranks, model.PropertyValueTargetTypePost, 0, 10)
		require.NoError(t, err)
		require.Equal(t, all, counts)
		require.Len(t, values, 1)
		require.Equal(t, post.ID, values[0].ID)

		counts, values, err = ss.PropertyValue().ListValuesOutsideOptions(queries, ranks, model.PropertyValueTargetTypeUser, 0, 10)
		require.NoError(t, err)
		require.Equal(t, all, counts)
		require.Empty(t, values)
	})

	t.Run("with a scope", func(t *testing.T) {
		g, f, k := model.NewId(), model.NewId(), model.NewId()
		c1, c2 := model.NewId(), model.NewId()
		post := func(channelID string) *model.Post {
			p, err := ss.Post().Save(rctx, &model.Post{ChannelId: channelID, UserId: model.NewId(), Message: NewTestID()})
			require.NoError(t, err)
			put(t, g, f, model.PropertyValueTargetTypePost, p.Id, `"`+optC+`"`)
			return p
		}
		p1, p2, p3, p4 := post(c1), post(c1), post(c2), post(c1)
		require.NoError(t, ss.Post().Delete(rctx, p4.Id, model.GetMillis(), model.NewId()))
		channelValue := put(t, g, f, model.PropertyValueTargetTypeChannel, c1, `"`+optC+`"`)
		put(t, g, k, model.PropertyValueTargetTypeChannel, c1, `"`+optA+`"`)

		countScope := func(t *testing.T, scope *store.PostValueScope) (int64, []string) {
			t.Helper()
			return list(t, store.OutsideOptionsQuery{GroupID: g, FieldID: f, OptionIDs: allowed, Scope: scope}, nil, 0, 10)
		}

		t.Run("should count the value on a channel only without a scope", func(t *testing.T) {
			n, targets := countScope(t, nil)
			require.EqualValues(t, 5, n)
			require.Contains(t, targets, channelValue.TargetID)

			n, targets = countScope(t, &store.PostValueScope{})
			require.EqualValues(t, 3, n)
			require.ElementsMatch(t, []string{p1.Id, p2.Id, p3.Id}, targets)
		})

		t.Run("should keep posts of the given channel", func(t *testing.T) {
			n, targets := countScope(t, &store.PostValueScope{ChannelID: c1})
			require.EqualValues(t, 2, n)
			require.ElementsMatch(t, []string{p1.Id, p2.Id}, targets)
		})

		t.Run("should keep posts by the value their channel holds", func(t *testing.T) {
			n, targets := countScope(t, &store.PostValueScope{ChannelFieldID: k, ChannelValue: optA})
			require.EqualValues(t, 2, n)
			require.ElementsMatch(t, []string{p1.Id, p2.Id}, targets)

			n, targets = countScope(t, &store.PostValueScope{ChannelFieldID: k})
			require.EqualValues(t, 1, n)
			require.Equal(t, []string{p3.Id}, targets)

			n, _ = countScope(t, &store.PostValueScope{ChannelID: c2, ChannelFieldID: k, ChannelValue: optA})
			require.EqualValues(t, 0, n)
		})

		t.Run("should treat a soft-deleted or empty channel value as no value", func(t *testing.T) {
			old := put(t, g, k, model.PropertyValueTargetTypeChannel, c2, `"`+optA+`"`)
			require.NoError(t, ss.PropertyValue().Delete(g, old.ID))
			n, targets := countScope(t, &store.PostValueScope{ChannelFieldID: k})
			require.EqualValues(t, 1, n)
			require.Equal(t, []string{p3.Id}, targets)

			put(t, g, k, model.PropertyValueTargetTypeChannel, c2, `null`)
			n, targets = countScope(t, &store.PostValueScope{ChannelFieldID: k})
			require.EqualValues(t, 1, n)
			require.Equal(t, []string{p3.Id}, targets)
			n, _ = countScope(t, &store.PostValueScope{ChannelFieldID: k, ChannelValue: optA})
			require.EqualValues(t, 2, n)
		})
	})
}

func testCountValuesHoldingOptions(t *testing.T, rctx request.CTX, ss store.Store) {
	groupID := model.NewId()
	fieldID := model.NewId()
	optA, optB, optC := model.NewId(), model.NewId(), model.NewId()

	put := func(t *testing.T, gID, fID, targetType, targetID, raw string) *model.PropertyValue {
		t.Helper()
		value, err := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   targetID,
			TargetType: targetType,
			GroupID:    gID,
			FieldID:    fID,
			Value:      json.RawMessage(raw),
		})
		require.NoError(t, err)
		return value
	}
	count := func(t *testing.T, optionIDs []string, scope *store.PostValueScope, examples int) (int64, []string) {
		t.Helper()
		n, targets, err := ss.PropertyValue().CountValuesHoldingOptions(groupID, fieldID, optionIDs, scope, examples)
		require.NoError(t, err)
		return n, targets
	}

	t.Run("should fail on input that cannot be counted", func(t *testing.T) {
		var invalidErr *store.ErrInvalidInput

		_, _, err := ss.PropertyValue().CountValuesHoldingOptions(groupID, "", []string{optA}, nil, 1)
		require.ErrorAs(t, err, &invalidErr)

		_, _, err = ss.PropertyValue().CountValuesHoldingOptions(groupID, fieldID, []string{}, nil, 1)
		require.ErrorAs(t, err, &invalidErr)

		_, _, err = ss.PropertyValue().CountValuesHoldingOptions(groupID, fieldID, nil, nil, 1)
		require.ErrorAs(t, err, &invalidErr)

		_, _, err = ss.PropertyValue().CountValuesHoldingOptions(groupID, fieldID, []string{optA}, nil, -1)
		require.ErrorAs(t, err, &invalidErr)

		_, _, err = ss.PropertyValue().CountValuesHoldingOptions(groupID, fieldID, []string{optA}, &store.PostValueScope{ChannelValue: optA}, 1)
		require.ErrorAs(t, err, &invalidErr)
	})

	t.Run("should count the values that name one of the options and nothing else", func(t *testing.T) {
		raws := []string{
			`"` + optA + `"`, `"` + optB + `"`, `"` + optC + `"`,
			`["` + optB + `","` + optC + `"]`, `["` + optA + `","` + optC + `"]`,
			`null`, `""`, `[]`, `5`, `{"` + optA + `":1}`,
		}
		targets := make([]string, len(raws))
		for i, raw := range raws {
			targets[i] = model.NewId()
			put(t, groupID, fieldID, "test_type", targets[i], raw)
		}

		n, examples := count(t, []string{optA}, nil, 10)
		require.EqualValues(t, 2, n)
		require.ElementsMatch(t, []string{targets[0], targets[4]}, examples)
		require.True(t, slices.IsSorted(examples))

		n, _ = count(t, []string{optA, optB}, nil, 0)
		require.EqualValues(t, 4, n)
	})

	t.Run("should ignore other fields, groups and soft-deleted rows", func(t *testing.T) {
		before, _ := count(t, []string{optA}, nil, 0)

		deleted := put(t, groupID, fieldID, "test_type", model.NewId(), `"`+optA+`"`)
		require.NoError(t, ss.PropertyValue().Delete(groupID, deleted.ID))
		put(t, groupID, model.NewId(), "test_type", model.NewId(), `"`+optA+`"`)
		put(t, model.NewId(), fieldID, "test_type", model.NewId(), `"`+optA+`"`)

		after, _ := count(t, []string{optA}, nil, 0)
		require.Equal(t, before, after)
	})

	t.Run("should return the lowest target IDs as examples", func(t *testing.T) {
		g, f := model.NewId(), model.NewId()
		ids := []string{model.NewId(), model.NewId(), model.NewId()}
		for _, id := range ids {
			put(t, g, f, "test_type", id, `"`+optA+`"`)
		}
		slices.Sort(ids)

		n, examples, err := ss.PropertyValue().CountValuesHoldingOptions(g, f, []string{optA}, nil, 1)
		require.NoError(t, err)
		require.EqualValues(t, 3, n)
		require.Equal(t, ids[:1], examples)

		n, examples, err = ss.PropertyValue().CountValuesHoldingOptions(g, f, []string{optA}, nil, 0)
		require.NoError(t, err)
		require.EqualValues(t, 3, n)
		require.Empty(t, examples)
	})

	t.Run("should count values on live posts only with a scope", func(t *testing.T) {
		g, f := model.NewId(), model.NewId()
		channelID := model.NewId()
		post := func() *model.Post {
			p, err := ss.Post().Save(rctx, &model.Post{ChannelId: channelID, UserId: model.NewId(), Message: NewTestID()})
			require.NoError(t, err)
			put(t, g, f, model.PropertyValueTargetTypePost, p.Id, `"`+optA+`"`)
			return p
		}
		live, gone := post(), post()
		require.NoError(t, ss.Post().Delete(rctx, gone.Id, model.GetMillis(), model.NewId()))
		put(t, g, f, model.PropertyValueTargetTypeChannel, channelID, `"`+optA+`"`)

		n, _, err := ss.PropertyValue().CountValuesHoldingOptions(g, f, []string{optA}, nil, 0)
		require.NoError(t, err)
		require.EqualValues(t, 3, n)

		n, examples, err := ss.PropertyValue().CountValuesHoldingOptions(g, f, []string{optA}, &store.PostValueScope{}, 10)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		require.Equal(t, []string{live.Id}, examples)
	})
}

// liveValueRow is the one live value a test field holds for a test target.
type liveValueRow struct {
	groupID, fieldID, targetID string
}

func newLiveValueRow() liveValueRow {
	return liveValueRow{groupID: model.NewId(), fieldID: model.NewId(), targetID: model.NewId()}
}

func (r liveValueRow) value(raw string) *model.PropertyValue {
	return &model.PropertyValue{
		TargetID:   r.targetID,
		TargetType: "test_type",
		GroupID:    r.groupID,
		FieldID:    r.fieldID,
		Value:      json.RawMessage(raw),
	}
}

func (r liveValueRow) key() store.PropertyValueKey {
	return store.PropertyValueKey{FieldID: r.fieldID, TargetID: r.targetID}
}

func (r liveValueRow) stored(t *testing.T, rctx request.CTX, ss store.Store) json.RawMessage {
	t.Helper()
	results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
		GroupID:   r.groupID,
		FieldID:   r.fieldID,
		TargetIDs: []string{r.targetID},
		PerPage:   10,
	})
	require.NoError(t, err)
	if len(results) == 0 {
		return nil
	}
	require.Len(t, results, 1)
	return results[0].Value
}

func testUpsertIfUnchanged(t *testing.T, rctx request.CTX, ss store.Store) {
	seed := func(t *testing.T) liveValueRow {
		row := newLiveValueRow()
		_, err := ss.PropertyValue().Create(row.value(`"a"`))
		require.NoError(t, err)
		return row
	}

	t.Run("should write when the row still holds what was read", func(t *testing.T) {
		row := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`"a"`)}
		values, err := ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(`"b"`)}, read)
		require.NoError(t, err)
		require.Len(t, values, 1)
		require.JSONEq(t, `"b"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should compare as jsonb, so spacing does not matter", func(t *testing.T) {
		row := newLiveValueRow()
		_, err := ss.PropertyValue().Create(row.value(`["x","y"]`))
		require.NoError(t, err)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`["x",   "y"]`)}
		_, err = ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(`["z"]`)}, read)
		require.NoError(t, err)
		require.JSONEq(t, `["z"]`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should refuse when the row holds something else", func(t *testing.T) {
		row := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`"z"`)}
		values, err := ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(`"b"`)}, read)
		require.Nil(t, values)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.JSONEq(t, `"a"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should refuse when no live row was expected but one exists", func(t *testing.T) {
		row := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): nil}
		_, err := ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(`"b"`)}, read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.JSONEq(t, `"a"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should write unconditionally when the key is absent", func(t *testing.T) {
		row := seed(t)
		other := map[store.PropertyValueKey]json.RawMessage{
			{FieldID: model.NewId(), TargetID: row.targetID}: json.RawMessage(`"zzz"`),
		}
		_, err := ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(`"b"`)}, other)
		require.NoError(t, err)
		require.JSONEq(t, `"b"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should insert when there is no live row, whatever was expected", func(t *testing.T) {
		for _, expected := range []json.RawMessage{nil, json.RawMessage(`"a"`)} {
			row := newLiveValueRow()
			read := map[store.PropertyValueKey]json.RawMessage{row.key(): expected}
			_, err := ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(`"b"`)}, read)
			require.NoError(t, err)
			require.JSONEq(t, `"b"`, string(row.stored(t, rctx, ss)))
		}
	})

	t.Run("should write nothing when a later value of the batch conflicts", func(t *testing.T) {
		first := newLiveValueRow()
		second := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{second.key(): json.RawMessage(`"z"`)}
		_, err := ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{first.value(`"b"`), second.value(`"b"`)}, read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.Nil(t, first.stored(t, rctx, ss))
		require.JSONEq(t, `"a"`, string(second.stored(t, rctx, ss)))
	})

	t.Run("should let exactly one of two simultaneous first writes win", func(t *testing.T) {
		for round := range 20 {
			row := newLiveValueRow()
			read := map[store.PropertyValueKey]json.RawMessage{row.key(): nil}
			start := make(chan struct{})
			errs := make([]error, 2)
			var wg sync.WaitGroup
			for i, raw := range []string{`"one"`, `"two"`} {
				wg.Go(func() {
					<-start
					_, errs[i] = ss.PropertyValue().UpsertIfUnchanged([]*model.PropertyValue{row.value(raw)}, read)
				})
			}
			close(start)
			wg.Wait()

			winner := 0
			if errs[0] != nil {
				winner = 1
			}
			require.NoError(t, errs[winner], "round %d", round)
			var ec *store.ErrConflict
			require.ErrorAs(t, errs[1-winner], &ec, "round %d", round)
			require.JSONEq(t, []string{`"one"`, `"two"`}[winner], string(row.stored(t, rctx, ss)), "round %d", round)
		}
	})
}

func testUpdateIfUnchanged(t *testing.T, rctx request.CTX, ss store.Store) {
	seed := func(t *testing.T) (liveValueRow, *model.PropertyValue) {
		row := newLiveValueRow()
		created, err := ss.PropertyValue().Create(row.value(`"a"`))
		require.NoError(t, err)
		return row, created
	}
	withValue := func(v *model.PropertyValue, raw string) []*model.PropertyValue {
		c := *v
		c.Value = json.RawMessage(raw)
		return []*model.PropertyValue{&c}
	}

	t.Run("should write when the row still holds what was read", func(t *testing.T) {
		row, created := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`"a"`)}
		_, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, withValue(created, `"b"`), read)
		require.NoError(t, err)
		require.JSONEq(t, `"b"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should refuse when the row holds something else", func(t *testing.T) {
		row, created := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`"z"`)}
		values, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, withValue(created, `"b"`), read)
		require.Nil(t, values)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.JSONEq(t, `"a"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should write a row that is still not live when no live row was expected", func(t *testing.T) {
		row, created := seed(t)
		require.NoError(t, ss.PropertyValue().Delete(row.groupID, created.ID))
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): nil}
		toWrite := withValue(created, `"b"`)
		toWrite[0].DeleteAt = 0
		_, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, toWrite, read)
		require.NoError(t, err)
		require.JSONEq(t, `"b"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should refuse a live row when no live row was expected", func(t *testing.T) {
		row, created := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): nil}
		_, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, withValue(created, `"b"`), read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.JSONEq(t, `"a"`, string(row.stored(t, rctx, ss)))
	})

	t.Run("should refuse a soft-deleted row when a value was expected", func(t *testing.T) {
		row, created := seed(t)
		require.NoError(t, ss.PropertyValue().Delete(row.groupID, created.ID))
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`"a"`)}
		_, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, withValue(created, `"b"`), read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
	})

	t.Run("should report an ID with no row as a conflict", func(t *testing.T) {
		row, created := seed(t)
		missing := withValue(created, `"b"`)
		missing[0].ID = model.NewId()
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): json.RawMessage(`"a"`)}
		_, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, missing, read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
	})

	t.Run("should behave as Update when the key is absent", func(t *testing.T) {
		row, created := seed(t)
		_, err := ss.PropertyValue().UpdateIfUnchanged(row.groupID, withValue(created, `"b"`), nil)
		require.NoError(t, err)
		require.JSONEq(t, `"b"`, string(row.stored(t, rctx, ss)))

		missing := withValue(created, `"c"`)
		missing[0].ID = model.NewId()
		other := map[store.PropertyValueKey]json.RawMessage{{FieldID: model.NewId(), TargetID: row.targetID}: json.RawMessage(`"zzz"`)}
		_, err = ss.PropertyValue().UpdateIfUnchanged(row.groupID, missing, other)
		require.Error(t, err)
		var ec *store.ErrConflict
		require.NotErrorAs(t, err, &ec)
	})

	t.Run("should write nothing when one value of the batch conflicts", func(t *testing.T) {
		row1, created1 := seed(t)
		row2, created2 := seed(t)
		read := map[store.PropertyValueKey]json.RawMessage{row2.key(): json.RawMessage(`"z"`)}
		batch := append(withValue(created1, `"b"`), withValue(created2, `"b"`)...)
		_, err := ss.PropertyValue().UpdateIfUnchanged("", batch, read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.JSONEq(t, `"a"`, string(row1.stored(t, rctx, ss)))
		require.JSONEq(t, `"a"`, string(row2.stored(t, rctx, ss)))
	})

	t.Run("should report reviving a row beside a live one as a conflict", func(t *testing.T) {
		row, created := seed(t)
		require.NoError(t, ss.PropertyValue().Delete(row.groupID, created.ID))
		_, err := ss.PropertyValue().Create(row.value(`"live"`))
		require.NoError(t, err)
		read := map[store.PropertyValueKey]json.RawMessage{row.key(): nil}
		toWrite := withValue(created, `"b"`)
		toWrite[0].DeleteAt = 0
		_, err = ss.PropertyValue().UpdateIfUnchanged(row.groupID, toWrite, read)
		var ec *store.ErrConflict
		require.ErrorAs(t, err, &ec)
		require.JSONEq(t, `"live"`, string(row.stored(t, rctx, ss)))
	})
}

func testDeleteForTargetExceptFields(t *testing.T, rctx request.CTX, ss store.Store) {
	groupID := model.NewId()
	targetID := model.NewId()
	otherTargetID := model.NewId()
	fieldA, fieldB, fieldC := model.NewId(), model.NewId(), model.NewId()

	seed := func(t *testing.T) {
		for _, tc := range []struct{ target, field string }{
			{targetID, fieldA}, {targetID, fieldB}, {targetID, fieldC}, {otherTargetID, fieldA},
		} {
			_, err := ss.PropertyValue().Create(&model.PropertyValue{
				TargetID: tc.target, TargetType: "test_type", GroupID: groupID, FieldID: tc.field,
				Value: json.RawMessage(`"v"`),
			})
			require.NoError(t, err)
		}
	}
	fieldsOf := func(t *testing.T, target string) []string {
		results, err := ss.PropertyValue().SearchPropertyValues(rctx, model.PropertyValueSearchOpts{
			GroupID: groupID, TargetIDs: []string{target}, PerPage: 10,
		})
		require.NoError(t, err)
		ids := make([]string, len(results))
		for i, r := range results {
			ids[i] = r.FieldID
		}
		return ids
	}

	t.Run("should return error if targetType or targetID is empty", func(t *testing.T) {
		var eii *store.ErrInvalidInput
		require.ErrorAs(t, ss.PropertyValue().DeleteForTargetExceptFields(groupID, "", targetID, nil), &eii)
		require.ErrorAs(t, ss.PropertyValue().DeleteForTargetExceptFields(groupID, "test_type", "", nil), &eii)
	})

	t.Run("should keep the listed fields and delete the rest of the target", func(t *testing.T) {
		seed(t)
		require.NoError(t, ss.PropertyValue().DeleteForTargetExceptFields(groupID, "test_type", targetID, []string{fieldB}))
		require.Equal(t, []string{fieldB}, fieldsOf(t, targetID))
		require.Equal(t, []string{fieldA}, fieldsOf(t, otherTargetID))
	})

	t.Run("should delete every value of the target when nothing is kept", func(t *testing.T) {
		require.NoError(t, ss.PropertyValue().DeleteForTargetExceptFields(groupID, "test_type", targetID, nil))
		require.Empty(t, fieldsOf(t, targetID))
		require.Equal(t, []string{fieldA}, fieldsOf(t, otherTargetID))
	})
}

func testSelectOptionIDsInUse(t *testing.T, _ request.CTX, ss store.Store) {
	groupID := model.NewId()
	fieldID := model.NewId()
	dependentID := model.NewId()
	otherFieldID := model.NewId()

	create := func(t *testing.T, targetType, fID, raw string) *model.PropertyValue {
		t.Helper()
		value, err := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   model.NewId(),
			TargetType: targetType,
			GroupID:    groupID,
			FieldID:    fID,
			Value:      json.RawMessage(raw),
		})
		require.NoError(t, err)
		return value
	}

	selectOpt, multiOpt, linkedOpt, deletedOpt, otherFieldOpt, userOpt, unusedOpt := model.NewId(), model.NewId(), model.NewId(), model.NewId(), model.NewId(), model.NewId(), model.NewId()
	all := []string{selectOpt, multiOpt, linkedOpt, deletedOpt, otherFieldOpt, userOpt, unusedOpt}

	create(t, "channel", fieldID, `"`+selectOpt+`"`)
	create(t, "channel", fieldID, `["`+multiOpt+`", "`+model.NewId()+`"]`)
	create(t, "channel", dependentID, `["`+linkedOpt+`"]`)
	deleted := create(t, "channel", fieldID, `"`+deletedOpt+`"`)
	create(t, "channel", otherFieldID, `"`+otherFieldOpt+`"`)
	create(t, "user", fieldID, `"`+userOpt+`"`)
	create(t, "channel", fieldID, `null`)
	create(t, "channel", fieldID, `""`)
	require.NoError(t, ss.PropertyValue().Delete(groupID, deleted.ID))

	t.Run("should return nothing for empty inputs", func(t *testing.T) {
		ids, err := ss.PropertyValue().SelectOptionIDsInUse(groupID, nil, all)
		require.NoError(t, err)
		require.NotNil(t, ids)
		require.Empty(t, ids)

		ids, err = ss.PropertyValue().SelectOptionIDsInUse(groupID, []string{fieldID}, nil)
		require.NoError(t, err)
		require.NotNil(t, ids)
		require.Empty(t, ids)
	})

	t.Run("should find select and multiselect options of the field", func(t *testing.T) {
		ids, err := ss.PropertyValue().SelectOptionIDsInUse(groupID, []string{fieldID}, all)
		require.NoError(t, err)
		require.ElementsMatch(t, []string{selectOpt, multiOpt}, ids)
	})

	t.Run("should include values held on linked fields", func(t *testing.T) {
		ids, err := ss.PropertyValue().SelectOptionIDsInUse(groupID, []string{fieldID, dependentID}, all)
		require.NoError(t, err)
		require.ElementsMatch(t, []string{selectOpt, multiOpt, linkedOpt}, ids)
	})

	t.Run("should only report the options asked about", func(t *testing.T) {
		ids, err := ss.PropertyValue().SelectOptionIDsInUse(groupID, []string{fieldID, dependentID}, []string{multiOpt, unusedOpt})
		require.NoError(t, err)
		require.Equal(t, []string{multiOpt}, ids)
	})

	t.Run("should return an empty slice when nothing is in use", func(t *testing.T) {
		ids, err := ss.PropertyValue().SelectOptionIDsInUse(groupID, []string{fieldID}, []string{unusedOpt, deletedOpt, userOpt, otherFieldOpt})
		require.NoError(t, err)
		require.NotNil(t, ids)
		require.Empty(t, ids)
	})

	t.Run("should ignore other groups", func(t *testing.T) {
		ids, err := ss.PropertyValue().SelectOptionIDsInUse(model.NewId(), []string{fieldID}, all)
		require.NoError(t, err)
		require.Empty(t, ids)
	})
}
