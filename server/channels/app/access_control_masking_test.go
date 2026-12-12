// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

// Note: tests for field.GetAccessMode() live in model/property_access_test.go,
// where the method is defined (TestPropertyFieldGetAccessMode).

func TestExtractVisibleOptionNames(t *testing.T) {
	t.Run("extracts names from valid options", func(t *testing.T) {
		field := &model.PropertyField{
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": "id1", "name": "Alpha", "color": "red"},
					map[string]any{"id": "id2", "name": "Bravo", "color": "blue"},
				},
			},
		}

		names := extractVisibleOptionNames(field)
		assert.Len(t, names, 2)
		assert.Contains(t, names, "Alpha")
		assert.Contains(t, names, "Bravo")
	})

	t.Run("returns empty set for nil attrs", func(t *testing.T) {
		field := &model.PropertyField{Attrs: nil}
		names := extractVisibleOptionNames(field)
		assert.Empty(t, names)
	})

	t.Run("returns empty set for empty options", func(t *testing.T) {
		field := &model.PropertyField{
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{},
			},
		}
		names := extractVisibleOptionNames(field)
		assert.Empty(t, names)
	})

	t.Run("skips options without name field", func(t *testing.T) {
		field := &model.PropertyField{
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": "id1", "name": "Alpha"},
					map[string]any{"id": "id2"}, // no name
				},
			},
		}
		names := extractVisibleOptionNames(field)
		assert.Len(t, names, 1)
		assert.Contains(t, names, "Alpha")
	})

	t.Run("skips empty name", func(t *testing.T) {
		field := &model.PropertyField{
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": "id1", "name": ""},
				},
			},
		}
		names := extractVisibleOptionNames(field)
		assert.Empty(t, names)
	})
}

func TestFilterConditionValues(t *testing.T) {
	t.Run("multi-value: filters to visible only, sets HasMaskedValues", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Program",
			Operator:      "in",
			Value:         []any{"Alpha", "Bravo", "Charlie"},
			ValueType:     model.LiteralValue,
			AttributeType: "multiselect",
		}

		visibleNames := map[string]struct{}{"Alpha": {}}
		filterConditionValues(condition, visibleNames)

		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Equal(t, []any{"Alpha"}, values)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("multi-value: all visible, no masking", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Program",
			Operator:      "in",
			Value:         []any{"Alpha", "Bravo"},
			ValueType:     model.LiteralValue,
			AttributeType: "multiselect",
		}

		visibleNames := map[string]struct{}{"Alpha": {}, "Bravo": {}}
		filterConditionValues(condition, visibleNames)

		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Equal(t, []any{"Alpha", "Bravo"}, values)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("multi-value: none visible, all masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Program",
			Operator:      "in",
			Value:         []any{"Alpha", "Bravo"},
			ValueType:     model.LiteralValue,
			AttributeType: "multiselect",
		}

		visibleNames := map[string]struct{}{}
		filterConditionValues(condition, visibleNames)

		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Empty(t, values)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("single value: visible, no masking", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Location",
			Operator:      "==",
			Value:         "Building 1",
			ValueType:     model.LiteralValue,
			AttributeType: "select",
		}

		visibleNames := map[string]struct{}{"Building 1": {}}
		filterConditionValues(condition, visibleNames)

		assert.Equal(t, "Building 1", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("single value: not visible, masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Location",
			Operator:      "==",
			Value:         "Building 7",
			ValueType:     model.LiteralValue,
			AttributeType: "select",
		}

		visibleNames := map[string]struct{}{"Building 1": {}}
		filterConditionValues(condition, visibleNames)

		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("non-string value: skipped without masking", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Active",
			Operator:      "==",
			Value:         true,
			ValueType:     model.LiteralValue,
			AttributeType: "text",
		}

		visibleNames := map[string]struct{}{}
		filterConditionValues(condition, visibleNames)

		assert.Equal(t, true, condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("slice with non-string elements: non-strings excluded from masking count", func(t *testing.T) {
		// A []any with non-string elements should not trigger HasMaskedValues —
		// non-strings are not masking candidates, not masked values.
		condition := &model.Condition{
			Attribute:     "user.attributes.Program",
			Operator:      "in",
			Value:         []any{true, 42, "Alpha"},
			ValueType:     model.LiteralValue,
			AttributeType: "multiselect",
		}

		visibleNames := map[string]struct{}{"Alpha": {}}
		filterConditionValues(condition, visibleNames)

		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Equal(t, []any{"Alpha"}, values)
		assert.False(t, condition.HasMaskedValues) // only string "Alpha" counted; it's visible
	})

	t.Run("nil value: skipped", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Program",
			Operator:  "==",
			Value:     nil,
			ValueType: model.LiteralValue,
		}

		visibleNames := map[string]struct{}{}
		filterConditionValues(condition, visibleNames)

		assert.Nil(t, condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})
}

// TestAttrValueSkip_FilterConditionValuesNotCalled documents why the AttrValue early-return in
// maskConditionValues is necessary: without it, filterConditionValues would treat the attribute
// path string (e.g. "user.attributes.Department") as a literal value and mask it.
func TestAttrValueSkip_FilterConditionValuesNotCalled(t *testing.T) {
	condition := &model.Condition{
		Attribute: "user.attributes.Team",
		Operator:  "==",
		Value:     "user.attributes.Department", // attribute path, not a literal
		ValueType: model.AttrValue,
	}

	// If filterConditionValues were called on an AttrValue condition, it would
	// incorrectly mask the attribute path since it won't be in the visible set.
	filterConditionValues(condition, map[string]struct{}{})
	assert.Nil(t, condition.Value)
	assert.True(t, condition.HasMaskedValues)

	// This confirms maskConditionValues MUST return early for AttrValue before
	// reaching filterConditionValues. The early-return path in maskConditionValues
	// itself is not exercised here; this test only documents why that guard is required.
}

func TestFilterConditionValues_EmptySlice(t *testing.T) {
	condition := &model.Condition{
		Attribute:     "user.attributes.Program",
		Operator:      "in",
		Value:         []any{},
		ValueType:     model.LiteralValue,
		AttributeType: "multiselect",
	}

	visibleNames := map[string]struct{}{"Alpha": {}}
	filterConditionValues(condition, visibleNames)

	values, ok := condition.Value.([]any)
	require.True(t, ok)
	assert.Empty(t, values)
	assert.False(t, condition.HasMaskedValues) // nothing was filtered
}

func TestFilterConditionValues_TextFieldMasking(t *testing.T) {
	// Text field masking uses the same filterConditionValues function,
	// but the visible set comes from the caller's actual text value
	// instead of field options.

	t.Run("text field with in operator: caller holds matching value", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Clearance",
			Operator:      "in",
			Value:         []any{"Top Secret", "Secret", "Confidential"},
			ValueType:     model.LiteralValue,
			AttributeType: "text",
		}

		// Caller holds "Top Secret" — only this value should be visible
		callerTextValues := map[string]struct{}{"Top Secret": {}}
		filterConditionValues(condition, callerTextValues)

		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Equal(t, []any{"Top Secret"}, values)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("text field with in operator: caller holds no matching value", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Clearance",
			Operator:      "in",
			Value:         []any{"Top Secret", "Secret"},
			ValueType:     model.LiteralValue,
			AttributeType: "text",
		}

		// Caller holds "Unclassified" — none of the policy values match
		callerTextValues := map[string]struct{}{"Unclassified": {}}
		filterConditionValues(condition, callerTextValues)

		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Empty(t, values)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("text field with == operator: caller holds matching value", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Clearance",
			Operator:      "==",
			Value:         "Top Secret",
			ValueType:     model.LiteralValue,
			AttributeType: "text",
		}

		callerTextValues := map[string]struct{}{"Top Secret": {}}
		filterConditionValues(condition, callerTextValues)

		assert.Equal(t, "Top Secret", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("text field with == operator: caller holds different value", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Clearance",
			Operator:      "==",
			Value:         "Top Secret",
			ValueType:     model.LiteralValue,
			AttributeType: "text",
		}

		callerTextValues := map[string]struct{}{"Secret": {}}
		filterConditionValues(condition, callerTextValues)

		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("text field with is not operator: caller holds no value", func(t *testing.T) {
		condition := &model.Condition{
			Attribute:     "user.attributes.Location",
			Operator:      "!=",
			Value:         "Building 7",
			ValueType:     model.LiteralValue,
			AttributeType: "text",
		}

		// Caller has no value for Location — empty visible set
		callerTextValues := map[string]struct{}{}
		filterConditionValues(condition, callerTextValues)

		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})
}

func TestMaskConditionValues(t *testing.T) {
	rctx := request.TestContext(t)

	// nil App is safe for every branch that does not reach a.getCallerTextValues
	// (i.e., everything except shared_only + text field, which needs a real store).
	var a *App

	makeField := func(accessMode string, fieldType model.PropertyFieldType, options []any) *model.PropertyField {
		attrs := model.StringInterface{model.PropertyAttrsAccessMode: accessMode}
		if accessMode == model.PropertyAccessModeSourceOnly || accessMode == model.PropertyAccessModeSharedOnly {
			attrs[model.PropertyAttrsProtected] = true
		}
		if options != nil {
			attrs[model.PropertyFieldAttributeOptions] = options
		}
		field := &model.PropertyField{
			Type:       fieldType,
			ObjectType: model.PropertyFieldObjectTypeUser,
			Attrs:      attrs,
		}
		field.Permissions = model.PermissionsFromLegacy(field, model.LegacyConversionOpts{ConvertAttrs: true})
		return field
	}

	// hold wraps a field as its own holdings source with its own access mode —
	// the direct-field case these unit tests exercise (resolving a channel
	// field's holdings through mask_by_field_id is covered by the store-backed
	// tests).
	hold := func(f *model.PropertyField) *maskingHoldings {
		return &maskingHoldings{field: f, accessMode: f.GetAccessMode()}
	}

	options := []any{
		map[string]any{"id": "id1", "name": "Alpha"},
		map[string]any{"id": "id2", "name": "Bravo"},
	}

	t.Run("AttrValue condition: returns immediately, value untouched", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Team",
			Value:     "user.attributes.Department",
			ValueType: model.AttrValue,
		}
		a.maskConditionValues(rctx, "caller", condition, "", nil)
		assert.Equal(t, "user.attributes.Department", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("non-user-attribute path: returns immediately, value untouched", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "team.attributes.Program",
			Value:     "Engineering",
			ValueType: model.LiteralValue,
		}
		a.maskConditionValues(rctx, "caller", condition, "", map[string]*maskingHoldings{})
		assert.Equal(t, "Engineering", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("field missing from prefetch map: fail-closed", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Program",
			Value:     "Alpha",
			ValueType: model.LiteralValue,
		}
		a.maskConditionValues(rctx, "caller", condition, "", map[string]*maskingHoldings{})
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("public field: value passes through unchanged", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Program",
			Value:     "Alpha",
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"user/Program": hold(makeField(model.PropertyAccessModePublic, model.PropertyFieldTypeSelect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		assert.Equal(t, "Alpha", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("source_only field: value is nil'd and masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Clearance",
			Value:     "Top Secret",
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"user/Clearance": hold(makeField(model.PropertyAccessModeSourceOnly, model.PropertyFieldTypeSelect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("shared_only select: visible option kept, hidden option masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Location",
			Value:     "Alpha",
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"user/Location": hold(makeField(model.PropertyAccessModeSharedOnly, model.PropertyFieldTypeSelect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		// "Alpha" is in the field options so it is visible
		assert.Equal(t, "Alpha", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("shared_only select: value not in options is masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Location",
			Value:     "Charlie",
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"user/Location": hold(makeField(model.PropertyAccessModeSharedOnly, model.PropertyFieldTypeSelect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("shared_only multiselect: visible values kept, hidden values masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Programs",
			Value:     []any{"Alpha", "Charlie"},
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"user/Programs": hold(makeField(model.PropertyAccessModeSharedOnly, model.PropertyFieldTypeMultiselect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		values, ok := condition.Value.([]any)
		require.True(t, ok)
		assert.Equal(t, []any{"Alpha"}, values)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("unknown access mode: fail-closed", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes.Program",
			Value:     "Alpha",
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"user/Program": {
				field: &model.PropertyField{
					Type:  model.PropertyFieldTypeSelect,
					Attrs: model.StringInterface{model.PropertyAttrsAccessMode: "future_unknown_mode"},
				},
				accessMode: "future_unknown_mode",
			},
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("resource attribute: keyed by channel object type, public passes through", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "resource.attributes.Sensitivity",
			Value:     "Alpha",
			ValueType: model.LiteralValue,
		}
		fields := map[string]*maskingHoldings{
			"channel/Sensitivity": hold(makeField(model.PropertyAccessModePublic, model.PropertyFieldTypeSelect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		assert.Equal(t, "Alpha", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("resource attribute: shared_only value the caller does not hold is masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "resource.attributes.Sensitivity",
			Value:     "secret",
			ValueType: model.LiteralValue,
		}
		// The prefetched field is the holdings-bearing field named by
		// mask_by_field_id; "secret" is not among the caller's visible options,
		// so it masks.
		fields := map[string]*maskingHoldings{
			"channel/Sensitivity": hold(makeField(model.PropertyAccessModeSharedOnly, model.PropertyFieldTypeSelect, options)),
		}
		a.maskConditionValues(rctx, "caller", condition, "", fields)
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("resource attribute missing from prefetch map: fail-closed", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "resource.attributes.Sensitivity",
			Value:     "Alpha",
			ValueType: model.LiteralValue,
		}
		a.maskConditionValues(rctx, "caller", condition, "", map[string]*maskingHoldings{})
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})
}

// TestMaskConditionValues_SharedOnlyText covers the shared_only + text-field branch of
// maskConditionValues, which requires a real store to call getCallerTextValues →
// SearchPropertyValues. This branch is intentionally skipped in TestMaskConditionValues
// (which uses a nil App).
//
// A non-CPA V1 group is used so that field creation does not go through the CPA
// access-control layer (which requires a plugin caller for protected/shared_only fields).
// The group ID is passed explicitly to maskConditionValues so store lookups use the same group.
func TestMaskConditionValues_SharedOnlyText(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	rctx := request.TestContext(t)
	callerID := model.NewId()

	// Register a plain V1 group — no access-control overhead for this group.
	group, appErr := th.App.RegisterPropertyGroup(rctx, &model.PropertyGroup{
		Name:    "masking_text_test_" + model.NewId(),
		Version: model.PropertyGroupVersionV1,
	})
	require.Nil(t, appErr)
	groupID := group.ID

	// Create a text field and set shared_only in its Attrs.
	// shared_only normally requires protected=true which is plugin-only in the CPA
	// group; in this non-CPA group the access-control layer is not applied, so the
	// field is written directly.
	field := &model.PropertyField{
		GroupID: groupID,
		Name:    "f_" + model.NewId(),
		Type:    model.PropertyFieldTypeText,
		Attrs:   model.StringInterface{model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly},
	}
	createdField, err := th.App.CreatePropertyField(rctx, field, false, "")
	require.Nil(t, err)

	// Store "Engineering" as the caller's value for this field.
	_, appErr = th.App.CreatePropertyValue(rctx, &model.PropertyValue{
		TargetID:   callerID,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    createdField.ID,
		Value:      json.RawMessage(`"Engineering"`),
	})
	require.Nil(t, appErr)

	fieldsByName := map[string]*maskingHoldings{model.PropertyFieldObjectTypeUser + "/" + createdField.Name: {field: createdField, accessMode: model.PropertyAccessModeSharedOnly}}

	t.Run("caller's own value passes through", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes." + createdField.Name,
			Value:     "Engineering",
			ValueType: model.LiteralValue,
		}
		th.App.maskConditionValues(rctx, callerID, condition, groupID, fieldsByName)
		assert.Equal(t, "Engineering", condition.Value)
		assert.False(t, condition.HasMaskedValues)
	})

	t.Run("value the caller does not hold is masked", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes." + createdField.Name,
			Value:     "Finance",
			ValueType: model.LiteralValue,
		}
		th.App.maskConditionValues(rctx, callerID, condition, groupID, fieldsByName)
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})

	t.Run("caller with no stored value is fail-closed", func(t *testing.T) {
		condition := &model.Condition{
			Attribute: "user.attributes." + createdField.Name,
			Value:     "Engineering",
			ValueType: model.LiteralValue,
		}
		th.App.maskConditionValues(rctx, model.NewId(), condition, groupID, fieldsByName)
		assert.Nil(t, condition.Value)
		assert.True(t, condition.HasMaskedValues)
	})
}

// TestGetMaskedVisualAST_Wiring validates the orchestration inside GetMaskedVisualAST:
// ExpressionToVisualAST is mocked while field lookup and value fetching hit the real store.
//
// The shared_only + text path requires a plugin-owned CPA field and is covered by
// TestMaskConditionValues_SharedOnlyText. This test focuses on:
//   - public field: value passes through unchanged (no masking)
//   - unknown field: fail-closed (field absent from prefetch map → nil + HasMaskedValues)
func TestGetMaskedVisualAST_Wiring(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	rctx := request.TestContext(t)
	cpaGroup, cErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, cErr)
	cpaID := cpaGroup.ID

	callerID := model.NewId()

	// Create a plain public text field in the CPA group (no access mode = public).
	// Non-protected fields are writable by any caller in the CPA group.
	fieldName := "f_" + model.NewId()
	field := &model.PropertyField{
		GroupID:    cpaID,
		Name:       fieldName,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}
	_, appErr := th.App.CreatePropertyField(rctx, field, false, "")
	require.Nil(t, appErr)

	t.Run("public field value passes through unchanged", func(t *testing.T) {
		visualAST := &model.VisualExpression{
			Conditions: []model.Condition{
				{Attribute: "user.attributes." + fieldName, Operator: "==", Value: "Engineering", ValueType: model.LiteralValue},
			},
		}
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(visualAST, nil).Once()

		result, err := th.App.GetMaskedVisualAST(rctx, "irrelevant", callerID)
		require.Nil(t, err)
		require.Len(t, result.Conditions, 1)
		assert.Equal(t, "Engineering", result.Conditions[0].Value)
		assert.False(t, result.Conditions[0].HasMaskedValues)
		mockACS.AssertExpectations(t)
	})

	t.Run("unknown field name fails closed", func(t *testing.T) {
		visualAST := &model.VisualExpression{
			Conditions: []model.Condition{
				{Attribute: "user.attributes.f_" + model.NewId(), Operator: "==", Value: "SomeValue", ValueType: model.LiteralValue},
			},
		}
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(visualAST, nil).Once()

		result, err := th.App.GetMaskedVisualAST(rctx, "irrelevant", callerID)
		require.Nil(t, err)
		require.Len(t, result.Conditions, 1)
		// Field absent from prefetch map → fail-closed
		assert.Nil(t, result.Conditions[0].Value)
		assert.True(t, result.Conditions[0].HasMaskedValues)
		mockACS.AssertExpectations(t)
	})
}

// TestJoinChildExpressions covers the compound-rebuild helper that
// keeps OR / AND / NOT structure intact when
// maskSimulationEvaluationTree walks a compound node bottom-up. The
// helper is pure (no DB / context); these are table-style tests that
// pin the paren wrapping and the dropped-empty-child behavior so a
// future refactor can't silently change either invariant.
func TestJoinChildExpressions(t *testing.T) {
	mkChild := func(expr string) model.PolicySimulationEvaluationNode {
		return model.PolicySimulationEvaluationNode{Expression: expr}
	}

	t.Run("no children returns empty", func(t *testing.T) {
		assert.Equal(t, "", joinChildExpressions(nil, "&&"))
		assert.Equal(t, "", joinChildExpressions([]model.PolicySimulationEvaluationNode{}, "&&"))
	})

	t.Run("single child wrapped in parens", func(t *testing.T) {
		result := joinChildExpressions([]model.PolicySimulationEvaluationNode{mkChild(`user.attributes.x == "a"`)}, "&&")
		assert.Equal(t, `(user.attributes.x == "a")`, result)
	})

	t.Run("multiple children joined with operator", func(t *testing.T) {
		children := []model.PolicySimulationEvaluationNode{
			mkChild(`user.attributes.x == "a"`),
			mkChild(`user.attributes.y == "b"`),
		}
		assert.Equal(t, `(user.attributes.x == "a") && (user.attributes.y == "b")`, joinChildExpressions(children, "&&"))
		assert.Equal(t, `(user.attributes.x == "a") || (user.attributes.y == "b")`, joinChildExpressions(children, "||"))
	})

	t.Run("empty children dropped so parent has no dangling operator", func(t *testing.T) {
		// A child whose leaf masking failed-closed has Expression="";
		// the parent must skip it rather than emit "() && (real)" or
		// a trailing " && ". Either of those would be invalid CEL and
		// would surface to the picker.
		children := []model.PolicySimulationEvaluationNode{
			mkChild(""),
			mkChild(`user.attributes.x == "a"`),
			mkChild(""),
		}
		assert.Equal(t, `(user.attributes.x == "a")`, joinChildExpressions(children, "&&"))
	})

	t.Run("all children empty returns empty", func(t *testing.T) {
		children := []model.PolicySimulationEvaluationNode{mkChild(""), mkChild("")}
		assert.Equal(t, "", joinChildExpressions(children, "||"))
	})
}

// TestClearEvaluationTreeLiterals pins the fail-closed walker: every
// node's Expression must be wiped and every non-empty ExpectedValue
// must collapse to the masked-token sentinel. The walker is invoked
// from the top-level CPA-group-fetch failure path, so a regression
// here would leak literal values back to the caller through the
// simulator response.
func TestClearEvaluationTreeLiterals(t *testing.T) {
	t.Run("nil node is a no-op", func(t *testing.T) {
		clearEvaluationTreeLiterals(nil) // must not panic
	})

	t.Run("leaf with literal: expression cleared, expected and actual sentinel", func(t *testing.T) {
		node := &model.PolicySimulationEvaluationNode{
			Kind:          model.PolicySimulationEvaluationKindCompare,
			Expression:    `user.attributes.x == "secret"`,
			ExpectedValue: "secret",
			ActualValue:   "secret",
		}
		clearEvaluationTreeLiterals(node)
		assert.Equal(t, "", node.Expression)
		assert.Equal(t, maskedTokenValue, node.ExpectedValue)
		assert.Equal(t, maskedTokenValue, node.ActualValue,
			"fail-closed must also collapse the simulated user's value — it's just as much a literal as the rule's")
	})

	t.Run("leaf with empty expected/actual: stays empty (no sentinel invented)", func(t *testing.T) {
		// A leaf with no recorded literal (e.g. an attribute-vs-
		// attribute compare) must NOT have ExpectedValue or
		// ActualValue forced to the sentinel — that would invent
		// values where the simulator deliberately omitted them.
		node := &model.PolicySimulationEvaluationNode{
			Kind:       model.PolicySimulationEvaluationKindCompare,
			Expression: `user.attributes.x == user.attributes.y`,
		}
		clearEvaluationTreeLiterals(node)
		assert.Equal(t, "", node.Expression)
		assert.Equal(t, "", node.ExpectedValue)
		assert.Equal(t, "", node.ActualValue)
	})

	t.Run("compound node recurses into children", func(t *testing.T) {
		root := &model.PolicySimulationEvaluationNode{
			Kind:       model.PolicySimulationEvaluationKindAnd,
			Expression: `(user.attributes.x == "a") && (user.attributes.y == "b")`,
			Children: []model.PolicySimulationEvaluationNode{
				{Kind: model.PolicySimulationEvaluationKindCompare, Expression: `user.attributes.x == "a"`, ExpectedValue: "a", ActualValue: "a"},
				{Kind: model.PolicySimulationEvaluationKindCompare, Expression: `user.attributes.y == "b"`, ExpectedValue: "b", ActualValue: "z"},
			},
		}
		clearEvaluationTreeLiterals(root)
		assert.Equal(t, "", root.Expression)
		assert.Equal(t, "", root.Children[0].Expression)
		assert.Equal(t, maskedTokenValue, root.Children[0].ExpectedValue)
		assert.Equal(t, maskedTokenValue, root.Children[0].ActualValue)
		assert.Equal(t, "", root.Children[1].Expression)
		assert.Equal(t, maskedTokenValue, root.Children[1].ExpectedValue)
		assert.Equal(t, maskedTokenValue, root.Children[1].ActualValue)
	})
}

func simDecision(tag string) model.PolicySimulationActionDecision {
	return model.PolicySimulationActionDecision{
		Decision: true,
		Blame: []model.PolicySimulationBlame{{
			Source:     "this_rule",
			PolicyID:   "pol-" + tag,
			Expression: `user.attributes.x == "` + tag + `"`,
			EvaluationTree: &model.PolicySimulationEvaluationNode{
				Kind:          model.PolicySimulationEvaluationKindCompare,
				Expression:    `user.attributes.x == "` + tag + `"`,
				ExpectedValue: tag,
			},
			MergedRules: []model.PolicySimulationMergedRule{
				{
					Name:       "r1",
					Expression: `user.attributes.y == "` + tag + `"`,
					EvaluationTree: &model.PolicySimulationEvaluationNode{
						Kind:          model.PolicySimulationEvaluationKindCompare,
						Expression:    `user.attributes.y == "` + tag + `"`,
						ExpectedValue: tag,
					},
				},
				{Name: "r2", Expression: `user.attributes.z == "` + tag + `"`},
			},
		}},
	}
}

func assertDecisionCleared(t *testing.T, dec model.PolicySimulationActionDecision, tag string) {
	t.Helper()
	require.Len(t, dec.Blame, 1)
	b := dec.Blame[0]
	assert.True(t, dec.Decision, "decision verdict must be preserved")
	assert.Equal(t, "", b.Expression)
	assert.Equal(t, "pol-"+tag, b.PolicyID, "non-literal fields must be preserved")
	require.NotNil(t, b.EvaluationTree)
	assert.Equal(t, "", b.EvaluationTree.Expression)
	assert.Equal(t, maskedTokenValue, b.EvaluationTree.ExpectedValue)
	require.Len(t, b.MergedRules, 2)
	assert.Equal(t, "r1", b.MergedRules[0].Name)
	assert.Equal(t, "", b.MergedRules[0].Expression)
	require.NotNil(t, b.MergedRules[0].EvaluationTree)
	assert.Equal(t, "", b.MergedRules[0].EvaluationTree.Expression)
	assert.Equal(t, maskedTokenValue, b.MergedRules[0].EvaluationTree.ExpectedValue)
	assert.Equal(t, "r2", b.MergedRules[1].Name)
	assert.Equal(t, "", b.MergedRules[1].Expression)
	assert.Nil(t, b.MergedRules[1].EvaluationTree)
}

func TestClearAllSimulationLiteralsNilResponse(t *testing.T) {
	mainHelper.Parallel(t)
	var resp *model.PolicySimulationResponse
	require.NotPanics(t, func() { clearAllSimulationLiterals(resp) })
	assert.Nil(t, resp, "a nil response stays nil")
}

func TestClearAllSimulationLiteralsEmptyResponse(t *testing.T) {
	mainHelper.Parallel(t)
	resp := &model.PolicySimulationResponse{Total: 3}
	clearAllSimulationLiterals(resp)
	assert.Empty(t, resp.Results)
	assert.Equal(t, int64(3), resp.Total)

	// Result without decisions or sessions is left alone.
	resp = &model.PolicySimulationResponse{Results: []model.PolicySimulationUserResult{{
		User: &model.User{Id: "u1"},
	}}}
	clearAllSimulationLiterals(resp)
	assert.Nil(t, resp.Results[0].Decisions)
	assert.Nil(t, resp.Results[0].Sessions)
	assert.Equal(t, "u1", resp.Results[0].User.Id)
}

func TestClearAllSimulationLiteralsClearsUserAndSessionDecisions(t *testing.T) {
	mainHelper.Parallel(t)
	resp := &model.PolicySimulationResponse{
		Total: 2,
		Results: []model.PolicySimulationUserResult{
			{
				User: &model.User{Id: "u1"},
				Decisions: map[string]model.PolicySimulationActionDecision{
					"join": simDecision("a"),
					"view": simDecision("b"),
				},
				Sessions: []model.PolicySimulationSession{
					{ID: "s1", Decisions: map[string]model.PolicySimulationActionDecision{"join": simDecision("c")}},
					{ID: "s2", Decisions: map[string]model.PolicySimulationActionDecision{
						"join": simDecision("d"),
						"view": simDecision("e"),
					}},
				},
			},
			{
				User:      &model.User{Id: "u2"},
				Decisions: map[string]model.PolicySimulationActionDecision{"join": simDecision("f")},
			},
			{
				User: &model.User{Id: "u3"},
				Sessions: []model.PolicySimulationSession{
					{ID: "s3", Decisions: map[string]model.PolicySimulationActionDecision{"join": simDecision("g")}},
				},
			},
		},
	}

	clearAllSimulationLiterals(resp)

	assert.Equal(t, int64(2), resp.Total)
	require.Len(t, resp.Results, 3)

	r0 := resp.Results[0]
	require.Len(t, r0.Decisions, 2)
	assertDecisionCleared(t, r0.Decisions["join"], "a")
	assertDecisionCleared(t, r0.Decisions["view"], "b")
	require.Len(t, r0.Sessions, 2)
	assert.Equal(t, "s1", r0.Sessions[0].ID)
	require.Len(t, r0.Sessions[0].Decisions, 1)
	assertDecisionCleared(t, r0.Sessions[0].Decisions["join"], "c")
	assert.Equal(t, "s2", r0.Sessions[1].ID)
	require.Len(t, r0.Sessions[1].Decisions, 2)
	assertDecisionCleared(t, r0.Sessions[1].Decisions["join"], "d")
	assertDecisionCleared(t, r0.Sessions[1].Decisions["view"], "e")

	require.Len(t, resp.Results[1].Decisions, 1)
	assertDecisionCleared(t, resp.Results[1].Decisions["join"], "f")
	assert.Nil(t, resp.Results[1].Sessions)

	assert.Nil(t, resp.Results[2].Decisions)
	require.Len(t, resp.Results[2].Sessions, 1)
	assertDecisionCleared(t, resp.Results[2].Sessions[0].Decisions["join"], "g")
}

// TestMaskSimulationPolicyLiteralsForCaller_FlagOff and
// _GuardClauses pin the entry-point branches that short-circuit
// without touching the response. Together they prove the function
// is safe to call from the simulate handler regardless of feature-
// flag or input state, so the wiring in
// SimulateAccessControlPolicyForUsers doesn't need to add its own
// gates.
func TestMaskSimulationPolicyLiteralsForCaller_FlagOff(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)
	rctx := request.TestContext(t)

	resp := &model.PolicySimulationResponse{
		Results: []model.PolicySimulationUserResult{{
			Decisions: map[string]model.PolicySimulationActionDecision{
				"view_channel": {
					Blame: []model.PolicySimulationBlame{{
						RuleName:   "rule1",
						Expression: `user.attributes.x == "kept-as-is"`,
						EvaluationTree: &model.PolicySimulationEvaluationNode{
							Kind:          model.PolicySimulationEvaluationKindCompare,
							Expression:    `user.attributes.x == "kept-as-is"`,
							ExpectedValue: "kept-as-is",
						},
					}},
				},
			},
		}},
	}

	th.App.MaskSimulationPolicyLiteralsForCaller(rctx, resp, model.NewId())

	blame := resp.Results[0].Decisions["view_channel"].Blame[0]
	assert.Equal(t, `user.attributes.x == "kept-as-is"`, blame.Expression, "flag off must skip masking entirely")
	assert.Equal(t, "kept-as-is", blame.EvaluationTree.ExpectedValue, "flag off must skip masking entirely")
}

func TestMaskSimulationPolicyLiteralsForCaller_GuardClauses(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)
	rctx := request.TestContext(t)

	t.Run("nil response is a no-op", func(t *testing.T) {
		// Must not panic and must not touch anything (there's nothing
		// to touch). Pinned because the api4 handler dereferences
		// resp.Results immediately after this call.
		th.App.MaskSimulationPolicyLiteralsForCaller(rctx, nil, model.NewId())
	})

	t.Run("empty callerID is a no-op", func(t *testing.T) {
		// The API layer rejects empty callerID before reaching this function.
		// Pinned to ensure MaskSimulationPolicyLiteralsForCaller is safe to call
		// with an empty callerID (no panic, no masking applied).
		resp := &model.PolicySimulationResponse{
			Results: []model.PolicySimulationUserResult{{
				Decisions: map[string]model.PolicySimulationActionDecision{
					"view_channel": {
						Blame: []model.PolicySimulationBlame{{
							Expression: `user.attributes.x == "kept"`,
						}},
					},
				},
			}},
		}
		th.App.MaskSimulationPolicyLiteralsForCaller(rctx, resp, "")
		assert.Equal(t, `user.attributes.x == "kept"`, resp.Results[0].Decisions["view_channel"].Blame[0].Expression)
	})
}

// TestMaskSimulationPolicyLiteralsForCaller_SourceOnly is the end-
// to-end test for the new pass: a real source_only CPA field
// (inserted directly via the store because the App's
// CreatePropertyField hook rejects non-plugin callers from setting
// protected/source_plugin_id) drives the masker against a simulator
// response shaped like the picker output. We mock MaskExpressionForCaller
// — the rest of the masking pipeline (field lookup, simulation tree
// walk, expression backfill) is the real one, because that's the
// layer this test is pinning. Every
// literal-bearing surface (Blame.Expression, the leaf evaluation
// tree's Expression and ExpectedValue, MergedRule.Expression, and
// the merged-rule subtree) must collapse to the "--------" sentinel
// for a caller who isn't the source plugin, regardless of role.
func TestMaskSimulationPolicyLiteralsForCaller_SourceOnly(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)
	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	require.True(t, ok)
	defer th.App.Srv().SetLicense(nil)
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)

	fieldName := celSafeName()
	_, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    cpaGroup.ID,
		Name:       fieldName,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyAttrsProtected:      true,
			model.PropertyAttrsAccessMode:     model.PropertyAccessModeSourceOnly,
			model.PropertyAttrsSourcePluginID: "com.mattermost.uas-plugin",
		},
	})
	require.NoError(t, sErr)

	// Mock MaskExpressionForCaller to return the sentinel for source_only values.
	// Tests run without a real PAP wired up; the canonical walker is exercised by
	// cel_utils/masking_test.go — here we pin the app-layer wiring end-to-end.
	leafExpr := `user.attributes.` + fieldName + ` == "Crimsone One"`
	maskedExpr := `user.attributes.` + fieldName + ` == "` + maskedTokenValue + `"`
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	mockACS.On("MaskExpressionForCaller", mock.Anything, mock.Anything, mock.Anything).
		Return(maskedExpr, true, nil)
	resp := &model.PolicySimulationResponse{
		Results: []model.PolicySimulationUserResult{{
			User: &model.User{Id: model.NewId()},
			Decisions: map[string]model.PolicySimulationActionDecision{
				"upload_file_attachment": {
					Decision: false,
					Blame: []model.PolicySimulationBlame{{
						Source:     model.PolicySimulationBlameSourceThisRule,
						RuleName:   "rule1",
						Expression: leafExpr,
						EvaluationTree: &model.PolicySimulationEvaluationNode{
							Kind:          model.PolicySimulationEvaluationKindCompare,
							Expression:    leafExpr,
							ExpectedValue: "Crimsone One",
							ActualValue:   "Crimsone One",
							Outcome:       model.PolicySimulationEvaluationOutcomeFalse,
							Attribute:     "user.attributes." + fieldName,
						},
						MergedRules: []model.PolicySimulationMergedRule{{
							Name:       "rule1",
							Expression: leafExpr,
							EvaluationTree: &model.PolicySimulationEvaluationNode{
								Kind:          model.PolicySimulationEvaluationKindCompare,
								Expression:    leafExpr,
								ExpectedValue: "Crimsone One",
								ActualValue:   "Crimsone One",
								Outcome:       model.PolicySimulationEvaluationOutcomeFalse,
								Attribute:     "user.attributes." + fieldName,
							},
						}},
					}},
				},
			},
		}},
	}

	th.App.MaskSimulationPolicyLiteralsForCaller(rctx, resp, model.NewId())

	blame := resp.Results[0].Decisions["upload_file_attachment"].Blame[0]

	// Top-level Blame.Expression is re-sourced from the (also-masked)
	// evaluation tree root so the OR / NOT shape survives. For a
	// single-leaf rule the rebuilt text IS the masked leaf form.
	assert.Contains(t, blame.Expression, maskedTokenValue,
		"Blame.Expression must carry the masked sentinel for source_only literals")
	assert.NotContains(t, blame.Expression, "Crimsone One",
		"Blame.Expression must not leak the source_only literal back to the caller")

	// Evaluation tree leaf — every surface (Expression, the
	// rule-literal ExpectedValue, AND the simulated user's
	// ActualValue) must reflect the mask. ActualValue is the user-
	// data twin of ExpectedValue: source_only means "nobody but the
	// source plugin sees ANY value", so the user's recorded value
	// is just as sensitive as the rule literal.
	require.NotNil(t, blame.EvaluationTree)
	assert.Contains(t, blame.EvaluationTree.Expression, maskedTokenValue)
	assert.NotContains(t, blame.EvaluationTree.Expression, "Crimsone One")
	assert.Equal(t, maskedTokenValue, blame.EvaluationTree.ExpectedValue,
		"leaf ExpectedValue must collapse to the sentinel when the field is source_only")
	assert.Equal(t, maskedTokenValue, blame.EvaluationTree.ActualValue,
		"leaf ActualValue must collapse to the sentinel when the field is source_only — the picker's 'Actual: X' line is a leak path otherwise")

	// MergedRule surfaces are independent of the top-level Blame —
	// the picker renders them in a separate "combined evaluation"
	// section, so a leak on either path is equally bad.
	require.Len(t, blame.MergedRules, 1)
	m := blame.MergedRules[0]
	assert.Contains(t, m.Expression, maskedTokenValue)
	assert.NotContains(t, m.Expression, "Crimsone One")
	require.NotNil(t, m.EvaluationTree)
	assert.Contains(t, m.EvaluationTree.Expression, maskedTokenValue)
	assert.Equal(t, maskedTokenValue, m.EvaluationTree.ExpectedValue)
	assert.Equal(t, maskedTokenValue, m.EvaluationTree.ActualValue)
	mockACS.AssertExpectations(t)
}

// TestMaskSimulationPolicyLiteralsForCaller_PublicFieldPassesThrough
// proves the masker doesn't over-mask: a plain public CPA field's
// literal value stays visible end-to-end on every surface. Without
// this pin a future refactor could accidentally fail-close on every
// field by treating an empty access_mode as "non-public", silently
// blanking the picker.
func TestMaskSimulationPolicyLiteralsForCaller_PublicFieldPassesThrough(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)
	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	require.True(t, ok)
	defer th.App.Srv().SetLicense(nil)
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)

	fieldName := celSafeName()
	_, vAppErr := th.App.CreatePropertyField(rctx, &model.PropertyField{
		GroupID:    cpaGroup.ID,
		Name:       fieldName,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, vAppErr)

	expr := `user.attributes.` + fieldName + ` == "Engineering"`
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	mockACS.On("MaskExpressionForCaller", mock.Anything, mock.Anything, mock.Anything).
		Return(expr, false, nil)
	resp := &model.PolicySimulationResponse{
		Results: []model.PolicySimulationUserResult{{
			Decisions: map[string]model.PolicySimulationActionDecision{
				"view_channel": {
					Blame: []model.PolicySimulationBlame{{
						RuleName:   "rule1",
						Expression: expr,
						EvaluationTree: &model.PolicySimulationEvaluationNode{
							Kind:          model.PolicySimulationEvaluationKindCompare,
							Expression:    expr,
							ExpectedValue: "Engineering",
							ActualValue:   "Sales",
							Attribute:     "user.attributes." + fieldName,
						},
					}},
				},
			},
		}},
	}

	th.App.MaskSimulationPolicyLiteralsForCaller(rctx, resp, model.NewId())

	blame := resp.Results[0].Decisions["view_channel"].Blame[0]
	assert.Contains(t, blame.Expression, "Engineering",
		"public field literal must pass through unchanged at the top level")
	assert.Equal(t, "Engineering", blame.EvaluationTree.ExpectedValue,
		"public field leaf ExpectedValue must pass through unchanged")
	assert.Equal(t, "Sales", blame.EvaluationTree.ActualValue,
		"public field leaf ActualValue must pass through unchanged")
	assert.NotContains(t, blame.EvaluationTree.Expression, maskedTokenValue,
		"public field leaf Expression must not gain a sentinel")
	mockACS.AssertExpectations(t)
}

// TestMaskSimulationPolicyLiteralsForCaller_ActualValueIndependentFromExpected
// pins the most subtle correctness invariant: ExpectedValue and
// ActualValue are checked against the caller's holdings
// independently. For a shared_only text field where the caller
// holds value "A", the rule literal "A" stays visible but a
// simulated user's actual value "B" must mask — because the caller
// is allowed to see "A" (they hold it) but not "B" (they don't).
// Without this pin a regression that masks both values together
// (or neither together) would still pass the source_only and
// public tests but silently leak per-value AVM semantics for the
// shared_only path.
//
// Uses a non-CPA V1 property group for the same reason
// TestMaskConditionValues_SharedOnlyText does: shared_only on the
// CPA group requires a plugin caller for field creation /
// value-write, which is unrelated to what we're pinning here.
func TestMaskSimulationPolicyLiteralsForCaller_ActualValueIndependentFromExpected(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)
	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	require.True(t, ok)
	defer th.App.Srv().SetLicense(nil)
	rctx := request.TestContext(t)
	callerID := model.NewId()

	group, gAppErr := th.App.RegisterPropertyGroup(rctx, &model.PropertyGroup{
		Name:    "sim_mask_actual_test_" + model.NewId(),
		Version: model.PropertyGroupVersionV1,
	})
	require.Nil(t, gAppErr)
	groupID := group.ID

	field := &model.PropertyField{
		GroupID: groupID,
		Name:    "f_" + model.NewId(),
		Type:    model.PropertyFieldTypeText,
		Attrs:   model.StringInterface{model.PropertyAttrsAccessMode: model.PropertyAccessModeSharedOnly},
	}
	createdField, vAppErr := th.App.CreatePropertyField(rctx, field, false, "")
	require.Nil(t, vAppErr)

	// Caller holds "A" — that's the rule literal we want to keep
	// visible. They do NOT hold "B" — that's the simulated user's
	// value that must mask independently.
	_, vAppErr = th.App.CreatePropertyValue(rctx, &model.PropertyValue{
		TargetID:   callerID,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    createdField.ID,
		Value:      json.RawMessage(`"A"`),
	})
	require.Nil(t, vAppErr)

	// The simulator pass uses GetPropertyGroup(AccessControlPropertyGroupName)
	// to derive the cpaGroupID for its mask context, but the helpers
	// we exercise (callerCanSeeFieldValue / maskExpressionWithCache)
	// look fields up by name through GetPropertyFieldByName, which
	// is group-id-scoped. To make the test drive against our V1
	// group we bypass the public entry point and call the
	// per-decision helper directly with a mask context built around
	// the V1 group. This is the same shortcut existing shared_only
	// tests take.
	mcResolver, resolverErr := newMaskingResolver(th.App, rctx, callerID)
	require.Nil(t, resolverErr)
	mc := &simulationMaskContext{
		cpaGroupID:     groupID,
		rctxWithCaller: RequestContextWithCallerID(rctx, callerID),
		callerID:       callerID,
		resolver:       mcResolver,
	}

	// Mock MaskExpressionForCaller to return the original expression: caller holds "A"
	// so no literal is hidden, the expression passes through unchanged.
	leafExpr := `user.attributes.` + createdField.Name + ` == "A"`
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	mockACS.On("MaskExpressionForCaller", mock.Anything, mock.Anything, mock.Anything).
		Return(leafExpr, false, nil)
	dec := &model.PolicySimulationActionDecision{
		Blame: []model.PolicySimulationBlame{{
			RuleName:   "rule1",
			Expression: leafExpr,
			EvaluationTree: &model.PolicySimulationEvaluationNode{
				Kind:          model.PolicySimulationEvaluationKindCompare,
				Expression:    leafExpr,
				ExpectedValue: "A",
				ActualValue:   "B",
				Attribute:     "user.attributes." + createdField.Name,
				Outcome:       model.PolicySimulationEvaluationOutcomeFalse,
			},
		}},
	}

	th.App.maskSimulationDecisionLiterals(dec, mc)

	leaf := dec.Blame[0].EvaluationTree
	require.NotNil(t, leaf)

	// Rule literal "A" is in the caller's held values, so
	// ExpectedValue passes through and the leaf Expression stays
	// unmasked.
	assert.Equal(t, "A", leaf.ExpectedValue,
		"shared_only ExpectedValue the caller holds must pass through unchanged")
	assert.NotContains(t, leaf.Expression, maskedTokenValue,
		"shared_only Expression whose literal the caller holds must stay unmasked")

	// Simulated user's value "B" is NOT in the caller's held values,
	// so it must mask independently — same field, same access mode,
	// different value.
	assert.Equal(t, maskedTokenValue, leaf.ActualValue,
		"shared_only ActualValue the caller doesn't hold must mask, even when ExpectedValue is visible")
	mockACS.AssertExpectations(t)
}

// TestMaskSimulationPolicyLiteralsForCaller_CompoundOrPreserved
// guards the boolean shape of the response. The simulation tree
// walker reconstructs compound nodes bottom-up from already-masked
// leaves, so OR / NOT structure must survive masking. This test seeds
// a two-leaf OR tree against a source_only field, runs the masker,
// and asserts the rebuilt compound still says "||". Without this pin
// a regression would mask the literals correctly but misrepresent the
// rule's logic to the picker.
func TestMaskSimulationPolicyLiteralsForCaller_CompoundOrPreserved(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)
	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	require.True(t, ok)
	defer th.App.Srv().SetLicense(nil)
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)

	fieldName := celSafeName()
	_, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    cpaGroup.ID,
		Name:       fieldName,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyAttrsProtected:      true,
			model.PropertyAttrsAccessMode:     model.PropertyAccessModeSourceOnly,
			model.PropertyAttrsSourcePluginID: "com.mattermost.uas-plugin",
		},
	})
	require.NoError(t, sErr)

	// Each leaf is masked through MaskExpressionForCaller independently.
	// Both are source_only so both return the sentinel; we don't care about
	// call order — the assertion is on the rebuilt compound preserving "||".
	maskedLeaf := `user.attributes.` + fieldName + ` == "` + maskedTokenValue + `"`
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	mockACS.On("MaskExpressionForCaller", mock.Anything, mock.MatchedBy(func(expr string) bool {
		return strings.Contains(expr, "Alpha")
	}), mock.Anything).Return(maskedLeaf, true, nil)
	mockACS.On("MaskExpressionForCaller", mock.Anything, mock.MatchedBy(func(expr string) bool {
		return strings.Contains(expr, "Bravo")
	}), mock.Anything).Return(maskedLeaf, true, nil)

	mkLeaf := func(value string) model.PolicySimulationEvaluationNode {
		return model.PolicySimulationEvaluationNode{
			Kind:          model.PolicySimulationEvaluationKindCompare,
			Expression:    `user.attributes.` + fieldName + ` == "` + value + `"`,
			ExpectedValue: value,
			Attribute:     "user.attributes." + fieldName,
		}
	}
	resp := &model.PolicySimulationResponse{
		Results: []model.PolicySimulationUserResult{{
			Decisions: map[string]model.PolicySimulationActionDecision{
				"view_channel": {
					Blame: []model.PolicySimulationBlame{{
						RuleName:   "rule1",
						Expression: `(user.attributes.` + fieldName + ` == "Alpha") || (user.attributes.` + fieldName + ` == "Bravo")`,
						EvaluationTree: &model.PolicySimulationEvaluationNode{
							Kind: model.PolicySimulationEvaluationKindOr,
							Children: []model.PolicySimulationEvaluationNode{
								mkLeaf("Alpha"),
								mkLeaf("Bravo"),
							},
						},
					}},
				},
			},
		}},
	}

	th.App.MaskSimulationPolicyLiteralsForCaller(rctx, resp, model.NewId())

	blame := resp.Results[0].Decisions["view_channel"].Blame[0]
	require.NotNil(t, blame.EvaluationTree)
	assert.Contains(t, blame.EvaluationTree.Expression, "||",
		"OR structure must survive masking — collapsing to AND would misrepresent the rule")
	assert.NotContains(t, blame.EvaluationTree.Expression, "Alpha")
	assert.NotContains(t, blame.EvaluationTree.Expression, "Bravo")

	// Top-level Blame.Expression is backfilled from the (masked)
	// tree root, so it must inherit the same preserved structure
	// and the same absence of literal leaks.
	assert.Equal(t, blame.EvaluationTree.Expression, blame.Expression)
	mockACS.AssertExpectations(t)
}

// TestSplitCPAAttribute pins the CPA attribute-path splitter that routes a leaf
// to the right object type. user.attributes.* → user, resource.attributes.* →
// channel; everything else (native selectors, empty suffix) is not a CPA leaf.
func TestSplitCPAAttribute(t *testing.T) {
	mainHelper.Parallel(t)

	cases := []struct {
		path       string
		wantObject string
		wantField  string
		wantOK     bool
	}{
		{"user.attributes.Clearance", model.PropertyFieldObjectTypeUser, "Clearance", true},
		{"resource.attributes.Sensitivity", model.PropertyFieldObjectTypeChannel, "Sensitivity", true},
		{"user.email", "", "", false},
		{"resource.id", "", "", false},
		{"session.network_status", "", "", false},
		{"user.attributes.", "", "", false},
		{"resource.attributes.", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		objectType, fieldName, ok := splitCPAAttribute(c.path)
		assert.Equal(t, c.wantOK, ok, "ok mismatch for %q", c.path)
		assert.Equal(t, c.wantObject, objectType, "objectType mismatch for %q", c.path)
		assert.Equal(t, c.wantField, fieldName, "fieldName mismatch for %q", c.path)
	}
}

// TestAppMaskingResolver_ChannelFieldUsesUserHoldings verifies the shared-template
// bridge: a resource.attributes.<field> reference is masked by the caller's own
// USER-side holdings for the field the template names in mask_by_field_id,
// since users never hold channel values directly. A shared_only channel field
// whose named holdings field the caller partially holds must expose only the
// held option values.
//
// Run over both option-bearing types the clearance/classification pairing uses.
// Rank is the one that regresses if the resolver spells its type list out instead
// of asking Type.SupportsOptions(): a rank field would fall through to the
// caller's raw text values, which hold the option ID rather than its name, so
// every option would read as hidden.
func TestAppMaskingResolver_ChannelFieldUsesUserHoldings(t *testing.T) {
	mainHelper.Parallel(t)

	for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeSelect, model.PropertyFieldTypeRank} {
		t.Run(string(fieldType), func(t *testing.T) {
			assertChannelFieldUsesUserHoldings(t, fieldType)
		})
	}
}

func assertChannelFieldUsesUserHoldings(t *testing.T, fieldType model.PropertyFieldType) {
	t.Helper()
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	callerID := model.NewId()

	optA := model.NewId()
	optB := model.NewId()
	options := []any{
		map[string]any{"id": optA, "name": "A", "rank": 1},
		map[string]any{"id": optB, "name": "B", "rank": 2},
	}

	// Template field that both the user and channel fields link to.
	tmpl, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       celSafeName(),
		Type:       fieldType,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
	})
	require.NoError(t, sErr)

	linkedAttrs := func() model.StringInterface {
		return model.StringInterface{model.PropertyFieldAttributeOptions: options}
	}

	// A linked field declares no masking of its own -- the template owns the
	// scheme -- but it needs a permissions object of its own for the read paths
	// to treat it as converted, and both reads open so that masking is what
	// filters them rather than the tier. Fresh per field: Restrictions is a
	// pointer, and two fields must not share one.
	linkedPermissions := func() *model.Permissions {
		return &model.Permissions{
			Restrictions: &model.Restrictions{
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
			},
		}
	}

	// Store-level Create rather than the app layer: creating a field that links
	// to a masked template needs a caller holding field.write on that template,
	// which is not what this test is about. Reads still filter per caller.
	userField, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:       groupID,
		Name:          celSafeName(),
		Type:          fieldType,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &tmpl.ID,
		Attrs:         linkedAttrs(),
		Permissions:   linkedPermissions(),
	})
	require.NoError(t, sErr)

	channelFieldName := celSafeName()
	_, sErr = th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:       groupID,
		Name:          channelFieldName,
		Type:          fieldType,
		ObjectType:    model.PropertyFieldObjectTypeChannel,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &tmpl.ID,
		Attrs:         linkedAttrs(),
		Permissions:   linkedPermissions(),
	})
	require.NoError(t, sErr)

	// The template names the user field as where holdings live; nothing else
	// makes userField the resolver's choice.
	tmpl.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: userField.ID}}
	_, sErr = th.Store.PropertyField().Update(groupID, []*model.PropertyField{tmpl}, nil)
	require.NoError(t, sErr)

	// Caller holds option A on the USER field (users never hold channel values).
	// Written store-level because the field is protected (app-layer writes to
	// protected fields are plugin-only).
	_, vErr := th.Store.PropertyValue().Create(&model.PropertyValue{
		TargetID:   callerID,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    userField.ID,
		Value:      json.RawMessage(`"` + optA + `"`),
	})
	require.NoError(t, vErr)

	resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
	require.Nil(t, rErr)

	info, err := resolver.Resolve(model.PropertyFieldObjectTypeChannel, channelFieldName)
	require.NoError(t, err)
	require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
	assert.False(t, info.IsValueHidden("A"), "value the caller holds user-side must be visible on the channel field")
	assert.True(t, info.IsValueHidden("B"), "value the caller does not hold must be hidden on the channel field")
}

// TestHoldingsFieldFor_NoMaskByFieldIDFallsBackToUserSibling covers where a
// channel field's holdings come from when its template names no
// mask_by_field_id: the one user field linked to the same template, as the
// editor resolved it before mask_by_field_id existed, so a scheme that never
// set one keeps showing the caller its own held values. More than one such
// field is ambiguous and fails the reference closed rather than letting store
// order pick. A mask_by_field_id the template does name is used as declared,
// with no lookup at all. Each case is checked through both the policy editor's
// prefetch (fetchConditionFields + maskConditionValues) and the resolver the
// masked-expression paths use, since both read holdings through
// holdingsFieldFor.
func TestHoldingsFieldFor_NoMaskByFieldIDFallsBackToUserSibling(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	optA := model.NewId()
	optB := model.NewId()
	options := []any{
		map[string]any{"id": optA, "name": "A"},
		map[string]any{"id": optB, "name": "B"},
	}

	// Both reads open, so masking is what filters them rather than the tier.
	// Fresh per field: Restrictions is a pointer, and two fields must not
	// share one.
	openRestrictions := func() *model.Restrictions {
		return &model.Restrictions{
			Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
			Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
		}
	}

	newTemplate := func(t *testing.T) *model.PropertyField {
		t.Helper()
		tmpl, err := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:    groupID,
			Name:       celSafeName(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
		})
		require.NoError(t, err)
		return tmpl
	}

	setTemplateMasking := func(t *testing.T, tmpl *model.PropertyField, maskByFieldID string) {
		t.Helper()
		tmpl.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: maskByFieldID}}
		_, err := th.Store.PropertyField().Update(groupID, []*model.PropertyField{tmpl}, nil)
		require.NoError(t, err)
	}

	// newField creates a select field of objectType, linked to tmpl when tmpl
	// is non-nil. A linked field declares no masking of its own -- the
	// template owns the scheme; an unlinked one masks itself. Store-level
	// Create rather than the app layer: creating a field that links to a masked
	// template needs a caller holding field.write on that template, which is
	// not what this test is about. Reads still filter per caller.
	newField := func(t *testing.T, objectType string, tmpl *model.PropertyField) *model.PropertyField {
		t.Helper()
		field := &model.PropertyField{
			GroupID:     groupID,
			Name:        celSafeName(),
			Type:        model.PropertyFieldTypeSelect,
			ObjectType:  objectType,
			TargetType:  string(model.PropertyFieldTargetLevelSystem),
			Attrs:       model.StringInterface{model.PropertyFieldAttributeOptions: options},
			Permissions: &model.Permissions{Restrictions: openRestrictions()},
		}
		if tmpl != nil {
			field.LinkedFieldID = &tmpl.ID
		} else {
			field.Permissions.Masking = &model.Masking{}
		}
		created, err := th.Store.PropertyField().Create(field)
		require.NoError(t, err)
		return created
	}

	// hold records callerID holding optionID on a user field. Written
	// store-level because the field is protected.
	hold := func(t *testing.T, callerID string, field *model.PropertyField, optionID string) {
		t.Helper()
		_, err := th.Store.PropertyValue().Create(&model.PropertyValue{
			TargetID:   callerID,
			TargetType: model.PropertyValueTargetTypeUser,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      json.RawMessage(`"` + optionID + `"`),
		})
		require.NoError(t, err)
	}

	// editorView runs a resource.attributes condition naming both options
	// through the policy editor's masking and returns what survives.
	editorView := func(t *testing.T, callerID string, channelField *model.PropertyField) model.Condition {
		t.Helper()
		rctxWithCaller := RequestContextWithCallerID(rctx, callerID)
		conditions := []model.Condition{{
			Attribute: resourceAttributesPathPrefix + channelField.Name,
			Operator:  "in",
			Value:     []any{"A", "B"},
			ValueType: model.LiteralValue,
		}}
		fieldsByKey := th.App.fetchConditionFields(rctxWithCaller, conditions, groupID)
		th.App.maskConditionValues(rctxWithCaller, callerID, &conditions[0], groupID, fieldsByKey)
		return conditions[0]
	}

	resolve := func(t *testing.T, callerID string, channelField *model.PropertyField) (*model.MaskingFieldInfo, error) {
		t.Helper()
		resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
		require.Nil(t, rErr)
		return resolver.Resolve(model.PropertyFieldObjectTypeChannel, channelField.Name)
	}

	t.Run("the one linked user field supplies the holdings", func(t *testing.T) {
		callerID := model.NewId()
		tmpl := newTemplate(t)
		sibling := newField(t, model.PropertyFieldObjectTypeUser, tmpl)
		channelField := newField(t, model.PropertyFieldObjectTypeChannel, tmpl)
		setTemplateMasking(t, tmpl, "")
		hold(t, callerID, sibling, optA)

		cond := editorView(t, callerID, channelField)
		assert.Equal(t, []any{"A"}, cond.Value, "the value the caller holds on the linked user field must stay visible")
		assert.True(t, cond.HasMaskedValues)

		info, err := resolve(t, callerID, channelField)
		require.NoError(t, err)
		require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
		assert.False(t, info.IsValueHidden("A"), "the value the caller holds on the linked user field must be visible")
		assert.True(t, info.IsValueHidden("B"), "a value the caller does not hold must be hidden")

		// The fallback is the editor's alone: the property read path still
		// resolves the channel field's holdings to the field itself, which
		// stores no user-keyed values, so its option list stays empty.
		read, appErr := th.App.GetPropertyField(RequestContextWithCallerID(rctx, callerID), groupID, channelField.ID)
		require.Nil(t, appErr)
		assert.Empty(t, extractVisibleOptionNames(read), "the channel field's own read must not pick up the linked user field's holdings")
	})

	t.Run("two linked user fields are ambiguous and fail closed", func(t *testing.T) {
		callerID := model.NewId()
		tmpl := newTemplate(t)
		first := newField(t, model.PropertyFieldObjectTypeUser, tmpl)
		second := newField(t, model.PropertyFieldObjectTypeUser, tmpl)
		channelField := newField(t, model.PropertyFieldObjectTypeChannel, tmpl)
		setTemplateMasking(t, tmpl, "")
		hold(t, callerID, first, optA)
		hold(t, callerID, second, optB)

		_, appErr := th.App.holdingsFieldFor(RequestContextWithCallerID(rctx, callerID), groupID, model.PropertyFieldObjectTypeChannel, channelField.Name)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pap.masking.ambiguous_sibling.app_error", appErr.Id)

		cond := editorView(t, callerID, channelField)
		assert.Nil(t, cond.Value, "an ambiguous holdings field must mask every value")
		assert.True(t, cond.HasMaskedValues)

		_, err := resolve(t, callerID, channelField)
		require.Error(t, err)
	})

	t.Run("no linked user field masks everything", func(t *testing.T) {
		callerID := model.NewId()
		tmpl := newTemplate(t)
		// A user field holding A exists but links nothing, so it is no
		// sibling and is never consulted.
		unlinked := newField(t, model.PropertyFieldObjectTypeUser, nil)
		channelField := newField(t, model.PropertyFieldObjectTypeChannel, tmpl)
		setTemplateMasking(t, tmpl, "")
		hold(t, callerID, unlinked, optA)

		cond := editorView(t, callerID, channelField)
		assert.Equal(t, []any{}, cond.Value, "with no holdings field every value masks")
		assert.True(t, cond.HasMaskedValues)

		info, err := resolve(t, callerID, channelField)
		require.NoError(t, err)
		require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
		assert.True(t, info.IsValueHidden("A"))
		assert.True(t, info.IsValueHidden("B"))
	})

	// The store only accepts a mask_by_field_id naming a live user field
	// linked to the template, so a declared holdings field is always one of
	// the linked user fields; with a second one beside it, the lookup would
	// fail as ambiguous were it consulted at all.
	t.Run("a declared mask_by_field_id wins over the other linked user field", func(t *testing.T) {
		callerID := model.NewId()
		tmpl := newTemplate(t)
		named := newField(t, model.PropertyFieldObjectTypeUser, tmpl)
		other := newField(t, model.PropertyFieldObjectTypeUser, tmpl)
		channelField := newField(t, model.PropertyFieldObjectTypeChannel, tmpl)
		setTemplateMasking(t, tmpl, named.ID)
		hold(t, callerID, named, optA)
		hold(t, callerID, other, optB)

		cond := editorView(t, callerID, channelField)
		assert.Equal(t, []any{"A"}, cond.Value, "holdings must come from the declared field alone")
		assert.True(t, cond.HasMaskedValues)

		info, err := resolve(t, callerID, channelField)
		require.NoError(t, err)
		assert.False(t, info.IsValueHidden("A"))
		assert.True(t, info.IsValueHidden("B"), "the other linked user field's holdings must not be consulted")
	})

	// The shape the conversion gives a master shared_only scheme whose template
	// never converted to masked: the template stays unmasked with open reads,
	// and each linked field has its own reads narrowed to none instead. The
	// linked fields' own mode is source_only, stricter than the template's
	// public, and that is what the reference must report.
	t.Run("linked fields with no reads under an unmasked template mask everything", func(t *testing.T) {
		callerID := model.NewId()
		tmpl := newTemplate(t)
		tmpl.Permissions = &model.Permissions{Restrictions: openRestrictions()}
		_, err := th.Store.PropertyField().Update(groupID, []*model.PropertyField{tmpl}, nil)
		require.NoError(t, err)

		unreadable := func(t *testing.T, objectType string) *model.PropertyField {
			t.Helper()
			created, cErr := th.Store.PropertyField().Create(&model.PropertyField{
				GroupID:       groupID,
				Name:          celSafeName(),
				Type:          model.PropertyFieldTypeSelect,
				ObjectType:    objectType,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				LinkedFieldID: &tmpl.ID,
				Attrs:         model.StringInterface{model.PropertyFieldAttributeOptions: options},
				Permissions: &model.Permissions{Restrictions: &model.Restrictions{
					Value:  model.ReadWrite{Read: model.PermissionLevelNone},
					Option: model.ReadWrite{Read: model.PermissionLevelNone},
				}},
			})
			require.NoError(t, cErr)
			return created
		}
		sibling := unreadable(t, model.PropertyFieldObjectTypeUser)
		channelField := unreadable(t, model.PropertyFieldObjectTypeChannel)
		hold(t, callerID, sibling, optA)

		cond := editorView(t, callerID, channelField)
		assert.Nil(t, cond.Value, "no literal may show on a field nobody may read")
		assert.True(t, cond.HasMaskedValues)

		info, err := resolve(t, callerID, channelField)
		require.NoError(t, err)
		require.Equal(t, model.MaskingFieldAccessSourceOnly, info.Access)
		assert.True(t, info.IsValueHidden("A"))
		assert.True(t, info.IsValueHidden("B"))
	})
}

// TestHoldingsFieldFor_HoldingsOnAnotherOptionList covers a channel reference
// of type rank or graph whose holdings field does not read the reference's
// option list. Ranks and graph edges are comparable only within one list, and
// option names and IDs repeat across lists (an unlinked copy keeps its
// template's), so what the caller holds there proves nothing about this list:
// every literal masks. Each case runs through both the policy editor's
// prefetch (fetchConditionFields + maskConditionValues) and the resolver the
// masked-expression paths use, since both read holdings through holdingsFieldFor.
func TestHoldingsFieldFor_HoldingsOnAnotherOptionList(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	names := []string{"Top Secret", "Secret", "Internal"}

	// newTemplate creates a template of fieldType whose options are, from the
	// top, Top Secret > Secret > Internal: ranks 3/2/1 for a rank field, a
	// chain of edges for a graph. Fresh option IDs each call, so two templates
	// share names and nothing else. It returns the IDs by name.
	newTemplate := func(t *testing.T, fieldType model.PropertyFieldType) (*model.PropertyField, map[string]string) {
		t.Helper()
		ids := map[string]string{}
		options := make([]any, 0, len(names))
		for i, n := range names {
			ids[n] = model.NewId()
			opt := map[string]any{"id": ids[n], "name": n}
			if fieldType == model.PropertyFieldTypeRank {
				opt["rank"] = len(names) - i
			}
			options = append(options, opt)
		}
		tmpl, err := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:    groupID,
			Name:       celSafeName(),
			Type:       fieldType,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
		})
		require.NoError(t, err)
		if fieldType == model.PropertyFieldTypeGraph {
			require.NoError(t, th.Store.PropertyField().MutateOptions(groupID, tmpl.ID, tmpl.UpdateAt, nil, []*model.PropertyOptionEdge{
				{FieldID: tmpl.ID, ChildOptionID: ids["Secret"], ParentOptionID: ids["Top Secret"]},
				{FieldID: tmpl.ID, ChildOptionID: ids["Internal"], ParentOptionID: ids["Secret"]},
			}, nil))
		}
		return tmpl, ids
	}

	refetch := func(t *testing.T, field *model.PropertyField) *model.PropertyField {
		t.Helper()
		got, err := th.Store.PropertyField().Get(rctx, groupID, field.ID)
		require.NoError(t, err)
		return got
	}

	setPermissions := func(t *testing.T, field *model.PropertyField, permissions *model.Permissions) *model.PropertyField {
		t.Helper()
		field = refetch(t, field)
		field.Permissions = permissions
		updated, err := th.Store.PropertyField().Update(groupID, []*model.PropertyField{field}, nil)
		require.NoError(t, err)
		return updated[0]
	}

	// newLinked creates a field of objectType linked to tmpl. Both reads are
	// open, so masking is what filters them rather than the tier. Store-level
	// Create: creating a field that links to a masked template needs a caller
	// holding field.write on it, which is not what this test is about.
	newLinked := func(t *testing.T, objectType string, tmpl *model.PropertyField) *model.PropertyField {
		t.Helper()
		created, err := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:       groupID,
			Name:          celSafeName(),
			Type:          tmpl.Type,
			ObjectType:    objectType,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			LinkedFieldID: &tmpl.ID,
			Permissions: &model.Permissions{Restrictions: &model.Restrictions{
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
			}},
		})
		require.NoError(t, err)
		return created
	}

	// hold records callerID holding the option on a user field, written
	// store-level because the field is protected.
	hold := func(t *testing.T, callerID string, field *model.PropertyField, optionID string) {
		t.Helper()
		value := `"` + optionID + `"`
		if field.Type == model.PropertyFieldTypeGraph {
			value = `[` + value + `]`
		}
		_, err := th.Store.PropertyValue().Create(&model.PropertyValue{
			TargetID:   callerID,
			TargetType: model.PropertyValueTargetTypeUser,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      json.RawMessage(value),
		})
		require.NoError(t, err)
	}

	// editorView runs a condition naming all three options through the policy
	// editor's masking and returns what survives.
	editorView := func(t *testing.T, callerID string, channelField *model.PropertyField) model.Condition {
		t.Helper()
		rctxWithCaller := RequestContextWithCallerID(rctx, callerID)
		conditions := []model.Condition{{
			Attribute: resourceAttributesPathPrefix + channelField.Name,
			Operator:  "in",
			Value:     []any{"Top Secret", "Secret", "Internal"},
			ValueType: model.LiteralValue,
		}}
		fieldsByKey := th.App.fetchConditionFields(rctxWithCaller, conditions, groupID)
		th.App.maskConditionValues(rctxWithCaller, callerID, &conditions[0], groupID, fieldsByKey)
		return conditions[0]
	}

	// assertVisible checks both observation paths: exactly the named literals
	// are visible, in either of them.
	assertVisible := func(t *testing.T, callerID string, channelField *model.PropertyField, visible ...string) {
		t.Helper()
		cond := editorView(t, callerID, channelField)
		want := make([]any, len(visible))
		for i, n := range visible {
			want[i] = n
		}
		assert.ElementsMatch(t, want, cond.Value)
		assert.Equal(t, len(visible) < len(names), cond.HasMaskedValues)

		resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
		require.Nil(t, rErr)
		info, err := resolver.Resolve(model.PropertyFieldObjectTypeChannel, channelField.Name)
		require.NoError(t, err)
		require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
		for _, n := range names {
			assert.Equal(t, !slices.Contains(visible, n), info.IsValueHidden(n), n)
		}
	}

	for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeRank, model.PropertyFieldTypeGraph} {
		// newScheme builds the masked scheme: a template, the user field its
		// mask_by_field_id names, and the channel field a policy references.
		newScheme := func(t *testing.T) (tmpl, holdings, channelField *model.PropertyField, ids map[string]string) {
			t.Helper()
			tmpl, ids = newTemplate(t, fieldType)
			holdings = newLinked(t, model.PropertyFieldObjectTypeUser, tmpl)
			channelField = newLinked(t, model.PropertyFieldObjectTypeChannel, tmpl)
			tmpl = setPermissions(t, tmpl, &model.Permissions{Masking: &model.Masking{MaskByFieldID: holdings.ID}})
			return tmpl, holdings, channelField, ids
		}

		t.Run(string(fieldType)+": a holder sees its own rank and the ones below", func(t *testing.T) {
			_, holdings, channelField, ids := newScheme(t)

			secretHolder := model.NewId()
			hold(t, secretHolder, holdings, ids["Secret"])
			assertVisible(t, secretHolder, channelField, "Secret", "Internal")

			topSecretHolder := model.NewId()
			hold(t, topSecretHolder, holdings, ids["Top Secret"])
			assertVisible(t, topSecretHolder, channelField, "Top Secret", "Secret", "Internal")
		})

		// Each break is applied store-level, which does not re-check the
		// template's mask_by_field_id when the holdings field changes. The caller
		// holds "Secret" on the list the holdings field now reads, so the only
		// thing that can hide it is the reference noticing the lists differ.
		breaks := []struct {
			name  string
			apply func(t *testing.T, callerID string, tmpl, holdings *model.PropertyField, ids map[string]string)
		}{
			{"relinked to another template", func(t *testing.T, callerID string, _, holdings *model.PropertyField, _ map[string]string) {
				// The other template carries a masking of its own, so the holdings
				// field stays shared_only; otherwise the access-mode guard masks it
				// regardless. The first template's IDs are not on the new list, so
				// the caller holds the new list's Secret.
				other, otherIDs := newTemplate(t, fieldType)
				setPermissions(t, other, &model.Permissions{Masking: &model.Masking{}})
				holdings = refetch(t, holdings)
				holdings.LinkedFieldID = &other.ID
				_, err := th.Store.PropertyField().Update(groupID, []*model.PropertyField{holdings}, nil)
				require.NoError(t, err)
				hold(t, callerID, holdings, otherIDs["Secret"])
			}},
			{"unlinked", func(t *testing.T, callerID string, tmpl, holdings *model.PropertyField, ids map[string]string) {
				// Unlinking keeps the template's option IDs, so the caller's held
				// Secret still matches an option on the copy.
				holdings = refetch(t, holdings)
				holdings.LinkedFieldID = nil
				holdings.Permissions = &model.Permissions{
					Restrictions: holdings.Permissions.Restrictions,
					Masking:      &model.Masking{},
				}
				holdings.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: refetch(t, tmpl).Attrs[model.PropertyFieldAttributeOptions]}
				_, err := th.Store.PropertyField().Update(groupID, []*model.PropertyField{holdings}, nil)
				require.NoError(t, err)
				hold(t, callerID, holdings, ids["Secret"])
			}},
			{"deleted", func(t *testing.T, callerID string, _, holdings *model.PropertyField, ids map[string]string) {
				hold(t, callerID, holdings, ids["Secret"])
				require.NoError(t, th.Store.PropertyField().Delete(groupID, holdings.ID))
			}},
		}
		for _, b := range breaks {
			t.Run(string(fieldType)+": holdings field "+b.name+" masks every literal", func(t *testing.T) {
				tmpl, holdings, channelField, ids := newScheme(t)
				callerID := model.NewId()
				b.apply(t, callerID, tmpl, holdings, ids)
				assertVisible(t, callerID, channelField)
			})
		}
	}

	// The sibling fallback: a template naming no mask_by_field_id takes its
	// holdings from the one user field linked to it, which reads the template's
	// list by construction.
	t.Run("rank: the sibling fallback follows rank order", func(t *testing.T) {
		tmpl, ids := newTemplate(t, model.PropertyFieldTypeRank)
		sibling := newLinked(t, model.PropertyFieldObjectTypeUser, tmpl)
		channelField := newLinked(t, model.PropertyFieldObjectTypeChannel, tmpl)
		setPermissions(t, tmpl, &model.Permissions{Masking: &model.Masking{}})

		callerID := model.NewId()
		hold(t, callerID, sibling, ids["Top Secret"])
		assertVisible(t, callerID, channelField, "Top Secret", "Secret", "Internal")
	})
}

// TestAppMaskingResolver_ChannelFieldNamedHoldingsPublic guards the fail-open
// hole where the channel field is protected (shared_only) but the user field
// its template names as mask_by_field_id is public (linked fields do NOT
// inherit access mode at creation). The access mode must come from the
// channel field, not the named holdings field, and because a public holdings
// field's options are not held-filtered, the select values fail closed (all
// hidden) rather than leaking every option name.
func TestAppMaskingResolver_ChannelFieldNamedHoldingsPublic(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	callerID := model.NewId()

	optA := model.NewId()
	optB := model.NewId()
	options := []any{
		map[string]any{"id": optA, "name": "A"},
		map[string]any{"id": optB, "name": "B"},
	}

	tmpl, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       celSafeName(),
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeTemplate,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
	})
	require.NoError(t, sErr)

	// Named holdings field: PUBLIC (access mode unset) — the misconfiguration
	// the fix must not trust.
	userField, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:       groupID,
		Name:          celSafeName(),
		Type:          model.PropertyFieldTypeSelect,
		ObjectType:    model.PropertyFieldObjectTypeUser,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &tmpl.ID,
		Attrs:         model.StringInterface{model.PropertyFieldAttributeOptions: options},
	})
	require.NoError(t, sErr)

	// Channel field: shared_only (protected).
	channelFieldName := celSafeName()
	_, sErr = th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:       groupID,
		Name:          channelFieldName,
		Type:          model.PropertyFieldTypeSelect,
		ObjectType:    model.PropertyFieldObjectTypeChannel,
		TargetType:    string(model.PropertyFieldTargetLevelSystem),
		LinkedFieldID: &tmpl.ID,
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: options,
			model.PropertyAttrsProtected:        true,
			model.PropertyAttrsAccessMode:       model.PropertyAccessModeSharedOnly,
		},
	})
	require.NoError(t, sErr)

	tmpl.Permissions = &model.Permissions{Masking: &model.Masking{MaskByFieldID: userField.ID}}
	_, sErr = th.Store.PropertyField().Update(groupID, []*model.PropertyField{tmpl}, nil)
	require.NoError(t, sErr)

	resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
	require.Nil(t, rErr)

	info, err := resolver.Resolve(model.PropertyFieldObjectTypeChannel, channelFieldName)
	require.NoError(t, err)
	require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access,
		"access mode must come from the protected channel field, not the public holdings field")
	assert.True(t, info.IsValueHidden("A"), "protected channel field with a public named holdings field must fail closed, not leak option names")
	assert.True(t, info.IsValueHidden("B"), "protected channel field with a public named holdings field must fail closed, not leak option names")
}

// TestAppMaskingResolver_HierarchyAndLadderUseOptionNames covers the two field
// types whose values name an option but which are not select or multiselect. Both
// were sent down the text path, which unmarshals the caller's stored value as a
// string — a graph value is an array and fails outright, and a rank value is an
// option identifier where a name is wanted. Either way nothing came back visible,
// so every value in a policy condition against such a field masked, and a policy
// written on a hierarchy rendered blank to the administrator reading it.
func TestAppMaskingResolver_HierarchyAndLadderUseOptionNames(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	// A masked field with both reads open: masking is what filters these, not
	// the tier. Declared on the field itself, which is where an unlinked
	// object_type:user field's holdings resolve to.
	maskedPermissions := func() *model.Permissions {
		return &model.Permissions{
			Restrictions: &model.Restrictions{
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
			},
			Masking: &model.Masking{},
		}
	}

	// Store-level writes throughout: the value the caller holds is on a masked
	// field, which no human may write. Reads still run the masking the test is
	// about, and the fields carry the permissions object the backfill
	// guarantees -- without one the resolver's read of the caller's own data
	// comes back refused and every value masks.
	t.Run("a graph field reports the option names the caller covers", func(t *testing.T) {
		air, jet, f18 := model.NewId(), model.NewId(), model.NewId()
		field, sErr := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:    groupID,
			Name:       celSafeName(),
			Type:       model.PropertyFieldTypeGraph,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": air, "name": "Air Program"},
				map[string]any{"id": jet, "name": "Fighter Jet Program"},
				map[string]any{"id": f18, "name": "F-18 Program"},
			}},
			Permissions: maskedPermissions(),
		})
		require.NoError(t, sErr)

		//	Air Program ── Fighter Jet Program ── F-18 Program
		require.NoError(t, th.Store.PropertyField().MutateOptions(groupID, field.ID, field.UpdateAt, nil, []*model.PropertyOptionEdge{
			{FieldID: field.ID, ChildOptionID: jet, ParentOptionID: air},
			{FieldID: field.ID, ChildOptionID: f18, ParentOptionID: jet},
		}, nil))

		callerID := model.NewId()
		_, vErr := th.Store.PropertyValue().Create(&model.PropertyValue{
			TargetID:   callerID,
			TargetType: model.PropertyValueTargetTypeUser,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      json.RawMessage(`["` + jet + `"]`),
		})
		require.NoError(t, vErr)

		resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
		require.Nil(t, rErr)

		info, err := resolver.Resolve(model.PropertyFieldObjectTypeUser, field.Name)
		require.NoError(t, err)
		require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
		assert.False(t, info.IsValueHidden("Fighter Jet Program"), "the option the caller holds")
		assert.False(t, info.IsValueHidden("F-18 Program"), "an option below the one the caller holds")
		assert.True(t, info.IsValueHidden("Air Program"), "an option above the one the caller holds")
	})

	t.Run("a rank field reports the caller's own rank and the ranks below it, not above", func(t *testing.T) {
		secret, confidential, public := model.NewId(), model.NewId(), model.NewId()
		field, sErr := th.Store.PropertyField().Create(&model.PropertyField{
			GroupID:    groupID,
			Name:       celSafeName(),
			Type:       model.PropertyFieldTypeRank,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": public, "name": "Public", "rank": 1},
				map[string]any{"id": confidential, "name": "Confidential", "rank": 2},
				map[string]any{"id": secret, "name": "Secret", "rank": 3},
			}},
			Permissions: maskedPermissions(),
		})
		require.NoError(t, sErr)

		callerID := model.NewId()
		_, vErr := th.Store.PropertyValue().Create(&model.PropertyValue{
			TargetID:   callerID,
			TargetType: model.PropertyValueTargetTypeUser,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      json.RawMessage(`"` + confidential + `"`),
		})
		require.NoError(t, vErr)

		resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
		require.Nil(t, rErr)

		info, err := resolver.Resolve(model.PropertyFieldObjectTypeUser, field.Name)
		require.NoError(t, err)
		require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
		assert.False(t, info.IsValueHidden("Confidential"), "the caller's own rank")
		assert.False(t, info.IsValueHidden("Public"), "a rank below the caller's")
		assert.True(t, info.IsValueHidden("Secret"), "a rank above the caller's")
	})
}

// TestAppMaskingResolver_GraphWithheldOptionList covers the graph field this
// type exists for: one with more options than a read inlines, so the read hook
// withholds the list entirely instead of handing back an inlined-but-filtered
// one. extractVisibleOptionNames alone would then see no options at all and
// mask every literal, including ones the caller does hold — the symptom this
// resolves by answering each literal through PropertyService.CoveredBy instead
// of the inlined list.
func TestAppMaskingResolver_GraphWithheldOptionList(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	air, jet, f18 := model.NewId(), model.NewId(), model.NewId()
	// One chain of three at the front, and filler past the cap behind it —
	// the shape a real graph field is expected to have.
	options := []any{
		map[string]any{"id": air, "name": "Air Program"},
		map[string]any{"id": jet, "name": "Fighter Jet Program"},
		map[string]any{"id": f18, "name": "F-18 Program"},
	}
	for i := len(options); i <= model.PropertyFieldMaxHydratedOptions; i++ {
		options = append(options, map[string]any{"id": model.NewId(), "name": fmt.Sprintf("Program %04d", i)})
	}

	field, sErr := th.Store.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       celSafeName(),
		Type:       model.PropertyFieldTypeGraph,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: options,
		},
		// Masked with both reads open, the shape the backfill leaves behind:
		// masking is what filters this read, not the tier, and the resolver
		// reads the caller's own value back through the property system, which
		// refuses a field carrying no permissions object at all.
		Permissions: &model.Permissions{
			Restrictions: &model.Restrictions{
				Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
			},
			Masking: &model.Masking{},
		},
	})
	require.NoError(t, sErr)

	//	Air Program ── Fighter Jet Program ── F-18 Program
	require.NoError(t, th.Store.PropertyField().MutateOptions(groupID, field.ID, field.UpdateAt, nil, []*model.PropertyOptionEdge{
		{FieldID: field.ID, ChildOptionID: jet, ParentOptionID: air},
		{FieldID: field.ID, ChildOptionID: f18, ParentOptionID: jet},
	}, nil))

	callerID := model.NewId()
	_, vErr := th.Store.PropertyValue().Create(&model.PropertyValue{
		TargetID:   callerID,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    field.ID,
		Value:      json.RawMessage(`["` + jet + `"]`),
	})
	require.NoError(t, vErr)

	// Confirm the size actually pushed this read past the cap, rather than
	// silently exercising the already-covered inlined path.
	rctxWithCaller := RequestContextWithCallerID(rctx, callerID)
	readField, appErr := th.App.GetPropertyFieldByNameForObjectType(rctxWithCaller, groupID, "", model.PropertyFieldObjectTypeUser, field.Name)
	require.Nil(t, appErr)
	require.True(t, model.PropertyFieldOptionsOmitted(readField.Attrs), "field must read back with its option list withheld")

	resolver, rErr := newMaskingResolver(th.App, rctx, callerID)
	require.Nil(t, rErr)

	info, err := resolver.Resolve(model.PropertyFieldObjectTypeUser, field.Name)
	require.NoError(t, err)
	require.Equal(t, model.MaskingFieldAccessSharedOnly, info.Access)
	assert.False(t, info.IsValueHidden("Fighter Jet Program"), "the option the caller holds")
	assert.False(t, info.IsValueHidden("F-18 Program"), "an option below the one the caller holds")
	assert.True(t, info.IsValueHidden("Air Program"), "an option above the one the caller holds")
}

// TestGetMaskedVisualAST_GraphWithheldOptionList covers the policy editor's
// masking path (maskConditionValues -> graphConditionVisibleNames) for the
// same withheld-option-list graph field TestAppMaskingResolver_GraphWithheldOptionList
// covers on the resolver path. The two paths resolve the same question with
// different code and can disagree, so both need their own coverage.
func TestGetMaskedVisualAST_GraphWithheldOptionList(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	rctx := request.TestContext(t)

	cpaGroup, gErr := th.App.GetPropertyGroup(rctx, model.AccessControlPropertyGroupName)
	require.Nil(t, gErr)
	groupID := cpaGroup.ID

	air, jet, f18 := model.NewId(), model.NewId(), model.NewId()
	// One chain of three at the front, and filler past the cap behind it —
	// the shape a real graph field is expected to have.
	options := []any{
		map[string]any{"id": air, "name": "Air Program"},
		map[string]any{"id": jet, "name": "Fighter Jet Program"},
		map[string]any{"id": f18, "name": "F-18 Program"},
	}
	for i := len(options); i <= model.PropertyFieldMaxHydratedOptions; i++ {
		options = append(options, map[string]any{"id": model.NewId(), "name": fmt.Sprintf("Program %04d", i)})
	}

	fieldName := celSafeName()
	graphField := &model.PropertyField{
		GroupID:    groupID,
		Name:       fieldName,
		Type:       model.PropertyFieldTypeGraph,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: options,
			model.PropertyAttrsProtected:        true,
			model.PropertyAttrsAccessMode:       model.PropertyAccessModeSharedOnly,
		},
	}
	graphField.Permissions = model.PermissionsFromLegacy(graphField, model.LegacyConversionOpts{ConvertAttrs: true})
	field, sErr := th.Store.PropertyField().Create(graphField)
	require.NoError(t, sErr)

	//	Air Program ── Fighter Jet Program ── F-18 Program
	require.NoError(t, th.Store.PropertyField().MutateOptions(groupID, field.ID, field.UpdateAt, nil, []*model.PropertyOptionEdge{
		{FieldID: field.ID, ChildOptionID: jet, ParentOptionID: air},
		{FieldID: field.ID, ChildOptionID: f18, ParentOptionID: jet},
	}, nil))

	callerID := model.NewId()
	_, vErr := th.Store.PropertyValue().Create(&model.PropertyValue{
		TargetID:   callerID,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    field.ID,
		Value:      json.RawMessage(`["` + jet + `"]`),
	})
	require.NoError(t, vErr)

	// Confirm the size actually pushed this read past the cap, rather than
	// silently exercising the already-covered inlined path.
	rctxWithCaller := RequestContextWithCallerID(rctx, callerID)
	readField, appErr := th.App.GetPropertyFieldByNameForObjectType(rctxWithCaller, groupID, "", model.PropertyFieldObjectTypeUser, fieldName)
	require.Nil(t, appErr)
	require.True(t, model.PropertyFieldOptionsOmitted(readField.Attrs), "field must read back with its option list withheld")

	attribute := "user.attributes." + fieldName

	t.Run("single-literal condition on the held option survives", func(t *testing.T) {
		visualAST := &model.VisualExpression{
			Conditions: []model.Condition{
				{Attribute: attribute, Operator: "==", Value: "Fighter Jet Program", ValueType: model.LiteralValue},
			},
		}
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(visualAST, nil).Once()

		result, err := th.App.GetMaskedVisualAST(rctx, "irrelevant", callerID)
		require.Nil(t, err)
		require.Len(t, result.Conditions, 1)
		assert.Equal(t, "Fighter Jet Program", result.Conditions[0].Value)
		assert.False(t, result.Conditions[0].HasMaskedValues)
		mockACS.AssertExpectations(t)
	})

	t.Run("single-literal condition on an option above the held one is removed", func(t *testing.T) {
		visualAST := &model.VisualExpression{
			Conditions: []model.Condition{
				{Attribute: attribute, Operator: "==", Value: "Air Program", ValueType: model.LiteralValue},
			},
		}
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(visualAST, nil).Once()

		result, err := th.App.GetMaskedVisualAST(rctx, "irrelevant", callerID)
		require.Nil(t, err)
		require.Len(t, result.Conditions, 1)
		assert.Nil(t, result.Conditions[0].Value)
		assert.True(t, result.Conditions[0].HasMaskedValues)
		mockACS.AssertExpectations(t)
	})

	t.Run("multi-literal condition partially masks", func(t *testing.T) {
		visualAST := &model.VisualExpression{
			Conditions: []model.Condition{
				{Attribute: attribute, Operator: "in", Value: []any{"F-18 Program", "Air Program"}, ValueType: model.LiteralValue},
			},
		}
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(visualAST, nil).Once()

		result, err := th.App.GetMaskedVisualAST(rctx, "irrelevant", callerID)
		require.Nil(t, err)
		require.Len(t, result.Conditions, 1)
		assert.Equal(t, []any{"F-18 Program"}, result.Conditions[0].Value, "an option below the held one survives")
		assert.True(t, result.Conditions[0].HasMaskedValues, "the option above the held one was removed")
		mockACS.AssertExpectations(t)
	})
}

// capturePublishedTeamPolicyEvents runs publish and returns the
// team_access_control_updated events it sent, decoded from the cluster
// messages that Publish emits.
func capturePublishedTeamPolicyEvents(t *testing.T, cluster *testlib.FakeClusterInterface, publish func()) []*model.WebSocketEvent {
	t.Helper()
	cluster.ClearMessages()
	publish()

	var events []*model.WebSocketEvent
	for _, msg := range cluster.SelectMessages(func(msg *model.ClusterMessage) bool {
		return msg.Event == model.ClusterEventPublish
	}) {
		ev, err := model.WebSocketEventFromJSON(bytes.NewReader(msg.Data))
		require.NoError(t, err)
		if ev.EventType() == model.WebsocketEventTeamAccessControlUpdated {
			events = append(events, ev)
		}
	}
	return events
}

// publishedTeam decodes the team payload carried by a published event.
func publishedTeam(t *testing.T, ev *model.WebSocketEvent) *model.Team {
	t.Helper()
	raw, ok := ev.GetData()["team"].(string)
	require.True(t, ok, "event must carry the team as a JSON string")
	var team model.Team
	require.NoError(t, json.Unmarshal([]byte(raw), &team))
	return &team
}

func TestPublishTeamPolicyEnforcedUpdatesForTeams(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	cluster := &testlib.FakeClusterInterface{}
	th.Server.Platform().SetCluster(cluster)
	t.Cleanup(func() { th.Server.Platform().SetCluster(nil) })

	// newEnforcedTeam creates a team with a real membership policy so that
	// GetTeam reports PolicyEnforced and the policy store returns its actions.
	newEnforcedTeam := func(t *testing.T) *model.Team {
		t.Helper()
		team := th.CreateTeam(t)
		saveTeamPolicyForAuditTests(t, th, team.Id)
		return team
	}

	t.Run("publishes once per distinct team with the enforced flag and actions", func(t *testing.T) {
		teamA := newEnforcedTeam(t)
		teamB := newEnforcedTeam(t)

		events := capturePublishedTeamPolicyEvents(t, cluster, func() {
			th.App.publishTeamPolicyEnforcedUpdatesForTeams(th.Context,
				[]string{"", teamA.Id, teamB.Id, teamA.Id, "", teamB.Id, teamA.Id})
		})

		require.Len(t, events, 2)
		for i, team := range []*model.Team{teamA, teamB} {
			assert.Equal(t, team.Id, events[i].GetBroadcast().TeamId)
			got := publishedTeam(t, events[i])
			assert.Equal(t, team.Id, got.Id)
			assert.True(t, got.PolicyEnforced)
			assert.Equal(t, map[string]bool{model.AccessControlPolicyActionMembership: true}, got.PolicyActions)
			assert.Empty(t, got.Email, "team payload must be sanitized before broadcast")
			assert.Empty(t, got.InviteId, "team payload must be sanitized before broadcast")
		}
	})

	t.Run("follows input order of first occurrence", func(t *testing.T) {
		teams := []*model.Team{newEnforcedTeam(t), newEnforcedTeam(t), newEnforcedTeam(t)}

		events := capturePublishedTeamPolicyEvents(t, cluster, func() {
			th.App.publishTeamPolicyEnforcedUpdatesForTeams(th.Context,
				[]string{teams[0].Id, teams[1].Id, teams[0].Id, teams[2].Id})
		})

		require.Len(t, events, 3)
		for i, team := range teams {
			assert.Equal(t, team.Id, publishedTeam(t, events[i]).Id)
		}
	})

	t.Run("team without a policy is published as not enforced with no actions", func(t *testing.T) {
		team := th.CreateTeam(t)

		events := capturePublishedTeamPolicyEvents(t, cluster, func() {
			th.App.publishTeamPolicyEnforcedUpdatesForTeams(th.Context, []string{team.Id})
		})

		require.Len(t, events, 1)
		got := publishedTeam(t, events[0])
		assert.Equal(t, team.Id, got.Id)
		assert.False(t, got.PolicyEnforced)
		assert.Empty(t, got.PolicyActions)
	})

	t.Run("empty input publishes nothing", func(t *testing.T) {
		events := capturePublishedTeamPolicyEvents(t, cluster, func() {
			th.App.publishTeamPolicyEnforcedUpdatesForTeams(th.Context, nil)
			th.App.publishTeamPolicyEnforcedUpdatesForTeams(th.Context, []string{"", ""})
		})
		assert.Empty(t, events)
	})

	t.Run("continues after a missing team", func(t *testing.T) {
		present := newEnforcedTeam(t)
		missing := model.NewId()

		events := capturePublishedTeamPolicyEvents(t, cluster, func() {
			th.App.publishTeamPolicyEnforcedUpdatesForTeams(th.Context, []string{missing, present.Id})
		})

		require.Len(t, events, 1)
		got := publishedTeam(t, events[0])
		assert.Equal(t, present.Id, got.Id)
		assert.True(t, got.PolicyEnforced)
	})
}

func TestChildIDsFromPolicyPropsUnknownShapes(t *testing.T) {
	mainHelper.Parallel(t)
	cases := map[string]*model.AccessControlPolicy{
		"nil policy":  nil,
		"nil props":   {},
		"missing key": {Props: map[string]any{"other": []string{"a"}}},
		"wrong type":  {Props: map[string]any{"child_ids": "a"}},
		"nil value":   {Props: map[string]any{"child_ids": nil}},
		"int slice":   {Props: map[string]any{"child_ids": []int{1}}},
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			ids, ok := childIDsFromPolicyProps(p)
			assert.False(t, ok)
			assert.Nil(t, ids)
		})
	}
}

func TestChildIDsFromPolicyPropsStringSlice(t *testing.T) {
	mainHelper.Parallel(t)
	p := &model.AccessControlPolicy{Props: map[string]any{"child_ids": []string{"a", "b"}}}
	ids, ok := childIDsFromPolicyProps(p)
	require.True(t, ok)
	assert.Equal(t, []string{"a", "b"}, ids)

	p = &model.AccessControlPolicy{Props: map[string]any{"child_ids": []string{}}}
	ids, ok = childIDsFromPolicyProps(p)
	require.True(t, ok)
	assert.Empty(t, ids)
}

func TestChildIDsFromPolicyPropsAnySlice(t *testing.T) {
	mainHelper.Parallel(t)
	p := &model.AccessControlPolicy{Props: map[string]any{"child_ids": []any{"a", 5, "b", nil, "c"}}}
	ids, ok := childIDsFromPolicyProps(p)
	require.True(t, ok)
	assert.Equal(t, []string{"a", "b", "c"}, ids)

	p = &model.AccessControlPolicy{Props: map[string]any{"child_ids": []any{}}}
	ids, ok = childIDsFromPolicyProps(p)
	require.True(t, ok)
	assert.NotNil(t, ids)
	assert.Empty(t, ids)

	p = &model.AccessControlPolicy{Props: map[string]any{"child_ids": []any{1, 2}}}
	ids, ok = childIDsFromPolicyProps(p)
	require.True(t, ok)
	assert.NotNil(t, ids)
	assert.Empty(t, ids)
}

func TestEffectiveAccessModeUsingFailsClosedOnTemplateRead(t *testing.T) {
	templateID := model.NewId()
	linked := &model.PropertyField{
		ID:            model.NewId(),
		ObjectType:    model.PropertyFieldObjectTypeUser,
		LinkedFieldID: &templateID,
		Permissions: &model.Permissions{Restrictions: &model.Restrictions{
			Value:  model.ReadWrite{Read: model.PermissionLevelEveryone},
			Option: model.ReadWrite{Read: model.PermissionLevelEveryone},
		}},
	}

	t.Run("a template read error reports the linked field masked", func(t *testing.T) {
		mode := effectiveAccessModeUsing(linked, func(string) (*model.PropertyField, error) {
			return nil, fmt.Errorf("store unavailable")
		})
		assert.Equal(t, model.PropertyAccessModeSharedOnly, mode)
	})

	t.Run("a missing template reports the linked field masked", func(t *testing.T) {
		mode := effectiveAccessModeUsing(linked, func(string) (*model.PropertyField, error) {
			return nil, nil
		})
		assert.Equal(t, model.PropertyAccessModeSharedOnly, mode)
	})

	t.Run("a readable public template reports the linked field public", func(t *testing.T) {
		mode := effectiveAccessModeUsing(linked, func(string) (*model.PropertyField, error) {
			return &model.PropertyField{ID: templateID, Permissions: linked.Permissions}, nil
		})
		assert.Equal(t, model.PropertyAccessModePublic, mode)
	})

	t.Run("a template read error keeps a linked field's own source_only", func(t *testing.T) {
		unreadable := &model.PropertyField{
			ID:            model.NewId(),
			ObjectType:    model.PropertyFieldObjectTypeUser,
			LinkedFieldID: &templateID,
			Permissions: &model.Permissions{Restrictions: &model.Restrictions{
				Value:  model.ReadWrite{Read: model.PermissionLevelNone},
				Option: model.ReadWrite{Read: model.PermissionLevelNone},
			}},
		}
		mode := effectiveAccessModeUsing(unreadable, func(string) (*model.PropertyField, error) {
			return nil, fmt.Errorf("store unavailable")
		})
		assert.Equal(t, model.PropertyAccessModeSourceOnly, mode)
	})
}
