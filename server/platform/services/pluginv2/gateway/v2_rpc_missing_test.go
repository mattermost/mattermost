// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

type fakeExtendedBackend struct {
	V2CoreBackend

	lastClaims *contract.ActorClaims
	cache      map[string][]byte
	counters   map[string]int64
	attached   []V2FilesAttachToPostRequest
	deliveries []V2RecordPostDeliveryRequest
}

func (f *fakeExtendedBackend) RegisterReplica(_ context.Context, pluginID string, req *V2RegisterReplicaRequest) (*V2RegisterReplicaResponse, error) {
	return &V2RegisterReplicaResponse{Accepted: true, IsolationLevel: req.IsolationLevel}, nil
}

func (f *fakeExtendedBackend) UpdateHookFilter(_ context.Context, _ string, req *V2UpdateHookFilterRequest) (*V2UpdateHookFilterResponse, error) {
	return &V2UpdateHookFilterResponse{NewRevision: req.ExpectedRevision + 1}, nil
}

func (f *fakeExtendedBackend) CacheGet(_ context.Context, _ string, req *V2CacheGetRequest) (*V2CacheGetResponse, error) {
	v, ok := f.cache[req.Key]
	return &V2CacheGetResponse{Found: ok, Value: v}, nil
}

func (f *fakeExtendedBackend) CacheSet(_ context.Context, _ string, req *V2CacheSetRequest) error {
	if f.cache == nil {
		f.cache = map[string][]byte{}
	}
	f.cache[req.Key] = append([]byte(nil), req.Value...)
	return nil
}

func (f *fakeExtendedBackend) CacheDelete(_ context.Context, _ string, req *V2CacheDeleteRequest) error {
	delete(f.cache, req.Key)
	return nil
}

func (f *fakeExtendedBackend) CacheIncrWithTTL(_ context.Context, _ string, req *V2CacheIncrWithTTLRequest) (*V2CacheIncrWithTTLResponse, error) {
	if f.counters == nil {
		f.counters = map[string]int64{}
	}
	f.counters[req.Key] += req.Delta
	return &V2CacheIncrWithTTLResponse{Value: f.counters[req.Key]}, nil
}

func (f *fakeExtendedBackend) ClusterListNodes(_ context.Context, _ string) (*V2ClusterNodesResponse, error) {
	return &V2ClusterNodesResponse{NodeIDs: []string{"node-1", "node-2"}}, nil
}

func (f *fakeExtendedBackend) ChannelsGetAdmins(ctx context.Context, _ string, _ *V2ChannelsGetAdminsRequest) (*V2UserIDsResponse, error) {
	f.lastClaims = ActorClaimsFromContext(ctx)
	return &V2UserIDsResponse{UserIDs: []string{"u-admin-1"}}, nil
}

func (f *fakeExtendedBackend) ChannelsGetSchemeRoles(_ context.Context, _ string, _ *V2ChannelsGetSchemeRolesRequest) (*V2SchemeRolesResponse, error) {
	return &V2SchemeRolesResponse{
		ChannelUserRole:  "channel_user",
		ChannelAdminRole: "channel_admin",
		ChannelGuestRole: "channel_guest",
	}, nil
}

func (f *fakeExtendedBackend) PostsQueryByProp(_ context.Context, _ string, req *V2PostsQueryByPropRequest) (*V2PostsListResponse, error) {
	return &V2PostsListResponse{Posts: []*V2Post{{ID: "p-prop-1", ChannelID: req.ChannelID, Message: req.Key + "=" + req.Value}}}, nil
}

func (f *fakeExtendedBackend) FilesAttachToPost(_ context.Context, _ string, req *V2FilesAttachToPostRequest) error {
	f.attached = append(f.attached, *req)
	return nil
}

func (f *fakeExtendedBackend) RecordPostDeliveryToPlugins(_ context.Context, _ string, req *V2RecordPostDeliveryRequest) error {
	f.deliveries = append(f.deliveries, *req)
	return nil
}

func TestV2Dispatcher_All12ExtendedRPCsAndActorTokenEnforcement(t *testing.T) {
	auth := contract.NewActorTokenAuthority("k1", []byte("0123456789abcdef0123456789abcdef"))
	scoped := contract.NewScopedGateway(auth, nil, nil, contract.NewLeaseService())

	allScopes := map[string]struct{}{}
	for _, sc := range contract.RPCScopeTable {
		allScopes[sc] = struct{}{}
	}
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: "com.example.ext",
		Scopes:   allScopes,
		QPSLimit: 1000,
	})

	backend := &fakeExtendedBackend{}
	handler := NewMode3V2GatewayHandler("com.example.ext", scoped, NewV2Dispatcher(backend))

	call := func(rpc, token string, body any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, V2RPCPathPrefix+rpc, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set(ActorTokenHeader, token)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	// 1. RegisterReplica
	rr := call("RegisterReplica", "", &V2RegisterReplicaRequest{PluginID: "com.example.ext", Version: "1.0.0", IsolationLevel: "isolated"})
	require.Equal(t, http.StatusOK, rr.Code)
	var regResp V2RegisterReplicaResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &regResp))
	require.True(t, regResp.Accepted)
	require.Equal(t, "isolated", regResp.IsolationLevel)

	// 2. UpdateHookFilter
	rr = call("UpdateHookFilter", "", &V2UpdateHookFilterRequest{HookName: "MessageWillBePosted", ExpectedRevision: 0, ChannelIDs: []string{"ch1"}, FailPolicy: "fail_closed"})
	require.Equal(t, http.StatusOK, rr.Code)
	var fResp V2UpdateHookFilterResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &fResp))
	require.Equal(t, int64(1), fResp.NewRevision)

	// 3-6. CacheSet, CacheGet, CacheDelete, CacheIncrWithTTL
	rr = call("CacheSet", "", &V2CacheSetRequest{Key: "k", Value: []byte("val"), TTLSeconds: 60})
	require.Equal(t, http.StatusOK, rr.Code)
	rr = call("CacheGet", "", &V2CacheGetRequest{Key: "k"})
	require.Equal(t, http.StatusOK, rr.Code)
	var cgResp V2CacheGetResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &cgResp))
	require.True(t, cgResp.Found)
	require.Equal(t, []byte("val"), cgResp.Value)
	rr = call("CacheDelete", "", &V2CacheDeleteRequest{Key: "k"})
	require.Equal(t, http.StatusOK, rr.Code)
	rr = call("CacheIncrWithTTL", "", &V2CacheIncrWithTTLRequest{Key: "cnt", Delta: 5, TTLSeconds: 60})
	require.Equal(t, http.StatusOK, rr.Code)
	var ciResp V2CacheIncrWithTTLResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &ciResp))
	require.Equal(t, int64(5), ciResp.Value)

	// 7. ClusterListNodes
	rr = call("ClusterListNodes", "", map[string]any{})
	require.Equal(t, http.StatusOK, rr.Code)
	var clResp V2ClusterNodesResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &clResp))
	require.Equal(t, []string{"node-1", "node-2"}, clResp.NodeIDs)

	// 8. ChannelsGetAdmins with valid verified actor token -> claims injected into ctx
	validToken, err := auth.MintWithRequestID("com.example.ext", "user-alice", "sess-1", "req-99", nil, time.Minute)
	require.NoError(t, err)
	rr = call("ChannelsGetAdmins", validToken, &V2ChannelsGetAdminsRequest{ChannelID: "ch1", Limit: 10})
	require.Equal(t, http.StatusOK, rr.Code)
	require.NotNil(t, backend.lastClaims)
	require.Equal(t, "user-alice", backend.lastClaims.ActingUserID)
	require.Equal(t, "req-99", backend.lastClaims.RequestID)

	// Tampered / wrong-plugin actor token rejected with 403
	wrongPluginToken, err := auth.Mint("com.example.other", "user-alice", "sess-1", nil, time.Minute)
	require.NoError(t, err)
	rr = call("ChannelsGetAdmins", wrongPluginToken, &V2ChannelsGetAdminsRequest{ChannelID: "ch1"})
	require.Equal(t, http.StatusForbidden, rr.Code)

	rr = call("ChannelsGetAdmins", "bad.token", &V2ChannelsGetAdminsRequest{ChannelID: "ch1"})
	require.Equal(t, http.StatusForbidden, rr.Code)

	// 9. ChannelsGetSchemeRoles
	rr = call("ChannelsGetSchemeRoles", "", &V2ChannelsGetSchemeRolesRequest{ChannelID: "ch1"})
	require.Equal(t, http.StatusOK, rr.Code)
	var srResp V2SchemeRolesResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &srResp))
	require.Equal(t, "channel_admin", srResp.ChannelAdminRole)

	// 10. PostsQueryByProp
	rr = call("PostsQueryByProp", "", &V2PostsQueryByPropRequest{ChannelID: "ch1", Key: "card_id", Value: "c-42"})
	require.Equal(t, http.StatusOK, rr.Code)
	var pqResp V2PostsListResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &pqResp))
	require.Len(t, pqResp.Posts, 1)
	require.Equal(t, "card_id=c-42", pqResp.Posts[0].Message)

	// 11. FilesAttachToPost
	rr = call("FilesAttachToPost", "", &V2FilesAttachToPostRequest{FileID: "f1", ChannelID: "ch1", PostID: "p1"})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, backend.attached, 1)

	// 12. RecordPostDeliveryToPlugins
	rr = call("RecordPostDeliveryToPlugins", "", &V2RecordPostDeliveryRequest{PostID: "p1", PluginIDs: []string{"com.example.ext"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, backend.deliveries, 1)
}
