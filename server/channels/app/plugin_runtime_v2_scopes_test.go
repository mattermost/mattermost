// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestEveryHookWithMessageContentNeedsPostsRead(t *testing.T) {
	content := []reflect.Type{
		reflect.TypeFor[*model.Post](), reflect.TypeFor[[]*model.Post](), reflect.TypeFor[*model.Draft](),
		reflect.TypeFor[*model.ScheduledPost](), reflect.TypeFor[*model.PushNotification](), reflect.TypeFor[*model.EmailNotification](),
		reflect.TypeFor[*model.SyncMsg](),
	}
	for m := range reflect.TypeFor[plugin.Hooks]().Methods() {
		for in := range m.Type.Ins() {
			if slices.Contains(content, in) {
				require.Equal(t, "posts:read", contract.HookScope(m.Name), m.Name)
			}
		}
	}
	require.Equal(t, "posts:read", contract.HookScope(sdk.HookValidateMessage))
}

func TestMessageHooksNeedPostsRead(t *testing.T) {
	th := Setup(t).InitBasic(t)
	enablePluginV2Mode3(th)
	rt := NewPluginRuntimeManager(th.App.ch, nil)
	t.Cleanup(rt.Shutdown)

	var calls atomic.Int64
	srv := sdk.NewServer(nil)
	srv.OnMessageWillBePosted(func(context.Context, *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		calls.Add(1)
		return &sdk.MessageHookResponse{}, nil
	})
	srv.OnMessageWillBeUpdated(func(context.Context, *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		calls.Add(1)
		return &sdk.MessageHookResponse{}, nil
	})
	srv.OnMessageHasBeenPosted(func(context.Context, *sdk.MessageHookRequest) error {
		calls.Add(1)
		return nil
	})
	srv.OnValidateMessage(func(context.Context, *sdk.MessageHookRequest) (*sdk.ValidationResponse, error) {
		calls.Add(1)
		return &sdk.ValidationResponse{Allow: true}, nil
	})
	sock := sdk.SocketPathForPlugin(t.TempDir(), "reader")
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })

	manifest := func(scopes ...string) *model.Manifest {
		return &model.Manifest{
			Id: "com.example.reader", Version: "1.0.0", ProtocolVersion: 2, Runtime: "native",
			Permissions: &model.ManifestPermissions{APIScopes: scopes},
		}
	}
	post := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "secret"}
	// send returns how often the plugin was called, and the error a channel guard gets.
	send := func() (int64, error) {
		calls.Store(0)
		ctx, pctx := context.Background(), &plugin.Context{}
		_, _, _, appErr := rt.V2().DispatchMessageWillBePosted(ctx, pctx, post)
		require.NoError(t, appErr)
		_, _, _, appErr = rt.V2().DispatchMessageWillBeUpdated(ctx, pctx, post, post)
		require.NoError(t, appErr)
		rt.V2().DispatchMessageHasBeenPosted(ctx, pctx, post)

		hooks, err := rt.V2().HooksForPlugin("com.example.reader")
		require.NoError(t, err)
		_, _ = hooks.MessageWillBePosted(pctx, post)
		_, _ = hooks.MessageWillBeUpdated(pctx, post, post)
		hooks.MessageHasBeenPosted(pctx, post)

		guard, err := rt.V2().HooksForPluginWithRPCErr("com.example.reader")
		require.NoError(t, err)
		_, _, err = guard.MessageWillBePostedWithRPCErr(pctx, post)
		return calls.Load(), err
	}

	require.NoError(t, rt.V2().AttachExternalUDSPlugin(manifest("channels:read"), sock))
	n, err := send()
	require.Zero(t, n, "a plugin without posts:read received a message")
	require.ErrorContains(t, err, "posts:read")

	th.Server.SyncPluginV2GrantFromManifest(manifest("posts:read"))
	n, err = send()
	require.EqualValues(t, 10, n)
	require.NoError(t, err)

	th.Server.SyncPluginV2GrantFromManifest(manifest("channels:read"))
	n, err = send()
	require.Zero(t, n, "the running plugin still received messages after it lost posts:read")
	require.ErrorContains(t, err, "posts:read")
}
