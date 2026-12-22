// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package template_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	pluginv2 "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/template"
)

func TestStarterTemplate_ManifestIsElevatedAndHandlesCommand(t *testing.T) {
	raw, err := os.ReadFile("plugin.json")
	require.NoError(t, err)
	var manifest model.Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(&manifest))
	require.NoError(t, manifest.IsValid())
	require.Equal(t, 2, manifest.ProtocolVersion)

	perms := app.ManifestPermissionsFromModel(&manifest)
	require.Equal(t, []string{"starter"}, perms.DeclaredCommandTriggers)
	require.Empty(t, perms.DatabaseAccess)
	require.Equal(t, contract.TierElevated, contract.ClassifyRiskTier(perms),
		"starter manifest with posts:read + posts:write + declared trigger must be Elevated per D1")

	sock := filepath.Join(t.TempDir(), "starter.sock")
	srv := template.NewStarterServer()
	require.NoError(t, srv.Activate(context.Background()))
	go func() { _ = srv.ServeUDS(sock) }()
	defer srv.Close()

	ctx := context.Background()
	require.Eventually(t, func() bool {
		cli := pluginv2.NewUDSClient(sock)
		defer cli.Close()
		ready, checkErr := cli.CheckReady(ctx)
		return checkErr == nil && ready
	}, 5*time.Second, 20*time.Millisecond)

	cli := pluginv2.NewUDSClient(sock)
	defer cli.Close()
	resp, err := cli.ExecuteCommand(ctx, &pluginv2.ExecuteCommandRequest{
		Command:   "/starter ping",
		TriggerID: "trig-1",
	})
	require.NoError(t, err)
	require.Contains(t, resp.Text, "/starter ping")
	require.Contains(t, resp.Text, "trig-1")
}
