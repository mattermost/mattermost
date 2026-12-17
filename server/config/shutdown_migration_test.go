// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestShutdownSettingsMigrationAndFreshDefaults(t *testing.T) {
	t.Run("fresh config with no prior file gets safe defaults and persists them", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")

		fs, err := NewFileStore(path, true)
		require.NoError(t, err)
		store, err := NewStoreFromBacking(fs, nil, false)
		require.NoError(t, err)
		defer store.Close()

		cfg := store.Get()
		require.NotNil(t, cfg.ServiceSettings.ShutdownDelaySeconds)
		require.NotNil(t, cfg.ServiceSettings.WebSocketDrainSeconds)
		require.NotNil(t, cfg.ServiceSettings.ShutdownTimeoutSeconds)
		assert.Equal(t, model.ServiceSettingsDefaultShutdownDelaySeconds, *cfg.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, model.ServiceSettingsDefaultWebSocketDrainSeconds, *cfg.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, model.ServiceSettingsDefaultShutdownTimeoutSeconds, *cfg.ServiceSettings.ShutdownTimeoutSeconds)

		// Persisted on disk so subsequent starts keep the safe defaults.
		onDisk := getActualFileConfig(t, path)
		require.NotNil(t, onDisk.ServiceSettings.ShutdownDelaySeconds)
		require.NotNil(t, onDisk.ServiceSettings.WebSocketDrainSeconds)
		require.NotNil(t, onDisk.ServiceSettings.ShutdownTimeoutSeconds)
		assert.Equal(t, 5, *onDisk.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 10, *onDisk.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 15, *onDisk.ServiceSettings.ShutdownTimeoutSeconds)

		// Reloading from the persisted file keeps 5, 10, 15.
		fs2, err := NewFileStore(path, false)
		require.NoError(t, err)
		store2, err := NewStoreFromBacking(fs2, nil, false)
		require.NoError(t, err)
		defer store2.Close()

		cfg2 := store2.Get()
		assert.Equal(t, 5, *cfg2.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 10, *cfg2.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 15, *cfg2.ServiceSettings.ShutdownTimeoutSeconds)
	})

	t.Run("existing config.json missing shutdown keys migrates to 0, 0, 1 and persists for next start", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		legacyJSON := `{"ServiceSettings": {"SiteURL": "https://example.mattermost.com"}}`
		require.NoError(t, os.WriteFile(path, []byte(legacyJSON), 0600))

		fs, err := NewFileStore(path, false)
		require.NoError(t, err)
		store, err := NewStoreFromBacking(fs, nil, false)
		require.NoError(t, err)
		defer store.Close()

		cfg := store.Get()
		require.NotNil(t, cfg.ServiceSettings.ShutdownDelaySeconds)
		require.NotNil(t, cfg.ServiceSettings.WebSocketDrainSeconds)
		require.NotNil(t, cfg.ServiceSettings.ShutdownTimeoutSeconds)
		assert.Equal(t, 0, *cfg.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 0, *cfg.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 1, *cfg.ServiceSettings.ShutdownTimeoutSeconds)

		// Migration must write the legacy values back to config.json.
		onDisk := getActualFileConfig(t, path)
		require.NotNil(t, onDisk.ServiceSettings.ShutdownDelaySeconds)
		require.NotNil(t, onDisk.ServiceSettings.WebSocketDrainSeconds)
		require.NotNil(t, onDisk.ServiceSettings.ShutdownTimeoutSeconds)
		assert.Equal(t, 0, *onDisk.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 0, *onDisk.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 1, *onDisk.ServiceSettings.ShutdownTimeoutSeconds)

		// Next start reads the migrated values and matches pre-drain behavior.
		fs2, err := NewFileStore(path, false)
		require.NoError(t, err)
		store2, err := NewStoreFromBacking(fs2, nil, false)
		require.NoError(t, err)
		defer store2.Close()

		cfg2 := store2.Get()
		assert.Equal(t, 0, *cfg2.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 0, *cfg2.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 1, *cfg2.ServiceSettings.ShutdownTimeoutSeconds)
	})

	t.Run("existing config.json with partial shutdown keys preserves set values and migrates missing ones", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		partialJSON := `{"ServiceSettings": {"SiteURL": "https://example.mattermost.com", "ShutdownDelaySeconds": 3}}`
		require.NoError(t, os.WriteFile(path, []byte(partialJSON), 0600))

		fs, err := NewFileStore(path, false)
		require.NoError(t, err)
		store, err := NewStoreFromBacking(fs, nil, false)
		require.NoError(t, err)
		defer store.Close()

		cfg := store.Get()
		assert.Equal(t, 3, *cfg.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 0, *cfg.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 1, *cfg.ServiceSettings.ShutdownTimeoutSeconds)
	})

	t.Run("existing config.json with all shutdown keys set preserves explicit values", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		explicitJSON := `{"ServiceSettings": {"SiteURL": "https://example.mattermost.com", "ShutdownDelaySeconds": 7, "WebSocketDrainSeconds": 12, "ShutdownTimeoutSeconds": 20}}`
		require.NoError(t, os.WriteFile(path, []byte(explicitJSON), 0600))

		fs, err := NewFileStore(path, false)
		require.NoError(t, err)
		store, err := NewStoreFromBacking(fs, nil, false)
		require.NoError(t, err)
		defer store.Close()

		cfg := store.Get()
		assert.Equal(t, 7, *cfg.ServiceSettings.ShutdownDelaySeconds)
		assert.Equal(t, 12, *cfg.ServiceSettings.WebSocketDrainSeconds)
		assert.Equal(t, 20, *cfg.ServiceSettings.ShutdownTimeoutSeconds)
	})
}
