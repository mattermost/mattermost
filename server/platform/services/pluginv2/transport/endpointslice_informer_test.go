// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func boolPtr(b bool) *bool { return &b }
func int32Ptr(v int32) *int32 {
	return &v
}

func TestEndpointSliceInformer_ListWatchDrainAndRelist(t *testing.T) {
	var (
		mu          sync.Mutex
		listVersion atomic.Int32
		watchCh     = make(chan K8sWatchEvent, 16)
		authHeader  atomic.Value
	)
	listVersion.Store(1)

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader.Store(r.Header.Get("Authorization"))
		require.Equal(t, "/apis/discovery.k8s.io/v1/namespaces/mattermost/endpointslices", r.URL.Path)
		require.Equal(t, "kubernetes.io/service-name=mm-plugin-demo", r.URL.Query().Get("labelSelector"))

		if r.URL.Query().Get("watch") == "true" {
			w.Header().Set("Content-Type", "application/json")
			flusher, ok := w.(http.Flusher)
			require.True(t, ok)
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
					raw, err := json.Marshal(ev)
					if err != nil {
						return
					}
					_, _ = fmt.Fprintf(w, "%s\n", raw)
					flusher.Flush()
					if ev.Type == "ERROR" {
						return
					}
				}
			}
		}

		// List handler.
		mu.Lock()
		ver := listVersion.Load()
		mu.Unlock()

		var items []K8sEndpointSlice
		if ver == 1 {
			items = []K8sEndpointSlice{
				{
					Metadata: K8sObjectMeta{Name: "slice-1", Namespace: "mattermost", ResourceVersion: "10"},
					Ports:    []K8sEndpointPort{{Name: "grpc", Port: int32Ptr(8443)}},
					Endpoints: []K8sEndpoint{
						{Addresses: []string{"10.0.0.1"}, Conditions: K8sEndpointConditions{Ready: boolPtr(true)}},
						{Addresses: []string{"10.0.0.2"}, Conditions: K8sEndpointConditions{Ready: boolPtr(false)}},
						{Addresses: []string{"10.0.0.3"}, Conditions: K8sEndpointConditions{Ready: boolPtr(true), Terminating: boolPtr(true)}},
					},
				},
				{
					Metadata: K8sObjectMeta{Name: "slice-2", Namespace: "mattermost", ResourceVersion: "10"},
					Ports:    []K8sEndpointPort{{Name: "grpc", Port: int32Ptr(8443)}},
					Endpoints: []K8sEndpoint{
						{Addresses: []string{"10.0.0.4"}, Conditions: K8sEndpointConditions{Ready: boolPtr(true)}},
					},
				},
			}
		} else {
			// Post-410 relist returns a brand-new set of pods.
			items = []K8sEndpointSlice{
				{
					Metadata: K8sObjectMeta{Name: "slice-relist", Namespace: "mattermost", ResourceVersion: "50"},
					Ports:    []K8sEndpointPort{{Name: "grpc", Port: int32Ptr(8443)}},
					Endpoints: []K8sEndpoint{
						{Addresses: []string{"10.0.1.9"}, Conditions: K8sEndpointConditions{Ready: boolPtr(true)}},
					},
				},
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(K8sEndpointSliceList{
			Metadata: K8sListMeta{ResourceVersion: fmt.Sprintf("%d", ver*10)},
			Items:    items,
		})
	}))
	defer apiSrv.Close()

	resolver := NewEndpointResolver(ResolverConfig{Mode: ModeEndpointSlice, Port: "8443"})
	defer resolver.Close()

	inf, err := NewEndpointSliceInformer(EndpointSliceInformerConfig{
		APIServerURL:   apiSrv.URL,
		Namespace:      "mattermost",
		ServiceName:    "mm-plugin-demo",
		DefaultPort:    "8443",
		TargetPortName: "grpc",
		BearerToken:    "test-sa-token",
		HTTPClient:     apiSrv.Client(),
		RetryMin:       10 * time.Millisecond,
		RetryMax:       50 * time.Millisecond,
	}, resolver)
	require.NoError(t, err)

	inf.Start(context.Background())
	defer inf.Stop()

	select {
	case <-inf.Synced():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for EndpointSliceInformer initial sync")
	}

	// Only ready & non-terminating endpoints from both slices should be active.
	require.Equal(t, "Bearer test-sa-token", authHeader.Load())
	require.Equal(t, []string{"10.0.0.1:8443", "10.0.0.4:8443"}, resolver.Endpoints())

	// Watch MODIFIED: pod 10.0.0.1 begins terminating, pod 10.0.0.5 becomes ready.
	modSlice, _ := json.Marshal(K8sEndpointSlice{
		Metadata: K8sObjectMeta{Name: "slice-1", Namespace: "mattermost", ResourceVersion: "11"},
		Ports:    []K8sEndpointPort{{Name: "grpc", Port: int32Ptr(8443)}},
		Endpoints: []K8sEndpoint{
			{Addresses: []string{"10.0.0.1"}, Conditions: K8sEndpointConditions{Ready: boolPtr(true), Terminating: boolPtr(true)}},
			{Addresses: []string{"10.0.0.5"}, Conditions: K8sEndpointConditions{Ready: boolPtr(true)}},
		},
	})
	watchCh <- K8sWatchEvent{Type: "MODIFIED", Object: modSlice}
	require.Eventually(t, func() bool {
		eps := resolver.Endpoints()
		return len(eps) == 2 && eps[0] == "10.0.0.4:8443" && eps[1] == "10.0.0.5:8443"
	}, 2*time.Second, 10*time.Millisecond)

	// Watch DELETED: slice-2 removed -> only 10.0.0.5 remains.
	delSlice, _ := json.Marshal(K8sEndpointSlice{
		Metadata: K8sObjectMeta{Name: "slice-2", Namespace: "mattermost", ResourceVersion: "12"},
	})
	watchCh <- K8sWatchEvent{Type: "DELETED", Object: delSlice}
	require.Eventually(t, func() bool {
		eps := resolver.Endpoints()
		return len(eps) == 1 && eps[0] == "10.0.0.5:8443"
	}, 2*time.Second, 10*time.Millisecond)

	// Watch transient empty slice -> non-empty guard preserves 10.0.0.5:8443.
	emptySlice, _ := json.Marshal(K8sEndpointSlice{
		Metadata: K8sObjectMeta{Name: "slice-1", Namespace: "mattermost", ResourceVersion: "13"},
		Ports:    []K8sEndpointPort{{Name: "grpc", Port: int32Ptr(8443)}},
		Endpoints: []K8sEndpoint{
			{Addresses: []string{"10.0.0.5"}, Conditions: K8sEndpointConditions{Ready: boolPtr(false)}},
		},
	})
	watchCh <- K8sWatchEvent{Type: "MODIFIED", Object: emptySlice}
	require.Eventually(t, func() bool {
		return resolver.EmptyGuardDrops() >= 1
	}, 2*time.Second, 10*time.Millisecond)
	require.Equal(t, []string{"10.0.0.5:8443"}, resolver.Endpoints())

	// Watch 410 Gone ERROR -> informer re-lists and converges to 10.0.1.9:8443.
	listVersion.Store(2)
	errObj, _ := json.Marshal(k8sStatus{Code: http.StatusGone, Reason: "Expired", Message: "too old resource version"})
	watchCh <- K8sWatchEvent{Type: "ERROR", Object: errObj}
	require.Eventually(t, func() bool {
		eps := resolver.Endpoints()
		return len(eps) == 1 && eps[0] == "10.0.1.9:8443"
	}, 2*time.Second, 10*time.Millisecond)
	require.GreaterOrEqual(t, inf.SyncCount(), int64(2))
}

func TestInClusterEndpointSliceConfig_ShortServiceName(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte("test-token"), 0600))

	prevTokenFile := inClusterTokenFile
	inClusterTokenFile = tokenFile
	t.Cleanup(func() { inClusterTokenFile = prevTokenFile })

	t.Setenv("KUBERNETES_SERVICE_HOST", "10.96.0.1")
	t.Setenv("KUBERNETES_SERVICE_PORT", "443")

	tests := []struct {
		name      string
		namespace string
		input     string
		want      string
	}{
		{
			name:      "already short service name",
			namespace: "mattermost",
			input:     "mm-plugin-demo-a1b2c3d4",
			want:      "mm-plugin-demo-a1b2c3d4",
		},
		{
			name:      "namespace svc FQDN",
			namespace: "mattermost",
			input:     "mm-plugin-demo-a1b2c3d4.mattermost.svc",
			want:      "mm-plugin-demo-a1b2c3d4",
		},
		{
			name:      "cluster.local FQDN",
			namespace: "mattermost",
			input:     "mm-plugin-demo-a1b2c3d4.mattermost.svc.cluster.local",
			want:      "mm-plugin-demo-a1b2c3d4",
		},
		{
			name:      "trailing dot FQDN",
			namespace: "mattermost",
			input:     "mm-plugin-demo-a1b2c3d4.mattermost.svc.cluster.local.",
			want:      "mm-plugin-demo-a1b2c3d4",
		},
		{
			name:      "custom cluster domain FQDN",
			namespace: "prod-mm",
			input:     "mm-plugin-demo-a1b2c3d4.prod-mm.svc.corp.internal",
			want:      "mm-plugin-demo-a1b2c3d4",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, ok := InClusterEndpointSliceConfig(tc.namespace, tc.input, "8443")
			require.True(t, ok)
			require.Equal(t, tc.want, cfg.ServiceName)

			resolver := NewEndpointResolver(ResolverConfig{Mode: ModeEndpointSlice, Port: "8443"})
			defer resolver.Close()
			inf, err := NewEndpointSliceInformer(EndpointSliceInformerConfig{
				APIServerURL: "https://10.96.0.1:443",
				Namespace:    tc.namespace,
				ServiceName:  tc.input,
				DefaultPort:  "8443",
				HTTPClient:   http.DefaultClient,
			}, resolver)
			require.NoError(t, err)
			require.Contains(t, inf.buildURL(false, ""), "labelSelector=kubernetes.io%2Fservice-name%3D"+tc.want)
		})
	}
}
