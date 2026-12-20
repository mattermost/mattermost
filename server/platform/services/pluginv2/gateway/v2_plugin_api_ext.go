// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
)

type V2SavePluginConfigRequest struct {
	Config map[string]any `json:"config"`
}

type V2LicenseResponse struct {
	ID           string          `json:"id,omitempty"`
	SkuShortName string          `json:"sku_short_name,omitempty"`
	FeaturesJSON json.RawMessage `json:"features_json,omitempty"`
	Licensed     bool            `json:"licensed"`
}

type V2ServerVersionResponse struct {
	Version string `json:"version"`
}

type V2GetUserByUsernameRequest struct {
	Username string `json:"username"`
}

type V2UpdateUserRequest struct {
	User *V2User `json:"user"`
}

type V2OpenInteractiveDialogRequest struct {
	DialogJSON json.RawMessage `json:"dialog_json"`
}

type V2LogAuditRecRequest struct {
	RecordJSON json.RawMessage `json:"record_json"`
}

type V2ChannelGuardRequest struct {
	ChannelIDs []string `json:"channel_ids"`
}

type V2HasPermissionToFileActionRequest struct {
	SessionID string `json:"session_id"`
	FileID    string `json:"file_id"`
	Action    string `json:"action"`
}

type V2HasPermissionToChannelActionRequest struct {
	SessionID string `json:"session_id"`
	ChannelID string `json:"channel_id"`
	Action    string `json:"action"`
}

type V2ReplicaEvent struct {
	Topic   string `json:"topic"`
	Payload []byte `json:"payload,omitempty"`
}

// V2PluginAPIExtBackend is an optional interface implemented by Core backends
// supporting additional plugin.API methods used by native Plugin v2 ports.
type V2PluginAPIExtBackend interface {
	SavePluginConfig(ctx context.Context, pluginID string, req *V2SavePluginConfigRequest) error
	GetLicense(ctx context.Context, pluginID string) (*V2LicenseResponse, error)
	GetServerVersion(ctx context.Context, pluginID string) (*V2ServerVersionResponse, error)
	GetUserByUsername(ctx context.Context, pluginID string, req *V2GetUserByUsernameRequest) (*V2User, error)
	UpdateUser(ctx context.Context, pluginID string, req *V2UpdateUserRequest) (*V2User, error)
	OpenInteractiveDialog(ctx context.Context, pluginID string, req *V2OpenInteractiveDialogRequest) error
	LogAuditRec(ctx context.Context, pluginID string, req *V2LogAuditRecRequest) error
	RegisterChannelGuard(ctx context.Context, pluginID string, req *V2ChannelGuardRequest) error
	UnregisterChannelGuard(ctx context.Context, pluginID string, req *V2ChannelGuardRequest) error
	HasPermissionToFileAction(ctx context.Context, pluginID string, req *V2HasPermissionToFileActionRequest) (*V2PermissionResponse, error)
	HasPermissionToChannelAction(ctx context.Context, pluginID string, req *V2HasPermissionToChannelActionRequest) (*V2PermissionResponse, error)
	BroadcastReplicaEvent(ctx context.Context, pluginID string, req *V2ReplicaEvent) error
}

func dispatchV2PluginAPIExtRPC(ctx context.Context, b any, pluginID, rpcName string, payload []byte) ([]byte, bool, error) {
	switch rpcName {
	case "SavePluginConfig", "GetLicense", "GetServerVersion",
		"GetUserByUsername", "UpdateUser", "OpenInteractiveDialog",
		"LogAuditRec", "RegisterChannelGuard", "UnregisterChannelGuard",
		"HasPermissionToFileAction", "HasPermissionToChannelAction",
		"BroadcastReplicaEvent":
	default:
		return nil, false, nil
	}

	ext, ok := b.(V2PluginAPIExtBackend)
	if !ok {
		return nil, true, fmt.Errorf("%w: %s", ErrUnknownV2RPC, rpcName)
	}

	switch rpcName {
	case "SavePluginConfig":
		var req V2SavePluginConfigRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.SavePluginConfig(ctx, pluginID, &req)
	case "GetLicense":
		resp, err := ext.GetLicense(ctx, pluginID)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "GetServerVersion":
		resp, err := ext.GetServerVersion(ctx, pluginID)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "GetUserByUsername":
		var req V2GetUserByUsernameRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.GetUserByUsername(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "UpdateUser":
		var req V2UpdateUserRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.UpdateUser(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "OpenInteractiveDialog":
		var req V2OpenInteractiveDialogRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.OpenInteractiveDialog(ctx, pluginID, &req)
	case "LogAuditRec":
		var req V2LogAuditRecRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.LogAuditRec(ctx, pluginID, &req)
	case "RegisterChannelGuard":
		var req V2ChannelGuardRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.RegisterChannelGuard(ctx, pluginID, &req)
	case "UnregisterChannelGuard":
		var req V2ChannelGuardRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.UnregisterChannelGuard(ctx, pluginID, &req)
	case "HasPermissionToFileAction":
		var req V2HasPermissionToFileActionRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.HasPermissionToFileAction(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "HasPermissionToChannelAction":
		var req V2HasPermissionToChannelActionRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.HasPermissionToChannelAction(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "BroadcastReplicaEvent":
		var req V2ReplicaEvent
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.BroadcastReplicaEvent(ctx, pluginID, &req)
	default:
		return nil, false, nil
	}
}
