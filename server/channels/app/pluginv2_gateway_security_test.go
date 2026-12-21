// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

func TestPluginV2Gateway_GetFile_RequiresVerifiedActorAndBlocksSpoofing(t *testing.T) {
	th := Setup(t)

	auth := contract.NewActorTokenAuthority("k1", []byte("0123456789abcdef0123456789abcdef"))
	scoped := contract.NewScopedGateway(auth, nil, nil, contract.NewLeaseService())
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: "com.example.files",
		Scopes: map[string]struct{}{
			"files:read":  {},
			"posts:write": {},
		},
		QPSLimit: 1000,
	})

	backend := NewPluginV2GatewayBackend(th.App, scoped, contract.NewMemoryDurableKVService(), contract.NewLeaseService())
	handler := gateway.NewMode3V2GatewayHandler("com.example.files", scoped, gateway.NewV2Dispatcher(backend))

	postRPC := func(rpc, token string, body any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, gateway.V2RPCPathPrefix+rpc, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set(gateway.ActorTokenHeader, token)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	// 1. Missing actor token even when req.UserID is supplied MUST fail closed with 403.
	rr := postRPC("GetFile", "", &gateway.V2GetFileRequest{FileID: "file-123", UserID: "spoofed-admin-id"})
	require.Equal(t, http.StatusForbidden, rr.Code)
	require.Contains(t, rr.Body.String(), "actor token required")

	// 2. Forged/invalid actor token MUST fail closed with 403.
	rr = postRPC("GetFile", "forged.signature", &gateway.V2GetFileRequest{FileID: "file-123", UserID: "spoofed-admin-id"})
	require.Equal(t, http.StatusForbidden, rr.Code)

	// 3. Wrong-plugin actor token MUST fail closed with 403.
	wrongPluginToken, err := auth.Mint("com.example.other", "user-1", "sess-1", nil, time.Minute)
	require.NoError(t, err)
	rr = postRPC("GetFile", wrongPluginToken, &gateway.V2GetFileRequest{FileID: "file-123"})
	require.Equal(t, http.StatusForbidden, rr.Code)

	// 4. Valid actor token for user-alice attempting to spoof req.UserID=user-bob MUST fail with 403.
	aliceToken, err := auth.Mint("com.example.files", "user-alice", "sess-1", nil, time.Minute)
	require.NoError(t, err)
	rr = postRPC("GetFile", aliceToken, &gateway.V2GetFileRequest{FileID: "file-123", UserID: "user-bob"})
	require.Equal(t, http.StatusForbidden, rr.Code)
	require.Contains(t, rr.Body.String(), "does not match verified actor")

	// 5. User-acting RPC (CreatePost) with actor token also rejects user_id spoofing with 403.
	rr = postRPC("CreatePost", aliceToken, &gateway.V2CreatePostRequest{
		ChannelID: "ch-1",
		UserID:    "user-bob",
		Message:   "impersonated",
	})
	require.Equal(t, http.StatusForbidden, rr.Code)
	require.Contains(t, rr.Body.String(), "does not match verified actor")
}

func TestPluginV2Gateway_GetOwnPluginConfig_SecretFilteringAndCoreDeny(t *testing.T) {
	th := Setup(t)

	const pluginID = "com.example.cfg"
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[pluginID] = map[string]any{
			"public_url": "https://example.com",
			"webhookkey": "super-secret-value",
		}
	})

	manifest := &model.Manifest{
		Id:   pluginID,
		Name: "Config Test",
		SettingsSchema: &model.PluginSettingsSchema{
			Settings: []*model.PluginSetting{
				{Key: "public_url", Type: "text"},
				{Key: "webhookkey", Type: "text", Secret: true},
			},
		},
	}

	auth := contract.NewActorTokenAuthority("k1", []byte("0123456789abcdef0123456789abcdef"))
	scoped := contract.NewScopedGateway(auth, nil, nil, contract.NewLeaseService())
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID:           pluginID,
		Scopes:             map[string]struct{}{"config:own": {}},
		DeclaredSecretKeys: contract.NewDeclaredSecretKeys(manifest.DeclaredSecretKeys()...),
	})

	backend := NewPluginV2GatewayBackend(th.App, scoped, contract.NewMemoryDurableKVService(), contract.NewLeaseService())
	backend.SetManifest(manifest)

	// 1. Declared secret:true key is masked with model.FakeSetting (matching v1 PluginSettings.Sanitize).
	resp, err := backend.GetOwnPluginConfig(context.Background(), pluginID, &gateway.V2GetOwnPluginConfigRequest{PluginID: pluginID})
	require.NoError(t, err)
	require.Equal(t, "https://example.com", resp.Config["public_url"])
	require.Equal(t, model.FakeSetting, resp.Config["webhookkey"])

	// 2. Cross-plugin config read is denied with ErrCrossPluginDeny.
	_, err = backend.GetOwnPluginConfig(context.Background(), pluginID, &gateway.V2GetOwnPluginConfigRequest{PluginID: "com.example.other"})
	require.ErrorIs(t, err, contract.ErrCrossPluginDeny)

	// 3. Undeclared secret-looking key is denied with ErrConfigSecretDeny (403).
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[pluginID] = map[string]any{
			"public_url":         "https://example.com",
			"undeclared_api_key": "raw-token",
		}
	})
	_, err = backend.GetOwnPluginConfig(context.Background(), pluginID, &gateway.V2GetOwnPluginConfigRequest{})
	require.ErrorIs(t, err, contract.ErrConfigSecretDeny)

	// 4. Core secret config path is unconditionally denied with ErrConfigSecretDeny (403).
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[pluginID] = map[string]any{
			"SqlSettings.DataSource": "postgres://leak",
		}
	})
	_, err = backend.GetOwnPluginConfig(context.Background(), pluginID, &gateway.V2GetOwnPluginConfigRequest{})
	require.ErrorIs(t, err, contract.ErrConfigSecretDeny)
}

func TestPluginV2Gateway_SyncGrantFromManifest_AllowsScopedRPCsAndBlocksUnscoped(t *testing.T) {
	th := Setup(t)

	manifest := &model.Manifest{
		Id:              "com.example.scoped",
		Name:            "Scoped Plugin",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes: []string{"config:site", "cache:own", "hooks:filter", "kv:own", "leases:own"},
			QPSLimit:  500,
		},
	}

	th.Server.SyncPluginV2GrantFromManifest(manifest)
	scoped := th.Server.PluginV2ScopedGateway()
	require.NotNil(t, scoped)
	require.NotNil(t, th.Server.PluginV2ActorAuthority())

	// Verify PostgreSQL-backed KV, Leases, and persisted ActorTokenAuthority signing key.
	_, isPGKV := th.Server.pluginV2KV.(*contract.PGDurableKVService)
	require.True(t, isPGKV, "expected PG-backed DurableKVService")
	_, isPGLease := th.Server.pluginV2Leases.(*contract.PGLeaseService)
	require.True(t, isPGLease, "expected PG-backed LeaseService")

	sysRow, err := th.Server.Store().System().GetByName(pluginV2ActorTokenSystemKey)
	require.NoError(t, err)
	require.NotEmpty(t, sysRow.Value)

	// Verify PG KV & Lease round-trip through PluginV2GatewayBackend.
	ctx := context.Background()
	require.NoError(t, th.Server.pluginV2GatewayBackend.KVSet(ctx, manifest.Id, &gateway.V2KVSetRequest{
		Key:   "persisted",
		Value: []byte("pg-value"),
	}))
	kvResp, err := th.Server.pluginV2GatewayBackend.KVGet(ctx, manifest.Id, &gateway.V2KVGetRequest{Key: "persisted"})
	require.NoError(t, err)
	require.True(t, kvResp.Found)
	require.Equal(t, []byte("pg-value"), kvResp.Value)

	leaseResp, err := th.Server.pluginV2GatewayBackend.LeaseAcquire(ctx, manifest.Id, &gateway.V2LeaseRequest{
		Key:        "leader",
		HolderID:   "pod-a",
		TTLSeconds: 30,
	})
	require.NoError(t, err)
	require.True(t, leaseResp.Acquired)
	require.Equal(t, "pod-a", leaseResp.CurrentHolder)

	// Second holder is rejected while pod-a holds the PG lease.
	leaseResp2, err := th.Server.pluginV2GatewayBackend.LeaseAcquire(ctx, manifest.Id, &gateway.V2LeaseRequest{
		Key:        "leader",
		HolderID:   "pod-b",
		TTLSeconds: 30,
	})
	require.NoError(t, err)
	require.False(t, leaseResp2.Acquired)
	require.Equal(t, "pod-a", leaseResp2.CurrentHolder)

	require.NoError(t, th.Server.pluginV2GatewayBackend.LeaseRelease(ctx, manifest.Id, &gateway.V2LeaseRequest{
		Key:      "leader",
		HolderID: "pod-a",
	}))

	// Granted scope succeeds.
	_, _, err = scoped.AuthorizeRPC(manifest.Id, "GetConfig", "")
	require.NoError(t, err)
	_, _, err = scoped.AuthorizeRPC(manifest.Id, "CacheGet", "")
	require.NoError(t, err)
	_, _, err = scoped.AuthorizeRPC(manifest.Id, "RegisterReplica", "")
	require.NoError(t, err)

	// Undeclared scope is denied.
	_, _, err = scoped.AuthorizeRPC(manifest.Id, "CreatePost", "")
	require.ErrorIs(t, err, contract.ErrScopeDenied)
}
