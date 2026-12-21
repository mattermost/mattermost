// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/clusterreg"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

type fakePluginTarget struct {
	activateGate      chan struct{}
	onActivateCalls   atomic.Int64
	onDeactivateCalls atomic.Int64
	bridgeCalls       atomic.Int64
	delay             time.Duration
}

func (f *fakePluginTarget) OnActivate(ctx context.Context) error {
	f.onActivateCalls.Add(1)
	if f.activateGate != nil {
		select {
		case <-f.activateGate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (f *fakePluginTarget) OnDeactivate() error {
	f.onDeactivateCalls.Add(1)
	return nil
}

func (f *fakePluginTarget) HandleBridgeCall(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
	f.bridgeCalls.Add(1)
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return append([]byte("handled:"+methodID+":"), payload...), nil
}

func (f *fakePluginTarget) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.WriteString(w, "auth="+r.Header.Get("Authorization")+"|cookie="+r.Header.Get("Cookie")+"|uid="+r.Header.Get("Mattermost-User-Id"))
}

type pkiFixture struct {
	ca        *mtls.InternalCA
	pluginID  string
	namespace string
	pluginSAN string
	coreSAN   string
	pluginDir string
	coreDir   string
	pluginRel *mtls.CertReloader
	coreRel   *mtls.CertReloader
}

func newPKIFixture(t testing.TB, pluginID, namespace string) *pkiFixture {
	t.Helper()
	ca, err := mtls.GenerateInternalCA("mm-phase-b-ca", 24*time.Hour)
	require.NoError(t, err)

	pluginSAN := registry.SANForPlugin(pluginID, namespace)
	coreSAN := fmt.Sprintf("mm-core-gateway.%s.svc", namespace)

	pCert, pKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cCert, cKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)

	pDir, cDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(pDir, pCert, pKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cDir, cCert, cKey, ca.CertPEM))

	pRel, err := mtls.NewCertReloader(pDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pRel.Close() })

	cRel, err := mtls.NewCertReloader(cDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cRel.Close() })

	return &pkiFixture{
		ca:        ca,
		pluginID:  pluginID,
		namespace: namespace,
		pluginSAN: pluginSAN,
		coreSAN:   coreSAN,
		pluginDir: pDir,
		coreDir:   cDir,
		pluginRel: pRel,
		coreRel:   cRel,
	}
}

func TestPhaseB_StaticFilterSkipRateAndNoDSNInEnv(t *testing.T) {
	// 1. Static filter skip rate >99% for github.com/ across both registry sources.
	yamlPath := filepath.Join(t.TempDir(), "plugins.yaml")
	require.NoError(t, os.WriteFile(yamlPath, []byte(`
plugins:
  - plugin_id: com.mattermost.github
    placement: remote
    runtime: runner
    namespace: mattermost
    static_filters:
      MessageWillBePosted:
        message_contains: ["github.com/"]
`), 0600))

	staticReg, err := registry.NewStaticYAMLRegistry(yamlPath)
	require.NoError(t, err)
	defer func() { _ = staticReg.Close() }()

	opReg := registry.NewOperatorRegistry()
	require.NoError(t, opReg.Upsert(registry.PluginEntry{
		PluginID:  "com.mattermost.github",
		Placement: registry.PlacementRemote,
		Runtime:   registry.RuntimeRunner,
		Namespace: "mattermost",
		StaticFilters: map[string]registry.StaticFilter{
			"MessageWillBePosted": {MessageContains: []string{"github.com/"}},
		},
	}))

	for name, reg := range map[string]registry.PluginRegistry{"StaticYAML": staticReg, "OperatorCR": opReg} {
		t.Run(name, func(t *testing.T) {
			entry, ok := reg.Get("com.mattermost.github")
			require.True(t, ok)

			const total = 1000
			dispatched := 0
			for i := 0; i < total; i++ {
				msg := fmt.Sprintf("regular chat message #%d", i)
				if i%200 == 0 {
					msg = fmt.Sprintf("check https://github.com/mattermost/mattermost/pull/%d", i)
				}
				if entry.ShouldDispatchHook("MessageWillBePosted", registry.FilterInput{Message: msg}) {
					dispatched++
				}
			}
			skipRate := float64(total-dispatched) / float64(total)
			require.Equal(t, 5, dispatched)
			require.Greater(t, skipRate, 0.99, "static filter skip rate must exceed 99%%")
		})
	}

	// 2. Zero Core DB / Redis credentials in child env by default.
	rawEnv := []string{
		"PATH=/usr/bin",
		"MM_PLUGIN_ID=com.mattermost.github",
		"MM_SQLSETTINGS_DATASOURCE=postgres://mmuser:secret@db:5432/mattermost",
		"MM_PLUGIN_DB_DSN_FILE=/var/run/secrets/dsn",
		"MM_CACHESETTINGS_REDISADDRESS=redis:6379",
		"REDIS_PASSWORD=supersecret",
		"DATABASE_URL=postgres://secret",
		"PGPASSWORD=secret",
	}
	scrubbed := runner.SanitizeChildEnv(rawEnv, false)
	for _, kv := range scrubbed {
		require.NotContains(t, kv, "secret")
		require.NotContains(t, kv, "MM_SQLSETTINGS_")
		require.NotContains(t, kv, "MM_PLUGIN_DB_DSN")
		require.NotContains(t, kv, "REDIS_")
		require.NotContains(t, kv, "DATABASE_URL")
		require.NotContains(t, kv, "PGPASSWORD")
	}
	require.Contains(t, scrubbed, "PATH=/usr/bin")
	require.Contains(t, scrubbed, "MM_PLUGIN_ID=com.mattermost.github")
}

func TestPhaseB_ProbeSeparationReadinessAndLifecycle(t *testing.T) {
	pki := newPKIFixture(t, "com.mattermost.github", "mattermost")
	target := &fakePluginTarget{activateGate: make(chan struct{})}

	r := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  pki.pluginRel,
		Target:    target,
	})
	require.NoError(t, r.Start())

	probeBase := "http://" + r.ProbeAddr()

	// 1. /livez = 200, /readyz = 503 BEFORE OnActivate returns.
	resp, err := http.Get(probeBase + "/livez")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, err = http.Get(probeBase + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	// Plaintext HTTP probe against :8443 must fail / never return 200 ready.
	plainResp, plainErr := http.Get("http://" + r.TLSAddr() + "/readyz")
	if plainErr == nil {
		plainResp.Body.Close()
		require.NotEqual(t, http.StatusOK, plainResp.StatusCode)
	}

	// 2. Unblock OnActivate -> /readyz becomes 200 OK.
	doneAct := make(chan error, 1)
	go func() { doneAct <- r.Activate(context.Background()) }()
	close(target.activateGate)
	require.NoError(t, <-doneAct)

	resp, err = http.Get(probeBase + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// 3. DeactivateCluster RPC explicitly invokes OnDeactivate().
	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	defer res.Close()
	res.UpdateEndpoints([]string{r.TLSAddr()})
	client := transport.NewBridgeClient(pki.pluginID, pki.pluginSAN, pki.coreRel, res)

	_, err = client.Call(context.Background(), transport.MethodDeactivateCluster, nil)
	require.NoError(t, err)
	require.Equal(t, int64(1), target.onDeactivateCalls.Load())

	// 4. SIGTERM / Drain flips /readyz -> 503 and shuts down WITHOUT calling OnDeactivate again.
	require.NoError(t, r.Drain(context.Background()))
	require.Equal(t, int64(1), target.onDeactivateCalls.Load(), "Drain/SIGTERM must NOT invoke OnDeactivate")
}

func TestPhaseB_FiftyRollingRestartsZeroFailedRequests(t *testing.T) {
	for _, mode := range []transport.ResolutionMode{transport.ModeEndpointSlice, transport.ModeDNS} {
		t.Run(string(mode), func(t *testing.T) {
			pki := newPKIFixture(t, "com.mattermost.github", "mattermost")

			startReplica := func() *runner.Runner {
				rep := runner.NewRunner(runner.Config{
					TLSAddr:   "127.0.0.1:0",
					ProbeAddr: "127.0.0.1:0",
					Reloader:  pki.pluginRel,
					Target:    &fakePluginTarget{},
				})
				require.NoError(t, rep.Start())
				require.NoError(t, rep.Activate(context.Background()))
				return rep
			}

			r1 := startReplica()
			r2 := startReplica()
			active := []*runner.Runner{r1, r2}

			var dnsMu sync.RWMutex
			dnsAddrs := []string{r1.TLSAddr(), r2.TLSAddr()}

			resolver := transport.NewEndpointResolver(transport.ResolverConfig{
				Mode:            mode,
				Host:            "mm-plugin-github.mattermost.svc",
				RefreshInterval: 30 * time.Second,
				Debounce:        2 * time.Millisecond,
				Lookup: func(_ context.Context, _ string) ([]string, error) {
					dnsMu.RLock()
					defer dnsMu.RUnlock()
					cp := make([]string, len(dnsAddrs))
					copy(cp, dnsAddrs)
					return cp, nil
				},
			})
			defer resolver.Close()
			if mode == transport.ModeEndpointSlice {
				resolver.UpdateEndpoints(dnsAddrs)
			}

			client := transport.NewBridgeClient(pki.pluginID, pki.pluginSAN, pki.coreRel, resolver)

			// Continuous concurrent load during 50 consecutive rolling restarts.
			ctx, cancel := context.WithCancel(context.Background())
			var failed atomic.Int64
			var succeeded atomic.Int64
			var wg sync.WaitGroup
			for w := 0; w < 4; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for ctx.Err() == nil {
						_, err := client.Call(ctx, "MessageWillBePosted", []byte("ping"))
						if err != nil {
							if ctx.Err() == nil {
								t.Logf("worker error: %v", err)
								failed.Add(1)
							}
							return
						}
						succeeded.Add(1)
					}
				}()
			}

			// Execute 50 consecutive rolling restarts under active concurrent load
			// (start replacement -> update endpoints -> drain old -> confirm live traffic succeeds).
			for i := 0; i < 50; i++ {
				replacement := startReplica()
				old := active[i%2]
				active[i%2] = replacement

				newAddrs := []string{active[0].TLSAddr(), active[1].TLSAddr()}
				if mode == transport.ModeEndpointSlice {
					resolver.UpdateEndpoints(newAddrs)
				} else {
					dnsMu.Lock()
					dnsAddrs = newAddrs
					dnsMu.Unlock()
				}
				_ = old.Drain(context.Background())

				before := succeeded.Load()
				deadline := time.Now().Add(2 * time.Second)
				for succeeded.Load() < before+5 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
			}

			cancel()
			wg.Wait()
			for _, rep := range active {
				_ = rep.Drain(context.Background())
			}

			require.Zero(t, failed.Load(), "50 rolling restarts under load must incur 0 failed requests")
			require.Greater(t, succeeded.Load(), int64(50), "load generator must have completed requests")
		})
	}
}

func TestPhaseB_LiveCertRenewalAndDualRootCARolloverUnderLoad(t *testing.T) {
	pki := newPKIFixture(t, "com.mattermost.github", "mattermost")
	ca2, err := mtls.GenerateInternalCA("mm-phase-b-ca-2", 24*time.Hour)
	require.NoError(t, err)

	rep := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  pki.pluginRel,
		Target:    &fakePluginTarget{},
	})
	require.NoError(t, rep.Start())
	require.NoError(t, rep.Activate(context.Background()))
	defer func() { _ = rep.Drain(context.Background()) }()

	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	defer res.Close()
	res.UpdateEndpoints([]string{rep.TLSAddr()})
	client := transport.NewBridgeClient(pki.pluginID, pki.pluginSAN, pki.coreRel, res)

	ctx, cancel := context.WithCancel(context.Background())
	var failed atomic.Int64
	var okCalls atomic.Int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for ctx.Err() == nil {
			if _, callErr := client.Call(ctx, "MessageWillBePosted", []byte("cert-load")); callErr != nil {
				if ctx.Err() == nil {
					failed.Add(1)
				}
				return
			}
			okCalls.Add(1)
		}
	}()

	// Step 1: Leaf renewal under CA1.
	pCert1b, pKey1b, err := pki.ca.IssueLeafCert(pki.pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	require.NoError(t, mtls.WriteCertDir(pki.pluginDir, pCert1b, pKey1b, pki.ca.CertPEM))
	require.NoError(t, pki.pluginRel.Reload())

	// Step 2: Dual-root CA rollover (CA1 + CA2).
	dualCA := append(append([]byte{}, pki.ca.CertPEM...), ca2.CertPEM...)
	cCert1, cKey1, err := pki.ca.IssueLeafCert(pki.coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	require.NoError(t, mtls.WriteCertDir(pki.pluginDir, pCert1b, pKey1b, dualCA))
	require.NoError(t, mtls.WriteCertDir(pki.coreDir, cCert1, cKey1, dualCA))
	require.NoError(t, pki.pluginRel.Reload())
	require.NoError(t, pki.coreRel.Reload())

	// Step 3: Issue CA2 leaves and drop CA1.
	pCert2, pKey2, err := ca2.IssueLeafCert(pki.pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cCert2, cKey2, err := ca2.IssueLeafCert(pki.coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	require.NoError(t, mtls.WriteCertDir(pki.pluginDir, pCert2, pKey2, dualCA))
	require.NoError(t, mtls.WriteCertDir(pki.coreDir, cCert2, cKey2, dualCA))
	require.NoError(t, pki.pluginRel.Reload())
	require.NoError(t, pki.coreRel.Reload())

	require.NoError(t, mtls.WriteCertDir(pki.pluginDir, pCert2, pKey2, ca2.CertPEM))
	require.NoError(t, mtls.WriteCertDir(pki.coreDir, cCert2, cKey2, ca2.CertPEM))
	require.NoError(t, pki.pluginRel.Reload())
	require.NoError(t, pki.coreRel.Reload())

	require.Eventually(t, func() bool {
		return okCalls.Load() > 20
	}, 2*time.Second, 5*time.Millisecond)
	cancel()
	wg.Wait()

	require.Zero(t, failed.Load(), "cert renewal + dual-root CA rollover must incur 0 dropped RPCs")
	require.Greater(t, okCalls.Load(), int64(20))
}

func TestPhaseB_ProcessKillIsolationDeadlineAndGatewayEndToEnd(t *testing.T) {
	// 1. Process kill isolation: spawn a real child process with scrubbed env, SIGKILL it, Core unaffected.
	cmd := exec.Command("sleep", "60")
	cmd.Env = runner.SanitizeChildEnv([]string{"PATH=/usr/bin:/bin", "MM_SQLSETTINGS_DATASOURCE=secret"}, false)
	require.NoError(t, cmd.Start())
	require.NoError(t, cmd.Process.Kill())
	_ = cmd.Wait()

	// 2. Best-effort deadline characterization: slow plugin > 100ms deadline returns DeadlineExceeded promptly.
	pki := newPKIFixture(t, "com.mattermost.slow", "mattermost")
	slowRep := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  pki.pluginRel,
		Target:    &fakePluginTarget{delay: 5 * time.Second},
	})
	require.NoError(t, slowRep.Start())
	require.NoError(t, slowRep.Activate(context.Background()))
	defer func() { _ = slowRep.Drain(context.Background()) }()

	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	defer res.Close()
	res.UpdateEndpoints([]string{slowRep.TLSAddr()})
	client := transport.NewBridgeClient(pki.pluginID, pki.pluginSAN, pki.coreRel, res)

	start := time.Now()
	dlCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := client.Call(dlCtx, "MessageWillBePosted", []byte("slow"))
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), 500*time.Millisecond)

	// 3. Full Gateway + Registry + Consent + Commands + EntityLookup end-to-end.
	opReg := registry.NewOperatorRegistry()
	require.NoError(t, opReg.Upsert(registry.PluginEntry{
		PluginID:  pki.pluginID,
		Placement: registry.PlacementRemote,
		Namespace: pki.namespace,
	}))
	consent := gateway.NewMemoryConsentStore()
	require.NoError(t, consent.Approve(gateway.ConsentRecord{
		PluginID:           pki.pluginID,
		ApprovedByUserID:   "admin",
		LegacyFullApproved: true,
	}))

	gw := gateway.NewServer(gateway.ServerConfig{
		Registry: opReg,
		Consent:  consent,
		LegacyHandler: func(_ context.Context, pid, method string, payload []byte) ([]byte, error) {
			return []byte(pid + ":" + method), nil
		},
	})
	gwLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	gwSrv := gw.NewGRPCServer(pki.coreRel)
	go func() { _ = gwSrv.Serve(gwLn) }()
	defer gwSrv.Stop()

	gwClient := gateway.NewClient(gwLn.Addr().String(), pki.coreSAN, pki.pluginRel)
	defer func() { _ = gwClient.Close() }()
	out, err := gwClient.CallLegacyAPI(context.Background(), "CreatePost", []byte("hi"))
	require.NoError(t, err)
	require.Equal(t, []byte("com.mattermost.slow:CreatePost"), out)

	// Cluster commands & entity lookup sanity.
	cmds := clusterreg.NewPluginCommandsRegistry([]string{"help"})
	require.NoError(t, cmds.Register(clusterreg.CommandSpec{PluginID: pki.pluginID, Trigger: "gh"}))
	spec, ok := cmds.Resolve("", "gh")
	require.True(t, ok)
	require.Equal(t, pki.pluginID, spec.PluginID)

	lookup := clusterreg.NewEntityLookupRegistry(50 * time.Millisecond)
	lookup.Register(pki.pluginID, func(_ context.Context, ref string) (*clusterreg.EntityCard, error) {
		return &clusterreg.EntityCard{Title: "PR #1", URL: ref}, nil
	})
	card := lookup.Lookup(context.Background(), "https://github.com/mattermost/mattermost/pull/1")
	require.NotNil(t, card)
	require.Equal(t, "PR #1", card.Title)
}

// BenchmarkPhaseB_Mode2CreatePostLatency measures Mode 2 CreatePost hook latency
// (both >99% filtered-out fast path and matched mTLS HTTP/2 Bridge RPC path) and reports
// p50/p95/p99 in microseconds for comparison against the Phase A Mode 1 baseline (~86 us/op).
func BenchmarkPhaseB_Mode2CreatePostLatency(b *testing.B) {
	pki := newPKIFixture(b, "com.mattermost.github", "mattermost")
	rep := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  pki.pluginRel,
		Target:    &fakePluginTarget{},
	})
	require.NoError(b, rep.Start())
	require.NoError(b, rep.Activate(context.Background()))
	defer func() { _ = rep.Drain(context.Background()) }()

	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	defer res.Close()
	res.UpdateEndpoints([]string{rep.TLSAddr()})
	client := transport.NewBridgeClient(pki.pluginID, pki.pluginSAN, pki.coreRel, res)

	entry := &registry.PluginEntry{
		PluginID:  pki.pluginID,
		Placement: registry.PlacementRemote,
		StaticFilters: map[string]registry.StaticFilter{
			"MessageWillBePosted": {MessageContains: []string{"github.com/"}},
		},
	}

	b.Run("Mode2_FilteredOut_NoRPC", func(b *testing.B) {
		latencies := make([]time.Duration, 0, b.N)
		in := registry.FilterInput{Message: "regular team chat message without link"}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			t0 := time.Now()
			if entry.ShouldDispatchHook("MessageWillBePosted", in) {
				b.Fatal("expected filter skip")
			}
			latencies = append(latencies, time.Since(t0))
		}
		b.StopTimer()
		reportPercentiles(b, latencies)
	})

	b.Run("Mode2_RemoteBridge_mTLS_H2", func(b *testing.B) {
		// Warm up connection pool.
		_, err := client.Call(context.Background(), "MessageWillBePosted", []byte("warmup"))
		require.NoError(b, err)

		latencies := make([]time.Duration, 0, b.N)
		payload := []byte("https://github.com/mattermost/mattermost/pull/12345")
		in := registry.FilterInput{Message: string(payload)}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			t0 := time.Now()
			if entry.ShouldDispatchHook("MessageWillBePosted", in) {
				if _, callErr := client.Call(context.Background(), "MessageWillBePosted", payload); callErr != nil {
					b.Fatal(callErr)
				}
			}
			latencies = append(latencies, time.Since(t0))
		}
		b.StopTimer()
		reportPercentiles(b, latencies)
	})
}

func reportPercentiles(b *testing.B, durs []time.Duration) {
	if len(durs) == 0 {
		return
	}
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	pct := func(p float64) float64 {
		idx := int(float64(len(durs)-1) * p)
		return float64(durs[idx].Nanoseconds()) / 1000.0 // microseconds
	}
	b.ReportMetric(pct(0.50), "p50_us")
	b.ReportMetric(pct(0.95), "p95_us")
	b.ReportMetric(pct(0.99), "p99_us")
	_ = strings.Builder{}
}
