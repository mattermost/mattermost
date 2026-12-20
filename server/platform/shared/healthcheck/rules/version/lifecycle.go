// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package version

import (
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
)

var (
	reasonVersionUnknown = healthcheck.TranslationId("health.rule.version.unknown.version")
	reasonLineUnknown    = healthcheck.TranslationId("health.rule.version.unknown.line")
	reasonLatestUnknown  = healthcheck.TranslationId("health.rule.version.unknown.latest")
	reasonLatestDisabled = healthcheck.TranslationId("health.rule.version.unknown.latest_disabled")
)

// lookup finds the entry for line v. belowFloor is true when v predates the table; ok is false
// when v is newer than every entry or missing from it.
func lookup(table []model.ReleaseLifecycle, v versions.Line) (running model.ReleaseLifecycle, belowFloor, ok bool) {
	if len(table) == 0 {
		return running, false, false
	}

	for _, entry := range table {
		l, parsed := versions.ParseLine(entry.MajorMinor)
		if !parsed || l.Compare(v) < 0 {
			return running, false, false
		}
		if l.Compare(v) == 0 {
			return entry, false, true
		}
	}

	return running, true, true
}

// target is the newest ESR newer than v that is still supported at the given time.
func target(table []model.ReleaseLifecycle, v versions.Line, at time.Time) (string, bool) {
	for _, entry := range table {
		l, ok := versions.ParseLine(entry.MajorMinor)
		if ok && entry.ESR && l.Compare(v) > 0 && at.Before(entry.EOLDate) {
			return entry.MajorMinor, true
		}
	}

	return "", false
}

// assessment places the running version in the lifecycle table.
type assessment struct {
	version    versions.Line
	running    model.ReleaseLifecycle
	belowFloor bool
	ended      bool
}

// assess returns the subject for every result and, when the version cannot be placed, the
// reason to report it as unknown. Support is judged at now, not when the snapshot was
// collected: an old packet reports whether its version is supported today.
func assess(table []model.ReleaseLifecycle, s *healthcheck.Snapshot, now time.Time) (a assessment, subject, reasonID string) {
	v, ok := versions.ParseLine(s.Version.Current)
	if !ok {
		return a, "", reasonVersionUnknown
	}

	running, belowFloor, ok := lookup(table, v)
	if !ok {
		return a, v.String(), reasonLineUnknown
	}

	return assessment{
		version:    v,
		running:    running,
		belowFloor: belowFloor,
		ended:      belowFloor || !now.Before(running.EOLDate),
	}, v.String(), ""
}
