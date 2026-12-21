// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cutover

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/dbprov"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const testPGDSN = "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"

// TestPhaseD_ThreeDrillsCompatViewFailClosedAndUnfinalize executes all three Phase D drills:
//   1. Compat-view drill (no empty shadow, lock_timeout <= 3s, 0 Core privileges via db doctor)
//   2. Live fail-closed cutover under active posting (0 false 503s, 0 unguarded window, mmctl --local recovery)
//   3. Unfinalize rollback drill (v1 sees all pre-cutover + v2-window writes, webapp bundle hash rolls back)
func TestPhaseD_ThreeDrillsCompatViewFailClosedAndUnfinalize(t *testing.T) {
	ctx := context.Background()
	leases := contract.NewLeaseService()
	assets := NewWebappAssetStore()
	orch := NewOrchestrator(leases, assets)

	pluginID := "com.mattermost.boards-drill"
	v1Hash := assets.UploadWebappBundle(pluginID, []byte("console.log('v1');"))
	require.NoError(t, assets.ActivateBundle(pluginID, v1Hash))

	// Connect to live Docker PG 16 for Drills 1 & 3.
	adminDB, err := sql.Open("postgres", testPGDSN)
	require.NoError(t, err)
	defer adminDB.Close()
	if err := adminDB.Ping(); err != nil {
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}

	_, err = adminDB.ExecContext(ctx, dbprov.ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
	require.NoError(t, err)

	var owner, loginA string
	drillVerifier, err := dbprov.SCRAMSHA256Verifier("drill_pass_a")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('drill_d', 8, true, NULL, 30000, false)`).Scan(&owner))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('drill_d', 'a', $1, 8)`, drillVerifier).Scan(&loginA))
	dsnA := fmt.Sprintf("postgres://%s:drill_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	require.NoError(t, dbprov.AdoptLoginRole(ctx, dsnA, owner))

	// Clean any prior run artifacts idempotently.
	_, err = adminDB.ExecContext(ctx, `
		DO $$ BEGIN
			IF EXISTS (SELECT 1 FROM pg_views WHERE schemaname = 'public' AND viewname = 'boards_drill_tbl') THEN
				DROP VIEW public.boards_drill_tbl;
			END IF;
		END $$;
		DROP TABLE IF EXISTS public.boards_drill_tbl, mm_p_drill_d.boards_drill_tbl CASCADE;
		CREATE TABLE public.boards_drill_tbl (id int PRIMARY KEY, note text);
		INSERT INTO public.boards_drill_tbl VALUES (1, 'v1-pre');
	`)
	require.NoError(t, err)

	// Drill 2 setup: fail-closed guarded channel under active concurrent posting during Mode 1 -> Mode 4 cutover.
	fstore := filters.NewFilterStore(100)
	_, err = fstore.RegisterChannelGuard(pluginID, []string{"ch-guarded"})
	require.NoError(t, err)
	disp := filters.NewSyncDispatcher(fstore, time.Second, 200*time.Millisecond)

	var remoteAlive atomic.Bool
	remoteAlive.Store(true)
	var guardedEvaluations atomic.Int64
	disp.RegisterInvoker(pluginID, filters.KindValidator, func(_ context.Context, _, p string) (string, string, error) {
		guardedEvaluations.Add(1)
		if orch.Placement(pluginID) == registry.PlacementRemote && !remoteAlive.Load() {
			return "", "", fmt.Errorf("all remote replicas killed")
		}
		return p, "", nil
	})

	postCtx, stopPosting := context.WithCancel(ctx)
	var falseErrors atomic.Int64
	var postedCount atomic.Int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for postCtx.Err() == nil {
			if _, dErr := disp.Dispatch(postCtx, filters.DispatchRequest{
				HookName: "MessageWillBePosted",
				Input:    registry.FilterInput{ChannelID: "ch-guarded"},
				Payload:  "guarded-msg",
			}); dErr != nil {
				if postCtx.Err() == nil {
					falseErrors.Add(1)
				}
				return
			}
			postedCount.Add(1)
		}
	}()

	// Execute live cutover (Mode 1 -> Mode 4 + move-at-cutover + webapp bundle flip).
	tCut := time.Now()
	require.NoError(t, orch.CutoverToRemote(ctx, CutoverRequest{
		PluginID:            pluginID,
		HolderID:            "core-node-1",
		TargetPlacement:     registry.PlacementRemote,
		WebappBundle:        []byte("console.log('v2');"),
		VerifyRemoteHealthy: func(_ context.Context) error { return nil },
		AdminDB:             adminDB,
		TableName:           "boards_drill_tbl",
		TargetSchema:        "mm_p_drill_d",
		OwnerRole:           owner,
		LockTimeout:         3 * time.Second,
	}))
	require.Less(t, time.Since(tCut), 3*time.Second)
	require.True(t, orch.ShouldSkipMode1Deactivate(pluginID))
	require.Equal(t, registry.PlacementRemote, orch.Placement(pluginID))
	require.NotEqual(t, v1Hash, assets.ActiveHash(pluginID))

	time.Sleep(15 * time.Millisecond)
	stopPosting()
	wg.Wait()
	require.Zero(t, falseErrors.Load(), "Drill 2: live fail-closed cutover must incur 0 false 503s")
	require.Greater(t, postedCount.Load(), int64(5))
	require.Equal(t, postedCount.Load(), guardedEvaluations.Load(), "Drill 2: 0 unguarded window during cutover")

	// Drill 1: v1 writes through compat view while v2 reads moved table; CREATE TABLE IF NOT EXISTS creates no empty shadow.
	_, err = adminDB.ExecContext(ctx, `INSERT INTO public.boards_drill_tbl VALUES (2, 'v1-through-compat-view')`)
	require.NoError(t, err)

	v2DB, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer v2DB.Close()
	_, err = v2DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS boards_drill_tbl (id int PRIMARY KEY, note text)`)
	require.NoError(t, err)
	_, err = v2DB.ExecContext(ctx, `INSERT INTO boards_drill_tbl VALUES (3, 'v2-during-window')`)
	require.NoError(t, err)

	var v2Count int
	require.NoError(t, v2DB.QueryRowContext(ctx, `SELECT count(*) FROM boards_drill_tbl`).Scan(&v2Count))
	require.Equal(t, 3, v2Count, "Drill 1: compat view & moved table must share all 3 rows with no shadow table")

	// mmctl plugin db doctor: 0 Core-table privileges on plugin role.
	violations, err := DoctorCheckCorePrivileges(ctx, adminDB, loginA)
	require.NoError(t, err)
	require.Empty(t, violations, "db doctor must report 0 Core-table privileges")

	// Drill 2b: kill all replicas -> fail-closed rejects, then mmctl --local suspends guard and restores posting!
	remoteAlive.Store(false)
	_, err = disp.Dispatch(ctx, filters.DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-guarded"},
		Payload:  "while-dead",
	})
	require.ErrorIs(t, err, filters.ErrFailClosedRejected)
	require.Equal(t, 1, fstore.SuspendClosedFiltersLocal(pluginID))
	_, err = disp.Dispatch(ctx, filters.DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-guarded"},
		Payload:  "after-mmctl-local",
	})
	require.NoError(t, err)

	// Drill 3: unfinalize rollback drill -> v1 sees all 3 rows (0 lost writes) & v1 webapp hash restored.
	require.NoError(t, orch.RollbackToMode1(ctx, RollbackRequest{
		PluginID:     pluginID,
		HolderID:     "core-node-1",
		AdminDB:      adminDB,
		TableName:    "boards_drill_tbl",
		TargetSchema: "mm_p_drill_d",
		RestoreOwner: "mmuser",
		LockTimeout:  3 * time.Second,
	}))
	require.Equal(t, registry.PlacementInProcess, orch.Placement(pluginID))
	require.Equal(t, v1Hash, assets.ActiveHash(pluginID))

	var v1AfterRollback int
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM public.boards_drill_tbl`).Scan(&v1AfterRollback))
	require.Equal(t, 3, v1AfterRollback, "Drill 3: v1 must see all pre-cutover and v2-window writes after unfinalize")
}
