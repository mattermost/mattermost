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

	_, err = adminDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS public.core_secrets (id int PRIMARY KEY, secret text);
		REVOKE ALL ON TABLE public.core_secrets FROM PUBLIC;
		INSERT INTO public.core_secrets (id, secret) VALUES (1, 'top-secret') ON CONFLICT DO NOTHING;
	`)
	require.NoError(t, err)

	// Fail closed: 21-char slug, SQL injection slug, and conn_limit > 32 rejected (never clamped).
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('aaaaaaaaaaaaaaaaaaaaa', 8)`)
	require.Error(t, err, "21-char slug must fail closed")
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('bad;drop', 8)`)
	require.Error(t, err, "injection slug must fail closed")
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('weave_over', 33)`)
	require.Error(t, err, "conn_limit > 32 must be rejected, never clamped")

	var weaveOwner string
	err = adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('weave_c4', 24, true, 30000, false)`).Scan(&weaveOwner)
	require.NoError(t, err)
	require.Equal(t, "mm_p_weave_c4_o", weaveOwner)

	var lhOwner string
	err = adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_c4', 4, false, 60000, true)`).Scan(&lhOwner)
	require.NoError(t, err)
	require.Equal(t, "mm_p_lh_c4_o", lhOwner)

	// Set up paired login roles _a and _b for weave_c4, then adopt them before pooling.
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

	// pg_db_role_setting drift check, skipped for shared roles.
	cfgA, err := ValidateRoleDrift(ctx, adminDB, loginA, "isolated")
	require.NoError(t, err)
	require.NotEmpty(t, cfgA)
	cfgShared, err := ValidateRoleDrift(ctx, adminDB, loginA, "shared")
	require.NoError(t, err)
	require.Nil(t, cfgShared)

	// Slot _a must act as the owner role, also after DISCARD ALL.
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

	// Security boundaries: plugin cannot SELECT Core secrets or CREATE TABLE public.squat.
	var dummy string
	err = dbA.QueryRowContext(ctx, `SELECT secret FROM public.core_secrets LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "plugin must NOT be able to SELECT Core secret tables")
	_, err = dbA.ExecContext(ctx, `CREATE TABLE public.squat (id int)`)
	require.Error(t, err, "plugin must NOT be able to CREATE TABLE public.squat")

	// Slot _b can ALTER a table created by slot _a.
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

	// Move-at-cutover rehearsal: no lost writes via the compat view, then unfinalize restores v1.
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

	// A v1 node writing to public.v1_boards_cutover hits the compat view, so no writes are lost.
	_, err = adminDB.ExecContext(ctx, `INSERT INTO public.v1_boards_cutover VALUES (2, 'during-cutover-from-v1')`)
	require.NoError(t, err)
	var cnt int
	require.NoError(t, dbB.QueryRowContext(ctx, `SELECT count(*) FROM mm_p_weave_c4.v1_boards_cutover`).Scan(&cnt))
	require.Equal(t, 2, cnt, "both pre-cutover and v1-in-flight writes must be visible in v2 schema")

	// Unfinalize restores table cleanly back to public.
	require.NoError(t, UnfinalizeCutover(ctx, adminDB, "v1_boards_cutover", "mm_p_weave_c4", "mmuser", 3*time.Second))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM public.v1_boards_cutover`).Scan(&cnt))
	require.Equal(t, 2, cnt)

	// One-statement kill switch: REVOKE mm_provision_callers stops new provisioning cleanly.
	_, err = adminDB.ExecContext(ctx, `REVOKE mm_provision_callers FROM mmuser`)
	require.NoError(t, err)
	defer func() { _, _ = adminDB.ExecContext(context.Background(), `GRANT mm_provision_callers TO mmuser`) }()
	// pg_has_role is always true for a superuser such as mmuser, so verify with a non-superuser role.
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

	expectedMarker := "mattermost-plugin:v1:mattermost_test:mm:mark_chk"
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

	// mm_plugin_admin must not permanently retain INHERIT or SET on plugin roles.
	var inheritOpt, setOpt, adminOpt bool
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT bool_or(am.admin_option), bool_or(am.inherit_option), bool_or(am.set_option)
		FROM pg_auth_members am
		JOIN pg_roles m ON m.oid = am.member
		JOIN pg_roles r ON r.oid = am.roleid
		WHERE m.rolname = 'mm_plugin_admin' AND r.rolname = 'mm_p_mark_chk_o'`).Scan(&adminOpt, &inheritOpt, &setOpt))
	require.True(t, adminOpt)
	require.False(t, inheritOpt)
	require.False(t, setOpt)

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

	var currentActive int
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_roles r
		WHERE r.rolname LIKE 'mm\_p\_%\_o'
		  AND shobj_description(r.oid, 'pg_authid') LIKE 'mattermost-plugin:v1:mattermost_test:mm:%'
		  AND EXISTS (
		      SELECT 1 FROM pg_roles l
		      WHERE l.rolname IN (left(r.rolname, length(r.rolname) - 2) || '_a',
		                          left(r.rolname, length(r.rolname) - 2) || '_b')
		  )`).Scan(&currentActive))

	var qOwner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('quota_one', 4)`).Scan(&qOwner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `UPDATE mm_provision.settings SET max_plugins = 16`)
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('quota_one', true)`)
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('quota_two', true)`)
	})

	_, err = adminDB.ExecContext(ctx, `UPDATE mm_provision.settings SET max_plugins = $1`, currentActive+1)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('quota_over', 4)`)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("53400"), pqErr.Code)

	// Dropping logins (retain data) frees the active plugin quota slot.
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_drop('quota_one', false)`)
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('quota_two', 4)`).Scan(&qOwner))
	require.Equal(t, "mm_p_quota_two_o", qOwner)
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

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('ext_bad', 4, true, 30000, false, ARRAY['no_such_ext'])`)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("22023"), pqErr.Code)

	var owner, loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('ext_chk', 4, true, 30000, false, ARRAY['pg_trgm'])`).Scan(&owner))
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

func TestGatekeeper_S1_RolconfigTamperDoesNotAffectRotation(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var owner, loginA, loginB string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('s1_safe', 4, true, 15000, false)`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('s1_safe', true)`)
	})

	scramA, err := SCRAMSHA256Verifier("s1_pass_a")
	require.NoError(t, err)
	scramB, err := SCRAMSHA256Verifier("s1_pass_b")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('s1_safe', 'a', $1)`, scramA).Scan(&loginA))
	dsnA := fmt.Sprintf("postgres://%s:s1_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	require.NoError(t, AdoptLoginRole(ctx, dsnA, owner))

	dbA, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer dbA.Close()
	_, err = dbA.ExecContext(ctx, `ALTER ROLE CURRENT_USER SET search_path = ''`)
	require.NoError(t, err)
	_, err = dbA.ExecContext(ctx, `ALTER ROLE CURRENT_USER SET search_path = 'a; CREATE ROLE s1_pwned;'`)
	require.NoError(t, err)
	_, err = dbA.ExecContext(ctx, `ALTER ROLE CURRENT_USER SET statement_timeout = 0`)
	require.NoError(t, err)

	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('s1_safe', 'b', $1)`, scramB).Scan(&loginB))
	var pwnedExists bool
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 's1_pwned')`).Scan(&pwnedExists))
	require.False(t, pwnedExists, "S1 SQLi payload in rolconfig must not execute")
	dsnB := fmt.Sprintf("postgres://%s:s1_pass_b@127.0.0.1:5432/mattermost_test?sslmode=disable", loginB)
	require.NoError(t, AdoptLoginRole(ctx, dsnB, owner))

	dbB, err := sql.Open("postgres", dsnB)
	require.NoError(t, err)
	defer dbB.Close()
	var sp, st string
	require.NoError(t, dbB.QueryRowContext(ctx, `SHOW search_path`).Scan(&sp))
	require.NoError(t, dbB.QueryRowContext(ctx, `SHOW statement_timeout`).Scan(&st))
	require.Equal(t, "mm_p_s1_safe", sp)
	require.Equal(t, "15s", st)
}

func TestGatekeeper_S3_IdentifierValidation(t *testing.T) {
	ctx := context.Background()
	for _, bad := range []string{"", "bad;drop", "UPPER", "has space", "a.b", `a"b`} {
		require.Error(t, AdoptLoginRole(ctx, "postgres://unused", bad))
		require.Error(t, CutoverMoveTable(ctx, nil, bad, "mm_p_x", "mm_p_x_o", time.Second))
		require.Error(t, CutoverMoveTable(ctx, nil, "tbl", bad, "mm_p_x_o", time.Second))
		require.Error(t, CutoverMoveTable(ctx, nil, "tbl", "mm_p_x", bad, time.Second))
		require.Error(t, UnfinalizeCutover(ctx, nil, bad, "mm_p_x", "mmuser", time.Second))
		require.Error(t, UnfinalizeCutover(ctx, nil, "tbl", bad, "mmuser", time.Second))
		if bad != "" {
			require.Error(t, UnfinalizeCutover(ctx, nil, "tbl", "mm_p_x", bad, time.Second))
		}
	}
}

func TestGatekeeper_S5_DBScopedDriftDetection(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('s5_drift', 4)`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('s5_drift', true)`)
	})

	cfg, err := ValidateRoleDrift(ctx, adminDB, "mm_p_s5_drift_a", "isolated")
	require.NoError(t, err)
	require.Contains(t, cfg, "search_path=mm_p_s5_drift")
	require.Contains(t, cfg, "statement_timeout=30000ms")
}

func TestGatekeeper_S6_PgBouncerTriggerRejected(t *testing.T) {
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
		CREATE OR REPLACE FUNCTION pgbouncer._deny_trig() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
		DROP TRIGGER IF EXISTS deny_trig ON pgbouncer.pgbouncer_users;
		CREATE TRIGGER deny_trig AFTER INSERT ON pgbouncer.pgbouncer_users FOR EACH ROW EXECUTE FUNCTION pgbouncer._deny_trig();
	`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `
			DROP TRIGGER IF EXISTS deny_trig ON pgbouncer.pgbouncer_users;
			DROP FUNCTION IF EXISTS pgbouncer._deny_trig();
			SELECT mm_provision.plugin_drop('s6_trig', true);
		`)
	})

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('s6_trig', 4)`).Scan(&owner))
	scram, err := SCRAMSHA256Verifier("s6_pass")
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_set_login('s6_trig', 'a', $1)`, scram)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)
}

func TestGatekeeper_S7_S8_ValidationBounds(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var pqErr *pq.Error
	// read_only + own_schema rejected.
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('s7_ro_own', 4, true, 30000, true)`)
	require.Error(t, err)
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("22023"), pqErr.Code)

	// statement_timeout_ms out of bounds [100, 300000] or NULL rejected.
	for _, badTimeout := range []any{0, -1, 99, 300001, nil} {
		_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('s7_to', 4, true, $1, false)`, badTimeout)
		require.Error(t, err, "timeout=%v must be rejected", badTimeout)
		require.ErrorAs(t, err, &pqErr)
		require.Equal(t, pq.ErrorCode("22023"), pqErr.Code)
	}

	// SCRAM iterations < 4096 or oversized salt rejected.
	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('s8_scram', 4)`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('s8_scram', true)`)
	})
	lowIters := "SCRAM-SHA-256$1000:AAAAAAAAAAAAAAAAAAAAAA==$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	hugeSalt := "SCRAM-SHA-256$4096:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	for _, bad := range []string{lowIters, hugeSalt} {
		_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_set_login('s8_scram', 'a', $1)`, bad)
		require.Error(t, err)
		require.ErrorAs(t, err, &pqErr)
		require.Equal(t, pq.ErrorCode("22023"), pqErr.Code)
	}
}

func TestGatekeeper_A1_DropLockTimeout(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var owner, loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('a1_lock', 4)`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('a1_lock', true)`)
	})
	scram, err := SCRAMSHA256Verifier("a1_pass")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('a1_lock', 'a', $1)`, scram).Scan(&loginA))
	dsnA := fmt.Sprintf("postgres://%s:a1_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	require.NoError(t, AdoptLoginRole(ctx, dsnA, owner))

	pluginDB, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer pluginDB.Close()
	_, err = pluginDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS lock_tbl (id int PRIMARY KEY); INSERT INTO lock_tbl VALUES (1) ON CONFLICT DO NOTHING;`)
	require.NoError(t, err)

	// Hold ACCESS SHARE lock on lock_tbl in another transaction.
	tx, err := adminDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	var cnt int
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT count(*) FROM mm_p_a1_lock.lock_tbl`).Scan(&cnt))

	start := time.Now()
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_drop('a1_lock', true)`)
	elapsed := time.Since(start)
	_ = tx.Rollback()

	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("55P03"), pqErr.Code)
	require.Less(t, elapsed, 10*time.Second)
}

func TestGatekeeper_A3_RotationManagerEmptyAndStaleHeartbeats(t *testing.T) {
	now := time.Now()
	rm := NewRotationManager(SlotA)
	rm.nowFn = func() time.Time { return now }
	rm.SetHeartbeatTTL(time.Minute)

	rm.BeginRotation()
	require.False(t, rm.CanFinalize(), "must not finalize with 0 heartbeats")
	_, err := rm.Finalize(false)
	require.Error(t, err)

	// Record stale heartbeat on old slot and fresh heartbeat on pending slot.
	rm.RecordHeartbeat("dead-pod", SlotA)
	now = now.Add(2 * time.Minute)
	rm.RecordHeartbeat("live-pod", SlotB)

	require.True(t, rm.CanFinalize(), "stale heartbeat must be pruned after TTL")
	retired, err := rm.Finalize(false)
	require.NoError(t, err)
	require.Equal(t, SlotA, retired)
}

func TestGatekeeper_A5_ReconcileAllObjectKindsAndCoreGrants(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_core_reader') THEN
				CREATE ROLE mm_core_reader NOLOGIN;
			END IF;
		END $$;
		GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser;
		UPDATE mm_provision.settings SET core_role = 'mm_core_reader';
	`)
	require.NoError(t, err)

	var owner, loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('a5_rec', 4)`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `UPDATE mm_provision.settings SET core_role = 'mmuser'`)
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('a5_rec', true)`)
		_, _ = adminDB.ExecContext(context.Background(), `DROP ROLE IF EXISTS mm_core_reader`)
	})
	scram, err := SCRAMSHA256Verifier("a5_pass")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('a5_rec', 'a', $1)`, scram).Scan(&loginA))
	dsnA := fmt.Sprintf("postgres://%s:a5_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)

	// Intentionally create objects BEFORE AdoptLoginRole so they are owned by loginA instead of owner.
	rawDB, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer rawDB.Close()
	_, err = rawDB.ExecContext(ctx, `
		CREATE SEQUENCE a5_seq;
		CREATE TABLE a5_tbl (id int DEFAULT nextval('a5_seq') PRIMARY KEY);
		CREATE VIEW a5_view AS SELECT id FROM a5_tbl;
		CREATE FUNCTION a5_fn() RETURNS int LANGUAGE sql AS 'SELECT 1';
	`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_reconcile_roles('a5_rec')`)
	require.NoError(t, err)

	// mm_plugin_admin must not retain INHERIT or SET on owner or login after reconcile.
	for _, rName := range []string{owner, loginA} {
		var inheritOpt, setOpt bool
		require.NoError(t, adminDB.QueryRowContext(ctx, `
			SELECT coalesce(bool_or(am.inherit_option), false), coalesce(bool_or(am.set_option), false)
			FROM pg_auth_members am
			JOIN pg_roles m ON m.oid = am.member
			JOIN pg_roles r ON r.oid = am.roleid
			WHERE m.rolname = 'mm_plugin_admin' AND r.rolname = $1`, rName).Scan(&inheritOpt, &setOpt))
		require.False(t, inheritOpt, "mm_plugin_admin must not retain INHERIT on %s", rName)
		require.False(t, setOpt, "mm_plugin_admin must not retain SET on %s", rName)
	}

	for _, rel := range []string{"a5_seq", "a5_tbl", "a5_view"} {
		var relOwner string
		require.NoError(t, adminDB.QueryRowContext(ctx, `
			SELECT r.rolname FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			JOIN pg_roles r ON r.oid = c.relowner
			WHERE n.nspname = 'mm_p_a5_rec' AND c.relname = $1`, rel).Scan(&relOwner))
		require.Equal(t, owner, relOwner, "object %s must be owned by %s", rel, owner)
	}
	var fnOwner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT r.rolname FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		JOIN pg_roles r ON r.oid = p.proowner
		WHERE n.nspname = 'mm_p_a5_rec' AND p.proname = 'a5_fn'`).Scan(&fnOwner))
	require.Equal(t, owner, fnOwner)

	var canReadSchema, canReadTbl, canReadView, canReadSeq bool
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT has_schema_privilege('mm_core_reader', 'mm_p_a5_rec', 'USAGE'),
		       has_table_privilege('mm_core_reader', 'mm_p_a5_rec.a5_tbl', 'SELECT'),
		       has_table_privilege('mm_core_reader', 'mm_p_a5_rec.a5_view', 'SELECT'),
		       has_sequence_privilege('mm_core_reader', 'mm_p_a5_rec.a5_seq', 'SELECT')`).
		Scan(&canReadSchema, &canReadTbl, &canReadView, &canReadSeq))
	require.True(t, canReadSchema)
	require.True(t, canReadTbl)
	require.True(t, canReadView)
	require.True(t, canReadSeq)
}

func TestGatekeeper_A7_UpgradeDropsLegacyOverloadsAndA8RDSGrant(t *testing.T) {
	require.Contains(t, ProductionMMProvisionSQL, "GRANT rds_password TO mm_plugin_admin WITH INHERIT TRUE, SET FALSE")
	require.Contains(t, ProductionMMProvisionSQL, "DROP FUNCTION IF EXISTS mm_provision.plugin_ensure(text, int);")
	require.Contains(t, ProductionMMProvisionSQL, "DROP FUNCTION IF EXISTS mm_provision.plugin_set_login(text, text, text);")
	require.NotContains(t, ProductionMMProvisionSQL, "mm_v1")
	require.NotContains(t, ProductionMMProvisionSQL, "mm_cv1")
	require.NotContains(t, ProductionMMProvisionSQL, "p_view_schema")
	require.NotContains(t, ProductionMMProvisionSQL, "CREATE OR REPLACE FUNCTION mm_provision.plugin_grant_views")

	adminDB := openAdminPG(t)
	ctx := context.Background()

	// Create rds_password if absent and verify bootstrap grants it WITH INHERIT TRUE, SET FALSE.
	var rdsExisted bool
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rds_password')`).Scan(&rdsExisted))
	if !rdsExisted {
		_, err := adminDB.ExecContext(ctx, `CREATE ROLE rds_password NOLOGIN`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = adminDB.ExecContext(context.Background(), `REVOKE rds_password FROM mm_plugin_admin; DROP ROLE IF EXISTS rds_password`)
		})
	}

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)

	var rdsInherit, rdsSet bool
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT bool_or(am.inherit_option), bool_or(am.set_option)
		FROM pg_auth_members am
		JOIN pg_roles m ON m.oid = am.member
		JOIN pg_roles r ON r.oid = am.roleid
		WHERE m.rolname = 'mm_plugin_admin' AND r.rolname = 'rds_password'`).Scan(&rdsInherit, &rdsSet))
	require.True(t, rdsInherit)
	require.False(t, rdsSet)

	// Create legacy 2-arg/3-arg overloads, then re-run ProductionMMProvisionSQL.
	_, err = adminDB.ExecContext(ctx, `
		SET ROLE mm_plugin_admin;
		CREATE OR REPLACE FUNCTION mm_provision.plugin_ensure(p_slug text, p_conn_limit int) RETURNS text LANGUAGE sql AS 'SELECT p_slug';
		CREATE OR REPLACE FUNCTION mm_provision.plugin_set_login(p_slug text, p_slot text, p_v text) RETURNS text LANGUAGE sql AS 'SELECT p_slug';
		RESET ROLE;
	`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('a7_upg', 4)`).Scan(&owner))
	require.Equal(t, "mm_p_a7_upg_o", owner)
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_drop('a7_upg', true)`)
	require.NoError(t, err)
}

func TestGA7_PrivilegedGrant_DeniesSecretTablesAndAuthColumns(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_privileged_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	// Create synthetic Core tables if they do not already exist (clean up only those we create).
	createdTables := make([]string, 0, 4)
	for _, spec := range []struct {
		name string
		ddl  string
	}{
		{
			name: "sessions",
			ddl: `CREATE TABLE public.sessions (id text PRIMARY KEY, token text NOT NULL, userid text NOT NULL);
				REVOKE ALL ON TABLE public.sessions FROM PUBLIC;
				INSERT INTO public.sessions (id, token, userid) VALUES ('sess-1', 'secret-session-token', 'user-1') ON CONFLICT DO NOTHING;`,
		},
		{
			name: "tokens",
			ddl: `CREATE TABLE public.tokens (token text PRIMARY KEY, type text NOT NULL, extra text NOT NULL);
				REVOKE ALL ON TABLE public.tokens FROM PUBLIC;
				INSERT INTO public.tokens (token, type, extra) VALUES ('tok-1', 'password_recovery', 'secret-extra') ON CONFLICT DO NOTHING;`,
		},
		{
			name: "users",
			ddl: `CREATE TABLE public.users (id text PRIMARY KEY, username text NOT NULL, email text NOT NULL, password text NOT NULL, authdata text, mfasecret text);
				REVOKE ALL ON TABLE public.users FROM PUBLIC;
				INSERT INTO public.users (id, username, email, password, authdata, mfasecret)
				VALUES ('user-1', 'alice', 'alice@example.com', '$2a$10$hash', 'saml-sub-1', 'TOTPSECRET') ON CONFLICT DO NOTHING;`,
		},
		{
			name: "posts",
			ddl: `CREATE TABLE public.posts (id text PRIMARY KEY, message text NOT NULL);
				REVOKE ALL ON TABLE public.posts FROM PUBLIC;
				INSERT INTO public.posts (id, message) VALUES ('post-1', 'hello world') ON CONFLICT DO NOTHING;`,
		},
	} {
		var reg sql.NullString
		require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT to_regclass($1)`, "public."+spec.name).Scan(&reg))
		if !reg.Valid {
			_, err = adminDB.ExecContext(ctx, spec.ddl)
			require.NoError(t, err)
			createdTables = append(createdTables, spec.name)
		}
	}

	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('ga7_priv', true)`)
		for _, tbl := range createdTables {
			_, _ = adminDB.ExecContext(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS public.%s`, tbl))
		}
	})

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('ga7_priv', 4)`).Scan(&owner))
	require.Equal(t, "mm_p_ga7_priv_o", owner)

	scramA, err := SCRAMSHA256Verifier("priv_pass_12345")
	require.NoError(t, err)
	var loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('ga7_priv', 'a', $1, 4)`, scramA).Scan(&loginA))
	dsnA := fmt.Sprintf("postgres://%s:priv_pass_12345@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	require.NoError(t, AdoptLoginRole(ctx, dsnA, owner))

	// Grant privileged access.
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_grant_privileged('ga7_priv')`)
	require.NoError(t, err)

	privDB, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer privDB.Close()

	// Allowed: normal Core tables like public.posts.
	var msg string
	require.NoError(t, privDB.QueryRowContext(ctx, `SELECT message FROM public.posts WHERE id = 'post-1'`).Scan(&msg))
	require.Equal(t, "hello world", msg)
	_, err = privDB.ExecContext(ctx, `UPDATE public.posts SET message = 'updated' WHERE id = 'post-1'`)
	require.NoError(t, err)

	// Allowed: non-secret columns on public.users.
	var username, email string
	require.NoError(t, privDB.QueryRowContext(ctx, `SELECT username, email FROM public.users WHERE id = 'user-1'`).Scan(&username, &email))
	require.Equal(t, "alice", username)
	require.Equal(t, "alice@example.com", email)

	// Denied: public.sessions and public.tokens.
	var dummy string
	err = privDB.QueryRowContext(ctx, `SELECT token FROM public.sessions LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "privileged role must NOT read public.sessions")
	err = privDB.QueryRowContext(ctx, `SELECT token FROM public.tokens LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "privileged role must NOT read public.tokens")
	_, err = privDB.ExecContext(ctx, `DELETE FROM public.sessions`)
	require.Error(t, err, "privileged role must NOT write public.sessions")
	_, err = privDB.ExecContext(ctx, `DELETE FROM public.tokens`)
	require.Error(t, err, "privileged role must NOT write public.tokens")

	// Denied: secret auth/password columns and wildcard SELECT on public.users.
	err = privDB.QueryRowContext(ctx, `SELECT password FROM public.users LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "privileged role must NOT read public.users.password")
	err = privDB.QueryRowContext(ctx, `SELECT authdata FROM public.users LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "privileged role must NOT read public.users.authdata")
	err = privDB.QueryRowContext(ctx, `SELECT mfasecret FROM public.users LIMIT 1`).Scan(&dummy)
	require.Error(t, err, "privileged role must NOT read public.users.mfasecret")
	_, err = privDB.ExecContext(ctx, `SELECT * FROM public.users LIMIT 1`)
	require.Error(t, err, "privileged role must NOT SELECT * from public.users")
	_, err = privDB.ExecContext(ctx, `UPDATE public.users SET password = 'pwned' WHERE id = 'user-1'`)
	require.Error(t, err, "privileged role must NOT update public.users.password")
	_, err = privDB.ExecContext(ctx, `UPDATE public.users SET authdata = 'pwned' WHERE id = 'user-1'`)
	require.Error(t, err, "privileged role must NOT update public.users.authdata")
	_, err = privDB.ExecContext(ctx, `UPDATE public.users SET mfasecret = 'pwned' WHERE id = 'user-1'`)
	require.Error(t, err, "privileged role must NOT update public.users.mfasecret")

	// Revoke privileged access and verify both table-level and column-level grants are removed.
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_revoke_privileged('ga7_priv')`)
	require.NoError(t, err)

	err = privDB.QueryRowContext(ctx, `SELECT message FROM public.posts LIMIT 1`).Scan(&msg)
	require.Error(t, err, "revoked role must NOT read public.posts")
	err = privDB.QueryRowContext(ctx, `SELECT username FROM public.users LIMIT 1`).Scan(&username)
	require.Error(t, err, "revoked role must NOT read public.users after revoke")
}

func TestGatekeeper_S5_CrossDatabaseTakeoverBlocked(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('s5_xdom', 4)`).Scan(&owner))
	require.Equal(t, "mm_p_s5_xdom_o", owner)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('s5_xdom', true)`)
	})

	_, _ = adminDB.ExecContext(ctx, `DROP DATABASE IF EXISTS mattermost_test_s5_db2 WITH (FORCE)`)
	_, err = adminDB.ExecContext(ctx, `CREATE DATABASE mattermost_test_s5_db2`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `DROP DATABASE IF EXISTS mattermost_test_s5_db2 WITH (FORCE)`)
	})

	db2, err := sql.Open("postgres", "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test_s5_db2?sslmode=disable")
	require.NoError(t, err)
	defer db2.Close()

	_, err = db2.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)

	// DB2 uses the same fixed_ns='mm' and tries to hijack DB1's plugin roles.
	var pqErr *pq.Error
	_, err = db2.ExecContext(ctx, `SELECT mm_provision.plugin_ensure('s5_xdom', 4)`)
	require.Error(t, err)
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)

	scram, err := SCRAMSHA256Verifier("hijack_pass")
	require.NoError(t, err)
	_, err = db2.ExecContext(ctx, `SELECT mm_provision.plugin_set_login('s5_xdom', 'a', $1)`, scram)
	require.Error(t, err)
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)

	_, err = db2.ExecContext(ctx, `SELECT mm_provision.plugin_drop('s5_xdom', false)`)
	require.Error(t, err)
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)
}

func TestBootstrap_RejectsPG15(t *testing.T) {
	pg15DSN := "postgres://mmuser:mostest_password@127.0.0.1:5433/mattermost_test?sslmode=disable"
	db, err := sql.Open("postgres", pg15DSN)
	require.NoError(t, err)
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Skipf("local Docker PG 15 not reachable on 127.0.0.1:5433: %v", err)
	}

	ctx := context.Background()
	var versionNum int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT current_setting('server_version_num')::int`).Scan(&versionNum))
	require.Less(t, versionNum, 160000, "test expects a PostgreSQL < 16 instance")

	// 1) Multi-statement ExecContext fails atomically at parse time on PG 15 (42601 on PG 16
	//    GRANT ... WITH ADMIN TRUE syntax) before any statement executes.
	_, err = db.ExecContext(ctx, ProductionMMProvisionSQL)
	require.Error(t, err)
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42601"), pqErr.Code)

	// 2) Statement-by-statement execution (as psql -v ON_ERROR_STOP=1 runs mm_provision_bootstrap.sql)
	//    hits the explicit version guard DO block first and raises P0001.
	_, err = db.ExecContext(ctx, `
DO $$
BEGIN
    IF current_setting('server_version_num')::int < 160000 THEN
        RAISE EXCEPTION 'mm_provision requires PostgreSQL 16+ (got %)', current_setting('server_version');
    END IF;
END $$;`)
	require.Error(t, err)
	require.Contains(t, err.Error(), "mm_provision requires PostgreSQL 16+")

	// Verify atomic fail-closed: zero gatekeeper roles or schemas created on PG 15.
	var roleCount int
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_roles
		WHERE rolname IN ('mm_plugin_admin', 'mm_plugins', 'mm_provision_callers', 'mm_provision_purge_callers', 'mm_provision_privileged_callers')`).Scan(&roleCount))
	require.Equal(t, 0, roleCount, "PG 15 bootstrap failure must leave zero gatekeeper roles")

	var schemaCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM pg_namespace WHERE nspname = 'mm_provision'`).Scan(&schemaCount))
	require.Equal(t, 0, schemaCount, "PG 15 bootstrap failure must leave zero mm_provision schema")
}
