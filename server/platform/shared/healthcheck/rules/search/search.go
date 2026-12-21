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
		esVersionSupportEnding,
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

// MajorRange is the oldest and newest major version of a search backend that a Mattermost
// release supports.
type MajorRange struct {
	Min, Max int
}

func (r MajorRange) supports(major int) bool {
	return major >= r.Min && major <= r.Max
}

// searchSupport is the range of major versions Mattermost supports from release since on.
type searchSupport struct {
	since versions.Release
	MajorRange
}

func release(major, minor, patch int64) versions.Release {
	return versions.Release{Line: versions.Line{Major: major, Minor: minor}, Patch: patch}
}

// searchSupportTable lists, newest release first, the major versions of each backend a Mattermost
// release supports; releases older than the last entry are judged by it. It comes from the
// changelogs and deprecation notices, checked against the enterprise elasticsearch and opensearch
// Min/MaxVersion constants at each release, which this package cannot import. Enterprise tests
// fail when those constants match no entry for the current release or a later one. Add the entry
// in the release that announces a drop, so servers warn before the upgrade.
//
// The docs give Elasticsearch 7.17 as the floor, but the server compares major versions only, and
// so does this table. OpenSearch was beta from 9.11 until an undocumented release; the versions the
// code allowed count as supported.
var searchSupportTable = map[string][]searchSupport{
	model.ElasticsearchSettingsESBackend: {
		{since: release(11, 7, 0), MajorRange: MajorRange{Min: 8, Max: 9}},
		// 11.0 to 11.6 branched before Elasticsearch 9 support reached the 10.11 patches.
		{since: release(11, 0, 0), MajorRange: MajorRange{Min: 7, Max: 8}},
		{since: release(10, 11, 15), MajorRange: MajorRange{Min: 7, Max: 9}},
		{since: release(9, 11, 0), MajorRange: MajorRange{Min: 7, Max: 8}},
	},
	model.ElasticsearchSettingsOSBackend: {
		{since: release(12, 0, 0), MajorRange: MajorRange{Min: 2, Max: 3}},
		{since: release(11, 9, 0), MajorRange: MajorRange{Min: 1, Max: 3}},
		{since: release(9, 11, 0), MajorRange: MajorRange{Min: 1, Max: 2}},
	},
}

// supportFrom returns, newest release first, the entries newer than running followed by the entry
// that covers running.
func supportFrom(entries []searchSupport, running versions.Release) []searchSupport {
	for i, entry := range entries {
		if entry.since.Compare(running) <= 0 {
			return entries[:i+1]
		}
	}
	return entries
}

// runningRelease returns the Mattermost release in the packet, or this build's when it is unknown.
func runningRelease(s *healthcheck.Snapshot) versions.Release {
	if running, ok := versions.ParseRelease(s.Version.Current); ok {
		return running
	}
	running, _ := versions.ParseRelease(model.CurrentVersion)
	return running
}

// SupportedMajors returns the range of backend's major versions that Mattermost mattermostVersion
// supports, preceded by the range of each later release in the table, newest first.
func SupportedMajors(backend, mattermostVersion string) []MajorRange {
	running, ok := versions.ParseRelease(mattermostVersion)
	if !ok {
		return nil
	}
	var ranges []MajorRange
	for _, entry := range supportFrom(searchSupportTable[backend], running) {
		ranges = append(ranges, entry.MajorRange)
	}
	return ranges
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

// A warning, not critical: Mattermost only logs an unsupported search engine version and keeps running.
var esVersionUnsupported = healthcheck.Rule{
	Code:          "ES_VERSION_UNSUPPORTED",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.es_version_unsupported.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_version_unsupported.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ElasticsearchSettings.Backend",
	Eval:          whenIndexing(evalESVersionUnsupported),
}

// esVersionSupportEnding is the coming half of ES_VERSION_UNSUPPORTED. It has its own code so a
// mute of a coming drop does not hide the version once the server runs a release that drops it.
var esVersionSupportEnding = healthcheck.Rule{
	Code:          "ES_VERSION_SUPPORT_ENDING",
	Area:          model.AreaSearch,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.es_version_support_ending.title"),
	RemediationID: healthcheck.TranslationId("health.rule.es_version_support_ending.remediation"),
	DocsURL:       searchDocsURL,
	ConsolePath:   searchConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ElasticsearchSettings.Backend",
	Eval:          whenIndexing(evalESVersionSupportEnding),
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

// assessSearchVersion returns the ES_VERSION_UNSUPPORTED and ES_VERSION_SUPPORT_ENDING results
// together, so they agree on what is unknown and at most one of them fires. It judges the cluster
// by the Mattermost release in the packet, so a packet gives the same result whenever it is read.
func assessSearchVersion(s *healthcheck.Snapshot) (unsupported, ending healthcheck.Result) {
	diag, ok := s.LeaderDiag(model.SectionSearchEngine)
	if !ok {
		return unknownDiag(), unknownDiag()
	}

	backend, version := diag.ElasticSearch.Backend, diag.ElasticSearch.ServerVersion
	if version == "" {
		unknown := healthcheck.Unknown(healthcheck.TranslationId("health.rule.es_version_unsupported.message.unavailable"))
		return unknown, unknown
	}

	entries, known := searchSupportTable[backend]
	major, parsed := versions.Major(version)
	if !known || !parsed {
		unknown := healthcheck.Unknown(healthcheck.TranslationId("health.rule.es_version_unsupported.message.unrecognized"))
		return unknown, unknown
	}

	relevant := supportFrom(entries, runningRelease(s))
	current := relevant[len(relevant)-1]
	if !current.supports(major) {
		messageID := healthcheck.TranslationId("health.rule.es_version_unsupported.message.too_old")
		if major > current.Max {
			messageID = healthcheck.TranslationId("health.rule.es_version_unsupported.message.too_new")
		}
		return healthcheck.Firing(messageID).
			WithDetail("backend", backend).
			WithDetail("version", version).
			WithDetail("min", strconv.Itoa(current.Min)).
			WithDetail("max", strconv.Itoa(current.Max)), healthcheck.Resolved()
	}

	// Only a drop that the newest release keeps counts: a later release that supports the
	// version again is the upgrade to recommend, not a reason to warn.
	var droppedIn string
	for _, entry := range relevant[:len(relevant)-1] {
		if entry.supports(major) {
			break
		}
		droppedIn = entry.since.String()
	}
	if droppedIn != "" {
		return healthcheck.Resolved(), healthcheck.Firing(healthcheck.TranslationId("health.rule.es_version_support_ending.message")).
			WithDetail("backend", backend).
			WithDetail("version", version).
			WithDetail("release", droppedIn)
	}
	return healthcheck.Resolved(), healthcheck.Resolved()
}

func evalESVersionUnsupported(s *healthcheck.Snapshot) healthcheck.Result {
	unsupported, _ := assessSearchVersion(s)
	return unsupported
}

func evalESVersionSupportEnding(s *healthcheck.Snapshot) healthcheck.Result {
	_, ending := assessSearchVersion(s)
	return ending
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
