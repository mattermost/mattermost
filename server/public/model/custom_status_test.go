// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCustomStatusAreDurationAndExpirationTimeValid(t *testing.T) {
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Hour)

	testCases := []struct {
		name      string
		duration  string
		expiresAt time.Time
		valid     bool
	}{
		{name: "no duration and no expiry", duration: "", expiresAt: time.Time{}, valid: true},
		{name: "no duration and a future expiry", duration: "", expiresAt: future, valid: true},
		{name: "no duration and a past expiry", duration: "", expiresAt: past, valid: false},
		{name: "thirty_minutes without expiry", duration: "thirty_minutes", expiresAt: time.Time{}, valid: true},
		{name: "one_hour without expiry", duration: "one_hour", expiresAt: time.Time{}, valid: true},
		{name: "four_hours without expiry", duration: "four_hours", expiresAt: time.Time{}, valid: true},
		{name: "one_hour with a future expiry", duration: "one_hour", expiresAt: future, valid: true},
		{name: "one_hour with a past expiry", duration: "one_hour", expiresAt: past, valid: false},
		{name: "today without expiry", duration: "today", expiresAt: time.Time{}, valid: false},
		{name: "this_week without expiry", duration: "this_week", expiresAt: time.Time{}, valid: false},
		{name: "date_and_time without expiry", duration: "date_and_time", expiresAt: time.Time{}, valid: false},
		{name: "today with a future expiry", duration: "today", expiresAt: future, valid: true},
		{name: "unknown duration without expiry", duration: "two_days", expiresAt: time.Time{}, valid: false},
		{name: "unknown duration with a future expiry", duration: "two_days", expiresAt: future, valid: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cs := &CustomStatus{Emoji: "calendar", Duration: tc.duration, ExpiresAt: tc.expiresAt}
			assert.Equal(t, tc.valid, cs.AreDurationAndExpirationTimeValid())
		})
	}
}

func TestCustomStatusPreSave(t *testing.T) {
	t.Run("sets the expiry for a fixed-length duration without one", func(t *testing.T) {
		for duration, length := range map[string]time.Duration{
			"thirty_minutes": 30 * time.Minute,
			"one_hour":       time.Hour,
			"four_hours":     4 * time.Hour,
		} {
			t.Run(duration, func(t *testing.T) {
				before := time.Now().Add(length).Truncate(time.Minute)
				cs := &CustomStatus{Emoji: "calendar", Duration: duration}
				cs.PreSave()
				after := time.Now().Add(length)

				assert.Equal(t, duration, cs.Duration)
				assert.False(t, cs.ExpiresAt.Before(before), "expiry %v is before %v", cs.ExpiresAt, before)
				assert.False(t, cs.ExpiresAt.After(after), "expiry %v is after %v", cs.ExpiresAt, after)
				assert.Zero(t, cs.ExpiresAt.Second())
				assert.Zero(t, cs.ExpiresAt.Nanosecond())
			})
		}
	})

	t.Run("keeps an expiry that was provided", func(t *testing.T) {
		expiresAt := time.Now().Add(10 * time.Minute)
		cs := &CustomStatus{Emoji: "calendar", Duration: "one_hour", ExpiresAt: expiresAt}
		cs.PreSave()
		assert.True(t, expiresAt.Equal(cs.ExpiresAt))
	})

	t.Run("leaves a timezone-dependent duration without an expiry unchanged", func(t *testing.T) {
		cs := &CustomStatus{Emoji: "calendar", Duration: "today"}
		cs.PreSave()
		assert.True(t, cs.ExpiresAt.IsZero())
	})

	t.Run("leaves a status without duration or expiry unchanged", func(t *testing.T) {
		cs := &CustomStatus{Emoji: "calendar"}
		cs.PreSave()
		assert.Empty(t, cs.Duration)
		assert.True(t, cs.ExpiresAt.IsZero())
	})

	t.Run("sets date_and_time for a future expiry without a duration", func(t *testing.T) {
		cs := &CustomStatus{Emoji: "calendar", ExpiresAt: time.Now().Add(time.Hour)}
		cs.PreSave()
		assert.Equal(t, "date_and_time", cs.Duration)
	})
}
