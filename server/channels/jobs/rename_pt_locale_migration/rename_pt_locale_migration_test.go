// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package rename_pt_locale_migration

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
)

func TestDoRenamePtLocaleMigrationBatch(t *testing.T) {
	t.Run("failure renaming a batch", func(t *testing.T) {
		mockStore := &storetest.Store{}
		t.Cleanup(func() { mockStore.AssertExpectations(t) })
		mockStore.UserStore.On("RenameLocale", "pt", "pt-PT", batchSize).Return(int64(0), errors.New("failure"))

		data, done, err := doRenamePtLocaleMigrationBatch(nil, mockStore)
		require.EqualError(t, err, "failed to rename the pt locale: failure")
		assert.False(t, done)
		assert.Nil(t, data)
	})

	t.Run("a batch moved users", func(t *testing.T) {
		mockStore := &storetest.Store{}
		t.Cleanup(func() { mockStore.AssertExpectations(t) })
		mockStore.UserStore.On("RenameLocale", "pt", "pt-PT", batchSize).Return(int64(batchSize), nil)

		data, done, err := doRenamePtLocaleMigrationBatch(nil, mockStore)
		require.NoError(t, err)
		assert.False(t, done)
		assert.Nil(t, data)
	})

	t.Run("no users left to move", func(t *testing.T) {
		mockStore := &storetest.Store{}
		t.Cleanup(func() { mockStore.AssertExpectations(t) })
		mockStore.UserStore.On("RenameLocale", "pt", "pt-PT", batchSize).Return(int64(0), nil)
		mockStore.UserStore.On("ClearCaches").Return()

		data, done, err := doRenamePtLocaleMigrationBatch(nil, mockStore)
		require.NoError(t, err)
		assert.True(t, done)
		assert.Nil(t, data)
	})
}
