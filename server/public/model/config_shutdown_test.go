// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceSettingsShutdownDefaultsAndValidation(t *testing.T) {
	cfg := &Config{}
	cfg.SetDefaults()

	require.NotNil(t, cfg.ServiceSettings.ShutdownDelaySeconds)
	require.NotNil(t, cfg.ServiceSettings.WebSocketDrainSeconds)
	require.NotNil(t, cfg.ServiceSettings.ShutdownTimeoutSeconds)

	assert.Equal(t, 10, *cfg.ServiceSettings.ShutdownDelaySeconds)
	assert.Equal(t, 10, *cfg.ServiceSettings.WebSocketDrainSeconds)
	assert.Equal(t, 15, *cfg.ServiceSettings.ShutdownTimeoutSeconds)
	assert.Nil(t, cfg.IsValid())

	t.Run("negative ShutdownDelaySeconds is invalid", func(t *testing.T) {
		c := cfg.Clone()
		c.ServiceSettings.ShutdownDelaySeconds = new(-1)
		assert.NotNil(t, c.IsValid())
	})

	t.Run("negative WebSocketDrainSeconds is invalid", func(t *testing.T) {
		c := cfg.Clone()
		c.ServiceSettings.WebSocketDrainSeconds = new(-1)
		assert.NotNil(t, c.IsValid())
	})

	t.Run("zero ShutdownTimeoutSeconds is invalid", func(t *testing.T) {
		c := cfg.Clone()
		c.ServiceSettings.ShutdownTimeoutSeconds = new(0)
		assert.NotNil(t, c.IsValid())
	})
}
