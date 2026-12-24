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

func newOverlayTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	cfg := &model.Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.SessionLengthWebInHours = 100
	*cfg.ServiceSettings.SessionLengthMobileInHours = 200
	*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
	data, err := marshalConfig(cfg)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, data, 0600))

	fs, err := NewFileStore(path, false)
	require.NoError(t, err)
	store, err := NewStoreFromBacking(fs, nil, false)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return store, path
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}

func TestStoreOverlay(t *testing.T) {
	overlay := Overlay{
		"ServiceSettings.SessionLengthWebInHours":          300,
		"ServiceSettings.SessionLengthMobileInHours":       400,
		"ServiceSettings.EnforceMultifactorAuthentication": true,
	}

	t.Run("lays values over the stored config under environment variables", func(t *testing.T) {
		t.Setenv("MM_SERVICESETTINGS_SESSIONLENGTHMOBILEINHOURS", "7")
		store, _ := newOverlayTestStore(t)
		require.Equal(t, 7, *store.Get().ServiceSettings.SessionLengthMobileInHours)

		require.NoError(t, store.SetOverlay(overlay))

		cfg := store.Get()
		assert.Equal(t, 300, *cfg.ServiceSettings.SessionLengthWebInHours, "the overlay over config")
		assert.Equal(t, 7, *cfg.ServiceSettings.SessionLengthMobileInHours, "the environment over the overlay")
		assert.True(t, *cfg.ServiceSettings.EnforceMultifactorAuthentication)

		stored := store.GetNoEnv()
		assert.Equal(t, 100, *stored.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 200, *stored.ServiceSettings.SessionLengthMobileInHours)
		assert.False(t, *stored.ServiceSettings.EnforceMultifactorAuthentication)

		removed := store.RemoveEnvironmentOverrides(cfg)
		assert.Equal(t, 100, *removed.ServiceSettings.SessionLengthWebInHours, "what is sent to peers is the stored value")
		assert.Equal(t, 200, *removed.ServiceSettings.SessionLengthMobileInHours)
	})

	t.Run("writes nothing to the backing store", func(t *testing.T) {
		store, path := newOverlayTestStore(t)
		before := readFile(t, path)

		require.NoError(t, store.SetOverlay(overlay))
		assert.Equal(t, before, readFile(t, path))

		require.NoError(t, store.Load())
		assert.Equal(t, before, readFile(t, path), "reloading keeps the file as it is")
		assert.Equal(t, 300, *store.Get().ServiceSettings.SessionLengthWebInHours, "and keeps the overlay")

		require.NoError(t, store.SetOverlay(nil))
		assert.Equal(t, before, readFile(t, path))
	})

	t.Run("saving config keeps the stored value of an overlaid setting", func(t *testing.T) {
		store, path := newOverlayTestStore(t)
		require.NoError(t, store.SetOverlay(overlay))

		cfg := store.Get().Clone()
		*cfg.ServiceSettings.SessionLengthSSOInHours = 9
		_, newCfg, err := store.Set(cfg)
		require.NoError(t, err)

		assert.Equal(t, 300, *newCfg.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 300, *store.Get().ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 9, *store.Get().ServiceSettings.SessionLengthSSOInHours)

		file := getActualFileConfig(t, path)
		assert.Equal(t, 100, *file.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 200, *file.ServiceSettings.SessionLengthMobileInHours)
		assert.False(t, *file.ServiceSettings.EnforceMultifactorAuthentication)
		assert.Equal(t, 9, *file.ServiceSettings.SessionLengthSSOInHours)
	})

	t.Run("saving a change to an overlaid setting needs an overlay writer", func(t *testing.T) {
		store, path := newOverlayTestStore(t)
		require.NoError(t, store.SetOverlay(overlay))
		before := readFile(t, path)

		cfg := store.Get().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 1
		_, _, err := store.Set(cfg)
		require.Error(t, err)
		assert.Equal(t, 300, *store.Get().ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, before, readFile(t, path))
	})

	t.Run("a nil overlay runs on the stored config", func(t *testing.T) {
		store, _ := newOverlayTestStore(t)
		require.NoError(t, store.SetOverlay(overlay))
		require.NoError(t, store.SetOverlay(nil))
		assert.Equal(t, 100, *store.Get().ServiceSettings.SessionLengthWebInHours)
		assert.False(t, *store.Get().ServiceSettings.EnforceMultifactorAuthentication)
	})

	t.Run("listeners hear a change and only a change", func(t *testing.T) {
		store, _ := newOverlayTestStore(t)
		var calls []int
		store.AddListener(func(oldCfg, newCfg *model.Config) {
			calls = append(calls, *newCfg.ServiceSettings.SessionLengthWebInHours)
		})

		require.NoError(t, store.SetOverlay(overlay))
		require.NoError(t, store.SetOverlay(overlay))
		require.NoError(t, store.SetOverlay(Overlay{"ServiceSettings.SessionLengthWebInHours": 100}))
		assert.Equal(t, []int{300, 100}, calls)
	})

	t.Run("keeps the feature flags in effect", func(t *testing.T) {
		store, _ := newOverlayTestStore(t)
		store.config.FeatureFlags.MultiAuthPolicy = true
		require.NoError(t, store.SetOverlay(overlay))
		assert.True(t, store.Get().FeatureFlags.MultiAuthPolicy)
	})

	t.Run("a bad overlay changes nothing", func(t *testing.T) {
		store, _ := newOverlayTestStore(t)
		require.NoError(t, store.SetOverlay(overlay))

		for name, bad := range map[string]Overlay{
			"unknown section":   {"NoSuchSettings.Value": 1},
			"unknown setting":   {"ServiceSettings.NoSuchValue": 1},
			"not a section":     {"ServiceSettings.SiteURL.Value": "x"},
			"wrong type":        {"ServiceSettings.SessionLengthWebInHours": "300"},
			"no value":          {"ServiceSettings.SessionLengthWebInHours": nil},
			"invalid config":    {"ServiceSettings.MaxEmailInvitationsPerUserPerHour": -1},
			"converted wrongly": {"ServiceSettings.SessionLengthWebInHours": int64(300)},
			"bool for a number": {"ServiceSettings.SessionLengthWebInHours": true},
		} {
			t.Run(name, func(t *testing.T) {
				require.Error(t, store.SetOverlay(bad))
				assert.Equal(t, 300, *store.Get().ServiceSettings.SessionLengthWebInHours)
				assert.Equal(t, overlay, store.overlay)
			})
		}
	})

	t.Run("a stored config missing an overlaid section still takes the overlay", func(t *testing.T) {
		cfg := &model.Config{}
		applied, err := applyOverlay(cfg, Overlay{"ServiceSettings.SessionLengthWebInHours": 5})
		require.NoError(t, err)
		assert.Equal(t, 5, *applied.ServiceSettings.SessionLengthWebInHours)
		assert.Nil(t, cfg.ServiceSettings.SessionLengthWebInHours, "the input is not changed")

		removed, err := removeOverlay(applied, cfg, Overlay{"ServiceSettings.SessionLengthWebInHours": 5})
		require.NoError(t, err)
		assert.Equal(t, 0, *removed.ServiceSettings.SessionLengthWebInHours)

		_, err = removeOverlay(applied, cfg, Overlay{"ServiceSettings.NoSuchValue": 5})
		require.Error(t, err)
	})
}
