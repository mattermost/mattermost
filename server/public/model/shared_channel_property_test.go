// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validSyncPostPropertyValues() *SyncPostPropertyValues {
	return &SyncPostPropertyValues{
		PostId: NewId(),
		Values: []*SyncPropertyValue{
			{FieldName: "Status", FieldType: PropertyFieldTypeSelect, Value: json.RawMessage(`"Done"`), UpdatedBy: NewId(), UpdateAt: 1234},
			{FieldName: "Tags", FieldType: PropertyFieldTypeMultiselect, Value: json.RawMessage(`["a","b"]`)},
			{FieldName: "Owner", FieldType: PropertyFieldTypeUser, Value: json.RawMessage(`null`)},
		},
	}
}

func TestSyncPostPropertyValuesIsValid(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		require.NoError(t, validSyncPostPropertyValues().IsValid())
	})

	t.Run("no values is valid", func(t *testing.T) {
		require.NoError(t, (&SyncPostPropertyValues{PostId: NewId()}).IsValid())
	})

	t.Run("invalid post id", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.PostId = "nope"
		require.Error(t, s.IsValid())
	})

	t.Run("too many values", func(t *testing.T) {
		s := &SyncPostPropertyValues{PostId: NewId()}
		for range SyncPostPropertyValuesMaxValues + 1 {
			s.Values = append(s.Values, &SyncPropertyValue{FieldName: "f", FieldType: PropertyFieldTypeText, Value: json.RawMessage(`"x"`)})
		}
		require.Error(t, s.IsValid())

		s.Values = s.Values[:SyncPostPropertyValuesMaxValues]
		require.NoError(t, s.IsValid())
	})

	t.Run("nil value", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values = append(s.Values, nil)
		require.Error(t, s.IsValid())
	})

	t.Run("empty field name", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values[0].FieldName = ""
		require.Error(t, s.IsValid())
	})

	t.Run("field name too long", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values[0].FieldName = strings.Repeat("a", PropertyFieldNameMaxRunes+1)
		require.Error(t, s.IsValid())

		s.Values[0].FieldName = strings.Repeat("a", PropertyFieldNameMaxRunes)
		require.NoError(t, s.IsValid())
	})

	t.Run("invalid field type", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values[0].FieldType = "bogus"
		require.Error(t, s.IsValid())
	})

	t.Run("value too large", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values[0].Value = json.RawMessage(`"` + strings.Repeat("a", SyncPropertyValueMaxBytes) + `"`)
		require.Error(t, s.IsValid())
	})

	t.Run("value not json", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values[0].Value = json.RawMessage(`{nope`)
		require.Error(t, s.IsValid())
	})

	t.Run("invalid updated by", func(t *testing.T) {
		s := validSyncPostPropertyValues()
		s.Values[0].UpdatedBy = "nope"
		require.Error(t, s.IsValid())
	})
}

func TestSyncPropertyValueIsCleared(t *testing.T) {
	assert.True(t, (&SyncPropertyValue{Value: json.RawMessage(`null`)}).IsCleared())
	assert.True(t, (&SyncPropertyValue{Value: json.RawMessage(` null `)}).IsCleared())
	assert.True(t, (&SyncPropertyValue{}).IsCleared())
	assert.False(t, (&SyncPropertyValue{Value: json.RawMessage(`""`)}).IsCleared())
	assert.False(t, (&SyncPropertyValue{Value: json.RawMessage(`[]`)}).IsCleared())
	assert.False(t, (&SyncPropertyValue{Value: json.RawMessage(`false`)}).IsCleared())
}

func TestSyncMsgPostPropertyValuesJSONRoundTrip(t *testing.T) {
	msg := NewSyncMsg(NewId())
	msg.PostPropertyValues = []*SyncPostPropertyValues{validSyncPostPropertyValues()}

	data, err := msg.ToJSON()
	require.NoError(t, err)
	assert.Contains(t, string(data), `"post_property_values"`)
	assert.Contains(t, string(data), `"field_name":"Status"`)

	var decoded SyncMsg
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Len(t, decoded.PostPropertyValues, 1)
	assert.Equal(t, msg.PostPropertyValues[0].PostId, decoded.PostPropertyValues[0].PostId)
	require.Len(t, decoded.PostPropertyValues[0].Values, 3)
	assert.True(t, decoded.PostPropertyValues[0].Values[2].IsCleared())
	assert.JSONEq(t, `"Done"`, string(decoded.PostPropertyValues[0].Values[0].Value))
	assert.Equal(t, int64(1234), decoded.PostPropertyValues[0].Values[0].UpdateAt)

	t.Run("omitted when empty", func(t *testing.T) {
		data, err := NewSyncMsg(NewId()).ToJSON()
		require.NoError(t, err)
		assert.NotContains(t, string(data), "post_property_values")
	})
}

func TestSyncMsgPostPropertyValuesXMLRoundTrip(t *testing.T) {
	msg := &SyncMsg{
		Id:                 NewId(),
		ChannelId:          NewId(),
		PostPropertyValues: []*SyncPostPropertyValues{validSyncPostPropertyValues()},
	}

	data, err := xml.MarshalIndent(msg, "", "  ")
	require.NoError(t, err)

	var decoded SyncMsg
	require.NoError(t, xml.Unmarshal(data, &decoded))

	require.Len(t, decoded.PostPropertyValues, 1)
	want := msg.PostPropertyValues[0]
	got := decoded.PostPropertyValues[0]
	assert.Equal(t, want.PostId, got.PostId)
	require.Len(t, got.Values, len(want.Values))
	for i := range want.Values {
		assert.Equal(t, want.Values[i].FieldName, got.Values[i].FieldName)
		assert.Equal(t, want.Values[i].FieldType, got.Values[i].FieldType)
		assert.JSONEq(t, string(want.Values[i].Value), string(got.Values[i].Value))
		assert.Equal(t, want.Values[i].UpdatedBy, got.Values[i].UpdatedBy)
		assert.Equal(t, want.Values[i].UpdateAt, got.Values[i].UpdateAt)
	}
}

func TestSyncResponsePostPropertyValueErrors(t *testing.T) {
	data, err := json.Marshal(SyncResponse{PostPropertyValueErrors: []string{"p1"}})
	require.NoError(t, err)
	assert.Contains(t, string(data), `"post_property_value_errors":["p1"]`)

	data, err = json.Marshal(SyncResponse{})
	require.NoError(t, err)
	assert.NotContains(t, string(data), "post_property_value_errors")
}

func TestSyncPropertyValueTypeHelpers(t *testing.T) {
	for _, ft := range []PropertyFieldType{PropertyFieldTypeSelect, PropertyFieldTypeMultiselect, PropertyFieldTypeRank, PropertyFieldTypeGraph} {
		assert.True(t, SyncPropertyValueUsesOptionNames(ft), ft)
	}
	for _, ft := range []PropertyFieldType{PropertyFieldTypeText, PropertyFieldTypeDate, PropertyFieldTypeUser, PropertyFieldTypeNumber, PropertyFieldTypeCheckbox} {
		assert.False(t, SyncPropertyValueUsesOptionNames(ft), ft)
	}
	assert.True(t, SyncPropertyValueUsesUserIDs(PropertyFieldTypeUser))
	assert.True(t, SyncPropertyValueUsesUserIDs(PropertyFieldTypeMultiuser))
	assert.False(t, SyncPropertyValueUsesUserIDs(PropertyFieldTypeSelect))
}
