// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/assets"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

// coreFileStoreAssetBackend adapts Core's FileBackend to assets.FileBackend, which writes from a byte slice.
type coreFileStoreAssetBackend struct {
	filestore.FileBackend
}

func (b coreFileStoreAssetBackend) WriteFile(relPath string, data []byte) error {
	_, err := b.FileBackend.WriteFile(bytes.NewReader(data), relPath)
	return err
}

// PluginV2WebappAssetStore returns (and lazily initializes) the content-addressed
// side-by-side webapp asset store backed by PostgreSQL plugin_webapp_assets and Core's FileBackend.
func (s *Server) PluginV2WebappAssetStore() *assets.Store {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	if s.pluginV2AssetStore != nil {
		return s.pluginV2AssetStore
	}
	if s.Store() == nil || s.FileBackend() == nil {
		return nil
	}
	db := s.Store().GetInternalMasterDB()
	if db == nil {
		return nil
	}
	st, err := assets.NewStore(db, coreFileStoreAssetBackend{s.FileBackend()})
	if err != nil {
		s.Log().Error("The webapp files of remote plugins are not available", mlog.Err(err))
		return nil
	}
	s.pluginV2AssetStore = st
	return st
}

// activatePluginV2WebappAssetOnRegister does not fail the registration: the plugin works without its
// new webapp files, and the next replica to register tries again.
func (s *Server) activatePluginV2WebappAssetOnRegister(ctx context.Context, pluginID, version string) {
	st := s.PluginV2WebappAssetStore()
	if st == nil || version == "" {
		return
	}
	if _, err := st.ActivateOnReplicaRegister(ctx, pluginID, version); err != nil {
		s.Log().Warn("Could not switch to the webapp files of the registered plugin version",
			mlog.String("plugin_id", pluginID), mlog.String("version", version), mlog.Err(err))
	}
}
