// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdktest_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	sdktest "github.com/mattermost/mattermost/server/public/pluginv2/testing"
)

type samplePlugin struct {
	sdk.BasePlugin

	mu           sync.Mutex
	events       []string
	configPrefix string
	deactivated  bool
	shutDown     bool
}

func (p *samplePlugin) OnConfigurationChange(ctx context.Context) error {
	cfg, err := p.Gateway().GetOwnPluginConfig(ctx, p.PluginID())
	if err != nil {
		return err
	}
	prefix, _ := cfg["prefix"].(string)
	p.mu.Lock()
	p.configPrefix = prefix
	p.events = append(p.events, "config_change")
	p.mu.Unlock()
	return nil
}

func (p *samplePlugin) OnActivate(ctx context.Context) error {
	p.mu.Lock()
	p.events = append(p.events, "activate")
	p.mu.Unlock()
	return p.Gateway().KVSet(ctx, "boot_status", []byte("ready"), 0)
}

func (p *samplePlugin) OnDeactivate(_ context.Context) error {
	p.mu.Lock()
	p.deactivated = true
	p.events = append(p.events, "deactivate")
	p.mu.Unlock()
	return nil
}

func (p *samplePlugin) OnShutdown(_ context.Context) error {
	p.mu.Lock()
	p.shutDown = true
	p.events = append(p.events, "shutdown")
	p.mu.Unlock()
	return nil
}

func (p *samplePlugin) MessageWillBePosted(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
	if strings.Contains(req.Message, "forbidden") {
		return &sdk.MessageHookResponse{RejectReason: "blocked by policy"}, nil
	}
	p.mu.Lock()
	prefix := p.configPrefix
	p.mu.Unlock()
	return &sdk.MessageHookResponse{
		ModifiedMessage: prefix + req.Message,
	}, nil
}

func (p *samplePlugin) MessageHasBeenPosted(ctx context.Context, req *sdk.MessageHookRequest) error {
	_, err := p.Gateway().CreatePost(ctx, req.ActorToken, &sdk.CreatePostRequest{
		ChannelID: req.ChannelID,
		Message:   "ack:" + req.PostID,
	})
	return err
}

func (p *samplePlugin) ValidateMessage(_ context.Context, req *sdk.MessageHookRequest) (*sdk.ValidationResponse, error) {
	if strings.Contains(req.Message, "spam") {
		return &sdk.ValidationResponse{Allow: false, RejectReason: "spam detected"}, nil
	}
	return &sdk.ValidationResponse{Allow: true}, nil
}

func (p *samplePlugin) ExecuteCommand(ctx context.Context, req *sdk.ExecuteCommandRequest) (*sdk.ExecuteCommandResponse, error) {
	val, ok, err := p.Gateway().KVGet(ctx, "boot_status")
	if err != nil {
		return nil, err
	}
	return &sdk.ExecuteCommandResponse{
		ResponseType: "ephemeral",
		Text:         fmt.Sprintf("cmd=%s boot=%s(%v)", req.Command, string(val), ok),
	}, nil
}

func (p *samplePlugin) DeliverEvent(_ context.Context, req *sdk.DeliverEventRequest) (*sdk.DeliverEventResponse, error) {
	p.mu.Lock()
	p.events = append(p.events, "event:"+req.EventType)
	p.mu.Unlock()
	return &sdk.DeliverEventResponse{Ack: true}, nil
}

func (p *samplePlugin) GenerateSupportData(_ context.Context) (*sdk.SupportDataResponse, error) {
	return &sdk.SupportDataResponse{
		Filename: "support.txt",
		Content:  []byte("ok"),
	}, nil
}

func (p *samplePlugin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/ping":
		w.Header().Set("X-Plugin", p.PluginID())
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	case "/sse":
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for _, chunk := range []string{"data: one\n\n", "data: two\n\n"} {
			_, _ = w.Write([]byte(chunk))
			if flusher != nil {
				flusher.Flush()
			}
		}
	default:
		http.NotFound(w, r)
	}
}

func TestHarness_LifecycleHooksStreamingAndGatewayCalls(t *testing.T) {
	ctx := context.Background()
	pl := &samplePlugin{}
	h := sdktest.NewHarness(t, pl,
		sdktest.WithPluginID("com.example.sample"),
		sdktest.WithPluginConfig(map[string]any{"prefix": "[ok] "}),
	)

	// Auto-activate ran OnConfigurationChange BEFORE OnActivate and flipped gRPC health to SERVING.
	ready, err := h.CheckReady(ctx)
	require.NoError(t, err)
	require.True(t, ready)

	pl.mu.Lock()
	require.Equal(t, []string{"config_change", "activate"}, pl.events)
	pl.mu.Unlock()

	hooks, err := h.ImplementedHooks(ctx)
	require.NoError(t, err)
	require.Contains(t, hooks, sdk.HookMessageWillBePosted)
	require.Contains(t, hooks, sdk.HookExecuteCommand)
	require.Contains(t, hooks, sdk.ServeHTTPHookMethod)

	// MessageWillBePosted transform + reject.
	resp, err := h.MessageWillBePosted(ctx, &sdk.MessageHookRequest{Message: "hello"})
	require.NoError(t, err)
	require.Equal(t, "[ok] hello", resp.ModifiedMessage)
	require.Empty(t, resp.RejectReason)

	rejResp, err := h.MessageWillBePosted(ctx, &sdk.MessageHookRequest{Message: "forbidden word"})
	require.NoError(t, err)
	require.Equal(t, "blocked by policy", rejResp.RejectReason)

	valResp, err := h.ValidateMessage(ctx, &sdk.MessageHookRequest{Message: "buy spam"})
	require.NoError(t, err)
	require.False(t, valResp.Allow)
	require.Equal(t, "spam detected", valResp.RejectReason)

	// MessageHasBeenPosted calls CreatePost with the actor token -> verify recorded call + stored post.
	require.NoError(t, h.MessageHasBeenPosted(ctx, &sdk.MessageHookRequest{
		PostID:     "p123",
		ChannelID:  "ch1",
		ActorToken: "signed-actor-tok",
	}))
	createCalls := h.Gateway.CallsFor("CreatePost")
	require.Len(t, createCalls, 1)
	require.Equal(t, "signed-actor-tok", createCalls[0].ActorToken)

	posts, err := h.GatewayClient().GetPostsForChannel(ctx, "", "ch1", 0, 10)
	require.NoError(t, err)
	require.Len(t, posts, 1)
	require.Equal(t, "ack:p123", posts[0].Message)

	// ExecuteCommand reads KV written during OnActivate.
	cmdResp, err := h.ExecuteCommand(ctx, &sdk.ExecuteCommandRequest{Command: "/ping"})
	require.NoError(t, err)
	require.Equal(t, "ephemeral", cmdResp.ResponseType)
	require.Equal(t, "cmd=/ping boot=ready(true)", cmdResp.Text)

	evResp, err := h.DeliverEvent(ctx, &sdk.DeliverEventRequest{EventID: "e1", EventType: "post_deleted"})
	require.NoError(t, err)
	require.True(t, evResp.Ack)

	sup, err := h.GenerateSupportData(ctx)
	require.NoError(t, err)
	require.Equal(t, "support.txt", sup.Filename)
	require.Equal(t, []byte("ok"), sup.Content)

	// ServeHTTP (unary proxy + streaming SSE over bidi gRPC).
	proxyResp, err := h.ProxyHTTP(ctx, &sdk.HTTPProxyRequest{Method: http.MethodGet, Path: "/ping"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, proxyResp.StatusCode)
	require.Equal(t, "pong", string(proxyResp.Body))
	require.Equal(t, []string{"com.example.sample"}, proxyResp.Headers["X-Plugin"])

	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://plugin/sse", nil)
	require.NoError(t, err)
	sseResp, err := h.DoHTTP(sseReq)
	require.NoError(t, err)
	defer sseResp.Body.Close()
	require.Equal(t, http.StatusOK, sseResp.StatusCode)
	sseBody, err := io.ReadAll(sseResp.Body)
	require.NoError(t, err)
	require.Equal(t, "data: one\n\ndata: two\n\n", string(sseBody))

	// OnDeactivate vs Shutdown separation.
	require.NoError(t, h.OnDeactivate(ctx))
	require.NoError(t, h.Shutdown(ctx))
	pl.mu.Lock()
	require.True(t, pl.deactivated)
	require.True(t, pl.shutDown)
	pl.mu.Unlock()
}

func TestFakeGateway_StatefulCRUDStreamingAndFaultInjection(t *testing.T) {
	ctx := context.Background()
	gw, err := sdktest.NewFakeGateway()
	require.NoError(t, err)
	t.Cleanup(func() { _ = gw.Close() })
	c := gw.Client()

	// Seed + fetch channel/user/team.
	gw.SeedChannel(&sdk.Channel{ID: "ch1", TeamID: "tm1", Name: "town-square", Type: "O"})
	gw.SeedUser(&sdk.User{ID: "u1", Username: "alice"})
	gw.SeedTeam(&sdk.Team{ID: "tm1", Name: "core"})

	ch, err := c.GetChannel(ctx, "", "ch1")
	require.NoError(t, err)
	require.Equal(t, "town-square", ch.Name)

	u, err := c.GetUserByUsername(ctx, "", "alice")
	require.NoError(t, err)
	require.Equal(t, "u1", u.ID)

	tm, err := c.GetTeam(ctx, "", "tm1")
	require.NoError(t, err)
	require.Equal(t, "core", tm.Name)

	// KV CRUD + CompareAndSet + List.
	require.NoError(t, c.KVSet(ctx, "pfx/a", []byte("1"), 0))
	require.NoError(t, c.KVSet(ctx, "pfx/b", []byte("2"), 0))
	swapped, err := c.KVCompareAndSet(ctx, &sdk.KVCompareAndSetRequest{
		Key:         "pfx/a",
		HasOldValue: true,
		OldValue:    []byte("wrong"),
		NewValue:    []byte("3"),
	})
	require.NoError(t, err)
	require.False(t, swapped)
	swapped, err = c.KVCompareAndSet(ctx, &sdk.KVCompareAndSetRequest{
		Key:         "pfx/a",
		HasOldValue: true,
		OldValue:    []byte("1"),
		NewValue:    []byte("3"),
	})
	require.NoError(t, err)
	require.True(t, swapped)

	keys, err := c.KVList(ctx, "pfx/", 0, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"pfx/a", "pfx/b"}, keys)

	require.NoError(t, c.CacheSet(ctx, "k1", []byte("v1"), 60))
	v, ok, err := c.CacheGet(ctx, "k1")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []byte("v1"), v)

	n, err := c.CacheIncrWithTTL(ctx, "ctr", 5, 60)
	require.NoError(t, err)
	require.Equal(t, int64(5), n)

	// Leases: acquire, contention, renew, release.
	acq, holder, err := c.LeaseAcquire(ctx, "leader", "pod-1", 30)
	require.NoError(t, err)
	require.True(t, acq)
	require.Equal(t, "pod-1", holder)

	acq2, holder2, err := c.LeaseAcquire(ctx, "leader", "pod-2", 30)
	require.NoError(t, err)
	require.False(t, acq2)
	require.Equal(t, "pod-1", holder2)

	require.NoError(t, c.LeaseRelease(ctx, "leader", "pod-1"))
	acq3, _, err := c.LeaseAcquire(ctx, "leader", "pod-2", 30)
	require.NoError(t, err)
	require.True(t, acq3)

	// Multi-chunk streaming FilesReadContent (> 64 KiB).
	bigPayload := bytes.Repeat([]byte("A"), 150*1024)
	gw.SeedFile("f-big", "big.bin", bigPayload)
	streamed, err := c.FilesReadContent(ctx, "f-big")
	require.NoError(t, err)
	require.Equal(t, bigPayload, streamed)

	rev1, err := c.UpdateHookFilter(ctx, &sdk.UpdateHookFilterRequest{
		HookName:         "MessageWillBePosted",
		ExpectedRevision: 0,
		ChannelIDs:       []string{"ch1"},
		TeamIDs:          []string{"t1"},
		ChannelTypes:     []string{"O"},
		PostTypes:        []string{""},
		MessageContains:  []string{"urgent"},
		FailPolicy:       "fail_open",
	})
	require.NoError(t, err)
	filter := gw.HookFilters["MessageWillBePosted"]
	require.Equal(t, [][]string{{"t1"}, {"O"}, {""}, {"urgent"}}, [][]string{filter.TeamIds, filter.ChannelTypes, filter.PostTypes, filter.MessageContains})
	require.Equal(t, int64(1), rev1)
	_, err = c.UpdateHookFilter(ctx, &sdk.UpdateHookFilterRequest{
		HookName:         "MessageWillBePosted",
		ExpectedRevision: 99,
		ChannelIDs:       []string{"ch2"},
		FailPolicy:       "fail_open",
	})
	require.Error(t, err)

	// Fault injection + recovery.
	gw.InjectError("GetServerVersion", status.Error(codes.Unavailable, "core restarting"))
	_, err = c.GetServerVersion(ctx)
	require.Error(t, err)
	gw.ClearError("GetServerVersion")
	ver, err := c.GetServerVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, "10.0.0", ver)
}

func TestHarness_ManualActivateAndUnimplementedHooks(t *testing.T) {
	ctx := context.Background()
	pl := &samplePlugin{}
	h := sdktest.NewHarness(t, pl,
		sdktest.WithAutoActivate(false),
		sdktest.WithPluginConfig(map[string]any{"prefix": "v1:"}),
	)

	ready, err := h.CheckReady(ctx)
	require.NoError(t, err)
	require.False(t, ready, "plugin must not be SERVING before Activate")

	require.NoError(t, h.Activate(ctx))
	ready, err = h.CheckReady(ctx)
	require.NoError(t, err)
	require.True(t, ready)

	// Hot-reload config via OnConfigurationChange.
	h.Gateway.SetPluginConfig(map[string]any{"prefix": "v2:"})
	require.NoError(t, h.OnConfigurationChange(ctx, &sdk.ConfigurationChangeRequest{}))
	resp, err := h.MessageWillBePosted(ctx, &sdk.MessageHookRequest{Message: "hi"})
	require.NoError(t, err)
	require.Equal(t, "v2:hi", resp.ModifiedMessage)

	// Unimplemented hook returns an error cleanly.
	_, err = h.EntityLookup(ctx, &sdk.EntityLookupRequest{EntityRef: "PROJ-1"})
	require.Error(t, err)
}
