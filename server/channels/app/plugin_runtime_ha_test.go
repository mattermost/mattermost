// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

func setupMode4MTLSFixtures(t *testing.T, pluginID, namespace string) (*mtls.CertReloader, *mtls.CertReloader) {
	t.Helper()
	ca, err := mtls.GenerateInternalCA("ha-test-ca", 24*time.Hour)
	require.NoError(t, err)

	pluginSAN := registry.SANForPlugin(pluginID, namespace)
	coreSAN := "mm-core." + namespace + ".svc"

	srvCert, srvKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cliCert, cliKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour)
	require.NoError(t, err)

	srvDir, cliDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(srvDir, srvCert, srvKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cliDir, cliCert, cliKey, ca.CertPEM))

	srvReloader, err := mtls.NewCertReloader(srvDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srvReloader.Close() })

	cliReloader, err := mtls.NewCertReloader(cliDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cliReloader.Close() })

	return srvReloader, cliReloader
}

// approvedEntry adds the approval of exactly the permissions in the entry.
func approvedEntry(e registry.PluginEntry) registry.PluginEntry {
	e.ConsentApproved = true
	e.PermissionsSHA256 = manifestPermissionsFromRegistryEntry(&e).PermissionsSHA256()
	return e
}

func startMode4HTTPReplica(t *testing.T, name string, srvReloader *mtls.CertReloader, hits *atomic.Int64) (*sdk.Server, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, _ *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "pong:"+name)
	})
	srv := sdk.NewServer(nil)
	srv.SetHTTPHandler(mux)
	addr, err := srv.ServeMTLS("127.0.0.1:0", srvReloader, "mm-core.mattermost.svc")
	require.NoError(t, err)
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })
	return srv, addr
}

// TestPluginRuntime_Mode4ProxyFailover proves that Mode 4 ServeHTTP fails over
// from a dead replica (eps[0]) to a healthy replica (eps[1]) instead of returning 502.
func TestPluginRuntime_Mode4ProxyFailover(t *testing.T) {
	th := Setup(t)
	enablePluginV2Mode3(th)
	th.InitBasic(t)

	pluginID := "com.example.mode4.failover"
	namespace := "mattermost"
	srvReloader, cliReloader := setupMode4MTLSFixtures(t, pluginID, namespace)

	// Start two Mode 4 mTLS replicas.
	var hitsA, hitsB atomic.Int64
	srvA, addrA := startMode4HTTPReplica(t, "replica-a", srvReloader, &hitsA)
	_, addrB := startMode4HTTPReplica(t, "replica-b", srvReloader, &hitsB)

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(approvedEntry(registry.PluginEntry{
		PluginID:        pluginID,
		Placement:       registry.PlacementRemote,
		Runtime:         registry.RuntimeNative,
		ProtocolVersion: 2,
		Hooks:           []string{"ServeHTTP"},
		Namespace:       namespace,
		ServiceName:     "mm-plugin-failover",
		Endpoints:       []string{addrA, addrB},
	})))

	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2CertReloader = cliReloader
	th.Server.pluginV2Mu.Unlock()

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

	_, _, err = rt.V2().Activate(pluginID)
	require.NoError(t, err)

	// Kill replica A while it is still present in the resolver.
	require.NoError(t, srvA.Drain(context.Background()))

	// Every request must succeed via failover to replica B.
	for i := range 6 {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		require.NoError(t, rt.V2().ServeHTTP(pluginID, &plugin.Context{RequestId: model.NewId()}, rec, req))
		require.Equal(t, http.StatusOK, rec.Code, "iteration %d should fail over to healthy replica B, got body=%q", i, rec.Body.String())
		require.Equal(t, "pong:replica-b", rec.Body.String())
	}
	require.GreaterOrEqual(t, hitsB.Load(), int64(6))
}

// TestPluginRuntime_Mode4EndpointSliceInformerRollout proves that a live Kubernetes
// EndpointSlice informer drives transport.EndpointResolver.UpdateEndpoints for Mode 4
// during a rolling pod update without any registry reload or dropped requests.
func TestPluginRuntime_Mode4EndpointSliceInformerRollout(t *testing.T) {
	th := Setup(t)
	enablePluginV2Mode3(th)
	th.InitBasic(t)

	pluginID := "com.example.mode4.rollout"
	namespace := "mattermost"
	serviceName := "mm-plugin-rollout"
	srvReloader, cliReloader := setupMode4MTLSFixtures(t, pluginID, namespace)

	var hitsA, hitsB atomic.Int64
	srvA, addrA := startMode4HTTPReplica(t, "replica-a", srvReloader, &hitsA)
	_, addrB := startMode4HTTPReplica(t, "replica-b", srvReloader, &hitsB)

	hostA, portAStr, err := net.SplitHostPort(addrA)
	require.NoError(t, err)
	portA, err := strconv.Atoi(portAStr)
	require.NoError(t, err)

	hostB, portBStr, err := net.SplitHostPort(addrB)
	require.NoError(t, err)
	portB, err := strconv.Atoi(portBStr)
	require.NoError(t, err)

	boolPtr := func(b bool) *bool { return &b }
	i32Ptr := func(v int32) *int32 { return &v }

	watchCh := make(chan transport.K8sWatchEvent, 8)
	k8sAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("watch") == "true" {
			flusher, ok := w.(http.Flusher)
			require.True(t, ok)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			flusher.Flush()
			for {
				select {
				case <-r.Context().Done():
					return
				case ev, open := <-watchCh:
					if !open {
						return
					}
					raw, _ := json.Marshal(ev)
					_, _ = fmt.Fprintf(w, "%s\n", raw)
					flusher.Flush()
				}
			}
		}
		// Initial list: only replica A is ready.
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(transport.K8sEndpointSliceList{
			Metadata: transport.K8sListMeta{ResourceVersion: "1"},
			Items: []transport.K8sEndpointSlice{
				{
					Metadata: transport.K8sObjectMeta{Name: "slice-a", Namespace: namespace, ResourceVersion: "1"},
					Ports:    []transport.K8sEndpointPort{{Name: "grpc", Port: i32Ptr(int32(portA))}},
					Endpoints: []transport.K8sEndpoint{
						{Addresses: []string{hostA}, Conditions: transport.K8sEndpointConditions{Ready: boolPtr(true)}},
					},
				},
			},
		})
	}))
	t.Cleanup(k8sAPI.Close)

	// Note: static Endpoints is intentionally empty — the EndpointSlice informer discovers replica A.
	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(approvedEntry(registry.PluginEntry{
		PluginID:        pluginID,
		Placement:       registry.PlacementRemote,
		Runtime:         registry.RuntimeNative,
		ProtocolVersion: 2,
		Hooks:           []string{"ServeHTTP"},
		Namespace:       namespace,
		ServiceName:     serviceName,
	})))

	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2CertReloader = cliReloader
	th.Server.pluginV2Mu.Unlock()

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

	rt.V2().SetEndpointSliceInformerFactory(func(entry registry.PluginEntry, resolver *transport.EndpointResolver) (*transport.EndpointSliceInformer, error) {
		return transport.NewEndpointSliceInformer(transport.EndpointSliceInformerConfig{
			APIServerURL: k8sAPI.URL,
			Namespace:    entry.Namespace,
			ServiceName:  entry.ServiceName,
			HTTPClient:   k8sAPI.Client(),
			RetryMin:     10 * time.Millisecond,
			RetryMax:     50 * time.Millisecond,
		}, resolver)
	})

	_, _, err = rt.V2().Activate(pluginID)
	require.NoError(t, err)

	// Step 1: requests route to replica A discovered via EndpointSlice list.
	rec := httptest.NewRecorder()
	require.NoError(t, rt.V2().ServeHTTP(pluginID, &plugin.Context{RequestId: model.NewId()}, rec, httptest.NewRequest(http.MethodGet, "/ping", nil)))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "pong:replica-a", rec.Body.String())

	// Step 2: rolling update — EndpointSlice adds replica B and marks replica A terminating.
	addB, _ := json.Marshal(transport.K8sEndpointSlice{
		Metadata: transport.K8sObjectMeta{Name: "slice-b", Namespace: namespace, ResourceVersion: "2"},
		Ports:    []transport.K8sEndpointPort{{Name: "grpc", Port: i32Ptr(int32(portB))}},
		Endpoints: []transport.K8sEndpoint{
			{Addresses: []string{hostB}, Conditions: transport.K8sEndpointConditions{Ready: boolPtr(true)}},
		},
	})
	watchCh <- transport.K8sWatchEvent{Type: "ADDED", Object: addB}

	termA, _ := json.Marshal(transport.K8sEndpointSlice{
		Metadata: transport.K8sObjectMeta{Name: "slice-a", Namespace: namespace, ResourceVersion: "3"},
		Ports:    []transport.K8sEndpointPort{{Name: "grpc", Port: i32Ptr(int32(portA))}},
		Endpoints: []transport.K8sEndpoint{
			{Addresses: []string{hostA}, Conditions: transport.K8sEndpointConditions{Ready: boolPtr(true), Terminating: boolPtr(true)}},
		},
	})
	watchCh <- transport.K8sWatchEvent{Type: "MODIFIED", Object: termA}

	// Wait for resolver to converge exclusively to replica B, then shut down replica A.
	mp, err := rt.V2().activePlugin(pluginID)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		eps := mp.resolver.Endpoints()
		return len(eps) == 1 && eps[0] == addrB
	}, 2*time.Second, 10*time.Millisecond)

	hitsABefore := hitsA.Load()
	require.NoError(t, srvA.Drain(context.Background()))

	// Step 3: all subsequent requests land on replica B with 0 hits to replica A and 0 errors.
	for range 5 {
		rec = httptest.NewRecorder()
		require.NoError(t, rt.V2().ServeHTTP(pluginID, &plugin.Context{RequestId: model.NewId()}, rec, httptest.NewRequest(http.MethodGet, "/ping", nil)))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "pong:replica-b", rec.Body.String())
	}
	require.Equal(t, hitsABefore, hitsA.Load(), "removed replica A must receive 0 requests after EndpointSlice drain")
	require.GreaterOrEqual(t, hitsB.Load(), int64(5))
}

// TestPluginV2_FilterStoreReplicaBroadcastSync proves that FilterStore's PeerBarrierFunc
// is wired into BroadcastReplicaEvent so UpdateHookFilter replicates filter state to peer
// Core replicas before returning, and that cluster message delivery converges peer FilterStores.
func TestPluginV2_FilterStoreReplicaBroadcastSync(t *testing.T) {
	th := Setup(t)
	require.NoError(t, th.Server.ensurePluginV2Services())

	backend := th.Server.PluginV2GatewayBackend()
	require.NotNil(t, backend)

	// Simulate a second Core replica's FilterStore receiving BroadcastReplicaEvent synchronously.
	peerStore := filters.NewFilterStore(100)
	var broadcastCount atomic.Int64
	var lastTopic atomic.Value
	var lastPayload atomic.Value

	backend.SetReplicaBroadcaster(func(_ context.Context, pluginID, topic string, payload []byte) error {
		broadcastCount.Add(1)
		lastTopic.Store(topic)
		cp := append([]byte(nil), payload...)
		lastPayload.Store(cp)
		applied, err := filters.HandleReplicaFilterSync(peerStore, pluginID, topic, payload)
		require.NoError(t, err)
		require.True(t, applied)
		return nil
	})

	resp, err := backend.UpdateHookFilter(context.Background(), "com.example.guard", &gateway.V2UpdateHookFilterRequest{
		HookName:         sdk.HookMessageWillBePosted,
		ExpectedRevision: 0,
		ChannelIDs:       []string{"ch-1", "ch-2"},
		FailPolicy:       string(filters.FailClosed),
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), resp.NewRevision)
	require.Equal(t, int64(1), broadcastCount.Load(), "UpdateHookFilter must invoke BroadcastReplicaEvent via FilterStore PeerBarrierFunc")
	require.Equal(t, filters.TopicFilterSync, lastTopic.Load())

	// Peer replica must already have the exact replicated revision and guarded channels.
	peerEntry, ok := peerStore.Entry("com.example.guard", sdk.HookMessageWillBePosted)
	require.True(t, ok)
	require.Equal(t, int64(1), peerEntry.Revision)
	require.Equal(t, filters.FailClosed, peerEntry.FailPolicy)
	require.True(t, peerEntry.Matches(registry.FilterInput{ChannelID: "ch-1"}))
	require.True(t, peerEntry.Matches(registry.FilterInput{ChannelID: "ch-2"}))
	require.False(t, peerEntry.Matches(registry.FilterInput{ChannelID: "ch-other"}))

	// Verify Server.clusterPluginV2ReplicaEventHandler applies a replicated ClusterMessage
	// into the local Server's FilterStore.
	require.NoError(t, th.Server.PluginV2FilterStore().DeleteForPlugin(context.Background(), "com.example.guard"))
	_, exists := th.Server.PluginV2FilterStore().Entry("com.example.guard", sdk.HookMessageWillBePosted)
	require.False(t, exists)

	th.Server.clusterPluginV2ReplicaEventHandler(&model.ClusterMessage{
		Event: clusterEventPluginV2ReplicaEvent,
		Props: map[string]string{
			"plugin_id": "com.example.guard",
			"topic":     filters.TopicFilterSync,
		},
		Data: lastPayload.Load().([]byte),
	})
	restored, ok := th.Server.PluginV2FilterStore().Entry("com.example.guard", sdk.HookMessageWillBePosted)
	require.True(t, ok)
	require.Equal(t, int64(1), restored.Revision)
	require.True(t, restored.Matches(registry.FilterInput{ChannelID: "ch-1"}))

	// Verify peer barrier failure propagates as filters.ErrBarrierTimeout.
	backend.SetReplicaBroadcaster(func(_ context.Context, _, _ string, _ []byte) error {
		return context.DeadlineExceeded
	})
	_, err = backend.UpdateHookFilter(context.Background(), "com.example.guard", &gateway.V2UpdateHookFilterRequest{
		HookName:         sdk.HookMessageWillBePosted,
		ExpectedRevision: 1,
		ChannelIDs:       []string{"ch-1"},
		FailPolicy:       string(filters.FailClosed),
	})
	require.ErrorIs(t, err, filters.ErrBarrierTimeout)
}

// TestPluginRuntime_V2ParallelSyncHooksAndChainBudget proves that DispatchMessageWillBePosted
// runs sequential transformers followed by parallel ValidateMessage validators within one
// shared 12s chain budget (instead of an unbounded serial N*5s chain).
func TestPluginRuntime_V2ParallelSyncHooksAndChainBudget(t *testing.T) {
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

	// 1. Sequential transformer runs first and mutates the message.
	txID := "com.example.a.transformer"
	txSrv := sdk.NewServer(nil)
	txSrv.OnMessageWillBePosted(func(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		return &sdk.MessageHookResponse{ModifiedMessage: req.Message + " [tx]"}, nil
	})
	txSock := sdk.SocketPathForPlugin(t.TempDir(), "tx")
	require.NoError(t, txSrv.ServeUDS(txSock))
	require.NoError(t, txSrv.Activate(context.Background()))
	t.Cleanup(func() { _ = txSrv.Drain(context.Background()) })
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(&model.Manifest{
		Id: txID, Name: "TX", Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Hooks: []string{sdk.HookMessageWillBePosted},
		Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}},
	}, txSock))

	// 2. Three parallel ValidateMessage validators, each sleeping 120ms.
	var (
		inFlight    atomic.Int64
		maxInFlight atomic.Int64
		valCalls    atomic.Int64
		rejectNext  atomic.Bool
	)
	for i := range 3 {
		valID := fmt.Sprintf("com.example.v%d.validator", i)
		idx := i
		valSrv := sdk.NewServer(nil)
		valSrv.OnValidateMessage(func(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.ValidationResponse, error) {
			valCalls.Add(1)
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer inFlight.Add(-1)

			// Validators must see the post after Phase 1 transformer mutation.
			if req.Message != "hello [tx]" {
				return &sdk.ValidationResponse{Allow: false, RejectReason: "missing transformer output: " + req.Message}, nil
			}
			select {
			case <-time.After(120 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if idx == 1 && rejectNext.Load() {
				return &sdk.ValidationResponse{Allow: false, RejectReason: "blocked by validator-1"}, nil
			}
			return &sdk.ValidationResponse{Allow: true}, nil
		})
		sock := sdk.SocketPathForPlugin(t.TempDir(), fmt.Sprintf("val-%d", i))
		require.NoError(t, valSrv.ServeUDS(sock))
		require.NoError(t, valSrv.Activate(context.Background()))
		t.Cleanup(func() { _ = valSrv.Drain(context.Background()) })
		require.NoError(t, rt.V2().AttachExternalUDSPlugin(&model.Manifest{
			Id: valID, Name: valID, Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Hooks: []string{sdk.HookValidateMessage},
			Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read"}},
		}, sock))
	}

	start := time.Now()
	post := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hello"}
	res, _, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, post)
	elapsed := time.Since(start)
	require.NoError(t, appErr)
	require.Equal(t, "hello [tx]", res.Message)
	require.Equal(t, int64(3), valCalls.Load(), "all 3 ValidateMessage validators must be dispatched")
	require.GreaterOrEqual(t, maxInFlight.Load(), int64(2), "validators must execute in parallel")
	require.Less(t, elapsed, 300*time.Millisecond, "3x120ms parallel validators must complete well under serial 360ms")

	// Validator rejection short-circuits and returns HTTP 400.
	rejectNext.Store(true)
	_, reason, _, appErr := rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, &model.Post{
		ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hello",
	})
	require.Error(t, appErr)
	require.Equal(t, http.StatusBadRequest, model.AsAppError(appErr).StatusCode)
	require.Equal(t, "blocked by validator-1", reason)

	// 3. Verify default chain budget is 12s and single shared budget caps total latency.
	require.Equal(t, 12*time.Second, rt.V2().SyncChainBudget())
	rejectNext.Store(false)

	// Attach a slow transformer (sleeps 140ms) and set shared chain budget to 160ms so
	// Phase 2 validators (120ms each) exhaust the single shared budget.
	slowTxID := "com.example.b.slow-tx"
	slowSrv := sdk.NewServer(nil)
	slowSrv.OnMessageWillBePosted(func(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
		select {
		case <-time.After(140 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return &sdk.MessageHookResponse{ModifiedMessage: req.Message}, nil
	})
	slowSock := sdk.SocketPathForPlugin(t.TempDir(), "slow-tx")
	require.NoError(t, slowSrv.ServeUDS(slowSock))
	require.NoError(t, slowSrv.Activate(context.Background()))
	t.Cleanup(func() { _ = slowSrv.Drain(context.Background()) })
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(&model.Manifest{
		Id: slowTxID, Name: "SlowTX", Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Hooks: []string{sdk.HookMessageWillBePosted},
		Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read"}},
	}, slowSock))

	rt.V2().SetSyncChainBudget(160 * time.Millisecond)

	// With fail-open validators, exhausting the shared budget finishes near 160ms and passes.
	budgetStart := time.Now()
	res, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, &model.Post{
		ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hello",
	})
	budgetElapsed := time.Since(budgetStart)
	require.NoError(t, appErr)
	require.Equal(t, "hello [tx]", res.Message)
	require.Less(t, budgetElapsed, 240*time.Millisecond, "shared chain budget must cap total sync dispatch time")

	// With a fail-closed validator, exhausting the shared budget returns 503.
	fs := th.Server.PluginV2FilterStore()
	require.NotNil(t, fs)
	fs.RegisterStatic(filters.HookFilterEntry{
		PluginID:   "com.example.v0.validator",
		HookName:   sdk.HookValidateMessage,
		FailPolicy: filters.FailClosed,
	})
	_, _, _, appErr = rt.V2().DispatchMessageWillBePosted(context.Background(), &plugin.Context{}, &model.Post{
		ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hello",
	})
	require.Error(t, appErr)
	require.Equal(t, http.StatusServiceUnavailable, model.AsAppError(appErr).StatusCode)
	require.Equal(t, "app.plugin.guard_hook_failed.app_error", model.AsAppError(appErr).Id)
}
