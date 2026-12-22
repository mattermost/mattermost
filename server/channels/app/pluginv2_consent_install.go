// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func pluginV2SnapshotFromManifest(manifest *model.Manifest) contract.PermissionSnapshot {
	snapshot := contract.PermissionSnapshot{Permissions: ManifestPermissionsFromModel(manifest)}
	if manifest == nil {
		return snapshot
	}
	snapshot.Name = manifest.Name
	snapshot.Version = manifest.Version
	if manifest.Permissions != nil && len(manifest.Permissions.Justifications) > 0 {
		snapshot.Justifications = make(map[string]string, len(manifest.Permissions.Justifications))
		for key, text := range manifest.Permissions.Justifications {
			snapshot.Justifications[key] = strings.TrimSpace(text)
		}
	}
	return snapshot
}
