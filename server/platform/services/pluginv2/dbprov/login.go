// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"

	"github.com/lib/pq"
)

var pgIdentPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func validatePGIdent(kind, name string) error {
	if !pgIdentPattern.MatchString(name) {
		return fmt.Errorf("dbprov: invalid %s identifier %q", kind, name)
	}
	return nil
}

// AdoptLoginRole binds the login role to role in the current database and verifies on a fresh
// connection that current_user resolves to it before traffic enters PgBouncer. role is the plugin's
// owner role, or what plugin_grant_privileged returned.
func AdoptLoginRole(ctx context.Context, loginDSN, role string) error {
	if err := validatePGIdent("role", role); err != nil {
		return err
	}
	db, err := sql.Open("postgres", loginDSN)
	if err != nil {
		return err
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// RESET ROLE would go back to the role adopted before.
	if _, err = conn.ExecContext(ctx, `SET ROLE NONE`); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, `SET default_transaction_read_only = off`); err != nil {
		return err
	}
	var dbName string
	if err = conn.QueryRowContext(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, fmt.Sprintf(
		`ALTER ROLE CURRENT_USER IN DATABASE %s SET role = %s`,
		pq.QuoteIdentifier(dbName),
		pq.QuoteIdentifier(role),
	)); err != nil {
		return err
	}
	_ = conn.Close()

	verifyDB, err := sql.Open("postgres", loginDSN)
	if err != nil {
		return err
	}
	defer verifyDB.Close()
	var curUser string
	if err := verifyDB.QueryRowContext(ctx, `SELECT current_user`).Scan(&curUser); err != nil {
		return err
	}
	if curUser != role {
		return fmt.Errorf("dbprov: adopt verification failed: current_user=%q expected=%q", curUser, role)
	}
	return nil
}
