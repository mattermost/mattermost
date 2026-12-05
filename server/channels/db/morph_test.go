// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package db_test

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/mattermost/morph"
	"github.com/mattermost/morph/drivers"
	ps "github.com/mattermost/morph/drivers/postgres"
	mbindata "github.com/mattermost/morph/sources/embedded"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/db"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
)

const testLockKey = "mm-test-lock-key"

func setupDatabase(t *testing.T) *sql.DB {
	t.Helper()

	settings := storetest.MakeSqlSettings(model.DatabaseDriverPostgres)
	sqlDB, err := sql.Open("postgres", *settings.DataSource)
	require.NoError(t, err)
	t.Cleanup(func() {
		// morph.New does not close its connections when it fails to acquire the lock.
		_, err := sqlDB.Exec("SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()")
		assert.NoError(t, err)
		sqlDB.Close()
		storetest.CleanupSqlSettings(settings)
	})

	return sqlDB
}

func openDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	sqlDB, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	return sqlDB
}

func newSource(t *testing.T, migrations map[string]string) *mbindata.AssetSource {
	t.Helper()

	names := make([]string, 0, len(migrations))
	for name := range migrations {
		names = append(names, name)
	}

	return &mbindata.AssetSource{
		Names: names,
		AssetFunc: func(name string) ([]byte, error) {
			return []byte(migrations[name]), nil
		},
	}
}

func newMorph(t *testing.T, sqlDB *sql.DB, migrations map[string]string, lockTimeout time.Duration) (*morph.Morph, error) {
	t.Helper()

	driver, err := ps.WithInstance(sqlDB)
	require.NoError(t, err)

	src, err := mbindata.WithInstance(newSource(t, migrations))
	require.NoError(t, err)

	return db.NewMorph(driver, src, testLockKey, lockTimeout)
}

func requireLockTimeoutError(t *testing.T, err error, lockTimeout time.Duration) {
	t.Helper()

	require.Error(t, err)
	assert.Contains(t, err.Error(), fmt.Sprintf("failed to acquire database migration lock %q within %s", testLockKey, lockTimeout))
	assert.Contains(t, err.Error(), drivers.MutexTableName)
}

// withRoleWithoutLockInsert returns a connection to the database behind sqlDB as a new role that may read, update
// and delete rows in db_lock but not insert them, so the lock can never be acquired.
func withRoleWithoutLockInsert(t *testing.T, sqlDB *sql.DB) *sql.DB {
	t.Helper()

	var dbName string
	require.NoError(t, sqlDB.QueryRow("SELECT current_database()").Scan(&dbName))

	role := "mmnoinsert" + strings.ToLower(model.NewId())
	const password = "mostest_password"
	_, err := sqlDB.Exec(fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s'", role, password))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err = sqlDB.Exec(fmt.Sprintf("DROP OWNED BY %s", role))
		assert.NoError(t, err)
		_, err = sqlDB.Exec(fmt.Sprintf("DROP ROLE %s", role))
		assert.NoError(t, err)
	})

	for _, stmt := range []string{
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (id varchar(64) PRIMARY KEY, expireat bigint)", drivers.MutexTableName),
		fmt.Sprintf("GRANT ALL ON SCHEMA public TO %s", role),
		fmt.Sprintf("GRANT SELECT, UPDATE, DELETE ON %s TO %s", drivers.MutexTableName, role),
	} {
		_, err = sqlDB.Exec(stmt)
		require.NoError(t, err)
	}

	dsnURL, err := url.Parse(*storetest.PostgreSQLSettings().DataSource)
	require.NoError(t, err)
	dsnURL.User = url.UserPassword(role, password)
	dsnURL.Path = dbName

	return openDB(t, dsnURL.String())
}

func TestNewMorph(t *testing.T) {
	noMigrations := map[string]string{}

	t.Run("fails within the timeout when the lock can never be inserted", func(t *testing.T) {
		restrictedDB := withRoleWithoutLockInsert(t, setupDatabase(t))

		lockTimeout := 3 * time.Second
		start := time.Now()
		engine, err := newMorph(t, restrictedDB, noMigrations, lockTimeout)

		requireLockTimeoutError(t, err, lockTimeout)
		assert.Nil(t, engine)
		assert.Less(t, time.Since(start), lockTimeout+5*time.Second)
	})

	t.Run("fails within the timeout when another holder keeps the lock", func(t *testing.T) {
		sqlDB := setupDatabase(t)

		holder, err := newMorph(t, sqlDB, noMigrations, time.Minute)
		require.NoError(t, err)
		defer holder.Close()

		lockTimeout := 3 * time.Second
		start := time.Now()
		engine, err := newMorph(t, sqlDB, noMigrations, lockTimeout)

		requireLockTimeoutError(t, err, lockTimeout)
		assert.Nil(t, engine)
		assert.GreaterOrEqual(t, time.Since(start), lockTimeout)
	})

	t.Run("waits for another holder to release the lock", func(t *testing.T) {
		sqlDB := setupDatabase(t)

		holder, err := newMorph(t, sqlDB, noMigrations, time.Minute)
		require.NoError(t, err)

		holdFor := 3 * time.Second
		time.AfterFunc(holdFor, func() { assert.NoError(t, holder.Close()) })

		start := time.Now()
		engine, err := newMorph(t, sqlDB, noMigrations, time.Minute)
		require.NoError(t, err)
		defer engine.Close()
		assert.GreaterOrEqual(t, time.Since(start), holdFor)
	})

	t.Run("keeps the lock while migrations run longer than its TTL and the acquire timeout", func(t *testing.T) {
		sqlDB := setupDatabase(t)

		migrationDuration := drivers.TTL + 5*time.Second
		slowMigration := fmt.Sprintf("SELECT pg_sleep(%d);", int(migrationDuration.Seconds()))
		engine, err := newMorph(t, sqlDB, map[string]string{
			"000001_slow.up.sql":   slowMigration,
			"000001_slow.down.sql": slowMigration,
		}, time.Second)
		require.NoError(t, err)

		applied := make(chan error, 1)
		go func() { applied <- engine.ApplyAll() }()

		// An unrefreshed lock would have expired by now and been taken over.
		time.Sleep(drivers.TTL + 2*time.Second)
		competitor, err := newMorph(t, sqlDB, noMigrations, 2*time.Second)
		requireLockTimeoutError(t, err, 2*time.Second)
		assert.Nil(t, competitor)

		require.NoError(t, <-applied)
		require.NoError(t, engine.Close())

		next, err := newMorph(t, sqlDB, noMigrations, 5*time.Second)
		require.NoError(t, err)
		require.NoError(t, next.Close())
	})
}
