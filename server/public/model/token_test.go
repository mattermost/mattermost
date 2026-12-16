// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTokenIsExpiredWithConfig(t *testing.T) {
	const minute = int64(60 * 1000)

	testCases := []struct {
		name          string
		tokenType     string
		ageMillis     int64
		expiryMinutes int
		expected      bool
	}{
		{"guest magic link invitation within shortened expiry", TokenTypeGuestMagicLinkInvitation, 30 * minute, 60, false},
		{"guest magic link invitation past shortened expiry", TokenTypeGuestMagicLinkInvitation, 61 * minute, 60, true},
		{"default expiry keeps 48 hours", TokenTypeGuestMagicLinkInvitation, 61 * minute, MagicLinkInvitationExpiryMinutesMax, false},
		{"guest magic link invitation past built-in expiry", TokenTypeGuestMagicLinkInvitation, InvitationExpiryTime + minute, MagicLinkInvitationExpiryMinutesMax, true},
		{"guest invitation ignores the setting", TokenTypeGuestInvitation, 61 * minute, 60, false},
		{"team invitation ignores the setting", TokenTypeTeamInvitation, 61 * minute, 60, false},
		{"guest magic link keeps its built-in expiry", TokenTypeGuestMagicLink, MagicLinkExpiryTime + minute, 60, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			*cfg.GuestAccountsSettings.MagicLinkInvitationExpiryMinutes = tc.expiryMinutes

			token := NewToken(tc.tokenType, "")
			token.CreateAt = GetMillis() - tc.ageMillis
			assert.Equal(t, tc.expected, token.IsExpiredWithConfig(cfg))
		})
	}

	t.Run("nil token is expired", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		var token *Token
		assert.True(t, token.IsExpiredWithConfig(cfg))
	})
}
