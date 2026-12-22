// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestExecuteCommand_RequestContextAndTriggerIDReachPlugin(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "cmd-ctx.sock")

	var got *sdk.ExecuteCommandRequest
	srv := sdk.NewServer(nil)
	srv.OnExecuteCommand(func(_ context.Context, req *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
		got = req
		return &sdk.ExecuteCommandResponse{ResponseType: "ephemeral", Text: "ok:" + req.TriggerID}, nil
	})
	require.NoError(t, srv.Activate(context.Background()))
	go func() { _ = srv.ServeUDS(sock) }()
	defer srv.Close()

	ctx := context.Background()
	require.Eventually(t, func() bool {
		cli := sdk.NewUDSClient(sock)
		defer cli.Close()
		ready, err := cli.CheckReady(ctx)
		return err == nil && ready
	}, 5*time.Second, 25*time.Millisecond)

	rt := NewV2PluginRuntime(nil, nil)
	defer rt.Shutdown()

	manifest := &model.Manifest{Id: "com.example.cmdctx", Name: "Cmd Ctx", Version: "1.0.0", Hooks: []string{"ExecuteCommand"}}
	require.NoError(t, rt.AttachExternalUDSPlugin(manifest, sock))

	resp, appErr := rt.ExecuteCommand(ctx, manifest.Id, &plugin.Context{
		RequestId: "req-99",
		SessionId: "sess-77",
		IPAddress: "203.0.113.10",
		UserAgent: "MattermostTest/1.0",
	}, &model.CommandArgs{
		TeamId:    "team-1",
		ChannelId: "chan-1",
		UserId:    "user-1",
		Command:   "/probe hello",
		RootId:    "root-1",
		SiteURL:   "https://mm.example.invalid",
		TriggerId: "trig-42",
	})
	require.NoError(t, appErr)
	require.Equal(t, "ok:trig-42", resp.Text)
	require.NotNil(t, got)
	require.Equal(t, "trig-42", got.TriggerID)
	require.Equal(t, "sess-77", got.SessionID)
	require.Equal(t, "req-99", got.RequestID)
	require.Equal(t, "203.0.113.10", got.SourceIP)
	require.Equal(t, "MattermostTest/1.0", got.UserAgent)
	require.Equal(t, "root-1", got.RootID)
	require.Equal(t, "https://mm.example.invalid", got.SiteURL)
}

func TestGatewayCompletionRPCs_ScopeAndTierParity(t *testing.T) {
	expected := map[string]struct {
		scope string
		tier  contract.RiskTier
	}{
		"GetPluginStatus":             {scope: "plugins:read", tier: contract.TierStandard},
		"DisablePlugin":               {scope: "plugins:write", tier: contract.TierStandard},
		"HasPermissionTo":             {scope: "permissions:read", tier: contract.TierStandard},
		"GetDiagnosticId":             {scope: "config:site", tier: contract.TierStandard},
		"GetChannelStats":             {scope: "channels:read", tier: contract.TierStandard},
		"GetChannelByNameForTeamName": {scope: "channels:read", tier: contract.TierStandard},
		"GetChannelMembers":           {scope: "channels:read", tier: contract.TierStandard},
		"GetUsers":                    {scope: "users:read", tier: contract.TierStandard},
		"GetUsersInChannel":           {scope: "users:read", tier: contract.TierStandard},
		"DeleteEphemeralPost":         {scope: "posts:write", tier: contract.TierElevated},
	}
	for rpc, want := range expected {
		require.Equal(t, want.scope, contract.RPCScopeTable[rpc], "RPC %s scope mismatch", rpc)
		tier := contract.ClassifyRiskTier(contract.ManifestPermissions{
			PluginID: "com.example.check",
			Scopes:   []string{want.scope},
		})
		require.Equal(t, want.tier, tier, "RPC %s (%s) tier mismatch", rpc, want.scope)
	}
}
