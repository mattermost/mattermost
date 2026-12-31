// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostSearchResultsJSONHasNextAndTruncated(t *testing.T) {
	decode := func(t *testing.T, results *PostSearchResults) map[string]any {
		t.Helper()
		js, err := results.ToJSON()
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal([]byte(js), &fields))
		return fields
	}

	t.Run("omitted when unknown and not truncated", func(t *testing.T) {
		fields := decode(t, MakePostSearchResults(NewPostList(), nil))
		assert.NotContains(t, fields, "has_next")
		assert.NotContains(t, fields, "truncated")
	})

	t.Run("has_next false is sent, not omitted", func(t *testing.T) {
		results := MakePostSearchResults(NewPostList(), nil)
		results.HasNext = NewPointer(false)
		fields := decode(t, results)
		assert.Equal(t, false, fields["has_next"])
	})

	t.Run("included when set", func(t *testing.T) {
		results := MakePostSearchResults(NewPostList(), nil)
		results.HasNext = NewPointer(true)
		results.Truncated = true
		fields := decode(t, results)
		assert.Equal(t, true, fields["has_next"])
		assert.Equal(t, true, fields["truncated"])
	})

	t.Run("ForPlugin keeps both", func(t *testing.T) {
		results := MakePostSearchResults(NewPostList(), nil)
		results.HasNext = NewPointer(true)
		results.Truncated = true
		forPlugin := results.ForPlugin()
		require.NotNil(t, forPlugin.HasNext)
		assert.True(t, *forPlugin.HasNext)
		assert.True(t, forPlugin.Truncated)
	})
}
