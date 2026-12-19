// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAccessControlAttributeValidationHook(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_validation", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID)
	th.service.AddHook(hook)

	t.Run("allows valid visibility on create", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttrVisibility: "always"},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.NotEmpty(t, created.ID)
	})

	t.Run("rejects invalid visibility on create", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttrVisibility: "public"},
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "visibility")
	})

	t.Run("rejects non-numeric sort_order on create", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttrSortOrder: "not_a_number"},
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "sort_order")
	})

	t.Run("allows numeric sort_order on create", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttrSortOrder: float64(1.5)},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.NotEmpty(t, created.ID)
	})

	t.Run("allows classification and smart label actions on create", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
			Attrs: model.StringInterface{model.PropertyFieldAttrActions: []any{
				model.PropertyFieldActionDisplayBannerTop,
				model.PropertyFieldActionDisplayLabelHeader,
				model.PropertyFieldActionDisplayLabelInfo,
			}},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		require.Equal(t, []any{
			model.PropertyFieldActionDisplayBannerTop,
			model.PropertyFieldActionDisplayLabelHeader,
			model.PropertyFieldActionDisplayLabelInfo,
		}, created.Attrs[model.PropertyFieldAttrActions])
	})

	// The classification banner is the only production writer of actions today,
	// on a system-object linked field. Its exact round trip has to keep working:
	// this validation is new, the banner is not.
	t.Run("classification banner actions round-trip through create, patch, and clear", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "system",
			Attrs: model.StringInterface{model.PropertyFieldAttrActions: []any{
				model.PropertyFieldActionDisplayBannerTop,
				model.PropertyFieldActionDisplayBannerBottom,
			}},
		})
		require.NoError(t, createErr)

		field.Attrs = model.StringInterface{model.PropertyFieldAttrActions: []any{model.PropertyFieldActionDisplayBannerTop}}
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		require.Equal(t, []any{model.PropertyFieldActionDisplayBannerTop}, updated.Attrs[model.PropertyFieldAttrActions])

		// Disabling the banner sends an empty list, which clears the key rather
		// than storing []. Both read as "no actions" client-side.
		updated.Attrs = model.StringInterface{model.PropertyFieldAttrActions: []any{}}
		cleared, _, clearErr := th.service.UpdatePropertyField(th.Context, group.ID, updated)
		require.NoError(t, clearErr)
		require.NotContains(t, cleared.Attrs, model.PropertyFieldAttrActions)
	})

	t.Run("rejects invalid actions on create", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
			Attrs:      model.StringInterface{model.PropertyFieldAttrActions: []any{"unknown"}},
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "unknown action")
	})

	t.Run("rejects invalid visibility on update", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		field.Attrs = model.StringInterface{model.PropertyFieldAttrVisibility: "bad"}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "visibility")
	})

	t.Run("rejects invalid actions on update", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
		})

		field.Attrs = model.StringInterface{model.PropertyFieldAttrActions: []any{"unknown"}}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "unknown action")
	})

	// Mirrors the lenient grandfather for Name: attrs are merged on PATCH, so a
	// field carrying an actions value that is no longer valid has to stay editable
	// on every other attr rather than needing delete/recreate to fix.
	t.Run("grandfathers an untouched invalid actions value on update", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
			Attrs:      model.StringInterface{model.PropertyFieldAttrActions: []any{"retired_action"}},
		})

		field.Attrs = model.StringInterface{
			model.PropertyFieldAttrActions:     []any{"retired_action"},
			model.PropertyFieldAttrDisplayName: "Renamed",
		}
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		assert.Equal(t, "Renamed", updated.Attrs[model.PropertyFieldAttrDisplayName])

		// Changing actions still gets the strict check.
		field.Attrs = model.StringInterface{model.PropertyFieldAttrActions: []any{"retired_action", "unknown"}}
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "unknown action")
	})

	t.Run("required and editable round-trip through create, patch, and clear", func(t *testing.T) {
		// editable=false locks a channel field, which only a v3 group can hold.
		v3Group, v3Err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_validation_v3", Version: model.PropertyGroupVersionV3})
		require.NoError(t, v3Err)
		th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, v3Group.ID))

		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    v3Group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
				model.PropertyFieldAttrEditable: false,
			},
		})
		require.NoError(t, createErr)
		require.Equal(t, true, field.Attrs[model.PropertyFieldAttrRequired])
		require.Equal(t, false, field.Attrs[model.PropertyFieldAttrEditable])

		field.Attrs = model.StringInterface{
			model.PropertyFieldAttrRequired: false,
			model.PropertyFieldAttrEditable: true,
		}
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, v3Group.ID, field)
		require.NoError(t, updateErr)
		require.Equal(t, false, updated.Attrs[model.PropertyFieldAttrRequired])
		require.Equal(t, true, updated.Attrs[model.PropertyFieldAttrEditable])

		// Unsetting sends nil, which clears the key. For editable that restores the
		// permissive default, so absent and true have to stay indistinguishable.
		updated.Attrs = model.StringInterface{
			model.PropertyFieldAttrRequired: nil,
			model.PropertyFieldAttrEditable: nil,
		}
		cleared, _, clearErr := th.service.UpdatePropertyField(th.Context, v3Group.ID, updated)
		require.NoError(t, clearErr)
		require.NotContains(t, cleared.Attrs, model.PropertyFieldAttrRequired)
		require.NotContains(t, cleared.Attrs, model.PropertyFieldAttrEditable)
	})

	t.Run("rejects non-boolean required on create", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
			Attrs:      model.StringInterface{model.PropertyFieldAttrRequired: "true"},
		})
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "required")
	})

	t.Run("rejects non-boolean editable on update", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
		})

		field.Attrs = model.StringInterface{model.PropertyFieldAttrEditable: 1}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "editable")
	})

	// required describes a binding, not a value, so it is object-type-agnostic
	// like every other attr. editable=false locks only a channel field, so on
	// any other object type it is dropped; editable=true means the same as absent
	// and is kept.
	t.Run("required is accepted on other object types, editable false is dropped", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
				model.PropertyFieldAttrEditable: false,
			},
		})
		require.NoError(t, createErr)
		assert.Equal(t, true, created.Attrs[model.PropertyFieldAttrRequired])
		assert.NotContains(t, created.Attrs, model.PropertyFieldAttrEditable)

		editable, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttrEditable: true},
		})
		require.NoError(t, createErr)
		assert.Equal(t, true, editable.Attrs[model.PropertyFieldAttrEditable])
	})

	// A bad boolean must not be smuggled past validation by riding along with
	// keys that are themselves valid.
	t.Run("rejects a bad boolean alongside valid attrs", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "channel",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrVisibility: model.PropertyFieldVisibilityAlways,
				model.PropertyFieldAttrSortOrder:  float64(2),
				model.PropertyFieldAttrActions:    []any{model.PropertyFieldActionDisplayLabelHeader},
				model.PropertyFieldAttrRequired:   []any{true},
			},
		})
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "required")
	})

	t.Run("skips validation for unmanaged groups", func(t *testing.T) {
		otherGroup, groupErr := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_other_group", Version: model.PropertyGroupVersionV2})
		require.NoError(t, groupErr)

		field := &model.PropertyField{
			GroupID:    otherGroup.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttrVisibility: "invalid_but_ignored"},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.NotEmpty(t, created.ID)
	})

	t.Run("validates value_type on upsert — rejects invalid email", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "email_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrValueType: "email",
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"not-an-email"`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "email")
	})

	t.Run("validates value_type on upsert — accepts valid email", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "email_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrValueType: "email",
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"test@example.com"`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("skips value_type validation for non-text fields", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "date_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeDate,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"2024-01-01"`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("allows empty value even with value_type", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "email_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrValueType: "email",
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`""`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	// Select field validation tests

	t.Run("select — accepts valid option ID", func(t *testing.T) {
		optionID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "select_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID, "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"` + optionID + `"`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("select — rejects non-existent option ID", func(t *testing.T) {
		optionID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "select_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID, "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"` + model.NewId() + `"`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "does not exist")
	})

	t.Run("select — allows empty string value", func(t *testing.T) {
		optionID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "select_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID, "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`""`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	// Multiselect field validation tests

	t.Run("multiselect — accepts valid option IDs", func(t *testing.T) {
		optionID1 := model.NewId()
		optionID2 := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiselect_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID1, "name": "Option 1"},
					map[string]any{"id": optionID2, "name": "Option 2"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`["` + optionID1 + `","` + optionID2 + `"]`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("multiselect — rejects if any option ID is invalid", func(t *testing.T) {
		optionID1 := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiselect_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID1, "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`["` + optionID1 + `","` + model.NewId() + `"]`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "does not exist")
	})

	t.Run("multiselect — accepts empty array", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiselect_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`[]`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	// Graph field validation tests

	// newGraphField creates a graph field holding one option per given name, and
	// reports the identifier each name was given.
	newGraphField := func(t *testing.T, names ...string) (*model.PropertyField, map[string]string) {
		t.Helper()
		options := make([]any, 0, len(names))
		for _, name := range names {
			options = append(options, map[string]any{"id": model.NewId(), "name": name})
		}
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "graph_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeGraph,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
		})

		ids := make(map[string]string, len(names))
		for _, option := range options {
			option := option.(map[string]any)
			ids[option["name"].(string)] = option["id"].(string)
		}
		return field, ids
	}

	graphValue := func(field *model.PropertyField, optionIDs ...string) *model.PropertyValue {
		encoded, err := json.Marshal(optionIDs)
		require.NoError(t, err)
		return &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      encoded,
		}
	}

	t.Run("graph — accepts the options the field holds", func(t *testing.T) {
		field, ids := newGraphField(t, "Air Program", "Fighter Jet Program")

		result, upsertErr := th.service.UpsertPropertyValue(th.Context, graphValue(field, ids["Air Program"], ids["Fighter Jet Program"]))
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("graph — rejects an option the field does not hold", func(t *testing.T) {
		field, ids := newGraphField(t, "Air Program")

		_, upsertErr := th.service.UpsertPropertyValue(th.Context, graphValue(field, ids["Air Program"], model.NewId()))
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "does not exist")
	})

	t.Run("graph — rejects an option listed twice", func(t *testing.T) {
		field, ids := newGraphField(t, "Air Program")

		_, upsertErr := th.service.UpsertPropertyValue(th.Context, graphValue(field, ids["Air Program"], ids["Air Program"]))
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "listed more than once")
	})

	t.Run("graph — rejects a value that is not an array of options", func(t *testing.T) {
		field, ids := newGraphField(t, "Air Program")

		value := graphValue(field)
		value.Value = json.RawMessage(`"` + ids["Air Program"] + `"`)
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "expected string array value for graph field")
	})

	t.Run("graph — accepts a field whose options are past the point of being served inline", func(t *testing.T) {
		// The state a graph field is normally in: a field with more than
		// model.PropertyFieldMaxHydratedOptions options reads back with no option
		// list at all, so a check against the inlined list would refuse every value
		// written to one. This is the subtest that fails if the check ever stops
		// asking the option rows.
		names := make([]string, 0, model.PropertyFieldMaxHydratedOptions+1)
		for i := range model.PropertyFieldMaxHydratedOptions + 1 {
			names = append(names, fmt.Sprintf("Program %d", i))
		}
		field, ids := newGraphField(t, names...)

		stored, getErr := th.service.GetPropertyField(th.Context, group.ID, field.ID)
		require.NoError(t, getErr)
		require.True(t, model.PropertyFieldOptionsOmitted(stored.Attrs), "the field should read back without its option list")

		result, upsertErr := th.service.UpsertPropertyValue(th.Context, graphValue(field, ids["Program 7"]))
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("graph — a value naming a deleted option is still readable", func(t *testing.T) {
		// An option is soft-deleted, and the values pointing at it are left alone:
		// such a value is ignored everywhere it is read rather than being an error,
		// which is how the property system has always treated one. Only writing it
		// again is refused.
		field, ids := newGraphField(t, "Air Program", "Sea Program")

		written, upsertErr := th.service.UpsertPropertyValue(th.Context, graphValue(field, ids["Air Program"], ids["Sea Program"]))
		require.NoError(t, upsertErr)

		require.NoError(t, th.dbStore.PropertyField().DeleteOptions(group.ID, field.ID, 0, []string{ids["Sea Program"]}))

		read, getErr := th.service.GetPropertyValue(th.Context, group.ID, written.ID)
		require.NoError(t, getErr)
		var held []string
		require.NoError(t, json.Unmarshal(read.Value, &held))
		assert.ElementsMatch(t, []string{ids["Air Program"], ids["Sea Program"]}, held)

		_, rewriteErr := th.service.UpsertPropertyValue(th.Context, graphValue(field, ids["Air Program"], ids["Sea Program"]))
		require.Error(t, rewriteErr, "writing the dangling option again should be refused")
		assert.Contains(t, rewriteErr.Error(), "does not exist")
	})

	t.Run("a value of a type nothing validates is refused", func(t *testing.T) {
		// Not reachable through a stored field: every type the model allows has a
		// case, so the field this needs cannot be created. The refusal exists so that
		// adding a type and forgetting to validate its values is a failure rather
		// than a field whose values nothing checks at all, and calling the check
		// directly is the only way to reach it.
		_, err := hook.validateValueAgainstField(
			&model.PropertyField{ID: model.NewId(), GroupID: group.ID, Type: "spline"},
			&model.PropertyValue{Value: json.RawMessage(`"anything"`)},
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "values of a spline field are not validated")
	})

	// User field validation tests

	t.Run("user — accepts valid user ID", func(t *testing.T) {
		userID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "user_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeUser,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"` + userID + `"`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("user — rejects invalid user ID format", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "user_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeUser,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"not-a-valid-id"`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "invalid user id")
	})

	t.Run("user — allows empty string", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "user_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeUser,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`""`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	// Multiuser field validation tests

	t.Run("multiuser — accepts valid user IDs", func(t *testing.T) {
		userID1 := model.NewId()
		userID2 := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiuser_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiuser,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`["` + userID1 + `","` + userID2 + `"]`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	t.Run("multiuser — rejects if any user ID is invalid", func(t *testing.T) {
		validID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiuser_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiuser,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`["` + validID + `","bad-id"]`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "invalid user id")
	})

	t.Run("multiuser — accepts empty array", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiuser_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiuser,
			TargetType: "system",
			ObjectType: "user",
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`[]`),
		}
		result, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.NoError(t, upsertErr)
		assert.NotEmpty(t, result.ID)
	})

	// Edge case: select with wrong JSON type

	t.Run("select — rejects non-string JSON value", func(t *testing.T) {
		optionID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "select_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID, "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`123`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "expected string value")
	})

	t.Run("multiselect — rejects non-array JSON value", func(t *testing.T) {
		optionID := model.NewId()
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "multiselect_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": optionID, "name": "Option 1"},
				},
			},
		})

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"not-an-array"`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "expected string array")
	})

	t.Run("upsert with unknown field id returns ErrFieldNotFound", func(t *testing.T) {
		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    model.NewId(),
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"anything"`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.ErrorIs(t, upsertErr, ErrFieldNotFound)
		var resultsMismatchErr *store.ErrResultsMismatch
		assert.ErrorAs(t, upsertErr, &resultsMismatchErr, "original store error should remain in chain")
	})

	// Group permission enforcement tests
	//
	// These tests run with the hook configured with a nil permissionChecker
	// (see the Setup block at the top of this test function). In that
	// configuration, managed="admin" is default-denied since there is no
	// way to verify the caller's admin status. The "allowed" side of the
	// authorization matrix is covered in TestAccessControlAttributeValidationHookManagedAuthorization.

	t.Run("create field with managed=admin is rejected when no permission checker is configured", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "managed=admin")
	})

	t.Run("create field without managed sets PermissionValues to member", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelMember, *created.PermissionValues)
		require.NotNil(t, created.PermissionField)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionField)
		require.NotNil(t, created.PermissionOptions)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionOptions)
	})

	t.Run("create channel-object field without managed sets PermissionValues to admin", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs:      model.StringInterface{},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelAdmin, *created.PermissionValues)
	})

	t.Run("create channel-object field does not downgrade a caller-pinned PermissionValues", func(t *testing.T) {
		member := model.PermissionLevelMember
		field := &model.PropertyField{
			GroupID:          group.ID,
			Name:             "field_" + model.NewId(),
			Type:             model.PropertyFieldTypeText,
			TargetType:       "system",
			ObjectType:       model.PropertyFieldObjectTypeChannel,
			PermissionValues: &member,
			Attrs:            model.StringInterface{},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelMember, *created.PermissionValues)
	})

	t.Run("update channel-object field to remove managed fills unset PermissionValues with admin", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		})

		field.Attrs = model.StringInterface{}
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		require.NotNil(t, updated.PermissionValues)
		assert.Equal(t, model.PermissionLevelAdmin, *updated.PermissionValues)
	})

	t.Run("update field to managed=admin is rejected when no permission checker is configured", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{},
		})

		field.Attrs = model.StringInterface{
			model.CustomProfileAttributesPropertyAttrsManaged: "admin",
		}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "managed=admin")
	})

	t.Run("update field to remove managed sets PermissionValues to member", func(t *testing.T) {
		member := model.PermissionLevelMember
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:          group.ID,
			Name:             "field_" + model.NewId(),
			Type:             model.PropertyFieldTypeText,
			TargetType:       "system",
			ObjectType:       "user",
			PermissionValues: &member,
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		})

		field.Attrs = model.StringInterface{}
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		require.NotNil(t, updated.PermissionValues)
		assert.Equal(t, model.PermissionLevelMember, *updated.PermissionValues)
	})

	t.Run("sanitization on create: defaults visibility to when_set", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.Equal(t, model.CustomProfileAttributesVisibilityWhenSet, created.Attrs[model.CustomProfileAttributesPropertyAttrsVisibility])
	})

	t.Run("sanitization on create: trims display_name and rejects when too long", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsDisplayName: "  Department Head  ",
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.Equal(t, "Department Head", created.Attrs[model.CustomProfileAttributesPropertyAttrsDisplayName])

		// Build a 256-rune string — exceeds the 255-rune cap (PropertyFieldNameMaxRunes).
		tooLong := strings.Repeat("a", model.PropertyFieldNameMaxRunes+1)
		bad := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.CustomProfileAttributesPropertyAttrsDisplayName: tooLong},
		}
		_, badErr := th.service.CreatePropertyField(th.Context, bad)
		require.Error(t, badErr)
		assert.Contains(t, badErr.Error(), "display_name")
	})

	t.Run("sanitization on update: rejects display_name longer than max", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		field.Attrs = model.StringInterface{
			model.CustomProfileAttributesPropertyAttrsDisplayName: strings.Repeat("a", model.PropertyFieldNameMaxRunes+1),
		}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "display_name")
	})

	t.Run("sanitization on update: rejects unknown value_type on text field", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		field.Attrs = model.StringInterface{model.PropertyFieldAttrValueType: "wat"}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "value_type")
	})

	t.Run("sanitization on update: rejects unknown managed value", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		field.Attrs = model.StringInterface{model.PropertyFieldAttrManaged: "kinda"}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "managed")
	})

	t.Run("name validation on create: rejects non-CEL identifier", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "Has Space",
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		var appErr *model.AppError
		require.ErrorAs(t, createErr, &appErr)
		assert.Equal(t, "model.cpa_field.name.invalid_charset.app_error", appErr.Id)
	})

	t.Run("name validation on create: rejects CEL reserved word", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "for",
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		var appErr *model.AppError
		require.ErrorAs(t, createErr, &appErr)
		assert.Equal(t, "model.cpa_field.name.reserved_word.app_error", appErr.Id)
	})

	t.Run("name validation on create: accepts CEL-safe identifier", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "department_head",
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.Equal(t, "department_head", created.Name)
	})

	t.Run("name validation on update: lenient grandfather lets non-conforming name through when unchanged", func(t *testing.T) {
		// Direct store insert bypasses the hook so we can seed a name that
		// would fail current validation, simulating a field that predates it.
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "legacy name",
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		// Patch a different attr without touching Name — should succeed.
		field.Attrs = model.StringInterface{model.PropertyFieldAttrVisibility: "always"}
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		assert.Equal(t, "legacy name", updated.Name)
	})

	t.Run("name validation on update: rejects rename to non-CEL identifier", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "good_name_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		field.Name = "Bad Name"
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		var appErr *model.AppError
		require.ErrorAs(t, updateErr, &appErr)
		assert.Equal(t, "model.cpa_field.name.invalid_charset.app_error", appErr.Id)
	})

	t.Run("name validation on update: rejects rename to CEL reserved word", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "good_name_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		field.Name = "in"
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.Error(t, updateErr)
		var appErr *model.AppError
		require.ErrorAs(t, updateErr, &appErr)
		assert.Equal(t, "model.cpa_field.name.reserved_word.app_error", appErr.Id)
	})

	t.Run("name validation on update: accepts rename to CEL-safe identifier", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "old_name_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		newName := "new_name_" + model.NewId()
		field.Name = newName
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		assert.Equal(t, newName, updated.Name)
	})

	t.Run("name validation on batch update: lenient grandfather applies per-field", func(t *testing.T) {
		grandfathered := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "still legacy",
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})
		renamable := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "rename_src_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		// Touch grandfathered without renaming; rename renamable to a CEL-safe
		// name. Both should be accepted.
		grandfathered.Attrs = model.StringInterface{model.PropertyFieldAttrVisibility: "hidden"}
		newName := "rename_dst_" + model.NewId()
		renamable.Name = newName
		_, _, _, updateErr := th.service.UpdatePropertyFields(th.Context, group.ID, []*model.PropertyField{grandfathered, renamable})
		require.NoError(t, updateErr)
	})

	t.Run("name validation on batch update: one bad rename rejects the batch", func(t *testing.T) {
		ok := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "ok_src_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})
		bad := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "bad_src_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		ok.Name = "ok_dst_" + model.NewId()
		bad.Name = "for" // CEL reserved word
		_, _, _, updateErr := th.service.UpdatePropertyFields(th.Context, group.ID, []*model.PropertyField{ok, bad})
		require.Error(t, updateErr)
		var appErr *model.AppError
		require.ErrorAs(t, updateErr, &appErr)
		assert.Equal(t, "model.cpa_field.name.reserved_word.app_error", appErr.Id)
	})

	t.Run("text — rejects value exceeding max length", func(t *testing.T) {
		field := th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
		})

		// Create a string longer than PropertyFieldValueTypeTextMaxLength (64)
		longValue := make([]byte, 0, 70)
		for range 70 {
			longValue = append(longValue, 'a')
		}

		value := &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: "user",
			Value:      json.RawMessage(`"` + string(longValue) + `"`),
		}
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		require.Error(t, upsertErr)
		assert.Contains(t, upsertErr.Error(), "maximum length")
	})

	t.Run("sanitizeAndValidateOptions writes back canonical []any of map[string]any", func(t *testing.T) {
		// Downstream readers (model.PropertyFieldInlineOptions, EnsureOptionIDs, store-layer
		// serialization) expect the canonical loose-typed shape. A typed
		// PropertyOptions slice from the hook breaks the linked-options diff
		// on every no-op patch — see commit bc15075016.
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"id": model.NewId(), "name": "A", "color": "#fff"},
					map[string]any{"id": model.NewId(), "name": "B", "color": "#000"},
				},
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		opts, ok := created.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.True(t, ok, "options should be []any after hook canonicalization, got %T", created.Attrs[model.PropertyFieldAttributeOptions])
		require.Len(t, opts, 2)
		for _, opt := range opts {
			_, ok := opt.(map[string]any)
			assert.True(t, ok, "each option element should be map[string]any, got %T", opt)
		}
	})

	t.Run("sanitizeAndValidateOptions carries a graph field's parents through", func(t *testing.T) {
		// That canonicalization decodes each option into a fixed shape and encodes it
		// again, which drops every key the shape does not name. The options above
		// carry none that matter; the parents of a graph field's option do, and a
		// hierarchy silently dropped here would leave every option a root -- covered
		// by nothing, so every rule written over it denies.
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeGraph,
			TargetType: "system",
			ObjectType: "template",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Air"},
					map[string]any{"name": "Fighter Jet", "parents": []string{"Air"}},
				},
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		options := created.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.Len(t, options, 2)
		air := options[0].(map[string]any)["id"].(string)
		jet := options[1].(map[string]any)["id"].(string)

		above, resolveErr := th.service.AncestorsOrSelf(th.Context, created, []string{jet})
		require.NoError(t, resolveErr)
		assert.ElementsMatch(t, []string{jet, air}, above[jet])
	})
}

func TestAccessControlAttributeValidationHookManagedAuthorization(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_managed_auth", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	adminUserID := model.NewId()
	regularUserID := model.NewId()

	permChecker := func(_ request.CTX, userID string, perm *model.Permission) bool {
		return userID == adminUserID && perm.Id == model.PermissionManageSystem.Id
	}

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{PermissionChecker: permChecker}, group.ID)
	th.service.AddHook(hook)

	t.Run("admin can create field with managed=admin", func(t *testing.T) {
		rctx := RequestContextWithCallerID(th.Context, adminUserID)
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		}
		created, createErr := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, createErr)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionValues)
	})

	t.Run("non-admin is blocked from creating field with managed=admin", func(t *testing.T) {
		rctx := RequestContextWithCallerID(th.Context, regularUserID)
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		}
		_, createErr := th.service.CreatePropertyField(rctx, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "permission")
	})

	t.Run("non-admin can create field without managed attr", func(t *testing.T) {
		rctx := RequestContextWithCallerID(th.Context, regularUserID)
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{},
		}
		created, createErr := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, createErr)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelMember, *created.PermissionValues)
	})

	t.Run("non-admin is blocked from updating field to managed=admin", func(t *testing.T) {
		// Create field as admin
		adminRctx := RequestContextWithCallerID(th.Context, adminUserID)
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)

		// Try to update as non-admin
		rctx := RequestContextWithCallerID(th.Context, regularUserID)
		created.Attrs = model.StringInterface{
			model.CustomProfileAttributesPropertyAttrsManaged: "admin",
		}
		_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, created)
		require.Error(t, updateErr)
		assert.Contains(t, updateErr.Error(), "permission")
	})

	t.Run("admin can update field to managed=admin", func(t *testing.T) {
		rctx := RequestContextWithCallerID(th.Context, adminUserID)
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{},
		}
		created, createErr := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, createErr)

		created.Attrs = model.StringInterface{
			model.CustomProfileAttributesPropertyAttrsManaged: "admin",
		}
		updated, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, created)
		require.NoError(t, updateErr)
		require.NotNil(t, updated.PermissionValues)
		assert.Equal(t, model.PermissionLevelSysadmin, *updated.PermissionValues)
	})

	t.Run("managed check skipped for unmanaged groups", func(t *testing.T) {
		otherGroup, groupErr := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_other_managed", Version: model.PropertyGroupVersionV2})
		require.NoError(t, groupErr)

		rctx := RequestContextWithCallerID(th.Context, regularUserID)
		field := &model.PropertyField{
			GroupID:    otherGroup.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		}
		// Should succeed because the hook doesn't apply to this group
		created, createErr := th.service.CreatePropertyField(rctx, field)
		require.NoError(t, createErr)
		// The hook didn't pin PermissionValues to sysadmin for this group, so the
		// unset column converted to value.write none, which is what is stored.
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelNone, *created.PermissionValues)
	})

	t.Run("empty caller ID is rejected (default-deny for unidentified callers)", func(t *testing.T) {
		// th.Context has no caller ID set. The hook must treat this as
		// non-admin and block managed=admin rather than silently
		// promoting to sysadmin.
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsManaged: "admin",
			},
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "managed=admin")
	})
}

// TestAccessControlAttributeValidationHookRankOptions exercises the rank-field
// option validation in sanitizeAndValidateOptions: a directly-authored rank
// field requires a positive, unique rank on every option, while non-rank
// fields keep any stray rank values (as opaque order-carriers) so a
// rank->select->rank round-trip preserves option ordering. Conversion repair
// is covered by TestAccessControlAttributeValidationHookRankConversion.
func TestAccessControlAttributeValidationHookRankOptions(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_rank_validation", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID)
	th.service.AddHook(hook)

	rankField := func(options []any) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: options,
			},
		}
	}

	// optionRank reads the rank stored on the option at the given index of a
	// persisted field's canonical []any options, reporting whether the key was
	// present at all (JSON numbers decode as float64).
	optionRank := func(t *testing.T, field *model.PropertyField, idx int) (float64, bool) {
		t.Helper()
		opts, ok := field.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.True(t, ok, "options should be []any, got %T", field.Attrs[model.PropertyFieldAttributeOptions])
		require.Greater(t, len(opts), idx)
		m, ok := opts[idx].(map[string]any)
		require.True(t, ok, "option should be map[string]any, got %T", opts[idx])
		raw, present := m["rank"]
		if !present || raw == nil {
			return 0, false
		}
		f, ok := raw.(float64)
		require.True(t, ok, "rank should decode as float64, got %T", raw)
		return f, true
	}

	t.Run("valid rank options pass and persist their ranks", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, rankField([]any{
			map[string]any{"name": "UNCLASSIFIED", "rank": 1},
			map[string]any{"name": "SECRET", "rank": 2},
			map[string]any{"name": "TOP SECRET", "rank": 3},
		}))
		require.NoError(t, createErr)

		for i, want := range []float64{1, 2, 3} {
			got, present := optionRank(t, created, i)
			assert.True(t, present, "option %d should retain its rank", i)
			assert.Equal(t, want, got, "option %d rank", i)
		}
	})

	t.Run("zero rank is rejected", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(th.Context, rankField([]any{
			map[string]any{"name": "BASE", "rank": 0},
			map[string]any{"name": "HIGHER", "rank": 5},
		}))
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "positive")
	})

	t.Run("option missing rank is rejected", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(th.Context, rankField([]any{
			map[string]any{"name": "HAS_RANK", "rank": 1},
			map[string]any{"name": "NO_RANK"},
		}))
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "missing rank")
	})

	t.Run("negative rank is rejected", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(th.Context, rankField([]any{
			map[string]any{"name": "NEGATIVE", "rank": -1},
		}))
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "positive")
	})

	t.Run("duplicate rank is rejected", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyField(th.Context, rankField([]any{
			map[string]any{"name": "FIRST", "rank": 2},
			map[string]any{"name": "SECOND", "rank": 2},
		}))
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "duplicate")
	})

	t.Run("non-rank field preserves stray rank values", func(t *testing.T) {
		// Ranks are meaningless on a select field, but we keep them so a later
		// conversion back to rank can recover the original ordering. They ride
		// along untouched; only a conversion into rank normalizes them.
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "A", "color": "#fff", "rank": 7},
					map[string]any{"name": "B", "color": "#000", "rank": 9},
				},
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		for i, want := range []float64{7, 9} {
			got, present := optionRank(t, created, i)
			assert.True(t, present, "select-field option %d should keep its rank", i)
			assert.Equal(t, want, got, "select-field option %d rank", i)
		}
	})

	t.Run("non-rank field keeps even non-positive or duplicate ranks", func(t *testing.T) {
		// Rank is unvalidated on a select field: it is just an opaque
		// order-carrier, so zero, negative, and duplicate values all ride
		// along untouched until a conversion into rank normalizes them.
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "A", "rank": -3},
					map[string]any{"name": "B", "rank": 0},
					map[string]any{"name": "C", "rank": 0},
				},
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		for i, want := range []float64{-3, 0, 0} {
			got, present := optionRank(t, created, i)
			assert.True(t, present, "select-field option %d should keep its rank", i)
			assert.Equal(t, want, got, "select-field option %d rank", i)
		}
	})
}

// TestAccessControlAttributeValidationHookDuplicateOptionIDs covers the
// rejection of an inline option list that repeats an option ID. Without it the
// store's upsert conflicts on (FieldID, ID) twice in one statement and the
// caller gets a 500 for what is a client error.
func TestAccessControlAttributeValidationHookDuplicateOptionIDs(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_duplicate_option_ids", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID)
	th.service.AddHook(hook)

	selectField := func(options []any) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: options,
			},
		}
	}

	t.Run("create with a repeated option id is refused and names the id", func(t *testing.T) {
		repeatedID := model.NewId()
		_, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"id": repeatedID, "name": "A"},
			map[string]any{"id": repeatedID, "name": "B"},
		}))
		require.ErrorIs(t, createErr, ErrInvalidFieldAttrs)
		assert.Contains(t, createErr.Error(), repeatedID)
	})

	t.Run("the id is named even when the names also collide", func(t *testing.T) {
		repeatedID := model.NewId()
		_, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"id": repeatedID, "name": "A"},
			map[string]any{"id": repeatedID, "name": "A"},
		}))
		require.ErrorIs(t, createErr, ErrInvalidFieldAttrs)
		assert.Contains(t, createErr.Error(), "duplicate option id")
		assert.Contains(t, createErr.Error(), repeatedID)
	})

	t.Run("update with a repeated option id is refused and names the id", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"name": "A"},
			map[string]any{"name": "B"},
		}))
		require.NoError(t, createErr)

		repeatedID := model.NewId()
		field.Attrs[model.PropertyFieldAttributeOptions] = []any{
			map[string]any{"id": repeatedID, "name": "A"},
			map[string]any{"id": repeatedID, "name": "B"},
		}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.ErrorIs(t, updateErr, ErrInvalidFieldAttrs)
		assert.Contains(t, updateErr.Error(), repeatedID)
	})
}

// TestAccessControlAttributeValidationHookRankConversion covers the repair that
// runs when a field is converted INTO rank from another type: arbitrary option
// ranks (non-sequential, duplicated, or missing) are renumbered to a gap-free
// 1..N sequence that preserves relative order, while directly editing an
// existing rank field still rejects invalid ranks rather than repairing them.
func TestAccessControlAttributeValidationHookRankConversion(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_rank_conversion", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID)
	th.service.AddHook(hook)

	// ranksByName parses a persisted field's canonical []any options into a
	// name -> rank map, plus the set of names whose rank is absent.
	ranksByName := func(t *testing.T, field *model.PropertyField) (map[string]int, map[string]struct{}) {
		t.Helper()
		opts, ok := field.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.True(t, ok, "options should be []any, got %T", field.Attrs[model.PropertyFieldAttributeOptions])
		ranks := map[string]int{}
		missing := map[string]struct{}{}
		for _, o := range opts {
			m, ok := o.(map[string]any)
			require.True(t, ok, "option should be map[string]any, got %T", o)
			name, _ := m["name"].(string)
			raw, present := m["rank"]
			if !present || raw == nil {
				missing[name] = struct{}{}
				continue
			}
			f, ok := raw.(float64)
			require.True(t, ok, "rank should decode as float64, got %T", raw)
			ranks[name] = int(f)
		}
		return ranks, missing
	}

	selectField := func(options []any) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: options},
		}
	}

	convertToRank := func(t *testing.T, field *model.PropertyField) (*model.PropertyField, error) {
		t.Helper()
		field.Type = model.PropertyFieldTypeRank
		updated, _, updErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		return updated, updErr
	}

	t.Run("non-sequential valid ranks collapse to gap-free 1..N", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"name": "A", "rank": 10},
			map[string]any{"name": "B", "rank": 20},
			map[string]any{"name": "C", "rank": 30},
		}))
		require.NoError(t, createErr)

		updated, updErr := convertToRank(t, created)
		require.NoError(t, updErr)

		ranks, missing := ranksByName(t, updated)
		assert.Empty(t, missing)
		assert.Equal(t, map[string]int{"A": 1, "B": 2, "C": 3}, ranks)
	})

	t.Run("duplicate ranks renumber, ties broken by array order", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"name": "A", "rank": 1},
			map[string]any{"name": "B", "rank": 1},
			map[string]any{"name": "C", "rank": 2},
		}))
		require.NoError(t, createErr)

		updated, updErr := convertToRank(t, created)
		require.NoError(t, updErr)

		ranks, missing := ranksByName(t, updated)
		assert.Empty(t, missing)
		// A and B tie at 1; the earlier array position (A) keeps the lower rank.
		assert.Equal(t, map[string]int{"A": 1, "B": 2, "C": 3}, ranks)
	})

	t.Run("missing ranks sort last and are filled", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"name": "A", "rank": 1},
			map[string]any{"name": "B"},
			map[string]any{"name": "C", "rank": 2},
		}))
		require.NoError(t, createErr)

		updated, updErr := convertToRank(t, created)
		require.NoError(t, updErr)

		ranks, missing := ranksByName(t, updated)
		assert.Empty(t, missing)
		// B had no rank, so it sorts after the ranked options and lands last.
		assert.Equal(t, map[string]int{"A": 1, "C": 2, "B": 3}, ranks)
	})

	t.Run("plain select with no ranks gets sequential ranks by order", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, selectField([]any{
			map[string]any{"name": "A"},
			map[string]any{"name": "B"},
			map[string]any{"name": "C"},
		}))
		require.NoError(t, createErr)

		updated, updErr := convertToRank(t, created)
		require.NoError(t, updErr)

		ranks, missing := ranksByName(t, updated)
		assert.Empty(t, missing)
		assert.Equal(t, map[string]int{"A": 1, "B": 2, "C": 3}, ranks)
	})

	t.Run("clean rank->select->rank round-trip preserves sequential ranks", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{model.PropertyFieldAttributeOptions: []any{
				map[string]any{"name": "A", "rank": 1},
				map[string]any{"name": "B", "rank": 2},
				map[string]any{"name": "C", "rank": 3},
			}},
		})
		require.NoError(t, createErr)

		// rank -> select: ranks ride along untouched.
		created.Type = model.PropertyFieldTypeSelect
		asSelect, _, updErr := th.service.UpdatePropertyField(th.Context, group.ID, created)
		require.NoError(t, updErr)
		ranks, missing := ranksByName(t, asSelect)
		assert.Empty(t, missing)
		assert.Equal(t, map[string]int{"A": 1, "B": 2, "C": 3}, ranks)

		// select -> rank: normalization is an identity on an already-clean set.
		asRank, updErr := convertToRank(t, asSelect)
		require.NoError(t, updErr)
		ranks, missing = ranksByName(t, asRank)
		assert.Empty(t, missing)
		assert.Equal(t, map[string]int{"A": 1, "B": 2, "C": 3}, ranks)
	})

	t.Run("rank->rank edit with duplicate rank is rejected, not repaired", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{model.PropertyFieldAttributeOptions: []any{
				map[string]any{"name": "A", "rank": 1},
				map[string]any{"name": "B", "rank": 2},
			}},
		})
		require.NoError(t, createErr)

		// Stay a rank field but introduce a duplicate: the caller owns these
		// ranks, so this is an error rather than a silent renumber.
		created.Attrs[model.PropertyFieldAttributeOptions] = []any{
			map[string]any{"name": "A", "rank": 1},
			map[string]any{"name": "B", "rank": 1},
		}
		_, _, updErr := th.service.UpdatePropertyField(th.Context, group.ID, created)
		require.Error(t, updErr)
		assert.Contains(t, updErr.Error(), "duplicate")
	})
}

func TestAccessControlAttributeValidationHookSync(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_sync", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	adminUserID := model.NewId()
	permChecker := func(_ request.CTX, userID string, perm *model.Permission) bool {
		return userID == adminUserID && perm.Id == model.PermissionManageSystem.Id
	}

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{PermissionChecker: permChecker}, group.ID)
	th.service.AddHook(hook)

	adminRctx := RequestContextWithCallerID(th.Context, adminUserID)

	t.Run("user-editable text field keeps the ldap sync attr", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "employeeID",
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.Equal(t, "employeeID", created.Attrs[model.PropertyFieldAttrLDAP])
	})

	t.Run("admin-managed text field keeps the ldap sync attr", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrManaged: "admin",
				model.PropertyFieldAttrLDAP:    "employeeID",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)
		assert.Equal(t, "employeeID", created.Attrs[model.PropertyFieldAttrLDAP])
		assert.Equal(t, "admin", created.Attrs[model.PropertyFieldAttrManaged])
	})

	t.Run("admin-managed text field keeps the saml sync attr", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrManaged: "admin",
				model.PropertyFieldAttrSAML:    "position",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)
		assert.Equal(t, "position", created.Attrs[model.PropertyFieldAttrSAML])
	})

	t.Run("linking an existing admin-managed field keeps the ldap sync attr on update", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrManaged: "admin",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)
		require.Empty(t, created.Attrs[model.PropertyFieldAttrLDAP])

		created.Attrs[model.PropertyFieldAttrLDAP] = "employeeID"
		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, "employeeID", updated.Attrs[model.PropertyFieldAttrLDAP])
	})

	t.Run("adding managed to an ldap-synced field keeps the ldap sync attr on update", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "employeeID",
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		created.Attrs[model.PropertyFieldAttrManaged] = "admin"
		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, "employeeID", updated.Attrs[model.PropertyFieldAttrLDAP])
		assert.Equal(t, "admin", updated.Attrs[model.PropertyFieldAttrManaged])
	})

	t.Run("clearing ldap on an unmanaged field keeps managed unset", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "employeeID",
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		created.Attrs[model.PropertyFieldAttrLDAP] = ""
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, "", updated.Attrs[model.PropertyFieldAttrLDAP])
		assert.NotContains(t, updated.Attrs, model.PropertyFieldAttrManaged)
	})

	t.Run("clearing ldap on an admin-managed field keeps managed admin", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrManaged: "admin",
				model.PropertyFieldAttrLDAP:    "employeeID",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)

		created.Attrs[model.PropertyFieldAttrLDAP] = ""
		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, "", updated.Attrs[model.PropertyFieldAttrLDAP])
		assert.Equal(t, "admin", updated.Attrs[model.PropertyFieldAttrManaged])
	})

	t.Run("linking an existing admin-managed field keeps the saml sync attr on update", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrManaged: "admin",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)
		require.Empty(t, created.Attrs[model.PropertyFieldAttrSAML])

		created.Attrs[model.PropertyFieldAttrSAML] = "position"
		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, "position", updated.Attrs[model.PropertyFieldAttrSAML])
	})

	t.Run("select and multiselect fields keep ldap and saml sync attrs", func(t *testing.T) {
		for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeSelect, model.PropertyFieldTypeMultiselect} {
			field := &model.PropertyField{
				GroupID:    group.ID,
				Name:       "field_" + model.NewId(),
				Type:       fieldType,
				TargetType: "system",
				ObjectType: "user",
				Attrs: model.StringInterface{
					model.PropertyFieldAttrLDAP: "memberOf",
					model.PropertyFieldAttrSAML: "groups",
				},
			}
			created, createErr := th.service.CreatePropertyField(th.Context, field)
			require.NoError(t, createErr, "type %s", fieldType)
			assert.Equal(t, "memberOf", created.Attrs[model.PropertyFieldAttrLDAP], "type %s", fieldType)
			assert.Equal(t, "groups", created.Attrs[model.PropertyFieldAttrSAML], "type %s", fieldType)
		}
	})

	t.Run("types that cannot be synced strip ldap and saml sync attrs", func(t *testing.T) {
		for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeRank, model.PropertyFieldTypeDate, model.PropertyFieldTypeUser, model.PropertyFieldTypeMultiuser} {
			field := &model.PropertyField{
				GroupID:    group.ID,
				Name:       "field_" + model.NewId(),
				Type:       fieldType,
				TargetType: "system",
				ObjectType: "user",
				Attrs: model.StringInterface{
					model.PropertyFieldAttrLDAP: "employeeID",
					model.PropertyFieldAttrSAML: "position",
				},
			}
			if fieldType == model.PropertyFieldTypeRank {
				rank := 1
				field.Attrs[model.PropertyFieldAttributeOptions] = []*model.CustomProfileAttributesSelectOption{{Name: "low", Rank: &rank}}
			}
			created, createErr := th.service.CreatePropertyField(th.Context, field)
			require.NoError(t, createErr, "type %s", fieldType)
			assert.NotContains(t, created.Attrs, model.PropertyFieldAttrLDAP, "type %s", fieldType)
			assert.NotContains(t, created.Attrs, model.PropertyFieldAttrSAML, "type %s", fieldType)
		}
	})

	t.Run("synced option field accepts an empty option list", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP:         "memberOf",
				model.PropertyFieldAttributeOptions: []any{},
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.NotContains(t, created.Attrs, model.PropertyFieldAttributeOptions)
	})

	t.Run("non-synced option field still rejects an empty option list", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{},
			},
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.ErrorIs(t, createErr, ErrInvalidFieldAttrs)
	})
}

func TestAccessControlAttributeValidationHookOpenIDSync(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_openid_sync", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	openIDSyncEnabled := true
	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		OpenIDAttributeSync: func() bool { return openIDSyncEnabled },
	}, group.ID)
	th.service.AddHook(hook)

	newUserField := func(fieldType model.PropertyFieldType, attrs model.StringInterface) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       fieldType,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeUser,
			Attrs:      attrs,
		}
	}
	requireAppError := func(t *testing.T, err error, id string) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, id, appErr.Id)
	}
	cloneField := func(field *model.PropertyField) *model.PropertyField {
		clone := *field
		clone.Attrs = maps.Clone(field.Attrs)
		return &clone
	}
	const exclusiveErrID = "app.property_field.sync_source_exclusive.app_error"
	const disabledErrID = "app.property_field.openid_sync_disabled.app_error"

	t.Run("syncable types keep the openid link, trimmed", func(t *testing.T) {
		for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeText, model.PropertyFieldTypeSelect, model.PropertyFieldTypeMultiselect} {
			created, createErr := th.service.CreatePropertyField(th.Context, newUserField(fieldType, model.StringInterface{
				model.PropertyFieldAttrOpenID: "  address.country ",
			}))
			require.NoError(t, createErr, "type %s", fieldType)
			assert.Equal(t, "address.country", created.Attrs[model.PropertyFieldAttrOpenID], "type %s", fieldType)
			assert.Equal(t, model.PropertySyncSourceOpenID, model.GetPropertyFieldSyncSource(created), "type %s", fieldType)
		}
	})

	t.Run("types that cannot be synced strip the openid link", func(t *testing.T) {
		for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeDate, model.PropertyFieldTypeUser, model.PropertyFieldTypeMultiuser} {
			created, createErr := th.service.CreatePropertyField(th.Context, newUserField(fieldType, model.StringInterface{
				model.PropertyFieldAttrOpenID: "department",
			}))
			require.NoError(t, createErr, "type %s", fieldType)
			assert.NotContains(t, created.Attrs, model.PropertyFieldAttrOpenID, "type %s", fieldType)
		}
	})

	t.Run("an openid link cannot be combined with ldap or saml", func(t *testing.T) {
		for _, other := range []string{model.PropertyFieldAttrLDAP, model.PropertyFieldAttrSAML} {
			_, createErr := th.service.CreatePropertyField(th.Context, newUserField(model.PropertyFieldTypeText, model.StringInterface{
				model.PropertyFieldAttrOpenID: "department",
				other:                         "department",
			}))
			requireAppError(t, createErr, exclusiveErrID)
		}
	})

	t.Run("ldap and saml may still be combined", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, newUserField(model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyFieldAttrLDAP: "department",
			model.PropertyFieldAttrSAML: "department",
		}))
		require.NoError(t, createErr)
		assert.Equal(t, model.PropertySyncSourceLDAP, model.GetPropertyFieldSyncSource(created))
	})

	t.Run("an update adding ldap to an openid-linked field is refused", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, newUserField(model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyFieldAttrOpenID: "department",
		}))
		require.NoError(t, createErr)

		created.Attrs[model.PropertyFieldAttrLDAP] = "department"
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, created)
		requireAppError(t, updateErr, exclusiveErrID)

		delete(created.Attrs, model.PropertyFieldAttrLDAP)
		created.Attrs[model.PropertyFieldAttrSAML] = "department"
		_, _, _, batchErr := th.service.UpdatePropertyFields(th.Context, group.ID, []*model.PropertyField{created})
		requireAppError(t, batchErr, exclusiveErrID)
	})

	t.Run("moving a field from saml to openid in one update is allowed", func(t *testing.T) {
		created, createErr := th.service.CreatePropertyField(th.Context, newUserField(model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyFieldAttrSAML: "department",
		}))
		require.NoError(t, createErr)

		created.Attrs[model.PropertyFieldAttrSAML] = ""
		created.Attrs[model.PropertyFieldAttrOpenID] = "department"
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertySyncSourceOpenID, model.GetPropertyFieldSyncSource(updated))
	})

	t.Run("kill switch engaged", func(t *testing.T) {
		existing, createErr := th.service.CreatePropertyField(th.Context, newUserField(model.PropertyFieldTypeText, model.StringInterface{
			model.PropertyFieldAttrOpenID: "department",
		}))
		require.NoError(t, createErr)

		openIDSyncEnabled = false
		defer func() { openIDSyncEnabled = true }()

		t.Run("a new link is refused", func(t *testing.T) {
			_, createErr := th.service.CreatePropertyField(th.Context, newUserField(model.PropertyFieldTypeText, model.StringInterface{
				model.PropertyFieldAttrOpenID: "department",
			}))
			requireAppError(t, createErr, disabledErrID)
		})

		t.Run("an existing link rides along an unrelated update", func(t *testing.T) {
			existing.Attrs[model.PropertyFieldAttrDisplayName] = "Department"
			updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, existing)
			require.NoError(t, updateErr)
			assert.Equal(t, "department", updated.Attrs[model.PropertyFieldAttrOpenID])
			existing = updated
		})

		t.Run("changing the claim is refused", func(t *testing.T) {
			changed := cloneField(existing)
			changed.Attrs[model.PropertyFieldAttrOpenID] = "division"
			_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, changed)
			requireAppError(t, updateErr, disabledErrID)
		})

		t.Run("removing the link is allowed", func(t *testing.T) {
			removed := cloneField(existing)
			removed.Attrs[model.PropertyFieldAttrOpenID] = ""
			updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, removed)
			require.NoError(t, updateErr)
			assert.False(t, model.IsPropertyFieldSynced(updated))
		})
	})

	t.Run("linked fields take the template's openid link, and only as user fields", func(t *testing.T) {
		template, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "template_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			Attrs:      model.StringInterface{model.PropertyFieldAttrOpenID: "department"},
		})
		require.NoError(t, createErr)

		userField := newUserField(model.PropertyFieldTypeText, model.StringInterface{model.PropertyFieldAttrOpenID: "ignored"})
		userField.LinkedFieldID = &template.ID
		linkedUser, createErr := th.service.CreatePropertyField(th.Context, userField)
		require.NoError(t, createErr)
		assert.Equal(t, "department", linkedUser.Attrs[model.PropertyFieldAttrOpenID])

		channelField := newUserField(model.PropertyFieldTypeText, nil)
		channelField.ObjectType = model.PropertyFieldObjectTypeChannel
		channelField.LinkedFieldID = &template.ID
		linkedChannel, createErr := th.service.CreatePropertyField(th.Context, channelField)
		require.NoError(t, createErr)
		assert.NotContains(t, linkedChannel.Attrs, model.PropertyFieldAttrOpenID)

		t.Run("even while the kill switch is engaged", func(t *testing.T) {
			openIDSyncEnabled = false
			defer func() { openIDSyncEnabled = true }()

			another := newUserField(model.PropertyFieldTypeText, nil)
			another.LinkedFieldID = &template.ID
			linked, createErr := th.service.CreatePropertyField(th.Context, another)
			require.NoError(t, createErr)
			assert.Equal(t, "department", linked.Attrs[model.PropertyFieldAttrOpenID])
		})
	})
}

func TestAccessControlAttributeValidationHookSyncedOptionsOwnership(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_synced_options", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	adminUserID := model.NewId()
	permChecker := func(_ request.CTX, userID string, _ *model.Permission) bool {
		return userID == adminUserID
	}
	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{PermissionChecker: permChecker}, group.ID)
	th.service.AddHook(hook)

	adminRctx := RequestContextWithCallerID(th.Context, adminUserID)
	ldapSyncRctx := RequestContextWithCallerID(th.Context, model.CallerIDLDAPSync)
	samlSyncRctx := RequestContextWithCallerID(th.Context, model.CallerIDSAMLSync)

	requireLocked := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_field.synced_options_locked.app_error", appErr.Id)
	}

	newSyncedField := func(t *testing.T, sourceAttr string) *model.PropertyField {
		t.Helper()
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				sourceAttr: "memberOf",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)

		// Provision two options as the owning sync would.
		created.Attrs[model.PropertyFieldAttributeOptions] = []*model.CustomProfileAttributesSelectOption{{Name: "Engineering"}, {Name: "Sales"}}
		syncRctx := ldapSyncRctx
		if sourceAttr == model.PropertyFieldAttrSAML {
			syncRctx = samlSyncRctx
		}
		updated, _, updateErr := th.service.UpdatePropertyField(syncRctx, group.ID, created)
		require.NoError(t, updateErr)
		return updated
	}

	optionsOf := func(t *testing.T, field *model.PropertyField) model.PropertyOptions[*model.CustomProfileAttributesSelectOption] {
		t.Helper()
		options, optErr := model.NewPropertyOptionsFromFieldAttrs[*model.CustomProfileAttributesSelectOption](field.Attrs[model.PropertyFieldAttributeOptions])
		require.NoError(t, optErr)
		return options
	}

	t.Run("owning sync may add and remove options", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		options := optionsOf(t, field)
		options = append(options[:1], &model.CustomProfileAttributesSelectOption{Name: "Support"})
		field.Attrs[model.PropertyFieldAttributeOptions] = options

		updated, _, updateErr := th.service.UpdatePropertyField(ldapSyncRctx, group.ID, field)
		require.NoError(t, updateErr)
		require.Len(t, optionsOf(t, updated), 2)
	})

	t.Run("other sync source cannot change options", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		options := optionsOf(t, field)
		field.Attrs[model.PropertyFieldAttributeOptions] = append(options, &model.CustomProfileAttributesSelectOption{Name: "Support"})

		_, _, updateErr := th.service.UpdatePropertyField(samlSyncRctx, group.ID, field)
		requireLocked(t, updateErr)
	})

	t.Run("admin cannot add an option", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrSAML)
		options := optionsOf(t, field)
		field.Attrs[model.PropertyFieldAttributeOptions] = append(options, &model.CustomProfileAttributesSelectOption{Name: "Support"})

		_, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		requireLocked(t, updateErr)
	})

	t.Run("admin cannot remove an option", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		field.Attrs[model.PropertyFieldAttributeOptions] = optionsOf(t, field)[:1]

		_, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		requireLocked(t, updateErr)
	})

	t.Run("admin cannot rename an option", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		options := optionsOf(t, field)
		options[0].Name = "Renamed"
		field.Attrs[model.PropertyFieldAttributeOptions] = options

		_, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		requireLocked(t, updateErr)
	})

	t.Run("admin can change option colors and reorder", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		options := optionsOf(t, field)
		options[0].Color = "#ff0000"
		options[0], options[1] = options[1], options[0]
		field.Attrs[model.PropertyFieldAttributeOptions] = options

		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		require.NoError(t, updateErr)
		colors := map[string]string{}
		for _, opt := range optionsOf(t, updated) {
			colors[opt.Name] = opt.Color
		}
		assert.Equal(t, "#ff0000", colors["Engineering"])
		assert.Equal(t, "", colors["Sales"])
	})

	t.Run("admin can edit other attrs while leaving options untouched", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		field.Attrs[model.PropertyFieldAttrVisibility] = model.PropertyFieldVisibilityAlways

		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyFieldVisibilityAlways, updated.Attrs[model.PropertyFieldAttrVisibility])
		require.Len(t, optionsOf(t, updated), 2)
	})

	t.Run("admin can rename a field whose newest synced option a replica lacks", func(t *testing.T) {
		single := newSyncedField(t, model.PropertyFieldAttrLDAP)
		batched := newSyncedField(t, model.PropertyFieldAttrLDAP)

		original := th.service.fieldStore
		th.service.fieldStore = &staleOptionsFieldStore{PropertyFieldStore: original}
		t.Cleanup(func() { th.service.fieldStore = original })

		// Both are the primary's copies, with both options.
		single.Name = "renamed_" + model.NewId()
		_, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, single)
		require.NoError(t, updateErr)

		batched.Name = "renamed_" + model.NewId()
		_, _, _, updateErr = th.service.UpdatePropertyFields(adminRctx, group.ID, []*model.PropertyField{batched})
		require.NoError(t, updateErr)
	})

	t.Run("unlinking the field hands the options back to the admin", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		delete(field.Attrs, model.PropertyFieldAttrLDAP)
		field.Attrs[model.PropertyFieldAttributeOptions] = append(optionsOf(t, field), &model.CustomProfileAttributesSelectOption{Name: "Support"})

		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		require.NoError(t, updateErr)
		require.Len(t, optionsOf(t, updated), 3)
	})

	t.Run("the options endpoints refuse every change but the owning sync's", func(t *testing.T) {
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		engineering := optionsOf(t, field)[0]
		color := "#00ff00"

		_, createErr := th.service.CreateFieldOptions(adminRctx, group.ID, field.ID, []*model.PropertyFieldOption{{Name: "Support"}})
		requireLocked(t, createErr)
		_, _, updateErr := th.service.UpdateFieldOptions(adminRctx, group.ID, field.ID, []*model.PropertyFieldOption{{ID: engineering.ID, Name: engineering.Name, Color: &color}})
		requireLocked(t, updateErr)
		_, deleteErr := th.service.DeleteFieldOptions(adminRctx, group.ID, field.ID, []string{engineering.ID})
		requireLocked(t, deleteErr)
		_, createErr = th.service.CreateFieldOptions(samlSyncRctx, group.ID, field.ID, []*model.PropertyFieldOption{{Name: "Support"}})
		requireLocked(t, createErr)

		created, createErr := th.service.CreateFieldOptions(ldapSyncRctx, group.ID, field.ID, []*model.PropertyFieldOption{{Name: "Support"}})
		require.NoError(t, createErr)
		_, deleteErr = th.service.DeleteFieldOptions(ldapSyncRctx, group.ID, field.ID, []string{created[0].ID})
		require.NoError(t, deleteErr)
	})

	t.Run("a sync cannot change the options of a field it does not sync", func(t *testing.T) {
		// Synced, then unlinked by an admin while a sync job was running.
		field := newSyncedField(t, model.PropertyFieldAttrLDAP)
		field.Attrs[model.PropertyFieldAttrLDAP] = ""
		field, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, field)
		require.NoError(t, updateErr)
		require.False(t, model.IsPropertyFieldSynced(field))
		engineering := optionsOf(t, field)[0]

		for _, syncRctx := range []request.CTX{ldapSyncRctx, samlSyncRctx} {
			_, createErr := th.service.CreateFieldOptions(syncRctx, group.ID, field.ID, []*model.PropertyFieldOption{{Name: "Support"}})
			var appErr *model.AppError
			require.ErrorAs(t, createErr, &appErr)
			assert.Equal(t, "app.property_field.sync_source_unlinked.app_error", appErr.Id)
			_, deleteErr := th.service.DeleteFieldOptions(syncRctx, group.ID, field.ID, []string{engineering.ID})
			require.ErrorAs(t, deleteErr, &appErr)
			assert.Equal(t, "app.property_field.sync_source_unlinked.app_error", appErr.Id)
		}

		// * The options are the admin's again
		created, createErr := th.service.CreateFieldOptions(adminRctx, group.ID, field.ID, []*model.PropertyFieldOption{{Name: "Support"}})
		require.NoError(t, createErr)
		_, deleteErr := th.service.DeleteFieldOptions(adminRctx, group.ID, field.ID, []string{created[0].ID})
		require.NoError(t, deleteErr)
	})

	t.Run("a synced template's options are locked where they are edited", func(t *testing.T) {
		template, createErr := th.service.CreatePropertyField(adminRctx, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "template_" + model.NewId(),
			Type:       model.PropertyFieldTypeMultiselect,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP:         "memberOf",
				model.PropertyFieldAttributeOptions: []*model.CustomProfileAttributesSelectOption{{Name: "Engineering"}},
			},
		})
		require.NoError(t, createErr)

		options := optionsOf(t, template)
		options[0].Name = "Renamed"
		template.Attrs[model.PropertyFieldAttributeOptions] = options
		_, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, template)
		requireLocked(t, updateErr)

		_, createErr = th.service.CreateFieldOptions(adminRctx, group.ID, template.ID, []*model.PropertyFieldOption{{Name: "Support"}})
		requireLocked(t, createErr)
	})

	t.Run("linking a text field to a source and changing it to multiselect must not carry admin options", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrLDAP: "department",
			},
		}
		created, createErr := th.service.CreatePropertyField(adminRctx, field)
		require.NoError(t, createErr)

		created.Type = model.PropertyFieldTypeMultiselect
		created.Attrs[model.PropertyFieldAttributeOptions] = []*model.CustomProfileAttributesSelectOption{{Name: "Injected"}}
		_, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, created)
		requireLocked(t, updateErr)

		delete(created.Attrs, model.PropertyFieldAttributeOptions)
		updated, _, updateErr := th.service.UpdatePropertyField(adminRctx, group.ID, created)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyFieldTypeMultiselect, updated.Type)
		assert.NotContains(t, updated.Attrs, model.PropertyFieldAttributeOptions)
	})
}

func TestAccessControlAttributeValidationHook_Owners(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_owner_validation", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		PermissionChecker: func(_ request.CTX, userID string, _ *model.Permission) bool {
			return userID == "admin-user"
		},
	}, group.ID)
	th.service.AddHook(hook)

	newOwnerFieldAttrs := func(owners []model.PropertyOwner) model.StringInterface {
		return model.StringInterface{model.PropertyAttrsOwners: owners}
	}

	t.Run("normalizes owners: trims, dedupes scopes, merges duplicate entries", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "  com.mattermost.scim ", Type: model.PropertyOwnerTypePlugin, Scopes: []string{" entra ", "entra", ""}},
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"okta"}},
			}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		owners := model.GetPropertyFieldOwners(created)
		require.Len(t, owners, 1)
		assert.Equal(t, "com.mattermost.scim", owners[0].ID)
		assert.Equal(t, model.PropertyOwnerTypePlugin, owners[0].Type)
		assert.ElementsMatch(t, []string{"entra", "okta"}, owners[0].Scopes)
	})

	t.Run("merging duplicate entries unions their allow lists in order", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra"}, Allow: []string{model.PropertyActionValueRead, model.PropertyActionValueWrite}},
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Allow: []string{model.PropertyActionFieldWrite, model.PropertyActionValueRead, model.PropertyActionOptionRead}},
			}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		owners := model.GetPropertyFieldOwners(created)
		require.Len(t, owners, 1)
		assert.Equal(t, []string{"entra"}, owners[0].Scopes)
		assert.Equal(t, []string{
			model.PropertyActionValueRead,
			model.PropertyActionValueWrite,
			model.PropertyActionFieldWrite,
			model.PropertyActionOptionRead,
		}, owners[0].Allow)
	})

	t.Run("merging a duplicate entry with no allow list leaves the merged allow empty", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra"}, Allow: []string{model.PropertyActionValueRead}},
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin},
			}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		owners := model.GetPropertyFieldOwners(created)
		require.Len(t, owners, 1)
		assert.Empty(t, owners[0].Allow)
	})

	t.Run("preserves scope label case verbatim", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"Entra"}},
			}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		owners := model.GetPropertyFieldOwners(created)
		require.Len(t, owners, 1)
		assert.Equal(t, []string{"Entra"}, owners[0].Scopes)
	})

	t.Run("keeps case-variant scope labels distinct but dedupes exact duplicates", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"Entra", "entra", "Entra"}},
			}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)

		owners := model.GetPropertyFieldOwners(created)
		require.Len(t, owners, 1)
		assert.Equal(t, []string{"Entra", "entra"}, owners[0].Scopes)
	})

	t.Run("rejects a scope with invalid characters", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"a b"}},
			}),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "invalid characters")
	})

	t.Run("rejects an owner with an unknown type", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "x", Type: "bogus", Scopes: []string{"s"}},
			}),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "owner type")
	})

	t.Run("rejects an owner with an empty id", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "  ", Type: model.PropertyOwnerTypePlugin},
			}),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "owner id")
	})

	t.Run("allows owners combined with managed=admin for an admin caller", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.PropertyFieldAttrManaged: "admin",
				model.PropertyAttrsOwners: []model.PropertyOwner{
					{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra"}},
				},
			},
		}
		created, createErr := th.service.CreatePropertyField(RequestContextWithCallerID(th.Context, "admin-user"), field)
		require.NoError(t, createErr)
		assert.Equal(t, "admin", created.Attrs[model.PropertyFieldAttrManaged])
		owners := model.GetPropertyFieldOwners(created)
		require.Len(t, owners, 1)
		assert.Equal(t, "com.mattermost.scim", owners[0].ID)
		assert.Equal(t, []string{"entra"}, owners[0].Scopes)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionValues)
	})

	t.Run("allows owners combined with saml sync attr", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: model.StringInterface{
				model.CustomProfileAttributesPropertyAttrsSAML: "department",
				model.PropertyAttrsOwners: []model.PropertyOwner{
					{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra", "okta"}},
				},
			},
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.Equal(t, "department", created.Attrs[model.CustomProfileAttributesPropertyAttrsSAML])
		require.True(t, model.HasPropertyFieldOwners(created))
	})

	t.Run("pins permission_values to sysadmin for owner-managed fields", func(t *testing.T) {
		// Owner-managed fields pin PermissionValues to sysadmin so that if the
		// owners list is ever dropped, the field falls back to admin-only
		// rather than becoming writable by every member.
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra"}},
			}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		require.NotNil(t, created.PermissionValues)
		assert.Equal(t, model.PermissionLevelSysadmin, *created.PermissionValues)
	})

	t.Run("removes an empty owners list", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      newOwnerFieldAttrs([]model.PropertyOwner{}),
		}
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		assert.False(t, model.HasPropertyFieldOwners(created))
	})

	t.Run("rejects too many owners", func(t *testing.T) {
		owners := make([]model.PropertyOwner, 0, model.PropertyOwnersMaxPerField+1)
		for i := 0; i <= model.PropertyOwnersMaxPerField; i++ {
			owners = append(owners, model.PropertyOwner{ID: fmt.Sprintf("com.mattermost.owner%d", i), Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra"}})
		}
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs:      newOwnerFieldAttrs(owners),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "too many owners")
	})

	t.Run("rejects too many scopes on a single owner", func(t *testing.T) {
		scopes := make([]string, 0, model.PropertyOwnerScopesMax+1)
		for i := 0; i <= model.PropertyOwnerScopesMax; i++ {
			scopes = append(scopes, fmt.Sprintf("scope%d", i))
		}
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: scopes},
			}),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "too many scopes")
	})

	t.Run("rejects an overlong scope", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: "com.mattermost.scim", Type: model.PropertyOwnerTypePlugin, Scopes: []string{strings.Repeat("a", model.PropertyOwnerScopeMaxRunes+1)}},
			}),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "scope exceeds max length")
	})

	t.Run("rejects an overlong owner id", func(t *testing.T) {
		field := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: "user",
			Attrs: newOwnerFieldAttrs([]model.PropertyOwner{
				{ID: strings.Repeat("a", model.PropertyOwnerIDMaxRunes+1), Type: model.PropertyOwnerTypePlugin, Scopes: []string{"entra"}},
			}),
		}
		_, createErr := th.service.CreatePropertyField(th.Context, field)
		require.Error(t, createErr)
		assert.Contains(t, createErr.Error(), "owner id exceeds max length")
	})
}

// TestAccessControlAttributeValidationHookBatchesOptionLookups pins the cost of
// validating a batch: however many values in it reference the same
// option-bearing field, that field's existence check must reach the store
// exactly once. A mocked PropertyFieldStore that fails the test on a second
// call to GetExistingOptionIDs for the same field is what catches a
// regression back to one call per value.
func TestAccessControlAttributeValidationHookBatchesOptionLookups(t *testing.T) {
	groupID := model.NewId()

	fieldA := &model.PropertyField{ID: model.NewId(), GroupID: groupID, Type: model.PropertyFieldTypeSelect}
	fieldB := &model.PropertyField{ID: model.NewId(), GroupID: groupID, Type: model.PropertyFieldTypeMultiselect}

	optionA1, optionA2 := model.NewId(), model.NewId()
	optionB1, optionB2 := model.NewId(), model.NewId()

	mockFieldStore := &storemocks.PropertyFieldStore{}
	mockFieldStore.On("GetMany", mock.Anything, groupID, mock.Anything).
		Return([]*model.PropertyField{fieldA, fieldB}, nil)
	mockFieldStore.On("GetExistingOptionIDs", fieldA, []string{optionA1, optionA2}).
		Return([]string{optionA1, optionA2}, nil).Once()
	mockFieldStore.On("GetExistingOptionIDs", fieldB, []string{optionB1, optionB2}).
		Return([]string{optionB1, optionB2}, nil).Once()

	ps, err := New(ServiceConfig{
		PropertyGroupStore: &storemocks.PropertyGroupStore{},
		PropertyFieldStore: mockFieldStore,
		PropertyValueStore: &storemocks.PropertyValueStore{},
	})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(ps, AccessControlAttributeValidationHookConfig{}, groupID)

	values := []*model.PropertyValue{
		{GroupID: groupID, FieldID: fieldA.ID, Value: json.RawMessage(`"` + optionA1 + `"`)},
		{GroupID: groupID, FieldID: fieldB.ID, Value: json.RawMessage(`["` + optionB1 + `","` + optionB2 + `"]`)},
		{GroupID: groupID, FieldID: fieldA.ID, Value: json.RawMessage(`"` + optionA2 + `"`)},
	}

	require.NoError(t, hook.validateValues(request.TestContext(t), values))

	// .Once() above already fails the test if either field is looked up
	// twice; this additionally confirms both expected calls actually fired.
	mockFieldStore.AssertExpectations(t)
}

// TestAccessControlAttributeValidationHookDedupesOptionLookup pins that a batch
// naming the same option on the same field more than once still looks it up
// only once per ID: a duplicated ID list would eventually push a large batch's
// store query past PostgreSQL's bind parameter limit.
func TestAccessControlAttributeValidationHookDedupesOptionLookup(t *testing.T) {
	groupID := model.NewId()

	field := &model.PropertyField{ID: model.NewId(), GroupID: groupID, Type: model.PropertyFieldTypeSelect}
	optionID := model.NewId()

	mockFieldStore := &storemocks.PropertyFieldStore{}
	mockFieldStore.On("GetMany", mock.Anything, groupID, mock.Anything).
		Return([]*model.PropertyField{field}, nil)
	mockFieldStore.On("GetExistingOptionIDs", field, []string{optionID}).
		Return([]string{optionID}, nil).Once()

	ps, err := New(ServiceConfig{
		PropertyGroupStore: &storemocks.PropertyGroupStore{},
		PropertyFieldStore: mockFieldStore,
		PropertyValueStore: &storemocks.PropertyValueStore{},
	})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(ps, AccessControlAttributeValidationHookConfig{}, groupID)

	values := []*model.PropertyValue{
		{GroupID: groupID, FieldID: field.ID, Value: json.RawMessage(`"` + optionID + `"`)},
		{GroupID: groupID, FieldID: field.ID, Value: json.RawMessage(`"` + optionID + `"`)},
	}

	require.NoError(t, hook.validateValues(request.TestContext(t), values))

	// The mocked call's exact one-element slice already fails the test if the
	// duplicate reaches the store; .Once() confirms it was still called at all.
	mockFieldStore.AssertExpectations(t)
}

// TestAccessControlAttributeValidationHookOptionLookupStoreFailure pins that a
// GetExistingOptionIDs failure fails the whole batch with that store error, rather
// than being read as an empty "existing" set that reports every pending option as
// missing.
func TestAccessControlAttributeValidationHookOptionLookupStoreFailure(t *testing.T) {
	groupID := model.NewId()

	field := &model.PropertyField{ID: model.NewId(), GroupID: groupID, Type: model.PropertyFieldTypeSelect}
	optionID := model.NewId()

	storeErr := fmt.Errorf("connection refused")

	mockFieldStore := &storemocks.PropertyFieldStore{}
	mockFieldStore.On("GetMany", mock.Anything, groupID, mock.Anything).
		Return([]*model.PropertyField{field}, nil)
	mockFieldStore.On("GetExistingOptionIDs", field, []string{optionID}).
		Return(nil, storeErr).Once()

	ps, err := New(ServiceConfig{
		PropertyGroupStore: &storemocks.PropertyGroupStore{},
		PropertyFieldStore: mockFieldStore,
		PropertyValueStore: &storemocks.PropertyValueStore{},
	})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(ps, AccessControlAttributeValidationHookConfig{}, groupID)

	values := []*model.PropertyValue{
		{GroupID: groupID, FieldID: field.ID, Value: json.RawMessage(`"` + optionID + `"`)},
	}

	validateErr := hook.validateValues(request.TestContext(t), values)
	require.Error(t, validateErr)
	assert.ErrorIs(t, validateErr, storeErr, "the store failure must remain in the chain")
	assert.NotErrorIs(t, validateErr, ErrInvalidValue, "a store failure must not be read as a missing option")
	assert.NotContains(t, validateErr.Error(), "does not exist")

	mockFieldStore.AssertExpectations(t)
}

func TestAccessControlAttributeValidationHookChangePolicy(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_change_policy", Version: model.PropertyGroupVersionV3})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID)
	th.service.AddHook(hook)
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return false }, nil, nil, nil))

	// optionIDs returns the persisted option IDs in rank order, so a test can
	// name a rung ("the middle one") without hardcoding a generated ID.
	optionIDs := func(t *testing.T, field *model.PropertyField) []string {
		t.Helper()
		opts, ok := field.Attrs[model.PropertyFieldAttributeOptions].([]any)
		require.True(t, ok, "options should be []any, got %T", field.Attrs[model.PropertyFieldAttributeOptions])
		ids := make([]string, 0, len(opts))
		for _, opt := range opts {
			m, isMap := opt.(map[string]any)
			require.True(t, isMap, "option should be map[string]any, got %T", opt)
			id, isString := m["id"].(string)
			require.True(t, isString, "option should carry a string id")
			ids = append(ids, id)
		}
		return ids
	}

	newRankField := func(t *testing.T, policy string) (*model.PropertyField, []string) {
		t.Helper()
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "rank_" + model.NewId(),
			Type:       model.PropertyFieldTypeRank,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "LOW", "rank": 1},
					map[string]any{"name": "MID", "rank": 2},
					map[string]any{"name": "HIGH", "rank": 3},
				},
				model.PropertyFieldAttrChangePolicy: policy,
			},
		})
		require.NoError(t, createErr)
		return field, optionIDs(t, field)
	}

	newTextField := func(t *testing.T, objectType string, attrs model.StringInterface) *model.PropertyField {
		t.Helper()
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: objectType,
			Attrs:      attrs,
		})
		require.NoError(t, createErr)
		return field
	}

	write := func(field *model.PropertyField, targetID, targetType, raw string) error {
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   targetID,
			TargetType: targetType,
			Value:      json.RawMessage(raw),
		})
		return upsertErr
	}

	writeChannel := func(field *model.PropertyField, channelID, raw string) error {
		return write(field, channelID, model.PropertyValueTargetTypeChannel, raw)
	}

	requireRefusedWithStatus := func(t *testing.T, err error, wantID string, wantStatus int) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, wantID, appErr.Id)
		assert.Equal(t, wantStatus, appErr.StatusCode)
	}
	requireRefused := func(t *testing.T, err error, wantID string) {
		t.Helper()
		requireRefusedWithStatus(t, err, wantID, http.StatusForbidden)
	}

	// A change_policy is translated to mutability and bounds on save, so these are the
	// ids of the checks that enforce them.
	const (
		neverErrorID  = "app.property_value.write_once.app_error"
		boundsErrorID = "app.property_value.bounds_violated.app_error"
		checkFailedID = "app.property_value.bounds_check_failed.app_error"
	)

	t.Run("never: the first write is allowed and every later one is refused", func(t *testing.T) {
		field := newTextField(t, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
		})
		channelID := model.NewId()

		require.NoError(t, writeChannel(field, channelID, `"SECRET"`))

		for name, raw := range map[string]string{
			"a different value": `"OTHER"`,
			"an explicit null":  `null`,
			"an empty string":   `""`,
		} {
			t.Run(name+" is refused", func(t *testing.T) {
				requireRefused(t, writeChannel(field, channelID, raw), neverErrorID)
			})
		}
		require.NoError(t, writeChannel(field, channelID, `"SECRET"`), "saving the same value again changes nothing")
	})

	t.Run("never: a legacy editable=false field locks without change_policy", func(t *testing.T) {
		field := newTextField(t, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrEditable: false,
		})
		channelID := model.NewId()

		require.NoError(t, writeChannel(field, channelID, `"SECRET"`))
		requireRefused(t, writeChannel(field, channelID, `"OTHER"`), neverErrorID)
	})

	t.Run("raise_only: only a higher rank is allowed", func(t *testing.T) {
		field, options := newRankField(t, model.PropertyFieldChangePolicyRaiseOnly)
		low, mid, high := options[0], options[1], options[2]
		channelID := model.NewId()

		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", mid)), "any rung may be picked first")
		requireRefused(t, writeChannel(field, channelID, fmt.Sprintf("%q", low)), boundsErrorID)
		requireRefused(t, writeChannel(field, channelID, `null`), boundsErrorID)
		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", mid)), "saving the stored value again is accepted")
		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", high)))
	})

	t.Run("lower_only: only a lower rank is allowed", func(t *testing.T) {
		field, options := newRankField(t, model.PropertyFieldChangePolicyLowerOnly)
		low, mid, high := options[0], options[1], options[2]
		channelID := model.NewId()

		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", mid)))
		requireRefused(t, writeChannel(field, channelID, fmt.Sprintf("%q", high)), boundsErrorID)
		requireRefused(t, writeChannel(field, channelID, `null`), boundsErrorID)
		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", mid)), "saving the stored value again is accepted")
		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", low)))
	})

	t.Run("any: the value moves freely", func(t *testing.T) {
		field, options := newRankField(t, model.PropertyFieldChangePolicyAny)
		channelID := model.NewId()

		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", options[1])))
		require.NoError(t, writeChannel(field, channelID, fmt.Sprintf("%q", options[0])))
		require.NoError(t, writeChannel(field, channelID, `null`))
	})

	t.Run("a cleared value reads as unset, so it can be set again", func(t *testing.T) {
		field := newTextField(t, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
		})
		channelID := model.NewId()

		// A user-initiated clear of a never-set value leaves a null-valued row
		// rather than deleting it; written through the store so no rule has to
		// allow the clear. The row counts as no value.
		_, createErr := th.dbStore.PropertyValue().Create(&model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   channelID,
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(`null`),
		})
		require.NoError(t, createErr)

		require.NoError(t, writeChannel(field, channelID, `"SECRET"`))
	})

	t.Run("a directional policy refuses when the stored option is gone", func(t *testing.T) {
		field, options := newRankField(t, model.PropertyFieldChangePolicyRaiseOnly)
		channelID := model.NewId()

		// The rank the channel holds no longer exists on the field, so there is
		// nothing to compare against and the move must fail closed.
		_, createErr := th.dbStore.PropertyValue().Create(&model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   channelID,
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(fmt.Sprintf("%q", model.NewId())),
		})
		require.NoError(t, createErr)

		requireRefusedWithStatus(t, writeChannel(field, channelID, fmt.Sprintf("%q", options[2])), checkFailedID, http.StatusConflict)
	})

	t.Run("user targets are untouched, so directory sync keeps working", func(t *testing.T) {
		field := newTextField(t, model.PropertyFieldObjectTypeUser, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
		})
		userID := model.NewId()

		assert.NotContains(t, field.Attrs, model.PropertyFieldAttrChangePolicy, "a user field's change_policy is dropped at save")
		require.NoError(t, write(field, userID, model.PropertyValueTargetTypeUser, `"first"`))
		require.NoError(t, write(field, userID, model.PropertyValueTargetTypeUser, `"second"`))
	})

	t.Run("without Enterprise Advanced a converted field's second write goes through", func(t *testing.T) {
		field := newTextField(t, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
		})
		channelID := model.NewId()
		require.NoError(t, writeChannel(field, channelID, `"SECRET"`))

		prev := th.service.licenseProvider
		th.service.licenseProvider = func() *model.License { return model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise) }
		t.Cleanup(func() { th.service.licenseProvider = prev })

		require.NoError(t, writeChannel(field, channelID, `"OTHER"`))
	})

	t.Run("one refused value rejects the whole batch", func(t *testing.T) {
		locked := newTextField(t, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
		})
		open := newTextField(t, model.PropertyFieldObjectTypeChannel, nil)
		channelID := model.NewId()

		require.NoError(t, writeChannel(locked, channelID, `"SECRET"`))

		batch := []*model.PropertyValue{
			{GroupID: group.ID, FieldID: open.ID, TargetID: channelID, TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(`"fine"`)},
			{GroupID: group.ID, FieldID: locked.ID, TargetID: channelID, TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(`"OTHER"`)},
		}
		_, upsertErr := th.service.UpsertPropertyValues(th.Context, batch)
		requireRefused(t, upsertErr, neverErrorID)

		// The clean value in the same batch must not have landed either.
		stored, searchErr := th.service.SearchPropertyValues(th.Context, group.ID, model.PropertyValueSearchOpts{
			TargetType: model.PropertyValueTargetTypeChannel,
			TargetIDs:  []string{channelID},
			FieldID:    open.ID,
			PerPage:    10,
		})
		require.NoError(t, searchErr)
		assert.Empty(t, stored)
	})
}

func TestAccessControlAttributeValidationHookRequired(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_required", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID)
	th.service.AddHook(hook)

	newRequiredField := func(t *testing.T, objectType string) *model.PropertyField {
		t.Helper()
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: objectType,
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
			},
		})
		require.NoError(t, createErr)
		return field
	}

	write := func(field *model.PropertyField, targetID, targetType, raw string) (*model.PropertyValue, error) {
		return th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   targetID,
			TargetType: targetType,
			Value:      json.RawMessage(raw),
		})
	}

	writeChannel := func(field *model.PropertyField, channelID, raw string) (*model.PropertyValue, error) {
		return write(field, channelID, model.PropertyValueTargetTypeChannel, raw)
	}

	requireRefused := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_value.required.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	}

	t.Run("an empty string is refused on the first write", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeChannel)
		_, err := writeChannel(field, model.NewId(), `""`)
		requireRefused(t, err)
	})

	t.Run("a null value is refused", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeChannel)
		_, err := writeChannel(field, model.NewId(), `null`)
		requireRefused(t, err)
	})

	t.Run("clearing a previously set value is refused", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeChannel)
		channelID := model.NewId()
		_, err := writeChannel(field, channelID, `"SECRET"`)
		require.NoError(t, err)

		_, err = writeChannel(field, channelID, `""`)
		requireRefused(t, err)
	})

	t.Run("moving to a different non-empty value is allowed", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeChannel)
		channelID := model.NewId()
		_, err := writeChannel(field, channelID, `"SECRET"`)
		require.NoError(t, err)

		_, err = writeChannel(field, channelID, `"OTHER"`)
		require.NoError(t, err)
	})

	t.Run("deleting a required value is refused", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeChannel)
		channelID := model.NewId()
		value, err := writeChannel(field, channelID, `"SECRET"`)
		require.NoError(t, err)

		requireRefused(t, th.service.DeletePropertyValue(th.Context, group.ID, value.ID))
	})

	t.Run("a non-channel target is enforced too", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypePost)
		_, err := write(field, model.NewId(), model.PropertyValueTargetTypePost, `""`)
		requireRefused(t, err)
	})

	t.Run("deleting a required non-channel value is refused too", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypePost)
		value, err := write(field, model.NewId(), model.PropertyValueTargetTypePost, `"SECRET"`)
		require.NoError(t, err)

		requireRefused(t, th.service.DeletePropertyValue(th.Context, group.ID, value.ID))
	})

	t.Run("a field that is not required is unaffected", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
		})
		require.NoError(t, createErr)
		channelID := model.NewId()

		value, err := writeChannel(field, channelID, `"SECRET"`)
		require.NoError(t, err)

		_, err = writeChannel(field, channelID, `""`)
		require.NoError(t, err, "clearing a non-required value must not be refused")

		require.NoError(t, th.service.DeletePropertyValue(th.Context, group.ID, value.ID))
	})
}

// The DM/GM channel-attribute rule. This suite owns it: the app-layer
// counterparts run against throwaway groups, which the hook skips, so they can
// only observe the generic default. Only the rows here see the restriction.
func TestAccessControlAttributeValidationHookDirectChannelValues(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_direct_channel", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	// A second, unmanaged group proves the rule stays inside its own group.
	otherGroup, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_direct_channel_other", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	const (
		sysadminID      = "sysadmin-user"
		ordinaryID      = "ordinary-user"
		deriverPluginID = "com.example.deriver"
		directErrorID   = "app.property_value.direct_channel.app_error"
	)

	// The properties package has no channels, which is exactly why the rule
	// takes a callback. These two IDs are the DM and the GM.
	dmID := model.NewId()
	gmID := model.NewId()
	publicChannelID := model.NewId()
	directIDs := map[string]bool{dmID: true, gmID: true}

	// Caller IDs are readable strings, matching the other suites in this file,
	// but a value's TargetID goes through PropertyValue.IsValid and must be a
	// real ID.
	userTargetID := model.NewId()

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		PermissionChecker: func(_ request.CTX, userID string, _ *model.Permission) bool {
			return userID == sysadminID || userID == model.CallerIDLocalAdmin
		},
		PluginChecker:        func(pluginID string) bool { return pluginID == deriverPluginID },
		DirectChannelChecker: func(_ request.CTX, channelID string) (bool, error) { return directIDs[channelID], nil },
	}, group.ID)
	th.service.AddHook(hook)

	newField := func(t *testing.T, groupID, objectType string, level model.PermissionLevel) *model.PropertyField {
		t.Helper()
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:          groupID,
			Name:             "dm_rule_" + model.NewId(),
			Type:             model.PropertyFieldTypeText,
			TargetType:       "system",
			ObjectType:       objectType,
			PermissionValues: model.NewPointer(level),
		})
		require.NoError(t, createErr)
		return field
	}

	memberChannelField := newField(t, group.ID, model.PropertyFieldObjectTypeChannel, model.PermissionLevelMember)
	adminChannelField := newField(t, group.ID, model.PropertyFieldObjectTypeChannel, model.PermissionLevelAdmin)
	postField := newField(t, group.ID, model.PropertyFieldObjectTypePost, model.PermissionLevelMember)
	userField := newField(t, group.ID, model.PropertyFieldObjectTypeUser, model.PermissionLevelMember)
	otherGroupField := newField(t, otherGroup.ID, model.PropertyFieldObjectTypeChannel, model.PermissionLevelMember)

	asCaller := func(callerID string) request.CTX {
		return RequestContextWithCallerID(th.Context, callerID)
	}

	value := func(groupID, fieldID, targetID, targetType, raw string) *model.PropertyValue {
		return &model.PropertyValue{
			GroupID:    groupID,
			FieldID:    fieldID,
			TargetID:   targetID,
			TargetType: targetType,
			Value:      json.RawMessage(raw),
		}
	}

	channelValue := func(field *model.PropertyField, channelID, raw string) *model.PropertyValue {
		return value(field.GroupID, field.ID, channelID, model.PropertyValueTargetTypeChannel, raw)
	}

	upsertAs := func(callerID string, v *model.PropertyValue) error {
		_, upsertErr := th.service.UpsertPropertyValue(asCaller(callerID), v)
		return upsertErr
	}

	requireRefused := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, directErrorID, appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	}

	t.Run("an ordinary user cannot write a DM channel value", func(t *testing.T) {
		requireRefused(t, upsertAs(ordinaryID, channelValue(memberChannelField, dmID, `"SECRET"`)))
	})

	t.Run("an ordinary user cannot write a GM channel value", func(t *testing.T) {
		requireRefused(t, upsertAs(ordinaryID, channelValue(memberChannelField, gmID, `"SECRET"`)))
	})

	// The rule must not leak to normal channels: this is the regression guard
	// that proves the restriction is about DM/GMs and nothing else.
	t.Run("an ordinary user can still write a public channel value", func(t *testing.T) {
		require.NoError(t, upsertAs(ordinaryID, channelValue(memberChannelField, publicChannelID, `"SECRET"`)))
	})

	t.Run("a sysadmin can write a DM channel value", func(t *testing.T) {
		require.NoError(t, upsertAs(sysadminID, channelValue(memberChannelField, dmID, `"SECRET"`)))
	})

	t.Run("a local-mode admin can write a DM channel value", func(t *testing.T) {
		require.NoError(t, upsertAs(model.CallerIDLocalAdmin, channelValue(memberChannelField, dmID, `"LOCAL"`)))
	})

	// Plugins and sync services are the derivation path the rule reserves the
	// write for, so they must pass where a participant does not.
	t.Run("a plugin can write a DM channel value", func(t *testing.T) {
		require.NoError(t, upsertAs(deriverPluginID, channelValue(memberChannelField, dmID, `"DERIVED"`)))
	})

	t.Run("the LDAP sync service can write a DM channel value", func(t *testing.T) {
		require.NoError(t, upsertAs(model.CallerIDLDAPSync, channelValue(memberChannelField, dmID, `"SYNCED"`)))
	})

	t.Run("an untagged caller is refused, failing closed", func(t *testing.T) {
		_, upsertErr := th.service.UpsertPropertyValue(th.Context, channelValue(memberChannelField, dmID, `"UNTAGGED"`))
		requireRefused(t, upsertErr)
	})

	// Rows below prove the rule is not upsert-only. Each entry point has its
	// own pre-hook dispatcher, so each needs its own assertion.
	t.Run("CreatePropertyValue is refused", func(t *testing.T) {
		_, createErr := th.service.CreatePropertyValue(asCaller(ordinaryID), channelValue(memberChannelField, dmID, `"CREATED"`))
		requireRefused(t, createErr)
	})

	t.Run("UpdatePropertyValue is refused", func(t *testing.T) {
		existing, seedErr := th.service.UpsertPropertyValue(asCaller(sysadminID), channelValue(memberChannelField, dmID, `"SEEDED"`))
		require.NoError(t, seedErr)

		existing.Value = json.RawMessage(`"UPDATED"`)
		_, updateErr := th.service.UpdatePropertyValue(asCaller(ordinaryID), group.ID, existing)
		requireRefused(t, updateErr)
	})

	// A delete is a clear, so a participant must not be able to strip a marking
	// they could never have written.
	t.Run("DeletePropertyValue is refused", func(t *testing.T) {
		existing, seedErr := th.service.UpsertPropertyValue(asCaller(sysadminID), channelValue(memberChannelField, dmID, `"SEEDED"`))
		require.NoError(t, seedErr)

		requireRefused(t, th.service.DeletePropertyValue(asCaller(ordinaryID), group.ID, existing.ID))
	})

	t.Run("DeletePropertyValuesForTarget is refused", func(t *testing.T) {
		_, seedErr := th.service.UpsertPropertyValue(asCaller(sysadminID), channelValue(memberChannelField, dmID, `"SEEDED"`))
		require.NoError(t, seedErr)

		requireRefused(t, th.service.DeletePropertyValuesForTarget(asCaller(ordinaryID), group.ID, model.PropertyValueTargetTypeChannel, dmID))
	})

	// The recorded post-object decision: a marking on a message in a DM stays
	// writable by a participant, because that is the post-attributes feature
	// this rule must not break.
	t.Run("a post-object value on a DM post is allowed", func(t *testing.T) {
		postID := model.NewId()
		require.NoError(t, upsertAs(ordinaryID, value(group.ID, postField.ID, postID, model.PropertyValueTargetTypePost, `"FLAGGED"`)))
	})

	t.Run("a user-object value is allowed", func(t *testing.T) {
		require.NoError(t, upsertAs(ordinaryID, value(group.ID, userField.ID, userTargetID, model.PropertyValueTargetTypeUser, `"ATTR"`)))
	})

	t.Run("an unmanaged group is untouched", func(t *testing.T) {
		require.NoError(t, upsertAs(ordinaryID, channelValue(otherGroupField, dmID, `"SECRET"`)))
	})

	t.Run("an admin-tier field is refused too", func(t *testing.T) {
		requireRefused(t, upsertAs(ordinaryID, channelValue(adminChannelField, dmID, `"SECRET"`)))
	})

	t.Run("a batch carrying one DM value refuses the whole batch", func(t *testing.T) {
		_, upsertErr := th.service.UpsertPropertyValues(asCaller(ordinaryID), []*model.PropertyValue{
			channelValue(memberChannelField, publicChannelID, `"OK"`),
			channelValue(memberChannelField, dmID, `"SECRET"`),
		})
		requireRefused(t, upsertErr)
	})
}

func TestAccessControlAttributeValidationHookRequiredEnforcementFlag(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_required_flag", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	enforced := true
	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		RequiredAttributeEnforcement: func() bool { return enforced },
	}, group.ID)
	th.service.AddHook(hook)

	field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "text_" + model.NewId(),
		Type:       model.PropertyFieldTypeText,
		TargetType: "system",
		ObjectType: model.PropertyFieldObjectTypeChannel,
		Attrs: model.StringInterface{
			model.PropertyFieldAttrRequired: true,
		},
	})
	require.NoError(t, createErr)

	t.Run("enforcement off: empty write on a required field succeeds", func(t *testing.T) {
		enforced = false
		defer func() { enforced = true }()

		_, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(`""`),
		})
		require.NoError(t, err)
	})

	t.Run("enforcement off: deleting a set required value succeeds", func(t *testing.T) {
		channelID := model.NewId()
		value, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   channelID,
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(`"SECRET"`),
		})
		require.NoError(t, err)

		enforced = false
		defer func() { enforced = true }()

		require.NoError(t, th.service.DeletePropertyValue(th.Context, group.ID, value.ID))
	})

	t.Run("enforcement back on: empty write on a required field is refused again", func(t *testing.T) {
		_, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(`""`),
		})
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_value.required.app_error", appErr.Id)
	})
}

// TestAccessControlAttributeValidationHookRequiredEnforcementFlagNonChannelScope
// pins that the kill switch is scoped to channel-object-type fields only: a
// required post or user field stays enforced on both the write and delete
// paths even while RequiredAttributeEnforcement reports enforcement off.
func TestAccessControlAttributeValidationHookRequiredEnforcementFlagNonChannelScope(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_required_flag_non_channel", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		RequiredAttributeEnforcement: func() bool { return false },
	}, group.ID)
	th.service.AddHook(hook)

	newRequiredField := func(t *testing.T, objectType string) *model.PropertyField {
		t.Helper()
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: objectType,
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
			},
		})
		require.NoError(t, createErr)
		return field
	}

	requireRefused := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_value.required.app_error", appErr.Id)
	}

	t.Run("a required post field write is still refused with enforcement off", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypePost)
		_, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypePost,
			Value:      json.RawMessage(`""`),
		})
		requireRefused(t, err)
	})

	t.Run("deleting a required post field value is still refused with enforcement off", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypePost)
		value, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypePost,
			Value:      json.RawMessage(`"SET"`),
		})
		require.NoError(t, err)

		requireRefused(t, th.service.DeletePropertyValue(th.Context, group.ID, value.ID))
	})

	t.Run("a required user field write is still refused with enforcement off", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeUser)
		_, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypeUser,
			Value:      json.RawMessage(`""`),
		})
		requireRefused(t, err)
	})

	t.Run("deleting a required user field value is still refused with enforcement off", func(t *testing.T) {
		field := newRequiredField(t, model.PropertyFieldObjectTypeUser)
		value, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    field.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypeUser,
			Value:      json.RawMessage(`"SET"`),
		})
		require.NoError(t, err)

		requireRefused(t, th.service.DeletePropertyValue(th.Context, group.ID, value.ID))
	})
}

// TestAccessControlAttributeValidationHookRequiredAttrCreationGuard pins the
// field-definition side of the kill switch: while enforcement is off, a
// channel field cannot be newly marked required (create or update), a field
// that predates the switch keeps its required=true untouched, and a
// non-channel field is never gated by this at all.
func TestAccessControlAttributeValidationHookRequiredAttrCreationGuard(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_required_creation_guard", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	enforced := true
	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		RequiredAttributeEnforcement: func() bool { return enforced },
	}, group.ID)
	th.service.AddHook(hook)

	requireDisabledErr := func(t *testing.T, err error) {
		t.Helper()
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_field.required_disabled.app_error", appErr.Id)
	}

	t.Run("creating a required channel field is refused while enforcement is off", func(t *testing.T) {
		enforced = false
		defer func() { enforced = true }()

		_, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
			},
		})
		requireDisabledErr(t, createErr)
	})

	t.Run("creating a required post or user field succeeds while enforcement is off", func(t *testing.T) {
		enforced = false
		defer func() { enforced = true }()

		for _, objectType := range []string{model.PropertyFieldObjectTypePost, model.PropertyFieldObjectTypeUser} {
			_, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
				GroupID:    group.ID,
				Name:       "text_" + model.NewId(),
				Type:       model.PropertyFieldTypeText,
				TargetType: "system",
				ObjectType: objectType,
				Attrs: model.StringInterface{
					model.PropertyFieldAttrRequired: true,
				},
			})
			require.NoError(t, createErr, "object type %s", objectType)
		}
	})

	t.Run("marking an existing channel field required is refused while enforcement is off", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
		})
		require.NoError(t, createErr)

		enforced = false
		defer func() { enforced = true }()

		field.Attrs[model.PropertyFieldAttrRequired] = true
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		requireDisabledErr(t, updateErr)
	})

	t.Run("a submitted ObjectType can't take a channel field past the switch", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
		})
		require.NoError(t, createErr)

		enforced = false
		defer func() { enforced = true }()

		field.Attrs[model.PropertyFieldAttrRequired] = true
		field.ObjectType = model.PropertyFieldObjectTypeUser
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		requireDisabledErr(t, updateErr)
	})

	t.Run("a channel field already required before the switch keeps its attrs editable", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
			},
		})
		require.NoError(t, createErr)

		enforced = false
		defer func() { enforced = true }()

		// required stays true, untouched -- only an unrelated attr changes.
		field.Attrs[model.PropertyFieldAttrDisplayName] = "Renamed"
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		assert.True(t, model.IsPropertyFieldRequired(updated))
	})

	t.Run("turning required off on an existing channel field is allowed while enforcement is off", func(t *testing.T) {
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs: model.StringInterface{
				model.PropertyFieldAttrRequired: true,
			},
		})
		require.NoError(t, createErr)

		enforced = false
		defer func() { enforced = true }()

		field.Attrs[model.PropertyFieldAttrRequired] = false
		updated, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, field)
		require.NoError(t, updateErr)
		assert.False(t, model.IsPropertyFieldRequired(updated))
	})
}

// TestAccessControlAttributeValidationHookRequiredEnforcementFlagClassification
// pins that classification gets no special treatment from the kill switch: a
// required classification-linked field goes inert and comes back exactly like
// any other required field under the same RequiredAttributeEnforcement flag.
func TestAccessControlAttributeValidationHookRequiredEnforcementFlagClassification(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_required_flag_classification", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	enforced := true
	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		RequiredAttributeEnforcement: func() bool { return enforced },
	}, group.ID)
	th.service.AddHook(hook)

	templateField, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "classification",
		Type:       model.PropertyFieldTypeText,
		TargetType: "system",
		ObjectType: model.PropertyFieldObjectTypeTemplate,
	})
	require.NoError(t, createErr)

	classificationField, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:       group.ID,
		Name:          "classification",
		Type:          model.PropertyFieldTypeText,
		TargetType:    "system",
		ObjectType:    model.PropertyFieldObjectTypeChannel,
		LinkedFieldID: &templateField.ID,
		Attrs: model.StringInterface{
			model.PropertyFieldAttrRequired: true,
		},
	})
	require.NoError(t, createErr)

	t.Run("enforcement off: empty write on a required classification-linked field succeeds", func(t *testing.T) {
		enforced = false
		defer func() { enforced = true }()

		_, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    classificationField.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(`""`),
		})
		require.NoError(t, err)
	})

	t.Run("enforcement back on: empty write on a required classification-linked field is refused again", func(t *testing.T) {
		_, err := th.service.UpsertPropertyValue(th.Context, &model.PropertyValue{
			GroupID:    group.ID,
			FieldID:    classificationField.ID,
			TargetID:   model.NewId(),
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      json.RawMessage(`""`),
		})
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.property_value.required.app_error", appErr.Id)
	})
}

func TestAccessControlAttributeValidationHookRefusesUnsupportedTypes(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_unsupported_types", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)
	th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID))

	for _, fieldType := range []model.PropertyFieldType{model.PropertyFieldTypeNumber, model.PropertyFieldTypeCheckbox} {
		t.Run("refuses creating a "+string(fieldType)+" field", func(t *testing.T) {
			_, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
				GroupID:    group.ID,
				Name:       "field_" + model.NewId(),
				Type:       fieldType,
				TargetType: "system",
				ObjectType: "user",
			})
			require.Error(t, createErr)
			assert.ErrorIs(t, createErr, ErrInvalidFieldAttrs)
			assert.Contains(t, createErr.Error(), "cannot be an access control attribute")
		})

		t.Run("refuses changing a field to "+string(fieldType), func(t *testing.T) {
			created, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
				GroupID:    group.ID,
				Name:       "field_" + model.NewId(),
				Type:       model.PropertyFieldTypeText,
				TargetType: "system",
				ObjectType: "user",
			})
			require.NoError(t, createErr)

			created.Type = fieldType
			_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, created)
			require.Error(t, updateErr)
			assert.ErrorIs(t, updateErr, ErrInvalidFieldAttrs)
		})
	}
}

func TestAccessControlAttributeValidationHookChangePolicyTranslation(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_change_policy_translation", Version: model.PropertyGroupVersionV3})
	require.NoError(t, err)

	boundsEnabled := false
	th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID))
	th.service.AddHook(NewBoundsHook(th.service, func() bool { return boundsEnabled }, nil, nil, nil))

	raiseOnly := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrAbove, Reference: model.PropertyBoundsReferenceSelf}
	lowerOnly := model.PropertyBoundsRule{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceSelf}

	newField := func(fieldType model.PropertyFieldType, objectType string, attrs model.StringInterface) *model.PropertyField {
		f := &model.PropertyField{
			GroupID:    group.ID,
			Name:       "field_" + model.NewId(),
			Type:       fieldType,
			TargetType: "system",
			ObjectType: objectType,
			Attrs:      attrs,
		}
		if fieldType == model.PropertyFieldTypeRank {
			if f.Attrs == nil {
				f.Attrs = model.StringInterface{}
			}
			f.Attrs[model.PropertyFieldAttributeOptions] = []any{
				map[string]any{"id": model.NewId(), "name": "Low", "rank": 1},
				map[string]any{"id": model.NewId(), "name": "High", "rank": 2},
			}
		}
		return f
	}
	stored := func(t *testing.T, id string) *model.PropertyField {
		t.Helper()
		f, getErr := th.service.fieldStore.Get(th.Context, group.ID, id)
		require.NoError(t, getErr)
		return f
	}
	create := func(t *testing.T, field *model.PropertyField) *model.PropertyField {
		t.Helper()
		created, createErr := th.service.CreatePropertyField(th.Context, field)
		require.NoError(t, createErr)
		return stored(t, created.ID)
	}
	setLicense := func(t *testing.T, sku string) {
		prev := th.service.licenseProvider
		th.service.licenseProvider = func() *model.License {
			if sku == "" {
				return nil
			}
			return model.NewTestLicenseSKU(sku)
		}
		t.Cleanup(func() { th.service.licenseProvider = prev })
	}

	t.Run("create: raise_only on a rank channel field becomes a self rule", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}))
		assert.Equal(t, model.PropertyBounds{raiseOnly}, f.Bounds)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.Equal(t, model.PropertyFieldChangePolicyRaiseOnly, f.Attrs[model.PropertyFieldAttrChangePolicy])
	})

	t.Run("create: never, or editable false alone, becomes write_once with both old keys", func(t *testing.T) {
		for name, attrs := range map[string]model.StringInterface{
			"never":          {model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever},
			"editable false": {model.PropertyFieldAttrEditable: false},
		} {
			f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, attrs))
			assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability, name)
			assert.Empty(t, f.Bounds, name)
			assert.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy], name)
			assert.Equal(t, false, f.Attrs[model.PropertyFieldAttrEditable], name)
		}
	})

	t.Run("create: write_once with no old key writes the old keys", func(t *testing.T) {
		boundsEnabled = true
		t.Cleanup(func() { boundsEnabled = false })
		field := newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, nil)
		field.Mutability = model.PropertyFieldMutabilityWriteOnce
		f := create(t, field)
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability)
		assert.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])
		assert.Equal(t, false, f.Attrs[model.PropertyFieldAttrEditable])
	})

	t.Run("update: policy changes swap the self rule, any unlocks", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}))

		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyLowerOnly
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Equal(t, model.PropertyBounds{lowerOnly}, f.Bounds)
		assert.Equal(t, model.PropertyFieldChangePolicyLowerOnly, f.Attrs[model.PropertyFieldAttrChangePolicy])

		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyAny
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Empty(t, f.Bounds)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
	})

	t.Run("update: stating mutable beats an echoed change_policy", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))
		require.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability)

		f.Mutability = model.PropertyFieldMutabilityMutable
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrEditable)
	})

	t.Run("update: attrs rebuilt without the old keys keep the lock, change_policy any lifts it", func(t *testing.T) {
		boundsEnabled = true
		t.Cleanup(func() { boundsEnabled = false })
		field := newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, nil)
		field.Mutability = model.PropertyFieldMutabilityWriteOnce
		f := create(t, field)
		require.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])

		for _, mutability := range []model.PropertyFieldMutability{model.PropertyFieldMutabilityWriteOnce, ""} {
			f.Mutability = mutability
			f.Attrs = model.StringInterface{model.PropertyFieldAttrVisibility: model.PropertyFieldVisibilityAlways}
			_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
			require.NoError(t, updateErr)
			f = stored(t, f.ID)
			assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability, "mutability %q", mutability)
			assert.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])
			assert.Equal(t, false, f.Attrs[model.PropertyFieldAttrEditable])
		}

		// The stored editable=false is still in attrs, as a client sending back what
		// it read would leave it.
		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyAny
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
	})

	t.Run("update: a stored change_policy with no mutability is the baseline", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, nil))
		f.Attrs = model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}
		_, updateErr := th.service.fieldStore.Update(group.ID, []*model.PropertyField{f}, nil)
		require.NoError(t, updateErr)

		renamed := stored(t, f.ID)
		require.Equal(t, model.PropertyFieldMutability(""), renamed.Mutability)
		renamed.Name = "renamed_" + model.NewId()
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, renamed)
		require.NoError(t, updateErr)

		renamed = stored(t, f.ID)
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, renamed.Mutability)
		assert.Equal(t, false, renamed.Attrs[model.PropertyFieldAttrEditable])
	})

	t.Run("an old-format write that adds a lock needs Enterprise Advanced, removing one does not", func(t *testing.T) {
		unlocked := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, nil))
		locked := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))

		setLicense(t, "")
		unlocked.Attrs = model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, unlocked)
		var appErr *model.AppError
		require.ErrorAs(t, updateErr, &appErr)
		assert.Equal(t, "app.property_field.bounds_license.app_error", appErr.Id)

		locked.Attrs = model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyAny}
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, locked)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyFieldMutability(""), stored(t, locked.ID).Mutability)
	})

	t.Run("a non-channel field is saved without change_policy and editable false", func(t *testing.T) {
		for _, objectType := range []string{model.PropertyFieldObjectTypeUser, model.PropertyFieldObjectTypeTemplate} {
			f := create(t, newField(model.PropertyFieldTypeText, objectType, model.StringInterface{
				model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever,
				model.PropertyFieldAttrEditable:     false,
			}))
			assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability, objectType)
			assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy, objectType)
			assert.NotContains(t, f.Attrs, model.PropertyFieldAttrEditable, objectType)
		}
	})

	t.Run("raise_only on a non-rank channel field is saved without it", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}))
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.Empty(t, f.Bounds)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
	})

	t.Run("every write of the old keys is logged once with the caller, an echo is not", func(t *testing.T) {
		buffer := captureMaskingFailureLog(t, th)
		warnings := func() int {
			require.NoError(t, th.Context.Logger().(*mlog.Logger).Flush())
			return strings.Count(buffer.String(), changePolicyDeprecatedMessage)
		}
		callerID := model.NewId()
		rctx := RequestContextWithCallerID(th.Context, callerID)

		// An old-format write on a channel field.
		created, createErr := th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))
		require.NoError(t, createErr)
		require.Equal(t, 1, warnings())
		assert.Contains(t, buffer.String(), callerID)
		assert.Contains(t, buffer.String(), model.PropertyFieldAttrChangePolicy)

		// Sending back what the field already says is not a write.
		echo := stored(t, created.ID)
		echo.Name = "renamed_" + model.NewId()
		_, _, updateErr := th.service.UpdatePropertyField(rctx, group.ID, echo)
		require.NoError(t, updateErr)
		assert.Equal(t, 1, warnings())

		// A drop is logged too, whatever the object type.
		_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeUser, model.StringInterface{model.PropertyFieldAttrEditable: false}))
		require.NoError(t, createErr)
		assert.Equal(t, 2, warnings())
		_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}))
		require.NoError(t, createErr)
		assert.Equal(t, 3, warnings())

		// A write that touches neither key logs nothing.
		_, createErr = th.service.CreatePropertyField(rctx, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, nil))
		require.NoError(t, createErr)
		assert.Equal(t, 3, warnings())
	})

	t.Run("a field the old format can't describe refuses an old-format write", func(t *testing.T) {
		boundsEnabled = true
		t.Cleanup(func() { boundsEnabled = false })
		both := newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, nil)
		both.Bounds = model.PropertyBounds{raiseOnly, lowerOnly}
		f := create(t, both)
		require.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])

		// A client sending back what it was shown is not writing the old format.
		f.Name = "renamed_" + model.NewId()
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyBounds{raiseOnly, lowerOnly}, stored(t, f.ID).Bounds)

		// An old-format client unlocks by sending change_policy any.
		f = stored(t, f.ID)
		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyAny
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, f)
		requireAppErrorID(t, updateErr, "app.property_field.change_policy_unsupported.app_error", http.StatusBadRequest)
		assert.Equal(t, model.PropertyBounds{raiseOnly, lowerOnly}, stored(t, f.ID).Bounds)
	})

	t.Run("update: change_policy any unlocks despite the stored editable false", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))
		require.Equal(t, false, f.Attrs[model.PropertyFieldAttrEditable])

		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyAny
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrEditable)
	})

	t.Run("update: editable true unlocks despite the stored change_policy", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))
		require.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])

		f.Attrs[model.PropertyFieldAttrEditable] = true
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
		assert.Equal(t, true, f.Attrs[model.PropertyFieldAttrEditable])
	})

	t.Run("update: what isn't an unlock keeps its meaning", func(t *testing.T) {
		// An echo of editable true beside raise_only stays raise_only.
		f := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly,
			model.PropertyFieldAttrEditable:     true,
		}))
		require.Equal(t, true, f.Attrs[model.PropertyFieldAttrEditable])
		f.Name = "renamed_" + model.NewId()
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyBounds{raiseOnly}, stored(t, f.ID).Bounds)

		// editable true sent with a new change_policy follows the change_policy.
		f = stored(t, f.ID)
		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyLowerOnly
		f.Attrs[model.PropertyFieldAttrEditable] = true
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyBounds{lowerOnly}, stored(t, f.ID).Bounds)

		// change_policy any beside an editable false the stored field never had reads never.
		g := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, nil))
		g.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyAny
		g.Attrs[model.PropertyFieldAttrEditable] = false
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, g)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, stored(t, g.ID).Mutability)

		// The same pair on create, where nothing is stored, also reads never.
		c := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyAny,
			model.PropertyFieldAttrEditable:     false,
		}))
		assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, stored(t, c.ID).Mutability)

		// editable true differing from the stored editable, sent with a change_policy that
		// also differs from the stored one, follows the change_policy.
		r := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, model.StringInterface{
			model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly,
		}))
		require.NotEqual(t, true, r.Attrs[model.PropertyFieldAttrEditable])
		r.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyLowerOnly
		r.Attrs[model.PropertyFieldAttrEditable] = true
		_, _, updateErr = th.service.UpdatePropertyField(th.Context, group.ID, r)
		require.NoError(t, updateErr)
		assert.Equal(t, model.PropertyBounds{lowerOnly}, stored(t, r.ID).Bounds)
	})

	t.Run("update: nil or blank old keys keep the lock, change_policy any or editable true lifts it", func(t *testing.T) {
		// A plugin's whole-object save can't omit a key over RPC: it sends it nil, or
		// "" from a typed struct. A raise_only field stores only change_policy, so
		// that alone stands between it and an unlock.
		locks := map[string]struct {
			fieldType  model.PropertyFieldType
			policy     string
			mutability model.PropertyFieldMutability
			bounds     model.PropertyBounds
		}{
			"write_once": {model.PropertyFieldTypeText, model.PropertyFieldChangePolicyNever, model.PropertyFieldMutabilityWriteOnce, nil},
			"raise_only": {model.PropertyFieldTypeRank, model.PropertyFieldChangePolicyRaiseOnly, "", model.PropertyBounds{raiseOnly}},
		}
		// rebuilt replaces attrs wholesale, keeping options so a rank field stays
		// valid; echoed sends back every stored attr. Both then set the given keys.
		rebuilt := func(f *model.PropertyField, keys model.StringInterface) model.StringInterface {
			attrs := model.StringInterface{model.PropertyFieldAttrVisibility: model.PropertyFieldVisibilityAlways}
			if opts, ok := f.Attrs[model.PropertyFieldAttributeOptions]; ok {
				attrs[model.PropertyFieldAttributeOptions] = opts
			}
			maps.Copy(attrs, keys)
			return attrs
		}
		echoed := func(f *model.PropertyField, keys model.StringInterface) model.StringInterface {
			attrs := maps.Clone(f.Attrs)
			maps.Copy(attrs, keys)
			return attrs
		}
		keeps := map[string]func(*model.PropertyField) model.StringInterface{}
		for name, v := range map[string]any{"nil": nil, "empty": "", "blank": "  "} {
			keeps["rebuilt, change_policy "+name] = func(f *model.PropertyField) model.StringInterface {
				return rebuilt(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: v})
			}
			keeps["echoed, change_policy "+name] = func(f *model.PropertyField) model.StringInterface {
				return echoed(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: v})
			}
		}
		keeps["rebuilt, editable nil"] = func(f *model.PropertyField) model.StringInterface {
			return rebuilt(f, model.StringInterface{model.PropertyFieldAttrEditable: nil})
		}
		keeps["echoed, editable nil"] = func(f *model.PropertyField) model.StringInterface {
			return echoed(f, model.StringInterface{model.PropertyFieldAttrEditable: nil})
		}
		keeps["rebuilt, both nil"] = func(f *model.PropertyField) model.StringInterface {
			return rebuilt(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: nil, model.PropertyFieldAttrEditable: nil})
		}
		unlocks := map[string]func(*model.PropertyField) model.StringInterface{
			"echoed, change_policy any": func(f *model.PropertyField) model.StringInterface {
				return echoed(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyAny})
			},
			"echoed, editable true": func(f *model.PropertyField) model.StringInterface {
				return echoed(f, model.StringInterface{model.PropertyFieldAttrEditable: true})
			},
			"rebuilt, change_policy any beside editable nil": func(f *model.PropertyField) model.StringInterface {
				return rebuilt(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyAny, model.PropertyFieldAttrEditable: nil})
			},
			"rebuilt, editable true beside change_policy nil": func(f *model.PropertyField) model.StringInterface {
				return rebuilt(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: nil, model.PropertyFieldAttrEditable: true})
			},
		}

		for lockName, l := range locks {
			createLocked := func(t *testing.T) *model.PropertyField {
				t.Helper()
				f := create(t, newField(l.fieldType, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: l.policy}))
				require.Equal(t, l.mutability, f.Mutability)
				require.Equal(t, l.bounds, f.Bounds)
				return f
			}
			for caseName, attrsFor := range keeps {
				t.Run(lockName+" stays locked: "+caseName, func(t *testing.T) {
					f := createLocked(t)
					f.Name = "renamed_" + model.NewId()
					f.Attrs = attrsFor(f)
					_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
					require.NoError(t, updateErr)
					f = stored(t, f.ID)
					assert.Equal(t, l.mutability, f.Mutability)
					assert.Equal(t, l.bounds, f.Bounds)
					assert.Equal(t, l.policy, f.Attrs[model.PropertyFieldAttrChangePolicy])
				})
			}
			for caseName, attrsFor := range unlocks {
				t.Run(lockName+" unlocks: "+caseName, func(t *testing.T) {
					f := createLocked(t)
					f.Attrs = attrsFor(f)
					_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
					require.NoError(t, updateErr)
					f = stored(t, f.ID)
					assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
					assert.Empty(t, f.Bounds)
					assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
					assert.NotEqual(t, false, f.Attrs[model.PropertyFieldAttrEditable])
				})
			}
		}

		// Validation strips a raise/lower policy from a field that isn't a rank, so
		// it states nothing either.
		for _, policy := range []string{model.PropertyFieldChangePolicyRaiseOnly, model.PropertyFieldChangePolicyLowerOnly, " " + model.PropertyFieldChangePolicyRaiseOnly + " "} {
			t.Run(fmt.Sprintf("write_once stays locked: rebuilt, change_policy %q", policy), func(t *testing.T) {
				f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))
				f.Attrs = rebuilt(f, model.StringInterface{model.PropertyFieldAttrChangePolicy: policy})
				_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
				require.NoError(t, updateErr)
				f = stored(t, f.ID)
				assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability)
				assert.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])
				assert.Equal(t, false, f.Attrs[model.PropertyFieldAttrEditable])
			})
		}

		// A rank changing type carries its stored raise/lower policy along; stripping
		// it there unlocks, which keeps the type change saveable.
		for _, toType := range []model.PropertyFieldType{model.PropertyFieldTypeSelect, model.PropertyFieldTypeText} {
			for shape, apply := range map[string]func(f *model.PropertyField){
				"echoed":     func(f *model.PropertyField) { f.Type = toType },
				"REST patch": func(f *model.PropertyField) { f.Patch(&model.PropertyFieldPatch{Type: &toType}, true) },
			} {
				t.Run(fmt.Sprintf("raise_only rank changes type to %s: %s", toType, shape), func(t *testing.T) {
					f := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}))
					require.Equal(t, model.PropertyBounds{raiseOnly}, f.Bounds)
					apply(f)
					_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
					require.NoError(t, updateErr)
					f = stored(t, f.ID)
					assert.Equal(t, toType, f.Type)
					assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
					assert.Empty(t, f.Bounds)
					assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
				})
			}
		}
	})

	t.Run("update: a submitted object type the store won't write doesn't steer the translation", func(t *testing.T) {
		// The store never writes ObjectType on update, so the hooks must judge the
		// stored one: a faked channel type would lock a user field past the flag
		// gate, and a faked user type would strip a channel field's old keys.
		updates := map[string]func(f *model.PropertyField) error{
			"single": func(f *model.PropertyField) error {
				_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
				return updateErr
			},
			"batch": func(f *model.PropertyField) error {
				_, _, _, updateErr := th.service.UpdatePropertyFields(th.Context, group.ID, []*model.PropertyField{f})
				return updateErr
			},
		}
		for name, update := range updates {
			t.Run(name+": a user field sent as a channel field with change_policy never isn't locked", func(t *testing.T) {
				f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeUser, nil))
				f.ObjectType = model.PropertyFieldObjectTypeChannel
				f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyNever
				require.NoError(t, update(f))

				f = stored(t, f.ID)
				assert.Equal(t, model.PropertyFieldObjectTypeUser, f.ObjectType)
				assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
				assert.NotContains(t, f.Attrs, model.PropertyFieldAttrChangePolicy)
				assert.NotContains(t, f.Attrs, model.PropertyFieldAttrEditable)
			})

			t.Run(name+": a locked channel field sent as a user field keeps its old keys", func(t *testing.T) {
				f := create(t, newField(model.PropertyFieldTypeText, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyNever}))
				require.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability)
				f.ObjectType = model.PropertyFieldObjectTypeUser
				f.Attrs[model.PropertyFieldAttrVisibility] = model.PropertyFieldVisibilityAlways
				require.NoError(t, update(f))

				f = stored(t, f.ID)
				assert.Equal(t, model.PropertyFieldVisibilityAlways, f.Attrs[model.PropertyFieldAttrVisibility])
				assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, f.Mutability)
				assert.Equal(t, model.PropertyFieldChangePolicyNever, f.Attrs[model.PropertyFieldAttrChangePolicy])
				assert.Equal(t, false, f.Attrs[model.PropertyFieldAttrEditable])
			})
		}
	})

	t.Run("a set_on_create field refuses an old-format write", func(t *testing.T) {
		f := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, nil))
		f.Mutability = model.PropertyFieldMutabilitySetOnCreate
		_, storeErr := th.service.fieldStore.Update(group.ID, []*model.PropertyField{f}, nil)
		require.NoError(t, storeErr)

		f = stored(t, f.ID)
		f.Mutability = ""
		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyRaiseOnly
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		requireAppErrorID(t, updateErr, "app.property_field.change_policy_unsupported.app_error", http.StatusBadRequest)
		assert.Equal(t, model.PropertyFieldMutabilitySetOnCreate, stored(t, f.ID).Mutability)
	})

	t.Run("create: change_policy with bounds that disagree is refused, that agree is saved", func(t *testing.T) {
		boundsEnabled = true
		t.Cleanup(func() { boundsEnabled = false })
		attrs := func() model.StringInterface {
			return model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}
		}

		disagree := newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, attrs())
		disagree.Bounds = model.PropertyBounds{lowerOnly}
		_, createErr := th.service.CreatePropertyField(th.Context, disagree)
		requireAppErrorID(t, createErr, "app.property_field.change_policy_conflict.app_error", http.StatusBadRequest)

		agree := newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, attrs())
		agree.Bounds = model.PropertyBounds{raiseOnly}
		assert.Equal(t, model.PropertyBounds{raiseOnly}, create(t, agree).Bounds)
	})

	t.Run("update: an unchanged setting beside change_policy is not a conflict", func(t *testing.T) {
		boundsEnabled = true
		t.Cleanup(func() { boundsEnabled = false })
		field := newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, nil)
		field.Mutability = model.PropertyFieldMutabilityWriteOnce
		f := create(t, field)

		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyRaiseOnly
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		require.NoError(t, updateErr)
		f = stored(t, f.ID)
		assert.Equal(t, model.PropertyFieldMutability(""), f.Mutability)
		assert.Equal(t, model.PropertyBounds{raiseOnly}, f.Bounds)
	})

	t.Run("update: a changed mutability that the policy contradicts is refused", func(t *testing.T) {
		boundsEnabled = true
		t.Cleanup(func() { boundsEnabled = false })
		f := create(t, newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeChannel, model.StringInterface{model.PropertyFieldAttrChangePolicy: model.PropertyFieldChangePolicyRaiseOnly}))

		f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyLowerOnly
		f.Mutability = model.PropertyFieldMutabilityWriteOnce
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, f)
		requireAppErrorID(t, updateErr, "app.property_field.change_policy_conflict.app_error", http.StatusBadRequest)
		assert.Equal(t, model.PropertyBounds{raiseOnly}, stored(t, f.ID).Bounds)
	})

	t.Run("a parent rule saved beside change_policy stays behind the flag", func(t *testing.T) {
		// A rank template with valid option IDs, so a linked field can be updated, and a
		// system field linked to it to be the channel fields' parent. The system field is
		// created before the hook is added because its name wouldn't pass the charset check.
		groupID := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV3).ID
		template := newField(model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeTemplate, nil)
		template.GroupID = groupID
		// The hook's option sanitizing adds color "" to options, and a linked-field update
		// whose options differ from the template's in that is refused. Setting it here
		// keeps the update below from tripping on it.
		for _, opt := range template.Attrs[model.PropertyFieldAttributeOptions].([]any) {
			opt.(map[string]any)["color"] = ""
		}
		template.Permissions = openPermissions()
		template = th.CreatePropertyFieldDirect(t, template)
		_, systemErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:       groupID,
			ObjectType:    model.PropertyFieldObjectTypeSystem,
			TargetType:    string(model.PropertyFieldTargetLevelSystem),
			Name:          "system_" + model.NewId(),
			LinkedFieldID: &template.ID,
		})
		require.NoError(t, systemErr)
		// The bounds hook must run after this group's CPA hook, as in server.go, so it
		// judges the translated field.
		prevHooks := th.service.hooks
		t.Cleanup(func() { th.service.hooks = prevHooks })
		th.service.hooks = nil
		th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, groupID))
		th.service.AddHook(NewBoundsHook(th.service, func() bool { return boundsEnabled }, nil, nil, nil))
		belowParent := model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}}

		channelField := func(policy string, bounds model.PropertyBounds) *model.PropertyField {
			f := &model.PropertyField{
				GroupID:       groupID,
				ObjectType:    model.PropertyFieldObjectTypeChannel,
				TargetType:    string(model.PropertyFieldTargetLevelSystem),
				Name:          "channel_" + model.NewId(),
				Type:          model.PropertyFieldTypeRank,
				LinkedFieldID: &template.ID,
				Bounds:        bounds,
			}
			if policy != "" {
				f.Attrs = model.StringInterface{model.PropertyFieldAttrChangePolicy: policy}
			}
			return f
		}
		storedIn := func(id string) *model.PropertyField {
			f, getErr := th.service.fieldStore.Get(th.Context, groupID, id)
			require.NoError(t, getErr)
			return f
		}
		fieldCount := func() int {
			fields, searchErr := th.service.fieldStore.SearchPropertyFields(th.Context, model.PropertyFieldSearchOpts{GroupID: groupID, PerPage: 100})
			require.NoError(t, searchErr)
			return len(fields)
		}

		t.Run("create is refused flag off, accepted flag on", func(t *testing.T) {
			before := fieldCount()
			_, createErr := th.service.CreatePropertyField(th.Context, channelField(model.PropertyFieldChangePolicyRaiseOnly, belowParent))
			requireAppErrorID(t, createErr, "app.property_field.bounds_disabled.app_error", http.StatusBadRequest)
			assert.Equal(t, before, fieldCount())

			boundsEnabled = true
			t.Cleanup(func() { boundsEnabled = false })
			created, createErr := th.service.CreatePropertyField(th.Context, channelField(model.PropertyFieldChangePolicyRaiseOnly, belowParent))
			require.NoError(t, createErr)
			assert.Equal(t, model.PropertyBounds{belowParent[0], raiseOnly}, storedIn(created.ID).Bounds)
		})

		t.Run("update adding a parent rule is refused flag off", func(t *testing.T) {
			created, createErr := th.service.CreatePropertyField(th.Context, channelField(model.PropertyFieldChangePolicyRaiseOnly, nil))
			require.NoError(t, createErr)
			f := storedIn(created.ID)
			f.Bounds = belowParent
			f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyAny
			_, _, updateErr := th.service.UpdatePropertyField(th.Context, groupID, f)
			requireAppErrorID(t, updateErr, "app.property_field.bounds_disabled.app_error", http.StatusBadRequest)
			assert.Equal(t, model.PropertyBounds{raiseOnly}, storedIn(f.ID).Bounds)
		})

		t.Run("an old-format write keeping a parent rule the field has is saved flag off", func(t *testing.T) {
			boundsEnabled = true
			f, createErr := th.service.CreatePropertyField(th.Context, channelField("", belowParent))
			boundsEnabled = false
			require.NoError(t, createErr)

			f = storedIn(f.ID)
			f.Attrs[model.PropertyFieldAttrChangePolicy] = model.PropertyFieldChangePolicyRaiseOnly
			_, _, updateErr := th.service.UpdatePropertyField(th.Context, groupID, f)
			require.NoError(t, updateErr)
			assert.Equal(t, model.PropertyBounds{belowParent[0], raiseOnly}, storedIn(f.ID).Bounds)
		})

		t.Run("change_policy alone still translates flag off", func(t *testing.T) {
			created, createErr := th.service.CreatePropertyField(th.Context, channelField(model.PropertyFieldChangePolicyRaiseOnly, nil))
			require.NoError(t, createErr)
			assert.Equal(t, model.PropertyBounds{raiseOnly}, storedIn(created.ID).Bounds)

			created, createErr = th.service.CreatePropertyField(th.Context, channelField(model.PropertyFieldChangePolicyNever, nil))
			require.NoError(t, createErr)
			assert.Equal(t, model.PropertyFieldMutabilityWriteOnce, storedIn(created.ID).Mutability)
		})
	})
}

func TestAccessControlAttributeValidationHookValidateValueWrite(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_validate_write", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	// Every channel answers as a group message, so a write is refused for that
	// alone and the dry run shows what else it would refuse.
	hook := NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{
		DirectChannelChecker: func(_ request.CTX, _ string) (bool, error) { return true, nil },
	}, group.ID)
	th.service.AddHook(hook)

	newField := func(t *testing.T, attrs model.StringInterface) *model.PropertyField {
		t.Helper()
		field, createErr := th.service.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "text_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			TargetType: "system",
			ObjectType: model.PropertyFieldObjectTypeChannel,
			Attrs:      attrs,
		})
		require.NoError(t, createErr)
		return field
	}

	channelValue := func(field *model.PropertyField, channelID, raw string) *model.PropertyValue {
		return &model.PropertyValue{GroupID: group.ID, FieldID: field.ID, TargetID: channelID, TargetType: model.PropertyValueTargetTypeChannel, Value: json.RawMessage(raw)}
	}

	requireAppErrorID := func(t *testing.T, err error, wantID string) {
		t.Helper()
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, wantID, appErr.Id)
	}

	t.Run("the direct-channel refusal is left to the write", func(t *testing.T) {
		field := newField(t, nil)
		value := channelValue(field, model.NewId(), `"ALPHA"`)

		_, upsertErr := th.service.UpsertPropertyValue(th.Context, value)
		requireAppErrorID(t, upsertErr, "app.property_value.direct_channel.app_error")

		require.NoError(t, th.service.ValidatePropertyValueWrite(th.Context, []*model.PropertyValue{value}))
	})

	t.Run("an invalid value is refused", func(t *testing.T) {
		field := newField(t, nil)

		valErr := th.service.ValidatePropertyValueWrite(th.Context, []*model.PropertyValue{channelValue(field, model.NewId(), `123`)})
		assert.ErrorIs(t, valErr, ErrInvalidValue)
	})
}

func TestAccessControlAttributeValidationHook_PostFields(t *testing.T) {
	th := Setup(t)

	group, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_post_fields", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)
	unmanaged, err := th.service.RegisterPropertyGroup(&model.PropertyGroup{Name: "test_attr_post_fields_unmanaged", Version: model.PropertyGroupVersionV2})
	require.NoError(t, err)

	th.service.AddHook(NewAccessControlAttributeValidationHook(th.service, AccessControlAttributeValidationHookConfig{}, group.ID))

	newField := func(groupID, objectType, targetType, targetID string) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       "field_" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: objectType,
			TargetType: targetType,
			TargetID:   targetID,
		}
	}
	cloneField := func(f *model.PropertyField) *model.PropertyField {
		c := *f
		return &c
	}
	mustCreate := func(t *testing.T, f *model.PropertyField) *model.PropertyField {
		t.Helper()
		created, createErr := th.service.CreatePropertyField(th.Context, f)
		require.NoError(t, createErr)
		return created
	}

	t.Run("a system-scoped post field is accepted on create", func(t *testing.T) {
		mustCreate(t, newField(group.ID, model.PropertyFieldObjectTypePost, "system", ""))
	})

	t.Run("channel and team scoped post fields are refused on create", func(t *testing.T) {
		for _, target := range []string{"channel", "team"} {
			f := newField(group.ID, model.PropertyFieldObjectTypePost, target, model.NewId())
			_, createErr := th.service.CreatePropertyField(th.Context, f)
			require.ErrorIs(t, createErr, ErrInvalidFieldAttrs)
			assert.NotContains(t, createErr.Error(), f.Name)
		}
	})

	t.Run("updating a system post field to channel scope is refused, single and batch", func(t *testing.T) {
		created := mustCreate(t, newField(group.ID, model.PropertyFieldObjectTypePost, "system", ""))

		single := cloneField(created)
		single.TargetType = "channel"
		single.TargetID = model.NewId()
		_, _, updateErr := th.service.UpdatePropertyField(th.Context, group.ID, single)
		require.ErrorIs(t, updateErr, ErrInvalidFieldAttrs)

		batch := cloneField(created)
		batch.TargetType = "channel"
		batch.TargetID = model.NewId()
		_, _, _, updateErr = th.service.UpdatePropertyFields(th.Context, group.ID, []*model.PropertyField{batch})
		require.ErrorIs(t, updateErr, ErrInvalidFieldAttrs)
	})

	t.Run("a post field linked to a template is accepted", func(t *testing.T) {
		template := mustCreate(t, newField(group.ID, model.PropertyFieldObjectTypeTemplate, "system", ""))
		linked := newField(group.ID, model.PropertyFieldObjectTypePost, "system", "")
		linked.LinkedFieldID = &template.ID
		mustCreate(t, linked)
	})

	t.Run("a group the hook does not manage is untouched", func(t *testing.T) {
		mustCreate(t, newField(unmanaged.ID, model.PropertyFieldObjectTypePost, "channel", model.NewId()))
	})
}
