// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package database

import (
	"strconv"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
)

const (
	poolSaturatedPercent = 90

	databaseDriverMySQL      = "mysql"
	postgresMigrationDocsURL = "https://docs.mattermost.com/administration-guide/manage/admin/postgres-migration.html"
)

// postgresMinimums lists, newest release first, the oldest PostgreSQL major version each
// Mattermost release requires. It mirrors minimumRequiredPostgresVersion in sqlstore at each
// release tag. When model.MinimumPostgresMajorVersion changes, add an entry for the release
// that ships it; TestMinimumPostgres fails until you do. The test can't check that release:
// master reports the last branched release until its version is bumped.
var postgresMinimums = []struct {
	since    versions.Line
	postgres int
}{
	{versions.Line{Major: 12, Minor: 0}, 15},
	{versions.Line{Major: 11, Minor: 0}, 14},
	{versions.Line{Major: 10, Minor: 6}, 13},
	{versions.Line{Major: 8, Minor: 0}, 11},
	{versions.Line{Major: 6, Minor: 0}, 10},
}

// minimumPostgres returns the oldest PostgreSQL major version serverVersion requires. An
// unknown server version is held to this build's minimum.
func minimumPostgres(serverVersion string) int {
	v, ok := versions.ParseLine(serverVersion)
	if !ok {
		return model.MinimumPostgresMajorVersion
	}
	for _, m := range postgresMinimums {
		if v.Compare(m.since) >= 0 {
			return m.postgres
		}
	}
	return postgresMinimums[len(postgresMinimums)-1].postgres
}

var dbPostgresUnsupported = healthcheck.Rule{
	Code:          "DB_POSTGRES_UNSUPPORTED",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.db_postgres_unsupported.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_postgres_unsupported.remediation"),
	DocsURL:       "https://docs.mattermost.com/deployment-guide/software-hardware-requirements.html",
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "Database.Version",
	Eval:          healthcheck.Single(evalDBPostgresUnsupported),
}

var dbMySQLUnsupported = healthcheck.Rule{
	Code:          "DB_MYSQL_UNSUPPORTED",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.db_mysql_unsupported.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_mysql_unsupported.remediation"),
	DocsURL:       postgresMigrationDocsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "Database.Type",
	Eval:          healthcheck.Single(evalDBMySQLUnsupported),
}

var dbPoolSaturated = healthcheck.Rule{
	Code:          "DB_POOL_SATURATED",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.db_pool_saturated.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_pool_saturated.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       maxOpenConnsSubject,
	EvalNode:      healthcheck.SingleNode(evalDBPoolSaturated),
}

var dbReplicaUnused = healthcheck.Rule{
	Code:          "DB_REPLICA_UNUSED",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.db_replica_unused.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_replica_unused.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityProbe,
	Subject:       dataSourceReplicasSubject,
	// The store ignores replicas without a license.
	Eval: healthcheck.Licensed(healthcheck.AnyLicense, healthcheck.Single(evalDBReplicaUnused)),
}

func evalDBPostgresUnsupported(s *healthcheck.Snapshot) healthcheck.Result {
	diag, ok := s.LeaderDiag(model.SectionDatabaseIdentity)
	if !ok || diag.Database.Version == nil {
		return s.LeaderUnavailable(model.SectionDatabaseIdentity)
	}
	if diag.Database.Type == nil {
		return unknownDiagnostics()
	}
	// Packets from servers that predate the Postgres-only requirement can report MySQL,
	// which DB_MYSQL_UNSUPPORTED reports instead.
	if *diag.Database.Type != model.DatabaseDriverPostgres {
		return healthcheck.Resolved()
	}

	version := *diag.Database.Version
	major, ok := versions.Major(version)
	if !ok {
		return unknownDiagnostics()
	}

	minimum := minimumPostgres(s.Version.Current)
	if major >= minimum {
		return healthcheck.Resolved()
	}
	return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_postgres_unsupported.message")).
		WithDetail("version", version).
		WithDetail("minimum", strconv.Itoa(minimum))
}

// evalDBMySQLUnsupported fires only on packets: Mattermost v11 and later do not start on MySQL.
func evalDBMySQLUnsupported(s *healthcheck.Snapshot) healthcheck.Result {
	diag, ok := s.LeaderDiag(model.SectionDatabaseIdentity)
	if !ok {
		return s.LeaderUnavailable(model.SectionDatabaseIdentity)
	}
	if diag.Database.Type == nil {
		return unknownDiagnostics()
	}
	if *diag.Database.Type != databaseDriverMySQL {
		return healthcheck.Resolved()
	}
	return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_mysql_unsupported.message"))
}

func evalDBPoolSaturated(s *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
	maxOpen, ok := maxOpenConns(s)
	if !ok {
		return unknownConfig()
	}
	if maxOpen <= 0 {
		return healthcheck.Resolved()
	}

	diag, ok := n.SectionDiag(model.SectionDatabasePool)
	if !ok || diag.Database.MasterConnectionsInUse == nil {
		return unknownDiagnostics()
	}

	inUse := *diag.Database.MasterConnectionsInUse
	percent := 100 * float64(inUse) / float64(maxOpen)
	if percent < poolSaturatedPercent {
		return healthcheck.Resolved().WithValue(percent)
	}

	return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_pool_saturated.message")).
		WithDetail("in_use", strconv.Itoa(inUse)).
		WithDetail("max_open", strconv.Itoa(maxOpen)).
		WithDetail("percent", strconv.FormatFloat(percent, 'f', 0, 64)).
		WithValue(percent)
}

func evalDBReplicaUnused(s *healthcheck.Snapshot) healthcheck.Result {
	cfg, ok := s.ConfigRoot()
	if !ok {
		return unknownConfig()
	}
	if len(cfg.SqlSettings.DataSourceReplicas) == 0 {
		return healthcheck.Resolved()
	}

	diag, ok := s.LeaderDiag(model.SectionDatabasePool)
	switch {
	case !ok || diag.Database.ReplicasOnline == nil:
		return unknownDiagnostics()
	case *diag.Database.ReplicasOnline == 0:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_replica_unused.message"))
	default:
		return healthcheck.Resolved()
	}
}
