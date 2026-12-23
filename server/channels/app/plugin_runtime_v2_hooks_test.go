// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// The test helper changes the working directory, so the source directory is read first.
var packageDir, _ = os.Getwd()

// v2PluginHooksMethods returns the methods v2PluginHooks declares itself, leaving out those it only
// gets from the embedded no-op hooks.
func v2PluginHooksMethods(t *testing.T) map[string]bool {
	t.Helper()
	methods := map[string]bool{}
	for _, file := range []string{"plugin_runtime_v2.go", "plugin_runtime_v2_hooks.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(packageDir, file), nil, 0)
		require.NoError(t, err)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok && star.X.(*ast.Ident).Name == "v2PluginHooks" {
				methods[fn.Name.Name] = true
			}
		}
	}
	return methods
}

func TestHookDispatchMatrixMatchesTheRuntime(t *testing.T) {
	require.Len(t, hookDispatchByName, len(HookDispatchMatrix()), "duplicate hook in the matrix")
	declared := v2PluginHooksMethods(t)
	// These exist only to return the errors of Mode 2.
	for _, hook := range []string{"OnSharedChannelsSyncMsg", "OnSharedChannelsAttachmentSyncMsg", "OnSharedChannelsProfileImageSyncMsg"} {
		require.True(t, declared[hook])
		delete(declared, hook)
	}

	for m := range reflect.TypeFor[plugin.Hooks]().Methods() {
		entry, ok := hookDispatchByName[m.Name]
		require.True(t, ok, "%s is missing from the matrix", m.Name)
		// The runtime calls OnDeactivate itself when it stops a plugin.
		if m.Name == "OnDeactivate" {
			continue
		}
		require.Equal(t, declared[m.Name], entry.Mode3 != HookDispatchUnsupported, "%s in Mode 3", m.Name)
		require.Equal(t, declared[m.Name], entry.Mode4 != HookDispatchUnsupported, "%s in Mode 4", m.Name)
	}
}

func TestCheckDeclaredHooks(t *testing.T) {
	manifest := func(hooks ...string) *model.Manifest { return &model.Manifest{Id: "p", Hooks: hooks} }
	require.NoError(t, checkDeclaredHooks(manifest("MessageWillBePosted", "UserHasBeenCreated", "DeliverEvent"), PluginMode4RemoteV2))
	for _, mode := range []PluginMode{PluginMode3LocalUDS, PluginMode4RemoteV2} {
		require.ErrorContains(t, checkDeclaredHooks(manifest("MessageWillBePosted", "FileWillBeDownloaded"), mode), "FileWillBeDownloaded")
		require.ErrorContains(t, checkDeclaredHooks(manifest("NoSuchHook"), mode), "NoSuchHook")
	}

	rt := NewV2PluginRuntime(nil, nil)
	defer rt.Shutdown()
	hooks, err := rt.mode2ImplementedHooks("p", []string{"OnActivate", "ServeMetrics", "FileWillBeDownloaded"}, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"OnActivate", "FileWillBeDownloaded"}, hooks)
	_, err = rt.mode2ImplementedHooks("p", []string{"FileWillBeUploaded"}, nil)
	require.ErrorContains(t, err, "FileWillBeUploaded")

	_, err = rt.mode2ImplementedHooks("p", []string{"OnSAMLLogin"}, []string{"ConfigurationWillBeSaved"})
	require.ErrorContains(t, err, "OnSAMLLogin")
	hooks, err = rt.mode2ImplementedHooks("p", []string{"OnSAMLLogin"}, []string{"OnSAMLLogin"})
	require.NoError(t, err)
	require.Equal(t, []string{"OnSAMLLogin"}, hooks)
}

func TestLoginAndConfigHooksArePrivileged(t *testing.T) {
	for _, hookName := range []string{"UserWillLogIn", "OnSAMLLogin", "ConfigurationWillBeSaved"} {
		t.Run(hookName, func(t *testing.T) {
			tier := contract.ClassifyRiskTier(contract.ManifestPermissions{
				PluginID:    "com.example.authhook",
				StaticHooks: []string{hookName},
			})
			require.Equal(t, contract.TierPrivileged, tier)
		})
	}
}

func TestUpdateHookFilter_DynamicPredicatesAndStaticAND(t *testing.T) {
	fs := filters.NewFilterStore(100)
	fs.RegisterStatic(filters.HookFilterEntry{
		PluginID: "com.example.pred",
		HookName: "MessageWillBePosted",
		Static: registry.StaticFilter{
			TeamIDs: []string{"team-a"},
		},
		UseDynamic: true,
		FailPolicy: filters.FailOpen,
	})

	rev, err := fs.UpdateHookFilter(
		context.Background(),
		"com.example.pred",
		"MessageWillBePosted",
		0,
		nil,
		filters.FailClosed,
		&registry.StaticFilter{
			ChannelTypes:    []string{"O", "P"},
			MessageContains: []string{"urgent"},
		},
		nil,
	)
	require.NoError(t, err)
	require.Equal(t, int64(1), rev)

	entry, ok := fs.Entry("com.example.pred", "MessageWillBePosted")
	require.True(t, ok)
	require.True(t, entry.Matches(registry.FilterInput{
		TeamID:      "team-a",
		ChannelType: "O",
		Message:     "This is URGENT please check",
	}))
	// Wrong team blocked by static manifest filter.
	require.False(t, entry.Matches(registry.FilterInput{
		TeamID:      "team-b",
		ChannelType: "O",
		Message:     "urgent",
	}))
	// Non-matching dynamic predicate blocked.
	require.False(t, entry.Matches(registry.FilterInput{
		TeamID:      "team-a",
		ChannelType: "D",
		Message:     "urgent",
	}))
	require.False(t, entry.Matches(registry.FilterInput{
		TeamID:      "team-a",
		ChannelType: "O",
		Message:     "routine message",
	}))

	// Non-privileged plugin cannot widen static filter.
	_, err = fs.UpdateHookFilter(
		context.Background(),
		"com.example.pred",
		"MessageWillBePosted",
		rev,
		nil,
		filters.FailClosed,
		nil,
		&registry.StaticFilter{TeamIDs: []string{"team-a", "team-b"}},
	)
	require.ErrorIs(t, err, filters.ErrStaticWidenDenied)
}

func TestV2PluginHooks_TypedEventAndPrivilegedHooks(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "hook-probe.sock")

	var updatedCount atomic.Int32
	var propCount atomic.Int32
	var installCount atomic.Int32
	var eventCount atomic.Int32

	srv := sdk.NewServer(nil)
	srv.OnMessageHasBeenUpdated(func(_ context.Context, req *sdk.MessageHookRequest) error {
		if req.Message == "after" {
			updatedCount.Add(1)
		}
		return nil
	})
	srv.OnChannelWillBeArchived(func(_ context.Context, req *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error) {
		if req.ChannelID == "c1" {
			return &sdk.ChannelHookResponse{RejectReason: "protected channel"}, nil
		}
		return &sdk.ChannelHookResponse{}, nil
	})
	srv.OnChannelWillBeRestored(func(_ context.Context, req *sdk.ChannelHookRequest) (*sdk.ChannelHookResponse, error) {
		if req.ChannelID == "c3" {
			return &sdk.ChannelHookResponse{RejectReason: "locked channel"}, nil
		}
		return &sdk.ChannelHookResponse{}, nil
	})
	srv.OnPropertyValuesHaveBeenUpdated(func(_ context.Context, req *sdk.PropertyValuesUpdatedRequest) error {
		if req.GroupID == "grp1" && req.TargetID == "tgt1" {
			propCount.Add(1)
		}
		return nil
	})
	srv.OnGenerateSupportData(func(_ context.Context) (*sdk.SupportDataResponse, error) {
		return &sdk.SupportDataResponse{
			Filename: "probe.txt",
			Content:  []byte("ok"),
		}, nil
	})
	srv.OnInstall(func(_ context.Context, req *sdk.LifecycleRequest) error {
		if req.PluginID == "com.example.hookprobe" && req.UserID == "admin1" {
			installCount.Add(1)
		}
		return nil
	})
	srv.OnEntityLookup(func(_ context.Context, req *sdk.EntityLookupRequest) (*sdk.EntityLookupResponse, error) {
		assert.Equal(t, "jira issue p1 7", fmt.Sprint(req.Provider, " ", req.Type, " ", req.PostID, " ", req.CreateAtMS))
		return &sdk.EntityLookupResponse{
			Found: true,
			Title: "Card:" + req.EntityRef,
			URL:   "https://example.invalid/" + req.EntityRef,
		}, nil
	})
	srv.OnDeliverEvent(func(_ context.Context, req *sdk.DeliverEventRequest) (*sdk.DeliverEventResponse, error) {
		if req.EventType == "UserHasBeenCreated" && !bytes.Contains(req.PayloadJSON, []byte("secret-hash")) {
			eventCount.Add(1)
		}
		return &sdk.DeliverEventResponse{Ack: true}, nil
	})
	srv.OnFileWillBeUploaded(func(_ context.Context, req *sdk.FileUploadRequest) (*sdk.FileUploadResponse, error) {
		if req.FileID == "f2" {
			return &sdk.FileUploadResponse{RejectReason: "executable blocked"}, nil
		}
		return &sdk.FileUploadResponse{
			FileID: req.FileID,
			Data:   bytes.ToUpper(req.Data),
		}, nil
	})
	srv.HandleHook("UserWillLogIn", func(_ context.Context, _ string, _ []byte) ([]byte, error) {
		return json.Marshal(map[string]string{"reject_reason": "mfa required"})
	})
	srv.HandleHook("ConfigurationWillBeSaved", func(_ context.Context, _ string, raw []byte) ([]byte, error) {
		var cfg model.Config
		_ = json.Unmarshal(raw, &cfg)
		if strings.Contains(string(raw), "s3cret") {
			return json.Marshal(map[string]any{"error": "the plugin sees the database password"})
		}
		cfg.TeamSettings.SiteName = model.NewPointer("changed by the plugin")
		return json.Marshal(map[string]any{"config": &cfg})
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

	manifest := &model.Manifest{Id: "com.example.hookprobe", Name: "Hook Probe", Version: "1.0.0", Hooks: []string{
		"UserHasBeenCreated", "UserWillLogIn", "ConfigurationWillBeSaved", "MessageHasBeenUpdated", "ChannelWillBeArchived", "ChannelWillBeRestored",
		"PropertyValuesHaveBeenUpdated", "GenerateSupportData", "OnInstall", "EntityLookup", "FileWillBeUploaded",
	}, Permissions: &model.ManifestPermissions{APIScopes: probeScopes}}
	require.NoError(t, rt.AttachExternalUDSPlugin(manifest, sock))

	hooks, err := rt.HooksForPlugin(manifest.Id)
	require.NoError(t, err)

	hooks.MessageHasBeenUpdated(&plugin.Context{RequestId: "r1"}, &model.Post{Id: "p1", Message: "after"}, &model.Post{Id: "p1", Message: "before"})
	require.Equal(t, int32(1), updatedCount.Load())

	require.Equal(t, "protected channel", hooks.ChannelWillBeArchived(nil, &model.Channel{Id: "c1", Name: "protected"}))
	require.Empty(t, hooks.ChannelWillBeArchived(nil, &model.Channel{Id: "c2", Name: "normal"}))
	require.Equal(t, "locked channel", hooks.ChannelWillBeRestored(nil, &model.Channel{Id: "c3", Name: "locked"}))

	hooks.PropertyValuesHaveBeenUpdated(nil, "u1", "grp1", "post", "tgt1", nil, nil)
	require.Equal(t, int32(1), propCount.Load())

	files, err := hooks.GenerateSupportData(nil)
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "probe.txt", files[0].Filename)

	require.NoError(t, hooks.OnInstall(nil, model.OnInstallEvent{UserId: "admin1"}))
	require.Equal(t, int32(1), installCount.Load())

	card, err := hooks.EntityLookup(nil, &model.EntityLookupRequest{Provider: "jira", Type: "issue", Value: "MM-42", UserID: "u1", PostID: "p1", CreateAt: 7})
	require.NoError(t, err)
	require.NotNil(t, card)
	require.Equal(t, "Card:MM-42", card.Title)
	require.Equal(t, "https://example.invalid/MM-42", card.URL)

	// Streaming FileWillBeUploaded: rewrite + reject.
	var outBuf bytes.Buffer
	rewritten, reason := hooks.FileWillBeUploaded(nil, &model.FileInfo{Id: "f1", Name: "note.txt"}, strings.NewReader("hello"), &outBuf)
	require.Empty(t, reason)
	require.NotNil(t, rewritten)
	require.Equal(t, "HELLO", outBuf.String())

	_, rejectReason := hooks.FileWillBeUploaded(nil, &model.FileInfo{Id: "f2", Name: "blocked.exe"}, strings.NewReader("mz"), &bytes.Buffer{})
	require.Equal(t, "executable blocked", rejectReason)

	hooks.UserHasBeenCreated(nil, &model.User{Id: "u42", Username: "alice", Password: "secret-hash"})
	require.Eventually(t, func() bool {
		return eventCount.Load() == 1
	}, 3*time.Second, 20*time.Millisecond)

	// Privileged sync hooks.
	require.Equal(t, "mfa required", hooks.UserWillLogIn(nil, &model.User{Id: "u42"}))
	newCfg := &model.Config{}
	newCfg.SetDefaults()
	newCfg.SqlSettings.DataSource = model.NewPointer("postgres://mmuser:s3cret@db/mm")
	newCfg.SqlSettings.DataSourceReplicas = []string{"postgres://mmuser:s3cret@replica/mm"}
	newCfg.SqlSettings.DataSourceSearchReplicas = []string{"postgres://mmuser:s3cret@search/mm"}
	newCfg.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{{DataSource: model.NewPointer("postgres://mmuser:s3cret@lag/mm")}}
	savedCfg, err := hooks.ConfigurationWillBeSaved(newCfg)
	require.NoError(t, err)
	require.Equal(t, "changed by the plugin", *savedCfg.TeamSettings.SiteName)
	require.Equal(t, newCfg.SqlSettings, savedCfg.SqlSettings)

	// Multi-plugin fan-out.
	var fanned []string
	rt.DispatchHookToActive(sdk.HookChannelWillBeArchived, nil, func(_ plugin.Hooks, m *model.Manifest) bool {
		fanned = append(fanned, m.Id)
		return true
	})
	require.Equal(t, []string{manifest.Id}, fanned)
	rt.DispatchHookToActive(sdk.HookChannelWillBeArchived, []string{manifest.Id}, func(plugin.Hooks, *model.Manifest) bool {
		t.Error("an excluded plugin was called")
		return true
	})

	// A plugin that stops answering must not block other logins, but the caller must know about a save.
	srv.Close()
	require.Empty(t, hooks.UserWillLogIn(nil, &model.User{Id: "u42"}))
	_, err = hooks.ConfigurationWillBeSaved(&model.Config{})
	var failed *hookCallError
	require.ErrorAs(t, err, &failed)
}

func TestBroadcastReachesEveryReplica(t *testing.T) {
	const id = "com.example.broadcast"
	event := &gateway.V2ReplicaEvent{Topic: "oauth_done", Payload: []byte("u1")}
	manifest := &model.Manifest{
		Id: id, ProtocolVersion: 2, Hooks: []string{sdk.HookReceiveReplicaEvent},
		Permissions: &model.ManifestPermissions{APIScopes: []string{"cluster:broadcast"}},
	}
	replica := func(received *atomic.Int32) *sdk.Server {
		srv := sdk.NewServer(nil)
		srv.OnReceiveReplicaEvent(func(_ context.Context, ev *sdk.ReplicaEvent) error {
			if ev.Topic == "oauth_done" && string(ev.Payload) == "u1" {
				received.Add(1)
			}
			return nil
		})
		return srv
	}
	isReplicaEvent := func(m *model.ClusterMessage) bool { return m.Event == clusterEventPluginV2ReplicaEvent }

	t.Run("mode 4 calls each replica once and needs no other server", func(t *testing.T) {
		cluster := &testlib.FakeClusterInterface{}
		th := SetupWithClusterMock(t, cluster)
		srvReloader, cliReloader := setupMode4MTLSFixtures(t, id, "mm")
		var received [2]atomic.Int32
		var addrs []string
		for i := range received {
			srv := replica(&received[i])
			addr, err := srv.ServeMTLS("127.0.0.1:0", srvReloader, "mm-core.mm.svc")
			require.NoError(t, err)
			require.NoError(t, srv.Activate(t.Context()))
			t.Cleanup(func() { _ = srv.Drain(context.Background()) })
			addrs = append(addrs, addr)
		}
		th.Server.SyncPluginV2GrantFromManifest(manifest)
		attachRemotePlugin(th.App.ch.GetPluginRuntime().V2(), &managedV2Plugin{
			pluginID: id, mode: PluginMode4RemoteV2, manifest: manifest, implemented: map[string]bool{},
			mode4Pool: newMode4ClientPool(registry.SANForPlugin(id, "mm"), cliReloader, resolverFor(addrs...)),
		})

		require.NoError(t, NewPluginV2GatewayBackend(th.App, nil, nil, nil).BroadcastReplicaEvent(t.Context(), id, event))
		require.Eventually(t, func() bool { return received[0].Load() == 1 && received[1].Load() == 1 }, 5*time.Second, 20*time.Millisecond)
		require.Empty(t, cluster.SelectMessages(isReplicaEvent))
	})

	attachMode3 := func(t *testing.T, th *TestHelper, received *atomic.Int32) {
		t.Helper()
		enablePluginV2Mode3(th)
		srv := replica(received)
		sock := sdk.SocketPathForPlugin(t.TempDir(), "plugin")
		require.NoError(t, srv.ServeUDS(sock))
		require.NoError(t, srv.Activate(t.Context()))
		t.Cleanup(func() { _ = srv.Drain(context.Background()) })
		require.NoError(t, th.App.ch.GetPluginRuntime().V2().AttachExternalUDSPlugin(manifest, sock))
	}

	t.Run("mode 3 calls the plugin on this server and on the others", func(t *testing.T) {
		cluster := &testlib.FakeClusterInterface{}
		th := SetupWithClusterMock(t, cluster)
		var received atomic.Int32
		attachMode3(t, th, &received)

		require.NoError(t, NewPluginV2GatewayBackend(th.App, nil, nil, nil).BroadcastReplicaEvent(t.Context(), id, event))
		sent := cluster.SelectMessages(isReplicaEvent)
		require.Len(t, sent, 1)
		require.Eventually(t, func() bool { return received.Load() == 1 }, 5*time.Second, 20*time.Millisecond)

		// The other server receives the message.
		th.Server.clusterPluginV2ReplicaEventHandler(sent[0])
		require.Eventually(t, func() bool { return received.Load() == 2 }, 5*time.Second, 20*time.Millisecond)
	})

	t.Run("mode 3 works on a single server", func(t *testing.T) {
		th := Setup(t)
		require.Nil(t, th.App.Cluster())
		var received atomic.Int32
		attachMode3(t, th, &received)

		require.NoError(t, NewPluginV2GatewayBackend(th.App, nil, nil, nil).BroadcastReplicaEvent(t.Context(), id, event))
		require.Eventually(t, func() bool { return received.Load() == 1 }, 5*time.Second, 20*time.Millisecond)
	})
}

func TestSharedChannelSyncReportsAFailedCall(t *testing.T) {
	call := func(context.Context, string, []byte) ([]byte, error) { return nil, errors.New("runner is gone") }
	names := []string{"OnSharedChannelsSyncMsg", "OnSharedChannelsAttachmentSyncMsg", "OnSharedChannelsProfileImageSyncMsg"}
	mp := &managedV2Plugin{pluginID: "com.example.sync", mode: PluginMode2RemoteRunner, manifest: &model.Manifest{Id: "com.example.sync"}}
	mp.mode2Hooks, mp.mode2HooksErr, mp.mode2Closer = plugin.NewRPCClientHooks(call, mlog.CreateConsoleTestLogger(t), names)
	hooks := NewV2PluginRuntime(nil, nil).newV2PluginHooks(mp)

	_, err := hooks.OnSharedChannelsSyncMsg(&model.SyncMsg{}, &model.RemoteCluster{})
	require.ErrorContains(t, err, "runner is gone")
	require.ErrorContains(t, hooks.OnSharedChannelsAttachmentSyncMsg(&model.FileInfo{}, &model.Post{}, &model.RemoteCluster{}), "runner is gone")
	require.ErrorContains(t, hooks.OnSharedChannelsProfileImageSyncMsg(&model.User{}, &model.RemoteCluster{}), "runner is gone")
}

func TestAgentsBridgeFindsAV2Plugin(t *testing.T) {
	th := Setup(t)
	bridge := &liveAgentsBridge{ch: th.App.ch}
	available, _ := bridge.Status(th.Context)
	require.False(t, available)

	sock := sdk.SocketPathForPlugin(t.TempDir(), "plugin")
	srv := sdk.NewServer(nil)
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(t.Context()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })
	enablePluginV2Mode3(th)
	require.NoError(t, th.App.ch.GetPluginRuntime().V2().AttachExternalUDSPlugin(&model.Manifest{Id: aiPluginID, Version: "2.0.0", ProtocolVersion: 2}, sock))

	available, reason := bridge.Status(th.Context)
	require.True(t, available, reason)
}
