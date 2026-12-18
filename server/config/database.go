// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/pkg/errors"

	// Load the Postgres driver
	_ "github.com/lib/pq"

	"github.com/mattermost/morph"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/morph/drivers"
	ps "github.com/mattermost/morph/drivers/postgres"
	mbindata "github.com/mattermost/morph/sources/embedded"
)

//go:embed migrations
var assets embed.FS

// We use the something different from the default migration table name of morph
const migrationsTableName = "db_config_migrations"

// The timeout value for each migration file to run.
const migrationsTimeoutInSeconds = 100000

// Advisory transaction lock key serializing writes to the Configurations table
// so concurrent pods do not collide on its UNIQUE (active) constraint.
const configPersistLockKey = "mm-config-persist"

// DatabaseStore is a config store backed by a database.
// Not to be used directly. Only to be used as a backing store for config.Store
type DatabaseStore struct {
	originalDsn    string
	driverName     string
	dataSourceName string
	db             *sqlx.DB
}

// NewDatabaseStore creates a new instance of a config store backed by the given database.
func NewDatabaseStore(dsn string) (ds *DatabaseStore, err error) {
	driverName, dataSourceName, err := parseDSN(dsn)
	if err != nil {
		return nil, errors.Wrap(err, "invalid DSN")
	}

	db, err := sqlx.Open(driverName, dataSourceName)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to connect to %s database", driverName)
	}
	// Set conservative connection configuration for configuration database.
	db.SetMaxIdleConns(0)
	db.SetMaxOpenConns(2)

	defer func() {
		if err != nil {
			db.Close()
		}
	}()

	ds = &DatabaseStore{
		driverName:     driverName,
		originalDsn:    dsn,
		dataSourceName: dataSourceName,
		db:             db,
	}
	if err = ds.initializeConfigurationsTable(); err != nil {
		err = errors.Wrap(err, "failed to initialize")
		return nil, err
	}

	return ds, nil
}

// initializeConfigurationsTable ensures the requisite tables in place to form the backing store.
func (ds *DatabaseStore) initializeConfigurationsTable() error {
	assetsList, err := assets.ReadDir(filepath.Join("migrations", ds.driverName))
	if err != nil {
		return err
	}

	assetNamesForDriver := make([]string, len(assetsList))
	for i, entry := range assetsList {
		assetNamesForDriver[i] = entry.Name()
	}

	src, err := mbindata.WithInstance(&mbindata.AssetSource{
		Names: assetNamesForDriver,
		AssetFunc: func(name string) ([]byte, error) {
			return assets.ReadFile(filepath.Join("migrations", ds.driverName, name))
		},
	})
	if err != nil {
		return err
	}

	var driver drivers.Driver
	switch ds.driverName {
	case model.DatabaseDriverPostgres:
		driver, err = ps.WithInstance(ds.db.DB)
	default:
		err = fmt.Errorf("unsupported database type %s for migration", ds.driverName)
	}
	if err != nil {
		return err
	}

	opts := []morph.EngineOption{
		morph.WithLock("mm-config-lock-key"),
		morph.SetMigrationTableName(migrationsTableName),
		morph.SetStatementTimeoutInSeconds(migrationsTimeoutInSeconds),
	}
	engine, err := morph.New(context.Background(), driver, src, opts...)
	if err != nil {
		return err
	}
	defer engine.Close()

	return engine.ApplyAll()
}

// parseDSN parses a PostgreSQL connection string and validates the scheme.
//
// Accepts postgres:// or postgresql:// schemes and returns the postgres driver
// name along with the DSN unmodified.
func parseDSN(dsn string) (string, string, error) {
	// Treat the DSN as the URL that it is.
	scheme, _, found := strings.Cut(dsn, "://")
	if !found {
		return "", "", errors.New("failed to parse DSN as URL")
	}

	switch scheme {
	case "postgres", "postgresql":
		return model.DatabaseDriverPostgres, dsn, nil
	default:
		return "", "", errors.Errorf("unsupported scheme %s", scheme)
	}
}

// Set replaces the current configuration in its entirety and updates the backing store.
func (ds *DatabaseStore) Set(newCfg *model.Config) error {
	return ds.persist(newCfg)
}

// setIfActiveID persists newCfg only if the active row's Id still matches expectedActiveID
// (empty string expects no active row). Returns swapped=false without modifying the database
// when another writer has already changed the active configuration.
func (ds *DatabaseStore) setIfActiveID(expectedActiveID string, newCfg *model.Config) (bool, error) {
	return ds.persistConditional(newCfg, &expectedActiveID)
}

// persist writes the configuration to the configured database.
func (ds *DatabaseStore) persist(cfg *model.Config) error {
	_, err := ds.persistConditional(cfg, nil)
	return err
}

// persistConditional writes the configuration to the configured database.
// When expectedActiveID is non-nil, the write only proceeds if the active row's Id still matches it.
func (ds *DatabaseStore) persistConditional(cfg *model.Config, expectedActiveID *string) (bool, error) {
	b, err := marshalConfig(cfg)
	if err != nil {
		return false, errors.Wrap(err, "failed to serialize")
	}

	value := string(b)
	sum := sha256.Sum256(b)

	// Fast path for unconditional writes: skip opening a transaction when the active SHA already matches.
	if expectedActiveID == nil {
		var oldValue string
		row := ds.db.QueryRow("SELECT COALESCE(SHA, '') FROM Configurations WHERE Active")
		if err = row.Scan(&oldValue); err != nil && err != sql.ErrNoRows {
			return false, errors.Wrap(err, "failed to query active configuration")
		}

		oldSum, decErr := hex.DecodeString(strings.TrimSpace(oldValue))
		if decErr != nil {
			return false, errors.Wrap(decErr, "could not encode value")
		}

		if bytes.Equal(oldSum, sum[0:]) {
			return true, nil
		}
	}

	tx, err := ds.db.Beginx()
	if err != nil {
		return false, errors.Wrap(err, "failed to begin transaction")
	}
	defer func() {
		// Rollback after Commit just returns sql.ErrTxDone.
		if err = tx.Rollback(); err != nil && err != sql.ErrTxDone {
			mlog.Error("Failed to rollback configuration transaction", mlog.Err(err))
		}
	}()

	if _, err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext($1))", configPersistLockKey); err != nil {
		return false, errors.Wrap(err, "failed to acquire configuration lock")
	}

	var currentID, currentSHA string
	row := tx.QueryRow("SELECT Id, COALESCE(SHA, '') FROM Configurations WHERE Active")
	if err = row.Scan(&currentID, &currentSHA); err != nil && err != sql.ErrNoRows {
		return false, errors.Wrap(err, "failed to query active configuration")
	}

	if expectedActiveID != nil && currentID != *expectedActiveID {
		return false, nil
	}

	oldSum, err := hex.DecodeString(strings.TrimSpace(currentSHA))
	if err != nil {
		return false, errors.Wrap(err, "could not encode value")
	}
	if bytes.Equal(oldSum, sum[0:]) {
		return true, nil
	}

	if _, err := tx.Exec("UPDATE Configurations SET Active = NULL WHERE Active"); err != nil {
		return false, errors.Wrap(err, "failed to deactivate current configuration")
	}

	params := map[string]any{
		"id":        model.NewId(),
		"value":     value,
		"create_at": model.GetMillis(),
		"key":       "ConfigurationId",
		"sha":       hex.EncodeToString(sum[0:]),
	}

	if _, err := tx.NamedExec("INSERT INTO Configurations (Id, Value, CreateAt, Active, SHA) VALUES (:id, :value, :create_at, TRUE, :sha)", params); err != nil {
		return false, errors.Wrap(err, "failed to record new configuration")
	}

	if err := tx.Commit(); err != nil {
		return false, errors.Wrap(err, "failed to commit transaction")
	}

	return true, nil
}

// loadWithID returns the active configuration bytes and its row Id (empty when no active row exists).
func (ds *DatabaseStore) loadWithID() ([]byte, string, error) {
	var activeID string
	var configurationData []byte

	row := ds.db.QueryRow("SELECT Id, Value FROM Configurations WHERE Active")
	if err := row.Scan(&activeID, &configurationData); err != nil && err != sql.ErrNoRows {
		return nil, "", errors.Wrap(err, "failed to query active configuration")
	}

	// Initialize from the default config if no active configuration could be found.
	if len(configurationData) == 0 {
		configWithDB := model.Config{}
		configWithDB.SqlSettings.DriverName = new(ds.driverName)
		configWithDB.SqlSettings.DataSource = new(ds.dataSourceName)
		data, err := json.Marshal(configWithDB)
		return data, "", err
	}

	return configurationData, activeID, nil
}

// Load updates the current configuration from the backing store.
func (ds *DatabaseStore) Load() ([]byte, error) {
	data, _, err := ds.loadWithID()
	return data, err
}

// GetFile fetches the contents of a previously persisted configuration file.
func (ds *DatabaseStore) GetFile(name string) ([]byte, error) {
	query, args, err := sqlx.Named("SELECT Data FROM ConfigurationFiles WHERE Name = :name", map[string]any{
		"name": name,
	})
	if err != nil {
		return nil, err
	}

	var data []byte
	row := ds.db.QueryRowx(ds.db.Rebind(query), args...)
	if err = row.Scan(&data); err != nil {
		return nil, errors.Wrapf(err, "failed to scan data from row for %s", name)
	}

	return data, nil
}

// SetFile sets or replaces the contents of a configuration file.
func (ds *DatabaseStore) SetFile(name string, data []byte) error {
	params := map[string]any{
		"name":      name,
		"data":      data,
		"create_at": model.GetMillis(),
		"update_at": model.GetMillis(),
	}

	result, err := ds.db.NamedExec("UPDATE ConfigurationFiles SET Data = :data, UpdateAt = :update_at WHERE Name = :name", params)
	if err != nil {
		return errors.Wrapf(err, "failed to update row for %s", name)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return errors.Wrapf(err, "failed to count rows affected for %s", name)
	} else if count > 0 {
		return nil
	}

	_, err = ds.db.NamedExec("INSERT INTO ConfigurationFiles (Name, Data, CreateAt, UpdateAt) VALUES (:name, :data, :create_at, :update_at)", params)
	if err != nil {
		return errors.Wrapf(err, "failed to insert row for %s", name)
	}

	return nil
}

// HasFile returns true if the given file was previously persisted.
func (ds *DatabaseStore) HasFile(name string) (bool, error) {
	query, args, err := sqlx.Named("SELECT COUNT(*) FROM ConfigurationFiles WHERE Name = :name", map[string]any{
		"name": name,
	})
	if err != nil {
		return false, err
	}

	var count int64
	row := ds.db.QueryRowx(ds.db.Rebind(query), args...)
	if err = row.Scan(&count); err != nil {
		return false, errors.Wrapf(err, "failed to scan count of rows for %s", name)
	}

	return count != 0, nil
}

// RemoveFile remoevs a previously persisted configuration file.
func (ds *DatabaseStore) RemoveFile(name string) error {
	_, err := ds.db.NamedExec("DELETE FROM ConfigurationFiles WHERE Name = :name", map[string]any{
		"name": name,
	})
	if err != nil {
		return errors.Wrapf(err, "failed to remove row for %s", name)
	}

	return nil
}

// String returns the path to the database backing the config, masking the password.
func (ds *DatabaseStore) String() string {
	// This is called during the running of MM, so we expect the parsing of DSN
	// to be successful.
	sanitized, _ := model.SanitizeDataSource(ds.driverName, ds.originalDsn)
	return sanitized
}

// Close cleans up resources associated with the store.
func (ds *DatabaseStore) Close() error {
	return ds.db.Close()
}

// removes configurations from database if they are older than threshold,
// keeping the active configuration and the last 5 most recent ones.
func (ds *DatabaseStore) cleanUp(thresholdCreateAt int64) error {
	query := `
		DELETE FROM Configurations
		WHERE CreateAt < :timestamp
			AND (Active IS NULL OR Active = false)
			AND ID NOT IN (
				SELECT ID
				FROM Configurations
				ORDER BY CreateAt DESC
				LIMIT 5
			)
	`

	if _, err := ds.db.NamedExec(query, map[string]any{"timestamp": thresholdCreateAt}); err != nil {
		return errors.Wrap(err, "unable to clean Configurations table")
	}

	return nil
}

// getHistory returns the saved configurations, newest first, and the value of each.
func (ds *DatabaseStore) getHistory(offset, limit int) ([]*model.ConfigHistoryEntry, [][]byte, error) {
	// The active configuration is the newest one, even when another was saved in the same millisecond.
	query := `
		SELECT Id, CreateAt, COALESCE(Active, FALSE) AS Active, Value
		FROM Configurations
		ORDER BY COALESCE(Active, FALSE) DESC, CreateAt DESC, Id DESC
		LIMIT $1 OFFSET $2
	`

	var rows []struct {
		model.ConfigHistoryEntry
		Value []byte
	}
	if err := ds.db.Select(&rows, query, limit, offset); err != nil {
		return nil, nil, errors.Wrap(err, "failed to query configurations")
	}

	entries := make([]*model.ConfigHistoryEntry, len(rows))
	values := make([][]byte, len(rows))
	for i := range rows {
		entries[i] = &rows[i].ConfigHistoryEntry
		values[i] = rows[i].Value
	}

	return entries, values, nil
}

// getHistoricalConfig returns the value of the saved configuration with the given id.
func (ds *DatabaseStore) getHistoricalConfig(id string) ([]byte, error) {
	var value []byte
	if err := ds.db.Get(&value, "SELECT Value FROM Configurations WHERE Id = $1", id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrHistoricalConfigNotFound
		}
		return nil, errors.Wrapf(err, "failed to query configuration %s", id)
	}

	return value, nil
}
