// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
)

// DoctorCheckCorePrivileges checks whether a plugin database role holds any
// unexpected table privileges in the public schema (Core tables).
func DoctorCheckCorePrivileges(ctx context.Context, db *sql.DB, pluginRole string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT table_name || ':' || privilege_type
FROM information_schema.role_table_grants
WHERE grantee = $1 AND table_schema = 'public'
ORDER BY table_name, privilege_type`, pluginRole)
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
