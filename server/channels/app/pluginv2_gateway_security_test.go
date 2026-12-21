// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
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
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := gateway.NewMode3V2GatewayGRPCServer("com.example.files", scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	// 1. Missing actor token even when req.UserID is supplied MUST fail closed with PermissionDenied.
	_, err = cli.GetFile(ctx, "", "file-123", "spoofed-admin-id")
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "actor token required")

	// 2. Forged/invalid actor token MUST fail closed with PermissionDenied.
	_, err = cli.GetFile(ctx, "forged.signature", "file-123", "spoofed-admin-id")
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 3. Wrong-plugin actor token MUST fail closed with PermissionDenied.
	wrongPluginToken, err := auth.Mint("com.example.other", "user-1", "sess-1", nil, time.Minute)
	require.NoError(t, err)
	_, err = cli.GetFile(ctx, wrongPluginToken, "file-123", "")
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 4. Valid actor token for user-alice attempting to spoof req.UserID=user-bob MUST fail with PermissionDenied.
	aliceToken, err := auth.Mint("com.example.files", "user-alice", "sess-1", nil, time.Minute)
	require.NoError(t, err)
	_, err = cli.GetFile(ctx, aliceToken, "file-123", "user-bob")
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "does not match verified actor")

	// 5. User-acting RPC (CreatePost) with actor token also rejects user_id spoofing with PermissionDenied.
	_, err = cli.CreatePost(ctx, aliceToken, &sdk.CreatePostRequest{
		ChannelID: "ch-1",
		UserID:    "user-bob",
		Message:   "impersonated",
	})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "does not match verified actor")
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

	// 3. Undeclared secret-looking key is omitted (not fatal to the whole RPC), while non-secret keys are returned.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.Plugins[pluginID] = map[string]any{
			"public_url":         "https://example.com",
			"undeclared_api_key": "raw-token",
		}
	})
	resp, err = backend.GetOwnPluginConfig(context.Background(), pluginID, &gateway.V2GetOwnPluginConfigRequest{})
	require.NoError(t, err)
	require.Equal(t, "https://example.com", resp.Config["public_url"])
	_, hasUndeclared := resp.Config["undeclared_api_key"]
	require.False(t, hasUndeclared, "undeclared secret-looking key must be omitted")

	// 4. Core secret config path is unconditionally denied with ErrConfigSecretDeny.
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

	// Elevated manifest (hooks:filter) is denied until approved in plugin_approvals.
	_, _, err = scoped.AuthorizeRPC(manifest.Id, "GetConfig", "")
	require.ErrorIs(t, err, contract.ErrScopeDenied)

	mp := ManifestPermissionsFromModel(manifest)
	require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:          manifest.Id,
		PermissionsSHA256: mp.PermissionsSHA256(),
		Tier:              contract.ClassifyRiskTier(mp),
		IsolationLevel:    mp.IsolationLevel,
		ApprovedBy:        "admin-test",
	}))

	// Granted scope succeeds once approved.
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

func TestPluginV2Gateway_RegisterReplica_VerifiesPermissionsSHA256AndConsent(t *testing.T) {
	th := Setup(t)

	manifest := &model.Manifest{
		Id:              "com.example.replica.ga5",
		Name:            "GA-5 Replica Test",
		Version:         "2.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes: []string{"posts:write", "kv:own"},
		},
	}
	th.Server.SyncPluginV2GrantFromManifest(manifest)
	backend := th.Server.PluginV2GatewayBackend()
	require.NotNil(t, backend)

	mp := ManifestPermissionsFromModel(manifest)
	expectedSHA := mp.PermissionsSHA256()
	ctx := context.Background()

	// 1. Missing permissions_sha256 is rejected.
	resp, err := backend.RegisterReplica(ctx, manifest.Id, &gateway.V2RegisterReplicaRequest{
		PluginID: manifest.Id,
		Version:  manifest.Version,
	})
	require.NoError(t, err)
	require.False(t, resp.Accepted)
	require.Contains(t, resp.RejectReason, "permissions_sha256 is required")

	// 2. Mismatched permissions_sha256 is rejected.
	resp, err = backend.RegisterReplica(ctx, manifest.Id, &gateway.V2RegisterReplicaRequest{
		PluginID:          manifest.Id,
		Version:           manifest.Version,
		PermissionsSHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	})
	require.NoError(t, err)
	require.False(t, resp.Accepted)
	require.Contains(t, resp.RejectReason, "permissions_sha256 mismatch")

	// 3. Matching hash without Elevated approval is rejected.
	resp, err = backend.RegisterReplica(ctx, manifest.Id, &gateway.V2RegisterReplicaRequest{
		PluginID:          manifest.Id,
		Version:           manifest.Version,
		PermissionsSHA256: expectedSHA,
	})
	require.NoError(t, err)
	require.False(t, resp.Accepted)
	require.Contains(t, resp.RejectReason, "consent rejected")

	// 4. Matching hash WITH persisted approval succeeds.
	require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:          manifest.Id,
		PermissionsSHA256: expectedSHA,
		Tier:              contract.ClassifyRiskTier(mp),
		IsolationLevel:    mp.IsolationLevel,
		ApprovedBy:        "admin-1",
	}))
	resp, err = backend.RegisterReplica(ctx, manifest.Id, &gateway.V2RegisterReplicaRequest{
		PluginID:          manifest.Id,
		Version:           manifest.Version,
		PermissionsSHA256: expectedSHA,
	})
	require.NoError(t, err)
	require.True(t, resp.Accepted)

	// 5. Revoking approval causes subsequent RegisterReplica to fail closed.
	require.NoError(t, th.Server.RevokePluginV2Permissions(manifest.Id, expectedSHA))
	resp, err = backend.RegisterReplica(ctx, manifest.Id, &gateway.V2RegisterReplicaRequest{
		PluginID:          manifest.Id,
		Version:           manifest.Version,
		PermissionsSHA256: expectedSHA,
	})
	require.NoError(t, err)
	require.False(t, resp.Accepted)
	require.Contains(t, resp.RejectReason, "consent rejected")
}

func TestPluginV2Gateway_ConsentEvaluator_PGPersistenceAndInstallEnforcement(t *testing.T) {
	th := Setup(t)

	// 1. Standard tier plugin is auto-allowed without prior approval.
	stdManifest := &model.Manifest{
		Id:              "com.example.ga6.standard",
		Name:            "Standard Plugin",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes: []string{"kv:own"},
		},
	}
	require.Nil(t, th.App.ch.checkPluginV2Consent(contract.SurfaceSystemConsole, stdManifest, "test"))

	// 2. Elevated tier plugin is blocked until approved, and approval persists in Postgres across reload.
	elevManifest := &model.Manifest{
		Id:              "com.example.ga6.elevated",
		Name:            "Elevated Plugin",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes:    []string{"posts:write"},
			DatabaseTier: "own_tables",
		},
	}
	appErr := th.App.ch.checkPluginV2Consent(contract.SurfaceSystemConsole, elevManifest, "test")
	require.NotNil(t, appErr)
	require.Equal(t, "app.plugin.consent_required.app_error", appErr.Id)

	elevMP := ManifestPermissionsFromModel(elevManifest)
	require.Equal(t, contract.TierElevated, contract.ClassifyRiskTier(elevMP))
	require.NoError(t, th.App.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:          elevManifest.Id,
		PermissionsSHA256: elevMP.PermissionsSHA256(),
		Tier:              contract.TierElevated,
		IsolationLevel:    elevMP.IsolationLevel,
		ApprovedBy:        "sysadmin",
	}))
	require.Nil(t, th.App.ch.checkPluginV2Consent(contract.SurfaceSystemConsole, elevManifest, "test"))

	// Verify approval persisted in Postgres by loading into a fresh ConsentEvaluator.
	freshEval := contract.NewConsentEvaluator()
	require.NoError(t, freshEval.SetStore(context.Background(), contract.NewPGApprovalStore(th.Server.Store().GetInternalMasterDB())))
	dec := freshEval.Evaluate(contract.SurfaceMMCTL, elevMP)
	require.True(t, dec.Allowed)

	// 3. Critical/privileged plugin requires explicit PrivilegedAcknowledged=true.
	privManifest := &model.Manifest{
		Id:              "com.example.ga6.privileged",
		Name:            "Privileged Plugin",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes:    []string{"posts:write"},
			DatabaseTier: "privileged",
			Privileged:   true,
		},
	}
	privMP := ManifestPermissionsFromModel(privManifest)
	require.Equal(t, contract.TierCritical, contract.ClassifyRiskTier(privMP))

	// Approval without PrivilegedAcknowledged still fails closed with warning.
	require.NoError(t, th.App.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:               privManifest.Id,
		PermissionsSHA256:      privMP.PermissionsSHA256(),
		Tier:                   contract.TierCritical,
		IsolationLevel:         privMP.IsolationLevel,
		ApprovedBy:             "sysadmin",
		PrivilegedAcknowledged: false,
	}))
	privErr := th.App.ch.checkPluginV2Consent(contract.SurfaceSystemConsole, privManifest, "test")
	require.NotNil(t, privErr)
	require.Contains(t, privErr.DetailedError, "WARNING: This plugin is privileged")

	// Approval WITH PrivilegedAcknowledged=true succeeds.
	require.NoError(t, th.App.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:               privManifest.Id,
		PermissionsSHA256:      privMP.PermissionsSHA256(),
		Tier:                   contract.TierCritical,
		IsolationLevel:         privMP.IsolationLevel,
		ApprovedBy:             "sysadmin",
		PrivilegedAcknowledged: true,
	}))
	require.Nil(t, th.App.ch.checkPluginV2Consent(contract.SurfaceSystemConsole, privManifest, "test"))
}

func TestPluginV2Gateway_DeletePost_And_PublishWebSocketEvent_ActorBinding(t *testing.T) {
	th := Setup(t)
	th.InitBasic(t)

	alice := th.CreateUser(t)
	bob := th.CreateUser(t)
	th.LinkUserToTeam(t, alice, th.BasicTeam)
	th.LinkUserToTeam(t, bob, th.BasicTeam)
	ch := th.CreateChannel(t, th.BasicTeam)
	th.AddUserToChannel(t, alice, ch)
	th.AddUserToChannel(t, bob, ch)
	privateCh := th.CreatePrivateChannel(t, th.BasicTeam)
	th.AddUserToChannel(t, bob, privateCh)

	seedAPI := th.App.NewPluginAPI(th.Context, &model.Manifest{Id: "seed"})
	bobPost, appErr := seedAPI.CreatePost(&model.Post{
		UserId:    bob.Id,
		ChannelId: ch.Id,
		Message:   "bob's post",
	})
	require.Nil(t, appErr)

	alicePost, appErr := seedAPI.CreatePost(&model.Post{
		UserId:    alice.Id,
		ChannelId: ch.Id,
		Message:   "alice's post",
	})
	require.Nil(t, appErr)

	const pluginID = "com.example.ga8.abac"
	auth := contract.NewActorTokenAuthority("k1", []byte("0123456789abcdef0123456789abcdef"))
	scoped := contract.NewScopedGateway(auth, nil, nil, contract.NewLeaseService())
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"posts:write":     {},
			"websocket:write": {},
		},
		QPSLimit: 1000,
	})
	backend := NewPluginV2GatewayBackend(th.App, scoped, contract.NewMemoryDurableKVService(), contract.NewLeaseService())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := gateway.NewMode3V2GatewayGRPCServer(pluginID, scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	aliceToken, err := auth.Mint(pluginID, alice.Id, "sess-alice", nil, time.Minute)
	require.NoError(t, err)

	// 1. DeletePost: forged actor token is rejected.
	err = cli.DeletePost(ctx, "forged.token", bobPost.Id)
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 2. DeletePost: Alice cannot delete Bob's post when acting as Alice.
	err = cli.DeletePost(ctx, aliceToken, bobPost.Id)
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 3. DeletePost: Alice CAN delete her own post.
	err = cli.DeletePost(ctx, aliceToken, alicePost.Id)
	require.NoError(t, err)

	// 4. PublishWebSocketEvent: forged actor token is rejected.
	forgedCtx := metadata.AppendToOutgoingContext(ctx, "x-mm-actor-token", "forged.token")
	err = cli.PublishWebSocketEvent(forgedCtx, &sdk.PublishWebSocketEventRequest{
		Event:  "custom_evt",
		UserID: alice.Id,
	})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 5. PublishWebSocketEvent: Alice cannot spoof UserID=bob.
	aliceCtx := metadata.AppendToOutgoingContext(ctx, "x-mm-actor-token", aliceToken)
	err = cli.PublishWebSocketEvent(aliceCtx, &sdk.PublishWebSocketEventRequest{
		Event:  "custom_evt",
		UserID: bob.Id,
	})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "does not match verified actor")

	// 6. PublishWebSocketEvent: Alice cannot publish to Bob's private channel.
	err = cli.PublishWebSocketEvent(aliceCtx, &sdk.PublishWebSocketEventRequest{
		Event:     "custom_evt",
		ChannelID: privateCh.Id,
	})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Contains(t, err.Error(), "lacks read access")

	// 7. PublishWebSocketEvent: Alice CAN publish to herself or a channel she can read.
	require.NoError(t, cli.PublishWebSocketEvent(aliceCtx, &sdk.PublishWebSocketEventRequest{
		Event:  "custom_evt",
		UserID: alice.Id,
	}))
	require.NoError(t, cli.PublishWebSocketEvent(aliceCtx, &sdk.PublishWebSocketEventRequest{
		Event:     "custom_evt",
		ChannelID: ch.Id,
	}))
}
