// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cleanup_sign_in_events

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestDeleteExpired(t *testing.T) {
	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	cutoff := time.Date(2026, time.September, 9, 12, 0, 0, 0, time.UTC).UnixMilli()

	t.Run("deletes in batches until one comes up short", func(t *testing.T) {
		st := &mocks.SignInEventStore{}
		st.On("DeleteOlderThan", cutoff, 2).Return(int64(2), nil).Twice()
		st.On("DeleteOlderThan", cutoff, 2).Return(int64(1), nil).Once()

		deleted, err := deleteExpired(st, now, 2)
		require.NoError(t, err)
		assert.Equal(t, int64(5), deleted)
		st.AssertExpectations(t)
	})

	t.Run("nothing to delete", func(t *testing.T) {
		st := &mocks.SignInEventStore{}
		st.On("DeleteOlderThan", cutoff, 2).Return(int64(0), nil).Once()

		deleted, err := deleteExpired(st, now, 2)
		require.NoError(t, err)
		assert.Zero(t, deleted)
		st.AssertExpectations(t)
	})

	t.Run("stops at a store error", func(t *testing.T) {
		st := &mocks.SignInEventStore{}
		st.On("DeleteOlderThan", cutoff, 2).Return(int64(2), nil).Once()
		st.On("DeleteOlderThan", cutoff, 2).Return(int64(0), assert.AnError).Once()

		deleted, err := deleteExpired(st, now, 2)
		require.ErrorIs(t, err, assert.AnError)
		assert.Equal(t, int64(2), deleted)
		st.AssertExpectations(t)
	})
}
