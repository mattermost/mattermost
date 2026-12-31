// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

type fakeOverlayWriter struct {
	err      error
	written  []Overlay
	notified []Overlay
}

func (w *fakeOverlayWriter) WriteOverlay(changes Overlay) error {
	if w.err != nil {
		return w.err
	}
	w.written = append(w.written, changes)
	return nil
}

func (w *fakeOverlayWriter) OverlayWritten(changes Overlay) {
	w.notified = append(w.notified, changes)
}

func newReadOnlyOverlayTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	cfg := &model.Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.SessionLengthWebInHours = 100
	*cfg.ClusterSettings.Enable = true
	*cfg.ClusterSettings.ReadOnlyConfig = true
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

func TestStoreOverlayWriter(t *testing.T) {
	overlay := Overlay{
		"ServiceSettings.SessionLengthWebInHours":          300,
		"ServiceSettings.SessionLengthMobileInHours":       400,
		"ServiceSettings.EnforceMultifactorAuthentication": true,
	}
	setUp := func(t *testing.T) (*Store, string, *fakeOverlayWriter) {
		t.Helper()
		store, path := newOverlayTestStore(t)
		writer := &fakeOverlayWriter{}
		store.SetOverlayWriter(writer)
		require.NoError(t, store.SetOverlay(overlay))
		return store, path, writer
	}

	t.Run("a change to an overlaid setting goes to the writer and config keeps its value", func(t *testing.T) {
		store, path, writer := setUp(t)
		var heard []int
		store.AddListener(func(_, newCfg *model.Config) {
			heard = append(heard, *newCfg.ServiceSettings.SessionLengthWebInHours)
		})

		cfg := store.Get().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 12
		*cfg.ServiceSettings.SessionLengthSSOInHours = 9
		_, newCfg, err := store.Set(cfg)
		require.NoError(t, err)

		changes := Overlay{"ServiceSettings.SessionLengthWebInHours": 12}
		assert.Equal(t, []Overlay{changes}, writer.written)
		assert.Equal(t, []Overlay{changes}, writer.notified)
		assert.Equal(t, []int{12}, heard)
		assert.Equal(t, 12, *newCfg.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 12, *store.Get().ServiceSettings.SessionLengthWebInHours, "reading config shows the new value")
		assert.Equal(t, 400, *store.Get().ServiceSettings.SessionLengthMobileInHours)

		file := getActualFileConfig(t, path)
		assert.Equal(t, 100, *file.ServiceSettings.SessionLengthWebInHours, "the file keeps its value")
		assert.Equal(t, 9, *file.ServiceSettings.SessionLengthSSOInHours, "the rest is saved as before")
		assert.Equal(t, 100, *store.GetNoEnv().ServiceSettings.SessionLengthWebInHours)

		require.NoError(t, store.Load())
		assert.Equal(t, 12, *store.Get().ServiceSettings.SessionLengthWebInHours, "a reload keeps the new value")
	})

	t.Run("only overlaid settings changed: nothing is persisted", func(t *testing.T) {
		store, path, writer := setUp(t)
		before := readFile(t, path)

		cfg := store.Get().Clone()
		*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
		_, _, err := store.Set(cfg)
		require.NoError(t, err)
		assert.Len(t, writer.written, 1)
		assert.Equal(t, before, readFile(t, path))
		assert.False(t, *store.Get().ServiceSettings.EnforceMultifactorAuthentication)
	})

	t.Run("saving an unchanged config writes nothing to the writer", func(t *testing.T) {
		store, _, writer := setUp(t)
		_, _, err := store.Set(store.Get())
		require.NoError(t, err)
		assert.Empty(t, writer.written)
		assert.Empty(t, writer.notified)
	})

	t.Run("a setting set by an environment variable is not a change", func(t *testing.T) {
		t.Setenv("MM_SERVICESETTINGS_SESSIONLENGTHMOBILEINHOURS", "7")
		store, path, writer := setUp(t)
		cfg := store.Get().Clone()
		require.Equal(t, 7, *cfg.ServiceSettings.SessionLengthMobileInHours)

		_, newCfg, err := store.Set(cfg)
		require.NoError(t, err)
		assert.Empty(t, writer.written, "the variable's value is never stored")
		assert.Equal(t, 7, *newCfg.ServiceSettings.SessionLengthMobileInHours)
		assert.Equal(t, 200, *getActualFileConfig(t, path).ServiceSettings.SessionLengthMobileInHours)
	})

	t.Run("a writer failure changes nothing", func(t *testing.T) {
		store, path, writer := setUp(t)
		writer.err = errors.New("database down")
		before := readFile(t, path)

		cfg := store.Get().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 12
		*cfg.ServiceSettings.SessionLengthSSOInHours = 9
		_, _, err := store.Set(cfg)
		require.ErrorContains(t, err, "database down")

		assert.Equal(t, 300, *store.Get().ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, overlay, store.overlay)
		assert.NotEqual(t, 9, *store.Get().ServiceSettings.SessionLengthSSOInHours)
		assert.Equal(t, 100, *getActualFileConfig(t, path).ServiceSettings.SessionLengthWebInHours)
		assert.NotEqual(t, 9, *getActualFileConfig(t, path).ServiceSettings.SessionLengthSSOInHours, "the rest is restored")
		assert.JSONEq(t, string(before), string(readFile(t, path)))
		assert.Empty(t, writer.notified)
	})

	t.Run("a config from another node lays the overlay over its stored values", func(t *testing.T) {
		store, _, writer := setUp(t)
		peer := store.RemoveEnvironmentOverrides(store.Get())
		require.Equal(t, 100, *peer.ServiceSettings.SessionLengthWebInHours)

		applied := store.ApplyOverlay(peer)
		assert.Equal(t, 300, *applied.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 100, *peer.ServiceSettings.SessionLengthWebInHours, "the input is not changed")
		_, _, err := store.Set(applied)
		require.NoError(t, err)
		assert.Empty(t, writer.written)
	})

	t.Run("read-only config", func(t *testing.T) {
		store, path := newReadOnlyOverlayTestStore(t)
		writer := &fakeOverlayWriter{}
		store.SetOverlayWriter(writer)
		require.NoError(t, store.SetOverlay(Overlay{"ServiceSettings.SessionLengthWebInHours": 300}))
		before := readFile(t, path)

		cfg := store.Get().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 12
		_, _, err := store.Set(cfg)
		require.NoError(t, err, "a change to overlaid settings only is allowed")
		assert.Equal(t, 12, *store.Get().ServiceSettings.SessionLengthWebInHours)
		assert.Len(t, writer.written, 1)

		cfg = store.Get().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 13
		*cfg.ServiceSettings.SessionLengthSSOInHours = 9
		_, _, err = store.Set(cfg)
		require.ErrorIs(t, err, ErrReadOnlyConfiguration, "a change to other settings is refused as before")
		assert.Len(t, writer.written, 1, "and the overlaid setting is not written either")
		assert.Equal(t, 12, *store.Get().ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, before, readFile(t, path))

		require.ErrorIs(t, store.WriteOverlayToBackingStore([]string{"ServiceSettings.SessionLengthWebInHours"}), ErrReadOnlyConfiguration)
		assert.Equal(t, before, readFile(t, path))
	})
}

func TestStoreWriteOverlayToBackingStore(t *testing.T) {
	t.Setenv("MM_SERVICESETTINGS_SESSIONLENGTHMOBILEINHOURS", "7")
	store, path := newOverlayTestStore(t)
	require.NoError(t, store.SetOverlay(Overlay{
		"ServiceSettings.SessionLengthWebInHours":    300,
		"ServiceSettings.SessionLengthMobileInHours": 400,
	}))
	var heard int
	store.AddListener(func(_, _ *model.Config) { heard++ })

	require.NoError(t, store.WriteOverlayToBackingStore([]string{
		"ServiceSettings.SessionLengthWebInHours",
		"ServiceSettings.SessionLengthMobileInHours",
	}))

	file := getActualFileConfig(t, path)
	assert.Equal(t, 300, *file.ServiceSettings.SessionLengthWebInHours)
	assert.Equal(t, 400, *file.ServiceSettings.SessionLengthMobileInHours, "the overlay's value, not the variable's")
	assert.Equal(t, 300, *store.GetNoEnv().ServiceSettings.SessionLengthWebInHours)
	assert.Equal(t, 300, *store.Get().ServiceSettings.SessionLengthWebInHours)
	assert.Equal(t, 7, *store.Get().ServiceSettings.SessionLengthMobileInHours)
	assert.Zero(t, heard, "the effective config did not change")

	before := readFile(t, path)
	require.Error(t, store.WriteOverlayToBackingStore([]string{"ServiceSettings.SessionLengthSSOInHours"}), "not overlaid")
	assert.Equal(t, before, readFile(t, path))

	readOnly, err := NewStoreFromBacking(store.backingStore, nil, true)
	require.NoError(t, err)
	require.ErrorIs(t, readOnly.WriteOverlayToBackingStore(nil), ErrReadOnlyStore)
}
