// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrivilegedGrantLivePG_OwnerRoleOnlyAndAudited(t *testing.T) {
	adminDB, err := sql.Open("postgres", "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable")
	require.NoError(t, err)
	defer adminDB.Close()
	if err := adminDB.Ping(); err != nil {
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}

	ctx := context.Background()
	_, err = adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_privileged_callers TO mmuser`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS public.lh_priv_test (id text PRIMARY KEY, note text);
		REVOKE ALL ON TABLE public.lh_priv_test FROM PUBLIC;
		TRUNCATE public.lh_priv_test;
		INSERT INTO public.lh_priv_test VALUES ('r1', 'core-row');
	`)
	require.NoError(t, err)

	// Verify view-grant function is not installed (strictly 3 DB tiers: none, own schema, privileged).
	var viewFnCount int
	require.NoError(t, adminDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_proc
		WHERE pronamespace = 'mm_provision'::regnamespace AND proname = 'plugin_grant_views'`).Scan(&viewFnCount))
	require.Equal(t, 0, viewFnCount)

	var pqErr *pq.Error
	var privOwner, privLogin, otherOwner, otherLogin string
	privVerifier, err := SCRAMSHA256Verifier("lh_priv_pass")
	require.NoError(t, err)
	otherVerifier, err := SCRAMSHA256Verifier("lh_other_pass")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_priv', 8, true, 30000, false)`).Scan(&privOwner))
	require.Equal(t, "mm_p_lh_priv_o", privOwner)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('lh_priv', 'a', $1, 8)`, privVerifier).Scan(&privLogin))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_other', 8, true, 30000, false)`).Scan(&otherOwner))
	require.Equal(t, "mm_p_lh_other_o", otherOwner)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('lh_other', 'a', $1, 8)`, otherVerifier).Scan(&otherLogin))

	privDSN := fmt.Sprintf("postgres://%s:lh_priv_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", privLogin)
	otherDSN := fmt.Sprintf("postgres://%s:lh_other_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", otherLogin)
	require.NoError(t, AdoptLoginRole(ctx, privDSN, privOwner))
	require.NoError(t, AdoptLoginRole(ctx, otherDSN, otherOwner))

	// S2: a non-superuser caller in mm_provision_callers without mm_provision_privileged_callers cannot grant privileged access.
	_, err = adminDB.ExecContext(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mm_caller_no_priv') THEN
				CREATE ROLE mm_caller_no_priv LOGIN PASSWORD 'noprivpass';
			END IF;
		END $$;
		GRANT mm_provision_callers TO mm_caller_no_priv;
		REVOKE mm_provision_privileged_callers FROM mm_caller_no_priv;
	`)
	require.NoError(t, err)
	noPrivDB, err := sql.Open("postgres", "postgres://mm_caller_no_priv:noprivpass@127.0.0.1:5432/mattermost_test?sslmode=disable")
	require.NoError(t, err)
	defer noPrivDB.Close()
	_, err = noPrivDB.ExecContext(ctx, `SELECT mm_provision.plugin_grant_privileged('lh_priv')`)
	require.Error(t, err)
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)

	// S2: privileged grant must be rejected in session_user mode even for privileged callers.
	_, err = adminDB.ExecContext(ctx, `UPDATE mm_provision.settings SET ns_mode = 'session_user'`)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_grant_privileged('lh_priv')`)
	require.Error(t, err)
	require.ErrorAs(t, err, &pqErr)
	require.Equal(t, pq.ErrorCode("42501"), pqErr.Code)
	_, err = adminDB.ExecContext(ctx, `UPDATE mm_provision.settings SET ns_mode = 'fixed', fixed_ns = 'mm', core_role = 'mmuser'`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_grant_privileged('lh_priv')`)
	require.NoError(t, err)

	var auditCount int
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM mm_provision.audit_log WHERE action = 'grant_privileged' AND target = 'mm_p_lh_priv'`).Scan(&auditCount))
	assert.GreaterOrEqual(t, auditCount, 1)

	privDB, err := sql.Open("postgres", privDSN)
	require.NoError(t, err)
	defer privDB.Close()
	var note string
	require.NoError(t, privDB.QueryRowContext(ctx, `SELECT note FROM public.lh_priv_test WHERE id = 'r1'`).Scan(&note))
	assert.Equal(t, "core-row", note)
	_, err = privDB.ExecContext(ctx, `INSERT INTO public.lh_priv_test VALUES ('r2', 'written-by-priv')`)
	require.NoError(t, err)

	otherDB, err := sql.Open("postgres", otherDSN)
	require.NoError(t, err)
	defer otherDB.Close()
	var dummy string
	err = otherDB.QueryRowContext(ctx, `SELECT note FROM public.lh_priv_test WHERE id = 'r1'`).Scan(&dummy)
	require.Error(t, err, "non-privileged plugin must remain isolated from Core public tables")

	// S2: plugin_revoke_privileged revokes public access and audits the revocation.
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_revoke_privileged('lh_priv')`)
	require.NoError(t, err)
	err = privDB.QueryRowContext(ctx, `SELECT note FROM public.lh_priv_test WHERE id = 'r1'`).Scan(&dummy)
	require.Error(t, err, "revoked plugin must no longer read public tables")
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM mm_provision.audit_log WHERE action = 'revoke_privileged' AND target = 'mm_p_lh_priv'`).Scan(&auditCount))
	assert.GreaterOrEqual(t, auditCount, 1)
}
