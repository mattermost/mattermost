// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package utils

import (
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProgressiveRetry(t *testing.T) {
	var retries int

	type args struct {
		operation func() error
	}
	tests := []struct {
		name            string
		args            args
		wantErr         bool
		expectedRetries int
	}{
		{
			name: "Should fail and return error",
			args: args{
				operation: func() error {
					retries++
					return errors.New("Operation Failed")
				},
			},
			wantErr:         true,
			expectedRetries: 6,
		},
		{
			name: "Should succeed after two retries",
			args: args{
				operation: func() error {
					retries++
					if retries == 2 {
						return nil
					}

					return errors.New("Operation Failed")
				},
			},
			wantErr:         false,
			expectedRetries: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retries = 0

			err := ProgressiveRetry(tt.args.operation)
			if !tt.wantErr {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.expectedRetries, retries)
		})
	}
}

func TestProgressiveRetryPermanent(t *testing.T) {
	t.Run("stops after a permanent error and returns the unwrapped error", func(t *testing.T) {
		retries := 0
		cause := errors.New("not found")

		err := ProgressiveRetry(func() error {
			retries++
			return Permanent(cause)
		})

		require.Error(t, err)
		assert.Same(t, cause, err)
		assert.Equal(t, 1, retries)
	})

	t.Run("stops after a wrapped permanent error", func(t *testing.T) {
		retries := 0
		cause := errors.New("not found")

		err := ProgressiveRetry(func() error {
			retries++
			if retries == 2 {
				return errors.Wrap(Permanent(cause), "wrapped")
			}
			return errors.New("temporary")
		})

		require.Error(t, err)
		assert.Same(t, cause, err)
		assert.Equal(t, 2, retries)
	})

	t.Run("permanent nil is nil", func(t *testing.T) {
		assert.NoError(t, Permanent(nil))
	})
}

func TestCustomProgressiveRetryDoesNotSleepAfterLastAttempt(t *testing.T) {
	retries := 0
	start := time.Now()

	err := CustomProgressiveRetry(func() error {
		retries++
		return errors.New("temporary")
	}, []time.Duration{time.Millisecond, 10 * time.Second})

	require.Error(t, err)
	assert.Equal(t, 2, retries)
	assert.Less(t, time.Since(start), 5*time.Second)
}
