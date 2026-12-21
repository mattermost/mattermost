// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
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
