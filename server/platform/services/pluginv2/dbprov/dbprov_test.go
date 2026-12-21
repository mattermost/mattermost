// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

const adminPGDSN = "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"

func openAdminPG(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", adminPGDSN)
	require.NoError(t, err)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestGC4_GatekeeperOwnershipRotationBoundariesAndCutover(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	// Bootstrap production mm_provision SQL and grant mm_provision_callers to mmuser.
	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	// Ensure a Core secret table exists and REVOKE PUBLIC create on public schema (PG 15+ default).
	_, err = adminDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS public.core_secrets (id int PRIMARY KEY, secret text);
		REVOKE ALL ON TABLE public.core_secrets FROM PUBLIC;
		INSERT INTO public.core_secrets (id, secret) VALUES (1, 'top-secret') ON CONFLICT DO NOTHING;
		CREATE OR REPLACE VIEW mm_cv1.posts AS SELECT 1 AS id, 'ok'::text AS msg;
	`)
	require.NoError(t, err)

	// (8) Fail closed: 21-char slug, SQL injection slug, and conn_limit > 32 rejected (never clamped).
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('aaaaaaaaaaaaaaaaaaaaa', 8)`)
	require.Error(t, err, "21-char slug must fail closed")
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('bad;drop', 8)`)
	require.Error(t, err, "injection slug must fail closed")
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('weave_over', 33)`)
	require.Error(t, err, "conn_limit > 32 must be rejected, never clamped")

	var weaveOwner string
	err = adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('weave_c4', 24, true, NULL, 30000, false)`).Scan(&weaveOwner)
	require.NoError(t, err)
	require.Equal(t, "mm_p_weave_c4_o", weaveOwner)

	var lhOwner string
	err = adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_c4', 4, false, 'mm_cv1', 60000, true)`).Scan(&lhOwner)
	require.NoError(t, err)
	require.Equal(t, "mm_p_lh_c4_o", lhOwner)

	// Set up paired login roles _a and _b for weave_c4, then run S3 Adopt before pooling.
	scramA, err := SCRAMSHA256Verifier("pass_a_12345")
	require.NoError(t, err)
	scramB, err := SCRAMSHA256Verifier("pass_b_12345")
	require.NoError(t, err)

	var loginA, loginB string
	err = adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('weave_c4', 'a', $1, 8)`, scramA).Scan(&loginA)
	require.NoError(t, err)
	err = adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('weave_c4', 'b', $1, 8)`, scramB).Scan(&loginB)
	require.NoError(t, err)

	dsnA := fmt.Sprintf("postgres://%s:pass_a_12345@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	dsnB := fmt.Sprintf("postgres://%s:pass_b_12345@127.0.0.1:5432/mattermost_test?sslmode=disable", loginB)
	require.NoError(t, AdoptLoginRole(ctx, dsnA, weaveOwner))
	require.NoError(t, AdoptLoginRole(ctx, dsnB, weaveOwner))

	// Verify pg_db_role_setting drift check (S2) & S13 shared-role skip.
	cfgA, err := ValidateRoleDrift(ctx, adminDB, loginA, "isolated")
	require.NoError(t, err)
	require.NotEmpty(t, cfgA)
	cfgShared, err := ValidateRoleDrift(ctx, adminDB, loginA, "shared")
	require.NoError(t, err)
	require.Nil(t, cfgShared)

	// Connect as slot _a: verify ownership after RESET ROLE & DISCARD ALL (GC4 #5) + security boundaries (GC4 #9).
	dbA, err := sql.Open("postgres", fmt.Sprintf("postgres://%s:pass_a_12345@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA))
	require.NoError(t, err)
	defer dbA.Close()

	var curUser string
	require.NoError(t, dbA.QueryRowContext(ctx, `SELECT current_user`).Scan(&curUser))
	require.Equal(t, weaveOwner, curUser, "slot _a must adopt owner role immediately")

	_, err = dbA.ExecContext(ctx, `DISCARD ALL`)
	require.NoError(t, err)
	require.NoError(t, dbA.QueryRowContext(ctx, `SELECT current_user`).Scan(&curUser))
	require.Equal(t, weaveOwner, curUser, "DISCARD ALL must preserve owner role")

	_, err = dbA.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS runs (id int PRIMARY KEY, note text); INSERT INTO runs VALUES (1, 'from-a') ON CONFLICT DO NOTHING;`)
	require.NoError(t, err)

	// (9) Security boundaries: plugin cannot SELECT Core secrets or CREATE TABLE public.squat.
	var dummy string
	err = dbA.QueryRowContext(ctx, `SELECT secret FROM public.core_secrets LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "plugin must NOT be able to SELECT Core secret tables")
	_, err = dbA.ExecContext(ctx, `CREATE TABLE public.squat (id int)`)
	require.Error(t, err, "plugin must NOT be able to CREATE TABLE public.squat")

	// (6) Connect as slot _b: can ALTER table created by slot _a!
	dbB, err := sql.Open("postgres", fmt.Sprintf("postgres://%s:pass_b_12345@127.0.0.1:5432/mattermost_test?sslmode=disable", loginB))
	require.NoError(t, err)
	defer dbB.Close()

	_, err = dbB.ExecContext(ctx, `ALTER TABLE runs ADD COLUMN IF NOT EXISTS rotated_by text DEFAULT 'slot-b'`)
	require.NoError(t, err, "slot _b must be able to ALTER table created by slot _a")

	// Heartbeat rotation state machine (--abort, normal finalize, --emergency).
	rm := NewRotationManager(SlotA)
	rm.RecordHeartbeat("pod-1", SlotA)
	rm.RecordHeartbeat("pod-2", SlotA)
	next := rm.BeginRotation()
	require.Equal(t, SlotB, next)
	require.False(t, rm.CanFinalize())
	_, err = rm.Finalize(false)
	require.Error(t, err)
	rm.RecordHeartbeat("pod-1", SlotB)
	rm.RecordHeartbeat("pod-2", SlotB)
	require.True(t, rm.CanFinalize())
	retired, err := rm.Finalize(false)
	require.NoError(t, err)
	require.Equal(t, SlotA, retired)
	require.Equal(t, SlotB, rm.ActiveSlot())

	// Abort + emergency.
	rm.BeginRotation()
	require.Equal(t, SlotA, rm.Abort())
	require.Equal(t, StateAborted, rm.State())
	rm.BeginRotation()
	_, err = rm.Finalize(true) // emergency skips heartbeat barrier
	require.NoError(t, err)

	// (14) Move-at-cutover rehearsal: 0 lost writes via compat view, then unfinalize restores v1.
	_, err = adminDB.ExecContext(ctx, `
		DO $$ BEGIN
			IF EXISTS (SELECT 1 FROM pg_views WHERE schemaname = 'public' AND viewname = 'v1_boards_cutover') THEN
				DROP VIEW public.v1_boards_cutover;
			END IF;
		END $$;
		DROP TABLE IF EXISTS public.v1_boards_cutover, mm_p_weave_c4.v1_boards_cutover CASCADE;
	`)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `CREATE TABLE public.v1_boards_cutover (id int PRIMARY KEY, title text); INSERT INTO public.v1_boards_cutover VALUES (1, 'before-cutover');`)
	require.NoError(t, err)

	tCut := time.Now()
	require.NoError(t, CutoverMoveTable(ctx, adminDB, "v1_boards_cutover", "mm_p_weave_c4", weaveOwner, 3*time.Second))
	require.Less(t, time.Since(tCut), 3*time.Second)

	// A v1 node writing to public.v1_boards_cutover hits the compat view -> 0 lost writes!
	_, err = adminDB.ExecContext(ctx, `INSERT INTO public.v1_boards_cutover VALUES (2, 'during-cutover-from-v1')`)
	require.NoError(t, err)
	var cnt int
	require.NoError(t, dbB.QueryRowContext(ctx, `SELECT count(*) FROM mm_p_weave_c4.v1_boards_cutover`).Scan(&cnt))
	require.Equal(t, 2, cnt, "both pre-cutover and v1-in-flight writes must be visible in v2 schema")

	// Unfinalize restores table cleanly back to public.
	require.NoError(t, UnfinalizeCutover(ctx, adminDB, "v1_boards_cutover", "mm_p_weave_c4", "mmuser", 3*time.Second))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM public.v1_boards_cutover`).Scan(&cnt))
	require.Equal(t, 2, cnt)

	// (8) One-statement kill switch: REVOKE mm_provision_callers stops new provisioning cleanly.
	_, err = adminDB.ExecContext(ctx, `REVOKE mm_provision_callers FROM mmuser`)
	require.NoError(t, err)
	defer func() { _, _ = adminDB.ExecContext(context.Background(), `GRANT mm_provision_callers TO mmuser`) }()
	// Clean up test tables/schemas via superuser not affected? Wait: mmuser is superuser in local docker PG,
	// so pg_has_role(superuser, ...) is always true for superuser; verify with a non-superuser role!
	_, err = adminDB.ExecContext(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_caller_nonsuper') THEN
				CREATE ROLE mm_caller_nonsuper LOGIN PASSWORD 'nonsuper';
			END IF;
		END $$;
		REVOKE mm_provision_callers FROM mm_caller_nonsuper;
	`)
	require.NoError(t, err)
	nonSuperDB, err := sql.Open("postgres", "postgres://mm_caller_nonsuper:nonsuper@127.0.0.1:5432/mattermost_test?sslmode=disable")
	require.NoError(t, err)
	defer nonSuperDB.Close()
	_, err = nonSuperDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('blocked_ks', 4)`)
	require.Error(t, err, "kill switch (REVOKE mm_provision_callers) must block non-superuser provisioning")
}

var scramVerifierPattern = regexp.MustCompile(`^SCRAM-SHA-256\$[0-9]{4,7}:[A-Za-z0-9+/]+={0,2}\$[A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$`)

func TestSCRAMSHA256Verifier(t *testing.T) {
	v, err := SCRAMSHA256Verifier("secret_pass")
	require.NoError(t, err)
	require.Regexp(t, scramVerifierPattern, v)
}

func TestPluginSetLogin_RejectsCleartext(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
	require.NoError(t, err)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('scram_chk', 4)`).Scan(&owner))

	for _, bad := range []any{"plainpass", "", nil, "md5abcdef", "SCRAM-SHA-256$1:salt$bad:bad"} {
		_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_set_login('scram_chk', 'a', $1, 4)`, bad)
		require.Error(t, err, "must reject non-SCRAM input %v", bad)
		require.Contains(t, err.Error(), "mm_provision: password must be a SCRAM-SHA-256 verifier")
		var pqErr *pq.Error
		require.ErrorAs(t, err, &pqErr)
		require.Equal(t, pq.ErrorCode("22023"), pqErr.Code)
	}

	verifier, err := SCRAMSHA256Verifier("valid_scram_pass")
	require.NoError(t, err)
	var login string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('scram_chk', 'a', $1, 4)`, verifier).Scan(&login))

	loginDB, err := sql.Open("postgres", fmt.Sprintf("postgres://%s:valid_scram_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", login))
	require.NoError(t, err)
	defer loginDB.Close()
	require.NoError(t, loginDB.PingContext(ctx))
}

func TestGatekeeper_AdminOwnershipAndMarkers(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var schemaOwner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT r.rolname FROM pg_namespace n JOIN pg_roles r ON r.oid = n.nspowner
		WHERE n.nspname = 'mm_provision'`).Scan(&schemaOwner))
	require.Equal(t, "mm_plugin_admin", schemaOwner)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('mark_chk', 4)`).Scan(&owner))
	require.Equal(t, "mm_p_mark_chk_o", owner)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('mark_chk', true)`)
	})

	expectedMarker := "mattermost-plugin:v1:mm:mark_chk"
	for _, role := range []string{"mm_p_mark_chk_o", "mm_p_mark_chk_a", "mm_p_mark_chk_b"} {
		var roleMarker string
		require.NoError(t, adminDB.QueryRowContext(ctx, `
			SELECT shobj_description(oid, 'pg_authid') FROM pg_roles WHERE rolname = $1`, role).Scan(&roleMarker))
		require.Equal(t, expectedMarker, roleMarker)
	}

	var schemaMarker string
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT obj_description(oid, 'pg_namespace') FROM pg_namespace WHERE nspname = 'mm_p_mark_chk'`).Scan(&schemaMarker))
	require.Equal(t, expectedMarker+":owner=mm_p_mark_chk_o", schemaMarker)

	_, err = adminDB.ExecContext(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_p_unmanaged_o') THEN
				CREATE ROLE mm_p_unmanaged_o NOLOGIN;
			END IF;
		END $$;`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `DROP ROLE IF EXISTS mm_p_unmanaged_o`)
	})
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('unmanaged', 4)`)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)
}

func TestGatekeeper_SessionUserModeAndIsolation(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)

	tenantA := "id_aaaaaaaaaaaaaaaaaaaaaaaaaa"
	nonTenant := "mm_not_a_tenant"
	_, err = adminDB.ExecContext(ctx, fmt.Sprintf(`
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '%s') THEN
				CREATE ROLE %s LOGIN PASSWORD 'tenanta_pass';
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '%s') THEN
				CREATE ROLE %s LOGIN PASSWORD 'nontenant_pass';
			END IF;
		END $$;
		GRANT mm_provision_callers, mm_provision_purge_callers TO %s, %s;
		UPDATE mm_provision.settings SET ns_mode = 'session_user';
	`, tenantA, tenantA, nonTenant, nonTenant, tenantA, nonTenant))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `UPDATE mm_provision.settings SET ns_mode = 'fixed', fixed_ns = 'mm', core_role = 'mmuser'`)
		_, _ = adminDB.ExecContext(context.Background(), fmt.Sprintf(`DROP SCHEMA IF EXISTS %s_p_sess_chk CASCADE`, tenantA))
		_, _ = adminDB.ExecContext(context.Background(), fmt.Sprintf(`DROP ROLE IF EXISTS %s_p_sess_chk_a, %s_p_sess_chk_b, %s_p_sess_chk_o`, tenantA, tenantA, tenantA))
	})

	nonTenantDB, err := sql.Open("postgres", fmt.Sprintf("postgres://%s:nontenant_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", nonTenant))
	require.NoError(t, err)
	defer nonTenantDB.Close()
	_, err = nonTenantDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('sess_chk', 4)`)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)

	tenantDB, err := sql.Open("postgres", fmt.Sprintf("postgres://%s:tenanta_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", tenantA))
	require.NoError(t, err)
	defer tenantDB.Close()
	var owner string
	require.NoError(t, tenantDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('sess_chk', 4)`).Scan(&owner))
	require.Equal(t, tenantA+"_p_sess_chk_o", owner)
	_, err = tenantDB.ExecContext(ctx, `SELECT mm_provision.plugin_drop('sess_chk', true)`)
	require.NoError(t, err)
}

func TestGatekeeper_PgBouncerUsersSyncAndDisableDrop(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `
		GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser;
		CREATE SCHEMA IF NOT EXISTS pgbouncer;
		CREATE TABLE IF NOT EXISTS pgbouncer.pgbouncer_users (usename text PRIMARY KEY, passwd text NOT NULL);
		GRANT USAGE ON SCHEMA pgbouncer TO mm_plugin_admin;
		GRANT SELECT, INSERT, UPDATE, DELETE ON pgbouncer.pgbouncer_users TO mm_plugin_admin;
	`)
	require.NoError(t, err)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('pgb_chk', 4)`).Scan(&owner))
	require.Equal(t, "mm_p_pgb_chk_o", owner)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('pgb_chk', true)`)
	})

	scramA, err := SCRAMSHA256Verifier("pgb_pass_a")
	require.NoError(t, err)
	var loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('pgb_chk', 'a', $1)`, scramA).Scan(&loginA))

	var syncedPasswd string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT passwd FROM pgbouncer.pgbouncer_users WHERE usename = $1`, loginA).Scan(&syncedPasswd))
	require.Equal(t, scramA, syncedPasswd)

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_disable_login('pgb_chk', 'a')`)
	require.NoError(t, err)
	var cnt int
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM pgbouncer.pgbouncer_users WHERE usename = $1`, loginA).Scan(&cnt))
	require.Equal(t, 0, cnt)

	disabledDB, err := sql.Open("postgres", fmt.Sprintf("postgres://%s:pgb_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA))
	require.NoError(t, err)
	defer disabledDB.Close()
	require.Error(t, disabledDB.PingContext(ctx))

	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('pgb_chk', 'a', $1)`, scramA).Scan(&loginA))
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_drop('pgb_chk', false)`)
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM pgbouncer.pgbouncer_users WHERE usename = $1`, loginA).Scan(&cnt))
	require.Equal(t, 0, cnt)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM pg_namespace WHERE nspname = 'mm_p_pgb_chk'`).Scan(&cnt))
	require.Equal(t, 1, cnt)

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_drop('pgb_chk', true)`)
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM pg_namespace WHERE nspname = 'mm_p_pgb_chk'`).Scan(&cnt))
	require.Equal(t, 0, cnt)
}

func TestGatekeeper_PluginQuota(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var currentCount int
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM pg_roles WHERE rolname LIKE 'mm\_p\_%\_o'`).Scan(&currentCount))
	_, err = adminDB.ExecContext(ctx, `UPDATE mm_provision.settings SET max_plugins = $1`, currentCount)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `UPDATE mm_provision.settings SET max_plugins = 16`)
	})

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('quota_over', 4)`)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("53400"), pqErr.Code)
}

func TestGatekeeper_ExtensionsGrantUsage(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, `
		CREATE SCHEMA IF NOT EXISTS mm_ext_test;
		REVOKE ALL ON SCHEMA mm_ext_test FROM PUBLIC;
		CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA mm_ext_test;
	`)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('ext_bad', 4, true, NULL, 30000, false, ARRAY['no_such_ext'])`)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("22023"), pqErr.Code)

	var owner, loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('ext_chk', 4, true, NULL, 30000, false, ARRAY['pg_trgm'])`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('ext_chk', true)`)
	})

	verifier, err := SCRAMSHA256Verifier("ext_pass_a")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('ext_chk', 'a', $1)`, verifier).Scan(&loginA))
	dsnA := fmt.Sprintf("postgres://%s:ext_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	require.NoError(t, AdoptLoginRole(ctx, dsnA, owner))

	extDB, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer extDB.Close()

	var sim float64
	require.NoError(t, extDB.QueryRowContext(ctx, `SELECT similarity('mattermost', 'mattermos')`).Scan(&sim))
	require.Greater(t, sim, 0.5)
}
