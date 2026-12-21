// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

func TestPluginV2EnabledSwitchAndFeatureFlag(t *testing.T) {
	cfg := &model.Config{}
	cfg.SetDefaults()
	require.False(t, pluginV2Enabled(cfg), "v2 must default to off")

	cfgFlag := cfg.Clone()
	cfgFlag.FeatureFlags.PluginV2Gateway = true
	require.True(t, pluginV2Enabled(cfgFlag), "FeatureFlags.PluginV2Gateway turns v2 on")

	cfgSetting := cfg.Clone()
	cfgSetting.PluginSettings.EnablePluginV2 = model.NewPointer(true)
	require.True(t, pluginV2Enabled(cfgSetting), "PluginSettings.EnablePluginV2 turns v2 on")
}

func TestParseAndValidatePluginV2PostgresVersion(t *testing.T) {
	cases := []struct {
		ver     string
		wantMaj int
		wantErr bool
	}{
		{"15.8", 15, true},
		{"15.10 (Debian 15.10-1.pgdg120+1)", 15, true},
		{"14.12", 14, true},
		{"16.0", 16, false},
		{"16.4 (Debian 16.4-1.pgdg120+1)", 16, false},
		{"17beta2", 17, false},
		{"18.1", 18, false},
		{"", 0, true},
		{"not-a-version", 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.ver, func(t *testing.T) {
			maj, parseErr := ParsePostgresMajorVersion(tc.ver)
			if tc.wantMaj > 0 {
				require.NoError(t, parseErr)
				require.Equal(t, tc.wantMaj, maj)
			}
			err := ValidatePluginV2PostgresVersion(tc.ver)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestValidateCoreVersionSkew(t *testing.T) {
	require.NoError(t, ValidateCoreVersionSkew("10.5.0", ""))
	require.NoError(t, ValidateCoreVersionSkew("10.5.0", "10.5.0"))
	require.NoError(t, ValidateCoreVersionSkew("10.6.0", "10.5.2"))
	require.NoError(t, ValidateCoreVersionSkew("11.0.0", "10.99.0"))
	require.Error(t, ValidateCoreVersionSkew("10.4.9", "10.5.0"))
	require.Error(t, ValidateCoreVersionSkew("9.11.0", "10.0.0"))
}

func TestSanitizeLegacyBridgeConfigStripsCredentials(t *testing.T) {
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer("postgres://mmuser:supersecret@db:5432/mattermost")
	cfg.SqlSettings.DataSourceReplicas = []string{"postgres://replica:secret@db2:5432/mattermost"}
	cfg.FileSettings.AmazonS3SecretAccessKey = model.NewPointer("s3-secret")
	cfg.EmailSettings.SMTPPassword = model.NewPointer("smtp-secret")

	sanitized := SanitizeLegacyBridgeConfig(cfg)
	require.Empty(t, model.SafeDereference(sanitized.SqlSettings.DataSource))
	require.Empty(t, sanitized.SqlSettings.DataSourceReplicas)
	require.Empty(t, model.SafeDereference(sanitized.FileSettings.AmazonS3SecretAccessKey))
	require.Empty(t, model.SafeDereference(sanitized.EmailSettings.SMTPPassword))
}

func TestConsentDecisionCacheInvalidationAcrossTwoNodes(t *testing.T) {
	node1 := &Server{pluginV2ConsentCache: NewConsentDecisionCache(time.Minute)}
	node2 := &Server{pluginV2ConsentCache: NewConsentDecisionCache(time.Minute)}

	node1.pluginV2ConsentCache.Set("com.example.p1", false, nil)
	node2.pluginV2ConsentCache.Set("com.example.p1", false, nil)

	err, hit := node2.pluginV2ConsentCache.Get("com.example.p1", false)
	require.True(t, hit)
	require.NoError(t, err)

	// Simulate cluster invalidation message arriving at node2.
	node2.clusterPluginV2ConsentInvalidateHandler(&model.ClusterMessage{
		Event: clusterEventPluginV2ConsentInvalidate,
		Props: map[string]string{"plugin_id": "com.example.p1"},
	})
	_, hit = node2.pluginV2ConsentCache.Get("com.example.p1", false)
	require.False(t, hit, "node2 consent cache must be invalidated by cluster message")

	// Also verify cached errors are returned until invalidated.
	sentinel := errors.New("consent required")
	node1.pluginV2ConsentCache.Set("com.example.p2", true, sentinel)
	gotErr, hit := node1.pluginV2ConsentCache.Get("com.example.p2", true)
	require.True(t, hit)
	require.ErrorIs(t, gotErr, sentinel)
	node1.InvalidatePluginV2ConsentCache("com.example.p2", false)
	_, hit = node1.pluginV2ConsentCache.Get("com.example.p2", true)
	require.False(t, hit)
}

func TestBroadcastReplicaEventDoesNotReachBrowsers(t *testing.T) {
	var gotPlugin, gotTopic string
	var gotPayload []byte

	b := &PluginV2GatewayBackend{}
	// Without broadcaster and without app/cluster, BroadcastReplicaEvent must NOT panic or call PublishWebSocketEvent.
	require.NoError(t, b.BroadcastReplicaEvent(context.Background(), "com.example.p", &gateway.V2ReplicaEvent{
		Topic:   "sync",
		Payload: []byte("hello"),
	}))

	// With SetReplicaBroadcaster, delivers to the callback directly.
	b.SetReplicaBroadcaster(func(_ context.Context, pluginID, topic string, payload []byte) error {
		gotPlugin = pluginID
		gotTopic = topic
		gotPayload = payload
		return nil
	})
	require.NoError(t, b.BroadcastReplicaEvent(context.Background(), "com.example.p", &gateway.V2ReplicaEvent{
		Topic:   "sync",
		Payload: []byte("payload-1"),
	}))
	require.Equal(t, "com.example.p", gotPlugin)
	require.Equal(t, "sync", gotTopic)
	require.Equal(t, []byte("payload-1"), gotPayload)
}
