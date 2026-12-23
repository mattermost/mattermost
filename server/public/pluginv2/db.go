// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/mattermost/mattermost/server/public/pluginv2/contract"
)

const (
	defaultDBConnLimit = 4
	dbConnMaxLifetime  = 5 * time.Minute
	dbConnectTimeout   = 10 * time.Second
)

// OpenDatabase opens the Mattermost database for a plugin with all_tables access, and returns nil
// for a plugin without database access. Only this function knows where the connection comes from.
// access and dsnFile are the values of MM_PLUGIN_DB_ACCESS and MM_PLUGIN_DB_DSN_FILE.
func OpenDatabase(ctx context.Context, access, dsnFile string) (*sql.DB, error) {
	if err := contract.CheckDatabaseAccess(access); err != nil {
		return nil, err
	}
	if (access == "") != (dsnFile == "") {
		return nil, fmt.Errorf("%s and %s must be set together", contract.EnvDBAccess, contract.EnvDBDSNFile)
	}
	if access == "" {
		return nil, nil
	}
	limit, err := dbConnLimit()
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(dsnFileConnector(dsnFile))
	db.SetMaxOpenConns(limit)
	db.SetMaxIdleConns((limit + 1) / 2)
	db.SetConnMaxLifetime(dbConnMaxLifetime)

	ctx, cancel := context.WithTimeout(ctx, dbConnectTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func dbConnLimit() (int, error) {
	raw := strings.TrimSpace(os.Getenv(contract.EnvDBConnLimit))
	if raw == "" {
		return defaultDBConnLimit, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 {
		return 0, fmt.Errorf("%s must be a positive number, got %q", contract.EnvDBConnLimit, raw)
	}
	return limit, nil
}

// dsnFileConnector reads the file for every new connection, so a changed password is picked up
// without a restart.
type dsnFileConnector string

func (dsnFileConnector) Driver() driver.Driver { return &pq.Driver{} }

func (c dsnFileConnector) Connect(ctx context.Context) (driver.Conn, error) {
	raw, err := os.ReadFile(string(c))
	if err != nil {
		return nil, err
	}
	dsn := strings.TrimSpace(string(raw))
	if dsn == "" {
		return nil, fmt.Errorf("%s is empty", string(c))
	}
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		// The parser's error can quote the connection string, with its password.
		return nil, errors.New("the database connection string is not valid")
	}
	return connector.Connect(ctx)
}
