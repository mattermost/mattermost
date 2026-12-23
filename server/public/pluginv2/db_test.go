// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/pluginv2/contract"
)

func dsnFile(t *testing.T, dsn string) string {
	path := filepath.Join(t.TempDir(), "primary.dsn")
	require.NoError(t, WriteDSNFile0600(path, dsn))
	return path
}

func TestOpenDatabaseErrorsDoNotShowThePassword(t *testing.T) {
	for name, dsn := range map[string]string{
		"not a URL":   "postgres://mmuser:s3cret@host:port%zz/db",
		"unreachable": "postgres://mmuser:s3cret@127.0.0.1:1/db?sslmode=disable",
		"empty":       " ",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := OpenDatabase(t.Context(), contract.DatabaseAccessAllTables, dsnFile(t, dsn))
			require.Error(t, err)
			require.NotContains(t, err.Error(), "s3cret")
		})
	}
}

func TestOpenDatabaseNeedsAccessAndFile(t *testing.T) {
	for name, tc := range map[string]struct{ access, dsnFile, wantErr string }{
		"no database access":         {},
		"file without access":        {dsnFile: "/primary.dsn", wantErr: "must be set together"},
		"access without file":        {access: "all_tables", wantErr: "must be set together"},
		"own_tables":                 {access: "own_tables", dsnFile: "/primary.dsn", wantErr: "not supported yet"},
		"all_tables, file not there": {access: "all_tables", dsnFile: "/primary.dsn", wantErr: "/primary.dsn"},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := OpenDatabase(t.Context(), tc.access, tc.dsnFile)
			require.Nil(t, db)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestDBConnLimit(t *testing.T) {
	for raw, want := range map[string]int{"": defaultDBConnLimit, "12": 12, "0": 0, "-1": 0, "many": 0} {
		t.Setenv(contract.EnvDBConnLimit, raw)
		got, err := dbConnLimit()
		require.Equal(t, want, got, raw)
		require.Equal(t, want == 0, err != nil, raw)
	}
}

func TestOpenDatabase(t *testing.T) {
	dsn := os.Getenv("MM_PLUGIN_V2_PG16_DSN")
	if dsn == "" {
		t.Skip("MM_PLUGIN_V2_PG16_DSN not set")
	}
	t.Setenv(contract.EnvDBConnLimit, "2")
	path := dsnFile(t, dsn)

	db, err := OpenDatabase(t.Context(), contract.DatabaseAccessAllTables, path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.Equal(t, 2, db.Stats().MaxOpenConnections)
	_, err = db.ExecContext(t.Context(), "SELECT 1")
	require.NoError(t, err)

	// A new connection uses the current content of the file.
	db.SetMaxIdleConns(0)
	require.NoError(t, WriteDSNFile0600(path, "postgres://wrong:wrong@127.0.0.1:1/none"))
	_, err = db.ExecContext(t.Context(), "SELECT 1")
	require.Error(t, err)
	require.NoError(t, WriteDSNFile0600(path, dsn))
	_, err = db.ExecContext(t.Context(), "SELECT 1")
	require.NoError(t, err)
}

func TestPluginConnections(t *testing.T) {
	dsn := os.Getenv("MM_PLUGIN_V2_PG16_DSN")
	if dsn == "" {
		t.Skip("MM_PLUGIN_V2_PG16_DSN not set")
	}
	idleTime := dbConnMaxIdleTime
	dbConnMaxIdleTime = 50 * time.Millisecond
	t.Cleanup(func() { dbConnMaxIdleTime = idleTime })
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	password, _ := u.User.Password()
	pairs := fmt.Sprintf("host=%s port=%s user=%s password='%s' dbname=%s %s",
		u.Hostname(), u.Port(), u.User.Username(), password, strings.TrimPrefix(u.Path, "/"), strings.ReplaceAll(u.RawQuery, "&", " "))

	for name, dsn := range map[string]string{
		"URL":                         dsn,
		"URL with another name":       dsn + "&application_name=mattermost",
		"key=value":                   pairs,
		"key=value with another name": pairs + " application_name=mattermost",
	} {
		t.Run(name, func(t *testing.T) {
			db, err := openPluginDatabase(t.Context(), RunConfig{
				PluginID: "com.example.sql", DBAccess: contract.DatabaseAccessAllTables, DBDSNFile: dsnFile(t, dsn),
			})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, db.Close()) })
			require.Equal(t, defaultDBConnLimit, db.Stats().MaxOpenConnections)

			var got string
			require.NoError(t, db.QueryRowContext(t.Context(),
				"SELECT application_name FROM pg_stat_activity WHERE pid = pg_backend_pid()").Scan(&got))
			require.Equal(t, "com.example.sql", got)
			require.Eventually(t, func() bool { return db.Stats().OpenConnections == 0 }, 10*time.Second, 50*time.Millisecond)
		})
	}
}

func TestWithApplicationName(t *testing.T) {
	for dsn, want := range map[string]string{
		"postgres://u:p%40%2Fs@db:5432/mm?sslmode=require&binary_parameters=yes": "postgres://u:p%40%2Fs@db:5432/mm?application_name=my.plugin&binary_parameters=yes&sslmode=require",
		"postgresql://db/mm?application_name=other":                              "postgresql://db/mm?application_name=my.plugin",
		"host=db password='a b'":                                                 "host=db password='a b' application_name='my.plugin'",
	} {
		require.Equal(t, want, withApplicationName(dsn, "my.plugin"))
	}
}
