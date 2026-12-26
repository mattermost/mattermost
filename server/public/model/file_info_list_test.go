// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileInfoListJSONHasNextAndTruncated(t *testing.T) {
	decode := func(t *testing.T, list *FileInfoList) map[string]any {
		t.Helper()
		b, err := json.Marshal(list)
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(b, &fields))
		return fields
	}

	t.Run("omitted when unknown and not truncated", func(t *testing.T) {
		fields := decode(t, NewFileInfoList())
		assert.NotContains(t, fields, "has_next")
		assert.NotContains(t, fields, "truncated")
	})

	t.Run("has_next false is sent, not omitted", func(t *testing.T) {
		list := NewFileInfoList()
		list.HasNext = NewPointer(false)
		assert.Equal(t, false, decode(t, list)["has_next"])
	})

	t.Run("included when set", func(t *testing.T) {
		list := NewFileInfoList()
		list.HasNext = NewPointer(true)
		list.Truncated = true
		fields := decode(t, list)
		assert.Equal(t, true, fields["has_next"])
		assert.Equal(t, true, fields["truncated"])
	})
}
