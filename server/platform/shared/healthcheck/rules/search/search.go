// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package search

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/hosts"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/probes"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
)

func init() {
	healthcheck.Register(
		esLocalhostURL,
		esServerError,
		searchUnavailable,
		scaleESRequired,
		scaleESRecommended,
		esLiveBatchSync,
		esLiveBatchTooHigh,
		esVersionUnsupported,
		esMissingICU,
		esCJKPluginsMissing,
		esSkipTLSVerify,
	)
}

const (
	searchConsolePath = "/admin_console/environment/elasticsearch"
	searchDocsURL     = "https://mattermost.com/pl/setup-elasticsearch"

	connectionURLSubject   = "ElasticsearchSettings.ConnectionURL"
	enableSearchingSubject = "ElasticsearchSettings.EnableSearching"
	liveBatchSubject       = "ElasticsearchSettings.LiveIndexingBatchSize"

	scaleRecommendedPosts = 2_500_000
	scaleRequiredPosts    = 5_000_000
	maxLiveBatchSize      = 100
)

// Mirrors the enterprise elasticsearch/opensearch Min/MaxVersion constants, which this package cannot import.
var supportedMajors = map[string]struct{ min, max int }{
	model.ElasticsearchSettingsESBackend: {8, 9},
	model.ElasticsearchSettingsOSBackend: {2, 3},
}

// Mirrors the enterprise common.HasAnalysisPlugin: AWS OpenSearch Service reports plugins it installs
// through associate-package with an "opensearch-" prefix.
var analysisPluginPrefixes = []string{"", "opensearch-"}

var cjkPlugins = []string{"analysis-nori", "analysis-kuromoji", "analysis-smartcn"}

var esLocalhostURL = healthcheck.Rule{
	Code:          "ES_LOCALHOST_URL",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.es_localhost_url.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_localhost_url.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       connectionURLSubject,
	Eval:          whenIndexing(evalESLocalhostURL),
}

var esServerError = healthcheck.Rule{
	Code:          "ES_SERVER_ERROR",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.es_server_error.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_server_error.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityProbe,
	Subject:       connectionURLSubject,
	Eval:          healthcheck.Licensed(healthcheck.FeatureElasticsearch, healthcheck.Single(evalESServerError)),
}

var searchUnavailable = healthcheck.Rule{
	Code:          "SEARCH_UNAVAILABLE",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.search_unavailable.title"),
	RemediationID: healthcheck.TranslationId("health.rule.search_unavailable.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "SqlSettings.DisableDatabaseSearch",
	Eval:          healthcheck.Single(evalSearchUnavailable),
}

var scaleESRequired = healthcheck.Rule{
	Code:          "SCALE_ES_REQUIRED",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.scale_es_required.title"),
	RemediationID: healthcheck.TranslationId("health.rule.scale_es_required.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       enableSearchingSubject,
	Eval:          healthcheck.Licensed(healthcheck.FeatureElasticsearch, healthcheck.Single(evalScaleESRequired)),
}

var scaleESRecommended = healthcheck.Rule{
	Code:          "SCALE_ES_RECOMMENDED",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.scale_es_recommended.title"),
	RemediationID: healthcheck.TranslationId("health.rule.scale_es_recommended.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       enableSearchingSubject,
	Eval:          healthcheck.Licensed(healthcheck.FeatureElasticsearch, healthcheck.Single(evalScaleESRecommended)),
}

var esLiveBatchSync = healthcheck.Rule{
	Code:          "ES_LIVE_BATCH_SYNC",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.es_live_batch_sync.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_live_batch_sync.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       liveBatchSubject,
	Eval:          whenIndexing(evalESLiveBatchSync),
}

var esLiveBatchTooHigh = healthcheck.Rule{
	Code:          "ES_LIVE_BATCH_TOO_HIGH",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.es_live_batch_too_high.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_live_batch_too_high.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       liveBatchSubject,
	Eval:          whenIndexing(evalESLiveBatchTooHigh),
}

var esVersionUnsupported = healthcheck.Rule{
	Code:          "ES_VERSION_UNSUPPORTED",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.es_version_unsupported.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_version_unsupported.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ElasticsearchSettings.Backend",
	Eval:          whenIndexing(evalESVersionUnsupported),
}

var esMissingICU = healthcheck.Rule{
	Code:          "ES_MISSING_ICU",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.es_missing_icu.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_missing_icu.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       connectionURLSubject,
	Eval:          whenIndexing(evalESMissingICU),
}

var esCJKPluginsMissing = healthcheck.Rule{
	Code:          "ES_CJK_PLUGINS_MISSING",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.es_cjk_plugins_missing.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_cjk_plugins_missing.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ElasticsearchSettings.EnableCJKAnalyzers",
	Eval:          whenIndexing(evalESCJKPluginsMissing),
}

var esSkipTLSVerify = healthcheck.Rule{
	Code:          "ES_SKIP_TLS_VERIFY",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.es_skip_tls_verify.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_skip_tls_verify.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ElasticsearchSettings.SkipTLSVerification",
	Eval:          whenIndexing(evalESSkipTLSVerify),
}

func unknownConfig() healthcheck.Result {
	return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
}

func unknownDiag() healthcheck.Result {
	return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
}

// whenIndexing resolves the rule while Elasticsearch is unlicensed or indexing is off.
func whenIndexing(check func(*healthcheck.Snapshot) healthcheck.Result) func(*healthcheck.Snapshot) []healthcheck.Result {
	return healthcheck.Licensed(healthcheck.FeatureElasticsearch, healthcheck.Gate(indexingEnabled, healthcheck.ReasonConfigUnavailable, check))
}

func indexingEnabled(s *healthcheck.Snapshot) (bool, bool) {
	return s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ElasticsearchSettings.EnableIndexing })
}

func databaseSearchDisabled(s *healthcheck.Snapshot) (bool, bool) {
	return s.ConfigBool(func(cfg *model.Config) *bool { return cfg.SqlSettings.DisableDatabaseSearch })
}

func searchingEnabled(s *healthcheck.Snapshot) (bool, bool) {
	return s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ElasticsearchSettings.EnableSearching })
}

func connectionURL(s *healthcheck.Snapshot) (string, bool) {
	return s.ConfigString(func(cfg *model.Config) *string { return cfg.ElasticsearchSettings.ConnectionURL })
}

func evalESLocalhostURL(s *healthcheck.Snapshot) healthcheck.Result {
	clustered, ok := s.ClusterEnabled()
	if !ok {
		return unknownConfig()
	}
	if !clustered {
		return healthcheck.Resolved()
	}
	// Without the license the cluster never starts, so a local Elasticsearch serves the only node.
	clusterLicensed, ok := s.LicenseAllows(healthcheck.FeatureCluster)
	if !ok {
		return healthcheck.Unknown(healthcheck.ReasonLicenseUnavailable)
	}
	if !clusterLicensed {
		return healthcheck.Resolved()
	}

	connURL, ok := connectionURL(s)
	if !ok {
		return unknownConfig()
	}

	u, err := url.Parse(connURL)
	if err != nil || !hosts.IsLocal(u.Hostname()) {
		return healthcheck.Resolved()
	}

	return healthcheck.Firing(healthcheck.TranslationId("health.rule.es_localhost_url.message")).WithDetail("host", u.Hostname())
}

func evalESServerError(s *healthcheck.Snapshot) healthcheck.Result {
	return probes.Eval(s, esProbe, esServerErrorMessage(s), healthcheck.TranslationId("health.rule.es_server_error.message.partial"))
}

// A disabled status means the node does not use the search engine, so it counts as passing.
func esProbe(n *healthcheck.NodeSnapshot) (status, probeErr string) {
	diag, ok := n.SectionDiag(model.SectionSearchProbe)
	if !ok {
		return "", ""
	}

	if diag.ElasticSearch.Status == model.StatusDisabled {
		return model.StatusOk, ""
	}
	return diag.ElasticSearch.Status, probes.MaskURLCredentials(diag.ElasticSearch.Error)
}

// esServerErrorMessage says search is fully down when Elasticsearch serves search and there is no database fallback.
func esServerErrorMessage(s *healthcheck.Snapshot) string {
	searching, _ := searchingEnabled(s)
	if dbDisabled, _ := databaseSearchDisabled(s); dbDisabled && searching {
		return healthcheck.TranslationId("health.rule.es_server_error.message.no_fallback")
	}
	return healthcheck.TranslationId("health.rule.es_server_error.message")
}

// evalSearchUnavailable fires when neither the database nor Elasticsearch serves search.
func evalSearchUnavailable(s *healthcheck.Snapshot) healthcheck.Result {
	dbDisabled, ok := databaseSearchDisabled(s)
	if !ok {
		return unknownConfig()
	}
	if !dbDisabled {
		return healthcheck.Resolved()
	}

	searching, ok := searchingEnabled(s)
	if !ok {
		return unknownConfig()
	}
	// The server does not activate Elasticsearch without the license, so EnableSearching alone serves nothing.
	licensed, licenseKnown := s.LicenseAllows(healthcheck.FeatureElasticsearch)
	switch {
	case searching && !licenseKnown:
		return healthcheck.Unknown(healthcheck.ReasonLicenseUnavailable)
	case searching && licensed:
		return healthcheck.Resolved()
	case licenseKnown && !licensed:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.search_unavailable.message.unlicensed"))
	default:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.search_unavailable.message"))
	}
}

// evalScale fires when fires(posts) holds while search runs against the database.
func evalScale(s *healthcheck.Snapshot, messageID string, fires func(posts int64) bool) healthcheck.Result {
	searching, ok := searchingEnabled(s)
	if !ok {
		return unknownConfig()
	}
	if searching {
		return healthcheck.Resolved()
	}

	// SEARCH_UNAVAILABLE owns the case where database search is disabled too.
	dbDisabled, ok := databaseSearchDisabled(s)
	if !ok {
		return unknownConfig()
	}
	if dbDisabled {
		return healthcheck.Resolved()
	}

	posts, ok := s.Stat(func(stats *model.SupportPacketStats) *int64 { return stats.Posts })
	if !ok {
		return healthcheck.Unknown(healthcheck.ReasonStatsUnavailable)
	}

	if fires(posts) {
		return healthcheck.Firing(messageID).WithDetail("posts", strconv.FormatInt(posts, 10)).WithValue(float64(posts))
	}

	return healthcheck.Resolved().WithValue(float64(posts))
}

func evalScaleESRequired(s *healthcheck.Snapshot) healthcheck.Result {
	return evalScale(s, healthcheck.TranslationId("health.rule.scale_es_required.message"), func(posts int64) bool {
		return posts > scaleRequiredPosts
	})
}

func evalScaleESRecommended(s *healthcheck.Snapshot) healthcheck.Result {
	return evalScale(s, healthcheck.TranslationId("health.rule.scale_es_recommended.message"), func(posts int64) bool {
		return posts > scaleRecommendedPosts && posts <= scaleRequiredPosts
	})
}

func liveBatchSize(s *healthcheck.Snapshot) (int, bool) {
	return s.ConfigInt(func(cfg *model.Config) *int { return cfg.ElasticsearchSettings.LiveIndexingBatchSize })
}

func evalESLiveBatchSync(s *healthcheck.Snapshot) healthcheck.Result {
	size, ok := liveBatchSize(s)
	switch {
	case !ok:
		return unknownConfig()
	case size <= 1:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.es_live_batch_sync.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalESLiveBatchTooHigh(s *healthcheck.Snapshot) healthcheck.Result {
	size, ok := liveBatchSize(s)
	switch {
	case !ok:
		return unknownConfig()
	case size > maxLiveBatchSize:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.es_live_batch_too_high.message")).WithDetail("size", strconv.Itoa(size))
	default:
		return healthcheck.Resolved()
	}
}

func evalESVersionUnsupported(s *healthcheck.Snapshot) healthcheck.Result {
	diag, ok := s.LeaderDiag(model.SectionSearchEngine)
	if !ok {
		return unknownDiag()
	}

	backend, version := diag.ElasticSearch.Backend, diag.ElasticSearch.ServerVersion
	if version == "" {
		return healthcheck.Unknown(healthcheck.TranslationId("health.rule.es_version_unsupported.message.unavailable"))
	}

	supported, known := supportedMajors[backend]
	major, parsed := versions.Major(version)
	if !known || !parsed {
		return healthcheck.Unknown(healthcheck.TranslationId("health.rule.es_version_unsupported.message.unrecognized"))
	}

	if major >= supported.min && major <= supported.max {
		return healthcheck.Resolved()
	}

	messageID := healthcheck.TranslationId("health.rule.es_version_unsupported.message.too_old")
	if major > supported.max {
		messageID = healthcheck.TranslationId("health.rule.es_version_unsupported.message.too_new")
	}

	return healthcheck.Firing(messageID).
		WithDetail("backend", backend).
		WithDetail("version", version).
		WithDetail("min", strconv.Itoa(supported.min)).
		WithDetail("max", strconv.Itoa(supported.max))
}

// hasAnalysisPlugin reports whether plugins holds any of the named analysis plugins, with or without a prefix.
func hasAnalysisPlugin(plugins []string, names ...string) bool {
	for _, name := range names {
		for _, prefix := range analysisPluginPrefixes {
			if slices.Contains(plugins, prefix+name) {
				return true
			}
		}
	}
	return false
}

// leaderPlugins returns the search plugins the leader reported, or the Unknown result to return when
// the list was not collected.
func leaderPlugins(s *healthcheck.Snapshot, unavailableID string) ([]string, healthcheck.Result, bool) {
	// The plugin list is fetched only after the version, and an empty list is omitted from the packet.
	diag, ok := s.LeaderDiag(model.SectionSearchEngine)
	if !ok {
		return nil, unknownDiag(), false
	}
	if diag.ElasticSearch.ServerVersion == "" {
		return nil, healthcheck.Unknown(unavailableID), false
	}
	return diag.ElasticSearch.ServerPlugins, healthcheck.Result{}, true
}

func evalESMissingICU(s *healthcheck.Snapshot) healthcheck.Result {
	plugins, unknown, ok := leaderPlugins(s, healthcheck.TranslationId("health.rule.es_missing_icu.message.unavailable"))
	if !ok {
		return unknown
	}

	if hasAnalysisPlugin(plugins, "analysis-icu") {
		return healthcheck.Resolved()
	}

	return healthcheck.Firing(healthcheck.TranslationId("health.rule.es_missing_icu.message"))
}

// evalESCJKPluginsMissing reads the plugin list the server built the post index template from, which a
// failed plugin listing leaves empty.
func evalESCJKPluginsMissing(s *healthcheck.Snapshot) healthcheck.Result {
	cjk, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ElasticsearchSettings.EnableCJKAnalyzers })
	if !ok {
		return unknownConfig()
	}
	if !cjk {
		return healthcheck.Resolved()
	}

	plugins, unknown, ok := leaderPlugins(s, healthcheck.TranslationId("health.rule.es_cjk_plugins_missing.message.unavailable"))
	if !ok {
		return unknown
	}

	if hasAnalysisPlugin(plugins, cjkPlugins...) {
		return healthcheck.Resolved()
	}

	return healthcheck.Firing(healthcheck.TranslationId("health.rule.es_cjk_plugins_missing.message"))
}

func evalESSkipTLSVerify(s *healthcheck.Snapshot) healthcheck.Result {
	skip, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ElasticsearchSettings.SkipTLSVerification })
	if !ok {
		return unknownConfig()
	}

	connURL, ok := connectionURL(s)
	if !ok {
		return unknownConfig()
	}

	if skip && strings.HasPrefix(strings.ToLower(connURL), "https://") {
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.es_skip_tls_verify.message"))
	}

	return healthcheck.Resolved()
}
