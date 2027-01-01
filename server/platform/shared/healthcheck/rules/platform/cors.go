// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

func init() {
	healthcheck.Register(corsAnyOrigin)
}

var corsAnyOrigin = healthcheck.Rule{
	Code:          "CORS_ANY_ORIGIN",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.cors_any_origin.title"),
	RemediationID: healthcheck.TranslationId("health.rule.cors_any_origin.remediation"),
	DocsURL:       "https://docs.mattermost.com/administration-guide/configure/integrations-configuration-settings.html#cors",
	ConsolePath:   "/admin_console/integrations/cors",
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ServiceSettings.AllowCorsFrom",
	Eval:          healthcheck.Single(evalCORSAnyOrigin),
}

func evalCORSAnyOrigin(s *healthcheck.Snapshot) healthcheck.Result {
	allowed, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.ServiceSettings.AllowCorsFrom })
	switch {
	case !ok:
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	// Split as the server does before handing the list to rs/cors, which treats any "*" entry as every origin.
	case slices.Contains(strings.Fields(allowed), "*"):
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.cors_any_origin.message"))
	default:
		return healthcheck.Resolved()
	}
}
