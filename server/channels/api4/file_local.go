// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"net/http"
)

func (api *API) InitFileLocal() {
	api.BaseRoutes.Files.Handle("/regenerate_images", api.APILocal(regenerateFileImages)).Methods(http.MethodPost)
}
