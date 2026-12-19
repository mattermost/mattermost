// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package versions parses version strings reported by external services and places Mattermost
// release lines in the release lifecycle table.
package versions

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// Major reads the leading integer of a version string such as "8.15.0" or "15.4 (Debian 15.4-1)".
func Major(version string) (int, bool) {
	version = strings.TrimSpace(version)
	end := strings.IndexFunc(version, func(r rune) bool { return r < '0' || r > '9' })
	if end == -1 {
		end = len(version)
	}

	major, err := strconv.Atoi(version[:end])
	return major, err == nil
}

// Line is a release line, the major.minor of a version.
type Line struct {
	Major, Minor int64
}

// ParseLine reads the release line of a version such as "11.7.15". It is stricter than
// model.SplitVersion, which reads "v11" or "abc" as 0.
func ParseLine(version string) (Line, bool) {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return Line{}, false
	}

	major, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return Line{}, false
	}
	minor, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return Line{}, false
	}

	return Line{Major: major, Minor: minor}, true
}

// Compare orders release lines like cmp.Compare.
func (l Line) Compare(other Line) int {
	return cmp.Or(cmp.Compare(l.Major, other.Major), cmp.Compare(l.Minor, other.Minor))
}

func (l Line) String() string {
	return fmt.Sprintf("%d.%d", l.Major, l.Minor)
}

// NextESR is the newest ESR newer than v that is still supported at the given time.
func NextESR(table []model.ReleaseLifecycle, v Line, at time.Time) (string, bool) {
	for _, entry := range table {
		l, ok := ParseLine(entry.MajorMinor)
		if ok && entry.ESR && l.Compare(v) > 0 && at.Before(entry.EOLDate) {
			return entry.MajorMinor, true
		}
	}

	return "", false
}
