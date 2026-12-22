// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/dbprov"
)

const adminPGDSN = "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"

// openAdminPG holds the lock that dbprov's tests also take, because the gatekeeper creates roles
// that all databases on the server share.
func openAdminPG(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", adminPGDSN)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	if err = db.Ping(); err != nil {
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}
	lock, err := db.Conn(context.Background())
	require.NoError(t, err)
	_, err = lock.ExecContext(context.Background(), `SELECT pg_advisory_lock(hashtext('mm_provision_tests'))`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = lock.ExecContext(context.Background(), `SELECT pg_advisory_unlock_all()`)
		_ = lock.Close()
	})
	return db
}

// TestStableDBDedupeAndPoolDrainUnderTightConnLimit verifies that rapid repeated fsnotify
// events with unchanged DSN content do not open new pools, and rapid paired-role rotations
// drain/close previous pools so tight role conn_limit never hits SQLSTATE 53300.
func TestStableDBDedupeAndPoolDrainUnderTightConnLimit(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()
	_, err := adminDB.ExecContext(ctx, dbprov.ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
	require.NoError(t, err)

	// Provision paired roles with a tight connection limit (4) to catch any leaked *sql.DB pool immediately.
	const tightConnLimit = 4
	var owner, loginA, loginB string
	leakVerifierA, err := dbprov.SCRAMSHA256Verifier("leak_pass_a")
	require.NoError(t, err)
	leakVerifierB, err := dbprov.SCRAMSHA256Verifier("leak_pass_b")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('sdk_leak_reg', $1, true, 30000, false)`, tightConnLimit).Scan(&owner))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('sdk_leak_reg', 'a', $1, $2)`, leakVerifierA, tightConnLimit).Scan(&loginA))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('sdk_leak_reg', 'b', $1, $2)`, leakVerifierB, tightConnLimit).Scan(&loginB))

	dsnA := "postgres://" + loginA + ":leak_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable"
	dsnB := "postgres://" + loginB + ":leak_pass_b@127.0.0.1:5432/mattermost_test?sslmode=disable"
	require.NoError(t, dbprov.AdoptLoginRole(ctx, dsnA, owner))
	require.NoError(t, dbprov.AdoptLoginRole(ctx, dsnB, owner))

	dir := t.TempDir()
	dsnFile := filepath.Join(dir, "plugin.dsn")
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnA))

	sdb, err := sdk.OpenStableDB("postgres", dsnFile, "isolated")
	require.NoError(t, err)
	defer func() { _ = sdb.Close() }()
	require.Equal(t, int64(1), sdb.ReloadCount())
	require.Equal(t, 4, sdb.Primary().Stats().MaxOpenConnections)

	// 1. Fire 25 rapid fsnotify events (identical rewrites, chmods, sibling temp files) -> 0 new reloads.
	for i := range 25 {
		require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnA))
		require.NoError(t, os.Chmod(dsnFile, 0600))
		noise := filepath.Join(dir, fmt.Sprintf("noise-%d.tmp", i))
		require.NoError(t, os.WriteFile(noise, []byte("ignore"), 0600))
		_ = os.Remove(noise)
		require.NoError(t, sdb.Reload())
	}
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, int64(1), sdb.ReloadCount(), "identical DSN fsnotify events must be deduplicated")

	// 2. Perform 16 rapid consecutive rotations (4x tightConnLimit) and verify zero 53300 errors.
	for i := range 16 {
		targetDSN, expectedUser := dsnB, loginB
		if i%2 == 1 {
			targetDSN, expectedUser = dsnA, loginA
		}
		require.NoError(t, sdk.WriteDSNFile0600(dsnFile, targetDSN))
		require.NoError(t, sdb.Reload())

		var gotUser string
		require.NoError(t, sdb.Primary().QueryRowContext(ctx, `SELECT session_user`).Scan(&gotUser))
		require.Equal(t, expectedUser, gotUser)
	}
	require.Equal(t, int64(17), sdb.ReloadCount(), "1 initial load + 16 distinct rotations")

	// 3. Transient reload failure surfaces via callback/LastReloadError and recovers on retry.
	errCh := make(chan error, 8)
	sdb.SetReloadErrorHandler(func(err error) {
		select {
		case errCh <- err:
		default:
		}
	})
	badDSN := "postgres://mm_no_such_role:x@127.0.0.1:5432/mattermost_test?sslmode=disable"
	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, badDSN))
	select {
	case gotErr := <-errCh:
		require.Error(t, gotErr)
	case <-time.After(2 * time.Second):
		require.Fail(t, "expected reload error callback on invalid DSN")
	}
	require.Error(t, sdb.LastReloadError())

	require.NoError(t, sdk.WriteDSNFile0600(dsnFile, dsnB))
	require.Eventually(t, func() bool {
		return sdb.LastReloadError() == nil
	}, 3*time.Second, 50*time.Millisecond)
}
