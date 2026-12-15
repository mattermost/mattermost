// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cluster

import (
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/hosts"
)

func init() {
	healthcheck.Register(clusterGossipUnencrypted, clusterLRUCache, clusterSingleNode, clusterBadAdvertise, clusterConfigWritable,
		clusterNotEnabled, clusterNotEnabledAtScale, clusterNoName, clusterNotLicensed)
}

const (
	haConsolePath = "/admin_console/environment/high_availability"
	haDocsURL     = "https://mattermost.com/pl/high-availability-cluster"
	// The System Console hides the High Availability page when the license lacks the Cluster feature,
	// so CLUSTER_NOT_LICENSED links to the license page instead.
	licenseConsolePath = "/admin_console/about/license"

	redisRecommendedUsers = 100_000

	// The reference architectures first require HA at 200 users; 2,000 is the ceiling of the smallest HA tier.
	haRecommendedUsers = 200
	haRequiredUsers    = 2_000
)

var clusterGossipUnencrypted = healthcheck.Rule{
	Code:          "CLUSTER_GOSSIP_UNENCRYPTED",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_gossip_unencrypted.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_gossip_unencrypted.remediation"),
	DocsURL:       haDocsURL,
	ConsolePath:   haConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ClusterSettings.EnableGossipEncryption",
	Eval:          clusterLicensed(healthcheck.Gate(haRunning, healthcheck.ReasonConfigUnavailable, evalClusterGossipUnencrypted)),
}

var clusterLRUCache = healthcheck.Rule{
	Code:          "CLUSTER_LRU_CACHE",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_lru_cache.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_lru_cache.remediation"),
	ConsolePath:   "/admin_console/environment/cache_settings",
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       "CacheSettings.CacheType",
	Eval:          clusterLicensed(healthcheck.Gate(haRunning, healthcheck.ReasonConfigUnavailable, evalClusterLRUCache)),
}

var clusterSingleNode = healthcheck.Rule{
	Code:          "CLUSTER_SINGLE_NODE",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_single_node.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_single_node.remediation"),
	DocsURL:       haDocsURL,
	ConsolePath:   haConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityTopology,
	Subject:       "ClusterSettings.Enable",
	Eval:          clusterLicensed(healthcheck.Gate(haRunning, healthcheck.ReasonConfigUnavailable, evalClusterSingleNode)),
}

var clusterNoName = healthcheck.Rule{
	Code:          "CLUSTER_NO_NAME",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_no_name.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_no_name.remediation"),
	DocsURL:       haDocsURL,
	ConsolePath:   haConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ClusterSettings.ClusterName",
	Eval:          clusterLicensed(healthcheck.Gate((*healthcheck.Snapshot).ClusterEnabled, healthcheck.ReasonConfigUnavailable, evalClusterNoName)),
}

// clusterNotLicensed is the one cluster rule not wrapped in clusterLicensed: it reports that license gate.
var clusterNotLicensed = healthcheck.Rule{
	Code:          "CLUSTER_NOT_LICENSED",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_not_licensed.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_not_licensed.remediation"),
	DocsURL:       haDocsURL,
	ConsolePath:   licenseConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ClusterSettings.Enable",
	Eval:          healthcheck.Gate((*healthcheck.Snapshot).ClusterEnabled, healthcheck.ReasonConfigUnavailable, evalClusterNotLicensed),
}

var clusterBadAdvertise = healthcheck.Rule{
	Code:          "CLUSTER_BAD_ADVERTISE",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_bad_advertise.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_bad_advertise.remediation"),
	DocsURL:       haDocsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ClusterSettings.AdvertiseAddress",
	Eval:          clusterLicensed(healthcheck.Gate(haRunning, healthcheck.ReasonConfigUnavailable, evalClusterBadAdvertise)),
}

var clusterConfigWritable = healthcheck.Rule{
	Code:          "CLUSTER_CONFIG_WRITABLE",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_config_writable.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_config_writable.remediation"),
	DocsURL:       haDocsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ClusterSettings.ReadOnlyConfig",
	Eval:          clusterLicensed(healthcheck.Gate(haRunning, healthcheck.ReasonConfigUnavailable, evalClusterConfigWritable)),
}

var clusterNotEnabled = healthcheck.Rule{
	Code:          "CLUSTER_NOT_ENABLED",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_not_enabled.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_not_enabled.remediation"),
	DocsURL:       haDocsURL,
	ConsolePath:   haConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       "ClusterSettings.Enable",
	Eval:          clusterLicensed(healthcheck.Gate(haDisabled, healthcheck.ReasonConfigUnavailable, evalClusterNotEnabled)),
}

var clusterNotEnabledAtScale = healthcheck.Rule{
	Code:          "CLUSTER_NOT_ENABLED_AT_SCALE",
	Area:          model.AreaCluster,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.cluster_not_enabled_at_scale.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cluster_not_enabled_at_scale.remediation"),
	DocsURL:       haDocsURL,
	ConsolePath:   haConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       "ClusterSettings.Enable",
	Eval:          clusterLicensed(healthcheck.Gate(haDisabled, healthcheck.ReasonConfigUnavailable, evalClusterNotEnabledAtScale)),
}

func clusterLicensed(eval func(*healthcheck.Snapshot) []healthcheck.Result) func(*healthcheck.Snapshot) []healthcheck.Result {
	return healthcheck.Licensed(healthcheck.FeatureCluster, eval)
}

// haRunning is the HA gate shared by the codes that need a running cluster. ok is false when Config is absent.
func haRunning(s *healthcheck.Snapshot) (running, ok bool) {
	enabled, ok := s.ClusterEnabled()
	if !ok || !enabled {
		return false, ok
	}

	name, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.ClusterSettings.ClusterName })
	return name != "", ok
}

// haDisabled ignores ClusterName: an enabled cluster without one is left to CLUSTER_NO_NAME.
func haDisabled(s *healthcheck.Snapshot) (disabled, ok bool) {
	enabled, ok := s.ClusterEnabled()
	return !enabled, ok
}

func evalClusterNotEnabled(s *healthcheck.Snapshot) healthcheck.Result {
	return evalUsersWithoutHA(s, healthcheck.TranslationId("health.rule.cluster_not_enabled.message"), func(users int64) bool {
		return users >= haRecommendedUsers && users < haRequiredUsers
	})
}

func evalClusterNotEnabledAtScale(s *healthcheck.Snapshot) healthcheck.Result {
	return evalUsersWithoutHA(s, healthcheck.TranslationId("health.rule.cluster_not_enabled_at_scale.message"), func(users int64) bool {
		return users >= haRequiredUsers
	})
}

func evalUsersWithoutHA(s *healthcheck.Snapshot, messageID string, fires func(users int64) bool) healthcheck.Result {
	users, ok := s.RegisteredUsers()
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonStatsUnavailable)
	case fires(users):
		return healthcheck.Firing(messageID).
			WithDetail("users", strconv.FormatInt(users, 10)).
			WithValue(float64(users))
	default:
		return healthcheck.Resolved().WithValue(float64(users))
	}
}

func evalClusterGossipUnencrypted(s *healthcheck.Snapshot) healthcheck.Result {
	encrypted, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ClusterSettings.EnableGossipEncryption })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case !encrypted:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_gossip_unencrypted.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalClusterLRUCache(s *healthcheck.Snapshot) healthcheck.Result {
	cacheType, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.CacheSettings.CacheType })
	if !ok {
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	}
	if cacheType != model.CacheTypeLRU {
		return healthcheck.Resolved()
	}

	users, ok := s.RegisteredUsers()
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonStatsUnavailable)
	case users >= redisRecommendedUsers:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_lru_cache.message")).
			WithDetail("users", strconv.FormatInt(users, 10)).
			WithValue(float64(users))
	default:
		return healthcheck.Resolved().WithValue(float64(users))
	}
}

// The server writes NumberOfConnectedNodes as 1 when it has no running cluster, so that also fires.
// NumberOfNodes would hide a node cut off from gossip, because it still counts its database registration.
func evalClusterSingleNode(s *healthcheck.Snapshot) healthcheck.Result {
	diag, ok := s.LeaderDiag(model.SectionCluster)
	if !ok || diag.Cluster.NumberOfConnectedNodes == nil {
		return s.LeaderUnavailable(model.SectionCluster)
	}
	if *diag.Cluster.NumberOfConnectedNodes < 2 {
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_single_node.message"))
	}
	return healthcheck.Resolved()
}

func evalClusterNoName(s *healthcheck.Snapshot) healthcheck.Result {
	name, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.ClusterSettings.ClusterName })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case name == "":
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_no_name.message"))
	default:
		return healthcheck.Resolved()
	}
}

// LicenseFeature, not LicenseAllows: a licensed packet that predates the feature list must not claim the license lacks Cluster.
func evalClusterNotLicensed(s *healthcheck.Snapshot) healthcheck.Result {
	licensed, ok := s.LicenseFeature(healthcheck.FeatureCluster)
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonLicenseUnavailable)
	case !licensed:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_not_licensed.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalClusterBadAdvertise(s *healthcheck.Snapshot) healthcheck.Result {
	address, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.ClusterSettings.AdvertiseAddress })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	// Empty is fine: the server then advertises its network interface address.
	case hosts.IsLocal(address):
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_bad_advertise.message")).WithDetail("address", address)
	default:
		return healthcheck.Resolved()
	}
}

// ReadOnlyConfig only has an effect on a file config store; the database store ignores it.
func evalClusterConfigWritable(s *healthcheck.Snapshot) healthcheck.Result {
	readOnly, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ClusterSettings.ReadOnlyConfig })
	if !ok {
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	}
	if readOnly {
		return healthcheck.Resolved()
	}

	diag, ok := s.LeaderDiag(model.SectionConfigSource)
	switch {
	case !ok || diag.Config.Source == "":
		return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
	case strings.HasPrefix(diag.Config.Source, "file://"):
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cluster_config_writable.message"))
	default:
		return healthcheck.Resolved()
	}
}
