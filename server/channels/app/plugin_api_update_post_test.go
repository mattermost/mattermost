// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestPluginAPIUpdatePostNilPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	api := th.SetupPluginAPI()

	testCases := []struct {
		name   string
		update func() (*model.Post, *model.AppError)
	}{
		{
			name: "UpdatePost",
			update: func() (*model.Post, *model.AppError) {
				return api.UpdatePost(nil)
			},
		},
		{
			name: "UpdatePostWithOptions with nil options",
			update: func() (*model.Post, *model.AppError) {
				return api.UpdatePostWithOptions(nil, nil)
			},
		},
		{
			name: "UpdatePostWithOptions with empty options",
			update: func() (*model.Post, *model.AppError) {
				return api.UpdatePostWithOptions(nil, &model.UpdatePostOptions{})
			},
		},
		{
			name: "UpdatePostWithOptions allowing mm blocks actions update",
			update: func() (*model.Post, *model.AppError) {
				return api.UpdatePostWithOptions(nil, &model.UpdatePostOptions{AllowMmBlocksActionsUpdate: true})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				post   *model.Post
				appErr *model.AppError
			)
			require.NotPanics(t, func() {
				post, appErr = tc.update()
			})

			assert.Nil(t, post)
			require.NotNil(t, appErr)
			assert.Equal(t, "plugin.api.update_post.nil_post.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		})
	}
}
