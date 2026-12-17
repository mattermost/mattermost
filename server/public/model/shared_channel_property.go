// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

const (
	// SyncPostPropertyValuesMaxValues bounds how many field values one post snapshot carries: as
	// many as post fields can apply to a single post.
	SyncPostPropertyValuesMaxValues = PostAttributesMaxApplicableFields

	// SyncPropertyValueMaxBytes bounds the encoded size of one synced value.
	SyncPropertyValueMaxBytes = 64 * 1024
)

// SyncPostPropertyValues is the snapshot of every syncable post property value of one post.
// Fields and options are identified by name, since their IDs differ per server.
type SyncPostPropertyValues struct {
	PostId string               `json:"post_id" xml:"PostId"`
	Values []*SyncPropertyValue `json:"values" xml:"Values>Value"`
}

// SyncPropertyValue is one field's value in a SyncPostPropertyValues snapshot.
//
// Value has the JSON shape of PropertyValue.Value for the field type, except that the option
// based types (select, multiselect, rank, graph) carry option names instead of option IDs. User
// types keep user IDs. A JSON null means the field has no value, which clears it on the receiver.
type SyncPropertyValue struct {
	FieldName string            `json:"field_name" xml:"FieldName"`
	FieldType PropertyFieldType `json:"field_type" xml:"FieldType"`
	Value     json.RawMessage   `json:"value" xml:"Value"`
	UpdatedBy string            `json:"updated_by,omitempty" xml:"UpdatedBy,omitempty"`
	UpdateAt  int64             `json:"update_at,omitempty" xml:"UpdateAt,omitempty"`
}

// IsCleared reports whether the value clears the field rather than setting it.
func (v *SyncPropertyValue) IsCleared() bool {
	trimmed := bytes.TrimSpace(v.Value)
	return len(trimmed) == 0 || string(trimmed) == "null"
}

// IsValid checks the snapshot's bounds and shape.
func (s *SyncPostPropertyValues) IsValid() error {
	if !IsValidId(s.PostId) {
		return fmt.Errorf("invalid post id %q", s.PostId)
	}

	if len(s.Values) > SyncPostPropertyValuesMaxValues {
		return fmt.Errorf("too many property values for post %s: %d, max %d", s.PostId, len(s.Values), SyncPostPropertyValuesMaxValues)
	}

	for i, v := range s.Values {
		if v == nil {
			return fmt.Errorf("property value %d for post %s is nil", i, s.PostId)
		}
		if err := v.IsValid(); err != nil {
			return fmt.Errorf("property value %d for post %s: %w", i, s.PostId, err)
		}
	}
	return nil
}

// IsValid checks the value's bounds and shape.
func (v *SyncPropertyValue) IsValid() error {
	if v.FieldName == "" {
		return fmt.Errorf("field name is empty")
	}
	if utf8.RuneCountInString(v.FieldName) > PropertyFieldNameMaxRunes {
		return fmt.Errorf("field name exceeds %d characters", PropertyFieldNameMaxRunes)
	}
	if !v.FieldType.IsValid() {
		return fmt.Errorf("invalid field type %q", v.FieldType)
	}
	if len(v.Value) > SyncPropertyValueMaxBytes {
		return fmt.Errorf("value exceeds %d bytes", SyncPropertyValueMaxBytes)
	}
	if len(v.Value) > 0 && !json.Valid(v.Value) {
		return fmt.Errorf("value is not valid JSON")
	}
	if v.UpdatedBy != "" && !IsValidId(v.UpdatedBy) {
		return fmt.Errorf("invalid updated by id")
	}
	return nil
}

// SyncPropertyValueUsesOptionNames reports whether values of the field type are carried as option
// names in a synced snapshot.
func SyncPropertyValueUsesOptionNames(t PropertyFieldType) bool {
	return t.SupportsOptions()
}

// SyncPropertyValueUsesUserIDs reports whether values of the field type hold user IDs.
func SyncPropertyValueUsesUserIDs(t PropertyFieldType) bool {
	return t == PropertyFieldTypeUser || t == PropertyFieldTypeMultiuser
}
