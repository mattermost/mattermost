// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package database

import (
	"strconv"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

const (
	readReplicaUsers   = 2_000
	searchReplicaPosts = 2_000_000
	lowMaxOpenConns    = 75
	minNodeOpenConns   = 20
	lowMaxOpenUsers    = 1_000
	highQueryTimeout   = 60
)

var dbNoReadReplica = healthcheck.Rule{
	Code:          "DB_NO_READ_REPLICA",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.db_no_read_replica.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_no_read_replica.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       dataSourceReplicasSubject,
	// The store ignores replicas without a license.
	Eval: healthcheck.Licensed(healthcheck.AnyLicense, healthcheck.Single(evalDBNoReadReplica)),
}

var dbNoSearchReplica = healthcheck.Rule{
	Code:          "DB_NO_SEARCH_REPLICA",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.db_no_search_replica.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_no_search_replica.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       dataSourceSearchReplicasSubject,
	Eval:          healthcheck.Licensed(healthcheck.AnyLicense, healthcheck.Single(evalDBNoSearchReplica)),
}

var dbTraceOn = healthcheck.Rule{
	Code:          "DB_TRACE_ON",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.db_trace_on.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_trace_on.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "SqlSettings.Trace",
	Eval:          healthcheck.Single(evalDBTraceOn),
}

var dbMaxOpenConnsLow = healthcheck.Rule{
	Code:          "DB_MAX_OPEN_CONNS_LOW",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.db_max_open_conns_low.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_max_open_conns_low.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityTopology,
	Subject:       maxOpenConnsSubject,
	Eval:          healthcheck.Single(evalDBMaxOpenConnsLow),
}

var dbQueryTimeoutHigh = healthcheck.Rule{
	Code:          "DB_QUERY_TIMEOUT_HIGH",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.db_query_timeout_high.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_query_timeout_high.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "SqlSettings.QueryTimeout",
	Eval:          healthcheck.Single(evalDBQueryTimeoutHigh),
}

var dbIdleExceedsOpen = healthcheck.Rule{
	Code:          "DB_IDLE_EXCEEDS_OPEN",
	Area:          model.AreaDatabase,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.db_idle_exceeds_open.title"),
	RemediationID: healthcheck.TranslationId("health.rule.db_idle_exceeds_open.remediation"),
	DocsURL:       databaseDocsURL,
	ConsolePath:   databaseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "SqlSettings.MaxIdleConns",
	Eval:          healthcheck.Single(evalDBIdleExceedsOpen),
}

func evalDBNoReadReplica(s *healthcheck.Snapshot) healthcheck.Result {
	cfg, ok := s.ConfigRoot()
	if !ok {
		return unknownConfig()
	}
	if len(cfg.SqlSettings.DataSourceReplicas) > 0 {
		return healthcheck.Resolved()
	}

	users, ok := s.RegisteredUsers()
	if !ok {
		return unknownStats()
	}
	if users < readReplicaUsers {
		return healthcheck.Resolved().WithValue(float64(users))
	}

	return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_no_read_replica.message")).
		WithDetail("users", strconv.FormatInt(users, 10)).
		WithValue(float64(users))
}

func evalDBNoSearchReplica(s *healthcheck.Snapshot) healthcheck.Result {
	cfg, ok := s.ConfigRoot()
	if !ok {
		return unknownConfig()
	}
	if len(cfg.SqlSettings.DataSourceSearchReplicas) > 0 {
		return healthcheck.Resolved()
	}

	searching, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ElasticsearchSettings.EnableSearching })
	if !ok {
		return unknownConfig()
	}
	// The server does not activate Elasticsearch without the license, so search then stays on the database.
	esLicensed, _ := s.LicenseAllows(healthcheck.FeatureElasticsearch)
	if searching && esLicensed {
		return healthcheck.Resolved()
	}

	disabled, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.SqlSettings.DisableDatabaseSearch })
	if !ok {
		return unknownConfig()
	}
	if disabled {
		return healthcheck.Resolved()
	}

	posts, ok := s.Stat(func(stats *model.SupportPacketStats) *int64 { return stats.Posts })
	if !ok {
		return unknownStats()
	}
	if posts < searchReplicaPosts {
		return healthcheck.Resolved().WithValue(float64(posts))
	}

	messageID := healthcheck.TranslationId("health.rule.db_no_search_replica.message")
	if esLicensed {
		messageID = healthcheck.TranslationId("health.rule.db_no_search_replica.message.elasticsearch")
	}

	return healthcheck.Firing(messageID).
		WithDetail("posts", strconv.FormatInt(posts, 10)).
		WithValue(float64(posts))
}

func evalDBTraceOn(s *healthcheck.Snapshot) healthcheck.Result {
	trace, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.SqlSettings.Trace })
	switch {
	case !ok:
		return unknownConfig()
	case trace:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_trace_on.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalDBMaxOpenConnsLow(s *healthcheck.Snapshot) healthcheck.Result {
	maxOpen, ok := maxOpenConns(s)
	if !ok {
		return unknownConfig()
	}
	// Zero or less means no limit.
	if maxOpen <= 0 || maxOpen >= lowMaxOpenConns {
		return healthcheck.Resolved()
	}

	users, ok := s.RegisteredUsers()
	if !ok {
		return unknownStats()
	}
	if users < lowMaxOpenUsers {
		return healthcheck.Resolved().WithValue(float64(users))
	}

	nodes, unknown := connectedNodes(s)
	if unknown != nil {
		return *unknown
	}
	// Nodes share the load, but each one still needs enough connections for its own bursts.
	if maxOpen >= minNodeOpenConns && maxOpen*nodes >= lowMaxOpenConns {
		return healthcheck.Resolved().WithValue(float64(users))
	}

	messageID := healthcheck.TranslationId("health.rule.db_max_open_conns_low.message")
	if nodes > 1 {
		messageID = healthcheck.TranslationId("health.rule.db_max_open_conns_low.message.clustered")
	}
	result := healthcheck.Firing(messageID).
		WithDetail("users", strconv.FormatInt(users, 10)).
		WithDetail("max_open", strconv.Itoa(maxOpen)).
		WithValue(float64(users))
	if nodes > 1 {
		result = result.WithDetail("nodes", strconv.Itoa(nodes))
	}
	return result
}

// connectedNodes returns 1 without a running cluster, or a non-nil result when the count is unknown.
// It leaves out nodes that are only registered in the database, because a crashed node stays there for a while.
func connectedNodes(s *healthcheck.Snapshot) (int, *healthcheck.Result) {
	enabled, ok := s.ClusterEnabled()
	if !ok {
		return 0, new(unknownConfig())
	}
	if !enabled {
		return 1, nil
	}

	licensed, ok := s.LicenseAllows(healthcheck.FeatureCluster)
	if !ok {
		return 0, new(healthcheck.Unknown(healthcheck.ReasonLicenseUnavailable))
	}
	if !licensed {
		return 1, nil
	}

	diag, ok := s.LeaderDiag(model.SectionCluster)
	if !ok || diag.Cluster.NumberOfConnectedNodes == nil {
		return 0, new(s.LeaderUnavailable(model.SectionCluster))
	}
	return max(*diag.Cluster.NumberOfConnectedNodes, 1), nil
}

func evalDBQueryTimeoutHigh(s *healthcheck.Snapshot) healthcheck.Result {
	timeout, ok := s.ConfigInt(func(cfg *model.Config) *int { return cfg.SqlSettings.QueryTimeout })
	switch {
	case !ok:
		return unknownConfig()
	case timeout >= highQueryTimeout:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_query_timeout_high.message")).
			WithDetail("timeout", strconv.Itoa(timeout))
	default:
		return healthcheck.Resolved()
	}
}

func evalDBIdleExceedsOpen(s *healthcheck.Snapshot) healthcheck.Result {
	maxOpen, ok := maxOpenConns(s)
	if !ok {
		return unknownConfig()
	}

	maxIdle, ok := s.ConfigInt(func(cfg *model.Config) *int { return cfg.SqlSettings.MaxIdleConns })
	switch {
	case !ok:
		return unknownConfig()
	case maxIdle > maxOpen:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.db_idle_exceeds_open.message")).
			WithDetail("max_idle", strconv.Itoa(maxIdle)).
			WithDetail("max_open", strconv.Itoa(maxOpen))
	default:
		return healthcheck.Resolved()
	}
}
