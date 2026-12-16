// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTokenIsExpiredAfter(t *testing.T) {
	const minute = int64(60 * 1000)

	testCases := []struct {
		name       string
		tokenType  string
		ageMillis  int64
		expiryTime int64
		expected   bool
	}{
		{"younger than expiry", TokenTypeGuestMagicLinkInvitation, 30 * minute, 60 * minute, false},
		{"older than expiry", TokenTypeGuestMagicLinkInvitation, 61 * minute, 60 * minute, true},
		{"expiry longer than the type's built-in expiry", TokenTypeGuestMagicLinkInvitation, InvitationExpiryTime + minute, 2 * InvitationExpiryTime, true},
		{"built-in expiry of a shorter-lived type still applies", TokenTypeGuestMagicLink, MagicLinkExpiryTime + minute, 60 * minute, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			token := NewToken(tc.tokenType, "")
			token.CreateAt = GetMillis() - tc.ageMillis
			assert.Equal(t, tc.expected, token.IsExpiredAfter(tc.expiryTime))
		})
	}

	t.Run("nil token is expired", func(t *testing.T) {
		var token *Token
		assert.True(t, token.IsExpiredAfter(60*minute))
	})
}
