// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	_ "github.com/lib/pq"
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
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS public.lh_priv_test (id text PRIMARY KEY, note text);
		REVOKE ALL ON TABLE public.lh_priv_test FROM PUBLIC;
		TRUNCATE public.lh_priv_test;
		INSERT INTO public.lh_priv_test VALUES ('r1', 'core-row');
	`)
	require.NoError(t, err)

	// Provision two plugins: one privileged (lh_priv) and one standard isolated (lh_other).
	var privOwner, privLogin, otherOwner, otherLogin string
	privVerifier, err := SCRAMSHA256Verifier("lh_priv_pass")
	require.NoError(t, err)
	otherVerifier, err := SCRAMSHA256Verifier("lh_other_pass")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_priv', 8, true, NULL, 30000, false)`).Scan(&privOwner))
	require.Equal(t, "mm_p_lh_priv_o", privOwner)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('lh_priv', 'a', $1, 8)`, privVerifier).Scan(&privLogin))
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_other', 8, true, NULL, 30000, false)`).Scan(&otherOwner))
	require.Equal(t, "mm_p_lh_other_o", otherOwner)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('lh_other', 'a', $1, 8)`, otherVerifier).Scan(&otherLogin))

	privDSN := fmt.Sprintf("postgres://%s:lh_priv_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", privLogin)
	otherDSN := fmt.Sprintf("postgres://%s:lh_other_pass@127.0.0.1:5432/mattermost_test?sslmode=disable", otherLogin)
	require.NoError(t, AdoptLoginRole(ctx, privDSN, privOwner))
	require.NoError(t, AdoptLoginRole(ctx, otherDSN, otherOwner))

	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_grant_privileged('lh_priv')`)
	require.NoError(t, err)

	var auditCount int
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT count(*) FROM mm_provision.audit_log WHERE action = 'grant_privileged' AND target = 'mm_p_lh_priv'`).Scan(&auditCount))
	assert.GreaterOrEqual(t, auditCount, 1)

	// Privileged plugin role can read AND write public.lh_priv_test.
	privDB, err := sql.Open("postgres", privDSN)
	require.NoError(t, err)
	defer privDB.Close()
	var note string
	require.NoError(t, privDB.QueryRowContext(ctx, `SELECT note FROM public.lh_priv_test WHERE id = 'r1'`).Scan(&note))
	assert.Equal(t, "core-row", note)
	_, err = privDB.ExecContext(ctx, `INSERT INTO public.lh_priv_test VALUES ('r2', 'written-by-priv')`)
	require.NoError(t, err)

	// Unrelated isolated plugin role MUST still be denied on public.lh_priv_test.
	otherDB, err := sql.Open("postgres", otherDSN)
	require.NoError(t, err)
	defer otherDB.Close()
	var dummy string
	err = otherDB.QueryRowContext(ctx, `SELECT note FROM public.lh_priv_test WHERE id = 'r1'`).Scan(&dummy)
	require.Error(t, err, "non-privileged plugin must remain isolated from Core public tables")
}
