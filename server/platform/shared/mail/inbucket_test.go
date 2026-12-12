// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package mail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseEmail(t *testing.T) {
	t.Run("returns the local part", func(t *testing.T) {
		mailbox, err := ParseEmail("success_abc@simulator.amazonses.com")
		require.NoError(t, err)
		assert.Equal(t, "success_abc", mailbox)
	})

	t.Run("rejects a plus address", func(t *testing.T) {
		_, err := ParseEmail("success+abc@simulator.amazonses.com")
		require.Error(t, err)
	})

	t.Run("rejects an address without @", func(t *testing.T) {
		_, err := ParseEmail("success_abc")
		require.Error(t, err)
	})
}
