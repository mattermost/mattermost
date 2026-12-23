// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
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

var dbConnMaxIdleTime = time.Minute // tests shorten it

// OpenDatabase opens the Mattermost database for a plugin with all_tables access, and returns nil
// for a plugin without database access. Only this function knows where the connection comes from.
// access and dsnFile are the values of MM_PLUGIN_DB_ACCESS and MM_PLUGIN_DB_DSN_FILE.
func OpenDatabase(ctx context.Context, access, dsnFile string) (*sql.DB, error) {
	return openDatabase(ctx, access, dsnFile, "")
}

// openPluginDatabase opens the database for a v2 plugin. PostgreSQL shows the plugin ID as the
// application_name of its connections.
func openPluginDatabase(ctx context.Context, cfg RunConfig) (*sql.DB, error) {
	db, err := openDatabase(ctx, cfg.DBAccess, cfg.DBDSNFile, cfg.PluginID)
	if db != nil {
		db.SetConnMaxIdleTime(dbConnMaxIdleTime)
	}
	return db, err
}

func openDatabase(ctx context.Context, access, dsnFile, applicationName string) (*sql.DB, error) {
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
	db := sql.OpenDB(&dsnFileConnector{path: dsnFile, applicationName: applicationName})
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
type dsnFileConnector struct {
	path            string
	applicationName string // optional
}

func (*dsnFileConnector) Driver() driver.Driver { return &pq.Driver{} }

func (c *dsnFileConnector) Connect(ctx context.Context) (driver.Conn, error) {
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return nil, err
	}
	dsn := strings.TrimSpace(string(raw))
	if dsn == "" {
		return nil, fmt.Errorf("%s is empty", c.path)
	}
	if c.applicationName != "" {
		dsn = withApplicationName(dsn, c.applicationName)
	}
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		// The parser's error can quote the connection string, with its password.
		return nil, errors.New("the database connection string is not valid")
	}
	return connector.Connect(ctx)
}

// withApplicationName accepts both forms of a connection string: a URL and key=value pairs, of which
// the last one with the same key counts.
func withApplicationName(dsn, name string) string {
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return dsn + " application_name='" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(name) + "'"
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return dsn // the driver refuses it too
	}
	q := u.Query()
	q.Set("application_name", name)
	u.RawQuery = q.Encode()
	return u.String()
}
