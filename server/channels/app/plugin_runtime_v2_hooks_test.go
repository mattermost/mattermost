// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestHookDispatchMatrix_CoversEveryPluginHooksMethod(t *testing.T) {
	matrix := HookDispatchMatrix()
	byName := make(map[string]HookParityEntry, len(matrix))
	for _, entry := range matrix {
		require.NotEmpty(t, entry.HookName)
		require.NotEmpty(t, entry.Mode2, "hook %s missing Mode2 dispatch", entry.HookName)
		require.NotEmpty(t, entry.Mode3, "hook %s missing Mode3 dispatch", entry.HookName)
		require.NotEmpty(t, entry.Mode4, "hook %s missing Mode4 dispatch", entry.HookName)
		_, dup := byName[entry.HookName]
		require.False(t, dup, "duplicate hook in matrix: %s", entry.HookName)
		byName[entry.HookName] = entry
	}

	hooksType := reflect.TypeOf((*plugin.Hooks)(nil)).Elem()
	for i := 0; i < hooksType.NumMethod(); i++ {
		m := hooksType.Method(i)
		_, ok := byName[m.Name]
		require.True(t, ok, "plugin.Hooks method %q missing from HookDispatchMatrix()", m.Name)
	}
}

func TestCriticalLoginAndConfigHooks_TierRules94(t *testing.T) {
	for _, hookName := range []string{"UserWillLogIn", "OnSAMLLogin", "ConfigurationWillBeSaved"} {
		t.Run(hookName, func(t *testing.T) {
			tier := contract.ClassifyRiskTier(contract.ManifestPermissions{
				PluginID:    "com.example.authhook",
				StaticHooks: []string{hookName},
			})
			require.Equal(t, contract.TierCritical, tier, "hook %s must be Critical per Section 9.4", hookName)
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

	rev, err := fs.UpdateHookFilterWithPredicates(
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
	_, err = fs.UpdateHookFilterWithPredicates(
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

func TestV2PluginHooks_TypedEventAndCriticalHookParity(t *testing.T) {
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
		if req.PluginID == "com.example.hookprobe" {
			installCount.Add(1)
		}
		return nil
	})
	srv.OnEntityLookup(func(_ context.Context, req *sdk.EntityLookupRequest) (*sdk.EntityLookupResponse, error) {
		return &sdk.EntityLookupResponse{
			Found: true,
			Title: "Card:" + req.EntityRef,
			URL:   "https://example.invalid/" + req.EntityRef,
		}, nil
	})
	srv.OnDeliverEvent(func(_ context.Context, req *sdk.DeliverEventRequest) (*sdk.DeliverEventResponse, error) {
		if req.EventType == "UserHasBeenCreated" || req.EventType == "custom.event" {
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

	manifest := &model.Manifest{Id: "com.example.hookprobe", Name: "Hook Probe", Version: "1.0.0"}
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

	card, err := hooks.EntityLookup(nil, &model.EntityLookupRequest{Type: "issue", Value: "MM-42", UserID: "u1"})
	require.NoError(t, err)
	require.NotNil(t, card)
	require.Equal(t, "Card:MM-42", card.Title)

	// Streaming FileWillBeUploaded: rewrite + reject.
	var outBuf bytes.Buffer
	rewritten, reason := hooks.FileWillBeUploaded(nil, &model.FileInfo{Id: "f1", Name: "note.txt"}, strings.NewReader("hello"), &outBuf)
	require.Empty(t, reason)
	require.NotNil(t, rewritten)
	require.Equal(t, "HELLO", outBuf.String())

	_, rejectReason := hooks.FileWillBeUploaded(nil, &model.FileInfo{Id: "f2", Name: "blocked.exe"}, strings.NewReader("mz"), &bytes.Buffer{})
	require.Equal(t, "executable blocked", rejectReason)

	// OnEvent + async events.Dispatcher hook.
	require.NoError(t, hooks.OnEvent(nil, &model.EventDelivery{ID: "ev1", Event: "custom.event"}))
	hooks.UserHasBeenCreated(nil, &model.User{Id: "u42", Username: "alice"})
	require.Eventually(t, func() bool {
		return eventCount.Load() >= 2
	}, 3*time.Second, 20*time.Millisecond)

	// Critical sync hooks.
	require.Equal(t, "mfa required", hooks.UserWillLogIn(nil, &model.User{Id: "u42"}))
	savedCfg, err := hooks.ConfigurationWillBeSaved(&model.Config{})
	require.NoError(t, err)
	require.NotNil(t, savedCfg)

	// Multi-plugin fan-out.
	var fanned []string
	rt.DispatchHookToActive(sdk.HookChannelWillBeArchived, func(_ plugin.Hooks, m *model.Manifest) bool {
		fanned = append(fanned, m.Id)
		return true
	})
	require.Equal(t, []string{manifest.Id}, fanned)
}
