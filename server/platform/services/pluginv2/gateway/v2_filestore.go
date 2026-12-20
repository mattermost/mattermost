// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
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

func dispatchV2FilestoreRPC(ctx context.Context, b any, pluginID, rpcName string, payload []byte) ([]byte, bool, error) {
	switch rpcName {
	case "FilesWritePrefix", "FilesReadContent":
	default:
		return nil, false, nil
	}
	fb, ok := b.(V2FilestoreBackend)
	if !ok {
		return nil, true, fmt.Errorf("%w: %s", ErrUnknownV2RPC, rpcName)
	}
	switch rpcName {
	case "FilesWritePrefix":
		var req V2FilesWritePrefixRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := fb.FilesWritePrefix(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "FilesReadContent":
		var req V2FilesReadContentRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := fb.FilesReadContent(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	default:
		return nil, false, nil
	}
}
