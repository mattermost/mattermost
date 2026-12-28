// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package utils

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// values returns a JSON array of n numbers, which the check counts as n values.
func values(n int) string {
	return "[" + strings.TrimSuffix(strings.Repeat("1,", n), ",") + "]"
}

// objects returns a JSON array of n empty objects, which the check counts as 3n values: two for
// each object and one for the array or comma before it.
func objects(n int) string {
	return "[" + strings.TrimSuffix(strings.Repeat("{},", n), ",") + "]"
}

// nestedObjects returns a JSON array of chains of ten one-member objects nested in one another,
// padded with numbers so the check counts exactly n values. Each chain counts 21: two per object
// and one for its comma.
func nestedObjects(n int) string {
	chains := (n - 1) / 21
	return "[" + strings.Repeat(strings.Repeat(`{"":`, 10)+"0"+strings.Repeat("}", 10)+",", chains) +
		strings.TrimPrefix(values(n-21*chains), "[")
}

func TestCheckJSONValues(t *testing.T) {
	t.Run("at the limit", func(t *testing.T) {
		assert.NoError(t, CheckJSONValues([]byte(values(MaxJSONValues))))
	})

	t.Run("one over the limit", func(t *testing.T) {
		assert.ErrorIs(t, CheckJSONValues([]byte(values(MaxJSONValues+1))), ErrJSONTooComplex)
	})

	t.Run("each object counts twice and each comma once", func(t *testing.T) {
		assert.NoError(t, CheckJSONValues([]byte(objects(MaxJSONValues/3))))
		assert.ErrorIs(t, CheckJSONValues([]byte(objects(MaxJSONValues/3+1))), ErrJSONTooComplex)
	})

	t.Run("nested objects one over the limit are rejected", func(t *testing.T) {
		assert.NoError(t, CheckJSONValues([]byte(nestedObjects(MaxJSONValues))))
		assert.ErrorIs(t, CheckJSONValues([]byte(nestedObjects(MaxJSONValues+1))), ErrJSONTooComplex)
	})

	t.Run("nesting at the depth limit passes", func(t *testing.T) {
		deep := strings.Repeat(`{"a":[`, MaxJSONDepth/2) + strings.Repeat("]}", MaxJSONDepth/2)
		assert.NoError(t, CheckJSONValues([]byte(deep)))
	})

	t.Run("nesting one level over the depth limit is rejected", func(t *testing.T) {
		deep := strings.Repeat("[", MaxJSONDepth+1) + strings.Repeat("]", MaxJSONDepth+1)
		assert.ErrorIs(t, CheckJSONValues([]byte(deep)), ErrJSONTooComplex)
	})

	t.Run("closed levels no longer count toward the depth", func(t *testing.T) {
		inner := strings.Repeat("[", MaxJSONDepth-1) + strings.Repeat("]", MaxJSONDepth-1)
		assert.NoError(t, CheckJSONValues([]byte("["+inner+","+inner+"]")))
	})

	t.Run("unbalanced closers do not allow deeper nesting", func(t *testing.T) {
		deep := strings.Repeat("]", 10) + strings.Repeat("[", MaxJSONDepth+1)
		assert.ErrorIs(t, CheckJSONValues([]byte(deep)), ErrJSONTooComplex)
	})

	t.Run("brackets and commas inside strings are not counted", func(t *testing.T) {
		brackets := strings.Repeat("{[,", MaxJSONValues)
		assert.NoError(t, CheckJSONValues([]byte(`{"text":"`+brackets+`"}`)))
	})

	t.Run("escaped quotes do not end a string", func(t *testing.T) {
		brackets := strings.Repeat(`\"{[,`, MaxJSONValues)
		assert.NoError(t, CheckJSONValues([]byte(`{"text":"`+brackets+`"}`)))
	})

	t.Run("an escaped backslash before a quote ends the string", func(t *testing.T) {
		body := `{"a":"\\",` + strings.TrimPrefix(values(MaxJSONValues), "[")
		assert.ErrorIs(t, CheckJSONValues([]byte(body)), ErrJSONTooComplex)
	})

	t.Run("an array of scalars over the limit is rejected", func(t *testing.T) {
		ids := `"` + strings.Repeat(`abc","`, MaxJSONValues) + `abc"`
		assert.ErrorIs(t, CheckJSONValues([]byte(`{"user_ids":[`+ids+`]}`)), ErrJSONTooComplex)
	})

	t.Run("a thousand user IDs pass", func(t *testing.T) {
		ids := make([]string, 1000)
		for i := range ids {
			ids[i] = model.NewId()
		}
		assert.NoError(t, CheckJSONValues([]byte(`{"user_ids":["`+strings.Join(ids, `","`)+`"]}`)))
	})

	t.Run("invalid JSON under the limit passes", func(t *testing.T) {
		assert.NoError(t, CheckJSONValues([]byte(`{"a":[}`)))
		assert.NoError(t, CheckJSONValues(nil))
	})
}

func TestReadJSONBody(t *testing.T) {
	data, err := ReadJSONBody(strings.NewReader(`{"a":1}`))
	require.NoError(t, err)
	assert.Equal(t, `{"a":1}`, string(data))

	_, err = ReadJSONBody(strings.NewReader(values(MaxJSONValues + 1)))
	assert.ErrorIs(t, err, ErrJSONTooComplex)
}
