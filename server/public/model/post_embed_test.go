// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"bytes"
	"encoding/gob"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePostEntityMapPreviews(t *testing.T) {
	valid := MapPreviewEmbedData{
		Title:          "Track Alpha",
		Kind:           "cot",
		EntityTypeID:   "cot",
		EntityValue:    "uid-1",
		PostID:         "forged-post-id",
		StaticImageURL: "javascript:alert(1)",
		Bounds:         &[4]float64{-1, -1, 1, 1},
		Points:         []EntityCardPin{{Lat: 1, Lon: 2}, {Lat: 99, Lon: 2}},
		Rings: [][]EntityCardPin{
			{{Lat: 0, Lon: 0}, {Lat: 0, Lon: 1}, {Lat: 1, Lon: 1}},
			{{Lat: 0, Lon: 0}},
		},
		Lines: [][]EntityCardPin{
			{{Lat: 2, Lon: 2}, {Lat: 3, Lon: 3}},
			{{Lat: 2, Lon: 2}},
		},
	}

	t.Run("normalizes and pins the post id", func(t *testing.T) {
		out := ParsePostEntityMapPreviews([]MapPreviewEmbedData{valid}, "realpostid")
		require.Len(t, out, 1)
		assert.Equal(t, "realpostid", out[0].PostID)
		assert.Empty(t, out[0].StaticImageURL)
		require.Len(t, out[0].Points, 1)
		require.Len(t, out[0].Rings, 1)
		require.Len(t, out[0].Lines, 1)
		assert.NotNil(t, out[0].Bounds)
	})

	t.Run("accepts the JSON shape stored in post props", func(t *testing.T) {
		encoded, err := json.Marshal([]MapPreviewEmbedData{valid})
		require.NoError(t, err)

		var generic any
		require.NoError(t, json.Unmarshal(encoded, &generic))
		assert.Len(t, ParsePostEntityMapPreviews(generic, "p"), 1)
		assert.Len(t, ParsePostEntityMapPreviews(string(encoded), "p"), 1)
		assert.Len(t, ParsePostEntityMapPreviews(json.RawMessage(encoded), "p"), 1)
	})

	t.Run("drops unknown kinds and entries without identity", func(t *testing.T) {
		badKind := valid
		badKind.Kind = "script"
		noValue := valid
		noValue.EntityValue = " "
		noTitle := valid
		noTitle.Title = ""
		assert.Empty(t, ParsePostEntityMapPreviews([]MapPreviewEmbedData{badKind, noValue, noTitle}, "p"))
	})

	t.Run("caps the number of previews", func(t *testing.T) {
		out := ParsePostEntityMapPreviews([]MapPreviewEmbedData{valid, valid, valid, valid}, "p")
		assert.Len(t, out, maxPostMapPreviews)
	})

	t.Run("rejects empty and malformed input", func(t *testing.T) {
		assert.Nil(t, ParsePostEntityMapPreviews(nil, "p"))
		assert.Nil(t, ParsePostEntityMapPreviews("", "p"))
		assert.Nil(t, ParsePostEntityMapPreviews("{not json", "p"))
		assert.Nil(t, ParsePostEntityMapPreviews(42, "p"))
	})
}

func TestEntityMapPreviewsPropIsCoreProtected(t *testing.T) {
	forged := []any{map[string]any{"title": "x"}}

	post := &Post{Message: "m", Props: StringInterface{PostPropsEntityMapPreviews: forged}}
	post.SanitizeProps()
	assert.Nil(t, post.GetProp(PostPropsEntityMapPreviews))

	flagged := &Post{Message: "m", Props: StringInterface{PostPropsEntityMapPreviews: forged}}
	assert.Contains(t, flagged.ContainsIntegrationsReservedProps(), PostPropsEntityMapPreviews)
}

func TestNormalizeEntityMapPreviewsPropIsDecodableByPluginsWithoutThePreviewTypes(t *testing.T) {
	gob.Register([]any{})
	gob.Register(map[string]any{})

	typed := []MapPreviewEmbedData{{
		Title:        "Track Alpha",
		Kind:         "cot",
		EntityTypeID: "cot",
		EntityValue:  "uid-1",
		Bounds:       &[4]float64{-1, -1, 1, 1},
		Points:       []EntityCardPin{{Lat: 1, Lon: 2}},
	}}
	encodeProps := func(value any) error {
		return gob.NewEncoder(&bytes.Buffer{}).Encode(StringInterface{PostPropsEntityMapPreviews: value})
	}

	require.Error(t, encodeProps(typed), "a typed slice needs the preview types registered on the receiving side")

	normalized := NormalizeEntityMapPreviewsProp(typed)
	require.NoError(t, encodeProps(normalized))

	parsed := ParsePostEntityMapPreviews(normalized, "postid00000000000000000000")
	require.Len(t, parsed, 1)
	assert.Equal(t, "Track Alpha", parsed[0].Title)
	assert.Equal(t, &[4]float64{-1, -1, 1, 1}, parsed[0].Bounds)
	assert.Equal(t, []EntityCardPin{{Lat: 1, Lon: 2}}, parsed[0].Points)

	assert.Nil(t, NormalizeEntityMapPreviewsProp(nil))
}
