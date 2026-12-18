// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"

	// Postgres driver for the setup connection. The server is postgres-only.
	_ "github.com/lib/pq"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/db"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
	"github.com/mattermost/mattermost/server/v8/config"
)

const (
	setupDBTimeout = 30 * time.Second
	// activeConfigQuery reads the active row. It does not insert or update.
	activeConfigQuery = "SELECT value FROM configurations WHERE active"
	peersQuery        = "SELECT hostname, gossipport, port FROM clusterdiscovery WHERE type = $1 AND clustername = $2 AND lastpingat >= $3"
	// setupAdvisoryLockKey is held from inspection through schema init so two
	// hosts cannot both seed an empty database.
	setupAdvisoryLockKey int64 = 0x4d4d535554
	setupLockWait              = 15 * time.Minute
)

type dbInspection struct {
	version       int
	encoding      string
	hasMigrations bool
	schemaVersion int
	probedCreate  bool
	probeWarning  string
	serverVersion string
	variant       string
}

func openPostgres(dsn string) (*sql.DB, error) {
	handle, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, redactError(err, dsn)
	}
	handle.SetMaxOpenConns(2)
	handle.SetMaxIdleConns(0)
	handle.SetConnMaxLifetime(time.Minute)
	return handle, nil
}

func redactError(err error, dsn string) error {
	if err == nil {
		return nil
	}
	return errors.New(redactDSN(err, dsn))
}

func redactDSN(err error, dsn string) string {
	msg := err.Error()
	if dsn != "" {
		if sanitized, sErr := model.SanitizeDataSource(model.DatabaseDriverPostgres, dsn); sErr == nil {
			msg = strings.ReplaceAll(msg, dsn, sanitized)
		}
	}
	parsed, pErr := url.Parse(dsn)
	if pErr != nil {
		return msg
	}
	if parsed.User != nil {
		if password, ok := parsed.User.Password(); ok && password != "" {
			msg = strings.ReplaceAll(msg, password, "****")
		}
	}
	if password := parsed.Query().Get("password"); password != "" {
		msg = strings.ReplaceAll(msg, password, "****")
	}
	return msg
}

func pingDatabase(dsn string) error {
	handle, err := openPostgres(dsn)
	if err != nil {
		return err
	}
	defer handle.Close()
	ctx, cancel := context.WithTimeout(context.Background(), setupDBTimeout)
	defer cancel()
	if err = handle.PingContext(ctx); err != nil {
		return unreachableError(err, dsn)
	}
	return nil
}

// unreachableError adds a hint for the most common first-run failure: lib/pq
// defaults to sslmode=require, and a local PostgreSQL often has SSL off.
func unreachableError(err error, dsn string) error {
	msg := "database is not reachable: " + redactDSN(err, dsn)
	if strings.Contains(err.Error(), "SSL is not enabled on the server") {
		msg += ". For a database on this host, add ?sslmode=disable to the URL"
	}
	return errors.New(msg)
}

func inspectDatabase(dsn string, probe bool) (dbInspection, error) {
	handle, err := openPostgres(dsn)
	if err != nil {
		return dbInspection{}, err
	}
	defer handle.Close()

	ctx, cancel := context.WithTimeout(context.Background(), setupDBTimeout)
	defer cancel()

	if err = handle.PingContext(ctx); err != nil {
		return dbInspection{}, unreachableError(err, dsn)
	}

	var versionText, encoding string
	if err = handle.QueryRowContext(ctx, "SHOW server_version_num").Scan(&versionText); err != nil {
		return dbInspection{}, errors.Errorf("cannot read PostgreSQL version: %s", redactDSN(err, dsn))
	}
	version, err := strconv.Atoi(strings.TrimSpace(versionText))
	if err != nil {
		return dbInspection{}, errors.Wrap(err, "cannot parse PostgreSQL version")
	}
	if err = handle.QueryRowContext(ctx, "SHOW server_encoding").Scan(&encoding); err != nil {
		return dbInspection{}, errors.Errorf("cannot read database encoding: %s", redactDSN(err, dsn))
	}

	hasMigrations, err := setupTableExists(ctx, handle, "db_migrations")
	if err != nil {
		return dbInspection{}, redactError(err, dsn)
	}
	serverVersion, variant := readPostgresIdentity(ctx, handle, version)
	info := dbInspection{
		version:       version,
		serverVersion: serverVersion,
		variant:       variant,
		encoding:      strings.TrimSpace(encoding),
		hasMigrations: hasMigrations,
	}
	if hasMigrations {
		var latest sql.NullInt64
		if err = handle.QueryRowContext(ctx, "SELECT MAX(version) FROM db_migrations").Scan(&latest); err != nil {
			return dbInspection{}, errors.Errorf("cannot read db_migrations: %s", redactDSN(err, dsn))
		}
		if latest.Valid {
			info.schemaVersion = int(latest.Int64)
		}
		return info, nil
	}
	if !probe {
		return info, nil
	}

	warning, err := probeCreateTable(ctx, handle)
	if err != nil {
		return dbInspection{}, errors.Errorf("cannot create a table in the current schema: %s", redactDSN(err, dsn))
	}
	info.probedCreate = true
	info.probeWarning = warning
	return info, nil
}

// lockSetupDatabase holds a session advisory lock until unlock is called.
// wait is invoked only when another session already holds it.
func lockSetupDatabase(dsn string, wait func()) (func(), error) {
	handle, err := openPostgres(dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupDBTimeout)
	conn, err := handle.Conn(ctx)
	cancel()
	if err != nil {
		handle.Close()
		return nil, unreachableError(err, dsn)
	}
	closeAll := func() {
		conn.Close()
		handle.Close()
	}

	tryCtx, tryCancel := context.WithTimeout(context.Background(), setupDBTimeout)
	var got bool
	err = conn.QueryRowContext(tryCtx, "SELECT pg_try_advisory_lock($1)", setupAdvisoryLockKey).Scan(&got)
	tryCancel()
	if err != nil {
		closeAll()
		return nil, redactError(err, dsn)
	}
	if !got {
		if wait != nil {
			wait()
		}
		waitCtx, waitCancel := context.WithTimeout(context.Background(), setupLockWait)
		_, err = conn.ExecContext(waitCtx, "SELECT pg_advisory_lock($1)", setupAdvisoryLockKey)
		waitCancel()
		if err != nil {
			closeAll()
			return nil, errors.Errorf("timed out waiting for another setup to finish: %s", redactDSN(err, dsn))
		}
	}
	return func() {
		unlockCtx, unlockCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", setupAdvisoryLockKey)
		unlockCancel()
		closeAll()
	}, nil
}

func readPostgresIdentity(ctx context.Context, handle *sql.DB, versionNum int) (string, string) {
	display := formatPostgresVersion(versionNum)
	var versionString string
	if err := handle.QueryRowContext(ctx, "SELECT version()").Scan(&versionString); err != nil {
		return display, "PostgreSQL"
	}
	vendor, err := readPostgresVendor(ctx, handle)
	if err != nil {
		vendor = postgresVendor{}
	}
	return display, classifyPostgres(versionString, vendor)
}

func readPostgresVendor(ctx context.Context, handle *sql.DB) (postgresVendor, error) {
	var vendor postgresVendor
	err := handle.QueryRowContext(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'aurora_version'),
			EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'alloydb_version'),
			EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rds_superuser'),
			EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cloudsqlsuperuser'),
			EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'alloydbsuperuser'),
			EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'azure_pg_admin'),
			EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'citus')
	`).Scan(&vendor.aurora, &vendor.alloydbFn, &vendor.rds, &vendor.cloudsql, &vendor.alloydb, &vendor.azure, &vendor.citus)
	return vendor, err
}

// probeCreateTable creates a table with a random name inside a transaction and
// rolls it back, so it never touches an existing table.
func probeCreateTable(ctx context.Context, handle *sql.DB) (string, error) {
	table := "mm_setup_probe_" + model.NewId()
	tx, err := handle.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	rolledBack := false
	defer func() {
		if !rolledBack {
			_ = tx.Rollback()
		}
	}()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE "+table+" (id integer)"); err != nil {
		return "", err
	}
	if err := tx.Rollback(); err != nil {
		return fmt.Sprintf("Could not roll back the table check. Drop the table %s if it remains.", table), nil
	}
	rolledBack = true
	return "", nil
}

func setupTableExists(ctx context.Context, handle *sql.DB, table string) (bool, error) {
	var exists bool
	err := handle.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE LOWER(table_name) = $1
			AND table_schema = current_schema()
		)`, strings.ToLower(table)).Scan(&exists)
	return exists, err
}

func readActiveConfig(dsn string) (*model.Config, bool, error) {
	handle, err := openPostgres(dsn)
	if err != nil {
		return nil, false, err
	}
	defer handle.Close()

	ctx, cancel := context.WithTimeout(context.Background(), setupDBTimeout)
	defer cancel()

	exists, err := setupTableExists(ctx, handle, "configurations")
	if err != nil {
		return nil, false, redactError(err, dsn)
	}
	if !exists {
		return nil, false, nil
	}

	var value string
	err = handle.QueryRowContext(ctx, activeConfigQuery).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, redactError(err, dsn)
	}
	cfg := model.ConfigFromJSON(strings.NewReader(value))
	if cfg == nil {
		return nil, false, errors.New("active configuration row is not valid JSON")
	}
	cfg.SetDefaults()
	return cfg, true, nil
}

func listClusterPeers(dsn, clusterName string, sinceMillis int64) ([]clusterPeer, error) {
	handle, err := openPostgres(dsn)
	if err != nil {
		return nil, err
	}
	defer handle.Close()

	ctx, cancel := context.WithTimeout(context.Background(), setupDBTimeout)
	defer cancel()

	exists, err := setupTableExists(ctx, handle, "clusterdiscovery")
	if err != nil {
		return nil, redactError(err, dsn)
	}
	if !exists {
		return nil, nil
	}

	rows, err := handle.QueryContext(ctx, peersQuery, model.CDSTypeApp, clusterName, sinceMillis)
	if err != nil {
		return nil, redactError(err, dsn)
	}
	defer rows.Close()

	var peers []clusterPeer
	for rows.Next() {
		var peer clusterPeer
		if err := rows.Scan(&peer.Hostname, &peer.GossipPort, &peer.Port); err != nil {
			return nil, redactError(err, dsn)
		}
		peers = append(peers, peer)
	}
	if err := rows.Err(); err != nil {
		return nil, redactError(err, dsn)
	}
	return peers, nil
}

func readConfigFile(path string) (*model.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := model.ConfigFromJSON(strings.NewReader(string(data)))
	if cfg == nil {
		return nil, errors.Errorf("could not parse configuration file %s", path)
	}
	cfg.SetDefaults()
	return cfg, nil
}

func seedDatabase(dsn, migrateFrom, siteURL string, newInstallPaths bool, paths statePaths) error {
	if migrateFrom != "" {
		if err := config.Migrate(migrateFrom, dsn); err != nil {
			return redactError(err, dsn)
		}
	}
	store, err := config.NewStoreFromDSN(dsn, false, nil, true)
	if err != nil {
		return redactError(err, dsn)
	}
	defer store.Close()

	cfg := store.Get().Clone()
	cfg.SqlSettings.DriverName = model.NewPointer(model.DatabaseDriverPostgres)
	cfg.SqlSettings.DataSource = model.NewPointer(dsn)
	if siteURL != "" {
		cfg.ServiceSettings.SiteURL = model.NewPointer(siteURL)
	}
	if newInstallPaths {
		applyNewInstallPaths(cfg, paths)
	}
	if _, _, err := store.Set(cfg); err != nil {
		return redactError(err, dsn)
	}
	return nil
}

func initSchema(dsn string, verbose bool) error {
	var logger *mlog.Logger
	if verbose {
		logger = mlog.CreateConsoleLogger()
	} else {
		quiet, err := mlog.NewLogger()
		if err != nil {
			return err
		}
		logger = quiet
	}
	defer func() { _ = logger.Shutdown() }()

	settings := model.SqlSettings{}
	settings.SetDefaults(false)
	settings.DriverName = model.NewPointer(model.DatabaseDriverPostgres)
	settings.DataSource = model.NewPointer(dsn)
	settings.MaxOpenConns = model.NewPointer(2)
	settings.MaxIdleConns = model.NewPointer(2)

	store, err := sqlstore.New(settings, logger, nil, sqlstore.DisableMorphLogging())
	if err != nil {
		return redactError(err, dsn)
	}
	store.Close()
	return nil
}

func binaryLatestMigration() (int, error) {
	entries, err := db.Assets().ReadDir("migrations/postgres")
	if err != nil {
		return 0, err
	}
	latest := 0
	found := false
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			continue
		}
		n, convErr := strconv.Atoi(prefix)
		if convErr != nil {
			continue
		}
		found = true
		if n > latest {
			latest = n
		}
	}
	if !found {
		return 0, errors.New("no postgres migrations are embedded in this binary")
	}
	return latest, nil
}

func configFileDataSource(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	cfg := model.ConfigFromJSON(strings.NewReader(string(data)))
	if cfg == nil {
		return "", errors.Errorf("could not parse configuration file %s", path)
	}
	if cfg.SqlSettings.DataSource == nil {
		return "", nil
	}
	return *cfg.SqlSettings.DataSource, nil
}

func writeFileConfig(path, dsn, siteURL string, uid, gid int, paths statePaths, imported *model.Config) error {
	var cfg *model.Config
	if imported != nil {
		cfg = imported.Clone()
	} else {
		cfg = &model.Config{}
	}
	cfg.SetDefaults()
	applyNewInstallPaths(cfg, paths)
	cfg.SqlSettings.DriverName = model.NewPointer(model.DatabaseDriverPostgres)
	cfg.SqlSettings.DataSource = model.NewPointer(dsn)
	if siteURL != "" {
		cfg.ServiceSettings.SiteURL = model.NewPointer(siteURL)
	}
	if err := ensureConfigDir(filepath.Dir(path), true); err != nil {
		return err
	}
	return replaceFile(path, ".config.json.*", func(tmp *os.File) error {
		store, err := config.NewStoreFromDSN(tmp.Name(), false, nil, true)
		if err != nil {
			return err
		}
		defer store.Close()
		_, _, err = store.Set(cfg)
		return err
	}, uid, gid)
}

// maskPassword shows the URL with only the password hidden, so the user, host
// and database can be checked. It gives up on URLs SanitizeDataSource cannot
// redact safely.
func maskPassword(dsn string) (string, bool) {
	if _, err := model.SanitizeDataSource(model.DatabaseDriverPostgres, dsn); err != nil {
		return "", false
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", false
	}
	if parsed.User != nil {
		if _, hasPassword := parsed.User.Password(); hasPassword {
			parsed.User = url.UserPassword(parsed.User.Username(), "****")
		}
	}
	if query := parsed.Query(); query.Has("password") {
		query.Set("password", "****")
		parsed.RawQuery = query.Encode()
	}
	return strings.NewReplacer(":%2A%2A%2A%2A@", ":****@", "password=%2A%2A%2A%2A", "password=****").Replace(parsed.String()), true
}
