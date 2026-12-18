// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPropertyField_PreSave(t *testing.T) {
	t.Run("sets ID if empty", func(t *testing.T) {
		pf := &PropertyField{}
		pf.PreSave()
		assert.NotEmpty(t, pf.ID)
		assert.Len(t, pf.ID, 26) // Length of NewId()
	})

	t.Run("keeps existing ID", func(t *testing.T) {
		pf := &PropertyField{ID: "existing_id"}
		pf.PreSave()
		assert.Equal(t, "existing_id", pf.ID)
	})

	t.Run("sets CreateAt if zero", func(t *testing.T) {
		pf := &PropertyField{}
		pf.PreSave()
		assert.NotZero(t, pf.CreateAt)
	})

	t.Run("sets UpdateAt equal to CreateAt", func(t *testing.T) {
		pf := &PropertyField{}
		pf.PreSave()
		assert.Equal(t, pf.CreateAt, pf.UpdateAt)
	})

	t.Run("sets DeleteAt to 0 for new fields", func(t *testing.T) {
		pf := &PropertyField{DeleteAt: 12345}
		pf.PreSave()
		assert.Zero(t, pf.DeleteAt)
	})

	t.Run("always sets DeleteAt to 0", func(t *testing.T) {
		existingCreateAt := int64(12345)
		existingDeleteAt := int64(67890)
		pf := &PropertyField{
			CreateAt: existingCreateAt,
			DeleteAt: existingDeleteAt,
		}
		pf.PreSave()
		assert.Zero(t, pf.DeleteAt)
	})
}

func TestPropertyField_IsValid(t *testing.T) {
	t.Run("valid field", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("number and checkbox are valid types", func(t *testing.T) {
		for _, fieldType := range []PropertyFieldType{PropertyFieldTypeNumber, PropertyFieldTypeCheckbox} {
			pf := &PropertyField{
				ID:         NewId(),
				GroupID:    NewId(),
				Name:       "test field",
				Type:       fieldType,
				ObjectType: PropertyFieldObjectTypePost,
				TargetType: string(PropertyFieldTargetLevelSystem),
				CreateAt:   GetMillis(),
				UpdateAt:   GetMillis(),
			}
			require.NoError(t, pf.IsValid(), "type %q", fieldType)
		}
	})

	t.Run("invalid ID", func(t *testing.T) {
		pf := &PropertyField{
			ID:       "invalid",
			GroupID:  NewId(),
			Name:     "test field",
			Type:     PropertyFieldTypeText,
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("invalid GroupID", func(t *testing.T) {
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  "invalid",
			Name:     "test field",
			Type:     PropertyFieldTypeText,
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("empty name", func(t *testing.T) {
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  NewId(),
			Name:     "",
			Type:     PropertyFieldTypeText,
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("invalid type", func(t *testing.T) {
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  NewId(),
			Name:     "test field",
			Type:     "invalid",
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("zero CreateAt", func(t *testing.T) {
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  NewId(),
			Name:     "test field",
			Type:     PropertyFieldTypeText,
			CreateAt: 0,
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("zero UpdateAt", func(t *testing.T) {
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  NewId(),
			Name:     "test field",
			Type:     PropertyFieldTypeText,
			CreateAt: GetMillis(),
			UpdateAt: 0,
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("Name exceeds maximum length", func(t *testing.T) {
		longName := strings.Repeat("a", PropertyFieldNameMaxRunes+1)
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  NewId(),
			Name:     longName,
			Type:     PropertyFieldTypeText,
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("TargetType exceeds maximum length", func(t *testing.T) {
		longTargetType := strings.Repeat("a", PropertyFieldTargetTypeMaxRunes+1)
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: longTargetType,
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 invalid TargetType", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: "invalid",
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv1 custom TargetType is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: "custom_target",
			ObjectType: "",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv1 empty TargetType is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: "",
			ObjectType: "",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 empty TargetType is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: "",
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 valid TargetType system", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 valid TargetType team with valid TargetID", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelTeam),
			TargetID:   NewId(),
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 valid TargetType channel with valid TargetID", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelChannel),
			TargetID:   NewId(),
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 system TargetType with non-empty TargetID is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			TargetID:   NewId(),
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 team TargetType with empty TargetID is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelTeam),
			TargetID:   "",
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 channel TargetType with empty TargetID is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelChannel),
			TargetID:   "",
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 system ObjectType with system TargetType is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			ObjectType: PropertyFieldObjectTypeSystem,
			TargetType: string(PropertyFieldTargetLevelSystem),
			TargetID:   "",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 system ObjectType with team TargetType is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			ObjectType: PropertyFieldObjectTypeSystem,
			TargetType: string(PropertyFieldTargetLevelTeam),
			TargetID:   NewId(),
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 system ObjectType with channel TargetType is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			ObjectType: PropertyFieldObjectTypeSystem,
			TargetType: string(PropertyFieldTargetLevelChannel),
			TargetID:   NewId(),
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 team TargetType with invalid TargetID is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelTeam),
			TargetID:   "not-a-valid-id",
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 channel TargetType with invalid TargetID is invalid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelChannel),
			TargetID:   "not-a-valid-id",
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv1 team TargetType without TargetID is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: "team",
			TargetID:   "",
			ObjectType: "",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("TargetID exceeds maximum length", func(t *testing.T) {
		longTargetID := strings.Repeat("a", PropertyFieldTargetIDMaxRunes+1)
		pf := &PropertyField{
			ID:       NewId(),
			GroupID:  NewId(),
			Name:     "test field",
			Type:     PropertyFieldTypeText,
			TargetID: longTargetID,
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("Name at maximum length is valid", func(t *testing.T) {
		maxLengthName := strings.Repeat("a", PropertyFieldNameMaxRunes)
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       maxLengthName,
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("TargetID at maximum length is valid", func(t *testing.T) {
		maxLengthTargetID := strings.Repeat("a", PropertyFieldTargetIDMaxRunes)
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			TargetID:   maxLengthTargetID,
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("empty ObjectType is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: "",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("ObjectType with value is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: "post",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("ObjectType exceeds maximum length", func(t *testing.T) {
		longObjectType := strings.Repeat("a", PropertyFieldObjectTypeMaxRunes+1)
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			ObjectType: longObjectType,
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 invalid ObjectType", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: "invalid",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv2 valid ObjectType post", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: PropertyFieldObjectTypePost,
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 valid ObjectType channel", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: PropertyFieldObjectTypeChannel,
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv2 valid ObjectType user", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "test field",
			Type:       PropertyFieldTypeText,
			TargetType: string(PropertyFieldTargetLevelSystem),
			ObjectType: PropertyFieldObjectTypeUser,
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("template object type requires TargetType", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "template field",
			Type:       PropertyFieldTypeSelect,
			ObjectType: PropertyFieldObjectTypeTemplate,
			TargetType: "",
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("template object type with valid TargetType", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "template field",
			Type:       PropertyFieldTypeSelect,
			ObjectType: PropertyFieldObjectTypeTemplate,
			TargetType: string(PropertyFieldTargetLevelSystem),
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("valid LinkedFieldID", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("invalid LinkedFieldID format", func(t *testing.T) {
		invalidID := "not-a-valid-id"
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &invalidID,
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv1 cannot have protected set", func(t *testing.T) {
		pf := &PropertyField{
			ID:        NewId(),
			GroupID:   NewId(),
			Name:      "test field",
			Type:      PropertyFieldTypeText,
			Protected: true,
			CreateAt:  GetMillis(),
			UpdateAt:  GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("nil LinkedFieldID is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "regular field",
			Type:          PropertyFieldTypeText,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: nil,
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("empty string LinkedFieldID is valid", func(t *testing.T) {
		emptyID := ""
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "regular field",
			Type:          PropertyFieldTypeText,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &emptyID,
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("template field with LinkedFieldID is invalid", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "template field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeTemplate,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		requireInvalidBecause(t, pf.IsValid(), "template fields cannot have a linked field")
	})

	t.Run("linked field with empty masking object is invalid", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			Permissions:   &Permissions{Masking: &Masking{}},
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		requireInvalidBecause(t, pf.IsValid(), "a linked field cannot declare its own masking")
	})

	t.Run("linked field with nil LinkedFieldID and masking is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:          NewId(),
			GroupID:     NewId(),
			Name:        "field",
			Type:        PropertyFieldTypeSelect,
			ObjectType:  PropertyFieldObjectTypeUser,
			TargetType:  string(PropertyFieldTargetLevelSystem),
			Permissions: &Permissions{Masking: &Masking{}},
			CreateAt:    GetMillis(),
			UpdateAt:    GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("linked field with empty string LinkedFieldID and masking is valid", func(t *testing.T) {
		emptyID := ""
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &emptyID,
			Permissions:   &Permissions{Masking: &Masking{}},
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("linked field with nil masking is valid", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			CreateAt:      GetMillis(),
			UpdateAt:      GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("linked field with an option.read grant is invalid", func(t *testing.T) {
		grants := []Grant{
			{Identity: Identity{Type: PropertyOwnerTypePlugin, ID: "*"}, Allow: []string{PropertyActionOptionRead}},
			{Identity: Identity{Type: PropertyOwnerTypePlugin, ID: NewId()}, Allow: []string{PropertyActionOptionRead}},
			{Identity: Identity{Type: PropertyOwnerTypeService, ID: NewId()}, Allow: []string{PropertyActionOptionRead}},
			{Identity: Identity{Type: PropertyOwnerTypeRole, ID: "system_admin"}, Allow: []string{PropertyActionOptionRead}},
			{Identity: Identity{Type: PropertyOwnerTypeUser, ID: NewId()}, Allow: []string{PropertyActionOptionRead}},
		}
		for _, grant := range grants {
			linkedID := NewId()
			pf := &PropertyField{
				ID:            NewId(),
				GroupID:       NewId(),
				Name:          "linked field",
				Type:          PropertyFieldTypeSelect,
				ObjectType:    PropertyFieldObjectTypeUser,
				TargetType:    string(PropertyFieldTargetLevelSystem),
				LinkedFieldID: &linkedID,
				Permissions:   &Permissions{Grants: []Grant{grant}},
				CreateAt:      GetMillis(),
				UpdateAt:      GetMillis(),
			}
			requireInvalidBecause(t, pf.IsValid(), "a linked field cannot grant option.read")
		}
	})

	t.Run("linked field with an option.read grant behind a valid one is invalid", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			Permissions: &Permissions{Grants: []Grant{
				{Identity: Identity{Type: PropertyOwnerTypePlugin, ID: "*"}, Allow: []string{PropertyActionValueRead}},
				{Identity: Identity{Type: PropertyOwnerTypeUser, ID: NewId()}, Allow: []string{PropertyActionOptionRead}},
			}},
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		requireInvalidBecause(t, pf.IsValid(), "grant 1: a linked field cannot grant option.read")
	})

	t.Run("linked field with a wildcard grant over other actions is valid", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			Permissions: &Permissions{Grants: []Grant{
				{Identity: Identity{Type: PropertyOwnerTypePlugin, ID: "*"}, Allow: []string{PropertyActionValueRead, PropertyActionValueWrite}},
			}},
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("linked field with grants over the other four actions is valid", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			ID:            NewId(),
			GroupID:       NewId(),
			Name:          "linked field",
			Type:          PropertyFieldTypeSelect,
			ObjectType:    PropertyFieldObjectTypeUser,
			TargetType:    string(PropertyFieldTargetLevelSystem),
			LinkedFieldID: &linkedID,
			Permissions: &Permissions{Grants: []Grant{
				{Identity: Identity{Type: PropertyOwnerTypeUser, ID: NewId()}, Allow: []string{PropertyActionFieldWrite, PropertyActionOptionWrite, PropertyActionValueRead, PropertyActionValueWrite}},
			}},
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("unlinked field with an option.read grant is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "field",
			Type:       PropertyFieldTypeSelect,
			ObjectType: PropertyFieldObjectTypeUser,
			TargetType: string(PropertyFieldTargetLevelSystem),
			Permissions: &Permissions{Grants: []Grant{
				{Identity: Identity{Type: PropertyOwnerTypeUser, ID: NewId()}, Allow: []string{PropertyActionOptionRead}},
			}},
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("template with an option.read grant is valid", func(t *testing.T) {
		pf := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "template field",
			Type:       PropertyFieldTypeSelect,
			ObjectType: PropertyFieldObjectTypeTemplate,
			TargetType: string(PropertyFieldTargetLevelSystem),
			Permissions: &Permissions{Grants: []Grant{
				{Identity: Identity{Type: PropertyOwnerTypeUser, ID: NewId()}, Allow: []string{PropertyActionOptionRead}},
			}},
			CreateAt: GetMillis(),
			UpdateAt: GetMillis(),
		}
		require.NoError(t, pf.IsValid())
	})

	t.Run("PSAv1 cannot have permission_field set", func(t *testing.T) {
		pf := &PropertyField{
			ID:              NewId(),
			GroupID:         NewId(),
			Name:            "test field",
			Type:            PropertyFieldTypeText,
			PermissionField: new(PermissionLevelMember),
			CreateAt:        GetMillis(),
			UpdateAt:        GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv1 cannot have permission_values set", func(t *testing.T) {
		pf := &PropertyField{
			ID:               NewId(),
			GroupID:          NewId(),
			Name:             "test field",
			Type:             PropertyFieldTypeText,
			PermissionValues: new(PermissionLevelMember),
			CreateAt:         GetMillis(),
			UpdateAt:         GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("PSAv1 cannot have permission_options set", func(t *testing.T) {
		pf := &PropertyField{
			ID:                NewId(),
			GroupID:           NewId(),
			Name:              "test field",
			Type:              PropertyFieldTypeText,
			PermissionOptions: new(PermissionLevelMember),
			CreateAt:          GetMillis(),
			UpdateAt:          GetMillis(),
		}
		require.Error(t, pf.IsValid())
	})

	t.Run("protected field validation", func(t *testing.T) {
		baseField := func() *PropertyField {
			return &PropertyField{
				ID:         NewId(),
				GroupID:    NewId(),
				Name:       "test field",
				Type:       PropertyFieldTypeText,
				TargetType: string(PropertyFieldTargetLevelSystem),
				ObjectType: "post",
				CreateAt:   GetMillis(),
				UpdateAt:   GetMillis(),
			}
		}

		t.Run("non-protected field without permissions is valid", func(t *testing.T) {
			pf := baseField()
			pf.Protected = false
			pf.PermissionField = nil
			require.NoError(t, pf.IsValid())
		})

		t.Run("non-protected field with non-none field permission is valid", func(t *testing.T) {
			for _, level := range []PermissionLevel{PermissionLevelSysadmin, PermissionLevelMember, PermissionLevelAdmin} {
				pf := baseField()
				pf.Protected = false
				pf.PermissionField = new(level)
				pf.PermissionValues = new(PermissionLevelMember)
				pf.PermissionOptions = new(PermissionLevelMember)
				require.NoError(t, pf.IsValid(), "should be valid with field permission %s", level)
			}
		})

		t.Run("non-protected field with field=none is invalid", func(t *testing.T) {
			pf := baseField()
			pf.Protected = false
			pf.PermissionField = new(PermissionLevelNone)
			pf.PermissionValues = new(PermissionLevelMember)
			pf.PermissionOptions = new(PermissionLevelMember)
			require.Error(t, pf.IsValid())
		})

		t.Run("protected field with field=none is valid", func(t *testing.T) {
			pf := baseField()
			pf.Protected = true
			pf.PermissionField = new(PermissionLevelNone)
			pf.PermissionValues = new(PermissionLevelMember)
			pf.PermissionOptions = new(PermissionLevelSysadmin)
			require.NoError(t, pf.IsValid())
		})

		t.Run("protected field with nil permissions is invalid", func(t *testing.T) {
			pf := baseField()
			pf.Protected = true
			pf.PermissionField = nil
			require.Error(t, pf.IsValid())
		})

		t.Run("protected field with non-none field permission is invalid", func(t *testing.T) {
			for _, level := range []PermissionLevel{PermissionLevelSysadmin, PermissionLevelMember, PermissionLevelAdmin} {
				pf := baseField()
				pf.Protected = true
				pf.PermissionField = new(level)
				pf.PermissionValues = new(PermissionLevelMember)
				pf.PermissionOptions = new(PermissionLevelMember)
				require.Error(t, pf.IsValid(), "should be invalid with field permission %s", level)
			}
		})

		t.Run("invalid permission_field value is rejected", func(t *testing.T) {
			pf := baseField()
			pf.PermissionField = new(PermissionLevel("bogus"))
			require.Error(t, pf.IsValid())
		})

		t.Run("invalid permission_values value is rejected", func(t *testing.T) {
			pf := baseField()
			pf.PermissionField = new(PermissionLevelMember)
			pf.PermissionValues = new(PermissionLevel("bogus"))
			require.Error(t, pf.IsValid())
		})

		t.Run("invalid permission_options value is rejected", func(t *testing.T) {
			pf := baseField()
			pf.PermissionField = new(PermissionLevelMember)
			pf.PermissionValues = new(PermissionLevelMember)
			pf.PermissionOptions = new(PermissionLevel("bogus"))
			require.Error(t, pf.IsValid())
		})
	})

	t.Run("admin permission level", func(t *testing.T) {
		baseField := func(target PropertyFieldTargetLevel) *PropertyField {
			pf := &PropertyField{
				ID:         NewId(),
				GroupID:    NewId(),
				Name:       "test field",
				Type:       PropertyFieldTypeText,
				ObjectType: PropertyFieldObjectTypePost,
				TargetType: string(target),
				CreateAt:   GetMillis(),
				UpdateAt:   GetMillis(),
			}
			if target != PropertyFieldTargetLevelSystem {
				pf.TargetID = NewId()
			}
			return pf
		}

		for _, target := range []PropertyFieldTargetLevel{
			PropertyFieldTargetLevelSystem,
			PropertyFieldTargetLevelTeam,
			PropertyFieldTargetLevelChannel,
		} {
			t.Run("admin is valid on "+string(target)+" target", func(t *testing.T) {
				pf := baseField(target)
				pf.PermissionField = new(PermissionLevelAdmin)
				pf.PermissionValues = new(PermissionLevelAdmin)
				pf.PermissionOptions = new(PermissionLevelAdmin)
				require.NoError(t, pf.IsValid())
			})
		}

		t.Run("PSAv1 field rejects admin permission level", func(t *testing.T) {
			pf := baseField(PropertyFieldTargetLevelChannel)
			pf.ObjectType = ""
			pf.PermissionField = new(PermissionLevelAdmin)
			require.Error(t, pf.IsValid())
		})
	})

	t.Run("graph options", func(t *testing.T) {
		graphField := func(options ...any) *PropertyField {
			return &PropertyField{
				ID:         NewId(),
				GroupID:    NewId(),
				Name:       "programs",
				Type:       PropertyFieldTypeGraph,
				ObjectType: PropertyFieldObjectTypeTemplate,
				TargetType: string(PropertyFieldTargetLevelSystem),
				CreateAt:   GetMillis(),
				UpdateAt:   GetMillis(),
				Attrs:      StringInterface{PropertyFieldAttributeOptions: options},
			}
		}

		t.Run("graph is an accepted type", func(t *testing.T) {
			pf := graphField(map[string]any{"id": NewId(), "name": "Air Program"})
			require.NoError(t, pf.IsValid())
		})

		t.Run("no options at all is valid", func(t *testing.T) {
			pf := graphField()
			pf.Attrs = nil
			require.NoError(t, pf.IsValid())
		})

		t.Run("rejects an option carrying a rank", func(t *testing.T) {
			pf := graphField(
				map[string]any{"id": NewId(), "name": "Air Program"},
				map[string]any{"id": NewId(), "name": "Fighter Jet Program", "rank": 2},
			)
			err := pf.IsValid()
			require.Error(t, err)

			var appErr *AppError
			require.ErrorAs(t, err, &appErr)
			// The offending option's position is reported, so a caller sending a
			// long list knows which entry to fix.
			require.Equal(t, "attrs.options[1].rank", appErr.params["FieldName"])
		})

		t.Run("a null rank is treated as absent", func(t *testing.T) {
			pf := graphField(map[string]any{"id": NewId(), "name": "Air Program", "rank": nil})
			require.NoError(t, pf.IsValid())
		})

		t.Run("rejects a rank whatever shape it arrives in", func(t *testing.T) {
			for _, rank := range []any{1, int64(1), 1.0, "1"} {
				pf := graphField(map[string]any{"id": NewId(), "name": "Air Program", "rank": rank})
				require.Error(t, pf.IsValid(), "rank %#v should be rejected", rank)
			}
		})

		t.Run("other option-bearing types keep their ranks", func(t *testing.T) {
			pf := graphField(map[string]any{"id": NewId(), "name": "LOW", "rank": 1})
			pf.Type = PropertyFieldTypeRank
			require.NoError(t, pf.IsValid())
		})

		t.Run("a field may carry as many options as the limit and no more", func(t *testing.T) {
			// The options themselves do not matter here, only how many there are:
			// what bounds a hierarchy is the number of options in it.
			pf := graphField(make([]any, PropertyGraphMaxOptions)...)
			require.NoError(t, pf.IsValid())

			pf = graphField(make([]any, PropertyGraphMaxOptions+1)...)
			err := pf.IsValid()
			require.Error(t, err)

			var appErr *AppError
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, "attrs.options", appErr.params["FieldName"])

			// A type whose options are a flat list has no such limit: its options are
			// bounded by the response size rules alone.
			pf.Type = PropertyFieldTypeMultiselect
			require.NoError(t, pf.IsValid())
		})

		t.Run("rejects two options answering to one name", func(t *testing.T) {
			pf := graphField(
				map[string]any{"id": NewId(), "name": "Air Program"},
				map[string]any{"id": NewId(), "name": "F-18 Program"},
				map[string]any{"id": NewId(), "name": "F-18 Program"},
			)
			err := pf.IsValid()
			require.Error(t, err)

			var appErr *AppError
			require.ErrorAs(t, err, &appErr)
			// The second of the two is reported, not the first: the first is the one
			// the name already belonged to.
			require.Equal(t, "attrs.options[2].name", appErr.params["FieldName"])
			require.Contains(t, appErr.params["Reason"], `"F-18 Program"`)
		})

		t.Run("options with no name are not two answers to one name", func(t *testing.T) {
			pf := graphField(
				map[string]any{"id": NewId()},
				map[string]any{"id": NewId(), "name": ""},
				map[string]any{"id": NewId(), "name": "Air Program"},
			)
			require.NoError(t, pf.IsValid())
		})

		t.Run("a type whose options form no hierarchy keeps its repeated names", func(t *testing.T) {
			// A field already holding two options of one name has to stay
			// writable for the name to be fixable.
			pf := graphField(
				map[string]any{"id": NewId(), "name": "Air Program"},
				map[string]any{"id": NewId(), "name": "Air Program"},
			)
			pf.Type = PropertyFieldTypeMultiselect
			require.NoError(t, pf.IsValid())
		})
	})

	t.Run("creator permission level", func(t *testing.T) {
		baseField := func(objectType string) *PropertyField {
			return &PropertyField{
				ID:         NewId(),
				GroupID:    NewId(),
				Name:       "test field",
				Type:       PropertyFieldTypeText,
				ObjectType: objectType,
				TargetType: string(PropertyFieldTargetLevelChannel),
				TargetID:   NewId(),
				CreateAt:   GetMillis(),
				UpdateAt:   GetMillis(),
			}
		}

		// requireRejectedForSlot asserts IsValid rejected the field over the
		// creator level and named the offending slot. Checking the name matters:
		// a rule that always reported permission_field would pass a bare
		// require.Error.
		requireRejectedForSlot := func(t *testing.T, pf *PropertyField, slotName string) {
			t.Helper()

			err := pf.IsValid()
			require.Error(t, err)

			appErr, ok := err.(*AppError)
			require.True(t, ok)
			require.Equal(t, slotName, appErr.params["FieldName"])
			require.Contains(t, appErr.params["Reason"].(string), "creator")
		}

		for _, objectType := range []string{PropertyFieldObjectTypePost, PropertyFieldObjectTypeChannel} {
			t.Run("valid on "+objectType+" object type", func(t *testing.T) {
				t.Run("permission_field", func(t *testing.T) {
					pf := baseField(objectType)
					pf.PermissionField = new(PermissionLevelCreator)
					require.NoError(t, pf.IsValid())
				})

				t.Run("permission_values", func(t *testing.T) {
					pf := baseField(objectType)
					pf.PermissionValues = new(PermissionLevelCreator)
					require.NoError(t, pf.IsValid())
				})

				t.Run("permission_options", func(t *testing.T) {
					pf := baseField(objectType)
					pf.PermissionOptions = new(PermissionLevelCreator)
					require.NoError(t, pf.IsValid())
				})
			})
		}

		// user/session/template have no entity creator, so creator is rejected
		// rather than silently aliased to admin. (system is canonicalized to
		// sysadmin before validation — see TestCanonicalizeSystemObjectField.)
		for _, objectType := range []string{
			PropertyFieldObjectTypeUser,
			PropertyFieldObjectTypeSession,
			PropertyFieldObjectTypeTemplate,
		} {
			t.Run("rejected on "+objectType+" object type", func(t *testing.T) {
				t.Run("permission_field", func(t *testing.T) {
					pf := baseField(objectType)
					pf.PermissionField = new(PermissionLevelCreator)
					requireRejectedForSlot(t, pf, "permission_field")
				})

				t.Run("permission_values", func(t *testing.T) {
					pf := baseField(objectType)
					pf.PermissionValues = new(PermissionLevelCreator)
					requireRejectedForSlot(t, pf, "permission_values")
				})

				t.Run("permission_options", func(t *testing.T) {
					pf := baseField(objectType)
					pf.PermissionOptions = new(PermissionLevelCreator)
					requireRejectedForSlot(t, pf, "permission_options")
				})
			})
		}

		t.Run("protected field rejects creator on the protected rule, not the creator rule", func(t *testing.T) {
			// Protected fields must have permission_field=none, and that check
			// must win: otherwise the operator gets a confusing message about
			// object types when the real problem is the protected flag.
			pf := baseField(PropertyFieldObjectTypePost)
			pf.Protected = true
			pf.PermissionField = new(PermissionLevelCreator)

			err := pf.IsValid()
			require.Error(t, err)
			appErr, ok := err.(*AppError)
			require.True(t, ok)
			require.Equal(t, "permission_field", appErr.params["FieldName"])
			require.Contains(t, appErr.params["Reason"].(string), "none")
		})

		t.Run("unknown level is reported as an invalid level, not a creator problem", func(t *testing.T) {
			// The membership check must run before the creator object-type
			// check, so a typo'd level gets the generic message.
			pf := baseField(PropertyFieldObjectTypeUser)
			pf.PermissionValues = new(PermissionLevel("owner"))

			err := pf.IsValid()
			require.Error(t, err)
			appErr, ok := err.(*AppError)
			require.True(t, ok)
			require.Equal(t, "invalid permission level", appErr.params["Reason"])
		})
	})
}

// requireInvalidBecause requires err to be the IsValid error carrying reason,
// so a test of one rule can't pass on another rule's rejection.
func requireInvalidBecause(t *testing.T, err error, reason string) {
	t.Helper()
	var appErr *AppError
	require.ErrorAs(t, err, &appErr)
	require.Contains(t, appErr.params["Reason"], reason)
}

func TestPropertyFieldPatch_IsValid(t *testing.T) {
	t.Run("valid patch", func(t *testing.T) {
		patch := &PropertyFieldPatch{
			Name: new("test field"),
			Type: new(PropertyFieldTypeText),
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("empty name", func(t *testing.T) {
		patch := &PropertyFieldPatch{
			Name: new(""),
			Type: new(PropertyFieldTypeText),
		}
		require.Error(t, patch.IsValid())
	})

	t.Run("invalid type", func(t *testing.T) {
		invalidType := PropertyFieldType("invalid")
		patch := &PropertyFieldPatch{
			Name: new("test field"),
			Type: &invalidType,
		}
		require.Error(t, patch.IsValid())
	})

	t.Run("nil values are valid", func(t *testing.T) {
		patch := &PropertyFieldPatch{
			Name: nil,
			Type: nil,
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("graph is an accepted type", func(t *testing.T) {
		patch := &PropertyFieldPatch{
			Name: new("programs"),
			Type: new(PropertyFieldTypeGraph),
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("number and checkbox are accepted types", func(t *testing.T) {
		for _, fieldType := range []PropertyFieldType{PropertyFieldTypeNumber, PropertyFieldTypeCheckbox} {
			patch := &PropertyFieldPatch{Type: new(fieldType)}
			require.NoError(t, patch.IsValid(), "type %q", fieldType)
		}
	})

	t.Run("Name exceeds maximum length", func(t *testing.T) {
		longName := strings.Repeat("a", PropertyFieldNameMaxRunes+1)
		patch := &PropertyFieldPatch{
			Name: &longName,
		}
		require.Error(t, patch.IsValid())
	})

	t.Run("TargetType exceeds maximum length", func(t *testing.T) {
		longTargetType := strings.Repeat("a", PropertyFieldTargetTypeMaxRunes+1)
		patch := &PropertyFieldPatch{
			TargetType: &longTargetType,
		}
		require.Error(t, patch.IsValid())
	})

	t.Run("TargetID exceeds maximum length", func(t *testing.T) {
		longTargetID := strings.Repeat("a", PropertyFieldTargetIDMaxRunes+1)
		patch := &PropertyFieldPatch{
			TargetID: &longTargetID,
		}
		require.Error(t, patch.IsValid())
	})

	t.Run("Name at maximum length is valid", func(t *testing.T) {
		maxLengthName := strings.Repeat("a", PropertyFieldNameMaxRunes)
		patch := &PropertyFieldPatch{
			Name: &maxLengthName,
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("TargetID at maximum length is valid", func(t *testing.T) {
		maxLengthTargetID := strings.Repeat("a", PropertyFieldTargetIDMaxRunes)
		patch := &PropertyFieldPatch{
			TargetID: &maxLengthTargetID,
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("empty TargetType is valid", func(t *testing.T) {
		emptyTargetType := ""
		patch := &PropertyFieldPatch{
			TargetType: &emptyTargetType,
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("custom TargetType is valid", func(t *testing.T) {
		customTargetType := "custom_value"
		patch := &PropertyFieldPatch{
			TargetType: &customTargetType,
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("enum TargetType is valid", func(t *testing.T) {
		targetType := string(PropertyFieldTargetLevelSystem)
		patch := &PropertyFieldPatch{
			TargetType: &targetType,
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("valid PermissionValues level", func(t *testing.T) {
		patch := &PropertyFieldPatch{
			PermissionValues: new(PermissionLevelMember),
		}
		require.NoError(t, patch.IsValid())
	})

	t.Run("invalid PermissionValues level", func(t *testing.T) {
		invalidLevel := PermissionLevel("invalid")
		patch := &PropertyFieldPatch{
			PermissionValues: &invalidLevel,
		}
		require.Error(t, patch.IsValid())
	})

	t.Run("nil PermissionValues is valid", func(t *testing.T) {
		patch := &PropertyFieldPatch{}
		require.NoError(t, patch.IsValid())
	})
}

func TestPropertyFieldPatch_PermissionsDecode(t *testing.T) {
	t.Run("absent permissions key leaves the field nil", func(t *testing.T) {
		var patch PropertyFieldPatch
		require.NoError(t, json.Unmarshal([]byte(`{"name":"test field"}`), &patch))
		assert.Nil(t, patch.Permissions)
	})

	t.Run("empty permissions object gives a non-nil patch with all raw keys nil", func(t *testing.T) {
		var patch PropertyFieldPatch
		require.NoError(t, json.Unmarshal([]byte(`{"permissions":{}}`), &patch))
		require.NotNil(t, patch.Permissions)
		assert.Nil(t, patch.Permissions.Restrictions)
		assert.Nil(t, patch.Permissions.Grants)
		assert.Nil(t, patch.Permissions.Masking)
	})

	t.Run("permissions with an explicit null masking key clears it", func(t *testing.T) {
		var patch PropertyFieldPatch
		require.NoError(t, json.Unmarshal([]byte(`{"permissions":{"masking":null}}`), &patch))
		require.NotNil(t, patch.Permissions)
		require.NotNil(t, patch.Permissions.Masking)
		assert.Equal(t, "null", string(patch.Permissions.Masking))
	})
}

func TestPropertyField_Patch(t *testing.T) {
	t.Run("replace mode patches all fields", func(t *testing.T) {
		pf := &PropertyField{
			Name:       "original name",
			Type:       PropertyFieldTypeText,
			TargetID:   "original_target",
			TargetType: "original_type",
		}

		patch := &PropertyFieldPatch{
			Name:       new("new name"),
			Type:       new(PropertyFieldTypeSelect),
			TargetID:   new("new_target"),
			TargetType: new("new_type"),
			Attrs:      &StringInterface{"key": "value"},
		}

		pf.Patch(patch, false)

		assert.Equal(t, "new name", pf.Name)
		assert.Equal(t, PropertyFieldTypeSelect, pf.Type)
		assert.Equal(t, "new_target", pf.TargetID)
		assert.Equal(t, "new_type", pf.TargetType)
		assert.EqualValues(t, StringInterface{"key": "value"}, pf.Attrs)
	})

	t.Run("patches only specified fields", func(t *testing.T) {
		pf := &PropertyField{
			Name:       "original name",
			Type:       PropertyFieldTypeText,
			TargetID:   "original_target",
			TargetType: "original_type",
		}

		patch := &PropertyFieldPatch{
			Name: new("new name"),
		}

		pf.Patch(patch, false)

		assert.Equal(t, "new name", pf.Name)
		assert.Equal(t, PropertyFieldTypeText, pf.Type)
		assert.Equal(t, "original_target", pf.TargetID)
		assert.Equal(t, "original_type", pf.TargetType)
	})

	t.Run("replace mode replaces attrs entirely", func(t *testing.T) {
		pf := &PropertyField{
			Name:  "test",
			Type:  PropertyFieldTypeSelect,
			Attrs: StringInterface{"subtype": "color", "options": []any{"red", "blue"}},
		}

		patch := &PropertyFieldPatch{
			Attrs: &StringInterface{"options": []any{"green"}},
		}

		pf.Patch(patch, false)

		assert.Equal(t, StringInterface{"options": []any{"green"}}, pf.Attrs)
		assert.Nil(t, pf.Attrs["subtype"])
	})

	t.Run("merge preserves existing keys when patching a subset", func(t *testing.T) {
		pf := &PropertyField{
			Name:  "test",
			Type:  PropertyFieldTypeSelect,
			Attrs: StringInterface{"subtype": "color", "options": []any{"red", "blue"}},
		}

		patch := &PropertyFieldPatch{
			Attrs: &StringInterface{"options": []any{"green"}},
		}

		pf.Patch(patch, true)

		assert.Equal(t, "color", pf.Attrs["subtype"])
		assert.EqualValues(t, []any{"green"}, pf.Attrs["options"])
	})

	t.Run("merge with nil value deletes a key", func(t *testing.T) {
		pf := &PropertyField{
			Name:  "test",
			Type:  PropertyFieldTypeSelect,
			Attrs: StringInterface{"subtype": "color", "options": []any{"red"}},
		}

		patch := &PropertyFieldPatch{
			Attrs: &StringInterface{"subtype": nil},
		}

		pf.Patch(patch, true)

		_, exists := pf.Attrs["subtype"]
		assert.False(t, exists)
		assert.EqualValues(t, []any{"red"}, pf.Attrs["options"])
	})

	t.Run("merge on nil existing attrs initializes the map", func(t *testing.T) {
		pf := &PropertyField{
			Name: "test",
			Type: PropertyFieldTypeText,
		}

		patch := &PropertyFieldPatch{
			Attrs: &StringInterface{"key": "value"},
		}

		pf.Patch(patch, true)

		assert.Equal(t, StringInterface{"key": "value"}, pf.Attrs)
	})

	t.Run("merge on nil existing attrs with a nil key in the patch doesn't store the nil key", func(t *testing.T) {
		pf := &PropertyField{
			Name: "test",
			Type: PropertyFieldTypeText,
		}

		patch := &PropertyFieldPatch{
			Attrs: &StringInterface{"keep": "value", "remove": nil},
		}

		pf.Patch(patch, true)

		assert.Equal(t, "value", pf.Attrs["keep"])
		_, exists := pf.Attrs["remove"]
		assert.False(t, exists)
		assert.Len(t, pf.Attrs, 1)
	})

	t.Run("patch with empty LinkedFieldID clears the link", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			Name:          "test",
			Type:          PropertyFieldTypeSelect,
			LinkedFieldID: &linkedID,
		}

		emptyStr := ""
		patch := &PropertyFieldPatch{
			LinkedFieldID: &emptyStr,
		}

		pf.Patch(patch, false)

		assert.Nil(t, pf.LinkedFieldID)
	})

	t.Run("patch with nil LinkedFieldID does not change the link", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			Name:          "test",
			Type:          PropertyFieldTypeSelect,
			LinkedFieldID: &linkedID,
		}

		patch := &PropertyFieldPatch{
			LinkedFieldID: nil,
		}

		pf.Patch(patch, false)

		require.NotNil(t, pf.LinkedFieldID)
		assert.Equal(t, linkedID, *pf.LinkedFieldID)
	})

	t.Run("patch with same LinkedFieldID is a no-op", func(t *testing.T) {
		linkedID := NewId()
		pf := &PropertyField{
			Name:          "test",
			Type:          PropertyFieldTypeSelect,
			LinkedFieldID: &linkedID,
		}

		patch := &PropertyFieldPatch{
			LinkedFieldID: &linkedID,
		}

		pf.Patch(patch, false)

		require.NotNil(t, pf.LinkedFieldID)
		assert.Equal(t, linkedID, *pf.LinkedFieldID)
	})

	t.Run("patch with PermissionValues updates it", func(t *testing.T) {
		pf := &PropertyField{
			Name:             "test",
			Type:             PropertyFieldTypeText,
			PermissionValues: new(PermissionLevelSysadmin),
		}

		patch := &PropertyFieldPatch{
			PermissionValues: new(PermissionLevelMember),
		}

		pf.Patch(patch, false)

		require.NotNil(t, pf.PermissionValues)
		assert.Equal(t, PermissionLevelMember, *pf.PermissionValues)
	})

	t.Run("patch with nil PermissionValues does not change it", func(t *testing.T) {
		pf := &PropertyField{
			Name:             "test",
			Type:             PropertyFieldTypeText,
			PermissionValues: new(PermissionLevelSysadmin),
		}

		patch := &PropertyFieldPatch{
			Name: new("renamed"),
		}

		pf.Patch(patch, false)

		require.NotNil(t, pf.PermissionValues)
		assert.Equal(t, PermissionLevelSysadmin, *pf.PermissionValues)
	})
}

func TestPropertyField_IsPSAv1(t *testing.T) {
	t.Run("basic ObjectType tests", func(t *testing.T) {
		testCases := []struct {
			name       string
			objectType string
			want       bool
		}{
			{
				name:       "returns true for empty ObjectType (PSAv1 legacy schema)",
				objectType: "",
				want:       true,
			},
			{
				name:       "returns false for post ObjectType (PSAv2 typed schema)",
				objectType: "post",
				want:       false,
			},
			{
				name:       "returns false for user ObjectType",
				objectType: "user",
				want:       false,
			},
			{
				name:       "returns false for channel ObjectType",
				objectType: "channel",
				want:       false,
			},
			{
				name:       "returns false for team ObjectType",
				objectType: "team",
				want:       false,
			},
			{
				name:       "returns false for board ObjectType",
				objectType: "board",
				want:       false,
			},
			{
				name:       "returns false for card ObjectType",
				objectType: "card",
				want:       false,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				pf := &PropertyField{
					ObjectType: tc.objectType,
				}
				assert.Equal(t, tc.want, pf.IsPSAv1(), "Expected IsPSAv1() to return %v for ObjectType=%q", tc.want, tc.objectType)
			})
		}
	})

	t.Run("returns true for zero-value PropertyField", func(t *testing.T) {
		pf := &PropertyField{}
		assert.True(t, pf.IsPSAv1(), "Zero-value PropertyField should be treated as PSAv1")
	})

	t.Run("works correctly when used with other fields set", func(t *testing.T) {
		// PSAv1 field with all other fields populated
		psav1Field := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "Legacy Field",
			Type:       PropertyFieldTypeText,
			TargetID:   NewId(),
			TargetType: "channel",
			ObjectType: "", // PSAv1
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		assert.True(t, psav1Field.IsPSAv1())

		// PSAv2 field with all other fields populated
		psav2Field := &PropertyField{
			ID:         NewId(),
			GroupID:    NewId(),
			Name:       "Modern Field",
			Type:       PropertyFieldTypeText,
			TargetID:   NewId(),
			TargetType: "channel",
			ObjectType: "post", // PSAv2
			CreateAt:   GetMillis(),
			UpdateAt:   GetMillis(),
		}
		assert.False(t, psav2Field.IsPSAv1())
	})
}

func TestPropertyFieldSearchCursor_IsValid(t *testing.T) {
	t.Run("empty cursor is valid", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{}
		assert.NoError(t, cursor.IsValid())
	})

	t.Run("valid cursor", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: NewId(),
			CreateAt:        GetMillis(),
		}
		assert.NoError(t, cursor.IsValid())
	})

	t.Run("invalid PropertyFieldID", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: "invalid",
			CreateAt:        GetMillis(),
		}
		assert.Error(t, cursor.IsValid())
	})

	t.Run("zero CreateAt", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: NewId(),
			CreateAt:        0,
		}
		assert.Error(t, cursor.IsValid())
	})

	t.Run("negative CreateAt", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: NewId(),
			CreateAt:        -1,
		}
		assert.Error(t, cursor.IsValid())
	})

	t.Run("valid cursor with UpdateAt only", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: NewId(),
			UpdateAt:        GetMillis(),
		}
		assert.NoError(t, cursor.IsValid())
	})

	t.Run("both CreateAt and UpdateAt set is invalid", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: NewId(),
			CreateAt:        1,
			UpdateAt:        1,
		}
		err := cursor.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exactly one")
	})

	t.Run("invalid PropertyFieldID with UpdateAt set", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: "invalid",
			UpdateAt:        GetMillis(),
		}
		assert.Error(t, cursor.IsValid())
	})

	t.Run("ID set but neither CreateAt nor UpdateAt is invalid", func(t *testing.T) {
		// The cursor is non-empty but cannot be paginated against either
		// ordering — IsValid must reject it rather than fall through to a
		// silent miss in the store.
		cursor := PropertyFieldSearchCursor{
			PropertyFieldID: NewId(),
		}
		err := cursor.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exactly one")
	})

	t.Run("IsEmpty returns true when UpdateAt is also zero", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{}
		assert.True(t, cursor.IsEmpty())
	})

	t.Run("IsEmpty returns false when UpdateAt is set", func(t *testing.T) {
		cursor := PropertyFieldSearchCursor{UpdateAt: 1}
		assert.False(t, cursor.IsEmpty())
	})
}

func TestPropertyFieldSearchOpts_IsValid(t *testing.T) {
	validID := NewId()

	t.Run("zero-value opts is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("ObjectType alone is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{ObjectType: PropertyFieldObjectTypeChannel}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("ObjectTypes alone is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{ObjectTypes: []string{PropertyFieldObjectTypeChannel, PropertyFieldObjectTypeSystem}}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("ObjectType and ObjectTypes both set is invalid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			ObjectType:  PropertyFieldObjectTypeChannel,
			ObjectTypes: []string{PropertyFieldObjectTypeChannel},
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "mutually exclusive")
	})

	t.Run("ObjectTypes containing an invalid value mentions that value", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			ObjectTypes: []string{PropertyFieldObjectTypeChannel, "garbage"},
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "garbage")
	})

	t.Run("legacy ObjectType containing an invalid value is rejected", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{ObjectType: "garbage"}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "garbage")
	})

	t.Run("ChannelID combined with TargetType is invalid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			ChannelID:  validID,
			TeamID:     NewId(),
			TargetType: "channel",
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "channel_id/team_id")
	})

	t.Run("TeamID combined with TargetIDs is invalid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			TeamID:    NewId(),
			TargetIDs: []string{NewId()},
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "channel_id/team_id")
	})

	t.Run("ChannelID without TeamID is valid (DM/GM scope)", func(t *testing.T) {
		// DM/GM channels have no parent team. IsValid must not reject
		// them; the store layer handles the system → channel hierarchy
		// when TeamID is empty.
		opts := PropertyFieldSearchOpts{ChannelID: NewId()}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("TeamID alone is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{TeamID: NewId()}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("ChannelID + TeamID is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{ChannelID: NewId(), TeamID: NewId()}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("TargetType + TargetIDs is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			TargetType: string(PropertyFieldTargetLevelChannel),
			TargetIDs:  []string{NewId(), NewId()},
		}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("SinceUpdateAt negative is valid (treated as no filter)", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{SinceUpdateAt: -1}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("SinceUpdateAt zero is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{SinceUpdateAt: 0}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("SinceUpdateAt positive is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{SinceUpdateAt: 123}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("delegates to Cursor.IsValid - invalid cursor surfaces", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			Cursor: PropertyFieldSearchCursor{
				PropertyFieldID: NewId(),
				CreateAt:        1,
				UpdateAt:        1,
			},
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exactly one")
	})

	t.Run("delegates to Cursor.IsValid - empty cursor is fine", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			TeamID: NewId(),
			Cursor: PropertyFieldSearchCursor{},
		}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("cursor key must match active ordering: delta mode requires UpdateAt", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			SinceUpdateAt: 100,
			Cursor: PropertyFieldSearchCursor{
				PropertyFieldID: validID,
				CreateAt:        1,
			},
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cursor_update_at")
	})

	t.Run("cursor key must match active ordering: directory mode requires CreateAt", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			Cursor: PropertyFieldSearchCursor{
				PropertyFieldID: validID,
				UpdateAt:        1,
			},
		}
		err := opts.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cursor_create_at")
	})

	t.Run("cursor key match: delta + UpdateAt is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			SinceUpdateAt: 100,
			Cursor: PropertyFieldSearchCursor{
				PropertyFieldID: validID,
				UpdateAt:        50,
			},
		}
		assert.NoError(t, opts.IsValid())
	})

	t.Run("cursor key match: directory + CreateAt is valid", func(t *testing.T) {
		opts := PropertyFieldSearchOpts{
			Cursor: PropertyFieldSearchCursor{
				PropertyFieldID: validID,
				CreateAt:        50,
			},
		}
		assert.NoError(t, opts.IsValid())
	})
}

func TestPluginPropertyOption(t *testing.T) {
	t.Run("NewPluginPropertyOption", func(t *testing.T) {
		id := NewId()
		option := NewPluginPropertyOption(id, "test-name")

		assert.Equal(t, id, option.GetID())
		assert.Equal(t, "test-name", option.GetName())
		assert.NoError(t, option.IsValid())
	})

	t.Run("SetID", func(t *testing.T) {
		option := &PluginPropertyOption{}
		newId := NewId()
		option.SetID(newId)

		assert.Equal(t, newId, option.GetID())
	})

	t.Run("GetValue and SetValue", func(t *testing.T) {
		option := NewPluginPropertyOption(NewId(), "test-name")

		option.SetValue("color", "red")
		option.SetValue("description", "test description")

		assert.Equal(t, "red", option.GetValue("color"))
		assert.Equal(t, "test description", option.GetValue("description"))
		assert.Equal(t, "", option.GetValue("nonexistent"))
	})

	t.Run("IsValid", func(t *testing.T) {
		tests := []struct {
			name    string
			option  *PluginPropertyOption
			wantErr bool
		}{
			{
				name:   "valid option",
				option: NewPluginPropertyOption(NewId(), "test-name"),
			},
			{
				name:    "nil data",
				option:  &PluginPropertyOption{},
				wantErr: true,
			},
			{
				name: "empty id",
				option: &PluginPropertyOption{
					Data: map[string]string{"name": "test"},
				},
				wantErr: true,
			},
			{
				name: "empty name",
				option: &PluginPropertyOption{
					Data: map[string]string{"id": NewId()},
				},
				wantErr: true,
			},
			{
				name: "invalid id",
				option: &PluginPropertyOption{
					Data: map[string]string{
						"id":   "invalid-id-format",
						"name": "test",
					},
				},
				wantErr: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := tt.option.IsValid()
				if tt.wantErr {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
				}
			})
		}
	})

	t.Run("PropertyOptions with PluginPropertyOption", func(t *testing.T) {
		options := PropertyOptions[*PluginPropertyOption]{
			NewPluginPropertyOption(NewId(), "Option 1"),
			NewPluginPropertyOption(NewId(), "Option 2"),
		}

		// Add custom data
		options[0].SetValue("color", "blue")
		options[1].SetValue("description", "Second option")

		assert.NoError(t, options.IsValid())
		assert.Equal(t, "blue", options[0].GetValue("color"))
		assert.Equal(t, "Second option", options[1].GetValue("description"))
	})

	t.Run("PropertyField with PluginPropertyOptions", func(t *testing.T) {
		fieldID := NewId()
		groupID := NewId()
		fieldName := "Test Field"
		fieldType := PropertyFieldTypeSelect

		field := &PropertyField{
			ID:      fieldID,
			GroupID: groupID,
			Name:    fieldName,
			Type:    fieldType,
			Attrs:   make(StringInterface),
		}

		options := PropertyOptions[*PluginPropertyOption]{
			NewPluginPropertyOption(NewId(), "Option 1"),
			NewPluginPropertyOption(NewId(), "Option 2"),
		}

		field.Attrs[PropertyFieldAttributeOptions] = options

		// Verify the field properties are set correctly
		assert.Equal(t, fieldID, field.ID)
		assert.Equal(t, groupID, field.GroupID)
		assert.Equal(t, fieldName, field.Name)
		assert.Equal(t, fieldType, field.Type)

		// Test that we can retrieve the options
		if optionsFromField, err := NewPropertyOptionsFromFieldAttrs[*PluginPropertyOption](field.Attrs[PropertyFieldAttributeOptions]); err == nil {
			require.Len(t, optionsFromField, 2)
			assert.Equal(t, "Option 1", optionsFromField[0].GetName())
			assert.Equal(t, "Option 2", optionsFromField[1].GetName())
		} else {
			t.Fatalf("Failed to retrieve options from field: %v", err)
		}
	})

	t.Run("PluginPropertyOption JSON marshaling", func(t *testing.T) {
		opt := NewPluginPropertyOption("test-id", "Test Option")
		opt.SetValue("custom", "custom-value")
		opt.SetValue("color", "blue")

		// Test marshaling - should not wrap in "data"
		data, err := json.Marshal(opt)
		require.NoError(t, err)

		// Parse the JSON to verify structure
		var jsonMap map[string]string
		err = json.Unmarshal(data, &jsonMap)
		require.NoError(t, err)

		// Verify the JSON doesn't have a "data" wrapper
		assert.Equal(t, "test-id", jsonMap["id"])
		assert.Equal(t, "Test Option", jsonMap["name"])
		assert.Equal(t, "custom-value", jsonMap["custom"])
		assert.Equal(t, "blue", jsonMap["color"])

		// Test unmarshaling
		var newOpt PluginPropertyOption
		err = json.Unmarshal(data, &newOpt)
		require.NoError(t, err)

		assert.Equal(t, "test-id", newOpt.GetID())
		assert.Equal(t, "Test Option", newOpt.GetName())
		assert.Equal(t, "custom-value", newOpt.GetValue("custom"))
		assert.Equal(t, "blue", newOpt.GetValue("color"))
	})

	t.Run("PluginPropertyOption slice JSON marshaling", func(t *testing.T) {
		options := PropertyOptions[*PluginPropertyOption]{
			NewPluginPropertyOption("id1", "Option 1"),
			NewPluginPropertyOption("id2", "Option 2"),
		}
		options[0].SetValue("priority", "high")
		options[1].SetValue("priority", "low")

		// Test marshaling
		data, err := json.Marshal(options)
		require.NoError(t, err)

		// Verify the JSON structure doesn't have "data" wrappers
		var jsonArray []map[string]string
		err = json.Unmarshal(data, &jsonArray)
		require.NoError(t, err)
		require.Len(t, jsonArray, 2)

		assert.Equal(t, "id1", jsonArray[0]["id"])
		assert.Equal(t, "Option 1", jsonArray[0]["name"])
		assert.Equal(t, "high", jsonArray[0]["priority"])

		assert.Equal(t, "id2", jsonArray[1]["id"])
		assert.Equal(t, "Option 2", jsonArray[1]["name"])
		assert.Equal(t, "low", jsonArray[1]["priority"])

		// Test unmarshaling
		var newOptions PropertyOptions[*PluginPropertyOption]
		err = json.Unmarshal(data, &newOptions)
		require.NoError(t, err)
		require.Len(t, newOptions, 2)

		assert.Equal(t, "id1", newOptions[0].GetID())
		assert.Equal(t, "Option 1", newOptions[0].GetName())
		assert.Equal(t, "high", newOptions[0].GetValue("priority"))

		assert.Equal(t, "id2", newOptions[1].GetID())
		assert.Equal(t, "Option 2", newOptions[1].GetName())
		assert.Equal(t, "low", newOptions[1].GetValue("priority"))
	})
}

func TestPropertyOptions_IsValid(t *testing.T) {
	t.Run("a repeated option id is refused and named", func(t *testing.T) {
		id := NewId()
		options := PropertyOptions[*PropertyFieldOption]{
			{ID: id, Name: "Option 1"},
			{ID: id, Name: "Option 2"},
		}

		err := options.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), id)
	})

	t.Run("a repeated id is named even when the names also collide", func(t *testing.T) {
		id := NewId()
		options := PropertyOptions[*PropertyFieldOption]{
			{ID: id, Name: "Option"},
			{ID: id, Name: "Option"},
		}

		err := options.IsValid()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate option id")
		assert.Contains(t, err.Error(), id)
	})

	t.Run("distinct ids pass", func(t *testing.T) {
		options := PropertyOptions[*PropertyFieldOption]{
			{ID: NewId(), Name: "Option 1"},
			{ID: NewId(), Name: "Option 2"},
		}

		assert.NoError(t, options.IsValid())
	})

	t.Run("blank ids are not duplicates", func(t *testing.T) {
		options := PropertyOptions[*PropertyFieldOption]{
			{Name: "Option 1"},
			{Name: "Option 2"},
		}

		assert.NoError(t, options.IsValid())
	})
}

func TestPropertyFieldType_SupportsOptions(t *testing.T) {
	cases := map[PropertyFieldType]bool{
		PropertyFieldTypeSelect:      true,
		PropertyFieldTypeMultiselect: true,
		PropertyFieldTypeRank:        true,
		PropertyFieldTypeGraph:       true,
		PropertyFieldTypeText:        false,
		PropertyFieldTypeDate:        false,
		PropertyFieldTypeUser:        false,
		PropertyFieldTypeMultiuser:   false,
		PropertyFieldTypeNumber:      false,
		PropertyFieldTypeCheckbox:    false,
		PropertyFieldType("bogus"):   false,
	}

	for fieldType, expected := range cases {
		assert.Equal(t, expected, fieldType.SupportsOptions(), "SupportsOptions for %q", fieldType)
	}
}

func TestPropertyFieldType_SupportsExternalSync(t *testing.T) {
	cases := map[PropertyFieldType]bool{
		PropertyFieldTypeText:        true,
		PropertyFieldTypeSelect:      true,
		PropertyFieldTypeMultiselect: true,
		PropertyFieldTypeRank:        false,
		PropertyFieldTypeGraph:       false,
		PropertyFieldTypeDate:        false,
		PropertyFieldTypeUser:        false,
		PropertyFieldTypeMultiuser:   false,
		PropertyFieldType("bogus"):   false,
	}

	for fieldType, expected := range cases {
		assert.Equal(t, expected, fieldType.SupportsExternalSync(), "SupportsExternalSync for %q", fieldType)
	}
}

func TestPropertyFieldType_IsValid(t *testing.T) {
	for _, fieldType := range []PropertyFieldType{
		PropertyFieldTypeText, PropertyFieldTypeSelect, PropertyFieldTypeMultiselect,
		PropertyFieldTypeDate, PropertyFieldTypeUser, PropertyFieldTypeMultiuser,
		PropertyFieldTypeRank, PropertyFieldTypeGraph, PropertyFieldTypeNumber,
		PropertyFieldTypeCheckbox,
	} {
		assert.True(t, fieldType.IsValid(), "IsValid for %q", fieldType)
	}
	assert.False(t, PropertyFieldType("bogus").IsValid())
	assert.False(t, PropertyFieldType("").IsValid())
}

func TestPropertyFieldType_SupportsAccessControl(t *testing.T) {
	cases := map[PropertyFieldType]bool{
		PropertyFieldTypeText:        true,
		PropertyFieldTypeSelect:      true,
		PropertyFieldTypeMultiselect: true,
		PropertyFieldTypeRank:        true,
		PropertyFieldTypeGraph:       true,
		PropertyFieldTypeDate:        true,
		PropertyFieldTypeUser:        true,
		PropertyFieldTypeMultiuser:   true,
		PropertyFieldTypeNumber:      false,
		PropertyFieldTypeCheckbox:    false,
	}

	for fieldType, expected := range cases {
		assert.Equal(t, expected, fieldType.SupportsAccessControl(), "SupportsAccessControl for %q", fieldType)
	}
}

func TestPropertyField_EnsureOptionIDs(t *testing.T) {
	t.Run("generates IDs for multiselect options without IDs", func(t *testing.T) {
		pf := &PropertyField{
			Type: PropertyFieldTypeMultiselect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Option 1"},
					map[string]any{"name": "Option 2"},
					map[string]any{"name": "Option 3"},
				},
			},
		}

		err := pf.EnsureOptionIDs()
		require.NoError(t, err)

		options := pf.Attrs[PropertyFieldAttributeOptions].([]any)
		require.Len(t, options, 3)

		for i, opt := range options {
			optMap := opt.(map[string]any)
			assert.NotEmpty(t, optMap["id"], "Option %d should have an ID", i)
			assert.Len(t, optMap["id"].(string), 26, "Option %d ID should be 26 characters", i)
		}
	})

	t.Run("generates IDs for select options without IDs", func(t *testing.T) {
		pf := &PropertyField{
			Type: PropertyFieldTypeSelect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Option A"},
					map[string]any{"name": "Option B"},
				},
			},
		}

		err := pf.EnsureOptionIDs()
		require.NoError(t, err)

		options := pf.Attrs[PropertyFieldAttributeOptions].([]any)
		require.Len(t, options, 2)

		for i, opt := range options {
			optMap := opt.(map[string]any)
			assert.NotEmpty(t, optMap["id"], "Option %d should have an ID", i)
		}
	})

	t.Run("preserves existing IDs", func(t *testing.T) {
		existingID1 := "existing_id_1"
		existingID2 := "existing_id_2"

		pf := &PropertyField{
			Type: PropertyFieldTypeMultiselect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{
					map[string]any{"id": existingID1, "name": "Option 1"},
					map[string]any{"id": existingID2, "name": "Option 2"},
				},
			},
		}

		err := pf.EnsureOptionIDs()
		require.NoError(t, err)

		options := pf.Attrs[PropertyFieldAttributeOptions].([]any)
		assert.Equal(t, existingID1, options[0].(map[string]any)["id"])
		assert.Equal(t, existingID2, options[1].(map[string]any)["id"])
	})

	t.Run("mixes existing and new IDs", func(t *testing.T) {
		existingID := "existing_id"

		pf := &PropertyField{
			Type: PropertyFieldTypeMultiselect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{
					map[string]any{"id": existingID, "name": "Option 1"},
					map[string]any{"name": "Option 2"},
					map[string]any{"name": "Option 3"},
				},
			},
		}

		err := pf.EnsureOptionIDs()
		require.NoError(t, err)

		options := pf.Attrs[PropertyFieldAttributeOptions].([]any)

		// First option should keep existing ID
		assert.Equal(t, existingID, options[0].(map[string]any)["id"])

		// Other options should have generated IDs
		assert.NotEmpty(t, options[1].(map[string]any)["id"])
		assert.NotEmpty(t, options[2].(map[string]any)["id"])
		assert.NotEqual(t, existingID, options[1].(map[string]any)["id"])
		assert.NotEqual(t, existingID, options[2].(map[string]any)["id"])
	})

	t.Run("handles option with non-string ID field", func(t *testing.T) {
		pf := &PropertyField{
			Type: PropertyFieldTypeMultiselect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Option 1", "id": 12345},
					map[string]any{"name": "Option 2", "id": nil},
				},
			},
		}

		err := pf.EnsureOptionIDs()
		require.NoError(t, err)

		options := pf.Attrs[PropertyFieldAttributeOptions].([]any)

		// Non-string IDs should be replaced with valid IDs
		id1 := options[0].(map[string]any)["id"]
		assert.IsType(t, "", id1)
		assert.Len(t, id1.(string), 26)

		id2 := options[1].(map[string]any)["id"]
		assert.IsType(t, "", id2)
		assert.Len(t, id2.(string), 26)
	})

	t.Run("returns error when options attribute is not a slice", func(t *testing.T) {
		pf := &PropertyField{
			ID:   "field123",
			Type: PropertyFieldTypeSelect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: "not a slice",
			},
		}

		err := pf.EnsureOptionIDs()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field123")
	})

	t.Run("returns error when option is not a map", func(t *testing.T) {
		pf := &PropertyField{
			ID:   "field456",
			Type: PropertyFieldTypeMultiselect,
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Valid Option", "id": "valid_id"},
					"not a map",
				},
			},
		}

		err := pf.EnsureOptionIDs()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field456")
	})
}

// TestPropertyField_WithheldOptions covers the two states a read leaves behind
// for a field with more than PropertyFieldMaxHydratedOptions options — no
// options key, plus options_count and options_omitted — and what a patch on top
// of them is allowed to do.
func TestPropertyField_WithheldOptions(t *testing.T) {
	withheldAttrs := func() StringInterface {
		return StringInterface{
			PropertyFieldAttributeOptionsCount:   1500,
			PropertyFieldAttributeOptionsOmitted: true,
			"visibility":                         "when_set",
		}
	}

	t.Run("PropertyFieldOptionsOmitted distinguishes withheld from absent", func(t *testing.T) {
		assert.True(t, PropertyFieldOptionsOmitted(withheldAttrs()))
		assert.False(t, PropertyFieldOptionsOmitted(StringInterface{}), "a field with no options is not a field with withheld options")
		assert.False(t, PropertyFieldOptionsOmitted(nil), "nil attrs must not panic")
		assert.False(t, PropertyFieldOptionsOmitted(StringInterface{PropertyFieldAttributeOptionsOmitted: "true"}),
			"only a real bool counts, so a stray string cannot flip a consumer into hiding")
	})

	t.Run("HideOptions leaves an empty list and no count", func(t *testing.T) {
		pf := &PropertyField{Type: PropertyFieldTypeSelect, Attrs: withheldAttrs()}

		pf.HideOptions()

		assert.Equal(t, []any{}, pf.Attrs[PropertyFieldAttributeOptions])
		assert.NotContains(t, pf.Attrs, PropertyFieldAttributeOptionsCount, "the option count is itself controlled information")
		assert.NotContains(t, pf.Attrs, PropertyFieldAttributeOptionsOmitted)
		assert.Equal(t, "when_set", pf.Attrs["visibility"], "unrelated attrs are untouched")
	})

	t.Run("HideOptions allocates attrs when there are none", func(t *testing.T) {
		pf := &PropertyField{Type: PropertyFieldTypeSelect}

		pf.HideOptions()

		assert.Equal(t, []any{}, pf.Attrs[PropertyFieldAttributeOptions])
	})

	t.Run("PropertyFieldSuppliesOptions tells an asserted list from an echoed-back one", func(t *testing.T) {
		assert.True(t, PropertyFieldSuppliesOptions(StringInterface{
			PropertyFieldAttributeOptions: []any{map[string]any{"id": "opt1", "name": "Option 1"}},
		}))
		assert.True(t, PropertyFieldSuppliesOptions(StringInterface{
			PropertyFieldAttributeOptions: []map[string]any{{"id": "opt1"}},
		}), "a Go caller's slice shape counts too")

		assert.False(t, PropertyFieldSuppliesOptions(withheldAttrs()), "no key at all")
		assert.False(t, PropertyFieldSuppliesOptions(StringInterface{PropertyFieldAttributeOptions: []any{}}),
			"an empty list asserts nothing; it is what a caller echoes back when the list it read was withheld")
		assert.False(t, PropertyFieldSuppliesOptions(StringInterface{PropertyFieldAttributeOptions: nil}))
		assert.False(t, PropertyFieldSuppliesOptions(StringInterface{PropertyFieldAttributeOptions: "not a list"}))

		var typedNil PropertyOptions[*PluginPropertyOption]
		assert.False(t, PropertyFieldSuppliesOptions(StringInterface{PropertyFieldAttributeOptions: typedNil}),
			"a typed nil slice is still an empty list")
	})

	t.Run("Patch leaves the withheld markers alone", func(t *testing.T) {
		// Patch is deliberately dumb about them: whether a supplied option list may
		// be applied at all is decided by the property service, which can see the
		// stored field. Patch clearing them here would let the store take a list
		// built on nothing at face value.
		for name, patchAttrs := range map[string]StringInterface{
			"a non-empty list": {PropertyFieldAttributeOptions: []any{map[string]any{"id": "opt1", "name": "Option 1"}}},
			"an empty list":    {PropertyFieldAttributeOptions: []any{}},
			"another attr":     {"visibility": "always"},
		} {
			t.Run(name, func(t *testing.T) {
				pf := &PropertyField{Type: PropertyFieldTypeSelect, Attrs: withheldAttrs()}

				pf.Patch(&PropertyFieldPatch{Attrs: &patchAttrs}, true)

				assert.True(t, PropertyFieldOptionsOmitted(pf.Attrs))
				assert.Equal(t, 1500, pf.Attrs[PropertyFieldAttributeOptionsCount])
			})
		}
	})
}

func TestPropertyField_OptionParentLinks(t *testing.T) {
	fieldID := NewId()
	graphField := func(options ...map[string]any) *PropertyField {
		list := make([]any, 0, len(options))
		for _, option := range options {
			list = append(list, option)
		}
		return &PropertyField{
			ID:    fieldID,
			Type:  PropertyFieldTypeGraph,
			Attrs: StringInterface{PropertyFieldAttributeOptions: list},
		}
	}

	t.Run("resolves names within the list, in either shape a caller sends them", func(t *testing.T) {
		air, jet, f18 := NewId(), NewId(), NewId()
		// The list refers forwards to Air, and states its parents as []any of string
		// on one option -- what JSON produces -- and as []string on the other, which
		// is what a Go caller builds.
		field := graphField(
			map[string]any{"id": jet, "name": "Fighter Jet", "parents": []any{"Air"}},
			map[string]any{"id": air, "name": "Air"},
			map[string]any{"id": f18, "name": "F-18", "parents": []string{"Fighter Jet", "Air"}},
		)

		add, replacing, err := field.OptionParentLinks()
		require.NoError(t, err)
		assert.Equal(t, []string{jet, f18}, replacing, "only the options that stated parents")
		assert.Equal(t, []*PropertyOptionEdge{
			{FieldID: fieldID, ChildOptionID: jet, ParentOptionID: air},
			{FieldID: fieldID, ChildOptionID: f18, ParentOptionID: jet},
			{FieldID: fieldID, ChildOptionID: f18, ParentOptionID: air},
		}, add)
	})

	t.Run("an option that states nothing is left out of both answers", func(t *testing.T) {
		field := graphField(
			map[string]any{"id": NewId(), "name": "Air"},
			map[string]any{"id": NewId(), "name": "Sea"},
		)

		add, replacing, err := field.OptionParentLinks()
		require.NoError(t, err)
		assert.Empty(t, add)
		assert.Empty(t, replacing)
	})

	t.Run("an empty parent list replaces with nothing, which is how an option is detached", func(t *testing.T) {
		air := NewId()
		field := graphField(map[string]any{"id": air, "name": "Air", "parents": []any{}})

		add, replacing, err := field.OptionParentLinks()
		require.NoError(t, err)
		assert.Empty(t, add)
		assert.Equal(t, []string{air}, replacing)
	})

	t.Run("refuses what it cannot resolve unambiguously", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			options []map[string]any
			reason  string
		}{
			{
				name: "a name no option in the list has",
				options: []map[string]any{
					{"id": NewId(), "name": "Air"},
					{"id": NewId(), "name": "Sea", "parents": []any{"Land"}},
				},
				reason: `index 1 is put under "Land", which the field has no option called`,
			},
			{
				name:    "an option under itself",
				options: []map[string]any{{"id": NewId(), "name": "Air", "parents": []any{"Air"}}},
				reason:  "is put under itself",
			},
			{
				name: "a name two options answer to",
				options: []map[string]any{
					{"id": NewId(), "name": "Air"},
					{"id": NewId(), "name": "Air"},
					{"id": NewId(), "name": "Sea", "parents": []any{"Air"}},
				},
				reason: "two of the field's options are called that",
			},
			{
				name:    "the same parent named twice",
				options: []map[string]any{{"id": NewId(), "name": "Air"}, {"id": NewId(), "name": "Sea", "parents": []any{"Air", "Air"}}},
				reason:  `names "Air" as a parent more than once`,
			},
			{
				name:    "a parent with no name",
				options: []map[string]any{{"id": NewId(), "name": "Air", "parents": []any{""}}},
				reason:  "under an option with no name",
			},
			{
				name:    "parents that are not a list of names",
				options: []map[string]any{{"id": NewId(), "name": "Air", "parents": "Sea"}},
				reason:  "not a list of option names",
			},
			{
				name:    "an option with no identifier to link",
				options: []map[string]any{{"name": "Air"}, {"name": "Sea", "parents": []any{"Air"}}},
				reason:  "has no id",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, _, err := graphField(tc.options...).OptionParentLinks()
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.reason)
			})
		}
	})

	t.Run("a type whose options form no hierarchy cannot state parents at all", func(t *testing.T) {
		field := graphField(
			map[string]any{"id": NewId(), "name": "Air"},
			map[string]any{"id": NewId(), "name": "Sea", "parents": []any{"Air"}},
		)
		field.Type = PropertyFieldTypeMultiselect

		_, _, err := field.OptionParentLinks()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "the options of a multiselect field form no hierarchy")

		// A list that says nothing about parents is fine on any type, including the
		// ones with no option list at all.
		field.Attrs[PropertyFieldAttributeOptions] = []any{map[string]any{"id": NewId(), "name": "Air"}}
		add, replacing, err := field.OptionParentLinks()
		require.NoError(t, err)
		assert.Empty(t, add)
		assert.Empty(t, replacing)

		add, replacing, err = (&PropertyField{ID: fieldID, Type: PropertyFieldTypeText}).OptionParentLinks()
		require.NoError(t, err)
		assert.Empty(t, add)
		assert.Empty(t, replacing)
	})

	t.Run("a list in a shape EnsureOptionIDs would have normalized is refused", func(t *testing.T) {
		field := &PropertyField{
			ID:    fieldID,
			Type:  PropertyFieldTypeGraph,
			Attrs: StringInterface{PropertyFieldAttributeOptions: []map[string]any{{"name": "Air"}}},
		}

		_, _, err := field.OptionParentLinks()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a list")
	})
}

func TestPropertyFieldChangeIsOptionsOnly(t *testing.T) {
	// The answer decides whether an update is held to option.write or to
	// field.write, so every compared field gets a row: a change to any of them
	// alongside an option change must report false, or a caller holding only
	// option.write could make it.
	stored := func() *PropertyField {
		return &PropertyField{
			ID:                "fieldid",
			Name:              "Programs",
			Type:              PropertyFieldTypeSelect,
			TargetID:          "targetid",
			TargetType:        string(PropertyFieldTargetLevelSystem),
			ObjectType:        PropertyFieldObjectTypeUser,
			LinkedFieldID:     new("templateid"),
			PermissionField:   new(PermissionLevelSysadmin),
			PermissionValues:  new(PermissionLevelMember),
			PermissionOptions: new(PermissionLevelAdmin),
			Permissions:       &Permissions{Restrictions: &Restrictions{Field: WriteOnly{Write: PermissionLevelSysadmin}}},
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{map[string]any{"id": "opt1", "name": "Air"}},
				"sort_order":                  1,
			},
		}
	}
	changeOptions := func(f *PropertyField) {
		f.Attrs[PropertyFieldAttributeOptions] = []any{map[string]any{"id": "opt2", "name": "Sea"}}
	}

	t.Run("an option list change alone reports true", func(t *testing.T) {
		updated := stored()
		changeOptions(updated)
		assert.True(t, PropertyFieldChangeIsOptionsOnly(stored(), updated))
	})

	t.Run("nothing changed reports false", func(t *testing.T) {
		assert.False(t, PropertyFieldChangeIsOptionsOnly(stored(), stored()))
	})

	t.Run("a nil field reports false", func(t *testing.T) {
		assert.False(t, PropertyFieldChangeIsOptionsOnly(nil, stored()))
		assert.False(t, PropertyFieldChangeIsOptionsOnly(stored(), nil))
	})

	t.Run("null grants stored and [] sent back alongside an option change reports true", func(t *testing.T) {
		updated := stored()
		changeOptions(updated)
		updated.Permissions.Grants = []Grant{}
		assert.True(t, PropertyFieldChangeIsOptionsOnly(stored(), updated))
	})

	alongside := map[string]func(*PropertyField){
		"Name":              func(f *PropertyField) { f.Name = "Renamed" },
		"Type":              func(f *PropertyField) { f.Type = PropertyFieldTypeMultiselect },
		"TargetID":          func(f *PropertyField) { f.TargetID = "othertarget" },
		"TargetType":        func(f *PropertyField) { f.TargetType = string(PropertyFieldTargetLevelTeam) },
		"ObjectType":        func(f *PropertyField) { f.ObjectType = PropertyFieldObjectTypeChannel },
		"Protected":         func(f *PropertyField) { f.Protected = true },
		"DeleteAt":          func(f *PropertyField) { f.DeleteAt = 1 },
		"LinkedFieldID":     func(f *PropertyField) { f.LinkedFieldID = nil },
		"Permissions":       func(f *PropertyField) { f.Permissions = nil },
		"PermissionField":   func(f *PropertyField) { f.PermissionField = new(PermissionLevelMember) },
		"PermissionValues":  func(f *PropertyField) { f.PermissionValues = new(PermissionLevelSysadmin) },
		"PermissionOptions": func(f *PropertyField) { f.PermissionOptions = new(PermissionLevelMember) },
		"an added rule": func(f *PropertyField) {
			f.Bounds = PropertyBounds{{Operator: PropertyBoundsOperatorAtOrBelow, Reference: PropertyBoundsReferenceParent}}
		},
		"Mutability":     func(f *PropertyField) { f.Mutability = PropertyFieldMutabilityWriteOnce },
		"a sibling attr": func(f *PropertyField) { f.Attrs["sort_order"] = 2 },
		"an added attr":  func(f *PropertyField) { f.Attrs[PropertyAttrsProtected] = true },
		"an added grant": func(f *PropertyField) {
			f.Permissions.Grants = []Grant{{Identity: Identity{Type: PropertyOwnerTypeUser, ID: "userid"}, Allow: []string{PropertyActionFieldWrite}}}
		},
	}
	for name, change := range alongside {
		t.Run("an option list change alongside "+name+" reports false", func(t *testing.T) {
			updated := stored()
			changeOptions(updated)
			change(updated)
			assert.False(t, PropertyFieldChangeIsOptionsOnly(stored(), updated))
		})
	}

	t.Run("unstated bounds and mutability against a field with rules report true", func(t *testing.T) {
		existing := stored()
		existing.Bounds = PropertyBounds{{Operator: PropertyBoundsOperatorAtOrBelow, Reference: PropertyBoundsReferenceParent}}
		existing.Mutability = PropertyFieldMutabilityWriteOnce
		updated := stored()
		changeOptions(updated)
		assert.True(t, PropertyFieldChangeIsOptionsOnly(existing, updated))
	})

	t.Run("stated mutability equal to an empty stored one reports true", func(t *testing.T) {
		updated := stored()
		changeOptions(updated)
		updated.Mutability = PropertyFieldMutabilityMutable
		assert.True(t, PropertyFieldChangeIsOptionsOnly(stored(), updated))
	})

	t.Run("a reordered echo of stored bounds reports true", func(t *testing.T) {
		existing := stored()
		existing.Bounds = PropertyBounds{
			{Operator: PropertyBoundsOperatorAtOrBelow, Reference: PropertyBoundsReferenceParent},
			{Operator: PropertyBoundsOperatorAtOrAbove, Reference: PropertyBoundsReferenceSelf},
		}
		updated := stored()
		changeOptions(updated)
		updated.Bounds = PropertyBounds{existing.Bounds[1], existing.Bounds[0]}
		assert.True(t, PropertyFieldChangeIsOptionsOnly(existing, updated))
	})
}

func TestPropertyFieldChangeSortOrderAndAccessControl(t *testing.T) {
	stored := func() *PropertyField {
		return &PropertyField{
			ID:               "fieldid",
			Name:             "Programs",
			Type:             PropertyFieldTypeSelect,
			TargetType:       string(PropertyFieldTargetLevelSystem),
			ObjectType:       PropertyFieldObjectTypeUser,
			PermissionField:  new(PermissionLevelSysadmin),
			PermissionValues: new(PermissionLevelMember),
			Permissions:      &Permissions{Restrictions: &Restrictions{Field: WriteOnly{Write: PermissionLevelSysadmin}}},
			Attrs: StringInterface{
				PropertyFieldAttributeOptions: []any{map[string]any{"id": "opt1", "name": "Air"}},
				PropertyFieldAttrSortOrder:    float64(1),
			},
		}
	}
	withSortOrder := func(f *PropertyField) *PropertyField {
		f.Attrs[PropertyFieldAttrSortOrder] = float64(7)
		return f
	}

	t.Run("a sort_order change alone is sort-order-only and inert", func(t *testing.T) {
		updated := withSortOrder(stored())
		assert.True(t, PropertyFieldChangeIsSortOrderOnly(stored(), updated))
		assert.False(t, PropertyFieldChangeAffectsAccessControl(stored(), updated))
	})

	t.Run("a sort_order added to a field without one is sort-order-only and inert", func(t *testing.T) {
		existing := stored()
		delete(existing.Attrs, PropertyFieldAttrSortOrder)
		updated := withSortOrder(stored())
		assert.True(t, PropertyFieldChangeIsSortOrderOnly(existing, updated))
		assert.False(t, PropertyFieldChangeAffectsAccessControl(existing, updated))
	})

	t.Run("no difference is neither sort-order-only nor affecting", func(t *testing.T) {
		assert.False(t, PropertyFieldChangeIsSortOrderOnly(stored(), stored()))
		assert.False(t, PropertyFieldChangeAffectsAccessControl(stored(), stored()))
	})

	t.Run("a nil side is not sort-order-only and affects access control", func(t *testing.T) {
		assert.False(t, PropertyFieldChangeIsSortOrderOnly(nil, stored()))
		assert.False(t, PropertyFieldChangeIsSortOrderOnly(stored(), nil))
		assert.True(t, PropertyFieldChangeAffectsAccessControl(nil, stored()))
		assert.True(t, PropertyFieldChangeAffectsAccessControl(stored(), nil))
	})

	alongside := map[string]func(*PropertyField){
		"display_name": func(f *PropertyField) { f.Attrs[PropertyFieldAttrDisplayName] = "Programs!" },
		"options": func(f *PropertyField) {
			f.Attrs[PropertyFieldAttributeOptions] = []any{map[string]any{"id": "opt2", "name": "Sea"}}
		},
		"Name":            func(f *PropertyField) { f.Name = "Renamed" },
		"Type":            func(f *PropertyField) { f.Type = PropertyFieldTypeMultiselect },
		"Permissions":     func(f *PropertyField) { f.Permissions = nil },
		"PermissionField": func(f *PropertyField) { f.PermissionField = new(PermissionLevelMember) },
		"an unknown attr": func(f *PropertyField) { f.Attrs["brand_new_key"] = true },
	}
	for name, change := range alongside {
		t.Run("a sort_order change alongside "+name+" is not sort-order-only and affects access control", func(t *testing.T) {
			updated := withSortOrder(stored())
			change(updated)
			assert.False(t, PropertyFieldChangeIsSortOrderOnly(stored(), updated))
			assert.True(t, PropertyFieldChangeAffectsAccessControl(stored(), updated))
		})

		t.Run(name+" alone affects access control", func(t *testing.T) {
			updated := stored()
			change(updated)
			assert.True(t, PropertyFieldChangeAffectsAccessControl(stored(), updated))
		})
	}

	t.Run("an options change is not sort-order-only", func(t *testing.T) {
		updated := stored()
		alongside["options"](updated)
		assert.False(t, PropertyFieldChangeIsSortOrderOnly(stored(), updated))
		assert.True(t, PropertyFieldChangeIsOptionsOnly(stored(), updated))
	})
}

func TestPropertyFieldSortOrder(t *testing.T) {
	cases := map[string]struct {
		attrs StringInterface
		want  float64
		ok    bool
	}{
		"nil attrs":   {attrs: nil},
		"missing":     {attrs: StringInterface{}},
		"null":        {attrs: StringInterface{PropertyFieldAttrSortOrder: nil}},
		"string":      {attrs: StringInterface{PropertyFieldAttrSortOrder: "3"}},
		"float64":     {attrs: StringInterface{PropertyFieldAttrSortOrder: float64(2.5)}, want: 2.5, ok: true},
		"int":         {attrs: StringInterface{PropertyFieldAttrSortOrder: 4}, want: 4, ok: true},
		"int64":       {attrs: StringInterface{PropertyFieldAttrSortOrder: int64(5)}, want: 5, ok: true},
		"json.Number": {attrs: StringInterface{PropertyFieldAttrSortOrder: json.Number("6")}, want: 6, ok: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := PropertyFieldSortOrder(tc.attrs)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestPropertyFieldOptionsChanged(t *testing.T) {
	// attrsFromJSON simulates what arrives over the wire: JSON bytes
	// deserialized into StringInterface, where options become
	// []interface{} of map[string]interface{}.
	attrsFromJSON := func(t *testing.T, jsonStr string) StringInterface {
		t.Helper()
		var attrs StringInterface
		require.NoError(t, json.Unmarshal([]byte(jsonStr), &attrs))
		return attrs
	}

	optID1 := NewId()
	optID2 := NewId()
	optID3 := NewId()

	t.Run("both nil attrs means no change", func(t *testing.T) {
		assert.False(t, PropertyFieldOptionsChanged(nil, nil))
	})

	t.Run("both empty attrs means no change", func(t *testing.T) {
		assert.False(t, PropertyFieldOptionsChanged(StringInterface{}, StringInterface{}))
	})

	t.Run("nil vs empty attrs means no change", func(t *testing.T) {
		assert.False(t, PropertyFieldOptionsChanged(nil, StringInterface{}))
		assert.False(t, PropertyFieldOptionsChanged(StringInterface{}, nil))
	})

	t.Run("nil vs attrs with no options key means no change", func(t *testing.T) {
		attrs := attrsFromJSON(t, `{"other_key": "value"}`)
		assert.False(t, PropertyFieldOptionsChanged(nil, attrs))
		assert.False(t, PropertyFieldOptionsChanged(attrs, nil))
	})

	t.Run("identical options means no change", func(t *testing.T) {
		raw := `{"options": [{"id": "` + optID1 + `", "name": "A"}, {"id": "` + optID2 + `", "name": "B"}]}`
		old := attrsFromJSON(t, raw)
		updated := attrsFromJSON(t, raw)
		assert.False(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("different option count is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID2+`", "name": "B"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
		assert.True(t, PropertyFieldOptionsChanged(updated, old))
	})

	t.Run("option replaced with different ID (same count) is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID2+`", "name": "B"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID3+`", "name": "C"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("option name renamed is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A-renamed"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("extra key added to option is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "color": "red"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("extra key removed from option is a change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "color": "red"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("reordered options with same IDs means no change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}, {"id": "`+optID2+`", "name": "B"}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID2+`", "name": "B"}, {"id": "`+optID1+`", "name": "A"}]}`)
		assert.False(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("no options vs options present is a change", func(t *testing.T) {
		old := StringInterface{}
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
		assert.True(t, PropertyFieldOptionsChanged(updated, old))
	})

	t.Run("options null in JSON vs absent means no change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": null}`)
		updated := StringInterface{}
		assert.False(t, PropertyFieldOptionsChanged(old, updated))
		assert.False(t, PropertyFieldOptionsChanged(updated, old))
	})

	t.Run("empty options array vs absent is no change", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": []}`)
		updated := StringInterface{}
		assert.False(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("non-map items in options array are skipped", func(t *testing.T) {
		// After JSON unmarshal, options are always maps. But if somehow
		// a non-map sneaks in, PropertyFieldInlineOptions drops it — which changes
		// the effective count.
		old := StringInterface{
			PropertyFieldAttributeOptions: []any{
				map[string]any{"id": optID1, "name": "A"},
				"not a map",
			},
		}
		updated := StringInterface{
			PropertyFieldAttributeOptions: []any{
				map[string]any{"id": optID1, "name": "A"},
			},
		}
		// old becomes 1 valid option (non-map dropped), new has 1 — same
		assert.False(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("options value is not a slice means no change vs absent", func(t *testing.T) {
		old := StringInterface{
			PropertyFieldAttributeOptions: "not a slice",
		}
		assert.False(t, PropertyFieldOptionsChanged(old, nil))
	})

	t.Run("options value is not a slice vs real options is a change", func(t *testing.T) {
		old := StringInterface{
			PropertyFieldAttributeOptions: "not a slice",
		}
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("other attrs keys are ignored", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}], "color": "red"}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A"}], "color": "blue"}`)
		assert.False(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("numeric value in option survives JSON round-trip", func(t *testing.T) {
		// JSON numbers deserialize as float64 — verify DeepEqual handles this
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "sort_order": 1}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "sort_order": 1}]}`)
		assert.False(t, PropertyFieldOptionsChanged(old, updated))

		changed := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "sort_order": 2}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, changed))
	})

	t.Run("boolean value in option survives JSON round-trip", func(t *testing.T) {
		old := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "disabled": false}]}`)
		updated := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "disabled": true}]}`)
		assert.True(t, PropertyFieldOptionsChanged(old, updated))
	})

	t.Run("a typed option slice compares as its canonical form", func(t *testing.T) {
		// A plugin can pass a typed slice, and options are compared before the
		// validation hook canonicalizes it. Read as empty, a changed typed list
		// would match an empty view and be taken for an echo.
		dbForm := attrsFromJSON(t, `{"options": [{"id": "`+optID1+`", "name": "A", "color": ""}]}`)
		typed := func(name string) StringInterface {
			return StringInterface{
				PropertyFieldAttributeOptions: PropertyOptions[*CustomProfileAttributesSelectOption]{
					{ID: optID1, Name: name},
				},
			}
		}
		assert.False(t, PropertyFieldOptionsChanged(dbForm, typed("A")))
		assert.True(t, PropertyFieldOptionsChanged(dbForm, typed("B")))
		assert.True(t, PropertyFieldOptionsChanged(attrsFromJSON(t, `{"options": []}`), typed("A")))
	})
}

func TestPropertyFieldOptionsEqualInOrder(t *testing.T) {
	a := map[string]any{"id": NewId(), "name": "A"}
	b := map[string]any{"id": NewId(), "name": "B"}
	opts := func(o ...any) StringInterface { return StringInterface{PropertyFieldAttributeOptions: o} }

	assert.True(t, PropertyFieldOptionsEqualInOrder(opts(a, b), opts(a, b)))
	assert.False(t, PropertyFieldOptionsEqualInOrder(opts(a, b), opts(b, a)), "a reorder is a difference")
	assert.False(t, PropertyFieldOptionsEqualInOrder(opts(a, b), opts(a)))
	assert.True(t, PropertyFieldOptionsEqualInOrder(nil, opts()), "an absent list equals an empty one")
}
