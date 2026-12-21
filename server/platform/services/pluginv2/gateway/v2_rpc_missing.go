// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"fmt"
)

// Wire DTOs for the 12 additional CoreGatewayService v2 RPCs declared in proto/v2/plugin_v2.proto
// and contract.RPCScopeTable.

type V2RegisterReplicaRequest struct {
	PluginID          string `json:"plugin_id,omitempty"`
	Version           string `json:"version,omitempty"`
	PermissionsSHA256 string `json:"permissions_sha256,omitempty"`
	IsolationLevel    string `json:"isolation_level,omitempty"`
}

type V2RegisterReplicaResponse struct {
	Accepted       bool   `json:"accepted"`
	IsolationLevel string `json:"isolation_level,omitempty"`
	RejectReason   string `json:"reject_reason,omitempty"`
}

type V2UpdateHookFilterRequest struct {
	HookName         string   `json:"hook_name"`
	ExpectedRevision int64    `json:"expected_revision"`
	ChannelIDs       []string `json:"channel_ids,omitempty"`
	FailPolicy       string   `json:"fail_policy,omitempty"`
}

type V2UpdateHookFilterResponse struct {
	NewRevision int64 `json:"new_revision"`
}

type V2CacheGetRequest struct {
	Key string `json:"key"`
}

type V2CacheGetResponse struct {
	Found bool   `json:"found"`
	Value []byte `json:"value,omitempty"`
}

type V2CacheSetRequest struct {
	Key        string `json:"key"`
	Value      []byte `json:"value"`
	TTLSeconds int64  `json:"ttl_seconds,omitempty"`
}

type V2CacheDeleteRequest struct {
	Key string `json:"key"`
}

type V2CacheIncrWithTTLRequest struct {
	Key        string `json:"key"`
	Delta      int64  `json:"delta"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

type V2CacheIncrWithTTLResponse struct {
	Value int64 `json:"value"`
}

type V2ClusterNodesResponse struct {
	NodeIDs []string `json:"node_ids"`
}

type V2ChannelsGetAdminsRequest struct {
	ChannelID string `json:"channel_id"`
	Limit     int32  `json:"limit,omitempty"`
}

type V2UserIDsResponse struct {
	UserIDs []string `json:"user_ids"`
}

type V2ChannelsGetSchemeRolesRequest struct {
	ChannelID string `json:"channel_id"`
	TeamID    string `json:"team_id,omitempty"`
}

type V2SchemeRolesResponse struct {
	ChannelUserRole  string `json:"channel_user_role"`
	ChannelAdminRole string `json:"channel_admin_role"`
	ChannelGuestRole string `json:"channel_guest_role"`
}

type V2PostsQueryByPropRequest struct {
	ChannelID string `json:"channel_id"`
	Key       string `json:"key"`
	Value     string `json:"value"`
}

type V2FilesAttachToPostRequest struct {
	FileID    string `json:"file_id"`
	ChannelID string `json:"channel_id"`
	PostID    string `json:"post_id"`
}

type V2RecordPostDeliveryRequest struct {
	PostID    string   `json:"post_id"`
	PluginIDs []string `json:"plugin_ids"`
}

// V2ExtendedGatewayBackend is implemented by Mattermost Core to serve the remaining
// 12 CoreGatewayService v2 RPCs (lifecycle, hook filters, cache, cluster, channels, posts, files, delivery audit).
type V2ExtendedGatewayBackend interface {
	RegisterReplica(ctx context.Context, pluginID string, req *V2RegisterReplicaRequest) (*V2RegisterReplicaResponse, error)
	UpdateHookFilter(ctx context.Context, pluginID string, req *V2UpdateHookFilterRequest) (*V2UpdateHookFilterResponse, error)
	CacheGet(ctx context.Context, pluginID string, req *V2CacheGetRequest) (*V2CacheGetResponse, error)
	CacheSet(ctx context.Context, pluginID string, req *V2CacheSetRequest) error
	CacheDelete(ctx context.Context, pluginID string, req *V2CacheDeleteRequest) error
	CacheIncrWithTTL(ctx context.Context, pluginID string, req *V2CacheIncrWithTTLRequest) (*V2CacheIncrWithTTLResponse, error)
	ClusterListNodes(ctx context.Context, pluginID string) (*V2ClusterNodesResponse, error)
	ChannelsGetAdmins(ctx context.Context, pluginID string, req *V2ChannelsGetAdminsRequest) (*V2UserIDsResponse, error)
	ChannelsGetSchemeRoles(ctx context.Context, pluginID string, req *V2ChannelsGetSchemeRolesRequest) (*V2SchemeRolesResponse, error)
	PostsQueryByProp(ctx context.Context, pluginID string, req *V2PostsQueryByPropRequest) (*V2PostsListResponse, error)
	FilesAttachToPost(ctx context.Context, pluginID string, req *V2FilesAttachToPostRequest) error
	RecordPostDeliveryToPlugins(ctx context.Context, pluginID string, req *V2RecordPostDeliveryRequest) error
}

func dispatchV2ExtendedRPC(ctx context.Context, b V2CoreBackend, pluginID, rpcName string, payload []byte) ([]byte, bool, error) {
	ext, ok := b.(V2ExtendedGatewayBackend)
	switch rpcName {
	case "RegisterReplica":
		if !ok {
			return nil, true, fmt.Errorf("%w: RegisterReplica", ErrUnknownV2RPC)
		}
		var req V2RegisterReplicaRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, err
			}
		}
		resp, err := ext.RegisterReplica(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "UpdateHookFilter":
		if !ok {
			return nil, true, fmt.Errorf("%w: UpdateHookFilter", ErrUnknownV2RPC)
		}
		var req V2UpdateHookFilterRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.UpdateHookFilter(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "CacheGet":
		if !ok {
			return nil, true, fmt.Errorf("%w: CacheGet", ErrUnknownV2RPC)
		}
		var req V2CacheGetRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.CacheGet(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "CacheSet":
		if !ok {
			return nil, true, fmt.Errorf("%w: CacheSet", ErrUnknownV2RPC)
		}
		var req V2CacheSetRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.CacheSet(ctx, pluginID, &req)
	case "CacheDelete":
		if !ok {
			return nil, true, fmt.Errorf("%w: CacheDelete", ErrUnknownV2RPC)
		}
		var req V2CacheDeleteRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.CacheDelete(ctx, pluginID, &req)
	case "CacheIncrWithTTL":
		if !ok {
			return nil, true, fmt.Errorf("%w: CacheIncrWithTTL", ErrUnknownV2RPC)
		}
		var req V2CacheIncrWithTTLRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.CacheIncrWithTTL(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "ClusterListNodes":
		if !ok {
			return nil, true, fmt.Errorf("%w: ClusterListNodes", ErrUnknownV2RPC)
		}
		resp, err := ext.ClusterListNodes(ctx, pluginID)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "ChannelsGetAdmins":
		if !ok {
			return nil, true, fmt.Errorf("%w: ChannelsGetAdmins", ErrUnknownV2RPC)
		}
		var req V2ChannelsGetAdminsRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.ChannelsGetAdmins(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "ChannelsGetSchemeRoles":
		if !ok {
			return nil, true, fmt.Errorf("%w: ChannelsGetSchemeRoles", ErrUnknownV2RPC)
		}
		var req V2ChannelsGetSchemeRolesRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.ChannelsGetSchemeRoles(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "PostsQueryByProp":
		if !ok {
			return nil, true, fmt.Errorf("%w: PostsQueryByProp", ErrUnknownV2RPC)
		}
		var req V2PostsQueryByPropRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := ext.PostsQueryByProp(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "FilesAttachToPost":
		if !ok {
			return nil, true, fmt.Errorf("%w: FilesAttachToPost", ErrUnknownV2RPC)
		}
		var req V2FilesAttachToPostRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.FilesAttachToPost(ctx, pluginID, &req)
	case "RecordPostDeliveryToPlugins":
		if !ok {
			return nil, true, fmt.Errorf("%w: RecordPostDeliveryToPlugins", ErrUnknownV2RPC)
		}
		var req V2RecordPostDeliveryRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, ext.RecordPostDeliveryToPlugins(ctx, pluginID, &req)
	default:
		return nil, false, nil
	}
}
