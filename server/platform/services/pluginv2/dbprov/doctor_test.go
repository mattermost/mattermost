// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDoctorCheckCorePrivileges(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers, mm_provision_purge_callers TO mmuser`)
	require.NoError(t, err)

	var owner string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('doc_chk', 4)`).Scan(&owner))
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), `SELECT mm_provision.plugin_drop('doc_chk', true)`)
	})

	violations, err := DoctorCheckCorePrivileges(ctx, adminDB, owner)
	require.NoError(t, err)
	require.Empty(t, violations, "isolated plugin role must have zero privileges on public schema tables")
}
