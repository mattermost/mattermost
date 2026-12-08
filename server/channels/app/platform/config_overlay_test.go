// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/config"
)

type recordingOverlayWriter struct {
	written []config.Overlay
}

func (w *recordingOverlayWriter) WriteOverlay(changes config.Overlay) error {
	w.written = append(w.written, changes)
	return nil
}

func (w *recordingOverlayWriter) OverlayWritten(config.Overlay) {}

func setupConfigOverlay(t *testing.T) (*TestHelper, *recordingOverlayWriter, int) {
	t.Helper()
	th := Setup(t)
	writer := &recordingOverlayWriter{}
	th.Service.SetConfigOverlayWriter(writer)
	stored := *th.Service.StoredConfig().ServiceSettings.SessionLengthWebInHours
	require.NoError(t, th.Service.SetConfigOverlay(config.Overlay{model.CopiedSettingSessionLengthWeb: stored + 10}))
	t.Cleanup(func() { require.NoError(t, th.Service.SetConfigOverlay(nil)) })
	return th, writer, stored
}

func TestConfigOverlaySaves(t *testing.T) {
	t.Run("a feature flag update is not a change to overlaid settings", func(t *testing.T) {
		th, writer, stored := setupConfigOverlay(t)

		th.Service.saveFeatureFlags(func(flags model.FeatureFlags) model.FeatureFlags {
			flags.TestFeature = "updated"
			return flags
		})

		assert.Empty(t, writer.written, "the stored values it starts from are not written to the database")
		assert.Equal(t, stored+10, *th.Service.Config().ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, stored, *th.Service.StoredConfig().ServiceSettings.SessionLengthWebInHours)
	})

	t.Run("a config from another node is not a change to overlaid settings", func(t *testing.T) {
		th, writer, stored := setupConfigOverlay(t)
		peer := th.Service.StoredConfig().Clone()
		*peer.TeamSettings.SiteName = "Peer"

		_, _, appErr := th.Service.SaveConfig(peer, false)
		require.Nil(t, appErr)
		assert.Empty(t, writer.written)
		assert.Equal(t, "Peer", *th.Service.Config().TeamSettings.SiteName)
		assert.Equal(t, stored+10, *th.Service.Config().ServiceSettings.SessionLengthWebInHours)
	})

	t.Run("a local save of an overlaid setting goes to the writer", func(t *testing.T) {
		th, writer, stored := setupConfigOverlay(t)
		cfg := th.Service.Config().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = stored + 20

		_, _, appErr := th.Service.SaveConfig(cfg, true)
		require.Nil(t, appErr)
		assert.Equal(t, []config.Overlay{{model.CopiedSettingSessionLengthWeb: stored + 20}}, writer.written)
		assert.Equal(t, stored, *th.Service.StoredConfig().ServiceSettings.SessionLengthWebInHours)

		require.NoError(t, th.Service.WriteConfigOverlayToStore([]string{model.CopiedSettingSessionLengthWeb}))
		assert.Equal(t, stored+20, *th.Service.StoredConfig().ServiceSettings.SessionLengthWebInHours)
	})
}
