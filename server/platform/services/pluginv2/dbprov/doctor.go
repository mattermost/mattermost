// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
)

// DoctorCheckCorePrivileges lists what a plugin database role may do with Core's tables: table
// privileges in the public schema and membership in Core's own role. db must be Core's connection.
func DoctorCheckCorePrivileges(ctx context.Context, db *sql.DB, pluginRole string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT table_name || ':' || privilege_type
FROM information_schema.role_table_grants
WHERE grantee = $1 AND table_schema = 'public'
UNION
SELECT 'member of ' || current_user
FROM pg_roles
WHERE rolname = $1 AND pg_has_role(oid, current_user, 'MEMBER')
ORDER BY 1`, pluginRole)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var violations []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		violations = append(violations, v)
	}
	return violations, rows.Err()
}

// DoctorCheckAllTables returns what keeps a plugin from having all_tables, or "" if it has it.
// db must be Core's connection.
func DoctorCheckAllTables(ctx context.Context, db *sql.DB, ownerRole string) (string, error) {
	var core string
	var superuser bool
	var member sql.NullBool
	err := db.QueryRowContext(ctx, `
SELECT rolname, rolsuper, (SELECT pg_has_role(o.oid, c.oid, 'USAGE') FROM pg_roles o WHERE o.rolname = $1)
FROM pg_roles c
WHERE rolname = current_user`, ownerRole).Scan(&core, &superuser, &member)
	switch {
	case err != nil:
		return "", err
	case superuser:
		return fmt.Sprintf("Mattermost connects as the superuser %s; use a role that is not a superuser", core), nil
	case !member.Valid:
		return fmt.Sprintf("role %s does not exist; run mm_provision.plugin_ensure", ownerRole), nil
	case !member.Bool:
		return fmt.Sprintf("role %s is not a member of %s; run mm_provision.plugin_grant_privileged", ownerRole, core), nil
	}
	return "", nil
}
