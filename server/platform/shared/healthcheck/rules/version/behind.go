// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package version

import (
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
)

var behindOne = healthcheck.Rule{
	Code:          "VERSION_BEHIND_ONE",
	Area:          model.AreaVersion,
	Severity:      healthcheck.SeverityInfo,
	TitleID:       healthcheck.TranslationId("health.rule.version_behind_one.title"),
	RemediationID: healthcheck.TranslationId("health.rule.version_behind_one.remediation"),
	DocsURL:       releasesDocsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityFeed,
	Eval:          evalBehind(model.ReleaseLifecycles(), time.Now, healthcheck.TranslationId("health.rule.version_behind_one.message"), isOneBehind),
}

var behind = healthcheck.Rule{
	Code:          "VERSION_BEHIND",
	Area:          model.AreaVersion,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.version_behind.title"),
	RemediationID: healthcheck.TranslationId("health.rule.version_behind.remediation"),
	DocsURL:       releasesDocsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityFeed,
	Eval:          evalBehind(model.ReleaseLifecycles(), time.Now, healthcheck.TranslationId("health.rule.version_behind.message"), isSeveralBehind),
}

// latestUnknownReason tells a server that does not fetch the latest release, because
// EnableSecurityFixAlert is off, from one that failed to fetch it.
func latestUnknownReason(s *healthcheck.Snapshot) string {
	if s.Version.Latest == "" {
		if enabled, ok := s.ConfigBool(func(cfg *model.Config) *bool { return cfg.ServiceSettings.EnableSecurityFixAlert }); ok && !enabled {
			return reasonLatestDisabled
		}
	}
	return reasonLatestUnknown
}

func isOneBehind(n int) bool { return n == 1 }

func isSeveralBehind(n int) bool { return n >= 2 }

// releasesBehind counts the releases after running up to and including latest. Major and minor
// releases count alike. Lines newer than the table are counted from latest's minor, so lines of
// the table's newest major released after this build are missed and the count is a lower bound.
func releasesBehind(table []model.ReleaseLifecycle, running, latest versions.Line) int {
	if latest.Compare(running) <= 0 {
		return 0
	}

	newest, _ := versions.ParseLine(table[0].MajorMinor)
	var n int
	for _, entry := range table {
		l, ok := versions.ParseLine(entry.MajorMinor)
		if ok && l.Compare(running) > 0 && l.Compare(latest) <= 0 {
			n++
		}
	}

	switch {
	case latest.Compare(newest) <= 0:
	case latest.Major == newest.Major:
		n += int(latest.Minor - newest.Minor)
	default:
		n += int(latest.Minor) + 1
	}
	return n
}

// evalBehind applies only to regular releases that are still supported, before reading the
// feed: ESR customers are not expected to track the latest release, and an ended line gets an
// EOL finding instead.
func evalBehind(table []model.ReleaseLifecycle, now func() time.Time, messageID string, fires func(n int) bool) func(*healthcheck.Snapshot) []healthcheck.Result {
	return healthcheck.Single(func(s *healthcheck.Snapshot) healthcheck.Result {
		a, subject, reasonID := assess(table, s, now())
		switch {
		case reasonID != "":
			return healthcheck.UnknownSubject(subject, reasonID)
		case a.running.ESR || a.ended:
			return healthcheck.ResolvedSubject(subject)
		}

		latest, ok := versions.ParseLine(s.Version.Latest)
		if !ok {
			return healthcheck.UnknownSubject(subject, latestUnknownReason(s))
		}

		n := releasesBehind(table, a.version, latest)
		if !fires(n) {
			return healthcheck.ResolvedSubject(subject)
		}
		return healthcheck.FiringSubject(subject, messageID).
			WithDetail("version", s.Version.Current).
			WithDetail("latest", s.Version.Latest).
			WithValue(float64(n))
	})
}
