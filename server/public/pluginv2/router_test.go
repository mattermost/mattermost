// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type sampleTypedPlugin struct {
	mu            sync.Mutex
	postedIDs     []string
	updatedIDs    []string
	replicaTopics []string
	propTargets   []string
	installedVer  string
	configReloads int
}

func (p *sampleTypedPlugin) MessageWillBePosted(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
	if req.Message == "forbidden" {
		return &MessageHookResponse{RejectReason: "blocked by policy"}, nil
	}
	return &MessageHookResponse{ModifiedMessage: req.Message + " [v2]"}, nil
}

func (p *sampleTypedPlugin) MessageWillBeUpdated(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
	return &MessageHookResponse{ModifiedMessage: req.Message + " (edited)"}, nil
}

func (p *sampleTypedPlugin) MessageHasBeenPosted(_ context.Context, req *MessageHookRequest) error {
	p.mu.Lock()
	p.postedIDs = append(p.postedIDs, req.PostID)
	p.mu.Unlock()
	return nil
}

func (p *sampleTypedPlugin) MessageHasBeenUpdated(_ context.Context, req *MessageHookRequest) error {
	p.mu.Lock()
	p.updatedIDs = append(p.updatedIDs, req.PostID)
	p.mu.Unlock()
	return nil
}

func (p *sampleTypedPlugin) ValidateMessage(_ context.Context, req *MessageHookRequest) (*ValidationResponse, error) {
	if req.Message == "invalid" {
		return &ValidationResponse{Allow: false, RejectReason: "bad content"}, nil
	}
	return &ValidationResponse{Allow: true}, nil
}

func (p *sampleTypedPlugin) ExecuteCommand(_ context.Context, req *ExecuteCommandRequest) (*ExecuteCommandResponse, error) {
	return &ExecuteCommandResponse{
		ResponseType: "ephemeral",
		Text:         "ran: " + req.Command,
	}, nil
}

func (p *sampleTypedPlugin) EntityLookup(_ context.Context, req *EntityLookupRequest) (*EntityLookupResponse, error) {
	return &EntityLookupResponse{
		Found: true,
		Title: "Card " + req.EntityRef,
		URL:   "https://example.com/" + req.EntityRef,
	}, nil
}

func (p *sampleTypedPlugin) DeliverEvent(_ context.Context, req *DeliverEventRequest) (*DeliverEventResponse, error) {
	return &DeliverEventResponse{Ack: req.EventType == "post_created"}, nil
}

func (p *sampleTypedPlugin) ReceiveReplicaEvent(_ context.Context, ev *ReplicaEvent) error {
	p.mu.Lock()
	p.replicaTopics = append(p.replicaTopics, ev.Topic)
	p.mu.Unlock()
	return nil
}

func (p *sampleTypedPlugin) ChannelWillBeArchived(_ context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error) {
	if req.ChannelID == "protected" {
		return &ChannelHookResponse{RejectReason: "channel is protected"}, nil
	}
	return &ChannelHookResponse{}, nil
}

func (p *sampleTypedPlugin) ChannelWillBeRestored(_ context.Context, _ *ChannelHookRequest) (*ChannelHookResponse, error) {
	return &ChannelHookResponse{}, nil
}

func (p *sampleTypedPlugin) PropertyValuesHaveBeenUpdated(_ context.Context, req *PropertyValuesUpdatedRequest) error {
	p.mu.Lock()
	p.propTargets = append(p.propTargets, req.TargetID)
	p.mu.Unlock()
	return nil
}

func (p *sampleTypedPlugin) GenerateSupportData(_ context.Context) (*SupportDataResponse, error) {
	return &SupportDataResponse{Filename: "diag.txt", Content: []byte("healthy")}, nil
}

func (p *sampleTypedPlugin) OnInstall(_ context.Context, req *LifecycleRequest) error {
	p.mu.Lock()
	p.installedVer = req.Version
	p.mu.Unlock()
	return nil
}

func (p *sampleTypedPlugin) OnConfigurationChange(_ context.Context) error {
	p.mu.Lock()
	p.configReloads++
	p.mu.Unlock()
	return nil
}

func (p *sampleTypedPlugin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "hello:"+r.URL.Path)
}

func TestServer_RegisterHooks_AutoDispatchesAllTypedHooks(t *testing.T) {
	plugin := &sampleTypedPlugin{}
	srv := NewServer(nil, WithHooks(plugin))

	udsPath := SocketPathForPlugin(t.TempDir(), "typed-hooks")
	require.NoError(t, srv.ServeUDS(udsPath))
	defer func() { _ = srv.Close() }()

	cli := NewUDSClient(udsPath)
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	raw, err := json.Marshal(&MessageHookRequest{PostID: "p1", Message: "hello"})
	require.NoError(t, err)
	out, err := cli.Call(ctx, HookMessageWillBePosted, raw)
	require.NoError(t, err)
	var msgResp MessageHookResponse
	require.NoError(t, json.Unmarshal(out, &msgResp))
	require.Equal(t, "hello [v2]", msgResp.ModifiedMessage)

	raw, _ = json.Marshal(&MessageHookRequest{PostID: "p1", Message: "hello"})
	out, err = cli.Call(ctx, HookMessageWillBeUpdated, raw)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(out, &msgResp))
	require.Equal(t, "hello (edited)", msgResp.ModifiedMessage)

	raw, _ = json.Marshal(&MessageHookRequest{PostID: "p42"})
	_, err = cli.Call(ctx, HookMessageHasBeenPosted, raw)
	require.NoError(t, err)
	_, err = cli.Call(ctx, HookMessageHasBeenUpdated, raw)
	require.NoError(t, err)
	require.Equal(t, []string{"p42"}, plugin.postedIDs)
	require.Equal(t, []string{"p42"}, plugin.updatedIDs)

	raw, _ = json.Marshal(&MessageHookRequest{Message: "invalid"})
	out, err = cli.Call(ctx, HookValidateMessage, raw)
	require.NoError(t, err)
	var valResp ValidationResponse
	require.NoError(t, json.Unmarshal(out, &valResp))
	require.False(t, valResp.Allow)
	require.Equal(t, "bad content", valResp.RejectReason)

	raw, _ = json.Marshal(&ExecuteCommandRequest{Command: "/ping", UserID: "u1"})
	out, err = cli.Call(ctx, HookExecuteCommand, raw)
	require.NoError(t, err)
	var cmdResp ExecuteCommandResponse
	require.NoError(t, json.Unmarshal(out, &cmdResp))
	require.Equal(t, "ephemeral", cmdResp.ResponseType)
	require.Equal(t, "ran: /ping", cmdResp.Text)

	raw, _ = json.Marshal(&EntityLookupRequest{EntityRef: "BOARD-7"})
	out, err = cli.Call(ctx, HookEntityLookup, raw)
	require.NoError(t, err)
	var entResp EntityLookupResponse
	require.NoError(t, json.Unmarshal(out, &entResp))
	require.True(t, entResp.Found)
	require.Equal(t, "Card BOARD-7", entResp.Title)

	raw, _ = json.Marshal(&DeliverEventRequest{EventID: "ev-1", EventType: "post_created"})
	out, err = cli.Call(ctx, HookDeliverEvent, raw)
	require.NoError(t, err)
	var delResp DeliverEventResponse
	require.NoError(t, json.Unmarshal(out, &delResp))
	require.True(t, delResp.Ack)

	raw, _ = json.Marshal(&ReplicaEvent{Topic: "crdt.sync", Payload: []byte("delta")})
	_, err = cli.Call(ctx, HookReceiveReplicaEvent, raw)
	require.NoError(t, err)
	require.Equal(t, []string{"crdt.sync"}, plugin.replicaTopics)

	raw, _ = json.Marshal(&ChannelHookRequest{ChannelID: "protected"})
	out, err = cli.Call(ctx, HookChannelWillBeArchived, raw)
	require.NoError(t, err)
	var chResp ChannelHookResponse
	require.NoError(t, json.Unmarshal(out, &chResp))
	require.Equal(t, "channel is protected", chResp.RejectReason)

	raw, _ = json.Marshal(&ChannelHookRequest{ChannelID: "ch-1"})
	_, err = cli.Call(ctx, HookChannelWillBeRestored, raw)
	require.NoError(t, err)

	raw, _ = json.Marshal(&PropertyValuesUpdatedRequest{TargetType: "post", TargetID: "p99", GroupID: "g1"})
	_, err = cli.Call(ctx, HookPropertyValuesHaveBeenUpdated, raw)
	require.NoError(t, err)
	require.Equal(t, []string{"p99"}, plugin.propTargets)

	out, err = cli.Call(ctx, HookGenerateSupportData, nil)
	require.NoError(t, err)
	var supResp SupportDataResponse
	require.NoError(t, json.Unmarshal(out, &supResp))
	require.Equal(t, "diag.txt", supResp.Filename)
	require.Equal(t, []byte("healthy"), supResp.Content)

	raw, _ = json.Marshal(&LifecycleRequest{PluginID: "com.example.p", Version: "2.1.0"})
	_, err = cli.Call(ctx, HookOnInstall, raw)
	require.NoError(t, err)
	require.Equal(t, "2.1.0", plugin.installedVer)

	_, err = cli.Call(ctx, HookOnConfigurationChange, nil)
	require.NoError(t, err)
	require.Equal(t, 1, plugin.configReloads)

	// The plugin's http.Handler is auto-mounted and reachable through both client helpers.
	proxyResp, err := cli.ProxyHTTP(ctx, &HTTPProxyRequest{Method: http.MethodGet, Path: "/ping"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, proxyResp.StatusCode)
	require.Equal(t, "hello:/ping", string(proxyResp.Body))

	directReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://uds/direct", nil)
	require.NoError(t, err)
	directResp, err := cli.DoHTTP(directReq)
	require.NoError(t, err)
	directBody, _ := io.ReadAll(directResp.Body)
	directResp.Body.Close()
	require.Equal(t, http.StatusOK, directResp.StatusCode)
	require.Equal(t, "hello:/direct", string(directBody))
}

func TestServer_TypedMethods_FallbackAndErrors(t *testing.T) {
	// Typed methods take precedence over the fallback HookHandler; without one, unimplemented hooks
	// return codes.Unimplemented.
	srv := NewServer(func(_ context.Context, method string, payload []byte) ([]byte, error) {
		return append([]byte("fallback:"+method+":"), payload...), nil
	})
	srv.OnMessageWillBePosted(func(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
		if req.Message == "boom" {
			return nil, errors.New("handler failure")
		}
		if req.Message == "nil-resp" {
			return nil, nil
		}
		return &MessageHookResponse{ModifiedMessage: "typed:" + req.Message}, nil
	})

	udsPath := SocketPathForPlugin(t.TempDir(), "typed-methods")
	require.NoError(t, srv.ServeUDS(udsPath))
	defer func() { _ = srv.Close() }()

	cli := NewUDSClient(udsPath)
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	raw, _ := json.Marshal(&MessageHookRequest{Message: "hi"})
	out, err := cli.Call(ctx, HookMessageWillBePosted, raw)
	require.NoError(t, err)
	var resp MessageHookResponse
	require.NoError(t, json.Unmarshal(out, &resp))
	require.Equal(t, "typed:hi", resp.ModifiedMessage)

	// Nil response marshals cleanly as {}.
	raw, _ = json.Marshal(&MessageHookRequest{Message: "nil-resp"})
	out, err = cli.Call(ctx, HookMessageWillBePosted, raw)
	require.NoError(t, err)
	require.Equal(t, "{}", string(out))

	_, err = cli.Call(ctx, HookMessageWillBePosted, []byte("{not-json"))
	require.Error(t, err)
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	raw, _ = json.Marshal(&MessageHookRequest{Message: "boom"})
	_, err = cli.Call(ctx, HookMessageWillBePosted, raw)
	require.Error(t, err)
	require.Equal(t, codes.Internal, status.Code(err))
	require.Contains(t, err.Error(), "handler failure")

	// Unregistered hook falls back to low-level HookHandler via InvokeRawHook.
	out, err = cli.Call(ctx, "CustomLegacyHook", []byte("abc"))
	require.NoError(t, err)
	require.Equal(t, "fallback:CustomLegacyHook:abc", string(out))

	// Without a fallback handler, unimplemented hooks return Unimplemented.
	strictSrv := NewServer(nil)
	strictPath := SocketPathForPlugin(t.TempDir(), "strict-hooks")
	require.NoError(t, strictSrv.ServeUDS(strictPath))
	defer func() { _ = strictSrv.Close() }()

	strictCli := NewUDSClient(strictPath)
	defer func() { _ = strictCli.Close() }()
	_, err = strictCli.Call(ctx, HookExecuteCommand, []byte(`{"command":"/test"}`))
	require.Error(t, err)
	require.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestServer_TypedHookPanicThroughRawCall(t *testing.T) {
	srv := NewServer(nil)
	srv.OnMessageWillBePosted(func(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
		if req.Message == "boom" {
			panic("boom")
		}
		return &MessageHookResponse{ModifiedMessage: req.Message}, nil
	})
	udsPath := SocketPathForPlugin(t.TempDir(), "raw-panic")
	require.NoError(t, srv.ServeUDS(udsPath))
	defer func() { _ = srv.Close() }()
	cli := NewUDSClient(udsPath)
	defer func() { _ = cli.Close() }()

	_, err := cli.Call(context.Background(), HookMessageWillBePosted, []byte(`{"message":"boom"}`))
	require.Equal(t, codes.Internal, status.Code(err))
	require.Equal(t, int64(1), srv.Metrics().PanicCount(""))

	_, err = cli.Call(context.Background(), HookMessageWillBePosted, []byte(`{"message":"ok"}`))
	require.NoError(t, err)
	require.Equal(t, int64(1), srv.Metrics().PanicCount(""))

	// Registering a hook takes the write lock, which hangs if the read lock was left unbalanced.
	srv.OnMessageWillBePosted(nil)
}

func TestTypedHooksCarryEveryField(t *testing.T) {
	install := LifecycleRequest{PluginID: "p", Version: "1.0.0", UserID: "admin"}
	lookup := EntityLookupRequest{
		EntityRef: "MM-42", UserID: "u1", ActorToken: "token", Provider: "jira", Type: "issue", PostID: "post1", CreateAtMS: 5,
	}
	srv := NewServer(nil)
	srv.OnInstall(func(_ context.Context, req *LifecycleRequest) error {
		assert.Equal(t, install, *req)
		return nil
	})
	srv.OnEntityLookup(func(_ context.Context, req *EntityLookupRequest) (*EntityLookupResponse, error) {
		assert.Equal(t, lookup, *req)
		return &EntityLookupResponse{Found: true, Title: "Title", Subtitle: "Subtitle", URL: "https://example.com"}, nil
	})
	sock := SocketPathForPlugin(t.TempDir(), "p")
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })
	cli := NewUDSClient(sock)
	t.Cleanup(func() { _ = cli.Close() })

	require.NoError(t, cli.OnInstall(t.Context(), &install))
	resp, err := cli.EntityLookup(t.Context(), &lookup)
	require.NoError(t, err)
	require.Equal(t, &EntityLookupResponse{Found: true, Title: "Title", Subtitle: "Subtitle", URL: "https://example.com"}, resp)
}
