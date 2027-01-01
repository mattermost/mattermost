// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

func init() {
	healthcheck.Register(logTraceProd, logFileOff, logWebhookPayloads, metricsOff)
	healthcheck.Retire("LOG_DEBUG_PROD")
}

// LOG_DEBUG_PROD findings stored before LOG_TRACE_PROD replaced it render these ids until
// retention removes them.
var _ = []string{
	healthcheck.TranslationId("health.rule.log_debug_prod.title"),
	healthcheck.TranslationId("health.rule.log_debug_prod.message"),
	healthcheck.TranslationId("health.rule.log_debug_prod.remediation"),
}

const loggingConsolePath = "/admin_console/environment/logging"

var logTraceProd = healthcheck.Rule{
	Code:          "LOG_TRACE_PROD",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.log_trace_prod.title"),
	RemediationID: healthcheck.TranslationId("health.rule.log_trace_prod.remediation"),
	ConsolePath:   loggingConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "LogSettings.FileLevel",
	Eval:          healthcheck.Gate(fileLogging, healthcheck.ReasonConfigUnavailable, evalLogTraceProd),
}

var logFileOff = healthcheck.Rule{
	Code:          "LOG_FILE_OFF",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.log_file_off.title"),
	RemediationID: healthcheck.TranslationId("health.rule.log_file_off.remediation"),
	ConsolePath:   loggingConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "LogSettings.EnableFile",
	Eval:          healthcheck.Single(evalLogFileOff),
}

var logWebhookPayloads = healthcheck.Rule{
	Code:          "LOG_WEBHOOK_PAYLOADS",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.log_webhook_payloads.title"),
	RemediationID: healthcheck.TranslationId("health.rule.log_webhook_payloads.remediation"),
	ConsolePath:   loggingConsolePath,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "LogSettings.EnableWebhookDebugging",
	Eval:          healthcheck.Single(evalLogWebhookPayloads),
}

var metricsOff = healthcheck.Rule{
	Code:          "METRICS_OFF",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.metrics_off.title"),
	RemediationID: healthcheck.TranslationId("health.rule.metrics_off.remediation"),
	ConsolePath:   "/admin_console/environment/performance_monitoring",
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "MetricsSettings.Enable",
	Eval:          healthcheck.Licensed(healthcheck.FeatureMetrics, healthcheck.Single(evalMetricsOff)),
}

func fileLogging(s *healthcheck.Snapshot) (bool, bool) {
	return s.ConfigBool(func(cfg *model.Config) *bool { return cfg.LogSettings.EnableFile })
}

func evalLogWebhookPayloads(s *healthcheck.Snapshot) healthcheck.Result {
	enabled, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.LogSettings.EnableWebhookDebugging })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case enabled:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.log_webhook_payloads.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalLogTraceProd(s *healthcheck.Snapshot) healthcheck.Result {
	level, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.LogSettings.FileLevel })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case strings.EqualFold(level, "trace"):
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.log_trace_prod.message")).WithDetail("level", level)
	default:
		return healthcheck.Resolved()
	}
}

func evalLogFileOff(s *healthcheck.Snapshot) healthcheck.Result {
	enabled, ok := fileLogging(s)
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case !enabled:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.log_file_off.message"))
	default:
		return healthcheck.Resolved()
	}
}

func evalMetricsOff(s *healthcheck.Snapshot) healthcheck.Result {
	enabled, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.MetricsSettings.Enable })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	case !enabled:
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.metrics_off.message"))
	default:
		return healthcheck.Resolved()
	}
}
