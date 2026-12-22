// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestResolvePluginPlacement_Precedence(t *testing.T) {
	v1Manifest := &model.Manifest{Id: "com.example.v1", Name: "V1"}
	v2ProtoManifest := &model.Manifest{Id: "com.example.v2p", Name: "V2P", ProtocolVersion: 2}
	v2RuntimeManifest := &model.Manifest{Id: "com.example.v2r", Name: "V2R", Runtime: "native"}

	tests := []struct {
		name     string
		manifest *model.Manifest
		regEntry *registry.PluginEntry
		want     PluginMode
	}{
		{
			name:     "v1 manifest without registry defaults to Mode 1 local go-plugin",
			manifest: v1Manifest,
			regEntry: nil,
			want:     PluginMode1InProcessV1,
		},
		{
			name:     "v1 manifest with local registry stays Mode 1",
			manifest: v1Manifest,
			regEntry: &registry.PluginEntry{PluginID: "com.example.v1", Placement: registry.PlacementInProcess, Runtime: registry.RuntimeRunner},
			want:     PluginMode1InProcessV1,
		},
		{
			name:     "v1 manifest with remote runner registry resolves to Mode 2",
			manifest: v1Manifest,
			regEntry: &registry.PluginEntry{PluginID: "com.example.v1", Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner},
			want:     PluginMode2RemoteRunner,
		},
		{
			name:     "v1 manifest overridden by remote native registry resolves to Mode 4",
			manifest: v1Manifest,
			regEntry: &registry.PluginEntry{PluginID: "com.example.v1", Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2},
			want:     PluginMode4RemoteV2,
		},
		{
			name:     "v1 manifest with the registry entry of its earlier v2 version resolves to Mode 1",
			manifest: v1Manifest,
			regEntry: &registry.PluginEntry{PluginID: "com.example.v1", Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2, ManagedBy: "console"},
			want:     PluginMode1InProcessV1,
		},
		{
			name:     "v2 protocol_version=2 manifest without registry resolves to Mode 3 local UDS",
			manifest: v2ProtoManifest,
			regEntry: nil,
			want:     PluginMode3LocalUDS,
		},
		{
			name:     "v2 runtime=native manifest without registry resolves to Mode 3 local UDS",
			manifest: v2RuntimeManifest,
			regEntry: nil,
			want:     PluginMode3LocalUDS,
		},
		{
			name:     "remote runner entry explicitly overrides v2 manifest if runtime=runner",
			manifest: v2ProtoManifest,
			regEntry: &registry.PluginEntry{PluginID: "com.example.v2p", Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner, ProtocolVersion: 1},
			want:     PluginMode2RemoteRunner,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolvePluginPlacement(tc.manifest, tc.regEntry)
			require.Equal(t, tc.want, got)
		})
	}
}

// TestPluginRuntime_V1V2Parity runs identical plugin business logic under BOTH
// V1PluginRuntime (Mode 1 go-plugin) and V2PluginRuntime (Mode 3 UDS sdk.Server)
// and verifies identical behavior across:
//   - Implemented() capability bitmap
//   - MessageWillBePosted (pass, modify message+props, reject reason, DismissPostError)
//   - MessageWillBeUpdated (modify, reject)
//   - MessageHasBeenPosted (async delivery)
//   - ExecuteCommand (with PluginCommandOwner routing)
//   - ServeHTTP (streaming flush + client actor-token stripping + Core-signed token)
//   - ServeInternalPluginRequest
//   - OnConfigurationChange
//   - Statuses() (running=2, stopped=1)
func TestPluginRuntime_V1V2Parity(t *testing.T) {
	th := Setup(t)
	th.InitBasic(t)

	pluginDir := t.TempDir()
	webappDir := t.TempDir()

	// Compile a real Mode 1 v1 plugin implementing the shared parity behavior.
	v1ID := "com.example.parity.v1"
	v1Dir := filepath.Join(pluginDir, v1ID)
	require.NoError(t, os.MkdirAll(v1Dir, 0755))

	v1Code := `package main

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type ParityPlugin struct {
	plugin.MattermostPlugin
	configChanges atomic.Int64
	postedCount   atomic.Int64
}

func (p *ParityPlugin) OnConfigurationChange() error {
	p.configChanges.Add(1)
	return nil
}

func (p *ParityPlugin) MessageWillBePosted(_ *plugin.Context, post *model.Post) (*model.Post, string) {
	switch {
	case strings.Contains(post.Message, "REJECT_ME"):
		return nil, "forbidden phrase"
	case strings.Contains(post.Message, "DISMISS_ME"):
		return nil, plugin.DismissPostError
	case strings.Contains(post.Message, "MODIFY_ME"):
		cloned := post.Clone()
		cloned.Message = post.Message + " [rewritten]"
		cloned.AddProp("rewritten", "yes")
		return cloned, ""
	default:
		return post, ""
	}
}

func (p *ParityPlugin) MessageWillBeUpdated(_ *plugin.Context, newPost, _ *model.Post) (*model.Post, string) {
	if strings.Contains(newPost.Message, "REJECT_UPDATE") {
		return nil, "update forbidden"
	}
	if strings.Contains(newPost.Message, "MODIFY_UPDATE") {
		cloned := newPost.Clone()
		cloned.Message = newPost.Message + " [edited]"
		return cloned, ""
	}
	return newPost, ""
}

func (p *ParityPlugin) MessageHasBeenPosted(_ *plugin.Context, _ *model.Post) {
	p.postedCount.Add(1)
}

func (p *ParityPlugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	return &model.CommandResponse{
		ResponseType: model.CommandResponseTypeEphemeral,
		Text:         "echo:" + args.Command,
		Username:     "parity-bot",
		Props:        map[string]any{"source": "parity"},
	}, nil
}

func (p *ParityPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/stats":
		fmt.Fprintf(w, "cfg=%d posted=%d user=%s src=%s",
			p.configChanges.Load(), p.postedCount.Load(),
			r.Header.Get("Mattermost-User-Id"), r.Header.Get("Mattermost-Plugin-ID"))
	case "/stream":
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		fmt.Fprint(w, "chunk1\n")
		if flusher != nil {
			flusher.Flush()
		}
		fmt.Fprint(w, "chunk2\n")
		if flusher != nil {
			flusher.Flush()
		}
	default:
		http.NotFound(w, r)
	}
}

func main() {
	plugin.ClientMain(&ParityPlugin{})
}
`
	v1Bin := filepath.Join(v1Dir, "plugin.exe")
	utils.CompileGo(t, v1Code, v1Bin)
	v1ManifestJSON := `{"id":"` + v1ID + `","name":"Parity V1","version":"1.0.0","server":{"executable":"plugin.exe"}}`
	require.NoError(t, os.WriteFile(filepath.Join(v1Dir, "plugin.json"), []byte(v1ManifestJSON), 0600))

	newAPI := func(manifest *model.Manifest) plugin.API {
		return th.App.NewPluginAPI(th.Context, manifest)
	}
	env, err := plugin.NewEnvironment(newAPI, NewDriverImpl(th.App.Srv()), pluginDir, webappDir, th.App.Log(), nil)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	t.Cleanup(func() {
		if rt := th.App.ch.GetPluginRuntime(); rt != nil {
			rt.Shutdown()
		}
	})

	rt := th.App.ch.GetPluginRuntime()
	require.NotNil(t, rt)

	// Activate v1 plugin under V1PluginRuntime.
	_, activated, err := rt.V1().Activate(v1ID)
	require.NoError(t, err)
	require.True(t, activated)

	// Start an in-process v2 sdk.Server over Linux UDS implementing the EXACT same logic.
	v2ID := "com.example.parity.v2"
	var (
		v2ConfigChanges atomic.Int64
		v2PostedCount   atomic.Int64
		v2SeenActorTok  atomic.Value
		v2LastPostedID  atomic.Value
	)
	v2Srv := sdk.NewServer(nil)
	v2Srv.OnConfigurationChange(func(_ context.Context) error {
		v2ConfigChanges.Add(1)
		return nil
	})
	v2Srv.OnMessageWillBePosted(func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		switch {
		case strings.Contains(req.Message, "REJECT_ME"):
			return &sdk.MessageHookResponse{RejectReason: "forbidden phrase"}, nil
		case strings.Contains(req.Message, "DISMISS_ME"):
			return &sdk.MessageHookResponse{RejectReason: plugin.DismissPostError}, nil
		case strings.Contains(req.Message, "MODIFY_ME"):
			return &sdk.MessageHookResponse{
				ModifiedMessage: req.Message + " [rewritten]",
				ModifiedProps:   map[string]string{"rewritten": "yes"},
			}, nil
		default:
			return &sdk.MessageHookResponse{}, nil
		}
	})
	v2Srv.OnMessageWillBeUpdated(func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		if strings.Contains(req.Message, "REJECT_UPDATE") {
			return &sdk.MessageHookResponse{RejectReason: "update forbidden"}, nil
		}
		if strings.Contains(req.Message, "MODIFY_UPDATE") {
			return &sdk.MessageHookResponse{ModifiedMessage: req.Message + " [edited]"}, nil
		}
		return &sdk.MessageHookResponse{}, nil
	})
	v2Srv.OnMessageHasBeenPosted(func(_ context.Context, req *sdk.MessageHookRequest) error {
		v2PostedCount.Add(1)
		v2LastPostedID.Store(req.PostID)
		return nil
	})
	v2Srv.OnExecuteCommand(func(_ context.Context, req *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
		return &sdk.ExecuteCommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral,
			Text:         "echo:" + req.Command,
			Username:     "parity-bot",
			Props:        map[string]any{"source": "parity"},
		}, nil
	})
	streamChunk1Gate := make(chan struct{})
	v2Srv.SetHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tok := r.Header.Get(gateway.ActorTokenHeader); tok != "" {
			v2SeenActorTok.Store(tok)
		}
		switch r.URL.Path {
		case "/stats":
			_, _ = w.Write([]byte(
				"cfg=" + strconv.FormatInt(v2ConfigChanges.Load(), 10) +
					" posted=" + strconv.FormatInt(v2PostedCount.Load(), 10) +
					" user=" + r.Header.Get("Mattermost-User-Id") +
					" src=" + r.Header.Get("Mattermost-Plugin-ID"),
			))
		case "/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("chunk1\n"))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-streamChunk1Gate:
			case <-r.Context().Done():
				return
			}
			_, _ = w.Write([]byte("chunk2\n"))
			if flusher != nil {
				flusher.Flush()
			}
		default:
			http.NotFound(w, r)
		}
	}))
	udsSock := sdk.SocketPathForPlugin(t.TempDir(), "parity-v2")
	require.NoError(t, v2Srv.ServeUDS(udsSock))
	require.NoError(t, v2Srv.Activate(context.Background()))
	t.Cleanup(func() {
		_ = v2Srv.Drain(context.Background())
	})

	v2Manifest := &model.Manifest{
		Id:              v2ID,
		Name:            "Parity V2",
		Permissions:     &model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}},
		Hooks:           []string{"OnConfigurationChange", "MessageWillBePosted", "MessageWillBeUpdated", "MessageHasBeenPosted", "ExecuteCommand", "ServeHTTP"},
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
	}
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(v2Manifest, udsSock))

	// 1. Implemented() capability bitmap parity.
	v1Hooks, err := rt.V1().HooksForPlugin(v1ID)
	require.NoError(t, err)
	v2Hooks, err := rt.V2().HooksForPlugin(v2ID)
	require.NoError(t, err)

	v1Impl, err := v1Hooks.Implemented()
	require.NoError(t, err)
	v2Impl, err := v2Hooks.Implemented()
	require.NoError(t, err)

	expectedCoreHooks := []string{
		"ExecuteCommand",
		"MessageHasBeenPosted",
		"MessageWillBePosted",
		"MessageWillBeUpdated",
		"OnConfigurationChange",
		"ServeHTTP",
	}
	for _, h := range expectedCoreHooks {
		require.Contains(t, v1Impl, h, "v1 Implemented missing %s", h)
		require.Contains(t, v2Impl, h, "v2 Implemented missing %s", h)
	}
	require.NotContains(t, v1Impl, "FileWillBeUploaded")
	require.NotContains(t, v2Impl, "FileWillBeUploaded")

	// 2. MessageWillBePosted parity: pass, modify, reject, DismissPostError.
	pctx := &plugin.Context{RequestId: model.NewId(), SessionId: model.NewId()}
	cases := []struct {
		name         string
		msg          string
		expectMsg    string
		expectProp   string
		expectReject bool
		expectErrID  string
	}{
		{name: "pass", msg: "hello world", expectMsg: "hello world"},
		{name: "modify", msg: "please MODIFY_ME", expectMsg: "please MODIFY_ME [rewritten]", expectProp: "yes"},
		{name: "reject", msg: "do REJECT_ME now", expectReject: true, expectErrID: "Post rejected by plugin. forbidden phrase"},
		{name: "dismiss", msg: "please DISMISS_ME", expectReject: true, expectErrID: plugin.DismissPostError},
	}
	for _, tc := range cases {
		t.Run("MessageWillBePosted/"+tc.name, func(t *testing.T) {
			post1 := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: tc.msg}
			post2 := post1.Clone()

			res1, reason1 := v1Hooks.MessageWillBePosted(pctx, post1)
			res2, reason2, _, dispatchErr := rt.V2().DispatchMessageWillBePosted(context.Background(), pctx, post2)

			require.Equal(t, reason1, reason2)
			if tc.expectReject {
				require.Error(t, dispatchErr)
				require.Equal(t, tc.expectErrID, model.AsAppError(dispatchErr).Id)
				require.Nil(t, res2)
				return
			}
			require.NoError(t, dispatchErr)
			if res1 == nil {
				res1 = post1
			}
			for _, res := range []*model.Post{res1, res2} {
				require.Equal(t, tc.expectMsg, res.Message)
				if tc.expectProp != "" {
					require.Equal(t, tc.expectProp, res.GetProp("rewritten"))
				}
			}
		})
	}

	// 3. MessageWillBeUpdated parity: modify + reject.
	t.Run("MessageWillBeUpdated", func(t *testing.T) {
		oldPost := &model.Post{Id: model.NewId(), ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "orig"}
		mod1 := &model.Post{Id: oldPost.Id, ChannelId: oldPost.ChannelId, UserId: oldPost.UserId, Message: "MODIFY_UPDATE"}
		mod2 := mod1.Clone()

		r1, _ := v1Hooks.MessageWillBeUpdated(pctx, mod1, oldPost)
		r2, _, _, updateErr := rt.V2().DispatchMessageWillBeUpdated(context.Background(), pctx, mod2, oldPost)
		require.NoError(t, updateErr)
		require.Equal(t, r1.Message, r2.Message)
		require.Equal(t, "MODIFY_UPDATE [edited]", r2.Message)

		rejected := &model.Post{Id: oldPost.Id, ChannelId: oldPost.ChannelId, UserId: oldPost.UserId, Message: "REJECT_UPDATE"}
		_, reason1 := v1Hooks.MessageWillBeUpdated(pctx, rejected.Clone(), oldPost)
		_, reason2, _, updateErr := rt.V2().DispatchMessageWillBeUpdated(context.Background(), pctx, rejected, oldPost)
		require.Error(t, updateErr)
		require.Equal(t, reason1, reason2)
	})

	// 4. MessageHasBeenPosted.
	posted := &model.Post{Id: model.NewId(), ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "posted!"}
	v1Hooks.MessageHasBeenPosted(pctx, posted)
	d2 := rt.V2().DispatchMessageHasBeenPosted(context.Background(), pctx, posted)
	require.Contains(t, d2, v2ID)
	require.Equal(t, posted.Id, v2LastPostedID.Load())

	// 5. OnConfigurationChange.
	require.NoError(t, v1Hooks.OnConfigurationChange())
	rt.V2().OnConfigurationChange(context.Background())
	require.Equal(t, int64(2), v2ConfigChanges.Load()) // 1 on Activate + 1 on explicit OnConfigurationChange

	// 6. ExecuteCommand parity (including owning-adapter routing via PluginCommandOwner).
	cmdArgs := &model.CommandArgs{
		TeamId:    th.BasicTeam.Id,
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Command:   "/parity hello",
	}
	cmdResp1, cmdErr1 := rt.ExecuteCommand(context.Background(), PluginCommandOwnerV1, v1ID, pctx, cmdArgs)
	cmdResp2, cmdErr2 := rt.ExecuteCommand(context.Background(), PluginCommandOwnerV2, v2ID, pctx, cmdArgs)
	require.NoError(t, cmdErr1)
	require.NoError(t, cmdErr2)
	require.Equal(t, cmdResp1.ResponseType, cmdResp2.ResponseType)
	require.Equal(t, cmdResp1.Text, cmdResp2.Text)
	require.Equal(t, cmdResp1.Username, cmdResp2.Username)
	require.Equal(t, cmdResp1.Props, cmdResp2.Props)

	// 7. ServeInternalPluginRequest parity + Core-signed X-MM-Actor-Token injection & spoof stripping.
	req1 := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec1 := httptest.NewRecorder()
	req1.Header.Set("Mattermost-User-Id", th.BasicUser.Id)
	req1.Header.Set("Mattermost-Plugin-ID", "com.example.caller")
	v1Hooks.ServeHTTP(pctx, rec1, req1)

	req2 := httptest.NewRequest(http.MethodGet, "/stats", nil)
	req2.Header.Set(gateway.ActorTokenHeader, "spoofed.invalid.token")
	rec2 := httptest.NewRecorder()
	require.NoError(t, rt.V2().ServeInternalPluginRequest(th.BasicUser.Id, rec2, req2, "com.example.caller", v2ID))

	require.Equal(t, http.StatusOK, rec1.Code)
	require.Equal(t, http.StatusOK, rec2.Code)
	require.Equal(t, rec1.Body.String(), rec2.Body.String())

	// Verify the spoofed client actor token was stripped and replaced with a valid Core-signed token.
	gotTok, _ := v2SeenActorTok.Load().(string)
	require.NotEmpty(t, gotTok)
	require.NotEqual(t, "spoofed.invalid.token", gotTok)
	claims, err := th.Server.PluginV2ActorAuthority().Verify(gotTok, v2ID)
	require.NoError(t, err)
	require.Equal(t, th.BasicUser.Id, claims.ActingUserID)

	// 8. ServeHTTP streaming proof: chunk1 must arrive BEFORE chunk2 is written (proving non-buffering proxy).
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Mattermost-User-Id", th.BasicUser.Id)
		_ = rt.V2().ServeHTTP(v2ID, pctx, w, r)
	}))
	defer ts.Close()

	streamResp, err := http.Get(ts.URL + "/stream")
	require.NoError(t, err)
	defer streamResp.Body.Close()
	buf := make([]byte, len("chunk1\n"))
	_, err = io.ReadFull(streamResp.Body, buf)
	require.NoError(t, err)
	require.Equal(t, "chunk1\n", string(buf))
	// Only release chunk2 AFTER chunk1 was already streamed to the caller!
	close(streamChunk1Gate)
	rest, err := io.ReadAll(streamResp.Body)
	require.NoError(t, err)
	require.Equal(t, "chunk2\n", string(rest))

	// 9. Statuses() parity: both report State=Running(2), then NotRunning(1) after Deactivate.
	statuses, err := rt.Statuses()
	require.NoError(t, err)
	statusByID := map[string]int{}
	for _, st := range statuses {
		statusByID[st.PluginId] = st.State
	}
	require.Equal(t, model.PluginStateRunning, statusByID[v1ID])
	require.Equal(t, model.PluginStateRunning, statusByID[v2ID])

	require.True(t, rt.Deactivate(v1ID))
	require.True(t, rt.Deactivate(v2ID))
	statusesAfter, err := rt.Statuses()
	require.NoError(t, err)
	for _, st := range statusesAfter {
		if st.PluginId == v1ID || st.PluginId == v2ID {
			require.Equal(t, model.PluginStateNotRunning, st.State)
		}
	}
}

func TestPluginRuntime_V2FilterStoreAndFailPolicies(t *testing.T) {
	th := Setup(t)
	th.InitBasic(t)

	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()),
		t.TempDir(),
		t.TempDir(),
		th.App.Log(),
		nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	rt := th.App.ch.GetPluginRuntime()
	t.Cleanup(rt.Shutdown)

	pluginID := "com.example.filtered.v2"
	var rpcCalls atomic.Int64
	var sleepHook atomic.Bool

	srv := sdk.NewServer(nil)
	srv.OnMessageWillBePosted(func(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		rpcCalls.Add(1)
		if sleepHook.Load() {
			select {
			case <-time.After(500 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return &sdk.MessageHookResponse{ModifiedMessage: req.Message + " [guarded]"}, nil
	})
	sock := sdk.SocketPathForPlugin(t.TempDir(), "filtered-v2")
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })

	manifest := &model.Manifest{Id: pluginID, Name: "Filtered V2", Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Hooks: []string{"MessageWillBePosted"}, Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}}}
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(manifest, sock))

	fs := th.Server.PluginV2FilterStore()
	require.NotNil(t, fs)

	guardedChannel := model.NewId()
	otherChannel := model.NewId()

	// Register a fail-closed dynamic channel guard for guardedChannel ONLY.
	_, err = fs.RegisterChannelGuard(pluginID, []string{guardedChannel})
	require.NoError(t, err)

	// 1. Non-matching channel short-circuits with ZERO RPCs.
	postOther := &model.Post{ChannelId: otherChannel, UserId: th.BasicUser.Id, Message: "hi"}
	res, _, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, postOther)
	require.NoError(t, appErr)
	require.Equal(t, "hi", res.Message)
	require.Equal(t, int64(0), rpcCalls.Load(), "FilterStore must short-circuit non-matching channels with 0 RPCs")

	// 2. Matching channel invokes the plugin.
	postGuarded := &model.Post{ChannelId: guardedChannel, UserId: th.BasicUser.Id, Message: "hi"}
	res, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, postGuarded)
	require.NoError(t, appErr)
	require.Equal(t, "hi [guarded]", res.Message)
	require.Equal(t, int64(1), rpcCalls.Load())

	// 3. Timeout with FailClosed (channel guard) rejects with 503.
	sleepHook.Store(true)
	rt.V2().SetHookTimeoutOverride(pluginID, 40*time.Millisecond)
	_, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, postGuarded)
	require.Error(t, appErr)
	require.Equal(t, http.StatusServiceUnavailable, model.AsAppError(appErr).StatusCode)
	require.Equal(t, "app.plugin.guard_hook_failed.app_error", model.AsAppError(appErr).Id)

	// 4. A guard asks the plugin again, although it has just timed out.
	calls := rpcCalls.Load()
	_, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, postGuarded)
	require.Error(t, appErr)
	require.Equal(t, calls+1, rpcCalls.Load())

	// 5. Timeout with FailOpen passes post through without error, and the next posts do not wait.
	require.NoError(t, fs.DeleteForPlugin(context.Background(), pluginID))
	mp, err := rt.V2().activePlugin(pluginID)
	require.NoError(t, err)
	mp.skipHooksUntil.Store(0)
	for range 3 {
		res, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, postGuarded)
		require.NoError(t, appErr)
		require.Equal(t, "hi", res.Message)
		require.Equal(t, calls+2, rpcCalls.Load())
	}

	// 6. The plugin is asked again after the pause.
	sleepHook.Store(false)
	mp.skipHooksUntil.Store(time.Now().UnixMilli())
	res, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, postGuarded)
	require.NoError(t, appErr)
	require.Equal(t, "hi [guarded]", res.Message)
}

// TestPluginRuntime_Mode3RealChildProcess launches a real compiled standalone native v2
// Go binary via V2PluginRuntime Mode 3 (direct exec over 0600 Linux UDS, NO go-plugin)
// and proves end-to-end outbound UDS Gateway RPCs, inbound hooks, ServeHTTP, commands,
// statuses, and explicit OnDeactivate on deactivation.
func enablePluginV2Mode3(th *TestHelper) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.EnablePluginV2 = true
		*cfg.PluginSettings.EnablePluginV2Mode3 = true
		*cfg.PluginSettings.AllowPrivilegedPlugins = true
	})
}

func TestPluginRuntime_Mode3RealChildProcess(t *testing.T) {
	th := Setup(t)
	enablePluginV2Mode3(th)
	th.InitBasic(t)

	pluginDir := t.TempDir()
	webappDir := t.TempDir()
	pluginID := "com.example.mode3.real"
	bundleDir := filepath.Join(pluginDir, pluginID)
	require.NoError(t, os.MkdirAll(bundleDir, 0755))

	deactivatedMarker := filepath.Join(t.TempDir(), "deactivated.txt")
	childCode := `package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type mode3Plugin struct {
	gw *sdk.GatewayClient
}

func (p *mode3Plugin) SetRuntime(rt *sdk.Runtime) { p.gw = rt.Gateway }

func (p *mode3Plugin) OnActivate(ctx context.Context) error {
	if p.gw != nil {
		return p.gw.KVSet(ctx, "boot_key", []byte("boot_val"), 0)
	}
	return nil
}

func (p *mode3Plugin) OnDeactivate(_ context.Context) error {
	return os.WriteFile(` + "`" + deactivatedMarker + "`" + `, []byte("deactivated"), 0600)
}

func (p *mode3Plugin) MessageWillBePosted(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
	if req.Message == "block" {
		return &sdk.MessageHookResponse{RejectReason: "blocked by mode3"}, nil
	}
	return &sdk.MessageHookResponse{ModifiedMessage: req.Message + " [mode3]"}, nil
}

func (p *mode3Plugin) ExecuteCommand(_ context.Context, req *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
	return &sdk.ExecuteCommandResponse{
		ResponseType: "ephemeral",
		Text:         "mode3-cmd:" + req.Command,
	}, nil
}

func (p *mode3Plugin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	val, _, err := p.gw.KVGet(r.Context(), "boot_key")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{
		"kv":   string(val),
		"user": r.Header.Get("Mattermost-User-Id"),
	})
}

func main() {
	if err := sdk.Run(context.Background(), &mode3Plugin{}); err != nil {
		os.Exit(1)
	}
}
`
	binPath := filepath.Join(bundleDir, "plugin-v2")
	utils.CompileGo(t, childCode, binPath)

	manifest := &model.Manifest{
		Id:              pluginID,
		Name:            "Mode 3 Real Child",
		Hooks:           []string{"MessageWillBePosted", "ExecuteCommand", "ServeHTTP", "OnDeactivate"},
		Version:         "2.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Server:          &model.ManifestServer{Executable: "plugin-v2"},
		Permissions: &model.ManifestPermissions{
			APIScopes: []string{"kv:own", "posts:read", "posts:write", "commands:register"},
		},
	}
	mpPerms := ManifestPermissionsFromModel(manifest)
	require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:          manifest.Id,
		PermissionsSHA256: mpPerms.PermissionsSHA256(),
		Tier:              contract.ClassifyRiskTier(mpPerms),
		IsolationLevel:    mpPerms.IsolationLevel,
		ApprovedBy:        "test-admin",
	}))
	rawManifest, err := json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), rawManifest, 0600))

	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()),
		pluginDir,
		webappDir,
		th.App.Log(),
		nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	rt := th.App.ch.GetPluginRuntime()
	t.Cleanup(rt.Shutdown)

	// Activate via PluginRuntimeManager (must choose Mode 3 UDS, NOT go-plugin).
	updated, activated, err := rt.ActivateBundle(&model.BundleInfo{Path: bundleDir, Manifest: manifest})
	require.NoError(t, err)
	require.True(t, activated)
	require.Equal(t, pluginID, updated.Id)
	require.True(t, rt.V2().IsActive(pluginID))
	require.False(t, rt.V1().IsActive(pluginID), "v2 plugin must NOT run on V1 go-plugin")

	// Verify /statuses reports Running (2).
	statuses, err := rt.Statuses()
	require.NoError(t, err)
	foundRunning := false
	for _, st := range statuses {
		if st.PluginId == pluginID {
			require.Equal(t, model.PluginStateRunning, st.State)
			foundRunning = true
		}
	}
	require.True(t, foundRunning)

	// Verify ServeHTTP hits the Mode 3 UDS child, which calls outbound KVGet over its 0600 UDS gateway!
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/kv-check", nil)
	req.Header.Set("Mattermost-User-Id", th.BasicUser.Id)
	require.NoError(t, rt.V2().ServeHTTP(pluginID, &plugin.Context{RequestId: model.NewId()}, rec, req))
	require.Equal(t, http.StatusOK, rec.Code)
	var httpBody map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &httpBody))
	require.Equal(t, "boot_val", httpBody["kv"])
	require.Equal(t, th.BasicUser.Id, httpBody["user"])

	// Verify MessageWillBePosted modify & reject.
	modPost, _, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, &model.Post{
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Message:   "hello",
	})
	require.NoError(t, appErr)
	require.Equal(t, "hello [mode3]", modPost.Message)

	_, _, _, rejErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, &model.Post{
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Message:   "block",
	})
	require.Error(t, rejErr)
	require.Equal(t, http.StatusBadRequest, model.AsAppError(rejErr).StatusCode)

	// Verify ExecuteCommand via PluginCommandOwnerV2 routing.
	cmdResp, cmdErr := rt.ExecuteCommand(context.Background(), PluginCommandOwnerV2, pluginID, &plugin.Context{}, &model.CommandArgs{
		TeamId:    th.BasicTeam.Id,
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Command:   "/m3 hi",
	})
	require.NoError(t, cmdErr)
	require.Equal(t, "mode3-cmd:/m3 hi", cmdResp.Text)

	// Verify Mode 3 UDS trust hardening:
	// (a) socket paths contain a per-spawn suffix (never alias across overlapping spawns)
	// (b) sibling dialing plugin UDS without the MM_PLUGIN_AUTH_FD=3 spawn token is rejected (Unauthenticated)
	// (c) sibling (different PID, same UID) dialing Core gateway UDS is rejected by SO_PEERCRED
	rt.V2().mu.RLock()
	mpLive := rt.V2().plugins[pluginID]
	rt.V2().mu.RUnlock()
	require.NotNil(t, mpLive)
	barePluginSock := sdk.SocketPathForPlugin(filepath.Dir(mpLive.pluginSock), shortPluginSlug(pluginID))
	require.NotEqual(t, barePluginSock, mpLive.pluginSock, "Mode 3 plugin socket path must include per-spawn ID")
	require.NotEqual(t, sdk.SocketPathForPlugin(filepath.Dir(mpLive.gatewaySock), "gw-"+shortPluginSlug(pluginID)), mpLive.gatewaySock, "Mode 3 gateway socket path must include per-spawn ID")

	roguePluginCli := sdk.NewUDSClient(mpLive.pluginSock)
	t.Cleanup(func() { _ = roguePluginCli.Close() })
	_, rogueErr := roguePluginCli.CheckReady(context.Background())
	require.Equal(t, codes.Unauthenticated, status.Code(rogueErr), "unauthenticated UDS caller to Mode 3 plugin must be rejected")

	rogueGWCli := sdk.NewUDSGatewayClient(mpLive.gatewaySock)
	t.Cleanup(func() { _ = rogueGWCli.Close() })
	gwCtx, gwCancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	_, _, gwErr := rogueGWCli.KVGet(gwCtx, "boot_key")
	gwCancel()
	require.Error(t, gwErr, "sibling process dialing Mode 3 gateway UDS must be rejected by SO_PEERCRED / spawn token")
	if peerLn, ok := mpLive.gwLn.(*sdk.PeerCredListener); ok {
		require.GreaterOrEqual(t, peerLn.RejectedCount(), int64(1), "Mode 3 gateway UDS must reject sibling PID via SO_PEERCRED")
	}

	// Verify Deactivate dispatches OnDeactivate explicitly and shuts down child cleanly.
	require.True(t, rt.Deactivate(pluginID))
	require.False(t, rt.IsActive(pluginID))
	markerBytes, err := os.ReadFile(deactivatedMarker)
	require.NoError(t, err)
	require.Equal(t, "deactivated", string(markerBytes))
}

// TestPluginRuntime_V2HotPathFilterMatrix is the golden filter matrix verifying that
// buildFilterInput populates Message, TeamID, ChannelType, ChannelID, and PostType,
// and that both FilterStore entries and registry.PluginEntry.StaticFilters
// (ShouldDispatchHook) accurately short-circuit non-matching posts (0 RPCs) and
// dispatch matching posts (1 RPC) across MessageWillBePosted, MessageWillBeUpdated,
// and MessageHasBeenPosted.
func TestPluginRuntime_V2HotPathFilterMatrix(t *testing.T) {
	th := Setup(t)
	th.InitBasic(t)

	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()),
		t.TempDir(),
		t.TempDir(),
		th.App.Log(),
		nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	rt := th.App.ch.GetPluginRuntime()
	t.Cleanup(rt.Shutdown)

	// Create a second team + private channel so team_ids and channel_types predicates
	// can distinguish matching vs non-matching channels on real PG rows.
	otherTeam := th.CreateTeam(t)
	privateCh := th.CreatePrivateChannel(t, th.BasicTeam)
	otherTeamOpenCh := th.CreateChannel(t, otherTeam)

	pluginID := "com.example.filter.matrix"
	var willPostCalls atomic.Int64
	var willUpdateCalls atomic.Int64
	var hasPostedCalls atomic.Int64

	srv := sdk.NewServer(nil)
	srv.OnMessageWillBePosted(func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		willPostCalls.Add(1)
		return &sdk.MessageHookResponse{ModifiedMessage: req.Message}, nil
	})
	srv.OnMessageWillBeUpdated(func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		willUpdateCalls.Add(1)
		return &sdk.MessageHookResponse{ModifiedMessage: req.Message}, nil
	})
	srv.OnMessageHasBeenPosted(func(_ context.Context, _ *sdk.MessageHookRequest) error {
		hasPostedCalls.Add(1)
		return nil
	})
	sock := sdk.SocketPathForPlugin(t.TempDir(), "filter-matrix")
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })

	manifest := &model.Manifest{Id: pluginID, Name: "Filter Matrix", Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Hooks: []string{"MessageWillBePosted", "MessageWillBeUpdated", "MessageHasBeenPosted"}, Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read"}}}
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(manifest, sock))

	fs := th.Server.PluginV2FilterStore()
	require.NotNil(t, fs)

	cases := []struct {
		name       string
		filter     registry.StaticFilter
		post       *model.Post
		wantCalled bool
	}{
		{
			name:       "empty_filter_matches_everything",
			filter:     registry.StaticFilter{},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "plain hello"},
			wantCalled: true,
		},
		{
			name:       "message_contains_matches_case_insensitive",
			filter:     registry.StaticFilter{MessageContains: []string{"github.com/"}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "See https://GitHub.com/mattermost/mattermost/pull/1"},
			wantCalled: true,
		},
		{
			name:       "message_contains_skips_non_matching",
			filter:     registry.StaticFilter{MessageContains: []string{"github.com/"}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "ordinary chat message"},
			wantCalled: false,
		},
		{
			name:       "channel_ids_matches",
			filter:     registry.StaticFilter{ChannelIDs: []string{th.BasicChannel.Id}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hi"},
			wantCalled: true,
		},
		{
			name:       "channel_ids_skips",
			filter:     registry.StaticFilter{ChannelIDs: []string{th.BasicChannel.Id}},
			post:       &model.Post{ChannelId: privateCh.Id, UserId: th.BasicUser.Id, Message: "hi"},
			wantCalled: false,
		},
		{
			name:       "team_ids_matches",
			filter:     registry.StaticFilter{TeamIDs: []string{th.BasicTeam.Id}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hi"},
			wantCalled: true,
		},
		{
			name:       "team_ids_skips_other_team",
			filter:     registry.StaticFilter{TeamIDs: []string{th.BasicTeam.Id}},
			post:       &model.Post{ChannelId: otherTeamOpenCh.Id, UserId: th.BasicUser.Id, Message: "hi"},
			wantCalled: false,
		},
		{
			name:       "channel_types_matches_private",
			filter:     registry.StaticFilter{ChannelTypes: []string{string(model.ChannelTypePrivate)}},
			post:       &model.Post{ChannelId: privateCh.Id, UserId: th.BasicUser.Id, Message: "secret"},
			wantCalled: true,
		},
		{
			name:       "channel_types_skips_open",
			filter:     registry.StaticFilter{ChannelTypes: []string{string(model.ChannelTypePrivate)}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "public"},
			wantCalled: false,
		},
		{
			name:       "post_types_matches",
			filter:     registry.StaticFilter{PostTypes: []string{"custom_jira"}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Type: "custom_jira", Message: "issue"},
			wantCalled: true,
		},
		{
			name:       "post_types_skips",
			filter:     registry.StaticFilter{PostTypes: []string{"custom_jira"}},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Type: "", Message: "issue"},
			wantCalled: false,
		},
		{
			name: "and_across_all_fields_matches",
			filter: registry.StaticFilter{
				TeamIDs:         []string{th.BasicTeam.Id},
				ChannelTypes:    []string{string(model.ChannelTypePrivate)},
				MessageContains: []string{"github.com/"},
			},
			post:       &model.Post{ChannelId: privateCh.Id, UserId: th.BasicUser.Id, Message: "PR https://github.com/mattermost/mattermost/pull/42"},
			wantCalled: true,
		},
		{
			name: "and_across_all_fields_fails_when_one_mismatches",
			filter: registry.StaticFilter{
				TeamIDs:         []string{th.BasicTeam.Id},
				ChannelTypes:    []string{string(model.ChannelTypePrivate)},
				MessageContains: []string{"github.com/"},
			},
			post:       &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "PR https://github.com/mattermost/mattermost/pull/42"},
			wantCalled: false,
		},
	}

	// Column 1: FilterStore static predicates (all three message hooks).
	for _, tc := range cases {
		t.Run("FilterStore/"+tc.name, func(t *testing.T) {
			require.NoError(t, fs.DeleteForPlugin(context.Background(), pluginID))
			for _, hook := range []string{sdk.HookMessageWillBePosted, sdk.HookMessageWillBeUpdated, sdk.HookMessageHasBeenPosted} {
				fs.RegisterStatic(filters.HookFilterEntry{
					PluginID: pluginID,
					HookName: hook,
					Static:   tc.filter,
				})
			}

			willPostCalls.Store(0)
			willUpdateCalls.Store(0)
			hasPostedCalls.Store(0)

			_, _, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, tc.post)
			require.NoError(t, appErr)
			_, _, _, appErr = rt.V2().DispatchMessageWillBeUpdated(context.Background(), &plugin.Context{}, tc.post, tc.post)
			require.NoError(t, appErr)
			rt.V2().DispatchMessageHasBeenPosted(context.Background(), &plugin.Context{}, tc.post)

			want := int64(0)
			if tc.wantCalled {
				want = 1
			}
			require.Equal(t, want, willPostCalls.Load(), "MessageWillBePosted RPC count")
			require.Equal(t, want, willUpdateCalls.Load(), "MessageWillBeUpdated RPC count")
			require.Equal(t, want, hasPostedCalls.Load(), "MessageHasBeenPosted RPC count")
		})
	}

	// Filters the plugin sets at runtime, on the two fields that need the post's channel.
	private := string(model.ChannelTypePrivate)
	for name, tc := range map[string]struct {
		dynamic    registry.StaticFilter
		wantCalled bool
	}{
		"team_id matches":            {registry.StaticFilter{TeamIDs: []string{th.BasicTeam.Id}}, true},
		"team_id does not match":     {registry.StaticFilter{TeamIDs: []string{model.NewId()}}, false},
		"channel_type matches":       {registry.StaticFilter{ChannelTypes: []string{string(th.BasicChannel.Type)}}, true},
		"channel_type doesn't match": {registry.StaticFilter{ChannelTypes: []string{private}}, false},
	} {
		t.Run("Dynamic/"+name, func(t *testing.T) {
			require.NoError(t, fs.DeleteForPlugin(context.Background(), pluginID))
			for _, hook := range []string{sdk.HookMessageWillBePosted, sdk.HookMessageWillBeUpdated, sdk.HookMessageHasBeenPosted} {
				_, err := fs.UpdateHookFilter(context.Background(), pluginID, hook, 0, nil, filters.FailOpen, &tc.dynamic, nil)
				require.NoError(t, err)
			}
			willPostCalls.Store(0)
			willUpdateCalls.Store(0)
			hasPostedCalls.Store(0)

			post := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hello"}
			_, _, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, post)
			require.NoError(t, appErr)
			_, _, _, appErr = rt.V2().DispatchMessageWillBeUpdated(context.Background(), &plugin.Context{}, post, post)
			require.NoError(t, appErr)
			rt.V2().DispatchMessageHasBeenPosted(context.Background(), &plugin.Context{}, post)

			want := int64(0)
			if tc.wantCalled {
				want = 1
			}
			require.Equal(t, want, willPostCalls.Load(), "MessageWillBePosted")
			require.Equal(t, want, willUpdateCalls.Load(), "MessageWillBeUpdated")
			require.Equal(t, want, hasPostedCalls.Load(), "MessageHasBeenPosted")
		})
	}

	// Column 2: registry.PluginEntry.StaticFilters evaluated via PluginEntry.ShouldDispatchHook
	// even when FilterStore has no entry for the plugin.
	require.NoError(t, fs.DeleteForPlugin(context.Background(), pluginID))
	reg := registry.NewOperatorRegistry()
	th.Server.pluginV2Mu.Lock()
	prevReg := th.Server.pluginV2Registry
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2Mu.Unlock()
	t.Cleanup(func() {
		th.Server.pluginV2Mu.Lock()
		th.Server.pluginV2Registry = prevReg
		th.Server.pluginV2Mu.Unlock()
	})

	for _, tc := range cases {
		t.Run("RegistryStaticFilters/"+tc.name, func(t *testing.T) {
			require.NoError(t, reg.Upsert(registry.PluginEntry{
				PluginID:  pluginID,
				Placement: registry.PlacementRemote,
				Runtime:   registry.RuntimeNative,
				Namespace: "mm",
				StaticFilters: map[string]registry.StaticFilter{
					sdk.HookMessageWillBePosted:  tc.filter,
					sdk.HookMessageWillBeUpdated: tc.filter,
					sdk.HookMessageHasBeenPosted: tc.filter,
				},
			}))

			willPostCalls.Store(0)
			willUpdateCalls.Store(0)
			hasPostedCalls.Store(0)

			_, _, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, tc.post)
			require.NoError(t, appErr)
			_, _, _, appErr = rt.V2().DispatchMessageWillBeUpdated(context.Background(), &plugin.Context{}, tc.post, tc.post)
			require.NoError(t, appErr)
			rt.V2().DispatchMessageHasBeenPosted(context.Background(), &plugin.Context{}, tc.post)

			want := int64(0)
			if tc.wantCalled {
				want = 1
			}
			require.Equal(t, want, willPostCalls.Load(), "MessageWillBePosted RPC count via RegistryStaticFilters")
			require.Equal(t, want, willUpdateCalls.Load(), "MessageWillBeUpdated RPC count via RegistryStaticFilters")
			require.Equal(t, want, hasPostedCalls.Load(), "MessageHasBeenPosted RPC count via RegistryStaticFilters")
		})
	}
}

func TestPluginRuntime_Mode3RelativeBundleExecPath(t *testing.T) {
	t.Run("resolveMode3ExecPaths resolves relative paths and rejects traversal", func(t *testing.T) {
		base := t.TempDir()
		relBundle := filepath.Join("plugins", "com.example.mode3.rel")
		require.NoError(t, os.MkdirAll(filepath.Join(base, relBundle, "server", "dist"), 0755))

		origWD, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(base))
		t.Cleanup(func() { _ = os.Chdir(origWD) })

		tests := []struct {
			name        string
			bundlePath  string
			execRel     string
			wantErr     string
			wantRelExec string
		}{
			{
				name:        "relative bundle and executable",
				bundlePath:  relBundle,
				execRel:     filepath.Join("server", "dist", "plugin"),
				wantRelExec: filepath.Join(relBundle, "server", "dist", "plugin"),
			},
			{
				name:        "relative bundle and top-level executable",
				bundlePath:  relBundle,
				execRel:     "plugin",
				wantRelExec: filepath.Join(relBundle, "plugin"),
			},
			{
				name:       "path traversal rejected",
				bundlePath: relBundle,
				execRel:    filepath.Join("..", "outside"),
				wantErr:    "escapes bundle dir",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				gotDir, gotExec, err := resolveMode3ExecPaths(tc.bundlePath, tc.execRel)
				if tc.wantErr != "" {
					require.Error(t, err)
					require.Contains(t, err.Error(), tc.wantErr)
					return
				}
				require.NoError(t, err)
				require.True(t, filepath.IsAbs(gotDir), "bundleDir must be absolute")
				require.True(t, filepath.IsAbs(gotExec), "execPath must be absolute")
				wantDir, err := filepath.Abs(tc.bundlePath)
				require.NoError(t, err)
				wantExec, err := filepath.Abs(tc.wantRelExec)
				require.NoError(t, err)
				require.Equal(t, wantDir, gotDir)
				require.Equal(t, wantExec, gotExec)
			})
		}
	})

	t.Run("activateMode3LocalUDS executes binary from relative bundle path without ENOENT", func(t *testing.T) {
		base := t.TempDir()
		relBundle := filepath.Join("plugins", "com.example.mode3.rel")
		absBundle := filepath.Join(base, relBundle)
		require.NoError(t, os.MkdirAll(absBundle, 0755))

		scriptPath := filepath.Join(absBundle, "plugin")
		require.NoError(t, os.WriteFile(scriptPath, []byte("#!/bin/sh\necho \"started-from:$(pwd)\" >&2\nexit 1\n"), 0755))

		origWD, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(base))
		t.Cleanup(func() { _ = os.Chdir(origWD) })

		rt := NewV2PluginRuntime(nil, nil)
		t.Cleanup(rt.Shutdown)

		bundle := &model.BundleInfo{
			Path: relBundle,
			Manifest: &model.Manifest{
				Id:              "com.example.mode3.rel",
				ProtocolVersion: 2,
				Runtime:         "native",
				Server: &model.ManifestServer{
					Executable: "plugin",
				},
			},
		}

		_, err = rt.activateMode3LocalUDS(context.Background(), bundle)
		require.Error(t, err)
		require.Contains(t, err.Error(), "exited before ready")
		require.Contains(t, err.Error(), "started-from:"+absBundle)
	})
}
