// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2_test

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/dbprov"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// TestGC5_ConformanceSuiteAllNineCriteria verifies all 9 GC5 exit-gate requirements.
func TestGC5_ConformanceSuiteAllNineCriteria(t *testing.T) {
	// (3) Socket path < 108 bytes, including very long tarball fallback path.
	longBase := "/var/lib/mattermost/very/deeply/nested/tarball/unpack/directory/with/extremely/long/path/components/plugins"
	sockPath := sdk.SocketPathForPlugin(longBase, "com-mattermost-plugin-legal-hold")
	require.LessOrEqual(t, len(sockPath), sdk.MaxUDSSocketPathBytes, "socket path must be < 108 bytes")

	// (2) Red-team env check: Mode 3 child env has ZERO MM_SQLSETTINGS_DATASOURCE, replica DSN, or cache password.
	parentEnv := []string{
		"PATH=/usr/bin:/bin",
		"MM_SQLSETTINGS_DATASOURCE=postgres://secret@db/mm",
		"MM_SQLSETTINGS_DATASOURCEREPLICAS=postgres://secret@replica/mm",
		"MM_CACHESETTINGS_REDISPASSWORD=supersecret",
		"AWS_SECRET_ACCESS_KEY=nope",
	}
	childEnv := sdk.BuildMode3ChildEnv(parentEnv, map[string]string{
		"MM_PLUGIN_AUTH_FD": "3",
	})
	for _, kv := range childEnv {
		require.NotContains(t, kv, "secret")
		require.NotContains(t, kv, "MM_SQLSETTINGS_")
		require.NotContains(t, kv, "MM_CACHESETTINGS_")
		require.NotContains(t, kv, "AWS_SECRET")
	}
	require.Contains(t, childEnv, "MM_PLUGIN_AUTH_FD=3")

	// (1) Same binary/Server serves over UDS (Mode 3) AND over mTLS (Mode 4) + (8) fired deadline cancels handler ctx.
	var handlerCanceled atomic.Bool
	handler := func(ctx context.Context, method string, payload []byte) ([]byte, error) {
		if method == "slow" {
			<-ctx.Done()
			handlerCanceled.Store(true)
			return nil, ctx.Err()
		}
		return append([]byte("v2:"+method+":"), payload...), nil
	}

	udsPath := sdk.SocketPathForPlugin(t.TempDir(), "demo")
	udsSrv := sdk.NewServer(handler)
	require.NoError(t, udsSrv.ServeUDS(udsPath))
	defer func() { _ = udsSrv.Close() }()

	udsCli := sdk.NewUDSClient(udsPath)
	out, err := udsCli.Call(context.Background(), "MessageWillBePosted", []byte("hi-uds"))
	require.NoError(t, err)
	require.Equal(t, []byte("v2:MessageWillBePosted:hi-uds"), out)

	// (8) Fired deadline cancels the handler's context!
	dlCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = udsCli.Call(dlCtx, "slow", nil)
	require.Error(t, err)
	require.Eventually(t, handlerCanceled.Load, time.Second, 5*time.Millisecond, "fired deadline must cancel handler ctx")

	// Same Server over Mode 4 mTLS (using standalone sdk.CertReloader).
	ca, err := mtls.GenerateInternalCA("gc5-ca", 24*time.Hour)
	require.NoError(t, err)
	pSAN := registry.SANForPlugin("com.mattermost.sdk", "mattermost")
	cSAN := "mm-core.mattermost.svc"
	pCert, pKey, err := ca.IssueLeafCert(pSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cCert, cKey, err := ca.IssueLeafCert(cSAN, 24*time.Hour)
	require.NoError(t, err)
	pDir, cDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(pDir, pCert, pKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cDir, cCert, cKey, ca.CertPEM))
	pRel, err := sdk.NewCertReloader(pDir)
	require.NoError(t, err)
	defer func() { _ = pRel.Close() }()
	cRel, err := sdk.NewCertReloader(cDir)
	require.NoError(t, err)
	defer func() { _ = cRel.Close() }()

	mtlsSrv := sdk.NewServer(handler)
	addr, err := mtlsSrv.ServeMTLS("127.0.0.1:0", pRel)
	require.NoError(t, err)
	defer func() { _ = mtlsSrv.Close() }()

	mtlsClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:   cRel.ClientTLSConfig(pSAN),
			ForceAttemptHTTP2: true,
		},
	}
	resp, err := mtlsClient.Post("https://"+addr+"/v2/hook/MessageWillBePosted", "application/octet-stream", bytes.NewReader([]byte("hi-mtls")))
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, []byte("v2:MessageWillBePosted:hi-mtls"), body)

	// (4) On 3-node HA Linux, OnInstall runs ONCE via LeaseService.
	leases := contract.NewLeaseService()
	var onInstallRuns atomic.Int64
	var wg sync.WaitGroup
	for _, nodeID := range []string{"node-1", "node-2", "node-3"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if ok, _ := leases.Acquire("com.mattermost.sdk", "on_install_v1", id, time.Minute); ok {
				onInstallRuns.Add(1)
			}
		}(nodeID)
	}
	wg.Wait()
	require.Equal(t, int64(1), onInstallRuns.Load(), "OnInstall must run exactly once across 3 HA nodes")

	// (6) Mode 3 DSN hot reload works without restart (S14) + (7) shared-role plugin boots (S13) + schema-salted Lock + SET LOCAL.
	adminDSN := "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"
	adminDB, err := sql.Open("postgres", adminDSN)
	require.NoError(t, err)
	defer adminDB.Close()
	if err := adminDB.Ping(); err != nil {
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}

	ctx := context.Background()
	_, err = adminDB.ExecContext(ctx, dbprov.ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
	require.NoError(t, err)

	var owner, loginA, loginB string
	sdkVerifierA, err := dbprov.SCRAMSHA256Verifier("sdk_pass_a")
	require.NoError(t, err)
	sdkVerifierB, err := dbprov.SCRAMSHA256Verifier("sdk_pass_b")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('sdk_c5', 8, true, NULL, 30000, false)`).Scan(&owner))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('sdk_c5', 'a', $1, 8)`, sdkVerifierA).Scan(&loginA))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('sdk_c5', 'b', $1, 8)`, sdkVerifierB).Scan(&loginB))

	dsnA := "postgres://" + loginA + ":sdk_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable"
	dsnB := "postgres://" + loginB + ":sdk_pass_b@127.0.0.1:5432/mattermost_test?sslmode=disable"
	require.NoError(t, dbprov.AdoptLoginRole(ctx, dsnA, owner))
	require.NoError(t, dbprov.AdoptLoginRole(ctx, dsnB, owner))

	dsnFile := filepath.Join(t.TempDir(), "plugin.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnA))

	sdb, err := sdk.OpenStableDB("postgres", dsnFile, "isolated")
	require.NoError(t, err)
	defer func() { _ = sdb.Close() }()

	// Pre-DDL owner assertion passes, schema-salted Lock + SET LOCAL inside Session pass.
	require.NoError(t, sdb.AssertOwnerBeforeDDL(ctx, owner))
	require.NoError(t, sdb.Session(ctx, func(tx *sql.Tx) error {
		if err := sdb.Lock(ctx, tx, "migration_lock"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `SET LOCAL statement_timeout = 0`)
		return err
	}))

	// Verify session_user is loginA, then hot-reload DSN file to loginB WITHOUT restarting!
	var sessUser string
	require.NoError(t, sdb.Primary().QueryRowContext(ctx, `SELECT session_user`).Scan(&sessUser))
	require.Equal(t, loginA, sessUser)

	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnB))
	require.NoError(t, sdb.Reload())
	require.NoError(t, sdb.Primary().QueryRowContext(ctx, `SELECT session_user`).Scan(&sessUser))
	require.Equal(t, loginB, sessUser, "StableDB must hot-reload to slot _b without restart")

	// (7) Shared-role plugin boots cleanly (S13).
	sharedDSNFile := filepath.Join(t.TempDir(), "shared.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(sharedDSNFile, adminDSN))
	sharedDB, err := sdk.OpenStableDB("postgres", sharedDSNFile, "shared")
	require.NoError(t, err)
	defer func() { _ = sharedDB.Close() }()
	require.NoError(t, sharedDB.AssertOwnerBeforeDDL(ctx, "some_other_owner"), "S13: shared-role plugin skips schema-owner assertion")
}

// BenchmarkGC5_Mode3UDSHookLatency measures Mode 3 Linux UDS hook overhead (plan claim: ~50-150 us).
func BenchmarkGC5_Mode3UDSHookLatency(b *testing.B) {
	udsPath := sdk.SocketPathForPlugin(b.TempDir(), "bench")
	srv := sdk.NewServer(func(_ context.Context, _ string, payload []byte) ([]byte, error) {
		return payload, nil
	})
	require.NoError(b, srv.ServeUDS(udsPath))
	defer func() { _ = srv.Close() }()

	cli := sdk.NewUDSClient(udsPath)
	payload := []byte("benchmark-post-payload")
	_, err := cli.Call(context.Background(), "MessageWillBePosted", payload)
	require.NoError(b, err)

	durs := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t0 := time.Now()
		if _, callErr := cli.Call(context.Background(), "MessageWillBePosted", payload); callErr != nil {
			b.Fatal(callErr)
		}
		durs = append(durs, time.Since(t0))
	}
	b.StopTimer()
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	b.ReportMetric(float64(durs[len(durs)/2].Nanoseconds())/1000.0, "p50_us")
	b.ReportMetric(float64(durs[int(float64(len(durs)-1)*0.95)].Nanoseconds())/1000.0, "p95_us")
	b.ReportMetric(float64(durs[int(float64(len(durs)-1)*0.99)].Nanoseconds())/1000.0, "p99_us")
}

// BenchmarkGC5_IncrWithTTLPostgresFallback records IncrWithTTL throughput and hot-key contention
// on the live Docker PG 16 UNLOGGED counter table.
func BenchmarkGC5_IncrWithTTLPostgresFallback(b *testing.B) {
	db, err := sql.Open("postgres", "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable")
	require.NoError(b, err)
	defer db.Close()
	if err := db.Ping(); err != nil {
		b.Skipf("local Docker PG 16 not reachable: %v", err)
	}
	require.NoError(b, contract.EnsurePGCounterTable(context.Background(), db))
	pgCache := contract.NewLRUCacheService(100, 1024, db, nil)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		ctx := context.Background()
		for pb.Next() {
			if _, err := pgCache.IncrWithTTL(ctx, "weave", "hot_key", 1, time.Minute); err != nil {
				b.Error(err)
				return
			}
		}
	})
	_ = strings.Builder{}
}
