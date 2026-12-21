// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"io"
)

type V2FilesWritePrefixRequest struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
}

type V2FilesWritePrefixResponse struct {
	Path         string `json:"path"`
	BytesWritten int64  `json:"bytes_written"`
}

type V2FilesReadContentRequest struct {
	FileID string `json:"file_id"`
}

type V2FilesReadContentResponse struct {
	Data []byte `json:"data"`
}

// V2FilestoreBackend is an optional interface implemented by Core backends supporting
// prefix-scoped writes to Core's configured filestore (without exposing FileSettings
// credentials to the plugin) and privileged FilesReadContent reads.
type V2FilestoreBackend interface {
	FilesWritePrefix(ctx context.Context, pluginID string, req *V2FilesWritePrefixRequest) (*V2FilesWritePrefixResponse, error)
	FilesReadContent(ctx context.Context, pluginID string, req *V2FilesReadContentRequest) (*V2FilesReadContentResponse, error)
}

// V2FilestoreStreamBackend is an optional streaming extension of V2FilestoreBackend.
// When implemented, CoreGatewayService.FilesReadContent streams chunks directly from the
// filestore io.ReadCloser without buffering the full file in Core memory.
type V2FilestoreStreamBackend interface {
	FilesReadContentStream(ctx context.Context, pluginID string, req *V2FilesReadContentRequest) (io.ReadCloser, error)
}
