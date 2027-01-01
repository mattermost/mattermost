// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package versions parses version strings reported by external services.
package versions

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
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

// Release is a release version, the major.minor.patch of a version.
type Release struct {
	Line
	Patch int64
}

// ParseRelease reads the release of a version such as "10.11.15". A missing patch reads as 0,
// and anything after the patch number, such as "-rc1" or a build number, is ignored.
func ParseRelease(version string) (Release, bool) {
	line, ok := ParseLine(version)
	if !ok {
		return Release{}, false
	}

	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 3 {
		return Release{Line: line}, true
	}
	patch, ok := Major(parts[2])
	if !ok {
		return Release{}, false
	}

	return Release{Line: line, Patch: int64(patch)}, true
}

// Compare orders releases like cmp.Compare.
func (r Release) Compare(other Release) int {
	return cmp.Or(r.Line.Compare(other.Line), cmp.Compare(r.Patch, other.Patch))
}

// String omits a zero patch, so a release that starts a line reads as the line, such as 12.0.
func (r Release) String() string {
	if r.Patch == 0 {
		return r.Line.String()
	}
	return fmt.Sprintf("%d.%d.%d", r.Major, r.Minor, r.Patch)
}
