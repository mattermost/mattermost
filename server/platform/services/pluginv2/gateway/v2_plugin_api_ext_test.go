// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"net"
	"regexp"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

type fakePluginAPIExtBackend struct {
	V2CoreBackend
	mu              sync.Mutex
	savedConfig     map[string]any
	dialogs         []json.RawMessage
	auditRecs       []json.RawMessage
	guardedChannels map[string]bool
	broadcasts      []V2ReplicaEvent
}

func (f *fakePluginAPIExtBackend) GetConfig(_ context.Context, _ string) (*V2SiteConfigResponse, error) {
	return &V2SiteConfigResponse{
		SiteURL:              "https://mm.test",
		ChimeraOAuthProxyURL: "https://oauth.mattermost.com",
	}, nil
}

func (f *fakePluginAPIExtBackend) SavePluginConfig(_ context.Context, _ string, req *V2SavePluginConfigRequest) error {
	f.mu.Lock()
	f.savedConfig = req.Config
	f.mu.Unlock()
	return nil
}

func (f *fakePluginAPIExtBackend) GetLicense(_ context.Context, _ string) (*V2LicenseResponse, error) {
	return &V2LicenseResponse{
		ID:           "lic-1",
		SkuShortName: "enterprise",
		FeaturesJSON: json.RawMessage(`{"enterprise_plugins":true}`),
		Licensed:     true,
	}, nil
}

func (f *fakePluginAPIExtBackend) GetServerVersion(_ context.Context, _ string) (*V2ServerVersionResponse, error) {
	return &V2ServerVersionResponse{Version: "10.5.0"}, nil
}

func (f *fakePluginAPIExtBackend) GetUserByUsername(_ context.Context, _ string, req *V2GetUserByUsernameRequest) (*V2User, error) {
	return &V2User{
		ID:       "u-1",
		Username: req.Username,
		Locale:   "en",
		Props:    map[string]string{"github_user": "octocat"},
	}, nil
}

func (f *fakePluginAPIExtBackend) UpdateUser(_ context.Context, _ string, req *V2UpdateUserRequest) (*V2User, error) {
	return req.User, nil
}

func (f *fakePluginAPIExtBackend) OpenInteractiveDialog(_ context.Context, _ string, req *V2OpenInteractiveDialogRequest) error {
	f.mu.Lock()
	f.dialogs = append(f.dialogs, req.DialogJSON)
	f.mu.Unlock()
	return nil
}

func (f *fakePluginAPIExtBackend) LogAuditRec(_ context.Context, _ string, req *V2LogAuditRecRequest) error {
	f.mu.Lock()
	f.auditRecs = append(f.auditRecs, req.RecordJSON)
	f.mu.Unlock()
	return nil
}

func (f *fakePluginAPIExtBackend) RegisterChannelGuard(_ context.Context, _ string, req *V2ChannelGuardRequest) error {
	f.mu.Lock()
	if f.guardedChannels == nil {
		f.guardedChannels = map[string]bool{}
	}
	for _, id := range req.ChannelIDs {
		f.guardedChannels[id] = true
	}
	f.mu.Unlock()
	return nil
}

func (f *fakePluginAPIExtBackend) UnregisterChannelGuard(_ context.Context, _ string, req *V2ChannelGuardRequest) error {
	f.mu.Lock()
	for _, id := range req.ChannelIDs {
		delete(f.guardedChannels, id)
	}
	f.mu.Unlock()
	return nil
}

func (f *fakePluginAPIExtBackend) HasPermissionToFileAction(_ context.Context, _ string, req *V2HasPermissionToFileActionRequest) (*V2PermissionResponse, error) {
	return &V2PermissionResponse{Allowed: req.SessionID == "sess-ok" && req.Action == "download"}, nil
}

func (f *fakePluginAPIExtBackend) HasPermissionToChannelAction(_ context.Context, _ string, req *V2HasPermissionToChannelActionRequest) (*V2PermissionResponse, error) {
	return &V2PermissionResponse{Allowed: req.SessionID == "sess-ok" && req.Action == "create_post"}, nil
}

func (f *fakePluginAPIExtBackend) BroadcastReplicaEvent(_ context.Context, _ string, req *V2ReplicaEvent) error {
	f.mu.Lock()
	f.broadcasts = append(f.broadcasts, *req)
	f.mu.Unlock()
	return nil
}

func TestPluginAPIExtRPCsAndDTOFields(t *testing.T) {
	pluginID := "github"
	scoped := contract.NewScopedGateway(nil, nil, nil, nil)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"config:site":       {},
			"config:own":        {},
			"users:read":        {},
			"users:write":       {},
			"dialogs:write":     {},
			"audit:write":       {},
			"hooks:filter":      {},
			"permissions:read":  {},
			"cluster:broadcast": {},
		},
	})

	backend := &fakePluginAPIExtBackend{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := NewMode3V2GatewayGRPCServer(pluginID, scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	// SiteConfig includes ChimeraOAuthProxyURL.
	cfg, err := cli.GetConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://oauth.mattermost.com", cfg.ChimeraOAuthProxyURL)

	// SavePluginConfig.
	require.NoError(t, cli.SavePluginConfig(ctx, map[string]any{"org": "mattermost"}))
	assert.Equal(t, "mattermost", backend.savedConfig["org"])

	// GetLicense.
	lic, err := cli.GetLicense(ctx)
	require.NoError(t, err)
	assert.True(t, lic.Licensed)
	assert.Equal(t, "enterprise", lic.SkuShortName)

	// GetServerVersion returns valid non-empty semver (prevents pluginapi.EnsureBot panic).
	ver, err := cli.GetServerVersion(ctx)
	require.NoError(t, err)
	assert.Regexp(t, regexp.MustCompile(`^\d+\.\d+\.\d+`), ver)

	// GetUserByUsername + UpdateUser preserve Props and Locale.
	u, err := cli.GetUserByUsername(ctx, "", "octocat")
	require.NoError(t, err)
	assert.Equal(t, "en", u.Locale)
	assert.Equal(t, "octocat", u.Props["github_user"])

	u.Locale = "de"
	u.Props["theme"] = "dark"
	updated, err := cli.UpdateUser(ctx, "", u)
	require.NoError(t, err)
	assert.Equal(t, "de", updated.Locale)
	assert.Equal(t, "dark", updated.Props["theme"])

	// OpenInteractiveDialog & LogAuditRec.
	require.NoError(t, cli.OpenInteractiveDialog(ctx, "", json.RawMessage(`{"trigger_id":"t1"}`)))
	require.Len(t, backend.dialogs, 1)
	require.NoError(t, cli.LogAuditRec(ctx, json.RawMessage(`{"event_name":"oauth_connect"}`)))
	require.Len(t, backend.auditRecs, 1)

	// RegisterChannelGuard & UnregisterChannelGuard.
	require.NoError(t, cli.RegisterChannelGuard(ctx, []string{"ch-1", "ch-2"}))
	assert.True(t, backend.guardedChannels["ch-1"])
	require.NoError(t, cli.UnregisterChannelGuard(ctx, []string{"ch-1"}))
	assert.False(t, backend.guardedChannels["ch-1"])
	assert.True(t, backend.guardedChannels["ch-2"])

	// HasPermissionToFileAction & HasPermissionToChannelAction.
	ok, err := cli.HasPermissionToFileAction(ctx, "", "sess-ok", "f1", "download")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = cli.HasPermissionToChannelAction(ctx, "", "sess-ok", "ch-1", "create_post")
	require.NoError(t, err)
	assert.True(t, ok)

	// BroadcastReplicaEvent.
	require.NoError(t, cli.BroadcastReplicaEvent(ctx, "oauth:state", []byte("state-123")))
	require.Len(t, backend.broadcasts, 1)
	assert.Equal(t, "oauth:state", backend.broadcasts[0].Topic)
	assert.Equal(t, []byte("state-123"), backend.broadcasts[0].Payload)
}
