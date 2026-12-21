// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import "context"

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
	TeamIDs          []string `json:"team_ids,omitempty"`
	ChannelTypes     []string `json:"channel_types,omitempty"`
	PostTypes        []string `json:"post_types,omitempty"`
	MessageContains  []string `json:"message_contains,omitempty"`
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

// V2ExtendedGatewayBackend is an optional interface implemented by Core backends for the
// lifecycle, hook filter, cache, cluster, channel, post, file, and delivery audit RPCs.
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
