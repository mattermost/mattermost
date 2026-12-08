// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package export_passkey_coverage

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestGetData(t *testing.T) {
	pages := map[string][]*model.PasskeyCoverageRow{
		"":      {{Username: "alice"}, {Username: "bob"}},
		"bob":   {{Username: "carol"}},
		"carol": {},
	}
	var asked []string
	next := getData(func(after string, limit int) ([]*model.PasskeyCoverageRow, *model.AppError) {
		assert.Equal(t, pageSize, limit)
		asked = append(asked, after)
		return pages[after], nil
	})

	data := model.StringMap{"requesting_user_id": "admin"}
	var usernames []string
	for {
		rows, nextData, done, err := next(data)
		require.NoError(t, err)
		if done {
			break
		}
		for _, row := range rows {
			usernames = append(usernames, row.(*model.PasskeyCoverageRow).Username)
		}
		data = nextData
	}

	assert.Equal(t, []string{"alice", "bob", "carol"}, usernames)
	assert.Equal(t, []string{"", "bob", "carol"}, asked)
	assert.Equal(t, "admin", data["requesting_user_id"])

	t.Run("a failed page fails the batch", func(t *testing.T) {
		failing := getData(func(string, int) ([]*model.PasskeyCoverageRow, *model.AppError) {
			return nil, model.NewAppError("test", "test", nil, "", http.StatusInternalServerError)
		})
		_, _, done, err := failing(model.StringMap{})
		require.Error(t, err)
		assert.False(t, done)
	})
}
