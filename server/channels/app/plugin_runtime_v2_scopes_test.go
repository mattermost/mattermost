// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestEveryHookWithContentNeedsAScope(t *testing.T) {
	// A hook that gets several of these needs the first scope that matches.
	content := []struct {
		scope string
		types []reflect.Type
	}{
		{"posts:read", []reflect.Type{
			reflect.TypeFor[*model.Post](), reflect.TypeFor[[]*model.Post](), reflect.TypeFor[*model.Draft](),
			reflect.TypeFor[*model.ScheduledPost](), reflect.TypeFor[*model.PushNotification](), reflect.TypeFor[*model.EmailNotification](),
			reflect.TypeFor[*model.SyncMsg](),
		}},
		{"files:read", []reflect.Type{reflect.TypeFor[*model.FileInfo]()}},
		{"reactions:read", []reflect.Type{reflect.TypeFor[*model.Reaction]()}},
		{"channels:read", []reflect.Type{reflect.TypeFor[*model.Channel](), reflect.TypeFor[*model.ChannelMember]()}},
		{"teams:read", []reflect.Type{reflect.TypeFor[*model.TeamMember]()}},
		{"properties:read", []reflect.Type{reflect.TypeFor[[]*model.PropertyValue]()}},
		{"users:read", []reflect.Type{reflect.TypeFor[*model.User](), reflect.TypeFor[[]model.Preference]()}},
	}
	scopeOf := func(m reflect.Method) string {
		for _, c := range content {
			for in := range m.Type.Ins() {
				if slices.Contains(c.types, in) {
					return c.scope
				}
			}
		}
		return ""
	}
	for m := range reflect.TypeFor[plugin.Hooks]().Methods() {
		require.Equal(t, scopeOf(m), contract.HookScope(m.Name), m.Name)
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
			Hooks:       []string{"MessageWillBePosted", "MessageWillBeUpdated", "MessageHasBeenPosted", "ValidateMessage"},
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

func attachV2Plugin(t *testing.T, th *TestHelper, srv *sdk.Server, manifest *model.Manifest) *V2PluginRuntime {
	t.Helper()
	enablePluginV2Mode3(th)
	rt := NewPluginRuntimeManager(th.App.ch, nil)
	t.Cleanup(rt.Shutdown)
	sock := sdk.SocketPathForPlugin(t.TempDir(), "plugin")
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(manifest, sock))
	return rt.V2()
}

func TestChangingAMessageNeedsPostsWrite(t *testing.T) {
	th := Setup(t).InitBasic(t)
	srv := sdk.NewServer(nil)
	edit := func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		if req.Message == "reject" {
			return &sdk.MessageHookResponse{RejectReason: "no"}, nil
		}
		return &sdk.MessageHookResponse{ModifiedMessage: "changed"}, nil
	}
	srv.OnMessageWillBePosted(edit)
	srv.OnMessageWillBeUpdated(edit)
	manifest := &model.Manifest{
		Id: "com.example.editor", Version: "1.0.0", ProtocolVersion: 2, Runtime: "native",
		Hooks:       []string{"MessageWillBePosted", "MessageWillBeUpdated"},
		Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read"}},
	}
	v2 := attachV2Plugin(t, th, srv, manifest)
	ctx, pctx := context.Background(), &plugin.Context{}
	post := func(message string) *model.Post {
		return &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: message}
	}
	requireMessage := func(want string) {
		t.Helper()
		created, _, _, err := v2.DispatchMessageWillBePosted(ctx, pctx, post("hello"))
		require.NoError(t, err)
		require.Equal(t, want, created.Message)
		updated, _, _, err := v2.DispatchMessageWillBeUpdated(ctx, pctx, post("hello"), post("old"))
		require.NoError(t, err)
		require.Equal(t, want, updated.Message)
	}

	requireMessage("hello")
	_, reason, _, _ := v2.DispatchMessageWillBePosted(ctx, pctx, post("reject"))
	require.Equal(t, "no", reason, "rejecting a message needs only posts:read")
	guard, err := v2.HooksForPluginWithRPCErr(manifest.Id)
	require.NoError(t, err)
	_, _, err = guard.MessageWillBePostedWithRPCErr(pctx, post("hello"))
	require.ErrorContains(t, err, "posts:write")

	writer := *manifest
	writer.Permissions = &model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}}
	th.Server.SyncPluginV2GrantFromManifest(&writer)
	requireMessage("changed")
}

func TestUndeclaredHooksAreNotCalled(t *testing.T) {
	th := Setup(t).InitBasic(t)
	var calls atomic.Int64
	srv := sdk.NewServer(nil)
	srv.OnMessageHasBeenPosted(func(context.Context, *sdk.MessageHookRequest) error {
		calls.Add(1)
		return nil
	})
	srv.OnConfigurationChange(func(context.Context) error {
		calls.Add(1)
		return nil
	})
	srv.OnExecuteCommand(func(context.Context, *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
		calls.Add(1)
		return &sdk.ExecuteCommandResponse{Text: "ran"}, nil
	})
	srv.OnDeactivate(func(context.Context) error {
		calls.Add(1)
		return nil
	})
	srv.SetHTTPHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	id := "com.example.undeclared"
	v2 := attachV2Plugin(t, th, srv, &model.Manifest{
		Id: id, Version: "1.0.0", ProtocolVersion: 2, Runtime: "native",
		Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read"}},
	})
	calls.Store(0) // the SDK ran OnConfigurationChange itself when it started

	ctx, pctx := context.Background(), &plugin.Context{}
	require.Empty(t, v2.DispatchMessageHasBeenPosted(ctx, pctx, &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id}))
	v2.OnConfigurationChange(ctx)
	_, err := v2.ExecuteCommand(ctx, id, pctx, &model.CommandArgs{Command: "/x"})
	require.ErrorContains(t, err, "does not declare the hook ExecuteCommand")
	rec := httptest.NewRecorder()
	require.NoError(t, v2.ServeHTTP(id, pctx, rec, httptest.NewRequest(http.MethodGet, "/", nil)))
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.True(t, v2.Deactivate(id))
	require.Zero(t, calls.Load())
}

func TestASlowCommandFailsWithGatewayTimeout(t *testing.T) {
	th := Setup(t).InitBasic(t)
	srv := sdk.NewServer(nil)
	srv.OnExecuteCommand(func(ctx context.Context, _ *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	id := "com.example.slow"
	v2 := attachV2Plugin(t, th, srv, &model.Manifest{
		Id: id, Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Hooks: []string{"ExecuteCommand"},
	})
	metrics := &mocks.MetricsInterface{}
	metrics.On("ObservePluginHookDuration", id, "ExecuteCommand", false, mock.AnythingOfType("float64")).Once()
	metrics.On("IncrementPluginHookTimeoutCounter", id, "ExecuteCommand").Once()
	v2.metrics = func() einterfaces.MetricsInterface { return metrics }
	v2.SetHookTimeoutOverride(id, 50*time.Millisecond)

	_, err := v2.ExecuteCommand(context.Background(), id, &plugin.Context{}, &model.CommandArgs{Command: "/slow"})
	require.Equal(t, http.StatusGatewayTimeout, model.AsAppError(err).StatusCode)
	metrics.AssertExpectations(t)
}
