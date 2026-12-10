// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

// ReleaseLifecycle classifies one release line.
type ReleaseLifecycle struct {
	MajorMinor string
	// EOLDate is the day support for this line ends.
	EOLDate time.Time
	ESR     bool
}

func eolDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// releaseLifecycles is newest first, like versions. It ends at the oldest ESR still supported
// when the table was written, so every line below it had ended. Lines in versions newer than
// the newest regular release with no entry here are projected on the release cadence, so the
// release pipeline can add a version without an entry. Add one before the line ships when it
// breaks the cadence, and correct a projected line by adding its entry here.
// Source: https://docs.mattermost.com/product-overview/mattermost-server-releases.html
var releaseLifecycles = []ReleaseLifecycle{
	{MajorMinor: "12.3", EOLDate: eolDate(2027, time.April, 15)},
	{MajorMinor: "12.2", EOLDate: eolDate(2027, time.March, 15)},
	{MajorMinor: "12.1", EOLDate: eolDate(2027, time.February, 15)},
	{MajorMinor: "12.0", EOLDate: eolDate(2027, time.January, 15)},
	{MajorMinor: "11.11", EOLDate: eolDate(2026, time.December, 15)},
	{MajorMinor: "11.10", EOLDate: eolDate(2026, time.November, 15)},
	{MajorMinor: "11.9", EOLDate: eolDate(2026, time.October, 15)},
	{MajorMinor: "11.8", EOLDate: eolDate(2026, time.September, 15)},
	{MajorMinor: "11.7", EOLDate: eolDate(2027, time.May, 15), ESR: true},
	{MajorMinor: "11.6", EOLDate: eolDate(2026, time.July, 15)},
	{MajorMinor: "11.5", EOLDate: eolDate(2026, time.June, 15)},
	{MajorMinor: "11.4", EOLDate: eolDate(2026, time.May, 15)},
	{MajorMinor: "11.3", EOLDate: eolDate(2026, time.April, 15)},
	{MajorMinor: "11.2", EOLDate: eolDate(2026, time.March, 15)},
	{MajorMinor: "11.1", EOLDate: eolDate(2026, time.February, 15)},
	{MajorMinor: "11.0", EOLDate: eolDate(2026, time.January, 15)},
	{MajorMinor: "10.12", EOLDate: eolDate(2025, time.December, 15)},
	{MajorMinor: "10.11", EOLDate: eolDate(2026, time.August, 15), ESR: true},
}

var projectedReleaseLifecycles = projectReleaseLifecycles(releaseLifecycles, versions)

// ReleaseLifecycles returns a copy of the release lifecycle table, newest first, including the
// projected entries for lines missing from it.
func ReleaseLifecycles() []ReleaseLifecycle {
	return slices.Clone(projectedReleaseLifecycles)
}

const (
	// esrEvery is how many releases apart ESRs ship.
	esrEvery = 9
	// esrExtraSupportMonths is how much longer an ESR is supported than a regular release.
	esrExtraSupportMonths = 9
)

// projectReleaseLifecycles adds an entry for each line in versions newer than table's newest
// regular release that has no entry, keeping the result newest first. Releases ship monthly, so
// each line's regular EOL date is one month after the line before it, counted from that regular
// release. Every esrEvery-th release after an ESR is the next ESR.
func projectReleaseLifecycles(table []ReleaseLifecycle, versions []string) []ReleaseLifecycle {
	baseIndex := slices.IndexFunc(table, func(l ReleaseLifecycle) bool { return !l.ESR })
	if baseIndex == -1 {
		return slices.Clone(table)
	}
	base := table[baseIndex]
	floor := table[len(table)-1].MajorMinor
	entryFor := func(line string) (ReleaseLifecycle, bool) {
		i := slices.IndexFunc(table, func(l ReleaseLifecycle) bool { return l.MajorMinor == line })
		if i == -1 {
			return ReleaseLifecycle{}, false
		}
		return table[i], true
	}

	var lines []string
	for _, entry := range table {
		lines = append(lines, entry.MajorMinor)
	}
	for _, version := range versions {
		major, minor, _ := SplitVersion(version)
		line := fmt.Sprintf("%d.%d", major, minor)
		if compareMajorMinor(line, floor) > 0 && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	slices.SortFunc(lines, compareMajorMinor)
	basePosition := slices.Index(lines, base.MajorMinor)

	result := slices.Clone(table)
	lastESR := -1
	for i, line := range lines {
		if entry, ok := entryFor(line); ok {
			if entry.ESR {
				lastESR = i
			}
			continue
		}
		if i < basePosition {
			continue
		}
		projected := ReleaseLifecycle{
			MajorMinor: line,
			EOLDate:    base.EOLDate.AddDate(0, i-basePosition, 0),
		}
		if lastESR != -1 && i-lastESR == esrEvery {
			projected.ESR = true
			projected.EOLDate = projected.EOLDate.AddDate(0, esrExtraSupportMonths, 0)
			lastESR = i
		}
		result = append(result, projected)
	}
	slices.SortStableFunc(result, func(a, b ReleaseLifecycle) int {
		return compareMajorMinor(b.MajorMinor, a.MajorMinor)
	})

	return result
}

func compareMajorMinor(a, b string) int {
	aMajor, aMinor, _ := SplitVersion(a)
	bMajor, bMinor, _ := SplitVersion(b)
	return cmp.Or(cmp.Compare(aMajor, bMajor), cmp.Compare(aMinor, bMinor))
}
