// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGuestAccountsSettingsMagicLinkInvitationExpiryMinutes(t *testing.T) {
	t.Run("defaults to 48 hours", func(t *testing.T) {
		s := GuestAccountsSettings{}
		s.SetDefaults()
		require.NotNil(t, s.MagicLinkInvitationExpiryMinutes)
		assert.Equal(t, 2880, *s.MagicLinkInvitationExpiryMinutes)
		assert.Nil(t, s.IsValid())
	})

	testCases := []struct {
		name    string
		minutes int
		valid   bool
	}{
		{"zero", 0, false},
		{"negative", -5, false},
		{"minimum", 1, true},
		{"one hour", 60, true},
		{"maximum", 2880, true},
		{"above maximum", 2881, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := GuestAccountsSettings{}
			s.SetDefaults()
			s.MagicLinkInvitationExpiryMinutes = NewPointer(tc.minutes)

			appErr := s.IsValid()
			if tc.valid {
				assert.Nil(t, appErr)
			} else {
				require.NotNil(t, appErr)
				assert.Equal(t, "model.config.is_valid.guest_accounts.magic_link_invitation_expiry_minutes.app_error", appErr.Id)
			}
		})
	}
}
