// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"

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
		return nil
	}
	s.pluginV2AssetStore = st
	return st
}

func (s *Server) activatePluginV2WebappAssetOnRegister(ctx context.Context, pluginID, version string) {
	if st := s.PluginV2WebappAssetStore(); st != nil && version != "" {
		_, _ = st.ActivateOnReplicaRegister(ctx, pluginID, version)
	}
}
